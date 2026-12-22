package gamedata

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
)

// Selector chooses archive members without extracting them. Glob matching is
// intentionally archive-oriented: '*' and '?' may match across directory
// separators. Matching is case-insensitive.
type Selector struct {
	Globs       []string
	Contains    []string
	Regex       string
	Extensions  []string
	Category    string
	compiledRe  *regexp.Regexp
	compiledGls []*regexp.Regexp
}

// Compile validates and prepares a selector.
func (s *Selector) Compile() error {
	s.compiledGls = s.compiledGls[:0]
	for _, g := range s.Globs {
		re, err := regexp.Compile(globRE(g))
		if err != nil {
			return fmt.Errorf("glob %q: %w", g, err)
		}
		s.compiledGls = append(s.compiledGls, re)
	}
	if s.Regex != "" {
		re, err := regexp.Compile(s.Regex)
		if err != nil {
			return fmt.Errorf("regex: %w", err)
		}
		s.compiledRe = re
	}
	for i := range s.Extensions {
		s.Extensions[i] = strings.ToLower(strings.TrimPrefix(s.Extensions[i], "."))
	}
	return nil
}

func globRE(g string) string {
	var b strings.Builder
	b.WriteString("(?i)^")
	for _, r := range g {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteByte('.')
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteByte('$')
	return b.String()
}

// Empty reports whether no positive selection criteria were configured.
func (s Selector) Empty() bool {
	return len(s.Globs) == 0 && len(s.Contains) == 0 && s.Regex == "" && len(s.Extensions) == 0 && s.Category == ""
}

// Match applies all configured criteria conjunctively.
func (s Selector) Match(e Entry) bool {
	name := strings.ReplaceAll(e.Name, "\\", "/")
	lower := strings.ToLower(name)
	if s.Category != "" && !MatchesCategory(name, s.Category) {
		return false
	}
	if len(s.compiledGls) != 0 {
		matched := false
		for _, re := range s.compiledGls {
			if re.MatchString(name) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	for _, sub := range s.Contains {
		if !strings.Contains(lower, strings.ToLower(sub)) {
			return false
		}
	}
	if s.compiledRe != nil && !s.compiledRe.MatchString(name) {
		return false
	}
	if len(s.Extensions) != 0 {
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(name), "."))
		ok := false
		for _, want := range s.Extensions {
			if ext == want {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// Select returns matching entries in archive order. limit <= 0 means no cap.
func (a *Archive) Select(sel Selector, limit int) ([]Entry, error) {
	if err := (&sel).Compile(); err != nil {
		return nil, err
	}
	var out []Entry
	for _, e := range a.Entries {
		if sel.Match(e) {
			out = append(out, e)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

// CategoryStat is index-only evidence for one semantic family of records.
type CategoryStat struct {
	Name             string   `json:"name"`
	Description      string   `json:"description"`
	Count            int      `json:"count"`
	UncompressedSize uint64   `json:"uncompressed_size"`
	StoredSize       uint64   `json:"stored_size"`
	Examples         []string `json:"examples,omitempty"`
}

// Inventory is a low-cost archive census built entirely from the KIWAD index.
type Inventory struct {
	Path              string         `json:"path"`
	Version           uint32         `json:"version"`
	Members           int            `json:"members"`
	XMLMembers        int            `json:"xml_members"`
	CompressedMembers int            `json:"compressed_members"`
	UncompressedSize  uint64         `json:"uncompressed_size"`
	StoredSize        uint64         `json:"stored_size"`
	TopLevel          []CategoryStat `json:"top_level"`
	Categories        []CategoryStat `json:"categories"`
}

var categoryDescriptions = []struct{ name, desc string }{
	{"spell_templates", "XML members under Spells/ (base, treasure-card, enchantment, tiered, fusion and PvP spell subtrees overlap)"},
	{"tiered_spell_templates", "spellement/tier progression spell objects under Spells/Tiered Spells/"},
	{"fusion_definitions", "fusion recipes under SpellFusions/"},
	{"fusion_spell_templates", "fusion-produced spell objects under Spells/Fusion Spells/"},
	{"spellement_badges", "spellement unlock/upgrade badge records under Badges/Spellements/"},
	{"tiered_spellement_config", "root TieredSpells*.xml progression/configuration records"},
	{"environment_effect_rules", "Effects.xml and GameEffectData/GameEffectRuleData environmental effect rule records"},
	{"enchant_related", "XML records whose path contains 'enchant' (spell/duel-modifier/treasure-card overlap)"},
	{"creature_templates", "root-level *Template.xml object/creature behavior templates"},
	{"battleground_mobs", "mob-named battleground records under ObjectData/Battlegrounds/"},
	{"object_mob_templates", "root *Template.xml creature/object templates plus mob-named ObjectData XML records (overlapping evidence bucket)"},
	{"mob_named", "XML records whose path explicitly contains 'mob'"},
	{"object_data", "ObjectData/ XML records used by zones and battlegrounds"},
	{"cinematics", "Cinematics/ XML records (presentation metadata, generally not combat logic)"},
	{"messages", "Messages/ XML records and *Messages.xml localization/member message data"},
}

// BuildInventory counts semantic member families using only index metadata.
func BuildInventory(a *Archive) *Inventory {
	inv := &Inventory{Path: a.Path, Version: a.Version, Members: len(a.Entries)}
	top := map[string]*CategoryStat{}
	cats := map[string]*CategoryStat{}
	for _, d := range categoryDescriptions {
		cats[d.name] = &CategoryStat{Name: d.name, Description: d.desc}
	}
	for _, e := range a.Entries {
		name := strings.ReplaceAll(e.Name, "\\", "/")
		parts := strings.SplitN(name, "/", 2)
		root := parts[0]
		if len(parts) == 1 {
			root = "(root)"
		}
		ts := top[root]
		if ts == nil {
			ts = &CategoryStat{Name: root}
			top[root] = ts
		}
		addStat(ts, e)
		inv.UncompressedSize += uint64(e.Size)
		inv.StoredSize += uint64(e.StoredSize())
		if e.Compressed {
			inv.CompressedMembers++
		}
		if isXMLName(name) {
			inv.XMLMembers++
			for _, d := range categoryDescriptions {
				if MatchesCategory(name, d.name) {
					addStat(cats[d.name], e)
				}
			}
		}
	}
	for _, st := range top {
		inv.TopLevel = append(inv.TopLevel, *st)
	}
	sort.Slice(inv.TopLevel, func(i, j int) bool { return inv.TopLevel[i].Count > inv.TopLevel[j].Count })
	for _, d := range categoryDescriptions {
		inv.Categories = append(inv.Categories, *cats[d.name])
	}
	return inv
}

func addStat(st *CategoryStat, e Entry) {
	st.Count++
	st.UncompressedSize += uint64(e.Size)
	st.StoredSize += uint64(e.StoredSize())
	if len(st.Examples) < 5 {
		st.Examples = append(st.Examples, e.Name)
	}
}

func isXMLName(name string) bool {
	return strings.EqualFold(path.Ext(name), ".xml")
}

// MatchesCategory is deliberately conservative and path-oriented. Categories
// may overlap; they are evidence indexes, not mutually exclusive classifiers.
func MatchesCategory(name, category string) bool {
	name = strings.ReplaceAll(name, "\\", "/")
	lower := strings.ToLower(name)
	base := path.Base(lower)
	switch strings.ToLower(category) {
	case "spells", "spell", "spell_templates":
		return strings.HasPrefix(name, "Spells/") && isXMLName(name)
	case "tiered", "tiered_spell_templates":
		return strings.HasPrefix(name, "Spells/Tiered Spells/") && isXMLName(name)
	case "fusion", "fusion_definitions":
		return strings.HasPrefix(name, "SpellFusions/") && isXMLName(name)
	case "fusion_spells", "fusion_spell_templates":
		return strings.HasPrefix(name, "Spells/Fusion Spells/") && isXMLName(name)
	case "spellements", "spellement", "spellement_badges":
		return strings.HasPrefix(name, "Badges/Spellements/") && isXMLName(name)
	case "tiered_config", "tiered_spellement_config":
		return strings.HasPrefix(base, "tieredspells") && !strings.Contains(lower, "/") && isXMLName(name)
	case "effects", "environment_effects", "environment_effect_rules":
		return base == "effects.xml" || strings.HasPrefix(name, "GameEffectData/") || strings.HasPrefix(name, "GameEffectRuleData/")
	case "enchant", "enchant_related":
		return strings.Contains(lower, "enchant") && isXMLName(name)
	case "creature_templates", "creature_template":
		return rootTemplate(name)
	case "battleground_mobs", "battleground_mob":
		return strings.HasPrefix(name, "ObjectData/Battlegrounds/") && strings.Contains(lower, "mob") && isXMLName(name)
	case "mob", "object_mob_templates":
		return objectMobTemplate(name)
	case "mob_named":
		return strings.Contains(lower, "mob") && isXMLName(name)
	case "object_data":
		return strings.HasPrefix(name, "ObjectData/") && isXMLName(name)
	case "cinematics":
		return strings.HasPrefix(name, "Cinematics/") && isXMLName(name)
	case "messages":
		return strings.HasPrefix(name, "Messages/") || strings.HasSuffix(base, "messages.xml")
	case "xml":
		return isXMLName(name)
	}
	return false
}

func rootTemplate(name string) bool {
	lower := strings.ToLower(name)
	return !strings.Contains(name, "/") && strings.HasSuffix(lower, "template.xml")
}

func objectMobTemplate(name string) bool {
	if !isXMLName(name) {
		return false
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, "ObjectData/") && strings.Contains(lower, "mob") {
		return true
	}
	// Root *Template.xml files are object/creature behavior templates. Creature
	// names do not consistently contain Mob, so this intentionally broad bucket
	// is reported as object/mob evidence rather than a precise mob-only count.
	return rootTemplate(name)
}
