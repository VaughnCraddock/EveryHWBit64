//go:build !windows

package collect

type PhysDisk struct {
	Name      string
	Model     string
	Serial    string
	Firmware  string
	Bus       string
	SizeBytes uint64
}

func PhysicalDisks() []PhysDisk { return nil }
