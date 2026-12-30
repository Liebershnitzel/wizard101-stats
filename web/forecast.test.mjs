import assert from "node:assert/strict";
import test from "node:test";
import {
  applyHydration, combatRequest, forecast, forecastCombat, forecastKey, hydrateSpell, pipValue, spells,
  duelLineup, plannedBlade, projectedAttack, pairOutcomes, partyOutcomes, summarizeOverTime, recentAction, castRecipients, extraPetCasts, estimateAttack,
} from "./forecast.js";

test("near-side controls mirror the circle while casts follow initiative and ascending seats", () => {
  const player = { team_id: 1, sub_circle: 4, gid: 9007199254740993n };
  const party = [player, ...[5, 6, 7].map(sub_circle => ({ team_id: 1, sub_circle }))];
  const enemies = [{ team_id: 0 }, { team_id: 0, sub_circle: 1 }];
  const participants = Object.freeze([party[2], enemies[1], player, party[3], enemies[0], party[1]]);
  const expectedNear = [party[3], party[2], party[1], player];
  const lineup = first_team => duelLineup({ participants, first_team }, player);
  const enemyFirst = lineup(0);
  assert.deepEqual(enemyFirst.near, expectedNear);
  assert.deepEqual(enemyFirst.allies, party);
  assert.deepEqual(enemyFirst.enemies, enemies);
  assert.deepEqual(enemyFirst.turns, [...enemies, ...party]);
  assert.deepEqual(lineup(1).turns, [...party, ...enemies]);
  assert.deepEqual(lineup(1).near, expectedNear);
  assert.deepEqual(lineup().turns, []);
  assert.deepEqual(duelLineup({ participants }, enemies[1]).near, [enemies[1], enemies[0]]);
});

test("automatic team estimates use affordable visible hits per target before repeat guesses", () => {
  const snap = { duel: { duel_id: 7, round: 3, phase_name: "Planning" } };
  const ally = { gid: 9007199254740993n, hp: 900 };
  const attack = (min, other, flags = {}) => ({ preview: {
    caster_gid: ally.gid, ...flags, pairs: [
      { local_index: 0, target_gid: 5, ally_first: true, first: { min }, second: { min: 200 } },
      { local_index: 0, target_gid: 6, ally_first: false, first: { min: 200 }, second: { min: other } },
    ],
  } });
  const a = attack(100, 500);
  const b = attack(300, 250);
  const repeat = attack(900, 900, { repeat: true });
  const choices = [repeat, a, b, { ...attack(1000, 1000), short: "1 pip" },
    attack(700, 700, { manual: true }), attack(800, 800, { caster_gid: 4 })];
  assert.equal(estimateAttack(snap, ally, choices, 0, 5), b);
  assert.equal(estimateAttack(snap, ally, choices, 0, 6), a);
  assert.equal(estimateAttack(snap, ally, choices, 1, 5), null);
  assert.equal(estimateAttack(snap, ally, [], 0, 5), null);
  assert.equal(estimateAttack(snap, ally, [repeat], 0, 5), repeat);
  assert.equal(estimateAttack(snap, { ...ally, stunned: true }, choices, 0, 5), null);
  snap.combat_log = [{ duel_id: 7, round: 3, caster_gid: ally.gid, source: "client_log", kind: "pass" }];
  assert.equal(estimateAttack(snap, ally, choices, 0, 5), null);
  snap.duel.round++;
  assert.equal(estimateAttack(snap, ally, choices, 0, 5), b);
  snap.duel.phase_name = "Execution";
  assert.equal(estimateAttack(snap, ally, choices, 0, 5), null);
});

test("a pass replaces Medusa and a missing round never implies a pass", () => {
  const gid = 9007199254740993n;
  const cast = { duel_id: 4, caster_gid: gid, round: 8, source: "client_log", kind: "cast", spell_name: "Medusa" };
  const snap = { duel: { duel_id: 4, round: 9 }, combat_log: [cast] };
  assert.equal(recentAction(snap, gid), cast);
  snap.duel.round = 10;
  snap.combat_log.push(
    { ...cast, round: 9, kind: "card_revealed" },
    { ...cast, round: 9, source: "snapshot_diff" },
    { ...cast, round: 9, kind: "pass", caster_gid: gid - 1n },
    { ...cast, round: 10, duel_id: 5 },
    { ...cast, round: 11 },
  );
  assert.deepEqual(recentAction(snap, gid), { kind: "unobserved", round: 9 });
  const pass = { ...cast, kind: "pass", round: 9, spell_name: "" };
  snap.combat_log.push(pass);
  assert.equal(recentAction(snap, gid), pass);
  const current = { ...cast, round: 10, spell_name: "Aeon of Atavus - Attack" };
  snap.combat_log.push(current, pass);
  assert.equal(recentAction(snap, gid), current);
  snap.combat_log.push({ ...pass, round: 10 });
  assert.equal(recentAction(snap, gid).kind, "pass");
});

function petRound() {
  const owner = 9007199254740993n;
  const duel = {
    duel_id: 2465720795998552171n, round: 3, phase_name: "Execution",
    participants: [4, 5, 6, owner].map(gid => ({ gid, is_player: true })),
  };
  const snap = { duel, local_player_gid: owner, combat_log: [] };
  const cast = spell_name => ({
    spell_name, duel_id: duel.duel_id, round: duel.round, caster_gid: owner, source: "client_log", kind: "cast",
  });
  return { snap, cast, owner };
}

test("pet casts before and after Tempest appear as confirmed and keep the regular spell", () => {
  const { snap, cast, owner } = petRound();
  const tower = cast("Pet - Tower Shield");
  const tempest = cast("Tempest");
  const pixie = cast("Pet - Pixie Life");
  snap.combat_log.push(tower);
  assert.deepEqual(extraPetCasts(snap), []);
  snap.combat_log.push(tempest);
  assert.deepEqual(extraPetCasts(snap), [tower]);
  snap.combat_log.push(pixie);
  assert.deepEqual(extraPetCasts(snap), [tower, pixie]);
  const heal = { ...pixie, kind: "heal", target_gid: owner, observed_amount: 609,
    hit: { stages: [{ name: "Outgoing", amount: 480 }] } };
  snap.combat_log.push(heal);
  assert.deepEqual(castRecipients(snap.combat_log, pixie).get(owner), [heal]);
  assert.equal(castRecipients(snap.combat_log, tower).size, 0);
  assert.equal(recentAction(snap, owner), tempest);
  snap.duel.phase_name = "Planning";
  assert.deepEqual(extraPetCasts(snap), []);
  snap.duel.round++;
  assert.equal(recentAction(snap, owner), tempest);
  snap.duel.phase_name = "Execution";
  assert.deepEqual(extraPetCasts(snap), []);
  assert.deepEqual(extraPetCasts(null), []);
});

test("a teammate's extra Legion Shield keeps all four wards separate from Tri Blade", () => {
  const { snap, cast, owner } = petRound();
  snap.local_player_gid = 4;
  const shield = cast("Pet - Legion Shield");
  const wards = snap.duel.participants.map(p => ({ ...shield, kind: "effect_added", target_gid: p.gid,
    modifier: { kind: "ward", type: "kModifyIncomingDamage", param: -45 } }));
  const blade = cast("Tri Blade");
  snap.combat_log.push(shield, ...wards, blade);
  assert.deepEqual(extraPetCasts(snap), [shield]);
  assert.deepEqual([...castRecipients(snap.combat_log, shield).keys()], [4, 5, 6, owner]);
  assert.equal(recentAction(snap, owner), blade);
});

test("manual Pet cards, passes and unrelated or unconfirmed actions never trigger a pet alert", () => {
  const { snap, cast, owner } = petRound();
  const manual = cast("Pet - Dark Pact");
  const normal = cast("Tempest");
  snap.combat_log.push(manual);
  assert.equal(recentAction(snap, owner), manual);
  assert.deepEqual(extraPetCasts(snap), []);
  snap.combat_log.push(cast("Pet - Pixie Life"));
  assert.deepEqual(extraPetCasts(snap), []);
  for (const other of [
    { caster_gid: 4 }, { caster_gid: owner - 1n }, { duel_id: normal.duel_id - 1n }, { round: 2 },
    { kind: "pass" }, { kind: "card_revealed" }, { kind: "fizzle" }, { source: "snapshot_diff" },
    { source: "manual" }, { source: "combat_result" }, { spell_name: "" },
  ]) {
    snap.combat_log = [manual, { ...normal, ...other }];
    assert.deepEqual(extraPetCasts(snap), []);
    snap.combat_log = [normal, { ...manual, ...other }];
    assert.deepEqual(extraPetCasts(snap), []);
  }
  snap.combat_log = [manual, normal];
  snap.local_player_gid = 0;
  assert.deepEqual(extraPetCasts(snap), []);
  snap.local_player_gid = 4;
  snap.duel.participants.at(-1).is_player = false;
  assert.deepEqual(extraPetCasts(snap), []);
});

test("before the first cast there is no previous round to report", () => {
  const snap = { duel: { duel_id: 7, round: 1 } };
  assert.equal(recentAction(snap, 12), null);
  snap.duel.round = 2;
  assert.deepEqual(recentAction(snap, 12), { kind: "unobserved", round: 1 });
  assert.equal(recentAction(snap, undefined), null);
});

test("enemy casts gain recipients only from their own confirmed resolver effects", () => {
  const cast = { duel_id: 7, round: 3, caster_gid: 10, source: "client_log", spell_name: "Hex Sun", kind: "cast" };
  const trap = { ...cast, kind: "effect_added", target_gid: 1970324876401763n,
    modifier: { kind: "ward", type: "kModifyIncomingDamage", param: 40 } };
  const events = [cast];
  assert.equal(castRecipients(events, cast).size, 0);
  const other = { ...trap, target_gid: 20 };
  events.push(trap, { ...other, caster_gid: 11 }, { ...other, duel_id: 8 }, { ...other, round: 2 },
    { ...other, spell_name: "Feint" }, { ...other, source: "snapshot_diff" }, { ...other, kind: "dot_tick" });
  const repeat = { ...cast };
  events.push(repeat, other);
  assert.deepEqual([...castRecipients(events, cast)], [[trap.target_gid, [trap]]]);
  assert.deepEqual([...castRecipients(events, repeat)], [[20, [other]]]);
  const pass = { ...cast, round: 4, kind: "pass", spell_name: "" };
  events.push(pass);
  const snap = { duel: { duel_id: 7, round: 4 }, combat_log: events };
  assert.equal(castRecipients(events, recentAction(snap, 10)).size, 0);
});

test("group spells keep every recipient and group multiple results on the same wizard", () => {
  const cast = { duel_id: 7, round: 1, caster_gid: 10, source: "client_log", spell_name: "Plague", kind: "cast" };
  const effects = [11, 12, 13, 14].map(target_gid => ({ ...cast, kind: "effect_added", target_gid }));
  const followup = { ...effects[0], kind: "damage" };
  const recipients = castRecipients([cast, ...effects, followup], cast);
  assert.deepEqual([...recipients.keys()], [11, 12, 13, 14]);
  assert.deepEqual(recipients.get(11), [effects[0], followup]);
});

test("stacked DoTs add each active spell once per round, including duplicate casts", () => {
  const dot = (...amounts) => ({
    name: "Fire Elf", rounds_left: amounts.length,
    ticks: amounts.map((damage, i) => ({ tick: i + 1, damage })),
  });
  const dots = [dot(202), dot(202), dot(303, 303), dot(201, 201, 201, 201),
    { ...dot(100, 115), is_heal: true }];
  const damage = summarizeOverTime(dots);
  assert.equal(damage.sources.length, 4);
  assert.equal(damage.duration, 4);
  assert.deepEqual(damage.rounds, [908, 504, 201, 201]);
  assert.equal(damage.total, 1814);
  assert.deepEqual(summarizeOverTime(dots, true).rounds, [100, 115]);
  assert.equal(summarizeOverTime([dots[4]]), null);
  assert.equal(summarizeOverTime([]), null);
});

test("round numbers preserve ward consumption, absorbed hits and final remainders", () => {
  const summary = summarizeOverTime([
    { rounds_left: 3, ticks: [{ tick: 3, damage: 606 }, { tick: 1, damage: 604 }, { tick: 2, damage: 604 }] },
    { rounds_left: 1, ticks: [{ tick: 1, damage: 0, consumed_wards: ["Absorb"] }] },
  ]);
  assert.deepEqual(summary.rounds, [604, 604, 606]);
  assert.equal(summary.total, 1814);
  assert.deepEqual(summary.sources[1].ticks.get(1).consumed_wards, ["Absorb"]);
});

test("incomplete schedules keep reported totals and leave gaps unknown", () => {
  const dots = [
    { rounds_left: 3, next_tick_damage: 20, total_remaining: 70, ticks: [{ tick: 3, damage: 30 }] },
    { rounds_left: 2, next_tick_damage: 0, total_remaining: 15 },
  ];
  const summary = summarizeOverTime(dots);
  assert.deepEqual(summary.rounds, [20, null, 30]);
  assert.equal(summary.total, 85);
  const partial = summarizeOverTime([...dots, { next_tick_damage: null, total_remaining: NaN }]);
  assert.deepEqual(partial.rounds, [null, null, null]);
  assert.equal(partial.total, null);
  assert.equal(partial.duration, null);
});

test("four party attacks stop when earlier hits guarantee a KO", () => {
  const hits = Array(4).fill({ min: 100, max: 110, crit_min: 150, crit_max: 165, critical_chance: .7 });
  const rows = partyOutcomes(hits, 530);
  assert.equal(rows.length, 16);
  assert.equal(rows[0].hpMax, 130);
  assert.ok(rows.at(-1).ko);
  assert.ok(partyOutcomes(hits, 300).some(r => r.crits.length === 2 && r.min === 300));
});

test("pair shows HP and KO for each possible crit combination in seat order", () => {
  const first = { min: 4000, max: 4000, crit_min: 6000, crit_max: 6000, critical_chance: .7 };
  const second = { min: 2000, max: 2500, crit_min: 3000, crit_max: 3750, critical_chance: .4 };
  const rows = pairOutcomes({ first, second }, 7500);
  assert.deepEqual(rows.map(r => [r.firstCrit, r.secondCrit, r.hpMin, r.hpMax, r.ko, r.possible]), [
    [false, false, 1000, 1500, false, false],
    [false, true, 0, 500, false, true],
    [true, false, 0, 0, true, true],
    [true, true, 0, 0, true, true],
  ]);
  const solo = pairOutcomes({ first, second }, 4000);
  assert.deepEqual(solo.map(r => [r.alone, r.min, r.max]), [[true, 4000, 4000], [true, 6000, 6000]]);
  const fixed = pairOutcomes({ first: { ...first, critical_chance: 0 }, second: { ...second, critical_chance: 1 } }, 7000);
  assert.equal(fixed.length, 1);
  assert.equal(fixed[0].ko, true);
  assert.deepEqual(pairOutcomes({ first, second }, 0), []);
});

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

test("single-target preview changes just that AoE row, including a repeat estimate", () => {
  const gid = 9007199254740993n;
  const player = { hand: [{ template_id: 3, name: "Trap" }] };
  const pin = { round: 1, template: 3, enchant: 0, copy: 0, recipient: String(gid) };
  const targets = [{ gid, min: 100 }, { gid: gid + 1n, min: 70 }];
  const boosted = targets.map(t => ({ ...t, min: t.min * 2 }));
  const attack = { caster_gid: 7, hand_index: 0, targets: boosted };
  const repeat = { ...attack, caster_gid: 8, repeat: true };
  const option = { hand_index: 0, target: "enemy", previews: [attack, repeat] };
  const snap = { duel: { round: 1, phase_name: "Planning" }, blade_options: [option],
    ally_predictions: { 7: [{ targets }] }, ally_previews: [{ ...repeat, targets }] };
  for (const p of plannedBlade(snap, player, pin).previews) {
    assert.deepEqual(p.targets.map(t => t.min), [200, 70]);
  }
  pin.recipient = String(gid + 1n);
  assert.deepEqual(plannedBlade(snap, player, pin).previews[0].targets.map(t => t.min), [100, 140]);
  option.team = true;
  assert.deepEqual(plannedBlade(snap, player, pin).previews[0].targets.map(t => t.min), [200, 140]);
  assert.equal(targets[0].min, 100);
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
