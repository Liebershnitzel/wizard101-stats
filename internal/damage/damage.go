// Package damage ports the Wizard101 CombatResolver damage pipeline.
//
// Canonical client-resolver ordering (shared code with server):
//
//   1. enchant:   flat enchant damage adds to the card's base damage
//   2. stat%:    x *= 1 + caster statDamage/100   (rolled-up total only —
//                stat-block fields are the same data decomposed)
//   3. blades:   x *= product(1 + outgoing charm%/100)  (school-matching)
//   4. weakness: x *= product(1 + negative outgoing%/100)  (-25% etc.)
//   5. global:   x *= duel scalar damage modifier
//   6. pierce:   effResist = max(0, targetResist - casterPierce - pierceShred)
//   7. resist:   x *= 1 - effResist/100        (clamped 0..resistLimit)
//   8. shields:  x *= product(1 + negative incoming ward%/100)  (Tower -50%)
//   9. traps:    x *= product(1 + positive incoming trap%/100)
//  10. flat:     x += caster flat damage - target flat resist
//  11. clamp:    x clamped to [0, damageLimit] if limit > 0
//
// Crit doubles the result when it triggers (not folded into prediction —
// reported as a separate crit range). Stage order is data-driven so runtime
// A/B validation against observed hits can reorder it.
package damage

import (
	"fmt"
	"math"

	"wizoracle/internal/duel"
)

// Stage enumerates pipeline steps in execution order.
type Stage int

const (
	StEnchant Stage = iota
	StStatPct
	StBlades
	StWeakness
	StGlobal
	StResist
	StShields
	StTraps
	StFlat
	StClamp
)

// Order is the default stage sequence.
var Order = []Stage{
	StEnchant, StStatPct, StBlades, StWeakness, StGlobal,
	StResist, StShields, StTraps, StFlat, StClamp,
}

// Trace records one pipeline step for dashboard explainability.
type Step struct {
	Stage    Stage   `json:"stage"`
	Label    string  `json:"label"`
	Factor   float64 `json:"factor"`
	Running  float64 `json:"running"`
}

// Result is a predicted hit.
type Result struct {
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Steps []Step  `json:"steps"`
}

// Ctx carries caster/target/duel inputs.
type Ctx struct {
	Caster   *duel.Participant
	Target   *duel.Participant
	Duel     *duel.Duel
	Card     *duel.Card
	Enchant  float64 // flat damage added by enchantment
	CritMult float64 // 0 = no crit; typically 2.0
}

// schoolMatch reports whether an effect applies to this damage type.
// dmgType uses the game's school IDs; -1 (or 0 = ANY) matches all.
func schoolMatch(effectDmgType, cardDmgType int) bool {
	if effectDmgType <= 0 {
		return true // ANY / universal
	}
	return effectDmgType == cardDmgType
}

// splitEffects partitions caster effects into outgoing+ (blades) and
// outgoing- (weaknesses), and target effects into incoming- (shields)
// and incoming+ (traps). Only damage-type matching effects count;
// "any" (<=0) always matches.
func splitEffects(c *Ctx) (blades, weaknesses, shields, traps []duel.Effect) {
	dt := c.Card.DamageType
	for _, e := range c.Caster.Effects {
		if !schoolMatch(e.DamageType, dt) {
			continue
		}
		if e.AmountPct >= 0 {
			blades = append(blades, e)
		} else {
			weaknesses = append(weaknesses, e)
		}
	}
	for _, e := range c.Target.Effects {
		if !schoolMatch(e.DamageType, dt) {
			continue
		}
		if e.AmountPct < 0 {
			shields = append(shields, e)
		} else if e.AmountPct > 0 {
			traps = append(traps, e)
		}
	}
	return
}

// Resolve runs the pipeline on (min,max) base damage.
func Resolve(c *Ctx) Result {
	return resolveStages(c, Order)
}

func resolveStages(c *Ctx, order []Stage) Result {
	r := Result{Min: c.Card.BaseMin, Max: c.Card.BaseMax}
	blades, weaknesses, shields, traps := splitEffects(c)
	step := func(st Stage, label string, factor float64) {
		r.Steps = append(r.Steps, Step{Stage: st, Label: label, Factor: factor, Running: r.Max})
	}

	for _, st := range order {
		switch st {
		case StEnchant:
			if c.Enchant != 0 {
				r.Min += c.Enchant
				r.Max += c.Enchant
				step(st, fmt.Sprintf("enchant +%.0f", c.Enchant), 0)
			}
		case StStatPct:
			// stat_damage is the participant's rolled-up total (gear+passive);
			// stat-block fields are the same data decomposed — never sum both.
			pct := c.Caster.Stats.StatDamage
			if pct == 0 {
				pct = c.Caster.Stats.DamagePct
			}
			if pct != 0 {
				f := 1 + pct/100
				r.Min *= f
				r.Max *= f
				step(st, fmt.Sprintf("damage +%.0f%%", pct), f)
			}
		case StBlades:
			for _, e := range blades {
				f := 1 + e.AmountPct/100
				r.Min *= f
				r.Max *= f
				step(st, effectLabel("blade", e), f)
			}
		case StWeakness:
			for _, e := range weaknesses {
				f := 1 + e.AmountPct/100 // AmountPct is negative
				if f < 0 {
					f = 0
				}
				r.Min *= f
				r.Max *= f
				step(st, effectLabel("weakness", e), f)
			}
		case StGlobal:
			if c.Duel != nil && c.Duel.ScalarDamage != 0 && c.Duel.ScalarDamage != 1 {
				f := c.Duel.ScalarDamage
				r.Min *= f
				r.Max *= f
				step(st, fmt.Sprintf("duel scalar x%.2f", f), f)
			}
		case StResist:
			resist := c.Target.Stats.StatResist
			if resist == 0 {
				resist = c.Target.Stats.ResistPct
			}
			pierce := c.Caster.Stats.StatPierce
			if pierce == 0 {
				pierce = c.Caster.Stats.Pierce
			}
			if c.Duel != nil && c.Duel.ScalarPierce != 0 && c.Duel.ScalarPierce != 1 {
				pierce *= c.Duel.ScalarPierce
			}
			eff := resist - pierce
			if eff < 0 {
				eff = 0
			}
			if c.Duel != nil && c.Duel.ResistLimit > 0 && eff > c.Duel.ResistLimit {
				eff = c.Duel.ResistLimit
			}
			if eff != 0 {
				f := 1 - eff/100
				r.Min *= f
				r.Max *= f
				step(st, fmt.Sprintf("resist %.0f%% (raw %.0f - pierce %.0f)", eff, resist, pierce), f)
			}
		case StShields:
			for _, e := range shields {
				f := 1 + e.AmountPct/100 // AmountPct is negative
				if f < 0 {
					f = 0
				}
				r.Min *= f
				r.Max *= f
				step(st, effectLabel("shield", e), f)
			}
		case StTraps:
			for _, e := range traps {
				f := 1 + e.AmountPct/100
				r.Min *= f
				r.Max *= f
				step(st, effectLabel("trap", e), f)
			}
		case StFlat:
			flat := c.Caster.Stats.DamageFlat - c.Target.Stats.ResistFlat
			if flat != 0 {
				r.Min += flat
				r.Max += flat
				step(st, fmt.Sprintf("flat %+.0f", flat), 0)
			}
		case StClamp:
			if c.Duel != nil && c.Duel.DamageLimit > 0 {
				if r.Max > c.Duel.DamageLimit {
					r.Max = c.Duel.DamageLimit
					step(st, "clamped to damage limit", 0)
				}
				if r.Min > c.Duel.DamageLimit {
					r.Min = c.Duel.DamageLimit
				}
			}
			if r.Min < 0 {
				r.Min = 0
			}
			if r.Max < 0 {
				r.Max = 0
			}
		}
	}
	return r
}

func effectLabel(kind string, e duel.Effect) string {
	if e.Name != "" {
		return fmt.Sprintf("%s %s %+0.f%%", kind, e.Name, e.AmountPct)
	}
	return fmt.Sprintf("%s %+0.f%%", kind, e.AmountPct)
}

// Predict builds the full card×target matrix for the duel.
func Predict(d *duel.Duel, casterGID uint64) []duel.Prediction {
	var caster *duel.Participant
	for i := range d.Participants {
		if d.Participants[i].GID == casterGID {
			caster = &d.Participants[i]
			break
		}
	}
	if caster == nil {
		return nil
	}
	var out []duel.Prediction
	for _, card := range caster.Hand {
		pred := duel.Prediction{Card: card}
		for i := range d.Participants {
			t := &d.Participants[i]
			if t.TeamID == caster.TeamID || t.Untargetable || t.HP <= 0 {
				continue
			}
			ctx := &Ctx{
				Caster:   caster,
				Target:   t,
				Duel:     d,
				Card:     &card,
				CritMult: 2.0,
			}
			res := Resolve(ctx)
			crit := Result{Min: res.Min * ctx.CritMult, Max: res.Max * ctx.CritMult}
			pred.Targets = append(pred.Targets, duel.TargetPredict{
				GID:     t.GID,
				Min:     round1(res.Min),
				Max:     round1(res.Max),
				CritMin: round1(crit.Min),
				CritMax: round1(crit.Max),
				Kills:   res.Min >= float64(t.HP),
				Steps:   stepsToStrings(res.Steps),
			})
		}
		out = append(out, pred)
	}
	return out
}

func stepsToStrings(ss []Step) []string {
	out := make([]string, 0, len(ss))
	for _, s := range ss {
		out = append(out, fmt.Sprintf("%s -> %.0f", s.Label, s.Running))
	}
	return out
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
