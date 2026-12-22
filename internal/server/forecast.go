package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/spelldb"
)

// ForecastRequest is the JSON envelope accepted by /api/forecast. The nested
// values deliberately use internal/combat's own types and snake_case wire tags;
// there is no parallel client-specific representation to drift out of sync.
//
// SpellID/SpellName optionally resolve the spell input from the loaded combat
// database instead of trusting the caller's spell object.  They take
// precedence over Spell when present: database name, school, accuracy, and
// min/max are authoritative, while the caller's enchant flat damage carries
// over because it is an application-time input, not card data.  Spells whose
// combatdb mapping is unsupported (per-pip, drain, over-time, complex,
// non-damage) are refused with the honest resolution rather than evaluated
// against fabricated exact damage.
type ForecastRequest struct {
	Spell     combat.Spell  `json:"spell"`
	Caster    combat.Caster `json:"caster"`
	Target    combat.Target `json:"target"`
	Rules     combat.Rules  `json:"rules"`
	SpellID   string        `json:"spell_id,omitempty"`
	SpellName string        `json:"spell_name,omitempty"`
	Pips      int           `json:"pips,omitempty"`
}

// AOEForecastRequest evaluates one spell across multiple targets.
type AOEForecastRequest struct {
	Spell     combat.Spell    `json:"spell"`
	Caster    combat.Caster   `json:"caster"`
	Targets   []combat.Target `json:"targets"`
	TargetIDs []string        `json:"target_ids,omitempty"`
	Rules     combat.Rules    `json:"rules"`
	SpellID   string          `json:"spell_id,omitempty"`
	SpellName string          `json:"spell_name,omitempty"`
	Pips      int             `json:"pips,omitempty"`
}

// ForecastResponse is an alias, not a copy, of the canonical combat forecast.
// Keeping it an alias guarantees that the server wire format evolves with
// internal/combat instead of shadowing it.
type ForecastResponse = combat.Forecast

type errorResponse struct {
	Err string `json:"err"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Err: message})
}

func rulesOrDefault(rules combat.Rules) combat.Rules {
	// A completely omitted rules object decodes as the zero value. Keep partial
	// custom rules intact: a zero curve limit is meaningful in internal/combat.
	if reflect.DeepEqual(rules, combat.Rules{}) {
		return combat.DefaultRules()
	}
	return rules
}

func forecastFromRequest(req ForecastRequest) (ForecastResponse, error) {
	return combat.ForecastSpell(req.Spell, req.Caster, req.Target, rulesOrDefault(req.Rules))
}

// spellResolution is the outcome of resolving spell_id/spell_name against
// the loaded combat database.
type spellResolution struct {
	spell *combatdb.Spell
	input spelldb.ForecastInput
}

// resolveSpellInput implements the combatdb precedence rules for spell_id /
// spell_name.  resolved is false when the request carries neither, in which
// case the caller's own spell object is authoritative.  When resolution
// succeeds and the mapping is supported, req.Spell is replaced by the
// database input (enchant preserved).  When the spell exists but its mapping
// is unsupported, resolution is returned with supported=false and a nil
// error: the HTTP layer answers 422 with the honest mapping rather than a
// bare string.
func (s *Server) resolveSpellInput(req *ForecastRequest) (resolution *spellResolution, err error) {
	if req.SpellID == "" && req.SpellName == "" {
		return nil, nil
	}
	db := s.SpellDB()
	if db == nil {
		return nil, fmt.Errorf("combatdb is not loaded; cannot resolve spell by id or name")
	}
	var sp *combatdb.Spell
	switch {
	case req.SpellID != "":
		sp = db.SpellByID(req.SpellID)
		if sp == nil {
			return nil, fmt.Errorf("no spell with id %q", req.SpellID)
		}
	default:
		sp = db.LookupName(req.SpellName)
		if sp == nil {
			return nil, fmt.Errorf("no spell named %q (exact case-insensitive match only)", req.SpellName)
		}
	}
	mapped := spelldb.MapForecastInput(sp)
	if mapped.Type == spelldb.InputPerPip && req.Pips > 0 {
		mapped = spelldb.MapPerPipInput(sp, req.Pips)
	}
	if !mapped.Supported {
		return &spellResolution{spell: sp, input: mapped}, nil
	}
	// Database fields are authoritative for the card itself.  Enchant is the
	// caller's application-time input and survives the replacement.
	enchant := req.Spell.Enchant
	mapped.Spell.Enchant = enchant
	if mapped.Spell.Healing != nil && enchant != 0 {
		mapped.Spell.Healing.Enchant = enchant
	}
	req.Spell = mapped.Spell
	return &spellResolution{spell: sp, input: mapped}, nil
}

func (s *Server) handleForecast(w http.ResponseWriter, r *http.Request) {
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

	var req ForecastRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	resolution, err := s.resolveSpellInput(&req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if resolution != nil && !resolution.input.Supported {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"err":        fmt.Sprintf("spell %q is %s and has no exact direct-damage input", resolution.spell.Name, resolution.input.Type),
			"resolution": resolution.input,
			"spell_id":   resolution.spell.ID,
			"notes":      resolution.input.Notes,
		})
		return
	}
	forecast, err := forecastFromRequest(req)
	if err != nil {
		if typ, ok := combat.IsUnsupportedSpellType(err); ok {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"err":        err.Error(),
				"spell_type": typ,
			})
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if resolution != nil {
		provenance := fmt.Sprintf("combatdb: spell input resolved from real client data (%s, %s)",
			resolution.spell.ID, resolution.spell.Source.Path)
		notes := []string{provenance}
		notes = append(notes, resolution.input.Notes...)
		forecast.Notes = append(notes, forecast.Notes...)
	}
	writeJSON(w, http.StatusOK, forecast)
}

func (s *Server) handleForecastAOE(w http.ResponseWriter, r *http.Request) {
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

	var req AOEForecastRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	single := ForecastRequest{
		Spell:     req.Spell,
		Caster:    req.Caster,
		Rules:     req.Rules,
		SpellID:   req.SpellID,
		SpellName: req.SpellName,
		Pips:      req.Pips,
	}
	resolution, err := s.resolveSpellInput(&single)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if resolution != nil && !resolution.input.Supported {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"err":        fmt.Sprintf("spell %q is %s and has no exact forecast input", resolution.spell.Name, resolution.input.Type),
			"resolution": resolution.input,
			"spell_id":   resolution.spell.ID,
			"notes":      resolution.input.Notes,
		})
		return
	}
	out, err := combat.ForecastAOEWithIDs(single.Spell, req.Caster, req.Targets, req.TargetIDs, rulesOrDefault(req.Rules))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if resolution != nil {
		out.Notes = append([]string{
			fmt.Sprintf("combatdb: spell input resolved from real client data (%s, %s)", resolution.spell.ID, resolution.spell.Source.Path),
		}, out.Notes...)
	}
	writeJSON(w, http.StatusOK, out)
}
