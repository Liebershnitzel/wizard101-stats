package duel

import (
	"errors"
	"reflect"
	"sort"
	"time"

	"wizoracle/internal/debuglog"
	"wizoracle/internal/proc"
)

// ErrNoPlayerStats is returned when no live WizGameStats object is found in memory.
var ErrNoPlayerStats = errors.New("no live WizGameStats object found")

// ReadStats decodes a standalone WizGameStats object at addr (usable outside of battle).
func (rd *Reader) ReadStats(addr uint64) (*Stats, error) {
	if !isUserPtr(addr) {
		return nil, ErrNoPlayerStats
	}
	var s Stats
	rd.readStats(addr, &s)
	if !s.DamageByIndex.Valid || !s.ResistByIndex.Valid || !s.AccuracyByIndex.Valid {
		return nil, ErrNoPlayerStats
	}
	return &s, nil
}

// ReadCharacterStats applies the same checks to a cached address and a new
// scan. Combat copies can remain readable after the duel ends, even while the
// actual character block changes. Addresses can also be reused for new gear.
func (rd *Reader) ReadCharacterStats(addr uint64, recent *Duel) (*Stats, error) {
	s, err := rd.ReadStats(addr)
	if err != nil {
		return nil, err
	}
	if s.ReferenceLevel < 1 || s.ReferenceLevel > 250 ||
		s.BaseHitpoints < 50 || s.BaseHitpoints > 200_000 || s.CurrentHitpoints < 0 || s.CurrentHitpoints > 200_000 ||
		s.DamageAllPct < -5 || s.DamageAllPct > 500 || s.ResistAllPct < -5 || s.ResistAllPct > 500 {
		return nil, ErrNoPlayerStats
	}
	if recent != nil {
		for i := range recent.Participants {
			p := &recent.Participants[i]
			if p.GameStatsAddr == addr && sameGearStats(p.Stats, *s) {
				return nil, ErrNoPlayerStats
			}
		}
	}
	return s, nil
}

func sameGearStats(previous, current Stats) bool {
	// Only the participant carries rolled-up combat caches. Healing alone
	// and changes to diagnostics don't indicate a new character sheet.
	previous.StatDamage, previous.StatResist, previous.StatPierce = current.StatDamage, current.StatResist, current.StatPierce
	previous.CurrentHitpoints = current.CurrentHitpoints
	previous.Decode = current.Decode
	return reflect.DeepEqual(previous, current)
}

// StatsCandidate describes one validated WizGameStats instance found in memory.
type StatsCandidate struct {
	Addr  uint64
	Score int
	Stats *Stats
}

// LocatePlayerStats scans committed process memory for live WizGameStats objects
// (works outside of battle, e.g. while standing in the Commons) and returns the
// highest-scoring player stat block.
func LocatePlayerStats(pr *proc.ProcessReader, rd *Reader, recent *Duel) (uint64, *Stats, error) {
	t0 := time.Now()
	if len(rd.Stats) == 0 {
		return 0, nil, errors.New("WizGameStats layout missing from schema")
	}
	dmgOff, ok1 := rd.Stats.off("m_dmgBonusPercent")
	dmgFlatOff, ok1b := rd.Stats.off("m_dmgBonusFlat")
	resOff, ok2 := rd.Stats.off("m_dmgReducePercent")
	resFlatOff, ok2b := rd.Stats.off("m_dmgReduceFlat")
	accOff, ok3 := rd.Stats.off("m_accBonusPercent")
	prcOff, ok3b := rd.Stats.off("m_apBonusPercent")
	if !ok1 || !ok1b || !ok2 || !ok2b || !ok3 || !ok3b {
		return 0, nil, errors.New("WizGameStats core vector offsets missing from schema")
	}
	minSpan := int(dmgOff) + 24
	for _, end := range []int{int(dmgFlatOff) + 24, int(resOff) + 24, int(resFlatOff) + 24, int(accOff) + 24, int(prcOff) + 24} {
		if end > minSpan {
			minSpan = end
		}
	}

	regs, err := pr.CommittedRegions()
	if err != nil {
		return 0, nil, err
	}

	validVecHdr := func(mem []byte, base int) (uint64, bool) {
		b := u64at(mem, base)
		e := u64at(mem, base+8)
		c := u64at(mem, base+16)
		if !isUserPtr(b) || b%4 != 0 || e <= b || c < e {
			return 0, false
		}
		ext := e - b
		if ext%4 != 0 || ext < 7*4 || ext > 24*4 || c-b > 64*4 {
			return 0, false
		}
		return ext, true
	}

	var cands []StatsCandidate
	var buffer scanBuffer
	for _, reg := range regs {
		if reg.Size > 64<<20 || reg.Base >= 0x7ff000000000 {
			continue
		}
		mem, err := buffer.read(pr, reg)
		if err != nil {
			continue
		}
		for i := 0; i+minSpan <= len(mem); i += 8 {
			ext1, ok := validVecHdr(mem, i+int(dmgOff))
			if !ok {
				continue
			}
			if ext, ok := validVecHdr(mem, i+int(dmgFlatOff)); !ok || ext != ext1 {
				continue
			}
			if ext, ok := validVecHdr(mem, i+int(resOff)); !ok || ext != ext1 {
				continue
			}
			if ext, ok := validVecHdr(mem, i+int(resFlatOff)); !ok || ext != ext1 {
				continue
			}
			if ext, ok := validVecHdr(mem, i+int(accOff)); !ok || ext != ext1 {
				continue
			}
			if ext, ok := validVecHdr(mem, i+int(prcOff)); !ok || ext != ext1 {
				continue
			}

			obj := reg.Base + uint64(i)
			s, err := rd.ReadCharacterStats(obj, recent)
			if err != nil {
				continue
			}
			score := 0
			for _, v := range []FloatVector{
				s.DamageByIndex, s.DamageFlatByIndex, s.AccuracyByIndex, s.PierceByIndex,
				s.ResistByIndex, s.ResistFlatByIndex, s.CritRatingByIndex, s.BlockRatingByIndex,
				s.PipConversionByIndex,
			} {
				if v.Valid {
					score += 5
					for _, x := range v.Values {
						if x != 0 {
							score += 2
						}
					}
				}
			}
			if s.CurrentHitpoints >= 50 {
				score += 40
			}
			if s.PowerPipBonusAll > 0 {
				score += 25
			}
			if s.DamageAllPct != 0 || s.ResistAllPct != 0 || s.PierceAllPct != 0 {
				score += 20
			}
			if s.ArchmasteryBase > 0 || s.ShadowPipRating > 0 {
				score += 20
			}
			cands = append(cands, StatsCandidate{Addr: obj, Score: score, Stats: s})
		}
	}

	if len(cands) == 0 {
		debuglog.Debug("stats.locate", "no WizGameStats found in %s", time.Since(t0).Round(time.Millisecond))
		return 0, nil, ErrNoPlayerStats
	}

	sort.Slice(cands, func(i, j int) bool {
		// Combat copies often store pre-gear base HP below current HP.
		a, b := cands[i].Stats, cands[j].Stats
		if (a.CurrentHitpoints <= a.BaseHitpoints) != (b.CurrentHitpoints <= b.BaseHitpoints) {
			return a.CurrentHitpoints <= a.BaseHitpoints
		}
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		if cands[i].Stats.ReferenceLevel != cands[j].Stats.ReferenceLevel {
			return cands[i].Stats.ReferenceLevel > cands[j].Stats.ReferenceLevel
		}
		return cands[i].Addr < cands[j].Addr
	})

	for idx, c := range cands {
		if idx >= 10 {
			break
		}
		debuglog.Locate("WizGameStats[%d] addr=%#x score=%d lvl=%.0f hp=%.0f/%.0f dmgAll=%.2f resAll=%.2f prcAll=%.2f ppip=%.2f scale=%s",
			idx, c.Addr, c.Score, c.Stats.ReferenceLevel, c.Stats.CurrentHitpoints, c.Stats.BaseHitpoints,
			c.Stats.DamageAllPct, c.Stats.ResistAllPct, c.Stats.PierceAllPct, c.Stats.PowerPipBonusAll, c.Stats.UnitScale)
	}

	best := cands[0]
	debuglog.Info("stats.locate", "found %d WizGameStats in %s; best=%#x score=%d hp=%.0f/%.0f lvl=%.0f dmgAll=%.2f resAll=%.2f scale=%s",
		len(cands), time.Since(t0).Round(time.Millisecond), best.Addr, best.Score,
		best.Stats.CurrentHitpoints, best.Stats.BaseHitpoints, best.Stats.ReferenceLevel,
		best.Stats.DamageAllPct, best.Stats.ResistAllPct, best.Stats.UnitScale)
	return best.Addr, best.Stats, nil
}
