// Package server hosts the embedded dashboard and SSE push of snapshots.
package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"wizoracle/internal/duel"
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
}

func New(addr string) *Server {
	return &Server{addr: addr, subs: map[chan []byte]struct{}{}}
}

// Publish broadcasts a snapshot to all SSE clients.  When a combat database
// is attached the snapshot JSON is additively enriched with combatdb spell
// metadata keyed by exact card name; the duel schema itself is unchanged.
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
