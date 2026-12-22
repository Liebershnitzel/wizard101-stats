// Package combatdb builds a compact, cacheable combat database from the
// object-property records stored in Wizard101's Root.wad.
//
// The package deliberately separates three kinds of knowledge:
//
//   - values decoded by internal/gamedata's curated BINd schema;
//   - hash-corroborated inference, always exposed under inferred fields; and
//   - opaque/unknown frames, preserved with hashes and bounded byte/string
//     diagnostics rather than being silently dropped or guessed.
package combatdb

// SchemaVersion is the public output schema version.  Any incompatible field
// or semantic change must increment it.  CacheVersion in cache.go is separate:
// it is an implementation detail and can be invalidated more aggressively.
const SchemaVersion = 1

// Database is the versioned top-level export produced by buildcombatdb.
type Database struct {
	Schema             SchemaInfo           `json:"schema"`
	Source             SourceInfo           `json:"source"`
	Counts             Counts               `json:"counts"`
	Spells             []*Spell             `json:"spells"`
	Fusions            []*Fusion            `json:"fusions"`
	Tiered             TieredData           `json:"tiered"`
	DuelModifiers      []*DuelModifier      `json:"duel_modifiers,omitempty"`
	Creatures          []*Creature          `json:"creatures,omitempty"`
	UnsupportedRecords []*UnsupportedRecord `json:"unsupported_records,omitempty"`
	ExtractionErrors   []ExtractionError    `json:"extraction_errors,omitempty"`
	Indexes            Indexes              `json:"indexes,omitempty"`
	Validation         Validation           `json:"validation"`
	Caveats            []string             `json:"caveats"`
}

type SchemaInfo struct {
	Name         string `json:"name"`
	Version      int    `json:"version"`
	Generator    string `json:"generator"`
	GeneratedAt  string `json:"generated_at"`
	Compact      bool   `json:"compact"`
	CacheVersion int    `json:"cache_version"`
}

type SourceInfo struct {
	ArchivePath     string `json:"archive_path"`
	ArchiveSize     int64  `json:"archive_size"`
	KIWADVersion    uint32 `json:"kiwad_version"`
	MemberCount     int    `json:"member_count"`
	IndexSHA256     string `json:"index_sha256"`
	SelectedMembers int    `json:"selected_members"`
	CachePath       string `json:"cache_path,omitempty"`
	CacheStatus     string `json:"cache_status,omitempty"`
	CacheHits       int    `json:"cache_hits,omitempty"`
	CacheMisses     int    `json:"cache_misses,omitempty"`
}

type Counts struct {
	SelectedMembers                int `json:"selected_members"`
	CacheHits                      int `json:"cache_hits"`
	CacheMisses                    int `json:"cache_misses"`
	Spells                         int `json:"spells"`
	TieredSpellTemplates           int `json:"tiered_spell_templates"`
	FusionDefinitions              int `json:"fusion_definitions"`
	FusionResultSpells             int `json:"fusion_result_spells"`
	EnchantmentSpells              int `json:"enchantment_spells"`
	XPIPSpells                     int `json:"xpip_spells"`
	SchoolPipSpells                int `json:"school_pip_spells"`
	SpellsWithDirectDamage         int `json:"spells_with_direct_damage"`
	SpellsWithDirectDamageEstimate int `json:"spells_with_direct_damage_estimate"`
	SpellsWithPerPipDamage         int `json:"spells_with_per_pip_damage"`
	SpellsWithDOT                  int `json:"spells_with_damage_over_time"`
	TierGroups                     int `json:"tier_groups"`
	TierSpellInfos                 int `json:"tier_spell_infos"`
	DuelModifiers                  int `json:"duel_modifiers"`
	Creatures                      int `json:"creatures"`
	UnsupportedRecords             int `json:"unsupported_records"`
	ExtractionErrors               int `json:"extraction_errors"`
	UnknownPropertyFrames          int `json:"unknown_property_frames"`
	DecodeErrorFrames              int `json:"decode_error_frames"`
	UnknownObjectClassHashes       int `json:"unknown_object_class_hashes"`
}

// SourceRef is carried by every top-level database entry.  Path is the exact
// archive member path and is the most stable cross-version identifier present
// in Root.wad.  CRC32 is the KIWAD stored-byte checksum rendered as hex.
type SourceRef struct {
	Path                string `json:"path"`
	Index               int    `json:"index"`
	Size                uint32 `json:"size"`
	CRC32               string `json:"crc32"`
	Encoding            string `json:"encoding"`
	ObjectClass         string `json:"object_class,omitempty"`
	ObjectClassHash     string `json:"object_class_hash,omitempty"`
	ObjectClassInferred bool   `json:"object_class_inferred,omitempty"`
}

// UnknownField preserves one unknown or undecoded BINd property frame.  The
// hex prefix and ASCII strings are diagnostics bounded by internal/gamedata;
// they are not guaranteed to contain the complete payload.
type UnknownField struct {
	Hash        string   `json:"hash"`
	Scope       string   `json:"scope,omitempty"`
	Name        string   `json:"name,omitempty"`
	Type        string   `json:"type,omitempty"`
	FrameBits   uint32   `json:"frame_bits,omitempty"`
	PayloadBits int      `json:"payload_bits,omitempty"`
	HexPrefix   string   `json:"hex_prefix,omitempty"`
	Strings     []string `json:"strings,omitempty"`
	Error       string   `json:"error,omitempty"`
}

type Spell struct {
	ID                     string         `json:"id"`
	TemplateID             uint32         `json:"template_id,omitempty"`
	Name                   string         `json:"name"`
	DisplayKey             string         `json:"display_key,omitempty"`
	DescriptionKey         string         `json:"description_key,omitempty"`
	AdvancedDescriptionKey string         `json:"advanced_description_key,omitempty"`
	BaseName               string         `json:"base_name,omitempty"`
	TemplateClass          string         `json:"template_class,omitempty"`
	Collections            []string       `json:"collections,omitempty"`
	School                 string         `json:"school,omitempty"`
	SecondarySchool        string         `json:"secondary_school,omitempty"`
	RequiredSchool         string         `json:"required_school,omitempty"`
	TypeName               string         `json:"type_name,omitempty"`
	Accuracy               int32          `json:"accuracy"`
	Cost                   *PipCost       `json:"cost,omitempty"`
	Flags                  []string       `json:"flags,omitempty"`
	Adjectives             []string       `json:"adjectives,omitempty"`
	ValidTargetSpellIDs    []uint32       `json:"valid_target_spell_ids,omitempty"`
	SpellCategory          string         `json:"spell_category,omitempty"`
	SpellSourceType        string         `json:"spell_source_type,omitempty"`
	TrainingCost           int32          `json:"training_cost,omitempty"`
	BaseCost               int32          `json:"base_cost,omitempty"`
	ShardCost              int32          `json:"shard_cost,omitempty"`
	NewShardCost           int32          `json:"new_shard_cost,omitempty"`
	ImageIndex             int32          `json:"image_index,omitempty"`
	ImageName              string         `json:"image_name,omitempty"`
	PreviousSpellName      string         `json:"previous_spell_name,omitempty"`
	PreviousSpellIDs       []string       `json:"previous_spell_ids,omitempty"`
	NextTierSpells         []string       `json:"next_tier_spells,omitempty"`
	NextTierSpellIDs       []string       `json:"next_tier_spell_ids,omitempty"`
	Tier                   *TierInfo      `json:"tier,omitempty"`
	FusionTemplateID       uint32         `json:"fusion_template_id,omitempty"`
	Effects                []*Effect      `json:"effects,omitempty"`
	Damage                 *DamageSummary `json:"damage,omitempty"`
	Inferred               map[string]any `json:"inferred,omitempty"`
	UnknownFields          []UnknownField `json:"unknown_fields,omitempty"`
	Source                 SourceRef      `json:"source"`
}

// PipCost is the modern SpellRank cost.  SchoolPips contains only non-zero
// school-specific pip counts; shadow is represented as "shadow".  RegularPips
// is intentionally present even when zero because zero is meaningful for
// X-pip and school-pip spells.
type PipCost struct {
	RegularPips int32            `json:"regular_pips"`
	XPip        bool             `json:"x_pip"`
	SchoolPips  map[string]int32 `json:"school_pips,omitempty"`
}

// TierInfo is parsed from the conventional spell-name suffix.  It is useful
// but is not a directly decoded field, hence name_inferred is explicit.
type TierInfo struct {
	Number       int    `json:"number"`
	Variant      string `json:"variant,omitempty"`
	NameInferred bool   `json:"name_inferred"`
}

type Effect struct {
	Class                 string         `json:"class,omitempty"`
	ClassHash             string         `json:"class_hash"`
	ClassInferred         bool           `json:"class_inferred,omitempty"`
	Type                  string         `json:"type,omitempty"`
	Param                 int32          `json:"param,omitempty"`
	Disposition           string         `json:"disposition,omitempty"`
	Target                string         `json:"target,omitempty"`
	DamageSchool          string         `json:"damage_school,omitempty"`
	DamageType            uint32         `json:"damage_type,omitempty"`
	SpellTemplateID       uint32         `json:"spell_template_id,omitempty"`
	EnchantmentTemplateID uint32         `json:"enchantment_template_id,omitempty"`
	PipNum                int32          `json:"pip_num,omitempty"`
	ActNum                int32          `json:"act_num,omitempty"`
	NumRounds             int32          `json:"num_rounds,omitempty"`
	ParamPerRound         int32          `json:"param_per_round,omitempty"`
	HealModifier          float32        `json:"heal_modifier,omitempty"`
	ArmorPiercing         int32          `json:"armor_piercing_param,omitempty"`
	ChancePerTarget       int32          `json:"chance_per_target,omitempty"`
	Rank                  int32          `json:"rank,omitempty"`
	ShadowPactCasterSC    int32          `json:"shadow_pact_caster_sc,omitempty"`
	Flags                 []string       `json:"flags,omitempty"`
	Effects               []*Effect      `json:"effects,omitempty"`
	UnknownFields         []UnknownField `json:"unknown_fields,omitempty"`
}

type DamageSummary struct {
	Direct     *DamageEstimate   `json:"direct,omitempty"`
	PerPip     []PipDamage       `json:"per_pip,omitempty"`
	Components []DamageComponent `json:"components,omitempty"`
	OverTime   []DamageComponent `json:"over_time,omitempty"`
	Notes      []string          `json:"notes,omitempty"`
}

// DamageEstimate is a conservative min/max projection.  Confidence and method
// are part of the schema because BINd does not directly say "printed damage
// range"; random/variable containers require interpretation.
type DamageEstimate struct {
	Min        int32  `json:"min"`
	Max        int32  `json:"max"`
	School     string `json:"school,omitempty"`
	Target     string `json:"target,omitempty"`
	Confidence string `json:"confidence"`
	Method     string `json:"method"`
}

type PipDamage struct {
	Pips int32 `json:"pips"`
	Min  int32 `json:"min"`
	Max  int32 `json:"max"`
}

type DamageComponent struct {
	Amount        int32  `json:"amount"`
	EffectType    string `json:"effect_type"`
	School        string `json:"school,omitempty"`
	Target        string `json:"target,omitempty"`
	NumRounds     int32  `json:"num_rounds,omitempty"`
	ParamPerRound int32  `json:"param_per_round,omitempty"`
	PipNum        int32  `json:"pip_num,omitempty"`
	ActNum        int32  `json:"act_num,omitempty"`
	Rank          int32  `json:"rank,omitempty"`
	Container     string `json:"container,omitempty"`
	ContainerPath string `json:"container_path,omitempty"`
}

type Fusion struct {
	ID                  string            `json:"id"`
	TemplateID          uint32            `json:"template_id"`
	DebugName           string            `json:"debug_name"`
	DisplayKey          string            `json:"display_key,omitempty"`
	PrimaryIngredient   *FusionIngredient `json:"primary_ingredient,omitempty"`
	SecondaryIngredient *FusionIngredient `json:"secondary_ingredient,omitempty"`
	ResultSpellIDs      []string          `json:"result_spell_ids,omitempty"`
	ResultMatch         string            `json:"result_match"`
	UnknownFields       []UnknownField    `json:"unknown_fields,omitempty"`
	Source              SourceRef         `json:"source"`
}

type FusionIngredient struct {
	Adjective         string         `json:"adjective,omitempty"`
	SpellTemplate     string         `json:"spell_template,omitempty"`
	Quantity          int32          `json:"quantity,omitempty"`
	ItemID            uint64         `json:"item_id,omitempty"`
	CandidateSpellIDs []string       `json:"candidate_spell_ids,omitempty"`
	CandidateMatch    string         `json:"candidate_match,omitempty"`
	UnknownFields     []UnknownField `json:"unknown_fields,omitempty"`
}

type TieredData struct {
	Groups     []*TieredGroup     `json:"groups,omitempty"`
	SpellInfos []*TieredSpellInfo `json:"spell_infos,omitempty"`
	Retired    *TieredRetired     `json:"retired,omitempty"`
}

type TieredGroup struct {
	RecordIndex                   int            `json:"record_index"`
	TierOneSpell                  string         `json:"tier_one_spell,omitempty"`
	Adjectives                    []string       `json:"adjectives,omitempty"`
	ReturnRate                    uint32         `json:"return_rate,omitempty"`
	OverrideStringNotEnoughShards string         `json:"override_string_not_enough_shards,omitempty"`
	CrownsResetSubscribers        uint32         `json:"crowns_reset_subscribers,omitempty"`
	GoldResetSubscribers          uint32         `json:"gold_reset_subscribers,omitempty"`
	CrownsResetNonSubscribers     uint32         `json:"crowns_reset_non_subscribers,omitempty"`
	GoldResetNonSubscribers       uint32         `json:"gold_reset_non_subscribers,omitempty"`
	Inferred                      map[string]any `json:"inferred,omitempty"`
	UnknownFields                 []UnknownField `json:"unknown_fields,omitempty"`
	Source                        SourceRef      `json:"source"`
}

type TieredSpellInfo struct {
	RecordIndex      int            `json:"record_index"`
	SpellName        string         `json:"spell_name,omitempty"`
	GroupIndex       int32          `json:"group_index,omitempty"`
	TierOneSpellName string         `json:"tier_one_spell_name,omitempty"`
	Inferred         map[string]any `json:"inferred,omitempty"`
	UnknownFields    []UnknownField `json:"unknown_fields,omitempty"`
	Source           SourceRef      `json:"source"`
}

type TieredRetired struct {
	RetiredSpellNameHints []string       `json:"retired_spell_name_hints,omitempty"`
	UnknownFields         []UnknownField `json:"unknown_fields,omitempty"`
	Source                SourceRef      `json:"source"`
}

type DuelModifier struct {
	ID             string         `json:"id"`
	TemplateID     uint32         `json:"template_id,omitempty"`
	Name           string         `json:"name"`
	DescriptionKey string         `json:"description_key,omitempty"`
	Inferred       map[string]any `json:"inferred,omitempty"`
	UnknownFields  []UnknownField `json:"unknown_fields,omitempty"`
	Source         SourceRef      `json:"source"`
}

type Creature struct {
	ID             string         `json:"id"`
	Kind           string         `json:"kind"`
	TemplateID     uint32         `json:"template_id,omitempty"`
	Name           string         `json:"name,omitempty"`
	DisplayKey     string         `json:"display_key,omitempty"`
	DescriptionKey string         `json:"description_key,omitempty"`
	PrimarySchool  string         `json:"primary_school,omitempty"`
	VisualID       uint32         `json:"visual_id,omitempty"`
	Adjectives     []string       `json:"adjectives,omitempty"`
	Icon           string         `json:"icon,omitempty"`
	LootTable      string         `json:"loot_table,omitempty"`
	Inferred       map[string]any `json:"inferred,omitempty"`
	UnknownFields  []UnknownField `json:"unknown_fields,omitempty"`
	Source         SourceRef      `json:"source"`
}

type UnsupportedRecord struct {
	ID            string    `json:"id"`
	ExpectedKind  string    `json:"expected_kind"`
	Reason        string    `json:"reason"`
	PayloadSHA256 string    `json:"payload_sha256,omitempty"`
	XMLRoot       string    `json:"xml_root,omitempty"`
	Source        SourceRef `json:"source"`
}

type ExtractionError struct {
	Path  string `json:"path"`
	Index int    `json:"index"`
	Error string `json:"error"`
}

type Indexes struct {
	EnchantmentSpells  []string `json:"enchantment_spells,omitempty"`
	FusionResultSpells []string `json:"fusion_result_spells,omitempty"`
}

type Validation struct {
	Status string  `json:"status"`
	Checks []Check `json:"checks"`
	Issues []Issue `json:"issues,omitempty"`
}

type Check struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Count   int    `json:"count"`
	Message string `json:"message"`
}

type Issue struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	Path     string `json:"path,omitempty"`
}

// Artifact is the cacheable extraction unit produced from one archive member.
// Exactly one pointer is normally non-nil.  Tiered configuration members are
// the exception only at member granularity: CachedMember stores one artifact
// per nested group/info row.
type Artifact struct {
	Kind         string             `json:"kind"`
	Spell        *Spell             `json:"spell,omitempty"`
	Fusion       *Fusion            `json:"fusion,omitempty"`
	TierGroup    *TieredGroup       `json:"tier_group,omitempty"`
	TierInfo     *TieredSpellInfo   `json:"tier_info,omitempty"`
	TierRetired  *TieredRetired     `json:"tier_retired,omitempty"`
	DuelModifier *DuelModifier      `json:"duel_modifier,omitempty"`
	Creature     *Creature          `json:"creature,omitempty"`
	Unsupported  *UnsupportedRecord `json:"unsupported,omitempty"`
}

const (
	ArtifactSpell        = "spell"
	ArtifactFusion       = "fusion"
	ArtifactTierGroup    = "tier_group"
	ArtifactTierInfo     = "tier_info"
	ArtifactTierRetired  = "tier_retired"
	ArtifactDuelModifier = "duel_modifier"
	ArtifactCreature     = "creature"
	ArtifactUnsupported  = "unsupported"
)
