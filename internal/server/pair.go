package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"wizoracle/internal/duel"
	"wizoracle/internal/live"
)

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	q := r.URL.Query()
	ally, err := strconv.ParseUint(q.Get("ally_gid"), 10, 64)
	if !q.Has("pick") && (err != nil || ally == 0 || q.Get("spell_id") == "") {
		writeError(w, http.StatusBadRequest, "Choose a teammate and spell")
		return
	}
	db := s.SpellDB()
	if db == nil {
		writeError(w, http.StatusServiceUnavailable, "Combat DB unavailable")
		return
	}
	// Decode the same immutable view sent to subscribers. Manual choices
	// belong to one browser and are never published to other viewers.
	var snap struct {
		Duel     *duel.Duel                   `json:"duel"`
		Local    uint64                       `json:"local_player_gid"`
		Previews []duel.AllyPreview           `json:"ally_previews"`
		Hands    map[uint64][]duel.Prediction `json:"ally_predictions"`
	}
	if json.Unmarshal(s.LastSnapshot(), &snap) != nil || snap.Duel == nil ||
		q.Get("duel_id") != strconv.FormatUint(snap.Duel.DuelID, 10) ||
		q.Get("round") != strconv.Itoa(snap.Duel.Round) || snap.Duel.PhaseName != "Planning" {
		writeError(w, http.StatusConflict, "This planning round has ended")
		return
	}
	engine := live.NewEngine(db, s.Tracker(), nil)
	w.Header().Set("Cache-Control", "no-store")
	if q.Has("pick") {
		var choices []live.PartyChoice
		for _, raw := range q["pick"] {
			fields := strings.SplitN(raw, ":", 3)
			gid, err := strconv.ParseUint(fields[0], 10, 64)
			if err != nil || len(fields) != 3 || len(choices) >= 3 {
				writeError(w, 400, "Invalid party selection")
				return
			}
			var card duel.Card
			switch fields[1] {
			case "manual":
				if sp := db.SpellByID(fields[2]); sp != nil {
					card = duel.Card{TemplateID: uint64(sp.TemplateID), Name: sp.Name, School: sp.School}
				}
			case "hand":
				index, err := strconv.Atoi(fields[2])
				if err == nil && index >= 0 && index < len(snap.Hands[gid]) {
					card = snap.Hands[gid][index].Card
				}
			case "repeat":
				for _, p := range snap.Previews {
					if p.CasterGID == gid && p.Repeat && strconv.Itoa(p.HandIndex) == fields[2] {
						card = duel.Card{Name: p.SpellName}
						break
					}
				}
			}
			if card.Name == "" && card.TemplateID == 0 {
				writeError(w, 422, "Attack unavailable")
				return
			}
			choices = append(choices, live.PartyChoice{GID: gid, Card: card})
		}
		rows := engine.PreviewParty(snap.Duel, snap.Local, choices)
		if len(rows) == 0 {
			writeError(w, 422, "No shared immediate hit")
			return
		}
		writeJSON(w, 200, rows)
		return
	}
	pairs := engine.PreviewPair(snap.Duel, snap.Local, ally, q.Get("spell_id"))
	if len(pairs) == 0 {
		writeError(w, http.StatusUnprocessableEntity, "No matching immediate damage forecast")
		return
	}
	writeJSON(w, http.StatusOK, pairs)
}
