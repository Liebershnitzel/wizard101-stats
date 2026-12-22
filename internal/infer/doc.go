// Package infer turns observed direct-damage hits into conservative candidate
// ranges for target statistics that are not visible in memory snapshots.
//
// The package is deliberately a scaffold: it does not read process memory,
// listen to the server, or decide that a mob template is globally known.  Its
// input is an Observation containing immutable spell/caster/target snapshots
// (including the hanging-effect slices already present in combat.Caster and
// combat.Target), the prediction made from those snapshots, and the observed
// outcome.  Its output is evidence-labelled interval evidence for hidden
// percent resist, flat resist, and critical block rating.
//
// Direct-hit inversion is performed through internal/combat's public
// ForecastDirect API.  For each possible finite base roll and critical state,
// the solver numerically finds the portion of the configured search domain
// that reproduces the observed damage.  Roll ambiguity therefore produces a
// union of ranges.  Recording multiple observations intersects those unions
// for the same target and final damage school.  Block is tracked once per
// target because it is not school-specific.
//
// The intervals are exact conditional inverse constraints under the selected
// combat.Rules and rounding policy; they are not Bayesian posteriors.  In
// particular, percent resist and flat resist are coupled in one damage
// equation.  When both are marked hidden, each reported range is only a
// marginal solution holding the other hidden value at the snapshot/current
// estimate.  That non-identifiability is explicit in the evidence confidence
// instead of being hidden behind a point estimate.  Critical/block occurrence
// frequency is likewise outside this deterministic scaffold: block ranges come
// from critical damage magnitude, not from statistical rates of blocked or
// unblocked criticals.
package infer
