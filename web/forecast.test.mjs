import assert from "node:assert/strict";
import test from "node:test";
import {
  applyHydration, combatRequest, forecast, forecastCombat, forecastKey, hydrateSpell, pipValue, spells,
  plannedBlade, projectedAttack,
} from "./forecast.js";

test("blade preview follows the pinned copy, recipient, attack slot and round", () => {
  const gid = 9007199254740993n;
  const player = { hand: [{ template_id: 8 }, { template_id: 8, enchant_id: 5 }] };
  const pin = { round: 3, template: 8, enchant: 5, copy: 0, recipient: String(gid) };
  const hit = { caster_gid: gid, hand_index: 1, repeat: false };
  const other = { ...hit, caster_gid: gid - 1n };
  const option = { hand_index: 1, previews: [hit, other] };
  const snap = { duel: { round: 3, phase_name: "Planning" }, blade_options: [option] };
  const b = plannedBlade(snap, player, pin);
  assert.deepEqual(b.previews, [hit]);
  assert.equal(projectedAttack(b, gid, 1), hit);
  assert.equal(projectedAttack(b, gid, 0), undefined);
  assert.equal(projectedAttack(b, gid, 1, true), undefined);
  player.hand.reverse();
  assert.equal(plannedBlade(snap, player, pin), null);
  option.hand_index = 0;
  option.team = true;
  assert.deepEqual(plannedBlade(snap, player, pin).previews, [hit, other]);
  snap.duel.phase_name = "Execution";
  assert.equal(plannedBlade(snap, player, pin), null);
  snap.duel = { round: 4, phase_name: "Planning" };
  assert.equal(plannedBlade(snap, player, pin), null);
});

const wizard = {
  school: "Fire", normal: 3, power: 2, damage: 32, pierce: 10, accuracy: 15,
  blade: 45, weakness: 20, enchant: 0,
};
const target = { hp: 690, shield: 50, resist: {}, trap: 0, crit: 1.65 };
const card = id => spells.find(spell => spell.id === id);
const near = (actual, expected, tolerance = 1e-9) =>
  assert.ok(Math.abs(actual - expected) <= tolerance, `${actual} != ${expected}`);

test("round 3 Helephant: shielded and unshielded targets have different outcomes", () => {
  const hit = forecast(card("helephant"), wizard, target);
  assert.deepEqual(hit.normal, [573, 646]);
  assert.deepEqual(hit.critical, [945, 1065]);
  assert.deepEqual(hit.remaining, [44, 117]);
  assert.equal(hit.kills, 0);
  assert.equal(hit.accuracy, 90);

  const second = forecast(card("helephant"), wizard, { ...target, hp: 395, shield: 0 });
  assert.deepEqual(second.normal, [956, 1078]);
  assert.equal(second.kills, 5);
  assert.equal(second.lethalChanceOnHit, 1);
  near(second.accuracyAdjustedLethalChance, .9);
});

test("pierce cannot be spent twice, and negative resistance is an incoming boost", () => {
  const defense = { ...target, shield: 7, resist: { Fire: 20 } };
  const hit = forecast(card("fire-cat"), wizard, defense);
  assert.equal(hit.effectiveShield, 0);
  assert.equal(hit.effectiveResist, 17);
  assert.deepEqual(hit.pierceLedger, {
    start: 10, aura: 0, wards: 7, resist: 3, unused: 0,
    allocations: [
      { name: "target aura", layer: "aura", available: 0, used: 0, remaining: 0 },
      { name: "Shield", layer: "ward", available: 7, used: 7, remaining: 0 },
      { name: "target percent resist", layer: "resist", available: 20, used: 3, remaining: 17 },
    ],
  });
  assert.deepEqual(hit.normal, [100, 151]);

  // The canonical combat curve keeps negative resistance linear and negative,
  // so it increases damage instead of being clamped away by the practice UI.
  const boosted = forecast(card("centaur"), wizard, { ...target, shield: 0, resist: { Life: -20 } });
  assert.equal(boosted.resist, -20);
  assert.equal(boosted.effectiveResist, -20);
  assert.equal(boosted.curvedResist, -20);
  assert.deepEqual(boosted.normal, [651, 753]);
  assert.equal(boosted.kills, 3);
  near(boosted.lethalChanceOnHit, .6);
});

test("off-school spells count single pips, skip Fireblade and retain Weakness", () => {
  assert.equal(pipValue(wizard, card("helephant")), 7);
  assert.equal(pipValue(wizard, card("centaur")), 5);
  assert.equal(forecast(card("centaur"), wizard, target).missing, 1);
  const storm = forecast(card("storm-shark"), wizard, target);
  assert.deepEqual(storm.normal, [237, 275]);
});

test("KO rolls use five discrete base rolls, not every integer", () => {
  const caster = { ...wizard, damage: 0, blade: 0, weakness: 0, enchant: 25 };
  const hit = forecast(card("fire-cat"), caster, { ...target, hp: 140, shield: 0 });
  assert.deepEqual(hit.normal, [105, 145]);
  assert.equal(hit.rolls, 5);
  assert.equal(hit.kills, 1);
  assert.deepEqual(hit.rollValues, [80, 90, 100, 110, 120]);
  assert.deepEqual(hit.remaining, [0, 35]);
  assert.equal(hit.fiveRollKillProbability, .2);
  assert.equal(hit.lethalChanceOnHit, .2);
  near(hit.accuracyAdjustedLethalChance, .18);
});

test("practice requests use the internal/combat snake_case JSON envelope", () => {
  const request = combatRequest(card("fire-cat"), wizard, { ...target, resist: { Fire: 20 } });
  assert.equal(request.spell.min, 80);
  assert.equal(request.spell.max, 120);
  assert.equal(request.spell.enchant, 0);
  assert.equal(request.caster.flat_damage, 0);
  assert.equal(request.target.flat_resist, 0);
  assert.equal(request.target.aura_resist, 0);
  assert.equal(request.target.resist, 20);
  assert.deepEqual(request.target.resist_by_school, { Fire: 20 });
  assert.equal(request.rules.truncate_each_step, true);
  assert.equal(request.rules.rounding.mode, "truncate");
  assert.equal(request.rules.rounding.each_step, true);
  assert.equal(request.rules.duplicate_mode, "variant");
  assert.equal(request.rules.damage_curve.limit, 2.77);
  assert.equal(request.caster.effects[0].kind, "charm");
  assert.equal(request.target.effects[0].kind, "ward");
  assert.equal(Object.hasOwn(request.caster, "flatDamage"), false);
  assert.equal(Object.hasOwn(request.rules, "damageCurve"), false);
});

test("the mirrored combat model produces ten weighted branches and a pierce ledger", () => {
  const request = combatRequest(card("helephant"), wizard, target);
  const engine = forecastCombat(request);
  assert.equal(engine.rolls.length, 5);
  assert.equal(engine.branches.length, 10);
  near(engine.branches.reduce((sum, branch) => sum + branch.probability, 0), 1);
  const { allocations, ...pierceTotals } = engine.pierce;
  assert.deepEqual(pierceTotals, { start: 10, aura: 0, wards: 10, resist: 0, unused: 0 });
  assert.equal(allocations.length, 3);
  assert.deepEqual(engine.pierce.allocations.map(entry => entry.layer), ["aura", "ward", "resist"]);
  assert.equal(engine.confidence,
    "documented plus client-resolver approximation; ordering, stat curves, pierce, and critical structure validated, exact rounding and PvP/accuracy parameters uncertain");
  assert.equal(engine.final_school, "Fire");
  assert.equal(engine.critical_chance, 0);
  assert.equal(engine.critical_multiplier, 1.65);
  assert.ok(engine.branches.every(branch => Array.isArray(branch.steps) && branch.steps.length > 0));
});

test("forecast cache keys are stable across object construction order", () => {
  const request = combatRequest(card("helephant"), wizard, target);
  const reordered = {
    rules: request.rules,
    target: request.target,
    caster: request.caster,
    spell: request.spell,
  };
  assert.equal(forecastKey(request), forecastKey(reordered));
  const changed = {
    ...request,
    target: { ...request.target, hp: request.target.hp + 1 },
  };
  assert.notEqual(forecastKey(request), forecastKey(changed));
});

// ---- combatdb hydration ----
// Fixtures mirror the server's /api/spells/{id} detail payload shape.
function detailFixture(overrides = {}) {
  return {
    spell: {
      id: "Fire_Cat_001",
      name: "Fire Cat",
      school: "Fire",
      type_name: "Damage",
      accuracy: 75,
      cost: { regular_pips: 1, x_pip: false },
      damage: { direct: { min: 90, max: 130, school: "Fire", target: "kEnemySingle" } },
      source: { path: "Spells/spell_fir_cat_001.xml" },
    },
    forecast_input: {
      supported: true,
      type: "direct_damage",
      confidence: "medium",
      method: "random_container_alternative_minmax",
      notes: [],
      spell: { name: "Fire Cat", school: "Fire", min: 90, max: 130, accuracy: 75 },
    },
    ...overrides,
  };
}

test("hydrateSpell adopts real client numbers for a supported medium-confidence match", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  const merged = hydrateSpell(classic, detailFixture());
  assert.ok(merged);
  assert.equal(merged.low, 90);
  assert.equal(merged.high, 130);
  assert.equal(merged.cost, 1);
  assert.equal(merged.db.adopted, true);
  assert.equal(merged.db.supported, true);
  assert.equal(merged.db.id, "Fire_Cat_001");
  assert.equal(merged.db.type, "direct_damage");
  assert.equal(merged.db.method, "random_container_alternative_minmax");
});

test("hydrateSpell never adopts dynamic spells but keeps their metadata", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  const tempest = detailFixture({
    spell: {
      id: "Tempest_001", name: "Tempest", school: "Storm", type_name: "Damage", accuracy: 70,
      cost: { regular_pips: 0, x_pip: true },
      damage: { direct: { min: 80, max: 1120, school: "Storm", target: "kEnemyTeamAllAtOnce" } },
      source: { path: "Spells/tempest.xml" },
    },
    forecast_input: {
      supported: false, type: "per_pip_scaling", confidence: "medium",
      method: "variable_per_pip_minmax",
      notes: ["X-pip per-pip scaling cannot flatten to exact damage"],
      spell: { name: "Tempest", school: "Storm", min: 80, max: 1120, accuracy: 70 },
    },
  });
  const merged = hydrateSpell(classic, tempest);
  assert.ok(merged);
  // Numbers stay at the classic card's values, never the X-pip full-range.
  assert.equal(merged.low, classic.low);
  assert.equal(merged.high, classic.high);
  assert.equal(merged.cost, classic.cost);
  assert.equal(merged.db.adopted, false);
  assert.equal(merged.db.supported, false);
  assert.equal(merged.db.type, "per_pip_scaling");
  assert.deepEqual(merged.db.notes, ["X-pip per-pip scaling cannot flatten to exact damage"]);
});

test("hydrateSpell refuses low-confidence adoption", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  const low = detailFixture();
  low.forecast_input = { ...low.forecast_input, confidence: "low" };
  const merged = hydrateSpell(classic, low);
  assert.ok(merged);
  assert.equal(merged.low, classic.low);
  assert.equal(merged.db.adopted, false);
  assert.equal(merged.db.confidence, "low");
});

test("hydrateSpell returns null for unusable details and never mutates input", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  const before = JSON.stringify(classic);
  assert.equal(hydrateSpell(classic, null), null);
  assert.equal(hydrateSpell(classic, {}), null);
  assert.equal(hydrateSpell(classic, { spell: { id: "X" } }), null);
  hydrateSpell(classic, detailFixture());
  assert.equal(JSON.stringify(classic), before);
});

test("hydrateSpell does not adopt cost when school pips are required", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  const detail = detailFixture();
  detail.spell.cost = { regular_pips: 5, x_pip: false, school_pips: { Fire: 1 } };
  const merged = hydrateSpell(classic, detail);
  assert.equal(merged.db.adopted, true);
  assert.equal(merged.low, 90);
  assert.equal(merged.cost, classic.cost, "school-pip costs must not overwrite the practice pip cost");
});

test("hydrateSpell derives all-enemies flag from the effect target", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  assert.equal(classic.all, undefined);

  const single = hydrateSpell(classic, detailFixture());
  assert.equal(single.all, false);

  const aoe = detailFixture();
  aoe.spell.damage.direct.target = "kEnemyTeamAllAtOnce";
  const mergedAOE = hydrateSpell(classic, aoe);
  assert.equal(mergedAOE.all, true);
});

test("hydrateSpell carries tier metadata when present", () => {
  const classic = spells.find(spell => spell.name === "Fire Cat");
  const detail = detailFixture({
    tier: { number: 4, variant: "t2", tier_one_spell_name: "Fire Cat", name_inferred: true },
  });
  const merged = hydrateSpell(classic, detail);
  assert.deepEqual(merged.db.tier, {
    number: 4, variant: "t2", nameInferred: true, tierOneSpellName: "Fire Cat",
  });
});

test("applyHydration mutates shared card objects in place and preserves identity", () => {
  const list = [
    { id: "fire-cat", name: "Fire Cat", school: "Fire", cost: 1, accuracy: 75, low: 80, high: 120 },
    { id: "centaur", name: "Centaur", school: "Life", cost: 6, accuracy: 90, low: 515, high: 595 },
    { id: "not-in-db", name: "Mystery Card", school: "Myth", cost: 2, accuracy: 80, low: 10, high: 20 },
  ];
  const catBefore = list[0];
  const results = {
    "Fire Cat": { match: "exact_name", detail: detailFixture() },
    "Centaur": { match: "none" },
    "Mystery Card": { match: "none" },
  };
  const count = applyHydration(list, results);
  assert.equal(count, 1);
  assert.equal(list[0], catBefore, "object identity preserved for rounds built before hydration");
  assert.equal(list[0].low, 90);
  assert.equal(list[0].db.adopted, true);
  assert.equal(list[1].db, undefined);
  assert.equal(list[1].low, 515);
  assert.equal(list[2].low, 10);
  assert.equal(applyHydration(list, null), 0);
  assert.equal(applyHydration(list, {}), 0);
});

test("2026 Darkmoor defaults, single-precision +15%, and hard-cap NaN safety", () => {
  const res = forecastCombat({
    spell: { name: "SinglePrecision", school: "Fire", min: 100, max: 100, accuracy: 100 },
    caster: { damage: 275, effects: [{ name: "Blade", kind: "charm", amount: 15, school: "Fire" }] },
    target: { hp: 1000 },
    rules: { rounding: { mode: "truncate", quantum: 1, each_step: true, use_single_precision: true }, damage_curve: { limit: 2.77, k0: 276, n0: -1 }, resist_curve: { limit: 1.25, k0: 120, n0: -20 }, truncate_each_step: true },
  });
  // 275% linear -> 3.75 * 100 = 375 ; wait check exact +15% alone:
  const plus15 = forecastCombat({
    spell: { name: "Blade15", school: "Fire", min: 100, max: 100, accuracy: 100 },
    caster: { effects: [{ name: "Blade", kind: "charm", amount: 15, school: "Fire" }] },
    target: { hp: 500 },
    rules: { rounding: { mode: "truncate", quantum: 1, each_step: true, use_single_precision: true }, damage_curve: { limit: 2.77, k0: 276, n0: -1 }, resist_curve: { limit: 1.25, k0: 120, n0: -20 }, truncate_each_step: true },
  });
  assert.equal(plus15.normal_min, 115);
  assert.ok(Number.isFinite(res.effective_damage));
  near(res.effective_damage, 275, 1e-9);

  const hardCap = forecastCombat({
    spell: { name: "HardCap", school: "Fire", min: 100, max: 100, accuracy: 100 },
    caster: { damage: 300 },
    target: { hp: 500 },
    rules: { damage_curve: { limit: 2.0, k0: 200, n0: 0 }, resist_curve: { limit: 1.25, k0: 120, n0: -20 }, truncate_each_step: true },
  });
  assert.equal(hardCap.normal_min, 300);
});

test("JS mirrors drains ignoring absorbs, card vs damage school, caster prism, pierce/accuracy charms, and global bubble", () => {
  const drain = forecastCombat({
    spell: { name: "Vampire", school: "Death", min: 300, max: 300, enchant: 100, accuracy: 100, type: "drain" },
    caster: { level: 100, school: "Death" },
    target: { hp: 500, absorb: 200, effects: [{ name: "Spirit Armor", kind: "absorb", amount: 300 }] },
  });
  assert.equal(drain.normal_min, 400);

  const weaved = forecastCombat({
    spell: { name: "Weaved Spectral", school: "Balance", damage_school: "Fire", min: 100, max: 100, accuracy: 80 },
    caster: {
      level: 100,
      school: "Balance",
      damage_by_school: { Balance: 50, Fire: 0 },
      flat_damage_by_school: { Balance: 20 },
      pierce_by_school: { Balance: 10 },
      accuracy_by_school: { Balance: 15 },
      critical_by_school: { Balance: 300 },
      effects: [
        { name: "Fireblade", kind: "charm", amount: 40, school: "Fire", order: 1 },
        { name: "Prism Blade", kind: "prism", school: "Fire", convert_to: "Ice", order: 2 },
        { name: "Iceblade", kind: "charm", amount: 35, school: "Ice", order: 3 },
        { name: "Ice Spear", kind: "pierce_charm", amount: 10, school: "Ice", order: 4 },
        { name: "Precision", kind: "accuracy_charm", amount: 5, order: 5 },
      ],
    },
    target: {
      hp: 10000,
      level: 100,
      resist_by_school: { Fire: 80, Ice: 20 },
      block_by_school: { Fire: 900, Ice: 100 },
    },
    rules: {
      damage_curve: { limit: 2.77, k0: 276, n0: -1 },
      resist_curve: { limit: 1.25, k0: 120, n0: -20 },
      global_school: "Ice",
      global_percent: 25,
      truncate_each_step: true,
    },
  });
  // 100*1.5=150 +20=170 *1.4=238 *1.35=321 *1.25=401 (pierce 10+10=20 cancels Ice resist 20 -> 401!)
  assert.equal(weaved.normal_min, 401);
  assert.equal(weaved.final_school, "Ice");
  near(weaved.accuracy, 100, 1e-9); // 80 + 15 + 5 = 100%
  near(weaved.critical_multiplier, 1.5, 1e-9); // crit 300 vs Ice block 100
});
