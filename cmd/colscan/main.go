package main

import (
	"encoding/binary"
	"fmt"
	"strings"

	"wizoracle/internal/pe"
	"wizoracle/internal/rtti"
)

func main() {
	img, err := pe.Open("../staging/bin/WizardGraphicalClient.exe")
	if err != nil { panic(err) }
	defer img.Close()
	rd, _, err := img.SectionData(".rdata")
	if err != nil { panic(err) }
	seen := map[string]int{}
	for i := 0; i+0x18 <= len(rd); i += 8 {
		if binary.LittleEndian.Uint32(rd[i:]) != 1 { continue }
		tdRVA := binary.LittleEndian.Uint32(rd[i+0x0C:])
		td := img.ImageBase + uint64(tdRVA)
		name, err := img.ReadCString(td+0x10, 256)
		if err != nil || !strings.HasPrefix(name, ".?AV") { continue }
		seen[rtti.Unmangle(name)]++
	}
	for n, c := range seen { fmt.Printf("%4d %s\n", c, n) }
}
