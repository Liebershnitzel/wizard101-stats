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
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/debuglog"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
	"wizoracle/internal/live"
	"wizoracle/internal/pe"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
	"wizoracle/internal/server"
	"wizoracle/internal/spelldb"
	"wizoracle/internal/update"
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
	demo      = flag.Bool("demo", false, "serve the unified Duel Oracle UI with synthetic PvE battle, auto-inferred stats, spell families, and battle log")
	demoLive  = flag.Bool("demo-live", false, "alias for -demo")
	listen    = flag.String("listen", "127.0.0.1:7357", "dashboard listen addr")
	poll      = flag.Duration("poll", 50*time.Millisecond, "state poll interval")
	hoverHUD  = flag.Bool("hover", true, "show Windows combat results and card forecasts")
	casterGID = flag.Uint64("caster", 0, "caster GID for predictions (0=auto: first player)")
	combatDB  = flag.String("combatdb", "", "combatdb JSON/gzip from buildcombatdb (default: $WIZORACLE_COMBATDB, then standard cache locations)")
	logDir    = flag.String("logdir", "logs", "directory for diagnostic log files (empty disables file logging)")
)

// attachCombatDB loads the mined spell database into the dashboard server
// when one is configured or discoverable.  Its absence never blocks live
// mode: the forecast/spell endpoints simply report the offline state.
func attachCombatDB(srv *server.Server) {
	db, path, err := server.LoadSpellDB(srv, *combatDB)
	switch {
	case err != nil:
		debuglog.Error("combatdb", "failed to load combatdb: %v", err)
		// Same contract as cmd/arena: an explicitly requested database that
		// fails to load is a usage error; auto-detection absence never is.
		if *combatDB != "" {
			fmt.Fprintf(os.Stderr, "combatdb: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("combatdb: %v (continuing without spell database)\n", err)
	case db == nil:
		debuglog.Warn("combatdb", "not found in default search paths; /api/spells* endpoints offline")
		fmt.Println("combatdb: not found; /api/spells* endpoints offline")
	default:
		debuglog.Info("combatdb", "loaded %d spells (%d indexed by template_id) from %s",
			len(db.Database.Spells), db.TemplateIDCount(), path)
		fmt.Printf("combatdb: %d spells (%d template IDs) loaded from %s\n",
			len(db.Database.Spells), db.TemplateIDCount(), path)
	}
}

var restarted bool

func oracleServer() *server.Server {
	srv := server.New(*listen)
	srv.Updates = func(addr net.Addr) http.Handler {
		return update.New(addr, restarted, func() {
			if sess := debuglog.Current(); sess != nil {
				sess.Close()
			}
			os.Exit(0)
		})
	}
	return srv
}

func main() {
	flag.Parse()
	addr, err := update.Resume()
	if err != nil {
		fatal("update restart: %v", err)
	}
	if addr != "" {
		*listen = addr
		restarted = true
	}
	if sess, err := debuglog.Init(*logDir, "oracle"); err != nil {
		fmt.Fprintf(os.Stderr, "oracle: warning: failed to init logs in %q: %v\n", *logDir, err)
	} else if sess != nil {
		defer sess.Close()
		cwd, _ := os.Getwd()
		debuglog.Info("boot", "oracle starting: os=%s arch=%s pid=%d cwd=%q args=%v",
			runtime.GOOS, runtime.GOARCH, os.Getpid(), cwd, os.Args[1:])
		debuglog.Info("boot", "logs folder: %s (latest.log, latest-locate.log, latest-snapshots.jsonl, latest-http.log)", sess.Dir)
	}
	switch {
	case *demo, *demoLive:
		runDemo()
	case *scanAudit:
		runScanAudit()
	case *harvest, *field != "", *classes, *audit, *objAudit:
		runOffline()
	default:
		runLive()
	}
}

func resolveExePath(procExe string) string {
	candidates := []string{
		*exePath,
		os.Getenv("WIZARD101_EXE"),
		procExe,
		`C:\ProgramData\KingsIsle Entertainment\Wizard101\Bin\WizardGraphicalClient.exe`,
		`C:\Program Files (x86)\Steam\steamapps\common\Wizard101\Bin\WizardGraphicalClient.exe`,
		`C:\Program Files\KingsIsle Entertainment\Wizard101\Bin\WizardGraphicalClient.exe`,
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			debuglog.Info("schema", "resolved WizardGraphicalClient.exe -> %q", c)
			return c
		}
	}
	return ""
}

func loadSchemaFrom(path string) (*schema.Schema, error) {
	if path == "" {
		return nil, fmt.Errorf("WizardGraphicalClient.exe not found (pass -exe or start Wizard101)")
	}
	t0 := time.Now()
	debuglog.Info("schema", "opening PE exe=%q", path)
	img, err := pe.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open exe %q: %w", path, err)
	}
	debuglog.Info("schema", "PE opened: imageBase=%#x sections=%d", img.ImageBase, len(img.Sections))
	sch, err := schema.Harvest(img)
	if err != nil {
		return nil, fmt.Errorf("harvest %q: %w", path, err)
	}
	fieldTotal := 0
	for _, c := range sch.Classes {
		fieldTotal += len(c.Fields)
	}
	debuglog.Info("schema", "harvest complete in %s: classes=%d fields=%d sites=%d registrar=%#x",
		time.Since(t0).Round(time.Millisecond), len(sch.Classes), fieldTotal, sch.Sites, sch.Registrar)
	return sch, nil
}

func loadSchema() *schema.Schema {
	path := resolveExePath("")
	sch, err := loadSchemaFrom(path)
	if err != nil {
		fatal("%v", err)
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
	path := resolveExePath("")
	if path == "" {
		fatal("-exe required: path to WizardGraphicalClient.exe")
	}
	img, err := pe.Open(path)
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

// A single visible hand identifies the player on the usual live client.
// An ambiguous first poll needs the local stat fingerprint to break ties.
func ambiguousHands(players []duel.Participant) bool {
	count, hands := 0, 0
	for _, p := range players {
		if p.IsPlayer {
			count++
			if len(p.Hand) > 0 {
				hands++
			}
		}
	}
	return count > 1 && hands != 1
}

func runLive() {
	pinned := false
	var fixedAddr uint64
	if *duelAddr != "" {
		if _, err := fmt.Sscanf(*duelAddr, "%x", &fixedAddr); err != nil {
			fatal("bad -dueladdr %q", *duelAddr)
		}
		pinned = true
		debuglog.Info("live", "duel pinned @ %#x", fixedAddr)
	}

	// A running client identifies custom installations (including Steam
	// libraries on other drives) before the first database and icon load.
	if os.Getenv("WIZARD101_EXE") == "" {
		path := *exePath
		if path == "" {
			if pid, err := proc.FindPID(*procName); err == nil {
				if game, err := proc.Attach(pid); err == nil {
					path = game.ExePath()
					game.Close()
				}
			}
		}
		if path != "" {
			os.Setenv("WIZARD101_EXE", path)
		}
	}
	srv := oracleServer()
	attachCombatDB(srv)
	eng := live.NewEngine(srv.SpellDB(), srv.Tracker(), srv.CombatLog())

	var hud hoverData
	if *hoverHUD {
		go runHover(&hud)
	}
	go func() {
		var (
			sch             *schema.Schema
			schPath         string
			pr              *proc.ProcessReader
			rd              *duel.Reader
			addr            = fixedAddr
			playerStatsAddr uint64
			lastStatsScan   time.Time
			scanAttempt     int
			pollCount       int
			lastSummarySig  string
			clientLog       combatlog.ClientLog
			lastFrame       []byte
			lastRefresh     time.Time
			lastLive        *duel.Snapshot
			localWizard     wizardSelector
			controls        combatControls
			journal         battleJournal
			report          *battleReport
			gamePID         uint32
		)
		defer func() {
			if pr != nil {
				pr.Close()
			}
		}()

		readPlayerStats := func(allowScan bool, recent *duel.Duel) *duel.Stats {
			if pr == nil || rd == nil {
				return nil
			}
			if playerStatsAddr != 0 {
				if s, err := rd.ReadCharacterStats(playerStatsAddr, recent); err == nil {
					return s
				}
				playerStatsAddr = 0
				// Reacquire a replaced object on the next eligible poll.
				lastStatsScan = time.Time{}
			}
			if !allowScan || time.Since(lastStatsScan) < 2*time.Second {
				return nil
			}
			lastStatsScan = time.Now()
			if sAddr, s, err := duel.LocatePlayerStats(pr, rd, recent); err == nil {
				playerStatsAddr = sAddr
				return s
			}
			return nil
		}

		publishStatus := func(event, msg string) {
			var recap *hoverHand
			lastFrame = nil
			var recent *duel.Duel
			if lastLive != nil {
				recent = lastLive.Duel
			}
			ps := readPlayerStats(event == "locate_miss", recent)
			status := &duel.Snapshot{
				PlayerStats:     ps,
				PlayerStatsAddr: playerStatsAddr,
				Err:             msg,
			}
			if lastLive != nil {
				status.LastAttack = lastLive.LastAttack
				status.LocalPlayerGID = lastLive.LocalPlayerGID
				final := clientLog.Read(lastLive.Duel)
				status.BladedAttacks = eng.FinishTurn(final)
				if *hoverHUD {
					journal.observe(lastLive, final, srv.EnemyName)
				}
				if *hoverHUD && (event == "duel_ended" || event == "duel_invalidated" || !journal.ended.IsZero()) {
					if journal.ended.IsZero() {
						journal.ended = time.Now()
					}
					if time.Since(journal.ended) < 10*time.Second {
						recap = withReport(gamePID, nil, journal.report(lastLive, srv.SpellDB(), srv.SpellArt, eng.CombatLog().DisplayEvents()))
					}
				}
			}
			hud.Store(recap)
			srv.Publish(status)
			if msg != lastSummarySig {
				lastSummarySig = msg
				debuglog.Info("live", "%s", msg)
				debuglog.Snapshot(event, map[string]any{"msg": msg, "has_player_stats": ps != nil})
			}
		}

		for {
			// Step 1: auto-wait for WizardGraphicalClient.exe and attach read-only.
			if pr == nil {
				var (
					pid uint32
					err error
				)
				if *pidFlag != "" {
					if _, e := fmt.Sscanf(*pidFlag, "%d", &pid); e != nil || pid == 0 {
						pid, err = proc.FindPID(*pidFlag)
					}
				} else {
					pid, err = proc.FindPID(*procName)
				}
				if err != nil {
					publishStatus("waiting_game", fmt.Sprintf("Waiting for Wizard101 (%s)", *procName))
					time.Sleep(2 * time.Second)
					continue
				}
				pr, err = proc.Attach(pid)
				if err != nil {
					publishStatus("attach_error", fmt.Sprintf("Attach failed for pid %d (try Run as Administrator): %v", pid, err))
					time.Sleep(3 * time.Second)
					continue
				}
				lo, hi := pr.Bounds()
				gamePID = pid
				controls = combatControls{}
				debuglog.Info("live", "attached pid=%d exe=%q base=%#x bounds=[%#x..%#x]", pid, pr.ExePath(), pr.ImageBase(), lo, hi)

				// Step 2: harvest schema automatically from running process or standard paths.
				exe := resolveExePath(pr.ExePath())
				if pr.ExePath() != "" {
					clientLog = combatlog.ClientLog{Path: filepath.Join(filepath.Dir(pr.ExePath()), "WizardClient.log")}
				}
				localWizard = wizardSelector{}
				if sch == nil || (exe != "" && exe != schPath) {
					loaded, serr := loadSchemaFrom(exe)
					if serr != nil {
						publishStatus("schema_error", fmt.Sprintf("Schema load failed: %v", serr))
						pr.Close()
						pr = nil
						time.Sleep(3 * time.Second)
						continue
					}
					sch = loaded
					schPath = exe
				}
				rd, err = duel.NewReader(pr, sch)
				if err != nil {
					publishStatus("reader_error", fmt.Sprintf("Reader init failed: %v", err))
					pr.Close()
					pr = nil
					time.Sleep(3 * time.Second)
					continue
				}
				publishStatus("attached", "Connected to Wizard101 · Locating battle")
			}

			// Step 3: locate an active duel object.
			battle := clientLog.LocalBattle()
			if addr == 0 {
				scanAttempt++
				debuglog.Debug("live", "LocateDuel attempt #%d…", scanAttempt)
				candidates, locErr := duel.LocateDuelCandidates(pr, rd, 32)
				found := localDuel(candidates, battle, *casterGID, rd.ReadDuel)
				if locErr != nil || found == 0 {
					// Verify game process is still alive.
					if _, e := proc.U32(pr, pr.ImageBase()); e != nil {
						debuglog.Warn("live", "lost process connection (%v) — detaching and waiting for Wizard101", e)
						pr.Close()
						pr = nil
						rd = nil
						lastLive = nil
						playerStatsAddr = 0
						lastStatsScan = time.Time{}
						scanAttempt = 0
						continue
					}
					publishStatus("locate_miss", "Waiting for live duel")
					time.Sleep(500 * time.Millisecond)
					continue
				}
				addr = found
				debuglog.Info("live", "locked onto duel @ %#x (attempt #%d)", addr, scanAttempt)
			}

			if !pinned {
				rep := rd.ValidateDuelCandidate(addr)
				if !rep.Valid {
					debuglog.Warn("live", "duel @ %#x invalidated (%s); waiting for next battle", addr, rep.Rejection)
					addr = 0
					publishStatus("duel_invalidated", "Waiting for live duel")
					continue
				}
			}

			started := time.Now()
			pollCount++
			d, readErr := rd.ReadDuel(addr)
			if readErr != nil {
				debuglog.Warn("live.poll", "ReadDuel @ %#x failed: %v", addr, readErr)
				if !pinned {
					addr = 0
					publishStatus("read_error", "Waiting for live duel")
					continue
				}
				publishStatus("read_error", readErr.Error())
				time.Sleep(*poll)
				continue
			}
			if !pinned && (d.Phase == 7 || !participating(d, battle, *casterGID, localWizard.duelID)) {
				debuglog.Info("live", "duel @ %#x ended (phase=Ended); waiting for next battle", addr)
				addr = 0
				localWizard = wizardSelector{}
				publishStatus("duel_ended", "Waiting for live duel")
				continue
			}

			// Joining mid-duel can skip the waiting-state stats scan. Allow
			// one discovery on an ambiguous attach, then use cached reads.
			ps := readPlayerStats(*casterGID == 0 && lastStatsScan.IsZero() && ambiguousHands(d.Participants), nil)
			caster := *casterGID
			if caster == 0 {
				caster = localWizard.choose(d, ps, playerStatsAddr)
				if caster == 0 && localWizard.previous != 0 {
					if time.Since(lastRefresh) < time.Second {
						time.Sleep(*poll - time.Since(started))
						continue
					}
					caster = localWizard.recoverMissing(d, ps, playerStatsAddr)
				}
			}
			if caster == 0 && !pinned {
				publishStatus("waiting_for_player", "Waiting for your wizard")
				time.Sleep(*poll)
				continue
			}
			controls.apply(gamePID, d, rd.Participant, *hoverHUD)
			results := clientLog.Read(d)
			// Use the hand owner's current stats for both change detection
			// and publication. A standalone scan can belong to a teammate.
			var player *duel.Participant
			var statsAddr uint64
			ps = nil
			for i := range d.Participants {
				p := &d.Participants[i]
				if p.IsPlayer && caster != 0 && p.GID == caster {
					player = p
					if p.GameStatsAddr != 0 {
						ps, statsAddr = &p.Stats, p.GameStatsAddr
					}
					break
				}
			}
			// Compare the full decoded state before forecast expansion. A card
			// swap or a changed modifier can leave every list length identical.
			frame, err := json.Marshal(duel.Snapshot{Duel: d, LocalPlayerGID: caster, PlayerStats: ps})
			if err == nil && len(results) == 0 && bytes.Equal(lastFrame, frame) && time.Since(lastRefresh) < time.Second {
				if *hoverHUD && d.PhaseName == "Planning" {
					hand := controls.hover(gamePID, pr, lastLive, srv.SpellDB(), hud.Load())
					hud.Store(withReport(gamePID, hand, report))
				}
				time.Sleep(*poll - time.Since(started))
				continue
			}
			lastFrame = frame
			lastRefresh = time.Now()
			if player != nil {
				player.PlayDeck = rd.ReadPlayDeck(player.Addr)
			}
			snap := eng.ProcessTurn(d, caster, results)
			snap.LocalPlayerGID = caster
			lastLive = snap
			if ps != nil {
				snap.PlayerStats = ps
				snap.PlayerStatsAddr = statsAddr
			}
			var partSig strings.Builder
			for _, p := range d.Participants {
				fmt.Fprintf(&partSig, "|%x:%d:%d,%d,%d:e%d:h%d",
					p.GID, p.HP, p.Pips.Normal, p.Pips.Power, p.Pips.Shadow, len(p.Effects), len(p.Hand))
			}
			sig := fmt.Sprintf("ok|addr=%#x|id=%#x|r=%d|ph=%d(%s)|parts=%d|caster=%#x|preds=%d%s",
				addr, d.DuelID, d.Round, d.Phase, d.PhaseName, len(d.Participants), caster, len(snap.Predictions), partSig.String())
			if sig != lastSummarySig {
				lastSummarySig = sig
				debuglog.Info("live.poll", "poll #%d state changed: %s", pollCount, sig)
				for idx, p := range d.Participants {
					debuglog.Debug("live.poll", "  part[%d] addr=%#x gid=%#x team=%d player=%v monster=%v minion=%v school=%d hp=%d/%d pips=(n=%d p=%d s=%d) effects=%d hand=%d statDmg=%.1f statRes=%.1f statPrc=%.1f",
						idx, p.Addr, p.GID, p.TeamID, p.IsPlayer, p.IsMonster, p.IsMinion, p.SchoolID,
						p.HP, p.MaxHP, p.Pips.Normal, p.Pips.Power, p.Pips.Shadow, len(p.Effects), len(p.Hand),
						p.Stats.StatDamage, p.Stats.StatResist, p.Stats.StatPierce)
					if len(p.Effects) == 0 && d.Round >= 2 {
						var nonEmpty []string
						for off := uint64(0x160); off <= 0x260; off += 8 {
							h, e1 := proc.U64(pr, p.Addr+off)
							c, e2 := proc.U64(pr, p.Addr+off+8)
							if e1 == nil && e2 == nil && h > 0x10000 && h < 0x7ff000000000 && c > 0 && c <= 64 {
								nonEmpty = append(nonEmpty, fmt.Sprintf("+0x%x(h=%#x,c=%d)", off, h, c))
							}
						}
						if len(nonEmpty) > 0 {
							debuglog.Debug("duel.effects.probe", "part[%d] @%#x non-empty list-like slots: %s", idx, p.Addr, strings.Join(nonEmpty, " "))
						}
					}
					if p.GID == caster && len(p.Hand) > 0 {
						var ids []string
						for _, c := range p.Hand {
							ids = append(ids, fmt.Sprintf("#%d(%s,enc=%d,pips=%d)", c.TemplateID, c.Name, c.EnchantID, c.PipCost))
						}
						debuglog.Debug("live.poll", "  player hand (%d): %s", len(p.Hand), strings.Join(ids, ", "))
					} else if p.GID == caster && len(p.Hand) == 0 && pollCount <= 3 {
						if hpPtr, e := proc.U64(pr, p.Addr+0x110); e == nil {
							debuglog.Debug("duel.hand", "local player @%#x m_pHand(+0x110)=%#x", p.Addr, hpPtr)
							if hpPtr > 0x10000 && hpPtr < 0x7ff000000000 {
								if b, be := proc.ReadBytes(pr, hpPtr, 0x100); be == nil {
									debuglog.Locate("hex dump *m_pHand @%#x:\n%s", hpPtr, debuglog.HexDump(hpPtr, b))
								}
							}
						}
						if dkPtr, e := proc.U64(pr, p.Addr+0x120); e == nil {
							debuglog.Debug("duel.hand", "local player @%#x m_pPlayDeck(+0x120)=%#x", p.Addr, dkPtr)
							if dkPtr > 0x10000 && dkPtr < 0x7ff000000000 {
								if b, be := proc.ReadBytes(pr, dkPtr, 0x100); be == nil {
									debuglog.Locate("hex dump *m_pPlayDeck @%#x:\n%s", dkPtr, debuglog.HexDump(dkPtr, b))
								}
							}
						}
					}
				}
				debuglog.Snapshot("duel_change", snap)
			}
			srv.Publish(snap)
			if *hoverHUD {
				journal.ended = time.Time{}
				journal.observe(snap, results, srv.EnemyName)
				report = journal.report(snap, srv.SpellDB(), srv.SpellArt, eng.CombatLog().DisplayEvents())
				hand := controls.hover(gamePID, pr, snap, srv.SpellDB(), nil)
				hud.Store(withReport(gamePID, hand, report))
			}
			time.Sleep(*poll - time.Since(started))
		}
	}()

	autoOpen := runtime.GOOS == "windows" && len(os.Args) == 1 && !restarted
	listener, err := net.Listen("tcp", *listen)
	if err != nil && autoOpen {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		fatal("server: %v", err)
	}
	url := "http://" + listener.Addr().String() + "/"
	fmt.Printf("Duel Oracle ready — open %s in your browser (press Ctrl+C to quit).\n", url)
	if autoOpen {
		go func() {
			if err := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), url).Run(); err != nil {
				debuglog.Debug("browser", "Open %s manually if needed: %v", url, err)
			}
		}()
	}
	if err := srv.Serve(listener); err != nil {
		fatal("server: %v", err)
	}
}

func runDemo() {
	runDemoLive()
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

	srv := oracleServer()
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
	debuglog.Error("fatal", format, args...)
	if s := debuglog.Current(); s != nil {
		s.Close()
	}
	fmt.Fprintf(os.Stderr, "oracle: "+format+"\n", args...)
	os.Exit(1)
}
