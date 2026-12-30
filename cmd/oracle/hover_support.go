package main

import (
	"fmt"
	"sort"
	"strings"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/live"
	"wizoracle/internal/spelldb"
)

func cardDetails(c duel.Card, sp *combatdb.Spell, byName bool) string {
	var parts []string
	if c.School != "" {
		parts = append(parts, c.School)
	}
	if sp != nil && sp.Cost != nil {
		var cost []string
		for school, n := range sp.Cost.SchoolPips {
			cost = append(cost, fmt.Sprintf("%d %s", n, school))
		}
		sort.Strings(cost)
		if sp.Cost.XPip {
			cost = append(cost, "X pips")
		} else if n := sp.Cost.RegularPips; n > 0 || len(cost) == 0 {
			cost = append(cost, fmt.Sprintf("%d pips", n))
		}
		parts = append(parts, strings.Join(cost, " + "))
	} else if c.PipCost > 0 {
		parts = append(parts, fmt.Sprintf("%d pips", c.PipCost))
	}
	if sp == nil {
		parts = append(parts, "Template unavailable")
	} else {
		if sp.TypeName != "" {
			parts = append(parts, sp.TypeName)
		}
		if byName {
			parts = append(parts, "Name match only")
		}
	}
	if len(parts) == 0 {
		return "Forecast"
	}
	return shortLabel(strings.Join(parts, "  •  "), 65)
}

var percentEffects = map[string]string{
	"kModifyOutgoingDamage": "outgoing damage", "kModifyIncomingDamage": "incoming damage",
	"kModifyOutgoingHeal": "outgoing healing", "kModifyIncomingHeal": "incoming healing",
	"kModifyOutgoingArmorPiercing": "pierce", "kModifyAccuracy": "accuracy",
	"kModifyPowerPipChance": "power pip chance", "kModifyCardOutgoingDamage": "blade strength",
	"kModifyCardIncomingDamage": "ward strength", "kModifyCardAccuracy": "card accuracy",
	"kModifyIncomingDamageOverTime": "incoming DoT damage",
}

var effectTargets = map[string]string{
	"kSelf": "Self", "kFriendlySingle": "One ally", "kEnemySingle": "One enemy",
	"kFriendlyTeam": "All allies", "kFriendlyTeamAllAtOnce": "All allies",
	"kEnemyTeam": "All enemies", "kEnemyTeamAllAtOnce": "All enemies",
	"kGlobal": "Global", "kCard": "Card",
}

func effectText(m combatdb.Effect) string {
	school := m.DamageSchool
	if school == "All" {
		school = "Universal"
	}
	if school != "" {
		school += " "
	}
	if label := percentEffects[m.Type]; label != "" {
		return fmt.Sprintf("%+d%% %s%s", m.Param, school, label)
	}
	switch m.Type {
	case "kModifyCardDamage":
		return fmt.Sprintf("%+d base damage", m.Param)
	case "kModifyCardHeal":
		return fmt.Sprintf("%+d base healing", m.Param)
	case "kAbsorbDamage":
		return fmt.Sprintf("Absorb %d %sdamage", m.Param, school)
	case "kAbsorbHeal":
		return fmt.Sprintf("Absorb %d healing", m.Param)
	case "kModifyPips":
		return fmt.Sprintf("%+d pips", m.Param)
	case "kModifyPowerPips":
		return fmt.Sprintf("%+d power pips", m.Param)
	case "kModifyIncomingDamageType", "kModifyOutgoingDamageType":
		dest := live.SchoolFromID(duel.ConversionSchool(m.Param))
		if dest != "" && school != "" {
			return fmt.Sprintf("%s→ %s prism", school, dest)
		}
	case "kRemoveCharm", "kRemoveWard", "kRemoveAura", "kRemoveOverTime":
		what := strings.TrimPrefix(m.Type, "kRemove")
		count := ""
		if m.Param > 0 {
			count = fmt.Sprintf("%d ", m.Param)
		} else if m.Param < 0 {
			count = "all "
		}
		if m.Disposition == "kBeneficial" || m.Disposition == "kHarmful" {
			count += strings.ToLower(m.Disposition[1:]) + " "
		}
		return "Remove " + count + what
	case "kDispel":
		return "Dispel next " + school + "spell"
	case "kStun", "kReshuffle", "kStunBlock":
		return strings.TrimPrefix(m.Type, "k")
	}
	return ""
}

func supportLines(c duel.Card, sp *combatdb.Spell, db *spelldb.DB, s *duel.Snapshot, index int, participants map[uint64]duel.Participant, reason string) []string {
	var lines []string
	if sp != nil {
		for _, m := range live.CardModifiers(db, sp, c.EnchantID) {
			text := effectText(m)
			if text == "" {
				continue
			}
			if target := effectTargets[m.Target]; target != "" {
				text = target + "   •   " + text
			}
			if m.NumRounds > 0 {
				text += fmt.Sprintf("   •   %d rounds", m.NumRounds)
			}
			if m.ChancePerTarget > 0 && m.ChancePerTarget < 100 {
				text += fmt.Sprintf("   •   %d%% chance", m.ChancePerTarget)
			}
			if len(lines) == 5 {
				lines = append(lines, "Additional effects omitted")
				break
			}
			lines = append(lines, shortLabel(text, 74))
		}
	}
	if len(lines) > 0 {
		title := "Known effects"
		if c.Accuracy > 0 {
			title += "   •   " + chance(c.Accuracy) + " base accuracy"
		}
		lines = append([]string{title}, lines...)
	}
	if example := allyExample(s, index, participants); example != "" {
		lines = append(lines, example)
	}
	if len(lines) == 0 {
		if reason == "" {
			reason = "No supported target or effect"
		}
		lines = append(lines, "Forecast unavailable", shortLabel(reason, 68))
	}
	return lines
}

// Show one concrete projected change from a visible ally card. Repeat
// estimates use previously seen cards and are not current hand choices.
func allyExample(s *duel.Snapshot, index int, participants map[uint64]duel.Participant) string {
	for _, opt := range s.BladeOptions {
		if opt.HandIndex != index {
			continue
		}
		for _, a := range opt.Previews {
			caster, ok := participants[a.CasterGID]
			preds := s.AllyPredictions[a.CasterGID]
			if !ok || a.Repeat || a.HandIndex < 0 || a.HandIndex >= len(preds) {
				continue
			}
			for i, after := range a.Targets {
				target, ok := participants[after.GID]
				base := preds[a.HandIndex].Targets
				if !ok || !after.Supported || i >= len(base) {
					continue
				}
				before := base[i]
				if before.Supported && before.GID == after.GID && (before.Min != after.Min || before.Max != after.Max) {
					return fmt.Sprintf("If %s casts %s on %s\nNormal %s  →  %s", targetName(caster), shortLabel(a.SpellName, 20), targetName(target), amountRange(before.Min, before.Max), amountRange(after.Min, after.Max))
				}
			}
		}
	}
	return ""
}
