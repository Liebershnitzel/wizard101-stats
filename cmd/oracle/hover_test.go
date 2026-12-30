package main

import (
	"image"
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
	for _, want := range []string{
		"Normal   Now 717   •   Ticks 223 + 223 + 223   •   DoT total 669",
		"Crit   Now 1091   •   Ticks 340 + 340 + 340   •   DoT total 1020",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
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
		last := (len(lines) - 1) / (panel.rows - 1)
		if !strings.Contains(panel.page(last), "last target") || panel.page(last+1) != panel.page(0) {
			t.Fatal("missing forecast lines or page rotation")
		}
	}
}
