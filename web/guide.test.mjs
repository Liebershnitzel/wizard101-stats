import assert from "node:assert/strict";
import test from "node:test";
import { partySheets } from "./guide.js";

test("a live gear change replaces only the local wizard, keeping the last party", () => {
  const cody = { gid: 1, is_player: true, team_id: 1, hp: 6000 };
  const ally = { gid: 2, is_player: true, team_id: 1 };
  const roster = [ally, { gid: 3, team_id: 1 }, { gid: 4, is_player: true, team_id: 2 }, cody];
  assert.deepEqual(partySheets(roster, 1), [cody, ally]);
  assert.deepEqual(partySheets(roster, 1, { hp: 8509 }), [{ gid: 1, team_id: 1, hp: 8509 }, ally]);
  assert.equal(partySheets([], null, { hp: 8509 })[0].hp, 8509);
});
