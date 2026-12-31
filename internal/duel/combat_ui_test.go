package duel

import (
	"image"
	"testing"
)

func (b *memBuilder) uiControl(addr, parent uint64, name string, rect image.Rectangle) {
	field := addr + controlName
	dst := field
	capacity := uint64(15)
	if len(name) > 15 {
		dst = addr + 0x300
		b.u64(field, dst)
		capacity = 31
	}
	copy(b.m.Buf[dst-testBase:], name)
	b.u64(field+16, uint64(len(name)))
	b.u64(field+24, capacity)
	b.u64(addr+controlParent, parent)
	b.u8(addr+0x9c, 3)
	for i, v := range []int{rect.Min.X, rect.Min.Y, rect.Max.X, rect.Max.Y} {
		b.u32(addr+controlRect+4*uint64(i), uint32(v))
	}
}

func TestHandControlsMatchCurrentSpellAcrossDiscards(t *testing.T) {
	b := newMem(testBase, 0xb000)
	full := image.Rect(0, 0, 1848, 773)
	b.uiControl(testBase, 0, "Root", full)
	b.uiControl(testBase+0x1000, testBase, "WorldView", full)
	b.uiControl(testBase+0x2000, testBase+0x1000, "PlanningPhase", full)
	b.uiControl(testBase+0x3000, testBase+0x2000, "Alignment", image.Rect(336, 237, 1511, 537))
	b.uiControl(testBase+0x4000, testBase+0x3000, "PlanningPhaseSubWindow", image.Rect(0, 0, 1175, 300))
	b.uiControl(testBase+0x5000, testBase+0x4000, "SpellSelection", image.Rect(188, 0, 988, 305))
	hand := testBase + 0x6000
	b.uiControl(hand, testBase+0x5000, "Hand", image.Rect(0, 92, 800, 220))
	left, right := testBase+0x7000, testBase+0x8000
	b.uiControl(left, hand, "Card3", image.Rect(401, 16, 465, 112))
	b.uiControl(right, hand, "Card1", image.Rect(535, 16, 599, 112))
	b.u64(left+controlSpell, testBase+0x9000)
	b.u64(right+controlSpell, testBase+0xa000)
	predictions := []Prediction{
		{Card: Card{Addr: testBase + 0xa000, Name: "Epic"}},
		{Card: Card{Addr: testBase + 0x9000, Name: "Epic"}},
	}
	var controls HandControls
	controls.discover(b.m, testBase, b.m.Buf)
	size, boxes := controls.Bounds(b.m, predictions)
	if size != full.Size() || len(boxes) != 2 || boxes[0] != image.Rect(1059, 345, 1123, 441) || boxes[1] != image.Rect(925, 345, 989, 441) {
		t.Fatalf("incorrect control mapping %v %v", size, boxes)
	}
	b.u64(right+controlSpell, 0)
	_, boxes = controls.Bounds(b.m, predictions)
	if !boxes[0].Empty() || boxes[1].Empty() {
		t.Fatalf("discarded duplicate still matched %v", boxes)
	}
	b.u64(hand+controlParent, 0)
	if _, boxes := controls.Bounds(b.m, predictions); boxes != nil {
		t.Fatalf("stale controls matched %v", boxes)
	}
}

func TestWizardLabelRequiresParticipantIdentity(t *testing.T) {
	b := newMem(testBase, 0x8000)
	player, control, frame, label := testBase, testBase+0x1000, testBase+0x2000, testBase+0x3000
	root, world, planning, roster := testBase+0x4000, testBase+0x5000, testBase+0x6000, testBase+0x7000
	full := image.Rect(0, 0, 1405, 878)
	b.uiControl(root, 0, "Root", full)
	b.uiControl(world, root, "WorldView", full)
	b.uiControl(planning, world, "PlanningPhase", full)
	b.uiControl(roster, planning, "", image.Rectangle{Max: image.Pt(-1, -1)})
	b.uiControl(control, roster, "CombatantControl", image.Rect(1068, 753, 1230, 868))
	b.uiControl(frame, control, "BackFrame", image.Rect(34, 40, 162, 115))
	b.uiControl(label, frame, "Name", image.Rectangle{})
	b.u64(control+controlParticipant, player)
	b.u64(player+0x70, 123)
	for i, c := range "Cody" {
		b.u8(label+labelText+2*uint64(i), byte(c))
	}
	b.u64(label+labelText+16, 4)
	b.u64(label+labelText+24, 7)
	players := map[uint64]uint64{player: 123}
	gid, name, plate := matchWizardLabel(b.m, label, players, 0x70)
	if gid != 123 || name != "Cody" {
		t.Fatal(gid, name)
	}
	if got := plate.Bounds(b.m, gid, full.Size()); got != image.Rect(1102, 793, 1230, 868) {
		t.Fatalf("misplaced health strip %v", got)
	}
	if !plate.Bounds(b.m, gid, image.Pt(1440, 900)).Empty() {
		t.Fatal("mixed UI sizes after resize")
	}
	b.u8(planning+controlFlags, 0)
	if !plate.Bounds(b.m, gid, full.Size()).Empty() {
		t.Fatal("matched hidden health strip")
	}
	b.u8(planning+controlFlags, 3)
	b.u64(player+0x70, 456)
	if !plate.Bounds(b.m, gid, full.Size()).Empty() {
		t.Fatal("participant replacement inherited forecast")
	}
	if _, name, _ := matchWizardLabel(b.m, label, players, 0x70); name != "" {
		t.Fatalf("reused participant inherited name %q", name)
	}
}
