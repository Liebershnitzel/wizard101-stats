// Package live bridges read-only Duel snapshots, combatdb/spelldb templates,
// combatlog event detection, infer.Tracker hidden-stat beliefs, and the
// canonical internal/combat engine.
package live

import (
	"fmt"
	"math"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
	"wizoracle/internal/spelldb"
)

// positionalSchools lists the 7 core schools in the live-verified WizGameStats
// vector slot order (0=Fire, 1=Ice, 2=Storm, 3=Myth, 4=Life, 5=Death, 6=Balance).
var positionalSchools = [7]combat.School{
	combat.SchoolFire,    // 0
	combat.SchoolIce,     // 1
	combat.SchoolStorm,   // 2
	combat.SchoolMyth,    // 3
	combat.SchoolLife,    // 4
	combat.SchoolDeath,   // 5
	combat.SchoolBalance, // 6
}

// SchoolFromID maps the numeric dashboard school ID convention onto
// combat.School.  ID 0 ("any"/universal) maps to empty string.
func SchoolFromID(id int) combat.School {
	switch id {
	case 1:
		return combat.SchoolFire
	case 2:
		return combat.SchoolIce
	case 3:
		return combat.SchoolStorm
	case 4:
		return combat.SchoolMyth
	case 5:
		return combat.SchoolLife
	case 6:
		return combat.SchoolDeath
	case 7:
		return combat.SchoolBalance
	case 8:
		return combat.SchoolStar
	case 9:
		return combat.SchoolSun
	case 10:
		return combat.SchoolMoon
	case 11:
		return combat.SchoolShadow
	default:
		return ""
	}
}

// SchoolIDFromName converts a combat.School name back to the dashboard numeric
// school ID (0 for universal/unknown).
func SchoolIDFromName(s combat.School) int {
	switch strings.ToLower(strings.TrimSpace(string(s))) {
	case "fire":
		return 1
	case "ice":
		return 2
	case "storm":
		return 3
	case "myth":
		return 4
	case "life":
		return 5
	case "death":
		return 6
	case "balance":
		return 7
	case "star":
		return 8
	case "sun":
		return 9
	case "moon":
		return 10
	case "shadow":
		return 11
	default:
		return 0
	}
}

// PositionalVectorIndex returns the inferred WizGameStats vector slot index
// for one of the seven primary schools.  This order is positional inference
// from adjacent named mastery/pip fields, not a binary enum proof.
func PositionalVectorIndex(s combat.School) (int, bool) {
	key := strings.ToLower(strings.TrimSpace(string(s)))
	for i, name := range positionalSchools {
		if strings.ToLower(string(name)) == key {
			return i, true
		}
	}
	return -1, false
}

// TargetKey returns the canonical participant identifier used in infer.Tracker.
func TargetKey(p duel.Participant) string {
	if p.GID != 0 {
		return fmt.Sprintf("0x%x", p.GID)
	}
	return strings.TrimSpace(p.Name)
}

// RulesFromDuel constructs canonical combat.Rules from live duel scalars and
// optional curve overrides, documenting ConstantsSource transparently.
func RulesFromDuel(d *duel.Duel) combat.Rules {
	if d == nil {
		return combat.DefaultRules()
	}
	var r combat.Rules
	if d.IsPVP {
		r = combat.PvPRules()
		r.ConstantsSource = "static_pvp_defaults"
	} else {
		r = combat.DefaultRules()
		r.ConstantsSource = "static_pve_defaults"
	}
	overridden := false
	if d.ScalarDamage > 0 && math.Abs(d.ScalarDamage-1.0) > 1e-6 {
		r.GlobalFactor *= d.ScalarDamage
		overridden = true
	}
	if d.ScalarPierce > 0 {
		r.ScalarPierce = d.ScalarPierce
		if math.Abs(d.ScalarPierce-1.0) > 1e-6 {
			overridden = true
		}
	}
	if d.DamageLimit > 0 {
		switch {
		case d.DamageLimit <= 10:
			r.DamageCurve.Limit = d.DamageLimit
		case d.DamageLimit <= 1000:
			r.DamageCurve.Limit = d.DamageLimit / 100.0
		default:
			r.DamageLimit = d.DamageLimit
		}
		overridden = true
	}
	if d.ResistLimit > 0 {
		if d.ResistLimit <= 2.0 {
			r.ResistCurve.Limit = d.ResistLimit
		} else {
			r.ResistCurve.Limit = d.ResistLimit / 100.0
		}
		overridden = true
	}
	if d.DK0 != 0 {
		r.DamageCurve.K0 = d.DK0
		overridden = true
	}
	if d.DN0 != 0 {
		r.DamageCurve.N0 = d.DN0
		overridden = true
	}
	if d.RK0 != 0 {
		r.ResistCurve.K0 = d.RK0
		overridden = true
	}
	if d.RN0 != 0 {
		r.ResistCurve.N0 = d.RN0
		overridden = true
	}
	for _, g := range d.Globals {
		sch := SchoolFromID(g.DamageType)
		switch g.EffectType {
		case 29, 25: // kModifyOutgoingHeal, kModifyIncomingHeal
			r.GlobalHealPercent += g.AmountPct
		case 31: // kModifyOutgoingArmorPiercing
			r.GlobalPierce += g.AmountPct
			r.GlobalPierceSchool = sch
		case 47, 98:
			r.GlobalCritical += g.AmountPct
			if g.EffectType == 98 {
				r.GlobalCriticalSchool = sch
			}
		case 24: // kMaximumIncomingDamage applies to each hit after critical.
			r.GlobalHitCap = g.AmountFlat
			if r.GlobalHitCap <= 0 {
				r.GlobalHitCap = g.AmountPct
			}
		case 30:
			r.GlobalConvertFrom = sch
			r.GlobalConvertTo = SchoolFromID(g.ConvertTo)
		case 40: // kModifyAccuracy
			r.GlobalAccuracy += g.AmountPct
		case 23, 28: // Both use positive values for increased damage.
			if sch != "" {
				r.GlobalSchool = sch
			}
			r.GlobalPercent += g.AmountPct
		default:
			if g.EffectType == 0 && (strings.EqualFold(g.Kind, "global") || strings.EqualFold(g.Kind, "aura")) {
				if sch != "" {
					r.GlobalSchool = sch
				}
				r.GlobalPercent += g.AmountPct
			}
		}
	}
	if overridden {
		r.ConstantsSource = "duel_runtime_overrides"
	}
	return r
}

// normGameStatPct normalizes a WizGameStats percent field to percent points.
// Participant scalar caches (StatDamage/StatResist/StatPierce) are NOT passed
// through this blindly if they are already percent points.
func normGameStatPct(v float64, unitScale string) float64 {
	if unitScale == "decimal_fraction" || unitScale == "fraction" {
		return v * 100.0
	}
	return v
}

func buildSchoolMap(vec duel.FloatVector, allVal float64, unitScale string, isPct bool) map[combat.School]float64 {
	if !vec.Valid || len(vec.Values) == 0 {
		return nil
	}
	out := make(map[combat.School]float64, len(positionalSchools)+4)
	baseAll := allVal
	if isPct {
		baseAll = normGameStatPct(allVal, unitScale)
	}
	for i, sch := range positionalSchools {
		if i >= len(vec.Values) {
			break
		}
		v := vec.Values[i]
		if isPct {
			v = normGameStatPct(v, unitScale)
		}
		out[sch] = baseAll + v
	}
	// Non-core slots aren't mapped reliably. Keep universal bonuses, plus
	// any uniform vector (e.g. flat resist applied to every school).
	universal := baseAll
	if len(vec.Values) > len(positionalSchools) && allEqual(vec.Values) {
		universal = out[combat.SchoolFire]
	}
	for _, school := range []combat.School{combat.SchoolShadow, combat.SchoolSun, combat.SchoolMoon, combat.SchoolStar} {
		out[school] = universal
	}
	return out
}

func allEqual(values []float64) bool {
	for _, value := range values[1:] {
		if value != values[0] {
			return false
		}
	}
	return true
}

type convertedEffects struct {
	effects      []combat.Effect
	auraDmg      float64
	auraBySchool map[combat.School]float64
	auraPierce   float64
	auraAccuracy float64
	auraHealOut  float64
	auraHealIn   float64
	critBonus    float64
	blockBonus   float64
}

func isHangingSource(e duel.Effect) bool {
	src := strings.ToLower(strings.TrimSpace(e.SourceList))
	if src == "hanging" || src == "public" {
		return true
	}
	if src == "aura" || src == "shadow" {
		return false
	}
	k := strings.ToLower(strings.TrimSpace(e.Kind))
	return k == "charm" || k == "ward"
}

func convertEffects(src []duel.Effect, forTarget bool) convertedEffects {
	var res convertedEffects
	for i, e := range src {
		order := e.Order
		if order == 0 {
			order = i
		}
		school := SchoolFromID(e.DamageType)
		if e.EffectType != 0 {
			switch e.EffectType {
			case 8, 43, 141: // kPushCharm, kCloakedCharm, kPushConvertedCharm
				if !forTarget {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.Charm, Amount: e.AmountPct,
						School: school, Order: order, Variant: variantForEffect(e),
					})
				}
			case 10, 44, 87, 143: // kPushWard, kCloakedWard, kCloakedWardNoRemove, kPushConvertedWard
				if forTarget {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.Ward, Amount: e.AmountPct,
						School: school, Order: order, Variant: variantForEffect(e),
					})
				}
			case 28, 23: // outgoing and incoming damage modifiers
				if forTarget != (e.EffectType == 23) || e.AmountPct == 0 {
					continue
				}
				kind, amount := combat.Charm, e.AmountPct
				if forTarget {
					kind, amount = combat.Ward, -e.AmountPct // aura resist uses the opposite sign
				}
				if isHangingSource(e) {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: kind, Amount: e.AmountPct, School: school,
						Order: order, Variant: variantForEffect(e),
					})
				} else if school == "" {
					res.auraDmg += amount
				} else {
					if res.auraBySchool == nil {
						res.auraBySchool = make(map[combat.School]float64)
					}
					res.auraBySchool[school] += amount
				}
			case 138: // kModifyIncomingDamageOverTime
				if forTarget && e.AmountPct != 0 {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.Ward, Amount: e.AmountPct,
						School: school, Order: order, Variant: variantForEffect(e), OverTimeOnly: true,
					})
				}
			case 139: // kModifyIncomingHealOverTime
				if forTarget && e.AmountPct != 0 {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.HealWard, Amount: e.AmountPct,
						School: school, Order: order, Variant: variantForEffect(e), OverTimeOnly: true,
					})
				}
			case 31: // kModifyOutgoingArmorPiercing
				if !forTarget && e.AmountPct != 0 {
					if isHangingSource(e) {
						res.effects = append(res.effects, combat.Effect{
							Name: e.Name, Kind: combat.PierceCharm, Amount: e.AmountPct,
							School: school, Order: order, Variant: variantForEffect(e),
						})
					} else {
						res.auraPierce += e.AmountPct
					}
				}
			case 40: // kModifyAccuracy
				if !forTarget && e.AmountPct != 0 {
					if isHangingSource(e) {
						res.effects = append(res.effects, combat.Effect{
							Name: e.Name, Kind: combat.AccuracyCharm, Amount: e.AmountPct,
							School: school, Order: order, Variant: variantForEffect(e),
						})
					} else {
						res.auraAccuracy += e.AmountPct
					}
				}
			case 29: // kModifyOutgoingHeal
				if !forTarget && e.AmountPct != 0 {
					if isHangingSource(e) {
						res.effects = append(res.effects, combat.Effect{
							Name: e.Name, Kind: combat.HealCharm, Amount: e.AmountPct,
							School: school, Order: order, Variant: variantForEffect(e),
						})
					} else {
						res.auraHealOut += e.AmountPct
					}
				}
			case 25: // kModifyIncomingHeal
				if forTarget && e.AmountPct != 0 {
					if isHangingSource(e) {
						res.effects = append(res.effects, combat.Effect{
							Name: e.Name, Kind: combat.HealWard, Amount: e.AmountPct,
							School: school, Order: order, Variant: variantForEffect(e),
						})
					} else {
						res.auraHealIn += e.AmountPct
					}
				}
			case 47, 98: // kCritBoost, kCritBoostSchoolSpecific
				if !forTarget && e.AmountPct != 0 {
					res.critBonus += e.AmountPct
				}
			case 48: // kCritBlock
				if forTarget && e.AmountPct != 0 {
					res.blockBonus += e.AmountPct
				}
			case 30: // kModifyOutgoingDamageType
				if !forTarget {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.Prism, School: school, Order: order, ConvertTo: SchoolFromID(e.ConvertTo),
					})
				}
			case 26: // kModifyIncomingDamageType
				if forTarget {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.Prism, School: school, Order: order, ConvertTo: SchoolFromID(e.ConvertTo),
					})
				}
			case 38: // kAbsorbDamage
				if forTarget && e.AmountFlat != 0 {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.Absorb, Amount: e.AmountFlat, School: school, Order: order,
					})
				}
			case 39: // kAbsorbHeal
				if forTarget && e.AmountFlat != 0 {
					res.effects = append(res.effects, combat.Effect{
						Name: e.Name, Kind: combat.HealAbsorb, Amount: e.AmountFlat, School: school, Order: order,
					})
				}
			}
			continue
		}

		kind := strings.ToLower(strings.TrimSpace(e.Kind))
		switch kind {
		case "aura", "aura-modifier":
			if e.AmountPct != 0 {
				res.auraDmg += e.AmountPct
			}
		case "charm", "charm-related":
			if !forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name:    e.Name,
					Kind:    combat.Charm,
					Amount:  e.AmountPct,
					School:  school,
					Order:   order,
					Variant: variantForEffect(e),
				})
			}
		case "pierce_charm":
			if !forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name: e.Name, Kind: combat.PierceCharm, Amount: e.AmountPct,
					School: school, Order: order, Variant: variantForEffect(e),
				})
			}
		case "accuracy_charm":
			if !forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name: e.Name, Kind: combat.AccuracyCharm, Amount: e.AmountPct,
					School: school, Order: order, Variant: variantForEffect(e),
				})
			}
		case "heal_charm":
			if !forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name: e.Name, Kind: combat.HealCharm, Amount: e.AmountPct,
					School: school, Order: order, Variant: variantForEffect(e),
				})
			}
		case "ward", "ward-related":
			if forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name:    e.Name,
					Kind:    combat.Ward,
					Amount:  e.AmountPct,
					School:  school,
					Order:   order,
					Variant: variantForEffect(e),
				})
			}
		case "heal_ward":
			if forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name: e.Name, Kind: combat.HealWard, Amount: e.AmountPct,
					School: school, Order: order, Variant: variantForEffect(e),
				})
			}
		case "prism":
			if forTarget {
				res.effects = append(res.effects, combat.Effect{
					Name:      e.Name,
					Kind:      combat.Prism,
					ConvertTo: SchoolFromID(e.ConvertTo),
					School:    school,
					Order:     order,
				})
			}
		case "absorb":
			if forTarget && e.AmountFlat != 0 {
				res.effects = append(res.effects, combat.Effect{
					Name:   e.Name,
					Kind:   combat.Absorb,
					Amount: e.AmountFlat,
					School: school,
					Order:  order,
				})
			}
		case "heal_absorb":
			if forTarget && e.AmountFlat != 0 {
				res.effects = append(res.effects, combat.Effect{
					Name: e.Name, Kind: combat.HealAbsorb, Amount: e.AmountFlat,
					School: school, Order: order,
				})
			}
		}
	}
	return res
}

func variantForEffect(e duel.Effect) string {
	if e.SpellID != 0 {
		return fmt.Sprintf("spell:%d:enchant:%d", e.SpellID, e.EnchantID)
	}
	return ""
}

// CasterFromParticipant translates a live Participant into combat.Caster.
// WizGameStats vectors and *All fields are normalized according to UnitScale,
// without double-multiplying participant scalar caches.
func CasterFromParticipant(p duel.Participant, _ *duel.Duel) combat.Caster {
	school := SchoolFromID(p.SchoolID)
	us := p.Stats.UnitScale
	c := combat.Caster{
		Level:    p.MobLevel,
		School:   school,
		Accuracy: p.Stats.Accuracy,
		Critical: p.Stats.CritRating,
		HealOut:  p.Stats.HealOutPct,
	}
	if p.Stats.StatDamage != 0 {
		c.Damage = p.Stats.StatDamage
	} else {
		c.Damage = p.Stats.DamagePct
	}
	if p.Stats.StatPierce != 0 {
		c.Pierce = p.Stats.StatPierce
	} else {
		c.Pierce = p.Stats.Pierce
	}
	if p.Stats.DamageFlat != 0 {
		c.FlatDamage = p.Stats.DamageFlat
	} else {
		c.FlatDamage = p.Stats.DamageFlatAll
	}
	if p.Stats.ReferenceLevel > 0 && c.Level <= 0 {
		c.Level = int(p.Stats.ReferenceLevel)
	}
	if p.Stats.DamageByIndex.Valid {
		c.DamageBySchool = buildSchoolMap(p.Stats.DamageByIndex, p.Stats.DamageAllPct, us, true)
		if v, ok := c.DamageBySchool[school]; ok {
			c.Damage = v
		}
	} else if p.Stats.DamageAllPct != 0 && c.Damage == 0 {
		c.Damage = normGameStatPct(p.Stats.DamageAllPct, us)
	}
	if p.Stats.DamageFlatByIndex.Valid {
		c.FlatDamageBySchool = buildSchoolMap(p.Stats.DamageFlatByIndex, p.Stats.DamageFlatAll, us, false)
	}
	if p.Stats.PierceByIndex.Valid {
		c.PierceBySchool = buildSchoolMap(p.Stats.PierceByIndex, p.Stats.PierceAllPct, us, true)
		if v, ok := c.PierceBySchool[school]; ok {
			c.Pierce = v
		}
	} else if p.Stats.PierceAllPct != 0 && c.Pierce == 0 {
		c.Pierce = normGameStatPct(p.Stats.PierceAllPct, us)
	}
	if p.Stats.AccuracyByIndex.Valid {
		c.AccuracyBySchool = buildSchoolMap(p.Stats.AccuracyByIndex, p.Stats.AccuracyAllPct, us, true)
		if v, ok := c.AccuracyBySchool[school]; ok {
			c.Accuracy = v
		}
	} else if p.Stats.AccuracyAllPct != 0 && c.Accuracy == 0 {
		c.Accuracy = normGameStatPct(p.Stats.AccuracyAllPct, us)
	}
	if p.Stats.CritRatingByIndex.Valid {
		c.CriticalBySchool = buildSchoolMap(p.Stats.CritRatingByIndex, p.Stats.CritRatingAll, us, false)
		if v, ok := c.CriticalBySchool[school]; ok {
			c.Critical = v
		}
	} else if p.Stats.CritRatingAll != 0 && c.Critical == 0 {
		c.Critical = p.Stats.CritRatingAll
	}
	if p.Stats.HealOutAllPct != 0 && c.HealOut == 0 {
		c.HealOut = normGameStatPct(p.Stats.HealOutAllPct, us)
	}

	ce := convertEffects(p.Effects, false)
	c.Effects = ce.effects
	c.Aura = ce.auraDmg
	c.AuraBySchool = ce.auraBySchool
	c.AuraPierce = ce.auraPierce
	c.AuraAccuracy = ce.auraAccuracy
	c.AuraHealOut = ce.auraHealOut
	c.CriticalBonus = ce.critBonus
	return c
}

// TargetFromParticipant translates a defender Participant and optional
// infer.TargetBelief into combat.Target plus an honest EvidenceTier and
// confidence label ("inferred", "decoded", or "assumed").
func TargetFromParticipant(p duel.Participant, spellSchool combat.School, belief *infer.TargetBelief) (combat.Target, combat.EvidenceTier, string) {
	us := p.Stats.UnitScale
	t := combat.Target{
		HP:     float64(p.HP),
		Level:  p.MobLevel,
		Block:  p.Stats.BlockRating,
		HealIn: p.Stats.HealInPct,
	}
	if p.Stats.ReferenceLevel > 0 && t.Level <= 0 {
		t.Level = int(p.Stats.ReferenceLevel)
	}
	if p.Stats.StatResist != 0 {
		t.Resist = p.Stats.StatResist
	} else if p.Stats.ResistAllPct != 0 {
		t.Resist = normGameStatPct(p.Stats.ResistAllPct, us)
	} else {
		t.Resist = p.Stats.ResistPct
	}
	if p.Stats.ResistFlat != 0 {
		t.FlatResist = p.Stats.ResistFlat
	} else {
		t.FlatResist = p.Stats.ResistFlatAll
	}
	if p.Stats.HealInAllPct != 0 && t.HealIn == 0 {
		t.HealIn = normGameStatPct(p.Stats.HealInAllPct, us)
	}

	hasDecoded := p.Stats.ResistByIndex.Valid || p.Stats.StatResist != 0 || p.Stats.ResistPct != 0 ||
		p.Stats.ResistAllPct != 0 || p.Stats.BlockRating != 0 || p.Stats.BlockRatingByIndex.Valid
	if p.Stats.ResistByIndex.Valid {
		t.ResistBySchool = buildSchoolMap(p.Stats.ResistByIndex, p.Stats.ResistAllPct, us, true)
		if v, ok := t.ResistBySchool[spellSchool]; ok {
			t.Resist = v
		}
	}
	if p.Stats.ResistFlatByIndex.Valid {
		t.FlatResistBySchool = buildSchoolMap(p.Stats.ResistFlatByIndex, p.Stats.ResistFlatAll, us, false)
		if v, ok := t.FlatResistBySchool[spellSchool]; ok {
			t.FlatResist = v
		}
	}
	if p.Stats.BlockRatingByIndex.Valid {
		t.BlockBySchool = buildSchoolMap(p.Stats.BlockRatingByIndex, p.Stats.BlockRatingAll, us, false)
		if v, ok := t.BlockBySchool[spellSchool]; ok {
			t.Block = v
		}
	} else if p.Stats.BlockRatingAll != 0 && t.Block == 0 {
		t.Block = p.Stats.BlockRatingAll
	}

	te := convertEffects(p.Effects, true)
	t.Effects = te.effects
	t.AuraResist = te.auraDmg
	t.AuraResistBySchool = te.auraBySchool
	t.AuraHealIn = te.auraHealIn
	t.BlockBonus = te.blockBonus

	// Overlay informative inferred beliefs onto hidden/enemy defensive stats.
	usedInferred := false
	if belief != nil {
		for sch, sb := range belief.Schools {
			if est, ok := sb.Resist.Estimate(); ok {
				if t.ResistBySchool == nil {
					t.ResistBySchool = map[combat.School]float64{}
				}
				t.ResistBySchool[sch] = est
				if sch == spellSchool || spellSchool == "" {
					t.Resist = est
				}
				usedInferred = true
			}
			if est, ok := sb.FlatResist.Estimate(); ok {
				if t.FlatResistBySchool == nil {
					t.FlatResistBySchool = map[combat.School]float64{}
				}
				t.FlatResistBySchool[sch] = est
				if sch == spellSchool || spellSchool == "" {
					t.FlatResist = est
				}
				usedInferred = true
			}
		}
		if est, ok := belief.Block.Estimate(); ok {
			t.Block = est
			usedInferred = true
		}
	}

	switch {
	case usedInferred:
		return t, combat.TierInferred, "inferred"
	case hasDecoded:
		return t, combat.TierDecoded, "decoded"
	default:
		return t, combat.TierUnvalidated, "assumed"
	}
}

// PipPoolFromParticipant converts a participant's pip counts and mastery map
// into combat.PipPool for X-pip / per-pip spell forecasting.
func PipPoolFromParticipant(p duel.Participant) combat.PipPool {
	pool := combat.PipPool{
		Regular: p.Pips.Normal,
		Power:   p.Pips.Power,
		Shadow:  p.Pips.Shadow,
	}
	if len(p.Pips.School) > 0 {
		pool.School = make(map[combat.School]int, len(p.Pips.School))
		for k, v := range p.Pips.School {
			if v > 0 {
				pool.School[combat.School(k)] = v
			}
		}
	}
	for k, ok := range p.Stats.Mastery {
		if ok {
			pool.Mastery = append(pool.Mastery, combat.School(k))
		}
	}
	return pool
}

// EnrichDuel fills missing participant names, card metadata, and effect names
// using the mined spelldb database without mutating authoritative numeric stats.
func EnrichDuel(d *duel.Duel, db *spelldb.DB) {
	if d == nil || db == nil {
		return
	}
	for i := range d.Participants {
		p := &d.Participants[i]
		if strings.TrimSpace(p.Name) == "" && p.TemplateID != 0 {
			if cr := db.CreatureByTemplateID(uint32(p.TemplateID)); cr != nil && cr.Name != "" {
				p.Name = cr.Name
			}
		}
		for j := range p.Hand {
			c := &p.Hand[j]
			if c.EnchantID != 0 {
				if enchant := db.SpellByTemplateID(uint32(c.EnchantID)); enchant != nil {
					c.EnchantName = enchant.Name
				}
			}
			sp := db.SpellByTemplateID(uint32(c.TemplateID))
			if sp == nil && strings.TrimSpace(c.Name) != "" {
				sp = db.LookupName(c.Name)
			}
			if sp == nil {
				continue
			}
			c.DBMatched = true
			if strings.TrimSpace(c.Name) == "" {
				c.Name = sp.Name
			}
			if c.School == "" {
				c.School = sp.School
			}
			if c.DamageType == 0 {
				c.DamageType = SchoolIDFromName(combat.School(sp.School))
			}
			if c.Accuracy == 0 && sp.Accuracy > 0 {
				c.Accuracy = float64(sp.Accuracy)
			}
			if c.PipCost == 0 && sp.Cost != nil && sp.Cost.RegularPips > 0 {
				c.PipCost = int(sp.Cost.RegularPips)
			}
			mapped := spelldb.MapForecastInput(sp)
			c.SpellType = mapped.Type
			if c.BaseMin == 0 && c.BaseMax == 0 {
				if mapped.Spell.Min > 0 || mapped.Spell.Max > 0 {
					c.BaseMin = mapped.Spell.Min
					c.BaseMax = mapped.Spell.Max
				} else if sp.Damage != nil && sp.Damage.Direct != nil {
					c.BaseMin = float64(sp.Damage.Direct.Min)
					c.BaseMax = float64(sp.Damage.Direct.Max)
				}
			}
		}
		for j := range p.Effects {
			e := &p.Effects[j]
			if e.SpellID != 0 {
				if sp := db.SpellByTemplateID(uint32(e.SpellID)); sp != nil {
					if sp.Name != "" && (e.Name == "" || strings.HasPrefix(e.Name, "k")) {
						e.Name = sp.Name
					}
				}
			}
		}
	}
}

func enchantFlatForCard(c duel.Card, db *spelldb.DB) float64 {
	if c.EnchantID == 0 || db == nil {
		return 0
	}
	if enchSp := db.SpellByTemplateID(uint32(c.EnchantID)); enchSp != nil {
		if flat, ok := spelldb.EnchantFlatDamage(enchSp); ok {
			return flat
		}
	}
	return 0
}
