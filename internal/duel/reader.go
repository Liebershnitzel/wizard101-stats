package duel

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
)

// Default descriptor VAs for build Wizard_1_620_0_Live — used only as a
// starting hint; the schema carries the real maps.
var (
	DuelDesc        = uint64(0x143502e60)
	ParticipantDesc = uint64(0x1434ff4d0)
	StatBlockDesc   = uint64(0x1434b4460) // WizGameStats; 0x1434c03c0 is an item/stat-template class, not the live object
)

// Reader reads duel state out of a proc.Reader using a harvested schema.
type Reader struct {
	R   proc.Reader
	Sch *schema.Schema
	// Layouts resolved at construction (desc-keyed).
	Duel        Layout
	Participant Layout
	Stats       Layout
}

// NewReader resolves the three core layouts from the schema.
func NewReader(r proc.Reader, sch *schema.Schema) (*Reader, error) {
	rd := &Reader{R: r, Sch: sch}
	resolve := func(desc uint64) Layout {
		l := Layout{}
		if c, ok := sch.ClassForDesc(desc); ok {
			for n, f := range c.Fields {
				l[n] = FieldOff{Off: f.Offset, Tag: f.Tag}
			}
		}
		return l
	}
	rd.Duel = resolve(DuelDesc)
	rd.Participant = resolve(ParticipantDesc)
	rd.Stats = resolve(StatBlockDesc)
	if len(rd.Duel) == 0 || len(rd.Participant) == 0 {
		return nil, errors.New("core duel layouts not in schema")
	}
	return rd, nil
}

// Field adds/overrides a field offset in a layout (for runtime-tuned hints).
func (rd *Reader) Field(l Layout, name string, off uint32) { l[name] = FieldOff{Off: off} }

// ListEntry is a decoded participant-list element.
type listContainer struct {
	items uint64
	count int
}

// decodeList tries plausible {ptr,count} layouts for a DML list at va.
func (rd *Reader) decodeList(va uint64, maxCount int) (listContainer, error) {
	base, _ := rd.R.Bounds()
	_ = base
	type cand struct {
		pOff, cOff int
		cW         int
	}
	for _, c := range []cand{{0, 8, 4}, {0, 8, 8}, {0, 16, 4}, {8, 0, 4}, {0, 4, 4}} {
		items, err1 := proc.U64(rd.R, va+uint64(c.pOff))
		var cnt uint64
		var err2 error
		if c.cW == 4 {
			u, e := proc.U32(rd.R, va+uint64(c.cOff))
			cnt, err2 = uint64(u), e
		} else {
			cnt, err2 = proc.U64(rd.R, va+uint64(c.cOff))
		}
		if err1 != nil || err2 != nil {
			continue
		}
		if items > 0x10000 && cnt >= 1 && cnt <= uint64(maxCount) {
			return listContainer{items: items, count: int(cnt)}, nil
		}
	}
	return listContainer{}, fmt.Errorf("no plausible list at 0x%x", va)
}

// readPointerVector validates a MSVC std::vector of pointer-like entries.
// m_flatParticipantList occupies 0x18 bytes before the next registered field,
// which is structural proof of vector layout.  Shared-pointer element width is
// not yet proven, so both 8 and 16 byte strides are validated and pointer
// plausibility is required.
func (rd *Reader) readPointerVector(va uint64, maxCount int) ([]uint64, int, error) {
	begin, e1 := proc.U64(rd.R, va)
	end, e2 := proc.U64(rd.R, va+8)
	if e1 != nil || e2 != nil || begin < 0x10000 || end < begin {
		return nil, 0, fmt.Errorf("invalid vector bounds")
	}
	extent := end - begin
	for _, stride := range []uint64{8, 16} {
		if extent%stride != 0 {
			continue
		}
		n := extent / stride
		if n == 0 || n > uint64(maxCount) {
			continue
		}
		vals := make([]uint64, 0, n)
		good := 0
		for i := uint64(0); i < n; i++ {
			v, e := proc.U64(rd.R, begin+i*stride)
			if e == nil && v > 0x10000 && v < 0x0000800000000000 {
				good++
				vals = append(vals, v)
			} else {
				vals = append(vals, 0)
			}
		}
		if good == int(n) {
			return vals, int(n), nil
		}
	}
	return nil, 0, fmt.Errorf("no plausible pointer-vector stride extent=%x", extent)
}

// LocateDuel scans committed regions for an object matching the Duel
// signature: roundNum in [1,512), valid participant list (2..12), sane
// bools. Returns the best candidate address.
func LocateDuel(pr *proc.ProcessReader, rd *Reader) (uint64, error) {
	regs, err := pr.CommittedRegions()
	if err != nil {
		return 0, err
	}
	roundOff, _ := rd.Duel.off("m_roundNum")
	listOff, _ := rd.Duel.off("m_flatParticipantList")
	if roundOff == 0 {
		roundOff = 0xc0
	}
	if listOff == 0 {
		listOff = 0x50
	}
	for _, reg := range regs {
		if reg.Size > 64<<20 {
			continue // cap scan size per region
		}
		mem, err := pr.ReadRegion(reg)
		if err != nil {
			continue
		}
		for i := 0; i+0x200 <= len(mem); i += 8 {
			obj := reg.Base + uint64(i)
			// cheap filters first
			round := u32at(mem, i+int(roundOff))
			if round == 0 || round >= 512 {
				continue
			}
			// duel candidates -> validate by reading through process
			if rd.validateDuelCandidate(obj) {
				return obj, nil
			}
		}
	}
	return 0, errors.New("no duel object found (not in a battle?)")
}

// u32at reads a LE u32 from an in-memory region copy.
func u32at(mem []byte, off int) uint32 {
	if off < 0 || off+4 > len(mem) {
		return 0
	}
	return uint32(mem[off]) | uint32(mem[off+1])<<8 | uint32(mem[off+2])<<16 | uint32(mem[off+3])<<24
}

// validateDuelCandidate checks a candidate object reads as a sane duel.
func (rd *Reader) validateDuelCandidate(obj uint64) bool {
	listOff, _ := rd.Duel.off("m_flatParticipantList")
	items, n, err := rd.readPointerVector(obj+listOff, 12)
	if err != nil || n < 2 {
		return false
	}
	// first participant must read as sane
	p := items[0]
	if p < 0x10000 {
		return false
	}
	hpOff, _ := rd.Participant.off("m_playerHealth")
	mhpOff, _ := rd.Participant.off("m_maxPlayerHealth")
	if hpOff == 0 {
		hpOff = 0xfc
	}
	if mhpOff == 0 {
		mhpOff = 0x100
	}
	hp, err1 := proc.U32(rd.R, p+hpOff)
	mhp, err2 := proc.U32(rd.R, p+mhpOff)
	return err1 == nil && err2 == nil && mhp > 0 && mhp < 1_000_000 && hp <= mhp
}

// ReadDuel reads the full duel graph at objAddr.
func (rd *Reader) ReadDuel(objAddr uint64) (*Duel, error) {
	d := &Duel{Addr: objAddr}
	get := func(name string, def uint64) uint64 {
		if o, ok := rd.Duel.off(name); ok {
			return o
		}
		return def
	}
	if v, err := proc.U64(rd.R, objAddr+get("m_duelID.m_full", 0x48)); err == nil {
		d.DuelID = v
	}
	if v, err := proc.U32(rd.R, objAddr+get("m_roundNum", 0xc0)); err == nil {
		d.Round = int(v)
	}
	if v, err := proc.U8(rd.R, objAddr+get("m_bPVP", 0xb0)); err == nil {
		d.IsPVP = v != 0
	}
	if v, err := proc.U8(rd.R, objAddr+get("m_bRaid", 0xb2)); err == nil {
		d.IsRaid = v != 0
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_scalarDamage", 0x258)); err == nil {
		d.ScalarDamage = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_scalarPierce", 0x260)); err == nil {
		d.ScalarPierce = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_damageLimit", 0x264)); err == nil {
		d.DamageLimit = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_resistLimit", 0x270)); err == nil {
		d.ResistLimit = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_planningTimer", 0x90)); err == nil {
		d.PlanningTimer = float64(v)
	}

	items, n, err := rd.readPointerVector(objAddr+get("m_flatParticipantList", 0x50), 12)
	if err != nil {
		return d, fmt.Errorf("participant vector: %w", err)
	}
	for i := 0; i < n; i++ {
		pAddr := items[i]
		if pAddr < 0x10000 {
			continue
		}
		p, err := rd.ReadParticipant(pAddr)
		if err != nil {
			continue
		}
		d.Participants = append(d.Participants, *p)
	}
	if len(d.Participants) == 0 {
		return d, errors.New("no participants decoded")
	}
	return d, nil
}

// ReadParticipant reads one CombatParticipant.
func (rd *Reader) ReadParticipant(addr uint64) (*Participant, error) {
	p := &Participant{Addr: addr}
	get := func(name string, def uint64) uint64 {
		if o, ok := rd.Participant.off(name); ok {
			return o
		}
		return def
	}
	u32 := func(off uint64) (uint32, bool) { v, e := proc.U32(rd.R, addr+off); return v, e == nil }
	u8 := func(off uint64) (uint8, bool) { v, e := proc.U8(rd.R, addr+off); return v, e == nil }
	f32 := func(off uint64) (float32, bool) { v, e := proc.F32(rd.R, addr+off); return v, e == nil }
	u64 := func(off uint64) (uint64, bool) { v, e := proc.U64(rd.R, addr+off); return v, e == nil }

	if v, ok := u64(get("m_ownerID.m_full", 0x70)); ok {
		p.GID = v
	}
	if v, ok := u64(get("m_templateID.m_full", 0x78)); ok {
		p.TemplateID = v
	}
	if v, ok := u8(get("m_isPlayer", 0x80)); ok {
		p.IsPlayer = v != 0
	}
	if v, ok := u32(get("m_teamID", 0x90)); ok {
		p.TeamID = int(v)
	}
	if v, ok := u32(get("m_primaryMagicSchoolID", 0x94)); ok {
		p.SchoolID = int(v)
	}
	rd.decodePipCount(addr, get("m_pipCount", 0x98), p)
	if v, ok := u32(get("m_playerHealth", 0xfc)); ok {
		p.HP = int(v)
	}
	if v, ok := u32(get("m_maxPlayerHealth", 0x100)); ok {
		p.MaxHP = int(v)
	}
	if v, ok := u32(get("m_maxHandSize", 0x108)); ok {
		p.MaxHandSize = int(v)
	}
	if v, ok := u8(get("m_isMinion", 0x1a0)); ok {
		p.IsMinion = v != 0
	}
	if v, ok := u8(get("m_isMonster", 0x1ac)); ok {
		p.IsMonster = v != 0
	}
	if v, ok := u8(get("m_stunned", 0xbc)); ok {
		p.Stunned = v != 0
	}
	if v, ok := u8(get("m_untargetable", 0xce)); ok {
		p.Untargetable = v != 0
	}
	// participant-level stat totals — the hidden enemy numbers
	if v, ok := f32(get("m_statDamage", 0x358)); ok {
		p.Stats.StatDamage = float64(v)
	}
	if v, ok := f32(get("m_statResist", 0x35c)); ok {
		p.Stats.StatResist = float64(v)
	}
	if v, ok := f32(get("m_statPierce", 0x360)); ok {
		p.Stats.StatPierce = float64(v)
	}
	// gear/stat block object (if pGameStats pointer resolvable)
	if v, ok := u64(get("m_pGameStats", 0x148)); ok && v > 0x10000 {
		rd.readStats(v, &p.Stats)
	}
	// hanging effects
	if v, ok := u64(get("m_hangingEffects", 0x1b8)); ok && v != 0 {
		p.Effects = rd.readEffects(addr + get("m_hangingEffects", 0x1b8))
	}
	// hand object (cards live behind m_pHand — layout TBD at runtime)
	p.Hand = rd.readHand(addr + get("m_pHand", 0x110))
	if p.MaxHP == 0 {
		return nil, fmt.Errorf("participant @0x%x reads empty", addr)
	}
	return p, nil
}

// readF32Vector validates and copies an MSVC x64 std::vector<float>:
// +0 begin, +8 end, +16 capacity.  The schema proves the 0x18-byte vector
// type; element width 4 comes from the shared vector<float> registrar.
func (rd *Reader) readF32Vector(va uint64, field string) FloatVector {
	out := FloatVector{Confidence: "low"}
	begin, e1 := proc.U64(rd.R, va)
	end, e2 := proc.U64(rd.R, va+8)
	if e1 != nil || e2 != nil || begin == 0 || end < begin {
		out.Evidence = "vector begin/end unreadable or inverted"
		return out
	}
	nbytes := end - begin
	if nbytes%4 != 0 || nbytes/4 > 64 {
		out.Evidence = fmt.Sprintf("implausible byte extent %#x", nbytes)
		return out
	}
	n := int(nbytes / 4)
	out.Count = n
	for i := 0; i < n; i++ {
		v, err := proc.F32(rd.R, begin+uint64(i*4))
		if err != nil || math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 100000 {
			out.Evidence = fmt.Sprintf("element %d invalid", i)
			return out
		}
		out.Values = append(out.Values, float64(v))
	}
	out.Valid = true
	out.Confidence = "high"
	out.Evidence = field + ": MSVC begin/end vector, float32 elements"
	return out
}

func (rd *Reader) statF32(addr uint64, name string) (float64, bool) {
	o, ok := rd.Stats.off(name)
	if !ok {
		return 0, false
	}
	v, err := proc.F32(rd.R, addr+o)
	return float64(v), err == nil
}

func (rd *Reader) statVec(addr uint64, name string) FloatVector {
	o, ok := rd.Stats.off(name)
	if !ok {
		return FloatVector{Confidence: "low", Evidence: "field absent from schema"}
	}
	return rd.readF32Vector(addr+o, name)
}

// decodePipCount treats m_pipCount as the packed byte tuple described by the
// nested PipCount property class.  Registration offsets are biased by 0x50;
// subtracting that minimum yields contiguous bytes 0..9, exactly fitting the
// 0x10 bytes before m_pipRoundRates.  This is strong structural evidence, but
// not direct disassembly proof, hence medium confidence.
func (rd *Reader) decodePipCount(addr, pipOff uint64, p *Participant) {
	classes := rd.Sch.FindClassByFields("m_genericPips", "m_powerPips", "m_shadowPips")
	if len(classes) == 0 {
		p.Pips.Confidence = "low"
		p.Pips.Evidence = "nested PipCount schema absent"
		return
	}
	c := classes[0]
	base := uint32(0xffffffff)
	for _, n := range []string{"m_genericPips", "m_powerPips", "m_balancePips", "m_deathPips", "m_firePips", "m_icePips", "m_lifePips", "m_mythPips", "m_stormPips", "m_shadowPips"} {
		if f, ok := c.Fields[n]; ok && f.Offset < base {
			base = f.Offset
		}
	}
	if base == 0xffffffff {
		return
	}
	read := func(n string) (int, bool) {
		f, ok := c.Fields[n]
		if !ok {
			return 0, false
		}
		v, e := proc.U8(rd.R, addr+pipOff+uint64(f.Offset-base))
		return int(v), e == nil
	}
	var raw []int32
	total := 0
	for _, n := range []string{"m_genericPips", "m_powerPips", "m_balancePips", "m_deathPips", "m_firePips", "m_icePips", "m_lifePips", "m_mythPips", "m_stormPips", "m_shadowPips"} {
		v, ok := read(n)
		if !ok {
			return
		}
		raw = append(raw, int32(v))
		total += v
	}
	if total > 80 {
		p.Pips.Confidence = "low"
		p.Pips.Evidence = "packed bytes implausible"
		return
	}
	p.Pips.Raw = raw
	p.Pips.Normal = int(raw[0])
	p.Pips.Power = int(raw[1])
	p.Pips.Shadow = int(raw[9])
	p.Pips.School = map[string]int{"balance": int(raw[2]), "death": int(raw[3]), "fire": int(raw[4]), "ice": int(raw[5]), "life": int(raw[6]), "myth": int(raw[7]), "storm": int(raw[8])}
	p.Pips.Confidence = "medium"
	p.Pips.Evidence = "nested schema offsets rebased by minimum registration offset; packed byte tuple fits 0x10-byte member gap"
}

// readMSVCList walks a std::list-like DML container: +0 sentinel/head node,
// +8 size; nodes are next,prev,value... .  This layout is evidenced by the
// 0x10-byte container type used for hanging effects.
func (rd *Reader) readMSVCListPointers(va uint64, max int) []uint64 {
	head, e1 := proc.U64(rd.R, va)
	count, e2 := proc.U64(rd.R, va+8)
	if e1 != nil || e2 != nil || head < 0x10000 || count == 0 || count > uint64(max) {
		return nil
	}
	var out []uint64
	node := head
	for i := uint64(0); i < count && i < uint64(max); i++ {
		next, err := proc.U64(rd.R, node)
		if err != nil || next < 0x10000 {
			return out
		}
		// MSVC list nodes store the first value qword at +0x10.
		val, _ := proc.U64(rd.R, node+0x10)
		if val > 0x10000 {
			out = append(out, val)
		}
		node = next
		if node == head {
			break
		}
	}
	return out
}

// readStats reads the live WizGameStats object.  Descriptor 0x1434c03c0 is
// deliberately not used here: its member names are equipment/template-style
// (m_accuracyBonusPercent, equip actions/sounds), whereas 0x1434b4460 has the
// live aggregate layout (current/bonus resources, abbreviated stats, vectors).
func (rd *Reader) readStats(addr uint64, s *Stats) {
	s.Decode.Confidence = "high"
	s.Decode.evidence("class", "WizGameStats descriptor 0x1434b4460 function 0x141ce7b30")
	set := func(dst *float64, name string) {
		if v, ok := rd.statF32(addr, name); ok {
			*dst = v
		} else {
			s.Decode.warn("missing/unreadable %s", name)
		}
	}
	set(&s.DamageAllPct, "m_dmgBonusPercentAll")
	set(&s.DamageFlatAll, "m_dmgBonusFlatAll")
	set(&s.ResistAllPct, "m_dmgReducePercentAll")
	set(&s.ResistFlatAll, "m_dmgReduceFlatAll")
	set(&s.PierceAllPct, "m_apBonusPercentAll")
	set(&s.AccuracyAllPct, "m_accBonusPercentAll")
	set(&s.CritRatingAll, "m_criticalHitRatingAll")
	set(&s.BlockRatingAll, "m_blockRatingAll")
	set(&s.HealOutAllPct, "m_healBonusPercentAll")
	set(&s.HealInAllPct, "m_healIncBonusPercentAll")
	set(&s.PowerPipBonusAll, "m_powerPipBonusPercentAll")
	set(&s.ShadowPipBonus, "m_shadowPipBonusPercent")
	set(&s.StunResist, "m_stunResistancePercent")
	set(&s.ArchmasteryBase, "m_archmasteryBase")
	set(&s.ArchmasteryFlat, "m_archmasteryBonusFlat")
	set(&s.ArchmasteryPercent, "m_archmasteryBonusPercentage")
	// Backward-compatible scalar fields mean the universal/all-school component.
	s.DamagePct = s.DamageAllPct
	s.DamageFlat = s.DamageFlatAll
	s.ResistPct = s.ResistAllPct
	s.ResistFlat = s.ResistFlatAll
	s.Pierce = s.PierceAllPct
	s.Accuracy = s.AccuracyAllPct
	s.CritRating = s.CritRatingAll
	s.BlockRating = s.BlockRatingAll
	s.HealOutPct = s.HealOutAllPct
	s.HealInPct = s.HealInAllPct
	vecs := []struct {
		dst  *FloatVector
		name string
	}{
		{&s.DamageByIndex, "m_dmgBonusPercent"}, {&s.DamageFlatByIndex, "m_dmgBonusFlat"},
		{&s.AccuracyByIndex, "m_accBonusPercent"}, {&s.PierceByIndex, "m_apBonusPercent"},
		{&s.ResistByIndex, "m_dmgReducePercent"}, {&s.ResistFlatByIndex, "m_dmgReduceFlat"},
		{&s.CritRatingByIndex, "m_criticalHitRatingBySchool"}, {&s.BlockRatingByIndex, "m_blockRatingBySchool"},
		{&s.PipConversionByIndex, "m_pipConversionPercentPerSchool"},
	}
	for _, x := range vecs {
		*x.dst = rd.statVec(addr, x.name)
		if !x.dst.Valid {
			s.Decode.warn("invalid/unreadable vector %s", x.name)
		}
	}
	// Positional names are explicitly marked inference; raw indexed vectors above
	// are the high-confidence representation.
	names := []string{"balance", "death", "fire", "ice", "life", "myth", "storm"}
	if s.DamageByIndex.Valid {
		s.SchoolPositional = map[string]float64{}
		for i, n := range names {
			if i < len(s.DamageByIndex.Values) {
				s.SchoolPositional[n] = s.DamageByIndex.Values[i]
			}
		}
		s.Decode.evidence("school_order", "positional inference from adjacent mastery/pip member ordering; not enum-proven")
	}
}

// readEffects walks a hanging-effects container. List layout is runtime-
// validated; tolerate failure (effects are nice-to-have).
func (rd *Reader) readEffects(listVA uint64) []Effect {
	items := rd.readMSVCListPointers(listVA, 256)
	var out []Effect
	for _, eAddr := range items {
		out = append(out, rd.readEffect(eAddr))
	}
	return out
}

// readEffect reads one hanging effect. Field offsets for the effect class
// are discovered at runtime; defaults are best-effort from the schema's
// global search (any class containing the name).
func (rd *Reader) readEffect(addr uint64) Effect {
	e := Effect{Addr: addr, Kind: "unknown"}
	get := func(names ...string) uint64 {
		for _, c := range rd.Sch.Classes {
			for _, n := range names {
				if f, ok := c.Fields[n]; ok {
					return uint64(f.Offset)
				}
			}
		}
		return 0
	}
	if off := get("m_amount", "m_effectAmount", "m_value"); off != 0 {
		if v, err := proc.F32(rd.R, addr+off); err == nil {
			e.AmountPct = float64(v)
		}
	}
	if off := get("m_damageType"); off != 0 {
		if v, err := proc.U32(rd.R, addr+off); err == nil {
			e.DamageType = int(v)
		}
	}
	if off := get("m_spellTemplateID", "m_enchantmentSpellTemplateID"); off != 0 {
		if v, err := proc.U64(rd.R, addr+off); err == nil {
			e.SpellID = v
		}
	}
	return e
}

// readHand reads the hand object → card list. Layout is runtime-validated;
// for now returns raw card template IDs if the hand object decodes.
func (rd *Reader) readHand(handMemberVA uint64) []Card {
	hand, err := proc.U64(rd.R, handMemberVA)
	if err != nil || hand < 0x10000 {
		return nil
	}
	lc, err := rd.decodeList(hand, 64)
	if err != nil {
		return nil
	}
	var out []Card
	for i := 0; i < lc.count; i++ {
		cAddr, err := proc.U64(rd.R, lc.items+uint64(i)*8)
		if err != nil || cAddr < 0x10000 {
			continue
		}
		c := Card{}
		if off := anyField(rd.Sch, "m_templateID.m_full"); off != 0 {
			if v, err := proc.U64(rd.R, cAddr+off); err == nil {
				c.TemplateID = v
			}
		}
		if off := anyField(rd.Sch, "m_enchantmentSpellTemplateID"); off != 0 {
			if v, err := proc.U64(rd.R, cAddr+off); err == nil {
				c.EnchantID = v
			}
		}
		out = append(out, c)
	}
	return out
}

// anyField finds a member offset by name in any harvested class (used for
// generic objects whose class identity isn't pinned yet).
func anyField(sch *schema.Schema, name string) uint64 {
	descs := sch.FindClassByFields(name)
	if len(descs) == 0 {
		return 0
	}
	return uint64(descs[0].Fields[name].Offset)
}

// Snapshot reads current state into a Snapshot (duel may be nil if none).
func (rd *Reader) Snapshot(duelAddr uint64) *Snapshot {
	s := &Snapshot{}
	if duelAddr == 0 {
		s.Err = "no duel address"
		return s
	}
	d, err := rd.ReadDuel(duelAddr)
	if err != nil {
		s.Err = err.Error()
		if d != nil {
			s.Duel = d
		}
		return s
	}
	s.Duel = d
	return s
}

// SortedParticipants returns participants ordered by team/id for display.
func (d *Duel) SortedParticipants() []Participant {
	out := append([]Participant(nil), d.Participants...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].TeamID != out[j].TeamID {
			return out[i].TeamID < out[j].TeamID
		}
		return out[i].GID < out[j].GID
	})
	return out
}
