// Command datamine indexes and selectively extracts game data from KIWAD
// archives without unpacking the archive wholesale.
//
// Examples:
//
//	datamine inventory -wad Root.wad
//	datamine list -wad Root.wad -category tiered -limit 20
//	datamine export -wad Root.wad -category spellements -out out/spellements
//	datamine export -wad Root.wad -glob 'Spells/Tiered Spells/Fire Cat*.xml' -format normalized -out out/firecat
//	datamine get -wad Root.wad -member 'Spells/Weakness.xml' -normalize
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"wizoracle/internal/gamedata"
)

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

type filterFlags struct {
	globs    stringList
	contains stringList
	regex    string
	exts     stringList
	category string
}

func addFilterFlags(fs *flag.FlagSet, f *filterFlags) {
	fs.Var(&f.globs, "glob", "case-insensitive archive glob; '*' crosses directories (repeatable/comma-separated)")
	fs.Var(&f.contains, "contains", "case-insensitive path substring (repeatable/comma-separated)")
	fs.StringVar(&f.regex, "regex", "", "case-sensitive regular expression matched against member path")
	fs.Var(&f.exts, "ext", "extension filter, with or without dot (repeatable/comma-separated)")
	fs.StringVar(&f.category, "category", "", "semantic category: xml, spells, tiered, fusion, fusion_spells, spellements, tiered_config, effects, enchant, mob, mob_named, object_data, cinematics, messages")
}

func (f filterFlags) selector() gamedata.Selector {
	return gamedata.Selector{
		Globs:      append([]string(nil), f.globs...),
		Contains:   append([]string(nil), f.contains...),
		Regex:      f.regex,
		Extensions: append([]string(nil), f.exts...),
		Category:   f.category,
	}
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "inventory":
		err = cmdInventory(os.Args[2:])
	case "list":
		err = cmdList(os.Args[2:])
	case "export":
		err = cmdExport(os.Args[2:])
	case "get":
		err = cmdGet(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
		usage()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "datamine: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage: datamine <command> [options]

commands:
  inventory   index-only census of semantic XML/game-data locations
  list        list selected archive members and index metadata
  export      selectively extract raw or normalized members
  get         extract one exact member to stdout or a file

selection options for list/export:
  -category NAME   semantic category (spells, tiered, fusion, spellements,
                   tiered_config, effects, enchant, mob, object_data, xml, ...)
  -glob PATTERN    case-insensitive glob; '*' crosses directories (repeatable)
  -contains TEXT   path substring (repeatable)
  -regex RE        regular expression
  -ext EXT         extension filter (repeatable)

all commands accept -wad. Set WIZARD101_ROOT_WAD to avoid repeating it.
`)
}

func wadCandidates() []string {
	return []string{
		"/mnt/c/ProgramData/KingsIsle Entertainment/Wizard101/Data/GameData/Root.wad",
		"/home/kali/wizard-101-decompile/staging/data/Root.wad",
		"/mnt/c/Program Files (x86)/Steam/steamapps/common/Wizard101/Data/GameData/Root.wad",
		"/mnt/c/Program Files (x86)/Steam/steamapps/common/Wizard101/Root.wad",
		"/mnt/c/Program Files (x86)/KingsIsle Entertainment/Wizard101/Data/GameData/Root.wad",
		"/mnt/d/SteamLibrary/steamapps/common/Wizard101/Data/GameData/Root.wad",
		"/mnt/e/SteamLibrary/steamapps/common/Wizard101/Data/GameData/Root.wad",
	}
}

func defaultWAD() string {
	if v := os.Getenv("WIZARD101_ROOT_WAD"); v != "" {
		return v
	}
	for _, p := range wadCandidates() {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func addWADFlag(fs *flag.FlagSet) *string {
	return fs.String("wad", defaultWAD(), "path to Root.wad (or set WIZARD101_ROOT_WAD)")
}

func openWAD(path string) (*gamedata.Archive, error) {
	if path == "" {
		return nil, fmt.Errorf("-wad required (no Root.wad found in standard locations)")
	}
	a, err := gamedata.Open(path)
	if err != nil {
		return nil, err
	}
	return a, nil
}

func writeJSON(w io.Writer, v interface{}) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func cmdInventory(args []string) error {
	fs := flag.NewFlagSet("inventory", flag.ContinueOnError)
	wad := addWADFlag(fs)
	jsonOut := fs.Bool("json", false, "emit JSON")
	outPath := fs.String("out", "", "optional JSON output file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	a, err := openWAD(*wad)
	if err != nil {
		return err
	}
	defer a.Close()
	inv := gamedata.BuildInventory(a)
	if *outPath != "" {
		if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
			return err
		}
		f, err := os.Create(*outPath)
		if err != nil {
			return err
		}
		if err := writeJSON(f, inv); err != nil {
			f.Close()
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	if *jsonOut {
		return writeJSON(os.Stdout, inv)
	}
	fmt.Printf("archive: %s\nversion: %d\nmembers: %d (%d XML extension, %d compressed)\nsize: %d uncompressed bytes, %d stored bytes\n", inv.Path, inv.Version, inv.Members, inv.XMLMembers, inv.CompressedMembers, inv.UncompressedSize, inv.StoredSize)
	fmt.Println("\nsemantic categories (index-only; categories may overlap):")
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "CATEGORY\tCOUNT\tUNCOMPRESSED\tSTORED\tEXAMPLES")
	for _, c := range inv.Categories {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%s\n", c.Name, c.Count, c.UncompressedSize, c.StoredSize, strings.Join(c.Examples[:min(2, len(c.Examples))], "; "))
	}
	tw.Flush()
	fmt.Println("\ntop-level archive areas:")
	for _, c := range inv.TopLevel[:min(12, len(inv.TopLevel))] {
		fmt.Printf("  %-28s %7d members\n", c.Name, c.Count)
	}
	if *outPath != "" {
		fmt.Printf("\nJSON inventory written to %s\n", *outPath)
	}
	return nil
}

type listedEntry struct {
	gamedata.Entry
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	wad := addWADFlag(fs)
	jsonOut := fs.Bool("json", false, "emit JSON array")
	limit := fs.Int("limit", 200, "maximum rows (0=unlimited)")
	countOnly := fs.Bool("count", false, "print only the total match count")
	var ff filterFlags
	addFilterFlags(fs, &ff)
	if err := fs.Parse(args); err != nil {
		return err
	}
	a, err := openWAD(*wad)
	if err != nil {
		return err
	}
	defer a.Close()
	sel := ff.selector()
	entries, err := selectAll(a, sel)
	if err != nil {
		return err
	}
	if *countOnly {
		fmt.Println(len(entries))
		return nil
	}
	shown := entries
	truncated := false
	if *limit > 0 && len(shown) > *limit {
		shown = shown[:*limit]
		truncated = true
	}
	if *jsonOut {
		return writeJSON(os.Stdout, map[string]interface{}{"total": len(entries), "truncated": truncated, "entries": shown})
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "INDEX\tOFFSET\tSIZE\tSTORED\tZ\tCRC32\tPATH")
	for _, e := range shown {
		z := ""
		if e.Compressed {
			z = "z"
		}
		fmt.Fprintf(tw, "%d\t%d\t%d\t%d\t%s\t%08x\t%s\n", e.Index, e.Offset, e.Size, e.StoredSize(), z, e.CRC32, e.Name)
	}
	tw.Flush()
	fmt.Printf("\n%d matches", len(entries))
	if truncated {
		fmt.Printf("; showing first %d", len(shown))
	}
	fmt.Println()
	return nil
}

func selectAll(a *gamedata.Archive, sel gamedata.Selector) ([]gamedata.Entry, error) {
	if err := (&sel).Compile(); err != nil {
		return nil, err
	}
	var out []gamedata.Entry
	for _, e := range a.Entries {
		if sel.Match(e) {
			out = append(out, e)
		}
	}
	return out, nil
}

type exportResult struct {
	Archive   string         `json:"archive"`
	Format    string         `json:"format"`
	OutputDir string         `json:"output_dir"`
	Selected  int            `json:"selected"`
	Written   int            `json:"written"`
	Failed    int            `json:"failed"`
	StartedAt string         `json:"started_at"`
	Files     []exportedFile `json:"files"`
	Errors    []exportError  `json:"errors,omitempty"`
}

type exportedFile struct {
	Member   string `json:"member"`
	Output   string `json:"output"`
	Encoding string `json:"encoding,omitempty"`
	Size     uint32 `json:"size"`
}

type exportError struct {
	Member string `json:"member"`
	Error  string `json:"error"`
}

func cmdExport(args []string) error {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	wad := addWADFlag(fs)
	outDir := fs.String("out", "", "output directory (required)")
	format := fs.String("format", "normalized", "normalized or raw")
	limit := fs.Int("limit", 0, "maximum members to export (0=unlimited)")
	quiet := fs.Bool("quiet", false, "suppress per-file progress")
	var ff filterFlags
	addFilterFlags(fs, &ff)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *outDir == "" {
		return fmt.Errorf("-out required")
	}
	if *format != "normalized" && *format != "raw" {
		return fmt.Errorf("-format must be normalized or raw")
	}
	sel := ff.selector()
	if sel.Empty() {
		return fmt.Errorf("refusing unfiltered export: specify -category, -glob, -contains, -regex, or -ext")
	}
	a, err := openWAD(*wad)
	if err != nil {
		return err
	}
	defer a.Close()
	entries, err := selectAll(a, sel)
	if err != nil {
		return err
	}
	if *limit > 0 && len(entries) > *limit {
		entries = entries[:*limit]
	}
	res := &exportResult{Archive: a.Path, Format: *format, OutputDir: *outDir, Selected: len(entries), StartedAt: time.Now().UTC().Format(time.RFC3339)}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	for i, e := range entries {
		if !*quiet && (i < 20 || (i+1)%100 == 0) {
			fmt.Printf("[%d/%d] %s\n", i+1, len(entries), e.Name)
		}
		data, err := a.ReadEntry(e)
		if err != nil {
			res.Errors = append(res.Errors, exportError{e.Name, err.Error()})
			continue
		}
		var out string
		encoding := "raw"
		if *format == "raw" {
			out, err = writeRawMember(*outDir, e, data)
		} else {
			var rec *gamedata.NormalizedRecord
			rec, err = gamedata.NormalizeMember(e, data)
			if rec != nil {
				encoding = rec.Encoding
			}
			if err == nil {
				out, err = writeNormalizedMember(*outDir, e, rec)
			}
		}
		if err != nil {
			res.Errors = append(res.Errors, exportError{e.Name, err.Error()})
			continue
		}
		res.Files = append(res.Files, exportedFile{Member: e.Name, Output: out, Encoding: encoding, Size: e.Size})
	}
	res.Written = len(res.Files)
	res.Failed = len(res.Errors)
	manifest := filepath.Join(*outDir, "_datamine-manifest.json")
	if b, err := json.MarshalIndent(res, "", "  "); err == nil {
		_ = os.WriteFile(manifest, append(b, '\n'), 0o644)
	}
	fmt.Printf("selected=%d written=%d failed=%d output=%s manifest=%s\n", res.Selected, res.Written, res.Failed, *outDir, manifest)
	if res.Failed != 0 {
		return fmt.Errorf("%d members failed; see manifest", res.Failed)
	}
	return nil
}

func safeMemberPath(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(name, "/")
	parts := strings.Split(name, "/")
	for i, p := range parts {
		if p == "" || p == "." || p == ".." {
			parts[i] = "_"
		}
	}
	return filepath.FromSlash(strings.Join(parts, "/"))
}

func writeRawMember(dir string, e gamedata.Entry, data []byte) (string, error) {
	out := filepath.Join(dir, safeMemberPath(e.Name))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	return out, os.WriteFile(out, data, 0o644)
}

func writeNormalizedMember(dir string, e gamedata.Entry, rec *gamedata.NormalizedRecord) (string, error) {
	out := filepath.Join(dir, safeMemberPath(e.Name)+".json")
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return "", err
	}
	return out, os.WriteFile(out, append(b, '\n'), 0o644)
}

func cmdGet(args []string) error {
	fs := flag.NewFlagSet("get", flag.ContinueOnError)
	wad := addWADFlag(fs)
	member := fs.String("member", "", "exact archive member path (slash direction/case-insensitive)")
	normalize := fs.Bool("normalize", false, "normalize BINd/XML to JSON instead of raw bytes")
	outPath := fs.String("o", "", "output file (default stdout)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *member == "" {
		return fmt.Errorf("-member required")
	}
	a, err := openWAD(*wad)
	if err != nil {
		return err
	}
	defer a.Close()
	e, ok := a.Find(*member)
	if !ok {
		return fmt.Errorf("member %q not found", *member)
	}
	data, err := a.ReadEntry(e)
	if err != nil {
		return err
	}
	var payload []byte
	if *normalize {
		rec, err := gamedata.NormalizeMember(e, data)
		if err != nil {
			return err
		}
		payload, err = json.MarshalIndent(rec, "", "  ")
		if err != nil {
			return err
		}
		payload = append(payload, '\n')
	} else {
		payload = data
	}
	if *outPath != "" {
		if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil && filepath.Dir(*outPath) != "." {
			return err
		}
		return os.WriteFile(*outPath, payload, 0o644)
	}
	_, err = os.Stdout.Write(payload)
	return err
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
