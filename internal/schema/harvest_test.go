package schema

import (
	"os"
	"path/filepath"
	"testing"

	"wizoracle/internal/pe"
)

const stagedExe = "../../../staging/bin/WizardGraphicalClient.exe"

func openStaged(t *testing.T) *pe.Image {
	t.Helper()
	abs, err := filepath.Abs(stagedExe)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(abs); err != nil {
		t.Skipf("staged exe not available: %v", err)
	}
	img, err := pe.Open(abs)
	if err != nil {
		t.Fatalf("open staged exe: %v", err)
	}
	t.Cleanup(func() { img.Close() })
	return img
}

func harvestStaged(t *testing.T) *Schema {
	t.Helper()
	img := openStaged(t)
	s, err := Harvest(img)
	if err != nil {
		t.Fatalf("harvest: %v", err)
	}
	return s
}

// The registrar argmax should land in the 0x140253xxx family, and the
// movement class at descriptor 0x1434725d0 must contain m_fWalkSpeed @ 0x84,
// m_fRunSpeed @ 0x88, m_fFlySpeed @ 0x8c (verified by hand-disassembly).
func TestHarvestStaged(t *testing.T) {
	s := harvestStaged(t)
	t.Logf("registrar=0x%x sites=%d classes=%d", s.Registrar, s.Sites, len(s.Classes))
	if s.Sites < 1500 {
		t.Errorf("only %d sites harvested", s.Sites)
	}
	c, ok := s.ClassForDesc(0x1434725d0)
	if !ok {
		t.Fatalf("class descriptor 0x1434725d0 not found")
	}
	for name, off := range map[string]uint32{
		"m_fWalkSpeed": 0x84,
		"m_fRunSpeed":  0x88,
		"m_fFlySpeed":  0x8c,
	} {
		f, ok := c.FieldAt(name)
		if !ok {
			t.Errorf("field %s missing", name)
			continue
		}
		if f.Offset != off {
			t.Errorf("%s offset = 0x%x, want 0x%x", name, f.Offset, off)
		}
		if f.Tag != 7 {
			t.Errorf("%s tag = %d, want 7 (float)", name, f.Tag)
		}
	}

	// Duel class invariants (variant-B registration)
	d, ok := s.ClassForDesc(0x143502e60)
	if !ok {
		t.Fatalf("duel class 0x143502e60 not found")
	}
	for name, off := range map[string]uint32{
		"m_flatParticipantList": 0x50,
		"m_combatResolver":      0x88,
		"m_roundNum":            0xc0,
	} {
		if f, ok := d.FieldAt(name); !ok {
			t.Errorf("duel field %s missing", name)
		} else if f.Offset != off {
			t.Errorf("duel %s @0x%x, want 0x%x", name, f.Offset, off)
		}
	}

	// CombatParticipant: the money fields — hidden enemy stats must exist
	p, ok := s.ClassForDesc(0x1434ff4d0)
	if !ok {
		t.Fatalf("participant class 0x1434ff4d0 not found")
	}
	for name, off := range map[string]uint32{
		"m_statDamage":     0x358,
		"m_statResist":     0x35c,
		"m_statPierce":     0x360,
		"m_playerHealth":   0xfc,
		"m_hangingEffects": 0x1b8,
		"m_pipCount":       0x98,
	} {
		if f, ok := p.FieldAt(name); !ok {
			t.Errorf("participant field %s missing", name)
		} else if f.Offset != off {
			t.Errorf("participant %s @0x%x, want 0x%x", name, f.Offset, off)
		}
	}
}

func TestFindDuelishClasses(t *testing.T) {
	s := harvestStaged(t)
	for _, probe := range [][]string{
		{"m_flatParticipantList"},
		{"m_baseSpellDamage"},
		{"m_damageBonusPercent"},
		{"m_critAndBlockValues"},
	} {
		cs := s.FindClassByFields(probe...)
		t.Logf("%v -> %d classes", probe, len(cs))
		for _, c := range cs {
			t.Logf("  desc=0x%x fields=%d", c.Desc, len(c.Fields))
		}
	}
}

// Targeted single-field harvest on duel-critical member names.
func TestHarvestFields(t *testing.T) {
	img := openStaged(t)
	for _, name := range []string{
		"m_flatParticipantList", "m_damageBonusPercent", "m_damageBonusFlat",
		"m_damageReducePercent", "m_damageReduceFlat", "m_baseSpellDamage",
		"m_critAndBlockValues", "m_damageIncoming", "m_damageOutgoing",
		"m_criticalHitRating", "m_CritHitList", "m_health", "m_maxHealth",
		"m_accuracy", "m_pip", "m_pips", "m_powerPips", "m_shadowPips",
		"m_currentRound", "m_damageType", "m_enchantmentSpellTemplateID",
	} {
		desc, f, err := HarvestField(img, name)
		if err != nil {
			t.Logf("%-28s MISS: %v", name, err)
			continue
		}
		t.Logf("%-28s desc=0x%x off=0x%x tag=%d site=0x%x", name, desc, f.Offset, f.Tag, f.SiteVA)
	}
}
