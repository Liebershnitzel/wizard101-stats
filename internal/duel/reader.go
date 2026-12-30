package duel

import (
	"errors"
	"fmt"
	"math"
	"sort"

	"wizoracle/internal/debuglog"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
)

// schoolHashToID maps KingsIsle's rotating-XOR stringID hashes for school
// names (observed live in CombatParticipant.m_primaryMagicSchoolID) to the
// canonical 1..11 school IDs used across wiz-oracle.
var schoolHashToID = map[uint32]int{
	2343174:    1,  // Fire
	72777:      2,  // Ice
	83375795:   3,  // Storm
	2448141:    4,  // Myth
	2330892:    5,  // Life
	78318724:   6,  // Death
	1027491821: 7,  // Balance
	2625203:    8,  // Star
	78483:      9,  // Sun
	2504141:    10, // Moon
	1429009101: 11, // Shadow
}

func normalizeSchoolID(raw uint32) int {
	if id, ok := schoolHashToID[raw]; ok {
		return id
	}
	if raw <= 11 {
		return int(raw)
	}
	return 0
}

// ConversionSchool returns the destination in a global prism's parameter.
func ConversionSchool(param int32) int { return normalizeSchoolID(uint32(param)) }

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
	// Layouts resolved at construction (desc-keyed, with field-signature fallback).
	Duel        Layout
	Participant Layout
	Stats       Layout
	EffectLay   EffectLayout
	CardLay     CardLayout
}

// NewReader resolves the core layouts from the schema, falling back to
// distinctive field-signature lookup if hardcoded descriptor VAs shifted in a
// newer game build.
func NewReader(r proc.Reader, sch *schema.Schema) (*Reader, error) {
	rd := &Reader{
		R:         r,
		Sch:       sch,
		EffectLay: DefaultEffectLayout(),
		CardLay:   DefaultCardLayout(),
	}
	resolve := func(label string, desc uint64, signature ...string) Layout {
		l := Layout{}
		if sch == nil {
			return l
		}
		c, ok := sch.ClassForDesc(desc)
		usedFallback := false
		if !ok && len(signature) > 0 {
			if found := sch.FindClassByFields(signature...); len(found) > 0 {
				c = found[0]
				ok = true
				usedFallback = true
			}
		}
		if ok {
			for n, f := range c.Fields {
				l[n] = FieldOff{Off: f.Offset, Tag: f.Tag}
			}
			if usedFallback {
				debuglog.Warn("duel.schema", "%s descriptor %#x shifted; resolved via field signature %v -> desc=%#x (%d fields)",
					label, desc, signature, c.Desc, len(l))
			} else {
				debuglog.Info("duel.schema", "%s resolved by descriptor %#x (%d fields)", label, desc, len(l))
			}
		} else {
			debuglog.Error("duel.schema", "%s layout unresolved (desc=%#x sig=%v)", label, desc, signature)
		}
		return l
	}
	if sch != nil {
		debuglog.Info("duel.schema", "NewReader: schema has %d classes, %d sites, registrar=%#x", len(sch.Classes), sch.Sites, sch.Registrar)
	}
	rd.Duel = resolve("Duel", DuelDesc, "m_flatParticipantList", "m_roundNum")
	rd.Participant = resolve("CombatParticipant", ParticipantDesc, "m_playerHealth", "m_maxPlayerHealth", "m_hangingEffects")
	rd.Stats = resolve("WizGameStats", StatBlockDesc, "m_dmgBonusPercent", "m_dmgBonusPercentAll")
	logOffsets := func(label string, l Layout, names ...string) {
		var parts []string
		for _, n := range names {
			if o, ok := l.off(n); ok {
				parts = append(parts, fmt.Sprintf("%s=+%#x", n, o))
			} else {
				parts = append(parts, fmt.Sprintf("%s=MISSING", n))
			}
		}
		debuglog.Debug("duel.schema", "%s offsets: %v", label, parts)
	}
	logOffsets("Duel", rd.Duel, "m_duelID.m_full", "m_flatParticipantList", "m_combatResolver", "m_roundNum", "m_duelPhase", "m_bPVP", "m_bBattleground", "m_bRaid", "m_planningTimer", "m_scalarDamage", "m_scalarPierce", "m_damageLimit", "m_resistLimit")
	logOffsets("CombatParticipant", rd.Participant, "m_ownerID.m_full", "m_templateID.m_full", "m_isPlayer", "m_teamID", "m_primaryMagicSchoolID", "m_pipCount", "m_playerHealth", "m_maxPlayerHealth", "m_maxHandSize", "m_pHand", "m_pGameStats", "m_hangingEffects", "m_statDamage", "m_statResist", "m_statPierce")
	if sch != nil {
		if dc, ok := sch.ClassForDesc(DuelDesc); ok {
			fs := make([]schema.Field, 0, len(dc.Fields))
			for _, f := range dc.Fields {
				fs = append(fs, f)
			}
			sort.Slice(fs, func(i, j int) bool { return fs[i].Offset < fs[j].Offset })
			for _, f := range fs {
				debuglog.Locate("Duel schema: +%#04x %-32s kind=%-14s type=%-18s size=%#x", f.Offset, f.Name, f.Kind, f.TypeName, f.ValueSize)
			}
		}
	}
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

// readPointerVector validates a MSVC x64 std::vector ({begin +0, end +8,
// capacity +16}) of pointer-like or shared_ptr entries. Stride 16 is checked
// first because shared_ptr vectors carry a control block at +8 whose use count
// sits in [1, 100000].
func (rd *Reader) readPointerVector(va uint64, maxCount int) ([]uint64, int, error) {
	begin, e1 := proc.U64(rd.R, va)
	end, e2 := proc.U64(rd.R, va+8)
	capEnd, e3 := proc.U64(rd.R, va+16)
	if e1 != nil || e2 != nil || e3 != nil {
		return nil, 0, fmt.Errorf("vector header unreadable")
	}
	if !isUserPtr(begin) || begin%8 != 0 || end < begin || capEnd < end {
		return nil, 0, fmt.Errorf("invalid vector bounds begin=0x%x end=0x%x cap=0x%x", begin, end, capEnd)
	}
	extent := end - begin
	if capEnd-begin > uint64(maxCount)*16*8 {
		return nil, 0, fmt.Errorf("implausible vector capacity %#x", capEnd-begin)
	}
	for _, stride := range []uint64{16, 8} {
		if extent == 0 || extent%stride != 0 {
			continue
		}
		n := extent / stride
		if n == 0 || n > uint64(maxCount) {
			continue
		}
		vals := make([]uint64, 0, n)
		ok := true
		for i := uint64(0); i < n; i++ {
			entry := begin + i*stride
			v, e := proc.U64(rd.R, entry)
			if e != nil || !isUserPtr(v) {
				ok = false
				break
			}
			if stride == 16 {
				ctrl, ce := proc.U64(rd.R, entry+8)
				if ce != nil {
					ok = false
					break
				}
				if ctrl != 0 {
					if !isUserPtr(ctrl) {
						ok = false
						break
					}
					uses, ue := proc.U32(rd.R, ctrl+8)
					if ue != nil || uses == 0 || uses > 100000 {
						ok = false
						break
					}
				}
			}
			vals = append(vals, v)
		}
		if ok {
			return vals, int(n), nil
		}
	}
	return nil, 0, fmt.Errorf("no plausible pointer-vector stride extent=%x", extent)
}

// LocateDuel scans committed regions for strictly validated Duel candidates,
// returning the highest-scoring valid object or ErrNoActiveDuel.
func LocateDuel(pr *proc.ProcessReader, rd *Reader) (uint64, error) {
	cands, err := LocateDuelCandidates(pr, rd, 32)
	if err != nil {
		return 0, err
	}
	if len(cands) == 0 {
		return 0, ErrNoActiveDuel
	}
	return cands[0].Addr, nil
}

// u32at reads a LE u32 from an in-memory region copy.
func u32at(mem []byte, off int) uint32 {
	if off < 0 || off+4 > len(mem) {
		return 0
	}
	return uint32(mem[off]) | uint32(mem[off+1])<<8 | uint32(mem[off+2])<<16 | uint32(mem[off+3])<<24
}

// validateDuelCandidate checks a candidate object reads as a sane active duel.
func (rd *Reader) validateDuelCandidate(obj uint64) bool {
	return rd.ValidateDuelCandidate(obj).Valid
}

// ReadDuel reads the full duel graph at objAddr.
func (rd *Reader) ReadDuel(objAddr uint64) (*Duel, error) {
	d := &Duel{Addr: objAddr, Decode: DecodeMeta{Confidence: "high"}}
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
	if off, ok := rd.Duel.off("m_firstTeamToAct"); ok {
		if v, err := proc.U32(rd.R, objAddr+off); err == nil && v <= 1 {
			team := int(v)
			d.FirstTeam = &team
		}
	}
	if v, err := proc.U32(rd.R, objAddr+rd.duelPhaseOff()); err == nil {
		d.Phase = int(v)
		d.PhaseName = DuelPhaseName(int(v))
	}
	if v, err := proc.U8(rd.R, objAddr+get("m_bPVP", 0xb0)); err == nil {
		d.IsPVP = v != 0
	}
	if v, err := proc.U8(rd.R, objAddr+get("m_bRaid", 0xb2)); err == nil {
		d.IsRaid = v != 0
	}
	if v, err := proc.U64(rd.R, objAddr+get("m_combatResolver", 0x88)); err == nil && isUserPtr(v) {
		d.CombatResolverAddr = v
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_scalarDamage", 0x258)); err == nil && saneFloat(v, 0.05, 20.0, true) {
		d.ScalarDamage = float64(v)
	}
	if o, ok := rd.Duel.off("m_scalarResist"); ok {
		if v, err := proc.F32(rd.R, objAddr+o); err == nil && saneFloat(v, 0.05, 20.0, true) {
			d.ScalarResist = float64(v)
		}
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_scalarPierce", 0x260)); err == nil && saneFloat(v, 0.05, 20.0, true) {
		d.ScalarPierce = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_damageLimit", 0x264)); err == nil && saneFloat(v, 0, 10_000_000, true) {
		d.DamageLimit = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_resistLimit", 0x270)); err == nil && saneFloat(v, 0, 1000, true) {
		d.ResistLimit = float64(v)
	}
	if v, err := proc.F32(rd.R, objAddr+get("m_planningTimer", 0x90)); err == nil && saneFloat(v, -5, 600, true) {
		d.PlanningTimer = float64(v)
	}
	// Optional curve constants read strictly from schema offsets if present.
	for _, spec := range []struct {
		name string
		dst  *float64
	}{
		{"m_dK0", &d.DK0}, {"m_dN0", &d.DN0}, {"m_rK0", &d.RK0}, {"m_rN0", &d.RN0},
	} {
		if o, ok := rd.Duel.off(spec.name); ok {
			if v, err := proc.F32(rd.R, objAddr+o); err == nil && !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && math.Abs(float64(v)) < 10000 {
				*spec.dst = float64(v)
			}
		}
	}
	// Optional global/battlefield effects read strictly from schema offsets if present.
	for _, gName := range []string{"m_globalEffect", "m_battlefieldEffects"} {
		if o, ok := rd.Duel.off(gName); ok {
			effs, meta := rd.ReadHangingEffects(objAddr, o, rd.EffectLay)
			if len(effs) > 0 {
				for i := range effs {
					effs[i].SourceList = gName
					effs[i].Order = i
				}
				d.Globals = append(d.Globals, effs...)
			} else if len(meta.Warnings) > 0 {
				d.Decode.evidence(gName, "present in schema but not readable as SpellEffect list")
			}
		}
	}

	items, n, err := rd.readPointerVector(objAddr+get("m_flatParticipantList", 0x50), 16)
	if err != nil {
		return d, fmt.Errorf("participant vector: %w", err)
	}
	for i := 0; i < n; i++ {
		pAddr := items[i]
		if !isUserPtr(pAddr) {
			continue
		}
		p, err := rd.ReadParticipant(pAddr)
		if err != nil {
			d.Decode.warn("participant[%d] @0x%x: %v", i, pAddr, err)
			continue
		}
		d.Participants = append(d.Participants, *p)
	}
	if len(d.Participants) == 0 {
		return d, errors.New("no participants decoded")
	}
	d.Decode.evidence("source", "schema-driven ReadDuel with validated participant vector")
	return d, nil
}

// ReadParticipant reads one CombatParticipant, using the binary-proven
// ReadParticipantEffects and ReadHand decoders from card_effect_decode.go.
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
		p.SchoolID = normalizeSchoolID(v)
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
	if o, ok := rd.Participant.off("m_subcircle"); ok {
		if v, vok := u32(o); vok {
			p.SubCircle = int(v)
		}
	}
	if o, ok := rd.Participant.off("m_mobLevel"); ok {
		if v, vok := u32(o); vok && v < 500 {
			p.MobLevel = int(v)
		}
	} else if v, vok := u32(0x364); vok && v < 500 {
		p.MobLevel = int(v)
	}
	if o, ok := rd.Participant.off("m_bossMob"); ok {
		if v, vok := u8(o); vok && isBoolByte(v) {
			p.IsBoss = v != 0
		}
	}
	if o, ok := rd.Participant.off("m_backlash"); ok {
		if v, vok := u32(o); vok && int32(v) >= -1000 && int32(v) <= 1000 {
			p.Backlash = int(int32(v))
		}
	}
	// Archmastery / Power Orb state: live game stores float32 (e.g. 0x40a00000 = 5.0);
	// accept small integers (<= 1000) directly for compatibility with synthetic fixtures.
	decodeArchVal := func(off uint64) (int, bool) {
		raw, ok := u32(off)
		if !ok {
			return 0, false
		}
		if raw <= 1000 {
			return int(raw), true
		}
		f := math.Float32frombits(raw)
		if saneFloat(f, 0, 1000, true) {
			return int(math.Round(float64(f))), true
		}
		return 0, false
	}
	if ptsOff, ok := rd.Participant.off("m_archmasteryPoints"); ok {
		am := &ArchmasteryState{Confidence: "medium", Evidence: "schema-resolved Archmastery member offsets"}
		if v, vok := decodeArchVal(ptsOff); vok {
			am.Points = v
		}
		if maxOff, mok := rd.Participant.off("m_maxArchmasteryPoints"); mok {
			if v, vok := decodeArchVal(maxOff); vok {
				am.MaxPoints = v
			}
		}
		if schOff, sok := rd.Participant.off("m_archmasterySchool"); sok {
			if v, vok := u32(schOff); vok {
				am.SchoolID = normalizeSchoolID(v)
			}
		}
		if flgOff, fok := rd.Participant.off("m_archmasteryFlags"); fok {
			if v, vok := u32(flgOff); vok {
				am.Flags = v
			}
		}
		if am.MaxPoints > 0 {
			p.Archmastery = am
		}
	}

	// participant-level stat totals — the hidden enemy numbers
	if v, ok := f32(get("m_statDamage", 0x358)); ok && saneFloat(v, -500, 5000, true) {
		p.Stats.StatDamage = float64(v)
	}
	if v, ok := f32(get("m_statResist", 0x35c)); ok && saneFloat(v, -500, 5000, true) {
		p.Stats.StatResist = float64(v)
	}
	if v, ok := f32(get("m_statPierce", 0x360)); ok && saneFloat(v, -500, 5000, true) {
		p.Stats.StatPierce = float64(v)
	}
	// gear/stat block object (if pGameStats pointer resolvable)
	if v, ok := u64(get("m_pGameStats", 0x148)); ok && isUserPtr(v) {
		p.GameStatsAddr = v
		rd.readStats(v, &p.Stats)
	}
	if o, ok := rd.Participant.off("m_pSavedGameStats"); ok {
		if v, vok := u64(o); vok && isUserPtr(v) {
			p.SavedGameStatsAddr = v
		}
	}

	// Wire binary-proven hanging-effect lists from card_effect_decode.go.
	lists := rd.ReadParticipantEffects(addr, rd.EffectLay)
	p.EffectLists = &lists
	p.EffectsDecode = lists.Decode
	seenEff := map[uint64]bool{}
	order := 0
	appendEff := func(list []Effect, src string, forceKind string) {
		for _, e := range list {
			if e.Addr != 0 && seenEff[e.Addr] {
				continue
			}
			if e.Addr != 0 {
				seenEff[e.Addr] = true
			}
			e.SourceList = src
			if src == "public" || src == "hanging" {
				switch e.EffectType {
				case 28:
					e.Kind = "charm"
				case 23:
					e.Kind = "ward"
				}
			}
			if forceKind != "" && (e.Kind == "aura-modifier" || e.Kind == "other" || e.Kind == "unknown") {
				e.Kind = forceKind
			}
			e.Order = order
			order++
			p.Effects = append(p.Effects, e)
		}
	}
	appendEff(lists.Public, "public", "")
	appendEff(lists.Hanging, "hanging", "")
	appendEff(lists.Auras, "aura", "aura")
	appendEff(lists.Shadow, "shadow", "")

	// Wire binary-proven hand container decoder from card_effect_decode.go.
	if hPtr, ok := u64(get("m_pHand", participantHandPtr)); ok && isUserPtr(hPtr) {
		p.HandAddr = hPtr
	}
	handCards, hMeta := rd.ReadHand(addr, rd.CardLay)
	p.HandDecode = hMeta
	for _, hc := range handCards {
		tid := uint64(hc.TemplateID)
		if tid == 0 && hc.SpellTemplateID != 0 {
			tid = uint64(hc.SpellTemplateID)
		}
		if tid == 0 {
			continue
		}
		qty := int(hc.Quantity)
		if qty <= 0 {
			qty = 1
		}
		p.Hand = append(p.Hand, Card{
			Addr:         hc.Addr,
			TemplateID:   tid,
			EnchantID:    uint64(hc.Enchantment),
			PipCost:      hc.PipCost,
			Quantity:     qty,
			Cloaked:      hc.Cloaked,
			TreasureCard: hc.TreasureCard,
			SideBoard:    hc.SideBoard,
			Confidence:   hc.Confidence,
			Evidence:     hc.Evidence,
		})
	}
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
	readAt := func(baseAddr uint64, rebase bool) ([]int32, int, bool) {
		var raw []int32
		total := 0
		for _, n := range []string{"m_genericPips", "m_powerPips", "m_balancePips", "m_deathPips", "m_firePips", "m_icePips", "m_lifePips", "m_mythPips", "m_stormPips", "m_shadowPips"} {
			f, ok := c.Fields[n]
			if !ok {
				return nil, 0, false
			}
			off := uint64(f.Offset)
			if rebase {
				off = uint64(f.Offset - base)
			}
			v, e := proc.U8(rd.R, baseAddr+off)
			if e != nil {
				return nil, 0, false
			}
			raw = append(raw, int32(v))
			total += int(v)
		}
		return raw, total, total <= 30
	}

	var raw []int32
	var ok bool
	evidence := "inline packed byte tuple"
	// First check if m_pipCount is a heap pointer to a PipCount object (observed live:
	// reading inline bytes of a 64-bit pointer produces sum > 30).
	if ptr, err := proc.U64(rd.R, addr+pipOff); err == nil && isUserPtr(ptr) && ptr < 0x7ff000000000 {
		if r, _, good := readAt(ptr, false); good {
			raw, ok = r, true
			evidence = "dereferenced PipCount pointer at m_pipCount"
		}
	}
	if !ok {
		if r, _, good := readAt(addr+pipOff, true); good {
			raw, ok = r, true
		}
	}
	if !ok {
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
	p.Pips.Evidence = evidence
}

// readMSVCList walks a std::list-like DML container: +0 sentinel/head node,
// +8 size; nodes are next,prev,value... .  This layout is evidenced by the
// 0x10-byte container type used for hanging effects.
func (rd *Reader) readMSVCListPointers(va uint64, max int) []uint64 {
	head, e1 := proc.U64(rd.R, va)
	count, e2 := proc.U64(rd.R, va+8)
	if e1 != nil || e2 != nil || !isUserPtr(head) || count == 0 || count > uint64(max) {
		return nil
	}
	var out []uint64
	node := head
	for i := uint64(0); i < count && i < uint64(max); i++ {
		next, err := proc.U64(rd.R, node)
		if err != nil || !isUserPtr(next) || next == head {
			break
		}
		node = next
		// MSVC list nodes store the first value qword at +0x10 (sentinel carries no payload).
		val, err := proc.U64(rd.R, node+0x10)
		if err == nil && isUserPtr(val) {
			out = append(out, val)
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
	setOpt := func(dst *float64, name string) {
		o, ok := rd.Stats.off(name)
		if !ok {
			return
		}
		// Check harvested Kind: HP and level fields in WizGameStats are int32/uint32, not float32.
		if rd.Sch != nil {
			if c, cok := rd.Sch.ClassForDesc(StatBlockDesc); cok {
				if f, fok := c.Fields[name]; fok && (f.Kind == schema.KindInt32 || f.Kind == schema.KindUInt32 || f.Kind == schema.KindScalar32) {
					if u, err := proc.U32(rd.R, addr+o); err == nil {
						*dst = float64(int32(u))
						return
					}
				}
			}
		}
		if v, ok := rd.statF32(addr, name); ok && !math.IsNaN(v) && !math.IsInf(v, 0) {
			*dst = v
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
	// Both fields are fractions, independent of the damage vector's unit scale.
	// A missing base is distinct from a low-level wizard's zero base.
	base, baseOK := rd.statF32(addr, "m_powerPipBase")
	if baseOK && base >= 0 && base <= 1 {
		s.PowerPipBase = &base
	}
	bonus, bonusOK := rd.statF32(addr, "m_powerPipBonusPercentAll")
	if bonusOK && !math.IsNaN(bonus) && !math.IsInf(bonus, 0) {
		s.PowerPipBonusAll = bonus
		if s.PowerPipBase != nil {
			chance := min(1.0, max(0.0, base+bonus))
			s.PowerPipChance = &chance
		}
	} else {
		s.Decode.warn("missing/unreadable m_powerPipBonusPercentAll")
	}
	set(&s.ShadowPipBonus, "m_shadowPipBonusPercent")
	set(&s.StunResist, "m_stunResistancePercent")
	set(&s.ArchmasteryBase, "m_archmasteryBase")
	set(&s.ArchmasteryFlat, "m_archmasteryBonusFlat")
	set(&s.ArchmasteryPercent, "m_archmasteryBonusPercentage")
	setOpt(&s.ReferenceLevel, "m_referenceLevel")
	setOpt(&s.BaseHitpoints, "m_baseHitpoints")
	setOpt(&s.CurrentHitpoints, "m_currentHitpoints")
	setOpt(&s.ShadowPipRating, "m_shadowPipRating")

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
	// Optional extended school vectors (absence does not downgrade core decode).
	for _, x := range []struct {
		dst  *FloatVector
		name string
	}{
		{&s.HealOutByIndex, "m_healBonusPercent"},
		{&s.HealInByIndex, "m_healIncBonusPercent"},
		{&s.CritPctByIndex, "m_criticalHitPercentBySchool"},
		{&s.BlockPctByIndex, "m_blockPercentBySchool"},
		{&s.PipConversionRatingByIndex, "m_pipConversionRatingPerSchool"},
	} {
		if _, ok := rd.Stats.off(x.name); ok {
			*x.dst = rd.statVec(addr, x.name)
		}
	}
	// Optional mastery booleans.
	masteryFields := []struct{ school, name string }{
		{"balance", "m_balanceMastery"}, {"death", "m_deathMastery"},
		{"fire", "m_fireMastery"}, {"ice", "m_iceMastery"},
		{"life", "m_lifeMastery"}, {"myth", "m_mythMastery"},
		{"storm", "m_stormMastery"},
	}
	for _, mf := range masteryFields {
		if o, ok := rd.Stats.off(mf.name); ok {
			if b, err := proc.U8(rd.R, addr+o); err == nil && isBoolByte(b) {
				if s.Mastery == nil {
					s.Mastery = map[string]bool{}
				}
				s.Mastery[mf.school] = b != 0
			}
		}
	}

	// Live-verified WizGameStats vector slot order:
	// 0=fire, 1=ice, 2=storm, 3=myth, 4=life, 5=death, 6=balance.
	names := []string{"fire", "ice", "storm", "myth", "life", "death", "balance"}
	if s.DamageByIndex.Valid {
		s.SchoolPositional = map[string]float64{}
		maxAbs := math.Abs(s.DamageAllPct)
		nonZero := math.Abs(s.DamageAllPct) > 0
		for i, n := range names {
			if i < len(s.DamageByIndex.Values) {
				v := s.DamageByIndex.Values[i]
				s.SchoolPositional[n] = v
				if math.Abs(v) > maxAbs {
					maxAbs = math.Abs(v)
				}
				if v != 0 {
					nonZero = true
				}
			}
		}
		s.SchoolOrderStatus = "positional_inferred"
		switch {
		case !nonZero:
			s.UnitScale = "unverified"
		case maxAbs > 5.0:
			s.UnitScale = "percent_points"
		default:
			s.UnitScale = "decimal_fraction"
		}
		s.Decode.evidence("school_order", "positional inference from adjacent mastery/pip member ordering; verify via live -stats-audit")
		s.Decode.evidence("unit_scale", "heuristic magnitude check (percent_points vs decimal_fraction); verify against in-game character sheet")
	} else {
		s.SchoolOrderStatus = "unavailable"
		s.UnitScale = "unverified"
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
