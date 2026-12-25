package collect

// SPD tests run against REAL SPD dumps captured from Vaughn's
// workstation on 2026-11-10 (Micron/Crucial DDR5-6000 CL36 and
// Team Group DDR5-6000 sticks) - the same dumps the field test
// verified byte by byte.

import (
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func loadDump(t *testing.T, name string) []byte {
	t.Helper()
	s, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(s)))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 1024 {
		t.Fatalf("%s: got %d bytes, want 1024", name, len(raw))
	}
	return raw
}

func TestParseProfilesMicron(t *testing.T) {
	xmp, expo := ParseDDR5Profiles(loadDump(t, "spd_micron_6000.hex"))
	if len(xmp) != 2 {
		t.Fatalf("want 2 XMP profiles, got %d (%v)", len(xmp), xmp)
	}
	if xmp[0].Name != "6000 CL36" || xmp[0].SpeedMTs != 6000 {
		t.Errorf("profile 1 = %q %d MT/s, want \"6000 CL36\" 6000", xmp[0].Name, xmp[0].SpeedMTs)
	}
	if xmp[1].Name != "5600 CL36" || xmp[1].SpeedMTs != 5600 {
		t.Errorf("profile 2 = %q %d MT/s, want \"5600 CL36\" 5600", xmp[1].Name, xmp[1].SpeedMTs)
	}
	if expo == nil || expo.SpeedMTs != 6000 {
		t.Errorf("EXPO = %v, want present at 6000 MT/s", expo)
	}
}

func TestParseProfilesTeamGroup(t *testing.T) {
	xmp, expo := ParseDDR5Profiles(loadDump(t, "spd_teamgroup_6000.hex"))
	if len(xmp) != 2 {
		t.Fatalf("want 2 XMP profiles, got %d (%v)", len(xmp), xmp)
	}
	if xmp[0].Name != "TG-5600-36-36-76" || xmp[0].SpeedMTs != 5600 {
		t.Errorf("profile 1 = %q %d MT/s", xmp[0].Name, xmp[0].SpeedMTs)
	}
	if xmp[1].Name != "TG-5200-42-42-84" || xmp[1].SpeedMTs != 5200 {
		t.Errorf("profile 2 = %q %d MT/s", xmp[1].Name, xmp[1].SpeedMTs)
	}
	if expo == nil || expo.SpeedMTs != 5600 {
		t.Errorf("EXPO = %v, want present at 5600 MT/s", expo)
	}
}

func TestParseProfilesRejectsNonSPD(t *testing.T) {
	xmp, expo := ParseDDR5Profiles(make([]byte, 1024))
	if xmp != nil || expo != nil {
		t.Errorf("zero dump should yield no profiles, got %v / %v", xmp, expo)
	}
}

// The exact JEDEC numbers the toolkit read from Vaughn's sticks.
func micronTimings() *SPDTimings {
	return &SPDTimings{
		MinCycleTimeNs: 0.357, MaxCycleTimeNs: 1.01,
		CASLatenciesSupported: []int{22, 26, 28, 30, 32, 36, 40, 42, 46, 50},
		TAANs:                 16.0, TRCDNs: 16.0, TRPNs: 16.0, TRASNs: 32.0, TRCNs: 48.0, TWRNs: 30.0, TRFCNs: 295,
	}
}

func teamGroupTimings() *SPDTimings {
	return &SPDTimings{
		MinCycleTimeNs: 0.416, MaxCycleTimeNs: 1.0,
		CASLatenciesSupported: []int{22, 24, 26, 28, 30, 32, 34, 36, 38, 40},
		TAANs:                 16.64, TRCDNs: 16.64, TRPNs: 16.64, TRASNs: 32.0, TRCNs: 48.64, TWRNs: 30.0, TRFCNs: 295,
	}
}

func TestDerivedCycles(t *testing.T) {
	if got := SpeedFromTckNs(0.357); got != 5600 {
		t.Errorf("Micron max JEDEC = %d, want 5600", got)
	}
	if got := SpeedFromTckNs(0.416); got != 4800 {
		t.Errorf("Team Group max JEDEC = %d, want 4800", got)
	}
	// Micron at the configured 5200 MT/s: tAA 16 ns / 0.3846 ns = 41.6 -> CL 42.
	tck5200 := 2000.0 / 5200
	if cl, ok := snapCL(ceilCycles(16.0, tck5200), micronTimings().CASLatenciesSupported); !ok || cl != 42 {
		t.Errorf("Micron CL at 5200 = %d/%v, want 42/true", cl, ok)
	}
	// Team Group at 5200 would need CL 44, above its supported max 40:
	// snapCL must refuse so the UI can say JEDEC rules do not apply.
	if _, ok := snapCL(ceilCycles(16.64, tck5200), teamGroupTimings().CASLatenciesSupported); ok {
		t.Error("Team Group CL at 5200 should NOT snap within its supported list")
	}
}

func TestMergeSPDMatchesBySerial(t *testing.T) {
	// SMBIOS order deliberately scrambled vs SPD order: serial match
	// must put each stick's timings on the right table.
	smb := &SMBIOS{DIMMs: []DIMM{
		{Locator: "DIMM B1", Serial: "01047BCF", ConfiguredMTs: 5200},
		{Locator: "DIMM A1", Serial: "EB2CB088", ConfiguredMTs: 5200},
	}}
	sec := Section{Title: "Memory", Tables: []NamedRows{
		{Title: "DIMM B1", Rows: []KV{{"Serial", "01047BCF"}}},
		{Title: "DIMM A1", Rows: []KV{{"Serial", "EB2CB088"}}},
	}}
	spd := &SPDResult{Status: "ok", Driver: "PawnIO", CachedAt: "test", Dimms: []SPDDimm{
		{SerialNumber: "EB2CB088", PartNumber: "CP16G60C36U5W.M8D3", Timings: micronTimings()},
		{SerialNumber: "01047BCF", PartNumber: "UD5-6000", Timings: teamGroupTimings()},
	}}
	MergeSPD(&sec, smb, spd)
	joined := func(tbl int) string {
		var parts []string
		for _, r := range sec.Tables[tbl].Rows {
			parts = append(parts, r.Field+"="+r.Value)
		}
		return strings.Join(parts, " | ")
	}
	if got := joined(1); !strings.Contains(got, "CL 42") || !strings.Contains(got, "5600 MT/s") {
		t.Errorf("Micron table wrong: %s", got)
	}
	if got := joined(0); !strings.Contains(got, "not running plain JEDEC rules") {
		t.Errorf("Team Group table should carry the JEDEC-cannot-cover note: %s", got)
	}
	if len(sec.Rows) != 1 || sec.Rows[0].Field != "SPD timings source" {
		t.Errorf("section source row missing: %v", sec.Rows)
	}
}
