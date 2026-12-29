package combatdb

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"wizoracle/internal/gamedata"
)

type memberKind string

const (
	memberSpell        memberKind = "spell"
	memberFusion       memberKind = "fusion"
	memberTieredConfig memberKind = "tiered_config"
	memberDuelModifier memberKind = "duel_modifier"
	memberCreature     memberKind = "creature"
)

var (
	camelMobToken = regexp.MustCompile(`Mob(?:s\b|[0-9_\- ]|$)`)
	lowerMobToken = regexp.MustCompile(`(^|[^a-z0-9])mobs?([^a-z0-9]|$)`)
	tierNameRE    = regexp.MustCompile(` - T([0-9]+)(?: - ([A-Za-z0-9]+))?$`)
)

func mobishName(name string) bool {
	if camelMobToken.MatchString(name) {
		return true
	}
	return lowerMobToken.MatchString(strings.ToLower(name))
}

// classifyMember is deliberately conservative.  In particular, the creature
// bucket is an identifier/evidence bucket, not a claim that every root object
// template is a combat mob.
func classifyMember(name string) (memberKind, bool) {
	name = strings.ReplaceAll(name, "\\", "/")
	lower := strings.ToLower(name)
	base := strings.ToLower(path.Base(name))
	if !strings.HasSuffix(lower, ".xml") {
		return "", false
	}
	switch {
	case strings.HasPrefix(name, "Spells/"):
		return memberSpell, true
	case strings.HasPrefix(name, "SpellFusions/"):
		return memberFusion, true
	case !strings.Contains(name, "/") && strings.HasPrefix(base, "tieredspells"):
		return memberTieredConfig, true
	case strings.HasPrefix(name, "DuelModifiers/"):
		return memberDuelModifier, true
	case strings.HasPrefix(name, "ObjectData/Battlegrounds/") && mobishName(name):
		return memberCreature, true
	case strings.HasPrefix(name, "ObjectData/") && mobishName(name):
		return memberCreature, true
	case !strings.Contains(name, "/") && strings.HasSuffix(lower, "template.xml"):
		return memberCreature, true
	}
	return "", false
}

func selectMembers(a *gamedata.Archive, limit int) []gamedata.Entry {
	var out []gamedata.Entry
	for _, e := range a.Entries {
		if _, ok := classifyMember(e.Name); ok {
			out = append(out, e)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out
}

func extractMember(a *gamedata.Archive, e gamedata.Entry, kind memberKind) ([]*Artifact, error) {
	data, err := a.ReadEntry(e)
	if err != nil {
		return nil, err
	}
	if !gamedata.IsBind(data) {
		return []*Artifact{unsupportedArtifact(e, kind, data, nonBindEncoding(data), "member is not a BINd object-property payload")}, nil
	}
	doc, err := gamedata.ParseBind(data)
	if err != nil {
		return nil, fmt.Errorf("parse BINd: %w", err)
	}
	if doc == nil || doc.Root == nil {
		return []*Artifact{unsupportedArtifact(e, kind, data, "bind-object-property", "BINd document has a null root object")}, nil
	}
	switch kind {
	case memberSpell:
		return []*Artifact{{Kind: ArtifactSpell, Spell: normalizeSpell(e, doc.Root)}}, nil
	case memberFusion:
		return []*Artifact{{Kind: ArtifactFusion, Fusion: normalizeFusion(e, doc.Root)}}, nil
	case memberTieredConfig:
		return normalizeTieredConfig(e, doc.Root), nil
	case memberDuelModifier:
		return []*Artifact{{Kind: ArtifactDuelModifier, DuelModifier: normalizeDuelModifier(e, doc.Root)}}, nil
	case memberCreature:
		return []*Artifact{{Kind: ArtifactCreature, Creature: normalizeCreature(e, doc.Root)}}, nil
	}
	return nil, fmt.Errorf("unhandled member kind %q", kind)
}

func nonBindEncoding(data []byte) string {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if bytes.HasPrefix(trimmed, []byte("<")) {
		return "xml-text"
	}
	return "opaque-binary"
}

func unsupportedArtifact(e gamedata.Entry, kind memberKind, data []byte, encoding, reason string) *Artifact {
	sum := sha256.Sum256(data)
	rec := &UnsupportedRecord{
		ID:            e.Name,
		ExpectedKind:  string(kind),
		Reason:        reason,
		PayloadSHA256: hex.EncodeToString(sum[:]),
		Source:        sourceRef(e, encoding, nil),
	}
	if encoding == "xml-text" {
		if root, err := gamedata.ParseXMLTree(data); err == nil && root != nil {
			rec.XMLRoot = root.Name
		}
	}
	return &Artifact{Kind: ArtifactUnsupported, Unsupported: rec}
}

func nestedSource(base SourceRef, obj *gamedata.BindObject) SourceRef {
	if obj != nil {
		name, inferred := objectClassName(obj)
		base.ObjectClass = name
		base.ObjectClassHash = hex32(obj.TypeHash)
		base.ObjectClassInferred = inferred
	}
	return base
}

func normalizeSpell(e gamedata.Entry, root *gamedata.BindObject) *Spell {
	pm := root.PropertyMap()
	class, _ := objectClassName(root)
	sp := &Spell{
		TemplateID:             uintProp(pm, "m_templateID"),
		Name:                   strProp(pm, "m_name"),
		DisplayKey:             strProp(pm, "m_displayName"),
		DescriptionKey:         strProp(pm, "m_description"),
		AdvancedDescriptionKey: strProp(pm, "m_advancedDescription"),
		BaseName:               strProp(pm, "m_spellBase"),
		TemplateClass:          class,
		School:                 strProp(pm, "m_sMagicSchoolName"),
		SecondarySchool:        strProp(pm, "m_secondarySchoolName"),
		RequiredSchool:         strProp(pm, "m_requiredSchoolName"),
		TypeName:               strProp(pm, "m_sTypeName"),
		Accuracy:               intProp(pm, "m_accuracy"),
		Adjectives:             stringListProp(pm, "m_adjectives"),
		ValidTargetSpellIDs:    uintListProp(pm, "m_validTargetSpells"),
		SpellCategory:          strProp(pm, "m_spellCategory"),
		SpellSourceType:        strProp(pm, "m_spellSourceType"),
		TrainingCost:           intProp(pm, "m_trainingCost"),
		BaseCost:               intProp(pm, "m_baseCost"),
		ShardCost:              intProp(pm, "m_shardCost"),
		NewShardCost:           intProp(pm, "m_newShardCost"),
		ImageIndex:             intProp(pm, "m_imageIndex"),
		ImageName:              strProp(pm, "m_imageName"),
		PreviousSpellName:      strProp(pm, "m_previousSpellName"),
		NextTierSpells:         stringListProp(pm, "m_nextTierSpells"),
		FusionTemplateID:       uintProp(pm, "m_spellFusion"),
		Inferred:               inferredFields(root),
		Source:                 sourceRef(e, "bind-object-property", root),
	}
	if sp.Name == "" {
		sp.Name = strings.TrimSuffix(path.Base(e.Name), path.Ext(e.Name))
	}
	if sp.TemplateID == 0 && sp.Name != "" {
		sp.TemplateID = StringID(sp.Name)
	}
	sp.Collections = spellCollections(e.Name, sp)
	sp.Tier = parseTierInfo(sp.Name)

	for _, x := range []struct{ jsonName, member string }{
		{"pvp", "m_PvP"},
		{"pve", "m_PvE"},
		{"no_pvp_enchant", "m_noPvPEnchant"},
		{"no_pve_enchant", "m_noPvEEnchant"},
		{"battlegrounds_only", "m_battlegroundsOnly"},
		{"treasure", "m_Treasure"},
		{"no_discard", "m_noDiscard"},
		{"leaves_play_when_cast", "m_leavesPlayWhenCast"},
		{"cloaked", "m_cloaked"},
		{"caster_invisible", "m_casterInvisible"},
		{"hidden_from_effects_window", "m_hiddenFromEffectsWindow"},
		{"ignore_charms", "m_ignoreCharms"},
		{"always_fizzle", "m_alwaysFizzle"},
		{"show_polymorphed_name", "m_showPolymorphedName"},
		{"retired", "m_retired"},
	} {
		sp.Flags = appendFlag(sp.Flags, x.jsonName, boolProp(pm, x.member))
	}

	sp.UnknownFields = unknownFields(root, "spell")
	if p := pm["m_spellRank"]; p != nil {
		if costObj, ok := p.Value.(*gamedata.BindObject); ok && costObj != nil {
			cm := costObj.PropertyMap()
			cost := &PipCost{
				RegularPips: intProp(cm, "m_spellRank"),
				XPip:        boolProp(cm, "m_xPipSpell"),
			}
			schools := map[string]int32{}
			for _, x := range []struct{ key, member string }{
				{"balance", "m_balancePips"},
				{"death", "m_deathPips"},
				{"fire", "m_firePips"},
				{"ice", "m_icePips"},
				{"life", "m_lifePips"},
				{"myth", "m_mythPips"},
				{"storm", "m_stormPips"},
				{"shadow", "m_shadowPips"},
			} {
				if v := intProp(cm, x.member); v != 0 {
					schools[x.key] = v
				}
			}
			if len(schools) != 0 {
				cost.SchoolPips = schools
			}
			sp.Cost = cost
			sp.UnknownFields = append(sp.UnknownFields, unknownFields(costObj, "cost")...)
		}
	}
	if p := pm["m_effects"]; p != nil {
		sp.Effects = normalizeEffectList(p.Value)
	}
	xpip := sp.Cost != nil && sp.Cost.XPip
	sp.Damage = analyzeDamage(sp.Effects, xpip)
	return sp
}

func spellCollections(name string, sp *Spell) []string {
	lower := strings.ToLower(name)
	var out []string
	add := func(v bool, s string) {
		if v {
			out = append(out, s)
		}
	}
	add(strings.HasPrefix(name, "Spells/Tiered Spells/"), "tiered_spells")
	add(strings.HasPrefix(name, "Spells/Fusion Spells/"), "fusion_spells")
	add(strings.HasPrefix(name, "Spells/TreasureCards/"), "treasure_cards")
	add(strings.HasPrefix(name, "Spells/Fight Specific/"), "fight_specific")
	add(strings.HasPrefix(name, "Spells/CastleMagic/"), "castle_magic")
	add(strings.HasPrefix(name, "Spells/Gardening Spells/"), "gardening")
	add(mobishName(name), "mob_named")
	add(strings.Contains(lower, "test"), "test_or_debug_path")
	add(strings.EqualFold(sp.TypeName, "Enchantment"), "enchantment_type")
	add(sp.FusionTemplateID != 0, "fusion_linked")
	sort.Strings(out)
	return out
}

func parseTierInfo(name string) *TierInfo {
	m := tierNameRE.FindStringSubmatch(name)
	if m == nil {
		return nil
	}
	var n int
	_, _ = fmt.Sscanf(m[1], "%d", &n)
	return &TierInfo{Number: n, Variant: m[2], NameInferred: true}
}

func normalizeFusion(e gamedata.Entry, root *gamedata.BindObject) *Fusion {
	pm := root.PropertyMap()
	f := &Fusion{
		TemplateID:          uintProp(pm, "m_templateID"),
		DebugName:           strProp(pm, "m_debugName"),
		DisplayKey:          strProp(pm, "m_displayKey"),
		PrimaryIngredient:   normalizeFusionIngredient(pm["m_primaryIngredient"], "primary"),
		SecondaryIngredient: normalizeFusionIngredient(pm["m_secondaryIngredient"], "secondary"),
		ResultMatch:         "unmatched",
		UnknownFields:       unknownFields(root, "fusion"),
		Source:              sourceRef(e, "bind-object-property", root),
	}
	if f.DebugName == "" {
		f.DebugName = strings.TrimSuffix(path.Base(e.Name), path.Ext(e.Name))
	}
	return f
}

func normalizeFusionIngredient(p *gamedata.BindProperty, scope string) *FusionIngredient {
	if p == nil {
		return nil
	}
	obj, ok := p.Value.(*gamedata.BindObject)
	if !ok || obj == nil {
		return nil
	}
	pm := obj.PropertyMap()
	return &FusionIngredient{
		Adjective:     strProp(pm, "m_adjective"),
		SpellTemplate: strProp(pm, "m_spellTemplate"),
		Quantity:      intProp(pm, "m_quantity"),
		ItemID:        uint64Prop(pm, "m_itemID"),
		UnknownFields: unknownFields(obj, scope),
	}
}

func normalizeTieredConfig(e gamedata.Entry, root *gamedata.BindObject) []*Artifact {
	pm := root.PropertyMap()
	baseSource := sourceRef(e, "bind-object-property", root)
	var out []*Artifact
	if p := pm["m_tieredSpellGroupList"]; p != nil {
		if items, ok := p.Value.([]interface{}); ok {
			for i, item := range items {
				obj, ok := item.(*gamedata.BindObject)
				if !ok || obj == nil {
					continue
				}
				om := obj.PropertyMap()
				inf := inferredFields(obj)
				g := &TieredGroup{
					RecordIndex:                   i,
					Adjectives:                    stringListProp(om, "m_adjectiveList"),
					ReturnRate:                    uintProp(om, "m_returnRate"),
					OverrideStringNotEnoughShards: strProp(om, "m_overrideStringNotEnoughShards"),
					CrownsResetSubscribers:        uintProp(om, "m_crownsResetSubscribers"),
					GoldResetSubscribers:          uintProp(om, "m_goldResetSubscribers"),
					CrownsResetNonSubscribers:     uintProp(om, "m_crownsResetNonSubscribers"),
					GoldResetNonSubscribers:       uintProp(om, "m_goldResetNonSubscribers"),
					Inferred:                      inf,
					UnknownFields:                 unknownFields(obj, "tier_group"),
					Source:                        nestedSource(baseSource, obj),
				}
				if v, ok := inf["tier_one_spell"].(string); ok {
					g.TierOneSpell = v
				}
				out = append(out, &Artifact{Kind: ArtifactTierGroup, TierGroup: g})
			}
		}
	}
	if p := pm["m_tieredSpellGroupInfoList"]; p != nil {
		if items, ok := p.Value.([]interface{}); ok {
			for i, item := range items {
				obj, ok := item.(*gamedata.BindObject)
				if !ok || obj == nil {
					continue
				}
				inf := inferredFields(obj)
				ti := &TieredSpellInfo{
					RecordIndex:   i,
					Inferred:      inf,
					UnknownFields: unknownFields(obj, "tier_spell_info"),
					Source:        nestedSource(baseSource, obj),
				}
				if v, ok := inf["spell_name"].(string); ok {
					ti.SpellName = v
				}
				if nested, ok := inf["tiered_spell_group_info_data"].(map[string]any); ok {
					if v, ok := nested["group_index"].(int32); ok {
						ti.GroupIndex = v
					}
					if v, ok := nested["tier_one_spell_name"].(string); ok {
						ti.TierOneSpellName = v
					}
				}
				out = append(out, &Artifact{Kind: ArtifactTierInfo, TierInfo: ti})
			}
		}
	}
	if len(out) == 0 {
		retired := &TieredRetired{
			RetiredSpellNameHints: retiredNameHints(root),
			UnknownFields:         unknownFields(root, "tier_retired"),
			Source:                baseSource,
		}
		out = append(out, &Artifact{Kind: ArtifactTierRetired, TierRetired: retired})
	}
	return out
}

func retiredNameHints(root *gamedata.BindObject) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range root.Properties {
		if p == nil || p.Opaque == nil {
			continue
		}
		for _, s := range p.Opaque.Strings {
			// In short compact strings the first serialized byte is len*2.
			// asciiRuns treats a printable length byte as part of the string;
			// remove it only when the exact length relationship proves that
			// interpretation.  These remain hints, not authoritative fields.
			if len(s) > 1 && int(s[0])%2 == 0 && int(s[0])/2 == len(s)-1 {
				s = s[1:]
			}
			if !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}

func normalizeDuelModifier(e gamedata.Entry, root *gamedata.BindObject) *DuelModifier {
	pm := root.PropertyMap()
	d := &DuelModifier{
		TemplateID:     uintProp(pm, "m_templateID"),
		Name:           strProp(pm, "m_name"),
		DescriptionKey: strProp(pm, "m_description"),
		Inferred:       inferredFields(root),
		UnknownFields:  unknownFields(root, "duel_modifier"),
		Source:         sourceRef(e, "bind-object-property", root),
	}
	if d.Name == "" {
		d.Name = strings.TrimSuffix(path.Base(e.Name), path.Ext(e.Name))
	}
	return d
}

func normalizeCreature(e gamedata.Entry, root *gamedata.BindObject) *Creature {
	pm := root.PropertyMap()
	inf := inferredFields(root)
	name := strProp(pm, "m_name")
	if name == "" {
		name, _ = inf["object_name"].(string)
	}
	if name == "" {
		name = strings.TrimSuffix(path.Base(e.Name), path.Ext(e.Name))
	}
	kind := "root_object_template"
	if strings.HasPrefix(e.Name, "ObjectData/Battlegrounds/") {
		kind = "battleground_mob"
	} else if strings.HasPrefix(e.Name, "ObjectData/") {
		kind = "object_data_mob_named"
	}
	c := &Creature{
		Kind:           kind,
		TemplateID:     uintProp(pm, "m_templateID"),
		Name:           name,
		DisplayKey:     strProp(pm, "m_displayName"),
		DescriptionKey: strProp(pm, "m_description"),
		Adjectives:     stringListProp(pm, "m_adjectiveList"),
		Inferred:       inf,
		UnknownFields:  unknownFields(root, "creature"),
		Source:         sourceRef(e, "bind-object-property", root),
	}
	if v, ok := inf["primary_school_name"].(string); ok {
		c.PrimarySchool = v
	}
	if v, ok := inf["visual_id"].(uint32); ok {
		c.VisualID = v
	}
	if v, ok := inf["icon"].(string); ok {
		c.Icon = v
	}
	if v, ok := inf["loot_table"].(string); ok {
		c.LootTable = v
	}
	return c
}
