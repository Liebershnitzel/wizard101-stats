package duel

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"wizoracle/internal/debuglog"
	"wizoracle/internal/proc"
)

// ErrNoActiveDuel is returned when scanning completes without any candidate
// passing strict structural duel validation.
var ErrNoActiveDuel = errors.New("no active duel found")

// CandidateReport explains why a memory address was accepted or rejected as a
// live Duel object, along with its validation score.
type CandidateReport struct {
	Addr              uint64   `json:"addr"`
	Score             int      `json:"score"`
	Valid             bool     `json:"valid"`
	Rejection         string   `json:"rejection,omitempty"`
	Checks            []string `json:"checks,omitempty"`
	DuelID            uint64   `json:"duel_id,omitempty"`
	Round             int      `json:"round,omitempty"`
	Phase             int      `json:"phase"`
	PhaseName         string   `json:"phase_name,omitempty"`
	ParticipantCount  int      `json:"participant_count,omitempty"`
	TeamCount         int      `json:"team_count,omitempty"`
	HasPlayer         bool     `json:"has_player,omitempty"`
	HasValidGameStats bool     `json:"has_valid_game_stats,omitempty"`
}

// DuelPhaseName maps the client kPhase_* enum order observed in
// WizardGraphicalClient.exe (0x02e48a18..0x02e48b38).
func DuelPhaseName(phase int) string {
	switch phase {
	case 0:
		return "Starting"
	case 1:
		return "PrePlanning"
	case 2:
		return "Planning"
	case 3:
		return "PreExecution"
	case 4:
		return "Execution"
	case 5:
		return "Resolution"
	case 6:
		return "Victory"
	case 7:
		return "Ended"
	default:
		return fmt.Sprintf("Phase#%d", phase)
	}
}

func isUserPtr(v uint64) bool {
	return v >= 0x10000 && v < 0x0000800000000000
}

func isBoolByte(v uint8) bool {
	return v == 0 || v == 1
}

// saneFloat rejects NaN, Inf, denormalized/subnormal garbage (such as 6.58e-33),
// and values outside [lo, hi]. When allowZero is true, exact 0.0 is accepted.
func saneFloat(v float32, lo, hi float64, allowZero bool) bool {
	f := float64(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return false
	}
	if f == 0 {
		return allowZero
	}
	if math.Abs(f) < 1e-4 {
		return false
	}
	return f >= lo && f <= hi
}

func (rd *Reader) duelOff(name string, def uint64) uint64 {
	if o, ok := rd.Duel.off(name); ok {
		return o
	}
	return def
}

// duelPhaseOff returns the real m_duelPhase offset. The bulk schema harvester
// can mis-attribute m_duelPhase to +0x128 (colliding with
// m_gameObjectAnimStateTracker, a 0x58-byte object whose vtable pointer sits at
// +0x128). When that collision is detected, use m_roundNum+4 (+0xc4).
func (rd *Reader) duelPhaseOff() uint64 {
	o, ok := rd.Duel.off("m_duelPhase")
	if !ok {
		return rd.duelOff("m_roundNum", 0xc0) + 4
	}
	if animOff, aok := rd.Duel.off("m_gameObjectAnimStateTracker"); aok && o == animOff {
		return rd.duelOff("m_roundNum", 0xc0) + 4
	}
	return o
}

func (rd *Reader) partOff(name string, def uint64) uint64 {
	if o, ok := rd.Participant.off(name); ok {
		return o
	}
	return def
}

// ValidateDuelCandidate performs strict structural validation across the Duel
// header, its MSVC participant std::vector, and EVERY participant entry.
// Hard failures reject garbage objects immediately (for example bogus heap
// hits with 1 participant, hp=0/15, scalarDamage=6.58e-33, or random bools).
func (rd *Reader) ValidateDuelCandidate(obj uint64) CandidateReport {
	rep := CandidateReport{Addr: obj}
	reject := func(format string, args ...any) CandidateReport {
		rep.Valid = false
		rep.Rejection = fmt.Sprintf(format, args...)
		return rep
	}
	pass := func(msg string, pts int) {
		rep.Score += pts
		rep.Checks = append(rep.Checks, msg)
	}

	if !isUserPtr(obj) || obj%8 != 0 {
		return reject("duel address 0x%x not aligned user pointer", obj)
	}

	phase, err := proc.U32(rd.R, obj+rd.duelPhaseOff())
	if err != nil {
		return reject("m_duelPhase unreadable: %v", err)
	}
	rep.Phase = int(phase)
	rep.PhaseName = DuelPhaseName(int(phase))
	if phase > 6 {
		return reject("m_duelPhase=%d (%s) outside active range [0,6]", phase, rep.PhaseName)
	}
	pass("phase_valid", 5)

	round, err := proc.U32(rd.R, obj+rd.duelOff("m_roundNum", 0xc0))
	if err != nil {
		return reject("m_roundNum unreadable: %v", err)
	}
	rep.Round = int(round)
	if round > 500 || (round == 0 && phase != 0) {
		return reject("m_roundNum=%d implausible for phase %d", round, phase)
	}
	pass("round_valid", 5)

	for _, bSpec := range []struct {
		name string
		def  uint64
	}{
		{"m_bPVP", 0xb0},
		{"m_bBattleground", 0xb1},
		{"m_bRaid", 0xb2},
	} {
		b, e := proc.U8(rd.R, obj+rd.duelOff(bSpec.name, bSpec.def))
		if e != nil || !isBoolByte(b) {
			return reject("%s=%d invalid bool byte", bSpec.name, b)
		}
	}
	pass("flags_valid", 5)

	// Validate m_flatParticipantList early so real duels are never rejected by
	// uncertain float encodings (e.g. integer m_planningTimer or -1 limits)
	// before participants are even inspected.
	items, n, err := rd.readPointerVector(obj+rd.duelOff("m_flatParticipantList", 0x50), 16)
	if err != nil {
		return reject("m_flatParticipantList: %v", err)
	}
	if n < 2 || n > 16 {
		return reject("participant count=%d outside [2,16]", n)
	}
	rep.ParticipantCount = n
	pass("participant_vector_valid", 15)

	sd, sde := proc.F32(rd.R, obj+rd.duelOff("m_scalarDamage", 0x258))
	if sde == nil && !saneFloat(sd, 0.05, 20.0, true) {
		return reject("m_scalarDamage=%g implausible", sd)
	}
	if sde == nil && sd == 1.0 {
		pass("scalar_damage_is_1", 10)
	} else {
		pass("scalars_sane", 4)
	}

	// Optional scalar/timer fields: reward sane floats but do not hard-reject
	// (e.g. m_planningTimer may be uint32 or -1, limits may be negative/unset).
	if sp, e := proc.F32(rd.R, obj+rd.duelOff("m_scalarPierce", 0x260)); e == nil && saneFloat(sp, 0.05, 20.0, true) {
		pass("scalar_pierce_sane", 3)
	}
	if dl, e := proc.F32(rd.R, obj+rd.duelOff("m_damageLimit", 0x264)); e == nil && saneFloat(dl, 0, 10_000_000, true) {
		pass("damage_limit_sane", 2)
	}
	if rl, e := proc.F32(rd.R, obj+rd.duelOff("m_resistLimit", 0x270)); e == nil && saneFloat(rl, 0, 1000, true) {
		pass("resist_limit_sane", 2)
	}
	if pt, e := proc.F32(rd.R, obj+rd.duelOff("m_planningTimer", 0x90)); e == nil && saneFloat(pt, -5, 600, true) {
		pass("planning_timer_sane", 2)
	}

	duelID, err := proc.U64(rd.R, obj+rd.duelOff("m_duelID.m_full", 0x48))
	if err != nil || duelID == 0 || duelID == obj {
		return reject("m_duelID=0x%x invalid", duelID)
	}
	rep.DuelID = duelID
	pass("duel_id_valid", 5)

	resolverPtr, err := proc.U64(rd.R, obj+rd.duelOff("m_combatResolver", 0x88))
	if err != nil {
		return reject("m_combatResolver unreadable: %v", err)
	}
	if resolverPtr != 0 && !isUserPtr(resolverPtr) {
		return reject("m_combatResolver=0x%x invalid pointer", resolverPtr)
	}
	if resolverPtr != 0 {
		pass("combat_resolver_ptr", 8)
	}

	seen := make(map[uint64]bool, n)
	teams := make(map[int]bool)
	aliveCount := 0
	for i, p := range items {
		if !isUserPtr(p) {
			return reject("participant[%d]=0x%x invalid ptr", i, p)
		}
		if seen[p] {
			return reject("duplicate participant ptr 0x%x", p)
		}
		seen[p] = true

		hp, e1 := proc.U32(rd.R, p+rd.partOff("m_playerHealth", 0xfc))
		mhp, e2 := proc.U32(rd.R, p+rd.partOff("m_maxPlayerHealth", 0x100))
		if e1 != nil || e2 != nil || mhp < 15 || mhp > 2_000_000 || hp > mhp {
			return reject("participant[%d] hp=%d/%d implausible", i, hp, mhp)
		}
		if hp > 0 {
			aliveCount++
		}

		isPlayer, e1 := proc.U8(rd.R, p+rd.partOff("m_isPlayer", 0x80))
		isMinion, e2 := proc.U8(rd.R, p+rd.partOff("m_isMinion", 0x1a0))
		isMonster, e3 := proc.U8(rd.R, p+rd.partOff("m_isMonster", 0x1ac))
		stunned, e4 := proc.U8(rd.R, p+rd.partOff("m_stunned", 0xbc))
		untarget, e5 := proc.U8(rd.R, p+rd.partOff("m_untargetable", 0xce))
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil ||
			!isBoolByte(isPlayer) || !isBoolByte(isMinion) || !isBoolByte(isMonster) ||
			!isBoolByte(stunned) || !isBoolByte(untarget) {
			return reject("participant[%d] invalid bool flags", i)
		}
		if isPlayer == 1 && isMonster == 1 {
			return reject("participant[%d] both isPlayer and isMonster", i)
		}
		if isPlayer == 1 {
			rep.HasPlayer = true
		}

		team, e := proc.U32(rd.R, p+rd.partOff("m_teamID", 0x90))
		if e != nil || team > 3 {
			return reject("participant[%d] teamID=%d outside [0,3]", i, team)
		}
		teams[int(team)] = true

		mhs, e := proc.U32(rd.R, p+rd.partOff("m_maxHandSize", 0x108))
		if e != nil || mhs > 32 {
			return reject("participant[%d] maxHandSize=%d implausible", i, mhs)
		}

		for _, sSpec := range []struct {
			name string
			def  uint64
		}{
			{"m_statDamage", 0x358},
			{"m_statResist", 0x35c},
			{"m_statPierce", 0x360},
		} {
			v, se := proc.F32(rd.R, p+rd.partOff(sSpec.name, sSpec.def))
			if se != nil || !saneFloat(v, -500, 5000, true) {
				return reject("participant[%d] %s=%g implausible", i, sSpec.name, v)
			}
		}

		gs, e := proc.U64(rd.R, p+rd.partOff("m_pGameStats", 0x148))
		if e != nil {
			return reject("participant[%d] m_pGameStats unreadable", i)
		}
		if gs != 0 && !isUserPtr(gs) {
			return reject("participant[%d] m_pGameStats=0x%x invalid ptr", i, gs)
		}
		if gs != 0 && len(rd.Stats) > 0 {
			if vec := rd.statVec(gs, "m_dmgBonusPercent"); vec.Valid {
				rep.HasValidGameStats = true
				rep.Score += 12
			}
		}

		hpPtr, e := proc.U64(rd.R, p+rd.partOff("m_pHand", 0x110))
		if e != nil {
			return reject("participant[%d] m_pHand unreadable", i)
		}
		if hpPtr != 0 && !isUserPtr(hpPtr) {
			return reject("participant[%d] m_pHand=0x%x invalid ptr", i, hpPtr)
		}
		if hpPtr != 0 {
			if _, he := rd.readSharedPtrList(hpPtr+spellListHead, 64); he == nil {
				rep.Score += 6
			}
		}

		// Reward valid public/private hanging-effect list sentinels.
		if _, ee := rd.readSharedPtrList(p+participantPublicHangingEffects, 128); ee == nil {
			rep.Score += 4
		}
		if _, ee := rd.readSharedPtrList(p+participantHangingEffects, 128); ee == nil {
			rep.Score += 3
		}
		var tmp Participant
		rd.decodePipCount(p, rd.partOff("m_pipCount", 0x98), &tmp)
		if tmp.Pips.Confidence == "medium" || tmp.Pips.Confidence == "high" {
			rep.Score += 3
		}
	}

	rep.TeamCount = len(teams)
	if aliveCount == 0 {
		return reject("all %d participants have hp=0", n)
	}
	if len(teams) < 2 {
		return reject("only %d distinct team(s) among %d participants", len(teams), n)
	}
	if rep.HasPlayer {
		pass("has_player", 10)
	}
	if rep.HasValidGameStats {
		pass("has_valid_gamestats", 15)
	}
	pass("participants_validated", 20)
	rep.Valid = true
	return rep
}

func f32at(mem []byte, off int) float32 {
	return math.Float32frombits(u32at(mem, off))
}

func u64at(mem []byte, off int) uint64 {
	if off < 0 || off+8 > len(mem) {
		return 0
	}
	return binary.LittleEndian.Uint64(mem[off:])
}

// One scan can cover several gigabytes. Reuse the largest region buffer
// instead of allocating and clearing the entire scan volume.
type scanBuffer []byte

func (b *scanBuffer) read(pr proc.Reader, reg proc.Region) ([]byte, error) {
	if reg.Size == 0 {
		return nil, nil
	}
	if uint64(cap(*b)) < reg.Size {
		*b = make([]byte, reg.Size)
	}
	data := (*b)[:reg.Size]
	if err := pr.ReadAt(reg.Base, data); err != nil {
		return nil, err
	}
	return data, nil
}

// LocateDuelCandidates scans committed process regions with a cheap in-buffer
// pre-filter and validates every surviving address via ValidateDuelCandidate,
// returning up to maxResults sorted highest-score first.
func LocateDuelCandidates(pr *proc.ProcessReader, rd *Reader, maxResults int) ([]CandidateReport, error) {
	t0 := time.Now()
	if maxResults <= 0 {
		maxResults = 32
	}
	regs, err := pr.CommittedRegions()
	if err != nil {
		debuglog.Error("duel.locate", "CommittedRegions failed: %v", err)
		return nil, err
	}
	duelIDOff := int(rd.duelOff("m_duelID.m_full", 0x48))
	listOff := int(rd.duelOff("m_flatParticipantList", 0x50))
	roundOff := int(rd.duelOff("m_roundNum", 0xc0))
	phaseOff := int(rd.duelPhaseOff())
	pvpOff := int(rd.duelOff("m_bPVP", 0xb0))
	bgOff := int(rd.duelOff("m_bBattleground", 0xb1))
	raidOff := int(rd.duelOff("m_bRaid", 0xb2))
	sdOff := int(rd.duelOff("m_scalarDamage", 0x258))
	minSpan := phaseOff + 4
	for _, end := range []int{duelIDOff + 8, listOff + 24, roundOff + 4, raidOff + 1, sdOff + 4} {
		if end > minSpan {
			minSpan = end
		}
	}
	debuglog.Locate("=== LocateDuelCandidates start: regions=%d duelID=+%#x list=+%#x round=+%#x phase=+%#x pvp=+%#x sd=+%#x ===",
		len(regs), duelIDOff, listOff, roundOff, phaseOff, pvpOff, sdOff)

	var (
		out            []CandidateReport
		skippedLarge   int
		readErrors     int
		bytesScanned   uint64
		prefilterHits  int
		nearMissLogged int
		rejectHist     = map[string]int{}
	)
	var buffer scanBuffer
	for _, reg := range regs {
		if reg.Size > 64<<20 {
			skippedLarge++
			debuglog.Locate("skip large region base=%#x size=%#x (%.1f MB)", reg.Base, reg.Size, float64(reg.Size)/(1024*1024))
			continue
		}
		mem, err := buffer.read(pr, reg)
		if err != nil {
			readErrors++
			if readErrors <= 20 {
				debuglog.Locate("read error region base=%#x size=%#x: %v", reg.Base, reg.Size, err)
			}
			continue
		}
		bytesScanned += uint64(len(mem))
		for i := 0; i+minSpan <= len(mem); i += 8 {
			// Fast in-buffer checks first: reject zero-filled / non-vector memory with zero syscalls.
			begin := u64at(mem, i+listOff)
			if !isUserPtr(begin) || begin%8 != 0 {
				continue
			}
			end := u64at(mem, i+listOff+8)
			if end <= begin {
				continue
			}
			extent := end - begin
			if extent < 16 || extent > 16*16 || extent%8 != 0 {
				continue
			}
			capEnd := u64at(mem, i+listOff+16)
			if capEnd < end || capEnd-begin > 16*16*8 {
				continue
			}
			if u64at(mem, i+duelIDOff) == 0 {
				continue
			}
			phase := u32at(mem, i+phaseOff)
			if phase > 6 {
				continue
			}
			round := u32at(mem, i+roundOff)
			if round > 500 || (round == 0 && phase != 0) {
				continue
			}
			if !isBoolByte(mem[i+pvpOff]) || !isBoolByte(mem[i+bgOff]) || !isBoolByte(mem[i+raidOff]) {
				continue
			}
			if !saneFloat(math.Float32frombits(u32at(mem, i+sdOff)), .05, 20, true) {
				continue
			}
			prefilterHits++
			obj := reg.Base + uint64(i)
			rep := rd.ValidateDuelCandidate(obj)
			if !rep.Valid {
				bucket := rep.Rejection
				if idx := strings.IndexAny(bucket, ":=0123456789"); idx > 0 {
					bucket = strings.TrimSpace(bucket[:idx])
				}
				rejectHist[bucket]++
				if rep.ParticipantCount >= 2 && !strings.Contains(rep.Rejection, "hp=0/0") && nearMissLogged < 40 {
					nearMissLogged++
					debuglog.Locate("NEAR-MISS obj=%#x round=%d phase=%d(%s) duelID=%#x parts=%d teams=%d player=%v checks=%v REJECT=%q",
						rep.Addr, rep.Round, rep.Phase, rep.PhaseName, rep.DuelID, rep.ParticipantCount, rep.TeamCount, rep.HasPlayer, rep.Checks, rep.Rejection)
				}
				continue
			}
			debuglog.Locate("VALID obj=%#x score=%d round=%d phase=%d(%s) duelID=%#x parts=%d teams=%d player=%v gamestats=%v checks=%v",
				rep.Addr, rep.Score, rep.Round, rep.Phase, rep.PhaseName, rep.DuelID, rep.ParticipantCount, rep.TeamCount, rep.HasPlayer, rep.HasValidGameStats, rep.Checks)
			out = append(out, rep)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Addr < out[j].Addr
	})
	if len(out) > maxResults {
		out = out[:maxResults]
	}

	// Log summary + top rejection reasons to locate log.
	type kv struct {
		k string
		v int
	}
	var reasons []kv
	for k, v := range rejectHist {
		reasons = append(reasons, kv{k, v})
	}
	sort.Slice(reasons, func(i, j int) bool { return reasons[i].v > reasons[j].v })
	var topReasons []string
	for i, r := range reasons {
		if i >= 12 {
			break
		}
		topReasons = append(topReasons, fmt.Sprintf("%s=%d", r.k, r.v))
	}
	debuglog.Locate("scan summary in %s: scanned=%.1fMB regions=%d skippedLarge=%d readErr=%d prefilterHits=%d valid=%d topRejects=[%s]",
		time.Since(t0).Round(time.Millisecond), float64(bytesScanned)/(1024*1024), len(regs), skippedLarge, readErrors, prefilterHits, len(out), strings.Join(topReasons, ", "))
	if len(out) > 0 {
		best := out[0]
		debuglog.Info("duel.locate", "found %d valid duel(s); best=%#x score=%d round=%d phase=%s parts=%d teams=%d player=%v",
			len(out), best.Addr, best.Score, best.Round, best.PhaseName, best.ParticipantCount, best.TeamCount, best.HasPlayer)
		if dump, err := proc.ReadBytes(rd.R, best.Addr, 0x100); err == nil {
			debuglog.Locate("hex dump of best duel @%#x:\n%s", best.Addr, debuglog.HexDump(best.Addr, dump))
		}
	} else {
		debuglog.Debug("duel.locate", "no valid duel found (scanned=%.1fMB prefilterHits=%d topRejects=[%s])",
			float64(bytesScanned)/(1024*1024), prefilterHits, strings.Join(topReasons, ", "))
	}
	return out, nil
}
