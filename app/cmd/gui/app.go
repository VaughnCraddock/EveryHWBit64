package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"gospec/collect"
)

// App is the Wails service the window talks to. It caches one collected
// report per launch (collection takes a few seconds; re-collecting on
// every page switch would make the UI feel broken).
type App struct {
	mu     sync.Mutex
	report *collect.Report
}

func NewApp() *App { return &App{} }

// Version returns the app version for the header.
func (a *App) Version() string { return collect.AppVersion }

// CollectReport collects (once) and returns the full report as JSON.
func (a *App) CollectReport() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.report == nil {
		a.report = collect.Collect()
	}
	b, err := a.report.JSON()
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// RefreshReport forces a fresh collection.
func (a *App) RefreshReport() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.report = collect.Collect()
	b, err := a.report.JSON()
	return string(b), err
}

// RunBenchmarks runs the quick benchmarks and returns them as JSON,
// also attaching them to the cached report so exports include them.
func (a *App) RunBenchmarks() (string, error) {
	b := collect.RunBenchmarks(true, os.TempDir())
	a.mu.Lock()
	if a.report != nil {
		a.report.Benchmarks = b
	}
	a.mu.Unlock()
	out := fmt.Sprintf(`{"memory_latency_ns":%.1f,"memory_bandwidth_gbs":%.1f,"cpu_single_score":%.0f,"cpu_multi_score":%.0f,"disk_seq_read_mbs":%.0f,"note":%q}`,
		b.MemoryLatencyNs, b.MemoryBandwidthGBs, b.CPUSingleScore, b.CPUMultiScore, b.DiskSeqReadMBs, b.Note)
	return out, nil
}

// SaveReports writes HTML/JSON/CSV exports of the current report into
// Downloads\GoSpec-Reports and returns that folder path.
func (a *App) SaveReports() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.report == nil {
		a.report = collect.Collect()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, "Downloads", "GoSpec-Reports")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	j, err := a.report.JSON()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "gospec-report.json"), j, 0644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "gospec-report.html"), a.report.HTML(), 0644); err != nil {
		return "", err
	}
	c, err := a.report.CSV()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "gospec-report.csv"), c, 0644); err != nil {
		return "", err
	}
	return dir, nil
}
