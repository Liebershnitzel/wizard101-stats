package update

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

type handler struct {
	addr     string
	exe      string
	original os.FileInfo
	client   *http.Client
	mu       sync.Mutex
	offer    release
	exit     func()
}

// New is registered only by cmd/oracle, never by the practice arena.
func New(addr net.Addr, restarted bool, exit func()) http.Handler {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || !tcp.IP.IsLoopback() || runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return http.NotFoundHandler()
	}
	exe, err := os.Executable()
	if err != nil {
		return http.NotFoundHandler()
	}
	// File.Stat captures the Windows file ID even if another instance
	// replaces the executable before this instance requests an update.
	file, err := os.Open(exe)
	if err != nil {
		return http.NotFoundHandler()
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return http.NotFoundHandler()
	}
	if restarted {
		// The new process has bound the original dashboard address.
		if err := os.Remove(exe + ".previous"); err != nil {
			fmt.Fprintln(os.Stderr, "Oracle started but could not remove the previous version:", err)
		}
	}
	return &handler{
		addr: addr.String(), exe: exe, original: info, exit: exit,
		client: &http.Client{Timeout: 3 * time.Minute, CheckRedirect: checkRedirect},
	}
}

func (h *handler) local(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	_, port, _ := net.SplitHostPort(h.addr)
	if err != nil || !net.ParseIP(peer).IsLoopback() ||
		(r.Host != h.addr && r.Host != "localhost:"+port) {
		return false
	}
	for name := range r.Header {
		if name == "Forwarded" || strings.HasPrefix(name, "X-Forwarded-") || name == "X-Real-Ip" {
			return false
		}
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	origins := r.Header.Values("Origin")
	return (r.Method == http.MethodGet && len(origins) == 0) ||
		(len(origins) == 1 && origins[0] == "http://"+r.Host)
}

type status struct {
	Current    string `json:"current"`
	Latest     string `json:"latest,omitempty"`
	Available  bool   `json:"available,omitempty"`
	Restarting bool   `json:"restarting,omitempty"`
	Error      string `json:"error,omitempty"`
}

func reply(w http.ResponseWriter, code int, s status) {
	s.Current = Version
	data, _ := json.Marshal(s)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(code)
	w.Write(data)
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !h.local(r) {
		http.Error(w, "Open Oracle on this computer", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodGet && r.URL.Path == "/api/update/version" {
		reply(w, http.StatusOK, status{})
		return
	}
	action := r.Header.Get("X-Oracle-Update")
	if r.Method != http.MethodPost || action == "" || r.ContentLength != 0 || r.URL.RawQuery != "" {
		http.Error(w, "Expected a local dashboard action", http.StatusBadRequest)
		return
	}
	if !h.mu.TryLock() {
		reply(w, http.StatusConflict, status{Error: "Another update is in progress"})
		return
	}
	defer h.mu.Unlock()
	switch r.URL.Path {
	case "/api/update/check":
		if action != "check" {
			http.Error(w, "Invalid check", http.StatusBadRequest)
			return
		}
		h.offer = release{}
		found, err := latest(r.Context(), h.client)
		if err != nil {
			reply(w, http.StatusBadGateway, status{Error: err.Error()})
			return
		}
		available, err := newer(Version, found.tag)
		if err != nil {
			reply(w, http.StatusConflict, status{Error: err.Error()})
			return
		}
		if available {
			h.offer = found
		}
		reply(w, http.StatusOK, status{Latest: found.tag, Available: available})
	case "/api/update/install":
		// Pin the exact release and digest seen at check time. No URLs,
		// paths, command lines or checksums come from the request.
		if action != h.offer.tag {
			reply(w, http.StatusConflict, status{Error: "Check for updates again before installing"})
			return
		}
		offer := h.offer
		h.offer = release{}
		found, err := latest(r.Context(), h.client)
		if err != nil {
			reply(w, http.StatusBadGateway, status{Error: err.Error()})
			return
		}
		if found != offer {
			reply(w, http.StatusConflict, status{Error: "The release changed. Check for updates again"})
			return
		}
		staged, err := offer.download(r.Context(), h.client, h.exe)
		if err != nil {
			reply(w, http.StatusBadGateway, status{Error: err.Error()})
			return
		}
		defer os.Remove(staged)
		if err := h.replace(staged, offer.tag); err != nil {
			reply(w, http.StatusInternalServerError, status{Error: err.Error()})
			return
		}
		w.Header().Set("Connection", "close")
		reply(w, http.StatusOK, status{Latest: offer.tag, Restarting: true})
		http.NewResponseController(w).Flush()
		h.exit()
	default:
		http.NotFound(w, r)
	}
}
