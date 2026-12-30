package combat

import "math"

// BaseRollCount is the finite number of equally spaced base values used by
// Wizard101 variable-damage spells.
const BaseRollCount = 5

// BaseRolls returns the finite uniform base-damage lattice, not a continuous
// approximation. A variable range always has five equally spaced candidates;
// a fixed spell (min == max) has one unique outcome. Values are deliberately
// not integer-rounded because spell templates define the lattice exactly and
// all canonical published examples use ranges divisible by four.
func BaseRolls(min, max float64) []float64 {
	if max < min {
		min, max = max, min
	}
	if min == max {
		return []float64{min}
	}
	out := make([]float64, BaseRollCount)
	for i := 0; i < BaseRollCount; i++ {
		out[i] = min + (max-min)*float64(i)/float64(BaseRollCount-1)
	}
	return out
}

// RollOutcome is one member of the finite uniform roll distribution.
type RollOutcome struct {
	Value       float64 `json:"value"`
	Probability float64 `json:"probability"`
}

// RollDistribution explicitly exposes the uniform finite distribution used by
// ForecastDirect. Fixed spells are represented as one unique outcome with
// probability one.
func RollDistribution(min, max float64) []RollOutcome {
	rolls := BaseRolls(min, max)
	out := make([]RollOutcome, len(rolls))
	p := 1 / float64(len(rolls))
	for i, v := range rolls {
		out[i] = RollOutcome{Value: v, Probability: p}
	}
	return out
}

// AccuracyChance returns the additive spell+caster accuracy as a probability,
// clamped to [0,1]. KingsIsle documentation states that accuracy bonuses are
// additive rather than multiplicative, and critical/block rolls happen only
// after this roll succeeds.
func AccuracyChance(spellAccuracy, casterAccuracy float64) float64 {
	return clamp01((spellAccuracy + casterAccuracy) / 100)
}

// AccuracyPercent is the percent form of AccuracyChance.
func AccuracyPercent(spellAccuracy, casterAccuracy float64) float64 {
	return AccuracyChance(spellAccuracy, casterAccuracy) * 100
}

func clamp01(x float64) float64 {
	if x < 0 || math.IsNaN(x) {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func nonnegative(x float64) float64 {
	if x < 0 || math.IsNaN(x) {
		return 0
	}
	return x
}

// CriticalDetails decomposes the resolver's critical calculation.
// CriticalRollChance is the first roll. BlockChance is the separate defender
// roll evaluated only when that first roll succeeds. SuccessfulChance is their
// joint probability: critical roll succeeded AND block roll failed. The Base
// fields are the ratio/level/flat values before median clamping and are useful
// for validating dashboard data.
type CriticalDetails struct {
	BaseCriticalChance  float64 `json:"base_critical_chance"`
	BaseBlockChance     float64 `json:"base_block_chance"`
	CriticalLevelFactor float64 `json:"critical_level_factor"`
	BlockLevelFactor    float64 `json:"block_level_factor"`
	CriticalRollChance  float64 `json:"critical_roll_chance"`
	BlockChance         float64 `json:"block_chance"`
	SuccessfulChance    float64 `json:"successful_chance"`
	Multiplier          float64 `json:"multiplier"`
}

func medianClamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func positiveDivisor(x, fallback float64) float64 {
	if x <= 0 || math.IsNaN(x) {
		return fallback
	}
	return x
}

// CriticalProbabilityDetailed implements the formula structure visible in the
// shared client/server resolver. With current PvE dashboard constants it is:
//
//	scaledBlock   = blockRating / 3
//	denominator   = max(1, critRating+scaledBlock)
//	critical roll = clamp(critRating/denominator*min(attackerLevel/100,1)
//	                  + criticalBonus/100, 0, .95)
//	block roll    = clamp(scaledBlock/denominator*min(targetLevel/100,1)
//	                  + blockBonus/100, 0, .95)
//	multiplier    = 2 - blockRating/max(1, critRating/3+blockRating)
//
// The critical and block rolls are independent random rolls. A successful
// critical requires the first to pass and the second to fail. Thus the two
// chances are complementary only when both level factors are one and neither
// median cap or flat bonus applies; they are not complementary in general.
// PvP uses separate dashboard values, which is why the constants are explicit.
func CriticalProbabilityDetailed(attackerLevel, targetLevel int, critRating, blockRating, criticalBonus, blockBonus float64, cfg CriticalConfig) CriticalDetails {
	defaults := DefaultCriticalConfig()
	if cfg == (CriticalConfig{}) {
		cfg = defaults
	}
	cfg.CriticalLevelDivisor = positiveDivisor(cfg.CriticalLevelDivisor, defaults.CriticalLevelDivisor)
	cfg.BlockLevelDivisor = positiveDivisor(cfg.BlockLevelDivisor, defaults.BlockLevelDivisor)
	cfg.CriticalScalarDivisor = positiveDivisor(cfg.CriticalScalarDivisor, defaults.CriticalScalarDivisor)
	cfg.BlockScalarDivisor = positiveDivisor(cfg.BlockScalarDivisor, defaults.BlockScalarDivisor)

	c := nonnegative(critRating)
	b := nonnegative(blockRating)
	critLevel := clamp01(float64(attackerLevel) / cfg.CriticalLevelDivisor)
	blockLevel := clamp01(float64(targetLevel) / cfg.BlockLevelDivisor)
	scaledBlock := b / cfg.BlockScalarDivisor
	shareDen := math.Max(1, c+scaledBlock)
	baseCritRatio := c / shareDen
	baseBlockRatio := scaledBlock / shareDen
	baseCrit := baseCritRatio*critLevel + criticalBonus/100
	baseBlock := baseBlockRatio*blockLevel + blockBonus/100
	critRoll := medianClamp(baseCrit, cfg.CriticalMin, cfg.CriticalMax)
	blockRoll := medianClamp(baseBlock, cfg.BlockMin, cfg.BlockMax)

	multDen := math.Max(1, c/cfg.CriticalScalarDivisor+b)
	mult := 2 - b/multDen
	return CriticalDetails{
		BaseCriticalChance:  baseCrit,
		BaseBlockChance:     baseBlock,
		CriticalLevelFactor: critLevel,
		BlockLevelFactor:    blockLevel,
		CriticalRollChance:  critRoll,
		BlockChance:         blockRoll,
		SuccessfulChance:    critRoll * (1 - blockRoll),
		Multiplier:          mult,
	}
}

// CriticalProbability is the rating-only compatibility helper. Because its
// original signature has only one level, it assumes attacker and defender are
// the same level and have no flat critical/block bonuses. New code should use
// CriticalProbabilityDetailed.
func CriticalProbability(level int, critRating, blockRating float64) CriticalDetails {
	return CriticalProbabilityDetailed(level, level, critRating, blockRating, 0, 0, DefaultCriticalConfig())
}

func criticalProbability(c Caster, t Target, cfg CriticalConfig) CriticalDetails {
	return criticalProbabilityForSchools(c, t, cfg, c.School, c.School)
}

func criticalProbabilityForSchool(c Caster, t Target, cfg CriticalConfig, school School) CriticalDetails {
	return criticalProbabilityForSchools(c, t, cfg, school, school)
}

// criticalProbabilityForSchools looks up caster critical rating in casterSchool
// (the card school) and target block rating in targetSchool (the post-prism
// final damage school).
func criticalProbabilityForSchools(c Caster, t Target, cfg CriticalConfig, casterSchool, targetSchool School) CriticalDetails {
	targetLevel := t.Level
	if targetLevel <= 0 {
		// Level zero is not a real wizard/creature level. Treat it as omitted in
		// this compatibility-oriented input struct rather than silently deleting
		// all rating-based block for callers written before target level mattered.
		targetLevel = c.Level
	}
	critRating := schoolValue(c.CriticalBySchool, casterSchool, c.Critical)
	blockRating := schoolValue(t.BlockBySchool, targetSchool, t.Block)
	return CriticalProbabilityDetailed(c.Level, targetLevel, critRating, blockRating, c.CriticalBonus, t.BlockBonus, cfg)
}

// EffectiveAccuracyChance computes the spell's final accuracy probability after
// gear accuracy (keyed by card school), caster accuracy aura, global accuracy,
// and matching non-duplicate AccuracyCharm effects (such as Smoke Screen, Black
// Mantle, Precision, and Guidance). Caster prism blades encountered oldest-first
// update the charm-matching school just as in the damage pipeline.
func EffectiveAccuracyChance(sp Spell, c Caster, r Rules) float64 {
	return effectiveAccuracyWithBase(sp, c, r, sp.Accuracy)
}

func effectiveAccuracyWithBase(sp Spell, c Caster, r Rules, spellAcc float64) float64 {
	return accuracyWithConsumption(sp, c, r, spellAcc, nil)
}

func accuracyWithConsumption(sp Spell, c Caster, r Rules, spellAcc float64, consumed map[int]bool) float64 {
	r = r.normalized()
	total := spellAcc + schoolValue(c.AccuracyBySchool, sp.School, c.Accuracy) + c.AuraAccuracy + r.GlobalAccuracy
	school := sp.EffectiveDamageSchool()
	used := map[string]bool{}
	for _, e := range orderedEffects(c.Effects, false) {
		key := duplicateKey(e, r)
		if r.DuplicateMode != DuplicateNone && used[key] {
			continue
		}
		switch e.Kind {
		case Prism:
			if e.ConvertTo != "" && e.matches(school) {
				if r.DuplicateMode != DuplicateNone {
					used[key] = true
				}
				school = e.ConvertTo
			}
		case AccuracyCharm:
			if e.matches(school) && e.Amount != 0 {
				if r.DuplicateMode != DuplicateNone {
					used[key] = true
				}
				total += e.Amount
				if consumed != nil {
					consumed[e.Order] = true
				}
			}
		}
	}
	return clamp01(total / 100)
}

// Critical preserves the original two-value helper. The returned chance is the
// first critical roll, not the joint chance after block; new code should use
// CriticalDetails or CriticalProbability so the two-roll semantics stay clear.
func Critical(level int, crit, block float64) (chance, mult float64) {
	d := CriticalProbability(level, crit, block)
	return d.CriticalRollChance, d.Multiplier
}
