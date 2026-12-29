package spelldb

import (
	"sort"
	"strings"

	"wizoracle/internal/combatdb"
)

// DB is an indexed, read-only view of one combatdb export.  Indexes are built
// once at construction; the underlying rows are never mutated.
type DB struct {
	Database *combatdb.Database

	byID                 map[string]*combatdb.Spell
	byTemplateID         map[uint32]*combatdb.Spell
	creatureByTemplateID map[uint32]*combatdb.Creature
	byName               map[string][]*combatdb.Spell
	fusionByTemplate     map[uint32]*combatdb.Fusion
	fusionByResult       map[string][]*combatdb.Fusion
	tierInfoByName       map[string][]*combatdb.TieredSpellInfo
	tierGroupByIndex     map[int32]*combatdb.TieredGroup
}

// normalizeName is the shared case-insensitive exact-match key.  Only case
// and surrounding whitespace are folded; punctuation is significant because
// real spell names use it ("Heck Hound" versus tier suffixes).
func normalizeName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// New indexes one validated database.  nil is tolerated so handlers can
// share one code path for the offline configuration.
func New(db *combatdb.Database) *DB {
	out := &DB{
		Database:             db,
		byID:                 map[string]*combatdb.Spell{},
		byTemplateID:         map[uint32]*combatdb.Spell{},
		creatureByTemplateID: map[uint32]*combatdb.Creature{},
		byName:               map[string][]*combatdb.Spell{},
		fusionByTemplate:     map[uint32]*combatdb.Fusion{},
		fusionByResult:       map[string][]*combatdb.Fusion{},
		tierInfoByName:       map[string][]*combatdb.TieredSpellInfo{},
		tierGroupByIndex:     map[int32]*combatdb.TieredGroup{},
	}
	if db == nil {
		return out
	}
	for _, sp := range db.Spells {
		if sp == nil {
			continue
		}
		out.byID[sp.ID] = sp
		if sp.TemplateID != 0 {
			if existing, dup := out.byTemplateID[sp.TemplateID]; !dup || rankMatch(sp) > rankMatch(existing) {
				out.byTemplateID[sp.TemplateID] = sp
			}
		}
		if sp.Name != "" {
			// In Root.wad, SpellTemplate records typically omit an explicit
			// m_templateID property; the Wizard101 client computes m_templateID
			// at load time via KingsIsle's stringID(m_name) hash.
			if nameID := combatdb.StringID(sp.Name); nameID != 0 && nameID != sp.TemplateID {
				if existing, dup := out.byTemplateID[nameID]; !dup || rankMatch(sp) > rankMatch(existing) {
					out.byTemplateID[nameID] = sp
				}
			}
		}
		key := normalizeName(sp.Name)
		out.byName[key] = append(out.byName[key], sp)
	}
	for _, cr := range db.Creatures {
		if cr == nil {
			continue
		}
		if cr.TemplateID != 0 {
			if _, dup := out.creatureByTemplateID[cr.TemplateID]; !dup {
				out.creatureByTemplateID[cr.TemplateID] = cr
			}
		} else if cr.Name != "" {
			if nameID := combatdb.StringID(cr.Name); nameID != 0 {
				if _, dup := out.creatureByTemplateID[nameID]; !dup {
					out.creatureByTemplateID[nameID] = cr
				}
			}
		}
	}
	for _, f := range db.Fusions {
		if f == nil {
			continue
		}
		if f.TemplateID != 0 {
			out.fusionByTemplate[f.TemplateID] = f
		}
		for _, id := range f.ResultSpellIDs {
			out.fusionByResult[id] = append(out.fusionByResult[id], f)
		}
	}
	for _, info := range db.Tiered.SpellInfos {
		if info == nil || info.SpellName == "" {
			continue
		}
		key := normalizeName(info.SpellName)
		out.tierInfoByName[key] = append(out.tierInfoByName[key], info)
	}
	for _, g := range db.Tiered.Groups {
		if g == nil {
			continue
		}
		out.tierGroupByIndex[int32(g.RecordIndex)] = g
	}
	return out
}

// SpellByID returns the exact spell row or nil.
func (d *DB) SpellByID(id string) *combatdb.Spell {
	if d == nil {
		return nil
	}
	return d.byID[id]
}

// SpellByTemplateID returns the best spell matching the numeric m_templateID.
func (d *DB) SpellByTemplateID(id uint32) *combatdb.Spell {
	if d == nil || id == 0 {
		return nil
	}
	return d.byTemplateID[id]
}

// TemplateIDCount returns the number of distinct numeric template IDs indexed.
func (d *DB) TemplateIDCount() int {
	if d == nil {
		return 0
	}
	return len(d.byTemplateID)
}

// CreatureByTemplateID returns the creature template matching id, if indexed.
func (d *DB) CreatureByTemplateID(id uint32) *combatdb.Creature {
	if d == nil || id == 0 {
		return nil
	}
	return d.creatureByTemplateID[id]
}

// EnchantFlatDamage extracts flat card-damage/heal bonus from an enchantment spell.
func EnchantFlatDamage(sp *combatdb.Spell) (float64, bool) {
	if sp == nil {
		return 0, false
	}
	var walk func(effects []*combatdb.Effect) (float64, bool)
	walk = func(effects []*combatdb.Effect) (float64, bool) {
		for _, e := range effects {
			if e == nil {
				continue
			}
			if (e.Type == "kModifyCardDamage" || e.Type == "kModifyCardHeal") && e.Param != 0 {
				return float64(e.Param), true
			}
			if v, ok := walk(e.Effects); ok {
				return v, true
			}
		}
		return 0, false
	}
	return walk(sp.Effects)
}

// SpellsByName returns every row with this exact case-insensitive name.
// combatdb currently emits unique names, but the schema deliberately does not
// promise that, so callers always receive a slice.
func (d *DB) SpellsByName(name string) []*combatdb.Spell {
	if d == nil {
		return nil
	}
	return d.byName[normalizeName(name)]
}

// rankMatch orders equally-named rows for lookup.  Prefer rows that carry the
// most complete combat picture: decoded cost first, then damage information,
// then rows outside test/debug collections.  The ordering is stable and
// deterministic; it never invents or alters data, it only picks which real
// row represents a duplicated name.
func rankMatch(sp *combatdb.Spell) int {
	score := 0
	if sp.Cost != nil {
		score += 4
	}
	if sp.Damage != nil && sp.Damage.Direct != nil {
		score += 2
	}
	if len(sp.Effects) != 0 {
		score++
	}
	for _, c := range sp.Collections {
		if c == "test_or_debug_path" {
			score -= 8
		}
	}
	return score
}

// LookupName returns the best row for one exact case-insensitive name, or nil
// when the name is absent.  Best is a deterministic completeness ranking, not
// a fuzzy guess: names either match exactly or not at all.
func (d *DB) LookupName(name string) *combatdb.Spell {
	matches := d.SpellsByName(name)
	if len(matches) == 0 {
		return nil
	}
	best := matches[0]
	bestScore := rankMatch(best)
	for _, sp := range matches[1:] {
		if score := rankMatch(sp); score > bestScore {
			best, bestScore = sp, score
		}
	}
	return best
}

// FusionForSpell returns the fusion definition that produces this spell, if
// the spell carries a fusion template id that resolved.
func (d *DB) FusionForSpell(sp *combatdb.Spell) *combatdb.Fusion {
	if d == nil || sp == nil || sp.FusionTemplateID == 0 {
		return nil
	}
	return d.fusionByTemplate[sp.FusionTemplateID]
}

// FusionsUsing returns fusion definitions whose ingredient candidate lists
// name this spell id.
func (d *DB) FusionsUsing(spellID string) []*combatdb.Fusion {
	if d == nil {
		return nil
	}
	var out []*combatdb.Fusion
	for _, f := range d.Database.Fusions {
		for _, ing := range []*combatdb.FusionIngredient{f.PrimaryIngredient, f.SecondaryIngredient} {
			if ing == nil {
				continue
			}
			for _, id := range ing.CandidateSpellIDs {
				if id == spellID {
					out = append(out, f)
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// FusionsProducing returns fusion definitions linked to this spell as a
// result.
func (d *DB) FusionsProducing(spellID string) []*combatdb.Fusion {
	if d == nil {
		return nil
	}
	return d.fusionByResult[spellID]
}

// TierInfos returns tiered-spell info rows whose inferred spell name matches
// this spell name exactly (case-insensitive).
func (d *DB) TierInfos(spellName string) []*combatdb.TieredSpellInfo {
	if d == nil {
		return nil
	}
	return d.tierInfoByName[normalizeName(spellName)]
}

// TierGroup returns the group row for one group index, if present.
func (d *DB) TierGroup(index int32) *combatdb.TieredGroup {
	if d == nil {
		return nil
	}
	return d.tierGroupByIndex[index]
}

// SearchQuery filters the spell list.  All fields are optional; zero values
// mean "no filter".  Cost bounds are pointers because zero pips is a real,
// meaningful cost — only a nil bound disables the filter.
type SearchQuery struct {
	Text       string // case-insensitive substring of the spell name
	School     string // exact case-insensitive school or secondary school
	Type       string // exact case-insensitive type_name
	Collection string // exact collection membership
	MinCost    *int   // regular pip cost lower bound when non-nil
	MaxCost    *int   // regular pip cost upper bound when non-nil
	XPip       *bool  // filter X-pip spells when non-nil
	Damaging   bool   // only rows with a direct damage estimate
	Offset     int
	Limit      int
}

// MaxSearchLimit caps one search page so a typo cannot stream 18k rows.
const MaxSearchLimit = 200

// DefaultSearchLimit is small enough for responsive UIs.
const DefaultSearchLimit = 25

func foldEqual(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func (q SearchQuery) matches(sp *combatdb.Spell) bool {
	if q.Text != "" && !strings.Contains(normalizeName(sp.Name), normalizeName(q.Text)) {
		return false
	}
	if q.School != "" && !foldEqual(sp.School, q.School) && !foldEqual(sp.SecondarySchool, q.School) {
		return false
	}
	if q.Type != "" && !foldEqual(sp.TypeName, q.Type) {
		return false
	}
	if q.Collection != "" {
		found := false
		for _, c := range sp.Collections {
			if c == q.Collection {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if q.MinCost != nil || q.MaxCost != nil {
		pips := int32(-1)
		if sp.Cost != nil {
			pips = sp.Cost.RegularPips
		}
		if q.MinCost != nil && pips < int32(*q.MinCost) {
			return false
		}
		if q.MaxCost != nil && (pips < 0 || pips > int32(*q.MaxCost)) {
			return false
		}
	}
	if q.XPip != nil {
		xpip := sp.Cost != nil && sp.Cost.XPip
		if xpip != *q.XPip {
			return false
		}
	}
	if q.Damaging && (sp.Damage == nil || sp.Damage.Direct == nil) {
		return false
	}
	return true
}

// Search promotes an exact name match before paging. Variants retain
// deterministic database path order.
func (d *DB) Search(q SearchQuery) (results []*combatdb.Spell, total int) {
	if d == nil || d.Database == nil {
		return nil, 0
	}
	if q.Limit <= 0 {
		q.Limit = DefaultSearchLimit
	}
	if q.Limit > MaxSearchLimit {
		q.Limit = MaxSearchLimit
	}
	if q.Offset < 0 {
		q.Offset = 0
	}
	var exact *combatdb.Spell
	if q.Text != "" {
		exact = d.LookupName(q.Text)
		if exact != nil && q.matches(exact) {
			if q.Offset == 0 {
				results = append(results, exact)
			}
			total++
		}
	}
	for _, sp := range d.Database.Spells {
		if sp == nil || sp == exact || !q.matches(sp) {
			continue
		}
		if total >= q.Offset && len(results) < q.Limit {
			results = append(results, sp)
		}
		total++
	}
	return results, total
}
