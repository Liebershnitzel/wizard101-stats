package combatlog

import (
	"os"
	"path/filepath"
	"testing"
	"wizoracle/internal/duel"
)

func TestLocalPhaseAndExplicitPass(t *testing.T) {
	log := ClientLog{Path: filepath.Join(t.TempDir(), "client.log")}
	d := &duel.Duel{DuelID: 2465720795998552171, Round: 10, Participants: []duel.Participant{{GID: 90, SubCircle: 1}}}
	data := `[STAT] ClientDuel      Duel 13205611: CombatPlanningPhaseWindow::HandleCombatPhase(kPhase_Execution, Local Player's Duel) playerID:0
[STAT] ClientDuel      Duel 42: CombatPlanningPhaseWindow::HandleCombatPhase(kPhase_Execution, Other Player's Duel) playerID:0
[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:2465720795998552171 Round:9 Caster:1 Spell:None
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 2) chose to pass.
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 1) chose to pass.
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 1) chose to pass.
`
	if err := os.WriteFile(log.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if b := log.LocalBattle(); b.ID != uint32(d.DuelID) || b.Ended {
		t.Fatal(b)
	}
	got := log.Read(d)
	if len(got) != 1 || got[0].Kind != EventPass || got[0].Round != 9 || got[0].CasterGID != 90 || got[0].SpellName != "" {
		t.Fatal(got)
	}
	data += "[STAT] ClientDuel      Duel 13205611: CombatPlanningPhaseWindow::HandleCombatPhase(kPhase_Ended, Local Player's Duel) playerID:0\n"
	if err := os.WriteFile(log.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if !log.LocalBattle().Ended || len(log.Read(d)) != 0 {
		t.Fatal("end marker or duplicate pass")
	}
}

func TestConfirmedPetCastsKeepSeparateEffects(t *testing.T) {
	const owner = 1<<60 | 42
	d := &duel.Duel{DuelID: 123, Round: 2, Participants: []duel.Participant{{GID: owner, SubCircle: 7, IsPlayer: true}}}
	log := ClientLog{Path: filepath.Join(t.TempDir(), "client.log")}
	data := `[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:7 Spell:Pet - Dark Pact
[DBGM] CORE_SEER {IsSim:1} Participant (sc 7) cast spell Pet - Dark Pact
[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:7 Spell:Pet - Dark Pact
[DBGM] CORE_SEER {IsSim:0} Participant (sc 7) is dead after DoTs, move on to the next action
[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:7 Spell:Pet - Tower Shield
[DBGM] CORE_SEER {IsSim:0} Participant (sc 7) cast spell Pet - Tower Shield
[STAT] CombatDetails CombatParticipant::AddHangingEffect. Target:7 Effect:kModifyIncomingDamage Charm:No Param:-50
[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:7 Spell:Tempest
[DBGM] CORE_SEER {IsSim:0} Participant (sc 7) cast spell Tempest
[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:7 Spell:Pet - Pixie Life
[DBGM] CORE_SEER {IsSim:0} Participant (sc 7) cast spell Pet - Pixie Life
[STAT] CombatDetails EffectTargetPairList::ProcessTargets. Caster:7 Target:7 Effect:kHeal Param:480
[DBGM] CORE_SEER ProcessHeal modifying health spell Pet - Pixie Life
[DBGM] CORE_SEER ModifyHealth called OwnerID:42, m_playerHealth:2400, a_deltaHealth:609
`
	if err := os.WriteFile(log.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	got := log.Read(d)
	if len(got) != 5 || got[0].SpellName != "Pet - Tower Shield" || got[2].SpellName != "Tempest" || got[3].SpellName != "Pet - Pixie Life" {
		t.Fatalf("unexpected resolver sequence %+v", got)
	}
	if got[1].Kind != EventEffectAdded || got[1].SpellName != got[0].SpellName || got[1].Modifier.Param != -50 {
		t.Fatalf("unexpected shield %+v", got[1])
	}
	if got[4].Kind != EventHeal || got[4].SpellName != got[3].SpellName || got[4].TargetGID != owner || got[4].ObservedAmount != 609 {
		t.Fatalf("unexpected heal %+v", got[4])
	}
}

func TestBladeRequiresConfirmedCastAndRecipient(t *testing.T) {
	d := &duel.Duel{DuelID: 7, Round: 3, Participants: []duel.Participant{{GID: 1, SubCircle: 4}, {GID: 2, SubCircle: 5}}}
	log := ClientLog{}
	log.parse(d, "[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:7 Round:3 Caster:4 Spell:Fireblade")
	line := "[STAT] CombatDetails CombatParticipant::AddHangingEffect. Target:5 Effect:kModifyOutgoingDamage Charm:Yes Param:35"
	if _, ok := log.parse(d, line); ok {
		t.Fatal("unconfirmed cast")
	}
	log.parse(d, "[DBGM] CORE_SEER {IsSim:0} Participant (sc 4) cast spell Fireblade")
	ev, ok := log.parse(d, line)
	if !ok || ev.Kind != EventBladeApplied || ev.CasterGID != 1 || ev.TargetGID != 2 || ev.ObservedAmount != 35 {
		t.Fatalf("bad blade event %+v", ev)
	}
}

func TestConfirmedModifierEvents(t *testing.T) {
	d := &duel.Duel{DuelID: 7, Round: 3, Participants: []duel.Participant{{GID: 1, SubCircle: 4}, {GID: 2, SubCircle: 5}}}
	log := ClientLog{}
	log.parse(d, "[STAT] CombatDetails CombatResolver::ResolveCombatRound. Duel ID:7 Round:3 Caster:4 Spell:Support")
	log.parse(d, "[DBGM] CORE_SEER {IsSim:0} Participant (sc 4) cast spell Support")
	for _, tc := range []struct {
		line   string
		event  EventKind
		kind   string
		amount int32
	}{
		{"CombatParticipant::AddAuraEffect. Target:5 Effect:kModifyIncomingDamage Param:30", EventEffectAdded, "aura", 30},
		{"CombatParticipant::RemoveCharmByDisposition. Target:5 Effect:kModifyOutgoingDamage Param:-20", EventEffectRemoved, "charm", -20},
		{"CombatParticipant::RemoveWardByDisposition. Target:5 Effect:kModifyIncomingDamage Param:-50", EventEffectRemoved, "ward", -50},
		{"CombatParticipant::RemoveWardByDisposition. REMOVED Target:5 Effect:kModifyIncomingDamage Param:-80", EventEffectRemoved, "ward", -80},
		{"CombatParticipant::RemoveOverTimeByDisposition. REMOVED Target:5 Effect:kHealOverTime Param:2", EventEffectRemoved, "overtime", 2},
		{"EffectTargetPairList::ProcessTargets. Caster:4 Target:5 Effect:kModifyPips Param:2", EventPipsChanged, "pip", 2},
		{"EffectTargetPairList::ProcessTargets. Caster:4 Target:5 Effect:kRemoveAura Param:1", EventEffectRemoved, "aura", 0},
	} {
		ev, ok := log.parse(d, "[STAT] CombatDetails "+tc.line)
		if !ok || ev.CasterGID != 1 || ev.TargetGID != 2 || ev.Kind != tc.event || ev.Modifier == nil || ev.Modifier.Kind != tc.kind || ev.Modifier.Param != tc.amount {
			t.Fatalf("unexpected event for %q: %+v", tc.line, ev)
		}
	}
	if _, ok := log.parse(d, "[STAT] CombatDetails CombatParticipant::RemoveWardByDisposition. NOT REMOVED (not beneficial) Target:5 Effect:kModifyIncomingDamage Param:30"); ok {
		t.Fatal("failed attempt removed a trap")
	}
}

func TestResolverStagesFollowEachPartyTarget(t *testing.T) {
	d := &duel.Duel{DuelID: 123, Round: 2, Participants: []duel.Participant{
		{GID: 10, SubCircle: 4}, {GID: 11, SubCircle: 5}, {GID: 99, SubCircle: 1}, {GID: 88, SubCircle: 2},
	}}
	log := ClientLog{Path: filepath.Join(t.TempDir(), "test.log")}
	data := `[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:1 Spell:Mass Feint
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 1) cast spell Mass Feint
[STAT] CombatDetails   CombatParticipant::AddHangingEffect. Target:4 Effect:kModifyIncomingDamage Charm:No Param:70
[STAT] CombatDetails   CombatResolver::ResolveCombatRound. Duel ID:123 Round:2 Caster:2 Spell:Storm Lord
[DBGM] CORE_SEER       {IsSim:0} Participant (sc 2) cast spell Storm Lord
[STAT] CombatDetails   EffectTargetPairList::ProcessTargets. Caster:2 Target:4 Effect:kDamage Param:1435
[STAT] CombatDetails   CombatResolver::ProcessWards. Caster:2 Target:4 Effect:kDamage Param:2439
[STAT] CombatResolver  StatRebalance. Target SC[4] funcResist[17.000000] <= sResistIntersection[120.000000]. sAppliedMultiplier = 0.830000
[DBGM] CORE_SEER       ProcessDamage modifying health, spell Storm Lord
[DBGM] CORE_SEER       ModifyHealth called OwnerID:10, m_playerHealth:8484, a_deltaHealth:-2002
[STAT] CombatDetails   EffectTargetPairList::ProcessTargets. Caster:2 Target:5 Effect:kDamage Param:1435
[STAT] CombatResolver  PerformEffect. Crit Hit was Blocked. curEffectParam:1435
[DBGM] CORE_SEER       ProcessDamage modifying health, spell Storm Lord
[DBGM] CORE_SEER       ModifyHealth called OwnerID:11, m_playerHealth:400, a_deltaHealth:-1435
`
	if err := os.WriteFile(log.Path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	events := log.Read(d)
	if len(events) != 5 || events[1].Kind != EventEffectAdded || events[1].Modifier.Param != 70 || events[1].TargetGID != 10 {
		t.Fatalf("got %d events", len(events))
	}
	a, b := events[3], events[4]
	if a.CasterGID != 88 || a.TargetGID != 10 || a.Hit.AfterHP != 6482 || len(a.Hit.Stages) != 3 || a.Hit.Stages[1].Name != "Mass Feint +70%" || a.Hit.Stages[2].Name != "Resist ×0.83" {
		t.Fatalf("wrong hit %+v", a.Hit)
	}
	if b.Blocked == nil || !*b.Blocked || b.Hit.AfterHP != 0 || b.ObservedAmount != 1435 || len(b.Hit.Stages) != 1 {
		t.Fatalf("wrong blocked hit %+v", b)
	}
}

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
