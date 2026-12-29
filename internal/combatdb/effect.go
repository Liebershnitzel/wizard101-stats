package combatdb

import (
	"fmt"
	"sort"

	"wizoracle/internal/gamedata"
)

func normalizeEffect(obj *gamedata.BindObject) *Effect {
	if obj == nil {
		return nil
	}
	pm := obj.PropertyMap()
	class, inferred := objectClassName(obj)
	e := &Effect{
		Class:                 class,
		ClassHash:             hex32(obj.TypeHash),
		ClassInferred:         inferred,
		Type:                  strProp(pm, "m_effectType"),
		Param:                 intProp(pm, "m_effectParam"),
		Disposition:           strProp(pm, "m_disposition"),
		Target:                strProp(pm, "m_effectTarget"),
		DamageSchool:          strProp(pm, "m_sDamageType"),
		DamageType:            uintProp(pm, "m_damageType"),
		SpellTemplateID:       uintProp(pm, "m_spellTemplateID"),
		EnchantmentTemplateID: uintProp(pm, "m_enchantmentSpellTemplateID"),
		PipNum:                intProp(pm, "m_pipNum"),
		ActNum:                intProp(pm, "m_actNum"),
		NumRounds:             intProp(pm, "m_numRounds"),
		ParamPerRound:         intProp(pm, "m_paramPerRound"),
		HealModifier:          floatProp(pm, "m_healModifier"),
		ArmorPiercing:         intProp(pm, "m_armorPiercingParam"),
		ChancePerTarget:       intProp(pm, "m_chancePerTarget"),
		Rank:                  intProp(pm, "m_rank"),
		ShadowPactCasterSC:    intProp(pm, "m_shadowPactCasterSC"),
	}
	for _, x := range []struct{ jsonName, member string }{
		{"act", "m_act"},
		{"cloaked", "m_cloaked"},
		{"bypass_protection", "m_bypassProtection"},
		{"protected", "m_protected"},
		{"converted", "m_converted"},
	} {
		e.Flags = appendFlag(e.Flags, x.jsonName, boolProp(pm, x.member))
	}
	if p := pm["m_effectList"]; p != nil {
		if items, ok := p.Value.([]interface{}); ok {
			for _, item := range items {
				if child, ok := item.(*gamedata.BindObject); ok && child != nil {
					e.Effects = append(e.Effects, normalizeEffect(child))
				}
			}
		}
	}
	e.UnknownFields = unknownFields(obj, "")
	return e
}

func normalizeEffectList(v interface{}) []*Effect {
	items, ok := v.([]interface{})
	if !ok {
		return nil
	}
	out := make([]*Effect, 0, len(items))
	for _, item := range items {
		if obj, ok := item.(*gamedata.BindObject); ok && obj != nil {
			out = append(out, normalizeEffect(obj))
		}
	}
	return out
}

type damageLeaf struct {
	component     DamageComponent
	containerKey  string
	containerKind string
	overTime      bool
}

func isDirectDamageType(typ string) bool {
	switch typ {
	case "kDamage", "kDamageNoCrit", "kStealHealth":
		return true
	}
	return false
}

func isOverTimeType(typ string) bool {
	switch typ {
	case "kDamageOverTime", "kDOT":
		return true
	}
	return false
}

// unsupportedFixedDamageType identifies effect types that are actual damage
// delivery mechanisms without a statically safe fixed amount.  Damage modifier
// charm/ward effects are intentionally absent: they are not damage delivery.
func unsupportedFixedDamageType(typ string) bool {
	switch typ {
	case "kDeferredDamage", "kDamagePerTotalPipPower", "kDivideDamage",
		"kMaxHealthDamage", "kMinionRankDamage", "kBacklashDamage",
		"kInstantKill":
		return true
	}
	return false
}

func isEffectContainer(e *Effect) bool {
	if e == nil || len(e.Effects) == 0 {
		return false
	}
	if e.Class == "SpellEffect" || e.Class == "" {
		// An unnamed object with children is still a container, but a plain
		// SpellEffect is the leaf schema even when malformed data nests below it.
		return e.Class == ""
	}
	return true
}

func containerLabel(e *Effect) string {
	if e == nil || e.Class == "" {
		return "unknown_container"
	}
	return e.Class
}

func collectDamageLeaves(effects []*Effect) (direct, overTime []damageLeaf, unsupported []string) {
	unsupportedSet := map[string]bool{}
	var walk func(e *Effect, path, containerKey, containerKind, containerPath string)
	walk = func(e *Effect, path, containerKey, containerKind, containerPath string) {
		if e == nil {
			return
		}
		thisContainerKey, thisContainerKind, thisContainerPath := containerKey, containerKind, containerPath
		if isEffectContainer(e) {
			label := containerLabel(e)
			if thisContainerKey == "" {
				thisContainerKey = path
				thisContainerKind = label
			}
			if thisContainerPath == "" {
				thisContainerPath = label
			} else {
				thisContainerPath += "/" + label
			}
		}

		typ := e.Type
		over := isOverTimeType(typ) || e.NumRounds > 0 || e.ParamPerRound != 0
		if isDirectDamageType(typ) {
			leaf := damageLeaf{
				component: DamageComponent{
					Amount:        e.Param,
					EffectType:    typ,
					School:        e.DamageSchool,
					Target:        e.Target,
					NumRounds:     e.NumRounds,
					ParamPerRound: e.ParamPerRound,
					PipNum:        e.PipNum,
					ActNum:        e.ActNum,
					Rank:          e.Rank,
					Container:     thisContainerKind,
					ContainerPath: thisContainerPath,
				},
				containerKey:  thisContainerKey,
				containerKind: thisContainerKind,
				overTime:      over,
			}
			if over {
				overTime = append(overTime, leaf)
			} else {
				direct = append(direct, leaf)
			}
		} else if isOverTimeType(typ) {
			overTime = append(overTime, damageLeaf{
				component: DamageComponent{
					Amount:        e.Param,
					EffectType:    typ,
					School:        e.DamageSchool,
					Target:        e.Target,
					NumRounds:     e.NumRounds,
					ParamPerRound: e.ParamPerRound,
					PipNum:        e.PipNum,
					ActNum:        e.ActNum,
					Rank:          e.Rank,
					Container:     thisContainerKind,
					ContainerPath: thisContainerPath,
				},
				containerKey:  thisContainerKey,
				containerKind: thisContainerKind,
				overTime:      true,
			})
		} else if unsupportedFixedDamageType(typ) {
			unsupportedSet[typ] = true
		}

		for i, child := range e.Effects {
			walk(child, fmt.Sprintf("%s/%d", path, i), thisContainerKey, thisContainerKind, thisContainerPath)
		}
	}
	for i, e := range effects {
		walk(e, fmt.Sprintf("%d", i), "", "", "")
	}
	for typ := range unsupportedSet {
		unsupported = append(unsupported, typ)
	}
	sort.Strings(unsupported)
	return direct, overTime, unsupported
}

func sameNonEmptyString(values []string) (string, bool) {
	if len(values) == 0 {
		return "", false
	}
	first := values[0]
	for _, v := range values[1:] {
		if v != first {
			return "mixed", false
		}
	}
	return first, true
}

func leafGroupKey(leaf damageLeaf) string {
	if leaf.containerKey == "" {
		return "<plain>"
	}
	return leaf.containerKey
}

func perPipDamage(leaves []damageLeaf) []PipDamage {
	type mm struct{ min, max int32 }
	by := map[int32]mm{}
	for _, leaf := range leaves {
		pip := leaf.component.PipNum
		v, ok := by[pip]
		if !ok {
			by[pip] = mm{leaf.component.Amount, leaf.component.Amount}
			continue
		}
		if leaf.component.Amount < v.min {
			v.min = leaf.component.Amount
		}
		if leaf.component.Amount > v.max {
			v.max = leaf.component.Amount
		}
		by[pip] = v
	}
	pips := make([]int, 0, len(by))
	for p := range by {
		pips = append(pips, int(p))
	}
	sort.Ints(pips)
	out := make([]PipDamage, 0, len(pips))
	for _, p := range pips {
		v := by[int32(p)]
		out = append(out, PipDamage{Pips: int32(p), Min: v.min, Max: v.max})
	}
	return out
}

func addNote(notes map[string]bool, note string) {
	if note != "" {
		notes[note] = true
	}
}

// analyzeDamage produces a conservative printed-range-style projection.  It
// only aggregates combinations whose container semantics are comparatively
// clear: fixed simultaneous leaves, one random-alternative pool, or one
// variable-per-pip pool.  More complicated conditional/count/nested semantics
// remain as explicit components rather than being forced into a misleading
// single min/max pair.
func analyzeDamage(effects []*Effect, xpip bool) *DamageSummary {
	directLeaves, dotLeaves, unsupported := collectDamageLeaves(effects)
	if len(directLeaves) == 0 && len(dotLeaves) == 0 && len(unsupported) == 0 {
		return nil
	}
	out := &DamageSummary{}
	notes := map[string]bool{}
	for _, leaf := range directLeaves {
		out.Components = append(out.Components, leaf.component)
	}
	for _, leaf := range dotLeaves {
		out.OverTime = append(out.OverTime, leaf.component)
	}
	for _, typ := range unsupported {
		addNote(notes, "unsupported damage-like effect type not included in min/max: "+typ)
	}
	if len(directLeaves) != 0 {
		groupKeys := map[string]bool{}
		var onlyKey string
		for _, leaf := range directLeaves {
			key := leafGroupKey(leaf)
			groupKeys[key] = true
			onlyKey = key
		}
		targets := make([]string, 0, len(directLeaves))
		schools := make([]string, 0, len(directLeaves))
		for _, leaf := range directLeaves {
			targets = append(targets, leaf.component.Target)
			schools = append(schools, leaf.component.School)
		}
		target, singleTarget := sameNonEmptyString(targets)
		school, singleSchool := sameNonEmptyString(schools)
		if !singleSchool {
			addNote(notes, "direct damage components use mixed or missing schools")
		}
		if !singleTarget {
			addNote(notes, "direct damage components use mixed targets; no aggregate range emitted")
		} else if len(groupKeys) == 1 {
			kind := directLeaves[0].containerKind
			if onlyKey == "<plain>" {
				var minSum, maxSum int32
				for _, leaf := range directLeaves {
					minSum += leaf.component.Amount
					maxSum += leaf.component.Amount
				}
				confidence := "high"
				method := "fixed_effect"
				if len(directLeaves) > 1 {
					confidence = "medium"
					method = "fixed_multi_component_sum"
					addNote(notes, "multiple fixed damage components were summed; simultaneous activation is inferred")
				}
				if xpip {
					confidence = "low"
					addNote(notes, "spell is X-pip but fixed leaf does not expose authoritative scaling semantics")
				}
				out.Direct = &DamageEstimate{Min: minSum, Max: maxSum, School: school, Target: target, Confidence: confidence, Method: method}
			} else {
				switch kind {
				case "RandomSpellEffect":
					minv, maxv := directLeaves[0].component.Amount, directLeaves[0].component.Amount
					for _, leaf := range directLeaves[1:] {
						if leaf.component.Amount < minv {
							minv = leaf.component.Amount
						}
						if leaf.component.Amount > maxv {
							maxv = leaf.component.Amount
						}
					}
					confidence := "medium"
					if xpip {
						confidence = "low"
					}
					out.Direct = &DamageEstimate{Min: minv, Max: maxv, School: school, Target: target, Confidence: confidence, Method: "random_container_alternative_minmax"}
					addNote(notes, "random container interpreted as mutually exclusive damage alternatives")
				case "VariableSpellEffect":
					out.PerPip = perPipDamage(directLeaves)
					if len(out.PerPip) != 0 {
						minv, maxv := out.PerPip[0].Min, out.PerPip[0].Max
						for _, v := range out.PerPip[1:] {
							if v.Min < minv {
								minv = v.Min
							}
							if v.Max > maxv {
								maxv = v.Max
							}
						}
						out.Direct = &DamageEstimate{Min: minv, Max: maxv, School: school, Target: target, Confidence: "medium", Method: "variable_per_pip_minmax"}
					}
				default:
					addNote(notes, fmt.Sprintf("direct damage is inside unsupported container %s; components retained without aggregate", kind))
				}
			}
		} else {
			addNote(notes, "direct damage is split across multiple containers/branches; components retained without aggregate")
		}
	}
	if len(dotLeaves) != 0 {
		var variableDOT []damageLeaf
		keys := map[string]bool{}
		for _, leaf := range dotLeaves {
			keys[leafGroupKey(leaf)] = true
		}
		if len(keys) == 1 && dotLeaves[0].containerKind == "VariableSpellEffect" {
			variableDOT = dotLeaves
		}
		if variableDOT != nil && out.PerPip == nil {
			out.PerPip = perPipDamage(variableDOT)
		}
	}
	if len(notes) != 0 {
		for note := range notes {
			out.Notes = append(out.Notes, note)
		}
		sort.Strings(out.Notes)
	}
	out.SplitInitialHit()
	return out
}

// SplitInitialHit also upgrades cached summaries. Some templates repeat the
// duration on the opening kDamage even though the next effect is a separate
// periodic action. Require the same recipient and school and fixed leaves.
func (d *DamageSummary) SplitInitialHit() {
	if d == nil || d.Direct != nil || len(d.Components) != 0 || len(d.OverTime) != 2 || len(d.PerPip) != 0 {
		return
	}
	hit, dot := d.OverTime[0], d.OverTime[1]
	if hit.EffectType != "kDamage" || !isOverTimeType(dot.EffectType) ||
		hit.Container != "" || dot.Container != "" || hit.ParamPerRound != 0 ||
		hit.PipNum != 0 || dot.PipNum != 0 || hit.Amount <= 0 || dot.Amount <= 0 ||
		hit.Target != dot.Target || hit.School != dot.School || dot.NumRounds <= 0 {
		return
	}
	d.Components = []DamageComponent{hit}
	d.OverTime = d.OverTime[1:]
	d.Direct = &DamageEstimate{
		Min: hit.Amount, Max: hit.Amount, School: hit.School, Target: hit.Target,
		Confidence: "high", Method: "fixed_effect",
	}
}
