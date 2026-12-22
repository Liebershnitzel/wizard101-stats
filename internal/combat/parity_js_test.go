package combat

import (
	"bytes"
	"encoding/json"
	"math"
	"math/rand"
	"os/exec"
	"testing"
)

type parityRequest struct {
	Spell  Spell  `json:"spell"`
	Caster Caster `json:"caster"`
	Target Target `json:"target"`
	Rules  Rules  `json:"rules"`
}

func randSchool(rng *rand.Rand) School {
	list := []School{SchoolFire, SchoolIce, SchoolStorm, SchoolMyth, SchoolLife, SchoolDeath, SchoolBalance}
	return list[rng.Intn(len(list))]
}

func buildParityCases() []parityRequest {
	rng := rand.New(rand.NewSource(20261222))
	cases := make([]parityRequest, 0, 195)

	// Targeted edge cases covering every new mechanic.
	edge := []parityRequest{
		{
			Spell:  Spell{Name: "Absorb Short-Circuit", School: SchoolFire, Min: 200, Max: 200, Accuracy: 100},
			Caster: Caster{Level: 100, School: SchoolFire, Pierce: 10},
			Target: Target{HP: 1000, Absorb: 50, FlatResist: 10, Resist: 25, Effects: []Effect{
				{Name: "Trap", Kind: Ward, Amount: 50, Order: 1},
				{Name: "Absorb A", Kind: Absorb, Amount: 100, Order: 2},
				{Name: "Absorb B", Kind: Absorb, Amount: 100, Order: 3},
				{Name: "Shield", Kind: Ward, Amount: -50, Order: 4},
			}},
			Rules: DefaultRules(),
		},
		{
			Spell:  Spell{Name: "Drain Bypasses Absorb", School: SchoolDeath, Min: 300, Max: 300, Enchant: 100, Accuracy: 85, Type: SpellDrain},
			Caster: Caster{Level: 120, School: SchoolDeath, Damage: 280, Accuracy: 15, Critical: 400},
			Target: Target{HP: 500, Level: 120, Absorb: 200, Resist: 40, Effects: []Effect{
				{Name: "Spirit Armor", Kind: Absorb, Amount: 300, Order: 1},
			}},
			Rules: DefaultRules(),
		},
		{
			Spell:  Spell{Name: "Card vs Damage School + Caster Prism", School: SchoolBalance, DamageSchool: SchoolFire, Min: 100, Max: 200, Accuracy: 80},
			Caster: Caster{
				Level: 150, School: SchoolBalance,
				DamageBySchool:     map[School]float64{SchoolBalance: 290, SchoolFire: 20},
				FlatDamageBySchool: map[School]float64{SchoolBalance: 45, SchoolFire: 5},
				PierceBySchool:     map[School]float64{SchoolBalance: 35, SchoolFire: 0},
				AccuracyBySchool:   map[School]float64{SchoolBalance: 10},
				CriticalBySchool:   map[School]float64{SchoolBalance: 600},
				AuraPierce:         10, AuraAccuracy: 5,
				Effects: []Effect{
					{Name: "Fireblade", Kind: Charm, Amount: 40, School: SchoolFire, Order: 1},
					{Name: "Weave Prism", Kind: Prism, School: SchoolFire, ConvertTo: SchoolIce, Order: 2},
					{Name: "Iceblade", Kind: Charm, Amount: 35, School: SchoolIce, Order: 3},
					{Name: "Ice Spear", Kind: PierceCharm, Amount: 10, School: SchoolIce, Order: 4},
					{Name: "Precision", Kind: AccuracyCharm, Amount: 15, Order: 5},
				},
			},
			Target: Target{
				HP: 1000, Level: 150,
				ResistBySchool: map[School]float64{SchoolFire: 70, SchoolIce: 30},
				BlockBySchool:  map[School]float64{SchoolFire: 500, SchoolIce: 150},
				Effects: []Effect{
					{Name: "OT Trap Ignored", Kind: Ward, Amount: 50, OverTimeOnly: true, Order: 1},
				},
			},
			Rules: func() Rules {
				r := DefaultRules()
				r.GlobalSchool = SchoolIce
				r.GlobalPercent = 25
				r.GlobalPierce = 5
				r.GlobalAccuracy = 5
				return r
			}(),
		},
		{
			Spell:  Spell{Name: "SinglePrecision +15%", School: SchoolFire, Min: 100, Max: 100, Accuracy: 100},
			Caster: Caster{Effects: []Effect{{Name: "Blade", Kind: Charm, Amount: 15, School: SchoolFire}}},
			Target: Target{HP: 200},
			Rules: func() Rules {
				r := DefaultRules()
				r.Rounding.UseSinglePrecision = true
				return r
			}(),
		},
		{
			Spell:  Spell{Name: "NoCrit Spell", School: SchoolStorm, Min: 100, Max: 300, Accuracy: 70, NoCrit: true},
			Caster: Caster{Level: 100, Critical: 600, Accuracy: 30},
			Target: Target{HP: 250, Level: 100, Block: 100},
			Rules:  DefaultRules(),
		},
		{
			Spell:  Spell{Name: "HardCap Curve", School: SchoolFire, Min: 100, Max: 140, Accuracy: 100},
			Caster: Caster{Damage: 350},
			Target: Target{HP: 600},
			Rules: func() Rules {
				r := DefaultRules()
				r.DamageCurve = Curve{Limit: 2.0, K0: 200, N0: 0}
				return r
			}(),
		},
		{
			Spell:  Spell{Name: "PvP Rules + Negative Level", School: SchoolMyth, Min: 200, Max: 400, Accuracy: 80},
			Caster: Caster{Level: -5, Critical: 300, Damage: 180},
			Target: Target{HP: 500, Level: -2, Block: 200, Resist: -15},
			Rules:  PvPRules(),
		},
		{
			Spell:  Spell{Name: "TruncateEachStepCompat", School: SchoolLife, Min: 105, Max: 145, Accuracy: 90},
			Caster: Caster{Damage: 33, Effects: []Effect{{Kind: Charm, Amount: 35, School: SchoolLife}}},
			Target: Target{HP: 200, Resist: 17},
			Rules: func() Rules {
				r := DefaultRules()
				r.TruncateEachStep = false
				return r
			}(),
		},
		{
			Spell:  Spell{Name: "Damage Limit Cap", School: SchoolStorm, Min: 1000, Max: 1200, Accuracy: 100},
			Caster: Caster{Damage: 200},
			Target: Target{HP: 1000},
			Rules: func() Rules {
				r := DefaultRules()
				r.DamageLimit = 2500
				return r
			}(),
		},
	}
	cases = append(cases, edge...)

	roundingModes := []RoundingMode{RoundTruncate, RoundFloor, RoundCeil, RoundNearest, RoundNone}
	dupModes := []DuplicateMode{DuplicateVariant, DuplicateLegacy, DuplicateNone}

	// 180 deterministic seeded randomized cases.
	for i := 0; i < 180; i++ {
		cardSch := randSchool(rng)
		dmgSch := cardSch
		if rng.Intn(4) == 0 {
			dmgSch = randSchool(rng)
		}
		lo := float64(50 + rng.Intn(600))
		hi := lo + float64(rng.Intn(6)*20)
		spType := SpellType("")
		if rng.Intn(5) == 0 {
			spType = SpellDrain
		}
		sp := Spell{
			Name:         "Rand",
			School:       cardSch,
			DamageSchool: dmgSch,
			Min:          lo,
			Max:          hi,
			Accuracy:     float64(60 + rng.Intn(45)),
			Enchant:      float64(rng.Intn(4) * 75),
			NoCrit:       rng.Intn(8) == 0,
			Type:         spType,
		}

		cEffects := make([]Effect, 0, 5)
		for j := 0; j < rng.Intn(5); j++ {
			switch rng.Intn(4) {
			case 0:
				amt := float64((rng.Intn(11) - 4) * 10)
				if amt == 0 {
					amt = 35
				}
				sch := randSchool(rng)
				if rng.Intn(2) == 0 {
					sch = ""
				}
				cEffects = append(cEffects, Effect{Name: "Charm", Kind: Charm, Amount: amt, School: sch, Order: j + 1})
			case 1:
				cEffects = append(cEffects, Effect{Name: "CPrism", Kind: Prism, School: randSchool(rng), ConvertTo: randSchool(rng), Order: j + 1})
			case 2:
				cEffects = append(cEffects, Effect{Name: "Spear", Kind: PierceCharm, Amount: float64(5 + rng.Intn(3)*5), School: randSchool(rng), Order: j + 1})
			case 3:
				cEffects = append(cEffects, Effect{Name: "AccCharm", Kind: AccuracyCharm, Amount: float64((rng.Intn(7) - 3) * 10), Order: j + 1})
			}
		}

		c := Caster{
			Level:              1 + rng.Intn(170),
			School:             cardSch,
			Damage:             float64(rng.Intn(330) - 10),
			FlatDamage:         float64(rng.Intn(60)),
			Pierce:             float64(rng.Intn(70)),
			Accuracy:           float64(rng.Intn(40) - 10),
			Critical:           float64(rng.Intn(800)),
			CriticalBonus:      float64(rng.Intn(30) - 10),
			Aura:               float64((rng.Intn(6) - 2) * 10),
			AuraPierce:         float64(rng.Intn(3) * 10),
			AuraAccuracy:       float64((rng.Intn(4) - 1) * 5),
			DamageBySchool:     map[School]float64{cardSch: float64(rng.Intn(330) - 10), dmgSch: float64(rng.Intn(150))},
			FlatDamageBySchool: map[School]float64{cardSch: float64(rng.Intn(60)), dmgSch: float64(rng.Intn(30))},
			PierceBySchool:     map[School]float64{cardSch: float64(rng.Intn(60)), dmgSch: float64(rng.Intn(20))},
			AccuracyBySchool:   map[School]float64{cardSch: float64(rng.Intn(30)), dmgSch: float64(rng.Intn(15))},
			CriticalBySchool:   map[School]float64{cardSch: float64(rng.Intn(800)), dmgSch: float64(rng.Intn(400))},
			Effects:            cEffects,
		}

		tEffects := make([]Effect, 0, 5)
		for j := 0; j < rng.Intn(5); j++ {
			switch rng.Intn(4) {
			case 0:
				amt := float64((rng.Intn(11) - 5) * 10)
				if amt == 0 {
					amt = -50
				}
				sch := randSchool(rng)
				if rng.Intn(2) == 0 {
					sch = ""
				}
				tEffects = append(tEffects, Effect{Name: "Ward", Kind: Ward, Amount: amt, School: sch, Order: j + 1, OverTimeOnly: rng.Intn(6) == 0})
			case 1:
				tEffects = append(tEffects, Effect{Name: "TPrism", Kind: Prism, School: randSchool(rng), ConvertTo: randSchool(rng), Order: j + 1})
			case 2:
				tEffects = append(tEffects, Effect{Name: "Absorb", Kind: Absorb, Amount: float64(50 + rng.Intn(5)*50), Order: j + 1})
			case 3:
				tEffects = append(tEffects, Effect{Name: "Ward", Kind: Ward, Amount: -50, School: cardSch, Order: j + 1, Variant: "v1"})
			}
		}

		tg := Target{
			HP:                 float64(100 + rng.Intn(2500)),
			Level:              rng.Intn(170),
			Resist:             float64(rng.Intn(130) - 25),
			FlatResist:         float64(rng.Intn(50)),
			Block:              float64(rng.Intn(500)),
			BlockBonus:         float64(rng.Intn(25) - 10),
			AuraResist:         float64((rng.Intn(7) - 3) * 10),
			Absorb:             float64(rng.Intn(3) * 100),
			ResistBySchool:     map[School]float64{cardSch: float64(rng.Intn(130) - 25), dmgSch: float64(rng.Intn(130) - 25)},
			FlatResistBySchool: map[School]float64{cardSch: float64(rng.Intn(50)), dmgSch: float64(rng.Intn(50))},
			BlockBySchool:      map[School]float64{cardSch: float64(rng.Intn(500)), dmgSch: float64(rng.Intn(500))},
			Effects:            tEffects,
		}

		r := DefaultRules()
		if rng.Intn(4) == 0 {
			r = Legacy2021PvERules()
		} else if rng.Intn(4) == 0 {
			r = PvPRules()
		}
		if rng.Intn(3) == 0 {
			r.GlobalSchool = randSchool(rng)
		}
		if rng.Intn(2) == 0 {
			r.GlobalPercent = float64((rng.Intn(6) - 2) * 10)
		}
		if rng.Intn(3) == 0 {
			r.GlobalPierce = float64(rng.Intn(3) * 5)
		}
		if rng.Intn(3) == 0 {
			r.GlobalAccuracy = float64((rng.Intn(4) - 1) * 5)
		}
		if rng.Intn(4) == 0 {
			r.GlobalFactor = 1 + float64(rng.Intn(4)-1)*0.1
		}
		r.DuplicateMode = dupModes[rng.Intn(len(dupModes))]
		r.Rounding.Mode = roundingModes[rng.Intn(len(roundingModes))]
		r.Rounding.EachStep = rng.Intn(2) == 0
		r.Rounding.UseSinglePrecision = rng.Intn(2) == 0
		cases = append(cases, parityRequest{Spell: sp, Caster: c, Target: tg, Rules: r})
	}
	return cases
}

func TestGoJSForecastParity(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not installed")
	}
	cases := buildParityCases()
	input, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}

	script := `
import fs from "node:fs";
import { forecastCombat } from "./web/forecast.js";
const cases = JSON.parse(fs.readFileSync(0, "utf8"));
const results = cases.map(req => forecastCombat(req));
process.stdout.write(JSON.stringify(results));
`
	cmd := exec.Command("node", "--input-type=module", "-e", script)
	cmd.Dir = "../.."
	cmd.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("node parity runner failed: %v\nstderr: %s", err, stderr.String())
	}

	var jsResults []Forecast
	if err := json.Unmarshal(stdout.Bytes(), &jsResults); err != nil {
		t.Fatalf("decode JS results: %v\nstdout: %s", err, stdout.String())
	}
	if len(jsResults) != len(cases) {
		t.Fatalf("result count mismatch: js=%d go=%d", len(jsResults), len(cases))
	}

	const tol = 1e-9
	check := func(idx int, field string, g, j float64) {
		t.Helper()
		if math.Abs(g-j) > tol {
			t.Errorf("case %d (%s) %s mismatch: go=%.12g js=%.12g (diff=%.3g)", idx, cases[idx].Spell.Name, field, g, j, g-j)
		}
	}

	for i, req := range cases {
		g := ForecastDirect(req.Spell, req.Caster, req.Target, req.Rules)
		j := jsResults[i]

		check(i, "normal_min", g.NormalMin, j.NormalMin)
		check(i, "normal_max", g.NormalMax, j.NormalMax)
		check(i, "crit_min", g.CritMin, j.CritMin)
		check(i, "crit_max", g.CritMax, j.CritMax)
		check(i, "accuracy", g.Accuracy, j.Accuracy)
		check(i, "accuracy_chance", g.AccuracyChance, j.AccuracyChance)
		check(i, "critical_chance", g.CriticalChance, j.CriticalChance)
		check(i, "critical_roll_chance", g.CriticalRollChance, j.CriticalRollChance)
		check(i, "block_chance", g.BlockChance, j.BlockChance)
		check(i, "critical_multiplier", g.CriticalMultiplier, j.CriticalMultiplier)
		check(i, "expected_damage", g.ExpectedDamage, j.ExpectedDamage)
		check(i, "kill_probability", g.KillProbability, j.KillProbability)
		check(i, "kill_on_hit_probability", g.KillOnHitProbability, j.KillOnHitProbability)
		check(i, "effective_damage", g.EffectiveDamage, j.EffectiveDamage)
		check(i, "effective_resist", g.EffectiveResist, j.EffectiveResist)
		check(i, "pierce.start", g.Pierce.Start, j.Pierce.Start)
		check(i, "pierce.aura", g.Pierce.Aura, j.Pierce.Aura)
		check(i, "pierce.wards", g.Pierce.Wards, j.Pierce.Wards)
		check(i, "pierce.resist", g.Pierce.Resist, j.Pierce.Resist)
		check(i, "pierce.unused", g.Pierce.Unused, j.Pierce.Unused)
		if g.FinalSchool != j.FinalSchool {
			t.Errorf("case %d (%s) final_school mismatch: go=%q js=%q", i, req.Spell.Name, g.FinalSchool, j.FinalSchool)
		}
		if len(g.Branches) != len(j.Branches) {
			t.Errorf("case %d (%s) branch count mismatch: go=%d js=%d", i, req.Spell.Name, len(g.Branches), len(j.Branches))
			continue
		}
		for bi := range g.Branches {
			gb, jb := g.Branches[bi], j.Branches[bi]
			check(i, "branch.damage", gb.Damage, jb.Damage)
			check(i, "branch.probability", gb.Probability, jb.Probability)
			if gb.Critical != jb.Critical || gb.KO != jb.KO || gb.FinalSchool != jb.FinalSchool {
				t.Errorf("case %d (%s) branch[%d] flag mismatch: go=%+v js=%+v", i, req.Spell.Name, bi, gb, jb)
			}
		}
	}
}
