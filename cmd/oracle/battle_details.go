package main

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"wizoracle/internal/combatdb"
	"wizoracle/internal/combatlog"
	"wizoracle/internal/duel"
	"wizoracle/internal/live"
)

type reportSection int

const (
	castsSection reportSection = iota
	mathSection
	takenSection
	effectsSection
	teamSection
)

var sectionNames = []string{"Casts", "Math", "Taken", "Effects", "Team"}

type reportSheet struct {
	title, subtitle, school string
	spell                   *combatdb.Spell
	lines                   []string
	count                   int
}

func (u *combatantReport) latest() *castRecord {
	if len(u.casts) == 0 {
		return nil
	}
	last := u.casts[0]
	if strings.HasPrefix(last.action.SpellName, "Pet - ") {
		for _, c := range u.casts {
			if c.action.Round != last.action.Round {
				break
			}
			if c.action.Kind == combatlog.EventCast && !strings.HasPrefix(c.action.SpellName, "Pet - ") {
				return c
			}
		}
	}
	return last
}

func (b *battleReport) inspect(u *combatantReport, section reportSection, index int) reportSheet {
	p := u.unit
	sheet := reportSheet{title: u.name, school: string(live.SchoolFromID(p.SchoolID)), subtitle: fmt.Sprintf("Round %d   •   %s", b.round, sectionNames[section]), count: 1}
	switch section {
	case castsSection, mathSection:
		if len(u.casts) == 0 {
			sheet.lines = []string{"No confirmed cast yet"}
			break
		}
		sheet.count = len(u.casts)
		c := u.casts[min(index, sheet.count-1)]
		sheet.title = compactAction(c.action)
		sheet.subtitle = fmt.Sprintf("%s  •  Round %d", u.name, c.action.Round)
		var details []string
		for _, ev := range c.results {
			result := resultText(ev)
			if result == "" {
				continue
			}
			name := b.who(ev.TargetGID)
			sheet.lines = append(sheet.lines, name+"   •   "+result)
			hit := hitLines(ev)
			if ev.Hit != nil {
				sheet.lines = append(sheet.lines, hit[0])
				hit = hit[1:]
			}
			if len(hit) > 0 {
				details = append(details, name+"   •   "+result)
				details = append(details, hit...)
			}
		}
		if len(sheet.lines) == 0 && c.action.TargetGID != 0 {
			sheet.lines = append(sheet.lines, "Target   "+b.who(c.action.TargetGID))
		}
		if p.GID != b.player {
			sheet.lines = append(sheet.lines, "To you this fight   "+number(u.toPlayer))
		}
		sheet.lines = append(sheet.lines, "Fight   •   "+number(u.dealt)+" dealt   •   "+number(u.taken)+" taken")
		if section == mathSection {
			sheet.lines = details
			if len(details) == 0 {
				sheet.lines = []string{"No hit breakdown recorded"}
			}
			if full := actionName(c.action); full != sheet.title {
				sheet.lines = append(sheet.lines, full)
			}
		}
		sheet.addSpell(b, c.action)
	case takenSection:
		sheet.subtitle = number(u.taken) + " taken  •  +" + number(u.healed) + " HP"
		if len(u.received) == 0 {
			sheet.lines = []string{"No confirmed hits or effects yet"}
			break
		}
		sheet.count = len(u.received)
		ev := u.received[min(index, sheet.count-1)]
		if ev.Source == combatlog.SourceSnapshotDiff {
			sheet.lines = []string{fmt.Sprintf("R%d   •   Inferred from HP change", ev.Round), resultText(ev), "Source unknown   •   Excluded from totals"}
			break
		}
		source := b.who(ev.CasterGID)
		if ev.CasterGID == 0 {
			source = "Periodic"
		}
		sheet.lines = append(sheet.lines, fmt.Sprintf("R%d   •   %s   •   %s", ev.Round, source, actionName(ev)), resultText(ev))
		sheet.lines = append(sheet.lines, hitLines(ev)...)
		sheet.addSpell(b, ev)
	case effectsSection:
		sheet.subtitle = fmt.Sprintf("%s   •   %s / %s HP", sheet.school, number(p.HP), number(p.MaxHP))
		sheet.lines = unitDetails(p, b.snap.Duel)
		if len(u.revealed) > 0 {
			sheet.lines = append(sheet.lines, "Revealed   •   "+strings.Join(u.revealed, ", "))
		}
		if !b.until.IsZero() {
			sheet.lines = append([]string{"Last observed effects and stats"}, sheet.lines...)
		}
	case teamSection:
		sheet.title = "Duel circle"
		sheet.lines = b.teamLines(u)
	}
	return sheet
}

func (s *reportSheet) addSpell(b *battleReport, ev combatlog.Event) {
	sp := b.spell(ev)
	if sp == nil {
		return
	}
	s.spell = sp
	s.school = sp.School
	base := cardDetails(duel.Card{School: sp.School}, sp, ev.SpellTemplateID == 0)
	if sp.Accuracy > 0 {
		base += fmt.Sprintf("   •   %d%% accuracy", sp.Accuracy)
	}
	s.lines = append(s.lines, "Base card   •   "+base)
	if sp.Damage != nil && sp.Damage.Direct != nil {
		d := sp.Damage.Direct
		s.lines = append(s.lines, "Base damage   "+amountRange(float64(d.Min), float64(d.Max))+" "+d.School)
	}
	for _, m := range live.CardModifiers(b.db, sp, 0) {
		if label := effectText(m); label != "" {
			if m.NumRounds > 0 {
				label += fmt.Sprintf("   •   %d rounds", m.NumRounds)
			}
			s.lines = append(s.lines, strings.TrimSpace(effectTargets[m.Target]+"   "+label))
		}
	}
}

func liveEffect(e duel.Effect) string {
	if e.Cloaked {
		return "Cloaked effect"
	}
	name := e.Name
	if name == "" {
		name = e.Kind
	}
	school := string(live.SchoolFromID(e.DamageType))
	detail := e.Kind
	switch {
	case e.Kind == "overtime" || e.Kind == "overtime-related":
		// The raw parameter can be HP or a countdown. ActiveDOTs
		// supplies the resolved amounts and remaining ticks below.
		detail = name
	case e.Kind == "prism":
		detail = school + " → " + string(live.SchoolFromID(e.ConvertTo))
	case e.AmountPct != 0:
		detail = fmt.Sprintf("%+.0f%% %s %s", e.AmountPct, school, e.Kind)
	case e.AmountFlat != 0:
		detail = fmt.Sprintf("%+.0f %s %s", e.AmountFlat, school, e.Kind)
	}
	if name != detail {
		name += "   •   " + detail
	}
	if e.RoundsLeft > 0 {
		name += fmt.Sprintf("   •   %dr", e.RoundsLeft)
	}
	if e.Protected {
		name += "   •   Protected"
	}
	return name
}

func unitDetails(p duel.Participant, d *duel.Duel) []string {
	lines := []string{}
	if p.Stunned {
		lines = append(lines, "Stunned")
	}
	if p.Untargetable {
		lines = append(lines, "Untargetable")
	}
	for _, e := range p.Effects {
		lines = append(lines, liveEffect(e))
	}
	for _, e := range d.Globals {
		lines = append(lines, "Global   •   "+liveEffect(e))
	}
	stacked := len(p.ActiveDOTs) > 1
	if stacked {
		lines = append(lines, stackedForecast(p)...)
	}
	for _, ot := range p.ActiveDOTs {
		kind := "DoT"
		if ot.IsHeal {
			kind = "HoT"
		}
		label := fmt.Sprintf("%s   •   %s forecast   •   %.0f left", ot.Name, kind, ot.TotalRemaining)
		if ot.UnknownPierce {
			label += "   •   Pierce unknown"
		}
		lines = append(lines, label)
		for _, tick := range ot.Ticks {
			row := fmt.Sprintf("Tick %d   %.0f   •   %.0f total", tick.Tick, tick.Damage, tick.Cumulative)
			if tick.Kills && !stacked {
				row += "   •   KO"
			}
			if len(tick.ConsumedWards) > 0 {
				row += "   •   " + strings.Join(tick.ConsumedWards, ", ")
			}
			lines = append(lines, row)
		}
		if !stacked {
			lines = append(lines, "Projected HP   "+number(ot.RemainingHP))
		}
	}
	var pips []string
	for school, n := range p.Pips.School {
		if n > 0 {
			pips = append(pips, fmt.Sprintf("%d %s", n, school))
		}
	}
	sort.Strings(pips)
	lines = append(lines, fmt.Sprintf("Pips   %d normal · %d power · %d shadow", p.Pips.Normal, p.Pips.Power, p.Pips.Shadow))
	if len(pips) > 0 {
		lines = append(lines, strings.Join(pips, "   •   "))
	}
	if a := p.Archmastery; a != nil && a.MaxPoints > 0 {
		lines = append(lines, fmt.Sprintf("Archmastery   %s   %d / %d", live.SchoolFromID(a.SchoolID), a.Points, a.MaxPoints))
	}
	if p.Backlash > 0 {
		lines = append(lines, fmt.Sprintf("Backlash   %d", p.Backlash))
	}
	caster := live.CasterFromParticipant(p, d)
	target, _, _ := live.TargetFromParticipant(p, caster.School, nil)
	if p.Stats.DamageByIndex.Valid || caster.Damage != 0 || target.Resist != 0 || caster.Critical != 0 || target.Block != 0 {
		lines = append(lines, fmt.Sprintf("%s   •   %+.0f%% damage   •   %.0f%% pierce", caster.School, caster.Damage, caster.Pierce),
			fmt.Sprintf("%.0f%% resist   •   %.0f crit   •   %.0f block", target.Resist, caster.Critical, target.Block))
	}
	return lines
}

// EvaluateActiveOverTimes already spends wards in application order. Walk
// those resolved ticks in the same order so each heal respects the HP cap.
func stackedForecast(p duel.Participant) []string {
	hp := p.HP
	lines := []string{"Combined forecast   •   Active ticks only"}
	for round := 0; hp > 0; round++ {
		var amounts []string
		for _, effect := range p.ActiveDOTs {
			if round >= effect.RoundsLeft {
				continue
			}
			if round >= len(effect.Ticks) || effect.Ticks[round].Tick != round+1 {
				return append(lines, "Incomplete tick forecast")
			}
			amount := int(math.Round(effect.Ticks[round].Damage))
			if effect.IsHeal {
				amounts = append(amounts, "+"+number(amount))
				hp += amount
				if p.MaxHP > 0 {
					hp = min(hp, p.MaxHP)
				}
			} else {
				amounts = append(amounts, "−"+number(amount))
				hp = max(0, hp-amount)
				if hp == 0 {
					break
				}
			}
		}
		if len(amounts) == 0 {
			break
		}
		row := fmt.Sprintf("Tick %d   %s   →   %s HP", round+1, strings.Join(amounts, "  "), number(hp))
		if hp == 0 {
			row += "   •   KO"
		}
		lines = append(lines, row)
	}
	return lines
}

func (b *battleReport) teamLines(selected *combatantReport) []string {
	first := b.snap.Duel.FirstTeam
	var lines []string
	if first != nil {
		lead := "Enemies first"
		if *first == b.units[b.player].unit.TeamID {
			lead = "Allies first"
		}
		lines = append(lines, lead)
	}
	order := append([]*combatantReport(nil), b.order...)
	sort.SliceStable(order, func(i, j int) bool {
		a, c := order[i].unit, order[j].unit
		if a.TeamID != c.TeamID {
			return first != nil && a.TeamID == *first
		}
		return a.SubCircle < c.SubCircle
	})
	for _, u := range order {
		line := u.name + "   •   " + number(u.unit.HP) + " HP"
		if c := u.latest(); c != nil {
			line += fmt.Sprintf("   •   R%d %s", c.action.Round, actionName(c.action))
		}
		lines = append(lines, line)
	}
	if b.planning {
		if draws := b.snap.Draws; draws != nil {
			lines = append(lines, fmt.Sprintf("Your hand   •   %d open slots", draws.OpenSlots))
			for _, set := range []struct {
				label string
				cards []duel.Card
			}{{"Received", draws.Received}, {"Possible draw", draws.Next}} {
				var cards []string
				for _, card := range set.cards {
					if !card.Cloaked && card.Name != "" {
						cards = append(cards, card.Name)
					}
				}
				if len(cards) > 0 {
					lines = append(lines, set.label+"   •   "+strings.Join(cards, ", "))
				}
			}
		}
		lines = append(lines, "Hand forecasts")
		for _, u := range order {
			if u.unit.TeamID != b.units[b.player].unit.TeamID {
				continue
			}
			preds := b.snap.AllyPredictions[u.unit.GID]
			if u.unit.GID == b.player {
				preds = b.snap.Predictions
			}
			for _, pred := range preds {
				if pred.Card.Cloaked || pred.Card.Name == "" {
					continue
				}
				line := u.name + "   •   " + pred.Card.Name
				if pred.Card.EnchantName != "" {
					line += " + " + pred.Card.EnchantName
				}
				lines = append(lines, line)
				for _, t := range pred.Targets {
					if !t.Supported || selected.unit.TeamID != u.unit.TeamID && selected.unit.GID != t.GID {
						continue
					}
					row := b.who(t.GID) + "   " + amountRange(t.Min, t.Max)
					if isHealing(t) {
						row += " heal"
					}
					if t.CriticalChance > 0 {
						row += "   •   Crit " + amountRange(t.CritMin, t.CritMax)
					}
					if t.KillProbability > 0 {
						row += "   •   KO " + chance(100*t.KillProbability)
					}
					if t.InferredResist != nil || t.InferredBlock != nil || t.InferredFlatResist != nil {
						row += "   •   Inferred"
					}
					lines = append(lines, row)
				}
			}
		}
		for _, option := range b.snap.BladeOptions {
			if option.HandIndex < 0 || option.HandIndex >= len(b.snap.Predictions) {
				continue
			}
			card := b.snap.Predictions[option.HandIndex].Card
			if card.Cloaked || card.Name == "" {
				continue
			}
			for _, preview := range option.Previews {
				for _, t := range preview.Targets {
					if !t.Supported {
						continue
					}
					lines = append(lines, "If "+card.Name+" → "+b.who(preview.CasterGID)+" · "+preview.SpellName,
						b.who(t.GID)+"   "+amountRange(t.Min, t.Max)+"   •   Crit "+amountRange(t.CritMin, t.CritMax))
				}
			}
		}
	}
	return lines
}

// The native hover loop keeps this small, immutable snapshot beside the
// hand. Execution has no visible card controls.
func withReport(pid uint32, hand *hoverHand, report *battleReport) *hoverHand {
	if report == nil {
		return hand
	}
	if hand == nil {
		return &hoverHand{pid: pid, report: report}
	}
	if hand.report == report {
		return hand
	}
	next := *hand
	next.report = report
	return &next
}
