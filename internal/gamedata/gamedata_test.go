package gamedata

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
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
	// Index length depends on path lengths, so first serialize payloads and
	// then backfill offsets after the index size is known.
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
			comp: m.compress, crc: kiwadChecksum(stored), name: m.name, stored: stored,
		})
		indexLen += len(stored)
	}
	// The offsets above assume payloads are contiguous in member order. The
	// first offset is correct; compute subsequent offsets incrementally.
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

func TestKIWADSelectiveIndexAndExtract(t *testing.T) {
	plain := []byte("<root>plain</root>")
	packed := []byte("compressed member payload")
	path := writeTestWAD(t, []testMember{
		{name: "Spells\\Weakness.xml", data: plain},
		{name: `Spells/Tiered Spells/Fire Cat.xml`, data: packed, compress: true},
	})
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(a.Entries) != 2 {
		t.Fatalf("entries=%d", len(a.Entries))
	}
	e, ok := a.Find(`spells/tiered spells/fire cat.xml`)
	if !ok {
		t.Fatal("case-insensitive lookup failed")
	}
	got, err := a.ReadEntry(e)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, packed) {
		t.Fatalf("payload mismatch %q", got)
	}
	if got := a.Entries[0].Name; got != `Spells\Weakness.xml` && got != `Spells/Weakness.xml` {
		t.Fatalf("unexpected first name %q", got)
	}
}

func TestHashVectors(t *testing.T) {
	vectors := []struct {
		member, typ string
		want        uint32
	}{
		{"m_name", "std::string", 0x665cd49c},
		{"m_displayName", "std::string", 0x91d8bc92},
		{"m_effects", sharedSpellEffect, 0x1618d5eb},
		{"m_effectList", sharedSpellEffect, 0x2a265374},
		{"m_effectType", "enum SpellEffect::kSpellEffects", 0x99ad0dbf},
	}
	for _, v := range vectors {
		if got := propertyHash(v.member, v.typ); got != v.want {
			t.Errorf("hash(%s,%s)=%08x want %08x", v.member, v.typ, got, v.want)
		}
	}
	if got := classHash("SpellTemplate"); got != 0x6f1dc130 {
		t.Errorf("SpellTemplate class hash=%08x", got)
	}
	if got := classHash("RandomSpellEffect"); got != 0x71a84daa {
		t.Errorf("RandomSpellEffect class hash=%08x", got)
	}
}

func TestParseMinimalBindSpellName(t *testing.T) {
	var b bytes.Buffer
	b.WriteString("BINd")
	_ = binary.Write(&b, binary.LittleEndian, uint32(7))
	_ = binary.Write(&b, binary.LittleEndian, classHash("SpellTemplate"))
	_ = binary.Write(&b, binary.LittleEndian, uint32(120)) // size field + one 88-bit property
	_ = binary.Write(&b, binary.LittleEndian, uint32(88))
	_ = binary.Write(&b, binary.LittleEndian, propertyHash("m_name", "std::string"))
	b.WriteByte(0x04) // compact string length 2, then byte-aligned bytes
	b.WriteString("Hi")
	doc, err := ParseBind(b.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Root.TypeName != "SpellTemplate" {
		t.Fatalf("type=%q", doc.Root.TypeName)
	}
	p := doc.Root.PropertyMap()["m_name"]
	if p == nil || p.Value != "Hi" {
		t.Fatalf("m_name=%#v", p)
	}
}

func TestNormalizeTextXML(t *testing.T) {
	e := Entry{Name: "x.xml", Size: 20}
	rec, err := NormalizeMember(e, []byte(`<A one="1"><B>text</B></A>`))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Encoding != "xml-text" || rec.XML == nil || rec.XML.Name != "A" {
		t.Fatalf("bad normalized record: %#v", rec)
	}
	if rec.XML.Attrs["one"] != "1" || len(rec.XML.Children) != 1 || rec.XML.Children[0].Text != "text" {
		t.Fatalf("bad XML tree: %#v", rec.XML)
	}
}

func TestKIWADChecksumVector(t *testing.T) {
	if got := kiwadChecksum([]byte("123456789")); got != 0x2dfd2d88 {
		t.Fatalf("kiwadChecksum(123456789)=%08x", got)
	}
}

func TestRepeatedGlobsAreAlternatives(t *testing.T) {
	var sel Selector
	if err := (&sel).Compile(); err != nil {
		t.Fatal(err)
	}
	sel.Globs = []string{"Spells/Weakness.xml", "Spells/Epic.xml"}
	if err := (&sel).Compile(); err != nil {
		t.Fatal(err)
	}
	if !sel.Match(Entry{Name: "Spells/Epic.xml"}) || !sel.Match(Entry{Name: "Spells/Weakness.xml"}) {
		t.Fatal("one of the alternative globs should match")
	}
	if sel.Match(Entry{Name: "Spells/Fire Cat.xml"}) {
		t.Fatal("non-matching member accepted")
	}
}

func TestInventoryCategories(t *testing.T) {
	a := &Archive{Entries: []Entry{
		{Name: "Spells/Tiered Spells/Fire Cat.xml", Size: 1},
		{Name: "SpellFusions/Fusion-A-B.xml", Size: 2},
		{Name: "Badges/Spellements/Fire/x.xml", Size: 3},
		{Name: "TieredSpells.xml", Size: 4},
		{Name: "GameEffectRuleData/x.xml", Size: 5},
		{Name: "FirecatTemplate.xml", Size: 6},
	}}
	inv := BuildInventory(a)
	got := map[string]int{}
	for _, c := range inv.Categories {
		got[c.Name] = c.Count
	}
	for name, want := range map[string]int{
		"tiered_spell_templates":   1,
		"fusion_definitions":       1,
		"spellement_badges":        1,
		"tiered_spellement_config": 1,
		"environment_effect_rules": 1,
		"object_mob_templates":     1,
	} {
		if got[name] != want {
			t.Errorf("%s=%d want %d", name, got[name], want)
		}
	}
}

// bit-write regression helpers. The on-wire format includes alignment padding
// in each size-prefixed frame, and nested objects following a bit-packed bool
// are a historical edge case for this parser.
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

func TestParseBindAlignsObjectsAfterBitPackedPayloads(t *testing.T) {
	w := &testBitWriter{}
	w.buf = append(w.buf, []byte("BINd")...)
	w.buf = append(w.buf, 7, 0, 0, 0)
	w.bit = 64
	w.writeObject(classHash("SpellTemplate"), func() {
		w.writeProperty(propertyHash("m_effects", sharedSpellEffect), func() {
			// Compact length 2: false large-bit plus two in seven bits.
			w.writeBits(2<<1, 8)
			w.writeObject(classHash("SpellEffect"), func() {
				w.writeProperty(propertyHash("m_act", "bool"), func() { w.writeBool(true) })
			})
			w.writeObject(classHash("SpellEffect"), func() {
				w.writeProperty(propertyHash("m_act", "bool"), func() { w.writeBool(false) })
			})
		})
	})
	doc, err := ParseBind(w.buf)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Root.PropertyMap()["m_effects"]
	items, ok := p.Value.([]interface{})
	if !ok || len(items) != 2 {
		t.Fatalf("effects=%#v", p.Value)
	}
	first := items[0].(*BindObject).PropertyMap()["m_act"].Value
	second := items[1].(*BindObject).PropertyMap()["m_act"].Value
	if first != true || second != false {
		t.Fatalf("decoded bools %v,%v", first, second)
	}
}
