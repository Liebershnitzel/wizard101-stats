package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/debuglog"
	"wizoracle/internal/gamedata"
	"wizoracle/internal/spelldb"
)

// The server optionally carries one indexed combat database.  Every endpoint
// degrades honestly when it is absent: search/detail answer 503 and the
// practice page keeps its classic local fallback.  Nothing about the offline
// configuration is an error.

// SetSpellDB attaches one indexed database plus the path it came from.
// searched is retained for the status endpoint so operators can see which
// default locations were probed.  A nil db is the explicit offline state.
func (s *Server) SetSpellDB(db *spelldb.DB, path string, searched []string) {
	s.spellMu.Lock()
	defer s.spellMu.Unlock()
	s.spells = db
	s.spellPath = path
	s.spellSearched = searched
}

// SpellDB returns the attached database or nil.
func (s *Server) SpellDB() *spelldb.DB {
	s.spellMu.RLock()
	defer s.spellMu.RUnlock()
	return s.spells
}

func (s *Server) spellDBState() (db *spelldb.DB, path string, searched []string) {
	s.spellMu.RLock()
	defer s.spellMu.RUnlock()
	return s.spells, s.spellPath, s.spellSearched
}

// LoadSpellDB resolves, loads, indexes, and attaches the combat database in
// one step.  It is the shared wiring used by cmd/arena and cmd/oracle.
//
// Resolution order: explicit argument (typically a flag), then the
// WIZORACLE_COMBATDB environment variable, then the default candidate
// locations (working directory, executable directory, user cache). If none
// exists, build once from an installed game before the live engine starts.
func LoadSpellDB(s *Server, explicit string) (db *spelldb.DB, path string, err error) {
	raw, path, searched, err := spelldb.LoadResolved(explicit)
	if err != nil {
		return nil, path, err
	}
	if raw == nil {
		wad := gamedata.FindRootWAD()
		if wad == "" {
			s.SetSpellDB(nil, "", searched)
			return nil, "", nil
		}
		debuglog.Info("combatdb", "Building Combat DB from %s for first use…", wad)
		raw, err = combatdb.Build(combatdb.Options{WADPath: wad, NoCache: true, IncludeCreatures: true})
		if err != nil {
			return nil, "", fmt.Errorf("build Combat DB from %s: %w", wad, err)
		}
		if err := spelldb.Validate(raw); err != nil {
			return nil, "", fmt.Errorf("validate Combat DB from %s: %w", wad, err)
		}
		cache, cacheErr := os.UserCacheDir()
		if cacheErr == nil {
			path = filepath.Join(cache, "wizoracle", "combatdb.json.gz")
			cacheErr = combatdb.WriteDatabaseFile(path, raw, false)
		}
		if cacheErr != nil {
			debuglog.Warn("combatdb", "Could not save Combat DB, using in-memory copy: %v", cacheErr)
			path = wad + " (in memory)"
		}
	}
	db = spelldb.New(raw)
	s.loadArt()
	s.SetSpellDB(db, path, searched)
	return db, path, nil
}

// ---- wire shapes ----

// spellSummary is the compact per-row shape used by search results and the
// live snapshot enrichment.  It carries the honest damage projection metadata
// but never the full effect tree.
type spellSummary struct {
	IconURL         string             `json:"icon_url,omitempty"`
	Modifiers       []liveModifier     `json:"modifiers,omitempty"`
	ID              string             `json:"id"`
	Name            string             `json:"name"`
	School          string             `json:"school,omitempty"`
	SecondarySchool string             `json:"secondary_school,omitempty"`
	TypeName        string             `json:"type_name,omitempty"`
	Accuracy        int32              `json:"accuracy"`
	Cost            *combatdb.PipCost  `json:"cost,omitempty"`
	Damage          *damageSummary     `json:"damage,omitempty"`
	Tier            *combatdb.TierInfo `json:"tier,omitempty"`
	Flags           []string           `json:"flags,omitempty"`
	Collections     []string           `json:"collections,omitempty"`
	Source          string             `json:"source"`
}

type liveModifier struct {
	Type   string `json:"type"`
	Param  int32  `json:"param"`
	School string `json:"damage_school,omitempty"`
}

func (s *Server) liveSummary(db *spelldb.DB, sp *combatdb.Spell) spellSummary {
	row := s.summarizeSpell(db, sp)
	for _, effect := range sp.Effects {
		if effect != nil && strings.HasPrefix(effect.Type, "kModify") {
			row.Modifiers = append(row.Modifiers, liveModifier{effect.Type, effect.Param, effect.DamageSchool})
		}
	}
	return row
}

type damageSummary struct {
	Min        int32  `json:"min"`
	Max        int32  `json:"max"`
	School     string `json:"school,omitempty"`
	Target     string `json:"target,omitempty"`
	Confidence string `json:"confidence"`
	Method     string `json:"method"`
	// InputType and Supported mirror the conservative forecast-input mapping
	// so list consumers can tell exact rows from per-pip/drain/complex rows
	// without fetching every detail.
	InputType   string `json:"input_type"`
	Supported   bool   `json:"supported"`
	HasOverTime bool   `json:"has_over_time,omitempty"`
	PerPip      bool   `json:"per_pip,omitempty"`
}

func summarizeDamage(sp *combatdb.Spell, input spelldb.ForecastInput) *damageSummary {
	if sp.Damage == nil {
		return nil
	}
	out := &damageSummary{
		InputType:   input.Type,
		Supported:   input.Supported,
		HasOverTime: len(sp.Damage.OverTime) != 0,
		PerPip:      len(sp.Damage.PerPip) != 0,
	}
	if sp.Damage.Direct != nil {
		out.Min = sp.Damage.Direct.Min
		out.Max = sp.Damage.Direct.Max
		out.School = sp.Damage.Direct.School
		out.Target = sp.Damage.Direct.Target
		out.Confidence = sp.Damage.Direct.Confidence
		out.Method = sp.Damage.Direct.Method
	}
	return out
}

func (s *Server) summarizeSpell(db *spelldb.DB, sp *combatdb.Spell) spellSummary {
	input := spelldb.MapForecastInput(sp)
	return spellSummary{
		IconURL:         s.spellIcon(db, sp),
		ID:              sp.ID,
		Name:            sp.Name,
		School:          sp.School,
		SecondarySchool: sp.SecondarySchool,
		TypeName:        sp.TypeName,
		Accuracy:        sp.Accuracy,
		Cost:            sp.Cost,
		Damage:          summarizeDamage(sp, input),
		Tier:            sp.Tier,
		Flags:           sp.Flags,
		Collections:     sp.Collections,
		Source:          sp.Source.Path,
	}
}

// ingredientRef is the fusion-ingredient shape exposed to future UI.  The raw
// unknown-field diagnostics stay out of the API surface.
type ingredientRef struct {
	Adjective         string   `json:"adjective,omitempty"`
	SpellTemplate     string   `json:"spell_template,omitempty"`
	Quantity          int32    `json:"quantity,omitempty"`
	CandidateSpellIDs []string `json:"candidate_spell_ids,omitempty"`
	CandidateMatch    string   `json:"candidate_match,omitempty"`
}

func summarizeIngredient(ing *combatdb.FusionIngredient) *ingredientRef {
	if ing == nil {
		return nil
	}
	return &ingredientRef{
		Adjective:         ing.Adjective,
		SpellTemplate:     ing.SpellTemplate,
		Quantity:          ing.Quantity,
		CandidateSpellIDs: ing.CandidateSpellIDs,
		CandidateMatch:    ing.CandidateMatch,
	}
}

type fusionRef struct {
	ID                  string         `json:"id"`
	TemplateID          uint32         `json:"template_id"`
	DebugName           string         `json:"debug_name"`
	ResultSpellIDs      []string       `json:"result_spell_ids,omitempty"`
	ResultMatch         string         `json:"result_match"`
	PrimaryIngredient   *ingredientRef `json:"primary_ingredient,omitempty"`
	SecondaryIngredient *ingredientRef `json:"secondary_ingredient,omitempty"`
	Source              string         `json:"source"`
}

func summarizeFusion(f *combatdb.Fusion) fusionRef {
	return fusionRef{
		ID:                  f.ID,
		TemplateID:          f.TemplateID,
		DebugName:           f.DebugName,
		ResultSpellIDs:      f.ResultSpellIDs,
		ResultMatch:         f.ResultMatch,
		PrimaryIngredient:   summarizeIngredient(f.PrimaryIngredient),
		SecondaryIngredient: summarizeIngredient(f.SecondaryIngredient),
		Source:              f.Source.Path,
	}
}

// tierDetail is the additive tier/tiered-spell metadata block.  The parsed
// name-suffix tier is labeled name-inferred inside the combatdb schema
// already; group linkage is best-effort evidence, not a claim.
type tierDetail struct {
	Number           int           `json:"number,omitempty"`
	Variant          string        `json:"variant,omitempty"`
	NameInferred     bool          `json:"name_inferred,omitempty"`
	TierOneSpellName string        `json:"tier_one_spell_name,omitempty"`
	GroupIndex       *int32        `json:"group_index,omitempty"`
	Group            *tierGroupRef `json:"group,omitempty"`
	PreviousSpellIDs []string      `json:"previous_spell_ids,omitempty"`
	NextTierSpellIDs []string      `json:"next_tier_spell_ids,omitempty"`
	Infos            []tierInfoRef `json:"infos,omitempty"`
}

type tierInfoRef struct {
	SpellName        string `json:"spell_name,omitempty"`
	GroupIndex       int32  `json:"group_index"`
	TierOneSpellName string `json:"tier_one_spell_name,omitempty"`
}

type tierGroupRef struct {
	RecordIndex  int      `json:"record_index"`
	TierOneSpell string   `json:"tier_one_spell,omitempty"`
	Adjectives   []string `json:"adjectives,omitempty"`
	ReturnRate   uint32   `json:"return_rate,omitempty"`
}

func buildTierDetail(db *spelldb.DB, sp *combatdb.Spell) *tierDetail {
	out := &tierDetail{
		PreviousSpellIDs: sp.PreviousSpellIDs,
		NextTierSpellIDs: sp.NextTierSpellIDs,
	}
	empty := true
	if sp.Tier != nil {
		out.Number = sp.Tier.Number
		out.Variant = sp.Tier.Variant
		out.NameInferred = sp.Tier.NameInferred
		empty = false
	}
	for _, info := range db.TierInfos(sp.Name) {
		out.Infos = append(out.Infos, tierInfoRef{
			SpellName:        info.SpellName,
			GroupIndex:       info.GroupIndex,
			TierOneSpellName: info.TierOneSpellName,
		})
		if out.TierOneSpellName == "" {
			out.TierOneSpellName = info.TierOneSpellName
		}
		if out.GroupIndex == nil {
			idx := info.GroupIndex
			out.GroupIndex = &idx
		}
		empty = false
	}
	if out.GroupIndex != nil {
		if g := db.TierGroup(*out.GroupIndex); g != nil {
			out.Group = &tierGroupRef{
				RecordIndex:  g.RecordIndex,
				TierOneSpell: g.TierOneSpell,
				Adjectives:   g.Adjectives,
				ReturnRate:   g.ReturnRate,
			}
			if out.TierOneSpellName == "" {
				out.TierOneSpellName = g.TierOneSpell
			}
		}
	}
	if len(out.PreviousSpellIDs) != 0 || len(out.NextTierSpellIDs) != 0 {
		empty = false
	}
	if empty {
		return nil
	}
	return out
}

type fusionDetail struct {
	TemplateID  uint32      `json:"template_id,omitempty"`
	Definitions []fusionRef `json:"definitions,omitempty"`
	UsedIn      []string    `json:"used_in,omitempty"`
}

func buildFusionDetail(db *spelldb.DB, sp *combatdb.Spell) *fusionDetail {
	out := &fusionDetail{TemplateID: sp.FusionTemplateID}
	seen := map[string]bool{}
	for _, f := range db.FusionsProducing(sp.ID) {
		if seen[f.ID] {
			continue
		}
		seen[f.ID] = true
		out.Definitions = append(out.Definitions, summarizeFusion(f))
	}
	// The authoritative forward link: this spell names its own fusion
	// template id even when the result-linking pass did not close the loop.
	if f := db.FusionForSpell(sp); f != nil && !seen[f.ID] {
		seen[f.ID] = true
		out.Definitions = append(out.Definitions, summarizeFusion(f))
	}
	for _, f := range db.FusionsUsing(sp.ID) {
		out.UsedIn = append(out.UsedIn, f.ID)
	}
	if len(out.Definitions) == 0 && len(out.UsedIn) == 0 && sp.FusionTemplateID == 0 {
		return nil
	}
	return out
}

// spellDetail is the full single-spell payload: the extracted row itself,
// the conservative combat input mapping, and the tier/fusion linkage kept
// for future UI.
type spellDetail struct {
	Spell         *combatdb.Spell       `json:"spell"`
	Summary       spellSummary          `json:"summary"`
	ForecastInput spelldb.ForecastInput `json:"forecast_input"`
	Tier          *tierDetail           `json:"tier,omitempty"`
	Fusion        *fusionDetail         `json:"fusion,omitempty"`
}

func (s *Server) buildSpellDetail(db *spelldb.DB, sp *combatdb.Spell) spellDetail {
	return spellDetail{
		Spell:         sp,
		Summary:       s.summarizeSpell(db, sp),
		ForecastInput: spelldb.MapForecastInput(sp),
		Tier:          buildTierDetail(db, sp),
		Fusion:        buildFusionDetail(db, sp),
	}
}

// ---- handlers ----

func (s *Server) handleCombatDBStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	db, path, searched := s.spellDBState()
	if db == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"loaded":   false,
			"searched": searched,
			"env":      spelldb.EnvPath,
			"hint":     "For custom installations, set WIZARD101_ROOT_WAD to the path of Root.wad and restart.",
		})
		return
	}
	src := db.Database.Source
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded":            true,
		"path":              path,
		"schema":            db.Database.Schema,
		"counts":            db.Database.Counts,
		"validation_status": db.Database.Validation.Status,
		"generated_at":      db.Database.Schema.GeneratedAt,
		"source_archive":    src.ArchivePath,
		"archive_index_sha": src.IndexSHA256,
		"caveats":           db.Database.Caveats,
	})
}

func parseIntParam(r *http.Request, key string) (*int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", key, err)
	}
	return &v, nil
}

func parseBoolParam(r *http.Request, key string) (*bool, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return nil, nil
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", key, err)
	}
	return &v, nil
}

func parseSearchQuery(r *http.Request) (spelldb.SearchQuery, error) {
	var q spelldb.SearchQuery
	var err error
	values := r.URL.Query()
	q.Text = values.Get("q")
	q.School = values.Get("school")
	q.Type = values.Get("type")
	q.Collection = values.Get("collection")
	if q.MinCost, err = parseIntParam(r, "min_cost"); err != nil {
		return q, err
	}
	if q.MaxCost, err = parseIntParam(r, "max_cost"); err != nil {
		return q, err
	}
	if q.XPip, err = parseBoolParam(r, "x_pip"); err != nil {
		return q, err
	}
	if damaging := values.Get("damaging"); damaging != "" {
		v, err := strconv.ParseBool(damaging)
		if err != nil {
			return q, fmt.Errorf("damaging: %v", err)
		}
		q.Damaging = v
	}
	var limit, offset *int
	if limit, err = parseIntParam(r, "limit"); err != nil {
		return q, err
	}
	if offset, err = parseIntParam(r, "offset"); err != nil {
		return q, err
	}
	if limit != nil {
		q.Limit = *limit
	}
	if offset != nil {
		q.Offset = *offset
	}
	return q, nil
}

func (s *Server) handleSpellSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	db := s.SpellDB()
	if db == nil {
		writeError(w, http.StatusServiceUnavailable, "combatdb not loaded")
		return
	}
	q, err := parseSearchQuery(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rows, total := db.Search(q)
	out := make([]spellSummary, 0, len(rows))
	for _, sp := range rows {
		out = append(out, s.summarizeSpell(db, sp))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded":  true,
		"total":   total,
		"offset":  q.Offset,
		"results": out,
	})
}

func (s *Server) handleSpellDetail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	db := s.SpellDB()
	if db == nil {
		writeError(w, http.StatusServiceUnavailable, "combatdb not loaded")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/spells/")
	id = strings.TrimSpace(id)
	if id == "" {
		writeError(w, http.StatusBadRequest, "spell id required")
		return
	}
	sp := db.SpellByID(id)
	if sp == nil {
		// Exact ids are canonical, but an exact case-insensitive name is an
		// unambiguous convenience for live callers holding card names.
		if matches := db.SpellsByName(id); len(matches) == 1 {
			sp = matches[0]
		}
	}
	if sp == nil {
		writeError(w, http.StatusNotFound, "no spell with id or unique name "+strconv.Quote(id))
		return
	}
	writeJSON(w, http.StatusOK, s.buildSpellDetail(db, sp))
}

type lookupRequest struct {
	Names []string `json:"names"`
	IDs   []string `json:"ids,omitempty"`
}

type lookupEntry struct {
	Match  string       `json:"match"`
	Detail *spellDetail `json:"detail,omitempty"`
}

// handleSpellLookup is the batch exact-name resolution used by the practice
// hydration and by live card-name matching.  Names match case-insensitively
// or not at all: there is no fuzzy guessing that could attach the wrong
// spell's numbers to a card.
func (s *Server) handleSpellLookup(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if r.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	db := s.SpellDB()
	if db == nil {
		writeError(w, http.StatusServiceUnavailable, "combatdb not loaded")
		return
	}
	var req lookupRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(req.Names) > 512 || len(req.IDs) > 512 {
		writeError(w, http.StatusBadRequest, "at most 512 names/ids per lookup")
		return
	}
	results := map[string]*lookupEntry{}
	for _, name := range req.Names {
		key := strings.TrimSpace(name)
		if key == "" {
			continue
		}
		if _, done := results[key]; done {
			continue
		}
		if sp := db.LookupName(key); sp != nil {
			detail := s.buildSpellDetail(db, sp)
			results[key] = &lookupEntry{Match: "exact_name", Detail: &detail}
		} else {
			results[key] = &lookupEntry{Match: "none"}
		}
	}
	ids := map[string]*lookupEntry{}
	for _, id := range req.IDs {
		key := strings.TrimSpace(id)
		if key == "" {
			continue
		}
		if sp := db.SpellByID(key); sp != nil {
			detail := s.buildSpellDetail(db, sp)
			ids[key] = &lookupEntry{Match: "id", Detail: &detail}
		} else {
			ids[key] = &lookupEntry{Match: "none"}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded":  true,
		"results": results,
		"ids":     ids,
	})
}

func (s *Server) handleFusions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	db := s.SpellDB()
	if db == nil {
		writeError(w, http.StatusServiceUnavailable, "combatdb not loaded")
		return
	}
	text := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	out := []fusionRef{}
	for _, f := range db.Database.Fusions {
		if f == nil {
			continue
		}
		if text != "" && !strings.Contains(strings.ToLower(f.ID), text) &&
			!strings.Contains(strings.ToLower(f.DebugName), text) {
			continue
		}
		out = append(out, summarizeFusion(f))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded":  true,
		"total":   len(out),
		"results": out,
	})
}

type tieredGroupOut struct {
	tierGroupRef
	Spells []string `json:"spells,omitempty"`
}

func (s *Server) handleTiered(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	db := s.SpellDB()
	if db == nil {
		writeError(w, http.StatusServiceUnavailable, "combatdb not loaded")
		return
	}
	// Aggregate tiered spell info rows under their group index.  The linkage
	// is the decoded group index, exposed as best-effort evidence.
	byGroup := map[int32][]string{}
	var ungrouped []string
	for _, info := range db.Database.Tiered.SpellInfos {
		if info == nil || info.SpellName == "" {
			continue
		}
		byGroup[info.GroupIndex] = append(byGroup[info.GroupIndex], info.SpellName)
	}
	groups := []tieredGroupOut{}
	for _, g := range db.Database.Tiered.Groups {
		if g == nil {
			continue
		}
		idx := int32(g.RecordIndex)
		spells := byGroup[idx]
		delete(byGroup, idx)
		groups = append(groups, tieredGroupOut{
			tierGroupRef: tierGroupRef{
				RecordIndex:  g.RecordIndex,
				TierOneSpell: g.TierOneSpell,
				Adjectives:   g.Adjectives,
				ReturnRate:   g.ReturnRate,
			},
			Spells: spells,
		})
	}
	for _, rest := range byGroup {
		ungrouped = append(ungrouped, rest...)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"loaded":    true,
		"total":     len(groups),
		"groups":    groups,
		"ungrouped": ungrouped,
	})
}

// ---- live snapshot enrichment ----

// enrichSnapshotJSON post-processes the marshaled duel snapshot, attaching
// combatdb spell summaries keyed by exact card name.  internal/duel's types
// are deliberately untouched; the enrichment is additive on the wire and
// older dashboards ignore it.
func (s *Server) enrichSnapshotJSON(raw []byte) []byte {
	db := s.SpellDB()
	beliefs := s.Tracker().Beliefs()
	events := s.CombatLog().DisplayEvents()
	if db == nil && len(beliefs) == 0 && len(events) == 0 {
		return raw
	}
	var doc map[string]any
	// Preserve 64-bit participant IDs across the enrichment round trip.
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&doc); err != nil {
		return raw
	}
	changed := false
	if db != nil {
		names := map[string]bool{}
		tids := map[uint32]bool{}
		collectCard := func(card map[string]any) {
			if card["cloaked"] == true {
				return
			}
			// Hanging effects carry the enchantment ID even after the card
			// has left the hand. Keep its artwork available to the dashboard.
			if id := templateID(card["enchant_id"]); id != 0 && card["enchant_name"] == nil {
				if sp := db.SpellByTemplateID(id); sp != nil && sp.Name != "" {
					card["enchant_name"] = sp.Name
					tids[id] = true
				}
			}
			if enchant, ok := card["enchant_name"].(string); ok && enchant != "" {
				names[enchant] = true
			}
			if name, ok := card["name"].(string); ok && strings.TrimSpace(name) != "" {
				names[name] = true
			}
			tid := templateID(card["template_id"])
			if tid == 0 {
				tid = templateID(card["spell_id"])
			}
			if tid != 0 {
				tids[tid] = true
				if icon := s.spellIcon(db, db.SpellByTemplateID(tid)); icon != "" {
					card["icon_url"] = icon
					changed = true
				}
			}
		}
		collect := func(hand any) {
			list, ok := hand.([]any)
			if !ok {
				return
			}
			for _, item := range list {
				if card, ok := item.(map[string]any); ok {
					collectCard(card)
				}
			}
		}
		if draws, ok := doc["draws"].(map[string]any); ok {
			collect(draws["received"])
			collect(draws["next"])
		}
		// Keep pip costs available after the original cast leaves the log.
		if previews, ok := doc["ally_previews"].([]any); ok {
			for _, item := range previews {
				preview, _ := item.(map[string]any)
				if name, _ := preview["spell_name"].(string); name != "" {
					names[name] = true
				}
			}
		}
		if predictions, ok := doc["predictions"].([]any); ok {
			for _, item := range predictions {
				pred, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if card, ok := pred["card"].(map[string]any); ok {
					collectCard(card)
				}
			}
		}
		if last, ok := doc["last_attack"].(map[string]any); ok {
			if card, ok := last["card"].(map[string]any); ok {
				collectCard(card)
			}
		}
		if duelDoc, ok := doc["duel"].(map[string]any); ok {
			collect(duelDoc["globals"])
			// Preserve costs and icons for the current duel's event history.
			duelID := fmt.Sprint(duelDoc["duel_id"])
			for _, event := range events {
				if event.SpellName != "" &&
					strconv.FormatUint(event.DuelID, 10) == duelID {
					names[event.SpellName] = true
				}
			}
			if participants, ok := duelDoc["participants"].([]any); ok {
				for _, item := range participants {
					participant, ok := item.(map[string]any)
					if !ok {
						continue
					}
					collect(participant["hand"])
					collect(participant["effects"])
					collect(participant["active_dots"])
					if s.art != nil && participant["is_player"] != true {
						portrait := s.art.Enemy(templateID(participant["template_id"]))
						if portrait.Name != "" {
							participant["name"] = portrait.Name
							changed = true
						}
						if portrait.URL != "" {
							participant["portrait_url"] = portrait.URL
							changed = true
						}
					}
				}
			}
		}
		matched := map[string]spellSummary{}
		for name := range names {
			if sp := db.LookupName(name); sp != nil {
				matched[name] = s.liveSummary(db, sp)
			}
		}
		for tid := range tids {
			if sp := db.SpellByTemplateID(tid); sp != nil {
				if _, dup := matched[sp.Name]; !dup {
					matched[sp.Name] = s.liveSummary(db, sp)
				}
			}
		}
		if len(matched) > 0 || (s.art != nil && doc["duel"] != nil) {
			doc["combatdb"] = map[string]any{"spells": matched, "school_icons": s.schools, "pip_icons": s.pips}
			changed = true
		}
	}
	if len(beliefs) > 0 {
		doc["beliefs"] = beliefs
		changed = true
	}
	if len(events) > 0 {
		doc["combat_log"] = events
		changed = true
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return raw
	}
	return out
}
