// Command oracle attaches read-only to WizardGraphicalClient.exe,
// reconstructs live duel state, predicts per-card damage, and serves
// a local web dashboard.
//
// Modes:
//
//	oracle -exe <path> -pid <pid|name>        live attach + dashboard
//	oracle -exe <path> -dueladdr 0x...        attach w/ known duel object
//	oracle -exe <path> -harvest               harvest schema, print summary
//	oracle -exe <path> -field m_roundNum      resolve one member offset
//	oracle -exe <path> -classes               list harvested classes
//	oracle -demo                              synthetic data, dashboard dev
package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"wizoracle/internal/damage"
	"wizoracle/internal/duel"
	"wizoracle/internal/pe"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
	"wizoracle/internal/server"
)

var (
	exePath   = flag.String("exe", "", "path to WizardGraphicalClient.exe (schema source)")
	pidFlag   = flag.String("pid", "", "process id or exe name to attach")
	procName  = flag.String("proc", "WizardGraphicalClient.exe", "process name")
	duelAddr  = flag.String("dueladdr", "", "known duel object address (hex)")
	harvest   = flag.Bool("harvest", false, "harvest schema and print summary")
	field     = flag.String("field", "", "resolve a single member name to offset")
	classes   = flag.Bool("classes", false, "list harvested class descriptors")
	audit     = flag.Bool("stats-audit", false, "audit binary evidence for stat/pip/container decoding")
	objAudit  = flag.Bool("object-audit", false, "audit binary evidence for card/hanging-effect object decoding")
	demo      = flag.Bool("demo", false, "open the practice arena with editable example rounds")
	listen    = flag.String("listen", "127.0.0.1:7357", "dashboard listen addr")
	poll      = flag.Duration("poll", 400*time.Millisecond, "state poll interval")
	casterGID = flag.Uint64("caster", 0, "caster GID for predictions (0=auto: first player)")
	combatDB  = flag.String("combatdb", "", "combatdb JSON/gzip from buildcombatdb (default: $WIZORACLE_COMBATDB, then standard cache locations)")
)

// attachCombatDB loads the mined spell database into the dashboard server
// when one is configured or discoverable.  Its absence never blocks live
// mode: the forecast/spell endpoints simply report the offline state.
func attachCombatDB(srv *server.Server) {
	db, path, err := server.LoadSpellDB(srv, *combatDB)
	switch {
	case err != nil:
		// Same contract as cmd/arena: an explicitly requested database that
		// fails to load is a usage error; auto-detection absence never is.
		if *combatDB != "" {
			fmt.Fprintf(os.Stderr, "combatdb: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("combatdb: %v (continuing without spell database)\n", err)
	case db == nil:
		fmt.Println("combatdb: not found; /api/spells* endpoints offline")
	default:
		fmt.Printf("combatdb: %d spells loaded from %s\n", len(db.Database.Spells), path)
	}
}

func main() {
	flag.Parse()
	switch {
	case *demo:
		runDemo()
	case *harvest, *field != "", *classes, *audit, *objAudit:
		runOffline()
	default:
		runLive()
	}
}

func loadSchema() *schema.Schema {
	if *exePath == "" {
		fatal("-exe required: path to WizardGraphicalClient.exe")
	}
	img, err := pe.Open(*exePath)
	if err != nil {
		fatal("open exe: %v", err)
	}
	sch, err := schema.Harvest(img)
	if err != nil {
		fatal("harvest: %v", err)
	}
	return sch
}

func runOffline() {
	img, err := pe.Open(*exePath)
	if err != nil {
		fatal("open exe: %v", err)
	}
	sch, err := schema.Harvest(img)
	if err != nil {
		fatal("harvest: %v", err)
	}
	switch {
	case *objAudit:
		runObjectAudit(img, sch)
	case *audit:
		runStatsAudit(sch)
	case *field != "":
		desc, f, err := schema.HarvestField(img, *field)
		if err != nil {
			fatal("%v", err)
		}
		fmt.Printf("%-44s desc=%#x off=%#x tag=%d\n", *field, desc, f.Offset, f.Tag)
	case *classes:
		descs := make([]uint64, 0, len(sch.Classes))
		for d := range sch.Classes {
			descs = append(descs, d)
		}
		sort.Slice(descs, func(i, j int) bool { return descs[i] < descs[j] })
		for _, d := range descs {
			c := sch.Classes[d]
			names := make([]string, 0, len(c.Fields))
			for n := range c.Fields {
				names = append(names, n)
			}
			sort.Strings(names)
			fmt.Printf("%#x  (%d fields)\n    %s\n", d, len(c.Fields), strings.Join(names, " "))
		}
	default:
		n := 0
		for _, c := range sch.Classes {
			n += len(c.Fields)
		}
		fmt.Printf("schema: %d classes, %d fields\n", len(sch.Classes), n)
		for _, want := range []struct {
			desc uint64
			name string
		}{
			{duel.DuelDesc, "Duel"}, {duel.ParticipantDesc, "CombatParticipant"}, {duel.StatBlockDesc, "StatBlock"},
		} {
			if c, ok := sch.ClassForDesc(want.desc); ok {
				fmt.Printf("  %-18s desc=%#x fields=%d\n", want.name, want.desc, len(c.Fields))
			} else {
				fmt.Printf("  %-18s desc=%#x MISSING\n", want.name, want.desc)
			}
		}
	}
}

func runObjectAudit(img *pe.Image, sch *schema.Schema) {
	a, err := duel.AuditObjects(img, sch)
	if err != nil {
		fatal("object audit: %v", err)
	}
	fmt.Printf("object audit — build %s\n", a.Build)

	fmt.Println("\n== precise hanging-effect (SpellEffect) layout ==")
	printLayout(a.EffectLayout)
	fmt.Println("\n== precise card (Spell) layout ==")
	printLayout(a.CardLayout)
	if len(a.Missing) > 0 {
		fmt.Println("\nfields not precisely re-decoded (bulk-harvest values retained):")
		for cls, names := range a.Missing {
			fmt.Printf("  %s: %s\n", cls, strings.Join(names, " "))
		}
	}
	if len(a.HarvestCorrections) > 0 {
		fmt.Println("\n== bulk-harvest corrections proven by precise decoding ==")
		for _, c := range a.HarvestCorrections {
			fmt.Println("  " + c)
		}
	}
	fmt.Printf("\n== effect-type enum (%d values) ==\n", len(a.EffectEnums))
	printEnum(a.EffectEnums)
	fmt.Printf("\n== disposition enum (%d values) ==\n", len(a.DispositionEnum))
	printEnum(a.DispositionEnum)
	fmt.Printf("\n== effect-target enum (%d values) ==\n", len(a.EffectTargetEnum))
	printEnum(a.EffectTargetEnum)
	fmt.Printf("\n== combat-result enum (%d values) ==\n", len(a.ResultTypeEnum))
	printEnum(a.ResultTypeEnum)

	fmt.Println("\n== findings ==")
	for _, f := range a.Findings {
		fmt.Printf("\n[%s] %s\n  %s\n", f.Confidence, f.Topic, f.Summary)
		for _, ev := range f.Evidence {
			fmt.Println("  evidence: " + ev)
		}
		if len(f.Details) > 0 {
			keys := make([]string, 0, len(f.Details))
			for k := range f.Details {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				fmt.Printf("    %-34s %s\n", k, f.Details[k])
			}
		}
		if f.Limitations != "" {
			fmt.Println("  LIMITATIONS: " + f.Limitations)
		}
	}
}

func printLayout(lay map[string]uint32) {
	names := make([]string, 0, len(lay))
	for n := range lay {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return lay[names[i]] < lay[names[j]] })
	for _, n := range names {
		fmt.Printf("  +%#05x %s\n", lay[n], n)
	}
}

func printEnum(m map[int64]string) {
	vals := make([]int64, 0, len(m))
	for v := range m {
		vals = append(vals, v)
	}
	sort.Slice(vals, func(i, j int) bool { return vals[i] < vals[j] })
	for _, v := range vals {
		fmt.Printf("  %-40s = %d\n", m[v], v)
	}
}

func runStatsAudit(sch *schema.Schema) {
	fmt.Println("DML registration audit")
	fmt.Println("note: harvested 'tag' is the property-flags argument, not a scalar/container type tag")
	for _, x := range []struct {
		label string
		desc  uint64
	}{
		{"Duel", duel.DuelDesc}, {"CombatParticipant", duel.ParticipantDesc},
		{"WizGameStats", duel.StatBlockDesc}, {"WizardStatTable", 0x1434c0a90}, {"PipCount", 0x1434ff3d0},
	} {
		c, ok := sch.ClassForDesc(x.desc)
		if !ok {
			fmt.Printf("\n%s desc=%#x MISSING\n", x.label, x.desc)
			continue
		}
		fmt.Printf("\n%s desc=%#x fields=%d\n", x.label, x.desc, len(c.Fields))
		fs := make([]schema.Field, 0, len(c.Fields))
		for _, f := range c.Fields {
			fs = append(fs, f)
		}
		sort.Slice(fs, func(i, j int) bool { return fs[i].Offset < fs[j].Offset })
		interesting := map[string]bool{"m_dmgBonusPercent": true, "m_dmgBonusPercentAll": true, "m_dmgReducePercent": true, "m_criticalHitRatingBySchool": true, "m_statVector": true, "m_statType": true, "m_modifyAll": true, "m_schoolName": true, "m_pipCount": true, "m_genericPips": true, "m_powerPips": true, "m_shadowPips": true, "m_flatParticipantList": true, "m_hangingEffects": true, "m_pGameStats": true, "m_statDamage": true, "m_statResist": true, "m_statPierce": true, "m_archmasteryPoints": true}
		for _, f := range fs {
			if !interesting[f.Name] && x.label != "WizardStatTable" && x.label != "PipCount" {
				continue
			}
			fmt.Printf("  %-36s +%#05x flags=%#x %-16s %-18s %-6s callee=%#x %s\n", f.Name, f.Offset, f.Flags, f.Kind, f.TypeName, f.Confidence, f.Callee, f.Evidence)
		}
	}
	fmt.Println("\nsemantics: 0x18-byte type = MSVC vector; 0x10-byte type = list; vector<float> evidence is high confidence. School-index assignment remains positional inference unless enum-backed evidence is added.")
}

func runLive() {
	sch := loadSchema()
	var pr *proc.ProcessReader
	var err error
	if *pidFlag != "" {
		var pid uint32
		if _, e := fmt.Sscanf(*pidFlag, "%d", &pid); e == nil && pid > 0 {
			pr, err = proc.Attach(pid)
		} else {
			pid, e := proc.FindPID(*pidFlag)
			if e != nil {
				fatal("find %q: %v", *pidFlag, e)
			}
			pr, err = proc.Attach(pid)
		}
	} else {
		pid, e := proc.FindPID(*procName)
		if e != nil {
			fatal("find %s: %v (game running?)", *procName, e)
		}
		pr, err = proc.Attach(pid)
	}
	if err != nil {
		fatal("attach: %v", err)
	}
	defer pr.Close()
	fmt.Printf("attached: base=%#x\n", pr.ImageBase())

	rd, err := duel.NewReader(pr, sch)
	if err != nil {
		fatal("reader: %v", err)
	}

	var addr uint64
	if *duelAddr != "" {
		if _, err := fmt.Sscanf(*duelAddr, "%x", &addr); err != nil {
			fatal("bad -dueladdr %q", *duelAddr)
		}
	} else {
		fmt.Println("scanning for duel object…")
		addr, err = duel.LocateDuel(pr, rd)
		if err != nil {
			fatal("locate: %v", err)
		}
	}
	fmt.Printf("duel @ %#x\n", addr)

	srv := server.New(*listen)
	attachCombatDB(srv)
	go func() {
		for {
			snap := rd.Snapshot(addr)
			if snap.Duel != nil {
				caster := *casterGID
				if caster == 0 {
					for _, p := range snap.Duel.Participants {
						if p.IsPlayer {
							caster = p.GID
							break
						}
					}
				}
				snap.Predictions = damage.Predict(snap.Duel, caster)
			}
			srv.Publish(snap)
			time.Sleep(*poll)
		}
	}()
	if err := srv.Run(); err != nil {
		fatal("server: %v", err)
	}
}

func runDemo() {
	d := &duel.Duel{
		DuelID: 0xdeadbeef, Round: 3, IsPVP: true,
		ScalarDamage: 1.0, ScalarPierce: 1.0, ResistLimit: 100,
	}
	caster := duel.Participant{
		GID: 0x1001, TeamID: 0, IsPlayer: true, Name: "You (Fire)",
		HP: 3200, MaxHP: 4000, SchoolID: 1,
		Pips:  duel.PipSet{Normal: 4, Power: 2},
		Stats: duel.Stats{DamagePct: 95, Pierce: 22, StatDamage: 95, StatPierce: 22, CritRating: 380, BlockRating: 60},
		Effects: []duel.Effect{
			{Kind: "charm", Name: "Fire Blade", AmountPct: 35, DamageType: 1},
			{Kind: "charm", Name: "Elemental Blade", AmountPct: 35},
			{Kind: "charm", Name: "Weakness", AmountPct: -25},
		},
		Hand: []duel.Card{
			{Name: "Helephant", TemplateID: 101, BaseMin: 625, BaseMax: 705, DamageType: 1, PipCost: 6},
			{Name: "Meteor Strike", TemplateID: 102, BaseMin: 305, BaseMax: 345, DamageType: 1, PipCost: 4},
			{Name: "Frost Giant (off)", TemplateID: 103, BaseMin: 475, BaseMax: 475, DamageType: 2, PipCost: 5},
		},
		MaxHandSize: 7,
	}
	e1 := duel.Participant{
		GID: 0x2001, TeamID: 1, Name: "Storm Titan", IsMonster: true,
		HP: 9000, MaxHP: 14000, SchoolID: 3,
		Pips:  duel.PipSet{Normal: 6},
		Stats: duel.Stats{ResistPct: 48, StatResist: 48, StatDamage: 120, BlockRating: 500},
		Effects: []duel.Effect{
			{Kind: "ward", Name: "Fire Trap", AmountPct: 30, DamageType: 1},
			{Kind: "ward", Name: "Shield -80%", AmountPct: -80},
		},
	}
	e2 := duel.Participant{
		GID: 0x2002, TeamID: 1, Name: "Minion Lancer", IsMinion: true,
		HP: 800, MaxHP: 1500, SchoolID: 6,
		Stats: duel.Stats{ResistPct: 12, StatResist: 12},
	}
	d.Participants = []duel.Participant{caster, e1, e2}

	srv := server.New(*listen)
	attachCombatDB(srv)
	go func() {
		for {
			snap := &duel.Snapshot{Duel: d}
			snap.Predictions = damage.Predict(d, caster.GID)
			srv.Publish(snap)
			time.Sleep(time.Second)
		}
	}()
	if err := srv.RunDemo(); err != nil {
		fatal("server: %v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "oracle: "+format+"\n", args...)
	os.Exit(1)
}
