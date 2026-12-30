import { encounters } from "./encounters.js";

// Incoming character stats replace just the local sheet after combat.
export function partySheets(participants, localGID, character) {
  const players = participants.filter(p => p.is_player);
  const local = players.find(p => p.gid === localGID) || players[0];
  const party = players.filter(p => p !== local && p.team_id === local.team_id);
  if (character) {
    return [{ ...character, gid: local?.gid || 0, team_id: local?.team_id }, ...party];
  }
  return local ? [local, ...party] : [];
}

export function indexCreatures(entries) {
  const index = new Map();
  for (const entry of entries) {
    for (const [id, template] of Object.entries(entry.templates)) {
      index.set(Number(id), { ...template, name: entry.name, slug: entry.slug, rules: entry.cheats });
    }
  }
  return index;
}

export function enemyProfile(unit, index) {
  // The game stores the object template in the low 32 bits of its full ID.
  const id = typeof unit.template_id === "bigint"
    ? Number(BigInt.asUintN(32, unit.template_id)) : Number(unit.template_id) >>> 0;
  const reference = index.get(id);
  const name = unit.name?.trim().toLowerCase();
  for (const encounter of encounters) {
    const enemy = encounter.enemies.find(e => e.id === id ||
      (!id && e.hp && e.hp === unit.max_hp && e.name.toLowerCase() === name));
    if (enemy) return { ...reference, ...enemy, encounter };
  }
  return reference || {};
}

export const guideKey = p => String(p.gid || p.addr || p.sub_circle || p.name);

export function battleRecord(previous, snap) {
  const duel = snap.duel;
  const same = previous && previous.duel.duel_id === duel.duel_id;
  const local = duel.participants.find(p => p.gid === snap.local_player_gid)
    || duel.participants.find(p => p.is_player);
  const team = local?.team_id ?? (same ? previous.team : undefined);
  const enemies = same ? new Map(previous.enemies) : new Map();
  for (const p of duel.participants) {
    if (team == null ? p.is_monster || p.is_boss : p.team_id !== team) {
      enemies.set(guideKey(p), p);
    } else {
      enemies.delete(guideKey(p));
    }
  }
  const events = (snap.combat_log || []).filter(e => e.duel_id === duel.duel_id);
  return { duel, team, enemies, events, beliefs: snap.beliefs, local };
}
