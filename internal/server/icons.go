package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strconv"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/debuglog"
	"wizoracle/internal/gamedata"
	"wizoracle/internal/spelldb"
)

// Live IDs may carry a namespace in the upper bits. Both the manifest
// and Combat DB index the low 32 bits of the original JSON number.
func templateID(value any) uint32 {
	number, ok := value.(json.Number)
	if !ok {
		return 0
	}
	id, err := strconv.ParseUint(number.String(), 10, 64)
	if err != nil {
		return 0
	}
	return uint32(id)
}

// Load artwork separately from the cached DB so existing installations get
// updated textures and portraits without rebuilding the spell database.
func (s *Server) loadArt() {
	root := gamedata.FindRootWAD()
	if root == "" {
		return
	}
	art, err := gamedata.LoadArt(root)
	if err != nil {
		debuglog.Warn("icons", "Loading game artwork: %v", err)
	}
	if art == nil {
		return
	}
	s.art = art
	s.schools = make(map[string]string)
	s.pips = map[string]string{
		"normal": art.Icon("GUI/Icons/Type_Pip.dds"),
		"power":  art.Icon("GUI/Icons/Type_PowerPips.dds"),
		"shadow": art.Icon("GUI/Icons/Type_Pip_Shadow.dds"),
	}
	for _, school := range []string{"fire", "ice", "storm", "myth", "life", "death", "balance", "sun", "moon", "star", "shadow", "all"} {
		if icon := art.Icon("GUI/Icons/Icon_" + school + ".dds"); icon != "" {
			s.schools[school] = icon
		}
		if icon := art.Icon("GUI/Art/Art_Icons_Archmastery_Pip_" + school + "_01.dds"); icon != "" {
			s.pips[school] = icon
		}
	}
}

func (s *Server) spellIcon(db *spelldb.DB, sp *combatdb.Spell) string {
	if s.art == nil || sp == nil {
		return ""
	}
	const dir = "GUI/SummonedImages/"
	icon := s.art.Icon(dir + sp.ImageName)
	if icon == "" && sp.BaseName != "" {
		if base := db.LookupName(sp.BaseName); base != nil {
			return s.art.Icon(dir + base.ImageName)
		}
	}
	return icon
}

// EnemyName and SpellArt let the native overlay use the dashboard's
// already indexed game archives without a loopback HTTP request.
func (s *Server) EnemyName(id uint64) string {
	return s.art.Enemy(uint32(id)).Name
}

func (s *Server) SpellArt(sp *combatdb.Spell) image.Image {
	path := s.spellIcon(s.SpellDB(), sp)
	if path == "" {
		return nil
	}
	u, err := url.Parse(path)
	if err != nil {
		return nil
	}
	data, err := s.art.Texture(u.Query().Get("name"))
	if err != nil {
		return nil
	}
	img, _ := gamedata.DecodeIcon(data)
	return img
}

func (s *Server) handleIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	data, err := s.art.Texture(r.URL.Query().Get("name"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	img, err := gamedata.DecodeIcon(data)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "unavailable game icon")
		return
	}
	var buf bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, img); err != nil {
		writeError(w, http.StatusInternalServerError, "encoding icon")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	w.Write(buf.Bytes())
}
