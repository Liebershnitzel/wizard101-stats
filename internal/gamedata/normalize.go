package gamedata

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"
)

// NormalizedRecord is the stable, archive-independent representation emitted
// by datamine export. BINd object frames are retained verbatim (with decoded
// schema-aware values where known), while SpellSummary provides convenient
// access to high-value combat fields.
type NormalizedRecord struct {
	Path     string         `json:"path"`
	Encoding string         `json:"encoding"`
	Size     uint32         `json:"size"`
	CRC32    uint32         `json:"crc32"`
	XML      *XMLNode       `json:"xml,omitempty"`
	Object   *BindObject    `json:"object,omitempty"`
	Spell    *SpellSummary  `json:"spell,omitempty"`
	Fusion   *FusionSummary `json:"fusion,omitempty"`
	Flags    uint32         `json:"flags,omitempty"`
	Warning  string         `json:"warning,omitempty"`
}

// XMLNode is a compact lossless-enough tree for textual XML records.
type XMLNode struct {
	Name     string            `json:"name"`
	Attrs    map[string]string `json:"attrs,omitempty"`
	Text     string            `json:"text,omitempty"`
	Children []*XMLNode        `json:"children,omitempty"`
}

// NormalizeMember detects textual XML vs BINd independently of the misleading
// .xml member extension used by KIWAD.
func NormalizeMember(e Entry, data []byte) (*NormalizedRecord, error) {
	rec := &NormalizedRecord{Path: e.Name, Size: e.Size, CRC32: e.CRC32}
	if IsBind(data) {
		rec.Encoding = "bind-object-property"
		doc, err := ParseBind(data)
		if err != nil {
			return rec, fmt.Errorf("parse BINd: %w", err)
		}
		rec.Flags = doc.Flags
		rec.Object = doc.Root
		if doc.Root != nil {
			switch doc.Root.TypeName {
			case "SpellTemplate", "TieredSpellTemplate":
				rec.Spell = SummarizeSpell(doc.Root)
			case "SpellFusionTemplate":
				rec.Fusion = SummarizeFusion(doc.Root)
			}
		}
		return rec, nil
	}
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if bytes.HasPrefix(trimmed, []byte("<")) {
		rec.Encoding = "xml-text"
		root, err := ParseXMLTree(data)
		if err != nil {
			return rec, fmt.Errorf("parse XML: %w", err)
		}
		rec.XML = root
		return rec, nil
	}
	rec.Encoding = "opaque-binary"
	rec.Warning = "member is neither BINd nor textual XML"
	return rec, nil
}

// ParseXMLTree parses textual XML into a small generic tree.
func ParseXMLTree(data []byte) (*XMLNode, error) {
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []*XMLNode
	var root *XMLNode
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &XMLNode{Name: t.Name.Local}
			if len(t.Attr) != 0 {
				n.Attrs = make(map[string]string, len(t.Attr))
				for _, a := range t.Attr {
					n.Attrs[a.Name.Local] = a.Value
				}
			}
			if len(stack) != 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else if root == nil {
				root = n
			}
			stack = append(stack, n)
		case xml.CharData:
			if len(stack) != 0 {
				stack[len(stack)-1].Text += string(t)
			}
		case xml.EndElement:
			if len(stack) != 0 {
				n := stack[len(stack)-1]
				n.Text = strings.TrimSpace(n.Text)
				stack = stack[:len(stack)-1]
			}
		}
	}
	if root == nil {
		return nil, fmt.Errorf("no root element")
	}
	return root, nil
}

// SpellSummary is a curated projection of SpellTemplate/TieredSpellTemplate.
// Values intentionally use game terminology so downstream consumers do not
// need to know C++ member names.
type SpellSummary struct {
	TemplateClass  string           `json:"template_class"`
	Name           string           `json:"name"`
	Description    string           `json:"description,omitempty"`
	DisplayName    string           `json:"display_name,omitempty"`
	SpellBase      string           `json:"spell_base,omitempty"`
	School         string           `json:"school,omitempty"`
	TypeName       string           `json:"type_name,omitempty"`
	Accuracy       int32            `json:"accuracy,omitempty"`
	TrainingCost   int32            `json:"training_cost,omitempty"`
	BaseCost       int32            `json:"base_cost,omitempty"`
	Cost           *SpellCost       `json:"cost,omitempty"`
	ImageIndex     int32            `json:"image_index,omitempty"`
	ImageName      string           `json:"image_name,omitempty"`
	PvP            bool             `json:"pvp"`
	PvE            bool             `json:"pve"`
	Treasure       bool             `json:"treasure"`
	NoDiscard      bool             `json:"no_discard"`
	ShardCost      int32            `json:"shard_cost,omitempty"`
	NewShardCost   int32            `json:"new_shard_cost,omitempty"`
	Retired        bool             `json:"retired"`
	NextTierSpells []string         `json:"next_tier_spells,omitempty"`
	Effects        []*EffectSummary `json:"effects,omitempty"`
	UnknownHashes  []string         `json:"unknown_property_hashes,omitempty"`
}

// FusionSummary is a curated projection of SpellFusionTemplate.
type FusionSummary struct {
	TemplateID          uint32                   `json:"template_id"`
	DebugName           string                   `json:"debug_name"`
	DisplayKey          string                   `json:"display_key,omitempty"`
	PrimaryIngredient   *FusionIngredientSummary `json:"primary_ingredient,omitempty"`
	SecondaryIngredient *FusionIngredientSummary `json:"secondary_ingredient,omitempty"`
}

// FusionIngredientSummary describes one spell fusion input. Most Wizard101
// fusions identify input cards by adjective rather than a hard template ID.
type FusionIngredientSummary struct {
	Adjective     string `json:"adjective,omitempty"`
	SpellTemplate string `json:"spell_template,omitempty"`
	Quantity      int32  `json:"quantity,omitempty"`
	ItemID        uint64 `json:"item_id,omitempty"`
}

// SpellCost is the modern school-pip cost carried by a SpellRank object.
// Regular is the ordinary pip count; school-specific fields are additional
// or replacement costs used by newer spells.
type SpellCost struct {
	Regular   int32 `json:"regular_pips"`
	Balance   int32 `json:"balance_pips,omitempty"`
	Death     int32 `json:"death_pips,omitempty"`
	Fire      int32 `json:"fire_pips,omitempty"`
	Ice       int32 `json:"ice_pips,omitempty"`
	Life      int32 `json:"life_pips,omitempty"`
	Myth      int32 `json:"myth_pips,omitempty"`
	Storm     int32 `json:"storm_pips,omitempty"`
	Shadow    int32 `json:"shadow_pips,omitempty"`
	XPipSpell bool  `json:"x_pip_spell"`
}

// EffectSummary is a recursive, schema-aware projection of SpellEffect and
// RandomSpellEffect. Nested random alternatives appear in Effects.
type EffectSummary struct {
	ObjectClass      string           `json:"object_class"`
	EffectType       string           `json:"effect_type,omitempty"`
	Param            int32            `json:"param,omitempty"`
	Disposition      string           `json:"disposition,omitempty"`
	Target           string           `json:"target,omitempty"`
	DamageSchool     string           `json:"damage_school,omitempty"`
	DamageType       uint32           `json:"damage_type,omitempty"`
	SpellTemplateID  uint32           `json:"spell_template_id,omitempty"`
	EnchantmentID    uint32           `json:"enchantment_template_id,omitempty"`
	PipNum           int32            `json:"pip_num,omitempty"`
	ActNum           int32            `json:"act_num,omitempty"`
	NumRounds        int32            `json:"num_rounds,omitempty"`
	ParamPerRound    int32            `json:"param_per_round,omitempty"`
	HealModifier     float32          `json:"heal_modifier,omitempty"`
	ArmorPiercing    int32            `json:"armor_piercing_param,omitempty"`
	ChancePerTarget  int32            `json:"chance_per_target,omitempty"`
	Rank             int32            `json:"rank,omitempty"`
	ShadowPactCaster int32            `json:"shadow_pact_caster_sc,omitempty"`
	Flags            map[string]bool  `json:"flags,omitempty"`
	Effects          []*EffectSummary `json:"effects,omitempty"`
}

// SummarizeSpell projects a decoded spell object into stable names.
func SummarizeSpell(root *BindObject) *SpellSummary {
	if root == nil {
		return nil
	}
	pm := root.PropertyMap()
	s := &SpellSummary{
		TemplateClass:  root.TypeName,
		Name:           strProp(pm, "m_name"),
		Description:    strProp(pm, "m_description"),
		DisplayName:    strProp(pm, "m_displayName"),
		SpellBase:      strProp(pm, "m_spellBase"),
		School:         strProp(pm, "m_sMagicSchoolName"),
		TypeName:       strProp(pm, "m_sTypeName"),
		Accuracy:       intProp(pm, "m_accuracy"),
		TrainingCost:   intProp(pm, "m_trainingCost"),
		BaseCost:       intProp(pm, "m_baseCost"),
		ImageIndex:     intProp(pm, "m_imageIndex"),
		ImageName:      strProp(pm, "m_imageName"),
		PvP:            boolProp(pm, "m_PvP"),
		PvE:            boolProp(pm, "m_PvE"),
		Treasure:       boolProp(pm, "m_Treasure"),
		NoDiscard:      boolProp(pm, "m_noDiscard"),
		ShardCost:      intProp(pm, "m_shardCost"),
		NewShardCost:   intProp(pm, "m_newShardCost"),
		Retired:        boolProp(pm, "m_retired"),
		NextTierSpells: stringListProp(pm, "m_nextTierSpells"),
	}
	if p := pm["m_spellRank"]; p != nil {
		s.Cost = summarizeSpellCost(p.Value)
	}
	if p := pm["m_effects"]; p != nil {
		s.Effects = summarizeEffectList(p.Value)
	}
	for _, h := range root.UnknownPropertyHashes() {
		s.UnknownHashes = append(s.UnknownHashes, fmt.Sprintf("0x%08x", h))
	}
	return s
}

// SummarizeFusion projects a decoded fusion recipe into stable names.
func SummarizeFusion(root *BindObject) *FusionSummary {
	if root == nil {
		return nil
	}
	pm := root.PropertyMap()
	return &FusionSummary{
		TemplateID:          uintProp(pm, "m_templateID"),
		DebugName:           strProp(pm, "m_debugName"),
		DisplayKey:          strProp(pm, "m_displayKey"),
		PrimaryIngredient:   summarizeIngredient(pm["m_primaryIngredient"]),
		SecondaryIngredient: summarizeIngredient(pm["m_secondaryIngredient"]),
	}
}

func summarizeIngredient(p *BindProperty) *FusionIngredientSummary {
	if p == nil {
		return nil
	}
	obj, ok := p.Value.(*BindObject)
	if !ok || obj == nil {
		return nil
	}
	pm := obj.PropertyMap()
	var itemID uint64
	if q := pm["m_itemID"]; q != nil {
		if v, ok := q.Value.(uint64); ok {
			itemID = v
		}
	}
	return &FusionIngredientSummary{
		Adjective:     strProp(pm, "m_adjective"),
		SpellTemplate: strProp(pm, "m_spellTemplate"),
		Quantity:      intProp(pm, "m_quantity"),
		ItemID:        itemID,
	}
}

func summarizeSpellCost(v interface{}) *SpellCost {
	obj, ok := v.(*BindObject)
	if !ok || obj == nil {
		return nil
	}
	pm := obj.PropertyMap()
	return &SpellCost{
		Regular:   intProp(pm, "m_spellRank"),
		Balance:   intProp(pm, "m_balancePips"),
		Death:     intProp(pm, "m_deathPips"),
		Fire:      intProp(pm, "m_firePips"),
		Ice:       intProp(pm, "m_icePips"),
		Life:      intProp(pm, "m_lifePips"),
		Myth:      intProp(pm, "m_mythPips"),
		Storm:     intProp(pm, "m_stormPips"),
		Shadow:    intProp(pm, "m_shadowPips"),
		XPipSpell: boolProp(pm, "m_xPipSpell"),
	}
}

func summarizeEffectList(v interface{}) []*EffectSummary {
	items, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]*EffectSummary, 0, len(items))
	for _, item := range items {
		if obj, ok := item.(*BindObject); ok && obj != nil {
			out = append(out, SummarizeEffect(obj))
		}
	}
	return out
}

// SummarizeEffect projects one SpellEffect-like object recursively.
func SummarizeEffect(obj *BindObject) *EffectSummary {
	if obj == nil {
		return nil
	}
	pm := obj.PropertyMap()
	e := &EffectSummary{
		ObjectClass:      obj.TypeName,
		EffectType:       strProp(pm, "m_effectType"),
		Param:            intProp(pm, "m_effectParam"),
		Disposition:      strProp(pm, "m_disposition"),
		Target:           strProp(pm, "m_effectTarget"),
		DamageSchool:     strProp(pm, "m_sDamageType"),
		DamageType:       uintProp(pm, "m_damageType"),
		SpellTemplateID:  uintProp(pm, "m_spellTemplateID"),
		EnchantmentID:    uintProp(pm, "m_enchantmentSpellTemplateID"),
		PipNum:           intProp(pm, "m_pipNum"),
		ActNum:           intProp(pm, "m_actNum"),
		NumRounds:        intProp(pm, "m_numRounds"),
		ParamPerRound:    intProp(pm, "m_paramPerRound"),
		HealModifier:     floatProp(pm, "m_healModifier"),
		ArmorPiercing:    intProp(pm, "m_armorPiercingParam"),
		ChancePerTarget:  intProp(pm, "m_chancePerTarget"),
		Rank:             intProp(pm, "m_rank"),
		ShadowPactCaster: intProp(pm, "m_shadowPactCasterSC"),
	}
	flags := map[string]bool{}
	for _, n := range []string{"m_act", "m_cloaked", "m_bypassProtection", "m_protected", "m_converted"} {
		if boolProp(pm, n) {
			flags[strings.TrimPrefix(n, "m_")] = true
		}
	}
	if len(flags) != 0 {
		e.Flags = flags
	}
	if p := pm["m_effectList"]; p != nil {
		e.Effects = summarizeEffectList(p.Value)
	}
	return e
}

func strProp(pm map[string]*BindProperty, name string) string {
	if p := pm[name]; p != nil {
		if s, ok := p.Value.(string); ok {
			return s
		}
	}
	return ""
}

func boolProp(pm map[string]*BindProperty, name string) bool {
	if p := pm[name]; p != nil {
		if v, ok := p.Value.(bool); ok {
			return v
		}
	}
	return false
}

func stringListProp(pm map[string]*BindProperty, name string) []string {
	p := pm[name]
	if p == nil {
		return nil
	}
	items, ok := p.Value.([]interface{})
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func intProp(pm map[string]*BindProperty, name string) int32 {
	if p := pm[name]; p != nil {
		switch v := p.Value.(type) {
		case int32:
			return v
		case int:
			return int32(v)
		case uint32:
			return int32(v)
		case uint8:
			return int32(v)
		}
	}
	return 0
}

func uintProp(pm map[string]*BindProperty, name string) uint32 {
	if p := pm[name]; p != nil {
		switch v := p.Value.(type) {
		case uint32:
			return v
		case int32:
			return uint32(v)
		}
	}
	return 0
}

func floatProp(pm map[string]*BindProperty, name string) float32 {
	if p := pm[name]; p != nil {
		if v, ok := p.Value.(float32); ok {
			return v
		}
	}
	return 0
}
