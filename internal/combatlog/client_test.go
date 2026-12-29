package combatlog

import (
	"os"
	"path/filepath"
	"testing"
	"wizoracle/internal/duel"
)

func TestClientLogSeparatesPartyOverkillAndTicks(t *testing.T) {
	const target = 1<<60 | 99
	d := &duel.Duel{DuelID: 123, Round: 2, Participants: []duel.Participant{
		{GID: target, SubCircle: 1}, {GID: 10, SubCircle: 4}, {GID: 11, SubCircle: 5},
	}}
	reader := ClientLog{Path: filepath.Join(t.TempDir(), "WizardClient.log")}
	appendLog := func(lines string) {
		t.Helper()
		f, err := os.OpenFile(reader.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(lines); err != nil {
			t.Fatal(err)
		}
	}
	appendLog(`[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:999 Round:2 Caster:4 Spell:Other
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 4) cast spell Other
[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:4 Spell:Drain
[DBGM] CORE_SEER       ProcessDamageOrHealOverTime modifying health, spell NULL
[DBGM] CORE_SEER       ModifyHealth called OwnerID:10, m_playerHealth:2500, a_deltaHealth:-438
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 4) cast spell Drain
[STAT] CombatResolver  ProcessCriticalHitEffect. curEffectParam:2462.000000 Crit.Mult:1.496567 Crit.Blocked:0 newEffectParam:3684
[DBGM] CORE_SEER       ProcessStealHealth modifying health, spell Drain
[DBGM] CORE_SEER       ModifyHealth called OwnerID:99, m_playerHealth:4905, a_deltaHealth:-3684
[DBGM] CORE_SEER       ModifyHealth called OwnerID:10, m_playerHealth:2062, a_deltaHealth:1842
[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:5 Spell:Storm
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 5) cast spell Storm
[DBGM] CORE_SEER       ProcessDamage modifying health, spell Storm
[DBGM] CORE_SEER       ModifyHealth called OwnerID:99, m_playerHealth:1221, a_deltaHealth:-40`)
	events := reader.Read(d)
	if len(events) != 5 || events[0].Kind != EventDoTTick || events[0].CasterGID != 0 || events[3].Kind != EventHeal {
		t.Fatalf("unexpected initial results %+v", events)
	}
	first := events[2]
	if first.ObservedAmount != 3684 || first.CasterGID != 10 || first.TargetGID != target || first.Critical == nil || !*first.Critical {
		t.Fatalf("first hit %+v", first)
	}
	appendLog(`88
[DBGM] CORE_SEER       ProcessDamage modifying health, spell Storm
[DBGM] CORE_SEER       ModifyHealth called OwnerID:99, m_playerHealth:1221, a_deltaHealth:0
[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:1 Spell:Shield
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 1) is dead after DoTs, move on to the next action
`)
	rest := reader.Read(d)
	if len(rest) != 2 || rest[0].CasterGID != 11 || rest[0].ObservedAmount != 4088 || rest[0].TargetGID != target || rest[0].Critical != nil {
		t.Fatalf("second hit %+v", rest)
	}
	if rest[1].Kind != EventDamage || rest[1].ObservedAmount != 0 {
		t.Fatal("missing zero damage result")
	}
	if len(reader.Read(d)) != 0 {
		t.Fatal("replayed existing hits")
	}
	log := NewDetector()
	log.AppendEvent(Event{Kind: EventDamage, Source: SourceSnapshotDiff, NetHPOnly: true, DuelID: 123, TargetGID: target, Round: 2, ObservedAmount: 4905})
	log.AppendEvent(first)
	log.AppendEvent(rest[0])
	if len(log.DisplayEvents()) != 2 {
		t.Fatal("counted net HP on top of the two resolved hits")
	}
}
