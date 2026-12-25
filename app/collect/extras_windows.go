//go:build windows

package collect

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

// PlatformExtras returns Windows details that are simplest to read from the
// registry: the friendly OS edition/version and the Secure Boot state.
func PlatformExtras() map[string]string {
	out := map[string]string{}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetStringValue("ProductName"); err == nil {
			out["os_product"] = v
		}
		if v, _, err := k.GetStringValue("DisplayVersion"); err == nil {
			out["os_display_version"] = v
		}
		if v, _, err := k.GetStringValue("CurrentBuildNumber"); err == nil {
			ubr, _, _ := k.GetIntegerValue("UBR")
			out["os_build"] = fmt.Sprintf("%s.%d", v, ubr)
		}
		if v, _, err := k.GetStringValue("EditionID"); err == nil {
			out["os_edition"] = v
		}
	}
	if k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\SecureBoot\State`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("UEFISecureBootEnabled"); err == nil {
			if v == 1 {
				out["secure_boot"] = "Enabled"
			} else {
				out["secure_boot"] = "Disabled"
			}
		}
	}
	return out
}

// GPUDetailsRegistry enumerates display-class registry keys - a reliable
// source for GPU name, driver version and REAL VRAM size
// (HardwareInformation.qwMemorySize), unlike WMI's 4 GB-capped AdapterRAM.
func GPUDetailsRegistry() []GPUDetail {
	var out []GPUDetail
	base, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`,
		registry.READ)
	if err != nil {
		return nil
	}
	defer base.Close()
	// ReadSubKeyNames returns io.EOF alongside the names when the buffer
	// fills exactly - the names are still valid, so only bail when empty.
	subs, _ := base.ReadSubKeyNames(64)
	seen := map[string]bool{}
	for _, sub := range subs {
		k, err := registry.OpenKey(registry.LOCAL_MACHINE,
			`SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}\`+sub,
			registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		name, _, errN := k.GetStringValue("DriverDesc")
		ver, _, _ := k.GetStringValue("DriverVersion")
		memsz, _, _ := k.GetIntegerValue("HardwareInformation.qwMemorySize")
		k.Close()
		if errN != nil || name == "" {
			continue
		}
		if key := name + "|" + ver; seen[key] {
			continue
		} else {
			seen[key] = true
		}
		out = append(out, GPUDetail{Name: name, DriverVersion: ver, AdapterRAM: memsz})
	}
	return out
}
