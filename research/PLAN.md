# Wiz-Oracle Advanced Battle Monitor and Exact Combat Math

Implement a validated combat engine in the local wiz-oracle app, simultaneously powering the existing practice UI and a read-only live PvE battle monitor, while preserving the current visual design.

## User decisions

- Implement in the existing local `wiz-oracle` Go/web project.
- Develop practice-mode math and live battle monitoring in parallel around one shared engine.
- Prioritize PvE bosses/mobs first; design extension points for PvP later.
- Use every useful data source: installed client data, reverse engineering, the Cochonnes companion, wiki/community sources, and empirical live validation.
- Do not significantly change the existing UI.

## Important expectation

The first implementation can make the math engine structurally exact, but live enemy information may initially be incomplete because combat is server-authoritative and some enemy stats may not be visible client-side. The monitor should therefore distinguish:

1. known/exact values decoded from client memory or authoritative client data,
2. database/template values,
3. values inferred from observed hits,
4. unsupported/unmodeled spell behavior.

For hidden boss stats, the app should progressively infer resist/boost/flat/block values from observed battle events instead of silently guessing. Predictions become more exact as evidence accumulates.

## Research conclusions to implement

### Damage pipeline

Use the KingsIsle-developer-reported order:

```text
base/enchant
→ caster gear percent
→ offensive flat
→ caster aura
→ ordered caster charms
→ global/bubble
→ target aura
→ ordered target wards, with prisms and pierce allocation
→ defensive flat
→ transformed percentage resist
→ critical
```

Key rules:

- modifiers multiply rather than add;
- pierce consumes positive defensive layers in order `target aura → wards/shields → natural resist`;
- pierce cannot reduce flat resist or weaknesses and cannot create bonus damage by itself;
- flat damage is after gear percent but before later multiplicative buffs;
- flat resist is before percent resist;
- target wards trigger as an ordered sequence, not as a naive shield/trap aggregate;
- prisms can change the damage school mid-sequence;
- blades affect all hits/ticks of the spell; traps/shields are consumed per hit/tick;
- rounding/truncation is stage-sensitive and must be validated empirically.

### Base roll distribution

Damage ranges use five equally spaced discrete rolls rather than every integer. Example `65–105` → `65, 75, 85, 95, 105`. This alone makes the current practice-page KO math materially wrong. Exact handling of non-divisible ranges remains a validation item.

### Stat curves

Implement the piecewise linear/asymptotic damage and resist curve:

```text
magic(x,L,k0,n0):
  if x <= k0+n0: return x/100
  k = ln((100L)/(100L-k0))/k0
  n = ln(1-(k0+n0)/(100L)) + k*(k0+n0)
  return L - L/exp(k*x-n)
```

Then use:

```text
outgoing multiplier = 1 + magic(raw damage stat, damage constants)
incoming multiplier = 1 - magic(max(raw resist - pierce, 0), resist constants)
```

Do not hardcode constants as final truth. Harvested live schema exposes active values such as `Duel.m_dK0`, `m_dN0`, `m_rK0`, `m_rN0`, `m_scalarDamage`, `m_scalarPierce`, `m_damageLimit`, and `m_resistLimit`. Practice mode should have configurable PvE defaults; live mode should display active duel values when decoded.

### Critical, accuracy, and healing

- PvE critical uses rating-based attacker critical and defender block, with published approximations for critical chance and multiplier.
- Critical/block occurs only after accuracy succeeds.
- Heals can critical and are not blocked; target block reduces critical-heal magnitude.
- Incoming and outgoing healing both apply to ordinary self-heals.
- Accuracy modifiers are additive percentage points.
- Exact critical-vs-block sequencing and PvP variants remain validation items and must carry confidence metadata.

### Modern mechanics to represent in the data model

The schema must support, even where implementation is initially marked unsupported:

- per-school damage/resist/accuracy/pierce/critical/block stats;
- normal, power, shadow, and school pips;
- Archmastery Power Orb state;
- pip conversion;
- level scaling and duel/league/world rule overrides;
- spellement paths/tiers;
- enchanted/treasure/item/pet/maycast variants;
- DoT/HoT, drains, multi-hit, multi-school and AoE effects;
- hanging-effect stacking variants and hidden/cloaked effects;
- OT Gambits that consume over-time effects;
- intercepts/absorbs/manipulations;
- Shadow Pacts, contracts, backlash, spell fusion, and Shadow Creature components;
- 2026 minion and advanced-combat rule changes.

## Implementation plan

### 1. Create the canonical engine: `wiz-oracle/internal/combat`

New files:

- `types.go` — combatant, stats, pips, cards, effects, duel rules, forecasts
- `statcurve.go` — piecewise stat transformation
- `pipeline.go` — ordered damage/healing calculation
- `effects.go` — hanging-effect sequencing, prism conversion, consumption, duplicate rules
- `probability.go` — five-roll distributions, fizzle/critical branches, exact KO and expected values
- `spells.go` — data-driven spell-effect interpretation and unsupported semantics
- `confidence.go` — evidence source and validation status attached to outputs
- golden tests in `*_test.go`

Core output should be a branch distribution, not one number:

- fizzle branch;
- normal hit branches by base roll;
- critical branches by base roll;
- per-branch damage, probability, running calculation ledger, consumption list, pierce ledger, KO flag, and remaining HP;
- aggregate normal/critical ranges, expected damage, exact KO chance, accuracy-adjusted KO chance.

Unsupported operations must remain explicit rather than falling back silently.

### 2. Replace forked frontend math with server-backed engine output

Files to modify:

- `wiz-oracle/web/forecast.js`
- `wiz-oracle/web/arena.js`
- `wiz-oracle/web/index.html` only minimally for additive controls/panels
- `wiz-oracle/web/arena.css` only additive styling consistent with current visual language
- `wiz-oracle/internal/server/server.go` and `web.go`

Add endpoints such as:

- `POST /api/forecast` — scenario forecast from the canonical Go engine
- `GET /api/combatdb` or embedded generated data needed by practice mode
- live `/api/snapshot` enriched with per-card/per-target forecasts

The UI remains visually the same, but the analysis panel gains:

- exact KO probability and expected value;
- accuracy-adjusted lethal probability;
- expandable discrete-roll table;
- ordered math ledger in the existing modal/tab area;
- pierce allocation ledger;
- critical/normal outcome branches;
- confidence badges when needed;
- spell-specific explanation replacing the generic formula text.

No redesign of layout, artwork, typography, arena composition, card carousel, target controls, or modal system.

### 3. Build a client-data extraction pipeline

Add a selective data-mining command/package, likely:

- `wiz-oracle/internal/gamedata`
- `wiz-oracle/cmd/datamine`

Responsibilities:

1. Read KIWAD indexes directly from the installed live game data.
2. Identify spell, effect, item, creature/mob, spellement, tiered spell, fusion, enchantment, locale, and combat-rule records.
3. Parse XML/DML payloads into normalized JSON or SQLite.
4. Cache by client build/hash so updates invalidate old data.
5. Use `/mnt/c/ProgramData/KingsIsle Entertainment/Wizard101/Data/GameData` when available, but accept user-configured install paths.
6. Supplement gaps using community/wiki/Cochonnes/wizspells data, each tagged by source and confidence.

Immediate discovery task: enumerate `Root.wad` paths beyond the obvious `Badges/Spellements` entries and identify where actual `SpellTemplate`/`SpellEffect` records live. Do not extract all 180k members; stream/index selectively.

### 4. Reconstruct live battle state read-only

Extend:

- `wiz-oracle/internal/schema/harvest.go`
- `wiz-oracle/internal/duel/model.go`
- `wiz-oracle/internal/duel/reader.go`
- `wiz-oracle/cmd/oracle/main.go`

Work items:

1. Identify classes by field signatures rather than build-specific descriptor addresses.
2. Reverse and validate the real DML list/vector/map layouts instead of heuristic multi-offset scans.
3. Decode duel-level rules and constants.
4. Decode participants:
   - health/max health,
   - school-specific stat vectors,
   - pips/power pips/school pips/shadow pips/Power Orb,
   - hand/card template IDs and variants,
   - hanging/public/aura/shadow effects in insertion order,
   - selected target/subcircle/team.
5. Decode combat events/results where possible so observed hits can be compared to predictions.
6. Preserve raw decode diagnostics and expose them only in debug output, not as UI clutter.

Safety boundary remains strict: read-only process memory, no writes, no injection, no packet modification, no gameplay automation.

### 5. Hidden-stat inference and validation recorder

Add a local observation/inference subsystem, likely `wiz-oracle/internal/infer`:

1. Record round, spell variant, caster/target state, active effects, predicted distribution, and observed outcome.
2. Reverse-solve candidate defensive/offensive values for hidden enemies:
   - percent resist/boost,
   - flat resist,
   - block/critical observations,
   - unobserved aura/ward layers where inferable.
3. Maintain candidate ranges/sets rather than pretending one exact value too early.
4. Merge evidence from client creature templates and boss/community databases.
5. Display evidence status as “template”, “inferred”, or “validated”.
6. Export/import JSON fixtures for regression tests.

This is essential for PvE bosses: exact lethal math requires enemy stats, and passive observation can often narrow them quickly.

### 6. Validate implementation through reverse engineering

Resume Ghidra analysis with corrected import/processor configuration. Target:

- `CombatResolver`
- `CombatSpellEffects`
- `CombatParticipant`
- `Duel`
- `WizGameStats`
- `SpellTemplate`
- `TieredSpellTemplate`
- hanging effect/result classes

Extract/verify:

- exact arithmetic and integer/fixed-point behavior,
- truncation/rounding stage boundaries,
- random-roll selection,
- critical/block sequencing,
- pierce allocation,
- hanging effect trigger order and duplicate semantics,
- pip accounting,
- DML container layouts,
- spell/card object layouts.

Where client code and observed server outcomes disagree, observed outcomes win.

### 7. Incremental spell-semantics coverage

Implementation order:

1. direct single-hit damage spells;
2. fixed/ranged rolls and enchants;
3. basic blades/traps/shields/weaknesses/auras/globals;
4. AoE spells;
5. drains and ordinary heals;
6. DoTs/HoTs;
7. multi-hit/multi-school spells;
8. prisms/conversions;
9. absorbs/intercepts/manipulations;
10. spellement variants;
11. Gambits;
12. fusion and Shadow Pacts;
13. boss cheats/special rules.

Complex unsupported spells should still show base-card data and a clear unsupported notice rather than incorrect pseudo-exact predictions.

## Verification

- `cd wiz-oracle && go test ./...`
- `cd wiz-oracle/web && node --test forecast.test.mjs` while frontend tests remain relevant
- Windows cross-build: `GOOS=windows GOARCH=amd64 go build ./cmd/oracle ./cmd/arena` or per-command equivalent
- Linux build/run smoke test for practice arena at `127.0.0.1:7357`
- golden tests for:
  - stat-curve boundary and asymptotic values,
  - pierce insurance and aura→ward→resist allocation,
  - flat stat placement,
  - five-roll distribution,
  - ordered prism conversion,
  - DoT tick consumption,
  - multi-hit consumption,
  - critical multiplier examples,
  - incoming/outgoing healing,
  - KO probability independent of continuous-roll assumptions.
- JSON regression fixtures generated from observed battle events.
- Manual visual smoke test comparing the final UI against the current `arena-preview.jpg`; only additive information density should differ.

## Delivery slices

Because practice and live work are both prioritized, implement in thin end-to-end slices rather than isolated silos:

1. **Slice 1:** canonical direct-hit engine + practice UI uses it + golden tests.
2. **Slice 2:** selective client-data extraction + real spell metadata in practice mode.
3. **Slice 3:** live duel/participant/hanging-effect decode + live forecasts for direct-hit spells.
4. **Slice 4:** observed-hit recorder + inference/calibration + battle-log comparison.
5. **Slice 5:** advanced spell semantics and modern mechanics expansion.

## Risks

- Hidden enemy stats may make first-round exactness impossible; inference and confidence states are mandatory.
- Public critical formulas may not exactly match current server behavior.
- PvP uses different rules and is explicitly not first priority.
- Spell templates are numerous and heterogeneous; coverage must be incremental and honest.
- Live memory layouts can change every patch; schema harvesting and build-keyed caches are required.
- Even read-only memory access may violate the game’s terms or trigger anti-cheat scrutiny; no injection/writes will be added, but live use remains the user’s risk decision.
