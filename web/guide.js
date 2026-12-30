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
