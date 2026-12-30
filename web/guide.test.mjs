import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { battleRecord, enemyProfile, indexCreatures, partySheets } from "./guide.js";
import { encounters } from "./encounters.js";

const { entries } = JSON.parse(readFileSync(new URL("./creatures.json", import.meta.url)));
const index = indexCreatures(entries);

test("Atavus variants use the live object template and share Aeon's rules", () => {
  const ids = [2199024833161, 2199024833162, 2199024806904, 2199024833163];
  const bosses = ids.map(template_id => enemyProfile({ template_id }, index));
  assert.deepEqual(bosses.map(e => e.name), ["Atavus Monquistan", "Atavus Pingouin", "Atavus Dog", "Atavus Unicorn"]);
  for (const boss of bosses) {
    assert.equal(boss.encounter.title, "Aeon of Atavus");
    assert.match(JSON.stringify(boss.encounter.rules), /20 rounds/);
  }
  assert.ok(bosses[1].spells.includes("Deer Knight"));
  assert.match(bosses[0].rules[0][1], /wizard joins/);
});

test("variant-specific rules stay on their exact templates", () => {
  const all = encounters.flatMap(e => e.enemies.map(p => p.id));
  assert.equal(new Set(all).size, all.length);
  assert.equal(enemyProfile({ template_id: 684531 }, index).encounter, undefined);
  assert.match(enemyProfile({ template_id: 1336035 }, index).encounter.title, /Darkmoor/);
  assert.equal(enemyProfile({ name: "Freddie Kroaker" }, index).encounter, undefined);
  assert.match(enemyProfile({ name: "Basil the Brigand", max_hp: 13265 }, index).rules[0][1], /Prisms/);
  assert.ok(enemyProfile({ template_id: 35099 }, index).spells.includes("Fire Elf"));
  assert.deepEqual(enemyProfile({}, index), {});
});

test("the battle retains disappearing enemies and separates new duel events", () => {
  const me = { gid: 1, is_player: true, team_id: 2 };
  const enemy = { gid: 2, team_id: 1, hp: 200 };
  const ally = { gid: 3, team_id: 2, is_minion: true };
  const snap = { duel: { duel_id: 10, participants: [enemy, me, ally], globals: [{ name: "Doom and Gloom" }] },
    local_player_gid: 1, combat_log: [{ duel_id: 9 }, { duel_id: 10, kind: "pass", caster_gid: 2 }] };
  let record = battleRecord(null, snap);
  assert.deepEqual([...record.enemies.values()], [enemy]);
  assert.equal(record.events.length, 1);
  assert.equal(record.duel.globals[0].name, "Doom and Gloom");
  snap.duel = { ...snap.duel, participants: [me, { ...enemy, hp: 0 }] };
  record = battleRecord(record, snap);
  snap.duel = { ...snap.duel, participants: [me] };
  record = battleRecord(record, snap);
  assert.equal(record.enemies.get("2").hp, 0);
  snap.duel = { duel_id: 11, participants: [me] };
  record = battleRecord(record, snap);
  assert.equal(record.enemies.size, 0);
  assert.equal(record.events.length, 0);
});

test("a live gear change replaces only the local wizard, keeping the last party", () => {
  const cody = { gid: 1, is_player: true, team_id: 1, hp: 6000 };
  const ally = { gid: 2, is_player: true, team_id: 1 };
  const roster = [ally, { gid: 3, team_id: 1 }, { gid: 4, is_player: true, team_id: 2 }, cody];
  assert.deepEqual(partySheets(roster, 1), [cody, ally]);
  assert.deepEqual(partySheets(roster, 1, { hp: 8509 }), [{ gid: 1, team_id: 1, hp: 8509 }, ally]);
  assert.equal(partySheets([], null, { hp: 8509 })[0].hp, 8509);
});
