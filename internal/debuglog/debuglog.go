// Package debuglog writes structured, per-session diagnostic logs into a logs/
// folder so live-attach, memory-scan, duel-decode, and HTTP/SSE issues can be
// inspected after the fact.
package debuglog

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Session holds open log handles for one run.
type Session struct {
	mu       sync.Mutex
	Dir      string
	App      string
	Stamp    string
	Files    map[string]string
	console  io.Writer
	mainF    []*os.File
	locateF  []*os.File
	snapF    []*os.File
	httpF    []*os.File
	closed   bool
}

var (
	globalMu sync.RWMutex
	global   *Session
)

// Init creates dir and opens session + latest log files for app (e.g. "oracle", "arena").
// Passing dir == "" disables file logging (no-op).
func Init(dir, app string) (*Session, error) {
	if dir == "" {
		return nil, nil
	}
	if app == "" {
		app = "oracle"
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		absDir = dir
	}
	if err := os.MkdirAll(absDir, 0o755); err != nil {
		return nil, fmt.Errorf("create log dir %q: %w", absDir, err)
	}
	stamp := time.Now().Format("20060102-150405")
	s := &Session{
		Dir:     absDir,
		App:     app,
		Stamp:   stamp,
		Files:   map[string]string{},
		console: os.Stdout,
	}

	openPair := func(key, sessionName, latestName string) ([]*os.File, error) {
		p1 := filepath.Join(absDir, sessionName)
		f1, err := os.OpenFile(p1, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, err
		}
		s.Files[key] = p1
		p2 := filepath.Join(absDir, latestName)
		f2, err := os.OpenFile(p2, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			f1.Close()
			return nil, err
		}
		s.Files[key+"_latest"] = p2
		return []*os.File{f1, f2}, nil
	}

	var openErr error
	if s.mainF, openErr = openPair("main", fmt.Sprintf("%s-%s.log", app, stamp), "latest.log"); openErr != nil {
		s.Close()
		return nil, openErr
	}
	if s.locateF, openErr = openPair("locate", fmt.Sprintf("locate-%s.log", stamp), "latest-locate.log"); openErr != nil {
		s.Close()
		return nil, openErr
	}
	if s.snapF, openErr = openPair("snapshots", fmt.Sprintf("snapshots-%s.jsonl", stamp), "latest-snapshots.jsonl"); openErr != nil {
		s.Close()
		return nil, openErr
	}
	if s.httpF, openErr = openPair("http", fmt.Sprintf("http-%s.log", stamp), "latest-http.log"); openErr != nil {
		s.Close()
		return nil, openErr
	}

	globalMu.Lock()
	global = s
	globalMu.Unlock()

	s.log("INFO", "debuglog", true, "logging initialized: dir=%s app=%s stamp=%s", absDir, app, stamp)
	return s, nil
}

// Current returns the active global session, or nil if logging was not initialized.
func Current() *Session {
	globalMu.RLock()
	defer globalMu.RUnlock()
	return global
}

// Close flushes and closes all open log files.
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for _, group := range [][]*os.File{s.mainF, s.locateF, s.snapF, s.httpF} {
		for _, f := range group {
			if f != nil {
				_ = f.Sync()
				_ = f.Close()
			}
		}
	}
	globalMu.Lock()
	if global == s {
		global = nil
	}
	globalMu.Unlock()
}

func writeLines(files []*os.File, line string) {
	for _, f := range files {
		if f != nil {
			_, _ = io.WriteString(f, line)
		}
	}
}

func ts() string {
	return time.Now().Format("2006-01-02 15:04:05.000")
}

func (s *Session) log(level, component string, echoConsole bool, format string, args ...any) {
	if s == nil {
		return
	}
	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("%s [%s] [%s] %s\n", ts(), level, component, msg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	writeLines(s.mainF, line)
	if echoConsole && s.console != nil {
		_, _ = io.WriteString(s.console, line)
	}
}

// Info logs an informational message to main log and console.
func Info(component, format string, args ...any) {
	if s := Current(); s != nil {
		s.log("INFO", component, true, format, args...)
	}
}

// Debug logs a verbose debug message to main log (file only, not console).
func Debug(component, format string, args ...any) {
	if s := Current(); s != nil {
		s.log("DEBUG", component, false, format, args...)
	}
}

// Warn logs a warning to main log and console.
func Warn(component, format string, args ...any) {
	if s := Current(); s != nil {
		s.log("WARN", component, true, format, args...)
	}
}

// Error logs an error to main log and console.
func Error(component, format string, args ...any) {
	if s := Current(); s != nil {
		s.log("ERROR", component, true, format, args...)
	}
}

// Locate writes a detailed memory-scan line to the locate log file.
func Locate(format string, args ...any) {
	s := Current()
	if s == nil {
		return
	}
	line := fmt.Sprintf("%s %s\n", ts(), fmt.Sprintf(format, args...))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	writeLines(s.locateF, line)
}

// HTTP writes an HTTP / SSE / client-side event line to the http log file.
func HTTP(format string, args ...any) {
	s := Current()
	if s == nil {
		return
	}
	line := fmt.Sprintf("%s %s\n", ts(), fmt.Sprintf(format, args...))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	writeLines(s.httpF, line)
}

// Snapshot writes one JSONL record to the snapshots log file.
func Snapshot(event string, payload any) {
	s := Current()
	if s == nil {
		return
	}
	rec := struct {
		Time    string `json:"ts"`
		Event   string `json:"event"`
		Payload any    `json:"payload,omitempty"`
	}{
		Time:    time.Now().Format(time.RFC3339Nano),
		Event:   event,
		Payload: payload,
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	b = append(b, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	for _, f := range s.snapF {
		if f != nil {
			_, _ = f.Write(b)
		}
	}
}

// HexDump formats bytes as offset + hex + ASCII lines for memory diagnostics.
func HexDump(base uint64, data []byte) string {
	var sb strings.Builder
	for off := 0; off < len(data); off += 16 {
		end := off + 16
		if end > len(data) {
			end = len(data)
		}
		fmt.Fprintf(&sb, "  %#012x (+%#03x): ", base+uint64(off), off)
		for i := off; i < off+16; i++ {
			if i < end {
				fmt.Fprintf(&sb, "%02x ", data[i])
			} else {
				sb.WriteString("   ")
			}
			if i == off+7 {
				sb.WriteByte(' ')
			}
		}
		sb.WriteString(" |")
		for i := off; i < end; i++ {
			c := data[i]
			if c >= 32 && c < 127 {
				sb.WriteByte(c)
			} else {
				sb.WriteByte('.')
			}
		}
		sb.WriteString("|\n")
	}
	return sb.String()
}
