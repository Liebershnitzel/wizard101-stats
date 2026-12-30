package combat

import (
	"fmt"
	"math"
	"sort"
	"strings"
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

// effectParamLimit is the modern 2M hit damage cap (pre-2023 binary clamp was 1M).
const effectParamLimit = 2000000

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
// The helper clamps the integer effect parameter, computes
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

// applyPercent is used for signed hanging-effect percentages. It deliberately
// passes the raw fractional delta directly to binaryPercentStep rather than
// computing float32(1+delta)-1, avoiding lossy round-trip truncation
// (100 at +15% stays 115 instead of 114).
func binaryIntegerPipeline(policy RoundingPolicy) bool {
	return policy.Mode == RoundTruncate && policy.EachStep && policy.Quantum == 1
}

func (s *calcState) applyPercent(name string, percent float64, note string) {
	before := s.x
	percent = s.rounding.f32(percent)
	factor := s.rounding.f32(1 + percent)
	if binaryIntegerPipeline(s.rounding) {
		s.x = binaryPercentStep(s.x, percent, s.rounding.UseSinglePrecision)
	} else {
		// Preserve the configurable non-canonical rounding modes exactly as
		// continuous arithmetic experiments; the integer helper is binary
		// behavior, not a mandatory semantic of nearest/final-only modes.
		s.x = s.rounding.f32(s.x) * factor
		s.roundStep()
	}
	s.steps = append(s.steps, Step{Name: name, Factor: factor, Before: before, After: s.x, Note: note})
}

func (s *calcState) apply(name string, factor float64, note string) {
	s.applyPercent(name, factor-1, note)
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

type pipelineOptions struct {
	ignoreAbsorb   bool
	isOverTimeTick bool
	dotRounds      int
	dotCrit        float64
	critTarget     *Target
	usedCharms     map[int]bool
	outgoing       *float64
}

// EffectsAfterHit advances a resolver replay by one confirmed pulse.
// Use the same school, prism, duplicate and pierce decisions as the forecast.
// The resolver's outgoing value, when available, anchors partial absorbs.
func EffectsAfterHit(sp Spell, c Caster, t Target, r Rules, outgoing *float64) (map[int]bool, []Effect) {
	used := make(map[int]bool)
	accuracyWithConsumption(sp, c, r, sp.Accuracy, used)
	if sp.Type == SpellHealing || sp.Type == SpellHealOverTime {
		_, _, remaining := healPulse(sp.Min, sp, c, t, r, c.HealOut, t.HealIn, sp.Enchant, false, used, outgoing)
		return used, remaining
	}
	opts := pipelineOptions{ignoreAbsorb: sp.Type == SpellDrain, usedCharms: used, outgoing: outgoing}
	_, _, _, _, remaining, _ := directDamageWithOptions(sp.Min, sp, c, t, r, opts)
	return used, remaining
}

// EffectsAfterTick uses the stored outgoing pulse. Its caster bonuses were
// already applied on placement. Only the target's effects can be spent now.
func EffectsAfterTick(school School, heal bool, amount, pierce float64, t Target, r Rules) []Effect {
	sp := Spell{School: school}
	if heal {
		_, _, left := healPulse(amount, sp, Caster{}, t, r, 0, t.HealIn, 0, true, nil, &amount)
		return left
	}
	_, left, _ := ResolveDamageTick(school, amount, pierce, t, r)
	return left
}

// ResolveDamageTick applies only the defenses still present when a stored
// pulse lands. Its outgoing bonuses, conversion and crit are already baked in.
func ResolveDamageTick(school School, amount, pierce float64, t Target, r Rules) (float64, []Effect, []string) {
	r = r.normalized()
	r.GlobalConvertTo = ""
	opts := pipelineOptions{isOverTimeTick: true, outgoing: &amount}
	dmg, _, _, _, left, _ := directDamageWithOptions(amount, Spell{School: school}, Caster{Pierce: pierce}, t, r, opts)
	dmg = r.Rounding.finish(dmg)
	if r.GlobalHitCap > 0 {
		dmg = math.Min(dmg, r.GlobalHitCap)
	}
	return dmg, left, diffConsumedWards(t.Effects, left)
}

// directDamage evaluates one pre-critical base roll. It returns the final
// non-critical hit, its ledger, its pierce ledger, and the final school after
// any prisms.
func directDamage(roll float64, sp Spell, c Caster, t Target, r Rules) (float64, []Step, PierceLedger, School) {
	dmg, steps, ledger, school, _, _ := directDamageWithConsumption(roll, sp, c, t, r)
	return dmg, steps, ledger, school
}

// directDamageWithConsumption evaluates one pre-critical base roll and also
// returns unconsumed target effects (in original slice order) plus remaining
// scalar target absorb so DoT ticks and multi-hit sub-hits consume target
// defenses per pulse while caster charms persist.
func directDamageWithConsumption(roll float64, sp Spell, c Caster, t Target, r Rules) (float64, []Step, PierceLedger, School, []Effect, float64) {
	return directDamageWithOptions(roll, sp, c, t, r, pipelineOptions{
		ignoreAbsorb: sp.Type == SpellDrain,
	})
}

func directDamageWithOptions(roll float64, sp Spell, c Caster, t Target, r Rules, opts pipelineOptions) (float64, []Step, PierceLedger, School, []Effect, float64) {
	r = r.normalized()
	policy := r.Rounding
	cardSchool := sp.School
	school := sp.EffectiveDamageSchool()

	st := &calcState{x: policy.f32(roll), rounding: policy}
	if sp.Enchant != 0 {
		st.add("base + enchant", sp.Enchant, "enchant flat damage is part of base damage before gear percent")
	} else {
		st.roundStep()
	}

	// 2-3. Outgoing gear: percent first, then flat, keyed by card school
	// (e.g., Balance gear applies to Hydra/Chimera/Spectral Blast and Balance
	// weaving prism blades). Negative Damage remains a negative linear boost.
	rawDmg := schoolValue(c.DamageBySchool, cardSchool, c.Damage)
	dmgPct := r.DamageCurve.Transform(rawDmg) * 100
	st.applyFactor("caster gear damage percent", 1+dmgPct/100, fmt.Sprintf("raw %.8g%% -> effective %.8g%%", rawDmg, dmgPct))
	flatDamage := schoolValue(c.FlatDamageBySchool, cardSchool, c.FlatDamage)
	if flatDamage != 0 {
		st.add("caster flat damage", flatDamage, "flat damage is added after gear percent and before auras/charms")
	}

	// 4-5. Caster aura, then ordered caster charms / prism blades / pierce
	// charms (oldest to newest). Charm matching uses the running damage school
	// so Balance prism blades can convert before subsequent off-school blades.
	if aura := c.Aura + c.AuraBySchool[school]; aura != 0 {
		st.applyPercent("caster aura", aura/100, "outgoing aura")
	}
	var charmPierce float64
	var used map[string]bool
	if r.DuplicateMode != DuplicateNone {
		used = make(map[string]bool)
	}
	for _, e := range orderedEffects(c.Effects, false) {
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
			old := school
			school = e.ConvertTo
			st.steps = append(st.steps, Step{
				Name: effectName(e, "prism"), Before: st.x, After: st.x,
				Note: fmt.Sprintf("caster prism converts subsequent charms/global/target matching from %s to %s", old, school),
			})
		case Charm:
			if !e.matches(school) {
				continue
			}
			if r.DuplicateMode != DuplicateNone {
				used[key] = true
			}
			kind := "charm"
			if e.Amount < 0 {
				kind = "weakness"
			}
			st.applyPercent(effectName(e, kind), e.Amount/100, fmt.Sprintf("caster charm matched %s damage school", school))
			st.clampMinZero()
		case PierceCharm:
			if !e.matches(school) || e.Amount == 0 {
				continue
			}
			if r.DuplicateMode != DuplicateNone {
				used[key] = true
			}
			charmPierce += e.Amount
			st.steps = append(st.steps, Step{
				Name: effectName(e, "pierce charm"), Before: st.x, After: st.x,
				Note: fmt.Sprintf("adds %.8g%% pierce matching %s", e.Amount, school),
			})
		default:
			continue
		}
		if opts.usedCharms != nil {
			opts.usedCharms[e.Order] = true
		}
	}

	// 6. Global / battlefield bubble and legacy global factor.
	if r.GlobalConvertTo != "" && (r.GlobalConvertFrom == "" || sameSchool(school, r.GlobalConvertFrom)) {
		st.steps = append(st.steps, Step{Name: "global prism", Before: st.x, After: st.x, Note: fmt.Sprintf("%s → %s", school, r.GlobalConvertTo)})
		school = r.GlobalConvertTo
	}
	if r.GlobalPercent != 0 && (strings.TrimSpace(string(r.GlobalSchool)) == "" || sameSchool(r.GlobalSchool, school)) {
		st.applyPercent("global effect", r.GlobalPercent/100, fmt.Sprintf("battlefield/global bubble matched %s", school))
	}
	if r.GlobalFactor != 1 {
		st.applyFactor("global effect", r.GlobalFactor, "battlefield/global scalar")
	}

	// Pierce is a finite positive budget: gear (card school) + aura + pierce
	// charms + global pierce, scaled by ScalarPierce. Negative net pierce is
	// clamped to zero rather than becoming reverse resistance.
	rawPierce := schoolValue(c.PierceBySchool, cardSchool, c.Pierce) + c.AuraPierce + charmPierce
	if r.GlobalPierceSchool == "" || sameSchool(r.GlobalPierceSchool, school) {
		rawPierce += r.GlobalPierce
	}
	pierce := math.Max(0, rawPierce*r.ScalarPierce)
	ledger := PierceLedger{Start: pierce}

	if opts.outgoing != nil {
		st.x = *opts.outgoing
	}
	// The resolver stores a single outgoing amount on the hanging effect.
	// Critical damage is locked in before the client sets ParamPerRound.
	if opts.dotRounds > 0 {
		if opts.dotCrit > 0 {
			st.applyFactor("DoT critical", opts.dotCrit, "critical on the full hanging amount")
		}
		total := st.x
		st.x = math.Trunc(total / float64(opts.dotRounds))
		st.steps = append(st.steps, Step{Name: "DoT per tick", Before: total, After: st.x,
			Note: fmt.Sprintf("divide by %d rounds before target defenses", opts.dotRounds)})
	}
	// 7. Target aura. AuraResist uses reduction sign convention: positive is
	// protection and can be pierced; negative is incoming boost and cannot.
	auraResist := t.AuraResist + t.AuraResistBySchool[school]
	auraReduction := math.Max(0, auraResist)
	auraUsed := spendPierce(&ledger, &pierce, "aura", "target aura", auraReduction)
	ledger.Aura += auraUsed
	auraRemaining := auraResist - auraUsed
	if auraRemaining != 0 {
		note := fmt.Sprintf("%.8g%% pierced; positive protection is reduced before resist", auraUsed)
		if auraResist < 0 {
			note = "negative incoming aura is a boost and does not consume pierce"
		}
		st.applyPercent("target aura", -auraRemaining/100, note)
	}

	// 8. Target wards, prisms, and absorb shields in one unified newest-first
	// (LIFO) stack. Absorbs are unpierceable, skipped entirely on drains, and
	// short-circuit remaining older wards when they reduce incoming damage to 0.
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
	absorbLeft := make(map[int]float64)
	if r.DuplicateMode != DuplicateNone {
		used = make(map[string]bool)
	} else {
		used = nil
	}
targetEffectLoop:
	for _, item := range indexedTarget {
		if opts.isOverTimeTick && st.x <= 0 {
			break
		}
		e := item.e
		if e.OverTimeOnly && !opts.isOverTimeTick {
			continue
		}
		key := duplicateKey(e, r)
		switch e.Kind {
		case Prism:
			if r.DuplicateMode != DuplicateNone && used[key] {
				continue
			}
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
			if r.DuplicateMode != DuplicateNone && used[key] {
				continue
			}
			if !e.matches(school) || e.Amount == 0 {
				continue
			}
			if r.DuplicateMode != DuplicateNone {
				used[key] = true
			}
			consumed[item.i] = true
			if e.Amount > 0 {
				st.applyPercent(effectName(e, "trap"), e.Amount/100, fmt.Sprintf("target trap matched %s", school))
			} else {
				reduction := -e.Amount
				name := effectName(e, "shield")
				wardUsed := spendPierce(&ledger, &pierce, "ward", name, reduction)
				ledger.Wards += wardUsed
				reduction -= wardUsed
				st.applyPercent(name, -reduction/100, fmt.Sprintf("%.8g%% pierced; target shield matched %s", wardUsed, school))
				st.clampMinZero()
			}
		case Absorb:
			if opts.ignoreAbsorb || e.Amount <= 0 || !e.matches(school) || st.x <= 0 {
				continue
			}
			absorbed := math.Min(st.x, e.Amount)
			rem := e.Amount - absorbed
			st.add(effectName(e, "absorb"), -absorbed, "target absorb ward in LIFO stack reduces damage before flat/percent resist")
			st.clampMinZero()
			if rem <= 0 {
				consumed[item.i] = true
			} else {
				absorbLeft[item.i] = rem
			}
			if st.x <= 0 {
				break targetEffectLoop
			}
		}
	}

	// Legacy scalar Target.Absorb pool sits immediately after the ward stack
	// and before flat/percent resist. Drains ignore absorb shields.
	remainingAbsorb := math.Max(0, t.Absorb)
	if !opts.ignoreAbsorb && remainingAbsorb > 0 && st.x > 0 {
		absorbed := math.Min(st.x, remainingAbsorb)
		remainingAbsorb -= absorbed
		st.add("absorb", -absorbed, "target absorb pool reduces damage before flat/percent resist")
		st.clampMinZero()
	}

	// 9. Flat resist is placed after wards/absorbs and before percent resist.
	// It is not a percentage defense, so pierce never interacts with it.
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
		st.applyPercent("target gear resist percent", -effRes/100, fmt.Sprintf("raw %.8g - pierce %.8g -> stat %.8g%%, effective %.8g%%", rawRes, resUsed, resStat, effRes))
	}
	st.clampMinZero()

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
