// Package schema harvests the client's DMLRecord property-registration layer:
// for every serialized member the client registers (name string, class
// descriptor, member offset, type tag) via a shared registrar call:
//
//	lea r8,[rbx+OFF]      ; member slot in the class template object
//	mov [rsp+0x20],TAG    ; type tag (7=float observed)
//	lea r9d,[rdi+idx]
//	lea rdx,[rip+X]       ; member name string   (.rdata)
//	lea rcx,[rip+Y]       ; class descriptor     (.data)
//	call REGISTRAR
//
// We scan .text for call sites, back-decode the argument setup, and emit
// classDesc -> {fieldName -> {offset, tag}}. That's a self-updating
// name->offset map: no hardcoded struct layouts.
package schema

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sort"

	"wizoracle/internal/pe"
)

// TypeKind is the decoded storage shape of a registered member.
type TypeKind string

const (
	KindUnknown   TypeKind = "unknown"
	KindBool      TypeKind = "bool"
	KindInt32     TypeKind = "int32"
	KindUInt32    TypeKind = "uint32"
	KindUInt8     TypeKind = "uint8"
	KindFloat32   TypeKind = "float32"
	KindScalar32  TypeKind = "scalar32"
	KindScalar64  TypeKind = "scalar64"
	KindString    TypeKind = "string"
	KindVectorF32 TypeKind = "vector<float32>"
	KindVectorI32 TypeKind = "vector<int32>"
	KindVector    TypeKind = "vector"
	KindList      TypeKind = "list"
	KindPointer   TypeKind = "pointer"
	KindObject    TypeKind = "object"
)

// Field is one registered member.
//
// Tag is retained for compatibility with the original harvester, but it is
// NOT a DML data-type tag: in the registration stream it is the property
// flags argument (observed most often as 0x1f and 0x7).  The semantic shape
// is in Kind/TypeName and carries explicit confidence/evidence.
type Field struct {
	Name       string   `json:"name"`
	Offset     uint32   `json:"offset"` // within class instance
	Tag        uint32   `json:"tag"`    // DEPRECATED: raw property flags, not a type tag
	Flags      uint32   `json:"flags"`
	Kind       TypeKind `json:"kind"`
	TypeName   string   `json:"type_name,omitempty"`
	ValueSize  uint32   `json:"value_size,omitempty"`
	Confidence string   `json:"confidence"` // high|medium|low
	Evidence   string   `json:"evidence,omitempty"`
	Variant    string   `json:"variant,omitempty"`
	Callee     uint64   `json:"callee,omitempty"`
	NameVA     uint64   `json:"name_va"`
	SiteVA     uint64   `json:"site_va"`
}

// Class is a set of registered fields keyed by the class-descriptor VA
// (the rcx lea target — a per-class static in .data).
type Class struct {
	Desc   uint64           `json:"desc"`
	Fields map[string]Field `json:"fields"`
}

// FieldAt returns the field for a member name.
func (c *Class) FieldAt(name string) (Field, bool) {
	f, ok := c.Fields[name]
	return f, ok
}

// Schema is the harvested registration map.
type Schema struct {
	Registrar uint64            `json:"registrar"` // discovered registrar fn VA
	Classes   map[uint64]*Class `json:"classes"`
	Sites     int               `json:"sites"`   // valid registration call sites
	Callees   map[uint64]int    `json:"callees"` // site counts per candidate callee
}

// ClassForDesc returns the schema for a class descriptor VA.
func (s *Schema) ClassForDesc(desc uint64) (*Class, bool) {
	c, ok := s.Classes[desc]
	return c, ok
}

// FindClassByFields returns descriptors whose schema contains ALL of the
// given member names (distinctive-field class identification).
func (s *Schema) FindClassByFields(must ...string) []*Class {
	var out []*Class
	for _, c := range s.Classes {
		ok := true
		for _, m := range must {
			if _, has := c.Fields[m]; !has {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Desc < out[j].Desc })
	return out
}

// maxLookback is how far before a call site we search for arg setup.
const maxLookback = 80

type siteInfo struct {
	siteVA   uint64
	callee   uint64
	nameVA   uint64
	descVA   uint64
	memberOf uint32 // r8 lea displacement (template-object member offset)
	tag      uint32
	hasTag   bool
	hasR8    bool
	hasRDX   bool
	hasRCX   bool
	posR8    int
	posRDX   int
	posRCX   int
}

// Harvest scans the image and returns the registration schema.  The primary
// implementation is the function-aware pass in registration.go.  The legacy
// linear scanner remains below as harvestLegacy for comparison/debugging; it
// is not merged automatically because its class attribution is demonstrably
// wrong for large schema builders such as WizGameStats.
func Harvest(img *pe.Image) (*Schema, error) {
	return HarvestFunctionAware(img)
}

// harvestLegacy is the original linear scan retained for regression analysis.
func harvestLegacy(img *pe.Image) (*Schema, error) {
	text, sec, err := img.SectionData(".text")
	if err != nil {
		return nil, err
	}
	textBase := img.ImageBase + sec.VirtAddr

	sch := &Schema{Classes: map[uint64]*Class{}, Callees: map[uint64]int{}}
	var sites []siteInfo

	rdataSec := findSec(img, ".rdata")
	inSec := func(va uint64, s *pe.Section) bool {
		return s != nil && va >= img.ImageBase+s.VirtAddr && va < img.ImageBase+s.VirtAddr+s.VirtSize
	}
	inImage := func(va uint64) bool {
		for i := range img.Sections {
			s := &img.Sections[i]
			if va >= img.ImageBase+s.VirtAddr && va < img.ImageBase+s.VirtAddr+s.VirtSize {
				return true
			}
		}
		return false
	}

	for i := 0; i+5 <= len(text); i++ {
		if text[i] != 0xE8 {
			continue
		}
		siteVA := textBase + uint64(i)
		rel := int32(binary.LittleEndian.Uint32(text[i+1:]))
		callee := uint64(int64(siteVA) + 5 + int64(rel))
		info := decodeArgs(text, textBase, i)
		info.siteVA, info.callee = siteVA, callee
		if !info.hasRDX || !info.hasRCX || !info.hasR8 {
			continue
		}
		// Canonical arg order: r8 slot lea -> rdx name lea -> rcx desc lea -> call.
		if !(info.posR8 < info.posRDX && info.posRDX < info.posRCX) {
			continue
		}
		// name must point at .rdata (strings); desc at any mapped static section
		// (class descriptors live in .pdata/.data depending on build)
		if !inSec(info.nameVA, rdataSec) || !inImage(info.descVA) {
			continue
		}
		// member slot must be a small positive displacement into the class
		// template object (rejects the register-object helper whose r8 is a
		// constant negative local-temp address)
		if info.memberOf >= 0x8000 {
			continue
		}
		name, err := img.ReadCString(info.nameVA, 128)
		if err != nil || !plausibleName(name) {
			continue
		}
		sites = append(sites, info)
		sch.Callees[callee]++
	}
	if len(sites) == 0 {
		return nil, fmt.Errorf("no registration-style call sites found")
	}

	// Registrar = callee with the most valid sites (reporting only — all
	// registrar-family callees contribute fields; there are per-type overloads)
	for callee, n := range sch.Callees {
		if n > sch.Callees[sch.Registrar] {
			sch.Registrar = callee
		}
	}

	for _, si := range sites {
		name, _ := img.ReadCString(si.nameVA, 128)
		c := sch.Classes[si.descVA]
		if c == nil {
			c = &Class{Desc: si.descVA, Fields: map[string]Field{}}
			sch.Classes[si.descVA] = c
		}
		if _, dup := c.Fields[name]; !dup {
			c.Fields[name] = Field{
				Name:   name,
				Offset: si.memberOf,
				Tag:    si.tag,
				NameVA: si.nameVA,
				SiteVA: si.siteVA,
			}
			sch.Sites++
		}
	}

	// Variant B: registrar signature (rcx=ctx, rdx=temp, r8=name, r9d=&member,
	// [rsp+0x28]=tag) called from init-guarded class fns; class desc resolved
	// by scanning back to the function's `call INIT` with `lea rcx,[desc]`.
	harvestVariantB(img, text, textBase, sch, inImage)
	return sch, nil
}

// initFn is the class-init helper called first in every schema-builder fn.
const initFn = 0x14149d210

// harvestVariantB finds `lea r8,[rip->name]` sites followed by a call, then
// attributes the field to the containing function's class-descriptor init arg.
func harvestVariantB(img *pe.Image, text []byte, textBase uint64, sch *Schema, inImage func(uint64) bool) {
	rdataSec := findSec(img, ".rdata")
	for i := 0; i+7 <= len(text); i++ {
		if !(text[i] == 0x4C && text[i+1] == 0x8D && text[i+2] == 0x05) { // lea r8,[rip]
			continue
		}
		insnVA := textBase + uint64(i)
		disp := int32(binary.LittleEndian.Uint32(text[i+3:]))
		nameVA := uint64(int64(insnVA) + 7 + int64(disp))
		if !(nameVA >= img.ImageBase+rdataSec.VirtAddr && nameVA < img.ImageBase+rdataSec.VirtAddr+rdataSec.VirtSize) {
			continue
		}
		name, err := img.ReadCString(nameVA, 128)
		if err != nil || !plausibleName(name) {
			continue
		}
		// find the call within ~48 bytes and decode args
		for k := i + 7; k+5 <= len(text) && k < i+48; k++ {
			if text[k] != 0xE8 {
				continue
			}
			win := text[max(0, k-maxLookback):k]
			memberOff, tag, ok := decodeArgsB(win)
			if !ok || memberOff >= 0x8000 {
				break
			}
			descVA, ok := owningClass(text, textBase, k)
			if !ok || !inImage(descVA) {
				break
			}
			c := sch.Classes[descVA]
			if c == nil {
				c = &Class{Desc: descVA, Fields: map[string]Field{}}
				sch.Classes[descVA] = c
			}
			if _, dup := c.Fields[name]; !dup {
				c.Fields[name] = Field{
					Name:   name,
					Offset: memberOff,
					Tag:    tag,
					NameVA: nameVA,
					SiteVA: textBase + uint64(k),
				}
				sch.Sites++
			}
			break
		}
	}
}

// decodeArgsB extracts member offset (r9d lea displacement) and tag
// ([rsp+0x28] imm) from a variant-B call's arg window.
func decodeArgsB(win []byte) (off uint32, tag uint32, ok bool) {
	hasR9 := false
	for j := 0; j+7 <= len(win); j++ {
		// lea r9d,[reg+disp]: 44 8D modrm(reg=1) — modrm 4x/6x/8x w/ reg==001
		if win[j] == 0x44 && win[j+1] == 0x8D && (win[j+2]>>3)&7 == 1 {
			m := win[j+2]
			mod := m >> 6
			switch mod {
			case 0:
				if m&7 == 5 {
					continue
				}
				off = 0
				hasR9 = true
			case 1:
				off = uint32(int8(win[j+3]))
				hasR9 = true
			case 2:
				off = binary.LittleEndian.Uint32(win[j+3:])
				hasR9 = true
			}
		}
		// mov dword [rsp+0x28],imm
		if win[j] == 0xC7 && win[j+1] == 0x44 && win[j+2] == 0x24 && win[j+3] == 0x28 {
			tag = binary.LittleEndian.Uint32(win[j+4:])
		}
	}
	return off, tag, hasR9
}

// owningClass scans backward from a call site for the containing function's
// `call initFn` (0x14149d210) and returns its `lea rcx` target (the class desc).
// Bounded at 0x10000 bytes.
func owningClass(text []byte, textBase uint64, site int) (uint64, bool) {
	lo := site - 0x10000
	if lo < 0 {
		lo = 0
	}
	for i := site; i >= lo+5; i-- {
		if text[i] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(text[i+1 : i+5]))
		if uint64(int64(textBase+uint64(i))+5+int64(rel)) != initFn {
			continue
		}
		// found the init call — decode its rcx lea
		info := decodeArgs(text, textBase, i)
		if info.hasRCX {
			return info.descVA, true
		}
	}
	return 0, false
}

// decodeArgs scans the instruction window before a call site for the arg setup.
// It pattern-matches exact encodings (no full disassembler needed):
//
//	48 8D 15 disp32   lea rdx,[rip+disp32]   -> name string VA
//	48 8D 0D disp32   lea rcx,[rip+disp32]   -> class descriptor VA
//	4C 8D 03          lea r8,[rbx]           -> member offset 0
//	4C 8D 43 ib       lea r8,[rbx+disp8]     -> member offset
//	4C 8D 83 id       lea r8,[rbx+disp32]    -> member offset
//	C7 44 24 20 id    mov dword [rsp+0x20],imm -> type tag
func decodeArgs(text []byte, textBase uint64, site int) siteInfo {
	var info siteInfo
	lo := site - maxLookback
	if lo < 0 {
		lo = 0
	}
	// Bound the window at the previous control-flow instruction (call/jmp/ret):
	// argument setup never crosses another call site.
	win := text[lo:site]
	cut := 0
	for j := 0; j+1 < len(win); j++ {
		switch win[j] {
		case 0xC3: // ret
			cut = j + 1
		case 0xE8, 0xE9: // call/jmp rel32
			cut = j + 5
		case 0xFF: // call/jmp rm — modrm /2,/4
			if j+1 < len(win) && ((win[j+1]>>3)&7) == 2 || j+1 < len(win) && ((win[j+1]>>3)&7) == 4 {
				cut = j + 2
			}
		}
	}
	if cut > len(win) {
		cut = len(win)
	}
	win = win[cut:]
	for j := 0; j+7 <= len(win); j++ {
		insnVA := textBase + uint64(lo+cut) + uint64(j)
		switch {
		case win[j] == 0x48 && win[j+1] == 0x8D && win[j+2] == 0x15: // lea rdx,[rip]
			disp := int32(binary.LittleEndian.Uint32(win[j+3:]))
			info.nameVA = uint64(int64(insnVA) + 7 + int64(disp))
			info.hasRDX = true
			info.posRDX = j
		case win[j] == 0x48 && win[j+1] == 0x8D && win[j+2] == 0x0D: // lea rcx,[rip]
			disp := int32(binary.LittleEndian.Uint32(win[j+3:]))
			info.descVA = uint64(int64(insnVA) + 7 + int64(disp))
			info.hasRCX = true
			info.posRCX = j
		case win[j] == 0x4C && win[j+1] == 0x8D && (win[j+2]>>3)&7 == 0: // lea r8,[reg+disp]
			if off, ok := leaDisp(win[j:]); ok {
				info.memberOf = off
				info.hasR8 = true
				info.posR8 = j
			}
		case win[j] == 0xC7 && win[j+1] == 0x44 && win[j+2] == 0x24 && win[j+3] == 0x20: // mov [rsp+0x20],imm
			info.tag = binary.LittleEndian.Uint32(win[j+4:])
			info.hasTag = true
		}
	}
	return info
}

// leaDisp extracts the displacement from a `4C 8D` lea instruction whose
// ModRM reg field selects r8. Handles mod00/01/10 and SIB (rm=4) forms.
func leaDisp(b []byte) (uint32, bool) {
	if len(b) < 4 {
		return 0, false
	}
	modrm := b[2]
	mod, rm := modrm>>6, modrm&7
	hasSIB := rm == 4
	switch mod {
	case 0:
		if rm == 5 {
			if len(b) < 7 {
				return 0, false
			}
			return binary.LittleEndian.Uint32(b[3:]), true // rip+disp32
		}
		if hasSIB && len(b) >= 4 {
			// sib base 5 means disp32 follows sib
			if b[3]&7 == 5 {
				if len(b) < 8 {
					return 0, false
				}
				return binary.LittleEndian.Uint32(b[4:]), true
			}
		}
		return 0, true
	case 1: // disp8
		idx := 3
		if hasSIB {
			idx = 4
		}
		if len(b) <= idx {
			return 0, false
		}
		return uint32(int32(int8(b[idx]))), true
	case 2: // disp32
		idx := 3
		if hasSIB {
			idx = 4
		}
		if len(b) < idx+4 {
			return 0, false
		}
		return binary.LittleEndian.Uint32(b[idx:]), true
	}
	return 0, false
}

// FindStringVA locates a NUL-terminated string in .rdata.
func FindStringVA(img *pe.Image, want string) (uint64, error) {
	rd, sec, err := img.SectionData(".rdata")
	if err != nil {
		return 0, err
	}
	needle := append([]byte(want), 0)
	idx := bytes.Index(rd, needle)
	if idx < 0 {
		return 0, fmt.Errorf("string %q not in .rdata", want)
	}
	return img.ImageBase + sec.VirtAddr + uint64(idx), nil
}

// HarvestField resolves ONE member's registration: locate its name string in
// .rdata, find `lea rdx,[nameVA]` xrefs in .text, decode the registration site.
// This is the targeted variant used for duel-critical fields the bulk pass
// may miss. Returns descVA, field (offset+tag).
func HarvestField(img *pe.Image, name string) (uint64, Field, error) {
	nameVA, err := FindStringVA(img, name)
	if err != nil {
		return 0, Field{}, err
	}
	text, sec, err := img.SectionData(".text")
	if err != nil {
		return 0, Field{}, err
	}
	base := img.ImageBase + sec.VirtAddr

	for i := 0; i+7 <= len(text); i++ {
		if !(text[i] == 0x48 && text[i+1] == 0x8D && text[i+2] == 0x15) {
			continue
		}
		insnVA := base + uint64(i)
		disp := int32(binary.LittleEndian.Uint32(text[i+3:]))
		if uint64(int64(insnVA)+7+int64(disp)) != nameVA {
			continue
		}
		// this is a lea rdx -> our name; the call site follows shortly
		for k := i + 7; k+5 <= len(text) && k < i+48; k++ {
			if text[k] != 0xE8 {
				continue
			}
			info := decodeArgs(text, base, k)
			if !info.hasR8 {
				continue
			}
			siteVA := base + uint64(k)
			return info.descVA, Field{
				Name:   name,
				Offset: info.memberOf,
				Tag:    info.tag,
				NameVA: nameVA,
				SiteVA: siteVA,
			}, nil
		}
	}

	// Variant B fallback: name via lea r8,[rip]
	for i := 0; i+7 <= len(text); i++ {
		if !(text[i] == 0x4C && text[i+1] == 0x8D && text[i+2] == 0x05) {
			continue
		}
		insnVA := base + uint64(i)
		disp := int32(binary.LittleEndian.Uint32(text[i+3:]))
		if uint64(int64(insnVA)+7+int64(disp)) != nameVA {
			continue
		}
		for k := i + 7; k+5 <= len(text) && k < i+48; k++ {
			if text[k] != 0xE8 {
				continue
			}
			win := text[max(0, k-maxLookback):k]
			off, tag, ok := decodeArgsB(win)
			if !ok || off >= 0x8000 {
				break
			}
			descVA, _ := owningClass(text, base, k)
			return descVA, Field{
				Name:   name,
				Offset: off,
				Tag:    tag,
				NameVA: nameVA,
				SiteVA: base + uint64(k),
			}, nil
		}
	}
	return 0, Field{}, fmt.Errorf("no registration site found for %q", name)
}

func findSec(img *pe.Image, name string) *pe.Section {
	for i := range img.Sections {
		if img.Sections[i].Name == name {
			return &img.Sections[i]
		}
	}
	return nil
}

// plausibleName rejects junk strings resolved from a bogus lea target.
func plausibleName(s string) bool {
	if len(s) < 2 || len(s) > 96 {
		return false
	}
	for _, c := range []byte(s) {
		if c < 0x20 || c > 0x7e {
			return false
		}
	}
	// member names look like m_* or CamelCase ids; keep a loose filter
	return bytes.IndexByte([]byte(s), ' ') < 0 || len(s) < 8
}
