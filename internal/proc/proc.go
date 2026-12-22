// Package proc abstracts reading the client image. Two sources implement the
// same interface: FileReader (the staged .exe on disk — used for offline
// analysis/tests) and ProcessReader (live WizardGraphicalClient.exe on
// Windows — read-only OpenProcess+RPM).
package proc

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

// ErrUnsupported is returned by platform stubs.
var ErrUnsupported = errors.New("operation unsupported on this platform")

// Reader is the minimal address space interface used by all analysis code.
type Reader interface {
	// ReadAt reads len(buf) bytes at virtual address va.
	ReadAt(va uint64, buf []byte) error
	// ImageBase returns the preferred base used for VA math.
	ImageBase() uint64
	// Bounds returns (low, high) virtual addresses covered by this source.
	Bounds() (uint64, uint64)
}

// ReadBytes reads n bytes at va.
func ReadBytes(r Reader, va uint64, n int) ([]byte, error) {
	buf := make([]byte, n)
	if err := r.ReadAt(va, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// U8 reads a byte.
func U8(r Reader, va uint64) (uint8, error) {
	var b [1]byte
	err := r.ReadAt(va, b[:])
	return b[0], err
}

// U16 reads a little-endian uint16.
func U16(r Reader, va uint64) (uint16, error) {
	var b [2]byte
	err := r.ReadAt(va, b[:])
	return binary.LittleEndian.Uint16(b[:]), err
}

// U32 reads a little-endian uint32.
func U32(r Reader, va uint64) (uint32, error) {
	var b [4]byte
	err := r.ReadAt(va, b[:])
	return binary.LittleEndian.Uint32(b[:]), err
}

// U64 reads a little-endian uint64.
func U64(r Reader, va uint64) (uint64, error) {
	var b [8]byte
	err := r.ReadAt(va, b[:])
	return binary.LittleEndian.Uint64(b[:]), err
}

// F32 reads a little-endian float32.
func F32(r Reader, va uint64) (float32, error) {
	u, err := U32(r, va)
	return float32FromBits(u), err
}

// F64 reads a little-endian float64.
func F64(r Reader, va uint64) (float64, error) {
	u, err := U64(r, va)
	return float64FromBits(u), err
}

func float32FromBits(u uint32) float32 {
	return math.Float32frombits(u)
}

func float64FromBits(u uint64) float64 {
	return math.Float64frombits(u)
}

// CString reads a NUL-terminated string (max 256).
func CString(r Reader, va uint64, max int) (string, error) {
	if max <= 0 {
		max = 256
	}
	buf, err := ReadBytes(r, va, max)
	if err != nil {
		return "", fmt.Errorf("cstring @0x%x: %w", va, err)
	}
	for i, b := range buf {
		if b == 0 {
			return string(buf[:i]), nil
		}
	}
	return string(buf), nil
}
