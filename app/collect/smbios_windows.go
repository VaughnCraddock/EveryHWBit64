//go:build windows

package collect

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32               = windows.NewLazySystemDLL("kernel32.dll")
	procGetFirmwareTable   = kernel32.NewProc("GetSystemFirmwareTable")
	rsmbProviderSignature  = uint32(0x52534D42) // 'RSMB'
)

// RawSMBIOS fetches the system's raw SMBIOS table from firmware and parses it.
func RawSMBIOS() (*SMBIOS, error) {
	size, _, err := procGetFirmwareTable.Call(uintptr(rsmbProviderSignature), 0, 0, 0)
	if size == 0 {
		return nil, fmt.Errorf("GetSystemFirmwareTable size query: %v", err)
	}
	buf := make([]byte, size)
	n, _, err := procGetFirmwareTable.Call(uintptr(rsmbProviderSignature), 0,
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return nil, fmt.Errorf("GetSystemFirmwareTable read: %v", err)
	}
	buf = buf[:n]
	if len(buf) < 8 {
		return nil, fmt.Errorf("SMBIOS response too short (%d bytes)", len(buf))
	}
	// RawSMBIOSData header: method, major, minor, revision (4 bytes) + length (4).
	return ParseSMBIOS(buf[8:])
}
