//go:build windows

package proc

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"wizoracle/internal/debuglog"
)

var (
	kernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procOpenProcess           = kernel32.NewProc("OpenProcess")
	procCloseHandle           = kernel32.NewProc("CloseHandle")
	procReadProcessMemory     = kernel32.NewProc("ReadProcessMemory")
	procVirtualQueryEx        = kernel32.NewProc("VirtualQueryEx")
	procCreateToolhelp32Snap  = kernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW       = kernel32.NewProc("Process32FirstW")
	procProcess32NextW        = kernel32.NewProc("Process32NextW")
	procModule32FirstW        = kernel32.NewProc("Module32FirstW")
	procModule32NextW         = kernel32.NewProc("Module32NextW")
)

const (
	processVMRead           = 0x0010
	processQueryInformation = 0x0400
	th32csSnapProcess       = 0x00000002
	th32csSnapModule        = 0x00000008
	memCommit               = 0x1000
	pageNoAccess            = 0x01
	pageGuard               = 0x100
)

type processEntry32W struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

type moduleEntry32W struct {
	Size      uint32
	ModuleID  uint32
	ProcessID uint32
	GlblcntUsage uint32
	ProccntUsage uint32
	BaseAddr  uintptr
	BaseSize  uint32
	HModule   uintptr
	Module    [256]uint16
	ExePath   [260]uint16
}

type memoryBasicInformation struct {
	BaseAddress       uintptr
	AllocationBase    uintptr
	AllocationProtect uint32
	_                 uint16
	RegionSize        uintptr
	State             uint32
	Protect           uint32
	Type              uint32
}

// ProcessReader is a read-only view over a live WizardGraphicalClient.exe.
type ProcessReader struct {
	pid     uint32
	handle  uintptr
	base    uint64
	size    uint64
	exePath string
}

// FindPID locates a process by executable basename (case-insensitive).
func FindPID(name string) (uint32, error) {
	snap, _, err := procCreateToolhelp32Snap.Call(th32csSnapProcess, 0)
	if snap == invalidHandle() {
		return 0, fmt.Errorf("CreateToolhelp32Snapshot: %v", err)
	}
	defer procCloseHandle.Call(snap)

	var e processEntry32W
	e.Size = uint32(unsafe.Sizeof(e))
	r, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&e)))
	var seen int
	var nearby []string
	for r != 0 {
		seen++
		exe := syscall.UTF16ToString(e.ExeFile[:])
		if strings.EqualFold(exe, name) {
			debuglog.Info("proc", "FindPID(%q) matched pid=%d (scanned %d processes)", name, e.ProcessID, seen)
			return e.ProcessID, nil
		}
		if strings.Contains(strings.ToLower(exe), "wiz") {
			nearby = append(nearby, fmt.Sprintf("%s(pid=%d)", exe, e.ProcessID))
		}
		r, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&e)))
	}
	debuglog.Debug("proc", "FindPID(%q) not found after scanning %d processes; wizard-like=%v", name, seen, nearby)
	return 0, fmt.Errorf("process %q not found", name)
}

// Attach opens a read-only handle to the process and resolves its module base.
func Attach(pid uint32) (*ProcessReader, error) {
	debuglog.Info("proc", "Attach: OpenProcess(pid=%d, flags=VM_READ|QUERY_INFO)", pid)
	h, _, err := procOpenProcess.Call(processVMRead|processQueryInformation, 0, uintptr(pid))
	if h == 0 {
		debuglog.Error("proc", "Attach: OpenProcess(%d) failed: %v", pid, err)
		return nil, fmt.Errorf("OpenProcess(%d): %v", pid, err)
	}
	pr := &ProcessReader{pid: pid, handle: h}

	snap, _, err := procCreateToolhelp32Snap.Call(th32csSnapModule, uintptr(pid))
	if snap == invalidHandle() {
		debuglog.Error("proc", "Attach: CreateToolhelp32Snapshot(MODULE, %d) failed: %v", pid, err)
		return nil, fmt.Errorf("module snapshot: %v", err)
	}
	defer procCloseHandle.Call(snap)

	var m moduleEntry32W
	m.Size = uint32(unsafe.Sizeof(m))
	r, _, _ := procModule32FirstW.Call(snap, uintptr(unsafe.Pointer(&m)))
	modCount := 0
	var mainModName, mainModPath string
	for r != 0 {
		modCount++
		if pr.base == 0 { // first module = main exe
			pr.base = uint64(m.BaseAddr)
			pr.size = uint64(m.BaseSize)
			mainModName = syscall.UTF16ToString(m.Module[:])
			mainModPath = syscall.UTF16ToString(m.ExePath[:])
			pr.exePath = mainModPath
		}
		r, _, _ = procModule32NextW.Call(snap, uintptr(unsafe.Pointer(&m)))
	}
	if pr.base == 0 {
		debuglog.Error("proc", "Attach: no module base resolved for pid=%d (modCount=%d)", pid, modCount)
		return nil, fmt.Errorf("no module base resolved for pid %d", pid)
	}
	debuglog.Info("proc", "Attach: pid=%d module=%q path=%q base=%#x size=%#x (%d modules)", pid, mainModName, mainModPath, pr.base, pr.size, modCount)
	return pr, nil
}

// Close releases the process handle.
func (pr *ProcessReader) Close() error {
	if pr.handle != 0 {
		procCloseHandle.Call(pr.handle)
		pr.handle = 0
	}
	return nil
}

func (pr *ProcessReader) ReadAt(va uint64, buf []byte) error {
	var n uintptr
	r, _, err := procReadProcessMemory.Call(
		pr.handle, uintptr(va),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return fmt.Errorf("RPM @0x%x: %v", va, err)
	}
	return nil
}

func (pr *ProcessReader) ImageBase() uint64 { return pr.base }

// ExePath returns the full path of the attached main executable module.
func (pr *ProcessReader) ExePath() string { return pr.exePath }

func (pr *ProcessReader) Bounds() (uint64, uint64) {
	return pr.base, pr.base + pr.size
}

// Region is a committed readable memory region (for object scanning).
type Region struct {
	Base uint64
	Size uint64
}

// CommittedRegions enumerates readable committed regions in the process.
func (pr *ProcessReader) CommittedRegions() ([]Region, error) {
	var out []Region
	var addr uintptr
	var mbi memoryBasicInformation
	var totalBytes uint64
	var skippedGuard, skippedNoAccess, nonCommit int
	for {
		r, _, _ := procVirtualQueryEx.Call(pr.handle, addr,
			uintptr(unsafe.Pointer(&mbi)), unsafe.Sizeof(mbi))
		if r == 0 {
			break
		}
		if mbi.State != memCommit {
			nonCommit++
		} else if mbi.Protect&pageNoAccess != 0 {
			skippedNoAccess++
		} else if mbi.Protect&pageGuard != 0 {
			skippedGuard++
		} else {
			sz := uint64(mbi.RegionSize)
			totalBytes += sz
			out = append(out, Region{Base: uint64(mbi.BaseAddress), Size: sz})
		}
		addr = mbi.BaseAddress + mbi.RegionSize
		if addr == 0 { // wrapped
			break
		}
	}
	debuglog.Locate("CommittedRegions: readable=%d totalBytes=%d (%.1f MB) skippedNoAccess=%d skippedGuard=%d nonCommit=%d",
		len(out), totalBytes, float64(totalBytes)/(1024*1024), skippedNoAccess, skippedGuard, nonCommit)
	return out, nil
}

// ReadRegion reads a whole region (for scanning).
func (pr *ProcessReader) ReadRegion(reg Region) ([]byte, error) {
	buf := make([]byte, reg.Size)
	var n uintptr
	r, _, err := procReadProcessMemory.Call(
		pr.handle, uintptr(reg.Base),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(reg.Size),
		uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return nil, fmt.Errorf("read region 0x%x: %v", reg.Base, err)
	}
	return buf[:n], nil
}

func invalidHandle() uintptr { return ^uintptr(0) }
