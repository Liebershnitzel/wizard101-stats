//go:build !windows

package proc

import "fmt"

// ProcessReader is the non-Windows stub; the live game runs on Windows.
type ProcessReader struct {
	Base uint64
}

// FindPID is unsupported off Windows.
func FindPID(name string) (uint32, error) { return 0, ErrUnsupported }

// Attach is unsupported off Windows.
func Attach(pid uint32) (*ProcessReader, error) { return nil, ErrUnsupported }

// Close is a no-op stub.
func (pr *ProcessReader) Close() error { return nil }

// ReadAt is unsupported off Windows.
func (pr *ProcessReader) ReadAt(va uint64, buf []byte) error {
	return fmt.Errorf("process reading unsupported off Windows")
}

// ImageBase returns the stub base.
func (pr *ProcessReader) ImageBase() uint64 { return pr.Base }

// ExePath returns the empty string on non-Windows platforms.
func (pr *ProcessReader) ExePath() string { return "" }

// Bounds returns the stub bounds.
func (pr *ProcessReader) Bounds() (uint64, uint64) { return pr.Base, pr.Base }

// Region describes a committed memory region.
type Region struct {
	Base uint64
	Size uint64
}

// CommittedRegions is unsupported off Windows.
func (pr *ProcessReader) CommittedRegions() ([]Region, error) { return nil, ErrUnsupported }

// ReadRegion is unsupported off Windows.
func (pr *ProcessReader) ReadRegion(reg Region) ([]byte, error) { return nil, ErrUnsupported }
