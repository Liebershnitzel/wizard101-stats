package combatdb

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"wizoracle/internal/gamedata"
)

const (
	CacheVersion = 3
	cacheMagic   = "wizoracle-combatdb-cache"
)

// CacheFile is a member-granular normalized extraction cache.  It is gzip
// compressed regardless of file extension.  The key is the exact archive path;
// size+stored CRC are validated before a hit is accepted, so patched members
// are decoded again even when their names are unchanged.
type CacheFile struct {
	Magic              string                  `json:"magic"`
	Version            int                     `json:"version"`
	SchemaVersion      int                     `json:"schema_version"`
	ArchiveFingerprint string                  `json:"archive_fingerprint"`
	CreatedAt          string                  `json:"created_at"`
	Members            map[string]CachedMember `json:"members"`
}

type CachedMember struct {
	Size      uint32      `json:"size"`
	CRC32     uint32      `json:"crc32"`
	Artifacts []*Artifact `json:"artifacts,omitempty"`
	Error     string      `json:"error,omitempty"`
}

func archiveFingerprint(a *gamedata.Archive) string {
	h := sha256.New()
	var fixed [8]byte
	binary.LittleEndian.PutUint64(fixed[:], uint64(a.FileSize()))
	h.Write(fixed[:])
	binary.LittleEndian.PutUint32(fixed[:4], a.Version)
	h.Write(fixed[:4])
	binary.LittleEndian.PutUint32(fixed[:4], uint32(len(a.Entries)))
	h.Write(fixed[:4])
	for _, e := range a.Entries {
		// Offset is intentionally excluded: repacking identical members should
		// not invalidate otherwise valid normalized rows.  Member name, sizes,
		// compression state, and KIWAD stored-byte checksum are the content key.
		binary.LittleEndian.PutUint32(fixed[:4], uint32(len(e.Name)))
		h.Write(fixed[:4])
		io.WriteString(h, e.Name)
		binary.LittleEndian.PutUint32(fixed[:4], e.Size)
		h.Write(fixed[:4])
		binary.LittleEndian.PutUint32(fixed[:4], e.CompressedSize)
		h.Write(fixed[:4])
		binary.LittleEndian.PutUint32(fixed[:4], e.CRC32)
		h.Write(fixed[:4])
		if e.Compressed {
			h.Write([]byte{1})
		} else {
			h.Write([]byte{0})
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func newCache(fingerprint string) *CacheFile {
	return &CacheFile{
		Magic:              cacheMagic,
		Version:            CacheVersion,
		SchemaVersion:      SchemaVersion,
		ArchiveFingerprint: fingerprint,
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
		Members:            map[string]CachedMember{},
	}
}

func loadCache(path, fingerprint string) (*CacheFile, string) {
	if path == "" {
		return newCache(fingerprint), "disabled"
	}
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return newCache(fingerprint), "cold"
		}
		return newCache(fingerprint), "unusable: " + err.Error()
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return newCache(fingerprint), "unusable: not gzip: " + err.Error()
	}
	defer zr.Close()
	var c CacheFile
	dec := json.NewDecoder(zr)
	if err := dec.Decode(&c); err != nil {
		return newCache(fingerprint), "unusable: " + err.Error()
	}
	if c.Magic != cacheMagic {
		return newCache(fingerprint), "unusable: bad magic"
	}
	if c.Version != CacheVersion || c.SchemaVersion != SchemaVersion {
		return newCache(fingerprint), "stale-schema"
	}
	if c.ArchiveFingerprint != fingerprint {
		return newCache(fingerprint), "stale-archive"
	}
	if c.Members == nil {
		c.Members = map[string]CachedMember{}
	}
	return &c, "hit"
}

func lookupCache(c *CacheFile, e gamedata.Entry) ([]*Artifact, string, bool) {
	if c == nil {
		return nil, "", false
	}
	m, ok := c.Members[e.Name]
	if !ok || m.Size != e.Size || m.CRC32 != e.CRC32 {
		return nil, "", false
	}
	return m.Artifacts, m.Error, true
}

func storeCache(c *CacheFile, e gamedata.Entry, artifacts []*Artifact, extractErr error) {
	if c == nil {
		return
	}
	m := CachedMember{Size: e.Size, CRC32: e.CRC32, Artifacts: artifacts}
	if extractErr != nil {
		m.Error = extractErr.Error()
	}
	c.Members[e.Name] = m
}

func writeCache(path string, c *CacheFile) error {
	if path == "" || c == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".combatdb-cache-*.tmp")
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
	zw := gzip.NewWriter(tmp)
	enc := json.NewEncoder(zw)
	if err := enc.Encode(c); err != nil {
		_ = zw.Close()
		_ = tmp.Close()
		return err
	}
	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return err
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
		return fmt.Errorf("replace cache: %w", err)
	}
	ok = true
	return nil
}
