package collect

// SPD timings support (v1.1). The actual SPD read happens in the
// gospec-spd.exe sidecar (.NET, RAMSPDToolkit on the signed PawnIO
// driver, installed separately). This file holds the shared types, the
// DDR5 XMP/EXPO profile parser for the raw SPD dump, the sidecar/cache
// plumbing, and the merge of SPD data into the Memory section.
//
// Honesty rules, same as the rest of GoSpec:
//   - SPD values are what the stick is PROGRAMMED with, never a claim
//     about what the BIOS actually applied.
//   - Cycle counts at a given speed are labelled "derived" - they are
//     computed from the SPD time values and that speed's clock period.
//   - If a stick's supported CAS list cannot cover the configured
//     speed, we say so instead of inventing a number.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type SPDTimings struct {
	MinCycleTimeNs        float64 `json:"minimum_cycle_time"`
	MaxCycleTimeNs        float64 `json:"maximum_cycle_time"`
	CASLatenciesSupported []int   `json:"cas_latencies_supported"`
	TAANs                 float64 `json:"minimum_cas_latency_time"`
	TRCDNs                float64 `json:"minimum_ras_to_cas_delay_time"`
	TRPNs                 float64 `json:"minimum_row_precharge_delay_time"`
	TRASNs                float64 `json:"minimum_active_to_precharge_delay_time"`
	TRCNs                 float64 `json:"minimum_active_to_active_refresh_delay_time"`
	TWRNs                 float64 `json:"minimum_write_recovery_time"`
	TRFCNs                float64 `json:"normal_refresh_recovery_time"`
}

type SPDProfile struct {
	Kind     string // "XMP" or "EXPO"
	Name     string // profile name exactly as stored in SPD (may be empty)
	TckPs    int    // profile minimum cycle time, picoseconds
	SpeedMTs int    // rated speed derived from TckPs, rounded to nearest 100
}

type SPDDimm struct {
	SlotIndex          int         `json:"slot_index"`
	SMBusAddress       string      `json:"smbus_address"`
	MemoryType         string      `json:"memory_type"`
	ModuleManufacturer string      `json:"module_manufacturer"`
	DRAMManufacturer   string      `json:"dram_manufacturer"`
	PartNumber         string      `json:"part_number"`
	SerialNumber       string      `json:"serial_number"`
	CapacityGB         float64     `json:"capacity_gb"`
	ManufacturingDate  string      `json:"manufacturing_date,omitempty"`
	TemperatureC       *float64    `json:"temperature_c,omitempty"`
	Timings            *SPDTimings `json:"timings,omitempty"`
	RawSPDHex          string      `json:"raw_spd_hex,omitempty"`

	XMPProfiles []SPDProfile `json:"-"`
	EXPOProfile *SPDProfile  `json:"-"`
}

type SPDResult struct {
	Status   string    `json:"status"`
	Detail   string    `json:"detail,omitempty"`
	Driver   string    `json:"driver,omitempty"`
	Dimms    []SPDDimm `json:"dimms,omitempty"`
	CachedAt string    `json:"cached_at,omitempty"`
}

// SPDCacheFileName is the file `gospec-cli spd` writes next to the
// executables and Collect() reads back.
const SPDCacheFileName = "gospec-spd-result.json"

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// SpeedFromTckNs converts a cycle time in ns to a DDR transfer rate.
func SpeedFromTckNs(tckNs float64) int {
	if tckNs <= 0 {
		return 0
	}
	return int(math.Round(2000.0/tckNs/100.0) * 100)
}

func speedFromTckPs(ps int) int {
	if ps <= 0 {
		return 0
	}
	return int(math.Round(2000000.0/float64(ps)/100.0) * 100)
}

func ceilCycles(timeNs, tckNs float64) int {
	if tckNs <= 0 {
		return 0
	}
	return int(math.Ceil(timeNs/tckNs - 1e-9))
}

// snapCL returns the smallest supported CAS latency >= need.
func snapCL(need int, supported []int) (int, bool) {
	best := 0
	for _, c := range supported {
		if c >= need && (best == 0 || c < best) {
			best = c
		}
	}
	return best, best > 0
}

// ParseDDR5Profiles extracts XMP 3.0 and AMD EXPO profile descriptors
// from a raw DDR5 SPD dump. Layout verified against real Micron and
// Team Group DDR5-6000 dumps (2026-11-10): XMP header magic 0C 4A at
// byte 640, profile names (16 bytes each) at 654 and 670, 64-byte
// profile blocks at 702 and 766 with a 0x30 marker at block+2 and the
// profile tCK (u16, picoseconds) at block+7. The EXPO block carries an
// "EXPO" signature; its 0x30 marker and tCK follow the same pattern.
func ParseDDR5Profiles(raw []byte) (xmp []SPDProfile, expo *SPDProfile) {
	if len(raw) < 900 || raw[640] != 0x0C || raw[641] != 0x4A {
		return nil, nil
	}
	name := func(off int) string {
		if off+16 > len(raw) {
			return ""
		}
		b := raw[off : off+16]
		for _, c := range b {
			if c != 0 && (c < 0x20 || c > 0x7E) {
				return ""
			}
		}
		return strings.Trim(string(b), " \x00")
	}
	for i := 0; i < 2; i++ {
		base := 702 + 64*i
		if base+16 > len(raw) || raw[base+2] != 0x30 {
			continue
		}
		tck := int(binary.LittleEndian.Uint16(raw[base+7 : base+9]))
		if tck < 250 || tck > 600 {
			continue
		}
		xmp = append(xmp, SPDProfile{Kind: "XMP", Name: name(654 + 16*i), TckPs: tck, SpeedMTs: speedFromTckPs(tck)})
	}
	if idx := bytes.Index(raw[640:min(len(raw), 960)], []byte("EXPO")); idx >= 0 {
		// The EXPO block orders its fields differently from XMP (the
		// profile tCK lands at EXPO+14 in both verified dumps), so scan
		// the block head for the first plausible tCK value in ps.
		e := 640 + idx
		for off := e + 8; off+2 <= len(raw) && off <= e+20; off++ {
			tck := int(binary.LittleEndian.Uint16(raw[off : off+2]))
			if tck >= 250 && tck <= 600 {
				expo = &SPDProfile{Kind: "EXPO", TckPs: tck, SpeedMTs: speedFromTckPs(tck)}
				break
			}
		}
	}
	return xmp, expo
}

func (d *SPDDimm) parseProfiles() {
	if d.RawSPDHex == "" {
		return
	}
	raw, err := hex.DecodeString(d.RawSPDHex)
	if err != nil {
		return
	}
	d.XMPProfiles, d.EXPOProfile = ParseDDR5Profiles(raw)
}

// RunSPDSidecar executes gospec-spd.exe (expected next to this
// executable) and parses its single JSON document. SPD access needs an
// elevated process and the PawnIO driver; on failure the returned
// SPDResult carries the sidecar's status/detail.
func RunSPDSidecar() (*SPDResult, error) {
	sidecar := filepath.Join(exeDir(), "gospec-spd.exe")
	if _, err := os.Stat(sidecar); err != nil {
		return nil, fmt.Errorf("gospec-spd.exe not found next to this executable (%s)", sidecar)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, sidecar)
	out, _ := cmd.Output()
	if len(out) == 0 {
		return nil, fmt.Errorf("gospec-spd.exe produced no output (it needs administrator rights and the PawnIO driver)")
	}
	var res SPDResult
	if err := json.Unmarshal(bytes.TrimSpace(out), &res); err != nil {
		return nil, fmt.Errorf("parsing gospec-spd.exe output: %w", err)
	}
	for i := range res.Dimms {
		res.Dimms[i].parseProfiles()
	}
	return &res, nil
}

// LoadSPDCache reads a previously captured SPD result from the
// executable directory, if one exists.
func LoadSPDCache() *SPDResult {
	raw, err := os.ReadFile(filepath.Join(exeDir(), SPDCacheFileName))
	if err != nil {
		return nil
	}
	var res SPDResult
	if err := json.Unmarshal(raw, &res); err != nil || res.Status != "ok" {
		return nil
	}
	for i := range res.Dimms {
		res.Dimms[i].parseProfiles()
	}
	return &res
}

// SaveSPDCache stamps and writes an SPD result next to the executable.
func SaveSPDCache(res *SPDResult) error {
	res.CachedAt = time.Now().Format("2006-01-02 15:04")
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(exeDir(), SPDCacheFileName), b, 0644)
}

// MergeSPD folds SPD data into the Memory section's per-DIMM tables.
// Tables were built in SMBIOS DIMM order; SPD DIMMs are matched by
// serial number first, then by position.
func MergeSPD(s *Section, smb *SMBIOS, spd *SPDResult) {
	if spd == nil || len(spd.Dimms) == 0 || s == nil {
		return
	}
	bySerial := map[string]*SPDDimm{}
	for i := range spd.Dimms {
		if key := strings.ToUpper(strings.TrimSpace(spd.Dimms[i].SerialNumber)); key != "" {
			bySerial[key] = &spd.Dimms[i]
		}
	}
	merged := 0
	for i, d := range smb.DIMMs {
		if d.Empty || i >= len(s.Tables) {
			continue
		}
		var sd *SPDDimm
		if key := strings.ToUpper(strings.TrimSpace(d.Serial)); key != "" {
			sd = bySerial[key]
		}
		if sd == nil && i < len(spd.Dimms) {
			sd = &spd.Dimms[i]
		}
		if sd == nil || sd.Timings == nil {
			continue
		}
		merged++
		t := sd.Timings
		rows := &s.Tables[i].Rows
		maxMTs := SpeedFromTckNs(t.MinCycleTimeNs)
		clMax, ok := snapCL(ceilCycles(t.TAANs, t.MinCycleTimeNs), t.CASLatenciesSupported)
		if ok && maxMTs > 0 {
			*rows = append(*rows,
				KV{"SPD max JEDEC speed", fmt.Sprintf("%d MT/s", maxMTs)},
				KV{"SPD JEDEC timings at max speed (derived)", fmt.Sprintf("CL %d · tRCD %d · tRP %d · tRAS %d · tRC %d · tWR %d · tRFC %d",
					clMax,
					ceilCycles(t.TRCDNs, t.MinCycleTimeNs),
					ceilCycles(t.TRPNs, t.MinCycleTimeNs),
					ceilCycles(t.TRASNs, t.MinCycleTimeNs),
					ceilCycles(t.TRCNs, t.MinCycleTimeNs),
					ceilCycles(t.TWRNs, t.MinCycleTimeNs),
					ceilCycles(t.TRFCNs, t.MinCycleTimeNs))},
			)
		}
		if d.ConfiguredMTs > 0 {
			tck := 2000.0 / float64(d.ConfiguredMTs)
			need := ceilCycles(t.TAANs, tck)
			if cl, ok := snapCL(need, t.CASLatenciesSupported); ok {
				*rows = append(*rows,
					KV{fmt.Sprintf("JEDEC timings at configured %d MT/s (derived)", d.ConfiguredMTs),
						fmt.Sprintf("CL %d · tRCD %d · tRP %d · tRAS %d", cl,
							ceilCycles(t.TRCDNs, tck), ceilCycles(t.TRPNs, tck), ceilCycles(t.TRASNs, tck))},
					KV{"CAS latency at configured speed (derived)", fmt.Sprintf("≈%.1f ns (CL %d × %.3f ns clock)", float64(cl)*tck, cl, tck)},
				)
			} else {
				*rows = append(*rows, KV{fmt.Sprintf("JEDEC timings at configured %d MT/s", d.ConfiguredMTs),
					fmt.Sprintf("This stick's SPD supports CAS up to %d, but JEDEC timings at %d MT/s would need CL %d — the BIOS is not running plain JEDEC rules for this stick (XMP/EXPO profile or manual timings are in play)", maxSupported(t.CASLatenciesSupported), d.ConfiguredMTs, need)})
			}
		}
		for j, p := range sd.XMPProfiles {
			label := fmt.Sprintf("XMP profile %d (SPD)", j+1)
			val := fmt.Sprintf("rated %d MT/s", p.SpeedMTs)
			if p.Name != "" {
				val = fmt.Sprintf("%q — %s", p.Name, val)
			}
			*rows = append(*rows, KV{label, val})
		}
		if sd.EXPOProfile != nil {
			*rows = append(*rows, KV{"EXPO profile (SPD)", fmt.Sprintf("present — rated %d MT/s", sd.EXPOProfile.SpeedMTs)})
		}
		if sd.TemperatureC != nil {
			*rows = append(*rows, KV{"DIMM temperature (SPD hub, at read time)", fmt.Sprintf("%.1f °C", *sd.TemperatureC)})
		}
	}
	if merged > 0 {
		when := spd.CachedAt
		if when == "" {
			when = "this run"
		}
		s.Rows = append(s.Rows, KV{"SPD timings source", fmt.Sprintf("Read from the sticks' SPD chips by gospec-spd (PawnIO driver), %s. SPD shows what each stick is programmed with — the BIOS may apply different values, especially with XMP/EXPO or mixed kits.", when)})
	}
}

func maxSupported(list []int) int {
	m := 0
	for _, v := range list {
		if v > m {
			m = v
		}
	}
	return m
}
