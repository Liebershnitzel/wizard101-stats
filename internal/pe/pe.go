// Package pe provides VA<->file-offset mapping for the WizardGraphicalClient.exe
// PE image, plus section lookup. Built on stdlib debug/pe.
package pe

import (
	"debug/pe"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
)

// Section is a mapped PE section.
type Section struct {
	Name       string
	VirtAddr   uint64 // RVA
	VirtSize   uint64
	RawOffset  uint64 // file offset of raw data
	RawSize    uint64
	Executable bool
	Writable   bool
}

// Image describes the mapped PE.
type Image struct {
	File      *os.File
	ImageBase uint64
	Sections  []Section
}

// Open parses a PE file.
func Open(path string) (*Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	pf, err := pe.NewFile(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("pe parse: %w", err)
	}
	img := &Image{File: f}
	if oh, ok := pf.OptionalHeader.(*pe.OptionalHeader64); ok {
		img.ImageBase = uint64(oh.ImageBase)
	} else {
		f.Close()
		return nil, errors.New("expected PE32+ (x64) image")
	}
	for _, s := range pf.Sections {
		img.Sections = append(img.Sections, Section{
			Name:       s.Name,
			VirtAddr:   uint64(s.VirtualAddress),
			VirtSize:   uint64(s.VirtualSize),
			RawOffset:  uint64(s.Offset),
			RawSize:    uint64(s.Size),
			Executable: s.Characteristics&0x20000000 != 0,
			Writable:   s.Characteristics&0x80000000 != 0,
		})
	}
	sort.Slice(img.Sections, func(i, j int) bool { return img.Sections[i].VirtAddr < img.Sections[j].VirtAddr })
	return img, nil
}

func (img *Image) Close() error { return img.File.Close() }

// SectionContaining returns the section whose *virtual* range contains rva.
func (img *Image) SectionContaining(rva uint64) *Section {
	for i := range img.Sections {
		s := &img.Sections[i]
		if rva >= s.VirtAddr && rva < s.VirtAddr+s.VirtSize {
			return s
		}
	}
	return nil
}

// VAToFileOff maps a virtual address to a file offset.
func (img *Image) VAToFileOff(va uint64) (uint64, error) {
	if va < img.ImageBase {
		return 0, fmt.Errorf("va 0x%x below imagebase 0x%x", va, img.ImageBase)
	}
	rva := va - img.ImageBase
	s := img.SectionContaining(rva)
	if s == nil {
		return 0, fmt.Errorf("va 0x%x (rva 0x%x) in no section", va, rva)
	}
	off := rva - s.VirtAddr
	if off >= s.RawSize {
		return 0, fmt.Errorf("va 0x%x maps past raw data of %s", va, s.Name)
	}
	return s.RawOffset + off, nil
}

// FileOffToVA maps a file offset to a VA.
func (img *Image) FileOffToVA(off uint64) (uint64, bool) {
	for i := range img.Sections {
		s := &img.Sections[i]
		if off >= s.RawOffset && off < s.RawOffset+s.RawSize {
			return img.ImageBase + s.VirtAddr + (off - s.RawOffset), true
		}
	}
	return 0, false
}

// ReadVA reads raw bytes from the file at a virtual address.
func (img *Image) ReadVA(va uint64, n int) ([]byte, error) {
	off, err := img.VAToFileOff(va)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, n)
	if _, err := img.File.ReadAt(buf, int64(off)); err != nil {
		return nil, fmt.Errorf("read va 0x%x: %w", va, err)
	}
	return buf, nil
}

// ReadCString reads a NUL-terminated string at va.
func (img *Image) ReadCString(va uint64, max int) (string, error) {
	buf := make([]byte, 1, 64)
	off, err := img.VAToFileOff(va)
	if err != nil {
		return "", err
	}
	var out []byte
	for len(out) < max {
		if _, err := img.File.ReadAt(buf[:1], int64(off)+int64(len(out))); err != nil {
			if err == io.EOF {
				break
			}
			return "", err
		}
		if buf[0] == 0 {
			break
		}
		out = append(out, buf[0])
	}
	return string(out), nil
}

// SectionData returns the raw bytes of a named section.
func (img *Image) SectionData(name string) ([]byte, Section, error) {
	for _, s := range img.Sections {
		if s.Name == name {
			buf := make([]byte, s.RawSize)
			if _, err := img.File.ReadAt(buf, int64(s.RawOffset)); err != nil {
				return nil, s, err
			}
			return buf, s, nil
		}
	}
	return nil, Section{}, fmt.Errorf("section %s not found", name)
}
