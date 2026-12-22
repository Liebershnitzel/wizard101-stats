// Package gamedata provides selective, random-access readers for KingsIsle
// KIWAD archives plus small decoders for the object data stored in them.
package gamedata

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const kiwadMagic = "KIWAD"

// Entry is one member record from a KIWAD archive index. Offsets are absolute
// file offsets. Size is the uncompressed size; CompressedSize is the stored
// size when Compressed is true.
type Entry struct {
	Index          int    `json:"index"`
	Name           string `json:"name"`
	Offset         uint32 `json:"offset"`
	Size           uint32 `json:"size"`
	CompressedSize uint32 `json:"compressed_size"`
	Compressed     bool   `json:"compressed"`
	CRC32          uint32 `json:"crc32"` // KIWAD stored-byte checksum, not vanilla zip CRC32
}

// StoredSize returns the byte count physically present in the archive.
func (e Entry) StoredSize() uint32 {
	if e.Compressed {
		return e.CompressedSize
	}
	return e.Size
}

// Archive is a random-access KIWAD reader. Only the file table is held in
// memory; member payloads are read on demand with ReadAt-style I/O.
type Archive struct {
	Path    string  `json:"path"`
	Version uint32  `json:"version"`
	Entries []Entry `json:"-"`

	file *os.File
	size int64
	by   map[string]int
}

// FileSize returns the archive byte size.
func (a *Archive) FileSize() int64 { return a.size }

// Open parses the index of a KIWAD archive without reading member payloads.
func Open(path string) (*Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	a := &Archive{Path: path, file: f, size: st.Size(), by: map[string]int{}}

	br := bufio.NewReaderSize(f, 1<<20)
	var fixed [13]byte
	if _, err := io.ReadFull(br, fixed[:]); err != nil {
		f.Close()
		return nil, fmt.Errorf("read KIWAD header: %w", err)
	}
	if string(fixed[:5]) != kiwadMagic {
		f.Close()
		return nil, fmt.Errorf("%s: not a KIWAD archive (magic %q)", path, fixed[:5])
	}
	a.Version = binary.LittleEndian.Uint32(fixed[5:9])
	count := binary.LittleEndian.Uint32(fixed[9:13])
	if a.Version >= 2 {
		if _, err := br.ReadByte(); err != nil {
			f.Close()
			return nil, fmt.Errorf("read v2 junk byte: %w", err)
		}
	}
	// KIWAD counts are archive-generated metadata, but cap allocation at a
	// generous value to avoid memory corruption on malformed inputs.
	if count > 4_000_000 {
		f.Close()
		return nil, fmt.Errorf("implausible member count %d", count)
	}
	a.Entries = make([]Entry, 0, count)
	var rec [21]byte
	for i := uint32(0); i < count; i++ {
		if _, err := io.ReadFull(br, rec[:]); err != nil {
			f.Close()
			return nil, fmt.Errorf("read index entry %d: %w", i, err)
		}
		pathLen := binary.LittleEndian.Uint32(rec[17:21])
		if pathLen == 0 || pathLen > 4096 {
			f.Close()
			return nil, fmt.Errorf("index entry %d: bad path length %d", i, pathLen)
		}
		p := make([]byte, pathLen)
		if _, err := io.ReadFull(br, p); err != nil {
			f.Close()
			return nil, fmt.Errorf("read index path %d: %w", i, err)
		}
		name := strings.TrimRight(string(p), "\x00")
		name = strings.ReplaceAll(name, "\\", "/")
		e := Entry{
			Index:          int(i),
			Name:           name,
			Offset:         binary.LittleEndian.Uint32(rec[0:4]),
			Size:           binary.LittleEndian.Uint32(rec[4:8]),
			CompressedSize: binary.LittleEndian.Uint32(rec[8:12]),
			Compressed:     rec[12] != 0,
			CRC32:          binary.LittleEndian.Uint32(rec[13:17]),
		}
		a.Entries = append(a.Entries, e)
		a.by[foldName(name)] = int(i)
	}
	return a, nil
}

func foldName(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "\\", "/"))
}

// Close closes the archive file.
func (a *Archive) Close() error {
	if a == nil || a.file == nil {
		return nil
	}
	return a.file.Close()
}

// Find locates a member by exact path, accepting either slash direction and
// matching case-insensitively.
func (a *Archive) Find(name string) (Entry, bool) {
	i, ok := a.by[foldName(name)]
	if !ok {
		return Entry{}, false
	}
	return a.Entries[i], true
}

// OpenEntry returns a streaming reader for one member. The caller must close
// the result. Compressed members are inflated as they are read. It does not
// verify the KIWAD checksum; use ReadEntry when integrity validation matters.
func (a *Archive) OpenEntry(e Entry) (io.ReadCloser, error) {
	stored := uint64(e.StoredSize())
	end := uint64(e.Offset) + stored
	if end > uint64(a.size) {
		return nil, fmt.Errorf("%s: member data unavailable at offset %d+%d (archive size %d)", e.Name, e.Offset, stored, a.size)
	}
	sr := io.NewSectionReader(a.file, int64(e.Offset), int64(stored))
	if !e.Compressed {
		return struct {
			io.Reader
			io.Closer
		}{Reader: sr, Closer: io.NopCloser(nil)}, nil
	}
	zr, err := zlib.NewReader(sr)
	if err != nil {
		return nil, fmt.Errorf("%s: zlib stream: %w", e.Name, err)
	}
	return zr, nil
}

// ReadEntry extracts one member fully and verifies the KIWAD checksum.
// KIWAD's checksum is unlike a normal zip CRC: it is calculated over the
// stored bytes (the compressed byte stream when compressed) using the reflected
// IEEE CRC table with a zero initial register and no final inversion.
func (a *Archive) ReadEntry(e Entry) ([]byte, error) {
	stored := uint64(e.StoredSize())
	end := uint64(e.Offset) + stored
	if end > uint64(a.size) {
		return nil, fmt.Errorf("%s: member data unavailable at offset %d+%d (archive size %d)", e.Name, e.Offset, stored, a.size)
	}
	raw := make([]byte, stored)
	if _, err := a.file.ReadAt(raw, int64(e.Offset)); err != nil {
		return nil, fmt.Errorf("%s: read stored bytes: %w", e.Name, err)
	}
	if kiwadChecksum(raw) != e.CRC32 {
		return nil, fmt.Errorf("%s: KIWAD checksum mismatch", e.Name)
	}
	if len(raw) >= 4 && raw[0] == 0 && raw[1] == 0 && raw[2] == 0 && raw[3] == 0 {
		return nil, fmt.Errorf("%s: member is an unpatched empty placeholder", e.Name)
	}
	if !e.Compressed {
		return raw, nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: zlib stream: %w", e.Name, err)
	}
	defer zr.Close()
	var buf bytes.Buffer
	if e.Size > 0 && e.Size < 512<<20 {
		buf.Grow(int(e.Size))
	}
	if _, err := io.Copy(&buf, zr); err != nil {
		return nil, fmt.Errorf("%s: inflate: %w", e.Name, err)
	}
	out := buf.Bytes()
	if uint64(len(out)) != uint64(e.Size) {
		return nil, fmt.Errorf("%s: uncompressed size %d, index says %d", e.Name, len(out), e.Size)
	}
	return out, nil
}

var kiwadCRCTable = crc32.MakeTable(crc32.IEEE)

func kiwadChecksum(data []byte) uint32 {
	var crc uint32
	for _, b := range data {
		crc = kiwadCRCTable[byte(crc)^b] ^ (crc >> 8)
	}
	return crc
}

// WriteEntry extracts one member into outputDir using its archive-relative
// path. It refuses path traversal and returns the output file path.
func (a *Archive) WriteEntry(e Entry, outputDir string) (string, error) {
	clean := strings.ReplaceAll(e.Name, "\\", "/")
	clean = strings.TrimPrefix(clean, "/")
	if clean == "" || strings.HasPrefix(clean, "../") || strings.Contains(clean, "/../") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("unsafe member path %q", e.Name)
	}
	out := filepath.Join(outputDir, filepath.FromSlash(clean))
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return "", err
	}
	data, err := a.ReadEntry(e)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		return "", err
	}
	return out, nil
}
