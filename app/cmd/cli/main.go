// gospec-cli is GoSpec's console companion: it runs the same collectors as
// the GUI and is used for headless collection and for the full self-test
// (every collector + every benchmark + every export) over SSH or in scripts.
//
// Usage:
//
//	gospec-cli collect [-out report.json]
//	gospec-cli report  [-dir folder]        (writes .html/.json/.csv)
//	gospec-cli spd                          (reads DIMM SPD data via the
//	                                         gospec-spd.exe sidecar; needs
//	                                         admin + PawnIO; caches the
//	                                         result next to the executables)
//	gospec-cli selftest [-dir folder]       (collect + benchmarks + exports
//	                                         + verdict JSON; exit 1 on failure)
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gospec/collect"
)

type check struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail"`
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("usage: gospec-cli collect|report|spd|selftest [-out file] [-dir folder]")
		os.Exit(2)
	}
	dir := "."
	out := ""
	for i := 2; i < len(os.Args); i++ {
		if os.Args[i] == "-dir" && i+1 < len(os.Args) {
			dir = os.Args[i+1]
			i++
		}
		if os.Args[i] == "-out" && i+1 < len(os.Args) {
			out = os.Args[i+1]
			i++
		}
	}

	switch os.Args[1] {
	case "collect":
		r := collect.Collect()
		b, _ := r.JSON()
		if out == "" {
			fmt.Println(string(b))
			return
		}
		if err := os.WriteFile(out, b, 0644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("wrote", out)
	case "report":
		r := collect.Collect()
		if err := writeExports(r, dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println(r.Summary)
	case "spd":
		os.Exit(spd())
	case "selftest":
		os.Exit(selftest(dir))
	default:
		fmt.Fprintln(os.Stderr, "unknown command:", os.Args[1])
		os.Exit(2)
	}
}

func writeExports(r *collect.Report, dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	j, err := r.JSON()
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "gospec-report.json"), j, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "gospec-report.html"), r.HTML(), 0644); err != nil {
		return err
	}
	c, err := r.CSV()
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "gospec-report.csv"), c, 0644)
}

// spd runs the gospec-spd.exe sidecar (PawnIO + SMBus, needs an
// elevated shell), prints what it found, and caches the result next to
// the executables so the GUI and reports pick the timings up.
func spd() int {
	res, err := collect.RunSPDSidecar()
	if err != nil {
		fmt.Fprintln(os.Stderr, "SPD read failed:", err)
		return 1
	}
	if res.Status != "ok" {
		fmt.Fprintf(os.Stderr, "SPD read unavailable (%s): %s\n", res.Status, res.Detail)
		return 1
	}
	for _, d := range res.Dimms {
		fmt.Printf("DIMM %d (%s): %s %s, %.0f GB", d.SlotIndex, d.SMBusAddress, d.ModuleManufacturer, d.PartNumber, d.CapacityGB)
		if d.Timings != nil {
			fmt.Printf(", max JEDEC %d MT/s", collect.SpeedFromTckNs(d.Timings.MinCycleTimeNs))
		}
		if len(d.XMPProfiles) > 0 {
			fmt.Printf(", XMP %q", d.XMPProfiles[0].Name)
		}
		if d.EXPOProfile != nil {
			fmt.Print(", EXPO present")
		}
		fmt.Println()
	}
	if err := collect.SaveSPDCache(res); err != nil {
		fmt.Fprintln(os.Stderr, "SPD read OK but caching failed:", err)
		return 1
	}
	fmt.Printf("SPD: %d DIMMs read via %s; cached to %s\n", len(res.Dimms), res.Driver, collect.SPDCacheFileName)
	return 0
}

func selftest(dir string) int {
	var checks []check
	add := func(name string, pass bool, detail string) {
		checks = append(checks, check{name, pass, detail})
		fmt.Printf("[%s] %s - %s\n", map[bool]string{true: "PASS", false: "FAIL"}[pass], name, detail)
	}

	r := collect.Collect()
	add("collect", len(r.Sections) >= 7, fmt.Sprintf("%d sections", len(r.Sections)))

	find := func(secTitle, field string) string {
		for _, s := range r.Sections {
			if s.Title == secTitle {
				for _, row := range s.Rows {
					if row.Field == field {
						return row.Value
					}
				}
			}
		}
		return ""
	}
	cpuName := find("CPU", "Processor")
	add("cpu_name", cpuName != "" && cpuName != collect.NR, cpuName)
	cores := find("CPU", "Physical cores")
	add("cpu_cores", cores != "" && cores != collect.NR, cores+" cores")
	board := find("Motherboard & BIOS", "Motherboard model")
	add("motherboard", board != "" && board != collect.NR, board)

	dimmCount := 0
	for _, s := range r.Sections {
		if s.Title == "Memory" {
			dimmCount = len(s.Tables)
		}
	}
	add("memory_dimms", dimmCount > 0, fmt.Sprintf("%d DIMM records", dimmCount))

	// SPD check (v1.1): live sidecar read. Needs elevation + PawnIO;
	// the field-test runs selftest from an elevated task.
	if spdRes, err := collect.RunSPDSidecar(); err != nil {
		add("spd_timings", false, err.Error())
	} else if spdRes.Status != "ok" {
		add("spd_timings", false, spdRes.Status+": "+spdRes.Detail)
	} else {
		withTimings := 0
		for _, d := range spdRes.Dimms {
			if d.Timings != nil {
				withTimings++
			}
		}
		okSPD := withTimings > 0
		detail := fmt.Sprintf("%d DIMMs via %s, %d with JEDEC timings", len(spdRes.Dimms), spdRes.Driver, withTimings)
		if okSPD {
			// Cache it so the report generated below carries the timings.
			_ = collect.SaveSPDCache(spdRes)
			r = collect.Collect()
		}
		add("spd_timings", okSPD, detail)
	}

	add("summary", strings.Contains(r.Summary, "GoSpec"), "summary generated")

	b := collect.RunBenchmarks(true, dir)
	r.Benchmarks = b
	add("bench_memory_latency", b.MemoryLatencyNs > 20 && b.MemoryLatencyNs < 300, fmt.Sprintf("%.1f ns", b.MemoryLatencyNs))
	add("bench_memory_bandwidth", b.MemoryBandwidthGBs > 2 && b.MemoryBandwidthGBs < 300, fmt.Sprintf("%.1f GB/s", b.MemoryBandwidthGBs))
	add("bench_cpu", b.CPUSingleScore > 50 && b.CPUMultiScore > b.CPUSingleScore, fmt.Sprintf("single %.0f / multi %.0f MB/s", b.CPUSingleScore, b.CPUMultiScore))
	add("bench_disk_read", b.DiskSeqReadMBs > 20, fmt.Sprintf("%.0f MB/s", b.DiskSeqReadMBs))

	if err := writeExports(r, dir); err != nil {
		add("exports", false, err.Error())
	} else {
		ok := true
		detail := ""
		for _, f := range []string{"gospec-report.json", "gospec-report.html", "gospec-report.csv"} {
			st, err := os.Stat(filepath.Join(dir, f))
			if err != nil || st.Size() < 200 {
				ok = false
				detail += f + " missing/small; "
			}
		}
		// JSON must round-trip.
		raw, _ := os.ReadFile(filepath.Join(dir, "gospec-report.json"))
		var back collect.Report
		if err := json.Unmarshal(raw, &back); err != nil {
			ok = false
			detail += "json round-trip: " + err.Error()
		}
		add("exports", ok, strings.TrimSpace(detail)+" html/json/csv written")
	}

	pass := true
	for _, c := range checks {
		if !c.Pass {
			pass = false
		}
	}
	verdict := map[string]any{"app_version": collect.AppVersion, "computer": r.Computer, "all_pass": pass, "checks": checks, "warnings": r.Warnings, "summary": r.Summary}
	vb, _ := json.MarshalIndent(verdict, "", "  ")
	_ = os.WriteFile(filepath.Join(dir, "gospec-selftest.json"), vb, 0644)
	fmt.Println("SELFTEST:", map[bool]string{true: "ALL PASS", false: "FAILURES PRESENT"}[pass])
	if !pass {
		return 1
	}
	return 0
}
