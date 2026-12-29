package gamedata

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf16"
)

// Art indexes only the UI textures and object references used by the dashboard.
// Keep no open handles between reads so the launcher can patch game files.
type Art struct {
	icons     map[string]artMember
	objects   map[uint32]artMember
	names     map[string]string
	portraits sync.Map
}

type artMember struct {
	archive string
	entry   Entry
}

func (m artMember) read() ([]byte, error) {
	file, err := os.Open(m.archive)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, err
	}
	a := Archive{file: file, size: stat.Size()}
	return a.ReadEntry(m.entry)
}

func LoadArt(rootPath string) (*Art, error) {
	root, err := Open(rootPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	art := &Art{icons: make(map[string]artMember), objects: make(map[uint32]artMember)}
	if shared, err := Open(filepath.Join(filepath.Dir(rootPath), "_Shared-WorldData.wad")); err == nil {
		art.indexIcons(shared)
		shared.Close()
	}
	art.indexIcons(root)
	art.names = make(map[string]string)
	for _, table := range []string{"WizardMobs", "Mobs", "NPCs", "WC-NPCs", "Spells"} {
		if lang, ok := root.Find("Locale/en-US/" + table + ".lang"); ok {
			if data, err := root.ReadEntry(lang); err == nil {
				art.loadNames(table, data)
			}
		}
	}
	if manifest, ok := root.Find("TemplateManifest.xml"); ok {
		data, err := root.ReadEntry(manifest)
		if err != nil {
			return art, err
		}
		if err := art.indexObjects(root, data); err != nil {
			return art, err
		}
	}
	return art, nil
}

func (a *Art) indexIcons(archive *Archive) {
	for _, e := range archive.Entries {
		key := foldName(e.Name)
		if !strings.HasPrefix(key, "gui/summonedimages/") && !strings.HasPrefix(key, "gui/npcportraits/") &&
			!strings.HasPrefix(key, "gui/icons/") && !strings.HasPrefix(key, "gui/art/art_icons_archmastery_pip_") {
			continue
		}
		switch filepath.Ext(key) {
		case ".dds", ".tga", ".jpg":
			if e.Size > 0 && e.Size <= 4<<20 && e.StoredSize() <= 4<<20 {
				a.icons[key] = artMember{archive.Path, e}
			}
		}
	}
}

// Icon returns a versioned local URL only for a member in the UI index.
func (a *Art) Icon(path string) string {
	if a == nil {
		return ""
	}
	key := foldName(path)
	member, ok := a.icons[key]
	if !ok {
		return ""
	}
	return fmt.Sprintf("/api/icon?name=%s&v=%08x", url.QueryEscape(key), member.entry.CRC32)
}

func (a *Art) Texture(key string) ([]byte, error) {
	if a != nil {
		if m, ok := a.icons[key]; ok {
			return m.read()
		}
	}
	return nil, os.ErrNotExist
}

// TemplateManifest contains a compact array of (filename, object ID) records.
// Walk the length-delimited frames once, retaining only object entries.
func (a *Art) indexObjects(root *Archive, data []byte) error {
	if !IsBind(data) {
		return fmt.Errorf("invalid template manifest")
	}
	payload := data[8:]
	if data[4]&8 != 0 {
		if len(payload) < 5 {
			return io.ErrUnexpectedEOF
		}
		if payload[0] == 1 {
			reader, err := zlib.NewReader(bytes.NewReader(payload[5:]))
			if err != nil {
				return err
			}
			defer reader.Close()
			size := binary.LittleEndian.Uint32(payload[1:])
			if size > 64<<20 {
				return fmt.Errorf("oversize template manifest")
			}
			payload = make([]byte, size)
			if _, err := io.ReadFull(reader, payload); err != nil {
				return err
			}
		} else {
			payload = payload[1:]
		}
	}
	r := bitReader{data: payload, bit: 16 * 8}
	count, err := r.readCompactLen()
	if err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		record := payload[r.bit/8:]
		if len(record) < 8 {
			return io.ErrUnexpectedEOF
		}
		size := int(binary.LittleEndian.Uint32(record[4:])/8) + 4
		if size < 29 || size > len(record) {
			return fmt.Errorf("invalid template record %d", i)
		}
		record = record[:size]
		r.bit += size * 8
		if binary.LittleEndian.Uint32(record[12:]) != propertyHash("m_filename", "std::string") ||
			binary.LittleEndian.Uint32(record[size-8:]) != 0x89358f3a {
			continue
		}
		field := bitReader{data: record[16 : size-12]}
		path, err := field.readCompactString()
		if err != nil || !strings.HasPrefix(path, "ObjectData/") {
			continue
		}
		if e, ok := root.Find(path); ok && e.Size <= 2<<20 && e.StoredSize() <= 2<<20 {
			id := binary.LittleEndian.Uint32(record[size-4:])
			a.objects[id] = artMember{root.Path, e}
		}
	}
	return nil
}

func (a *Art) loadNames(table string, data []byte) {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[2*i:])
	}
	lines := strings.Split(strings.ReplaceAll(string(utf16.Decode(units)), "\r\n", "\n"), "\n")
	for i := 1; i+2 < len(lines); i += 3 {
		a.names[table+"_"+lines[i]] = lines[i+2]
	}
}

type Portrait struct{ Name, URL string }

func (a *Art) Enemy(id uint32) Portrait {
	if a == nil {
		return Portrait{}
	}
	m, ok := a.objects[id]
	if !ok {
		return Portrait{}
	}
	if found, ok := a.portraits.Load(id); ok {
		return found.(Portrait)
	}
	var result Portrait
	data, err := m.read()
	if err != nil {
		return result
	}
	doc, err := ParseBind(data)
	if err != nil || doc.Root == nil {
		return result
	}
	for _, prop := range doc.Root.Properties {
		value, _ := prop.Value.(string)
		switch prop.Name {
		case "m_displayName":
			result.Name = a.names[value]
		case "portraitPath":
			parts := strings.Split(value, "|")
			path := foldName(parts[len(parts)-1])
			if !strings.Contains(path, "/") {
				path = "gui/npcportraits/" + path
			}
			result.URL = a.Icon(path)
		}
	}
	a.portraits.Store(id, result)
	return result
}
