package server

import (
	"bytes"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"wizoracle/internal/combat"
)

func forecastMux() http.Handler {
	mux := http.NewServeMux()
	New("127.0.0.1:0").routes(mux)
	return mux
}

func TestForecastEndpointUsesCombatWireFormat(t *testing.T) {
	body := `{
		"spell":{"name":"Fire Cat","school":"Fire","min":80,"max":120,"accuracy":90},
		"caster":{"level":100,"school":"Fire","accuracy":10},
		"target":{"hp":100}
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/forecast", strings.NewReader(body))
	rec := httptest.NewRecorder()
	forecastMux().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content type %q", ct)
	}

	var wire map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"rolls", "branches", "normal_min", "normal_max", "crit_min", "crit_max",
		"accuracy", "critical_chance", "critical_multiplier", "expected_damage",
		"kill_probability", "kill_on_hit_probability", "effective_damage",
		"effective_resist", "pierce", "confidence",
	} {
		if _, ok := wire[key]; !ok {
			t.Errorf("missing combat snake_case key %q", key)
		}
	}
	for _, key := range []string{"normalMin", "criticalChance", "killProbability", "pierceLedger"} {
		if _, ok := wire[key]; ok {
			t.Errorf("unexpected non-combat key %q", key)
		}
	}
	pierce, ok := wire["pierce"].(map[string]any)
	if !ok {
		t.Fatalf("pierce ledger missing or wrong type: %#v", wire["pierce"])
	}
	for _, key := range []string{"start", "aura", "wards", "resist", "unused"} {
		if _, ok := pierce[key]; !ok {
			t.Errorf("missing pierce ledger key %q", key)
		}
	}

	var forecast ForecastResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &forecast); err != nil {
		t.Fatal(err)
	}
	if len(forecast.Rolls) != 5 || len(forecast.Branches) != 10 {
		t.Fatalf("rolls/branches = %d/%d", len(forecast.Rolls), len(forecast.Branches))
	}
	if forecast.NormalMin != 80 || forecast.NormalMax != 120 {
		t.Fatalf("normal range %v-%v", forecast.NormalMin, forecast.NormalMax)
	}
	// Exactly three of the five discrete rolls (100, 110, 120) reach 100 HP.
	if math.Abs(forecast.KillOnHitProbability-.6) > 1e-9 {
		t.Fatalf("kill on hit %.12g, want .6", forecast.KillOnHitProbability)
	}
	if math.Abs(forecast.KillProbability-.6) > 1e-9 {
		t.Fatalf("accuracy-adjusted kill %.12g, want .6", forecast.KillProbability)
	}
	if forecast.Confidence == "" {
		t.Fatal("empty confidence")
	}
}

func TestForecastRequestMarshalsNestedCombatTypes(t *testing.T) {
	payload, err := json.Marshal(ForecastRequest{
		Spell:  combat.Spell{Name: "Fire Cat", School: "Fire", Min: 80, Max: 120, Accuracy: 75, Enchant: 25},
		Caster: combat.Caster{Level: 100, School: "Fire", Damage: 32, FlatDamage: 4, Pierce: 10, Accuracy: 15},
		Target: combat.Target{HP: 690, Resist: 20, FlatResist: 2, AuraResist: 5},
		Rules:  combat.DefaultRules(),
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range [][]byte{
		[]byte(`"flat_damage"`), []byte(`"flat_resist"`), []byte(`"aura_resist"`),
		[]byte(`"damage_curve"`), []byte(`"resist_curve"`), []byte(`"truncate_each_step"`),
	} {
		if !bytes.Contains(payload, want) {
			t.Errorf("marshaled request missing %s: %s", want, payload)
		}
	}
}

func TestRulesOrDefaultOnlyReplacesTheZeroRulesValue(t *testing.T) {
	if got := rulesOrDefault(combat.Rules{}); !reflect.DeepEqual(got, combat.DefaultRules()) {
		t.Fatalf("zero rules did not use defaults: %#v", got)
	}
	custom := combat.Rules{DamageCurve: combat.Curve{K0: 150}}
	if got := rulesOrDefault(custom); !reflect.DeepEqual(got, custom) {
		t.Fatalf("partial custom rules were replaced: %#v", got)
	}
}

func TestForecastEndpointMethodsAndErrors(t *testing.T) {
	mux := forecastMux()

	get := httptest.NewRecorder()
	mux.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/forecast", nil))
	if get.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET status %d", get.Code)
	}
	var failure errorResponse
	if err := json.Unmarshal(get.Body.Bytes(), &failure); err != nil || failure.Err == "" {
		t.Fatalf("GET error was not JSON: %q / %v", get.Body.String(), err)
	}

	bad := httptest.NewRecorder()
	mux.ServeHTTP(bad, httptest.NewRequest(http.MethodPost, "/api/forecast", strings.NewReader(`{"spell":`)))
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON status %d", bad.Code)
	}

	options := httptest.NewRecorder()
	mux.ServeHTTP(options, httptest.NewRequest(http.MethodOptions, "/api/forecast", nil))
	if options.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS status %d", options.Code)
	}
	if allow := options.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(allow, "POST") {
		t.Fatalf("OPTIONS allow methods %q", allow)
	}
}
