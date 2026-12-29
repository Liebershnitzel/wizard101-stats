package gamedata

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"sort"
	"strings"
)

// KingsIsle object-property payloads commonly use a BINd container. The
// implementation below is a selective reader: it understands the frame layout
// and a curated schema subset, while preserving unknown properties as opaque
// frames instead of guessing or dropping them silently.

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

func (r *bitReader) readAlignedBits(n int) (uint64, error) {
	r.align()
	return r.readBits(n)
}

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
	if n > 64<<20 {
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
		return "", fmt.Errorf("string overruns bitstream (len %d at bit %d)", n, r.bit)
	}
	if n == 0 {
		return "", nil
	}
	start := r.bit / 8
	out := string(r.data[start : start+n])
	r.bit += n * 8
	return out, nil
}

// bindPropDef is the small amount of schema needed to decode a property. The
// serialized hash incorporates the exact C++ type spelling, which is why these
// strings intentionally look verbose.
type bindPropDef struct {
	Name    string
	Type    string
	Dynamic bool
}

func pd(name, typ string, dynamic ...bool) bindPropDef {
	return bindPropDef{Name: name, Type: typ, Dynamic: len(dynamic) != 0 && dynamic[0]}
}

const (
	sharedSpellEffect = "class SharedPointer<class SpellEffect>"
)

var bindPropDefs = func() map[uint32]bindPropDef {
	defs := []bindPropDef{
		// Common template/behavior fields observed on spell records.
		pd("m_templateID", "unsigned int"),
		pd("m_debugName", "std::string"),
		pd("m_displayKey", "std::string"),
		pd("m_adjective", "std::string"),
		pd("m_name", "std::string"),
		pd("m_description", "std::string"),
		pd("m_advancedDescription", "std::string"),
		pd("m_displayName", "std::string"),
		pd("m_spellBase", "std::string"),
		pd("m_effects", sharedSpellEffect, true),
		pd("m_sMagicSchoolName", "std::string"),
		pd("m_sTypeName", "std::string"),
		pd("m_trainingCost", "int"),
		pd("m_accuracy", "int"),
		pd("m_baseCost", "int"),
		pd("m_creditsCost", "int"),
		pd("m_pvpCurrencyCost", "int"),
		pd("m_pvpTourneyCurrencyCost", "int"),
		pd("m_boosterPackIcon", "std::string"),
		pd("m_validTargetSpells", "unsigned int", true),
		pd("m_PvP", "bool"),
		pd("m_PvE", "bool"),
		pd("m_noPvPEnchant", "bool"),
		pd("m_noPvEEnchant", "bool"),
		pd("m_battlegroundsOnly", "bool"),
		pd("m_Treasure", "bool"),
		pd("m_noDiscard", "bool"),
		pd("m_leavesPlayWhenCast", "bool"),
		pd("m_imageIndex", "int"),
		pd("m_imageName", "std::string"),
		pd("m_cloaked", "bool"),
		pd("m_casterInvisible", "bool"),
		pd("m_cloakedName", "std::string"),
		pd("m_adjectives", "std::string", true),
		pd("m_spellSourceType", "enum SpellTemplate::kSpellSourceType"),
		pd("m_displayIndex", "int"),
		pd("m_hiddenFromEffectsWindow", "bool"),
		pd("m_ignoreCharms", "bool"),
		pd("m_alwaysFizzle", "bool"),
		pd("m_spellCategory", "std::string"),
		pd("m_showPolymorphedName", "bool"),
		pd("m_secondarySchoolName", "std::string"),
		pd("m_spellFusion", "unsigned int"),
		pd("m_requiredSchoolName", "std::string"),
		pd("m_previousSpellName", "std::string"),
		pd("m_purchaseRequirements", "class RequirementList*"),
		pd("m_displayRequirements", "class RequirementList*"),
		pd("m_spellRank", "class SharedPointer<class SpellRank>"),
		pd("m_shardCost", "int"),
		pd("m_newShardCost", "int"),
		pd("m_nextTierSpells", "std::string", true),
		pd("m_retired", "bool"),

		// SpellFusionTemplate and SpellIngredient.
		pd("m_primaryIngredient", "class SpellIngredient*"),
		pd("m_secondaryIngredient", "class SpellIngredient*"),
		pd("m_quantity", "int"),
		pd("m_spellTemplate", "std::string"),
		pd("m_itemID", "union gid"),

		// Root spellement progression configuration containers.
		pd("m_tieredSpellGroupList", "class SharedPointer<class TieredSpellGroup>", true),
		pd("m_tieredSpellGroupInfoList", "class SharedPointer<class TieredSpellGroupInfo>", true),
		pd("m_adjectiveList", "std::string", true),
		pd("m_returnRate", "unsigned int"),
		pd("m_overrideStringNotEnoughShards", "std::string"),
		pd("m_crownsResetSubscribers", "unsigned int"),
		pd("m_goldResetSubscribers", "unsigned int"),
		pd("m_crownsResetNonSubscribers", "unsigned int"),
		pd("m_goldResetNonSubscribers", "unsigned int"),

		// SpellEffect fields. Enum values are serialized as human-readable
		// strings in current game archives.
		pd("m_effectType", "enum SpellEffect::kSpellEffects"),
		pd("m_effectParam", "int"),
		pd("m_disposition", "enum SpellEffect::kHangingDisposition"),
		pd("m_damageType", "unsigned int"),
		pd("m_sDamageType", "std::string"),
		pd("m_spellTemplateID", "unsigned int"),
		pd("m_enchantmentSpellTemplateID", "unsigned int"),
		pd("m_pipNum", "int"),
		pd("m_actNum", "int"),
		pd("m_act", "bool"),
		pd("m_effectTarget", "enum SpellEffect::kEffectTarget"),
		pd("m_numRounds", "int"),
		pd("m_paramPerRound", "int"),
		pd("m_healModifier", "float"),
		pd("m_cloaked", "bool"),
		pd("m_bypassProtection", "bool"),
		pd("m_armorPiercingParam", "int"),
		pd("m_chancePerTarget", "int"),
		pd("m_rank", "int"),
		pd("m_protected", "bool"),
		pd("m_converted", "bool"),
		pd("m_shadowPactCasterSC", "int"),

		// SpellRank cost fields are one-byte unsigned school pip counts.
		pd("m_spellRank", "unsigned char"),
		pd("m_balancePips", "unsigned char"),
		pd("m_deathPips", "unsigned char"),
		pd("m_firePips", "unsigned char"),
		pd("m_icePips", "unsigned char"),
		pd("m_lifePips", "unsigned char"),
		pd("m_mythPips", "unsigned char"),
		pd("m_stormPips", "unsigned char"),
		pd("m_shadowPips", "unsigned char"),
		pd("m_xPipSpell", "bool"),

		// RandomSpellEffect's nested pool.
		pd("m_effectList", sharedSpellEffect, true),
	}
	m := make(map[uint32]bindPropDef, len(defs))
	for _, d := range defs {
		m[propertyHash(d.Name, d.Type)] = d
	}
	// Compact string on ObjectTemplate pointing to GUI/NpcPortraits.
	m[0x8976bb77] = pd("portraitPath", "std::string")
	return m
}()

var bindClassNames = map[uint32]string{
	classHash("SpellTemplate"):            "SpellTemplate",
	classHash("TieredSpellTemplate"):      "TieredSpellTemplate",
	classHash("SpellEffect"):              "SpellEffect",
	classHash("RandomSpellEffect"):        "RandomSpellEffect",
	classHash("SpellRank"):                "SpellRank",
	classHash("SpellFusionTemplate"):      "SpellFusionTemplate",
	classHash("SpellIngredient"):          "SpellIngredient",
	classHash("TieredSpellConfig"):        "TieredSpellConfig",
	classHash("TieredSpellGroup"):         "TieredSpellGroup",
	classHash("TieredSpellGroupInfoList"): "TieredSpellGroupInfoList",
	classHash("TieredSpellGroupInfo"):     "TieredSpellGroupInfo",
	classHash("TieredSpellRetired"):       "TieredSpellRetired",
}

// BindDocument is a parsed BINd object graph.
type BindDocument struct {
	Flags        uint32      `json:"flags"`
	Root         *BindObject `json:"root"`
	TrailingBits int         `json:"trailing_bits,omitempty"`
}

// BindObject is one typed object frame.
type BindObject struct {
	TypeHash   uint32          `json:"type_hash"`
	TypeName   string          `json:"type_name,omitempty"`
	SizeBits   uint32          `json:"size_bits"`
	Properties []*BindProperty `json:"properties"`
}

// BindProperty is one size-prefixed member frame.
type BindProperty struct {
	Hash     uint32      `json:"hash"`
	SizeBits uint32      `json:"size_bits"`
	Name     string      `json:"name,omitempty"`
	Type     string      `json:"type,omitempty"`
	Dynamic  bool        `json:"dynamic,omitempty"`
	Value    interface{} `json:"value,omitempty"`
	Opaque   *OpaqueData `json:"opaque,omitempty"`
	Error    string      `json:"error,omitempty"`
}

// OpaqueData retains bounded diagnostics for unknown or undecoded frames.
type OpaqueData struct {
	BitLength int      `json:"bit_length"`
	HexPrefix string   `json:"hex_prefix,omitempty"`
	Strings   []string `json:"strings,omitempty"`
}

// IsBind reports whether data begins with the BINd magic.
func IsBind(data []byte) bool {
	return len(data) >= 8 && string(data[:4]) == "BINd"
}

// ParseBind parses a BINd object graph. Unknown object classes are still
// frame-walked, and unknown members remain available as opaque frames.
func ParseBind(data []byte) (*BindDocument, error) {
	if !IsBind(data) {
		return nil, fmt.Errorf("not a BINd payload")
	}
	r := &bitReader{data: data, bit: 64}
	doc := &BindDocument{Flags: binary.LittleEndian.Uint32(data[4:8])}
	root, err := decodeBindObject(r, 0)
	if err != nil {
		return nil, err
	}
	doc.Root = root
	doc.TrailingBits = len(data)*8 - r.bit
	return doc, nil
}

func decodeBindObject(r *bitReader, depth int) (*BindObject, error) {
	if depth > 24 {
		return nil, fmt.Errorf("object graph exceeds depth limit")
	}
	r.align()
	typeHash64, err := r.readBits(32)
	if err != nil {
		return nil, err
	}
	typeHash := uint32(typeHash64)
	if typeHash == 0 {
		return nil, nil
	}
	size64, err := r.readBits(32)
	if err != nil {
		return nil, err
	}
	totalBits := uint32(size64)
	if totalBits < 32 || totalBits > 256<<20 {
		return nil, fmt.Errorf("object %#x: implausible size %d bits", typeHash, totalBits)
	}
	end := r.bit + int(totalBits) - 32
	if end > len(r.data)*8 {
		return nil, fmt.Errorf("object %#x overruns bitstream", typeHash)
	}
	obj := &BindObject{TypeHash: typeHash, TypeName: bindClassNames[typeHash], SizeBits: totalBits}
	for r.bit < end {
		st := r.bit
		sizev, err := r.readAlignedBits(32)
		if err != nil {
			return obj, err
		}
		frameBits := uint32(sizev)
		if frameBits < 64 || st+int(frameBits) > end {
			return obj, fmt.Errorf("object %#x: bad property frame %d bits at bit %d", typeHash, frameBits, st)
		}
		hv, err := r.readBits(32)
		if err != nil {
			return obj, err
		}
		h := uint32(hv)
		payloadStart := r.bit
		frameEnd := st + int(frameBits)
		prop := &BindProperty{Hash: h, SizeBits: frameBits}
		if def, ok := bindPropDefs[h]; ok {
			prop.Name, prop.Type, prop.Dynamic = def.Name, def.Type, def.Dynamic
			v, derr := decodeBindValue(r, def, depth)
			if derr != nil {
				prop.Error = derr.Error()
				prop.Opaque = opaqueSlice(r.data, payloadStart, frameEnd)
			} else {
				prop.Value = v
			}
		} else {
			prop.Opaque = opaqueSlice(r.data, payloadStart, frameEnd)
		}
		// The frame size is authoritative. If a guessed scalar type is slightly
		// wrong this prevents one bad decode from desynchronizing the object.
		r.bit = frameEnd
		obj.Properties = append(obj.Properties, prop)
	}
	if r.bit != end {
		return obj, fmt.Errorf("object %#x ended at bit %d, expected %d", typeHash, r.bit, end)
	}
	return obj, nil
}

func decodeBindValue(r *bitReader, def bindPropDef, depth int) (interface{}, error) {
	if def.Dynamic {
		n, err := r.readCompactLen()
		if err != nil {
			return nil, err
		}
		if n > 100000 {
			return nil, fmt.Errorf("%s: implausible element count %d", def.Name, n)
		}
		out := make([]interface{}, 0, n)
		for i := 0; i < n; i++ {
			v, err := decodeBindScalar(r, def.Type, depth)
			if err != nil {
				return nil, fmt.Errorf("%s[%d]: %w", def.Name, i, err)
			}
			out = append(out, v)
		}
		return out, nil
	}
	return decodeBindScalar(r, def.Type, depth)
}

func decodeBindScalar(r *bitReader, typ string, depth int) (interface{}, error) {
	switch typ {
	case "bool":
		v, err := r.readBits(1)
		return v != 0, err
	case "int":
		v, err := r.readAlignedBits(32)
		return int32(uint32(v)), err
	case "unsigned int":
		v, err := r.readAlignedBits(32)
		return uint32(v), err
	case "unsigned char":
		v, err := r.readAlignedBits(8)
		return uint8(v), err
	case "gid", "union gid":
		v, err := r.readAlignedBits(64)
		return v, err
	case "float":
		v, err := r.readAlignedBits(32)
		return math.Float32frombits(uint32(v)), err
	case "std::string":
		return r.readCompactString()
	}
	if strings.HasPrefix(typ, "enum ") {
		// Current KIWAD BINd files use human-readable enum strings. Keeping the
		// string form is also more useful for downstream filtering than an
		// unstable integer ordinal.
		return r.readCompactString()
	}
	if strings.HasPrefix(typ, "class ") || strings.HasPrefix(typ, "struct ") {
		return decodeBindObject(r, depth+1)
	}
	return nil, fmt.Errorf("unsupported type %q", typ)
}

func opaqueSlice(data []byte, startBit, endBit int) *OpaqueData {
	if endBit < startBit {
		endBit = startBit
	}
	bitLen := endBit - startBit
	out := &OpaqueData{BitLength: bitLen}
	if startBit%8 == 0 && bitLen > 0 {
		start := startBit / 8
		end := (endBit + 7) / 8
		if end > len(data) {
			end = len(data)
		}
		if start < end {
			raw := data[start:end]
			const maxHex = 96
			if len(raw) > maxHex {
				raw = raw[:maxHex]
			}
			out.HexPrefix = hex.EncodeToString(raw)
			out.Strings = asciiRuns(data[start:end], 4, 8)
		}
	}
	return out
}

func asciiRuns(data []byte, minLen, maxCount int) []string {
	var out []string
	start := -1
	flush := func(end int) {
		if start >= 0 && end-start >= minLen && len(out) < maxCount {
			out = append(out, string(data[start:end]))
		}
		start = -1
	}
	for i, c := range data {
		if c >= 32 && c < 127 {
			if start < 0 {
				start = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(data))
	return out
}

// PropertyMap indexes decoded named properties for convenient consumers.
func (o *BindObject) PropertyMap() map[string]*BindProperty {
	m := make(map[string]*BindProperty, len(o.Properties))
	for _, p := range o.Properties {
		if p.Name != "" {
			m[p.Name] = p
		}
	}
	return m
}

// UnknownPropertyHashes returns sorted unknown hashes for diagnostics.
func (o *BindObject) UnknownPropertyHashes() []uint32 {
	var out []uint32
	for _, p := range o.Properties {
		if p.Name == "" {
			out = append(out, p.Hash)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
