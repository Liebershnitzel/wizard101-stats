# Binary Info — WizardGraphicalClient.exe

Source: `Bin/WizardGraphicalClient.exe` (staged copy: `staging/bin/`)

| Field | Value |
|---|---|
| Format | PE32+ (64-bit) GUI executable |
| Size | 57,320,056 bytes |
| Build | `Wizard_1_620_0_Live` (source root `C:\Code\Wizard101\Wizard_1_620_0_Live`) |
| File date | 2025-12-17 (patch), toolset MSVC v14.x / VS2019-era CRT (`msvcp140`) |
| Image base | `0x140000000` |
| PDB | not shipped (Ghidra: "Skipping PDB processing") |

## Sections

| Name | Size | Purpose |
|---|---|---|
| `.text` | 0x29E877A (~43MB) | code |
| `.rdata` | 0x95CB6C (~9.6MB) | strings, RTTI, vtables, imports |
| `.data` | 0xA5A00 | initialized globals |
| `.pdata` | 0x23787C | x64 unwind/exception info (→ every function boundary is enumerable!) |
| `.rsrc` | 0x19AA8 | version info, icons |
| `.reloc` | 0x6B114 | relocations (ASLR-able) |

## Imported libraries

Game/engine: `mss64.dll` + `mss64midi.dll` (Miles Sound), `zlib1v142x64.dll`,
`steam_api64.dll`, `KIBugReportBuilderCSR.dll`, `KIChromiumEmbeddedFrameworkCSR.dll`
Graphics: `d3d9.dll`, `d3dx9_43.dll` (Direct3D 9 / Gamebryo)
OS: `KERNEL32`, `USER32`, `GDI32`, `ADVAPI32`, `ole32`, `OLEAUT32`, `SHELL32`,
`Secur32`, `WININET`, `WS2_32`, `WSOCK32`, `WINMM`, `IMM32`, `MSIMG32`, `dbghelp`
CRT: `MSVCP140`, `VCRUNTIME140`, `VCRUNTIME140_1`, `concrt140`, api-ms-win-* stubs.

**Imports = 769 functions.** Notably absent: no anti-cheat driver/EV certificate
module, no Themida/VMProtect/Denuvo packer signatures — binary is unpacked C++.

## Exports — 343 symbols

The exe exports `gameswf::*` and `tu_*`/`membuf` symbols — embedded **gameswf**
(GameSWF open-source Flash player, `ThirdParty\gameswf\2008-06-17`) is compiled
in *and* exported so plugin DLLs (`MG_*.dll`) and CEF glue can use it.
Every `MG_*.dll` exports exactly one symbol: `GetMiniGameClient` — a plugin factory.

## Embedded third-party tech (from strings/RTTI/exports)

| Library | Evidence |
|---|---|
| Gamebryo 3.x renderer | `GamebryoPresenter.cpp`, `GamebryoClientFramework`, NiObject RTTI |
| gameswf (Flash/SWF player) | exe exports `gameswf::as_value`, `gameswf::player`, `.swf` assets |
| Lua 5.1.5 | `$Lua: Lua 5.1.5 Copyright...`, `API/Globals.lua`, `LuaProcess`, `ScriptEngine` |
| Opcode collision SDK | `.?AVAABBTree@Opcode@@`, `Core\Common\Collision\*.cpp` |
| CEF / Chromium | `KIChromiumEmbeddedFrameworkCSR.dll`, `libcef.dll`, `KICEFHandlerCreationArgs` |
| Miles Sound System | `mss64.dll` (393 `AIL_*` exports), `mss64midi.dll` |
| zlib 1.4.2 | `zlib1v142x64.dll` (51 exports) — also the KIWAD compression codec |
| Steamworks | `steam_api64.dll`, `SteamAuthTicket`/`SteamID` fields in `MSG_USER_AUTHEN_V3` |
| Crypto++ | `CryptoPP::RSA`/`OAEP<SHA1>`/`Rijndael`/`CTR_ModePolicy`/`SHA1`/`SHA256`/`X509PublicKey`/`PKCS8PrivateKey` RTTI |
| CPR crash reporting | `BugReporter.exe`, `KIBugReportBuilderCSR.dll` |

## Symbol/RTO (recon-grade metadata) — NOT stripped of names

- 3,151 MSVC RTTI type names (`.?AV...@@`) → full class hierarchy names
- 603 `C:\Code\Wizard101\...` source paths (assert/log strings)
- 2,845 `MSG_*` message-name strings (registry strings for every protocol message)
- Member names (`m_fWalkSpeed`, `m_cheatSettings`, `m_isAdministrator`...) — these are
  the **DMLRecord property names** used in object serialization AND network messages
- `previouscommands.xml`, `SavedDebugCommand` — a debug console command history
