// Package combat models Wizard101's direct-damage pipeline as a finite
// probability calculation rather than a single hand-waving multiplier.
//
// # Canonical direct-hit order
//
// The implementation follows the ordering publicly described by KingsIsle and
// corroborated by resolver/debug evidence and community testing:
//
//  1. select one of the spell's finite equally spaced base rolls
//  2. add enchant flat damage to that base value
//  3. apply caster gear percent damage after transforming the raw stat through
//     the piecewise stat-limit curve
//  4. add caster flat damage (after percent gear, before hanging effects)
//  5. apply the caster's outgoing aura
//  6. trigger matching caster charms oldest-first; weaknesses are simply
//     negative charms
//  7. apply the global/battlefield scalar
//  8. apply the target's incoming aura; positive protection consumes pierce
//  9. trigger target wards and prisms newest-first. Prisms do not rewrite the
//     spell. They change the school only while checking target-side effects
//     that occur later in this newest-first sequence.
//  10. subtract target flat resist in the final post-prism school. Flat resist
//     is not pierceable.
//  11. spend remaining pierce on positive raw percent resist in that same final
//     school, transform the remainder through the resist stat curve, and apply
//     percent resist
//  12. clamp impossible negative damage and apply the optional environment cap
//  13. apply critical damage last
//
// Accuracy is rolled before all damage. Critical and block are separate rolls
// after accuracy. A successful critical therefore means "critical roll passed
// AND block roll failed". Forecast branch probabilities are conditional on not
// fizzling; aggregate expected and kill probabilities include accuracy.
//
// # Ordering, stacking, and signs
//
// Caster charms are oldest-first. Target-side hanging effects are newest-first
// (the reverse of application order), including ties in legacy inputs that do
// not populate Order. Every triggered spell variant fires at most once for a
// damage pulse. Effect.Variant is the authoritative identity when supplied;
// without it, the package falls back to kind+name+school+amount+conversion.
// Positive wards are traps, negative wards are shields. Negative resist, flat
// resist, aura, damage, and charm values are retained as signed boosts or
// vulnerabilities rather than being silently clamped.
//
// Pierce is subtractive and consumed in defensive-layer order: positive target
// aura, negative wards (shields), then positive raw percent resist. Pierce is
// subtracted from raw resist before the diminishing-returns curve (the "pierce
// insurance" behavior). It never affects flat resist and unused pierce never
// becomes a positive damage boost.
//
// # Confidence boundaries
//
// The finite five-roll model, broad pipeline order, stat-limit curves, hanging
// effect ordering, prism timing, and pierce-before-curve placement are well
// supported. Exact per-operation rounding is not publicly consistent; for that
// reason RoundingPolicy is configurable instead of hard-coding one disputed
// behavior. The critical/block formula structure is visible in the shared
// client/server resolver, but its PvP dashboard values and exact runtime
// accuracy-stat aggregation are not fully validated here. Healing, drains, and
// over-time spells have explicit data abstractions but ForecastSpell returns typed
// unsupported errors until their pulse/modifier interactions are validated.
package combat
