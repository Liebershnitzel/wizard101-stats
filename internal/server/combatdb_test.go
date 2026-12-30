package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/spelldb"
)

// testSpellDB builds a compact synthetic export covering the integration
// branches: one fixed direct hit, one X-pip spell, one drain, one fusion
// result, one tiered row.
func testSpellDB(t *testing.T) *spelldb.DB {
	t.Helper()
	direct := &combatdb.DamageSummary{
		Direct: &combatdb.DamageEstimate{
			Min: 80, Max: 120, School: "Fire", Target: "kEnemySingle",
			Confidence: "medium", Method: "random_container_alternative_minmax",
		},
		Components: []combatdb.DamageComponent{
			{Amount: 80, EffectType: "kDamage", School: "Fire", Target: "kEnemySingle"},
		},
	}
	db := &combatdb.Database{
		Schema: combatdb.SchemaInfo{Name: "wizoracle.combatdb", Version: combatdb.SchemaVersion, Generator: "test"},
		Spells: []*combatdb.Spell{
			{
				ID: "Fire Cat", Name: "Fire Cat", School: "Fire", TypeName: "Damage",
				Accuracy: 75, Cost: &combatdb.PipCost{RegularPips: 1}, Damage: direct,
				Source: combatdb.SourceRef{Path: "Spells/Tiered Spells/Fire Cat.xml"},
			},
			{
				ID: "Tempest", Name: "Tempest", School: "Storm", TypeName: "Damage",
				Accuracy: 70, Cost: &combatdb.PipCost{RegularPips: 0, XPip: true},
				Damage: &combatdb.DamageSummary{
					Direct: &combatdb.DamageEstimate{
						Min: 80, Max: 1120, School: "Storm", Target: "kEnemyTeamAllAtOnce",
						Confidence: "medium", Method: "variable_per_pip_minmax",
					},
					PerPip: []combatdb.PipDamage{{Pips: 1, Min: 80, Max: 80}},
				},
				Source: combatdb.SourceRef{Path: "Spells/Tiered Spells/Tempest.xml"},
			},
			{
				ID: "Vampire", Name: "Vampire", School: "Death", TypeName: "Steal",
				Accuracy: 85, Cost: &combatdb.PipCost{RegularPips: 4},
				Damage: &combatdb.DamageSummary{
					Direct: &combatdb.DamageEstimate{
						Min: 335, Max: 335, School: "Death", Target: "kEnemySingle",
						Confidence: "high", Method: "fixed_effect",
					},
					Components: []combatdb.DamageComponent{
						{Amount: 335, EffectType: "kStealHealth", School: "Death", Target: "kEnemySingle"},
					},
				},
				Source: combatdb.SourceRef{Path: "Spells/Tiered Spells/Vampire.xml"},
			},
			{
				ID: "Abominable Weaver", Name: "Abominable Weaver", School: "Shadow", TypeName: "Damage",
				Accuracy: 85, Cost: &combatdb.PipCost{RegularPips: 8}, FusionTemplateID: 1702700,
				Damage: direct,
				Tier:   &combatdb.TierInfo{Number: 1, NameInferred: true},
				Source: combatdb.SourceRef{Path: "Spells/Fusion Spells/Abominable Weaver.xml"},
			},
		},
		Fusions: []*combatdb.Fusion{
			{
				ID: "Fusion-AbominableWeaver-Shadow", TemplateID: 1702700,
				DebugName:      "Fusion-AbominableWeaver-Shadow",
				ResultSpellIDs: []string{"Abominable Weaver"},
				ResultMatch:    "spell_fusion_template_id",
				PrimaryIngredient: &combatdb.FusionIngredient{
					Adjective:         "Fusion_AbominableWeaver",
					CandidateSpellIDs: []string{"Winters Web"},
					CandidateMatch:    "adjective",
				},
			},
		},
		Tiered: combatdb.TieredData{
			Groups: []*combatdb.TieredGroup{
				{RecordIndex: 0, TierOneSpell: "Abominable Weaver", Adjectives: []string{"Weaver_Line"}},
			},
			SpellInfos: []*combatdb.TieredSpellInfo{
				{RecordIndex: 0, SpellName: "Abominable Weaver", GroupIndex: 0, TierOneSpellName: "Abominable Weaver"},
			},
		},
	}
	return spelldb.New(db)
}

func muxWithDB(t *testing.T) (http.Handler, *Server) {
	t.Helper()
	srv := New("127.0.0.1:0")
	srv.SetSpellDB(testSpellDB(t), "/tmp/test-combatdb.json.gz", []string{"/tmp/test-combatdb.json.gz"})
	mux := http.NewServeMux()
	srv.routes(mux)
	return mux, srv
}

func getJSON(t *testing.T, mux http.Handler, path string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("%s: decode %q: %v", path, rec.Body.String(), err)
	}
	return rec.Code, doc
}

func TestManualPairUsesLiveSeatsWithoutRevealingCard(t *testing.T) {
	mux, srv := muxWithDB(t)
	d := &duel.Duel{DuelID: 7, Round: 2, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, SubCircle: 5, HP: 500, Hand: []duel.Card{{Name: "Vampire"}}},
		{GID: 9007199254740993, IsPlayer: true, SubCircle: 4, HP: 500},
		{GID: 3, TeamID: 1, HP: 400, Effects: []duel.Effect{{Kind: "ward", EffectType: 23, AmountPct: -50}}},
	}}
	srv.Publish(&duel.Snapshot{Duel: d, LocalPlayerGID: 1})
	before := string(srv.LastSnapshot())
	path := "/api/forecast/pair?duel_id=7&round=2&ally_gid=9007199254740993&spell_id=Fire+Cat"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var pairs []duel.AttackPair
	if json.Unmarshal(rec.Body.Bytes(), &pairs) != nil || len(pairs) != 1 || !pairs[0].AllyFirst ||
		pairs[0].First.Min != 40 || pairs[0].Second.Min != 335 || before != string(srv.LastSnapshot()) {
		t.Fatalf("manual preview %d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{strings.Replace(path, "round=2", "round=3", 1), strings.Replace(path, "9007199254740993", "3", 1)} {
		if code, _ := getJSON(t, mux, bad); code < 400 {
			t.Fatal("accepted stale round or enemy")
		}
	}
	d.Participants = append(d.Participants, duel.Participant{GID: 4, IsPlayer: true, SubCircle: 6, HP: 500}, duel.Participant{GID: 5, IsPlayer: true, SubCircle: 7, HP: 500})
	srv.Publish(&duel.Snapshot{Duel: d, LocalPlayerGID: 1, AllyPredictions: map[uint64][]duel.Prediction{4: {{Card: duel.Card{Name: "Vampire"}}}},
		AllyPreviews: []duel.AllyPreview{{CasterGID: 5, Repeat: true, SpellName: "Fire Cat"}}})
	rec = httptest.NewRecorder()
	path = "/api/forecast/pair?duel_id=7&round=2&pick=5:repeat:0&pick=9007199254740993:manual:Fire+Cat&pick=4:hand:0"
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var party []struct {
		Hits []duel.HitRange `json:"hits"`
	}
	if json.Unmarshal(rec.Body.Bytes(), &party) != nil || len(party) != 1 || len(party[0].Hits) != 4 || party[0].Hits[0].Min != 40 || party[0].Hits[3].Min != 80 {
		t.Fatalf("party %d %s", rec.Code, rec.Body)
	}
	for _, bad := range []string{"4", "4:hand:-1", "4:hand:10", "4:other:0", "5:repeat:1", "4:hand:0&pick=4:hand:0", "1:manual:Fire+Cat"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/forecast/pair?duel_id=7&round=2&pick="+bad, nil))
		if rec.Code != http.StatusBadRequest && rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("invalid pick %s returned %d", bad, rec.Code)
		}
	}
}

func TestCombatDBStatusLoadedAndAbsent(t *testing.T) {
	mux, _ := muxWithDB(t)
	code, doc := getJSON(t, mux, "/api/combatdb/status")
	if code != http.StatusOK || doc["loaded"] != true {
		t.Fatalf("loaded status code=%d doc=%v", code, doc)
	}
	if doc["path"] != "/tmp/test-combatdb.json.gz" {
		t.Fatalf("path %v", doc["path"])
	}
	counts, ok := doc["counts"].(map[string]any)
	if !ok {
		t.Fatalf("counts missing in %v", doc)
	}
	_ = counts

	bare := http.NewServeMux()
	New("127.0.0.1:0").routes(bare)
	code, doc = getJSON(t, bare, "/api/combatdb/status")
	if code != http.StatusOK || doc["loaded"] != false {
		t.Fatalf("absent status code=%d doc=%v", code, doc)
	}
	if _, ok := doc["hint"]; !ok {
		t.Fatal("absent status should carry the generation hint")
	}
}

func TestSpellSearchEndpoints(t *testing.T) {
	mux, _ := muxWithDB(t)
	code, doc := getJSON(t, mux, "/api/spells?q=fire")
	if code != http.StatusOK {
		t.Fatalf("search code=%d", code)
	}
	if doc["total"].(float64) != 1 {
		t.Fatalf("fire total %v", doc["total"])
	}
	results := doc["results"].([]any)
	row := results[0].(map[string]any)
	if row["id"] != "Fire Cat" {
		t.Fatalf("row id %v", row["id"])
	}
	damage := row["damage"].(map[string]any)
	if damage["min"].(float64) != 80 || damage["max"].(float64) != 120 {
		t.Fatalf("damage %v", damage)
	}
	if damage["supported"] != true || damage["input_type"] != "direct_damage" {
		t.Fatalf("damage input metadata %v", damage)
	}

	// X-pip rows must surface as unsupported in the summary rather than
	// pretending to be fixed hits.
	_, doc = getJSON(t, mux, "/api/spells?q=tempest")
	row = doc["results"].([]any)[0].(map[string]any)
	damage = row["damage"].(map[string]any)
	if damage["supported"] != false || damage["input_type"] != "per_pip_scaling" {
		t.Fatalf("tempest input metadata %v", damage)
	}

	// Filters: school + damaging + x_pip.
	_, doc = getJSON(t, mux, "/api/spells?school=storm&x_pip=true")
	if doc["total"].(float64) != 1 {
		t.Fatalf("storm xpip total %v", doc["total"])
	}
	_, doc = getJSON(t, mux, "/api/spells?damaging=true")
	// Fire Cat, Tempest, Vampire, Abominable Weaver all carry direct
	// estimates; Tempest's is per-pip-interpreted but still decoded data.
	if doc["total"].(float64) != 4 {
		t.Fatalf("damaging total %v", doc["total"])
	}

	// Absent database answers 503.
	bare := http.NewServeMux()
	New("127.0.0.1:0").routes(bare)
	rec := httptest.NewRecorder()
	bare.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spells?q=fire", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("absent search status %d", rec.Code)
	}
}

func TestSpellDetailIncludesInputTierAndFusion(t *testing.T) {
	mux, _ := muxWithDB(t)
	code, doc := getJSON(t, mux, "/api/spells/Fire%20Cat")
	if code != http.StatusOK {
		t.Fatalf("detail code=%d", code)
	}
	input := doc["forecast_input"].(map[string]any)
	if input["supported"] != true || input["type"] != "direct_damage" {
		t.Fatalf("fire cat input %v", input)
	}
	spell := input["spell"].(map[string]any)
	if spell["min"].(float64) != 80 || spell["max"].(float64) != 120 || spell["accuracy"].(float64) != 75 {
		t.Fatalf("input spell %v", spell)
	}

	// The fusion result row carries both tier and fusion metadata for
	// future UI.
	code, doc = getJSON(t, mux, "/api/spells/Abominable%20Weaver")
	if code != http.StatusOK {
		t.Fatalf("weaver detail code=%d", code)
	}
	tier, ok := doc["tier"].(map[string]any)
	if !ok || tier["tier_one_spell_name"] != "Abominable Weaver" {
		t.Fatalf("tier detail %v", doc["tier"])
	}
	fusion, ok := doc["fusion"].(map[string]any)
	if !ok {
		t.Fatalf("fusion detail missing %v", doc)
	}
	defs := fusion["definitions"].([]any)
	if len(defs) != 1 {
		t.Fatalf("fusion definitions %v", defs)
	}
	def := defs[0].(map[string]any)
	if def["id"] != "Fusion-AbominableWeaver-Shadow" {
		t.Fatalf("fusion def %v", def)
	}

	// Vampire maps to the canonical drain forecast with pending binary-verification note.
	_, doc = getJSON(t, mux, "/api/spells/Vampire")
	input = doc["forecast_input"].(map[string]any)
	if input["supported"] != true || input["type"] != "drain" {
		t.Fatalf("vampire input %v", input)
	}

	// Unknown id is a 404; name fallback works for unique names.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spells/Not%20A%20Spell", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing spell status %d", rec.Code)
	}
	code, _ = getJSON(t, mux, "/api/spells/fire%20cat")
	if code != http.StatusOK {
		t.Fatalf("unique-name fallback status %d", code)
	}
}

func TestSpellLookupBatchExactNames(t *testing.T) {
	mux, _ := muxWithDB(t)
	body := `{"names":["Fire Cat","Tempest","Not A Spell"]}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/spells/lookup", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("lookup status %d: %s", rec.Code, rec.Body.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	results := doc["results"].(map[string]any)
	fireCat := results["Fire Cat"].(map[string]any)
	if fireCat["match"] != "exact_name" {
		t.Fatalf("fire cat match %v", fireCat)
	}
	detail := fireCat["detail"].(map[string]any)
	if detail["forecast_input"].(map[string]any)["supported"] != true {
		t.Fatalf("fire cat detail %v", detail)
	}
	tempest := results["Tempest"].(map[string]any)
	if tempest["detail"].(map[string]any)["forecast_input"].(map[string]any)["supported"] != false {
		t.Fatalf("tempest must stay unsupported: %v", tempest)
	}
	if results["Not A Spell"].(map[string]any)["match"] != "none" {
		t.Fatalf("unmatched %v", results["Not A Spell"])
	}

	// Duplicate names collapse; empty names drop; method errors are JSON.
	body = `{"names":["Fire Cat","Fire Cat",""]}`
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/spells/lookup", strings.NewReader(body)))
	if rec.Code != http.StatusOK || len(jsonDoc(t, rec)["results"].(map[string]any)) != 1 {
		t.Fatalf("duplicate collapse: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/spells/lookup", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET lookup status %d", rec.Code)
	}
}

func jsonDoc(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return doc
}

func postForecast(t *testing.T, mux http.Handler, body string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/forecast", strings.NewReader(body)))
	return rec
}

func TestForecastResolvesSpellNameFromCombatDB(t *testing.T) {
	mux, _ := muxWithDB(t)

	// A supported name resolves to real client data: even though the request
	// carries a bogus caller range, the database range is authoritative.
	rec := postForecast(t, mux, `{
		"spell_name": "fire cat",
		"spell": {"min": 1, "max": 2, "enchant": 25},
		"caster": {"level": 100, "damage": 0},
		"target": {"hp": 10000}
	}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("resolved forecast status %d: %s", rec.Code, rec.Body.String())
	}
	doc := jsonDoc(t, rec)
	if doc["normal_min"].(float64) != 105 || doc["normal_max"].(float64) != 145 {
		// 80/120 database base +25 enchant, no other modifiers.
		t.Fatalf("normal range %v-%v", doc["normal_min"], doc["normal_max"])
	}
	if doc["accuracy"].(float64) != 75 {
		t.Fatalf("database accuracy %v", doc["accuracy"])
	}
	notes, _ := doc["notes"].([]any)
	found := false
	for _, n := range notes {
		if s, ok := n.(string); ok && strings.Contains(s, "combatdb: spell input resolved") {
			found = true
		}
	}
	if !found {
		t.Fatalf("provenance note missing: %v", notes)
	}

	// An X-pip spell is refused with the honest resolution, not fake damage.
	rec = postForecast(t, mux, `{"spell_name": "Tempest", "caster": {}, "target": {}}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("tempest status %d", rec.Code)
	}
	doc = jsonDoc(t, rec)
	resolution := doc["resolution"].(map[string]any)
	if resolution["type"] != "per_pip_scaling" || resolution["supported"] != false {
		t.Fatalf("tempest resolution %v", resolution)
	}
	inSpell := resolution["spell"].(map[string]any)
	if inSpell["min"].(float64) != 0 || inSpell["max"].(float64) != 0 {
		t.Fatalf("tempest fabricated exact damage %v", inSpell)
	}

	// Tempest with explicit pips resolves through MapPerPipInput.
	rec = postForecast(t, mux, `{"spell_name": "Tempest", "pips": 4, "caster": {"level": 100}, "target": {"hp": 1000}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("tempest with pips=4 status %d: %s", rec.Code, rec.Body.String())
	}
	if jsonDoc(t, rec)["spell_type"] != "per_pip" {
		t.Fatalf("tempest spell_type %v", jsonDoc(t, rec)["spell_type"])
	}

	// Drain is now supported via the canonical drain pipeline.
	rec = postForecast(t, mux, `{"spell_name": "Vampire", "caster": {"level": 100}, "target": {"hp": 1000}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("vampire status %d: %s", rec.Code, rec.Body.String())
	}
	doc = jsonDoc(t, rec)
	if doc["spell_type"] != "drain" || doc["drain"] == nil {
		t.Fatalf("vampire drain forecast missing: %v", doc)
	}

	// Unknown names and unloaded databases are honest errors.
	rec = postForecast(t, mux, `{"spell_name": "Not A Spell", "caster": {}, "target": {}}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unknown name status %d", rec.Code)
	}
	bare := http.NewServeMux()
	New("127.0.0.1:0").routes(bare)
	rec = postForecast(t, bare, `{"spell_name": "Fire Cat", "caster": {}, "target": {}}`)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(jsonDoc(t, rec)["err"].(string), "not loaded") {
		t.Fatalf("unloaded resolution %d %s", rec.Code, rec.Body.String())
	}

	// Id-based resolution works identically.
	rec = postForecast(t, mux, `{"spell_id": "Fire Cat", "caster": {}, "target": {"hp": 10000}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("id resolution status %d: %s", rec.Code, rec.Body.String())
	}
	if jsonDoc(t, rec)["normal_min"].(float64) != 80 {
		t.Fatalf("id-resolved range %v", jsonDoc(t, rec)["normal_min"])
	}

	// Requests without resolution still use the caller's spell object.
	rec = postForecast(t, mux, `{
		"spell": {"name": "Custom", "school": "Fire", "min": 10, "max": 10, "accuracy": 100},
		"caster": {}, "target": {"hp": 10000}
	}`)
	if rec.Code != http.StatusOK || jsonDoc(t, rec)["normal_min"].(float64) != 10 {
		t.Fatalf("caller-provided spell broken %d %s", rec.Code, rec.Body.String())
	}
}

func TestSnapshotEnrichmentAttachesCombatDBMetadata(t *testing.T) {
	_, srv := muxWithDB(t)
	snap := &duel.Snapshot{
		Duel: &duel.Duel{
			Participants: []duel.Participant{
				{
					GID: 2460372771440121775, IsPlayer: true,
					Hand: []duel.Card{
						{Name: "Fire Cat", TemplateID: 1, BaseMin: 80, BaseMax: 120},
						{Name: "Unmatched Card", TemplateID: 2},
					},
				},
			},
		},
		Predictions: []duel.Prediction{
			{Card: duel.Card{Name: "Fire Cat", TemplateID: 1}},
		},
	}
	srv.Publish(snap)
	if !strings.Contains(string(srv.LastSnapshot()), "2460372771440121775") {
		t.Fatal("snapshot enrichment lost precision in participant GID")
	}
	var doc map[string]any
	if err := json.Unmarshal(srv.LastSnapshot(), &doc); err != nil {
		t.Fatal(err)
	}
	enriched, ok := doc["combatdb"].(map[string]any)
	if !ok {
		t.Fatalf("enrichment missing: %s", srv.LastSnapshot())
	}
	spells := enriched["spells"].(map[string]any)
	fireCat, ok := spells["Fire Cat"].(map[string]any)
	if !ok {
		t.Fatalf("fire cat enrichment missing: %v", spells)
	}
	if fireCat["accuracy"].(float64) != 75 {
		t.Fatalf("enriched accuracy %v", fireCat)
	}
	if _, unwanted := spells["Unmatched Card"]; unwanted {
		t.Fatal("unmatched cards must not appear in the enrichment")
	}

	// Without a database the snapshot bytes are untouched.
	bare := New("127.0.0.1:0")
	bare.Publish(snap)
	if strings.Contains(string(bare.LastSnapshot()), "combatdb") {
		t.Fatal("offline server must not emit enrichment")
	}
}

func TestFusionsAndTieredEndpoints(t *testing.T) {
	mux, _ := muxWithDB(t)
	code, doc := getJSON(t, mux, "/api/fusions")
	if code != http.StatusOK || doc["total"].(float64) != 1 {
		t.Fatalf("fusions code=%d total=%v", code, doc["total"])
	}
	row := doc["results"].([]any)[0].(map[string]any)
	if row["id"] != "Fusion-AbominableWeaver-Shadow" {
		t.Fatalf("fusion row %v", row)
	}
	ing := row["primary_ingredient"].(map[string]any)
	if ing["candidate_match"] != "adjective" {
		t.Fatalf("ingredient %v", ing)
	}

	code, doc = getJSON(t, mux, "/api/tiered")
	if code != http.StatusOK || doc["total"].(float64) != 1 {
		t.Fatalf("tiered code=%d total=%v", code, doc["total"])
	}
	group := doc["groups"].([]any)[0].(map[string]any)
	if group["tier_one_spell"] != "Abominable Weaver" {
		t.Fatalf("group %v", group)
	}
	spells, _ := group["spells"].([]any)
	if len(spells) != 1 || spells[0] != "Abominable Weaver" {
		t.Fatalf("group spells %v", spells)
	}
}
