# KIWAD archive format

KingsIsle's package format. Verified against `Data/GameData/*.wad` (1,077 archives)
+ `Root.wad` (180,713 members). Reference: libkiwad SPEC (public research).

## Layout

```
Header (v1: 13 bytes | v2+: 14 bytes)
  char[5]  magic      "KIWAD"
  u32      version    1 (all observed files), 2+
  u32      file_count
  u8       junk       (v2+ only)

File list (repeated file_count times, immediately after header)
  u32      offset     absolute offset of member data
  u32      size       uncompressed size
  u32      comp_size  stored size (== size when uncompressed)
  u8       compressed bool
  u32      crc32
  u32      path_len   includes NUL
  char[]   path       NUL-terminated, '\'-separated
Data
  member blobs at their recorded offsets; compressed = zlib stream
```

## Verified

`tools/kiwad_extract.py` parsed `Ahmarra-WorldData.wad` (v1, 2,298 files) and
`Root.wad` (v1, 180,713 files) cleanly — names, sizes, CRCs, zlib decompression.

## Usage

```bash
python3 tools/kiwad_extract.py <file.wad> -l          # list
python3 tools/kiwad_extract.py <file.wad> -x <dir>    # extract all
python3 tools/kiwad_extract.py <file.wad> -x <dir> -f Scripts/   # subtree
python3 tools/kiwad_extract.py <file.wad> --get Member/Path.lua  # stdout
```

## Interesting payload map (from Root.wad / _Shared-WorldData.wad)

| Path | Contents |
|---|---|
| `*Messages.xml`, `Messages/*.xml` | 26 protocol definition files |
| `Scripts/**` | 158 Lua scripts (API, Autobot, AutomatedTests, HelperScripts, minigames) |
| `*.gui` (927 in _Shared) | UI layouts incl. CSRGUI/* |
| `*.swf` (8) | Flash UI assets |
| `*.col.xml`, `*.nif`, `*.kf/.kfm` | collision XML, Gamebryo meshes/anims |
| `Mob-WorldData.xml`, `HousingObject*-WorldData.xml`, `ClassicMode-WorldData.xml` | object DBs |
| `Combat/CombatAIData*.xml` | combat AI data |
| `Locale/*` | localized text |

## Patch metadata

`PatchInfo/CRC_*.dat` per-file CRCs drive the *patcher's* verification — the
game client reads wads without re-checking CRCs at load.
