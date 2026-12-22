# Combat & Spells — client authority analysis

## Verdict: **[server-only]** for outcomes; **[gated]** cheat RPC exists

`Messages/WizCombatMessages.xml` + combat classes in
`Wizard101\Common\CombatResolver` (14 src files, shared client/server).

## What the client sends (the only attack surface on the wire)

| Message | Fields | Meaning |
|---|---|---|
| `MSG_COMBATMOVE` | `MoveType` (0 pass / 1 attack / 2 cast / 3 flee), `SpellSelection`, `SpellTarget`, `SelectedTieredSpellID`, `ShadowPactTarget`, `TimeLeft` | your one move per round |
| `MSG_COMBATDRAW` | – | draw from treasure sideboard |
| `MSG_PETWILLCAST` | – | request pet will-cast |
| `MSG_COMBATAFK` | – | request afk-flag removal |
| `MSG_COMBATVICTORY` | – | "client informing server it is done with a match" |
| `MSG_COMBATCHEAT` | `CheatFlags`, `MaycastChance` | **"client asking server for its participant to be invincible"** |
| `MSG_JUMPDUEL`/`MSG_PVP*` | – | PvP joins |

## What the server owns (S→C only)

`MSG_DUEL` (serialized duel state), `MSG_COMBATHAND`, `MSG_COMBATACTIONS`,
`MSG_COMBATADD/REMOVE`, `MSG_COMBATMOVESELECTION`, `MSG_COMBATPIPS`,
`MSG_COMBATHEALTH`, `MSG_COMBATSTATS`, `MSG_COMBATVICTORY`/`MATCHRESULT`,
`MSG_COMBATFLEE`, `MSG_COMBATPHASE`, `MSG_UPDATECOMBATPARTICIPANT`,
`MSG_COMBATREVEALHANGING`, `MSG_COMBATUPFIRST`, `MSG_UPDATEDUELTIMER`,
`MSG_COMBATPAUSED`, `MSG_COMBATPHASEFORSPECTATORS`, `MSG_SHOWCOMBATUI`,
`MSG_SETPLANNINGPHASETIMER`, `MSG_SHOWPETCARD`, `MSG_ENDDUEL`, `MSG_ALLOWLEAVEPVP`.

→ Damage math, pips, health, deck contents, phases are computed on the server;
the client renders what `CombatResolver` + `MSG_*` tell it. You **cannot** set
damage/pips/health by memory-editing alone — the server recomputes. You *can*
spoof your move selection timing/content within what the server accepts.

## Cheat surface

- `CombatCheatSettings` (RTTI @ `0x33e39e0`, field `m_cheatSettings` @ `0x2e46640`)
- `MSG_COMBATCHEAT` {`CheatFlags`, `MaycastChance`} — explicit invincibility/maycast RPC
- `CHEAT_DETECTION`, `CheatFlags`, `BGS_Cheater` ("FlagBGCheater 0 %llu" @ `0x2e6d230`),
  `In Cheater Pool`, `RAIDCHEAT`/`LOG_RAIDCHEAT`
- `---BEGIN DEBUGDUMPDUEL---` — client can dump duel state
- `Combat/CombatAIData.xml` + `CombatAIDataBruteForce.xml` in `_Shared-WorldData.wad` —
  AI move-selection data, client-readable
- Lua: `Scripts/Autobot/Combat.lua` → `Server("WinCombat")`; test scripts call
  `AddSpell`, `EquipSpell`, `SelectSpell`, `SelectFocus`, `SelectDiscard`
- Maycast system: `NonCombatMayCastSpellDescription`, `CombatMayCast...` classes —
  `MaycastChance` is *a field the client sends*

## Client-side-only combat effects

Cinematics are local: `PipCinematicActor`, `ClientHangingEffect`,
`ActorCinematicActions`, `EffectCinematicAction` (under `Common\CombatResolver`
— shared source, but *played* client-side). `DebugCinematicsWindow` gives a dev
UI for them. Skipping/calling cinematics is client-controllable display only.
