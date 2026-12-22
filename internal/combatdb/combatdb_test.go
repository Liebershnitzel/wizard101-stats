package combatdb

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"time"
	"wizoracle/internal/gamedata"
)

type testMember struct {
	name     string
	data     []byte
	compress bool
}

func writeTestWAD(t *testing.T, members []testMember) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.wad")
	var out bytes.Buffer
	out.WriteString("KIWAD")
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(members)))
	type rec struct {
		off, size, csize uint32
		comp             bool
		crc              uint32
		name             string
		stored           []byte
	}
	recs := make([]rec, 0, len(members))
	indexLen := 13
	for _, m := range members {
		indexLen += 21 + len(m.name) + 1
	}
	for _, m := range members {
		stored := append([]byte(nil), m.data...)
		if m.compress {
			var zbuf bytes.Buffer
			zw := zlib.NewWriter(&zbuf)
			_, _ = zw.Write(m.data)
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			stored = zbuf.Bytes()
		}
		recs = append(recs, rec{
			off: uint32(indexLen), size: uint32(len(m.data)), csize: uint32(len(stored)),
			comp: m.compress, crc: kiwadChecksumForTest(stored), name: m.name, stored: stored,
		})
		indexLen += len(stored)
	}
	pos := recs[0].off
	for i := range recs {
		recs[i].off = pos
		pos += uint32(len(recs[i].stored))
	}
	for _, r := range recs {
		_ = binary.Write(&out, binary.LittleEndian, r.off)
		_ = binary.Write(&out, binary.LittleEndian, r.size)
		_ = binary.Write(&out, binary.LittleEndian, r.csize)
		if r.comp {
			out.WriteByte(1)
		} else {
			out.WriteByte(0)
		}
		_ = binary.Write(&out, binary.LittleEndian, r.crc)
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(r.name)+1))
		out.WriteString(r.name)
		out.WriteByte(0)
	}
	for _, r := range recs {
		out.Write(r.stored)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func kiwadChecksumForTest(data []byte) uint32 {
	// Reflected IEEE CRC with zero initial register and no final inversion, as
	// documented and tested by internal/gamedata.
	table := [256]uint32{}
	for i := range table {
		crc := uint32(i)
		for j := 0; j < 8; j++ {
			if crc&1 != 0 {
				crc = (crc >> 1) ^ 0xedb88320
			} else {
				crc >>= 1
			}
		}
		table[i] = crc
	}
	var crc uint32
	for _, b := range data {
		crc = table[byte(crc)^b] ^ (crc >> 8)
	}
	return crc
}

type testBitWriter struct {
	buf []byte
	bit int
}

func (w *testBitWriter) writeBits(v uint64, n int) {
	for i := 0; i < n; i++ {
		p := w.bit + i
		for len(w.buf) <= p/8 {
			w.buf = append(w.buf, 0)
		}
		if (v>>uint(i))&1 != 0 {
			w.buf[p/8] |= 1 << uint(p%8)
		}
	}
	w.bit += n
}

func (w *testBitWriter) align() {
	for w.bit%8 != 0 {
		w.writeBits(0, 1)
	}
}

func (w *testBitWriter) writePrefixed(fn func()) {
	start := w.bit
	w.align()
	w.writeBits(0, 32)
	sizePos := (w.bit - 32) / 8
	fn()
	size := w.bit - start
	binary.LittleEndian.PutUint32(w.buf[sizePos:sizePos+4], uint32(size))
}

func (w *testBitWriter) writeProperty(hash uint32, fn func()) {
	w.writePrefixed(func() {
		w.writeBits(uint64(hash), 32)
		fn()
	})
}

func (w *testBitWriter) writeObject(typeHash uint32, fn func()) {
	w.align()
	w.writeBits(uint64(typeHash), 32)
	w.writePrefixed(fn)
}

func (w *testBitWriter) writeBool(v bool) {
	if v {
		w.writeBits(1, 1)
	} else {
		w.writeBits(0, 1)
	}
}

func (w *testBitWriter) writeAligned(v uint64, n int) {
	w.align()
	w.writeBits(v, n)
}

func (w *testBitWriter) writeCompactString(s string) {
	if len(s) >= 128 {
		panic("test writer only supports short compact strings")
	}
	w.writeBits(uint64(len(s)<<1), 8)
	w.align()
	for i := 0; i < len(s); i++ {
		w.writeBits(uint64(s[i]), 8)
	}
}

func (w *testBitWriter) writeCompactLen(n int) {
	if n >= 128 {
		panic("test writer only supports short compact lengths")
	}
	w.writeBits(uint64(n<<1), 8)
}

func newBindWriter() *testBitWriter {
	w := &testBitWriter{}
	w.buf = append(w.buf, []byte("BINd")...)
	w.buf = append(w.buf, 7, 0, 0, 0)
	w.bit = 64
	return w
}

func writeStringProp(w *testBitWriter, member, value string) {
	w.writeProperty(propertyHash(member, "std::string"), func() { w.writeCompactString(value) })
}

func writeIntProp(w *testBitWriter, member string, value int32) {
	w.writeProperty(propertyHash(member, "int"), func() { w.writeAligned(uint64(uint32(value)), 32) })
}

func writeUintProp(w *testBitWriter, member string, value uint32) {
	w.writeProperty(propertyHash(member, "unsigned int"), func() { w.writeAligned(uint64(value), 32) })
}

func writeBoolProp(w *testBitWriter, member string, value bool) {
	w.writeProperty(propertyHash(member, "bool"), func() { w.writeBool(value) })
}

func writeEnumProp(w *testBitWriter, member, typ, value string) {
	w.writeProperty(propertyHash(member, typ), func() { w.writeCompactString(value) })
}

func writeStringListProp(w *testBitWriter, member string, values []string) {
	w.writeProperty(propertyHash(member, "std::string"), func() {
		w.writeCompactLen(len(values))
		for _, s := range values {
			w.writeCompactString(s)
		}
	})
}

func spellEffectObject(w *testBitWriter, amount int32) {
	w.writeObject(classHash("SpellEffect"), func() {
		writeEnumProp(w, "m_effectType", "enum SpellEffect::kSpellEffects", "kDamage")
		writeIntProp(w, "m_effectParam", amount)
		writeEnumProp(w, "m_effectTarget", "enum SpellEffect::kEffectTarget", "kEnemySingle")
		writeStringProp(w, "m_sDamageType", "Fire")
		writeIntProp(w, "m_numRounds", 0)
	})
}

func fixtureSpell() []byte {
	w := newBindWriter()
	w.writeObject(classHash("SpellTemplate"), func() {
		writeStringProp(w, "m_name", "Fire Cat")
		writeStringProp(w, "m_displayName", "Spells_00000129")
		writeStringProp(w, "m_description", "Spell_00000020")
		writeStringProp(w, "m_spellBase", "Fire Cat")
		writeStringProp(w, "m_sMagicSchoolName", "Fire")
		writeStringProp(w, "m_sTypeName", "Damage")
		writeIntProp(w, "m_accuracy", 75)
		writeBoolProp(w, "m_noPvPEnchant", true)
		writeStringListProp(w, "m_nextTierSpells", []string{"Fire Cat - T02"})
		writeStringListProp(w, "m_adjectives", []string{"Fusion_FireCat", "FLAG_TCOK"})
		writeUintProp(w, "m_spellFusion", 1674558)
		w.writeProperty(propertyHash("m_effects", "class SharedPointer<class SpellEffect>"), func() {
			w.writeCompactLen(1)
			w.writeObject(classHash("RandomSpellEffect"), func() {
				writeEnumProp(w, "m_effectType", "enum SpellEffect::kSpellEffects", "kInvalidSpellEffect")
				w.writeProperty(propertyHash("m_effectList", "class SharedPointer<class SpellEffect>"), func() {
					w.writeCompactLen(2)
					spellEffectObject(w, 80)
					spellEffectObject(w, 120)
				})
			})
		})
		w.writeProperty(propertyHash("m_spellRank", "class SharedPointer<class SpellRank>"), func() {
			w.writeObject(classHash("SpellRank"), func() {
				w.writeProperty(propertyHash("m_spellRank", "unsigned char"), func() { w.writeAligned(3, 8) })
				w.writeProperty(propertyHash("m_firePips", "unsigned char"), func() { w.writeAligned(1, 8) })
				w.writeProperty(propertyHash("m_xPipSpell", "bool"), func() { w.writeBool(false) })
			})
		})
		// Unknown 32-bit frame: this must survive as an explicit hash/opaque row.
		w.writeProperty(0xdeadbeef, func() { w.writeAligned(0x11223344, 32) })
	})
	return w.buf
}

func fixtureFusion() []byte {
	w := newBindWriter()
	w.writeObject(classHash("SpellFusionTemplate"), func() {
		writeUintProp(w, "m_templateID", 1674558)
		writeStringProp(w, "m_debugName", "Fusion-FireCat-IceWyvern")
		writeStringProp(w, "m_displayKey", "Spells_00004878")
		w.writeProperty(propertyHash("m_primaryIngredient", "class SpellIngredient*"), func() {
			w.writeObject(classHash("SpellIngredient"), func() {
				writeStringProp(w, "m_adjective", "Fusion_FireCat")
			})
		})
		w.writeProperty(propertyHash("m_secondaryIngredient", "class SpellIngredient*"), func() {
			w.writeObject(classHash("SpellIngredient"), func() {
				writeStringProp(w, "m_adjective", "Fusion_IceWyvern")
			})
		})
	})
	return w.buf
}

func fixtureCreature() []byte {
	w := newBindWriter()
	w.writeObject(classHash("WizGameObjectTemplate"), func() {
		writeUintProp(w, "m_templateID", 1451763)
		writeStringProp(w, "m_displayName", "WizardMobs_00003392")
		writeStringListProp(w, "m_adjectiveList", []string{"BG_MOB_Test.AdjRef"})
		// These are intentionally unknown to gamedata's curated schema.  The
		// combatdb layer should decode them only as hash-corroborated inference.
		w.writeProperty(propertyHash("m_objectName", "std::string"), func() { w.writeCompactString("BG_MOB_Test_01") })
		w.writeProperty(propertyHash("m_primarySchoolName", "std::string"), func() { w.writeCompactString("Fire") })
		w.writeProperty(0xabcdef01, func() { w.writeAligned(0x99, 8) })
	})
	return w.buf
}

func fixtureDuelModifier() []byte {
	w := newBindWriter()
	w.writeObject(classHash("DuelModifierTemplate"), func() {
		writeUintProp(w, "m_templateID", 1480306)
		writeStringProp(w, "m_name", "NoEnchantedTreasureCards")
		writeStringProp(w, "m_description", "Tournaments_00000063")
	})
	return w.buf
}

func buildFixtureWAD(t *testing.T) string {
	t.Helper()
	return writeTestWAD(t, []testMember{
		{name: "Spells/Tiered Spells/Fire Cat.xml", data: fixtureSpell(), compress: true},
		{name: "SpellFusions/Fusion-FireCat-IceWyvern.xml", data: fixtureFusion(), compress: true},
		{name: "ObjectData/Battlegrounds/BG_MOB_Test_01.xml", data: fixtureCreature(), compress: true},
		{name: "DuelModifiers/NoEnchantedTreasureCards.xml", data: fixtureDuelModifier(), compress: true},
	})
}

func TestHashAndClassInferenceVectors(t *testing.T) {
	if got := propertyHash("m_name", "std::string"); got != 0x665cd49c {
		t.Fatalf("m_name hash=%08x", got)
	}
	if got := classHash("SpellTemplate"); got != 0x6f1dc130 {
		t.Fatalf("SpellTemplate class hash=%08x", got)
	}
	if got := classHash("VariableSpellEffect"); got != 0x75244605 {
		t.Fatalf("VariableSpellEffect class hash=%08x", got)
	}
	if got := classHash("ConditionalSpellEffect"); got != 0x5c23ad4e {
		t.Fatalf("ConditionalSpellEffect class hash=%08x", got)
	}
	if got := propertyHash("m_levelRestriction", "int"); got != 0x0a8536c8 {
		t.Fatalf("m_levelRestriction hash=%08x", got)
	}
	if got := propertyHash("m_theTieredSpellGroupInfoData", "class SharedPointer<class TieredSpellGroupInfoData>"); got != 0x46c029bc {
		t.Fatalf("tiered info data hash=%08x", got)
	}
}

func TestBuildFixturePipelineAndCache(t *testing.T) {
	wad := buildFixtureWAD(t)
	cache := filepath.Join(t.TempDir(), "cache.json.gz")
	opt := Options{WADPath: wad, CachePath: cache, Workers: 2, IncludeCreatures: true, GeneratedAt: time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)}
	db, err := Build(opt)
	if err != nil {
		t.Fatal(err)
	}
	if db.Counts.SelectedMembers != 4 || db.Counts.CacheMisses != 4 || db.Counts.CacheHits != 0 {
		t.Fatalf("unexpected first-run counts: %#v", db.Counts)
	}
	if len(db.Spells) != 1 || len(db.Fusions) != 1 || len(db.Creatures) != 1 || len(db.DuelModifiers) != 1 {
		t.Fatalf("unexpected artifact counts spells=%d fusions=%d creatures=%d modifiers=%d", len(db.Spells), len(db.Fusions), len(db.Creatures), len(db.DuelModifiers))
	}
	sp := db.Spells[0]
	if sp.Source.Path != "Spells/Tiered Spells/Fire Cat.xml" || sp.Source.CRC32 == "" {
		t.Fatalf("bad source preservation: %#v", sp.Source)
	}
	if sp.Name != "Fire Cat" || sp.School != "Fire" || sp.Accuracy != 75 {
		t.Fatalf("bad spell projection: %#v", sp)
	}
	if sp.Cost == nil || sp.Cost.RegularPips != 3 || sp.Cost.SchoolPips["fire"] != 1 || sp.Cost.XPip {
		t.Fatalf("bad pip cost: %#v", sp.Cost)
	}
	if sp.Damage == nil || sp.Damage.Direct == nil || sp.Damage.Direct.Min != 80 || sp.Damage.Direct.Max != 120 || sp.Damage.Direct.Method != "random_container_alternative_minmax" {
		t.Fatalf("bad damage projection: %#v", sp.Damage)
	}
	if len(sp.NextTierSpellIDs) != 0 {
		t.Fatalf("fixture next tier unexpectedly resolved: %#v", sp.NextTierSpellIDs)
	}
	foundUnknown := false
	for _, u := range sp.UnknownFields {
		if u.Hash == "0xdeadbeef" && u.PayloadBits == 32 {
			foundUnknown = true
		}
	}
	if !foundUnknown {
		t.Fatalf("unknown fixture field not preserved: %#v", sp.UnknownFields)
	}
	if sp.Tier != nil {
		t.Fatalf("unexpected tier suffix parse on base spell: %#v", sp.Tier)
	}

	f := db.Fusions[0]
	if len(f.ResultSpellIDs) != 1 || f.ResultSpellIDs[0] != sp.ID || f.ResultMatch != "spell_fusion_template_id" {
		t.Fatalf("fusion result not linked: %#v", f)
	}
	if f.PrimaryIngredient == nil || len(f.PrimaryIngredient.CandidateSpellIDs) != 1 || f.PrimaryIngredient.CandidateSpellIDs[0] != sp.ID {
		t.Fatalf("fusion ingredient not linked: %#v", f.PrimaryIngredient)
	}

	cr := db.Creatures[0]
	if cr.TemplateID != 1451763 || cr.Name != "BG_MOB_Test_01" || cr.PrimarySchool != "Fire" {
		t.Fatalf("bad creature projection: %#v", cr)
	}
	if cr.Source.Path != "ObjectData/Battlegrounds/BG_MOB_Test_01.xml" {
		t.Fatalf("creature source path missing: %#v", cr.Source)
	}

	db2, err := Build(opt)
	if err != nil {
		t.Fatal(err)
	}
	if db2.Counts.CacheHits != 4 || db2.Counts.CacheMisses != 0 {
		t.Fatalf("cache not reused: hits=%d misses=%d", db2.Counts.CacheHits, db2.Counts.CacheMisses)
	}
	if db2.Spells[0].Damage.Direct.Max != 120 || db2.Fusions[0].ResultSpellIDs[0] != db2.Spells[0].ID {
		t.Fatalf("cache round trip changed normalized content")
	}
}

func TestAnalyzeDamageFixedSumAndVariablePerPip(t *testing.T) {
	fixed := []*Effect{
		{Class: "SpellEffect", Type: "kDamage", Param: 230, DamageSchool: "Fire", Target: "kEnemySingle", ActNum: 1},
		{Class: "SpellEffect", Type: "kDamage", Param: 230, DamageSchool: "Ice", Target: "kEnemySingle", ActNum: 2},
	}
	d := analyzeDamage(fixed, false)
	if d.Direct == nil || d.Direct.Min != 460 || d.Direct.Max != 460 || d.Direct.Method != "fixed_multi_component_sum" {
		t.Fatalf("bad fixed multi-component damage: %#v", d)
	}

	variable := &Effect{Class: "VariableSpellEffect", Type: "kInvalidSpellEffect"}
	for i := int32(1); i <= 3; i++ {
		variable.Effects = append(variable.Effects, &Effect{Class: "SpellEffect", Type: "kDamage", Param: 100 * i, DamageSchool: "Balance", Target: "kEnemySingle", PipNum: i})
	}
	d = analyzeDamage([]*Effect{variable}, true)
	if d.Direct == nil || d.Direct.Min != 100 || d.Direct.Max != 300 || d.Direct.Method != "variable_per_pip_minmax" || len(d.PerPip) != 3 {
		t.Fatalf("bad variable damage: %#v", d)
	}
	if d.PerPip[1].Pips != 2 || d.PerPip[1].Max != 200 {
		t.Fatalf("bad per-pip row: %#v", d.PerPip)
	}
}

func TestTieredInfoOpaqueInference(t *testing.T) {
	w := &testBitWriter{}
	// Nested object only; no BINd header.
	w.writeObject(classHash("TieredSpellGroupInfoData"), func() {
		w.writeProperty(propertyHash("m_tsGroupIndex", "int"), func() { w.writeAligned(36, 32) })
		w.writeProperty(propertyHash("m_tsGroupTierOneSpellName", "std::string"), func() { w.writeCompactString("3PFrostDragon_Trainable") })
	})
	obj, err := parseOpaqueObject(w.buf)
	if err != nil {
		t.Fatal(err)
	}
	if obj.TypeName != "TieredSpellGroupInfoData" || obj.Fields["group_index"] != int32(36) || obj.Fields["tier_one_spell_name"] != "3PFrostDragon_Trainable" {
		t.Fatalf("bad nested inference: %#v", obj)
	}
}

func TestOpaqueHexMustBeComplete(t *testing.T) {
	if _, complete := opaqueBytes(nil); complete {
		t.Fatal("nil opaque frame reported complete")
	}
	p := &gamedata.BindProperty{
		Hash:   propertyHash("m_levelRestriction", "int"),
		Opaque: &gamedata.OpaqueData{BitLength: 32, HexPrefix: "01"},
	}
	if _, _, ok := inferOpaqueField(p); ok {
		t.Fatal("truncated opaque integer was interpreted as complete")
	}
}

func TestMobishNameTokenization(t *testing.T) {
	for _, v := range []struct {
		name string
		want bool
	}{
		{"ObjectData/AR/AR_SpellMob_ShadowTrickster.xml", true},
		{"ObjectData/Battlegrounds/BG_MOB_Draconian_01.xml", true},
		{"ObjectData/Monstrology Mobs/G14_DM_Malistaire_Boss_MM.xml", true},
		{"ObjectData/AR/AR-ChasmObject.xml", false},
		{"ObjectData/BasicMobileEquipment.xml", false},
	} {
		if got := mobishName(v.name); got != v.want {
			t.Errorf("mobishName(%q)=%v want %v", v.name, got, v.want)
		}
	}
}

func TestTextXMLBecomesExplicitUnsupportedRecord(t *testing.T) {
	wad := writeTestWAD(t, []testMember{{name: "Transformation_TestTemplate.xml", data: []byte(`<Objects><Class Name="class CharacterRaceTable" /></Objects>`)}})
	db, err := Build(Options{WADPath: wad, NoCache: true, IncludeCreatures: true, GeneratedAt: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if len(db.UnsupportedRecords) != 1 || db.UnsupportedRecords[0].XMLRoot != "Objects" || db.UnsupportedRecords[0].Source.Path != "Transformation_TestTemplate.xml" {
		t.Fatalf("bad unsupported record: %#v", db.UnsupportedRecords)
	}
	if db.Validation.Status != "warning" {
		t.Fatalf("unsupported XML should produce warning validation, got %s", db.Validation.Status)
	}
}
