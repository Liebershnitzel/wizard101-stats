package schema

// Function-aware DML property-registration harvesting.
//
// The original byte-scan treated the immediate at [rsp+0x20]/[rsp+0x28] as a
// type tag and guessed class ownership by scanning backwards.  Disassembly of
// the staged build shows both assumptions are wrong in important cases:
//
//   * the immediate is copied into Property+0x80 and is a property-flags word;
//   * large schema-builder functions register many members through rcx=class
//     rather than a fresh lea rcx,[descriptor], so backwards attribution can
//     bind fields (notably most of WizGameStats) to the wrong class.
//
// This pass uses the PE exception table (.pdata) for exact function bounds,
// groups registration sites by containing function, and resolves the class
// descriptor from the function's initializer call.  It remains a byte-pattern
// analyser, not a full disassembler; every inferred type carries evidence and
// confidence rather than pretending to be certain.

import (
	"encoding/binary"
	"fmt"
	"sort"
	"strings"

	"wizoracle/internal/pe"
)

type runtimeFunction struct {
	start, end uint64
}

type regSite struct {
	fn       uint64
	name     string
	nameVA   uint64
	leaVA    uint64
	callVA   uint64
	callee   uint64
	offset   uint32
	flags    uint32
	variant  string
	lookback []byte
}

// HarvestFunctionAware scans all registration-looking name references and
// groups them by exact owning function.  It is used by Harvest; tests can
// call it directly when diagnosing discrepancies with the legacy scanner.
func HarvestFunctionAware(img *pe.Image) (*Schema, error) {
	text, textSec, err := img.SectionData(".text")
	if err != nil {
		return nil, err
	}
	rdata, rdataSec, err := img.SectionData(".rdata")
	if err != nil {
		return nil, err
	}
	funcs, err := runtimeFunctions(img)
	if err != nil {
		return nil, err
	}
	textBase := img.ImageBase + textSec.VirtAddr
	rdataBase := img.ImageBase + rdataSec.VirtAddr
	rdataEnd := rdataBase + rdataSec.VirtSize

	cstring := func(va uint64) string {
		if va < rdataBase || va >= rdataEnd {
			return ""
		}
		off := va - rdataBase
		if off >= uint64(len(rdata)) {
			return ""
		}
		end := off
		for end < uint64(len(rdata)) && end-off < 128 && rdata[end] != 0 {
			end++
		}
		return string(rdata[off:end])
	}

	var sites []regSite
	for i := 0; i+7 <= len(text); i++ {
		variant := ""
		if text[i] == 0x48 && text[i+1] == 0x8d && text[i+2] == 0x15 {
			variant = "A" // lea rdx,[rip+name]: typed registrar wrapper
		} else if text[i] == 0x4c && text[i+1] == 0x8d && text[i+2] == 0x05 {
			variant = "B" // lea r8,[rip+name]: explicit Property construction
		} else {
			continue
		}
		insnVA := textBase + uint64(i)
		disp := int32(binary.LittleEndian.Uint32(text[i+3:]))
		nameVA := uint64(int64(insnVA) + 7 + int64(disp))
		name := cstring(nameVA)
		// Member registrations are overwhelmingly m_*; accepting CamelCase here
		// pulls in enum-copy helper registrations and GUI methods as false fields.
		if !plausibleName(name) || !strings.HasPrefix(name, "m_") {
			continue
		}
		callOfs, callee, ok := nextCall(text, textBase, i+7, min(i+42, len(text)))
		if !ok {
			continue
		}
		fn := containingFunction(funcs, insnVA)
		if fn == nil {
			continue
		}
		fnOfs := int(fn.start - textBase)
		var off uint32
		var flags uint32
		var hasOff bool
		lo := max(fnOfs, i-220)
		if variant == "A" {
			off, flags, hasOff = decodeVariantAWindow(text[lo:i])
		} else {
			off, flags, hasOff = decodeVariantBWindow(text[lo:i])
		}
		if !hasOff || off >= 0x8000 {
			continue
		}
		sites = append(sites, regSite{
			fn: fn.start, name: name, nameVA: nameVA, leaVA: insnVA,
			callVA: textBase + uint64(callOfs), callee: callee,
			offset: off, flags: flags, variant: variant,
			lookback: append([]byte(nil), text[lo:i]...),
		})
	}
	if len(sites) == 0 {
		return nil, fmt.Errorf("no function-owned registration sites found")
	}

	byFn := map[uint64][]regSite{}
	for _, s := range sites {
		byFn[s.fn] = append(byFn[s.fn], s)
	}
	initCallee := discoverInitCallee(text, textBase, funcs, byFn)
	resolver := newTypeResolver(img, text, textBase, funcs)

	sch := &Schema{Classes: map[uint64]*Class{}, Callees: map[uint64]int{}, Registrar: initCallee}
	for fn, group := range byFn {
		desc, ok := classDescriptorFor(img, text, textBase, fn, initCallee)
		if !ok {
			continue
		}
		sort.Slice(group, func(i, j int) bool { return group[i].leaVA < group[j].leaVA })
		c := sch.Classes[desc]
		if c == nil {
			c = &Class{Desc: desc, Fields: map[string]Field{}}
			sch.Classes[desc] = c
		}
		for _, site := range group {
			if _, dup := c.Fields[site.name]; dup {
				continue // enum/type-copy helper rows can intentionally repeat a name
			}
			ti := resolver.infer(site)
			c.Fields[site.name] = Field{
				Name: site.name, Offset: site.offset, Tag: site.flags, Flags: site.flags,
				Kind: ti.kind, TypeName: ti.name, ValueSize: ti.size,
				Confidence: ti.confidence, Evidence: ti.evidence,
				Variant: site.variant, Callee: site.callee,
				NameVA: site.nameVA, SiteVA: site.callVA,
			}
			sch.Sites++
			sch.Callees[site.callee]++
		}
	}
	if len(sch.Classes) == 0 {
		return nil, fmt.Errorf("registration sites found but no class descriptors resolved")
	}
	return sch, nil
}

func runtimeFunctions(img *pe.Image) ([]runtimeFunction, error) {
	pd, sec, err := img.SectionData(".pdata")
	if err != nil {
		return nil, err
	}
	base := img.ImageBase + sec.VirtAddr - sec.RawOffset // unused; RVAs are image-relative
	_ = base
	out := make([]runtimeFunction, 0, len(pd)/12)
	for i := 0; i+12 <= len(pd); i += 12 {
		b := binary.LittleEndian.Uint32(pd[i:])
		e := binary.LittleEndian.Uint32(pd[i+4:])
		if b == 0 || e <= b {
			continue
		}
		out = append(out, runtimeFunction{img.ImageBase + uint64(b), img.ImageBase + uint64(e)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].start < out[j].start })
	return out, nil
}

func containingFunction(funcs []runtimeFunction, va uint64) *runtimeFunction {
	i := sort.Search(len(funcs), func(i int) bool { return funcs[i].start > va }) - 1
	if i >= 0 && funcs[i].start <= va && va < funcs[i].end {
		return &funcs[i]
	}
	return nil
}

func nextCall(text []byte, base uint64, lo, hi int) (int, uint64, bool) {
	for k := lo; k+5 <= hi; k++ {
		if text[k] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(text[k+1:]))
		return k, uint64(int64(base+uint64(k)) + 5 + int64(rel)), true
	}
	return 0, 0, false
}

func decodeVariantAWindow(win []byte) (off, flags uint32, ok bool) {
	for j := 0; j+8 <= len(win); j++ {
		if win[j] == 0x4c && win[j+1] == 0x8d && (win[j+2]>>3)&7 == 0 {
			if x, good := leaDisp(win[j:]); good {
				off, ok = x, true
			}
		}
		if win[j] == 0xC7 && win[j+1] == 0x44 && win[j+2] == 0x24 && win[j+3] == 0x20 {
			flags = binary.LittleEndian.Uint32(win[j+4:])
		}
	}
	return
}

func decodeVariantBWindow(win []byte) (off, flags uint32, ok bool) {
	for j := 0; j+8 <= len(win); j++ {
		if win[j] == 0x44 && win[j+1] == 0x8d && (win[j+2]>>3)&7 == 1 {
			if x, good := leaDisp(win[j:]); good {
				off, ok = x, true
			}
		}
		if win[j] == 0xC7 && win[j+1] == 0x44 && win[j+2] == 0x24 && win[j+3] == 0x28 {
			flags = binary.LittleEndian.Uint32(win[j+4:])
		}
	}
	return
}

func discoverInitCallee(text []byte, base uint64, funcs []runtimeFunction, groups map[uint64][]regSite) uint64 {
	counts := map[uint64]int{}
	for fn := range groups {
		fnOfs := int(fn - base)
		for i := fnOfs; i < min(fnOfs+0x170, len(text)-5); i++ {
			if text[i] != 0xE8 {
				continue
			}
			rel := int32(binary.LittleEndian.Uint32(text[i+1:]))
			counts[uint64(int64(base+uint64(i))+5+int64(rel))]++
		}
	}
	best, bestN := uint64(0x14149d210), 0
	for c, n := range counts {
		// The initializer is present in almost every schema builder.  Allocation,
		// TLS and type helpers are common too, but less uniformly positioned.
		if n > bestN {
			best, bestN = c, n
		}
	}
	_ = funcs
	return best
}

func classDescriptorFor(img *pe.Image, text []byte, base, fn, initCallee uint64) (uint64, bool) {
	fnOfs := int(fn - base)
	dataSec := findSec(img, ".data")
	if dataSec == nil {
		return 0, false
	}
	dataLo := img.ImageBase + dataSec.VirtAddr
	dataHi := dataLo + dataSec.VirtSize
	for i := fnOfs; i < min(fnOfs+0x180, len(text)-5); i++ {
		if text[i] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(text[i+1:]))
		if uint64(int64(base+uint64(i))+5+int64(rel)) != initCallee {
			continue
		}
		// Look backwards for the nearest RIP-relative lea into .data/BSS.  Forms:
		// 48/4c 8d modrm, mod=00 rm=101.  Any destination register is accepted.
		best := uint64(0)
		bestPos := -1
		for j := max(fnOfs, i-48); j+7 <= i; j++ {
			if (text[j] != 0x48 && text[j] != 0x4c) || text[j+1] != 0x8d {
				continue
			}
			m := text[j+2]
			if m>>6 != 0 || m&7 != 5 {
				continue
			}
			disp := int32(binary.LittleEndian.Uint32(text[j+3:]))
			target := uint64(int64(base+uint64(j)) + 7 + int64(disp))
			if target >= dataLo && target < dataHi && j > bestPos {
				best, bestPos = target, j
			}
		}
		if best != 0 {
			return best, true
		}
	}
	return 0, false
}

// ---- conservative registrar/type inference ----

type typeInfo struct {
	kind       TypeKind
	name       string
	size       uint32
	confidence string
	evidence   string
}

type typeResolver struct {
	img       *pe.Image
	text      []byte
	base      uint64
	funcs     []runtimeFunction
	wrappers  map[uint64]typeInfo
	factories map[uint64]typeInfo
	prims     map[string]primSpec
}

type primSpec struct {
	kind TypeKind
	name string
	size uint32
	va   uint64
}

func newTypeResolver(img *pe.Image, text []byte, base uint64, funcs []runtimeFunction) *typeResolver {
	r := &typeResolver{img: img, text: text, base: base, funcs: funcs,
		wrappers: map[uint64]typeInfo{}, factories: map[uint64]typeInfo{}, prims: map[string]primSpec{}}
	for _, x := range []struct {
		lit, name string
		kind      TypeKind
		size      uint32
	}{
		{"bool", "bool", KindBool, 1},
		{"unsigned char", "unsigned char", KindUInt8, 1},
		{"int", "int", KindInt32, 4},
		{"unsigned int", "unsigned int", KindUInt32, 4},
		{"float", "float", KindFloat32, 4},
		{"std::string", "std::string", KindString, 0x20},
	} {
		if va, err := FindStringVA(img, x.lit); err == nil {
			r.prims[x.lit] = primSpec{kind: x.kind, name: x.name, size: x.size, va: va}
		}
	}
	return r
}

// variantBTypeFactory decodes the exact dataflow for a variant-B Property:
// mov [rsp+0x20],REG ; ... REG came from rax immediately after a factory call.
func variantBTypeFactory(site regSite) (uint64, bool) {
	b := site.lookback
	reg := -1
	storePos := -1
	// Find the nearest stack-store before the name lea.  ModRM reg field plus
	// REX.R identifies the source register; rm=4/sib=0x24 means [rsp+disp8].
	for j := len(b) - 5; j >= 0; j-- {
		if (b[j] != 0x48 && b[j] != 0x4c) || b[j+1] != 0x89 || b[j+3] != 0x24 || b[j+4] != 0x20 {
			continue
		}
		r := int((b[j+2] >> 3) & 7)
		if b[j]&4 != 0 { // REX.R (0x4c) extends the source register number
			r += 8
		}
		reg, storePos = r, j
		break
	}
	if reg < 0 {
		return 0, false
	}
	movPos := -1
	for j := storePos - 3; j >= 0; j-- {
		if b[j] != 0x48 && b[j] != 0x4c {
			continue
		}
		if b[j+1] != 0x8b || b[j+2]>>6 != 3 || b[j+2]&7 != 0 { // mov REG,rax
			continue
		}
		r := int((b[j+2] >> 3) & 7)
		if b[j]&4 != 0 {
			r += 8
		}
		if r == reg {
			movPos = j
			break
		}
	}
	if movPos < 0 {
		return 0, false
	}
	for j := movPos - 5; j >= 0 && j >= movPos-20; j-- {
		if b[j] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(b[j+1:]))
		callVA := site.leaVA - uint64(len(b)-j)
		return uint64(int64(callVA) + 5 + int64(rel)), true
	}
	return 0, false
}

func (r *typeResolver) infer(site regSite) typeInfo {
	if site.variant == "A" {
		return r.wrapperType(site.callee, 0)
	}
	// Variant B carries an explicit type object in the first stack argument.
	// Track the exact register stored at [rsp+0x20] back to the call whose RAX
	// it copied.  Scanning every nearby call is not sufficient: TypeCopy hash
	// helper factories also reference primitive strings and otherwise produce
	// convincing but wrong types (for example uint8 for an int field).
	if factory, ok := variantBTypeFactory(site); ok {
		if ti := r.factoryType(factory, 0); ti.kind != KindUnknown {
			ti.evidence = fmt.Sprintf("variant-B [rsp+0x20] type factory %#x: %s", factory, ti.evidence)
			return ti
		}
		return typeInfo{kind: KindObject, name: "unresolved object", confidence: "low", evidence: fmt.Sprintf("variant-B type factory %#x unrecognized", factory)}
	}
	return typeInfo{kind: KindObject, name: "unresolved object", confidence: "low", evidence: "variant-B type object register not tracked"}
}

func (r *typeResolver) wrapperType(callee uint64, depth int) typeInfo {
	if ti, ok := r.wrappers[callee]; ok {
		return ti
	}
	if depth > 2 {
		return typeInfo{kind: KindUnknown, confidence: "low"}
	}
	fn := containingFunction(r.funcs, callee)
	if fn == nil {
		return typeInfo{kind: KindUnknown, confidence: "low", evidence: "callee outside .pdata"}
	}
	start, end := int(fn.start-r.base), min(int(fn.end-r.base), int(fn.start-r.base)+0x260)
	if start < 0 || start >= len(r.text) || end > len(r.text) {
		return typeInfo{kind: KindUnknown, confidence: "low"}
	}
	body := r.text[start:end]
	var size uint32
	for j := 0; j+4 < len(body); j++ {
		// lea r8d,[r9+imm8/imm32]: the object size passed to the type constructor.
		if body[j] == 0x45 && body[j+1] == 0x8d && body[j+2] == 0x41 {
			size = uint32(body[j+3])
		}
		if body[j] == 0x45 && body[j+1] == 0x8d && body[j+2] == 0x81 && j+7 <= len(body) {
			size = binary.LittleEndian.Uint32(body[j+3:])
		}
	}
	prim := typeInfo{kind: KindUnknown}
	for j := 0; j+5 <= len(body); j++ {
		if body[j] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(body[j+1:]))
		target := uint64(int64(fn.start+uint64(j)) + 5 + int64(rel))
		if ti := r.factoryType(target, depth+1); ti.kind != KindUnknown {
			prim = ti
			break
		}
	}
	out := typeInfo{kind: KindUnknown, size: size, confidence: "low", evidence: fmt.Sprintf("wrapper %#x size=%x", callee, size)}
	switch {
	case size == 0x18:
		out.kind = KindVector
		out.name = "vector<unknown>"
		out.confidence = "high"
		out.evidence = fmt.Sprintf("registrar %#x constructs 0x18-byte vector type", callee)
		if prim.kind == KindFloat32 {
			out.kind, out.name = KindVectorF32, "vector<float>"
		} else if prim.kind == KindInt32 {
			out.kind, out.name = KindVectorI32, "vector<int>"
		}
	case size == 0x10:
		out.kind, out.name, out.confidence = KindList, "list<unknown>", "high"
		out.evidence = fmt.Sprintf("registrar %#x constructs 0x10-byte list type", callee)
	case size == 0x20 || prim.kind == KindString:
		out.kind, out.name, out.confidence = KindString, "std::string", "high"
		out.evidence = fmt.Sprintf("registrar %#x constructs 0x20-byte string type", callee)
	case prim.kind != KindUnknown:
		out = prim
		out.confidence = "high"
		out.evidence = fmt.Sprintf("registrar %#x primitive evidence %s", callee, prim.evidence)
	case size == 1:
		out.kind, out.name, out.confidence = KindScalar32, "1-byte scalar", "medium"
		// width-only: bool and unsigned char are intentionally not guessed.
		out.size = 1
	case size == 4:
		out.kind, out.name, out.confidence = KindScalar32, "4-byte scalar", "medium"
	case size == 8:
		out.kind, out.name, out.confidence = KindScalar64, "8-byte scalar", "medium"
	}
	r.wrappers[callee] = out
	return out
}

func (r *typeResolver) factoryType(callee uint64, depth int) typeInfo {
	if ti, ok := r.factories[callee]; ok {
		return ti
	}
	if depth > 4 {
		return typeInfo{kind: KindUnknown}
	}
	fn := containingFunction(r.funcs, callee)
	if fn == nil {
		return typeInfo{kind: KindUnknown}
	}
	start, end := int(fn.start-r.base), min(int(fn.end-r.base), int(fn.start-r.base)+0x180)
	if start < 0 || end > len(r.text) || start >= end {
		return typeInfo{kind: KindUnknown}
	}
	body := r.text[start:end]
	// bool is often embedded as an immediate ASCII dword rather than referenced.
	for j := 0; j+4 <= len(body); j++ {
		if string(body[j:j+4]) == "bool" {
			if p, ok := r.prims["bool"]; ok {
				out := typeInfo{kind: p.kind, name: p.name, size: p.size, confidence: "high", evidence: fmt.Sprintf("bool literal in factory %#x", callee)}
				r.factories[callee] = out
				return out
			}
		}
	}
	// Detect RIP-relative references whose target string exactly names a primitive
	// type.  Do not use FindStringVA here: short names such as "int" occur in
	// many unrelated strings before the canonical type-literal table.
	for j := 0; j+4 <= len(body); j++ {
		disp := int32(binary.LittleEndian.Uint32(body[j:]))
		va := uint64(int64(fn.start+uint64(j)) + 4 + int64(disp))
		lit, err := r.img.ReadCString(va, 64)
		if err != nil {
			continue
		}
		if p, ok := r.prims[lit]; ok {
			out := typeInfo{kind: p.kind, name: p.name, size: p.size, confidence: "high", evidence: fmt.Sprintf("%s reference in factory %#x", p.name, callee)}
			r.factories[callee] = out
			return out
		}
	}
	// Type-object factories commonly delegate to a type-name factory.  Restrict
	// recursion to small factory routines: schema-builder functions also register
	// primitive fields and otherwise leak unrelated primitive types into custom
	// object/container types.
	for j := 0; j+5 <= len(body); j++ {
		if body[j] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(body[j+1:]))
		target := uint64(int64(fn.start+uint64(j)) + 5 + int64(rel))
		if tf := containingFunction(r.funcs, target); tf == nil || tf.end-tf.start > 0x500 {
			continue
		}
		if ti := r.factoryType(target, depth+1); ti.kind != KindUnknown {
			r.factories[callee] = ti
			return ti
		}
	}
	r.factories[callee] = typeInfo{kind: KindUnknown}
	return r.factories[callee]
}
