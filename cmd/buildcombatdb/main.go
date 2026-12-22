// Command buildcombatdb extracts a compact normalized combat database from
// Wizard101's installed Root.wad.  Extraction is selective (no wholesale WAD
// unpack), member-granular, cached, and preserves unsupported/unknown BINd
// frames explicitly in the resulting JSON.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"wizoracle/internal/combatdb"
)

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

type cliReport struct {
	Output     string              `json:"output"`
	CachePath  string              `json:"cache_path,omitempty"`
	CacheState string              `json:"cache_state"`
	Counts     combatdb.Counts     `json:"counts"`
	Validation combatdb.Validation `json:"validation"`
	Caveats    []string            `json:"caveats"`
	Source     combatdb.SourceInfo `json:"source"`
	Schema     combatdb.SchemaInfo `json:"schema"`
}

func writeReport(path string, report cliReport) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

func main() {
	var (
		wad         = flag.String("wad", defaultWAD(), "path to Root.wad (or set WIZARD101_ROOT_WAD)")
		out         = flag.String("out", "combatdb.json.gz", "output JSON path; .gz enables gzip")
		cache       = flag.String("cache", ".cache/combatdb-cache.json.gz", "member-normalization cache path (gzip JSON)")
		noCache     = flag.Bool("no-cache", false, "disable cache reads and writes")
		force       = flag.Bool("force", false, "ignore existing cache rows and rebuild selected members")
		limit       = flag.Int("limit", 0, "maximum selected members (development/testing; 0=all)")
		workers     = flag.Int("workers", 0, "parallel extraction workers (0=auto, capped at 8)")
		pretty      = flag.Bool("pretty", false, "pretty-print output JSON (not compact)")
		noCreatures = flag.Bool("no-creatures", false, "exclude root object-template and mob-named identifier rows")
		reportPath  = flag.String("report", "", "optional sidecar JSON report path")
		strict      = flag.Bool("strict", false, "exit nonzero when validation has warnings or errors")
	)
	flag.Parse()
	if *wad == "" {
		fmt.Fprintln(os.Stderr, "buildcombatdb: -wad required (no Root.wad found in standard locations)")
		os.Exit(2)
	}
	db, err := combatdb.Build(combatdb.Options{
		WADPath:          *wad,
		CachePath:        *cache,
		NoCache:          *noCache,
		Force:            *force,
		Limit:            *limit,
		Workers:          *workers,
		IncludeCreatures: !*noCreatures,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "buildcombatdb: build: %v\n", err)
		os.Exit(1)
	}
	if err := combatdb.WriteDatabaseFile(*out, db, *pretty); err != nil {
		fmt.Fprintf(os.Stderr, "buildcombatdb: write output: %v\n", err)
		os.Exit(1)
	}

	report := cliReport{
		Output:     *out,
		CachePath:  db.Source.CachePath,
		CacheState: db.Source.CacheStatus,
		Counts:     db.Counts,
		Validation: db.Validation,
		Caveats:    db.Caveats,
		Source:     db.Source,
		Schema:     db.Schema,
	}
	if *reportPath != "" {
		if err := writeReport(*reportPath, report); err != nil {
			fmt.Fprintf(os.Stderr, "buildcombatdb: write report: %v\n", err)
			os.Exit(1)
		}
	}

	fmt.Printf("output=%s schema=%s v%d cache=%s hits=%d misses=%d\n", *out, db.Schema.Name, db.Schema.Version, db.Source.CacheStatus, db.Counts.CacheHits, db.Counts.CacheMisses)
	fmt.Printf("selected=%d spells=%d fusions=%d tier_groups=%d tier_infos=%d creatures=%d duel_modifiers=%d unsupported=%d errors=%d\n",
		db.Counts.SelectedMembers, db.Counts.Spells, db.Counts.FusionDefinitions, db.Counts.TierGroups, db.Counts.TierSpellInfos,
		db.Counts.Creatures, db.Counts.DuelModifiers, db.Counts.UnsupportedRecords, db.Counts.ExtractionErrors)
	fmt.Printf("direct_components=%d direct_estimates=%d dot=%d xpip=%d school_pip=%d enchantments=%d fusion_results=%d validation=%s\n",
		db.Counts.SpellsWithDirectDamage, db.Counts.SpellsWithDirectDamageEstimate, db.Counts.SpellsWithDOT, db.Counts.XPIPSpells, db.Counts.SchoolPipSpells,
		db.Counts.EnchantmentSpells, db.Counts.FusionResultSpells, db.Validation.Status)
	for _, check := range db.Validation.Checks {
		if check.Status == "warning" || check.Status == "error" {
			fmt.Printf("%s: %s (%d)\n", strings.ToUpper(check.Status), check.Name, check.Count)
		}
	}
	if *strict && db.Validation.Status != "pass" {
		os.Exit(1)
	}
}
