package proc

import (
	"fmt"

	"wizoracle/internal/pe"
)

// FileReader reads the staged PE image — lets all analysis run offline
// (registrar harvesting, RTTI resolution, scanner tests).
type FileReader struct {
	Img *pe.Image
}

// OpenFile opens a PE as a Reader.
func OpenFile(path string) (*FileReader, error) {
	img, err := pe.Open(path)
	if err != nil {
		return nil, err
	}
	return &FileReader{Img: img}, nil
}

func (f *FileReader) Close() error { return f.Img.Close() }

func (f *FileReader) ReadAt(va uint64, buf []byte) error {
	b, err := f.Img.ReadVA(va, len(buf))
	if err != nil {
		return err
	}
	copy(buf, b)
	return nil
}

func (f *FileReader) ImageBase() uint64 { return f.Img.ImageBase }

func (f *FileReader) Bounds() (uint64, uint64) {
	var hi uint64
	for _, s := range f.Img.Sections {
		if v := f.Img.ImageBase + s.VirtAddr + s.VirtSize; v > hi {
			hi = v
		}
	}
	return f.Img.ImageBase, hi
}

// MemReader is a synthetic in-memory image used by unit tests.
type MemReader struct {
	Base uint64
	Buf  []byte
}

func (m *MemReader) ReadAt(va uint64, buf []byte) error {
	if va < m.Base || va+uint64(len(buf)) > m.Base+uint64(len(m.Buf)) {
		return fmt.Errorf("va 0x%x out of mem bounds", va)
	}
	copy(buf, m.Buf[va-m.Base:va-m.Base+uint64(len(buf))])
	return nil
}
func (m *MemReader) ImageBase() uint64     { return m.Base }
func (m *MemReader) Bounds() (uint64, uint64) {
	return m.Base, m.Base + uint64(len(m.Buf))
}
