package combatlog

import (
	"encoding/binary"
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/duel"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
)

func TestCompareWithPredictionExactAndOffByOne(t *testing.T) {
	pred := duel.TargetPredict{
		Supported: true,
		Min:       100,
		Max:       140,
		CritMin:   200,
		CritMax:   280,
		Forecast: &combat.Forecast{
			Branches: []combat.Branch{
				{Damage: 100}, {Damage: 120}, {Damage: 140},
				{Damage: 200, Critical: true}, {Damage: 280, Critical: true},
			},
		},
	}

	if within, delta := CompareWithPrediction(120, pred); !within || delta != 0 {
		t.Fatalf("expected exact branch match, got within=%v delta=%v", within, delta)
	}
	if within, delta := CompareWithPrediction(141, pred); within || delta != 1 {
		t.Fatalf("expected +1 rounding delta, got within=%v delta=%v", within, delta)
	}
	if within, delta := CompareWithPrediction(99, pred); within || delta != -1 {
		t.Fatalf("expected -1 rounding delta, got within=%v delta=%v", within, delta)
	}
	if within, delta := CompareWithPrediction(280, pred); !within || delta != 0 {
		t.Fatalf("expected crit branch match, got within=%v delta=%v", within, delta)
	}
}

func TestDetectorCorrelatesUniqueHitAndConsumedEffects(t *testing.T) {
	det := NewDetector()
	d1 := &duel.Duel{
		DuelID:    1,
		Round:     1,
		Phase:     2,
		PhaseName: "Planning",
		Participants: []duel.Participant{
			{
				GID:      10,
				Name:     "Wizard",
				TeamID:   0,
				IsPlayer: true,
				HP:       3000,
				MaxHP:    3000,
				Hand: []duel.Card{
					{TemplateID: 500, Name: "Fire Cat", School: "fire", Quantity: 1},
				},
				Effects: []duel.Effect{
					{Kind: "charm", Name: "Fireblade", AmountPct: 35},
				},
			},
			{
				GID:    20,
				Name:   "Goblin",
				TeamID: 1,
				HP:     500,
				MaxHP:  500,
				Effects: []duel.Effect{
					{Kind: "ward", Name: "Feint", AmountPct: 70},
				},
			},
		},
	}
	preds := []duel.Prediction{
		{
			Card: d1.Participants[0].Hand[0],
			Targets: []duel.TargetPredict{
				{
					GID:         20,
					Supported:   true,
					SpellType:   "direct_damage",
					FinalSchool: "fire",
					Min:         180,
					Max:         240,
					CritMin:     360,
					CritMax:     480,
				},
			},
		},
	}

	if hits := det.ObserveSnapshot(d1, preds); len(hits) != 0 {
		t.Fatalf("initial snapshot should emit no hits, got %d", len(hits))
	}

	d2 := &duel.Duel{
		DuelID:    1,
		Round:     2,
		Phase:     2,
		PhaseName: "Planning",
		Participants: []duel.Participant{
			{
				GID:      10,
				Name:     "Wizard",
				TeamID:   0,
				IsPlayer: true,
				HP:       3000,
				MaxHP:    3000,
			},
			{
				GID:    20,
				Name:   "Goblin",
				TeamID: 1,
				HP:     259, // 241 damage (+1 over predicted max)
				MaxHP:  500,
			},
		},
	}
	hits := det.ObserveSnapshot(d2, nil)
	if len(hits) != 1 {
		t.Fatalf("expected 1 hit, got %d", len(hits))
	}
	h := hits[0]
	if !h.Confident || !h.IsDirectHit {
		t.Fatalf("expected confident direct hit, got %+v", h)
	}
	if h.Event.SpellName != "Fire Cat" || h.Event.ObservedAmount != 241 {
		t.Fatalf("unexpected hit event: %+v", h.Event)
	}
	if h.Event.WithinPredicted == nil || *h.Event.WithinPredicted || h.Event.DeltaFromPred != 1 {
		t.Fatalf("expected +1 delta outside predicted, got within=%v delta=%v", h.Event.WithinPredicted, h.Event.DeltaFromPred)
	}
	if len(h.Event.ConsumedEffects) != 1 || h.Event.ConsumedEffects[0] != "Feint" {
		t.Fatalf("expected consumed Feint, got %v", h.Event.ConsumedEffects)
	}
}

func TestNetHPChangePreservesForecastWithoutInferringSingleHit(t *testing.T) {
	for _, hp := range []int{0, 100} {
		det := NewDetector()
		card := duel.Card{TemplateID: 101, Name: "Scarecrow", EnchantID: 11}
		d := &duel.Duel{DuelID: 1, Participants: []duel.Participant{
			{GID: 1, Hand: []duel.Card{card}},
			{GID: 2, Pips: duel.PipSet{School: map[string]int{"storm": 1}}},
			{GID: 3, TeamID: 1, HP: 5885},
		}}
		det.ObserveSnapshot(d, nil)
		d.Participants[0].Hand = nil
		if hp > 0 {
			d.Participants[1].Pips = duel.PipSet{}
		}
		d.Participants[2].HP = hp
		hits := det.ObserveSnapshot(d, []duel.Prediction{{Card: card, Targets: []duel.TargetPredict{
			{GID: 3, Supported: true, Min: 3159, Max: 3159, CritMin: 4652, CritMax: 4652},
		}}})
		if len(hits) != 1 || hits[0].Confident || !hits[0].Event.NetHPOnly ||
			hits[0].Event.WithinPredicted != nil || hits[0].Event.PredictedCritMax != 4652 {
			t.Fatalf("remaining HP %d: %+v", hp, hits)
		}
	}
}

func TestExecutionRevealDoesNotImplyCast(t *testing.T) {
	det := NewDetector()
	d := &duel.Duel{DuelID: 1, Round: 1, PhaseName: "Execution", Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, Hand: []duel.Card{{Name: "Scarecrow"}}},
		{GID: 2, HP: 0, Hand: []duel.Card{{Name: "Earthquake"}, {Name: "Cloaked", Cloaked: true}}},
	}}
	det.ObserveSnapshot(d, nil)
	det.ObserveSnapshot(d, nil)
	d.Participants[1].Hand = nil
	det.ObserveSnapshot(d, nil)
	events := det.Events()
	if len(events) != 1 || events[0].Kind != EventCardRevealed || events[0].SpellName != "Earthquake" {
		t.Fatalf("unexpected execution events: %+v", events)
	}
}

func TestPossibleBossReviveExcludedFromInference(t *testing.T) {
	det := NewDetector()
	card := duel.Card{TemplateID: 500, Name: "Hit", Quantity: 1}
	d := &duel.Duel{DuelID: 1, Round: 10, Participants: []duel.Participant{
		{GID: 10, IsPlayer: true, HP: 4720, Hand: []duel.Card{card}},
		{GID: 20, TeamID: 1, IsBoss: true, HP: 7660, MaxHP: 15320},
	}}
	det.ObserveSnapshot(d, nil)
	d.Participants[0].Hand = nil
	d.Participants[1].HP = 3830
	hits := det.ObserveSnapshot(d, []duel.Prediction{{Card: card, Targets: []duel.TargetPredict{
		{GID: 20, Supported: true, Min: 5643, Max: 5643, CritMin: 8413, CritMax: 8413},
	}}})
	if len(hits) != 1 || hits[0].Confident || !hits[0].Event.PossibleRevive || hits[0].Event.WithinPredicted != nil {
		t.Fatalf("unexpected revive attribution: %+v", hits)
	}
}

func TestDetectorSkipsAutoInferenceOnAmbiguousMultiHit(t *testing.T) {
	det := NewDetector()
	d1 := &duel.Duel{
		DuelID: 42,
		Round:  1,
		Participants: []duel.Participant{
			{
				GID:    1,
				TeamID: 0,
				HP:     2000,
				MaxHP:  2000,
				Hand:   []duel.Card{{TemplateID: 1, Name: "Hit A", Quantity: 1}},
			},
			{
				GID:    2,
				TeamID: 0,
				HP:     2000,
				MaxHP:  2000,
				Hand:   []duel.Card{{TemplateID: 2, Name: "Hit B", Quantity: 1}},
			},
			{GID: 3, TeamID: 1, HP: 1000, MaxHP: 1000},
		},
	}
	det.ObserveSnapshot(d1, nil)

	d2 := &duel.Duel{
		DuelID: 42,
		Round:  2,
		Participants: []duel.Participant{
			{GID: 1, TeamID: 0, HP: 2000, MaxHP: 2000},
			{GID: 2, TeamID: 0, HP: 2000, MaxHP: 2000},
			{GID: 3, TeamID: 1, HP: 400, MaxHP: 1000},
		},
	}
	hits := det.ObserveSnapshot(d2, nil)
	if len(hits) != 1 {
		t.Fatalf("expected 1 hit event, got %d", len(hits))
	}
	if hits[0].Confident {
		t.Fatal("ambiguous multi-card hit must NOT be marked confident")
	}
	if hits[0].Event.Confidence != "low" {
		t.Fatalf("expected low confidence, got %q", hits[0].Event.Confidence)
	}
}

func TestReadResultListSchemaDriven(t *testing.T) {
	// Without schema offsets, ReadResultList must stay honest/low-confidence.
	emptyLay := ResolveResultLayout(nil)
	if emptyLay.Confidence != "low" {
		t.Fatalf("expected low confidence without schema, got %q", emptyLay.Confidence)
	}
	if res, meta := ReadResultList(&proc.MemReader{}, 0x100000, emptyLay); len(res) != 0 || meta.Confidence != "low" {
		t.Fatalf("expected empty low-confidence decode, got %v %+v", res, meta)
	}

	sch := &schema.Schema{
		Classes: map[uint64]*schema.Class{
			CombatResultDesc: {
				Desc: CombatResultDesc,
				Fields: map[string]schema.Field{
					"m_resultType":      {Offset: 0x48},
					"m_effectAmount":    {Offset: 0x54},
					"m_spellTemplateID": {Offset: 0x60},
					"m_cloaked":         {Offset: 0x70},
				},
			},
			0x1434fc900: {
				Desc: 0x1434fc900,
				Fields: map[string]schema.Field{
					"m_resultList":    {Offset: 0x40},
					"m_duelID.m_full": {Offset: 0x50},
				},
			},
		},
	}
	lay := ResolveResultLayout(sch)
	lay.EnumNames = map[int]string{16: "kResult_TakeDamage"}
	if lay.Confidence != "medium" {
		t.Fatalf("expected medium confidence with schema, got %q (%v)", lay.Confidence, lay.Warnings)
	}

	base := uint64(0x1_0000_0000)
	buf := make([]byte, 0x4000)
	put64 := func(va, v uint64) { binary.LittleEndian.PutUint64(buf[va-base:], v) }
	put32 := func(va uint64, v uint32) { binary.LittleEndian.PutUint32(buf[va-base:], v) }
	listObj := base + 0x100
	sentinel := base + 0x200
	node := base + 0x240
	obj := base + 0x400

	put64(listObj+0x40, sentinel)
	put64(listObj+0x48, 1)
	put64(sentinel, node)
	put64(sentinel+8, node)
	put64(node, sentinel)
	put64(node+8, sentinel)
	put64(node+0x10, obj)
	put32(obj+0x48, 16)
	put32(obj+0x54, 425)
	put32(obj+0x60, 12345)
	buf[obj+0x70-base] = 1

	rows, meta := ReadResultList(&proc.MemReader{Base: base, Buf: buf}, listObj, lay)
	if len(rows) != 1 || meta.Confidence != "medium" {
		t.Fatalf("unexpected rows=%+v meta=%+v", rows, meta)
	}
	if rows[0].ResultName != "kResult_TakeDamage" || rows[0].EffectAmount != 425 || rows[0].SpellID != 12345 || !rows[0].Cloaked {
		t.Fatalf("decoded result mismatch: %+v", rows[0])
	}
}
