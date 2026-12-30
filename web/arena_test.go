package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesEmbeddedPracticeAssets(t *testing.T) {
	handler := Handler()
	for _, path := range []string{
		"/", "/arena.js", "/forecast.js", "/combatdb.js", "/arena.css",
		"/guide.js", "/guide.css", "/encounters.js", "/creatures.json",
		"/art/fire.webp", "/art/myth.webp", "/art/balance.webp",
		"/art/cards/minotaur.webp", "/art/cards/satyr.webp", "/art/cards/fire-elf.webp",
		"/art/wizards/storm.webp", "/art/wizards/storm-head.webp",
		"/art/creatures/krok-pharaoh.webp", "/art/creatures/vampire.webp",
		"/fonts/cinzel.woff2",
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/arena.js", nil))
	body, err := io.ReadAll(rec.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"/api/forecast"`) {
		t.Fatal("embedded arena.js does not post to /api/forecast")
	}
}
