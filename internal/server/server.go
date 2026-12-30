// Package server hosts the embedded dashboard and SSE push of snapshots.
package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"wizoracle/internal/combatlog"
	"wizoracle/internal/debuglog"
	"wizoracle/internal/duel"
	"wizoracle/internal/gamedata"
	"wizoracle/internal/infer"
	"wizoracle/internal/spelldb"
	practice "wizoracle/web"
)

// Server pushes duel snapshots over SSE and serves the dashboard.
type Server struct {
	// Updates is enabled by the portable Oracle launcher only.
	Updates func(net.Addr) http.Handler

	mu   sync.RWMutex
	last []byte
	subs map[chan []byte]struct{}
	addr string

	pubCount   uint64
	lastPubAt  time.Time
	lastSnapOK bool
	lastErr    string

	spellMu       sync.RWMutex
	spells        *spelldb.DB
	spellPath     string
	spellSearched []string
	art           *gamedata.Art
	schools       map[string]string
	pips          map[string]string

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
	if bytes.Equal(s.last, b) {
		s.mu.Unlock()
		return
	}
	s.last = b
	s.pubCount++
	s.lastPubAt = time.Now()
	s.lastSnapOK = snap != nil && snap.Duel != nil
	if snap != nil {
		s.lastErr = snap.Err
	} else {
		s.lastErr = "nil snapshot"
	}
	subCount := len(s.subs)
	dropped := 0
	for ch := range s.subs {
		select {
		case <-ch: // replace an unsent snapshot with the latest state
			dropped++
		default:
		}
		ch <- b
	}
	pubNum := s.pubCount
	lastErr := s.lastErr
	s.mu.Unlock()
	if dropped > 0 {
		debuglog.Warn("server.sse", "Publish #%d dropped %d/%d slow SSE client frames", pubNum, dropped, subCount)
	}
	if pubNum == 1 || pubNum%50 == 0 {
		debuglog.HTTP("Publish #%d bytes=%d subs=%d hasDuel=%v err=%q", pubNum, len(b), subCount, snap != nil && snap.Duel != nil, lastErr)
	}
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
		b := s.LastSnapshot()
		debuglog.HTTP("GET /api/snapshot remote=%s bytes=%d", r.RemoteAddr, len(b))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Write(b)
	})
	mux.HandleFunc("/api/debug/status", func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		status := map[string]any{
			"addr":         s.addr,
			"pub_count":    s.pubCount,
			"last_pub_at":  s.lastPubAt,
			"last_snap_ok": s.lastSnapOK,
			"last_err":     s.lastErr,
			"sse_clients":  len(s.subs),
		}
		s.mu.RUnlock()
		if sess := debuglog.Current(); sess != nil {
			status["log_dir"] = sess.Dir
			status["log_files"] = sess.Files
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("/api/debug/client", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8192))
		debuglog.HTTP("CLIENT %s remote=%s body=%s", r.Method, r.RemoteAddr, string(body))
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/forecast", s.handleForecast)
	mux.HandleFunc("/api/forecast/pair", s.handlePair)
	mux.HandleFunc("/api/forecast/aoe", s.handleForecastAOE)
	mux.HandleFunc("/api/combatlog", s.handleCombatLog)
	mux.HandleFunc("/api/infer/beliefs", s.handleInferBeliefs)
	mux.HandleFunc("/api/infer/observe", s.handleInferObserve)
	mux.HandleFunc("/api/infer/fixture", s.handleInferFixture)
	mux.HandleFunc("/api/infer/reset", s.handleInferReset)
	mux.HandleFunc("/api/combatdb/status", s.handleCombatDBStatus)
	mux.HandleFunc("/api/icon", s.handleIcon)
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
		ch := make(chan []byte, 1)
		s.mu.Lock()
		s.subs[ch] = struct{}{}
		last := s.last
		subTotal := len(s.subs)
		s.mu.Unlock()
		debuglog.HTTP("SSE connect remote=%s subs=%d hasInitial=%v", r.RemoteAddr, subTotal, last != nil)
		defer func() {
			s.mu.Lock()
			delete(s.subs, ch)
			rem := len(s.subs)
			s.mu.Unlock()
			debuglog.HTTP("SSE disconnect remote=%s subs=%d", r.RemoteAddr, rem)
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

// Run serves the unified Duel Oracle dashboard until the process exits.
func (s *Server) Run() error {
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return err
	}
	return s.Serve(listener)
}

// RunDemo keeps the sample JSON and event endpoints available for development
// using the same unified Duel Oracle UI.
func (s *Server) RunDemo() error {
	return s.Run()
}

func noCache(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		h.ServeHTTP(w, r)
	})
}

// Serve accepts a bound socket so the launcher can open the actual URL.
func (s *Server) Serve(listener net.Listener) error {
	mux := http.NewServeMux()
	s.routes(mux)
	if s.Updates != nil {
		mux.Handle("/api/update/", s.Updates(listener.Addr()))
	}
	mux.Handle("/", noCache(practice.Handler()))
	fmt.Printf("dashboard: http://%s\n", listener.Addr())
	debuglog.Info("server", "listening on http://%s", listener.Addr())
	return http.Serve(listener, mux)
}
