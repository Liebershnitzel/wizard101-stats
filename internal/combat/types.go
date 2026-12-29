package combat

import (
	"fmt"
	"strings"
)

// School is a Wizard101 magic school name. The empty school is universal for
// modifier matching. The package intentionally keeps School as a string rather
// than mirroring client numeric IDs: memory decoders can map their IDs onto
// stable names at the boundary.
type School string

const (
	SchoolFire    School = "Fire"
	SchoolIce     School = "Ice"
	SchoolStorm   School = "Storm"
	SchoolMyth    School = "Myth"
	SchoolLife    School = "Life"
	SchoolDeath   School = "Death"
	SchoolBalance School = "Balance"
	SchoolStar    School = "Star"
	SchoolSun     School = "Sun"
	SchoolMoon    School = "Moon"
	SchoolShadow  School = "Shadow"
)

// EvidenceTier classifies the provenance/trustworthiness of a forecast number.
type EvidenceTier string

const (
	TierDecoded     EvidenceTier = "decoded"
	TierTemplate    EvidenceTier = "template"
	TierInferred    EvidenceTier = "inferred"
	TierUnvalidated EvidenceTier = "unvalidated"
	TierUnsupported EvidenceTier = "unsupported"
)

// EffectKind identifies where a hanging effect sits. Charms are on the caster
// (blades, Weakness and other outgoing modifiers); wards are on the target
// (traps, shields and prisms). Aura remains as a kind for callers that model
// auras as effects, although the direct pipeline primarily uses the explicit
// aura fields on Caster and Target. Absorb represents a damage/heal absorb shield.
type EffectKind string

const (
	Charm         EffectKind = "charm"
	Ward          EffectKind = "ward"
	Aura          EffectKind = "aura"
	Prism         EffectKind = "prism"
	Absorb        EffectKind = "absorb"
	PierceCharm   EffectKind = "pierce_charm"
	AccuracyCharm EffectKind = "accuracy_charm"
	HealCharm     EffectKind = "heal_charm"
	HealWard      EffectKind = "heal_ward"
	HealAbsorb    EffectKind = "heal_absorb"
)

// Effect is one hanging combat modifier.
//
// Amount is a signed percent. For a ward, positive values are traps (damage
// amplification) and negative values are shields (damage reduction). School is
// the damage school to which the modifier responds; empty means universal.
//
// For a prism, School is the incoming school it converts from and ConvertTo is
// the resulting school. A prism is checked while walking target effects and
// affects only target-side effects checked after it. It never rewrites the
// spell itself and therefore never changes which caster charms matched.
//
// Order is application order: lower is older. If orders are equal, the slice
// order is treated as application order. Variant is the stacking identity of
// the source spell/card. Two copies with the same non-empty Variant never fire
// twice on the same side of one damage pulse, even if their displayed amounts
// differ (Feint is the well-known motivation for tracking variants). If
// Variant is empty, a compatibility identity is derived from kind, name,
// school, amount, and conversion target.
type Effect struct {
	Name         string     `json:"name,omitempty"`
	Kind         EffectKind `json:"kind"`
	Amount       float64    `json:"amount"`           // signed percent; wards: negative shield, positive trap
	School       School     `json:"school,omitempty"` // empty is universal
	ConvertTo    School     `json:"convert_to,omitempty"`
	Order        int        `json:"order"` // insertion order, larger is newer
	Variant      string     `json:"variant,omitempty"`
	OverTimeOnly bool       `json:"over_time_only,omitempty"` // triggers only on periodic DoT/HoT ticks
}

func sameSchool(a, b School) bool {
	return strings.EqualFold(strings.TrimSpace(string(a)), strings.TrimSpace(string(b)))
}

// Matches reports whether the effect responds to damage of school s. It is
// exported so callers can reproduce trigger decisions without depending on
// private pipeline details.
func (e Effect) Matches(s School) bool { return e.matches(s) }

func (e Effect) matches(s School) bool {
	return strings.TrimSpace(string(e.School)) == "" || sameSchool(e.School, s)
}

// identity is the duplicate-suppression key for one damage pulse. Variant is
// deliberately authoritative when present: distinct percentages produced by
// the same source spell can still be one non-stacking variant. Without a
// variant, the legacy observable identity is used. That legacy rule (same
// name and amount do not stack; different names or amounts may stack) is not a
// complete model of Wizard101 source-card identity, so callers that know the
// card source should always populate Variant.
func (e Effect) identity() string {
	if e.Variant != "" {
		return string(e.Kind) + "|variant|" + e.Variant
	}
	return fmt.Sprintf("%s|%s|%s|%.12g|%s", e.Kind, e.Name, e.School, e.Amount, e.ConvertTo)
}

// legacyKey preserves the key semantics used by the first version of this
// package. It is used only when Rules.DuplicateMode is DuplicateLegacy.
func (e Effect) legacyKey() string {
	return fmt.Sprintf("%s|%s|%.4g|%s", e.Name, e.Kind, e.Amount, e.Variant)
}

// Curve describes the post-2021 piecewise damage/resist stat-limit function.
// X is in stat points. Up to the intersection (K0+N0), one point is one percent;
// beyond that an exponential approaches Limit. Limit is a decimal multiplier
// contribution (2.0 means +200%).
type Curve struct {
	Limit float64 `json:"limit"`
	K0    float64 `json:"k0"`
	N0    float64 `json:"n0"`
}

// Caster carries direct-damage inputs for the attacker. Damage and Pierce are
// stat points/percent points, not decimal multipliers. FlatDamage is added
// immediately after outgoing percent gear and before auras/charms.
type Caster struct {
	AuraBySchool map[School]float64 `json:"aura_by_school,omitempty"`
	Level        int                `json:"level"`
	School       School             `json:"school"`
	Damage       float64            `json:"damage"` // raw damage stat percent points
	FlatDamage   float64            `json:"flat_damage"`
	// FlatDamageBySchool optionally supplies school-specific outgoing flat
	// damage. If non-empty it takes precedence over FlatDamage; lookup uses the
	// original spell school because prisms never rewrite outgoing damage.
	FlatDamageBySchool map[School]float64 `json:"flat_damage_by_school,omitempty"`
	Pierce             float64            `json:"pierce"`
	Accuracy           float64            `json:"accuracy"`
	Critical           float64            `json:"critical"`
	// CriticalBonus is a flat critical chance addition in percent points (for
	// example Vengeance), applied after the rating/level ratio and before the
	// critical median clamp. It is not added to the Critical rating itself.
	CriticalBonus    float64            `json:"critical_bonus,omitempty"`
	HealOut          float64            `json:"heal_out,omitempty"`
	FlatHealOut      float64            `json:"flat_heal_out,omitempty"`
	AuraHealOut      float64            `json:"aura_heal_out,omitempty"`
	AuraPierce       float64            `json:"aura_pierce,omitempty"`
	AuraAccuracy     float64            `json:"aura_accuracy,omitempty"`
	DamageBySchool   map[School]float64 `json:"damage_by_school,omitempty"`
	PierceBySchool   map[School]float64 `json:"pierce_by_school,omitempty"`
	AccuracyBySchool map[School]float64 `json:"accuracy_by_school,omitempty"`
	CriticalBySchool map[School]float64 `json:"critical_by_school,omitempty"`
	Effects          []Effect           `json:"effects,omitempty"`
	Aura             float64            `json:"aura"` // outgoing damage aura percent
}

// Target carries direct-damage inputs for the defender. The scalar Resist and
// FlatResist fields are compatibility inputs for a caller that has already
// selected one school; the BySchool maps are preferred when prisms may change
// school. Negative resist/flat-resist values are meaningful vulnerability or
// incoming boost rather than invalid input.
type Target struct {
	AuraResistBySchool map[School]float64 `json:"aura_resist_by_school,omitempty"`
	HP                 float64            `json:"hp"`
	// Level scales rating-based block. Zero means omitted and ForecastDirect
	// falls back to the attacker's level for compatibility.
	Level  int     `json:"level"`
	Resist float64 `json:"resist"` // legacy scalar school-specific resist; negative is boost
	// ResistBySchool optionally supplies percent resist for every school. If
	// non-empty it takes precedence over Resist and is looked up after prism
	// conversion, as target gear is evaluated in the final damage school.
	ResistBySchool map[School]float64 `json:"resist_by_school,omitempty"`
	FlatResist     float64            `json:"flat_resist"`
	// FlatResistBySchool optionally supplies school-specific flat resist. If
	// non-empty it takes precedence over FlatResist and is looked up after
	// prism conversion. Positive values subtract; negative values add.
	FlatResistBySchool map[School]float64 `json:"flat_resist_by_school,omitempty"`
	Block              float64            `json:"block"`
	BlockBySchool      map[School]float64 `json:"block_by_school,omitempty"`
	// BlockBonus is a flat block chance addition in percent points (for example
	// Conviction), applied after the rating/level ratio and before the block
	// median clamp. It is not added to the Block rating itself.
	BlockBonus float64  `json:"block_bonus,omitempty"`
	HealIn     float64  `json:"heal_in,omitempty"`
	FlatHealIn float64  `json:"flat_heal_in,omitempty"`
	AuraHealIn float64  `json:"aura_heal_in,omitempty"`
	Absorb     float64  `json:"absorb,omitempty"`
	Effects    []Effect `json:"effects,omitempty"`
	AuraResist float64  `json:"aura_resist"` // positive percent reduction; negative is incoming boost
}

// TargetSplitMode controls how multi-target divide / selected-target spells
// scale base damage as target count N increases.
type TargetSplitMode string

const (
	SplitNone         TargetSplitMode = ""
	SplitDivide       TargetSplitMode = "divide"        // base / N
	SplitSelectTarget TargetSplitMode = "select_target" // explicit SelectTargetValues or 0.75^(N-1)
)

// Spell describes one spell or damage pulse. Type is empty for ordinary direct
// damage. Min/Max are the printed finite range before enchant.
type Spell struct {
	Name               string          `json:"name"`
	School             School          `json:"school"`                  // card school (gear damage, flat, pierce, accuracy, crit)
	DamageSchool       School          `json:"damage_school,omitempty"` // effect damage school when distinct from card school (e.g. Hydra/Chimera/Spectral Blast)
	Min                float64         `json:"min"`
	Max                float64         `json:"max"`
	Accuracy           float64         `json:"accuracy"`
	Enchant            float64         `json:"enchant"`
	Type               SpellType       `json:"type,omitempty"`
	NoCrit             bool            `json:"no_crit,omitempty"`
	TargetSplitMode    TargetSplitMode `json:"target_split_mode,omitempty"`
	SelectTargetValues []float64       `json:"select_target_values,omitempty"`
	Healing            *HealingSpec    `json:"healing,omitempty"`
	Drain              *DrainSpec      `json:"drain,omitempty"`
	OverTime           *OverTimeSpec   `json:"over_time,omitempty"`
	PerPip             *PerPipSpec     `json:"per_pip,omitempty"`
	MultiHit           *MultiHitSpec   `json:"multi_hit,omitempty"`
	Gambit             *GambitSpec     `json:"gambit,omitempty"`
	ShadowPact         *ShadowPactSpec `json:"shadow_pact,omitempty"`
}

// EffectiveDamageSchool returns the initial damage school for charm, global,
// ward, prism, resist, and block matching (DamageSchool if distinct, else School).
func (s Spell) EffectiveDamageSchool() School {
	if strings.TrimSpace(string(s.DamageSchool)) != "" {
		return s.DamageSchool
	}
	return s.School
}

// Step is one explanatory ledger entry in the exact order evaluated.
type Step struct {
	Name   string  `json:"name"`
	Factor float64 `json:"factor,omitempty"`
	Add    float64 `json:"add,omitempty"`
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	Note   string  `json:"note,omitempty"`
}

// Branch is one finite roll × critical-outcome branch. Probability is
// conditional on the spell not fizzling. Steps and Pierce allocations belong
// to this branch alone; mutating them does not mutate any other branch.
type Branch struct {
	Roll        float64      `json:"roll"`
	Damage      float64      `json:"damage"`
	Critical    bool         `json:"critical"`
	Probability float64      `json:"probability"` // conditional on successful cast
	KO          bool         `json:"ko"`
	Steps       []Step       `json:"steps,omitempty"`
	Pierce      PierceLedger `json:"pierce"`
	FinalSchool School       `json:"final_school"`
}

// PierceAllocation is a detailed record of pierce consumed by one defensive
// layer. It is informational; the aggregate fields on PierceLedger preserve
// the older compact API.
type PierceAllocation struct {
	Name      string  `json:"name"`
	Layer     string  `json:"layer"` // aura, ward, or resist
	Available float64 `json:"available"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
}

// PierceLedger records how the finite pierce budget was spent. Pierce never
// becomes a damage boost when it exceeds all positive defenses: Unused is
// simply discarded.
type PierceLedger struct {
	Start       float64            `json:"start"`
	Aura        float64            `json:"aura"`
	Wards       float64            `json:"wards"`
	Resist      float64            `json:"resist"`
	Unused      float64            `json:"unused"`
	Allocations []PierceAllocation `json:"allocations,omitempty"`
}

// Forecast is a probabilistic combat forecast. Unless noted, probabilities
// on branches are conditional on a successful (non-fizzle) cast; aggregate
// expected and kill probabilities are unconditional and include accuracy.
type Forecast struct {
	Rolls                []float64         `json:"rolls"`
	Branches             []Branch          `json:"branches"`
	NormalMin            float64           `json:"normal_min"`
	NormalMax            float64           `json:"normal_max"`
	CritMin              float64           `json:"crit_min"`
	CritMax              float64           `json:"crit_max"`
	Accuracy             float64           `json:"accuracy"` // percent form, retained for API compatibility
	AccuracyChance       float64           `json:"accuracy_chance"`
	CriticalChance       float64           `json:"critical_chance"` // final chance after both critical and block rolls
	CriticalRollChance   float64           `json:"critical_roll_chance"`
	BlockChance          float64           `json:"block_chance"`
	CriticalMultiplier   float64           `json:"critical_multiplier"`
	ExpectedDamage       float64           `json:"expected_damage"`  // unconditional, including fizzle
	KillProbability      float64           `json:"kill_probability"` // unconditional, including fizzle/crit
	KillOnHitProbability float64           `json:"kill_on_hit_probability"`
	EffectiveDamage      float64           `json:"effective_damage"` // transformed outgoing percent
	EffectiveResist      float64           `json:"effective_resist"`
	FinalSchool          School            `json:"final_school"` // school used for target gear after prisms
	Pierce               PierceLedger      `json:"pierce"`
	Confidence           string            `json:"confidence"`
	Notes                []string          `json:"notes,omitempty"`
	SpellType            SpellType         `json:"spell_type,omitempty"`
	EvidenceTier         EvidenceTier      `json:"evidence_tier,omitempty"`
	Heal                 *HealForecast     `json:"heal,omitempty"`
	Drain                *DrainForecast    `json:"drain,omitempty"`
	OverTime             *OverTimeForecast `json:"over_time,omitempty"`
	MultiHit             *MultiHitForecast `json:"multi_hit,omitempty"`
}
