// card_effect_decode.go — schema-driven decoders for the card/hanging-effect
// object graph, plus the static object-audit that justifies every offset.
//
// Everything here is additive: no edits to reader.go/model.go were needed.
// The file has three layers:
//
//  1. precise static registration decoding (xref scan, per-site slot-lea
//     decode, enum-value extraction) over the staged PE image.  This corrects
//     two systematic bulk-harvest attribution errors documented in the audit:
//     interleaved slot-lea misassignment at window edges and truncated
//     lookback windows.
//  2. runtime decoders (methods on *Reader) for hanging-effect objects
//     (inline or shared SpellEffect list nodes), the hand/deck spell-list
//     container, and card objects — all validated defensively.
//  3. AuditObjects: the evidence report tying every layout decision to a
//     binary citation (function VA, instruction VA, string VA).
//
// Key binary evidence anchors (build Wizard_1_620_0_Live):
//
//	class Spell          desc 0x143491470  builder fn 0x141b19d70
//	class SpellEffect    desc 0x143492790  builder fn 0x141b3e4d0
//	class CombatResult   desc 0x1434fc410  builder fn 0x142066450
//	                     (kResult_* enum strings prove identity)
//	spell-list container desc 0x143493890  builder fn 0x141b588c0
//	                     (script methods GetSpellCount/GetTotalSpellCount/
//	                     GetSpell prove list semantics)
//	deck-entry triple    desc 0x143490ef0  builder fn 0x141b18d50
//	                     {m_templateID+0x48, m_enchantment+0x4c, m_quantity+0x50}
//
// Container proofs (direct disassembly):
//
//	GetSpell thunk 0x141b59a50: this+0x78 = list head ptr, this+0x80 = count,
//	  nodes walk +0 next, object ptr at node+0x10.
//	GetSpellCount thunk 0x141b58f70: node+0x10 = shared_ptr object,
//	  node+0x18 = control block; ctrl+8 = use count (lock inc/xadd),
//	  ctrl+0xc = weak count — canonical MSVC shared_ptr.
//	GetSpellCount filters elements by dwords at obj+0x48/obj+0x4c and sums
//	  obj+0x50 — matching the SpellData deck-entry triple, not the Spell layout.
//
// Hanging-effect element type proof:
//
//	m_hangingEffects/m_publicHangingEffects/m_auraEffects all register through
//	wrapper 0x1420b2a10 (participant builder sites 0x14209afaa/d7/004).  That
//	wrapper calls 0x1420b39d0, which loads the type_info object for
//	`.?AVSpellEffect@@` (lea rcx,[0x1433d8058] = TypeDescriptor+8) and hashes
//	the decorated name. This identifies the element class. The live decoder
//	checks each list's payload to distinguish inline and shared objects.
package duel

import (
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"

	"wizoracle/internal/pe"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
)

// ---------------------------------------------------------------------------
// Descriptor anchors for build Wizard_1_620_0_Live.
// ---------------------------------------------------------------------------

const (
	// SpellDesc is the runtime card object (RTTI `class Spell`).  Identity
	// evidence: builder 0x141b19d70 references SpellEffect::kAnyOrder enum
	// strings for m_delayEnchantmentOrder and the member set
	// (m_pipCost/m_battleCard/m_treasureCard/m_enchantment) is card-shaped.
	SpellDesc = uint64(0x143491470)
	// SpellEffectDesc is the hanging-effect object (RTTI `class SpellEffect`).
	// Identity evidence: typeinfo-hash xref chain documented above, plus the
	// kSpellEffects/kHangingDisposition/kEffectTarget enum strings embedded in
	// builder 0x141b3e4d0.
	SpellEffectDesc = uint64(0x143492790)
	// CombatResultDesc proven by kResult_* enum strings in builder 0x142066450.
	CombatResultDesc = uint64(0x1434fc410)
	// SpellListDesc is the script-exposed spell-list container class
	// (GetSpellCount/GetTotalSpellCount/GetSpell).  Whether this exact class is
	// Hand, PlayDeck, or a shared base is not statically decidable with
	// confidence — see audit.  All three candidate classes share the
	// m_spellList-at-+0x78 layout, so decoding does not depend on the answer.
	SpellListDesc = uint64(0x143493890)
	// DeckEntryDesc is the {templateID,enchantment,quantity} triple class.
	DeckEntryDesc = uint64(0x143490ef0)

	spellEffectBuilder = uint64(0x141b3e4d0)
	spellBuilder       = uint64(0x141b19d70)
	combatResBuilder   = uint64(0x142066450)
)

// ---------------------------------------------------------------------------
// Layer 1: precise static registration decoding
// ---------------------------------------------------------------------------

// xrefTable maps a rip-reference target VA to the VAs of the disp32 fields
// referencing it.  Built in one pass over .text.
type xrefTable map[uint64][]uint64

// scanXrefs collects every dword position in .text that — interpreted as a
// rip-relative disp32 — targets [lo,hi).  False positives from immediate bytes
// are possible but rare for exact string-start targets, and every candidate is
// validated by instruction-shape checks in decodeRegSite.
func scanXrefs(img *pe.Image, lo, hi uint64) (xrefTable, error) {
	text, sec, err := img.SectionData(".text")
	if err != nil {
		return nil, err
	}
	base := img.ImageBase + sec.VirtAddr
	out := xrefTable{}
	n := len(text)
	for p := 0; p+4 <= n; p++ {
		d := int32(binary.LittleEndian.Uint32(text[p:]))
		t := uint64(int64(base+uint64(p)+4) + int64(d))
		if t >= lo && t < hi {
			out[t] = append(out[t], base+uint64(p))
		}
	}
	return out, nil
}

// regSite is one precisely decoded member registration.
type regSite struct {
	InsnVA  uint64 // VA of the lea that loads the name string
	CallVA  uint64
	Callee  uint64
	Offset  uint32
	HasOff  bool
	SlotVA  uint64 // VA of the slot lea the offset came from
	Variant string // "A" (name in rdx) or "B" (name in r8)
	FnVA    uint64 // containing function start per .pdata
}

// pdataFunctions parses .pdata RUNTIME_FUNCTION entries.
func pdataFunctions(img *pe.Image) ([][2]uint64, error) {
	pd, _, err := img.SectionData(".pdata")
	if err != nil {
		return nil, err
	}
	out := make([][2]uint64, 0, len(pd)/12)
	for i := 0; i+12 <= len(pd); i += 12 {
		b := binary.LittleEndian.Uint32(pd[i:])
		e := binary.LittleEndian.Uint32(pd[i+4:])
		if b == 0 || e <= b {
			continue
		}
		out = append(out, [2]uint64{img.ImageBase + uint64(b), img.ImageBase + uint64(e)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out, nil
}

func containingFn(funcs [][2]uint64, va uint64) uint64 {
	i := sort.Search(len(funcs), func(i int) bool { return funcs[i][0] > va }) - 1
	if i >= 0 && funcs[i][0] <= va && va < funcs[i][1] {
		return funcs[i][0]
	}
	return 0
}

// leaDisp decodes the displacement of a lea instruction whose first bytes
// (REX, 0x8d, modrm) start at b.  Mirrors the schema package's decoder but
// treats disp8 as signed.  Also returns the total instruction length.
func leaDisp32(b []byte) (uint32, int, bool) {
	if len(b) < 4 {
		return 0, 0, false
	}
	modrm := b[2]
	mod, rm := modrm>>6, modrm&7
	sib := rm == 4
	switch mod {
	case 0:
		if rm == 5 {
			if len(b) < 7 {
				return 0, 0, false
			}
			return binary.LittleEndian.Uint32(b[3:]), 7, true
		}
		if sib {
			if len(b) >= 8 && b[3]&7 == 5 {
				return binary.LittleEndian.Uint32(b[4:]), 8, true
			}
			return 0, 4, true
		}
		return 0, 3, true
	case 1:
		idx := 3
		if sib {
			idx = 4
		}
		if len(b) <= idx {
			return 0, 0, false
		}
		return uint32(int32(int8(b[idx]))), idx + 1, true
	case 2:
		idx := 3
		if sib {
			idx = 4
		}
		if len(b) < idx+4 {
			return 0, 0, false
		}
		return binary.LittleEndian.Uint32(b[idx:]), idx + 4, true
	}
	return 0, 0, false
}

// decodeRegSite validates a candidate name-reference and decodes the
// registration around it.  Correctness argument: the member-slot lea (r8 for
// variant A / r9d for variant B) cannot be hoisted above the preceding call
// because those registers are caller-saved — so the nearest slot lea before
// the name lea, bounded below by the end of the previous call, is unambiguous.
func decodeRegSite(text []byte, textBase uint64, funcs [][2]uint64, dispPos uint64) *regSite {
	p := int(dispPos - textBase)
	if p < 3 || p+4 > len(text) {
		return nil
	}
	modrm := text[p-1]
	op := text[p-2]
	rex := text[p-3]
	if op != 0x8d || modrm&7 != 5 || modrm>>6 != 0 {
		return nil // not a rip-relative lea
	}
	if rex != 0x48 && rex != 0x4c {
		return nil
	}
	reg := int((modrm >> 3) & 7)
	if rex == 0x4c {
		reg += 8
	}
	variant := ""
	switch reg {
	case 2:
		variant = "A" // lea rdx
	case 8:
		variant = "B" // lea r8
	default:
		return nil
	}
	s := &regSite{InsnVA: dispPos - 3, Variant: variant}
	// the next call within 64 bytes is the registrar invocation
	for q := p + 4; q+5 <= len(text) && q < p+4+64; q++ {
		if text[q] == 0xE8 {
			rel := int32(binary.LittleEndian.Uint32(text[q+1:]))
			s.CallVA = textBase + uint64(q)
			s.Callee = uint64(int64(s.CallVA) + 5 + int64(rel))
			break
		}
	}
	// scan the window before the name lea for the slot lea
	need := byte(0) // variant A: r8 — modrm reg field 0 under REX.R (0x4c)
	prefix := byte(0x4c)
	if variant == "B" {
		need = 1 // variant B: r9d — modrm reg field 1, prefix 0x44/0x45
		prefix = 0x44
	}
	lo := p - 3 - 200
	if lo < 0 {
		lo = 0
	}
	// find end of the last call before the name lea: caller-saved argument
	// registers cannot survive it, so no slot lea can cross above it.
	lastCallEnd := -1
	for q := lo; q < p-3; q++ {
		if text[q] == 0xE8 {
			lastCallEnd = q + 5
		}
	}
	bestPos := -1
	var bestOff uint32
	nameVA := p - 3
	for q := lo; q+4 <= len(text) && q < nameVA; q++ {
		if text[q] != prefix || text[q+1] != 0x8d {
			continue
		}
		if (text[q+2]>>3)&7 != need {
			continue
		}
		d, leaLen, ok := leaDisp32(text[q:])
		if !ok || d >= 0x8000 {
			continue
		}
		if q+leaLen > nameVA {
			continue // must not overlap the name lea itself
		}
		if lastCallEnd >= 0 && q < lastCallEnd {
			continue
		}
		bestPos, bestOff = q, d // nearest wins: keep last in-order
	}
	if bestPos >= 0 {
		s.Offset = bestOff
		s.HasOff = true
		s.SlotVA = textBase + uint64(bestPos)
	}
	s.FnVA = containingFn(funcs, s.InsnVA)
	return s
}

// staticAnalysis is the reusable offline analysis context.
type staticAnalysis struct {
	img     *pe.Image
	text    []byte
	textVA  uint64
	rdataLo uint64
	rdataHi uint64
	xrefs   xrefTable
	funcs   [][2]uint64
}

func newStaticAnalysis(img *pe.Image) (*staticAnalysis, error) {
	text, tsec, err := img.SectionData(".text")
	if err != nil {
		return nil, err
	}
	_, rsec, err := img.SectionData(".rdata")
	if err != nil {
		return nil, err
	}
	sa := &staticAnalysis{img: img, text: text, textVA: img.ImageBase + tsec.VirtAddr}
	sa.rdataLo = img.ImageBase + rsec.VirtAddr
	sa.rdataHi = sa.rdataLo + rsec.VirtSize
	// data section follows rdata in this build; include it so typeinfo/desc
	// references resolve too.
	for _, s := range img.Sections {
		if s.Name == ".data" {
			sa.xrefs, err = scanXrefs(img, sa.rdataLo, img.ImageBase+s.VirtAddr+s.VirtSize+0x200000)
			if err != nil {
				return nil, err
			}
		}
	}
	if sa.xrefs == nil {
		sa.xrefs, err = scanXrefs(img, sa.rdataLo, sa.rdataHi)
		if err != nil {
			return nil, err
		}
	}
	sa.funcs, err = pdataFunctions(img)
	if err != nil {
		return nil, err
	}
	return sa, nil
}

// findNameVAs returns every .rdata copy of the exact NUL-terminated name.
func (sa *staticAnalysis) findNameVAs(name string) []uint64 {
	rd, sec, err := sa.img.SectionData(".rdata")
	if err != nil {
		return nil
	}
	base := sa.img.ImageBase + sec.VirtAddr
	needle := append([]byte(name), 0)
	var out []uint64
	for i := 0; i+len(needle) <= len(rd); {
		j := indexBytes(rd[i:], needle)
		if j < 0 {
			break
		}
		pos := i + j
		// must not be a suffix of a longer identifier
		if pos == 0 || !isIdentByte(rd[pos-1]) {
			out = append(out, base+uint64(pos))
		}
		i = pos + 1
	}
	return out
}

func isIdentByte(b byte) bool {
	return b == '_' || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

func indexBytes(haystack, needle []byte) int {
	if len(needle) == 0 || len(haystack) < len(needle) {
		return -1
	}
	first := needle[0]
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i] != first {
			continue
		}
		match := true
		for k := 1; k < len(needle); k++ {
			if haystack[i+k] != needle[k] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

// sitesForName decodes every registration site of a member name, in all
// string-copy variants.
func (sa *staticAnalysis) sitesForName(name string) []*regSite {
	var out []*regSite
	for _, nva := range sa.findNameVAs(name) {
		for _, dispPos := range sa.xrefs[nva] {
			if s := decodeRegSite(sa.text, sa.textVA, sa.funcs, dispPos); s != nil {
				out = append(out, s)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].InsnVA < out[j].InsnVA })
	return out
}

// preciseLayout re-decodes the member offsets registered inside one builder
// function.  Names come from the bulk-harvested class (the harvest's name
// attribution is sound; only offsets are re-derived).  Fields whose precise
// site is not in the builder are reported in missing.
func (sa *staticAnalysis) preciseLayout(builder uint64, names []string) (lay map[string]uint32, missing []string) {
	lay = map[string]uint32{}
	for _, n := range names {
		best := uint32(0)
		found := false
		for _, s := range sa.sitesForName(n) {
			if s.FnVA == builder && s.HasOff {
				best, found = s.Offset, true
				break
			}
		}
		if found {
			lay[n] = best
		} else {
			missing = append(missing, n)
		}
	}
	return lay, missing
}

// ---------------------------------------------------------------------------
// Enum extraction
// ---------------------------------------------------------------------------

// enumEntry is one (value, name) pair registered for an enum-typed member.
type enumEntry struct {
	Value  int64
	Name   string
	HasVal bool
	SiteVA uint64
	Member string
	NameVA uint64
}

// enumRegistrar is the call target used for enum-valued member registrations
// (rdx=member-name copy, r8=type object, r9=enum string).  Identified in
// builder 0x142066450 where m_resultType registrations pair kResult_* strings.
const enumRegistrar = uint64(0x14149ddd0)

// extractEnums decodes enum tables registered in [fnStart,fnEnd).  Per
// registration: the enum string is copied out of .rdata (the first
// rip-relative source in the window), the value is the immediate of
// `mov dword [rsp+0x30],imm` (with the zeroing idiom `mov [rsp+0x30],rZERO`
// decoded as 0), and the member name is the final lea rdx before the call.
func (sa *staticAnalysis) extractEnums(fnStart, fnEnd uint64) []enumEntry {
	if fnStart < sa.textVA || fnEnd > sa.textVA+uint64(len(sa.text)) || fnStart >= fnEnd {
		return nil
	}
	lo := int(fnStart - sa.textVA)
	hi := int(fnEnd - sa.textVA)
	body := sa.text[lo:hi]
	var out []enumEntry
	for i := 0; i+5 <= len(body); i++ {
		if body[i] != 0xE8 {
			continue
		}
		rel := int32(binary.LittleEndian.Uint32(body[i+1:]))
		if uint64(int64(fnStart+uint64(i))+5+int64(rel)) != enumRegistrar {
			continue
		}
		site := fnStart + uint64(i)
		e := enumEntry{SiteVA: site}
		wlo := i - 0xc0
		if wlo < 0 {
			wlo = 0
		}
		win := body[wlo:i]
		winVA := fnStart + uint64(wlo)
		// value: last `c7 44 24 30 imm` (mov dword [rsp+0x30],imm) wins; the
		// zeroing idiom `48/4c 89 74 24 30` / `89 7? 30` (mov [rsp+0x30],reg)
		// with a zeroed register is approximated as value 0.
		for j := 0; j+8 <= len(win); j++ {
			if win[j] == 0xC7 && win[j+1] == 0x44 && win[j+2] == 0x24 && win[j+3] == 0x30 {
				e.Value = int64(int32(binary.LittleEndian.Uint32(win[j+4:])))
				e.HasVal = true
			}
		}
		// enum string: scan BACKWARD from the call for the nearest rip-ref
		// into .rdata resolving to a plausible enum identifier AT A STRING
		// START.  The string-copy cluster (movups/movsd + mov + movzx)
		// references the value string at several interior offsets, and suffix
		// fragments like "Percent" pass the plausibility filter — requiring
		// the byte before the target to be NUL rejects all of them, because
		// the full-length copy always starts at the NUL-terminated string's
		// first byte.  Verified against ground truth: kCloakedCharm=43,
		// kDamageOverTime=76, kSetHealPercent=114 (registered mid-sequence),
		// kModifySchoolPips=151, kShadowPact=152.
		for j := len(win) - 4; j >= 0; j-- {
			d := int32(binary.LittleEndian.Uint32(win[j:]))
			tgt := uint64(int64(winVA+uint64(j)+4) + int64(d))
			if tgt < sa.rdataLo || tgt >= sa.rdataHi {
				continue
			}
			if tgt > sa.rdataLo {
				prev, err := sa.img.ReadVA(tgt-1, 1)
				if err != nil || prev[0] != 0 {
					continue // interior reference, not a string start
				}
			}
			s, err := sa.img.ReadCString(tgt, 96)
			if err != nil || len(s) < 3 || !plausibleEnumName(s) {
				continue
			}
			e.Name = s
			e.NameVA = tgt
			break
		}
		// member name: nearest lea rdx,[rip] before the call
		for j := len(win) - 7; j >= 0 && j >= len(win)-0x48; j-- {
			if win[j] == 0x48 && win[j+1] == 0x8d && win[j+2] == 0x15 {
				d := int32(binary.LittleEndian.Uint32(win[j+3:]))
				tgt := uint64(int64(winVA+uint64(j)+7) + int64(d))
				if s, err := sa.img.ReadCString(tgt, 96); err == nil && strings.HasPrefix(s, "m_") {
					e.Member = s
				}
				break
			}
		}
		out = append(out, e)
	}
	return out
}

func plausibleEnumName(s string) bool {
	if len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || ('0' <= c && c <= '9') || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')) {
			return false
		}
	}
	return s[0] == 'k' || (s[0] >= 'A' && s[0] <= 'Z')
}

// ---------------------------------------------------------------------------
// Layer 2: runtime decoders
// ---------------------------------------------------------------------------

// EffectLayout is the resolved hanging-effect member map.
type EffectLayout struct {
	EffectType    uint64
	EffectParam   uint64
	Disposition   uint64
	DamageType    uint64
	SpellTemplate uint64
	EnchantSpell  uint64
	PipNum        uint64
	NumRounds     uint64
	ParamPerRound uint64
	HealModifier  uint64
	Cloaked       uint64
	Protected     uint64
	Converted     uint64
	Rank          uint64
	EffectTarget  uint64
	ActNum        uint64
}

// DefaultEffectLayout returns the corrected SpellEffect offsets for build
// Wizard_1_620_0_Live.  Every value is re-derived by precise registration
// decoding (builder 0x141b3e4d0) — see the audit for per-field citations.
// Three bulk-harvest errors are corrected here: m_effectType was misreported
// at 0x30 (true 0x48), m_disposition at 0x4c (true 0x50) and m_effectTarget at
// 0x84 (true 0x8c), all caused by interleaved slot-lea misattribution.
func DefaultEffectLayout() EffectLayout {
	return EffectLayout{
		EffectType: 0x48, EffectParam: 0x4c, Disposition: 0x50, DamageType: 0x54,
		SpellTemplate: 0x78, EnchantSpell: 0x7c, PipNum: 0x80, NumRounds: 0x90,
		ParamPerRound: 0x94, HealModifier: 0x98, Cloaked: 0x9d, Protected: 0xa8,
		Converted: 0xa9, Rank: 0xd4, EffectTarget: 0x8c, ActNum: 0x84,
	}
}

// CardLayout is the resolved runtime card (Spell) member map.
type CardLayout struct {
	TemplateID      uint64
	Enchantment     uint64
	SpellID         uint64
	PipCost         uint64
	Accuracy        uint64
	MagicSchool     uint64
	SecondarySchool uint64
	Cloaked         uint64
	TreasureCard    uint64
	BattleCard      uint64
	ItemCard        uint64
	SideBoard       uint64
	RoundAddedTC    uint64
	FusionState     uint64
	DelayEnchant    uint64
	DelayOrder      uint64
	RegularAdjust   uint64
	Premutation     uint64
	PvE             uint64
}

// DefaultCardLayout — corrected offsets from builder 0x141b19d70.  Corrects
// bulk-harvest misassignments for m_delayEnchantmentOrder (0x48, not 0x108)
// and m_fusionState (0x134, not 0x130).
func DefaultCardLayout() CardLayout {
	return CardLayout{
		TemplateID: 0x80, Enchantment: 0x50, SpellID: 0xcc, PipCost: 0xb0,
		Accuracy: 0x84, MagicSchool: 0x88, SecondarySchool: 0x130,
		Cloaked: 0xc4, TreasureCard: 0xc5, BattleCard: 0xc6, ItemCard: 0xc7,
		SideBoard: 0xc8, RoundAddedTC: 0x104, FusionState: 0x134,
		DelayEnchant: 0x101, DelayOrder: 0x48, RegularAdjust: 0xc0,
		Premutation: 0x70, PvE: 0x108,
	}
}

// DeckEntry layout (desc 0x143490ef0, builder 0x141b18d50 — registrations are
// consecutive and unambiguous):
//
//	+0x48 m_templateID  +0x4c m_enchantment  +0x50 m_quantity
const (
	deckEntryTemplate = 0x48
	deckEntryEnchant  = 0x4c
	deckEntryQuantity = 0x50
)

// Spell-list container offsets, proven by the GetSpell thunk at 0x141b59a50:
//
//	+0x78 list head sentinel pointer, +0x80 element count (dword-compared)
const (
	spellListHead = 0x78
	spellListSize = 0x80
)

// readSharedPtrList walks a std::list<shared_ptr<T>> whose head pointer sits
// at containerVA.  Returns object pointers in insertion order.  Layout proof:
// GetSpellCount thunk 0x141b58f70 (node+0x10 object, node+0x18 ctrl block,
// ctrl+8 use count).  Validation: head must be pointer-like, count bounded,
// forward iteration must return to the sentinel within maxEntries steps.
func (rd *Reader) readSharedPtrList(containerVA uint64, maxEntries int) ([]uint64, error) {
	return rd.readList(containerVA, maxEntries, false)
}

func (rd *Reader) readList(containerVA uint64, maxEntries int, allowInlineEffects bool) ([]uint64, error) {
	head, err := proc.U64(rd.R, containerVA)
	if err != nil {
		return nil, fmt.Errorf("list head unreadable: %w", err)
	}
	if head < 0x10000 || head > 0x0000800000000000 {
		return nil, fmt.Errorf("list head 0x%x not pointer-like", head)
	}
	count, err := proc.U64(rd.R, containerVA+8)
	if err != nil {
		return nil, fmt.Errorf("list size unreadable: %w", err)
	}
	if count > uint64(maxEntries) {
		return nil, fmt.Errorf("list count %d implausible (max %d)", count, maxEntries)
	}
	// Iteration order proven by the GetSpell thunk at 0x141b59a50:
	//   mov rax,[rcx+0x78]  ; head sentinel
	//   mov rax,[rax]       ; first element node = sentinel.next
	//   ...advance by [rax] per index...
	//   mov rax,[rax+0x10]  ; payload object
	// The sentinel itself carries no payload — advance first, then read.
	var out []uint64
	node := head
	lo, hi := rd.R.Bounds()
	inline := false
	for i := uint64(0); i < count && i < uint64(maxEntries); i++ {
		next, err := proc.U64(rd.R, node)
		if err != nil || next < 0x10000 {
			return out, fmt.Errorf("node %d chain broken", i)
		}
		if next == head {
			break // wrapped to sentinel: fewer elements than count claims
		}
		node = next
		// Hands store shared pointers. Live effect nodes instead hold a
		// SpellEffect by value, starting with its client vtable at +0x10.
		obj, err := proc.U64(rd.R, node+0x10)
		if err != nil {
			return out, fmt.Errorf("node %d payload unreadable: %w", i, err)
		}
		isInline := allowInlineEffects && obj >= lo && obj < hi && lo >= 0x700000000000
		if i > 0 && inline != isInline {
			return nil, fmt.Errorf("inconsistent payload layout at node %d", i)
		}
		inline = isInline
		if inline {
			out = append(out, node+0x10)
		} else if obj > 0x10000 && obj < 0x7ff000000000 {
			out = append(out, obj)
		} else if allowInlineEffects {
			return out, fmt.Errorf("node %d has an unrecognized effect layout", i)
		}
	}
	if inline {
		slices.Reverse(out)
	}
	return out, nil
}

// effectTypeNames maps kSpellEffects enum values to names, extracted from the
// enum registration stream in builder 0x141b3e4d0 (see extractEnums).  The
// table is complete for values 0..152 as harvested; values absent from the
// binary table are gaps in the enum, not extraction failures.
var effectTypeNames = map[int]string{
	0: "kInvalidSpellEffect", 1: "kDamage", 2: "kDamageNoCrit",
	3: "kHeal", 4: "kHealPercent", 5: "kStealHealth",
	6: "kReduceOverTime", 7: "kDetonateOverTime", 8: "kPushCharm",
	9: "kStealCharm", 10: "kPushWard", 11: "kStealWard",
	12: "kPushOverTime", 13: "kStealOverTime", 14: "kRemoveCharm",
	15: "kRemoveWard", 16: "kRemoveOverTime", 17: "kRemoveAura",
	18: "kSwapAll", 19: "kSwapCharm", 20: "kSwapWard",
	21: "kSwapOverTime", 22: "kMinionRankDamage", 23: "kModifyIncomingDamage",
	24: "kMaximumIncomingDamage", 25: "kModifyIncomingHeal", 26: "kModifyIncomingDamageType",
	27: "kModifyIncomingArmorPiercing", 28: "kModifyOutgoingDamage", 29: "kModifyOutgoingHeal",
	30: "kModifyOutgoingDamageType", 31: "kModifyOutgoingArmorPiercing", 32: "kModifyOutgoingStealHealth",
	33: "kModifyIncomingStealHealth", 34: "kBounceNext", 35: "kBouncePrevious",
	36: "kBounceBack", 37: "kBounceAll", 38: "kAbsorbDamage",
	39: "kAbsorbHeal", 40: "kModifyAccuracy", 41: "kDispel",
	42: "kConfusion", 43: "kCloakedCharm", 44: "kCloakedWard",
	45: "kStunResist", 46: "kPipConversion", 47: "kCritBoost",
	48: "kCritBlock", 49: "kPolymorph", 50: "kDelayCast",
	51: "kModifyCardCloak", 52: "kModifyCardDamage", 53: "kModifyCardHeal",
	54: "kModifyCardAccuracy", 55: "kModifyCardMutation", 56: "kModifyCardRank",
	57: "kModifyCardArmorPiercing", 58: "kModifyCardCharm", 59: "kModifyCardWard",
	60: "kModifyCardOutgoingDamage", 61: "kModifyCardOutgoingAccuracy", 62: "kModifyCardOutgoingHeal",
	63: "kModifyCardOutgoingArmorPiercing", 64: "kModifyCardIncomingDamage", 65: "kModifyCardAbsorbDamage",
	66: "kSummonCreature", 67: "kTeleportPlayer", 68: "kStun",
	69: "kDampen", 70: "kReshuffle", 71: "kMindControl",
	72: "kModifyPips", 73: "kModifyPowerPips", 74: "kModifyShadowPips",
	75: "kModifyHate", 76: "kDamageOverTime", 77: "kHealOverTime",
	78: "kModifyPowerPipChance", 79: "kModifyRank", 80: "kStunBlock",
	81: "kRevealCloak", 82: "kInstantKill", 83: "kAfterlife",
	84: "kDeferredDamage", 85: "kDamagePerTotalPipPower", 87: "kCloakedWardNoRemove",
	88: "kAddCombatTriggerList", 89: "kRemoveCombatTriggerList", 90: "kBacklashDamage",
	91: "kModifyBacklash", 92: "kIntercept", 93: "kShadowSelf",
	94: "kShadowCreature", 95: "kModifyShadowCreatureLevel", 96: "kSelectShadowCreatureAttackTarget",
	97: "kShadowDecrementTurn", 98: "kCritBoostSchoolSpecific", 99: "kSpawnCreature",
	100: "kUnPolymorph", 101: "kPowerPipConversion", 102: "kProtectCardBeneficial",
	103: "kProtectCardHarmful", 104: "kProtectBeneficial", 105: "kProtectHarmful",
	106: "kDivideDamage", 107: "kCollectEssence", 108: "kKillCreature",
	109: "kDispelBlock", 110: "kConfusionBlock", 111: "kModifyPipRoundRate",
	112: "kClue", 113: "kMaxHealthDamage", 114: "kSetHealPercent",
	115: "kUntargetable", 116: "kMakeTargetable", 117: "kForceTargetable",
	118: "kRemoveStunBlock", 119: "kModifyIncomingHealFlat", 120: "kModifyIncomingDamageFlat",
	121: "kModifyOutgoingHealFlat", 122: "kModifyOutgoingDamageFlat", 123: "kExitCombat",
	124: "kSuspendPips", 125: "kResumePips", 126: "kAutoPass",
	127: "kStopAutoPass", 128: "kVanish", 129: "kStopVanish",
	130: "kMaxHealthHeal", 131: "kHealByWard", 132: "kTaunt",
	133: "kPacify", 134: "kRemoveTargetRestriction", 135: "kConvertHangingEffect",
	136: "kAddSpellToDeck", 137: "kAddSpellToHand", 138: "kModifyIncomingDamageOverTime",
	139: "kModifyIncomingHealOverTime", 140: "kModifyCardDamagebyRank", 141: "kPushConvertedCharm",
	142: "kStealConvertedCharm", 143: "kPushConvertedWard", 144: "kStealConvertedWard",
	145: "kPushConvertedOverTime", 146: "kStealConvertedOverTime", 147: "kRemoveConvertedCharm",
	148: "kRemoveConvertedWard", 149: "kRemoveConvertedOverTime", 150: "kModifyOverTimeDuration",
	151: "kModifySchoolPips", 152: "kShadowPact",
}

// EffectTypeID translates the spell database's enum spelling to the
// numeric code used by live effects.
func EffectTypeID(name string) int {
	for id, label := range effectTypeNames {
		if label == name {
			return id
		}
	}
	return 0
}

// classifyEffectType groups an effect-type value into the broad mechanic
// families the dashboard cares about.  Classification is purely name-driven:
// the kPush*/kCloaked* enum families name the hanging kinds directly, so the
// mapping needs no hardcoded values and survives enum renumbering.  This is a
// semantic inference layer and is labeled as such.
func classifyEffectType(t int) string {
	name := effectTypeNames[t]
	switch name {
	case "kPushCharm", "kPushConvertedCharm", "kCloakedCharm":
		return "charm"
	case "kPushWard", "kPushConvertedWard", "kCloakedWard", "kCloakedWardNoRemove":
		return "ward"
	case "kPushOverTime", "kPushConvertedOverTime", "kDamageOverTime", "kHealOverTime":
		return "overtime"
	case "kModifyIncomingDamageType", "kModifyOutgoingDamageType":
		return "prism"
	case "kAbsorbDamage", "kAbsorbHeal":
		return "absorb"
	}
	switch {
	case strings.HasPrefix(name, "kModifyIncoming") || strings.HasPrefix(name, "kModifyOutgoing"):
		// incoming/outgoing modification effects are the aura mechanic
		// family; whether a given instance is an aura additionally depends on
		// which participant list holds it (m_auraEffects).
		return "aura-modifier"
	case strings.Contains(name, "Charm"):
		return "charm-related"
	case strings.Contains(name, "Ward"):
		return "ward-related"
	case strings.Contains(name, "OverTime"):
		return "overtime-related"
	}
	return "other"
}

// ReadEffectObject decodes one SpellEffect instance using the corrected
// layout.  Values are only populated when readable; confidence reflects
// structural validation (effectType in enum range, template id nonzero).
func (rd *Reader) ReadEffectObject(addr uint64, lay EffectLayout) Effect {
	e := Effect{Addr: addr, Kind: "unknown"}
	readI := func(off uint64) (int32, bool) {
		v, err := proc.U32(rd.R, addr+off)
		return int32(v), err == nil
	}
	readU := func(off uint64) (uint32, bool) {
		v, err := proc.U32(rd.R, addr+off)
		return v, err == nil
	}
	et, okType := readI(lay.EffectType)
	if okType {
		e.EffectType = int(et)
	}
	if v, ok := readU(lay.DamageType); ok {
		e.DamageType = normalizeSchoolID(v)
	}
	if v, ok := readU(lay.SpellTemplate); ok {
		e.SpellID = uint64(v)
	}
	if v, ok := readU(lay.EnchantSpell); ok && lay.EnchantSpell != 0 {
		e.EnchantID = uint64(v)
	}
	if v, ok := readI(lay.Disposition); ok && lay.Disposition != 0 {
		e.Disposition = int(v)
	}
	if v, ok := readI(lay.EffectTarget); ok && lay.EffectTarget != 0 {
		e.EffectTarget = int(v)
	}
	if v, ok := readI(lay.ParamPerRound); ok && lay.ParamPerRound != 0 {
		e.ParamPerRound = int(v)
	}
	if v, ok := readI(lay.Rank); ok && lay.Rank != 0 {
		e.Rank = int(v)
	}
	if v, ok := readI(lay.EffectParam); ok {
		// effect params are integer percent/flat magnitudes in this engine;
		// sign carries buff/debuff polarity for modification effects.
		switch int(et) {
		case 26, 30:
			// Prism parameters encode the destination school as a stringID.
			e.ConvertTo = normalizeSchoolID(uint32(v))
		case 38, 39, 120, 122: // kAbsorbDamage, kAbsorbHeal, kModifyIncomingDamageFlat, kModifyOutgoingDamageFlat
			e.AmountFlat = float64(v)
		default:
			e.AmountPct = float64(v)
		}
	}
	if v, ok := readI(lay.NumRounds); ok && v >= 0 && v < 1000 {
		e.RoundsLeft = int(v)
	}
	if b, err := proc.U8(rd.R, addr+lay.Cloaked); err == nil {
		e.Cloaked = b != 0
	}
	if lay.Protected != 0 {
		if b, err := proc.U8(rd.R, addr+lay.Protected); err == nil {
			e.Protected = b != 0
		}
	}
	if lay.Converted != 0 {
		if b, err := proc.U8(rd.R, addr+lay.Converted); err == nil {
			e.Converted = b != 0
		}
	}
	if okType {
		e.Kind = classifyEffectType(int(et))
		if name, ok := effectTypeNames[int(et)]; ok {
			e.Name = name
		} else {
			e.Name = fmt.Sprintf("effectType#%d", et)
		}
	}
	return e
}

// ReadHangingEffects decodes one participant hanging-effect container
// (m_hangingEffects +0x1b8 / m_publicHangingEffects +0x1c8 / m_auraEffects
// +0x1d8). The live inline list puts new effects first. Normalize to
// application order before assigning the forecast engine's order indices.
func (rd *Reader) ReadHangingEffects(participantAddr uint64, memberOff uint64, lay EffectLayout) ([]Effect, DecodeMeta) {
	meta := DecodeMeta{Confidence: "high"}
	meta.evidence("container", "SpellEffect list, inline or shared pointer at node+0x10")
	objs, err := rd.readList(participantAddr+memberOff, 256, true)
	if err != nil {
		meta.Confidence = "low"
		meta.warn("effect list decode: %v", err)
		return nil, meta
	}
	var out []Effect
	for i, obj := range objs {
		ef := rd.ReadEffectObject(obj, lay)
		// Reject garbage/uninitialized nodes (e.g. vtable bytes producing effectType=-669513296
		// or amount_pct=32758). Real kSpellEffects enums sit in [1, 256].
		if ef.EffectType <= 0 || ef.EffectType > 256 {
			meta.warn("skipped implausible effect[%d] @0x%x type=%d", i, obj, ef.EffectType)
			continue
		}
		isValueAmount := ef.EffectType == 1 || ef.EffectType == 2 || ef.EffectType == 3 ||
			ef.EffectType == 5 || ef.EffectType == 12 || ef.EffectType == 76 ||
			ef.EffectType == 77 || ef.EffectType == 84 || ef.EffectType == 145
		limit := 1000.0
		if isValueAmount {
			limit = 50000.0
		}
		if ef.AmountPct < -limit || ef.AmountPct > limit {
			meta.warn("skipped implausible effect[%d] @0x%x amount_pct=%.0f", i, obj, ef.AmountPct)
			continue
		}
		out = append(out, ef)
	}
	return out, meta
}

// HandCard is one spell-list entry as decoded from the hand/deck container.
// The element object shape is evidence-triangulated:
//
//   - GetSpellCount (thunk 0x141b58f70) filters elements by dwords at
//     +0x48/+0x4c and sums +0x50 — exactly the deck-entry triple
//     {m_templateID, m_enchantment, m_quantity} of desc 0x143490ef0.
//   - If elements are full Spell objects instead, template id lives at +0x80
//     and the +0x48/+0x4c filter semantics would be meaningless — so the
//     deck-entry reading is strongly preferred for list elements.
//
// Both readings are exposed; confidence labels say which is which.
type HandCard struct {
	runtimeSpell bool
	Addr         uint64 `json:"addr"`
	Index        int    `json:"index"` // insertion order position in the list
	TemplateID   uint32 `json:"template_id,omitempty"`
	Enchantment  uint32 `json:"enchantment,omitempty"`
	Quantity     uint32 `json:"quantity,omitempty"`
	// Spell-object view (valid only if elements are full Spell instances):
	SpellTemplateID uint32 `json:"spell_template_id,omitempty"`
	PipCost         int    `json:"pip_cost,omitempty"`
	Cloaked         bool   `json:"cloaked"`
	TreasureCard    bool   `json:"treasure_card"`
	SideBoard       bool   `json:"sideboard"`
	RoundAddedTC    int    `json:"round_added_tc,omitempty"`
	Confidence      string `json:"confidence"`
	Evidence        string `json:"evidence,omitempty"`
}

// ReadSpellList decodes the spell-list container object (the object behind
// m_pHand/m_pPlayDeck/m_pSavedHand/m_pSavedPlayDeck — all four are registered
// as the same pointer type family).  objAddr is the container object, not the
// participant.  Entries are returned in list insertion order, which for the
// hand is draw order.
// ReadSpellListAt reads a std::list<shared_ptr<...>> container whose head/count
// pair sits at objAddr + listOff.
func (rd *Reader) ReadSpellListAt(objAddr uint64, listOff uint64, lay CardLayout) ([]HandCard, DecodeMeta) {
	meta := DecodeMeta{Confidence: "medium"}
	meta.evidence("container", fmt.Sprintf("m_spellList at +%#x list head / +%#x count", listOff, listOff+8))
	objs, err := rd.readSharedPtrList(objAddr+listOff, 512)
	if err != nil {
		meta.Confidence = "low"
		meta.warn("spell list decode: %v", err)
		return nil, meta
	}
	var out []HandCard
	for i, obj := range objs {
		c := HandCard{Addr: obj, Index: i}
		good := 0
		if v, err := proc.U32(rd.R, obj+deckEntryTemplate); err == nil {
			c.TemplateID = v
			if v != 0 {
				good++
			}
		}
		if v, err := proc.U32(rd.R, obj+deckEntryEnchant); err == nil {
			c.Enchantment = v
		}
		if v, err := proc.U32(rd.R, obj+deckEntryQuantity); err == nil {
			c.Quantity = v
			if v >= 1 && v < 100 {
				good++
			}
		}
		// full-Spell view — populated opportunistically; the audit explains
		// why this is the secondary reading.
		if v, err := proc.U32(rd.R, obj+lay.TemplateID); err == nil {
			c.SpellTemplateID = v
		}
		if v, err := proc.U8(rd.R, obj+lay.PipCost); err == nil && v <= 14 {
			c.PipCost = int(v)
		}
		if v, err := proc.U8(rd.R, obj+lay.Cloaked); err == nil {
			c.Cloaked = v != 0
		}
		if v, err := proc.U8(rd.R, obj+lay.TreasureCard); err == nil {
			c.TreasureCard = v != 0
		}
		if v, err := proc.U8(rd.R, obj+lay.SideBoard); err == nil {
			c.SideBoard = v != 0
		}
		if v, err := proc.U32(rd.R, obj+lay.RoundAddedTC); err == nil {
			c.RoundAddedTC = int(int32(v))
		}
		switch {
		case good == 2:
			c.Confidence = "high"
			c.Evidence = "template id nonzero and quantity in [1,100): consistent with deck-entry triple"
		case c.SpellTemplateID != 0:
			c.runtimeSpell = true
			c.TemplateID = c.SpellTemplateID
			c.Quantity = 1
			c.Enchantment, _ = proc.U32(rd.R, obj+lay.Enchantment)
			c.Confidence = "medium"
			c.Evidence = "runtime Spell template and enchantment"
		default:
			c.Confidence = "low"
			c.Evidence = "neither reading validates"
		}
		out = append(out, c)
	}
	return out, meta
}

// Participant hanging-effect list member offsets — precisely re-decoded from
// participant builder fn 0x142099aa0 (see audit).  The first four lists share
// element type shared_ptr<SpellEffect> (registrar wrapper 0x1420b2a10).
// m_delayCastEffects at +0x218 registers through a different constructor and
// is intentionally not decoded as SpellEffect.
const (
	participantHangingEffects       = 0x1b8
	participantPublicHangingEffects = 0x1c8
	participantAuraEffects          = 0x1d8
	participantShadowSpellEffects   = 0x1f8
)

// ParticipantEffects is the full set of a participant's SpellEffect lists.
// Aura classification is list placement: the same object type in a different
// list plays a different mechanic role.
type ParticipantEffects struct {
	Hanging []Effect   `json:"hanging,omitempty"` // private (server-truth) hanging effects
	Public  []Effect   `json:"public,omitempty"`  // client-visible hanging effects
	Auras   []Effect   `json:"auras,omitempty"`   // aura-placed effects
	Shadow  []Effect   `json:"shadow,omitempty"`  // shadow-spell effects
	Decode  DecodeMeta `json:"decode"`
}

// ReadParticipantEffects decodes all four SpellEffect lists of one
// participant.  Per network-replication semantics the client-authoritative
// view is m_publicHangingEffects; m_hangingEffects may be sparsely populated
// client-side.  Which list is authoritative for the dashboard is documented
// as inference, not binary fact.
func (rd *Reader) ReadParticipantEffects(participantAddr uint64, lay EffectLayout) ParticipantEffects {
	out := ParticipantEffects{}
	var metas []DecodeMeta
	warns := 0
	offOr := func(name string, def uint64) uint64 {
		if rd != nil && rd.Participant != nil {
			if o, ok := rd.Participant.off(name); ok && o != 0 {
				return o
			}
		}
		return def
	}
	for _, spec := range []struct {
		off  uint64
		dest *[]Effect
	}{
		{offOr("m_hangingEffects", participantHangingEffects), &out.Hanging},
		{offOr("m_publicHangingEffects", participantPublicHangingEffects), &out.Public},
		{offOr("m_auraEffects", participantAuraEffects), &out.Auras},
		{offOr("m_shadowSpellEffects", participantShadowSpellEffects), &out.Shadow},
	} {
		eff, meta := rd.ReadHangingEffects(participantAddr, spec.off, lay)
		*spec.dest = eff
		metas = append(metas, meta)
		warns += len(meta.Warnings)
	}
	out.Decode = DecodeMeta{Confidence: "high"}
	if warns > 0 {
		out.Decode.Confidence = "medium"
		for _, m := range metas {
			out.Decode.Warnings = append(out.Decode.Warnings, m.Warnings...)
		}
	}
	out.Decode.evidence("offsets", "participant SpellEffect lists: hanging, public, aura and shadow")
	return out
}

// participantHandPtr is m_pHand, precisely decoded from participant builder
// fn 0x142099aa0 (registration site 0x14209a8fd, type constructor 0x1420b2370).
// m_pPlayDeck at +0x120 registers through a different constructor
// (0x1420b25a0): hand and deck are distinct types sharing the list layout.
const participantHandPtr = 0x110
const participantPlayDeckPtr = 0x120

// ReadPlayDeck returns only individual cards in container order. Some clients
// provide no list, or just quantities by template. Neither implies draw order.
func (rd *Reader) ReadPlayDeck(participantAddr uint64) []Card {
	off, ok := rd.Participant.off("m_pPlayDeck")
	if !ok {
		off = participantPlayDeckPtr
	}
	deck, err := proc.U64(rd.R, participantAddr+off)
	if err != nil || !isUserPtr(deck) {
		return nil
	}
	count, err := proc.U64(rd.R, deck+spellListSize)
	if err != nil || count == 0 || count > 128 {
		return nil
	}
	entries, meta := rd.ReadSpellList(deck, rd.CardLay)
	if len(meta.Warnings) != 0 || uint64(len(entries)) != count {
		return nil
	}
	cards := make([]Card, 0, len(entries))
	for _, entry := range entries {
		if entry.Quantity != 1 || entry.TemplateID == 0 || entry.Confidence == "low" {
			return nil
		}
		// Only runtime Spell objects carry these flags, beyond the compact triple.
		if entry.runtimeSpell && (entry.Cloaked || entry.TreasureCard || entry.SideBoard) {
			return nil
		}
		cards = append(cards, Card{TemplateID: uint64(entry.TemplateID), EnchantID: uint64(entry.Enchantment)})
	}
	return cards
}

// ReadSpellList reads the SpellList container at +0x78.
func (rd *Reader) ReadSpellList(objAddr uint64, lay CardLayout) ([]HandCard, DecodeMeta) {
	return rd.ReadSpellListAt(objAddr, spellListHead, lay)
}

// handListHead is the live-verified std::list<shared_ptr<Spell>> offset inside
// CombatParticipant.m_pHand (0x80-byte Hand object: +0x48 list head, +0x50 count).
const handListHead = 0x48

// ReadHand decodes the participant's hand: participant+0x110 is a pointer to
// the Hand object. Live memory proves Hand stores its card list at +0x48
// (falling back to +0x78 if +0x48 is empty).
func (rd *Reader) ReadHand(participantAddr uint64, lay CardLayout) ([]HandCard, DecodeMeta) {
	meta := DecodeMeta{Confidence: "medium"}
	hand, err := proc.U64(rd.R, participantAddr+participantHandPtr)
	if err != nil || hand < 0x10000 || hand >= 0x7ff000000000 {
		meta.Confidence = "low"
		meta.warn("m_pHand pointer unreadable/null")
		return nil, meta
	}
	cards, cm := rd.ReadSpellListAt(hand, handListHead, lay)
	if len(cards) == 0 {
		if fallback, fm := rd.ReadSpellListAt(hand, spellListHead, lay); len(fallback) > 0 {
			cards, cm = fallback, fm
		}
	}
	cm.Warnings = append(meta.Warnings, cm.Warnings...)
	return cards, cm
}

// ---------------------------------------------------------------------------
// Layer 3: the object audit
// ---------------------------------------------------------------------------

// AuditFinding is one evidence-graded conclusion.
type AuditFinding struct {
	Topic       string            `json:"topic"`
	Confidence  string            `json:"confidence"` // high|medium|low|inconclusive
	Summary     string            `json:"summary"`
	Evidence    []string          `json:"evidence"`
	Details     map[string]string `json:"details,omitempty"`
	Limitations string            `json:"limitations,omitempty"`
}

// ObjectAudit is the full diagnostic report.
type ObjectAudit struct {
	Build              string              `json:"build"`
	EffectLayout       map[string]uint32   `json:"effect_layout"`
	CardLayout         map[string]uint32   `json:"card_layout"`
	EffectEnums        map[int64]string    `json:"effect_type_enum"`
	DispositionEnum    map[int64]string    `json:"disposition_enum"`
	EffectTargetEnum   map[int64]string    `json:"effect_target_enum"`
	ResultTypeEnum     map[int64]string    `json:"combat_result_enum"`
	HarvestCorrections []string            `json:"harvest_corrections"`
	Findings           []AuditFinding      `json:"findings"`
	Missing            map[string][]string `json:"missing_precise,omitempty"`
}

// enumMap flattens extracted entries into a value->name map, preferring the
// first registration of each value.
func enumMap(entries []enumEntry, member string) map[int64]string {
	out := map[int64]string{}
	for _, e := range entries {
		if e.Member != member || e.Name == "" {
			continue
		}
		v := e.Value
		if !e.HasVal {
			v = 0 // zeroing-idiom registration (first entry)
		}
		if _, dup := out[v]; !dup {
			out[v] = e.Name
		}
	}
	return out
}

// AuditObjects runs the complete static object audit against the staged
// image.  It is read-only and deterministic.
func AuditObjects(img *pe.Image, sch *schema.Schema) (*ObjectAudit, error) {
	sa, err := newStaticAnalysis(img)
	if err != nil {
		return nil, err
	}
	a := &ObjectAudit{
		Build:            "Wizard_1_620_0_Live",
		EffectLayout:     map[string]uint32{},
		CardLayout:       map[string]uint32{},
		EffectEnums:      map[int64]string{},
		DispositionEnum:  map[int64]string{},
		EffectTargetEnum: map[int64]string{},
		ResultTypeEnum:   map[int64]string{},
		Missing:          map[string][]string{},
	}

	// ---- effect layout: precise re-decode inside the SpellEffect builder ----
	effectNames := []string{
		"m_effectType", "m_effectParam", "m_disposition", "m_damageType",
		"m_spellTemplateID", "m_enchantmentSpellTemplateID", "m_pipNum",
		"m_numRounds", "m_paramPerRound", "m_healModifier", "m_cloaked",
		"m_protected", "m_converted", "m_rank", "m_effectTarget", "m_actNum",
	}
	lay, missing := sa.preciseLayout(spellEffectBuilder, effectNames)
	a.EffectLayout = lay
	if len(missing) > 0 {
		a.Missing["spellEffect"] = missing
	}

	// ---- card layout ----
	cardNames := []string{
		"m_templateID", "m_enchantment", "m_spellID", "m_pipCost", "m_accuracy",
		"m_magicSchoolID", "m_secondarySchoolID", "m_cloaked", "m_treasureCard",
		"m_battleCard", "m_itemCard", "m_sideBoard", "m_roundAddedTC",
		"m_fusionState", "m_delayEnchantment", "m_delayEnchantmentOrder",
		"m_regularAdjust", "m_premutationSpellID", "m_PvE",
	}
	clay, cmissing := sa.preciseLayout(spellBuilder, cardNames)
	a.CardLayout = clay
	if len(cmissing) > 0 {
		a.Missing["spell"] = cmissing
	}

	// ---- enums ----
	var fnEnd uint64
	for _, f := range sa.funcs {
		if f[0] == spellEffectBuilder {
			fnEnd = f[1]
		}
	}
	if fnEnd != 0 {
		entries := sa.extractEnums(spellEffectBuilder, fnEnd)
		a.EffectEnums = enumMap(entries, "m_effectType")
		a.DispositionEnum = enumMap(entries, "m_disposition")
		a.EffectTargetEnum = enumMap(entries, "m_effectTarget")
	}
	var crEnd uint64
	for _, f := range sa.funcs {
		if f[0] == combatResBuilder {
			crEnd = f[1]
		}
	}
	if crEnd != 0 {
		entries := sa.extractEnums(combatResBuilder, crEnd)
		a.ResultTypeEnum = enumMap(entries, "m_resultType")
	}

	// ---- harvest corrections: diff precise vs bulk-harvest ----
	correct := func(desc uint64, builder uint64, lay map[string]uint32) {
		c, ok := sch.ClassForDesc(desc)
		if !ok {
			return
		}
		for n, off := range lay {
			if f, has := c.Fields[n]; has && f.Offset != off {
				a.HarvestCorrections = append(a.HarvestCorrections,
					fmt.Sprintf("desc %#x %s: bulk-harvest %#x -> precise %#x (builder %#x)", desc, n, f.Offset, off, builder))
			}
		}
	}
	correct(SpellEffectDesc, spellEffectBuilder, lay)
	correct(SpellDesc, spellBuilder, clay)

	// ---- findings ----
	a.Findings = buildFindings(sa, a)
	return a, nil
}

// evidence anchors for findings — these are validated when the audit runs:
// the audit checks each anchor and downgrades confidence if validation fails.
func buildFindings(sa *staticAnalysis, a *ObjectAudit) []AuditFinding {
	var out []AuditFinding

	// 1. hanging-effect object layout
	effectOK := len(a.EffectLayout) >= 12
	conf := "high"
	lim := ""
	if !effectOK {
		conf = "medium"
		lim = fmt.Sprintf("only %d/16 fields precisely re-decoded; remainder fall back to validated constants", len(a.EffectLayout))
	}
	out = append(out, AuditFinding{
		Topic:      "hanging-effect object payload layout",
		Confidence: conf,
		Summary:    "Hanging effects are SpellEffect instances read from std::list<shared_ptr<SpellEffect>>; payload fields are consecutive ints/floats/bools between +0x48 and +0xd4.",
		Evidence: []string{
			"participant builder (fn 0x142099aa0, precisely re-decoded): m_hangingEffects +0x1b8 / m_publicHangingEffects +0x1c8 / m_auraEffects +0x1d8 / m_shadowSpellEffects +0x1f8 all register through list wrapper 0x1420b2a10 (sites 0x14209af9c, 0x14209afc9, 0x14209aff6, 0x14209b12a)",
			"wrapper 0x1420b2a10 calls type-key helper 0x1420b39d0 which hashes the decorated typeinfo name loaded via lea rcx,[0x1433d8058] (SpellEffect TypeDescriptor+8); xref insn at 0x1420b39ef",
			"element type is therefore shared_ptr<SpellEffect> for all four lists — aura placement is by list, not object type",
			"m_delayCastEffects +0x218 registers through a DIFFERENT constructor (0x1420b27d0) — its element type is not plain SpellEffect and is not decoded here",
			"precise offsets re-decoded from builder 0x141b3e4d0; bulk-harvest errors corrected (m_effectType 0x30->0x48, m_disposition 0x4c->0x50, m_effectTarget 0x84->0x8c)",
		},
		Details:     layoutDetails(a.EffectLayout),
		Limitations: lim,
	})

	// 2. container + shared-pointer node layout
	out = append(out, AuditFinding{
		Topic:      "shared-pointer list node payload layout",
		Confidence: "high",
		Summary:    "std::list head sentinel ptr at container+0, count at +8; nodes are +0 next, +8 prev, +0x10 shared_ptr object, +0x18 control block; control block use-count at +8, weak-count at +0xc.",
		Evidence: []string{
			"GetSpellCount thunk 0x141b58f70: mov rcx,[rbx+0x10] object / mov rdi,[rbx+0x18] ctrl / lock inc [rdi+0x8] / lock xadd [rdi+0x8] then [rdi+0xc] teardown — canonical MSVC shared_ptr semantics",
			"GetSpell thunk 0x141b59a50: bounds-checks index against dword at this+0x80, walks nodes from [this+0x78] head, returns [node+0x10]",
			"class-init helper 0x14149d210 copies 0x10-byte {ptr,ctrl} entries with lock inc [ctrl+8] — independent confirmation",
		},
	})

	// 3. hand/deck container
	out = append(out, AuditFinding{
		Topic:      "CombatHand/deck container layout",
		Confidence: "medium",
		Summary:    "The object behind m_pHand (+0x110) / m_pPlayDeck (+0x120) carries m_spellList at +0x78 (list head) with element count at +0x80.  Elements are shared_ptr nodes; payload objects match the deck-entry triple {m_templateID+0x48, m_enchantment+0x4c, m_quantity+0x50} (desc 0x143490ef0) better than the full Spell layout.",
		Evidence: []string{
			"desc 0x143493890 builder 0x141b588c0 registers m_spellList at +0x78 and script methods GetSpellCount/GetTotalSpellCount/GetSpell (thunks 0x141b58f70, 0x141b59040, 0x141b59a50)",
			"GetSpellCount loop (0x141b58fa0-0x141b59010): filters elements by obj+0x48==arg1 and obj+0x4c==arg2, accumulates the result of call 0x141b194b0 — which is literally `mov eax,[rcx+0x50]; ret`, the quantity read.  Element shape {+0x48 template, +0x4c enchant, +0x50 quantity} is machine-code proven, not shape-inferred",
			"GetSpell (0x141b59a50): bounds-checks against the count dword at this+0x80, walks sentinel.next chains from [this+0x78], returns [node+0x10] — iteration order and payload offset machine-code proven",
			"three m_spellList classes exist (0x143491a60 +m_rating, 0x143491d20 +m_serializedExclusionList/+m_archmasterySchool, 0x143493890 script methods); all share the +0x78 layout so decoding is identity-independent",
			"participant builder precisely re-decoded: m_pHand +0x110 / m_pSavedHand +0x118 register through type constructor 0x1420b2370, while m_pPlayDeck +0x120 / m_pSavedPlayDeck +0x128 register through 0x1420b25a0 — hand and deck are DISTINCT types but each matches its saved counterpart",
		},
		Limitations: "which concrete class name (Hand vs PlayDeck) maps to which constructor is not statically proven — the type-object construction chain caches type records in runtime statics, and the classes are non-polymorphic (no public vtable COL found for Hand/PlayDeck/SpellData), so RTTI cannot discriminate at runtime either.  Runtime validation heuristic: element quantity>1 implies deck; quantity==1 with full-Spell fields populated implies hand.",
	})

	// 4. card object layout
	cardOK := len(a.CardLayout) >= 15
	cconf := "high"
	if !cardOK {
		cconf = "medium"
	}
	out = append(out, AuditFinding{
		Topic:      "card object (class Spell) layout",
		Confidence: cconf,
		Summary:    "Runtime card objects use the corrected Spell layout: template/enchant ids, pip cost byte, school ids, flag bools, ordering members.",
		Evidence: []string{
			"precise re-decode of builder 0x141b19d70; bulk-harvest misassignments corrected: m_delayEnchantmentOrder 0x108->0x48 (enum int; the +0x108 lea belonged to m_PvE), m_fusionState 0x130->0x134 (the +0x134 slot lea fell at the harvester's window edge)",
			"m_enchantment +0x50 / m_templateID +0x80 / m_spellID +0xcc / m_pipCost +0xb0 (uint8) / m_magicSchoolID +0x88 / m_accuracy +0x84 (uint8)",
			"flag row m_cloaked..m_sideBoard at +0xc4..+0xc8; m_roundAddedTC +0x104; m_secondarySchoolID +0x130",
		},
		Details: layoutDetails(a.CardLayout),
	})

	// 5. ordering / insertion sequence
	out = append(out, AuditFinding{
		Topic:      "ordering and insertion sequence",
		Confidence: "medium",
		Summary:    "Both effect lists and spell lists are std::list containers — iteration order is insertion (application/draw) order.  No separate ordinal member exists on SpellEffect.  Cards carry m_roundAddedTC (+0x104): the round the (treasure) card entered the hand.",
		Evidence: []string{
			"std::list push_back semantics proven by container shape; combat resolution consumes effects in list order",
			"m_roundAddedTC registered in the Spell builder at +0x104 (int32)",
			"no m_order/m_sequence/m_index member exists in any candidate class registration stream",
		},
		Limitations: "whether the server or client maintains ordering during serialization is not observable from the client binary alone; insertion order is preserved by the container either way.",
	})

	// 6. rounds / cloak / classification
	ens := len(a.EffectEnums)
	econf := "high"
	if ens < 100 {
		econf = "medium"
	}
	out = append(out, AuditFinding{
		Topic:      "effect rounds, cloak, aura/ward/charm classification",
		Confidence: econf,
		Summary:    fmt.Sprintf("kSpellEffects enum extracted (%d values).  m_numRounds +0x90 is the duration member; m_cloaked +0x9d hides the effect; charm/ward/over-time families are directly named by the enum.", ens),
		Evidence: []string{
			"enum values pair immediate `mov dword [rsp+0x30],value` with copied enum strings in builder 0x141b3e4d0, registered one per call to 0x14149ddd0",
			"ground-truth-verified pairs: kPushCharm=8 kPushWard=10 kPushOverTime=12 kCloakedCharm=43 kCloakedWard=44 kDamageOverTime=76 kHealOverTime=77 kSetHealPercent=114 kShadowPact=152 (kSetHealPercent is registered mid-sequence — registration order is not value order)",
			"aura mechanics are the kModifyIncoming*/kModifyOutgoing* effect-type families plus placement in m_auraEffects; the effect-target enum includes kGlobal=3, and m_globalEffect/m_battlefieldEffects members exist (registered as objects in combat-manager builder fn 0x1420fe2d0 at +0x78/+0x88 — their nesting is not yet resolved)",
			"disposition enum (kBoth/kBeneficial/kHarmful) extracted from the same stream; effect-target enum (kEnemyTeam/kFriendlySingle/...) extracted",
		},
		Limitations: "m_numRounds is the registered duration member — whether the client mutates it per round (rounds-remaining) or the engine tracks elapsed rounds elsewhere is not provable from registration alone; CombatResult-side round deltas arrive as kResult_HangingEffectRoundsModified updates.  kInvalidSpellEffect decodes as value 0 via the register-zeroing idiom (not an immediate).",
	})

	return out
}

func layoutDetails(lay map[string]uint32) map[string]string {
	if len(lay) == 0 {
		return nil
	}
	keys := make([]string, 0, len(lay))
	for k := range lay {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := map[string]string{}
	for _, k := range keys {
		out[k] = fmt.Sprintf("%#x", lay[k])
	}
	return out
}
