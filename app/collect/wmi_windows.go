//go:build windows

package collect

import (
	"time"

	"github.com/yusufpapurcu/wmi"
)

type VideoController struct {
	Name                          string
	DriverVersion                 string
	VideoProcessor                string
	AdapterRAM                    uint32
	CurrentHorizontalResolution   uint32
	CurrentVerticalResolution     uint32
	CurrentRefreshRate            uint32
	DriverDate                    time.Time
}

// GPUDetail is the flattened shape collect.go renders.
type GPUDetail struct {
	Name          string
	DriverVersion string
	VideoProcessor string
	AdapterRAM    uint64
	HRes, VRes, Refresh uint32
}

func wmiVideoControllers() []GPUDetail {
	var raw []VideoController
	if err := wmi.Query("SELECT Name, DriverVersion, VideoProcessor, AdapterRAM, CurrentHorizontalResolution, CurrentVerticalResolution, CurrentRefreshRate FROM Win32_VideoController", &raw); err != nil {
		return nil
	}
	out := make([]GPUDetail, 0, len(raw))
	for _, g := range raw {
		out = append(out, GPUDetail{
			Name: g.Name, DriverVersion: g.DriverVersion, VideoProcessor: g.VideoProcessor,
			AdapterRAM: uint64(g.AdapterRAM), HRes: g.CurrentHorizontalResolution,
			VRes: g.CurrentVerticalResolution, Refresh: g.CurrentRefreshRate,
		})
	}
	return out
}

type processorVirt struct {
	VirtualizationFirmwareEnabled bool
	VMMonitorModeExtensions       bool
}

// WMIVirt returns the firmware virtualization state Windows reports.
func WMIVirt() (enabled bool, extensions bool, ok bool) {
	var raw []processorVirt
	if err := wmi.Query("SELECT VirtualizationFirmwareEnabled, VMMonitorModeExtensions FROM Win32_Processor", &raw); err != nil || len(raw) == 0 {
		return false, false, false
	}
	return raw[0].VirtualizationFirmwareEnabled, raw[0].VMMonitorModeExtensions, true
}
