// Printed values from the classic Community Fan Kit cards, not a live card database.
export const spells = [
  { id: "fire-cat", name: "Fire Cat", school: "Fire", cost: 1, accuracy: 75, low: 80, high: 120 },
  { id: "storm-shark", name: "Storm Shark", school: "Storm", cost: 3, accuracy: 70, low: 375, high: 435 },
  { id: "helephant", name: "Helephant", school: "Fire", cost: 6, accuracy: 75, low: 625, high: 705 },
  { id: "blizzard", name: "Blizzard", school: "Ice", cost: 4, accuracy: 80, low: 250, high: 290, all: true },
  { id: "sunbird", name: "Sunbird", school: "Fire", cost: 3, accuracy: 75, low: 295, high: 355 },
  { id: "banshee", name: "Banshee", school: "Death", cost: 3, accuracy: 85, low: 245, high: 305 },
  { id: "centaur", name: "Centaur", school: "Life", cost: 6, accuracy: 90, low: 515, high: 595 },
  { id: "phoenix", name: "Phoenix", school: "Fire", cost: 5, accuracy: 75, low: 515, high: 595 },
];

export function pipValue(wizard, spell) {
  return wizard.normal + wizard.power * (wizard.school === spell.school ? 2 : 1);
}

// Both teams cast in ascending sub-circle order. On the near arc the first
// seat is on the right, so only the controls facing the player are mirrored.
export function duelLineup(duel, player) {
  const bySeat = (a, b) => (a.sub_circle ?? 0) - (b.sub_circle ?? 0);
  const allies = duel.participants.filter(p => p.team_id === player.team_id).sort(bySeat);
  const enemies = duel.participants.filter(p => p.team_id !== player.team_id).sort(bySeat);
  const near = allies.slice(0, 4).reverse();
  const turns = duel.first_team == null ? [] : duel.first_team === player.team_id
    ? [...allies, ...enemies] : [...enemies, ...allies];
  return { allies, enemies, near, turns };
}

// Only client_log casts have a matching non-simulated resolver confirmation.
function confirmedAction(ev, duelID, round) {
  return ev.duel_id === duelID && ev.round === round && ev.source === "client_log" &&
    (ev.kind === "pass" || (ev.kind === "cast" && ev.spell_name));
}

const isPetCast = ev => ev?.kind === "cast" && ev.spell_name.startsWith("Pet - ");
const isRegularCast = ev => ev.kind === "cast" && !isPetCast(ev);

// A Pet card can be played manually. Require a separate spell from that
// wizard, in either order, and retain each extra cast in resolver order.
export function extraPetCasts(snap) {
  const duel = snap?.duel;
  if (duel?.phase_name !== "Execution" || !duel.duel_id || !(duel.round > 0)) return [];
  const wizards = new Set((duel.participants || []).filter(p => p.is_player && p.gid).map(p => p.gid));
  if (!wizards.has(snap.local_player_gid)) return [];
  const actions = (snap.combat_log || []).filter(ev =>
    wizards.has(ev.caster_gid) && confirmedAction(ev, duel.duel_id, duel.round));
  const owners = new Set(actions.filter(isRegularCast).map(ev => ev.caster_gid));
  return actions.filter(ev => isPetCast(ev) && owners.has(ev.caster_gid));
}

// The client log can arrive late. Prefer the current round even if an older
// event was appended after it, and never infer a pass from a missing entry.
export function recentAction(snap, gid) {
  const duel = snap?.duel;
  if (!gid || !duel?.duel_id || !(duel.round > 0)) return null;
  const actionIn = round => {
    const matches = ev => ev.caster_gid === gid && confirmedAction(ev, duel.duel_id, round);
    const last = snap.combat_log?.findLast(matches);
    if (!isPetCast(last)) return last;
    return snap.combat_log.findLast(ev => matches(ev) && isRegularCast(ev)) || last;
  };
  return actionIn(duel.round) || (duel.round > 1
    ? actionIn(duel.round - 1) || { kind: "unobserved", round: duel.round - 1 }
    : null);
}

// The resolver confirms a cast first, then reports each hit or effect.
// Scope evidence to this occurrence, even for repeated copies of a spell.
export function castRecipients(events, cast) {
  const recipients = new Map();
  if (cast?.kind !== "cast" || cast.source !== "client_log") return recipients;
  const start = events.indexOf(cast);
  if (start < 0) return recipients;
  if (cast.target_gid) recipients.set(cast.target_gid, []);
  for (let i = start + 1; i < events.length; i++) {
    const ev = events[i];
    if (ev.source !== "client_log" || ev.duel_id !== cast.duel_id) continue;
    if (ev.kind === "cast" || ev.kind === "pass") break;
    if (ev.round !== cast.round || ev.caster_gid !== cast.caster_gid ||
        ev.spell_name !== cast.spell_name || !ev.target_gid) continue;
    if (!["damage", "heal", "effect_added", "effect_removed", "blade_applied", "pips_changed"].includes(ev.kind)) continue;
    if (!recipients.has(ev.target_gid)) recipients.set(ev.target_gid, []);
    recipients.get(ev.target_gid).push(ev);
  }
  return recipients;
}

// A visible hand is evidence of possibilities, not a locked-in cast. Rank
// by the normal opening hit on this target, after any earlier wizard acted.
export function estimateAttack(snap, ally, choices, localIndex, target) {
  if (ally.hp <= 0 || ally.stunned || snap.duel.phase_name !== "Planning") return null;
  const action = recentAction(snap, ally.gid);
  if (action?.round === snap.duel.round) return null;
  let best = null;
  let bestDamage = -1;
  for (const choice of choices) {
    const { preview, short } = choice;
    if (short || preview.manual || preview.caster_gid !== ally.gid) continue;
    const pair = preview.pairs.find(p => p.local_index === localIndex && p.target_gid === target);
    if (!pair) continue;
    const hit = pair.ally_first ? pair.first : pair.second;
    if (hit.accuracy === 0) continue;
    if (best && !best.preview.repeat && preview.repeat) continue;
    if (!best || best.preview.repeat && !preview.repeat || hit.min > bestDamage) {
      best = choice;
      bestDamage = hit.min;
    }
  }
  return best;
}

// A missing tick is unknown, whereas a fully absorbed tick really is zero.
function tickAmount(value) {
  return Number.isFinite(value) && value >= 0 ? value : null;
}

function tickSum(values) {
  return values.includes(null) ? null : values.reduce((sum, value) => sum + value, 0);
}

export function summarizeOverTime(dots, isHeal = false) {
  if (!Array.isArray(dots)) return null;
  const effects = dots.filter(dot => dot && Boolean(dot.is_heal) === isHeal);
  if (!effects.length) return null;

  // Each pulse can consume wards, so use its resolved amount.
  const sources = effects.map(dot => {
    const ticks = new Map();
    for (const tick of Array.isArray(dot.ticks) ? dot.ticks : []) {
      if (Number.isInteger(tick?.tick) && tick.tick >= 1 && tick.tick <= 12) ticks.set(tick.tick, tick);
    }
    const duration = Number.isInteger(dot.rounds_left) && dot.rounds_left > 0 && dot.rounds_left <= 12
      ? dot.rounds_left : Math.max(0, ...ticks.keys());
    const amounts = Array.from({ length: duration || 1 }, (_, i) => {
      const amount = tickAmount(ticks.get(i + 1)?.damage);
      return i === 0 ? amount ?? tickAmount(dot.next_tick_damage) : amount;
    });
    const total = tickAmount(dot.total_remaining) ?? (duration ? tickSum(amounts) : null);
    return { dot, duration, amounts, ticks, total };
  });
  const length = Math.max(...sources.map(source => source.amounts.length));
  const rounds = Array.from({ length }, (_, i) => tickSum(sources
    .filter(source => !source.duration || i < source.duration)
    .map(source => source.amounts[i] ?? null)));
  const duration = sources.every(source => source.duration) ? length : null;
  return { sources, rounds, duration, total: tickSum(sources.map(source => source.total)) };
}

// ---- combatdb hydration ----
//
// The classic printed values above are the offline fallback.  When the Go
// server carries a mined combat database, /api/spells/lookup returns real
// client data for exact card names.  hydrateSpell merges one detail payload
// into one classic card conservatively: numbers are adopted only when the
// server-side combat input mapping is supported with high/medium confidence,
// and every merged card carries its provenance in spell.db either way.
// Dynamic spells (X-pip, per-pip, drain, over-time, complex containers) are
// never flattened into fake exact practice damage.

const HYDRATION_CONFIDENCE = new Set(["high", "medium"]);
const AOE_TARGETS = new Set(["kEnemyTeamAllAtOnce", "kEnemyTeam", "kMultiTargetEnemy"]);

function hydrationCost(cost) {
  if (!cost || typeof cost !== "object") return null;
  if (cost.x_pip) return null;
  if (cost.school_pips && Object.keys(cost.school_pips).length > 0) return null;
  if (typeof cost.regular_pips !== "number") return null;
  return cost.regular_pips;
}

// hydrateSpell returns a merged copy of spell, or null when detail is not a
// usable match.  The input spell object is never mutated.
export function hydrateSpell(spell, detail) {
  const input = detail?.forecast_input;
  if (!input || typeof input !== "object") return null;
  const row = detail.spell || {};
  const summary = detail.summary || {};
  const damage = row.damage || null;
  const tier = detail.tier || null;
  const merged = { ...spell };
  const cost = hydrationCost(row.cost);
  const confidence = input.confidence || "";
  const adopt = input.supported === true && input.type === "direct_damage" && HYDRATION_CONFIDENCE.has(confidence) &&
    typeof input.spell?.min === "number" && typeof input.spell?.max === "number" &&
    input.spell.min > 0 && input.spell.max >= input.spell.min;

  merged.db = {
    id: row.id || summary.id || "",
    source: row.source?.path || summary.source || "",
    type: input.type || "unknown",
    supported: input.supported === true,
    adopted: adopt,
    confidence,
    method: input.method || "",
    notes: Array.isArray(input.notes) ? [...input.notes] : [],
    typeName: row.type_name || "",
    target: damage?.direct?.target || "",
    accuracy: typeof row.accuracy === "number" ? row.accuracy : null,
    fusion: Boolean(detail.fusion),
  };
  if (tier && (tier.number || tier.tier_one_spell_name)) {
    merged.db.tier = {
      number: tier.number || 0,
      variant: tier.variant || "",
      nameInferred: tier.name_inferred !== false,
      tierOneSpellName: tier.tier_one_spell_name || "",
    };
  }

  if (adopt) {
    merged.low = input.spell.min;
    merged.high = input.spell.max;
    if (typeof input.spell.accuracy === "number" && input.spell.accuracy > 0) {
      merged.accuracy = input.spell.accuracy;
    }
    if (typeof input.spell.school === "string" && input.spell.school) {
      merged.school = input.spell.school;
    }
    if (cost !== null) merged.cost = cost;
    if (merged.db.target) merged.all = AOE_TARGETS.has(merged.db.target);
  }
  return merged;
}

// applyHydration folds one /api/spells/lookup results object into the shared
// spell list in place.  Object identity is preserved because practice rounds
// were built with these object references before the lookup resolved.  The
// return value counts cards that received client metadata at all; cards
// without an exact-name match are untouched and keep classic printed values.
export function applyHydration(list, results) {
  if (!results || typeof results !== "object") return 0;
  let count = 0;
  for (const spell of list) {
    const entry = results[spell.name];
    if (!entry || entry.match === "none") continue;
    const merged = hydrateSpell(spell, entry.detail);
    if (!merged) continue;
    Object.assign(spell, merged);
    count++;
  }
  return count;
}

// The Go implementation in internal/combat is the source of truth. The pure
// functions below intentionally mirror that model so the browser has a
// synchronous, same-shaped fallback while a same-origin POST is in flight (or
// when the page is being viewed away from the Go server). They are not used in
// preference to a cached engine response.
function curve(x, limit, k0, n0) {
  const intersection = k0 + n0;
  // Negative stats are linear negative boosts/vulnerabilities; they are not
  // clamped away. Positive stats use the documented curved portion only after
  // the intersection.
  if (x <= intersection) return x / 100;
  if (limit <= 0) return x / 100;
  const l100 = 100 * limit;
  if (intersection >= l100 || k0 >= l100) return limit;
  const k = k0 !== 0 ? Math.log(l100 / (l100 - k0)) / k0 : 1 / l100;
  const n = Math.log(1 - intersection / l100) + k * intersection;
  return limit - limit / Math.exp(k * x - n);
}
const transform = (spec, x) => curve(x, spec.limit, spec.k0, spec.n0);
const formatG = (value, precision = 8, forceSign = false) => {
  const rounded = Number(Number(value).toPrecision(precision));
  let text = Object.is(rounded, -0) ? "0" : String(rounded);
  if (forceSign && !text.startsWith("-")) text = `+${text}`;
  return text;
};
const compact = n => formatG(n, 4);
const clamp01 = x => (x < 0 || Number.isNaN(x) ? 0 : x > 1 ? 1 : x);
const nonnegative = x => (x < 0 || Number.isNaN(x) ? 0 : x);
const effectiveDamageSchool = spell => {
  const dmgSchool = String(spell?.damage_school || "").trim();
  return dmgSchool ? spell.damage_school : spell?.school;
};

export function defaultRules() {
  return {
    damage_curve: { limit: 2.77, k0: 276, n0: -1 },   // 2026 Darkmoor PvE: linear through 275%, 276% at 309 raw
    resist_curve: { limit: 1.25, k0: 120, n0: -20 },  // PvE 100 intersection
    global_factor: 1,
    global_school: "",
    global_percent: 0,
    global_heal_percent: 0,
    global_pierce: 0,
    global_accuracy: 0,
    scalar_pierce: 1,
    damage_limit: 0,
    truncate_each_step: true,
    // Additive internal/combat rule fields. Older engine builds ignore unknown
    // JSON members; newer builds decode them as their canonical defaults.
    rounding: { mode: "truncate", quantum: 1, each_step: true, use_single_precision: false },
    duplicate_mode: "variant",
    critical: {
      critical_level_divisor: 100,
      block_level_divisor: 100,
      critical_scalar_divisor: 3,
      block_scalar_divisor: 3,
      critical_min: 0,
      critical_max: .95,
      block_min: 0,
      block_max: .95,
    },
  };
}

export function baseRolls(low, high) {
  if (high < low) [low, high] = [high, low];
  if (low === high) return [low];
  return Array.from({ length: 5 }, (_, i) => low + (high - low) * i / 4);
}

const defaultCriticalConfig = () => ({
  critical_level_divisor: 100,
  block_level_divisor: 100,
  critical_scalar_divisor: 3,
  block_scalar_divisor: 3,
  critical_min: 0,
  critical_max: .95,
  block_min: 0,
  block_max: .95,
});
const medianClamp = (x, low, high) => x < low ? low : x > high ? high : x;
const positiveDivisor = (x, fallback) => x <= 0 || Number.isNaN(x) ? fallback : x;

function criticalDetails(caster, target, config, casterSchool, targetSchool) {
  const defaults = defaultCriticalConfig();
  const zero = !config || Object.values(config).every(value => !value);
  const cfg = { ...(zero ? defaults : config) };
  cfg.critical_level_divisor = positiveDivisor(cfg.critical_level_divisor, defaults.critical_level_divisor);
  cfg.block_level_divisor = positiveDivisor(cfg.block_level_divisor, defaults.block_level_divisor);
  cfg.critical_scalar_divisor = positiveDivisor(cfg.critical_scalar_divisor, defaults.critical_scalar_divisor);
  cfg.block_scalar_divisor = positiveDivisor(cfg.block_scalar_divisor, defaults.block_scalar_divisor);

  const c = nonnegative(schoolValue(caster.critical_by_school, casterSchool, caster.critical || 0));
  const b = nonnegative(schoolValue(target.block_by_school, targetSchool, target.block || 0));
  const attackerLevel = caster.level || 0;
  let targetLevel = target.level || 0;
  // Level zero denotes an omitted target level in the combat compatibility
  // input; use the attacker's level rather than deleting rating-based block.
  if (targetLevel <= 0) targetLevel = attackerLevel;
  const criticalLevel = clamp01(attackerLevel / cfg.critical_level_divisor);
  const blockLevel = clamp01(targetLevel / cfg.block_level_divisor);
  const scaledBlock = b / cfg.block_scalar_divisor;
  const shareDenominator = Math.max(1, c + scaledBlock);
  const baseCriticalRatio = c / shareDenominator;
  const baseBlockRatio = scaledBlock / shareDenominator;
  const baseCritical = baseCriticalRatio * criticalLevel + (caster.critical_bonus || 0) / 100;
  const baseBlock = baseBlockRatio * blockLevel + (target.block_bonus || 0) / 100;
  const criticalRoll = medianClamp(baseCritical, cfg.critical_min, cfg.critical_max);
  const blockRoll = medianClamp(baseBlock, cfg.block_min, cfg.block_max);
  const multiplierDenominator = Math.max(1, c / cfg.critical_scalar_divisor + b);
  const multiplier = 2 - b / multiplierDenominator;

  return {
    base_critical_chance: baseCritical,
    base_block_chance: baseBlock,
    critical_level_factor: criticalLevel,
    block_level_factor: blockLevel,
    critical_roll_chance: criticalRoll,
    block_chance: blockRoll,
    successful_chance: criticalRoll * (1 - blockRoll),
    multiplier,
  };
}

function normalizeRules(source = {}) {
  const roundingSource = source.rounding || {};
  const criticalSource = source.critical || {};
  const rules = {
    damage_curve: { limit: 0, k0: 0, n0: 0, ...(source.damage_curve || {}) },
    resist_curve: { limit: 0, k0: 0, n0: 0, ...(source.resist_curve || {}) },
    global_factor: source.global_factor ?? 0,
    global_school: source.global_school || "",
    global_percent: source.global_percent ?? 0,
    global_heal_percent: source.global_heal_percent ?? 0,
    global_pierce: source.global_pierce ?? 0,
    global_accuracy: source.global_accuracy ?? 0,
    scalar_pierce: source.scalar_pierce ?? 0,
    damage_limit: source.damage_limit ?? 0,
    truncate_each_step: Boolean(source.truncate_each_step),
    rounding: {
      mode: roundingSource.mode || "",
      quantum: roundingSource.quantum || 0,
      each_step: Boolean(roundingSource.each_step),
      use_single_precision: Boolean(roundingSource.use_single_precision),
    },
    duplicate_mode: source.duplicate_mode || "",
    critical: {
      critical_level_divisor: criticalSource.critical_level_divisor ?? 0,
      block_level_divisor: criticalSource.block_level_divisor ?? 0,
      critical_scalar_divisor: criticalSource.critical_scalar_divisor ?? 0,
      block_scalar_divisor: criticalSource.block_scalar_divisor ?? 0,
      critical_min: criticalSource.critical_min ?? 0,
      critical_max: criticalSource.critical_max ?? 0,
      block_min: criticalSource.block_min ?? 0,
      block_max: criticalSource.block_max ?? 0,
    },
  };
  if (rules.global_factor === 0) rules.global_factor = 1;
  if (rules.scalar_pierce === 0) rules.scalar_pierce = 1;
  if (!rules.duplicate_mode) rules.duplicate_mode = "variant";
  if (Object.values(rules.critical).every(value => !value)) {
    rules.critical = defaultCriticalConfig();
  }

  const canonicalRounding = rules.rounding.mode === "truncate" &&
    rules.rounding.quantum === 1 &&
    rules.rounding.each_step === true &&
    rules.rounding.use_single_precision === false;
  if (canonicalRounding && !rules.truncate_each_step) {
    rules.rounding.each_step = false;
  }

  const roundingZero = !rules.rounding.mode && rules.rounding.quantum === 0 &&
    !rules.rounding.each_step && !rules.rounding.use_single_precision;
  if (roundingZero) {
    rules.rounding.mode = "truncate";
    rules.rounding.quantum = 1;
    rules.rounding.each_step = rules.truncate_each_step;
  } else {
    if (!rules.rounding.mode) rules.rounding.mode = "truncate";
    if (rules.rounding.quantum === 0) rules.rounding.quantum = 1;
  }
  return rules;
}

const EFFECT_PARAM_LIMIT = 2000000;
function clampEffectParamInt(x) {
  if (x > EFFECT_PARAM_LIMIT) return EFFECT_PARAM_LIMIT;
  if (x < -EFFECT_PARAM_LIMIT) return -EFFECT_PARAM_LIMIT;
  return x | 0;
}
function binaryPercentStep(x, percent, single) {
  const orig = clampEffectParamInt(Math.trunc(x));
  let result;
  if (single) {
    const xf = Math.fround(orig);
    const pf = Math.fround(percent);
    result = Math.trunc(Math.fround(Math.fround(xf * pf) + xf));
  } else {
    result = Math.trunc(orig * percent + orig);
  }
  if (percent > 0) {
    if (orig > result) result = orig;
  } else if (percent < 0) {
    if (orig < result) result = orig;
  }
  return clampEffectParamInt(result);
}
function binaryFactorStep(x, factor, single) {
  const orig = clampEffectParamInt(Math.trunc(x));
  let result;
  if (single) {
    result = Math.trunc(Math.fround(Math.fround(orig) * Math.fround(factor)));
  } else {
    result = Math.trunc(orig * factor);
  }
  return clampEffectParamInt(result);
}
const binaryIntegerPipeline = policy =>
  policy.mode === "truncate" && policy.each_step && policy.quantum === 1;

const roundingQuantum = policy => policy.quantum === 0 ? 1 : Math.abs(policy.quantum);
const float32 = (policy, value) => policy.use_single_precision ? Math.fround(value) : value;
const roundNearestAway = value => Math.sign(value || 1) * Math.round(Math.abs(value));

function quantize(policy, value) {
  value = float32(policy, value);
  if (policy.mode === "none") return value;
  const quantum = roundingQuantum(policy);
  const scaled = value / quantum;
  switch (policy.mode) {
    case "floor": return Math.floor(scaled) * quantum;
    case "ceil": return Math.ceil(scaled) * quantum;
    case "nearest": return roundNearestAway(scaled) * quantum;
    case "truncate":
    default: return Math.trunc(scaled) * quantum;
  }
}

const stepRoundingEnabled = policy => policy.mode !== "none" && policy.each_step;
function roundStep(state) {
  state.x = stepRoundingEnabled(state.rounding)
    ? quantize(state.rounding, state.x)
    : float32(state.rounding, state.x);
}

function applyPercent(state, name, percent, note = "") {
  const before = state.x;
  percent = float32(state.rounding, percent);
  const factor = float32(state.rounding, 1 + percent);
  if (binaryIntegerPipeline(state.rounding)) {
    state.x = binaryPercentStep(state.x, percent, state.rounding.use_single_precision);
  } else {
    state.x = float32(state.rounding, state.x) * factor;
    roundStep(state);
  }
  const step = { name, before, after: state.x };
  // The combat wire type uses omitempty for Factor/Add. Preserve that shape:
  // a mathematically meaningful zero factor is still absent from the JSON
  // representation, and the adapter recognizes the resulting zeroed damage.
  if (factor !== 0) step.factor = factor;
  if (note) step.note = note;
  state.steps.push(step);
}

function apply(state, name, factor, note = "") {
  applyPercent(state, name, factor - 1, note);
}

function applyFactor(state, name, factor, note = "") {
  const before = state.x;
  factor = float32(state.rounding, factor);
  if (binaryIntegerPipeline(state.rounding)) {
    state.x = binaryFactorStep(state.x, factor, state.rounding.use_single_precision);
  } else {
    state.x = float32(state.rounding, state.x) * factor;
    roundStep(state);
  }
  const step = { name, before, after: state.x };
  if (factor !== 0) step.factor = factor;
  if (note) step.note = note;
  state.steps.push(step);
}

function add(state, name, amount, note = "") {
  const before = state.x;
  amount = float32(state.rounding, amount);
  state.x = float32(state.rounding, state.x) + amount;
  roundStep(state);
  const step = { name, before, after: state.x };
  if (amount !== 0) step.add = amount;
  if (note) step.note = note;
  state.steps.push(step);
}

function clampMinZero(state) {
  if (state.x >= 0) return;
  const before = state.x;
  state.x = 0;
  state.steps.push({ name: "non-negative damage clamp", before, after: state.x });
}

const ordered = (effects, reverse) => (effects || [])
  .map((effect, index) => ({ effect, index }))
  .sort((a, b) => {
    const orderA = a.effect.order || 0;
    const orderB = b.effect.order || 0;
    if (orderA !== orderB) return reverse ? orderB - orderA : orderA - orderB;
    return reverse ? b.index - a.index : a.index - b.index;
  })
  .map(({ effect }) => effect);

const sameSchool = (a, b) =>
  String(a || "").trim().toLowerCase() === String(b || "").trim().toLowerCase();
const matches = (effect, school) => {
  const effectSchool = String(effect.school || "").trim();
  return !effectSchool || sameSchool(effectSchool, school);
};

function schoolValue(values, school, fallback) {
  if (!values || Object.keys(values).length === 0) return fallback;
  if (Object.hasOwn(values, school)) return values[school];
  for (const [key, value] of Object.entries(values)) {
    if (sameSchool(key, school)) return value;
  }
  return 0;
}

function effectIdentity(effect) {
  if (effect.variant) return `${effect.kind || ""}|variant|${effect.variant}`;
  return [
    effect.kind || "", effect.name || "", effect.school || "",
    formatG(effect.amount || 0, 12), effect.convert_to || "",
  ].join("|");
}

function legacyEffectKey(effect) {
  return [
    effect.name || "", effect.kind || "", formatG(effect.amount || 0, 4), effect.variant || "",
  ].join("|");
}

const duplicateKey = (effect, rules) =>
  rules.duplicate_mode === "legacy" ? legacyEffectKey(effect) : effectIdentity(effect);

function effectName(effect, fallback) {
  if (effect.name) return effect.name;
  if (effect.kind === "prism" && effect.convert_to) {
    return `${fallback} ${effect.school || ""}->${effect.convert_to}`;
  }
  return `${fallback} ${formatG(effect.amount || 0, 4, true)}%`;
}

function spendPierce(ledger, budget, layer, name, available) {
  let used = 0;
  if (available > 0 && budget.value > 0) used = Math.min(budget.value, available);
  budget.value -= used;
  const remaining = available - used;
  ledger.allocations.push({ name, layer, available, used, remaining });
  return used;
}

const cloneSteps = steps => (steps || []).map(step => ({ ...step }));
const cloneLedger = ledger => ({
  ...ledger,
  allocations: (ledger.allocations || []).map(allocation => ({ ...allocation })),
});

function effectiveAccuracyChance(spell, caster, rules) {
  let total = (spell.accuracy || 0) +
    schoolValue(caster.accuracy_by_school, spell.school, caster.accuracy || 0) +
    (caster.aura_accuracy || 0) +
    (rules.global_accuracy || 0);
  let school = effectiveDamageSchool(spell);
  const suppressDuplicates = rules.duplicate_mode !== "none";
  const used = new Set();
  for (const effect of ordered(caster.effects, false)) {
    const key = duplicateKey(effect, rules);
    if (suppressDuplicates && used.has(key)) continue;
    if (effect.kind === "prism") {
      if (effect.convert_to && matches(effect, school)) {
        if (suppressDuplicates) used.add(key);
        school = effect.convert_to;
      }
    } else if (effect.kind === "accuracy_charm") {
      if (matches(effect, school) && (effect.amount || 0) !== 0) {
        if (suppressDuplicates) used.add(key);
        total += effect.amount || 0;
      }
    }
  }
  return clamp01(total / 100);
}

function directDamage(roll, spell, caster, target, rules) {
  const policy = rules.rounding;
  const cardSchool = spell.school;
  let school = effectiveDamageSchool(spell);
  const ignoreAbsorb = spell.type === "drain";
  const state = { x: float32(policy, roll), steps: [], rounding: policy };
  const enchant = spell.enchant || 0;
  if (enchant !== 0) {
    add(state, "base + enchant", enchant, "enchant flat damage is part of base damage before gear percent");
  } else {
    roundStep(state);
  }

  const casterDamage = schoolValue(caster.damage_by_school, cardSchool, caster.damage || 0);
  const damagePercent = transform(rules.damage_curve, casterDamage) * 100;
  applyFactor(state, "caster gear damage percent", 1 + damagePercent / 100,
    `raw ${formatG(casterDamage)}% -> effective ${formatG(damagePercent)}%`);
  const flatDamage = schoolValue(caster.flat_damage_by_school, cardSchool, caster.flat_damage || 0);
  if (flatDamage !== 0) {
    add(state, "caster flat damage", flatDamage,
      "flat damage is added after gear percent and before auras/charms");
  }
  if (caster.aura) applyPercent(state, "caster aura", caster.aura / 100, "outgoing aura");

  let charmPierce = 0;
  const suppressDuplicates = rules.duplicate_mode !== "none";
  let used = suppressDuplicates ? new Set() : null;
  for (const effect of ordered(caster.effects, false)) {
    const key = duplicateKey(effect, rules);
    if (suppressDuplicates && used.has(key)) continue;
    if (effect.kind === "prism") {
      if (!effect.convert_to || !matches(effect, school)) continue;
      if (suppressDuplicates) used.add(key);
      const oldSchool = school;
      school = effect.convert_to;
      state.steps.push({
        name: effectName(effect, "prism"), before: state.x, after: state.x,
        note: `caster prism converts subsequent charms/global/target matching from ${oldSchool} to ${school}`,
      });
    } else if (effect.kind === "charm") {
      if (!matches(effect, school)) continue;
      if (suppressDuplicates) used.add(key);
      const kind = (effect.amount || 0) < 0 ? "weakness" : "charm";
      applyPercent(state, effectName(effect, kind), (effect.amount || 0) / 100,
        `caster charm matched ${school} damage school`);
      clampMinZero(state);
    } else if (effect.kind === "pierce_charm") {
      if (!matches(effect, school) || (effect.amount || 0) === 0) continue;
      if (suppressDuplicates) used.add(key);
      charmPierce += effect.amount || 0;
      state.steps.push({
        name: effectName(effect, "pierce charm"), before: state.x, after: state.x,
        note: `adds ${formatG(effect.amount || 0)}% pierce matching ${school}`,
      });
    }
  }
  if (rules.global_percent && (!String(rules.global_school || "").trim() || sameSchool(rules.global_school, school))) {
    applyPercent(state, "global effect", rules.global_percent / 100, `battlefield/global bubble matched ${school}`);
  }
  if (rules.global_factor !== 1) {
    applyFactor(state, "global effect", rules.global_factor, "battlefield/global scalar");
  }

  const rawPierce = schoolValue(caster.pierce_by_school, cardSchool, caster.pierce || 0) +
    (caster.aura_pierce || 0) + charmPierce + (rules.global_pierce || 0);
  const budget = { value: Math.max(0, rawPierce * rules.scalar_pierce) };
  const ledger = { start: budget.value, aura: 0, wards: 0, resist: 0, unused: 0, allocations: [] };

  const targetAura = target.aura_resist || 0;
  const auraReduction = Math.max(0, targetAura);
  const auraUsed = spendPierce(ledger, budget, "aura", "target aura", auraReduction);
  ledger.aura += auraUsed;
  const auraRemaining = targetAura - auraUsed;
  if (auraRemaining !== 0) {
    const note = targetAura < 0
      ? "negative incoming aura is a boost and does not consume pierce"
      : `${formatG(auraUsed)}% pierced; positive protection is reduced before resist`;
    applyPercent(state, "target aura", -auraRemaining / 100, note);
  }

  used = suppressDuplicates ? new Set() : null;
  for (const effect of ordered(target.effects, true)) {
    if (effect.over_time_only) continue;
    const key = duplicateKey(effect, rules);
    if (effect.kind === "prism") {
      if (suppressDuplicates && used.has(key)) continue;
      if (!effect.convert_to || !matches(effect, school)) continue;
      if (suppressDuplicates) used.add(key);
      const oldSchool = school;
      school = effect.convert_to;
      state.steps.push({
        name: effectName(effect, "prism"), before: state.x, after: state.x,
        note: `prism converts subsequent target-side matching from ${oldSchool} to ${school}`,
      });
    } else if (effect.kind === "ward") {
      if (suppressDuplicates && used.has(key)) continue;
      if (!matches(effect, school) || (effect.amount || 0) === 0) continue;
      if (suppressDuplicates) used.add(key);
      const amount = effect.amount || 0;
      if (amount > 0) {
        applyPercent(state, effectName(effect, "trap"), amount / 100, `target trap matched ${school}`);
      } else {
        let reduction = -amount;
        const name = effectName(effect, "shield");
        const wardUsed = spendPierce(ledger, budget, "ward", name, reduction);
        ledger.wards += wardUsed;
        reduction -= wardUsed;
        applyPercent(state, name, -reduction / 100,
          `${formatG(wardUsed)}% pierced; target shield matched ${school}`);
        clampMinZero(state);
      }
    } else if (effect.kind === "absorb") {
      const amount = effect.amount || 0;
      if (ignoreAbsorb || amount <= 0 || !matches(effect, school) || state.x <= 0) continue;
      const absorbed = Math.min(state.x, amount);
      add(state, effectName(effect, "absorb"), -absorbed,
        "target absorb ward in LIFO stack reduces damage before flat/percent resist");
      clampMinZero(state);
      if (state.x <= 0) break;
    }
  }

  const scalarAbsorb = Math.max(0, target.absorb || 0);
  if (!ignoreAbsorb && scalarAbsorb > 0 && state.x > 0) {
    const absorbed = Math.min(state.x, scalarAbsorb);
    add(state, "absorb", -absorbed, "target absorb pool reduces damage before flat/percent resist");
    clampMinZero(state);
  }

  const flatResist = schoolValue(target.flat_resist_by_school, school, target.flat_resist || 0);
  if (flatResist !== 0) {
    add(state, "target flat resist", -flatResist,
      `after wards in ${school} school, before percent resist; pierce does not affect flat resist`);
  }
  clampMinZero(state);

  const rawResist = schoolValue(target.resist_by_school, school, target.resist || 0);
  const positiveResist = Math.max(0, rawResist);
  const resistUsed = spendPierce(ledger, budget, "resist", "target percent resist", positiveResist);
  ledger.resist += resistUsed;
  ledger.unused = Math.max(0, budget.value);
  const resistStat = rawResist - resistUsed;
  const effectiveResist = transform(rules.resist_curve, resistStat) * 100;
  if (effectiveResist !== 0) {
    applyPercent(state, "target gear resist percent", -effectiveResist / 100,
      `raw ${formatG(rawResist)} - pierce ${formatG(resistUsed)} -> stat ${formatG(resistStat)}%, effective ${formatG(effectiveResist)}%`);
  }
  clampMinZero(state);

  if (rules.damage_limit > 0 && state.x > rules.damage_limit) {
    const before = state.x;
    state.x = rules.damage_limit;
    state.steps.push({ name: "damage limit", before, after: state.x });
  }
  return { damage: state.x, steps: state.steps, ledger, finalSchool: school };
}

function finishBranch(raw, steps, multiplier, critical, policy) {
  const branchSteps = cloneSteps(steps);
  let x = float32(policy, raw);
  if (critical) {
    const before = x;
    multiplier = float32(policy, multiplier);
    if (binaryIntegerPipeline(policy)) {
      x = binaryFactorStep(x, multiplier, policy.use_single_precision);
    } else {
      x *= multiplier;
      x = stepRoundingEnabled(policy) ? quantize(policy, x) : float32(policy, x);
    }
    branchSteps.push({
      name: "critical hit", factor: multiplier, before, after: x,
      note: "critical is last in the direct-damage pipeline",
    });
  }
  const final = quantize(policy, x);
  if (final !== x) {
    branchSteps.push({ name: "final rounding", before: x, after: final, note: policy.mode });
  }
  return { damage: final, steps: branchSteps };
}

// forecastCombat evaluates the same direct-damage algorithm and snake_case
// result shape as combat.ForecastDirect. It is exported for tests and for the
// transient offline fallback; arena.js still treats POST /api/forecast as canonical.
export function forecastCombat(request) {
  const { spell, caster, target } = request;
  const rules = normalizeRules(request.rules);
  const rolls = baseRolls(spell.min, spell.max);
  const accuracy = effectiveAccuracyChance(spell, caster, rules);
  const rawDmg = schoolValue(caster.damage_by_school, spell.school, caster.damage || 0);

  let finalSchool = effectiveDamageSchool(spell);
  let firstLedger = { start: 0, aura: 0, wards: 0, resist: 0, unused: 0, allocations: [] };
  let effectiveResist = 0;
  const base = rolls.map((roll, index) => {
    const hit = directDamage(roll, spell, caster, target, rules);
    if (index === 0) {
      firstLedger = cloneLedger(hit.ledger);
      finalSchool = hit.finalSchool;
      const rawResist = schoolValue(target.resist_by_school, hit.finalSchool, target.resist || 0);
      effectiveResist = transform(rules.resist_curve, rawResist - hit.ledger.resist) * 100;
    }
    return hit;
  });

  const critical = criticalDetails(caster, target, rules.critical, spell.school, finalSchool);
  if (spell.no_crit) {
    critical.critical_roll_chance = 0;
    critical.successful_chance = 0;
    critical.multiplier = 1;
  }
  const criticalSuccess = clamp01(critical.successful_chance);
  let rollProbability = 1;
  if (rolls.length > 0) rollProbability = 1 / rolls.length;
  const normalProbability = (1 - criticalSuccess) * rollProbability;
  const criticalProbability = criticalSuccess * rollProbability;

  const result = {
    rolls,
    branches: [],
    normal_min: 0,
    normal_max: 0,
    crit_min: 0,
    crit_max: 0,
    accuracy: accuracy * 100,
    accuracy_chance: accuracy,
    critical_chance: criticalSuccess,
    critical_roll_chance: critical.critical_roll_chance,
    block_chance: critical.block_chance,
    critical_multiplier: critical.multiplier,
    expected_damage: 0,
    kill_probability: 0,
    kill_on_hit_probability: 0,
    effective_damage: transform(rules.damage_curve, rawDmg) * 100,
    effective_resist: effectiveResist,
    final_school: finalSchool,
    pierce: firstLedger,
    spell_type: "direct_damage",
    confidence: "documented plus client-resolver approximation; ordering, stat curves, pierce, and critical structure validated, exact rounding and PvP/accuracy parameters uncertain",
    notes: [
      "outgoing percent gear precedes flat damage; incoming flat resist precedes percent resist",
      "caster charms and prism blades are oldest-first; target wards/prisms/absorbs are newest-first",
      "prisms alter school only for subsequently checked effects; card school governs gear damage/flat/pierce/accuracy/crit",
      "pierce consumes positive target aura, shields, then positive raw resist; absorbs and flat resist are unpierceable",
    ],
  };
  if (spell.no_crit) result.notes.push("kDamageNoCrit: critical roll disabled for this spell");
  if (spell.type === "drain") result.notes.push("drains ignore damage absorb shields");

  let normalMin = Infinity, normalMax = -Infinity, critMin = Infinity, critMax = -Infinity;
  const appendBranch = (hit, isCritical, probability, roll) => {
    const finished = finishBranch(hit.damage, hit.steps, critical.multiplier, isCritical, rules.rounding);
    const damage = finished.damage;
    const hp = target.hp || 0;
    const branch = {
      roll,
      damage,
      critical: isCritical,
      probability,
      ko: damage > 0 && hp > 0 && damage >= hp,
      steps: finished.steps,
      pierce: cloneLedger(hit.ledger),
      final_school: hit.finalSchool,
    };
    result.branches.push(branch);
    const unconditional = accuracy * probability;
    result.expected_damage += unconditional * damage;
    if (branch.ko) {
      result.kill_probability += unconditional;
      result.kill_on_hit_probability += probability;
    }
    if (isCritical) {
      if (damage < critMin) critMin = damage;
      if (damage > critMax) critMax = damage;
    } else {
      if (damage < normalMin) normalMin = damage;
      if (damage > normalMax) normalMax = damage;
    }
  };

  base.forEach((hit, index) => {
    appendBranch(hit, false, normalProbability, rolls[index]);
    appendBranch(hit, true, criticalProbability, rolls[index]);
  });

  if (rolls.length === 0) {
    normalMin = 0;
    normalMax = 0;
    critMin = 0;
    critMax = 0;
  }
  result.normal_min = normalMin;
  result.normal_max = normalMax;
  result.crit_min = critMin;
  result.crit_max = critMax;
  return result;
}

// The original practice scenario carries only a legacy critical multiplier on
// each enemy, not critical rating/blocking inputs. internal/combat derives the
// multiplier from rating and block, so choose an equivalent pair. A level-zero
// practice caster keeps the probability at zero instead of inventing critical
// odds that the scenario never contained; the critical damage branch remains
// visible exactly as it was before engine integration.
function legacyCriticalRatings(multiplier) {
  const m = Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 2;
  if (m <= 1) return { critical: 0, block: 1 };
  if (m >= 2) return { critical: 0, block: 0 };
  const critical = 300;
  return { critical, block: critical * (2 - m) / (3 * (m - 1)) };
}

// combatRequest converts one editable practice scenario into the exact JSON
// envelope consumed by POST /api/forecast. Nested field names intentionally use
// internal/combat's snake_case JSON tags.
export function combatRequest(spell, wizard, enemy) {
  const casterEffects = [];
  if (wizard.blade) {
    casterEffects.push({ name: "Fireblade", kind: "charm", amount: wizard.blade, school: "Fire", order: 1 });
  }
  if (wizard.weakness) {
    casterEffects.push({ name: "Weakness", kind: "charm", amount: -wizard.weakness, order: 2 });
  }

  const targetEffects = [];
  if (enemy.shield) {
    targetEffects.push({ name: "Shield", kind: "ward", amount: -enemy.shield, order: 1 });
  }
  if (enemy.trap) {
    targetEffects.push({ name: "Trap", kind: "ward", amount: enemy.trap, order: 2 });
  }

  const ratings = legacyCriticalRatings(enemy.crit);
  return {
    spell: {
      name: spell.name,
      school: spell.school,
      min: spell.low,
      max: spell.high,
      accuracy: spell.accuracy,
      enchant: wizard.enchant || 0,
    },
    caster: {
      level: 0,
      school: wizard.school,
      damage: wizard.damage || 0,
      flat_damage: 0,
      pierce: wizard.pierce || 0,
      accuracy: wizard.accuracy || 0,
      critical: ratings.critical,
      critical_bonus: 0,
      effects: casterEffects,
      aura: 0,
    },
    target: {
      hp: enemy.hp,
      level: 0,
      resist: enemy.resist?.[spell.school] ?? 0,
      resist_by_school: { ...(enemy.resist || {}) },
      flat_resist: 0,
      block: ratings.block,
      block_bonus: 0,
      effects: targetEffects,
      aura_resist: 0,
    },
    rules: defaultRules(),
  };
}

// Conditional on both attacks landing. A lethal opener ends the sequence,
// even when the second wizard selected a card first.
export function partyOutcomes(hits, hp) {
  if (!hits?.length || !(hp > 0)) return [];
  let rows = [{ min: 0, max: 0, crits: [] }];
  for (const hit of hits) {
    rows = rows.flatMap(row => {
      if (row.min >= hp) return [row];
      const variants = [];
      if (hit.critical_chance < 1) variants.push({ min: row.min + hit.min, max: row.max + hit.max, crits: [...row.crits, false] });
      if (hit.critical_chance > 0) variants.push({ min: row.min + hit.crit_min, max: row.max + hit.crit_max, crits: [...row.crits, true] });
      return variants;
    });
  }
  return rows.map(row => ({
    ...row, hpMin: Math.max(0, hp - row.max), hpMax: Math.max(0, hp - row.min),
    ko: row.min >= hp, possible: row.max >= hp,
  }));
}

export function pairOutcomes(pair, hp) {
  if (!pair || !(hp > 0)) return [];
  return partyOutcomes([pair.first, pair.second], hp).map(row => ({
    ...row, firstCrit: row.crits[0], secondCrit: !!row.crits[1], alone: row.crits.length === 1,
  }));
}

// Keep a local pin tied to the same card copy across hand reordering.
// The server only sends alternatives that change a later wizard's hit.
export function plannedBlade(snap, player, pin) {
  if (!pin || snap.duel.round !== pin.round || snap.duel.phase_name !== "Planning") return null;
  const matches = (player.hand || []).map((card, index) => ({ card, index }))
    .filter(({ card }) => card.template_id === pin.template && (card.enchant_id || 0) === pin.enchant);
  const selected = matches[pin.copy];
  if (!selected || selected.card.cloaked) return null;
  const option = snap.blade_options?.find(b => b.hand_index === selected.index);
  if (!option) return null;
  const target = option.target || "caster";
  let previews = option.previews;
  if (!option.team && target === "caster") {
    previews = previews.filter(p => String(p.caster_gid) === pin.recipient);
  } else if (!option.team) {
    // A single-target ward changes one row of an AoE. Keep the full
    // original math for all the other targets, including repeat estimates.
    previews = previews.flatMap(p => {
      const base = p.repeat
        ? snap.ally_previews?.find(b => b.repeat && b.caster_gid === p.caster_gid)
        : snap.ally_predictions?.[p.caster_gid]?.[p.hand_index];
      const selected = p.targets.find(t => String(t.gid) === pin.recipient);
      const before = base?.targets?.find(t => t.gid === selected?.gid);
      if (!before || !forecastChanged(before, selected)) return [];
      const targets = base.targets.map(t => t.gid === selected.gid ? selected : t);
      return [{ ...p, targets }];
    });
  }
  return { name: selected.card.name, team: option.team, target, previews };
}

export function forecastChanged(a, b) {
  return ["min", "max", "crit_min", "crit_max", "critical_chance", "accuracy", "final_school"]
    .some(key => a[key] !== b[key]);
}

export function projectedAttack(blade, gid, index, repeat = false) {
  return blade?.previews.find(p => p.caster_gid === gid && p.hand_index === index && p.repeat === repeat);
}

// stableKey recursively sorts object keys. It makes cache identity depend on
// the complete forecast input rather than object construction order.
export function stableKey(value) {
  if (Array.isArray(value)) return `[${value.map(stableKey).join(",")}]`;
  if (value && typeof value === "object") {
    return `{${Object.keys(value).sort().map(key =>
      `${JSON.stringify(key)}:${stableKey(value[key])}`).join(",")}}`;
  }
  return JSON.stringify(value);
}

export function forecastKey(request) {
  return stableKey(request);
}

export function isEngineForecast(value) {
  return Boolean(value &&
    Array.isArray(value.rolls) && value.rolls.length > 0 &&
    Array.isArray(value.branches) &&
    typeof value.normal_min === "number" &&
    typeof value.normal_max === "number" &&
    typeof value.crit_min === "number" &&
    typeof value.crit_max === "number" &&
    typeof value.accuracy === "number" &&
    typeof value.critical_chance === "number" &&
    typeof value.critical_multiplier === "number" &&
    typeof value.kill_probability === "number" &&
    typeof value.kill_on_hit_probability === "number" &&
    value.pierce && typeof value.pierce.start === "number");
}

const sortByRoll = branches => [...branches].sort((a, b) => a.roll - b.roll);
const normalBranches = forecast => sortByRoll((forecast.branches || []).filter(branch => !branch.critical));
const criticalBranches = forecast => sortByRoll((forecast.branches || []).filter(branch => branch.critical));
const remaining = (hp, [low, high]) => [Math.max(0, hp - high), Math.max(0, hp - low)];
const titleCase = name => name ? name.charAt(0).toUpperCase() + name.slice(1) : name;

function adaptedSteps(engine) {
  const low = normalBranches(engine)[0];
  const high = normalBranches(engine).at(-1);
  const highSteps = high?.steps || [];
  let highCursor = 0;
  return (low?.steps || []).flatMap(step => {
    if (step.name === "base + enchant") return [];
    // Conditional clamp/rounding entries can be present for the low roll but
    // absent for the high roll. Align by ordered step identity rather than a
    // brittle fixed index while preserving repeated effect names in sequence.
    let counterpartIndex = highSteps.findIndex((candidate, index) =>
      index >= highCursor && candidate.name === step.name);
    const counterpart = counterpartIndex >= 0 ? highSteps[counterpartIndex] : undefined;
    if (counterpartIndex >= 0) highCursor = counterpartIndex + 1;
    let percent = 0;
    if (typeof step.factor === "number") percent = (step.factor - 1) * 100;
    else if (!step.add && step.before > 0 && step.after === 0) percent = -100;
    return [{
      name: titleCase(step.name || "Modifier"),
      percent,
      add: step.add || 0,
      note: step.note || "",
      range: [step.after ?? step.before ?? 0, counterpart?.after ?? step.after ?? step.before ?? 0],
    }];
  });
}

// adaptEngineForecast adds the small amount of practice-scenario context (pip
// shortage, target HP, legacy field names) that the canonical engine response
// does not know about. All combat numbers and probabilities come from the
// supplied engine-shaped forecast.
export function adaptEngineForecast(engine, spell, wizard, enemy, source = "engine") {
  const normal = [engine.normal_min, engine.normal_max];
  const criticalRange = [engine.crit_min, engine.crit_max];
  const normals = normalBranches(engine);
  const criticals = criticalBranches(engine);
  const rollCount = engine.rolls.length;
  const kills = normals.filter(branch => branch.ko).length;
  const critKills = criticals.filter(branch => branch.ko).length;
  const pierceLedger = { start: 0, aura: 0, wards: 0, resist: 0, unused: 0, ...(engine.pierce || {}) };
  const finalSchool = engine.final_school || spell.school;
  const resist = enemy.resist?.[finalSchool] ?? 0;
  const fiveRollKillProbability = kills / rollCount;

  return {
    source,
    engine,
    steps: adaptedSteps(engine),
    branches: engine.branches || [],
    normal,
    critical: criticalRange,
    remaining: remaining(enemy.hp, normal),
    critRemaining: remaining(enemy.hp, criticalRange),
    resist,
    finalSchool,
    effectiveResist: resist - pierceLedger.resist,
    curvedResist: engine.effective_resist || 0,
    effectiveDamage: engine.effective_damage || 0,
    effectiveShield: Math.max(0, (enemy.shield || 0) - pierceLedger.wards),
    shieldPierce: pierceLedger.wards,
    resistPierce: pierceLedger.resist,
    pierceLedger,
    rolls: rollCount,
    kills,
    critKills,
    fiveRollKillProbability,
    killChanceOnHit: fiveRollKillProbability,
    critKillChanceOnHit: critKills / rollCount,
    lethalChanceOnHit: engine.kill_on_hit_probability || 0,
    accuracyAdjustedKillChance: engine.kill_probability || 0,
    accuracyAdjustedLethalChance: engine.kill_probability || 0,
    normalAccuracyAdjustedKillChance: fiveRollKillProbability * (engine.accuracy || 0) / 100,
    rollValues: [...engine.rolls],
    accuracy: engine.accuracy || 0,
    criticalChance: engine.critical_chance || 0,
    criticalRollChance: engine.critical_roll_chance || 0,
    blockChance: engine.block_chance || 0,
    criticalMultiplier: engine.critical_multiplier || 2,
    expectedDamage: engine.expected_damage || 0,
    confidence: engine.confidence || "unknown",
    spellType: engine.spell_type || "",
    evidenceTier: engine.evidence_tier || "",
    heal: engine.heal || null,
    drain: engine.drain || null,
    overTime: engine.over_time || null,
    multiHit: engine.multi_hit || null,
    notes: engine.notes || [],
    missing: Math.max(0, spell.cost - pipValue(wizard, spell)),
  };
}

// Synchronous local fallback. It evaluates the mirrored combat model and returns
// the same view shape as an adapted POST /api/forecast response.
export function forecast(spell, wizard, enemy) {
  const request = combatRequest(spell, wizard, enemy);
  return adaptEngineForecast(forecastCombat(request), spell, wizard, enemy, "local");
}
