package collect

import (
	"encoding/binary"
	"testing"
)

// buildStruct constructs one SMBIOS structure + its string set for fixtures.
func buildStruct(typ byte, formatted []byte, strs ...string) []byte {
	out := []byte{typ, byte(len(formatted))}
	out = append(out, formatted[2:]...) // formatted includes type+len placeholder
	for _, s := range strs {
		out = append(out, []byte(s)...)
		out = append(out, 0)
	}
	out = append(out, 0)
	return out
}

func TestParseSMBIOSFixture(t *testing.T) {
	// Type 2 baseboard: handle(2) + 5 string-index bytes at offsets 4..8.
	boardFmt := make([]byte, 15)
	boardFmt[4], boardFmt[5], boardFmt[6], boardFmt[7] = 1, 2, 3, 4
	board := buildStruct(2, boardFmt, "MSI", "PRO B760-VC WIFI", "1.0", "SN123")

	// Type 17 DIMM: 40-byte formatted area.
	dimmFmt := make([]byte, 40)
	binary.LittleEndian.PutUint16(dimmFmt[8:], 64)    // total width 64
	binary.LittleEndian.PutUint16(dimmFmt[10:], 64)   // data width 64
	binary.LittleEndian.PutUint16(dimmFmt[12:], 16384) // 16384 MB = 16 GB
	dimmFmt[14] = 0x08                                 // DIMM
	dimmFmt[16] = 1                                    // locator
	dimmFmt[17] = 2                                    // bank
	dimmFmt[18] = 0x22                                 // DDR5
	binary.LittleEndian.PutUint16(dimmFmt[21:], 5600)  // rated MT/s
	dimmFmt[23] = 3                                    // manufacturer
	dimmFmt[24] = 4                                    // serial
	dimmFmt[26] = 5                                    // part number
	binary.LittleEndian.PutUint16(dimmFmt[32:], 5600)  // configured MT/s
	binary.LittleEndian.PutUint16(dimmFmt[38:], 1100)  // 1.10 V
	dimm := buildStruct(17, dimmFmt, "DIMM 1", "BANK 0", "Kingston", "SER999", "KF556C40-32")

	end := []byte{127, 4, 0, 0, 0, 0}
	table := append(append(board, dimm...), end...)

	s, err := ParseSMBIOS(table)
	if err != nil {
		t.Fatal(err)
	}
	if s.BoardProduct != "PRO B760-VC WIFI" {
		t.Fatalf("board product = %q", s.BoardProduct)
	}
	if len(s.DIMMs) != 1 {
		t.Fatalf("dimms = %d", len(s.DIMMs))
	}
	d := s.DIMMs[0]
	if d.SizeGB != 16 || d.Type != "DDR5" || d.RatedMTs != 5600 || d.ConfiguredMTs != 5600 {
		t.Fatalf("dimm decoded wrong: %+v", d)
	}
	if d.PartNumber != "KF556C40-32" || d.Manufacturer != "Kingston" {
		t.Fatalf("dimm strings wrong: %+v", d)
	}
	if d.ConfiguredV != 1.1 {
		t.Fatalf("voltage = %v", d.ConfiguredV)
	}
}

func TestCleanPlaceholder(t *testing.T) {
	if Clean("") != NR {
		t.Fatal("empty should be NR")
	}
	if got := Clean("To Be Filled By O.E.M."); got == "To Be Filled By O.E.M." {
		t.Fatal("placeholder must be flagged")
	}
	if Clean("MSI") != "MSI" {
		t.Fatal("real value must pass through")
	}
}

func TestParseSMBIOSStringlessStructure(t *testing.T) {
	// A structure with NO strings occupies exactly two NUL bytes after its
	// formatted area; the parser must stay aligned for what follows it.
	typ5 := []byte{5, 4, 0, 0, 0, 0} // type, len, handle, then "\0\0"
	boardFmt := make([]byte, 15)
	boardFmt[4], boardFmt[5], boardFmt[6], boardFmt[7] = 1, 2, 3, 4
	board := buildStruct(2, boardFmt, "MSI", "PRO B760-VC WIFI", "1.0", "SN123")
	end := []byte{127, 4, 0, 0, 0, 0}
	table := append(append(typ5, board...), end...)
	s, err := ParseSMBIOS(table)
	if err != nil {
		t.Fatal(err)
	}
	if s.BoardProduct != "PRO B760-VC WIFI" {
		t.Fatalf("parser desynced after stringless structure: board = %q", s.BoardProduct)
	}
}
