package combatdb

import (
	"encoding/hex"
	"fmt"
	"math/bits"

	"wizoracle/internal/gamedata"
)

// The hash routines below intentionally duplicate the tiny, well-tested hash
// implementation in internal/gamedata.  They are needed here to correlate
// otherwise unknown type/property hashes with exact strings that are present
// in the client executable.  Values produced through this correlation are
// always exposed as inference; gamedata's curated decoder remains the source
// of authoritative decoded fields.
// StringID computes the KingsIsle 32-bit string hash used for spell template
// IDs, school IDs, and class hashes at runtime.
func StringID(s string) uint32 {
	return stringID(s)
}

func stringID(s string) uint32 {
	var state uint32
	for i := 0; i < len(s); i++ {
		v := uint32(int32(s[i]) - 32)
		state ^= bits.RotateLeft32(v, i*5)
	}
	signed := int64(int32(state))
	if signed < 0 {
		signed = -signed
	}
	return uint32(signed)
}

func djb2a(s string) uint32 {
	h := uint32(5381)
	for i := 0; i < len(s); i++ {
		h = h*33 + uint32(s[i])
	}
	return h & 0x7fffffff
}

func propertyHash(member, typ string) uint32 {
	return djb2a(member) + stringID(typ)
}

func classHash(className string) uint32 {
	return stringID("class " + className)
}

var inferredClassNames = func() map[uint32]string {
	names := []string{
		// Spell template family.  Several of these classes are not in
		// gamedata's curated base map even though their serialized members use
		// the common SpellTemplate layout.
		"SpellTemplate",
		"TieredSpellTemplate",
		"CantripsSpellTemplate",
		"CastleMagicSpellTemplate",
		"FishingSpellTemplate",
		"GardenSpellTemplate",
		"NonCombatMayCastSpellTemplate",
		"WhirlyBurlySpellTemplate",

		// SpellEffect subclasses observed in current spell records.
		"SpellEffect",
		"RandomSpellEffect",
		"VariableSpellEffect",
		"ConditionalSpellEffect",
		"ConditionalSpellEffectRequirement",
		"CountBasedSpellEffect",
		"DelaySpellEffect",
		"EffectListSpellEffect",
		"HangingConversionSpellEffect",
		"ProvideSpellEffect",
		"ProvideSpellEffectInfo",
		"ProvideSpellEffectTemplate",
		"RandomPerTargetSpellEffect",
		"ShadowPactSpellEffect",
		"ShadowSpellEffect",
		"SwitchSchoolSpellEffect",
		"TargetCountSpellEffect",

		// Combat/tier/object containers.
		"SpellRank",
		"SpellFusionTemplate",
		"SpellIngredient",
		"TieredSpellConfig",
		"TieredSpellGroup",
		"TieredSpellGroupInfoList",
		"TieredSpellGroupInfo",
		"TieredSpellGroupInfoData",
		"TieredSpellRetired",
		"DuelModifierTemplate",
		"WizGameObjectTemplate",
		"GameObjectTemplate",
		"WizItemTemplate",
		"ReagentItemTemplate",
		"WizPolymorphTemplate",
		"CharacterRaceTable",
	}
	out := make(map[uint32]string, len(names))
	for _, name := range names {
		out[classHash(name)] = name
	}
	return out
}()

// objectClassName prefers gamedata's authoritative curated class-name map and
// falls back to exact hash correlation with client strings.  The boolean is
// true when the fallback was used.
func objectClassName(obj *gamedata.BindObject) (string, bool) {
	if obj == nil {
		return "", false
	}
	if obj.TypeName != "" {
		return obj.TypeName, false
	}
	if name, ok := inferredClassNames[obj.TypeHash]; ok {
		return name, true
	}
	return "", false
}

type fieldHint struct {
	Key  string
	Name string
	Type string
}

var inferredPropertyHints = func() map[uint32]fieldHint {
	defs := []fieldHint{
		// SpellTemplate fields absent from gamedata's curated subset.
		{Key: "level_restriction", Name: "m_levelRestriction", Type: "int"},
		{Key: "use_gloss", Name: "m_useGloss", Type: "bool"},

		// TieredSpellGroup / TieredSpellGroupInfo fields.  These correlations
		// are exact client-string hash matches and remain labeled as inference.
		{Key: "tier_one_spell", Name: "m_tierOneSpell", Type: "std::string"},
		{Key: "shard_type", Name: "m_shardType", Type: "gid"},
		{Key: "check_prep_for_multiple_paths", Name: "m_checkPrepForMultiplePaths", Type: "bool"},
		{Key: "spell_name", Name: "m_spellName", Type: "std::string"},
		{Key: "tiered_spell_group_info_data", Name: "m_theTieredSpellGroupInfoData", Type: "class SharedPointer<class TieredSpellGroupInfoData>"},
		{Key: "group_index", Name: "m_tsGroupIndex", Type: "int"},
		{Key: "tier_one_spell_name", Name: "m_tsGroupTierOneSpellName", Type: "std::string"},

		// WizGameObjectTemplate identifier/cosmetic fields.  Only identifiers
		// are lifted into curated Creature fields; all remain available here.
		{Key: "object_name", Name: "m_objectName", Type: "std::string"},
		{Key: "visual_id", Name: "m_visualID", Type: "unsigned int"},
		{Key: "exempt_from_aoi", Name: "m_exemptFromAOI", Type: "bool"},
		{Key: "icon", Name: "m_sIcon", Type: "std::string"},
		{Key: "loot_table", Name: "m_lootTable", Type: "std::string"},
		{Key: "death_particles", Name: "m_deathParticles", Type: "std::string"},
		{Key: "death_sound", Name: "m_deathSound", Type: "std::string"},
		{Key: "hit_sound", Name: "m_hitSound", Type: "std::string"},
		{Key: "cast_sound", Name: "m_castSound", Type: "std::string"},
		{Key: "aggro_sound", Name: "m_aggroSound", Type: "std::string"},
		{Key: "primary_school_name", Name: "m_primarySchoolName", Type: "std::string"},
		{Key: "location_preference", Name: "m_locationPreference", Type: "std::string"},
	}
	out := make(map[uint32]fieldHint, len(defs))
	for _, def := range defs {
		out[propertyHash(def.Name, def.Type)] = def
	}
	return out
}()

// bitReader is a small copy of the BINd bit ordering used only for complete
// opaque payloads that gamedata deliberately preserved without interpreting.
type bitReader struct {
	data []byte
	bit  int
}

func (r *bitReader) readBits(n int) (uint64, error) {
	if n < 0 || n > 64 {
		return 0, fmt.Errorf("invalid bit width %d", n)
	}
	if r.bit+n > len(r.data)*8 {
		return 0, fmt.Errorf("bitstream underrun at bit %d reading %d bits", r.bit, n)
	}
	var v uint64
	for i := 0; i < n; i++ {
		p := r.bit + i
		v |= uint64((r.data[p/8]>>uint(p%8))&1) << uint(i)
	}
	r.bit += n
	return v, nil
}

func (r *bitReader) align() { r.bit = (r.bit + 7) &^ 7 }

func (r *bitReader) readCompactLen() (int, error) {
	large, err := r.readBits(1)
	if err != nil {
		return 0, err
	}
	width := 7
	if large != 0 {
		width = 31
	}
	n, err := r.readBits(width)
	if err != nil {
		return 0, err
	}
	if n > 1<<20 {
		return 0, fmt.Errorf("implausible compact length %d", n)
	}
	return int(n), nil
}

func (r *bitReader) readCompactString() (string, error) {
	n, err := r.readCompactLen()
	if err != nil {
		return "", err
	}
	r.align()
	if r.bit+n*8 > len(r.data)*8 {
		return "", fmt.Errorf("string overruns bitstream")
	}
	start := r.bit / 8
	out := string(r.data[start : start+n])
	r.bit += n * 8
	return out, nil
}

func opaqueBytes(p *gamedata.BindProperty) ([]byte, bool) {
	if p == nil || p.Opaque == nil || p.Opaque.HexPrefix == "" {
		return nil, false
	}
	raw, err := hex.DecodeString(p.Opaque.HexPrefix)
	if err != nil || len(raw) == 0 {
		return nil, false
	}
	// OpaqueData is explicitly a bounded prefix.  Only treat scalar values as
	// decodable when all payload bytes (rounded up for bitfields) are present.
	need := (p.Opaque.BitLength + 7) / 8
	if p.Opaque.BitLength > 0 && need > len(raw) {
		return nil, false
	}
	return raw, true
}

func decodeScalarByType(raw []byte, typ string) (any, error) {
	r := &bitReader{data: raw}
	switch typ {
	case "bool":
		v, err := r.readBits(1)
		return v != 0, err
	case "int":
		v, err := r.readBits(32)
		return int32(uint32(v)), err
	case "unsigned int":
		v, err := r.readBits(32)
		return uint32(v), err
	case "unsigned char":
		v, err := r.readBits(8)
		return uint8(v), err
	case "gid", "union gid":
		v, err := r.readBits(64)
		return v, err
	case "std::string":
		return r.readCompactString()
	}
	return nil, fmt.Errorf("unsupported inferred scalar type %q", typ)
}

type opaqueObject struct {
	TypeHash uint32
	TypeName string
	Fields   map[string]any
	RawCount int
}

type opaqueFrame struct {
	hash    uint32
	payload []byte
}

func parseOpaqueObject(raw []byte) (*opaqueObject, error) {
	r := &bitReader{data: raw}
	r.align()
	th, err := r.readBits(32)
	if err != nil {
		return nil, err
	}
	if th == 0 {
		return nil, nil
	}
	sz, err := r.readBits(32)
	if err != nil {
		return nil, err
	}
	if sz < 32 || sz > 16<<20 {
		return nil, fmt.Errorf("implausible nested object size %d", sz)
	}
	end := r.bit + int(sz) - 32
	if end > len(raw)*8 {
		return nil, fmt.Errorf("nested object truncated: end bit %d, have %d", end, len(raw)*8)
	}
	obj := &opaqueObject{TypeHash: uint32(th), TypeName: inferredClassNames[uint32(th)], Fields: map[string]any{}}
	for r.bit < end {
		st := r.bit
		r.align()
		frameBits64, err := r.readBits(32)
		if err != nil {
			return obj, err
		}
		frameBits := int(frameBits64)
		if frameBits < 64 || st+frameBits > end {
			return obj, fmt.Errorf("bad nested property frame %d bits at bit %d", frameBits, st)
		}
		hv, err := r.readBits(32)
		if err != nil {
			return obj, err
		}
		payloadStart := r.bit
		frameEnd := st + frameBits
		obj.RawCount++
		if hint, ok := inferredPropertyHints[uint32(hv)]; ok && payloadStart%8 == 0 {
			byteStart := payloadStart / 8
			byteEnd := (frameEnd + 7) / 8
			if byteEnd <= len(raw) {
				if v, derr := decodeScalarByType(raw[byteStart:byteEnd], hint.Type); derr == nil {
					obj.Fields[hint.Key] = v
				}
			}
		}
		r.bit = frameEnd
	}
	return obj, nil
}

// inferOpaqueField decodes a small, hash-corroborated scalar/object from an
// opaque frame.  It deliberately refuses incomplete prefixes.  Nested object
// values are flattened to their decoded field map so no unlabelled semantics
// are invented.
func inferOpaqueField(p *gamedata.BindProperty) (string, any, bool) {
	if p == nil || p.Opaque == nil {
		return "", nil, false
	}
	hint, ok := inferredPropertyHints[p.Hash]
	if !ok {
		return "", nil, false
	}
	raw, complete := opaqueBytes(p)
	if !complete {
		return "", nil, false
	}
	if hint.Type == "class SharedPointer<class TieredSpellGroupInfoData>" {
		obj, err := parseOpaqueObject(raw)
		if err != nil || obj == nil {
			return "", nil, false
		}
		return hint.Key, obj.Fields, true
	}
	v, err := decodeScalarByType(raw, hint.Type)
	if err != nil {
		return "", nil, false
	}
	return hint.Key, v, true
}

func hex32(v uint32) string {
	return fmt.Sprintf("0x%08x", v)
}

func hexCRC(v uint32) string {
	return fmt.Sprintf("%08x", v)
}
