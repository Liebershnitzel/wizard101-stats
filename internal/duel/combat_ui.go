package duel

import (
	"bytes"
	"encoding/binary"
	"image"
	"slices"
	"unicode"
	"unicode/utf16"

	"wizoracle/internal/proc"
)

// The combat roster has no player name field. The planning UI binds each
// CombatantControl to a participant and displays its name in BackFrame/Name.
// Validate the whole chain before trusting these client-version UI offsets.
const (
	controlName        = 0x50
	controlParent      = 0x88
	controlParticipant = 0x768
	labelText          = 0x208
	controlRect        = 0xa0
	controlFlags       = 0x9c
	controlSpell       = 0x458
)

func namedControl(r proc.Reader, addr uint64, want string) bool {
	if !isUserPtr(addr) {
		return false
	}
	field, err := proc.ReadBytes(r, addr+controlName, 32)
	if err != nil || u64at(field, 16) != uint64(len(want)) {
		return false
	}
	capacity := u64at(field, 24)
	if capacity >= 16 {
		ptr := u64at(field, 0)
		if !isUserPtr(ptr) || capacity < uint64(len(want)) {
			return false
		}
		field, err = proc.ReadBytes(r, ptr, len(want)+1)
	} else if capacity != 15 || len(want) > 15 {
		return false
	}
	return err == nil && string(field[:len(want)]) == want && field[len(want)] == 0
}

func wizardLabel(r proc.Reader, label uint64) string {
	field, err := proc.ReadBytes(r, label+labelText, 32)
	if err != nil {
		return ""
	}
	n, capacity := u64at(field, 16), u64at(field, 24)
	if n == 0 || n > 48 || capacity < n || capacity < 7 || capacity > 256 {
		return ""
	}
	if capacity >= 8 {
		ptr := u64at(field, 0)
		if !isUserPtr(ptr) {
			return ""
		}
		field, err = proc.ReadBytes(r, ptr, 2*int(n+1))
		if err != nil {
			return ""
		}
	}
	if binary.LittleEndian.Uint16(field[2*n:]) != 0 {
		return ""
	}
	units := make([]uint16, n)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(field[2*i:])
	}
	name := utf16.Decode(units)
	if !unicode.IsLetter(name[0]) {
		return ""
	}
	for _, ch := range name {
		if !unicode.IsLetter(ch) && !unicode.IsMark(ch) && ch != ' ' && ch != '-' && ch != '\'' {
			return ""
		}
	}
	return string(name)
}

func matchWizardLabel(r proc.Reader, label uint64, players map[uint64]uint64, ownerOffset uint64) (uint64, string, CombatantFrame) {
	if !namedControl(r, label, "Name") {
		return 0, "", CombatantFrame{}
	}
	frame, err := proc.U64(r, label+controlParent)
	if err != nil || !namedControl(r, frame, "BackFrame") {
		return 0, "", CombatantFrame{}
	}
	control, err := proc.U64(r, frame+controlParent)
	if err != nil || !namedControl(r, control, "CombatantControl") {
		return 0, "", CombatantFrame{}
	}
	addr, err := proc.U64(r, control+controlParticipant)
	if err != nil || players[addr] == 0 {
		return 0, "", CombatantFrame{}
	}
	name := wizardLabel(r, label)
	gid, err := proc.U64(r, addr+ownerOffset)
	if err != nil || gid != players[addr] {
		return 0, "", CombatantFrame{}
	}
	return gid, name, CombatantFrame{frame, addr, ownerOffset}
}

type CombatUI struct {
	Names  map[uint64]string
	Hand   HandControls
	Frames map[uint64]CombatantFrame
}

// BackFrame contains the combatant's name and health. Binding by owner
// keeps the preview attached when seats move or a creature is replaced.
type CombatantFrame struct {
	frame, participant, ownerOffset uint64
}

func (f CombatantFrame) Bounds(r proc.Reader, gid uint64, size image.Point) image.Rectangle {
	var box image.Rectangle
	parent := f.frame
	// Wizard101 groups the roster in an unnamed, zero-origin container
	// whose own dimensions are (-1,-1). Only its offset is relevant.
	for i, name := range []string{"BackFrame", "CombatantControl", "", "PlanningPhase", "WorldView", "Root"} {
		if !namedControl(r, parent, name) {
			return image.Rectangle{}
		}
		if name == "CombatantControl" {
			participant, err := proc.U64(r, parent+controlParticipant)
			if err != nil || participant != f.participant {
				return image.Rectangle{}
			}
			owner, err := proc.U64(r, participant+f.ownerOffset)
			if err != nil || owner != gid {
				return image.Rectangle{}
			}
		}
		b, err := proc.ReadBytes(r, parent+controlParent, controlRect-controlParent+16)
		if err != nil || b[controlFlags-controlParent]&1 == 0 {
			return image.Rectangle{}
		}
		rect := uiRect(b[controlRect-controlParent:])
		if name != "" && (rect.Empty() || rect.Dx() > 32768 || rect.Dy() > 32768) {
			return image.Rectangle{}
		}
		if name == "Root" && rect.Size() != size {
			return image.Rectangle{}
		}
		if i == 0 {
			box = rect
		} else {
			box = box.Add(rect.Min)
		}
		parent = u64at(b, 0)
	}
	if !box.In(image.Rectangle{Max: size}) {
		return image.Rectangle{}
	}
	return box
}

// Card1 through Card7 are physical controls, not indices into the hand.
// Discards can leave holes and duplicate cards have distinct spell pointers.
type HandControls struct {
	parent uint64
	cards  [7]uint64
}

func (h HandControls) Found() bool { return h.parent != 0 }

func (h *HandControls) discover(r proc.Reader, base uint64, data []byte) {
	for cursor := 0; cursor < len(data); {
		index := bytes.Index(data[cursor:], []byte("Card"))
		if index < 0 {
			return
		}
		pos := cursor + index
		cursor = pos + 4
		if pos < controlName || pos%8 != 0 || pos+32 > len(data) || data[pos+4] < '1' || data[pos+4] > '7' ||
			data[pos+5] != 0 || u64at(data, pos+16) != 5 || u64at(data, pos+24) != 15 {
			continue
		}
		addr := base + uint64(pos-controlName)
		parent, err := proc.U64(r, addr+controlParent)
		if err != nil || !namedControl(r, parent, "Hand") || h.Found() && h.parent != parent {
			continue
		}
		h.parent = parent
		h.cards[data[pos+4]-'1'] = addr
	}
}

func uiRect(b []byte) image.Rectangle {
	coord := func(off int) int { return int(int32(binary.LittleEndian.Uint32(b[off:]))) }
	return image.Rectangle{Min: image.Pt(coord(0), coord(4)), Max: image.Pt(coord(8), coord(12))}
}

// Bounds revalidates the UI tree and reads current positions in the game's
// logical coordinates. Match pointers, never card name, slot number or art.
func (h HandControls) Bounds(r proc.Reader, predictions []Prediction) (image.Point, []image.Rectangle) {
	parent := h.parent
	var origin, size image.Point
	for _, name := range []string{"Hand", "SpellSelection", "PlanningPhaseSubWindow", "Alignment", "PlanningPhase", "WorldView", "Root"} {
		if !namedControl(r, parent, name) {
			return image.Point{}, nil
		}
		b, err := proc.ReadBytes(r, parent+controlParent, controlRect-controlParent+16)
		if err != nil {
			return image.Point{}, nil
		}
		rect := uiRect(b[controlRect-controlParent:])
		if rect.Empty() || rect.Dx() > 32768 || rect.Dy() > 32768 {
			return image.Point{}, nil
		}
		origin = origin.Add(rect.Min)
		size = rect.Size()
		parent = u64at(b, 0)
	}
	boxes := make([]image.Rectangle, len(predictions))
	for i, addr := range h.cards {
		if !isUserPtr(addr) {
			continue
		}
		b, err := proc.ReadBytes(r, addr, controlSpell+8)
		if err != nil || u64at(b, controlParent) != h.parent || string(b[controlName:controlName+4]) != "Card" ||
			b[controlName+4] != '1'+byte(i) || b[controlFlags]&1 == 0 {
			continue
		}
		spell := u64at(b, controlSpell)
		rect := uiRect(b[controlRect:]).Add(origin)
		if !isUserPtr(spell) || rect.Empty() || !rect.In(image.Rectangle{Max: size}) {
			continue
		}
		for j, pred := range predictions {
			if pred.Card.Addr == spell {
				if !boxes[j].Empty() {
					return size, nil
				}
				boxes[j] = rect
			}
		}
	}
	return size, boxes
}

// ReadCombatUI runs off the polling path. players is keyed by the current
// participant address, with the full owner ID as the value.
func ReadCombatUI(pid uint32, players map[uint64]uint64, layout Layout, findHand bool) CombatUI {
	ui := CombatUI{Names: make(map[uint64]string), Frames: make(map[uint64]CombatantFrame)}
	pr, err := proc.Attach(pid)
	if err != nil {
		return ui
	}
	defer pr.Close()
	offset, ok := layout.off("m_ownerID.m_full")
	if !ok {
		offset = 0x70
	}
	regions, err := pr.CommittedRegions()
	if err != nil {
		return ui
	}
	var buffer scanBuffer
	for _, reg := range regions {
		if reg.Size > 64<<20 || reg.Base >= 0x7ff000000000 {
			continue
		}
		data, err := buffer.read(pr, reg)
		if err != nil {
			continue
		}
		if findHand {
			ui.Hand.discover(pr, reg.Base, data)
		}
		for cursor := 0; cursor < len(data); {
			index := bytes.Index(data[cursor:], []byte("Name\x00"))
			if index < 0 {
				break
			}
			pos := cursor + index
			cursor = pos + 5
			if pos < controlName || pos%8 != 0 || pos+32 > len(data) || u64at(data, pos+16) != 4 || u64at(data, pos+24) != 15 {
				continue
			}
			label := reg.Base + uint64(pos-controlName)
			gid, name, frame := matchWizardLabel(pr, label, players, offset)
			if gid != 0 {
				ui.Frames[gid] = frame
			}
			if name != "" {
				ui.Names[gid] = name
			}
		}
		if len(ui.Names) == len(players) && (!findHand || !slices.Contains(ui.Hand.cards[:], uint64(0))) {
			break
		}
	}
	return ui
}
