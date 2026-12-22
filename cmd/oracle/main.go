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

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
	"wizoracle/internal/live"
	"wizoracle/internal/pe"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
	"wizoracle/internal/server"
	"wizoracle/internal/spelldb"
)

var (
	exePath   = flag.String("exe", "", "path to WizardGraphicalClient.exe (schema source)")
	pidFlag   = flag.String("pid", "", "process id or exe name to attach")
	procName  = flag.String("proc", "WizardGraphicalClient.exe", "process name")
	duelAddr  = flag.String("dueladdr", "", "known duel object address (hex)")
	harvest   = flag.Bool("harvest", false, "harvest schema and print summary")
	field     = flag.String("field", "", "resolve a single member name to offset")
	classes   = flag.Bool("classes", false, "list harvested class descriptors")
	audit     = flag.Bool("stats-audit", false, "audit binary evidence for stat/pip/container decoding (plus live dump when -pid or -dueladdr given)")
	objAudit  = flag.Bool("object-audit", false, "audit binary evidence for card/hanging-effect object decoding")
	scanAudit = flag.Bool("scan-audit", false, "attach read-only and print all duel candidate validation reports")
	demo      = flag.Bool("demo", false, "open the practice arena with editable example rounds")
	demoLive  = flag.Bool("demo-live", false, "serve the live monitor dashboard (internal/server/web) with synthetic PvE duel, spell families, beliefs, and battle log")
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
	case *demoLive:
		runDemoLive()
	case *scanAudit:
		runScanAudit()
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

func attachConfiguredProcess() *proc.ProcessReader {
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
	return pr
}

func runScanAudit() {
	sch := loadSchema()
	pr := attachConfiguredProcess()
	defer pr.Close()
	fmt.Printf("attached: base=%#x\n", pr.ImageBase())
	rd, err := duel.NewReader(pr, sch)
	if err != nil {
		fatal("reader: %v", err)
	}
	cands, err := duel.LocateDuelCandidates(pr, rd, 64)
	if err != nil {
		fatal("scan audit: %v", err)
	}
	if len(cands) == 0 {
		fmt.Println("scan audit: no valid duel candidates found (no active duel)")
		return
	}
	fmt.Printf("scan audit: %d candidate(s)\n", len(cands))
	for i, c := range cands {
		fmt.Printf("[%d] addr=%#x valid=%v score=%d phase=%d(%s) round=%d parts=%d teams=%d player=%v gamestats=%v",
			i, c.Addr, c.Valid, c.Score, c.Phase, c.PhaseName, c.Round, c.ParticipantCount, c.TeamCount, c.HasPlayer, c.HasValidGameStats)
		if c.Rejection != "" {
			fmt.Printf(" reject=%q", c.Rejection)
		}
		fmt.Println()
		if len(c.Checks) > 0 {
			fmt.Printf("    checks: %s\n", strings.Join(c.Checks, ", "))
		}
	}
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
		if *pidFlag != "" || *duelAddr != "" {
			runLiveStatsAudit(sch)
		}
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

func runLiveStatsAudit(sch *schema.Schema) {
	posNames := []string{"balance", "death", "fire", "ice", "life", "myth", "storm"}
	pr := attachConfiguredProcess()
	defer pr.Close()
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
		addr, err = duel.LocateDuel(pr, rd)
		if err != nil {
			fmt.Printf("\nlive stats audit: %v\n", err)
			return
		}
	}
	d, err := rd.ReadDuel(addr)
	if err != nil {
		fmt.Printf("\nlive stats audit: read duel @ %#x failed: %v\n", addr, err)
		return
	}
	fmt.Printf("\n== live WizGameStats audit @ duel %#x (round=%d phase=%s) ==\n", addr, d.Round, d.PhaseName)
	dumpVec := func(label string, v duel.FloatVector, pct bool) {
		if !v.Valid {
			fmt.Printf("  %-26s INVALID (%s)\n", label, v.Evidence)
			return
		}
		fmt.Printf("  %-26s count=%d\n", label, v.Count)
		for i, x := range v.Values {
			pos := fmt.Sprintf("idx[%d]", i)
			if i < len(posNames) {
				pos = fmt.Sprintf("idx[%d]=%s?", i, posNames[i])
			}
			if pct {
				fmt.Printf("    %-18s raw=%-10.4f x100=%-10.2f\n", pos, x, x*100)
			} else {
				fmt.Printf("    %-18s raw=%-10.4f\n", pos, x)
			}
		}
	}
	for _, p := range d.Participants {
		fmt.Printf("\nparticipant gid=%#x player=%v team=%d hp=%d/%d gameStats=%#x unitScale=%s schoolOrder=%s\n",
			p.GID, p.IsPlayer, p.TeamID, p.HP, p.MaxHP, p.GameStatsAddr, p.Stats.UnitScale, p.Stats.SchoolOrderStatus)
		fmt.Printf("  scalars: statDmg=%.4f statRes=%.4f statPrc=%.4f dmgAll=%.4f resAll=%.4f prcAll=%.4f accAll=%.4f critAll=%.4f blkAll=%.4f\n",
			p.Stats.StatDamage, p.Stats.StatResist, p.Stats.StatPierce,
			p.Stats.DamageAllPct, p.Stats.ResistAllPct, p.Stats.PierceAllPct,
			p.Stats.AccuracyAllPct, p.Stats.CritRatingAll, p.Stats.BlockRatingAll)
		dumpVec("m_dmgBonusPercent", p.Stats.DamageByIndex, true)
		dumpVec("m_dmgBonusFlat", p.Stats.DamageFlatByIndex, false)
		dumpVec("m_accBonusPercent", p.Stats.AccuracyByIndex, true)
		dumpVec("m_apBonusPercent", p.Stats.PierceByIndex, true)
		dumpVec("m_dmgReducePercent", p.Stats.ResistByIndex, true)
		dumpVec("m_dmgReduceFlat", p.Stats.ResistFlatByIndex, false)
		dumpVec("m_criticalHitRating", p.Stats.CritRatingByIndex, false)
		dumpVec("m_blockRating", p.Stats.BlockRatingByIndex, false)
		dumpVec("m_pipConversionPercent", p.Stats.PipConversionByIndex, true)
	}
}

func runLive() {
	sch := loadSchema()
	pr := attachConfiguredProcess()
	defer pr.Close()
	fmt.Printf("attached: base=%#x\n", pr.ImageBase())

	rd, err := duel.NewReader(pr, sch)
	if err != nil {
		fatal("reader: %v", err)
	}

	pinned := false
	var addr uint64
	if *duelAddr != "" {
		if _, err := fmt.Sscanf(*duelAddr, "%x", &addr); err != nil {
			fatal("bad -dueladdr %q", *duelAddr)
		}
		pinned = true
		fmt.Printf("duel pinned @ %#x\n", addr)
	}

	srv := server.New(*listen)
	attachCombatDB(srv)
	eng := live.NewEngine(srv.SpellDB(), srv.Tracker(), srv.CombatLog())

	go func() {
		for {
			if addr == 0 {
				srv.Publish(&duel.Snapshot{Err: "no active duel (waiting for battle...)"})
				found, locErr := duel.LocateDuel(pr, rd)
				if locErr != nil {
					time.Sleep(2 * time.Second)
					continue
				}
				addr = found
				fmt.Printf("duel @ %#x\n", addr)
			}

			if !pinned && !rd.ValidateDuelCandidate(addr).Valid {
				fmt.Printf("duel @ %#x ended or invalidated; waiting for next battle\n", addr)
				addr = 0
				continue
			}

			d, readErr := rd.ReadDuel(addr)
			if readErr != nil {
				if !pinned {
					fmt.Printf("duel @ %#x unreadable (%v); waiting for next battle\n", addr, readErr)
					addr = 0
					continue
				}
				srv.Publish(&duel.Snapshot{Err: readErr.Error()})
				time.Sleep(*poll)
				continue
			}
			if !pinned && d.Phase == 7 {
				fmt.Printf("duel @ %#x ended (phase=Ended); waiting for next battle\n", addr)
				addr = 0
				continue
			}

			caster := *casterGID
			if caster == 0 {
				for _, p := range d.Participants {
					if p.IsPlayer {
						caster = p.GID
						break
					}
				}
			}
			srv.Publish(eng.ProcessSnapshot(d, caster))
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
	eng := live.NewEngine(srv.SpellDB(), srv.Tracker(), srv.CombatLog())
	go func() {
		for {
			srv.Publish(eng.ProcessSnapshot(d, caster.GID))
			time.Sleep(time.Second)
		}
	}()
	if err := srv.RunDemo(); err != nil {
		fatal("server: %v", err)
	}
}

func builtInDemoSpellDB() *spelldb.DB {
	return spelldb.New(&combatdb.Database{
		Spells: []*combatdb.Spell{
			{
				ID: "Helephant", TemplateID: 101, Name: "Helephant", School: "Fire", Accuracy: 75,
				Cost: &combatdb.PipCost{RegularPips: 6},
				Damage: &combatdb.DamageSummary{
					Direct: &combatdb.DamageEstimate{Min: 625, Max: 705, School: "Fire", Confidence: "high", Method: "fixed"},
				},
			},
			{
				ID: "Vampire", TemplateID: 102, Name: "Vampire", School: "Death", Accuracy: 85,
				Cost: &combatdb.PipCost{RegularPips: 4},
				Damage: &combatdb.DamageSummary{
					Direct:     &combatdb.DamageEstimate{Min: 350, Max: 350, School: "Death", Confidence: "high", Method: "fixed"},
					Components: []combatdb.DamageComponent{{EffectType: "kStealHealth", Amount: 350, School: "Death"}},
				},
				Effects: []*combatdb.Effect{{Type: "kStealHealth", Param: 350, HealModifier: 0.5}},
			},
			{
				ID: "Satyr", TemplateID: 103, Name: "Satyr", School: "Life", Accuracy: 90,
				Cost:    &combatdb.PipCost{RegularPips: 4},
				Effects: []*combatdb.Effect{{Type: "kHeal", Param: 860}},
			},
			{
				ID: "Fire Elf", TemplateID: 104, Name: "Fire Elf", School: "Fire", Accuracy: 75,
				Cost: &combatdb.PipCost{RegularPips: 2},
				Damage: &combatdb.DamageSummary{
					Direct:   &combatdb.DamageEstimate{Min: 65, Max: 65, School: "Fire", Confidence: "high", Method: "fixed"},
					OverTime: []combatdb.DamageComponent{{EffectType: "kDamageOverTime", Amount: 270, NumRounds: 3, School: "Fire"}},
				},
			},
			{
				ID: "Minotaur", TemplateID: 105, Name: "Minotaur", School: "Myth", Accuracy: 80,
				Cost: &combatdb.PipCost{RegularPips: 5},
				Damage: &combatdb.DamageSummary{
					Direct: &combatdb.DamageEstimate{Min: 455, Max: 455, School: "Myth", Confidence: "high", Method: "fixed_multi_component_sum"},
					Components: []combatdb.DamageComponent{
						{EffectType: "kDamage", Amount: 65, School: "Myth"},
						{EffectType: "kDamage", Amount: 390, School: "Myth"},
					},
				},
			},
			{
				ID: "Tempest", TemplateID: 106, Name: "Tempest", School: "Storm", Accuracy: 70,
				Cost: &combatdb.PipCost{XPip: true},
				Damage: &combatdb.DamageSummary{
					PerPip: []combatdb.PipDamage{{Pips: 1, Min: 80, Max: 80}},
				},
			},
			{
				ID: "Shadow Gambit", TemplateID: 107, Name: "Shadow Gambit", School: "Shadow", Accuracy: 80,
				Cost: &combatdb.PipCost{RegularPips: 3},
				Damage: &combatdb.DamageSummary{
					Components: []combatdb.DamageComponent{{EffectType: "kDamage", Amount: 400, School: "Shadow"}},
				},
				Effects: []*combatdb.Effect{{Class: "ConditionalSpellEffect", Type: "kDamage", Param: 400}},
			},
			{
				ID: "Epic", TemplateID: 2001, Name: "Epic", School: "Sun",
				Effects: []*combatdb.Effect{{Type: "kModifyCardDamage", Param: 300}},
			},
		},
	})
}

func runDemoLive() {
	d := &duel.Duel{
		DuelID: 0xdeadcafe, Round: 3, Phase: 2, PhaseName: "Planning", PlanningTimer: 22,
		IsPVP: false, ScalarDamage: 1.0, ScalarPierce: 1.0, ResistLimit: 100,
	}
	caster := duel.Participant{
		GID: 0x1001, TeamID: 0, IsPlayer: true, Name: "Ignis (Fire)",
		HP: 3420, MaxHP: 4200, SchoolID: 1, MobLevel: 160,
		Pips: duel.PipSet{
			Normal: 2, Power: 3, Shadow: 1,
			School: map[string]int{"fire": 1, "death": 1},
		},
		Archmastery: &duel.ArchmasteryState{Points: 4, MaxPoints: 6, SchoolID: 1, Confidence: "medium"},
		Stats: duel.Stats{
			DamagePct: 165, StatDamage: 165, Pierce: 32, StatPierce: 32,
			CritRating: 580, BlockRating: 410, HealOutPct: 25, UnitScale: "percent_points",
		},
		Effects: []duel.Effect{
			{Kind: "charm", Name: "Fireblade", AmountPct: 35, DamageType: 1},
			{Kind: "charm", Name: "Elemental Blade", AmountPct: 35},
			{Kind: "charm", Name: "Weakness", AmountPct: -25},
		},
		Hand: []duel.Card{
			{Name: "Helephant", TemplateID: 101, EnchantID: 2001, BaseMin: 625, BaseMax: 705, DamageType: 1, PipCost: 6},
			{Name: "Vampire", TemplateID: 102, DamageType: 6, PipCost: 4},
			{Name: "Satyr", TemplateID: 103, DamageType: 5, PipCost: 4},
			{Name: "Fire Elf", TemplateID: 104, DamageType: 1, PipCost: 2},
			{Name: "Minotaur", TemplateID: 105, DamageType: 4, PipCost: 5},
			{Name: "Tempest", TemplateID: 106, DamageType: 3, PipCost: 0},
			{Name: "Shadow Gambit", TemplateID: 107, DamageType: 11, PipCost: 3},
		},
		MaxHandSize: 7,
	}
	e1 := duel.Participant{
		GID: 0x2001, TeamID: 1, Name: "Storm Titan", IsMonster: true, IsBoss: true,
		HP: 1450, MaxHP: 14000, SchoolID: 3, MobLevel: 160,
		Pips:  duel.PipSet{Normal: 2, Power: 3},
		Stats: duel.Stats{StatDamage: 120, BlockRating: 400, UnitScale: "percent_points"},
		Effects: []duel.Effect{
			{Kind: "ward", Name: "Fire Trap", AmountPct: 30, DamageType: 1},
			{Kind: "ward", Name: "Tower Shield", AmountPct: -50},
			{Kind: "prism", Name: "Fire Prism", DamageType: 1},
		},
	}
	e2 := duel.Participant{
		GID: 0x2002, TeamID: 1, Name: "Minion Lancer", IsMinion: true,
		HP: 980, MaxHP: 1800, SchoolID: 6, MobLevel: 150,
		Pips:  duel.PipSet{Normal: 3},
		Stats: duel.Stats{StatResist: 12, ResistPct: 12, UnitScale: "percent_points"},
	}
	d.Participants = []duel.Participant{caster, e1, e2}

	srv := server.New(*listen)
	attachCombatDB(srv)
	if srv.SpellDB() == nil {
		srv.SetSpellDB(builtInDemoSpellDB(), "built-in demo", nil)
	}
	eng := live.NewEngine(srv.SpellDB(), srv.Tracker(), srv.CombatLog())

	critFalse := false
	_, _ = eng.RecordObservation(infer.Observation{
		ID: "demo-r1", EncounterID: "duel-0xdeadcafe", Round: 1, Sequence: 1,
		State: infer.StateSnapshot{
			Spell:  infer.SpellSnapshot{Spell: combat.Spell{Name: "Fire Blast", School: combat.SchoolFire, Min: 1000, Max: 1000, Accuracy: 100}, TemplateID: 901},
			Caster: infer.CasterSnapshot{Caster: combat.Caster{Level: 160}, ParticipantID: "0x1001"},
			Target: infer.TargetSnapshot{Target: combat.Target{HP: 14000, Level: 160}, ParticipantID: "0x2001"},
			Rules:  combat.DefaultRules(),
		},
		Hidden:  []infer.HiddenStat{infer.HiddenResist},
		Outcome: infer.Outcome{Hit: true, Damage: 520, Critical: &critFalse},
	})
	_, _ = eng.RecordObservation(infer.Observation{
		ID: "demo-r2", EncounterID: "duel-0xdeadcafe", Round: 2, Sequence: 2,
		State: infer.StateSnapshot{
			Spell:  infer.SpellSnapshot{Spell: combat.Spell{Name: "Sun Bolt", School: combat.SchoolFire, Min: 500, Max: 500, Accuracy: 100}, TemplateID: 902},
			Caster: infer.CasterSnapshot{Caster: combat.Caster{Level: 160}, ParticipantID: "0x1001"},
			Target: infer.TargetSnapshot{Target: combat.Target{HP: 1800, Level: 150, Resist: 12}, ParticipantID: "0x2002"},
			Rules:  combat.DefaultRules(),
		},
		Hidden:  []infer.HiddenStat{infer.HiddenResist},
		Outcome: infer.Outcome{Hit: true, Damage: 441, Tolerance: 1, Critical: &critFalse},
	})

	snap := eng.ProcessSnapshot(d, caster.GID)
	srv.Publish(snap)
	if err := srv.Run(); err != nil {
		fatal("server: %v", err)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "oracle: "+format+"\n", args...)
	os.Exit(1)
}
