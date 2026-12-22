# Subsystem Index — WizardGraphicalClient.exe

Derived from 603 embedded `C:\Code\Wizard101\Wizard_1_620_0_Live\...` source paths
(`artifacts/source-paths.json`) + RTTI classes + exports.

## Source layout (as built at KingsIsle)

| Tree | Files | Role |
|---|---|---|
| `Wizard101\Client\WizardGraphicalClient` | 205 | game client itself: GUI windows (incl. CSRGUI), crown shop, housing, fishing, pets, quest helpers, embedded browser |
| `Wizard101\Common\WizardCommon` | 99 | shared client/server logic: templates, behaviors, combat effects, inventory |
| `Wizard101\Client\WizardClientModules` | 35 | client gameplay modules: PvP, teleports, pet effects, blob cache |
| `Wizard101\Common\CombatResolver` | 14 | combat math (shared client/server) |
| `Wizard101\Common\Spellcraft` | 10 | spell crafting |
| `Wizard101\Client\ClientDuel` | 2 | duel client |
| `Core\Client\ClientFramework` | 37 | engine client layer: `AutobotManager`, `NetworkMovementBehavior`, teleport transitions, visibility |
| `Core\Client\GamebryoClientFramework` | 28 | Gamebryo render binding: presenters, bodies, UI scale |
| `Core\Client\GUI` | 21 | GUI framework |
| `Core\Common\*` | ~80 | engine common: `ScriptEngine`, `MessageManager`, `Serialization`, `ObjectProperty`, `PatchSystem`, `Physics`, `Collision`, `Navigation`, `PathSpawnSystem`, `ResourceManagement`, `CommandProcessor`, `Debug`, `StringTable` |
| `Platform\KINetwork\libSession\libSocket\libTransport` | 17 | network transport/session layer |
| `Platform\KICommon\lib*` | ~15 | logging, heap, utils, containers |
| `Core\Client\Housing`, `MovementClient`, `PhysicsClient`, `Sound`, `KIEmbeddedBrowser` | ~11 | misc client layers |
| `ThirdParty\gameswf\2008-06-17` | 1 | pinned gameswf snapshot (Flash player) |

## Engine stack map

```
WizardGraphicalClient.exe
├─ Wizard101\Client\...        game client (windows, managers, CSR tools)
├─ Wizard101\Common\...        shared game logic (also compiled into servers)
├─ Core\Client\ClientFramework engine gameplay client (behaviors, autobot, movement)
├─ Core\Client\GamebryoClientFramework + GUI   rendering/UI glue
├─ Core\Common\ScriptEngine    Lua 5.1.5 host: Process/LuaProcess, events, debugger
├─ Core\Common\MessageManager + Platform\KINetwork   WFM message layer over TCP
├─ Core\Common\ObjectProperty + Serialization        DMLRecord object serialization
├─ Core\Common\PatchSystem     ClientPatcher (downloads packages into Data/GameData)
├─ Core\Common\Collision+Physics  Opcode SDK
├─ gameswf                     Flash UI runtime (343 exports)
├─ CEF via KIChromiumEmbeddedFrameworkCSR + KIWebHelper  in-game browser
└─ MG_*.dll                    per-minigame plugins (GetMiniGameClient factory)
```

## "Common" = also-on-server code

Everything under `Wizard101\Common` and `Core\Common` is compiled into **both**
client and server binaries (`WizardZoneServer.exe` is referenced by the `-R` flag).
That means class/struct names in `Common` are the server's data model too — the
`m_*` serialized field names ARE the wire format.

## Debug/test systems compiled in (all callable from client)

- `Core\Client\ClientFramework\AutobotManager.cpp` — quest bot
- `Wizard101\Client\WizardGraphicalClient\CSRGUI\` — ~20 CSR window cpp files
- `Core\Common\CommandProcessor\CommandProcessor.cpp` — command dispatch
- `ScriptEngineRemoteDebugger.cpp` — Lua remote debugger (`-K` flag)
- `Core\Common\Debug\DebugOutput.cpp` — debug output sink
- `CombatCheatSettings`, `SavedDebugCommand(Container)`, `DebugWizardComponent`,
  `DebugCinematicsComponent` RTTI classes
