package gamedata

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"image/color"
	"testing"
	"unicode/utf16"
)

func (w *testBitWriter) compactString(s string) {
	w.writeBits(uint64(len(s))<<1, 8)
	for _, b := range []byte(s) {
		w.writeBits(uint64(b), 8)
	}
}

func TestArtUsesManifestAndObjectPortrait(t *testing.T) {
	const object = "ObjectData/World/UnrelatedName.xml"
	const portrait = "GUI/NpcPortraits/Model_A.dds"
	const id = 7654321
	index := &testBitWriter{}
	index.writeObject(classHash("TemplateManifest"), func() {
		index.writeProperty(0x62bcaad0, func() {
			index.writeBits(2, 8) // one compact array entry
			index.writeObject(0x433cd644, func() {
				index.writeProperty(propertyHash("m_filename", "std::string"), func() { index.compactString(object) })
				index.writeProperty(0x89358f3a, func() { index.writeBits(id, 32) })
			})
		})
	})
	manifest := bytes.NewBufferString("BINd\x0f\x00\x00\x00\x01")
	binary.Write(manifest, binary.LittleEndian, uint32(len(index.buf)))
	zw := zlib.NewWriter(manifest)
	zw.Write(index.buf)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	mob := &testBitWriter{}
	mob.writeObject(classHash("ObjectTemplate"), func() {
		mob.writeProperty(propertyHash("m_displayName", "std::string"), func() { mob.compactString("WizardMobs_00000008") })
		mob.writeProperty(0x8976bb77, func() { mob.compactString("|_Shared|WorldData|" + portrait) })
	})
	var lang bytes.Buffer
	binary.Write(&lang, binary.LittleEndian, utf16.Encode([]rune("\ufeff1:WizardMobs\r\n00000008\r\n\r\nTest Creature\r\n")))
	root := writeTestWAD(t, []testMember{
		{name: "TemplateManifest.xml", data: manifest.Bytes()},
		{name: object, data: append([]byte("BINd\x07\x00\x00\x00"), mob.buf...), compress: true},
		{name: "Locale/en-US/WizardMobs.lang", data: lang.Bytes()},
		{name: portrait, data: []byte("DDS ")},
		{name: "GUI/SummonedImages/Test.dds", data: []byte("DDS ")},
	})
	art, err := LoadArt(root)
	if err != nil {
		t.Fatal(err)
	}
	got := art.Enemy(id)
	if got.Name != "Test Creature" || got.URL == "" || got.URL != art.Icon(portrait) {
		t.Fatalf("portrait = %+v", got)
	}
	if art.Enemy(id+1) != (Portrait{}) {
		t.Fatal("unknown id received a portrait")
	}
	if art.Icon("GUI/SummonedImages/test.dds") == "" || art.Icon(object) != "" {
		t.Fatal("unexpected UI index")
	}
	if _, err := art.Texture(foldName(object)); err == nil {
		t.Fatal("exposed a non-UI entry")
	}
}

func TestIconBlocks(t *testing.T) {
	for _, tc := range []struct {
		format string
		alpha  uint64
		want   uint8
	}{
		{"DXT1", 0, 255},
		{"DXT3", 0x0b, 187},
		{"DXT5", 0x0200ff, 218},
	} {
		t.Run(tc.format, func(t *testing.T) {
			data := make([]byte, 128)
			copy(data, "DDS ")
			data[4], data[12], data[16] = 124, 4, 4
			copy(data[84:], tc.format)
			if tc.format != "DXT1" {
				data = binary.LittleEndian.AppendUint64(data, tc.alpha)
			}
			data = append(data, 0, 0xf8, 0x1f, 0, 1, 0, 0, 0)
			img, err := DecodeIcon(data)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != (color.NRGBA{B: 255, A: tc.want}) {
				t.Errorf("pixel = %v", got)
			}
			if _, err := DecodeIcon(data[:len(data)-1]); err == nil {
				t.Fatal("accepted truncated block")
			}
		})
	}
}
