package spelldb

import (
	"fmt"
	"sort"
	"strings"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
)

// Forecast input classification.  These values are part of the wire contract
// of the spell detail and lookup endpoints.
const (
	// InputDirectDamage means the mapped spell is safe to evaluate with
	// combat.ForecastDirect as ordinary direct damage.
	InputDirectDamage = "direct_damage"
	// InputHealing means the spell maps to a direct heal forecast.
	InputHealing = "healing"
	// InputHealOverTime means the spell maps to a heal-over-time forecast.
	InputHealOverTime = "heal_over_time"
	// InputMultiHit means the spell maps to a sequential multi-hit forecast.
	InputMultiHit = "multi_hit"
	// InputDrain means the spell maps to a steal-health / drain forecast.
	InputDrain = "drain"
	// InputOverTime means the spell maps to a DoT (with optional initial hit).
	InputOverTime = "damage_over_time"
	// InputPerPip means damage scales with the caster's pip investment
	// (X-pip spells and VariableSpellEffect per-pip pools).  Use
	// MapPerPipInput once cast-time pips are known.
	InputPerPip = "per_pip_scaling"
	// InputComplex means damage exists but its container semantics do not
	// reduce to one honest aggregate (conditional, count-based, nested or
	// multi-branch containers).
	InputComplex = "complex"
	// InputNonDamage means no damage or healing delivery effects were decoded
	// (charms, wards, manipulation, utility).
	InputNonDamage = "non_damage"
)

// ForecastInput is the conservative mapping of one combatdb spell row onto
// internal/combat's input type.  Supported is true only when Spell may be
// handed to combat.ForecastSpell as-is and mean what it says.
type ForecastInput struct {
	Spell      combat.Spell `json:"spell"`
	Supported  bool         `json:"supported"`
	Type       string       `json:"type"`
	Confidence string       `json:"confidence,omitempty"`
	Method     string       `json:"method,omitempty"`
	Notes      []string     `json:"notes,omitempty"`
}

func addNote(notes *[]string, seen map[string]bool, note string) {
	if note == "" || seen[note] {
		return
	}
	seen[note] = true
	*notes = append(*notes, note)
}

func effectTypeIn(components []combatdb.DamageComponent, want string) bool {
	for _, c := range components {
		if c.EffectType == want {
			return true
		}
	}
	return false
}

func allComponentsType(components []combatdb.DamageComponent, want string) bool {
	if len(components) == 0 {
		return false
	}
	for _, c := range components {
		if c.EffectType != want {
			return false
		}
	}
	return true
}

// isAOETarget classifies target specifiers that hit more than one enemy at
// once.  It is metadata for callers; the direct pipeline evaluates a single
// target either way.
func isAOETarget(target string) bool {
	switch target {
	case "kEnemyTeamAllAtOnce", "kEnemyTeam", "kMultiTargetEnemy":
		return true
	}
	return false
}

func extractDrainHealFraction(effects []*combatdb.Effect) float64 {
	var walk func(list []*combatdb.Effect) (float64, bool)
	walk = func(list []*combatdb.Effect) (float64, bool) {
		for _, e := range list {
			if e == nil {
				continue
			}
			if e.Type == "kStealHealth" && e.HealModifier > 0 {
				return float64(e.HealModifier), true
			}
			if v, ok := walk(e.Effects); ok {
				return v, true
			}
		}
		return 0, false
	}
	if v, ok := walk(effects); ok {
		return v
	}
	return 0.5
}

func extractHealSpec(sp *combatdb.Spell) (typ string, initMin, initMax, hotTotal float64, rounds int, hasInitial, isHoT, ok bool) {
	if sp == nil || len(sp.Effects) == 0 {
		return "", 0, 0, 0, 0, false, false, false
	}
	var healVals []int32
	var hotVals []int32
	maxRounds := 0
	unsafe := false
	var walk func(list []*combatdb.Effect, inUnsafe bool)
	walk = func(list []*combatdb.Effect, inUnsafe bool) {
		for _, e := range list {
			if e == nil {
				continue
			}
			nextUnsafe := inUnsafe
			switch e.Class {
			case "ConditionalSpellEffect", "CountBasedSpellEffect", "ShadowPactSpellEffect", "DelaySpellEffect":
				nextUnsafe = true
			}
			switch e.Type {
			case "kHealPercent":
				unsafe = true
			case "kHeal":
				if nextUnsafe {
					unsafe = true
				} else if e.Param > 0 {
					if e.NumRounds > 0 {
						hotVals = append(hotVals, e.Param)
						if int(e.NumRounds) > maxRounds {
							maxRounds = int(e.NumRounds)
						}
					} else {
						healVals = append(healVals, e.Param)
					}
				}
			case "kHealOverTime":
				if nextUnsafe {
					unsafe = true
				} else if e.Param > 0 && e.NumRounds > 0 {
					hotVals = append(hotVals, e.Param)
					if int(e.NumRounds) > maxRounds {
						maxRounds = int(e.NumRounds)
					}
				}
			}
			if len(e.Effects) > 0 {
				walk(e.Effects, nextUnsafe)
			}
		}
	}
	walk(sp.Effects, false)
	if unsafe {
		return "", 0, 0, 0, 0, false, false, false
	}
	if len(hotVals) > 0 && maxRounds > 0 {
		var total int32
		for _, v := range hotVals {
			total += v
		}
		if len(healVals) > 0 {
			minv, maxv := healVals[0], healVals[0]
			for _, v := range healVals[1:] {
				if v < minv {
					minv = v
				}
				if v > maxv {
					maxv = v
				}
			}
			return InputHealOverTime, float64(minv), float64(maxv), float64(total), maxRounds, true, true, true
		}
		return InputHealOverTime, 0, 0, float64(total), maxRounds, false, true, true
	}
	if len(healVals) > 0 {
		minv, maxv := healVals[0], healVals[0]
		for _, v := range healVals[1:] {
			if v < minv {
				minv = v
			}
			if v > maxv {
				maxv = v
			}
		}
		return InputHealing, float64(minv), float64(maxv), 0, 0, false, false, true
	}
	return "", 0, 0, 0, 0, false, false, false
}

func dotAggregate(components []combatdb.DamageComponent) (total int32, rounds int, ok bool) {
	if len(components) == 0 {
		return 0, 0, false
	}
	for _, c := range components {
		total += c.Amount
		if int(c.NumRounds) > rounds {
			rounds = int(c.NumRounds)
		}
	}
	return total, rounds, total > 0 && rounds > 0
}

// MapForecastInput converts one extracted spell into combat's input model.
// Non-damage utility spells, unresolved complex containers, and X-pip spells
// without cast-time pips stay Supported=false rather than fabricating numbers.
func MapForecastInput(sp *combatdb.Spell) ForecastInput {
	out := ForecastInput{Type: InputNonDamage}
	notes := []string{}
	seen := map[string]bool{}
	if sp == nil {
		out.Notes = []string{"no spell row"}
		return out
	}

	out.Spell = combat.Spell{
		Name:     sp.Name,
		School:   combat.School(sp.School),
		Accuracy: float64(sp.Accuracy),
	}

	dmg := sp.Damage
	if dmg == nil || (len(dmg.Components) == 0 && len(dmg.OverTime) == 0 && dmg.Direct == nil && len(dmg.PerPip) == 0) {
		if healType, initMin, initMax, hotTotal, rounds, hasInitial, isHoT, ok := extractHealSpec(sp); ok {
			out.Type = healType
			out.Supported = true
			out.Confidence = "medium"
			if isHoT {
				out.Spell.Type = combat.SpellHealOverTime
				out.Method = "decoded_heal_over_time"
				out.Spell.OverTime = &combat.OverTimeSpec{
					HasInitial: hasInitial,
					InitialMin: initMin,
					InitialMax: initMax,
					TotalMin:   hotTotal,
					TotalMax:   hotTotal,
					NumRounds:  rounds,
					IsHeal:     true,
				}
				if hasInitial {
					out.Method = "hybrid_direct_plus_heal_over_time"
					out.Spell.Min = initMin
					out.Spell.Max = initMax
					addNote(&notes, seen, fmt.Sprintf("hybrid heal-over-time: initial %.0f-%.0f plus %.0f over %d rounds", initMin, initMax, hotTotal, rounds))
				}
				addNote(&notes, seen, "heal-over-time mapped from combatdb effects; pending binary verification of ProcessHeal @ 0x142129380")
			} else {
				out.Spell.Type = combat.SpellHealing
				out.Spell.Min = initMin
				out.Spell.Max = initMax
				out.Spell.Healing = &combat.HealingSpec{
					Name:     sp.Name,
					Min:      initMin,
					Max:      initMax,
					Accuracy: float64(sp.Accuracy),
				}
				out.Method = "decoded_direct_heal"
				addNote(&notes, seen, "direct heal mapped from combatdb effects; pending binary verification of ProcessHeal @ 0x142129380")
			}
			out.Notes = notes
			return out
		}
		typeName := sp.TypeName
		switch strings.ToLower(typeName) {
		case "damage", "aoe", "drain", "dot":
			out.Type = InputComplex
			out.Notes = []string{"Attack confirmed by spell type. Damage formula unavailable."}
			return out
		}
		if typeName == "" {
			typeName = "unknown"
		}
		addNote(&notes, seen, fmt.Sprintf("no damage or healing delivery effects decoded (spell type %q); non-damage or unsupported semantics", typeName))
		out.Notes = notes
		return out
	}
	for _, n := range dmg.Notes {
		addNote(&notes, seen, "combatdb: "+n)
	}

	xpip := sp.Cost != nil && sp.Cost.XPip
	perPip := len(dmg.PerPip) != 0 || (dmg.Direct != nil && dmg.Direct.Method == "variable_per_pip_minmax")
	hasSteal := effectTypeIn(dmg.Components, "kStealHealth")
	hasDOT := len(dmg.OverTime) != 0
	direct := dmg.Direct

	if direct != nil && direct.School != "" && !strings.EqualFold(direct.School, sp.School) {
		out.Spell.DamageSchool = combat.School(direct.School)
	}
	if effectTypeIn(dmg.Components, "kDivideDamage") {
		out.Spell.TargetSplitMode = combat.SplitDivide
	}

	switch {
	case xpip || perPip:
		out.Type = InputPerPip
		// Spell.Type stays empty deliberately until cast-time pips are supplied
		// via MapPerPipInput.
		addNote(&notes, seen, "damage scales with pip investment; supply cast-time pips to evaluate via MapPerPipInput")
		if xpip {
			addNote(&notes, seen, "spell is X-pip: pip count is chosen at cast time")
		}
		if len(dmg.PerPip) != 0 {
			lo, hi := perPipBounds(dmg.PerPip)
			addNote(&notes, seen, fmt.Sprintf("decoded per-pip damage spans %d-%d across %d pip rows", lo, hi, len(dmg.PerPip)))
		}
		if hasDOT {
			addNote(&notes, seen, "per-pip damage is delivered over time")
		}
	case hasSteal:
		out.Type = InputDrain
		out.Spell.Type = combat.SpellDrain
		if direct != nil {
			frac := extractDrainHealFraction(sp.Effects)
			out.Supported = true
			out.Spell.Min = float64(direct.Min)
			out.Spell.Max = float64(direct.Max)
			out.Spell.NoCrit = allComponentsType(dmg.Components, "kDamageNoCrit")
			out.Spell.Drain = &combat.DrainSpec{HealFraction: frac}
			out.Confidence = direct.Confidence
			out.Method = direct.Method
			addNote(&notes, seen, fmt.Sprintf("drain maps as %d-%d %s damage converting %.0f%% to heal; Rules.DrainApplyHealStats defaults false (pending binary verification of ProcessStealHealth @ 0x142129d70)", direct.Min, direct.Max, direct.School, frac*100))
		} else {
			addNote(&notes, seen, "drain components exist without a single aggregate damage estimate")
		}
	case direct == nil:
		if hasDOT {
			if dmg.OverTime[0].School != "" && !strings.EqualFold(dmg.OverTime[0].School, sp.School) {
				out.Spell.DamageSchool = combat.School(dmg.OverTime[0].School)
			}
			out.Type = InputOverTime
			out.Spell.Type = combat.SpellDamageOverTime
			addNote(&notes, seen, overTimeNote(dmg.OverTime))
			if total, rounds, ok := dotAggregate(dmg.OverTime); ok {
				out.Supported = true
				out.Confidence = "medium"
				out.Method = "decoded_over_time"
				out.Spell.OverTime = &combat.OverTimeSpec{
					TotalMin:  float64(total),
					TotalMax:  float64(total),
					NumRounds: rounds,
				}
				addNote(&notes, seen, "over-time mapped with even tick split; pending binary verification of ProcessDamage @ 0x142128b80")
			} else {
				addNote(&notes, seen, "over-time component lacks valid round count or positive total")
			}
		} else {
			out.Type = InputComplex
			addNote(&notes, seen, "damage components exist but container semantics do not reduce to one honest aggregate; components remain in the damage summary")
		}
	case hasDOT:
		out.Type = InputOverTime
		out.Spell.Type = combat.SpellDamageOverTime
		out.Spell.Min = float64(direct.Min)
		out.Spell.Max = float64(direct.Max)
		out.Confidence = direct.Confidence
		out.Method = "hybrid_direct_plus_over_time"
		if total, rounds, ok := dotAggregate(dmg.OverTime); ok {
			out.Supported = true
			out.Spell.OverTime = &combat.OverTimeSpec{
				HasInitial: true,
				InitialMin: float64(direct.Min),
				InitialMax: float64(direct.Max),
				TotalMin:   float64(total),
				TotalMax:   float64(total),
				NumRounds:  rounds,
			}
			addNote(&notes, seen, fmt.Sprintf("hybrid initial hit (%d-%d) plus %d over %d rounds; pending binary verification of ProcessDamage @ 0x142128b80", direct.Min, direct.Max, total, rounds))
		} else {
			// Fall back to supported direct portion loudly noting excluded DoT.
			out.Type = InputDirectDamage
			out.Spell.Type = ""
			out.Supported = true
			addNote(&notes, seen, "direct portion only: "+overTimeNote(dmg.OverTime))
		}
		if isAOETarget(direct.Target) {
			addNote(&notes, seen, "targets multiple enemies at once; the forecast evaluates one target")
		}
	case direct.Method == "fixed_multi_component_sum" && len(dmg.Components) > 1:
		out.Type = InputMultiHit
		out.Spell.Type = combat.SpellMultiHit
		out.Supported = true
		out.Confidence = direct.Confidence
		out.Method = direct.Method
		out.Spell.Min = float64(direct.Min)
		out.Spell.Max = float64(direct.Max)
		hits := make([]combat.SubHitSpec, 0, len(dmg.Components))
		for i, c := range dmg.Components {
			school := combat.School(c.School)
			if school == "" {
				school = combat.School(sp.School)
			}
			hits = append(hits, combat.SubHitSpec{
				Name:   fmt.Sprintf("%s hit %d", sp.Name, i+1),
				School: school,
				Min:    float64(c.Amount),
				Max:    float64(c.Amount),
				NoCrit: c.EffectType == "kDamageNoCrit",
			})
		}
		out.Spell.MultiHit = &combat.MultiHitSpec{Hits: hits}
		addNote(&notes, seen, fmt.Sprintf("mapped %d sequential sub-hits from fixed multi-component spell", len(hits)))
	default:
		out.Type = InputDirectDamage
		out.Supported = true
		out.Spell.Min = float64(direct.Min)
		out.Spell.Max = float64(direct.Max)
		out.Spell.NoCrit = allComponentsType(dmg.Components, "kDamageNoCrit")
		out.Confidence = direct.Confidence
		out.Method = direct.Method
		if isAOETarget(direct.Target) {
			addNote(&notes, seen, "targets multiple enemies at once; the forecast evaluates one target")
		}
		if direct.Confidence == "low" {
			addNote(&notes, seen, "combatdb marks this estimate low confidence")
		}
	}
	out.Notes = notes
	return out
}

// MapPerPipInput resolves an X-pip or per-pip spell for a concrete cast-time
// pip count. If pips <= 0 or no matching band exists, Supported stays false.
func MapPerPipInput(sp *combatdb.Spell, pips int) ForecastInput {
	base := MapForecastInput(sp)
	if sp == nil || sp.Damage == nil || pips <= 0 {
		return base
	}
	if base.Type != InputPerPip {
		return base
	}
	spec := &combat.PerPipSpec{PipsSpent: pips}
	if len(sp.Damage.PerPip) > 0 {
		spec.Bands = make([]combat.PipBand, 0, len(sp.Damage.PerPip))
		for _, row := range sp.Damage.PerPip {
			spec.Bands = append(spec.Bands, combat.PipBand{
				Pips: int(row.Pips),
				Min:  float64(row.Min),
				Max:  float64(row.Max),
			})
		}
	} else {
		return base
	}
	if len(sp.Damage.OverTime) > 0 {
		if _, rounds, ok := dotAggregate(sp.Damage.OverTime); ok {
			spec.OverTimeRounds = rounds
		}
	}
	base.Supported = true
	base.Spell.Type = combat.SpellPerPip
	base.Spell.PerPip = spec
	base.Notes = append(base.Notes, fmt.Sprintf("resolved X-pip spell for %d pips; pending binary verification of ProcessDamagePerPipPower @ 0x142128e00", pips))
	return base
}

func perPipBounds(rows []combatdb.PipDamage) (lo, hi int32) {
	if len(rows) == 0 {
		return 0, 0
	}
	lo, hi = rows[0].Min, rows[0].Max
	for _, r := range rows[1:] {
		if r.Min < lo {
			lo = r.Min
		}
		if r.Max > hi {
			hi = r.Max
		}
	}
	return lo, hi
}

// overTimeNote summarizes decoded over-time components without flattening
// them into a schedule.  Amounts are the decoded per-effect totals; tick
// distribution stays in the damage summary.
func overTimeNote(components []combatdb.DamageComponent) string {
	if len(components) == 0 {
		return ""
	}
	var total int32
	rounds := map[int32]bool{}
	for _, c := range components {
		total += c.Amount
		if c.NumRounds > 0 {
			rounds[c.NumRounds] = true
		}
	}
	ordered := make([]int, 0, len(rounds))
	for r := range rounds {
		ordered = append(ordered, int(r))
	}
	sort.Ints(ordered)
	parts := make([]string, 0, len(ordered))
	for _, r := range ordered {
		parts = append(parts, fmt.Sprintf("%d", r))
	}
	roundText := "unknown"
	if len(parts) != 0 {
		roundText = strings.Join(parts, "/")
	}
	return fmt.Sprintf("over-time component excluded from direct input: decoded total %d damage over %s rounds across %d component(s)", total, roundText, len(components))
}
