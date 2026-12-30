package server

import (
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

func TestSpellIconEndpoint(t *testing.T) {
	// One uncompressed KIWAD member containing a single red TGA pixel.
	const name = "GUI/SummonedImages/Test.tga\x00"
	pixel := []byte{2: 2, 12: 1, 14: 1, 16: 24, 20: 255}
	wad := make([]byte, 34)
	copy(wad, "KIWAD")
	wad[5], wad[9] = 1, 1 // version and member count
	binary.LittleEndian.PutUint32(wad[13:], uint32(len(wad)+len(name)))
	binary.LittleEndian.PutUint32(wad[17:], uint32(len(pixel)))
	binary.LittleEndian.PutUint32(wad[30:], uint32(len(name)))
	binary.LittleEndian.PutUint32(wad[26:], ^crc32.Update(^uint32(0), crc32.IEEETable, pixel))
	path := filepath.Join(t.TempDir(), "Root.wad")
	if err := os.WriteFile(path, append(append(wad, name...), pixel...), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WIZARD101_ROOT_WAD", path)
	mux, srv := muxWithDB(t)
	srv.loadArt()
	sp := &combatdb.Spell{ID: "Example", Name: "Example", ImageName: "Test.tga", TemplateID: 17}
	db := spelldb.New(&combatdb.Database{Spells: []*combatdb.Spell{sp}})
	srv.SetSpellDB(db, "", nil)
	url := srv.buildSpellDetail(db, sp).Summary.IconURL
	if url == "" {
		t.Fatal("missing spell icon URL")
	}
	srv.Publish(&duel.Snapshot{Duel: &duel.Duel{Participants: []duel.Participant{{
		Hand: []duel.Card{{TemplateID: 1<<60 | 17}},
		Effects: []duel.Effect{
			{SpellID: 17},
			{SpellID: 17, EnchantID: 17, Cloaked: true},
			{SpellID: 18, EnchantID: 1<<60 | 17},
		},
	}}}})
	type entry struct {
		Icon        string `json:"icon_url"`
		EnchantName string `json:"enchant_name"`
	}
	var snap struct {
		Duel struct {
			Participants []struct{ Hand, Effects []entry }
		}
	}
	if err := json.Unmarshal(srv.LastSnapshot(), &snap); err != nil {
		t.Fatal(err)
	}
	p := snap.Duel.Participants[0]
	if p.Hand[0].Icon != url || p.Effects[0].Icon != url || p.Effects[1].Icon != "" {
		t.Fatalf("incorrect snapshot artwork: %+v", p)
	}
	if p.Effects[0].EnchantName != "" || p.Effects[1].EnchantName != "" || p.Effects[2].EnchantName != sp.Name {
		t.Fatalf("incorrect effect enchantments: %+v", p.Effects)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", url, nil))
	img, err := png.Decode(rec.Body)
	if err != nil || rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") == "" {
		t.Fatalf("icon response %d %v: %v", rec.Code, rec.Header(), err)
	}
	if r, g, b, a := img.At(0, 0).RGBA(); r != 65535 || g != 0 || b != 0 || a != 65535 {
		t.Fatal("incorrect TGA color")
	}
	for _, path := range []string{"/api/icon?name=../Root.wad", "/api/icon?name=TemplateManifest.xml"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 404 {
			t.Fatalf("%s: %d", path, rec.Code)
		}
	}
}
