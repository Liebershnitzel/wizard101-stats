package combatdb

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"wizoracle/internal/gamedata"
)

// Options controls the extract/cache/assemble pipeline.
type Options struct {
	WADPath          string
	CachePath        string
	NoCache          bool
	Force            bool
	Limit            int
	Workers          int
	IncludeCreatures bool
	MaxIssues        int
	GeneratedAt      time.Time
}

type extractionOutcome struct {
	entry     gamedata.Entry
	artifacts []*Artifact
	err       error
	cacheHit  bool
}

// Build runs the complete pipeline: index Root.wad, reuse valid member-level
// normalized rows, decode/cache misses in parallel, link cross references, and
// validate the resulting database.  Build is read-only with respect to the
// archive.
func Build(opt Options) (*Database, error) {
	if opt.WADPath == "" {
		return nil, fmt.Errorf("WADPath required")
	}
	if opt.MaxIssues <= 0 {
		opt.MaxIssues = 100
	}
	if opt.GeneratedAt.IsZero() {
		opt.GeneratedAt = time.Now().UTC()
	} else {
		opt.GeneratedAt = opt.GeneratedAt.UTC()
	}
	a, err := gamedata.Open(opt.WADPath)
	if err != nil {
		return nil, err
	}
	defer a.Close()

	fingerprint := archiveFingerprint(a)
	entries := selectMembers(a, opt.Limit)
	if !opt.IncludeCreatures {
		filtered := entries[:0]
		for _, e := range entries {
			if kind, _ := classifyMember(e.Name); kind != memberCreature {
				filtered = append(filtered, e)
			}
		}
		entries = filtered
	}

	cachePath := opt.CachePath
	if opt.NoCache {
		cachePath = ""
	}
	cache, cacheStatus := loadCache(cachePath, fingerprint)
	if opt.Force {
		cache = newCache(fingerprint)
		cacheStatus = "forced"
	}

	workers := opt.Workers
	if workers <= 0 {
		workers = runtime.NumCPU()
		if workers > 8 {
			workers = 8
		}
	}
	if workers < 1 {
		workers = 1
	}

	outcomes := make([]extractionOutcome, len(entries))
	type job struct{ i int }
	jobs := make(chan job)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				e := entries[j.i]
				kind, _ := classifyMember(e.Name)
				artifacts, err := extractMember(a, e, kind)
				outcomes[j.i] = extractionOutcome{entry: e, artifacts: artifacts, err: err}
			}
		}()
	}
	misses := 0
	hits := 0
	go func() {
		defer close(jobs)
		for i, e := range entries {
			if artifacts, cachedErr, ok := lookupCache(cache, e); ok {
				var err error
				if cachedErr != "" {
					err = fmt.Errorf("%s", cachedErr)
				}
				outcomes[i] = extractionOutcome{entry: e, artifacts: artifacts, err: err, cacheHit: true}
				hits++
				continue
			}
			misses++
			jobs <- job{i}
		}
	}()
	wg.Wait()

	var artifacts []*Artifact
	var extractionErrors []ExtractionError
	for _, outcome := range outcomes {
		if outcome.entry.Name == "" {
			continue
		}
		if !outcome.cacheHit {
			storeCache(cache, outcome.entry, outcome.artifacts, outcome.err)
		}
		if outcome.err != nil {
			extractionErrors = append(extractionErrors, ExtractionError{Path: outcome.entry.Name, Index: outcome.entry.Index, Error: outcome.err.Error()})
		}
		artifacts = append(artifacts, outcome.artifacts...)
	}

	cacheWriteError := ""
	if cachePath != "" && (misses != 0 || cacheStatus != "hit") {
		if err := writeCache(cachePath, cache); err != nil {
			cacheWriteError = err.Error()
			extractionErrors = append(extractionErrors, ExtractionError{Path: "(cache)", Index: -1, Error: "cache write: " + err.Error()})
		}
	}

	db := &Database{
		Schema: SchemaInfo{
			Name:         "wizoracle.combatdb",
			Version:      SchemaVersion,
			Generator:    "buildcombatdb",
			GeneratedAt:  opt.GeneratedAt.Format(time.RFC3339),
			Compact:      true,
			CacheVersion: CacheVersion,
		},
		Source: SourceInfo{
			ArchivePath:     a.Path,
			ArchiveSize:     a.FileSize(),
			KIWADVersion:    a.Version,
			MemberCount:     len(a.Entries),
			IndexSHA256:     fingerprint,
			SelectedMembers: len(entries),
			CachePath:       cachePath,
			CacheStatus:     cacheStatus,
			CacheHits:       hits,
			CacheMisses:     misses,
		},
		ExtractionErrors: extractionErrors,
	}
	assembleArtifacts(db, artifacts)
	finalizeCountsAndValidation(db, hits, misses, cacheWriteError, opt.MaxIssues)
	return db, nil
}

func assembleArtifacts(db *Database, artifacts []*Artifact) {
	for _, art := range artifacts {
		if art == nil {
			continue
		}
		switch art.Kind {
		case ArtifactSpell:
			if art.Spell != nil {
				db.Spells = append(db.Spells, art.Spell)
			}
		case ArtifactFusion:
			if art.Fusion != nil {
				db.Fusions = append(db.Fusions, art.Fusion)
			}
		case ArtifactTierGroup:
			if art.TierGroup != nil {
				db.Tiered.Groups = append(db.Tiered.Groups, art.TierGroup)
			}
		case ArtifactTierInfo:
			if art.TierInfo != nil {
				db.Tiered.SpellInfos = append(db.Tiered.SpellInfos, art.TierInfo)
			}
		case ArtifactTierRetired:
			if art.TierRetired != nil {
				db.Tiered.Retired = art.TierRetired
			}
		case ArtifactDuelModifier:
			if art.DuelModifier != nil {
				db.DuelModifiers = append(db.DuelModifiers, art.DuelModifier)
			}
		case ArtifactCreature:
			if art.Creature != nil {
				db.Creatures = append(db.Creatures, art.Creature)
			}
		case ArtifactUnsupported:
			if art.Unsupported != nil {
				db.UnsupportedRecords = append(db.UnsupportedRecords, art.Unsupported)
			}
		}
	}
	sort.Slice(db.Spells, func(i, j int) bool { return db.Spells[i].Source.Path < db.Spells[j].Source.Path })
	sort.Slice(db.Fusions, func(i, j int) bool { return db.Fusions[i].Source.Path < db.Fusions[j].Source.Path })
	sort.Slice(db.DuelModifiers, func(i, j int) bool { return db.DuelModifiers[i].Source.Path < db.DuelModifiers[j].Source.Path })
	sort.Slice(db.Creatures, func(i, j int) bool { return db.Creatures[i].Source.Path < db.Creatures[j].Source.Path })
	sort.Slice(db.UnsupportedRecords, func(i, j int) bool {
		return db.UnsupportedRecords[i].Source.Path < db.UnsupportedRecords[j].Source.Path
	})
	sort.Slice(db.Tiered.Groups, func(i, j int) bool {
		if db.Tiered.Groups[i].Source.Path == db.Tiered.Groups[j].Source.Path {
			return db.Tiered.Groups[i].RecordIndex < db.Tiered.Groups[j].RecordIndex
		}
		return db.Tiered.Groups[i].Source.Path < db.Tiered.Groups[j].Source.Path
	})
	sort.Slice(db.Tiered.SpellInfos, func(i, j int) bool {
		if db.Tiered.SpellInfos[i].Source.Path == db.Tiered.SpellInfos[j].Source.Path {
			return db.Tiered.SpellInfos[i].RecordIndex < db.Tiered.SpellInfos[j].RecordIndex
		}
		return db.Tiered.SpellInfos[i].Source.Path < db.Tiered.SpellInfos[j].Source.Path
	})

	assignSpellIDs(db.Spells)
	assignFusionIDs(db.Fusions)
	assignDuelModifierIDs(db.DuelModifiers)
	assignCreatureIDs(db.Creatures)
	linkSpellsAndFusions(db)
	buildIndexes(db)
}

func shortPathHash(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:4])
}

func uniqueID(base, key string, duplicate bool) string {
	if base == "" {
		base = "unnamed"
	}
	if !duplicate {
		return base
	}
	return base + "#" + shortPathHash(key)
}

func assignSpellIDs(spells []*Spell) {
	counts := map[string]int{}
	for _, sp := range spells {
		counts[sp.Name]++
	}
	for _, sp := range spells {
		sp.ID = uniqueID(sp.Name, sp.Source.Path, counts[sp.Name] > 1)
	}
}

func assignFusionIDs(fusions []*Fusion) {
	counts := map[string]int{}
	for _, f := range fusions {
		counts[f.DebugName]++
	}
	for _, f := range fusions {
		f.ID = uniqueID(f.DebugName, f.Source.Path, counts[f.DebugName] > 1)
	}
}

func assignDuelModifierIDs(items []*DuelModifier) {
	counts := map[string]int{}
	for _, item := range items {
		counts[item.Name]++
	}
	for _, item := range items {
		item.ID = uniqueID(item.Name, item.Source.Path, counts[item.Name] > 1)
	}
}

func assignCreatureIDs(items []*Creature) {
	counts := map[string]int{}
	for _, item := range items {
		base := item.Kind + ":" + item.Name
		counts[base]++
	}
	for _, item := range items {
		base := item.Kind + ":" + item.Name
		item.ID = uniqueID(base, item.Source.Path, counts[base] > 1)
	}
}

func idsOf(spells []*Spell) []string {
	if len(spells) == 0 {
		return nil
	}
	out := make([]string, 0, len(spells))
	for _, sp := range spells {
		out = append(out, sp.ID)
	}
	return out
}

func linkSpellsAndFusions(db *Database) {
	byName := map[string][]*Spell{}
	byDisplayKey := map[string][]*Spell{}
	byFusionTemplate := map[uint32][]*Spell{}
	byAdjective := map[string][]*Spell{}
	for _, sp := range db.Spells {
		byName[sp.Name] = append(byName[sp.Name], sp)
		if sp.DisplayKey != "" {
			byDisplayKey[sp.DisplayKey] = append(byDisplayKey[sp.DisplayKey], sp)
		}
		if sp.FusionTemplateID != 0 {
			byFusionTemplate[sp.FusionTemplateID] = append(byFusionTemplate[sp.FusionTemplateID], sp)
		}
		for _, adj := range sp.Adjectives {
			byAdjective[adj] = append(byAdjective[adj], sp)
		}
	}
	for _, sp := range db.Spells {
		if sp.PreviousSpellName != "" {
			sp.PreviousSpellIDs = idsOf(byName[sp.PreviousSpellName])
		}
		for _, next := range sp.NextTierSpells {
			sp.NextTierSpellIDs = append(sp.NextTierSpellIDs, idsOf(byName[next])...)
		}
	}
	for _, f := range db.Fusions {
		if matches := byFusionTemplate[f.TemplateID]; len(matches) != 0 {
			f.ResultSpellIDs = idsOf(matches)
			f.ResultMatch = "spell_fusion_template_id"
		} else if f.DisplayKey != "" {
			if matches := byDisplayKey[f.DisplayKey]; len(matches) != 0 {
				f.ResultSpellIDs = idsOf(matches)
				f.ResultMatch = "display_key_fallback"
			}
		}
		linkIngredient(f.PrimaryIngredient, byAdjective, byName)
		linkIngredient(f.SecondaryIngredient, byAdjective, byName)
	}
}

func linkIngredient(ing *FusionIngredient, byAdjective, byName map[string][]*Spell) {
	if ing == nil {
		return
	}
	if ing.Adjective != "" {
		ing.CandidateSpellIDs = idsOf(byAdjective[ing.Adjective])
		if len(ing.CandidateSpellIDs) != 0 {
			ing.CandidateMatch = "adjective"
			return
		}
	}
	if ing.SpellTemplate != "" {
		ing.CandidateSpellIDs = idsOf(byName[ing.SpellTemplate])
		if len(ing.CandidateSpellIDs) != 0 {
			ing.CandidateMatch = "spell_template"
			return
		}
	}
	if ing.Adjective != "" {
		ing.CandidateMatch = "adjective_unmatched"
	} else if ing.SpellTemplate != "" {
		ing.CandidateMatch = "spell_template_unmatched"
	} else {
		ing.CandidateMatch = "no_identifier"
	}
}

func effectTreeHasEnchantmentSignal(effects []*Effect) bool {
	for _, e := range effects {
		if e == nil {
			continue
		}
		if strings.HasPrefix(e.Type, "kModifyCard") || e.EnchantmentTemplateID != 0 {
			return true
		}
		if effectTreeHasEnchantmentSignal(e.Effects) {
			return true
		}
	}
	return false
}

func isEnchantmentSpell(sp *Spell) bool {
	return strings.EqualFold(sp.TypeName, "Enchantment") || effectTreeHasEnchantmentSignal(sp.Effects)
}

func buildIndexes(db *Database) {
	for _, sp := range db.Spells {
		if isEnchantmentSpell(sp) {
			db.Indexes.EnchantmentSpells = append(db.Indexes.EnchantmentSpells, sp.ID)
		}
		if sp.FusionTemplateID != 0 || strings.HasPrefix(sp.Source.Path, "Spells/Fusion Spells/") {
			db.Indexes.FusionResultSpells = append(db.Indexes.FusionResultSpells, sp.ID)
		}
	}
}

func finalizeCountsAndValidation(db *Database, cacheHits, cacheMisses int, cacheWriteError string, maxIssues int) {
	c := &db.Counts
	c.SelectedMembers = db.Source.SelectedMembers
	c.CacheHits = cacheHits
	c.CacheMisses = cacheMisses
	c.Spells = len(db.Spells)
	c.FusionDefinitions = len(db.Fusions)
	c.TierGroups = len(db.Tiered.Groups)
	c.TierSpellInfos = len(db.Tiered.SpellInfos)
	c.DuelModifiers = len(db.DuelModifiers)
	c.Creatures = len(db.Creatures)
	c.UnsupportedRecords = len(db.UnsupportedRecords)
	c.ExtractionErrors = len(db.ExtractionErrors)
	c.FusionResultSpells = len(db.Indexes.FusionResultSpells)
	c.EnchantmentSpells = len(db.Indexes.EnchantmentSpells)

	unknownClassHashes := map[string]bool{}
	unknownProps, decodeErrs := countEntryDiagnostics(db, unknownClassHashes)
	c.UnknownPropertyFrames = unknownProps
	c.DecodeErrorFrames = decodeErrs
	c.UnknownObjectClassHashes = len(unknownClassHashes)

	for _, sp := range db.Spells {
		if sp.TemplateClass == "TieredSpellTemplate" {
			c.TieredSpellTemplates++
		}
		if sp.Cost != nil {
			if sp.Cost.XPip {
				c.XPIPSpells++
			}
			if len(sp.Cost.SchoolPips) != 0 {
				c.SchoolPipSpells++
			}
		}
		if sp.Damage != nil {
			if len(sp.Damage.Components) != 0 {
				c.SpellsWithDirectDamage++
			}
			if sp.Damage.Direct != nil {
				c.SpellsWithDirectDamageEstimate++
			}
			if len(sp.Damage.PerPip) != 0 {
				c.SpellsWithPerPipDamage++
			}
			if len(sp.Damage.OverTime) != 0 {
				c.SpellsWithDOT++
			}
		}
	}

	db.Validation = validateDatabase(db, maxIssues)
	db.Caveats = caveats()
}

func countUnknownEffectFields(effects []*Effect) (props, decodeErrors int, classes map[string]bool) {
	classes = map[string]bool{}
	var walk func(*Effect)
	walk = func(e *Effect) {
		if e == nil {
			return
		}
		if e.Class == "" {
			classes[e.ClassHash] = true
		}
		u, d := countUnknownAndErrors(e.UnknownFields)
		props += u
		decodeErrors += d
		for _, child := range e.Effects {
			walk(child)
		}
	}
	for _, e := range effects {
		walk(e)
	}
	return props, decodeErrors, classes
}

func countEntryDiagnostics(db *Database, unknownClassHashes map[string]bool) (props, decodeErrors int) {
	add := func(fields []UnknownField) {
		u, d := countUnknownAndErrors(fields)
		props += u
		decodeErrors += d
	}
	addSource := func(src SourceRef) {
		if src.ObjectClass == "" && src.ObjectClassHash != "" {
			unknownClassHashes[src.ObjectClassHash] = true
		}
	}
	for _, sp := range db.Spells {
		add(sp.UnknownFields)
		addSource(sp.Source)
		u, d, classes := countUnknownEffectFields(sp.Effects)
		props += u
		decodeErrors += d
		for h := range classes {
			unknownClassHashes[h] = true
		}
	}
	for _, f := range db.Fusions {
		add(f.UnknownFields)
		addSource(f.Source)
		if f.PrimaryIngredient != nil {
			add(f.PrimaryIngredient.UnknownFields)
		}
		if f.SecondaryIngredient != nil {
			add(f.SecondaryIngredient.UnknownFields)
		}
	}
	for _, x := range db.Tiered.Groups {
		add(x.UnknownFields)
		addSource(x.Source)
	}
	for _, x := range db.Tiered.SpellInfos {
		add(x.UnknownFields)
		addSource(x.Source)
	}
	if db.Tiered.Retired != nil {
		add(db.Tiered.Retired.UnknownFields)
		addSource(db.Tiered.Retired.Source)
	}
	for _, x := range db.DuelModifiers {
		add(x.UnknownFields)
		addSource(x.Source)
	}
	for _, x := range db.Creatures {
		add(x.UnknownFields)
		addSource(x.Source)
	}
	return props, decodeErrors
}

func validateDatabase(db *Database, maxIssues int) Validation {
	if maxIssues <= 0 {
		maxIssues = 100
	}
	vb := &validationBuilder{maxIssues: maxIssues}

	vb.check("extraction_errors", len(db.ExtractionErrors), len(db.ExtractionErrors) == 0,
		fmt.Sprintf("%d selected members failed extraction", len(db.ExtractionErrors)))
	for _, e := range db.ExtractionErrors {
		vb.issue("error", "extraction_error", e.Error, e.Path)
	}

	vb.check("unsupported_records", len(db.UnsupportedRecords), len(db.UnsupportedRecords) == 0,
		fmt.Sprintf("%d selected members were retained as explicit unsupported records", len(db.UnsupportedRecords)))
	for i, u := range db.UnsupportedRecords {
		if i >= 10 {
			break
		}
		vb.issue("warning", "unsupported_record", u.Reason, u.Source.Path)
	}

	missingCost, missingEffects := 0, 0
	nameCounts := map[string]int{}
	lowConfidenceDamage := 0
	for _, sp := range db.Spells {
		nameCounts[sp.Name]++
		if sp.Cost == nil {
			missingCost++
		}
		if len(sp.Effects) == 0 {
			missingEffects++
		}
		if sp.Damage != nil && sp.Damage.Direct != nil && sp.Damage.Direct.Confidence == "low" {
			lowConfidenceDamage++
		}
	}
	duplicateNames := 0
	for _, n := range nameCounts {
		if n > 1 {
			duplicateNames++
		}
	}
	vb.info("spells_missing_cost", missingCost, "spell rows without a decoded SpellRank cost object")
	vb.info("spells_missing_effects", missingEffects, "spell rows without decoded effect objects")
	vb.info("duplicate_spell_names", duplicateNames, "names disambiguated in IDs with source-path hash suffixes")
	vb.info("low_confidence_direct_damage", lowConfidenceDamage, "direct min/max rows explicitly marked low confidence")
	vb.info("unknown_property_frames", db.Counts.UnknownPropertyFrames, "unknown/undecoded BINd property frames preserved in entries")
	vb.info("decode_error_frames", db.Counts.DecodeErrorFrames, "recognized property frames whose guessed scalar decode failed")
	vb.info("unknown_object_class_hashes", db.Counts.UnknownObjectClassHashes, "distinct object class hashes without a curated or hash-correlated name")
	vb.info("cache", db.Counts.CacheHits+db.Counts.CacheMisses, fmt.Sprintf("member cache hits=%d misses=%d", db.Counts.CacheHits, db.Counts.CacheMisses))

	unmatchedFusions := 0
	unmatchedIngredients := 0
	for _, f := range db.Fusions {
		if len(f.ResultSpellIDs) == 0 {
			unmatchedFusions++
			if unmatchedFusions <= 10 {
				vb.issue("warning", "fusion_result_unmatched", "fusion definition has no linked result spell", f.Source.Path)
			}
		}
		for _, ing := range []*FusionIngredient{f.PrimaryIngredient, f.SecondaryIngredient} {
			if ing != nil && len(ing.CandidateSpellIDs) == 0 {
				unmatchedIngredients++
			}
		}
	}
	vb.check("fusion_results_unmatched", unmatchedFusions, unmatchedFusions == 0,
		fmt.Sprintf("%d fusion definitions have no result spell link", unmatchedFusions))
	vb.info("fusion_ingredients_unmatched", unmatchedIngredients, "fusion ingredients with no spell candidates by adjective/template name")

	unresolvedNext := 0
	for _, sp := range db.Spells {
		missing := len(sp.NextTierSpells)
		if len(sp.NextTierSpellIDs) >= missing {
			missing = 0
		} else {
			missing -= len(sp.NextTierSpellIDs)
		}
		unresolvedNext += missing
		if missing != 0 && unresolvedNext <= 10 {
			vb.issue("warning", "next_tier_unresolved", fmt.Sprintf("%d next-tier names did not resolve", missing), sp.Source.Path)
		}
	}
	vb.check("next_tier_names_unresolved", unresolvedNext, unresolvedNext == 0,
		fmt.Sprintf("%d next-tier name references did not resolve to spell rows", unresolvedNext))

	status := "pass"
	for _, check := range vb.checks {
		if check.Status == "error" {
			status = "error"
			break
		}
		if check.Status == "warning" {
			status = "warning"
		}
	}
	return Validation{Status: status, Checks: vb.checks, Issues: vb.issues}
}

type validationBuilder struct {
	checks    []Check
	issues    []Issue
	maxIssues int
}

func (vb *validationBuilder) check(name string, count int, pass bool, message string) {
	status := "pass"
	if !pass {
		status = "warning"
		if name == "extraction_errors" {
			status = "error"
		}
	}
	vb.checks = append(vb.checks, Check{Name: name, Status: status, Count: count, Message: message})
}

func (vb *validationBuilder) info(name string, count int, message string) {
	vb.checks = append(vb.checks, Check{Name: name, Status: "info", Count: count, Message: message})
}

func (vb *validationBuilder) issue(severity, code, message, path string) {
	if len(vb.issues) >= vb.maxIssues {
		return
	}
	vb.issues = append(vb.issues, Issue{Severity: severity, Code: code, Message: message, Path: path})
}

func caveats() []string {
	return []string{
		"Direct damage min/max is a conservative decode, not a client-verified combat simulation: fixed leaves are exact, one random pool is interpreted as alternatives, and one VariableSpellEffect pool is reported per pip where possible.",
		"Effects with kDamageOverTime/kDOT, num_rounds > 0, or param_per_round != 0 are placed in over_time rather than direct damage, even when their effect type is kDamage.",
		"Conditional, count-based, target-count, multiple-random-branch, and other dynamic damage semantics are not forced into aggregate min/max; their fixed components and unknown frames remain in the effect list.",
		"Tier number/variant is inferred from the conventional spell-name suffix. TieredSpells group/info scalar fields are exact client-string hash correlations decoded from opaque frames, not fields in gamedata's curated schema.",
		"Creature rows are identifier evidence, not complete combat actors: root templates include object/pet/mount visual templates, and ObjectData inclusion is limited to paths with a recognizable mob token. No deck, cheat, health, or stat resolution is claimed.",
		"m_PvP/m_PvE and related booleans are preserved as raw flag names when true; their exact availability semantics are not interpreted.",
		"display_key, description_key, and localization-style strings are archive keys; Locale/ strings are not resolved in this export.",
		"Spell/fusion/creature IDs are deterministic within an export. source.path is the canonical underlying identifier; duplicate display/internal names receive a short source-path hash suffix.",
		"Unknown-field hex prefixes and ASCII strings are bounded diagnostics supplied by internal/gamedata, not guaranteed complete payload bytes. Payload bit length and hash remain authoritative evidence that semantics are unsupported.",
		"Fusion result links prefer the authoritative m_spellFusion template id and fall back to display-key equality; unmatched definitions may represent dynamic fusion behavior or records outside the exported spell set.",
	}
}
