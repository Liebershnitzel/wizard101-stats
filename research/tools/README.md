# Tools

| Script | Purpose |
|---|---|
| `mine_binary.py` | Mine a PE for: strings+offsets (gz), RTTI class names (`rtti-classes.json`), `C:\Code` source paths (`source-paths.json`), `MSG_*` names (`msg-strings.json`), keyword-bucketed interesting strings (`interesting-strings.json`). Usage: `python3 mine_binary.py <binary> [--outdir ../artifacts]` |
| `msg_catalog.py` | Merge `*Messages.xml` definitions (PatchClient + `wad-extracted/`) with binary-mined `MSG_*` names → `artifacts/msg-catalog.json` + summary. |
| `kiwad_extract.py` | KIWAD archive lister/extractor. `-l` list, `-x DIR` extract, `-f SUBSTR` filter, `--get NAME` stream one member. Verified on v1 archives incl. `Root.wad` (180k members). |

All pure-python, no deps. Regenerate everything:

```bash
python3 mine_binary.py staging/bin/WizardGraphicalClient.exe
python3 msg_catalog.py
python3 kiwad_extract.py <wad> -l
```
