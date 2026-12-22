package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
)

func postJSON(t *testing.T, mux *http.ServeMux, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func doGET(t *testing.T, mux *http.ServeMux, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestForecastSpellFamiliesAndAOE(t *testing.T) {
	srv := New("127.0.0.1:0")
	mux := http.NewServeMux()
	srv.routes(mux)

	cases := []struct {
		name string
		body string
		want int
		typ  string
	}{
		{
			name: "heal",
			body: `{"spell":{"name":"Satyr","school":"Life","type":"healing","min":860,"max":860,"accuracy":90},"caster":{"level":100,"heal_out":25},"target":{"hp":2000}}`,
			want: http.StatusOK,
			typ:  "healing",
		},
		{
			name: "drain",
			body: `{"spell":{"name":"Scarecrow","school":"Death","type":"drain","min":590,"max":590,"accuracy":85,"drain":{"heal_fraction":0.5}},"caster":{"level":100},"target":{"hp":1000}}`,
			want: http.StatusOK,
			typ:  "drain",
		},
		{
			name: "dot",
			body: `{"spell":{"name":"Fire Elf","school":"Fire","type":"damage_over_time","accuracy":75,"over_time":{"total_min":300,"total_max":300,"num_rounds":3}},"caster":{"level":100},"target":{"hp":1000}}`,
			want: http.StatusOK,
			typ:  "damage_over_time",
		},
		{
			name: "multi_hit",
			body: `{"spell":{"name":"Minotaur","school":"Myth","type":"multi_hit","accuracy":80,"multi_hit":{"hits":[{"min":65,"max":65,"school":"Myth"},{"min":390,"max":390,"school":"Myth"}]}},"caster":{"level":100},"target":{"hp":1000}}`,
			want: http.StatusOK,
			typ:  "multi_hit",
		},
		{
			name: "gambit_unsupported",
			body: `{"spell":{"name":"Gambit Test","school":"Ice","type":"gambit","gambit":{"condition":"dot"}},"caster":{},"target":{}}`,
			want: http.StatusUnprocessableEntity,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := postJSON(t, mux, "/api/forecast", tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.want, rec.Body.String())
			}
			if tc.typ != "" {
				doc := jsonDoc(t, rec)
				if doc["spell_type"] != tc.typ {
					t.Fatalf("spell_type=%v want=%q", doc["spell_type"], tc.typ)
				}
			}
		})
	}

	rec := postJSON(t, mux, "/api/forecast/aoe", `{
		"spell":{"name":"Meteor Strike","school":"Fire","min":305,"max":345,"accuracy":75},
		"caster":{"level":100,"damage":50},
		"targets":[{"hp":400},{"hp":1200}],
		"target_ids":["mob-1","boss-1"]
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("aoe status=%d body=%s", rec.Code, rec.Body.String())
	}
	aoe := jsonDoc(t, rec)
	targets, _ := aoe["targets"].([]any)
	if len(targets) != 2 {
		t.Fatalf("expected 2 aoe targets, got %d", len(targets))
	}
	if aoe["all_ko_probability_independent"] == nil || aoe["all_ko_probability_shared_roll"] == nil {
		t.Fatalf("missing aoe KO fields: %v", aoe)
	}
}

func TestInferEndpointsAndSnapshotEnrichment(t *testing.T) {
	srv := New("127.0.0.1:0")
	mux := http.NewServeMux()
	srv.routes(mux)

	obs := `{
		"id":"srv-obs-1",
		"round":1,
		"state":{
			"spell":{"name":"Bolt","school":"Fire","min":100,"max":100,"accuracy":100},
			"caster":{"participant_id":"p1","level":100},
			"target":{"participant_id":"boss-42","level":100}
		},
		"hidden":["resist"],
		"outcome":{"hit":true,"damage":60,"critical":false}
	}`
	rec := postJSON(t, mux, "/api/infer/observe", obs)
	if rec.Code != http.StatusOK {
		t.Fatalf("observe status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = doGET(t, mux, "/api/infer/beliefs")
	if rec.Code != http.StatusOK {
		t.Fatalf("beliefs status=%d", rec.Code)
	}
	bDoc := jsonDoc(t, rec)
	if bDoc["observation_count"].(float64) != 1 {
		t.Fatalf("unexpected observation_count: %v", bDoc)
	}

	rec = doGET(t, mux, "/api/combatlog")
	if rec.Code != http.StatusOK || jsonDoc(t, rec)["count"].(float64) != 1 {
		t.Fatalf("combatlog unexpected: %d %s", rec.Code, rec.Body.String())
	}

	rec = doGET(t, mux, "/api/infer/fixture")
	if rec.Code != http.StatusOK {
		t.Fatalf("fixture status=%d", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "wizoracle-session-fixture.json") {
		t.Fatalf("missing attachment header: %q", rec.Header().Get("Content-Disposition"))
	}
	fix, err := infer.UnmarshalFixture(rec.Body.Bytes())
	if err != nil || len(fix.Observations) != 1 {
		t.Fatalf("fixture round-trip failed: err=%v fix=%+v", err, fix)
	}

	// Snapshot enrichment attaches beliefs and combat_log even without combatdb.
	srv.Publish(&duel.Snapshot{Duel: &duel.Duel{DuelID: 7, Round: 2}})
	var snapDoc map[string]any
	if err := json.Unmarshal(srv.LastSnapshot(), &snapDoc); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if snapDoc["beliefs"] == nil || snapDoc["combat_log"] == nil {
		t.Fatalf("expected beliefs and combat_log in snapshot JSON: %v", snapDoc)
	}

	rec = postJSON(t, mux, "/api/infer/reset?include_log=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("reset status=%d", rec.Code)
	}
	if len(srv.Tracker().Beliefs()) != 0 || len(srv.CombatLog().Events()) != 0 {
		t.Fatalf("reset did not clear beliefs/log")
	}
}
