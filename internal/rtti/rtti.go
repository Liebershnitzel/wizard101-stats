// Package rtti resolves C++ class names for live objects using MSVC RTTI:
//
//	obj+0x00          -> vtable ptr
//	vtable-0x08       -> CompleteObjectLocator ptr
//	COL+0x0C          -> pTypeDescriptor (RVA on x64, VA-relative to imagebase)
//	TD+0x10           -> decorated name ".?AVFoo@ns@@"
//
// The whole walk is read-only and needs only 8-byte reads.
package rtti

import (
	"encoding/binary"
	"fmt"
	"strings"

	"wizoracle/internal/proc"
)

func u64at(b []byte, i int) uint64 { return binary.LittleEndian.Uint64(b[i:]) }

// ClassName returns the (unmangled) class name for the object at objAddr,
// or an error if the walk fails (not a polymorphic C++ object).
func ClassName(r proc.Reader, objAddr uint64) (string, error) {
	vtable, err := proc.U64(r, objAddr)
	if err != nil {
		return "", err
	}
	return ClassNameFromVTable(r, vtable)
}

// ClassNameFromVTable resolves the class name given a vtable address.
func ClassNameFromVTable(r proc.Reader, vtable uint64) (string, error) {
	if vtable == 0 {
		return "", fmt.Errorf("null vtable")
	}
	colPtr, err := proc.U64(r, vtable-8)
	if err != nil {
		return "", fmt.Errorf("col ptr @0x%x: %w", vtable-8, err)
	}
	// COL: +0 sig(=1), +4 offset, +8 cdOffset, +0xC pTypeDescriptor (RVA), +0x10 pCHD
	tdRVA, err := proc.U32(r, colPtr+0x0C)
	if err != nil {
		return "", fmt.Errorf("col @0x%x: %w", colPtr, err)
	}
	td := r.ImageBase() + uint64(tdRVA)
	name, err := proc.CString(r, td+0x10, 256)
	if err != nil {
		return "", fmt.Errorf("td name @0x%x: %w", td+0x10, err)
	}
	if !strings.HasPrefix(name, ".?") {
		return "", fmt.Errorf("td @0x%x has non-RTTI name %q", td, name)
	}
	return Unmangle(name), nil
}

// Unmangle converts ".?AVFoo@ns@@" / ".?AVFoo@@" into "ns::Foo" / "Foo".
// Handles the common plain-class case; templates keep their template text.
func Unmangle(m string) string {
	s := strings.TrimPrefix(m, ".?AV")
	s = strings.TrimPrefix(s, ".?AU")
	s = strings.TrimPrefix(s, ".?AT")
	s = strings.TrimSuffix(s, "@@")
	parts := strings.Split(s, "@")
	// MSVC decorates innermost-first: ".?AVInner@Outer@@" -> parts [Inner, Outer]
	// rendered Outer::Inner; but multiple '@' give namespaces reversed.
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, "::")
}

// FindObjectsByClass scans a region snapshot for qwords pointing into the
// vtable VA range and returns (addr, className) for matches in want.
// Bounds are half-open VA intervals of the module's .data vtable area — for a
// live process the caller passes the module's .data range; any qword pointing
// near it is RTTI-checked to confirm.
func FindObjectsByClass(r proc.Reader, mem []byte, memBase uint64, vtLo, vtHi uint64, want map[string]bool, max int) ([]ObjectHit, error) {
	var out []ObjectHit
	for i := 0; i+8 <= len(mem); i += 8 {
		q := u64at(mem, i)
		if q < vtLo || q >= vtHi {
			continue
		}
		name, err := ClassNameFromVTable(r, q)
		if err != nil {
			continue
		}
		if want[name] || len(want) == 0 {
			out = append(out, ObjectHit{Addr: memBase + uint64(i), VTable: q, Class: name})
			if max > 0 && len(out) >= max {
				return out, nil
			}
		}
	}
	return out, nil
}

// ObjectHit is a discovered live object.
type ObjectHit struct {
	Addr   uint64 `json:"addr"`
	VTable uint64 `json:"vtable"`
	Class  string `json:"class"`
}
