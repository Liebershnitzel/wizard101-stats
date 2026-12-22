package schema

import (
	"path/filepath"
	"testing"
	"wizoracle/internal/pe"
)

func stagedSchema(t *testing.T) *Schema {
	t.Helper()
	p, e := filepath.Abs(stagedExe)
	if e != nil {
		t.Fatal(e)
	}
	img, e := pe.Open(p)
	if e != nil {
		t.Skip(e)
	}
	defer img.Close()
	s, e := Harvest(img)
	if e != nil {
		t.Fatal(e)
	}
	return s
}

func TestFunctionAwareWizGameStats(t *testing.T) {
	s := stagedSchema(t)
	c, ok := s.ClassForDesc(0x1434b4460)
	if !ok {
		t.Fatal("WizGameStats missing")
	}
	checks := map[string]uint32{"m_baseHitpoints": 0x50, "m_dmgBonusPercent": 0x160, "m_dmgBonusPercentAll": 0x2c8, "m_criticalHitRatingBySchool": 0x298, "m_pipConversionPercentPerSchool": 0x128}
	for n, w := range checks {
		f, ok := c.Fields[n]
		if !ok {
			t.Errorf("missing %s", n)
			continue
		}
		if f.Offset != w {
			t.Errorf("%s off %#x want %#x", n, f.Offset, w)
		}
		if f.Flags == 0 {
			t.Errorf("%s flags missing", n)
		}
	}
	for _, n := range []string{"m_dmgBonusPercent", "m_criticalHitRatingBySchool"} {
		if c.Fields[n].Kind != KindVectorF32 {
			t.Errorf("%s kind %s", n, c.Fields[n].Kind)
		}
	}
}

func TestRegistrationEvidence(t *testing.T) {
	s := stagedSchema(t)
	p, _ := s.ClassForDesc(0x1434ff4d0)
	if p.Fields["m_hangingEffects"].Kind != KindList {
		t.Fatalf("hanging effects kind=%s", p.Fields["m_hangingEffects"].Kind)
	}
	pc, ok := s.ClassForDesc(0x1434ff3d0)
	if !ok {
		t.Fatal("PipCount missing")
	}
	for _, n := range []string{"m_genericPips", "m_powerPips", "m_shadowPips"} {
		if pc.Fields[n].Kind != KindUInt8 {
			t.Errorf("%s kind=%s", n, pc.Fields[n].Kind)
		}
	}
	st, ok := s.ClassForDesc(0x1434c0a90)
	if !ok {
		t.Fatal("WizardStatTable missing")
	}
	if st.Fields["m_statVector"].Kind != KindVectorF32 {
		t.Errorf("statVector kind=%s", st.Fields["m_statVector"].Kind)
	}
	if st.Fields["m_modifyAll"].Kind != KindBool {
		t.Errorf("modifyAll kind=%s", st.Fields["m_modifyAll"].Kind)
	}
	if st.Fields["m_statType"].Flags != 7 {
		t.Errorf("statType flags=%x", st.Fields["m_statType"].Flags)
	}
}
