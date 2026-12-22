package combatdb

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// WriteDatabase writes one compact JSON document.  Pretty output is intended
// for debugging; the export contract is compact normalized JSON.
func WriteDatabase(w io.Writer, db *Database, pretty bool) error {
	enc := json.NewEncoder(w)
	if pretty {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(db)
}

// WriteDatabaseFile atomically writes the export.  Paths ending in .gz are
// gzip compressed; other paths are plain JSON.
func WriteDatabaseFile(path string, db *Database, pretty bool) error {
	if path == "" {
		return fmt.Errorf("output path required")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".combatdb-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()

	var w io.Writer = tmp
	var zw *gzip.Writer
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		zw = gzip.NewWriter(tmp)
		w = zw
	}
	if err := WriteDatabase(w, db, pretty); err != nil {
		if zw != nil {
			_ = zw.Close()
		}
		_ = tmp.Close()
		return err
	}
	if zw != nil {
		if err := zw.Close(); err != nil {
			_ = tmp.Close()
			return err
		}
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace output: %w", err)
	}
	ok = true
	return nil
}
