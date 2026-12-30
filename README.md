# Duel Oracle

Duel Oracle is a Wizard101 dashboard that shows your hand, tracks effects on both teams and forecasts damage against each enemy. [View screenshots](#screenshots)

![Sample four-wizard duel with Scarecrow damage, critical chances and KO indicators for four enemies](docs/screenshots/battle.jpg)

## Run Duel Oracle on Windows

**[Download oracle.exe](https://github.com/Liebershnitzel/wizard101-stats/releases/latest/download/oracle.exe)** from GitHub Releases or use the copy in the repository root. This is the only file you need on a 64-bit Windows PC with Wizard101 installed.

1. Launch Wizard101 and log in.
2. Double-click `oracle.exe`. Leave its console open. Your default browser opens the dashboard automatically. If needed, open the address printed in the console.
3. Enter a duel. Click a card to pin a forecast and select a target to compare normal and critical damage. The percentages estimate the chances on a successful cast after block.

You can copy the same executable to another PC. It bundles the dashboard and builds Combat DB from that machine’s game files on first use. It loads the game artwork locally. For a custom installation, start the game first so Oracle can locate the running client.

**Updates** — In the local Windows dashboard, open **? → About Duel Oracle → Check for updates**. Confirm **Install and restart** between battles. Oracle downloads the latest newer stable `oracle.exe` from this repository’s GitHub Releases, verifies its size and SHA-256 against GitHub’s metadata and restarts on the same address. The dashboard reloads and battle history resets. Keep Oracle in a writable folder. If the replacement fails to launch, Oracle tries to restore the original. If startup fails afterward, close Oracle, move the new executable aside and remove the `.previous` suffix from the backup next to it.

**In-game hover** — During planning, hold the cursor still over a card for about 0.65 seconds. A click-through panel shows supported damage or healing ranges, critical chances, HP after the hit, modifiers and ticks by target. It scales to the game window and monitor. Longer forecasts rotate through pages. **Estimated slot** means Oracle inferred the card from cursor position. Check the spell name before relying on that forecast.

**Battle details → Last hits** keeps pre-cast forecasts and each player's latest recorded hits available after the cards leave your hand. Open **Battle log** for earlier rounds. Individual amounts come from the game's local `WizardClient.log` when available and can exceed the target's remaining HP. When individual results are unavailable, Oracle uses observed HP changes and labels ambiguous totals as net changes.

## Screenshots

These examples use simulated duels and the built-in Battle Guide. Select an image to see it at full size. The pet alert requires a build from this source or a release that includes it. The v1.7.0 executable predates this feature.

**Pet casts** appear above the duel circle during execution when the client log confirms both a pet spell and a regular spell from the same wizard in one round. The log can reveal the recipients and effects before the animation plays. May Cast and Will Cast share the **Pet cast** label because the log doesn’t reliably distinguish them.

![Pixie Life heals Finn for 609 HP and Legion Shield protects all four wizards while their regular spells remain visible](docs/screenshots/pet-casts.jpg)

| Damage over time | Spell details |
| --- | --- |
| ![Deer Knight opening damage, three ticks and totals by enemy](docs/screenshots/damage-over-time.jpg) | ![Scarecrow card with pip cost, accuracy and damage estimates for each target](docs/screenshots/spell.jpg) |
| **Battle-wide cheats** | **Boss profile** |
| ![Aeon of Atavus polymorph rules, target priorities and victory condition](docs/screenshots/guide.jpg) | ![Basil the Brigand's reactions to blades and traps and his reference deck](docs/screenshots/boss.jpg) |

**Wizard Stats** shows the selected wizard’s universal bonuses, power pip chance and totals by school.

![Death wizard's level, health, power pip breakdown and stats across all seven schools](docs/screenshots/stats.jpg)

## Wizard101 practice arena

Run `go run ./cmd/arena` here and open <http://127.0.0.1:7357/>. On Windows,
run `dist/windows-amd64/arena.exe` and leave its console open. Use `-port 7360` if needed.
The standalone build includes the art, fonts and calculator. No game, network
connection or game files are needed. The existing `-demo` flag also serves
this page when built from source; its sample JSON endpoints are independent.

```sh
GOOS=windows GOARCH=amd64 go build -o bin/arena.exe ./cmd/arena
node --test web/forecast.test.mjs  # optional; Node 22.7+ for module detection
```

- Hover over a card to compare both targets. Click, tap or use `1`-`7` to pin
  it. Select a creature for its breakdown, or the spell name for the full card.
- Use `[` / `]`, the round diamonds or Battle log to explore five example
  rounds.
- Adjust stats edits the selected round in this tab, not the game. Resist is
  per enemy and spell school. Reset this round or reload to discard edits.
- The damage ranges are what-if estimates, not verified live outcomes. The
  model spends pierce on shields before resist, multiplies percentage effects,
  and rounds only the final hit. Critical multipliers are scenario inputs.
  The classic printed spell values can differ from current game balance.

**Art credits:** Wizard101 is copyright KingsIsle Entertainment, Inc. This is
an unofficial fan dashboard. The original cards, wizard and creature renders,
logo, icons, Wizard City panorama, parchment and star field are from KingsIsle's
[Community Fan Kit](https://eu.wizard101.com/game/community/fansitekit).
The arena floor is a custom composition using the kit's Spiral pattern,
casting signs and parchment. The practice encounter uses the Wraith and Scarecrow
renders for Lord Nightshade and Field Guard. Cinzel and Source Sans 3 are
bundled under the SIL Open Font License (see `web/fonts/`).

## Combat spell database (combatdb)

The arena and the oracle prototype can hydrate practice/forecast spell data
from the real game client files instead of the hardcoded classic printed
values. `cmd/buildcombatdb` mines `Root.wad` into a self-contained JSON
export: spells with decoded damage effects, tiered-spell groups, fusion
definitions, creature identifiers and extraction diagnostics.

### Generating the database

On first launch, Oracle and Arena look for an existing database. If one is
missing, they build it from the installed Wizard101 game files and save it
to the user cache (`%LOCALAPPDATA%\wizoracle\combatdb.json.gz` on Windows).
Both apps reuse that file. For a custom installation, set
`WIZARD101_ROOT_WAD` to the full path of `Root.wad` before launching.

To generate an export manually, run the following command.

```sh
# from wiz-oracle/ — needs the game's Root.wad (read-only access)
go run ./cmd/buildcombatdb -out .cache/combatdb.json.gz -report .cache/combatdb-report.json
```

`Root.wad` is auto-detected at the standard KingsIsle install path. Override
with `-wad <path>` or `WIZARD101_ROOT_WAD`. The manual builder writes an
extraction cache (default `.cache/combatdb-cache.json.gz`, override
with `-cache`) to speed up rebuilds. The report JSON records
per-member extraction status — expect zero errors and a handful of warnings
for non-standard record encodings. The output is deterministic for a given
game build (~2.4 MB gzip, ~18k spells on the current client).

### Serving it

Both binaries take the same resolution order:

1. `-combatdb <path>` (explicit; a missing/corrupt explicit path is fatal)
2. `WIZORACLE_COMBATDB` environment variable
3. `./combatdb.json.gz`, `./combatdb.json`, `./.cache/combatdb.json.gz`,
   then the same names next to the executable and in the user cache dir
4. Generate the database from the installed game's `Root.wad` if available.

Plain JSON or gzip are both accepted (sniffed by content, not extension).
When neither a database nor the game files are available the server starts normally with the classic
practice data — `/api/combatdb/status` reports `loaded: false` and the paths
that were searched.

```sh
./arena -combatdb .cache/combatdb.json.gz          # practice arena
./oracle -demo -combatdb .cache/combatdb.json.gz   # oracle demo mode
```

### API endpoints

| endpoint | meaning |
|---|---|
| `GET /api/combatdb/status` | loaded flag, searched paths, counts, extraction caveats |
| `GET /api/spells?q=&school=&type=&damaging=&limit=&offset=` | search with totals and damage summaries |
| `POST /api/spells/lookup {"names":[...]}` | batch exact-name match (case-insensitive) with full detail per name |
| `GET /api/spells/{id}` | spell detail: decoded effects, damage decode, `forecast_input`, tier and fusion linkage |
| `GET /api/fusions?q=&limit=` | fusion definitions with ingredient/result linkage |
| `GET /api/tiered` | tiered spell groups and their member spells |
| `POST /api/forecast` | accepts optional `spell_id` / `spell_name` (see below) |

Spell endpoints return 503 when no database is loaded. Published snapshots
(`GET /api/snapshot`, SSE) are additively enriched with a `combatdb` block
keyed by exact card name; the live-duel schema itself is unchanged.

### Forecast resolution and honest unsupported spells

`POST /api/forecast` with `spell_id` or `spell_name` resolves the card from
real client data: name, school, accuracy and damage min/max come from the
database (the caller's `enchant` is preserved — enchanting is an
application-time input). The response carries provenance notes identifying
the source record.

The mapping is deliberately conservative. Fixed-damage and single-pool
random-container spells decode to exact or well-defined alternative ranges
and are marked `supported` with a confidence level. **Drain, damage-over-time,
X-pip per-pip scaling and complex conditional effects are refused**: the
forecast returns HTTP 422 with the decoded evidence (`resolution`, `notes`)
instead of fabricating an exact number the combat model cannot honestly
evaluate. A plain forecast request without `spell_id`/`spell_name` is
unchanged and works with or without a database.

### Practice UI hydration

On boot the arena POSTs the eight classic card names to `/api/spells/lookup`.
Exact matches adopt the client-accurate numbers only when the server-side
mapping is supported with high/medium confidence; dynamic cards (X-pip,
drain, over-time) are never flattened into fake exact practice damage. The
inspect dialog (click a spell name) shows a single provenance line — live
client data with confidence and tier, or classic print. When the database is
absent or unreachable the lookup fails silently and the classic printed
values remain, so the standalone build works exactly as before.

## Optional build from source

On any machine with Go 1.21+:

```sh
# from wiz-oracle/
GOOS=windows GOARCH=amd64 go build -o oracle.exe ./cmd/oracle
```

For a stable release, set the exact GitHub tag at build time, for example `go build -ldflags "-X wizoracle/internal/update.Version=v1.7.0" -o oracle.exe ./cmd/oracle`. The updater checks that the new process reports the advertised version. Set the source default to the next planned tag with a `-preview` suffix during development. A preview accepts that stable tag or a higher version.

Zero external dependencies — stdlib only (`debug/pe`, `syscall.LazyDLL`, SSE).

## Battle Guide and Wizard Stats

Open **Battle guide** to see the current or last battle, active globals and recent events. Select an enemy for its effects, observed casts, decoded stats and inferred defenses. The encounter picker also works outside combat. Reference decks and cheats cover selected creatures and encounters. Each profile links to available sources. The bundled creature reference adapts [Hivearchy Wizard101 Wiki data](https://wizard101.hivearchy.com/data/creatures.jsonl) under [CC BY-SA 4.0](https://creativecommons.org/licenses/by-sa/4.0/), selecting locations, stats, spells and confirmed community rules by template. The adapted dataset carries the same license.

**Wizard Stats** shows your wizard and party members. Your power pip chance includes both the base chance and the gear bonus when the game supplies both. Stunned combatants have a badge, and enchanted cards and effects glow in the enchantment’s color.

## Optional command-line flags

When using flags, open the URL printed by Oracle.

| flag | default | meaning |
|---|---|---|
| `-exe` | auto | game exe — source of the field-layout schema |
| `-proc` | `WizardGraphicalClient.exe` | process name to attach |
| `-pid` | | PID or name, if auto-find fails |
| `-dueladdr` | | skip scanning: known duel object VA (hex) |
| `-listen` | `127.0.0.1:7357` | dashboard bind |
| `-poll` | `50ms` | active duel poll interval |
| `-hover` | `true` | Windows hand forecasts. Use `-hover=false` for the dashboard alone. |
| `-caster` | auto | GID to predict for (auto uses player stats and hand visibility) |
| `-demo` | | open the standalone practice UI with example rounds |
| `-harvest` | | dump schema summary and exit |
| `-field m_roundNum` | | resolve one member to (desc, offset, tag) |
| `-classes` | | list all harvested class schemas |

## How it works

1. **Schema harvest** (`internal/schema`) — scans the exe's `.text` for the
   DMLRecord registrar calls (`call 0x140252xxx` variant A, `call 0x14148c690`
   variant B) and decodes `(classDescriptor, memberName, offset, typeTag)` —
   219 classes / 2148 registration sites on this build. Oracle harvests the
   schema from the supplied executable. Wizard names and hand bounds also
   use version-specific UI offsets validated against the live control tree.
2. **Attach** (`internal/proc`) — `OpenProcess(PROCESS_VM_READ|QUERY)` +
   `ReadProcessMemory`. Read-only; nothing is written, injected, or hooked.
3. **Duel locate** (`internal/duel.LocateDuel`) — scans committed regions for
   objects matching the duel signature (sane round number, valid participant
   list, health bounds), then walks `m_flatParticipantList` → per-participant
   stats/effects/hand.
4. **Forecasts** (`internal/live` + `internal/combat`) — apply confirmed
   changes in cast order and compute damage, healing and critical outcomes
   for each target. The dashboard and hover panel share these predictions.
5. **Dashboard** (`internal/server` + `web/`) — embedded SPA, SSE push,
   `/api/snapshot` polling fallback.

## Caveats / roadmap

- **List/card layout is heuristic** — the DML list container is decoded by
  trying plausible `{items,count}` layouts; card *names* need the spell
  template table (template IDs work today).
- **Hidden cards** can leave a teammate's enchantment unknown. The battle
  log labels forecasts reconstructed from a spell name as base-card estimates.
  Some conditional spells lack a decoded formula.
- **RTTI** exists only for third-party libs (CryptoPP/TinyXML/Opcode); KI
  classes are identified by signature + schema, not vtables.

## Layout

```
cmd/oracle/          main binary
cmd/arena/           standalone practice arena
cmd/buildcombatdb/   Root.wad -> combatdb JSON exporter
cmd/colscan/         dev tool: dump MSVC COLs in the exe
internal/pe/         PE image / sections / VA<->offset
internal/proc/       Reader iface; FileReader (offline) + ProcessReader (Windows)
internal/schema/     DMLRecord registrar harvester (variants A+B)
internal/rtti/       MSVC RTTI walk (third-party classes only)
internal/duel/       object model + live reader
internal/damage/     CombatResolver pipeline port
internal/combatdb/   exported database schema types
internal/spelldb/    combatdb loader, indexes, search, conservative combat mapping
internal/server/     SSE + embedded dashboard + spell/forecast endpoints
```
