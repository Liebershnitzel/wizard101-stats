package combatlog

import (
	"fmt"
	"strings"

	"wizoracle/internal/duel"
	"wizoracle/internal/proc"
	"wizoracle/internal/schema"
)

// CombatResultDesc and CombatResultBuilder are binary anchors for build
// Wizard_1_620_0_Live (see internal/duel/card_effect_decode.go).
const (
	CombatResultDesc    = uint64(0x1434fc410)
	CombatResultBuilder = uint64(0x142066450)
)

// CombatResultTypeNames lists all kResult_* enum names verified in
// research/artifacts/strings-with-offsets.txt.gz (0x02e3c3e8..0x02e3d678).
//
// NOTE: Registration order in the binary is NOT guaranteed to equal numeric
// enum value order (for example kSetHealPercent in kSpellEffects).  Numeric
// value-to-name lookup must come from ObjectAudit.ResultTypeEnum extracted
// from CombatResultBuilder (0x142066450).
var CombatResultTypeNames = []string{
	"kResult_StartSpellCast",
	"kResult_StartSpellNoCast",
	"kResult_Focus",
	"kResult_Discard",
	"kResult_Flee",
	"kResult_HangingEffectAdded",
	"kResult_ProtectedHangingEffectAdded",
	"kResult_RemovingHangingEffect",
	"kResult_HangingEffectRemovedIncoming",
	"kResult_HangingEffectRemovedIncomingFast",
	"kResult_HangingEffectRemovedIncomingDetonated",
	"kResult_HangingEffectRemovedOutgoing",
	"kResult_HangingEffectRemovedOutgoingFast",
	"kResult_HangingEffectProcessed",
	"kResult_HangingEffectRoundsModified",
	"kResult_Bounce",
	"kResult_TakeDamage",
	"kResult_HealDamage",
	"kResult_TakeDamageOverTime",
	"kResult_HealDamageOverTime",
	"kResult_StealTake",
	"kResult_StealGive",
	"kResult_AbsorbDamage",
	"kResult_AbsorbHeal",
	"kResult_Miss",
	"kResult_Hit",
	"kResult_CriticalBlocked",
	"kResult_CriticalHit",
	"kResult_GlobalEffectProcessed",
	"kResult_GlobalEffectAdded",
	"kResult_GlobalEffectRemoved",
	"kResult_PlayerDied",
	"kResult_CreatureSummoned",
	"kResult_TeleportPlayer",
	"kResult_PipsModified",
	"kResult_PowerPipsModified",
	"kResult_ShadowPipsModified",
	"kResult_Stunned",
	"kResult_Unstunned",
	"kResult_Polymorphed",
	"kResult_UnPolymorphed",
	"kResult_Reshuffle",
	"kResult_SpellDone",
	"kResult_ModifyHate",
	"kResult_MindControlled",
	"kResult_UnMindControlled",
	"kResult_MindControlImmune",
	"kResult_AddAura",
	"kResult_RemoveAura",
	"kResult_BuffDebuff",
	"kResult_Resurrected",
	"kResult_DamageTypeChanged",
	"kResult_CloakedEffectAdded",
	"kResult_RevealCloakedEffect",
	"kResult_StunResist",
	"kResult_StunResistFailed",
	"kResult_StunImmune",
	"kResult_ArmorPierced",
	"kResult_AfterlifeEffectsProcessed",
	"kResult_AfterlifeEffectsAdded",
	"kResult_AfterlifeEffectsRemoved",
	"kResult_EffectFailed",
	"kResult_StartAOE",
	"kResult_StopAOE",
	"kResult_StartAOEAct",
	"kResult_StopAOEAct",
	"kResult_CombatTriggerListAdded",
	"kResult_CombatTriggerListRemoved",
	"kResult_AddBacklashResult",
	"kResult_RemoveBacklashResult",
	"kResult_AddShadowSpellEffect",
	"kResult_ChangeShadowSelfEffect",
	"kResult_RemoveShadowSpellEffect",
	"kResult_ShadowSelfEffect",
	"kResult_UnShadowSelfEffect",
	"kResult_ModifyBacklash",
	"kResult_AddIntercept",
	"kResult_RemoveIntercept",
	"kResult_TakeInterceptDamage",
	"kResult_InterceptedDamage",
	"kResult_InterceptedDamageThisRound",
	"kResult_IncreaseShadowCreatureLevel",
	"kResult_DecreaseShadowCreatureLevel",
	"kResult_SetShadowCreatureLevel",
	"kResult_RemoveShadowCreature",
	"kResult_ShadowCreatureAttack",
	"kResult_PostActionProcess",
	"kResult_CreatureSpawned",
	"kResult_HangingEffectRemovedProtection",
	"kResult_planningPhasePipSync",
	"kResult_pipConversionRefund",
	"kResult_FirstPlayerSwitched",
	"kResult_Confused",
	"kResult_Unconfused",
	"kResult_Clued",
	"kResult_ClueImmune",
	"kResult_PetCasted",
	"kResult_CastSigilSpell",
	"kResult_AddSpellToDeck",
	"kResult_SetTopTeam",
	"kResult_SetBottomTeam",
	"kResult_ClearTopTeam",
	"kResult_ClearBottomTeam",
	"kResult_StartBackRowCast",
	"kResult_StopBackRowCast",
	"kResult_SchoolPipsModified",
	"kResult_ShadowCreatureEnd",
	"kResult_None",
}

// ClassifyResultName maps a kResult_* enum string to an EventKind.
func ClassifyResultName(name string) EventKind {
	switch name {
	case "kResult_TakeDamage", "kResult_StealTake", "kResult_TakeInterceptDamage":
		return EventDamage
	case "kResult_TakeDamageOverTime":
		return EventDoTTick
	case "kResult_HealDamage", "kResult_StealGive":
		return EventHeal
	case "kResult_HealDamageOverTime":
		return EventHoTTick
	case "kResult_Miss":
		return EventFizzle
	case "kResult_CriticalHit":
		return EventCrit
	case "kResult_CriticalBlocked":
		return EventBlock
	case "kResult_AbsorbDamage", "kResult_AbsorbHeal":
		return EventAbsorb
	case "kResult_StartSpellCast", "kResult_SpellDone":
		return EventCast
	case "kResult_HangingEffectAdded", "kResult_ProtectedHangingEffectAdded",
		"kResult_AddAura", "kResult_CloakedEffectAdded":
		return EventEffectAdded
	case "kResult_RemovingHangingEffect", "kResult_HangingEffectRemovedIncoming",
		"kResult_HangingEffectRemovedIncomingFast", "kResult_HangingEffectRemovedIncomingDetonated",
		"kResult_HangingEffectRemovedOutgoing", "kResult_HangingEffectRemovedOutgoingFast",
		"kResult_HangingEffectRemovedProtection", "kResult_RemoveAura":
		return EventEffectRemoved
	case "kResult_PipsModified", "kResult_PowerPipsModified",
		"kResult_ShadowPipsModified", "kResult_SchoolPipsModified":
		return EventPipsChanged
	case "kResult_PlayerDied":
		return EventDeath
	default:
		if strings.Contains(name, "Damage") {
			return EventDamage
		}
		if strings.Contains(name, "Heal") {
			return EventHeal
		}
		return EventOther
	}
}

// ResultLayout stores schema-resolved field offsets for CombatResult and
// CombatResultListObj.  Zero offsets are explicitly marked absent so no
// unverified hardcoded offsets are ever fabricated.
type ResultLayout struct {
	HasResultClass bool
	HasListClass   bool
	ListOffset     uint64
	HasListOffset  bool
	DuelIDOffset   uint64
	HasDuelID      bool

	ResultType   uint64
	HasType      bool
	SubCircle    uint64
	HasSubCircle bool
	TargetCircle uint64
	HasTarget    bool
	EffectType   uint64
	HasEffType   bool
	EffectAmount uint64
	HasAmount    bool
	SpellID      uint64
	HasSpellID   bool
	OverrideID   uint64
	HasOverride  bool
	DurationMod  uint64
	HasDuration  bool
	Cloaked      uint64
	HasCloaked   bool
	PetCasted    uint64
	HasPetCasted bool

	EnumNames  map[int]string
	Confidence string
	Warnings   []string
}

// ResolveResultLayout resolves CombatResult and CombatResultListObj layouts
// strictly from a harvested schema.
func ResolveResultLayout(sch *schema.Schema) ResultLayout {
	lay := ResultLayout{Confidence: "low"}
	if sch == nil {
		lay.Warnings = append(lay.Warnings, "schema is nil; CombatResult decoding disabled until harvested from WizardGraphicalClient.exe")
		return lay
	}

	if c, ok := sch.ClassForDesc(CombatResultDesc); ok {
		lay.HasResultClass = true
		lay.setResultFields(c)
	} else if found := sch.FindClassByFields("m_resultType", "m_effectAmount", "m_spellTemplateID"); len(found) > 0 {
		lay.HasResultClass = true
		lay.setResultFields(found[0])
	} else {
		lay.Warnings = append(lay.Warnings, "CombatResult class absent from schema (desc 0x1434fc410 / builder 0x142066450)")
	}

	if found := sch.FindClassByFields("m_resultList", "m_duelID.m_full"); len(found) > 0 {
		lay.HasListClass = true
		if f, ok := found[0].Fields["m_resultList"]; ok {
			lay.ListOffset = uint64(f.Offset)
			lay.HasListOffset = true
		}
		if f, ok := found[0].Fields["m_duelID.m_full"]; ok {
			lay.DuelIDOffset = uint64(f.Offset)
			lay.HasDuelID = true
		}
	} else {
		lay.Warnings = append(lay.Warnings, "CombatResultListObj class absent from schema")
	}

	if lay.HasResultClass && lay.HasType && lay.HasAmount && lay.HasListOffset {
		lay.Confidence = "medium"
	} else {
		lay.Confidence = "low"
		if len(lay.Warnings) == 0 {
			lay.Warnings = append(lay.Warnings, "CombatResult schema incomplete; required offsets missing")
		}
	}
	return lay
}

func (lay *ResultLayout) setResultFields(c *schema.Class) {
	if c == nil {
		return
	}
	bind := func(name string, off *uint64, has *bool) {
		if f, ok := c.Fields[name]; ok {
			*off = uint64(f.Offset)
			*has = true
		}
	}
	bind("m_resultType", &lay.ResultType, &lay.HasType)
	bind("m_participantSubCircle", &lay.SubCircle, &lay.HasSubCircle)
	bind("m_targetSubCircle", &lay.TargetCircle, &lay.HasTarget)
	bind("m_effectType", &lay.EffectType, &lay.HasEffType)
	bind("m_effectAmount", &lay.EffectAmount, &lay.HasAmount)
	bind("m_spellTemplateID", &lay.SpellID, &lay.HasSpellID)
	bind("m_spellBaseOverrideTemplateID", &lay.OverrideID, &lay.HasOverride)
	bind("m_durationModifier", &lay.DurationMod, &lay.HasDuration)
	bind("m_cloaked", &lay.Cloaked, &lay.HasCloaked)
	bind("m_petCasted", &lay.PetCasted, &lay.HasPetCasted)
}

// RawCombatResult is one schema-decoded CombatResult object.
type RawCombatResult struct {
	Addr          uint64 `json:"addr"`
	ResultType    int    `json:"result_type"`
	ResultName    string `json:"result_name,omitempty"`
	SubCircle     int    `json:"sub_circle,omitempty"`
	TargetCircle  int    `json:"target_circle,omitempty"`
	EffectType    int    `json:"effect_type,omitempty"`
	EffectAmount  int    `json:"effect_amount"`
	SpellID       uint64 `json:"spell_id,omitempty"`
	OverrideID    uint64 `json:"override_id,omitempty"`
	DurationMod   int    `json:"duration_mod,omitempty"`
	Cloaked       bool   `json:"cloaked,omitempty"`
	PetCasted     bool   `json:"pet_casted,omitempty"`
	Confidence    string `json:"confidence"`
}

func isValidPtr(p uint64) bool {
	return p > 0x10000 && p < 0x0000800000000000
}

// ReadResultList decodes a CombatResultListObj's m_resultList strictly from
// schema-provided offsets.  If the schema lacks CombatResult or list offsets,
// it returns an explicit low-confidence DecodeMeta without guessing offsets.
func ReadResultList(r proc.Reader, listObjVA uint64, lay ResultLayout) ([]RawCombatResult, duel.DecodeMeta) {
	meta := duel.DecodeMeta{Confidence: lay.Confidence}
	if len(lay.Warnings) > 0 {
		meta.Warnings = append(meta.Warnings, lay.Warnings...)
	}
	if r == nil || !isValidPtr(listObjVA) {
		meta.Confidence = "low"
		meta.Warnings = append(meta.Warnings, "CombatResultListObj address invalid or reader nil")
		return nil, meta
	}
	if !lay.HasResultClass || !lay.HasListOffset || !lay.HasType {
		meta.Confidence = "low"
		meta.Warnings = append(meta.Warnings, "cannot decode CombatResult list without schema-verified offsets")
		return nil, meta
	}

	contVA := listObjVA + lay.ListOffset
	head, err := proc.U64(r, contVA)
	if err != nil || !isValidPtr(head) {
		meta.Confidence = "low"
		meta.Warnings = append(meta.Warnings, "m_resultList head pointer invalid or unreadable")
		return nil, meta
	}
	count, err := proc.U64(r, contVA+8)
	if err != nil || count > 2048 {
		meta.Confidence = "low"
		meta.Warnings = append(meta.Warnings, fmt.Sprintf("m_resultList count %d implausible", count))
		return nil, meta
	}

	// Walk MSVC std::list<shared_ptr<CombatResult>>: advance from sentinel first,
	// payload object at node+0x10.
	out := make([]RawCombatResult, 0, count)
	node := head
	for i := uint64(0); i < count && i < 2048; i++ {
		next, e := proc.U64(r, node)
		if e != nil || !isValidPtr(next) {
			meta.Warnings = append(meta.Warnings, fmt.Sprintf("m_resultList chain broken at index %d", i))
			meta.Confidence = "low"
			break
		}
		if next == head {
			break
		}
		node = next
		obj, oe := proc.U64(r, node+0x10)
		if oe != nil || !isValidPtr(obj) {
			continue
		}
		res := RawCombatResult{Addr: obj, Confidence: lay.Confidence}
		if v, e := proc.U32(r, obj+lay.ResultType); e == nil {
			res.ResultType = int(int32(v))
			if lay.EnumNames != nil {
				res.ResultName = lay.EnumNames[res.ResultType]
			}
		}
		if lay.HasSubCircle {
			if v, e := proc.U32(r, obj+lay.SubCircle); e == nil {
				res.SubCircle = int(int32(v))
			}
		}
		if lay.HasTarget {
			if v, e := proc.U32(r, obj+lay.TargetCircle); e == nil {
				res.TargetCircle = int(int32(v))
			}
		}
		if lay.HasEffType {
			if v, e := proc.U32(r, obj+lay.EffectType); e == nil {
				res.EffectType = int(int32(v))
			}
		}
		if lay.HasAmount {
			if v, e := proc.U32(r, obj+lay.EffectAmount); e == nil {
				res.EffectAmount = int(int32(v))
			}
		}
		if lay.HasSpellID {
			if v, e := proc.U32(r, obj+lay.SpellID); e == nil {
				res.SpellID = uint64(v)
			}
		}
		if lay.HasOverride {
			if v, e := proc.U32(r, obj+lay.OverrideID); e == nil {
				res.OverrideID = uint64(v)
			}
		}
		if lay.HasDuration {
			if v, e := proc.U32(r, obj+lay.DurationMod); e == nil {
				res.DurationMod = int(int32(v))
			}
		}
		if lay.HasCloaked {
			if v, e := proc.U8(r, obj+lay.Cloaked); e == nil {
				res.Cloaked = v != 0
			}
		}
		if lay.HasPetCasted {
			if v, e := proc.U8(r, obj+lay.PetCasted); e == nil {
				res.PetCasted = v != 0
			}
		}
		out = append(out, res)
	}
	return out, meta
}
