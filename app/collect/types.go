// Package collect gathers hardware and OS information for GoSpec from
// documented Windows interfaces (SMBIOS firmware tables, CPUID, PCI, WMI,
// performance counters) and open-source Go libraries. Every collector is
// best-effort: a field the system does not report comes back as the honest
// string "Not reported by this system" (NR), never blank or guessed.
package collect

const NR = "Not reported by this system"

// PlaceholderStrings are SMBIOS values some OEMs leave in firmware instead of
// real data. They are flagged, never presented as fact.
var PlaceholderStrings = []string{
	"To Be Filled By O.E.M.", "To be filled by O.E.M.", "Default string",
	"System Product Name", "System manufacturer", "System Version",
	"Serial Number", "None", "N/A", "O.E.M.", "Not Applicable",
	"Not Specified", "To Be Determined", "OEM", "unknown", "Unknown",
}

// Clean returns the value, or NR if empty. Placeholder values are returned
// with a " (placeholder in firmware)" suffix so the UI can warn honestly.
func Clean(s string) string {
	if s == "" {
		return NR
	}
	for _, p := range PlaceholderStrings {
		if s == p {
			return s + " (placeholder in firmware)"
		}
	}
	return s
}

type KV struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

type Section struct {
	Title string `json:"title"`
	Rows  []KV   `json:"rows"`
	// Tables are multi-record groups within a section (one per DIMM, disk…)
	// each rendered as its own titled row block.
	Tables []NamedRows `json:"tables,omitempty"`
}

type NamedRows struct {
	Title string `json:"title"`
	Rows  []KV   `json:"rows"`
}

type Benchmarks struct {
	MemoryLatencyNs   float64 `json:"memory_latency_ns"`
	MemoryBandwidthGBs float64 `json:"memory_bandwidth_gbs"`
	CPUSingleScore    float64 `json:"cpu_single_score"`
	CPUMultiScore     float64 `json:"cpu_multi_score"`
	DiskSeqReadMBs    float64 `json:"disk_seq_read_mbs,omitempty"`
	Note              string  `json:"note"`
}

type Report struct {
	AppVersion string            `json:"app_version"`
	CollectedAt string           `json:"collected_at"`
	Computer   string            `json:"computer"`
	Sections   []Section         `json:"sections"`
	Benchmarks *Benchmarks       `json:"benchmarks,omitempty"`
	Warnings   []string          `json:"warnings,omitempty"`
	Summary    string            `json:"summary"`
}
