# Install Layout — `C:\ProgramData\KingsIsle Entertainment\Wizard101`

```
Wizard101/
├── Wizard101.exe            # 32-bit launcher/patcher bootstrap (reads PatchConfig.xml)
├── AppStart.dat             # last-run state
├── LocalPackagesList.txt    # inventory of every content package + version (patch manifest)
├── Install Log.txt
├── Bin/                     # the client proper
│   ├── WizardGraphicalClient.exe   # ★ the game (57MB, see binary-info.md)
│   ├── WizardClient.log            # verbose runtime log (messages, zones, downloads)
│   ├── Autobot.log                 # AutobotManager output
│   ├── Capabilities.log            # GPU/system caps probe
│   ├── debug.log
│   ├── config.xml                  # persisted client settings (DebugSettings, ServerAliases, ...)
│   ├── preferences.xml             # account-level prefs
│   ├── previouscommands.xml        # debug-console command history (persisted!)
│   ├── PatchConfig.xml             # endpoints + launch args (-L login.us.wizard101.com 12000)
│   ├── EmbeddedBrowserConfig.xml / BrowserWhitelist.xml  # CEF browser config + allowed URLs
│   ├── KIWebHelper.exe             # CEF subprocess
│   ├── libcef.dll + chrome_*.pak + icudtl.dat + v8_context_snapshot.bin  # Chromium runtime
│   ├── MG_*.dll (10 files)         # minigame plugin DLLs, each exports GetMiniGameClient
│   ├── mss64*.dll, zlib1v142x64.dll, steam_api64.dll, d3dx9_43.dll, ...   # engine deps
│   ├── BugReporter.exe/.ini, KIBugReportBuilderCSR.dll                  # crash reporter
│   ├── <locale dirs>               # BugReporter.lang only (text lives in wads)
│   └── queued_packages.txt, data.dat, revision.dat, state.dat          # patcher state
├── Data/GameData/
│   ├── *.wad (1,077 files)         # KIWAD content archives — per-world + _Shared + Root
│   ├── ActionList.xml / ActionGroups.xml  # combat action definitions (XML-serialized objects)
│   ├── InputBindings.xml / LocalInputBindings.xml  # key bindings (editable)
│   ├── defaultconfig.xml           # factory config.xml
│   ├── CharacterRegistry/<acct>.xml  # per-character persisted client state (tutorial tips seen)
│   └── ObjectCache/                # cached deserialized objects
├── PatchClient/
│   ├── BankA/ + BankB/             # A/B patch banks: *Messages.xml defs, Configurator.exe,
│   │                               #   .patch manifests, CEF/mfc80 runtime, locale packs
│   └── (BankA == BankB for all Messages.xml — verified identical)
└── PatchInfo/
    └── CRC_*.dat (1,070 files)     # per-file CRCs for patch validation
```

## Trust-relevant observations

- **Patch validation is CRC-based** (`PatchInfo/CRC_*.dat`), enforced by the patcher —
  the *game* loads wads by name from `Data/GameData`; nothing in the client binary
  re-validates wad CRCs at load time (file-open path is `ResourceManager` → KIWAD reader).
  → modified wad content is loaded; the patcher will "repair" it on next update check.
- `LocalPackagesList.txt` is the patcher's manifest, not an integrity DB for the client.
- `config.xml` merges over `Data/GameData/defaultconfig.xml`; `preferences.xml` holds
  per-account settings; `CharacterRegistry/*.xml` is per-character local state
  (finished tutorial tips — replaying/skipping tips is file-controllable).
- `previouscommands.xml` exists → the client has a command console whose history is saved.
- `PatchConfig.xml` `CommandLine` field: `-L login.us.wizard101.com 12000 @LOCALE_PARAMETERS`
  — the launcher passes server target + locale as argv to the client.
