//go:build !windows

package collect

// PlatformExtras has no non-Windows implementation in v1.
func PlatformExtras() map[string]string { return map[string]string{} }

func GPUDetailsRegistry() []GPUDetail { return nil }
