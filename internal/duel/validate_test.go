package duel

import (
	"math"
	"testing"

	"wizoracle/internal/schema"
)

func (b *memBuilder) f32(va uint64, v float32) {
	b.u32(va, math.Float32bits(v))
}

func makeSyntheticSchema() *schema.Schema {
	return &schema.Schema{
		Classes: map[uint64]*schema.Class{
			DuelDesc: {
				Desc: DuelDesc,
				Fields: map[string]schema.Field{
					"m_duelID.m_full":       {Name: "m_duelID.m_full", Offset: 0x48},
					"m_flatParticipantList": {Name: "m_flatParticipantList", Offset: 0x50},
					"m_combatResolver":      {Name: "m_combatResolver", Offset: 0x88},
					"m_planningTimer":       {Name: "m_planningTimer", Offset: 0x90},
					"m_bPVP":                {Name: "m_bPVP", Offset: 0xb0},
					"m_bBattleground":       {Name: "m_bBattleground", Offset: 0xb1},
					"m_bRaid":               {Name: "m_bRaid", Offset: 0xb2},
					"m_roundNum":            {Name: "m_roundNum", Offset: 0xc0},
					"m_duelPhase":           {Name: "m_duelPhase", Offset: 0xc4},
					"m_scalarDamage":        {Name: "m_scalarDamage", Offset: 0x258},
					"m_scalarPierce":        {Name: "m_scalarPierce", Offset: 0x260},
					"m_damageLimit":         {Name: "m_damageLimit", Offset: 0x264},
					"m_resistLimit":         {Name: "m_resistLimit", Offset: 0x270},
				},
			},
			ParticipantDesc: {
				Desc: ParticipantDesc,
				Fields: map[string]schema.Field{
					"m_ownerID.m_full":       {Name: "m_ownerID.m_full", Offset: 0x70},
					"m_templateID.m_full":    {Name: "m_templateID.m_full", Offset: 0x78},
					"m_isPlayer":             {Name: "m_isPlayer", Offset: 0x80},
					"m_teamID":               {Name: "m_teamID", Offset: 0x90},
					"m_primaryMagicSchoolID": {Name: "m_primaryMagicSchoolID", Offset: 0x94},
					"m_pipCount":             {Name: "m_pipCount", Offset: 0x98},
					"m_stunned":              {Name: "m_stunned", Offset: 0xbc},
					"m_untargetable":         {Name: "m_untargetable", Offset: 0xce},
					"m_playerHealth":         {Name: "m_playerHealth", Offset: 0xfc},
					"m_maxPlayerHealth":      {Name: "m_maxPlayerHealth", Offset: 0x100},
					"m_maxHandSize":          {Name: "m_maxHandSize", Offset: 0x108},
					"m_pHand":                {Name: "m_pHand", Offset: 0x110},
					"m_pGameStats":           {Name: "m_pGameStats", Offset: 0x148},
					"m_isMinion":             {Name: "m_isMinion", Offset: 0x1a0},
					"m_isMonster":            {Name: "m_isMonster", Offset: 0x1ac},
					"m_hangingEffects":       {Name: "m_hangingEffects", Offset: 0x1b8},
					"m_statDamage":           {Name: "m_statDamage", Offset: 0x358},
					"m_statResist":           {Name: "m_statResist", Offset: 0x35c},
					"m_statPierce":           {Name: "m_statPierce", Offset: 0x360},
					"m_mobLevel":             {Name: "m_mobLevel", Offset: 0x364},
					"m_archmasteryPoints":    {Name: "m_archmasteryPoints", Offset: 0x370},
					"m_maxArchmasteryPoints": {Name: "m_maxArchmasteryPoints", Offset: 0x374},
					"m_archmasterySchool":    {Name: "m_archmasterySchool", Offset: 0x378},
				},
			},
			StatBlockDesc: {
				Desc: StatBlockDesc,
				Fields: map[string]schema.Field{
					"m_dmgBonusPercentAll":            {Name: "m_dmgBonusPercentAll", Offset: 0x10},
					"m_dmgBonusFlatAll":               {Name: "m_dmgBonusFlatAll", Offset: 0x14},
					"m_dmgReducePercentAll":           {Name: "m_dmgReducePercentAll", Offset: 0x18},
					"m_dmgReduceFlatAll":              {Name: "m_dmgReduceFlatAll", Offset: 0x1c},
					"m_apBonusPercentAll":             {Name: "m_apBonusPercentAll", Offset: 0x20},
					"m_accBonusPercentAll":            {Name: "m_accBonusPercentAll", Offset: 0x24},
					"m_criticalHitRatingAll":          {Name: "m_criticalHitRatingAll", Offset: 0x28},
					"m_blockRatingAll":                {Name: "m_blockRatingAll", Offset: 0x2c},
					"m_healBonusPercentAll":           {Name: "m_healBonusPercentAll", Offset: 0x30},
					"m_healIncBonusPercentAll":        {Name: "m_healIncBonusPercentAll", Offset: 0x34},
					"m_powerPipBonusPercentAll":       {Name: "m_powerPipBonusPercentAll", Offset: 0x38},
					"m_shadowPipBonusPercent":         {Name: "m_shadowPipBonusPercent", Offset: 0x3c},
					"m_stunResistancePercent":         {Name: "m_stunResistancePercent", Offset: 0x40},
					"m_archmasteryBase":               {Name: "m_archmasteryBase", Offset: 0x44},
					"m_archmasteryBonusFlat":          {Name: "m_archmasteryBonusFlat", Offset: 0x48},
					"m_archmasteryBonusPercentage":    {Name: "m_archmasteryBonusPercentage", Offset: 0x4c},
					"m_powerPipBase":                  {Name: "m_powerPipBase", Offset: 0x50},
					"m_referenceLevel":                {Name: "m_referenceLevel", Offset: 0x54, Kind: schema.KindInt32},
					"m_baseHitpoints":                 {Name: "m_baseHitpoints", Offset: 0x58, Kind: schema.KindInt32},
					"m_dmgBonusPercent":               {Name: "m_dmgBonusPercent", Offset: 0x60},
					"m_dmgBonusFlat":                  {Name: "m_dmgBonusFlat", Offset: 0x78},
					"m_accBonusPercent":               {Name: "m_accBonusPercent", Offset: 0x90},
					"m_apBonusPercent":                {Name: "m_apBonusPercent", Offset: 0xa8},
					"m_dmgReducePercent":              {Name: "m_dmgReducePercent", Offset: 0xc0},
					"m_dmgReduceFlat":                 {Name: "m_dmgReduceFlat", Offset: 0xd8},
					"m_criticalHitRatingBySchool":     {Name: "m_criticalHitRatingBySchool", Offset: 0xf0},
					"m_blockRatingBySchool":           {Name: "m_blockRatingBySchool", Offset: 0x108},
					"m_pipConversionPercentPerSchool": {Name: "m_pipConversionPercentPerSchool", Offset: 0x120},
					"m_fireMastery":                   {Name: "m_fireMastery", Offset: 0x140},
				},
			},
			0x1434ff3d0: {
				Desc: 0x1434ff3d0,
				Fields: map[string]schema.Field{
					"m_genericPips": {Offset: 0x50},
					"m_powerPips":   {Offset: 0x51},
					"m_balancePips": {Offset: 0x52},
					"m_deathPips":   {Offset: 0x53},
					"m_firePips":    {Offset: 0x54},
					"m_icePips":     {Offset: 0x55},
					"m_lifePips":    {Offset: 0x56},
					"m_mythPips":    {Offset: 0x57},
					"m_stormPips":   {Offset: 0x58},
					"m_shadowPips":  {Offset: 0x59},
				},
			},
		},
	}
}

func writeF32Vec(b *memBuilder, vecVA, dataVA uint64, vals []float32) {
	b.u64(vecVA, dataVA)
	b.u64(vecVA+8, dataVA+uint64(len(vals)*4))
	b.u64(vecVA+16, dataVA+uint64(len(vals)*4))
	for i, v := range vals {
		b.f32(dataVA+uint64(i*4), v)
	}
}

func TestValidateDuelRejectsBogusLiveObject(t *testing.T) {
	b := newMem(testBase, 0x20000)
	sch := makeSyntheticSchema()
	rd, err := NewReader(b.m, sch)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	duelVA := testBase + 0x100
	partVA := testBase + 0x1000
	vecVA := testBase + 0x2000
	b.u64(duelVA+0x48, 0x9999)
	b.u64(duelVA+0x50, vecVA)
	b.u64(duelVA+0x58, vecVA+8) // only 1 participant
	b.u64(duelVA+0x60, vecVA+8)
	b.u64(vecVA, partVA)
	b.u32(duelVA+0xc0, 2)
	b.u32(duelVA+0xc4, 2)
	b.f32(duelVA+0x258, 6.58e-33) // exact subnormal garbage seen live!
	b.u32(partVA+0xfc, 0)
	b.u32(partVA+0x100, 15)

	rep := rd.ValidateDuelCandidate(duelVA)
	if rep.Valid {
		t.Fatalf("bogus duel unexpectedly validated: %+v", rep)
	}
	if rep.Rejection == "" {
		t.Fatal("expected explicit rejection reason")
	}

	// Even with sane scalarDamage, 1 participant + hp=0/15 must still reject.
	b.f32(duelVA+0x258, 1.0)
	rep = rd.ValidateDuelCandidate(duelVA)
	if rep.Valid {
		t.Fatalf("single-participant duel unexpectedly validated: %+v", rep)
	}
}

func TestValidateAndReadDuelEndToEnd(t *testing.T) {
	b := newMem(testBase, 0x20000)
	sch := makeSyntheticSchema()
	rd, err := NewReader(b.m, sch)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}

	duelVA := testBase + 0x200
	p1 := testBase + 0x1000
	p2 := testBase + 0x2000
	vecBuf := testBase + 0x3000
	ctrl1 := testBase + 0x3100
	ctrl2 := testBase + 0x3140
	gs1 := testBase + 0x4000
	gsData := testBase + 0x4400
	handObj := testBase + 0x5000
	card1 := testBase + 0x5400
	eff1 := testBase + 0x6000
	eff2 := testBase + 0x6200
	eff3 := testBase + 0x6400

	// Duel header
	b.u64(duelVA+0x48, 0xdead0001)
	b.u64(duelVA+0x50, vecBuf)
	b.u64(duelVA+0x58, vecBuf+32) // 2 shared_ptr entries (stride 16)
	b.u64(duelVA+0x60, vecBuf+32)
	b.u64(duelVA+0x88, testBase+0x7000) // resolver ptr
	b.f32(duelVA+0x90, 25.0)
	b.u8(duelVA+0xb0, 0)
	b.u8(duelVA+0xb1, 0)
	b.u8(duelVA+0xb2, 0)
	b.u32(duelVA+0xc0, 3)
	b.u32(duelVA+0xc4, 2) // Planning
	b.f32(duelVA+0x258, 1.0)
	b.f32(duelVA+0x260, 1.0)
	b.f32(duelVA+0x264, 0)
	b.f32(duelVA+0x270, 100)

	// shared_ptr<CombatParticipant> vector
	b.u64(vecBuf, p1)
	b.u64(vecBuf+8, ctrl1)
	b.u32(ctrl1+8, 2)
	b.u64(vecBuf+16, p2)
	b.u64(vecBuf+24, ctrl2)
	b.u32(ctrl2+8, 1)

	// Player participant
	b.u64(p1+0x70, 0x1001)
	b.u64(p1+0x78, 0x10)
	b.u8(p1+0x80, 1)
	b.u32(p1+0x90, 0) // team 0
	b.u32(p1+0x94, 1) // fire
	b.u8(p1+0x98, 2)  // normal pips
	b.u8(p1+0x99, 2)  // power pips
	b.u8(p1+0x9c, 1)  // fire school pip
	b.u32(p1+0xfc, 3200)
	b.u32(p1+0x100, 4000)
	b.u32(p1+0x108, 7)
	b.u64(p1+0x110, handObj)
	b.u64(p1+0x148, gs1)
	b.f32(p1+0x358, 95)
	b.f32(p1+0x360, 22)
	b.u32(p1+0x370, 4)
	b.u32(p1+0x374, 6)
	b.u32(p1+0x378, 1)

	// WizGameStats vectors
	b.f32(gs1+0x10, 10)
	b.f32(gs1+0x50, .40)
	b.f32(gs1+0x38, .57)
	b.u32(gs1+0x54, 161)
	b.u32(gs1+0x58, 4769)
	writeF32Vec(b, gs1+0x60, gsData, []float32{0, 0, 95, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0x78, gsData+0x40, []float32{0, 0, 12, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0x90, gsData+0x80, []float32{0, 0, 15, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0xa8, gsData+0xc0, []float32{0, 0, 22, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0xc0, gsData+0x100, []float32{10, 10, 10, 10, 10, 10, 10})
	writeF32Vec(b, gs1+0xd8, gsData+0x140, []float32{0, 0, 0, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0xf0, gsData+0x180, []float32{0, 0, 380, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0x108, gsData+0x1c0, []float32{0, 0, 60, 0, 0, 0, 0})
	writeF32Vec(b, gs1+0x120, gsData+0x200, []float32{0, 0, 50, 0, 0, 0, 0})
	b.u8(gs1+0x140, 1) // fire mastery

	// Hand list
	buildList(b, handObj+spellListHead, []uint64{card1})
	b.u32(card1+deckEntryTemplate, 55501)
	b.u32(card1+deckEntryEnchant, 777)
	b.u32(card1+deckEntryQuantity, 1)

	// Effect lists on p1 (public blade) and p2 (public prism + absorb).
	// Use separate sentinel/node memory because the four list headers are
	// only 0x10 bytes apart on CombatParticipant.
	nextListMem := testBase + 0x8000
	placeList := func(contVA uint64, objs []uint64) {
		sentinel := nextListMem
		nextListMem += 0x20
		b.u64(contVA, sentinel)
		b.u64(contVA+8, uint64(len(objs)))
		if len(objs) == 0 {
			b.u64(sentinel, sentinel)
			b.u64(sentinel+8, sentinel)
			return
		}
		nodes := make([]uint64, len(objs))
		for i := range objs {
			nodes[i] = nextListMem
			nextListMem += 0x20
		}
		b.u64(sentinel, nodes[0])
		b.u64(sentinel+8, nodes[len(nodes)-1])
		for i, nv := range nodes {
			next := sentinel
			if i+1 < len(nodes) {
				next = nodes[i+1]
			}
			prev := sentinel
			if i > 0 {
				prev = nodes[i-1]
			}
			b.u64(nv, next)
			b.u64(nv+8, prev)
			b.u64(nv+0x10, objs[i])
			b.u64(nv+0x18, objs[i]+0x8000)
		}
	}

	lay := DefaultEffectLayout()
	placeList(p1+participantPublicHangingEffects, []uint64{eff1})
	writeEffect(b, eff1, lay, map[uint64]uint32{
		lay.EffectType: 8, lay.EffectParam: 35, lay.DamageType: 1, lay.SpellTemplate: 1001,
	})
	placeList(p1+participantHangingEffects, nil)
	placeList(p1+participantAuraEffects, nil)
	placeList(p1+participantShadowSpellEffects, nil)

	// Enemy participant
	b.u64(p2+0x70, 0x2001)
	b.u8(p2+0x1ac, 1) // monster
	b.u32(p2+0x90, 1) // team 1
	b.u32(p2+0x94, 6) // death
	b.u32(p2+0xfc, 9000)
	b.u32(p2+0x100, 14000)
	b.u32(p2+0x108, 7)
	b.f32(p2+0x35c, 48)
	placeList(p2+participantPublicHangingEffects, []uint64{eff2, eff3})
	writeEffect(b, eff2, lay, map[uint64]uint32{lay.EffectType: 26, lay.DamageType: 1, lay.SpellTemplate: 2001}) // prism
	writeEffect(b, eff3, lay, map[uint64]uint32{lay.EffectType: 38, lay.EffectParam: 250, lay.SpellTemplate: 2002}) // absorb
	placeList(p2+participantHangingEffects, nil)
	placeList(p2+participantAuraEffects, nil)
	placeList(p2+participantShadowSpellEffects, nil)

	rep := rd.ValidateDuelCandidate(duelVA)
	if !rep.Valid {
		t.Fatalf("valid duel rejected: %+v", rep)
	}
	if !rep.HasPlayer || !rep.HasValidGameStats || rep.TeamCount != 2 || rep.ParticipantCount != 2 {
		t.Fatalf("unexpected candidate report: %+v", rep)
	}

	d, err := rd.ReadDuel(duelVA)
	if err != nil {
		t.Fatalf("ReadDuel: %v", err)
	}
	if d.PhaseName != "Planning" || d.Round != 3 {
		t.Fatalf("duel header wrong: %+v", d)
	}
	me := d.Participants[0]
	if chance := me.Stats.PowerPipChance; chance == nil || math.Abs(*chance-.97) > 1e-6 {
		t.Fatalf("duel power pip chance = %v, want 97%%", chance)
	}
	if _, err := rd.ReadCharacterStats(gs1, d); err != ErrNoPlayerStats {
		t.Fatal("the last duel's combat copy should be skipped after combat")
	}
	// The game can reuse a combat address for the standalone character.
	b.f32(gs1+0x38, .49)
	if sheet, err := rd.ReadCharacterStats(gs1, d); err != nil || sheet.PowerPipChance == nil || math.Abs(*sheet.PowerPipChance-.89) > 1e-6 {
		t.Fatalf("pip-only gear change at the same level and HP: %+v, %v", sheet, err)
	}
	b.f32(gs1+0x38, .57)
	b.u32(gs1+0x58, 8509)
	sheet, err := rd.ReadCharacterStats(gs1, d)
	if err != nil || sheet.PowerPipChance == nil || math.Abs(*sheet.PowerPipChance-.97) > 1e-6 {
		t.Fatalf("standalone stats at a reused address: %+v, %v", sheet, err)
	}
	b.f32(gs1+0x38, .66)
	b.f32(gs1+0x10, 18)
	updated, err := rd.ReadCharacterStats(gs1, d)
	if err != nil || updated.PowerPipChance == nil || *updated.PowerPipChance != 1 || updated.DamageAllPct != 18 {
		t.Fatalf("gear change did not update chance and damage: %+v, %v", updated, err)
	}
	delete(rd.Stats, "m_powerPipBase")
	legacy, err := rd.ReadStats(gs1)
	if err != nil || legacy.PowerPipChance != nil || math.Abs(legacy.PowerPipBonusAll-.66) > 1e-6 {
		t.Fatalf("missing base should leave only the bonus: %+v, %v", legacy, err)
	}
	if len(me.Hand) != 1 || me.Hand[0].TemplateID != 55501 || me.Hand[0].EnchantID != 777 {
		t.Fatalf("hand not wired through ReadHand: %+v", me.Hand)
	}
	if len(me.Effects) != 1 || me.Effects[0].Kind != "charm" || me.Effects[0].AmountPct != 35 {
		t.Fatalf("effects not wired through ReadParticipantEffects: %+v", me.Effects)
	}
	if me.Archmastery == nil || me.Archmastery.Points != 4 || me.Archmastery.MaxPoints != 6 {
		t.Fatalf("archmastery wrong: %+v", me.Archmastery)
	}
	if me.Stats.UnitScale != "percent_points" || me.Stats.SchoolOrderStatus != "positional_inferred" || !me.Stats.Mastery["fire"] {
		t.Fatalf("stats metadata wrong: %+v", me.Stats)
	}
	if me.Pips.Normal != 2 || me.Pips.Power != 2 || me.Pips.School["fire"] != 1 {
		t.Fatalf("pips wrong: %+v", me.Pips)
	}
	enemy := d.Participants[1]
	if len(enemy.Effects) != 2 || enemy.Effects[0].Kind != "prism" || enemy.Effects[1].Kind != "absorb" || enemy.Effects[1].AmountFlat != 250 {
		t.Fatalf("enemy prism/absorb decode wrong: %+v", enemy.Effects)
	}
}

func TestNewReaderSignatureFallback(t *testing.T) {
	sch := &schema.Schema{
		Classes: map[uint64]*schema.Class{
			0x999001: {
				Desc: 0x999001,
				Fields: map[string]schema.Field{
					"m_flatParticipantList": {Offset: 0x50},
					"m_roundNum":            {Offset: 0xc0},
				},
			},
			0x999002: {
				Desc: 0x999002,
				Fields: map[string]schema.Field{
					"m_playerHealth":    {Offset: 0xfc},
					"m_maxPlayerHealth": {Offset: 0x100},
					"m_hangingEffects":  {Offset: 0x1b8},
				},
			},
		},
	}
	rd, err := NewReader(newMem(testBase, 0x1000).m, sch)
	if err != nil {
		t.Fatalf("NewReader signature fallback failed: %v", err)
	}
	if len(rd.Duel) == 0 || len(rd.Participant) == 0 {
		t.Fatal("fallback layouts empty")
	}
}
