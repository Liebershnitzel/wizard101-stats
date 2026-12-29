// Package spelldb loads, indexes, and serves the mined combat database
// produced by cmd/buildcombatdb.  It is the integration boundary between
// internal/combatdb's extraction schema and the rest of wiz-oracle: the
// server endpoints, the practice arena hydration, and the conservative
// combat.Spell input mapping all live here rather than inside the
// extraction pipeline.
//
// The package never invents spell data.  Database rows are served as
// extracted, inference stays inside the combatdb schema's own inferred
// fields, and the forecast-input mapping refuses to flatten dynamic or
// complex spells into fake exact damage ranges.
package spelldb

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"wizoracle/internal/combatdb"
)

// EnvPath is the environment variable honored before the default candidates.
const EnvPath = "WIZORACLE_COMBATDB"

// gzipMagic is the two-byte prefix of every gzip member.  Sniffing content
// rather than trusting the extension keeps .json/.json.gz naming a detail.
var gzipMagic = []byte{0x1f, 0x8b}

// MaxBytes bounds the decompressed database size.  The 1.620-era export is
// roughly 47 MB compact JSON; 512 MB leaves generous headroom while still
// rejecting pathological input.
const MaxBytes = 512 << 20

// LoadFile reads a combatdb JSON or gzip-compressed JSON database.  The
// compression format is detected by content sniffing, so file extensions are
// irrelevant.
func LoadFile(path string) (*combatdb.Database, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	br := bufio.NewReader(f)
	head, err := br.Peek(2)
	if err != nil && err != io.EOF {
		return nil, fmt.Errorf("read header: %w", err)
	}
	var r io.Reader = br
	if len(head) == 2 && head[0] == gzipMagic[0] && head[1] == gzipMagic[1] {
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, fmt.Errorf("gzip reader: %w", err)
		}
		defer zr.Close()
		r = zr
	}
	return Parse(r)
}

// Parse decodes one compact combatdb JSON document and validates the schema
// envelope.  A database newer than this binary's schema is rejected rather
// than silently misread.
func Parse(r io.Reader) (*combatdb.Database, error) {
	var db combatdb.Database
	dec := json.NewDecoder(io.LimitReader(r, MaxBytes))
	if err := dec.Decode(&db); err != nil {
		return nil, fmt.Errorf("decode combatdb JSON: %w", err)
	}
	if err := Validate(&db); err != nil {
		return nil, err
	}
	for _, sp := range db.Spells {
		if sp != nil {
			sp.Damage.SplitInitialHit()
		}
	}
	return &db, nil
}

// Validate checks the schema envelope of a decoded database.
func Validate(db *combatdb.Database) error {
	if db == nil {
		return fmt.Errorf("nil database")
	}
	if db.Schema.Name != "wizoracle.combatdb" {
		return fmt.Errorf("not a wizoracle.combatdb export (schema %q)", db.Schema.Name)
	}
	if db.Schema.Version > combatdb.SchemaVersion {
		return fmt.Errorf("combatdb schema v%d is newer than supported v%d; rebuild the binary",
			db.Schema.Version, combatdb.SchemaVersion)
	}
	if len(db.Spells) == 0 {
		return fmt.Errorf("combatdb export has no spells")
	}
	return nil
}

// DefaultCandidates returns the database locations probed when neither an
// explicit flag nor the environment variable supplies a path.  The order is
// deliberate: working-directory outputs of buildcombatdb first, then the same
// names next to the executable, then the platform user-cache directory.
func DefaultCandidates() []string {
	names := []string{
		"combatdb.json.gz",
		"combatdb.json",
		filepath.Join(".cache", "combatdb.json.gz"),
		filepath.Join(".cache", "combatdb.json"),
	}
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if !seen[abs] {
			seen[abs] = true
			out = append(out, p)
		}
	}
	for _, n := range names {
		add(n)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, n := range names {
			add(filepath.Join(dir, n))
		}
	}
	if cache, err := os.UserCacheDir(); err == nil {
		add(filepath.Join(cache, "wizoracle", "combatdb.json.gz"))
		add(filepath.Join(cache, "wizoracle", "combatdb.json"))
	} else if runtime.GOOS != "windows" {
		if home, err := os.UserHomeDir(); err == nil {
			add(filepath.Join(home, ".cache", "wizoracle", "combatdb.json.gz"))
		}
	}
	return out
}

// ResolvePath chooses the database path.  An explicit value (flag or env) is
// authoritative and returned even when the file is missing, so the caller can
// surface a precise error.  Without an explicit value the first existing
// default candidate wins; empty means no database was found, which is a
// supported offline configuration, not an error.
func ResolvePath(explicit string) (path string, searched []string) {
	if explicit != "" {
		return explicit, []string{explicit}
	}
	if env := os.Getenv(EnvPath); env != "" {
		return env, []string{env}
	}
	searched = DefaultCandidates()
	for _, candidate := range searched {
		if st, err := os.Stat(candidate); err == nil && !st.IsDir() {
			return candidate, searched
		}
	}
	return "", searched
}

// LoadResolved resolves and loads the database in one step.  A missing
// implicit database is not an error: db and path are nil/empty and err is
// nil.  An explicit or env-configured path that cannot be loaded IS an
// error, because the user asked for it.
func LoadResolved(explicit string) (db *combatdb.Database, path string, searched []string, err error) {
	path, searched = ResolvePath(explicit)
	if path == "" {
		return nil, "", searched, nil
	}
	db, err = LoadFile(path)
	if err != nil {
		return nil, path, searched, fmt.Errorf("load %s: %w", path, err)
	}
	return db, path, searched, nil
}
