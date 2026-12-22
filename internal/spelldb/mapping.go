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
	// InputDrain means the spell damages through the standard pipeline but
	// converts damage to healing afterwards; combat refuses drain evaluation
	// because conversion ordering and death backfire are unvalidated.
	InputDrain = "drain"
	// InputOverTime means the spell's damage is solely or dominantly an
	// over-time schedule, which combat does not evaluate yet.
	InputOverTime = "damage_over_time"
	// InputPerPip means damage scales with the caster's pip investment
	// (X-pip spells and VariableSpellEffect per-pip pools).  A single
	// printed min/max would fabricate precision the data does not have.
	InputPerPip = "per_pip_scaling"
	// InputComplex means damage exists but its container semantics do not
	// reduce to one honest aggregate (conditional, count-based, nested or
	// multi-branch containers).
	InputComplex = "complex"
	// InputNonDamage means no damage delivery effects were decoded at all
	// (charms, wards, manipulation, heals, utility).
	InputNonDamage = "non_damage"
)

// ForecastInput is the conservative mapping of one combatdb spell row onto
// internal/combat's input type.  Supported is true only when Spell may be
// handed to combat.ForecastDirect as-is and mean what it says.  When
// Supported is false, Spell still carries honest descriptive fields (name,
// school, accuracy) and any decoded estimate is exposed for reference inside
// Notes-adjacent fields — never silently as a fake exact range.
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

// MapForecastInput converts one extracted spell into combat's input model.
//
// Conservative rules, in order:
//
//  1. X-pip spells and per-pip variable damage never become one exact range.
//     Pip scaling is exposed through the damage summary instead.
//  2. Drain effects keep combat's drain type and stay unsupported because
//     conversion ordering and backfire are unvalidated upstream.
//  3. Over-time-only spells keep combat's damage_over_time type and stay
//     unsupported because pulse scheduling is not validated upstream.
//  4. Damage that only exists inside unsupported containers stays
//     unsupported; the components remain visible in the damage summary.
//  5. A clean direct aggregate maps to direct damage.  A hybrid direct +
//     over-time spell maps its direct portion honestly and loudly notes the
//     excluded over-time component.
//
// Non-damage spells never receive fabricated damage numbers.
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
	if dmg == nil || (len(dmg.Components) == 0 && len(dmg.OverTime) == 0 && dmg.Direct == nil) {
		typeName := sp.TypeName
		if typeName == "" {
			typeName = "unknown"
		}
		addNote(&notes, seen, fmt.Sprintf("no damage delivery effects decoded (spell type %q); not a damage spell or damage semantics unsupported", typeName))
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

	switch {
	case xpip || perPip:
		out.Type = InputPerPip
		// Spell.Type stays empty deliberately: there is no honest direct
		// hit input for pip-scaled damage, so nothing is fabricated.
		addNote(&notes, seen, "damage scales with pip investment; a single min/max would fabricate precision, use the per-pip table in the damage summary")
		if xpip {
			addNote(&notes, seen, "spell is X-pip: pip count is chosen at cast time")
		}
		if len(dmg.PerPip) != 0 {
			lo, hi := perPipBounds(dmg.PerPip)
			addNote(&notes, seen, fmt.Sprintf("decoded per-pip damage spans %d-%d across %d pip rows; combat.Spell cannot express pip-scaled input", lo, hi, len(dmg.PerPip)))
		}
		if hasDOT {
			addNote(&notes, seen, "per-pip damage is delivered over time; pulse scheduling is unvalidated")
		}
	case hasSteal:
		out.Type = InputDrain
		out.Spell.Type = combat.SpellDrain
		if direct != nil {
			out.Spell.Min = float64(direct.Min)
			out.Spell.Max = float64(direct.Max)
			out.Confidence = direct.Confidence
			out.Method = direct.Method
			addNote(&notes, seen, fmt.Sprintf("drain hit decodes as %d-%d %s damage, but damage-to-heal conversion ordering and death backfire are unvalidated upstream; min/max retained for reference only", direct.Min, direct.Max, direct.School))
		}
		addNote(&notes, seen, "combat refuses drain evaluation; not safe as a direct-damage input")
	case direct == nil:
		if hasDOT {
			out.Type = InputOverTime
			out.Spell.Type = combat.SpellDamageOverTime
			addNote(&notes, seen, overTimeNote(dmg.OverTime))
			addNote(&notes, seen, "per-pulse effect consumption, initialization, and tick timing are not validated upstream")
		} else {
			out.Type = InputComplex
			addNote(&notes, seen, "damage components exist but container semantics do not reduce to one honest aggregate; components remain in the damage summary")
		}
	default:
		out.Type = InputDirectDamage
		out.Supported = true
		out.Spell.Min = float64(direct.Min)
		out.Spell.Max = float64(direct.Max)
		out.Confidence = direct.Confidence
		out.Method = direct.Method
		if isAOETarget(direct.Target) {
			addNote(&notes, seen, "targets multiple enemies at once; the forecast evaluates one target")
		}
		if direct.Confidence == "low" {
			addNote(&notes, seen, "combatdb marks this estimate low confidence")
		}
		if hasDOT {
			addNote(&notes, seen, "direct portion only: "+overTimeNote(dmg.OverTime))
		}
	}
	out.Notes = notes
	return out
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
