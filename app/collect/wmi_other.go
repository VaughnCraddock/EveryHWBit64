//go:build !windows

package collect

type GPUDetail struct {
	Name          string
	DriverVersion string
	VideoProcessor string
	AdapterRAM    uint64
	HRes, VRes, Refresh uint32
}

func wmiVideoControllers() []GPUDetail { return nil }

func WMIVirt() (bool, bool, bool) { return false, false, false }
