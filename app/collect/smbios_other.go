//go:build !windows

package collect

import "errors"

// RawSMBIOS is only implemented on Windows in v1 (the target platform).
func RawSMBIOS() (*SMBIOS, error) {
	return nil, errors.New("SMBIOS firmware table reading is Windows-only in GoSpec v1")
}
