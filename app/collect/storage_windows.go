//go:build windows

package collect

import (
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Physical disk enumeration via IOCTL_STORAGE_QUERY_PROPERTY on
// \\.\PhysicalDriveN - no admin needed, no WMI, works where ghw's block
// collector returns nothing on Windows.

type PhysDisk struct {
	Name     string
	Model    string
	Serial   string
	Firmware string
	Bus      string
	SizeBytes uint64
}

var busTypeNames = map[uint32]string{
	0: "Unknown", 1: "SCSI", 2: "ATAPI", 3: "ATA", 4: "1394", 5: "SSA",
	6: "Fibre Channel", 7: "USB", 8: "RAID", 9: "iSCSI", 10: "SAS",
	11: "SATA", 12: "SD", 13: "MMC", 14: "Virtual", 15: "File-backed Virtual",
	16: "Storage Spaces", 17: "NVMe", 18: "SCM", 19: "UFS",
}

const (
	ioctlStorageQueryProperty = 0x002D1400
	ioctlDiskGetLengthInfo    = 0x0007405C
	storageDeviceProperty     = 0
)

type storagePropertyQuery struct {
	PropertyID uint32
	QueryType  uint32
	Additional [1]byte
}

func descString(buf []byte, off uint32) string {
	if off == 0 || int(off) >= len(buf) {
		return ""
	}
	end := int(off)
	for end < len(buf) && buf[end] != 0 {
		end++
	}
	return strings.TrimSpace(string(buf[off:end]))
}

func PhysicalDisks() []PhysDisk {
	var out []PhysDisk
	k32 := windows.NewLazySystemDLL("kernel32.dll")
	devIo := k32.NewProc("DeviceIoControl")
	for i := 0; i < 16; i++ {
		path := fmt.Sprintf(`\\.\PhysicalDrive%d`, i)
		h, err := windows.CreateFile(windows.StringToUTF16Ptr(path), 0,
			windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
		if err != nil {
			continue
		}
		q := storagePropertyQuery{PropertyID: storageDeviceProperty, QueryType: 0}
		buf := make([]byte, 1024)
		var returned uint32
		r, _, _ := devIo.Call(uintptr(h), ioctlStorageQueryProperty,
			uintptr(unsafe.Pointer(&q)), uintptr(unsafe.Sizeof(q)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
			uintptr(unsafe.Pointer(&returned)), 0)
		if r == 0 || returned < 36 {
			windows.CloseHandle(h)
			continue
		}
		buf = buf[:returned]
		u32 := func(off int) uint32 {
			return *(*uint32)(unsafe.Pointer(&buf[off]))
		}
		// STORAGE_DEVICE_DESCRIPTOR: VendorIdOffset@12, ProductIdOffset@16,
		// ProductRevisionOffset@20, SerialNumberOffset@24, BusType VALUE@28.
		d := PhysDisk{
			Name:     fmt.Sprintf("PhysicalDrive%d", i),
			Model:    descString(buf, u32(16)),
			Firmware: descString(buf, u32(20)),
			Serial:   descString(buf, u32(24)),
			Bus:      busTypeNames[u32(28)],
		}
		if vendor := descString(buf, u32(12)); vendor != "" && d.Model == "" {
			d.Model = vendor
		} else if vendor != "" && !strings.HasPrefix(d.Model, vendor) {
			d.Model = vendor + " " + d.Model
		}
		// Capacity: DISK_GET_DRIVE_GEOMETRY_EX works without read access;
		// DiskSize (int64) sits at offset 24 of the returned structure.
		geo := make([]byte, 256)
		var ret2 uint32
		r2, _, _ := devIo.Call(uintptr(h), 0x000700A0, 0, 0,
			uintptr(unsafe.Pointer(&geo[0])), uintptr(len(geo)),
			uintptr(unsafe.Pointer(&ret2)), 0)
		if r2 != 0 && ret2 >= 32 {
			d.SizeBytes = *(*uint64)(unsafe.Pointer(&geo[24]))
		}
		windows.CloseHandle(h)
		out = append(out, d)
	}
	return out
}
