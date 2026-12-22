package rtti

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wizoracle/internal/pe"
	"wizoracle/internal/proc"
)

const stagedExe = "../../../staging/bin/WizardGraphicalClient.exe"

// MSVC RTTI in this binary covers only third-party libs (CryptoPP, TinyXML,
// Opcode) — KI game classes use their own classDesc reflection instead, so
// the walk is verified end-to-end on a third-party class.
func TestCOLScan(t *testing.T) {
	abs, _ := filepath.Abs(stagedExe)
	if _, err := os.Stat(abs); err != nil {
		t.Skipf("staged exe not available: %v", err)
	}
	img, err := pe.Open(abs)
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	fr := &proc.FileReader{Img: img}

	rd, sec, err := img.SectionData(".rdata")
	if err != nil {
		t.Fatal(err)
	}
	base := img.ImageBase + sec.VirtAddr

	want := map[string]bool{
		"TiXmlDocument": false, "Opcode::RayCollider": false, "CryptoPP::ByteQueue": false,
	}
	found := map[string]uint64{}
	var colCount int
	for i := 0; i+0x18 <= len(rd); i += 8 {
		if binary.LittleEndian.Uint32(rd[i:]) != 1 {
			continue
		}
		tdRVA := binary.LittleEndian.Uint32(rd[i+0x0C:])
		td := img.ImageBase + uint64(tdRVA)
		name, err := img.ReadCString(td+0x10, 256)
		if err != nil || !strings.HasPrefix(name, ".?AV") {
			continue
		}
		colCount++
		un := Unmangle(name)
		for w := range want {
			if un == w {
				want[w] = true
				found[w] = base + uint64(i)
			}
		}
	}
	t.Logf("COL candidates: %d", colCount)
	if colCount < 100 {
		t.Fatalf("only %d COLs — scan pattern may be broken", colCount)
	}
	for w, has := range want {
		if !has {
			t.Errorf("third-party class %s COL not found", w)
		}
	}
	// end-to-end: vtable referencing a real COL walks back to its name
	col, ok := found["TiXmlDocument"]
	if !ok {
		col = found["Opcode::RayCollider"]
	}
	if col == 0 {
		t.Skip("no anchor COL")
	}
	var vtbl uint64
	for i := 0; i+8 <= len(rd); i += 8 {
		if binary.LittleEndian.Uint64(rd[i:]) == col {
			vtbl = base + uint64(i) + 8
			break
		}
	}
	if vtbl == 0 {
		t.Fatal("no vtable referencing anchor COL")
	}
	name, err := ClassNameFromVTable(fr, vtbl)
	if err != nil {
		t.Fatalf("ClassNameFromVTable: %v", err)
	}
	if name == "" || strings.HasPrefix(name, ".?") {
		t.Fatalf("vtable walk = %q", name)
	}
	t.Logf("end-to-end vtable 0x%x -> %q", vtbl, name)
}
