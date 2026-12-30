package spelldb

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
)

func TestCachedHybridDurationDoesNotSpreadImpactAcrossTicks(t *testing.T) {
	raw := fixtureDB()
	raw.Spells[0].Damage = &combatdb.DamageSummary{OverTime: []combatdb.DamageComponent{
		{EffectType: "kDamage", Amount: 300, NumRounds: 3, School: "Fire", Target: "kEnemySingle"},
		{EffectType: "kDamageOverTime", Amount: 270, NumRounds: 3, School: "Fire", Target: "kEnemySingle"},
	}}
	data, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	db, err := Parse(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	sp := MapForecastInput(db.Spells[0]).Spell
	sp.Enchant = 300
	f, err := combat.ForecastSpell(sp, combat.Caster{Level: 100, Critical: 500}, combat.Target{HP: 1000, Block: 100}, combat.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	ot := f.OverTime
	if ot == nil || ot.Initial == nil || ot.Initial.Forecast.NormalMin != 450 || len(ot.Ticks) != 3 || ot.Ticks[0].Forecast.NormalMin != 140 || f.NormalMin != 870 {
		t.Fatalf("unexpected impact and ticks: %+v", ot)
	}
	if f.CriticalChance <= 0 || f.CriticalChance != ot.Initial.Forecast.CriticalChance || f.CriticalMultiplier != ot.Initial.Forecast.CriticalMultiplier {
		t.Fatalf("lost shared critical roll: %g at %g", f.CriticalChance, f.CriticalMultiplier)
	}
}

// fixtureDB is a small synthetic export covering every mapping branch.  It is
// deliberately hand-written rather than copied from live data so the tests
// pin the contract, not the current game content.
func fixtureDB() *combatdb.Database {
	direct := func(min, max int32, confidence, method, target string) *combatdb.DamageSummary {
		return &combatdb.DamageSummary{
			Direct: &combatdb.DamageEstimate{
				Min: min, Max: max, School: "Fire", Target: target,
				Confidence: confidence, Method: method,
			},
			Components: []combatdb.DamageComponent{
				{Amount: min, EffectType: "kDamage", School: "Fire", Target: target},
			},
		}
	}
	spell := func(id, name string, pips int32) *combatdb.Spell {
		return &combatdb.Spell{
			ID: id, Name: name, School: "Fire", TypeName: "Damage", Accuracy: 75,
			Cost:   &combatdb.PipCost{RegularPips: pips},
			Source: combatdb.SourceRef{Path: "Spells/" + name + ".xml"},
		}
	}

	fixed := spell("Fire Cat", "Fire Cat", 1)
	fixed.Damage = direct(80, 120, "medium", "random_container_alternative_minmax", "kEnemySingle")

	aoe := spell("Blizzard", "Blizzard", 4)
	aoe.School = "Ice"
	aoe.TypeName = "AOE"
	aoe.Accuracy = 80
	aoe.Damage = direct(250, 290, "medium", "random_container_alternative_minmax", "kEnemyTeamAllAtOnce")
	aoe.Damage.Direct.School = "Ice"

	hybrid := spell("Fire Elf", "Fire Elf", 2)
	hybrid.Damage = direct(100, 100, "high", "fixed_effect", "kEnemySingle")
	hybrid.Damage.OverTime = []combatdb.DamageComponent{
		{Amount: 210, EffectType: "kDamageOverTime", School: "Fire", Target: "kEnemySingle", NumRounds: 3},
	}

	drain := spell("Vampire", "Vampire", 4)
	drain.School = "Death"
	drain.Damage = direct(335, 335, "high", "fixed_effect", "kEnemySingle")
	drain.Damage.Direct.School = "Death"
	drain.Damage.Components[0].EffectType = "kStealHealth"
	drain.Damage.Components[0].School = "Death"

	xpip := spell("Tempest", "Tempest", 0)
	xpip.School = "Storm"
	xpip.Accuracy = 70
	xpip.Cost = &combatdb.PipCost{RegularPips: 0, XPip: true}
	xpip.Damage = direct(80, 1120, "medium", "variable_per_pip_minmax", "kEnemyTeamAllAtOnce")
	xpip.Damage.PerPip = []combatdb.PipDamage{{Pips: 1, Min: 80, Max: 80}, {Pips: 2, Min: 160, Max: 160}}

	dot := spell("Heck Hound", "Heck Hound", 0)
	dot.Cost = &combatdb.PipCost{RegularPips: 0, XPip: true}
	dot.Damage = &combatdb.DamageSummary{
		OverTime: []combatdb.DamageComponent{
			{Amount: 130, EffectType: "kDamageOverTime", School: "Fire", Target: "kEnemySingle", NumRounds: 3, PipNum: 1},
		},
		PerPip: []combatdb.PipDamage{{Pips: 1, Min: 130, Max: 130}},
	}

	pureDOT := spell("Locust Swarm", "Locust Swarm", 3)
	pureDOT.School = "Life"
	pureDOT.Damage = &combatdb.DamageSummary{
		OverTime: []combatdb.DamageComponent{
			{Amount: 205, EffectType: "kDamageOverTime", School: "Life", Target: "kEnemySingle", NumRounds: 3},
		},
	}

	charm := spell("Fireblade", "Fireblade", 0)
	charm.TypeName = "Charm"

	complex := spell("Nested Hit", "Nested Hit", 5)
	complex.Damage = &combatdb.DamageSummary{
		Components: []combatdb.DamageComponent{
			{Amount: 400, EffectType: "kDamage", School: "Fire", Target: "kEnemySingle", Container: "ConditionalSpellEffect"},
		},
		Notes: []string{"direct damage is inside unsupported container ConditionalSpellEffect; components retained without aggregate"},
	}

	tiered := spell("Celestial Intervention - T01 - Self", "Celestial Intervention - T01 - Self", 7)
	tiered.TypeName = "Heal"
	tiered.Tier = &combatdb.TierInfo{Number: 1, Variant: "Self", NameInferred: true}
	tiered.NextTierSpells = []string{"Celestial Intervention - T02 - Self"}
	tiered.NextTierSpellIDs = []string{"Celestial Intervention - T02 - Self"}

	fusionResult := spell("Abominable Weaver", "Abominable Weaver", 8)
	fusionResult.School = "Shadow"
	fusionResult.FusionTemplateID = 1702700
	fusionResult.Damage = direct(900, 900, "high", "fixed_effect", "kEnemySingle")

	fusion := &combatdb.Fusion{
		ID:         "Fusion-AbominableWeaver-Shadow",
		TemplateID: 1702700,
		DebugName:  "Fusion-AbominableWeaver-Shadow",
		PrimaryIngredient: &combatdb.FusionIngredient{
			Adjective:         "Fusion_AbominableWeaver",
			CandidateSpellIDs: []string{"Winters Web"},
			CandidateMatch:    "adjective",
		},
		ResultSpellIDs: []string{"Abominable Weaver"},
		ResultMatch:    "spell_fusion_template_id",
	}

	spells := []*combatdb.Spell{fixed, aoe, hybrid, drain, xpip, dot, pureDOT, charm, complex, tiered, fusionResult}
	return &combatdb.Database{
		Schema: combatdb.SchemaInfo{
			Name: "wizoracle.combatdb", Version: combatdb.SchemaVersion,
			Generator: "test", Compact: true,
		},
		Spells:  spells,
		Fusions: []*combatdb.Fusion{fusion},
		Tiered: combatdb.TieredData{
			Groups: []*combatdb.TieredGroup{
				{RecordIndex: 0, TierOneSpell: "Celestial Intervention - T01 - Self", Adjectives: []string{"Healing_Current"}},
			},
			SpellInfos: []*combatdb.TieredSpellInfo{
				{RecordIndex: 0, SpellName: "Celestial Intervention - T01 - Self", GroupIndex: 0, TierOneSpellName: "Celestial Intervention - T01 - Self"},
			},
		},
	}
}

func writeFixture(t *testing.T, gzipOut bool) string {
	t.Helper()
	db := fixtureDB()
	var buf bytes.Buffer
	if err := combatdb.WriteDatabase(&buf, db, false); err != nil {
		t.Fatal(err)
	}
	name := "combatdb.json"
	if gzipOut {
		name += ".gz"
	}
	path := filepath.Join(t.TempDir(), name)
	var out bytes.Buffer
	if gzipOut {
		zw := gzip.NewWriter(&out)
		if _, err := zw.Write(buf.Bytes()); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
	} else {
		out.Write(buf.Bytes())
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadFileSniffsGzipAndPlainJSON(t *testing.T) {
	for _, gz := range []bool{true, false} {
		path := writeFixture(t, gz)
		db, err := LoadFile(path)
		if err != nil {
			t.Fatalf("gzip=%v: %v", gz, err)
		}
		if len(db.Spells) != 11 {
			t.Fatalf("gzip=%v: spells=%d", gz, len(db.Spells))
		}
	}
}

func TestParseRejectsWrongSchemaAndNewerVersions(t *testing.T) {
	var wrong combatdb.Database
	wrong.Schema.Name = "other"
	wrong.Spells = []*combatdb.Spell{{ID: "x", Name: "x"}}
	raw, _ := json.Marshal(wrong)
	if _, err := Parse(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "wizoracle.combatdb") {
		t.Fatalf("wrong schema name error: %v", err)
	}

	var newer combatdb.Database
	newer.Schema.Name = "wizoracle.combatdb"
	newer.Schema.Version = combatdb.SchemaVersion + 1
	newer.Spells = []*combatdb.Spell{{ID: "x", Name: "x"}}
	raw, _ = json.Marshal(newer)
	if _, err := Parse(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("newer schema error: %v", err)
	}

	var empty combatdb.Database
	empty.Schema.Name = "wizoracle.combatdb"
	empty.Schema.Version = combatdb.SchemaVersion
	raw, _ = json.Marshal(empty)
	if _, err := Parse(bytes.NewReader(raw)); err == nil || !strings.Contains(err.Error(), "no spells") {
		t.Fatalf("empty export error: %v", err)
	}
}

func TestResolvePathExplicitEnvAndDefaults(t *testing.T) {
	if got, _ := ResolvePath("/tmp/explicit.json.gz"); got != "/tmp/explicit.json.gz" {
		t.Fatalf("explicit path %q", got)
	}
	t.Setenv(EnvPath, "/tmp/env.json.gz")
	if got, _ := ResolvePath(""); got != "/tmp/env.json.gz" {
		t.Fatalf("env path %q", got)
	}
	t.Setenv(EnvPath, "")
	dir := t.TempDir()
	target := filepath.Join(dir, "combatdb.json.gz")
	if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(cwd)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	got, searched := ResolvePath("")
	if got != "combatdb.json.gz" {
		t.Fatalf("default candidate %q (searched %v)", got, searched)
	}
	if len(searched) == 0 {
		t.Fatal("no searched paths reported")
	}
}

func TestLookupRanksBestMatchDeterministically(t *testing.T) {
	db := New(fixtureDB())
	if got := db.LookupName("fire cat"); got == nil || got.ID != "Fire Cat" {
		t.Fatalf("lookup fire cat: %#v", got)
	}
	if got := db.LookupName("  fire cat "); got == nil || got.ID != "Fire Cat" {
		t.Fatalf("lookup sloppy case/outer-space: %#v", got)
	}
	if got := db.LookupName("fire  cat"); got != nil {
		t.Fatalf("internal whitespace must not be normalized away: %#v", got)
	}
	if got := db.LookupName("not a spell"); got != nil {
		t.Fatalf("unexpected match: %#v", got)
	}
}

func TestSearchPrioritizesBaseSpellAcrossPages(t *testing.T) {
	db := New(&combatdb.Database{Spells: []*combatdb.Spell{
		{Name: "Wraith - Qismah"}, {Name: "Wraith"}, {Name: "Wraith - T02"},
	}})
	for offset, want := range []string{"Wraith", "Wraith - Qismah", "Wraith - T02"} {
		rows, total := db.Search(SearchQuery{Text: "wraith", Limit: 1, Offset: offset})
		if len(rows) != 1 || rows[0].Name != want || total != 3 {
			t.Fatalf("page %d: %+v (total %d)", offset, rows, total)
		}
	}
}

func TestSearchFilters(t *testing.T) {
	db := New(fixtureDB())
	results, total := db.Search(SearchQuery{Text: "fire"})
	if total != 3 { // Fire Cat, Fire Elf, Fireblade
		names := []string{}
		for _, r := range results {
			names = append(names, r.Name)
		}
		t.Fatalf("text fire total=%d names=%v", total, names)
	}
	results, total = db.Search(SearchQuery{School: "ice"})
	if total != 1 || results[0].Name != "Blizzard" {
		t.Fatalf("school ice total=%d %#v", total, results)
	}
	// Type "damage" rows carrying a direct estimate: Fire Cat, Fire Elf,
	// Vampire, Tempest, Abominable Weaver.  Blizzard is AOE-typed; Heck
	// Hound/Nested Hit/Locust Swarm have no direct aggregate.
	_, total = db.Search(SearchQuery{Damaging: true, Type: "damage"})
	if total != 5 {
		t.Fatalf("damaging+damage type total=%d", total)
	}
	nonXPip := false
	one, two := 1, 2
	_, total = db.Search(SearchQuery{XPip: &nonXPip, MinCost: &one, MaxCost: &two})
	if total != 2 { // Fire Cat costs 1, Fire Elf costs 2
		t.Fatalf("pip cost filter total=%d", total)
	}
	zero := 0
	_, total = db.Search(SearchQuery{MaxCost: &zero})
	if total != 3 { // Fireblade is free; Tempest/Heck Hound are 0-regular-pip X-pip rows
		t.Fatalf("zero-cost filter total=%d", total)
	}
	// Paging: offset beyond the end yields no results but keeps the total.
	results, total = db.Search(SearchQuery{Offset: 500})
	if total != 11 || len(results) != 0 {
		t.Fatalf("paging total=%d results=%d", total, len(results))
	}
	// The page size is honored independently of the total match count.
	results, total = db.Search(SearchQuery{Limit: 2})
	if total != 11 || len(results) != 2 {
		t.Fatalf("limited page total=%d results=%d", total, len(results))
	}
}

func TestMapForecastInputDirectHybridDrainPerPipAndNonDamage(t *testing.T) {
	db := New(fixtureDB())
	byID := func(id string) *combatdb.Spell { return db.SpellByID(id) }

	fixed := MapForecastInput(byID("Fire Cat"))
	if !fixed.Supported || fixed.Type != InputDirectDamage {
		t.Fatalf("fire cat supported=%v type=%s", fixed.Supported, fixed.Type)
	}
	if fixed.Spell.Min != 80 || fixed.Spell.Max != 120 || fixed.Spell.Accuracy != 75 {
		t.Fatalf("fire cat input %#v", fixed.Spell)
	}
	if fixed.Spell.Type != "" {
		t.Fatalf("direct damage keeps empty combat type, got %q", fixed.Spell.Type)
	}
	if fixed.Confidence != "medium" || fixed.Method == "" {
		t.Fatalf("fire cat confidence/method %q %q", fixed.Confidence, fixed.Method)
	}

	aoe := MapForecastInput(byID("Blizzard"))
	if !aoe.Supported {
		t.Fatal("blizzard AOE direct damage must stay supported")
	}
	joined := strings.Join(aoe.Notes, " ")
	if !strings.Contains(joined, "multiple enemies") {
		t.Fatalf("AOE note missing: %v", aoe.Notes)
	}

	hybrid := MapForecastInput(byID("Fire Elf"))
	if !hybrid.Supported || hybrid.Type != InputOverTime || hybrid.Spell.OverTime == nil || !hybrid.Spell.OverTime.HasInitial || hybrid.Spell.OverTime.InitialMin != 100 || hybrid.Spell.OverTime.TotalMin != 210 {
		t.Fatalf("hybrid over-time mapping unexpected: %#v", hybrid)
	}

	drain := MapForecastInput(byID("Vampire"))
	if !drain.Supported || drain.Type != InputDrain || drain.Spell.Drain == nil {
		t.Fatalf("drain supported=%v type=%s drain=%+v", drain.Supported, drain.Type, drain.Spell.Drain)
	}
	if drain.Spell.Min != 335 {
		t.Fatalf("drain reference damage missing: %#v", drain.Spell)
	}

	for _, id := range []string{"Tempest", "Heck Hound"} {
		mapped := MapForecastInput(byID(id))
		if mapped.Supported || mapped.Type != InputPerPip {
			t.Fatalf("%s supported=%v type=%s", id, mapped.Supported, mapped.Type)
		}
		if mapped.Spell.Min != 0 || mapped.Spell.Max != 0 {
			t.Fatalf("%s fabricated exact damage %#v", id, mapped.Spell)
		}
	}
	// With cast-time pips supplied, Tempest maps cleanly to SpellPerPip.
	tempestCast := MapPerPipInput(byID("Tempest"), 2)
	if !tempestCast.Supported || tempestCast.Spell.PerPip == nil || tempestCast.Spell.PerPip.PipsSpent != 2 {
		t.Fatalf("tempest per-pip with pips failed: %#v", tempestCast)
	}

	dot := MapForecastInput(byID("Locust Swarm"))
	if !dot.Supported || dot.Type != InputOverTime || dot.Spell.OverTime == nil || dot.Spell.OverTime.TotalMin != 205 || dot.Spell.OverTime.NumRounds != 3 {
		t.Fatalf("pure DOT mapping unexpected: %#v", dot)
	}

	charm := MapForecastInput(byID("Fireblade"))
	if charm.Supported || charm.Type != InputNonDamage {
		t.Fatalf("charm supported=%v type=%s", charm.Supported, charm.Type)
	}
	if charm.Spell.Min != 0 || charm.Spell.Max != 0 {
		t.Fatalf("non-damage spell fabricated damage %#v", charm.Spell)
	}

	complexMapped := MapForecastInput(byID("Nested Hit"))
	unknownAttack := MapForecastInput(&combatdb.Spell{TypeName: "Damage"})
	if unknownAttack.Supported || unknownAttack.Type != InputComplex {
		t.Fatalf("unresolved attack mapped as %+v", unknownAttack)
	}
	if complexMapped.Supported || complexMapped.Type != InputComplex {
		t.Fatalf("complex supported=%v type=%s", complexMapped.Supported, complexMapped.Type)
	}
	if complexMapped.Spell.Min != 0 {
		t.Fatalf("complex spell fabricated exact damage %#v", complexMapped.Spell)
	}
	if !strings.Contains(strings.Join(complexMapped.Notes, " "), "combatdb:") {
		t.Fatalf("database notes must propagate: %v", complexMapped.Notes)
	}
}

func TestTemplateIDCreatureEnchantHealAndMultiHit(t *testing.T) {
	raw := fixtureDB()
	raw.Spells = append(raw.Spells,
		&combatdb.Spell{
			ID: "Satyr", TemplateID: 12345, Name: "Satyr", School: "Life", TypeName: "Heal", Accuracy: 100,
			Effects: []*combatdb.Effect{{Type: "kHeal", Param: 860}},
		},
		&combatdb.Spell{
			ID: "Epic", TemplateID: 77777, Name: "Epic", School: "Sun", TypeName: "Enchantment",
			Effects: []*combatdb.Effect{{Type: "kModifyCardDamage", Param: 300}},
		},
		&combatdb.Spell{
			ID: "Hydra", TemplateID: 55555, Name: "Hydra", School: "Balance", TypeName: "Damage", Accuracy: 85,
			Damage: &combatdb.DamageSummary{
				Direct: &combatdb.DamageEstimate{Min: 570, Max: 570, School: "mixed", Target: "kEnemySingle", Confidence: "medium", Method: "fixed_multi_component_sum"},
				Components: []combatdb.DamageComponent{
					{Amount: 190, EffectType: "kDamage", School: "Fire", Target: "kEnemySingle"},
					{Amount: 190, EffectType: "kDamage", School: "Ice", Target: "kEnemySingle"},
					{Amount: 190, EffectType: "kDamage", School: "Storm", Target: "kEnemySingle"},
				},
			},
		},
	)
	raw.Creatures = append(raw.Creatures, &combatdb.Creature{
		ID: "mob:Nightshade", TemplateID: 99001, Name: "Lord Nightshade", PrimarySchool: "Death",
	})
	db := New(raw)
	if got := db.SpellByTemplateID(12345); got == nil || got.Name != "Satyr" {
		t.Fatalf("SpellByTemplateID failed: %#v", got)
	}
	// Spells without an explicit TemplateID must still resolve by KingsIsle stringID(Name).
	if got := db.SpellByTemplateID(combatdb.StringID("Epic")); got == nil || got.Name != "Epic" {
		t.Fatalf("SpellByTemplateID(stringID(Epic)) failed: %#v", got)
	}
	if combatdb.StringID("Feint") != 90582150 || combatdb.StringID("Deer Knight") != 680437281 {
		t.Fatalf("unexpected StringID hashes: Feint=%d DeerKnight=%d",
			combatdb.StringID("Feint"), combatdb.StringID("Deer Knight"))
	}
	if cr := db.CreatureByTemplateID(99001); cr == nil || cr.Name != "Lord Nightshade" {
		t.Fatalf("CreatureByTemplateID failed: %#v", cr)
	}
	if bonus, ok := EnchantFlatDamage(db.SpellByTemplateID(77777)); !ok || bonus != 300 {
		t.Fatalf("EnchantFlatDamage = %v %v, want 300 true", bonus, ok)
	}
	heal := MapForecastInput(db.SpellByTemplateID(12345))
	if !heal.Supported || heal.Type != InputHealing || heal.Spell.Healing == nil || heal.Spell.Healing.Min != 860 {
		t.Fatalf("heal mapping unexpected: %#v", heal)
	}
	multi := MapForecastInput(db.SpellByTemplateID(55555))
	if !multi.Supported || multi.Type != InputMultiHit || multi.Spell.MultiHit == nil || len(multi.Spell.MultiHit.Hits) != 3 {
		t.Fatalf("multi-hit mapping unexpected: %#v", multi)
	}
}

func TestTierAndFusionLinks(t *testing.T) {
	db := New(fixtureDB())
	infos := db.TierInfos("celestial intervention - t01 - self")
	if len(infos) != 1 || infos[0].GroupIndex != 0 {
		t.Fatalf("tier infos %#v", infos)
	}
	group := db.TierGroup(0)
	if group == nil || group.TierOneSpell == "" {
		t.Fatalf("tier group %#v", group)
	}

	result := db.SpellByID("Abominable Weaver")
	fusion := db.FusionForSpell(result)
	if fusion == nil || fusion.ID != "Fusion-AbominableWeaver-Shadow" {
		t.Fatalf("fusion for spell %#v", fusion)
	}
	producing := db.FusionsProducing("Abominable Weaver")
	if len(producing) != 1 {
		t.Fatalf("fusions producing %#v", producing)
	}
	using := db.FusionsUsing("Winters Web")
	if len(using) != 1 || using[0].TemplateID != 1702700 {
		t.Fatalf("fusions using %#v", using)
	}
}

func TestNilDatabaseIsOfflineButNotFatal(t *testing.T) {
	db := New(nil)
	if db.LookupName("Fire Cat") != nil {
		t.Fatal("nil db matched a spell")
	}
	if _, total := db.Search(SearchQuery{}); total != 0 {
		t.Fatalf("nil db total=%d", total)
	}
	if got := MapForecastInput(nil); got.Supported {
		t.Fatal("nil spell supported")
	}
}

func TestMapHybridHoTDamageSchoolAndDivideDamage(t *testing.T) {
	// Hybrid HoT (like Sprite): 30 initial + 270 over 3 rounds.
	sprite := &combatdb.Spell{
		ID:       "Sprite",
		Name:     "Sprite",
		School:   "Life",
		Accuracy: 100,
		Effects: []*combatdb.Effect{
			{Type: "kHeal", Param: 30},
			{Type: "kHealOverTime", Param: 270, NumRounds: 3},
		},
	}
	inSprite := MapForecastInput(sprite)
	if !inSprite.Supported || inSprite.Type != InputHealOverTime || inSprite.Spell.OverTime == nil {
		t.Fatalf("hybrid HoT mapping failed: %+v", inSprite)
	}
	ot := inSprite.Spell.OverTime
	if !ot.HasInitial || ot.InitialMin != 30 || ot.InitialMax != 30 || ot.TotalMin != 270 || ot.TotalMax != 270 || ot.NumRounds != 3 || !ot.IsHeal {
		t.Fatalf("hybrid HoT OverTimeSpec unexpected: %+v", ot)
	}

	// Off-school damage (Balance card dealing Fire damage) + kDivideDamage.
	spectralDivide := &combatdb.Spell{
		ID:       "SpectralDivide",
		Name:     "Spectral Divide",
		School:   "Balance",
		Accuracy: 85,
		Damage: &combatdb.DamageSummary{
			Direct: &combatdb.DamageEstimate{Min: 200, Max: 240, School: "Fire", Target: "kEnemyTeamAllAtOnce", Confidence: "high", Method: "fixed"},
			Components: []combatdb.DamageComponent{
				{EffectType: "kDivideDamage", Amount: 200, School: "Fire"},
			},
		},
	}
	inSpec := MapForecastInput(spectralDivide)
	if inSpec.Spell.School != combat.SchoolBalance || inSpec.Spell.DamageSchool != combat.SchoolFire {
		t.Fatalf("expected card=Balance damage=Fire, got card=%q damage=%q", inSpec.Spell.School, inSpec.Spell.DamageSchool)
	}
	if inSpec.Spell.TargetSplitMode != combat.SplitDivide {
		t.Fatalf("expected SplitDivide, got %q", inSpec.Spell.TargetSplitMode)
	}
}
