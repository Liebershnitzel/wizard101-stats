package main

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"wizoracle/internal/combat"
	"wizoracle/internal/combatdb"
	"wizoracle/internal/duel"
	"wizoracle/internal/live"
	"wizoracle/internal/spelldb"
)

func TestHoverPlanningOnly(t *testing.T) {
	for _, size := range []int{720, 1080, 1440} {
		w := size * 16 / 9
		if handSlot(w, size, w/2, size/2, 7) != 3 || handSlot(w, size, w/2, 0, 7) != -1 || handSlot(w, size, 10, size/2, 2) != -1 {
			t.Fatal(size)
		}
	}
	s := &duel.Snapshot{Duel: &duel.Duel{PhaseName: "Planning", Participants: []duel.Participant{{GID: 3, Name: "Boss", HP: 300}}}, Predictions: []duel.Prediction{
		{Card: duel.Card{Name: "Hit"}, Targets: []duel.TargetPredict{{Supported: true, GID: 3, Min: 100, Max: 150, CritMin: 200, CritMax: 300, CriticalChance: .5, Accuracy: 95}}},
		{Card: duel.Card{Name: "Hidden", Cloaked: true}},
	}}
	h := makeHand(7, s, nil)
	if !strings.Contains(h.cards[0], "Crit 200–300  (50%) on hit   →   0–100 HP") ||
		!strings.Contains(h.cards[0], "Normal 100–150 damage   →   150–200 HP") || h.cards[1] != "" {
		t.Fatal(h)
	}
	s.Duel.PhaseName = "Execution"
	if makeHand(7, s, nil) != nil {
		t.Fatal("stale overlay")
	}
}

func TestHoverHealthStrips(t *testing.T) {
	enemy := duel.Participant{GID: 11, HP: 13898}
	ally := duel.Participant{GID: 22, HP: 8091, MaxHP: 9459}
	hit := previewTarget(enemy, duel.TargetPredict{
		Min: 2000, Max: 3000, CritMin: 14000, CritMax: 14000, CriticalChance: 0.5,
		EvidenceTier: string(combat.TierDecoded),
	})
	heal := previewTarget(ally, duel.TargetPredict{
		SpellType: string(combat.SpellHealing), Min: 2000, Max: 2000,
		EvidenceTier: string(combat.TierInferred),
	})
	if hit.normal != (hoverOutcome{"Hit", "2,000–3,000", "10,898–11,898"}) || hit.critical != (hoverOutcome{"Crit", "14,000", "KO"}) ||
		!heal.heal || heal.normal != (hoverOutcome{"Heal", "~2,000", "9,459"}) {
		t.Fatal(hit, heal)
	}
	h := &hoverHand{
		size: image.Pt(1405, 878),
		frames: map[uint64]image.Rectangle{
			11: image.Rect(100, 0, 233, 75),
		},
		previews: []hoverPreview{{targets: []hoverTarget{heal, hit}}, {effects: "Known effects\n+300 base damage"}},
		bounds:   []image.Rectangle{{}, {}},
	}
	for _, size := range []image.Point{{800, 600}, {1440, 900}, {2560, 1600}, {3440, 1440}, {3840, 2160}} {
		p := hoverPosition{width: size.X, height: size.Y, visible: image.Rectangle{Max: size},
			card: image.Rect(size.X/2-40, size.Y*2/5, size.X/2+40, size.Y*3/5)}
		// Use the same logical aspect ratio as the client for each monitor.
		h.size.X = size.X * h.size.Y / size.Y
		h.frames[22] = image.Rect(h.size.X-303, 793, h.size.X-175, 868)
		labels := h.labels(p)
		if len(labels) != 2 || labels[0].target != heal || labels[1].target != hit {
			t.Fatalf("incorrect health placement at %v: %+v", size, labels)
		}
		for _, label := range labels {
			frame := h.scaleBox(h.frames[label.target.gid], p.width, p.height)
			if label.area.Overlaps(frame.Inset(frame.Dy()/20)) ||
				!label.area.Overlaps(frame.Inset(-frame.Dy())) {
				t.Fatalf("caption displaces or detaches from %v: %v", frame, label.area)
			}
		}
		p.slot = 1
		captions := h.labels(p)
		if len(captions) != 1 || captions[0].first != "+300 base damage" {
			t.Fatal(captions)
		}
		for _, label := range append(labels, captions...) {
			if label.area.Overlaps(p.card) || !label.area.In(p.visible) {
				t.Errorf("misplaced label at %v: %+v", size, label)
			}
		}
	}
}

func TestHoverFourEnemiesLeaveRoomForGameIcons(t *testing.T) {
	h := &hoverHand{size: image.Pt(1405, 878), frames: make(map[uint64]image.Rectangle), previews: make([]hoverPreview, 1)}
	for i := 0; i < 4; i++ {
		gid := uint64(i + 1)
		h.frames[gid] = image.Rect(100, 0, 233, 75).Add(image.Pt(312*i, 0))
		h.previews[0].targets = append(h.previews[0].targets, hoverTarget{gid: gid, normal: hoverOutcome{label: "Hit"}, critical: hoverOutcome{label: "Crit"}})
	}
	for _, size := range []image.Point{{1440, 900}, {2560, 1600}, {3840, 2400}} {
		p := hoverPosition{width: size.X, height: size.Y, visible: image.Rectangle{Max: size}}
		labels := h.labels(p)
		if len(labels) != 4 {
			t.Fatalf("expected all four targets, got %v", labels)
		}
		for i, label := range labels {
			// Includes the expanded wizard, fist and shield bar below HP.
			plate := image.Rect(34+312*i, 0, 229+312*i, 115)
			reserved := h.scaleBox(plate, p.width, p.height)
			if !label.area.In(p.visible) || label.area.Min.X < reserved.Max.X || label.area.Max.Y > reserved.Max.Y ||
				i > 0 && labels[i-1].area.Overlaps(reserved) {
				t.Errorf("%v caption %v crosses game strip %v", size, label.area, reserved)
			}
		}
	}
}

func TestHoverScanCompletesDuringUnchangedTurn(t *testing.T) {
	snap := &duel.Snapshot{
		Duel:        &duel.Duel{PhaseName: "Planning"},
		Predictions: []duel.Prediction{{Card: duel.Card{Name: "Deer Knight"}}},
	}
	controls := combatControls{pending: make(chan duel.CombatUI)}
	if controls.hover(7, nil, snap, nil, nil) != nil {
		t.Fatal("guessed before discovery finished")
	}
	controls.pending = nil
	hand := controls.hover(7, nil, snap, nil, nil)
	if hand == nil || !strings.Contains(hand.cards[0], "Estimated slot 1") {
		t.Fatal("missing fallback after scan")
	}
	if controls.hover(7, nil, snap, nil, hand) != hand {
		t.Fatal("rebuilt the unchanged forecast")
	}
	snap.Duel.PhaseName = "Execution"
	if controls.hover(7, nil, snap, nil, hand) != nil {
		t.Fatal("reused a cached forecast after planning")
	}
}

func TestHoverLiveForecast(t *testing.T) {
	db := builtInDemoSpellDB()
	d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Round: 2, Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, Name: "Wizard", HP: 800, MaxHP: 1000, Hand: []duel.Card{
			{TemplateID: 101, EnchantID: 2001}, {TemplateID: 102}, {TemplateID: 103}, {TemplateID: 104}, {TemplateID: 105}, {TemplateID: 107}, {TemplateID: 2001},
		}},
		{GID: 2, TeamID: 1, Name: "Boss", HP: 2000, Stats: duel.Stats{StatResist: 20}},
		{GID: 3, TeamID: 1, Name: "Minion", HP: 50},
		{GID: 4, TeamID: 1, Name: "Hidden", HP: 300, Untargetable: true},
		{GID: 5, TeamID: 1, Name: "Defeated"},
	}}
	s := live.NewEngine(db, nil, nil).ProcessSnapshot(d, 1)
	h := makeHand(1, s, db)
	for i, required := range [][]string{
		{"Estimated slot 1", "Helephant + Epic", "Boss", "Minion", "75% accuracy", "75% KO", "→   0 HP", "+300 enchant", "×0.8 resist"},
		{"Return to caster", "Normal 175"},
		{"Wizard", "860 healing", "1000 HP"},
		{"total damage", "Now 65", "Ticks 90 + 90 + 90", "DoT total 270"},
		{"Normal hits 65 + 390"},
		{"Forecast unavailable"},
		{"+300 base damage"},
	} {
		got := h.cards[i]
		for _, want := range required {
			if !strings.Contains(got, want) {
				t.Errorf("slot %d missing %q in\n%s", i+1, want, got)
			}
		}
		if strings.Contains(got, "Hidden") || strings.Contains(got, "Defeated") {
			t.Errorf("ineligible target in %s", got)
		}
	}
	if strings.Contains(h.cards[2], " KO") || strings.Contains(h.cards[2], "Boss") {
		t.Error(h.cards[2])
	}
}

func TestHoverCriticalAbsorbTiming(t *testing.T) {
	spell := combat.Spell{School: combat.SchoolDeath, Type: combat.SpellDamageOverTime,
		OverTime: &combat.OverTimeSpec{TotalMax: 300, NumRounds: 3}}
	target := combat.Target{Effects: []combat.Effect{{Kind: combat.Absorb, Name: "Armor", Amount: 150}}}
	f, err := combat.ForecastSpell(spell, combat.Caster{Level: 100, Critical: 100}, target, combat.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	lines := targetLines(duel.Participant{HP: 1000}, duel.TargetPredict{Forecast: &f, CriticalChance: f.CriticalChance})
	for tick, expected := range []string{"Crit spent   Armor", "Normal spent   Armor"} {
		index := slices.Index(lines, expected)
		if index < 1 || !strings.HasPrefix(lines[index-1], fmt.Sprintf("After tick %d ", tick+1)) {
			t.Fatalf("wrong absorb timing: %v", lines)
		}
	}
}

func TestHoverDeerKnight(t *testing.T) {
	f, err := combat.ForecastSpell(combat.Spell{School: combat.SchoolDeath, Type: combat.SpellDamageOverTime, Enchant: 300,
		OverTime: &combat.OverTimeSpec{HasInitial: true, InitialMin: 300, InitialMax: 300, TotalMax: 270, NumRounds: 3}},
		combat.Caster{Level: 161, Damage: 128, FlatDamage: 27, Critical: 651, Pierce: 26,
			Effects: []combat.Effect{{Kind: combat.Charm, Amount: -25}}},
		combat.Target{Resist: 35, Block: 198}, combat.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(forecastDetails(&f, f.CriticalChance), "\n")
	target := previewTarget(duel.Participant{GID: 1, HP: 2000}, duel.TargetPredict{
		Forecast: &f, Min: f.NormalMin, Max: f.NormalMax, CritMin: f.CritMin, CritMax: f.CritMax,
		CriticalChance: f.CriticalChance, EvidenceTier: string(combat.TierDecoded),
	})
	wantRows := []pulseRow{
		{"Now", "717", "1,091"}, {"Tick 1", "223", "340"}, {"Tick 2", "223", "340"}, {"Tick 3", "223", "340"},
		{"DoT", "669", "1,020"}, {"Total", "1,386", "2,111"}, {"HP left", "614", "KO"},
	}
	if target.schedule == nil || !slices.Equal(target.schedule.rows, wantRows) {
		t.Fatalf("wrong DoT schedule %+v", target.schedule)
	}
	details := strings.Join(targetLines(duel.Participant{HP: 2000}, duel.TargetPredict{Forecast: &f, CriticalChance: f.CriticalChance}), "\n")
	for _, line := range []string{"After hit   1283 HP   •   Crit 909 HP", "After tick 2   837 HP   •   Crit 229 HP", "After tick 3   614 HP   •   Crit 0 HP"} {
		if !strings.Contains(details, line) {
			t.Errorf("missing %q in %s", line, details)
		}
	}
	for _, want := range []string{
		"Normal   Now 717   •   Ticks 223 + 223 + 223   •   DoT total 669",
		"Crit   Now 1091   •   Ticks 340 + 340 + 340   •   DoT total 1020",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
}

func TestHoverPureDoTWithChangingTicks(t *testing.T) {
	ot := &combat.OverTimeForecast{}
	for i := 1; i <= 12; i++ {
		ot.Ticks = append(ot.Ticks, combat.TickForecast{Forecast: combat.Forecast{NormalMin: float64(i), NormalMax: float64(i + 1)}})
	}
	target := previewTarget(duel.Participant{GID: 1, HP: 100}, duel.TargetPredict{
		Forecast: &combat.Forecast{OverTime: ot}, Min: 78, Max: 90, EvidenceTier: string(combat.TierDecoded),
	})
	s := target.schedule
	if !s.hasRanges || s.rows[0] != (pulseRow{"Tick 1", "1–2", ""}) || s.rows[11] != (pulseRow{"Tick 12", "12–13", ""}) {
		t.Fatalf("unexpected ticks %+v", s)
	}
	var all []pulseRow
	_, _, pages := s.page(200, 0)
	for i := 0; i < pages; i++ {
		pulses, totals, _ := s.page(200, i)
		all = append(all, pulses...)
		if !slices.Equal(totals, []pulseRow{{"Total", "78–90", ""}, {"HP left", "10–22", ""}}) {
			t.Fatalf("missing totals on page %d: %v", i, totals)
		}
	}
	if !slices.Equal(all, s.rows[:12]) {
		t.Fatalf("dropped pulses %v", all)
	}
}

func TestHoverDoTLayout(t *testing.T) {
	ot := &combat.OverTimeForecast{Initial: &combat.TickForecast{}, Ticks: make([]combat.TickForecast, 3)}
	h := &hoverHand{frames: make(map[uint64]image.Rectangle), previews: make([]hoverPreview, 1)}
	for gid := uint64(1); gid <= 4; gid++ {
		target := previewTarget(duel.Participant{GID: gid, HP: 4436}, duel.TargetPredict{
			Forecast: &combat.Forecast{OverTime: ot}, Min: 2363, Max: 2363, CritMin: 3121, CritMax: 3121, CriticalChance: .74,
		})
		h.previews[0].targets = append(h.previews[0].targets, target)
	}
	for _, size := range []image.Point{{800, 600}, {1440, 900}, {2560, 1600}, {3440, 1440}, {3840, 2160}} {
		h.size = image.Pt(size.X*878/size.Y, 878)
		for i := 0; i < 4; i++ {
			h.frames[uint64(i+1)] = image.Rect(100, 0, 233, 75).Add(image.Pt(i*(h.size.X-157)/4, 0))
		}
		p := hoverPosition{width: size.X, height: size.Y, visible: image.Rectangle{Max: size},
			card: image.Rect(size.X/2-50, size.Y*2/5, size.X/2+50, size.Y*3/5)}
		labels := h.labels(p)
		if len(labels) != 4 {
			t.Fatalf("missing DoT targets at %v: %v", size, labels)
		}
		for i, l := range labels {
			if l.target.schedule == nil || l.area.Overlaps(p.card) || !l.area.In(p.visible) || l.area.Dx() < 100 {
				t.Fatalf("misplaced DoT at %v: %+v", size, l)
			}
			pulses, totals, pages := l.target.schedule.page(l.area.Dy(), 0)
			if len(pulses) != 4 || len(totals) != 3 || pages != 1 {
				t.Errorf("incomplete Deer Knight tab at %v", size)
			}
			for _, other := range labels[:i] {
				if l.area.Overlaps(other.area) {
					t.Errorf("overlapping DoTs at %v: %v %v", size, l.area, other.area)
				}
			}
			for _, frame := range h.frames {
				frame.Min.X -= 66
				frame.Max.X -= 4
				frame.Max.Y = 115
				if l.area.Overlaps(h.scaleBox(frame, p.width, p.height)) {
					t.Errorf("DoT covers icons at %v: %v", size, l.area)
				}
			}
		}
	}
}

func TestHoverSingleTick(t *testing.T) {
	ot := &combat.OverTimeForecast{Ticks: []combat.TickForecast{{Forecast: combat.Forecast{NormalMin: 45, NormalMax: 45}}}}
	target := previewTarget(duel.Participant{HP: 60}, duel.TargetPredict{Forecast: &combat.Forecast{OverTime: ot}, Min: 45, Max: 45, EvidenceTier: string(combat.TierInferred)})
	if !slices.Equal(target.schedule.rows, []pulseRow{{"Tick 1", "45", ""}, {"Total", "~45", ""}, {"HP left", "15", ""}}) {
		t.Fatalf("single tick: %+v", target.schedule)
	}
}

func TestHoverHealOverTime(t *testing.T) {
	p := duel.Participant{Name: "Ally", HP: 750, MaxHP: 1000}
	f, err := combat.ForecastSpell(combat.Spell{Type: combat.SpellHealOverTime, School: combat.SchoolLife,
		OverTime: &combat.OverTimeSpec{IsHeal: true, HasInitial: true, InitialMin: 50, InitialMax: 50, TotalMin: 90, TotalMax: 90, NumRounds: 3}},
		combat.Caster{HealOut: 20, Critical: 100, Level: 50}, combat.Target{HP: 750}, combat.DefaultRules())
	if err != nil {
		t.Fatal(err)
	}
	pred := duel.TargetPredict{Supported: true, Forecast: &f, Min: f.NormalMin, Max: f.NormalMax, CritMin: f.CritMin, CritMax: f.CritMax,
		CriticalChance: f.CriticalChance, Accuracy: f.Accuracy}
	got := strings.Join(targetLines(p, pred), "\n")
	rows := previewTarget(p, pred).schedule.rows
	if rows[4] != (pulseRow{"HoT", "108", "216"}) || rows[6] != (pulseRow{"HP left", "918", "1,000"}) {
		t.Fatalf("healing tab: %v", rows)
	}
	for _, want := range []string{"168 total healing", "918 HP", "1000 HP", "Now 60/120", "Ticks 36/72 + 36/72 + 36/72", "×1.2 outgoing"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	if strings.Contains(got, " KO") {
		t.Error(got)
	}
	p.MaxHP = 0
	if hpAfter(p, 50, 70, true) != "HP cap unknown" {
		t.Fatal("invented max HP")
	}
}

func TestHoverSupportPreview(t *testing.T) {
	db := builtInDemoSpellDB().Database
	db.Spells = append(db.Spells,
		&combatdb.Spell{TemplateID: 400, Name: "Fireblade", Effects: []*combatdb.Effect{
			{Type: "kModifyOutgoingDamage", DamageSchool: "Fire", Param: 35, Target: "kFriendlySingle"},
		}},
		&combatdb.Spell{TemplateID: 401, Name: "Sharpen", Effects: []*combatdb.Effect{{Type: "kModifyCardOutgoingDamage", Param: 10}}},
		&combatdb.Spell{TemplateID: 402, Name: "Prism", Effects: []*combatdb.Effect{{Type: "kModifyIncomingDamageType", DamageSchool: "Fire", Param: 72777, Target: "kEnemySingle"}}},
	)
	spells := spelldb.New(db)
	d := &duel.Duel{DuelID: 1, PhaseName: "Planning", Participants: []duel.Participant{
		{GID: 1, IsPlayer: true, Name: "Wizard", HP: 800, SubCircle: 4, Hand: []duel.Card{
			{TemplateID: 400, EnchantID: 401}, {TemplateID: 402}, {Name: "Unmatched"},
		}},
		{GID: 2, IsPlayer: true, Name: "Friend", HP: 750, SubCircle: 5, Hand: []duel.Card{{TemplateID: 101}}},
		{GID: 3, TeamID: 1, Name: "Boss", HP: 1500},
	}}
	s := live.NewEngine(spells, nil, nil).ProcessSnapshot(d, 1)
	h := makeHand(1, s, spells)
	for _, want := range []string{"One ally", "+45% Fire outgoing damage", "If Friend casts Helephant on Boss", "Normal 625–705  →  906–1022"} {
		if !strings.Contains(h.cards[0], want) {
			t.Errorf("missing %s in\n%s", want, h.cards[0])
		}
	}
	if !strings.Contains(h.cards[1], "Fire → Ice prism") || !strings.Contains(h.cards[2], "Forecast unavailable") ||
		spells.SpellByTemplateID(400).Effects[0].Param != 35 {
		t.Fatalf("missing support info or modified template: %+v", h)
	}
}

func TestHoverBoundsAndLayout(t *testing.T) {
	h := &hoverHand{cards: []string{"Estimated slot 1", "Estimated slot 2"}}
	boxes := []image.Rectangle{image.Rect(60, 30, 175, 175), image.Rect(165, 30, 280, 175)}
	h.setBounds(1280, 720, boxes)
	boxes[0] = image.Rectangle{}
	if slot, box := h.match(1280, 720, 65, 70); slot != 0 || box.Min.X != 60 || h.cards[0] != "Slot 1" {
		t.Fatalf("missing measured hit %d %v", slot, box)
	}
	for _, query := range [][3]int{{1280, 170, 45}, {1280, 640, 400}, {1400, 65, 70}, {1280, 280, 45}} {
		if slot, _ := h.match(query[0], 720, query[1], query[2]); slot != -1 {
			t.Fatal("ambiguous, missed or resized bounds guessed", query)
		}
	}
	h.setBounds(1280, 720, nil)
	if slot, _ := h.match(1280, 720, 640, 400); slot != -1 {
		t.Fatal("empty measurement guessed a slot")
	}
	h.setBounds(1848, 773, []image.Rectangle{image.Rect(1059, 345, 1123, 441), image.Rect(925, 345, 989, 441)})
	for x, want := range map[int]int{2030: 0, 1900: -1, 1781: 1} {
		if slot, _ := h.match(3440, 1440, x, 730); slot != want {
			t.Fatalf("ultrawide x=%d got slot %d, want %d", x, slot, want)
		}
	}
	h = &hoverHand{cards: make([]string, 7)}
	for _, size := range []image.Point{{1024, 576}, {1280, 720}, {1920, 1080}} {
		for i := 0; i < 7; i++ {
			x := size.X/2 + (i-3)*slotWidth(size.X, size.Y, 7)
			slot, card := h.match(size.X, size.Y, x, size.Y/2)
			panel := panelLayout(image.Rectangle{Max: size}, card, 96, 22)
			panel.setLines(make([]string, 22))
			if slot != 6-i || panel.pitch < 15 || panel.area.Overlaps(card) || !panel.area.In(image.Rectangle{Max: size}) || panel.area.Dy() < panel.pitch*22 {
				t.Fatalf("size %v slot %d card %v panel %+v", size, slot, card, panel)
			}
		}
	}
	if panel := panelLayout(image.Rect(0, 0, 640, 480), image.Rect(40, 10, 610, 470), 96, 12); !panel.area.Empty() {
		t.Fatal("impossible fit should hide HUD", panel)
	}
}

func TestHoverDisplayScaling(t *testing.T) {
	h := hoverHand{cards: make([]string, 7)}
	for _, size := range []image.Point{
		{640, 480}, {800, 600}, {1024, 576}, {1280, 720}, {1366, 768}, {1920, 1080},
		{1920, 1200}, {1080, 1920}, {2560, 1440}, {3440, 1440}, {3840, 2160}, {5120, 1440}, {7680, 4320},
	} {
		view := image.Rectangle{Max: size}
		logical := image.Pt(size.X/2, size.Y/2)
		boxes := make([]image.Rectangle, 7)
		step := min(logical.X/9, logical.Y/10)
		for i := range boxes {
			x, y := logical.X/2+(3-i)*step, logical.Y/2
			boxes[i] = image.Rect(x-step/2+1, y-step, x+step/2-1, y+step)
		}
		h.setBounds(logical.X, logical.Y, boxes)
		for i, box := range boxes {
			cursor := box.Min.Add(box.Max)
			slot, card := h.match(size.X, size.Y, cursor.X, cursor.Y)
			if slot != i {
				t.Fatalf("%v slot %d matched %d", size, i, slot)
			}
			for _, dpi := range []int{96, 120, 144, 168, 192, 240, 288, 384} {
				panel := panelLayout(view, card, dpi, 30)
				panel.setLines(make([]string, 30))
				if panel.area.Empty() || !panel.area.In(view) || panel.area.Overlaps(card) || panel.pitch < 13 {
					t.Fatalf("%v at %d DPI, slot %d: %+v", size, dpi, i, panel)
				}
			}
		}
	}
}

func TestHoverContinuedTargets(t *testing.T) {
	panel := hoverPanel{rows: 3}
	targets := []hoverTarget{{name: "#1 Hunter"}, {name: "#2 Hunter"}}
	lines := []string{"#1 Hunter  •  900 HP", "Normal", "Crit", "Tick 1", "Tick 2",
		"#2 Hunter  •  800 HP", "Normal", "Crit", "Tick 1"}
	panel.setLines(panel.withTargetHeadings(lines, targets))
	for i, want := range []string{
		"#1 Hunter  •  900 HP\nNormal\nCrit",
		"#1 Hunter  •  continued\nTick 1\nTick 2",
		"#2 Hunter  •  800 HP\nNormal\nCrit",
		"#2 Hunter  •  continued\nTick 1",
	} {
		if got := panel.page(i); got != want {
			t.Errorf("page %d = %q, want %q", i, got, want)
		}
	}
}

func TestHoverChangingMonitorAndPagination(t *testing.T) {
	card := image.Rect(1880, 975, 2010, 1200)
	view := image.Rect(0, 0, 3840, 2160)
	low := panelLayout(view, card, 96, 8)
	high := panelLayout(view, card, 192, 8)
	if high.pitch <= low.pitch || high.area.Dx() <= low.area.Dx() {
		t.Fatalf("DPI scaling: %+v %+v", low, high)
	}
	for _, visible := range []image.Rectangle{image.Rect(0, 0, 1920, 1080), image.Rect(1920, 520, 3840, 1920)} {
		panel := panelLayout(visible, card, 144, 100)
		lines := strings.Split(strings.Repeat("crit\n", 99)+"last target", "\n")
		panel.setLines(lines)
		if panel.area.Empty() || !panel.area.In(visible) || panel.area.Overlaps(card) {
			t.Fatalf("spanning displays %+v", panel)
		}
		last := (len(lines) - 1) / panel.rows
		if !strings.Contains(panel.page(last), "last target") || panel.page(last+1) != panel.page(0) {
			t.Fatal("missing forecast lines or page rotation")
		}
	}
}
