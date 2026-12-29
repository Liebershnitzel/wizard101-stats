// Focused tests for the card/hanging-effect decoders and the static audit.
//
// Two layers:
//   - synthetic-memory tests (no external dependencies): validate the MSVC
//     list walker, the SpellEffect object decoder, and the spell-list
//     container decoder against hand-built memory images matching the
//     binary-proven layouts.
//   - binary-validation tests (skip when the staged exe is unavailable):
//     prove the precise registration decoder and enum extraction reproduce
//     ground-truth values verified by hand in disassembly.
package duel

import (
	"encoding/binary"
	"os"
	"testing"

	"wizoracle/internal/pe"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
)

// memBuilder is a convenience for laying out synthetic objects.
type memBuilder struct {
	m *proc.MemReader
}

func newMem(base uint64, size int) *memBuilder {
	return &memBuilder{m: &proc.MemReader{Base: base, Buf: make([]byte, size)}}
}

func (b *memBuilder) u64(va, v uint64) {
	binary.LittleEndian.PutUint64(b.m.Buf[va-b.m.Base:], v)
}
func (b *memBuilder) u32(va uint64, v uint32) {
	binary.LittleEndian.PutUint32(b.m.Buf[va-b.m.Base:], v)
}
func (b *memBuilder) u8(va uint64, v uint8) {
	b.m.Buf[va-b.m.Base] = v
}

const testBase = uint64(0x1_0000_0000)

// buildList wires a std::list<shared_ptr<T>> image: container at contVA
// (head ptr +0, count +8), sentinel and nodes after it.  Returns object
// addresses in insertion order.
func buildList(b *memBuilder, contVA uint64, objs []uint64) {
	sentinel := contVA + 0x10
	b.u64(contVA, sentinel)
	b.u64(contVA+8, uint64(len(objs)))
	nodeVA := sentinel + 0x20
	nodes := make([]uint64, len(objs))
	for i := range objs {
		nodes[i] = nodeVA + uint64(i)*0x20
	}
	// sentinel links: next=first (or self when empty), prev=last
	if len(objs) == 0 {
		b.u64(sentinel, sentinel)
		b.u64(sentinel+8, sentinel)
		return
	}
	b.u64(sentinel, nodes[0])
	b.u64(sentinel+8, nodes[len(nodes)-1])
	for i, nv := range nodes {
		next := sentinel
		if i+1 < len(nodes) {
			next = nodes[i+1]
		}
		prev := sentinel
		if i > 0 {
			prev = nodes[i-1]
		}
		b.u64(nv, next)
		b.u64(nv+8, prev)
		b.u64(nv+0x10, objs[i])
		b.u64(nv+0x18, objs[i]+0x8000) // fake ctrl block, pointer-like
	}
}

func TestSharedPtrListWalk(t *testing.T) {
	b := newMem(testBase, 0x4000)
	objs := []uint64{testBase + 0x2000, testBase + 0x2100, testBase + 0x2200}
	cont := testBase + 0x100
	buildList(b, cont, objs)

	rd := &Reader{R: b.m}
	got, err := rd.readSharedPtrList(cont, 64)
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(got) != len(objs) {
		t.Fatalf("got %d objects want %d", len(got), len(objs))
	}
	for i := range objs {
		if got[i] != objs[i] {
			t.Errorf("element %d: got %#x want %#x (insertion order must be preserved)", i, got[i], objs[i])
		}
	}
}

func TestSharedPtrListRejectsGarbage(t *testing.T) {
	b := newMem(testBase, 0x4000)
	cont := testBase + 0x100
	// null head
	rd := &Reader{R: b.m}
	if _, err := rd.readSharedPtrList(cont, 64); err == nil {
		t.Error("null head must be rejected")
	}
	// implausible count
	b.u64(cont, testBase+0x200)
	b.u64(cont+8, 1<<40)
	if _, err := rd.readSharedPtrList(cont, 64); err == nil {
		t.Error("huge count must be rejected")
	}
	// count larger than chain: walker must stop at sentinel, not run away
	b.u64(cont+8, 10)
	buildList(b, cont, []uint64{testBase + 0x2000})
	// rebuild with count lie: overwrite count to 10 with only 1 node chained
	b.u64(cont+8, 10)
	got, err := rd.readSharedPtrList(cont, 64)
	if err != nil {
		t.Fatalf("short chain should decode gracefully: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("got %d elements, want 1 (sentinel wrap stops iteration)", len(got))
	}
}

// writeEffect lays out a synthetic SpellEffect per the corrected layout.
func writeEffect(b *memBuilder, va uint64, lay EffectLayout, vals map[uint64]uint32) {
	for off, v := range vals {
		b.u32(va+off, v)
	}
}

func TestReadEffectObject(t *testing.T) {
	b := newMem(testBase, 0x8000)
	lay := DefaultEffectLayout()
	obj := testBase + 0x1000
	writeEffect(b, obj, lay, map[uint64]uint32{
		lay.EffectType:    8,  // kPushCharm
		lay.EffectParam:   35, // +35% blade
		lay.DamageType:    2,
		lay.SpellTemplate: 99123,
		lay.NumRounds:     4,
	})
	b.u8(obj+lay.Cloaked, 0)

	rd := &Reader{R: b.m}
	e := rd.ReadEffectObject(obj, lay)
	if e.Name != "kPushCharm" {
		t.Errorf("name: got %q want kPushCharm", e.Name)
	}
	if e.Kind != "charm" {
		t.Errorf("kind: got %q want charm", e.Kind)
	}
	if e.AmountPct != 35 {
		t.Errorf("amount: got %v want 35", e.AmountPct)
	}
	if e.RoundsLeft != 4 {
		t.Errorf("rounds: got %d want 4", e.RoundsLeft)
	}
	if e.SpellID != 99123 {
		t.Errorf("spell id: got %d", e.SpellID)
	}
	if e.DamageType != 2 {
		t.Errorf("damage type: got %d", e.DamageType)
	}
}

func TestClassifyEffectType(t *testing.T) {
	cases := map[int]string{
		8:   "charm",         // kPushCharm
		141: "charm",         // kPushConvertedCharm
		43:  "charm",         // kCloakedCharm
		10:  "ward",          // kPushWard
		143: "ward",          // kPushConvertedWard
		44:  "ward",          // kCloakedWard
		87:  "ward",          // kCloakedWardNoRemove
		12:  "overtime",      // kPushOverTime
		76:  "overtime",      // kDamageOverTime
		77:  "overtime",      // kHealOverTime
		23:  "aura-modifier", // kModifyIncomingDamage
		28:  "aura-modifier", // kModifyOutgoingDamage
		9:   "charm-related", // kStealCharm
		1:   "other",         // kDamage
		0:   "other",         // kInvalidSpellEffect
	}
	for v, want := range cases {
		if got := classifyEffectType(v); got != want {
			t.Errorf("classify(%d=%s): got %q want %q", v, effectTypeNames[v], got, want)
		}
	}
}

func TestReadHangingEffectsEndToEnd(t *testing.T) {
	b := newMem(testBase, 0x8000)
	lay := DefaultEffectLayout()
	// two effects in the participant's hanging list
	part := testBase + 0x200
	cont := part + 0x1b8 // m_hangingEffects
	e1, e2 := testBase+0x1000, testBase+0x1200
	buildList(b, cont, []uint64{e1, e2})
	writeEffect(b, e1, lay, map[uint64]uint32{
		lay.EffectType: 10, lay.EffectParam: 30, lay.SpellTemplate: 101, lay.NumRounds: 2,
	})
	writeEffect(b, e2, lay, map[uint64]uint32{
		lay.EffectType: 76, lay.EffectParam: 210, lay.SpellTemplate: 202, lay.NumRounds: 3,
	})
	b.u8(e2+lay.Cloaked, 1)

	rd := &Reader{R: b.m}
	effects, meta := rd.ReadHangingEffects(part, 0x1b8, lay)
	if len(effects) != 2 {
		t.Fatalf("got %d effects want 2 (meta %+v)", len(effects), meta)
	}
	if effects[0].Name != "kPushWard" || effects[0].Kind != "ward" {
		t.Errorf("e0: %+v", effects[0])
	}
	if effects[1].Name != "kDamageOverTime" || effects[1].Kind != "overtime" {
		t.Errorf("e1: %+v", effects[1])
	}
	if !effects[1].Cloaked {
		t.Error("e1 cloak flag not decoded")
	}
	if effects[0].AmountPct != 30 || effects[1].AmountPct != 210 {
		t.Errorf("amounts wrong: %+v", effects)
	}
	// insertion order = application order: e1 before e2
	if effects[0].Addr != e1 || effects[1].Addr != e2 {
		t.Error("ordering broken")
	}
}

type liveMemory struct{ *proc.MemReader }

func (liveMemory) Bounds() (uint64, uint64) {
	return 0x7ff612000000, 0x7ff617000000
}

func TestInlineEffectsAndRuntimeCard(t *testing.T) {
	b := newMem(testBase, 0x8000)
	rd := &Reader{R: liveMemory{b.m}}
	lay := DefaultEffectLayout()
	part := testBase + 0x200
	head, newer, older := testBase+0x800, testBase+0x1000, testBase+0x1400
	b.u64(part+0x1b8, head)
	b.u64(part+0x1c0, 2)
	b.u64(head, newer)
	b.u64(newer, older)
	b.u64(older, head)
	for _, node := range []uint64{newer, older} {
		b.u64(node+0x10, 0x7ff614000000)
	}
	writeEffect(b, newer+0x10, lay, map[uint64]uint32{
		lay.EffectType: 26, lay.EffectParam: 2330892, lay.DamageType: 78318724, lay.SpellTemplate: 101,
	})
	writeEffect(b, older+0x10, lay, map[uint64]uint32{
		lay.EffectType: 28, lay.EffectParam: 45, lay.SpellTemplate: 102,
	})
	effects, meta := rd.ReadHangingEffects(part, 0x1b8, lay)
	if len(effects) != 2 || effects[0].AmountPct != 45 || effects[1].DamageType != 6 || effects[1].ConvertTo != 5 || effects[1].AmountPct != 0 {
		t.Fatalf("inline effects: %+v (%+v)", effects, meta)
	}

	hand, spell := testBase+0x3000, testBase+0x4000
	card := DefaultCardLayout()
	buildList(b, hand+spellListHead, []uint64{spell})
	b.u32(spell+card.TemplateID, 1788506505)
	b.u32(spell+card.Enchantment, 2141733)
	cards, meta := rd.ReadSpellList(hand, card)
	if len(cards) != 1 || cards[0].TemplateID != 1788506505 || cards[0].Enchantment != 2141733 {
		t.Fatalf("runtime spell: %+v (%+v)", cards, meta)
	}
}

func TestReadSpellListDeckEntries(t *testing.T) {
	b := newMem(testBase, 0x8000)
	lay := DefaultCardLayout()
	containerObj := testBase + 0x3000
	// elements: deck-entry shaped objects {+0x48 template, +0x4c enchant, +0x50 qty}
	c1, c2 := testBase+0x1800, testBase+0x1900
	buildList(b, containerObj+spellListHead, []uint64{c1, c2})
	b.u32(c1+deckEntryTemplate, 55501)
	b.u32(c1+deckEntryEnchant, 0)
	b.u32(c1+deckEntryQuantity, 4)
	b.u32(c2+deckEntryTemplate, 55502)
	b.u32(c2+deckEntryEnchant, 777)
	b.u32(c2+deckEntryQuantity, 1)
	// c2 also carries full-spell data (hand card candidate)
	b.u32(c2+lay.TemplateID, 55502)
	b.u8(c2+lay.PipCost, 6)
	b.u8(c2+lay.TreasureCard, 1)

	rd := &Reader{R: b.m}
	cards, meta := rd.ReadSpellList(containerObj, lay)
	if len(cards) != 2 {
		t.Fatalf("got %d cards want 2 (meta %+v)", len(cards), meta)
	}
	if cards[0].TemplateID != 55501 || cards[0].Quantity != 4 {
		t.Errorf("c0 deck-entry wrong: %+v", cards[0])
	}
	if cards[0].Confidence != "high" {
		t.Errorf("c0 confidence: %q (%s)", cards[0].Confidence, cards[0].Evidence)
	}
	if cards[1].Enchantment != 777 {
		t.Errorf("c1 enchant: %+v", cards[1])
	}
	if cards[1].PipCost != 6 || !cards[1].TreasureCard {
		t.Errorf("c1 spell view: %+v", cards[1])
	}
	if cards[0].Index != 0 || cards[1].Index != 1 {
		t.Error("insertion order indices wrong")
	}
}

func TestPlayDeckRequiresIndividualCards(t *testing.T) {
	b := newMem(testBase, 0x8000)
	rd := &Reader{R: b.m, CardLay: DefaultCardLayout()}
	part, deck := testBase+0x200, testBase+0x3000
	b.u64(part+participantPlayDeckPtr, deck)
	a, bSpell := testBase+0x1000, testBase+0x1200
	buildList(b, deck+spellListHead, []uint64{a, bSpell})
	b.u32(a+deckEntryTemplate, 50)
	b.u32(a+deckEntryQuantity, 1)
	b.u32(bSpell+rd.CardLay.TemplateID, 77)
	if cards := rd.ReadPlayDeck(part); len(cards) != 2 || cards[0].TemplateID != 50 || cards[1].TemplateID != 77 {
		t.Fatalf("unexpected play deck: %+v", cards)
	}
	b.u32(a+deckEntryQuantity, 3)
	if rd.ReadPlayDeck(part) != nil {
		t.Fatal("quantity list treated as a draw pile")
	}
	b.u32(a+deckEntryQuantity, 1)
	b.u8(bSpell+rd.CardLay.Cloaked, 1)
	if rd.ReadPlayDeck(part) != nil {
		t.Fatal("cloaked card in preview")
	}
	b.u8(bSpell+rd.CardLay.Cloaked, 0)
	b.u64(deck+spellListSize, 3)
	if rd.ReadPlayDeck(part) != nil {
		t.Fatal("incomplete list accepted")
	}
}

func TestReadHandViaParticipant(t *testing.T) {
	b := newMem(testBase, 0x8000)
	lay := DefaultCardLayout()
	part := testBase + 0x200
	handObj := testBase + 0x3000
	b.u64(part+participantHandPtr, handObj)
	card := testBase + 0x1800
	buildList(b, handObj+spellListHead, []uint64{card})
	b.u32(card+deckEntryTemplate, 60001)
	b.u32(card+deckEntryQuantity, 1)

	rd := &Reader{R: b.m}
	cards, meta := rd.ReadHand(part, lay)
	if len(cards) != 1 {
		t.Fatalf("hand decode: %d cards meta %+v", len(cards), meta)
	}
	if cards[0].TemplateID != 60001 {
		t.Errorf("card: %+v", cards[0])
	}
}

// --- binary-validation layer ---

func stagedExe(t *testing.T) string {
	t.Helper()
	for _, p := range []string{
		"/home/kali/wizard-101-decompile/staging/bin/WizardGraphicalClient.exe",
		"../../staging/bin/WizardGraphicalClient.exe",
	} {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Skip("staged exe not available")
	return ""
}

func TestPreciseLayoutAgainstBinary(t *testing.T) {
	img, err := pe.Open(stagedExe(t))
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	sa, err := newStaticAnalysis(img)
	if err != nil {
		t.Fatal(err)
	}

	effectNames := []string{
		"m_effectType", "m_effectParam", "m_disposition", "m_damageType",
		"m_spellTemplateID", "m_numRounds", "m_cloaked", "m_rank", "m_effectTarget",
	}
	lay, missing := sa.preciseLayout(spellEffectBuilder, effectNames)
	if len(missing) != 0 {
		t.Errorf("missing precise decodes: %v", missing)
	}
	// ground truth verified by hand in disassembly (see audit evidence)
	want := map[string]uint32{
		"m_effectType": 0x48, "m_effectParam": 0x4c, "m_disposition": 0x50,
		"m_damageType": 0x54, "m_spellTemplateID": 0x78, "m_numRounds": 0x90,
		"m_cloaked": 0x9d, "m_rank": 0xd4, "m_effectTarget": 0x8c,
	}
	for n, w := range want {
		if lay[n] != w {
			t.Errorf("%s: got %#x want %#x", n, lay[n], w)
		}
	}

	cardNames := []string{"m_templateID", "m_enchantment", "m_spellID", "m_pipCost",
		"m_roundAddedTC", "m_fusionState", "m_delayEnchantmentOrder", "m_secondarySchoolID"}
	clay, cmiss := sa.preciseLayout(spellBuilder, cardNames)
	if len(cmiss) != 0 {
		t.Errorf("missing card precise decodes: %v", cmiss)
	}
	cwant := map[string]uint32{
		"m_templateID": 0x80, "m_enchantment": 0x50, "m_spellID": 0xcc,
		"m_pipCost": 0xb0, "m_roundAddedTC": 0x104, "m_fusionState": 0x134,
		"m_delayEnchantmentOrder": 0x48, "m_secondarySchoolID": 0x130,
	}
	for n, w := range cwant {
		if clay[n] != w {
			t.Errorf("card %s: got %#x want %#x", n, clay[n], w)
		}
	}
}

func TestEnumExtractionAgainstBinary(t *testing.T) {
	img, err := pe.Open(stagedExe(t))
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	sa, err := newStaticAnalysis(img)
	if err != nil {
		t.Fatal(err)
	}
	var fnEnd uint64
	for _, f := range sa.funcs {
		if f[0] == spellEffectBuilder {
			fnEnd = f[1]
		}
	}
	if fnEnd == 0 {
		t.Fatal("builder not in pdata")
	}
	entries := sa.extractEnums(spellEffectBuilder, fnEnd)
	em := enumMap(entries, "m_effectType")
	// hand-verified ground truth (value immediates read at registration sites):
	// kSetHealPercent=114 is registered mid-sequence — registration order is
	// not value order; kShadowPact=152 ends the table.
	want := map[int64]string{
		0: "kInvalidSpellEffect", 1: "kDamage", 2: "kDamageNoCrit", 3: "kHeal",
		5: "kStealHealth", 8: "kPushCharm", 10: "kPushWard", 12: "kPushOverTime",
		43: "kCloakedCharm", 44: "kCloakedWard", 76: "kDamageOverTime", 77: "kHealOverTime",
		22: "kMinionRankDamage", 114: "kSetHealPercent", 151: "kModifySchoolPips",
		152: "kShadowPact", 141: "kPushConvertedCharm", 45: "kStunResist", 112: "kClue",
	}
	for v, w := range want {
		if em[v] != w {
			t.Errorf("effect type %d: got %q want %q", v, em[v], w)
		}
	}
	if len(em) < 150 {
		t.Errorf("only %d effect values mapped, want >=150", len(em))
	}
	// static table must agree with extraction — it is generated from it.
	for v, w := range em {
		if effectTypeNames[int(v)] != w {
			t.Errorf("static table mismatch at %d: static %q extracted %q", v, effectTypeNames[int(v)], w)
		}
	}

	dm := enumMap(entries, "m_disposition")
	if dm[0] != "kBoth" || dm[1] != "kBeneficial" || dm[2] != "kHarmful" {
		t.Errorf("disposition wrong: %v", dm)
	}
	tm := enumMap(entries, "m_effectTarget")
	if tm[3] != "kGlobal" || tm[13] != "kAtLeastOneEnemy" || len(tm) != 21 {
		t.Errorf("effect target wrong: %v", tm)
	}
}

func TestAuditObjectsAgainstBinary(t *testing.T) {
	path := stagedExe(t)
	img, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer img.Close()
	// minimal schema stand-in: the audit only diffs corrections when classes
	// are present, and tolerates their absence.
	sch, err := schema.Harvest(img)
	if err != nil {
		t.Fatal(err)
	}
	a, err := AuditObjects(img, sch)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.EffectLayout) < 14 {
		t.Errorf("effect layout incomplete: %d fields", len(a.EffectLayout))
	}
	if len(a.EffectEnums) < 150 {
		t.Errorf("effect enum incomplete: %d", len(a.EffectEnums))
	}
	// the corrections list must pin the two known bulk-harvest failure modes
	var sawEnumCorrection bool
	for _, c := range a.HarvestCorrections {
		if contains(c, "m_effectType") && contains(c, "0x48") {
			sawEnumCorrection = true
		}
	}
	if len(sch.Classes) > 0 && !sawEnumCorrection {
		t.Errorf("expected m_effectType harvest correction in %v", a.HarvestCorrections)
	}
	if len(a.Findings) < 5 {
		t.Errorf("findings incomplete: %d", len(a.Findings))
	}
	for _, f := range a.Findings {
		if f.Confidence == "" || len(f.Evidence) == 0 {
			t.Errorf("finding %q lacks confidence/evidence", f.Topic)
		}
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
