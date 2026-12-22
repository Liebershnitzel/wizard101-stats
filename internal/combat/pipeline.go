package combat

import (
	"fmt"
	"math"
	"sort"
)

// Canonical direct-damage pipeline.
//
// The ordering implemented here is the ordering publicly described by a
// KingsIsle developer and corroborated by community testing and resolver debug
// data:
//
//   1. choose one finite base roll, then add enchant flat damage
//   2. caster gear/stat percent, transformed by the damage stat curve
//   3. caster flat damage
//   4. caster outgoing aura
//   5. applicable caster charms, oldest to newest
//   6. global/battlefield scalar
//   7. target incoming aura (positive protection consumes pierce first)
//   8. target wards/prisms, newest to oldest; prisms change the school only for
//      subsequently checked target-side effects
//   9. target flat resist (unpierceable)
//  10. target percent resist, after positive raw resist consumes remaining pierce
//  11. non-negative/damage-limit clamps
//  12. critical multiplier (applied by ForecastDirect, after all of the above)
//
// Percent modifiers are multiplicative and each unique variant is triggered at
// most once per damage pulse. Pierce can reduce positive auras, negative wards
// (shields), and positive percent resist in that order. It cannot pierce flat
// resist and excess pierce never becomes a damage boost.

type calcState struct {
	x        float64
	steps    []Step
	rounding RoundingPolicy
}

func cloneSteps(in []Step) []Step {
	if in == nil {
		return nil
	}
	out := make([]Step, len(in))
	copy(out, in)
	return out
}

func (s *calcState) roundStep() {
	if s.rounding.enabledForStep() {
		s.x = s.rounding.quantize(s.x)
	} else {
		s.x = s.rounding.f32(s.x)
	}
}

const effectParamLimit = 1000000

func clampEffectParamInt(x int32) int32 {
	if x > effectParamLimit {
		return effectParamLimit
	}
	if x < -effectParamLimit {
		return -effectParamLimit
	}
	return x
}

// binaryPercentStep reproduces the scalar helper at client VA 0x1420f7d70.
// The helper clamps the integer effect parameter to +/-1,000,000, computes
// float32(x*percent + x), converts with cvttss2si (truncation toward zero),
// applies the same signed result comparison as the binary, and clamps again.
// percent is the signed fractional modifier, not 1+percent.
func binaryPercentStep(x, percent float64, single bool) float64 {
	orig := clampEffectParamInt(int32(math.Trunc(x)))
	var result int32
	if single {
		xf := float32(orig)
		pf := float32(percent)
		result = int32(xf*pf + xf) // Go float32 arithmetic models mulss/addss; conversion truncates.
	} else {
		xf := float64(orig)
		result = int32(xf*percent + xf)
	}
	// The binary compares signed integers, not magnitudes. This comparison is
	// normally irrelevant for positive damage, but preserving it costs nothing
	// and matters for negative effect parameters.
	if percent > 0 {
		if orig > result {
			result = orig
		}
	} else if percent < 0 {
		if orig < result {
			result = orig
		}
	}
	return float64(clampEffectParamInt(result))
}

// binaryFactorStep is the direct multiplication form used by equipment stat
// multipliers (VA 0x1421112df) and critical hits (VA 0x142107d42): no extra
// x+ increment because the supplied multiplier already includes one.
func binaryFactorStep(x, factor float64, single bool) float64 {
	orig := clampEffectParamInt(int32(math.Trunc(x)))
	var result int32
	if single {
		result = int32(float32(orig) * float32(factor))
	} else {
		result = int32(float64(orig) * factor)
	}
	return float64(clampEffectParamInt(result))
}

// apply is used for signed hanging-effect percentages. It deliberately uses
// the client helper's x*delta+x operation order rather than x*(1+delta); the
// two are observably different after float32 rounding (100 at +15% is 115).
func binaryIntegerPipeline(policy RoundingPolicy) bool {
	return policy.Mode == RoundTruncate && policy.EachStep && policy.Quantum == 1
}

func (s *calcState) apply(name string, factor float64, note string) {
	before := s.x
	factor = s.rounding.f32(factor)
	if binaryIntegerPipeline(s.rounding) {
		s.x = binaryPercentStep(s.x, factor-1, s.rounding.UseSinglePrecision)
	} else {
		// Preserve the configurable non-canonical rounding modes exactly as
		// continuous arithmetic experiments; the integer helper is binary
		// behavior, not a mandatory semantic of nearest/final-only modes.
		s.x = s.rounding.f32(s.x) * factor
		s.roundStep()
	}
	s.steps = append(s.steps, Step{Name: name, Factor: factor, Before: before, After: s.x, Note: note})
}

// applyFactor is used where the resolver already has a total multiplier
// (equipment stat curves, globals if supplied as total scalars).
func (s *calcState) applyFactor(name string, factor float64, note string) {
	before := s.x
	factor = s.rounding.f32(factor)
	if binaryIntegerPipeline(s.rounding) {
		s.x = binaryFactorStep(s.x, factor, s.rounding.UseSinglePrecision)
	} else {
		s.x = s.rounding.f32(s.x) * factor
		s.roundStep()
	}
	s.steps = append(s.steps, Step{Name: name, Factor: factor, Before: before, After: s.x, Note: note})
}

func (s *calcState) add(name string, amount float64, note string) {
	before := s.x
	amount = s.rounding.f32(amount)
	s.x = s.rounding.f32(s.x) + amount
	s.roundStep()
	s.steps = append(s.steps, Step{Name: name, Add: amount, Before: before, After: s.x, Note: note})
}

func (s *calcState) clampMinZero() {
	if s.x < 0 {
		before := s.x
		s.x = 0
		s.steps = append(s.steps, Step{Name: "non-negative damage clamp", Before: before, After: s.x})
	}
}

type indexedEffect struct {
	e Effect
	i int
}

// orderedEffects sorts by explicit application Order. Slice position is the
// tie-breaker so all-zero legacy inputs still mean "the order in which effects
// were supplied". reverse=true produces newest-first execution; crucially,
// equal-order ties also reverse slice order for target wards.
func orderedEffects(effects []Effect, reverse bool) []Effect {
	indexed := make([]indexedEffect, len(effects))
	for i, e := range effects {
		indexed[i] = indexedEffect{e: e, i: i}
	}
	sort.SliceStable(indexed, func(a, b int) bool {
		x, y := indexed[a], indexed[b]
		if x.e.Order != y.e.Order {
			if reverse {
				return x.e.Order > y.e.Order
			}
			return x.e.Order < y.e.Order
		}
		if reverse {
			return x.i > y.i
		}
		return x.i < y.i
	})
	out := make([]Effect, len(indexed))
	for i := range indexed {
		out[i] = indexed[i].e
	}
	return out
}

func duplicateKey(e Effect, r Rules) string {
	switch r.DuplicateMode {
	case DuplicateLegacy:
		return e.legacyKey()
	default:
		return e.identity()
	}
}

func effectName(e Effect, fallback string) string {
	if e.Name != "" {
		return e.Name
	}
	if e.Kind == Prism && e.ConvertTo != "" {
		return fmt.Sprintf("%s %s->%s", fallback, e.School, e.ConvertTo)
	}
	return fmt.Sprintf("%s %+.4g%%", fallback, e.Amount)
}

func spendPierce(ledger *PierceLedger, pierce *float64, layer, name string, available float64) float64 {
	if available <= 0 {
		return 0
	}
	if *pierce <= 0 {
		ledger.Allocations = append(ledger.Allocations, PierceAllocation{
			Name: name, Layer: layer, Available: available, Used: 0, Remaining: available,
		})
		return 0
	}
	used := math.Min(*pierce, available)
	*pierce -= used
	remaining := available - used
	ledger.Allocations = append(ledger.Allocations, PierceAllocation{
		Name: name, Layer: layer, Available: available, Used: used, Remaining: remaining,
	})
	return used
}

func copyLedger(in PierceLedger) PierceLedger {
	out := in
	out.Allocations = append([]PierceAllocation(nil), in.Allocations...)
	return out
}

// schoolValue resolves a final aggregate school-keyed stat. Empty maps use the
// legacy scalar fallback. Non-empty maps are authoritative: an absent school is
// zero rather than accidentally falling back to another school's stat. Key
// comparison follows the same normalization as effect matching for decoder
// ergonomics.
func schoolValue(values map[School]float64, school School, fallback float64) float64 {
	if len(values) == 0 {
		return fallback
	}
	if v, ok := values[school]; ok {
		return v
	}
	for k, v := range values {
		if sameSchool(k, school) {
			return v
		}
	}
	return 0
}

// directDamage evaluates one pre-critical base roll. It returns the final
// non-critical hit, its ledger, its pierce ledger, and the final school after
// any prisms. The final school is informational only; caster charm matching is
// deliberately performed against sp.School before conversion.
func directDamage(roll float64, sp Spell, c Caster, t Target, r Rules) (float64, []Step, PierceLedger, School) {
	dmg, steps, ledger, school, _, _ := directDamageWithConsumption(roll, sp, c, t, r)
	return dmg, steps, ledger, school
}

// directDamageWithConsumption evaluates one pre-critical base roll and also
// returns unconsumed target effects (in original slice order) plus remaining
// scalar target absorb so DoT ticks and multi-hit sub-hits consume target
// defenses per pulse while caster charms persist.
func directDamageWithConsumption(roll float64, sp Spell, c Caster, t Target, r Rules) (float64, []Step, PierceLedger, School, []Effect, float64) {
	r = r.normalized()
	policy := r.Rounding
	st := &calcState{x: policy.f32(roll), rounding: policy}
	if sp.Enchant != 0 {
		st.add("base + enchant", sp.Enchant, "enchant flat damage is part of base damage before gear percent")
	} else {
		st.roundStep()
	}

	// 2-3. Outgoing gear: percent first, then flat. Negative Damage remains a
	// negative linear boost through Curve.Transform rather than disappearing.
	rawDmg := schoolValue(c.DamageBySchool, sp.School, c.Damage)
	dmgPct := r.DamageCurve.Transform(rawDmg) * 100
	st.applyFactor("caster gear damage percent", 1+dmgPct/100, fmt.Sprintf("raw %.8g%% -> effective %.8g%%", rawDmg, dmgPct))
	flatDamage := schoolValue(c.FlatDamageBySchool, sp.School, c.FlatDamage)
	if flatDamage != 0 {
		st.add("caster flat damage", flatDamage, "flat damage is added after gear percent and before auras/charms")
	}

	// 4-6. Caster aura, ordered charms, then global scalar. Charm matching uses
	// the printed/original spell school even if a prism later converts damage.
	if c.Aura != 0 {
		st.apply("caster aura", 1+c.Aura/100, "outgoing aura")
	}
	used := map[string]bool{}
	if r.DuplicateMode != DuplicateNone {
		used = make(map[string]bool)
	}
	for _, e := range orderedEffects(c.Effects, false) {
		if e.Kind != Charm || !e.matches(sp.School) {
			continue
		}
		key := duplicateKey(e, r)
		if r.DuplicateMode != DuplicateNone && used[key] {
			continue
		}
		if r.DuplicateMode != DuplicateNone {
			used[key] = true
		}
		kind := "charm"
		if e.Amount < 0 {
			kind = "weakness"
		}
		st.apply(effectName(e, kind), 1+e.Amount/100, "caster charm matched original spell school")
	}
	if r.GlobalFactor != 1 {
		st.applyFactor("global effect", r.GlobalFactor, "battlefield/global scalar")
	}

	// Pierce is a finite positive budget. The scalar is part of the environment;
	// negative net pierce is treated as zero rather than reverse resistance.
	rawPierce := schoolValue(c.PierceBySchool, sp.School, c.Pierce)
	pierce := math.Max(0, rawPierce*r.ScalarPierce)
	ledger := PierceLedger{Start: pierce}

	// 7. Target aura. AuraResist uses reduction sign convention: positive is
	// protection and can be pierced; negative is incoming boost and cannot.
	auraReduction := math.Max(0, t.AuraResist)
	auraUsed := spendPierce(&ledger, &pierce, "aura", "target aura", auraReduction)
	ledger.Aura += auraUsed
	auraRemaining := t.AuraResist - auraUsed
	if auraRemaining != 0 {
		note := fmt.Sprintf("%.8g%% pierced; positive protection is reduced before resist", auraUsed)
		if t.AuraResist < 0 {
			note = "negative incoming aura is a boost and does not consume pierce"
		}
		st.apply("target aura", 1-auraRemaining/100, note)
	}

	// 8. Target wards and prisms, newest first. Effects are checked against the
	// school current at that point in the walk. Non-matching effects do not
	// consume their variant because they did not trigger on this pulse.
	indexedTarget := make([]indexedEffect, len(t.Effects))
	for i, e := range t.Effects {
		indexedTarget[i] = indexedEffect{e: e, i: i}
	}
	sort.SliceStable(indexedTarget, func(a, b int) bool {
		x, y := indexedTarget[a], indexedTarget[b]
		if x.e.Order != y.e.Order {
			return x.e.Order > y.e.Order
		}
		return x.i > y.i
	})

	consumed := make(map[int]bool)
	school := sp.School
	if r.DuplicateMode != DuplicateNone {
		used = make(map[string]bool)
	} else {
		used = nil
	}
	for _, item := range indexedTarget {
		e := item.e
		key := duplicateKey(e, r)
		if r.DuplicateMode != DuplicateNone && used[key] {
			continue
		}
		switch e.Kind {
		case Prism:
			if e.ConvertTo == "" || !e.matches(school) {
				continue
			}
			if r.DuplicateMode != DuplicateNone {
				used[key] = true
			}
			consumed[item.i] = true
			old := school
			school = e.ConvertTo
			st.steps = append(st.steps, Step{
				Name: effectName(e, "prism"), Before: st.x, After: st.x,
				Note: fmt.Sprintf("prism converts subsequent target-side matching from %s to %s", old, school),
			})
		case Ward:
			if !e.matches(school) || e.Amount == 0 {
				continue
			}
			if r.DuplicateMode != DuplicateNone {
				used[key] = true
			}
			consumed[item.i] = true
			if e.Amount > 0 {
				st.apply(effectName(e, "trap"), 1+e.Amount/100, fmt.Sprintf("target trap matched %s", school))
			} else {
				reduction := -e.Amount
				name := effectName(e, "shield")
				wardUsed := spendPierce(&ledger, &pierce, "ward", name, reduction)
				ledger.Wards += wardUsed
				reduction -= wardUsed
				st.apply(name, 1-reduction/100, fmt.Sprintf("%.8g%% pierced; target shield matched %s", wardUsed, school))
			}
		}
	}

	// 9. Flat resist is placed after wards and before percent resist. It is not
	// a percentage defense, so pierce never interacts with it. Positive values
	// subtract; negative values are flat vulnerability and add damage.
	flatResist := schoolValue(t.FlatResistBySchool, school, t.FlatResist)
	if flatResist != 0 {
		st.add("target flat resist", -flatResist, fmt.Sprintf("after wards in %s school, before percent resist; pierce does not affect flat resist", school))
	}
	st.clampMinZero()

	// 10. Natural percent resist. Only positive resist consumes pierce. Negative
	// resist is incoming boost/vulnerability, remains linear through the curve,
	// and produces a multiplier greater than one.
	rawRes := schoolValue(t.ResistBySchool, school, t.Resist)
	positiveRes := math.Max(0, rawRes)
	resUsed := spendPierce(&ledger, &pierce, "resist", "target percent resist", positiveRes)
	ledger.Resist += resUsed
	ledger.Unused = math.Max(0, pierce)
	resStat := rawRes - resUsed
	effRes := r.ResistCurve.Transform(resStat) * 100
	if effRes != 0 {
		st.apply("target gear resist percent", 1-effRes/100, fmt.Sprintf("raw %.8g - pierce %.8g -> stat %.8g%%, effective %.8g%%", rawRes, resUsed, resStat, effRes))
	}
	st.clampMinZero()

	// 10b. Absorb pool (Target.Absorb scalar plus Absorb hanging effects).
	remainingAbsorb := math.Max(0, t.Absorb)
	if remainingAbsorb > 0 && st.x > 0 {
		absorbed := math.Min(st.x, remainingAbsorb)
		remainingAbsorb -= absorbed
		st.add("absorb", -absorbed, "target absorb pool reduces post-resist damage")
		st.clampMinZero()
	}
	absorbLeft := make(map[int]float64)
	for _, item := range indexedTarget {
		e := item.e
		if e.Kind != Absorb || e.Amount <= 0 || !e.matches(school) {
			continue
		}
		if st.x <= 0 {
			break
		}
		absorbed := math.Min(st.x, e.Amount)
		rem := e.Amount - absorbed
		st.add(effectName(e, "absorb"), -absorbed, "target absorb hanging effect reduces post-resist damage")
		st.clampMinZero()
		if rem <= 0 {
			consumed[item.i] = true
		} else {
			absorbLeft[item.i] = rem
		}
	}

	// 11. Optional environment cap. Final quantization is branch-specific: in
	// final-only rounding modes the critical multiplication must happen before
	// the single final rounding operation, so directDamage returns the running
	// value and ForecastDirect finishes each branch.
	if r.DamageLimit > 0 && st.x > r.DamageLimit {
		before := st.x
		st.x = r.DamageLimit
		st.steps = append(st.steps, Step{Name: "damage limit", Before: before, After: st.x})
	}

	var remainingEffects []Effect
	if len(t.Effects) > 0 {
		remainingEffects = make([]Effect, 0, len(t.Effects))
		for i, e := range t.Effects {
			if consumed[i] {
				continue
			}
			if rem, ok := absorbLeft[i]; ok {
				e.Amount = rem
			}
			remainingEffects = append(remainingEffects, e)
		}
	}
	return st.x, st.steps, ledger, school, remainingEffects, remainingAbsorb
}
