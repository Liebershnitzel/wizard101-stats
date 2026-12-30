// Package duel models and reads the live Duel object graph.
//
// Layout is NOT hardcoded — offsets come from the harvested schema
// (internal/schema). Key anchors (build Wizard_1_620_0_Live):
//
//	Duel            desc 0x143502e60
//	  m_duelID.m_full          +0x48  (GUID)
//	  m_flatParticipantList    +0x50  (participant list container)
//	  m_combatResolver         +0x88
//	  m_roundNum               +0xc0  (int)
//	  m_duelPhase              +0xc4
//	  m_planningTimer          +0x90
//	  m_scalarDamage           +0x258  m_scalarPierce +0x260
//	  m_damageLimit            +0x264  m_resistLimit  +0x270
//	  m_bPVP/m_bBattleground/m_bRaid +0xb0..0xb2
//	  m_globalEffect           (see desc 0x143504550)
//	  m_battlefieldEffects     (see desc 0x143504550)
//
//	CombatParticipant  desc 0x1434ff4d0
//	  m_ownerID.m_full         +0x70   m_templateID.m_full +0x78
//	  m_isPlayer               +0x80   m_teamID +0x90
//	  m_primaryMagicSchoolID   +0x94   m_pipCount +0x98
//	  m_playerHealth           +0xfc   m_maxPlayerHealth +0x100
//	  m_maxHandSize            +0x108
//	  m_pHand                  +0x110 (ptr)
//	  m_pGameStats             +0x148 (ptr -> stat block desc 0x1434c03c0)
//	  m_hangingEffects         +0x1b8 (list, tag 27)
//	  m_publicHangingEffects   +0x1c8
//	  m_auraEffects            +0x1d8
//	  m_statDamage             +0x358  m_statResist +0x35c  m_statPierce +0x360
//	  m_mobLevel               +0x364  m_isMinion +0x1a0  m_isMonster +0x1ac
//
//	Stat block (gear stats) desc 0x1434c03c0
//	  m_accuracyBonusPercent   +0x1bc  m_armorPiercingBonusPercent +0x1c0
//	  m_damageReducePercent    +0x1c4  m_damageReduceFlat +0x1c8
//	  m_damageBonusFlat        +0x1e8  m_criticalHitRating +0x200
//	  m_blockRating            +0x204  m_accuracyRating +0x208
//	  m_damageResistanceRating +0x214  m_stunResistancePercent +0x244
package duel

import (
	"fmt"

	"wizoracle/internal/combat"
	"wizoracle/internal/infer"
)

// FieldOff maps a logical name to an object-member offset.
type FieldOff struct {
	Off uint32
	Tag uint32
}

// Layout is the resolved set of member offsets for one class.
type Layout map[string]FieldOff

func (l Layout) off(name string) (uint64, bool) {
	if f, ok := l[name]; ok {
		return uint64(f.Off), true
	}
	return 0, false
}

// DecodeMeta explains how trustworthy a reconstructed subgraph is.  The
// reader deliberately leaves uncertain fields zero rather than presenting
// heuristic bytes as facts.
type DecodeMeta struct {
	Confidence string            `json:"confidence"`
	Warnings   []string          `json:"warnings,omitempty"`
	Evidence   map[string]string `json:"evidence,omitempty"`
}

func (m *DecodeMeta) warn(format string, args ...any) {
	m.Warnings = append(m.Warnings, fmt.Sprintf(format, args...))
	if m.Confidence == "" || m.Confidence == "high" {
		m.Confidence = "medium"
	}
	if len(m.Warnings) > 2 {
		m.Confidence = "low"
	}
}
func (m *DecodeMeta) evidence(k, v string) {
	if m.Evidence == nil {
		m.Evidence = map[string]string{}
	}
	m.Evidence[k] = v
}

// FloatVector is a validated MSVC std::vector<float> snapshot.
type FloatVector struct {
	Values     []float64 `json:"values,omitempty"`
	Count      int       `json:"count"`
	Valid      bool      `json:"valid"`
	Confidence string    `json:"confidence"`
	Evidence   string    `json:"evidence,omitempty"`
}

// Stats is a participant's combat stat block.  StatDamage/StatResist/
// StatPierce are CombatParticipant's live rolled-up scalar caches.  The
// WizGameStats vectors are retained by index; positional school names are
// exposed separately because the binary proves they are school-indexed but
// does not by itself prove the numeric school-index assignment.
type Stats struct {
	DamagePct   float64 `json:"damage_pct"`
	DamageFlat  float64 `json:"damage_flat"`
	ResistPct   float64 `json:"resist_pct"`
	ResistFlat  float64 `json:"resist_flat"`
	Pierce      float64 `json:"pierce"`
	Accuracy    float64 `json:"accuracy"`
	CritRating  float64 `json:"crit_rating"`
	BlockRating float64 `json:"block_rating"`
	HealOutPct  float64 `json:"heal_out_pct"`
	HealInPct   float64 `json:"heal_in_pct"`
	StunResist  float64 `json:"stun_resist"`
	StatDamage  float64 `json:"stat_damage"`
	StatResist  float64 `json:"stat_resist"`
	StatPierce  float64 `json:"stat_pierce"`

	DamageAllPct       float64 `json:"damage_all_pct"`
	DamageFlatAll      float64 `json:"damage_flat_all"`
	ResistAllPct       float64 `json:"resist_all_pct"`
	ResistFlatAll      float64 `json:"resist_flat_all"`
	PierceAllPct       float64 `json:"pierce_all_pct"`
	AccuracyAllPct     float64 `json:"accuracy_all_pct"`
	CritRatingAll      float64 `json:"crit_rating_all"`
	BlockRatingAll     float64 `json:"block_rating_all"`
	HealOutAllPct      float64 `json:"heal_out_all_pct"`
	HealInAllPct       float64 `json:"heal_in_all_pct"`
	PowerPipBonusAll   float64 `json:"power_pip_bonus_all"`
	ShadowPipBonus     float64 `json:"shadow_pip_bonus"`
	ArchmasteryBase    float64 `json:"archmastery_base"`
	ArchmasteryFlat    float64 `json:"archmastery_flat"`
	ArchmasteryPercent float64 `json:"archmastery_percent"`

	PowerPipBase   *float64 `json:"power_pip_base,omitempty"`
	PowerPipChance *float64 `json:"power_pip_chance,omitempty"`

	DamageByIndex        FloatVector `json:"damage_by_index"`
	DamageFlatByIndex    FloatVector `json:"damage_flat_by_index"`
	AccuracyByIndex      FloatVector `json:"accuracy_by_index"`
	PierceByIndex        FloatVector `json:"pierce_by_index"`
	ResistByIndex        FloatVector `json:"resist_by_index"`
	ResistFlatByIndex    FloatVector `json:"resist_flat_by_index"`
	CritRatingByIndex    FloatVector `json:"crit_rating_by_index"`
	BlockRatingByIndex   FloatVector `json:"block_rating_by_index"`
	PipConversionByIndex FloatVector `json:"pip_conversion_by_index"`

	ReferenceLevel             float64         `json:"reference_level,omitempty"`
	BaseHitpoints              float64         `json:"base_hitpoints,omitempty"`
	CurrentHitpoints           float64         `json:"current_hitpoints,omitempty"`
	ShadowPipRating            float64         `json:"shadow_pip_rating,omitempty"`
	HealOutByIndex             FloatVector     `json:"heal_out_by_index,omitempty"`
	HealInByIndex              FloatVector     `json:"heal_in_by_index,omitempty"`
	CritPctByIndex             FloatVector     `json:"crit_pct_by_index,omitempty"`
	BlockPctByIndex            FloatVector     `json:"block_pct_by_index,omitempty"`
	PipConversionRatingByIndex FloatVector     `json:"pip_conversion_rating_by_index,omitempty"`
	Mastery                    map[string]bool `json:"mastery,omitempty"`
	SchoolOrderStatus          string          `json:"school_order_status,omitempty"`
	UnitScale                  string          `json:"unit_scale,omitempty"`

	// Positional names are balance,death,fire,ice,life,myth,storm for the
	// first seven entries.  This ordering is inferred from the adjacent named
	// mastery/pip members, not from a numeric enum table in the binary.
	SchoolPositional map[string]float64 `json:"school_positional,omitempty"`
	Decode           DecodeMeta         `json:"decode"`
}

// Effect is a hanging effect (blade/trap/shield/aura/global/prism/absorb).
type Effect struct {
	CasterGID     uint64  `json:"caster_gid,omitempty"`
	Addr          uint64  `json:"addr"`
	Kind          string  `json:"kind"` // charm|ward|aura|global|prism|absorb|overtime|unknown
	Name          string  `json:"name,omitempty"`
	AmountPct     float64 `json:"amount_pct"` // signed: +buff / -debuff
	AmountFlat    float64 `json:"amount_flat"`
	DamageType    int     `json:"damage_type"`
	ConvertTo     int     `json:"convert_to,omitempty"`
	SpellID       uint64  `json:"spell_id"`
	Cloaked       bool    `json:"cloaked"`
	RoundsLeft    int     `json:"rounds_left,omitempty"`
	EffectType    int     `json:"effect_type,omitempty"`
	Disposition   int     `json:"disposition,omitempty"`
	EffectTarget  int     `json:"effect_target,omitempty"`
	EnchantID     uint64  `json:"enchant_id,omitempty"`
	ParamPerRound int     `json:"param_per_round,omitempty"`
	Protected     bool    `json:"protected,omitempty"`
	Converted     bool    `json:"converted,omitempty"`
	Rank          int     `json:"rank,omitempty"`
	SourceList    string  `json:"source_list,omitempty"`
	Order         int     `json:"order,omitempty"`
}

// PipSet is a participant's pip counts (index per school convention TBD).
type PipSet struct {
	Normal     int            `json:"normal"`
	Power      int            `json:"power"`
	Shadow     int            `json:"shadow"`
	School     map[string]int `json:"school,omitempty"`
	Raw        []int32        `json:"raw,omitempty"`
	Confidence string         `json:"confidence,omitempty"`
	Evidence   string         `json:"evidence,omitempty"`
}

// ArchmasteryState captures a participant's Power Orb / Archmastery state.
type ArchmasteryState struct {
	Points     int    `json:"points"`
	MaxPoints  int    `json:"max_points"`
	SchoolID   int    `json:"school_id"`
	Flags      uint32 `json:"flags,omitempty"`
	Confidence string `json:"confidence,omitempty"`
	Evidence   string `json:"evidence,omitempty"`
}

// Card is one card in hand.
type Card struct {
	Addr         uint64  `json:"-"` // runtime identity for the matching hand control
	EnchantName  string  `json:"enchant_name,omitempty"`
	TemplateID   uint64  `json:"template_id"`
	EnchantID    uint64  `json:"enchant_id,omitempty"`
	Name         string  `json:"name,omitempty"`
	BaseMin      float64 `json:"base_min"`
	BaseMax      float64 `json:"base_max"`
	DamageType   int     `json:"damage_type"`
	PipCost      int     `json:"pip_cost"`
	Quantity     int     `json:"quantity,omitempty"`
	Cloaked      bool    `json:"cloaked,omitempty"`
	TreasureCard bool    `json:"treasure_card,omitempty"`
	BattleCard   bool    `json:"battle_card,omitempty"`
	ItemCard     bool    `json:"item_card,omitempty"`
	SideBoard    bool    `json:"sideboard,omitempty"`
	Accuracy     float64 `json:"accuracy,omitempty"`
	School       string  `json:"school,omitempty"`
	SpellType    string  `json:"spell_type,omitempty"`
	Confidence   string  `json:"confidence,omitempty"`
	Evidence     string  `json:"evidence,omitempty"`
	DBMatched    bool    `json:"db_matched,omitempty"`
}

// ActiveOverTimeTick is one remaining periodic tick of a live hanging DoT/HoT
// effect, reflecting newest-first ward/trap/shield/prism consumption.
type ActiveOverTimeTick struct {
	Tick          int      `json:"tick"`
	Damage        float64  `json:"damage"`
	ConsumedWards []string `json:"consumed_wards,omitempty"`
	Cumulative    float64  `json:"cumulative"`
	Kills         bool     `json:"kills,omitempty"`
}

// ActiveOverTime summarizes one live hanging DoT or HoT sitting on a combatant,
// recalculated live whenever traps, shields, prisms, or resists change.
type ActiveOverTime struct {
	UnknownPierce  bool                 `json:"unknown_pierce,omitempty"`
	Name           string               `json:"name"`
	School         string               `json:"school,omitempty"`
	IsHeal         bool                 `json:"is_heal,omitempty"`
	RoundsLeft     int                  `json:"rounds_left"`
	BasePerTick    float64              `json:"base_per_tick"`
	NextTickDamage float64              `json:"next_tick_damage"`
	TotalRemaining float64              `json:"total_remaining"`
	KillsTarget    bool                 `json:"kills_target,omitempty"`
	RemainingHP    int                  `json:"remaining_hp"`
	Ticks          []ActiveOverTimeTick `json:"ticks"`
}

// Participant is one combatant.
type Participant struct {
	Addr               uint64              `json:"addr"`
	GID                uint64              `json:"gid"`
	TemplateID         uint64              `json:"template_id"`
	TeamID             int                 `json:"team_id"`
	IsPlayer           bool                `json:"is_player"`
	IsMinion           bool                `json:"is_minion"`
	IsMonster          bool                `json:"is_monster"`
	SchoolID           int                 `json:"school_id"`
	Name               string              `json:"name,omitempty"`
	HP                 int                 `json:"hp"`
	MaxHP              int                 `json:"max_hp"`
	Pips               PipSet              `json:"pips"`
	Stats              Stats               `json:"stats"`
	Effects            []Effect            `json:"effects"`
	ActiveDOTs         []ActiveOverTime    `json:"active_dots,omitempty"`
	Hand               []Card              `json:"hand,omitempty"`
	PlayDeck           []Card              `json:"-"` // Local candidate list only. Its order needs verification.
	MaxHandSize        int                 `json:"max_hand_size"`
	Stunned            bool                `json:"stunned"`
	Untargetable       bool                `json:"untargetable"`
	SubCircle          int                 `json:"sub_circle,omitempty"`
	MobLevel           int                 `json:"mob_level,omitempty"`
	IsBoss             bool                `json:"is_boss,omitempty"`
	Backlash           int                 `json:"backlash,omitempty"`
	GameStatsAddr      uint64              `json:"game_stats_addr,omitempty"`
	SavedGameStatsAddr uint64              `json:"saved_game_stats_addr,omitempty"`
	HandAddr           uint64              `json:"hand_addr,omitempty"`
	Archmastery        *ArchmasteryState   `json:"archmastery,omitempty"`
	EffectLists        *ParticipantEffects `json:"effect_lists,omitempty"`
	EffectsDecode      DecodeMeta          `json:"effects_decode,omitempty"`
	HandDecode         DecodeMeta          `json:"hand_decode,omitempty"`
}

// Duel is the whole battle state.
type Duel struct {
	Addr               uint64        `json:"addr"`
	DuelID             uint64        `json:"duel_id"`
	Round              int           `json:"round"`
	Phase              int           `json:"phase"`
	PhaseName          string        `json:"phase_name,omitempty"`
	FirstTeam          *int          `json:"first_team,omitempty"`
	IsPVP              bool          `json:"is_pvp"`
	IsRaid             bool          `json:"is_raid"`
	PlanningTimer      float64       `json:"planning_timer"`
	ScalarDamage       float64       `json:"scalar_damage"`
	ScalarResist       float64       `json:"scalar_resist,omitempty"`
	ScalarPierce       float64       `json:"scalar_pierce"`
	DamageLimit        float64       `json:"damage_limit"`
	ResistLimit        float64       `json:"resist_limit"`
	DK0                float64       `json:"d_k0,omitempty"`
	DN0                float64       `json:"d_n0,omitempty"`
	RK0                float64       `json:"r_k0,omitempty"`
	RN0                float64       `json:"r_n0,omitempty"`
	CombatResolverAddr uint64        `json:"combat_resolver_addr,omitempty"`
	Participants       []Participant `json:"participants"`
	Globals            []Effect      `json:"globals"`
	Decode             DecodeMeta    `json:"decode,omitempty"`
}

// Predictions attaches per-card×target results.
type Prediction struct {
	Card    Card            `json:"card"`
	Targets []TargetPredict `json:"targets"`
}

type TargetPredict struct {
	Changes              []TurnChange     `json:"changes,omitempty"`
	GID                  uint64           `json:"gid"`
	Min                  float64          `json:"min"`
	Max                  float64          `json:"max"`
	CritMin              float64          `json:"crit_min"`
	CritMax              float64          `json:"crit_max"`
	Kills                bool             `json:"kills"`
	Steps                []string         `json:"steps,omitempty"`
	Supported            bool             `json:"supported"`
	SpellType            string           `json:"spell_type,omitempty"`
	UnsupportedReason    string           `json:"unsupported_reason,omitempty"`
	EvidenceTier         string           `json:"evidence_tier,omitempty"`
	Confidence           string           `json:"confidence,omitempty"`
	ExpectedDamage       float64          `json:"expected_damage,omitempty"`
	KillProbability      float64          `json:"kill_probability,omitempty"`
	KillOnHitProbability float64          `json:"kill_on_hit_probability,omitempty"`
	CriticalChance       float64          `json:"critical_chance,omitempty"`
	CriticalMultiplier   float64          `json:"critical_multiplier,omitempty"`
	Accuracy             float64          `json:"accuracy,omitempty"`
	FinalSchool          string           `json:"final_school,omitempty"`
	Forecast             *combat.Forecast `json:"forecast,omitempty"`
	InferredResist       *infer.Candidate `json:"inferred_resist,omitempty"`
	InferredFlatResist   *infer.Candidate `json:"inferred_flat_resist,omitempty"`
	InferredBlock        *infer.Candidate `json:"inferred_block,omitempty"`
}

// Snapshot is what the server pushes.
type Snapshot struct {
	BladeOptions  []BladeOption            `json:"blade_options,omitempty"`
	BladedAttacks map[uint64]AttackPreview `json:"bladed_attacks,omitempty"`
	Draws         *DrawPreview             `json:"draws,omitempty"`
	AllyPreviews  []AllyPreview            `json:"ally_previews,omitempty"`
	// AllyPredictions contains only visible cards in hand order, keyed by wizard GID.
	AllyPredictions map[uint64][]Prediction `json:"ally_predictions,omitempty"`
	LastAttack      *AttackPreview          `json:"last_attack,omitempty"`
	Duel            *Duel                   `json:"duel,omitempty"`
	LocalPlayerGID  uint64                  `json:"local_player_gid,omitempty"`
	PlayerStats     *Stats                  `json:"player_stats,omitempty"`
	PlayerStatsAddr uint64                  `json:"player_stats_addr,omitempty"`
	Predictions     []Prediction            `json:"predictions,omitempty"`
	Err             string                  `json:"err,omitempty"`
}

// DrawPreview keeps observed arrivals separate from estimates for the next refill.
type DrawPreview struct {
	OpenSlots int    `json:"open_slots"`
	Round     int    `json:"round,omitempty"`
	Received  []Card `json:"received,omitempty"`
	Next      []Card `json:"next,omitempty"`
}

// TurnChange records the forecast immediately after an earlier action.
// The first entry is the original planning estimate.
type TurnChange struct {
	Name           string  `json:"name"`
	Min            float64 `json:"min"`
	Max            float64 `json:"max"`
	CritMin        float64 `json:"crit_min"`
	CritMax        float64 `json:"crit_max"`
	School         string  `json:"school,omitempty"`
	Accuracy       float64 `json:"accuracy"`
	CriticalChance float64 `json:"critical_chance"`
}

// Keep the original blade wire format for existing clients. Single-target
// wards and prisms use the selected target instead of the acting wizard.
type BladeOption struct {
	Target    string        `json:"target,omitempty"`
	HandIndex int           `json:"hand_index"`
	Team      bool          `json:"team"`
	Previews  []AllyPreview `json:"previews,omitempty"`
}

// AllyPreview is a what-if forecast, kept separate from the actual hand.
type AllyPreview struct {
	Pairs     []AttackPair    `json:"pairs,omitempty"`
	HandIndex int             `json:"hand_index"`
	CasterGID uint64          `json:"caster_gid"`
	SpellName string          `json:"spell_name"`
	Repeat    bool            `json:"repeat"`
	Targets   []TargetPredict `json:"targets"`
}

// AttackPair assumes both cards land on the same enemy. Only immediate
// damage counts toward a KO before that enemy's next turn.
type AttackPair struct {
	LocalIndex int      `json:"local_index"`
	TargetGID  uint64   `json:"target_gid"`
	AllyFirst  bool     `json:"ally_first"`
	First      HitRange `json:"first"`
	Second     HitRange `json:"second"`
}

type HitRange struct {
	Min            float64 `json:"min"`
	Max            float64 `json:"max"`
	CritMin        float64 `json:"crit_min"`
	CritMax        float64 `json:"crit_max"`
	CriticalChance float64 `json:"critical_chance"`
	Accuracy       float64 `json:"accuracy"`
	Initial        bool    `json:"initial,omitempty"`
}

// AttackPreview retains the pre-cast ranges even after the card, wards,
// and target HP have changed. Omit the large branch trees from history.
type AttackPreview struct {
	BladeName string          `json:"blade_name,omitempty"`
	BaseCard  bool            `json:"base_card,omitempty"`
	DuelID    uint64          `json:"duel_id"`
	Round     int             `json:"round"`
	CasterGID uint64          `json:"caster_gid"`
	Card      Card            `json:"card"`
	Targets   []TargetPredict `json:"targets"`
}

func (d *Duel) String() string {
	return fmt.Sprintf("Duel(id=%x round=%d parts=%d)", d.DuelID, d.Round, len(d.Participants))
}
