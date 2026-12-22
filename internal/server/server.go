// Package server hosts the embedded dashboard and SSE push of snapshots.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/infer"
	"wizoracle/internal/spelldb"
	practice "wizoracle/web"
)

// Server pushes duel snapshots over SSE and serves the dashboard.
type Server struct {
	mu   sync.RWMutex
	last []byte
	subs map[chan []byte]struct{}
	addr string

	spellMu       sync.RWMutex
	spells        *spelldb.DB
	spellPath     string
	spellSearched []string

	stateMu   sync.RWMutex
	tracker   *infer.Tracker
	combatLog *combatlog.Detector
}

func New(addr string) *Server {
	return &Server{
		addr:      addr,
		subs:      map[chan []byte]struct{}{},
		tracker:   infer.NewTracker(),
		combatLog: combatlog.NewDetector(),
	}
}

// SetTracker replaces the attached inference tracker (allocates a default if nil).
func (s *Server) SetTracker(t *infer.Tracker) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if t == nil {
		t = infer.NewTracker()
	}
	s.tracker = t
}

// Tracker returns the attached inference tracker, lazily initializing if needed.
func (s *Server) Tracker() *infer.Tracker {
	s.stateMu.RLock()
	t := s.tracker
	s.stateMu.RUnlock()
	if t != nil {
		return t
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.tracker == nil {
		s.tracker = infer.NewTracker()
	}
	return s.tracker
}

// SetCombatLog replaces the attached combat event detector (allocates a default if nil).
func (s *Server) SetCombatLog(d *combatlog.Detector) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if d == nil {
		d = combatlog.NewDetector()
	}
	s.combatLog = d
}

// CombatLog returns the attached combat event detector, lazily initializing if needed.
func (s *Server) CombatLog() *combatlog.Detector {
	s.stateMu.RLock()
	d := s.combatLog
	s.stateMu.RUnlock()
	if d != nil {
		return d
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.combatLog == nil {
		s.combatLog = combatlog.NewDetector()
	}
	return s.combatLog
}

// Publish broadcasts a snapshot to all SSE clients.  When a combat database
// is attached the snapshot JSON is additively enriched with combatdb spell
// metadata keyed by exact card name; active beliefs and combat log rows are
// also attached additively.
func (s *Server) Publish(snap *duel.Snapshot) {
	b, err := json.Marshal(snap)
	if err != nil {
		return
	}
	b = s.enrichSnapshotJSON(b)
	s.mu.Lock()
	s.last = b
	for ch := range s.subs {
		select {
		case ch <- b:
		default: // slow client: drop frame
		}
	}
	s.mu.Unlock()
}

// LastSnapshot for the /api/snapshot endpoint.
func (s *Server) LastSnapshot() []byte {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.last == nil {
		return []byte(`{"err":"no data yet"}`)
	}
	return s.last
}

func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("/api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(s.LastSnapshot())
	})
	mux.HandleFunc("/api/forecast", s.handleForecast)
	mux.HandleFunc("/api/forecast/aoe", s.handleForecastAOE)
	mux.HandleFunc("/api/combatlog", s.handleCombatLog)
	mux.HandleFunc("/api/infer/beliefs", s.handleInferBeliefs)
	mux.HandleFunc("/api/infer/observe", s.handleInferObserve)
	mux.HandleFunc("/api/infer/fixture", s.handleInferFixture)
	mux.HandleFunc("/api/infer/reset", s.handleInferReset)
	mux.HandleFunc("/api/combatdb/status", s.handleCombatDBStatus)
	// Exact patterns win over the /api/spells/ prefix in ServeMux regardless
	// of registration order; the prefix itself carries id-based detail.
	mux.HandleFunc("/api/spells", s.handleSpellSearch)
	mux.HandleFunc("/api/spells/lookup", s.handleSpellLookup)
	mux.HandleFunc("/api/spells/", s.handleSpellDetail)
	mux.HandleFunc("/api/fusions", s.handleFusions)
	mux.HandleFunc("/api/tiered", s.handleTiered)
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		fl, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "no stream", 500)
			return
		}
		ch := make(chan []byte, 16)
		s.mu.Lock()
		s.subs[ch] = struct{}{}
		last := s.last
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			delete(s.subs, ch)
			s.mu.Unlock()
		}()
		if last != nil {
			fmt.Fprintf(w, "data: %s\n\n", last)
		}
		fl.Flush()
		ka := time.NewTicker(15 * time.Second)
		defer ka.Stop()
		for {
			select {
			case b := <-ch:
				fmt.Fprintf(w, "data: %s\n\n", b)
				fl.Flush()
			case <-ka.C:
				fmt.Fprintf(w, ": keepalive\n\n")
				fl.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
}

// Run serves until the process exits.
func (s *Server) Run() error {
	return s.run(http.FileServer(http.FS(webFS())))
}

// RunDemo keeps the sample JSON and event endpoints available for development.
// The practice page has its own editable rounds and does not consume either feed.
func (s *Server) RunDemo() error {
	return s.run(practice.Handler())
}

func (s *Server) run(dashboard http.Handler) error {
	mux := http.NewServeMux()
	s.routes(mux)
	mux.Handle("/", dashboard)
	fmt.Printf("dashboard: http://%s\n", s.addr)
	return http.ListenAndServe(s.addr, mux)
}
