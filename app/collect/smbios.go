package collect

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// This file parses raw SMBIOS structure tables (the bytes Windows returns
// from GetSystemFirmwareTable for the 'RSMB' provider, after its 8-byte
// header). The parser is platform-independent so it can be unit-tested on
// synthetic fixtures anywhere; smbios_windows.go fetches the real bytes.

// SMBIOS holds the structures GoSpec uses, already decoded to strings.
type SMBIOS struct {
	BIOSVendor    string
	BIOSVersion   string
	BIOSDate      string
	SysVendor     string
	SysProduct    string
	SysVersion    string
	SysSerial     string
	SysUUID       string
	SysFamily     string
	BoardVendor   string
	BoardProduct  string
	BoardVersion  string
	BoardSerial   string
	ChassisVendor string
	ChassisType   string
	ChassisSerial string
	CPUNameSMB    string // processor version string from Type 4
	CPUMaxMHz     int
	CPUCurMHz     int
	Slots         []NamedRows // Type 9
	Ports         []NamedRows // Type 8
	DIMMs         []DIMM      // Type 17
	MemArrayMaxGB float64     // Type 16
	MemDevices    int         // Type 16
}

type DIMM struct {
	Locator       string
	Bank          string
	Manufacturer  string
	PartNumber    string
	Serial        string
	SizeGB        float64
	Type          string
	FormFactor    string
	RatedMTs      int
	ConfiguredMTs int
	ConfiguredV   float64
	DataWidth     int
	TotalWidth    int
	ECC           bool
	Empty         bool
}

var memTypeNames = map[byte]string{
	0x03: "DRAM", 0x0F: "SDRAM", 0x12: "DDR", 0x13: "DDR2", 0x18: "DDR3",
	0x1A: "DDR4", 0x22: "DDR5", 0x1B: "LPDDR", 0x1C: "LPDDR2", 0x1D: "LPDDR3",
	0x1E: "LPDDR4", 0x23: "LPDDR5", 0x09: "RAMBUS", 0x0D: "SRAM",
}

var formFactorNames = map[byte]string{
	0x03: "SIMM", 0x05: "Chip", 0x08: "Proprietary Card", 0x09: "DIMM",
	0x0C: "RIMM", 0x0D: "SO-DIMM", 0x0E: "SRIMM", 0x0F: "FB-DIMM",
}

var chassisTypeNames = map[byte]string{
	0x03: "Desktop", 0x04: "Low Profile Desktop", 0x06: "Mini Tower", 0x07: "Tower",
	0x09: "Laptop", 0x0A: "Notebook", 0x0D: "All in One", 0x17: "Rack Mount Chassis",
	0x1E: "Stick PC", 0x23: "Desktop (convertible)", 0x08: "Portable", 0x05: "Pizza Box",
}

var slotTypeNames = map[byte]string{
	0x06: "PCI", 0x07: "PCI", 0x0A: "PCI", 0x0B: "AGP", 0x0F: "PCI", 0x12: "PC Card",
	0x15: "PCI Express", 0x16: "PCI Express x1", 0x17: "PCI Express x2", 0x18: "PCI Express x4",
	0x19: "PCI Express x8", 0x1A: "PCI Express x16", 0x1B: "PCI Express Gen2", 0x1C: "PCI Express Gen2 x1",
	0x1D: "PCI Express Gen2 x2", 0x1E: "PCI Express Gen2 x4", 0x1F: "PCI Express Gen2 x8",
	0x20: "PCI Express Gen2 x16", 0x21: "PCI Express Gen3", 0x22: "PCI Express Gen3 x1",
	0x23: "PCI Express Gen3 x2", 0x24: "PCI Express Gen3 x4", 0x25: "PCI Express Gen3 x8",
	0x26: "PCI Express Gen3 x16", 0xA5: "PCI Express Gen4", 0xA6: "PCI Express Gen4 x1",
	0xA9: "PCI Express Gen4 x8", 0xAA: "PCI Express Gen4 x16", 0xB8: "PCI Express Gen5",
	0xBC: "PCI Express Gen5 x16", 0xBD: "PCI Express Gen6 x16",
	0xC4: "M.2 Socket 1-DP (Mechanical Key A)", 0xC5: "M.2 Socket 1-SD (Mechanical Key E)",
	0xC6: "M.2 Socket 2 (Mechanical Key B)", 0xC7: "M.2 Socket 3 (Mechanical Key M)",
	0x01: "Other", 0x02: "Unknown", 0x13: "Proprietary",
}

var slotUsageNames = map[byte]string{0x01: "Other", 0x02: "Unknown", 0x03: "Available", 0x04: "In use"}

var portTypeNames = map[byte]string{
	0x00: "None", 0x01: "Parallel (XT/AT)", 0x02: "Parallel (PS/2)", 0x03: "Parallel (ECP)",
	0x04: "Serial (XT/AT)", 0x05: "Serial (16450)", 0x06: "Serial (16550)", 0x07: "Serial (16550A)",
	0x08: "SCSI", 0x09: "IDE", 0x0A: "Floppy", 0x0B: "IPI", 0x0D: "1394", 0x0E: "USB",
	0x10: "PC Card (PCMCIA)", 0x11: "IR", 0x12: "HP-HIL", 0x13: "R-232", 0x14: "VGA",
	0x15: "Super Video", 0x16: "Color Display", 0x17: "USB", 0x18: "1394", 0x19: "PCMCIA Type I",
	0x1D: "PCMCIA Type III", 0x1F: "PC Card-98", 0x20: "PC Card-98", 0xFF: "Other",
	0xA0: "SATA", 0xA1: "SAS", 0xA2: "Thunderbolt",
}

// strAt returns string #idx from a structure's string set (1-based, 0 = none).
func strAt(strs []string, idx byte) string {
	if idx == 0 || int(idx) > len(strs) {
		return ""
	}
	// Some firmware strings carry padding and non-printable junk bytes;
	// keep printable ASCII only and trim.
	clean := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7E {
			return -1
		}
		return r
	}, strs[idx-1])
	return strings.TrimSpace(clean)
}

func u16(b []byte, off int) int {
	if off+2 > len(b) {
		return 0
	}
	return int(binary.LittleEndian.Uint16(b[off:]))
}
func u32(b []byte, off int) uint32 {
	if off+4 > len(b) {
		return 0
	}
	return binary.LittleEndian.Uint32(b[off:])
}
func byt(b []byte, off int) byte {
	if off >= len(b) {
		return 0
	}
	return b[off]
}

// ParseSMBIOS walks a structure table and decodes the types GoSpec uses.
func ParseSMBIOS(data []byte) (*SMBIOS, error) {
	s := &SMBIOS{}
	pos := 0
	for pos+4 <= len(data) {
		typ := data[pos]
		length := int(data[pos+1])
		if length < 4 {
			return s, fmt.Errorf("smbios: bad structure length at %d", pos)
		}
		if pos+length > len(data) {
			break
		}
		body := data[pos : pos+length]
		// String set: NUL-terminated strings, the whole set terminated by an
		// extra NUL - i.e. the set ends at the first double-NUL. A structure
		// with no strings is exactly two NUL bytes. (Consuming only one NUL
		// here desyncs every structure after the first stringless one.)
		rest := data[pos+length:]
		setLen := len(rest)
		for i := 0; i+1 < len(rest); i++ {
			if rest[i] == 0 && rest[i+1] == 0 {
				setLen = i + 2
				break
			}
		}
		var strs []string
		if setLen >= 2 {
			for _, part := range strings.Split(string(rest[:setLen-2]), "\x00") {
				strs = append(strs, part)
			}
			if len(strs) == 1 && strs[0] == "" {
				strs = nil
			}
		}
		next := pos + length + setLen

		switch typ {
		case 0: // BIOS
			s.BIOSVendor = strAt(strs, byt(body, 4))
			s.BIOSVersion = strAt(strs, byt(body, 5))
			s.BIOSDate = strAt(strs, byt(body, 8))
		case 1: // System
			s.SysVendor = strAt(strs, byt(body, 4))
			s.SysProduct = strAt(strs, byt(body, 5))
			s.SysVersion = strAt(strs, byt(body, 6))
			s.SysSerial = strAt(strs, byt(body, 7))
			if len(body) >= 24 {
				raw := body[8:24]
				s.SysUUID = fmt.Sprintf("%08x-%04x-%04x-%02x%02x-%02x%02x%02x%02x%02x%02x",
					binary.LittleEndian.Uint32(raw[0:4]), binary.LittleEndian.Uint16(raw[4:6]),
					binary.LittleEndian.Uint16(raw[6:8]), raw[8], raw[9], raw[10], raw[11], raw[12], raw[13], raw[14], raw[15])
			}
			s.SysFamily = strAt(strs, byt(body, 26))
		case 2: // Baseboard
			s.BoardVendor = strAt(strs, byt(body, 4))
			s.BoardProduct = strAt(strs, byt(body, 5))
			s.BoardVersion = strAt(strs, byt(body, 6))
			s.BoardSerial = strAt(strs, byt(body, 7))
		case 3: // Chassis
			s.ChassisVendor = strAt(strs, byt(body, 4))
			if name, ok := chassisTypeNames[byt(body, 5)&0x7F]; ok {
				s.ChassisType = name
			} else {
				s.ChassisType = fmt.Sprintf("Type %d", byt(body, 5)&0x7F)
			}
			s.ChassisSerial = strAt(strs, byt(body, 7))
		case 4: // Processor version
			if v := strAt(strs, byt(body, 16)); v != "" {
				s.CPUNameSMB = v
			}
			s.CPUMaxMHz = u16(body, 20)
			s.CPUCurMHz = u16(body, 22)
		case 8: // Port connector
			name := strAt(strs, byt(body, 6))
			if name == "" {
				name = strAt(strs, byt(body, 4))
			}
			// Note: the port-type byte in many AMI firmware templates is
			// unreliable (template leftovers), so v1 lists connector names
			// only rather than printing a type we cannot trust.
			s.Ports = append(s.Ports, NamedRows{Title: name, Rows: []KV{{"Source", "SMBIOS Type 8 connector"}}})
		case 9: // System slot
			name := strAt(strs, byt(body, 4))
			st := slotTypeNames[byt(body, 5)]
			if st == "" {
				st = fmt.Sprintf("Type 0x%02X", byt(body, 5))
			}
			s.Slots = append(s.Slots, NamedRows{Title: name, Rows: []KV{
				{"Slot type", st},
				{"Current usage", slotUsageNames[byt(body, 7)]},
			}})
		case 16: // Physical memory array
			s.MemArrayMaxGB = float64(u32(body, 7)) / 1048576.0 // KB -> GB
			s.MemDevices = u16(body, 13)
		case 17: // Memory device
			d := DIMM{}
			size := u16(body, 12)
			switch {
			case size == 0:
				d.Empty = true
			case size == 0x7FFF:
				d.SizeGB = float64(u32(body, 28)) / 1024.0 // MB -> GB
			case size&0x8000 != 0:
				d.SizeGB = float64(size&0x7FFF) / 1024.0 // value is in KB
			default:
				d.SizeGB = float64(size) / 1024.0 // value is in MB
			}
			d.DataWidth = u16(body, 10)
			d.TotalWidth = u16(body, 8)
			d.ECC = d.TotalWidth > d.DataWidth && d.DataWidth > 0
			if ff, ok := formFactorNames[byt(body, 14)]; ok {
				d.FormFactor = ff
			}
			d.Locator = strAt(strs, byt(body, 16))
			d.Bank = strAt(strs, byt(body, 17))
			if tn, ok := memTypeNames[byt(body, 18)]; ok {
				d.Type = tn
			} else {
				d.Type = fmt.Sprintf("Type 0x%02X", byt(body, 18))
			}
			d.RatedMTs = u16(body, 21)
			if d.RatedMTs == 0xFFFF && len(body) > 88 {
				d.RatedMTs = int(u32(body, 84))
			}
			d.Manufacturer = strAt(strs, byt(body, 23))
			d.Serial = strAt(strs, byt(body, 24))
			d.PartNumber = strings.TrimSpace(strAt(strs, byt(body, 26)))
			d.ConfiguredMTs = u16(body, 32)
			if d.ConfiguredMTs == 0xFFFF && len(body) > 96 {
				d.ConfiguredMTs = int(u32(body, 92))
			}
			if cv := u16(body, 38); cv > 0 {
				d.ConfiguredV = float64(cv) / 1000.0
			}
			s.DIMMs = append(s.DIMMs, d)
		case 127: // End of table
			return s, nil
		}
		pos = next
	}
	return s, nil
}
