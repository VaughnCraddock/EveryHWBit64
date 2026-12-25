package collect

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// JSON returns the report as indented JSON.
func (r *Report) JSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// CSV returns one row per field: section, record, field, value.
func (r *Report) CSV() ([]byte, error) {
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{"section", "record", "field", "value"})
	for _, sec := range r.Sections {
		for _, row := range sec.Rows {
			_ = w.Write([]string{sec.Title, "", row.Field, row.Value})
		}
		for _, t := range sec.Tables {
			for _, row := range t.Rows {
				_ = w.Write([]string{sec.Title, t.Title, row.Field, row.Value})
			}
		}
	}
	if r.Benchmarks != nil {
		b := r.Benchmarks
		_ = w.Write([]string{"Benchmarks", "", "Memory latency (ns)", fmt.Sprintf("%.1f", b.MemoryLatencyNs)})
		_ = w.Write([]string{"Benchmarks", "", "Memory bandwidth (GB/s)", fmt.Sprintf("%.1f", b.MemoryBandwidthGBs)})
		_ = w.Write([]string{"Benchmarks", "", "CPU single (MB/s hashed)", fmt.Sprintf("%.0f", b.CPUSingleScore)})
		_ = w.Write([]string{"Benchmarks", "", "CPU multi (MB/s hashed)", fmt.Sprintf("%.0f", b.CPUMultiScore)})
		if b.DiskSeqReadMBs > 0 {
			_ = w.Write([]string{"Benchmarks", "", "Disk sequential read (MB/s)", fmt.Sprintf("%.0f", b.DiskSeqReadMBs)})
		}
	}
	w.Flush()
	return []byte(sb.String()), w.Error()
}

// HTML returns a standalone, printable report page.
func (r *Report) HTML() []byte {
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>GoSpec Report - " +
		html.EscapeString(r.Computer) + "</title><style>" +
		"body{font-family:Segoe UI,Arial,sans-serif;margin:2em;color:#111}" +
		"h1{font-size:1.4em}h2{margin-top:1.6em;border-bottom:2px solid #0067C0;padding-bottom:.2em}" +
		"h3{margin-bottom:.3em;color:#0067C0}table{border-collapse:collapse;min-width:480px}" +
		"td{border:1px solid #ddd;padding:4px 10px}td:first-child{font-weight:600;background:#f5f7fa;width:220px}" +
		"pre{background:#f5f7fa;padding:1em;white-space:pre-wrap}.warn{color:#a00}</style></head><body>")
	sb.WriteString("<h1>GoSpec v" + html.EscapeString(r.AppVersion) + " System Report</h1>")
	sb.WriteString("<p>Computer: <b>" + html.EscapeString(r.Computer) + "</b> &middot; Collected: " + html.EscapeString(r.CollectedAt) + "</p>")
	sb.WriteString("<h2>Summary</h2><pre>" + html.EscapeString(r.Summary) + "</pre>")
	for _, sec := range r.Sections {
		sb.WriteString("<h2>" + html.EscapeString(sec.Title) + "</h2>")
		if len(sec.Rows) > 0 {
			sb.WriteString("<table>")
			for _, row := range sec.Rows {
				sb.WriteString("<tr><td>" + html.EscapeString(row.Field) + "</td><td>" + html.EscapeString(row.Value) + "</td></tr>")
			}
			sb.WriteString("</table>")
		}
		for _, t := range sec.Tables {
			sb.WriteString("<h3>" + html.EscapeString(t.Title) + "</h3><table>")
			for _, row := range t.Rows {
				sb.WriteString("<tr><td>" + html.EscapeString(row.Field) + "</td><td>" + html.EscapeString(row.Value) + "</td></tr>")
			}
			sb.WriteString("</table>")
		}
	}
	if r.Benchmarks != nil {
		b := r.Benchmarks
		sb.WriteString("<h2>Benchmarks</h2><table>")
		fmt.Fprintf(&sb, "<tr><td>Memory latency (measured)</td><td>%.1f ns</td></tr>", b.MemoryLatencyNs)
		fmt.Fprintf(&sb, "<tr><td>Memory bandwidth (measured)</td><td>%.1f GB/s</td></tr>", b.MemoryBandwidthGBs)
		fmt.Fprintf(&sb, "<tr><td>CPU single-thread</td><td>%.0f MB/s hashed</td></tr>", b.CPUSingleScore)
		fmt.Fprintf(&sb, "<tr><td>CPU multi-thread</td><td>%.0f MB/s hashed</td></tr>", b.CPUMultiScore)
		if b.DiskSeqReadMBs > 0 {
			fmt.Fprintf(&sb, "<tr><td>Disk sequential read</td><td>%.0f MB/s</td></tr>", b.DiskSeqReadMBs)
		}
		sb.WriteString("</table><p>" + html.EscapeString(b.Note) + "</p>")
	}
	if len(r.Warnings) > 0 {
		sb.WriteString("<h2>Warnings</h2>")
		for _, w := range r.Warnings {
			sb.WriteString("<p class=\"warn\">" + html.EscapeString(w) + "</p>")
		}
	}
	sb.WriteString("</body></html>")
	return []byte(sb.String())
}
