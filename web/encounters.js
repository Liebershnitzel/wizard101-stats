// Encounter rules come from the linked guides. Keep variant-specific rules
// on exact templates so rematches don't inherit the original boss's cheats.
const central = slug => "https://wiki.wizard101central.com/wiki/Creature:" + slug;
const novus = slug => "https://spiraltracker.com/novus/enemies/" + slug;

export const encounters = [
  {
    title: "Aeon of Atavus", place: "Novus · Nucleus Gallery · Manticore’s Madness",
    sources: [central("Atavus_Monquistan"), "https://finalbastion.com/wizard101-guides/w101-dungeons-boss-guides/wizard101-aeon-of-atavus-guide/"],
    rules: [
      ["Opening & late joins", "Aeon devours the whole party, strips hanging effects and forces a pass. A new wizard joining can restart this sequence."],
      ["Next round", "Everyone returns in the same polymorph for up to 20 rounds. Defeat any one boss to return the party to normal."],
      ["Best target by form", "Dog → Dog, Unicorn → Monquistan, Monquistan → Pingouin, Pingouin → Unicorn. Focus the same boss to end the transformation early."],
      ["Laser", "Aeon periodically hits everyone for 750 base Shadow damage. The triggering boss supplies the damage and pierce bonuses."],
      ["Victory", "Defeat all four bosses. Aeon falls in the ending cutscene."],
    ],
    enemies: [
      {
        id: 1577609, name: "Atavus Monquistan", school: "Fire / Myth", hp: 15950,
        rules: [["Devour trigger", "Calls Aeon when a wizard joins. If Monquistan falls, the first remaining enemy takes over."]],
        spells: ["You're but a Dot", "Brimstone Revenant", "Inferno Salamander", "Fire Dragon", "Rain of Fire", "A gift for you", "Keeper of the Flame", "Mythic Fuel", "Punklops", "Noble Humongofrog", "I am Blessed!", "Sun Trap"],
        source: novus("atavus-monquistan"),
      },
      {
        id: 1577610, name: "Atavus Pingouin", school: "Ice / Death", hp: 19490,
        spells: ["I Spit at Storms!", "Celestial Intervention", "Handsome Fomori", "Reindeer Knight", "Blizzard", "Rotten Sole", "Threefold Fever", "Deer Knight", "Lord of Night", "Scarecrow", "Star Shield", "Tres Powerful"],
        source: novus("atavus-pingouin"),
      },
      { id: 1551352, name: "Atavus Dog", school: "Balance", hp: 17720 },
      {
        id: 1577611, name: "Atavus Unicorn", school: "Storm / Life", hp: 14175,
        spells: ["A Perfect Blade!", "Tempest", "Storm Beetle", "Beary Surprise", "Catch of the Day", "Ha-ha! A 1-Up!", "Sprite", "Luminous Weaver", "Goat Monk", "Forest Lord", "Gnomes!", "Chaos to Perfection", "Star Blade"],
        source: novus("atavus-unicorn"),
      },
    ],
  },
  {
    title: "Mad Maxine", place: "Novus · La Ville Rose · Maxine’s Office",
    sources: [central("Maxine_Rockhoppierre")],
    rules: [
      ["First phase", "Defeat the Aberrant Pinguoins first. A third wizard joining mid-fight can fill empty enemy slots with more minions."],
      ["Minions defeated", "Maxine summons Aberrant Maxine and begins casting Frenzy every four rounds."],
    ],
    enemies: [
      { id: 1569503, name: "Maxine Rockhoppierre", hp: 14595, rules: [["Round 1", "Maxine opens with an unremovable 200% Brace aura."]] },
      {
        id: 1588174, name: "Aberrant Maxine", hp: 14593, school: "Shadow",
        rules: [["Summoned boss", "Spiral Tracker lists no personal cheats for this form."]],
        spells: ["Colossafrog", "Equalize", "Spectral Blast", "Lord of Night", "Ship of Fools", "Gravestorm", "Scarecrow", "Justiceblade"],
        source: novus("aberrant-maxine"),
      },
    ],
  },
  {
    title: "Basil the Brigand", place: "Novus · Puerto Nuovo · Saboteur Cave",
    sources: [novus("basil-the-brigand")],
    enemies: [{
      id: 1569393, name: "Basil the Brigand", hp: 13265, school: "Death",
      rules: [["Global, blade or trap", "Either team can trigger an occasional Plague, Mass Weakness, Tower Shield, Legion Shield or Frozen Armor. Some shields are protected. Prisms are exempt."]],
      spells: ["Dark Tribute", "Deathblade", "Mass Feint", "Banshee", "Headless Horseman", "Death Ninja Pig", "Monster Mash", "Death Seraph", "Rotting Fomori", "King Artorius", "Spirit Blade", "Virulence"],
    }],
  },
  {
    title: "Dasein Duelist", place: "Novus · Nucleus Gallery", sources: [central("Dasein_Duelist")],
    rules: [["Extra lives", "The first defeat restores 50% HP and triggers Meteor Strike. The second restores 25% and triggers Rain of Fire. Doom and Gloom cannot limit the first revive."]],
    enemies: [{ id: 1569467, name: "Dasein Duelist", hp: 15320, rules: [["Trap cast", "Hammer of Thor deals 475 Fire to the caster and clears his own traps and blades, including protected traps."]] }],
  },
  {
    title: "Rententen", place: "Novus · La Ville Rose · Sournois Pas", sources: [central("Rententen")],
    rules: [["Legendary Spy", "Defeat or beguile all the minions. The party gets Legendary Spy next round. Use it before attacking."]],
    enemies: [{ id: 1577336, name: "Rententen", hp: 14595, rules: [
      ["Damage taken", "Rententen heals to full even after lethal damage outside the attack window."],
      ["Attack window", "After Legendary Spy, hit during the Snowball Barrage aura. The aura disappears at the end of the round."],
    ] }],
  },
  {
    title: "The Final Nightmare · Standard", place: "Wallaru · The Dreaming",
    sources: ["https://spiraltracker.com/wallaru/enemies/freddie-kroaker-standard"],
    rules: [
      ["Opening & late joins", "Each wizard gets a school dispel. One wizard gets Nightmare Prone and takes an extra attack at each round end while marked."],
      ["Every second round", "Freddie gains Growth. With three Growth charms at round end, Skeletal Dragon hits everyone for 40% of max HP. Impair and Enfeeble cannot prevent it."],
    ],
    enemies: [{ id: 1619168, name: "Freddie Kroaker", rules: [
      ["Healing", "A heal, healing blade, healing global or outgoing healing aura clears Freddie’s charms and the caster’s wards, including Nightmare Prone."],
      ["All-allies spells", "Freddie gives every wizard another dispel matching their school."],
    ] }],
  },
  {
    title: "The Final Nightmare · Challenge", place: "Wallaru · The Dreaming",
    sources: [central("Freddie_Kroaker_(Challenge)")],
    rules: [
      ["Round 1", "Freddie places a school dispel on everyone and marks a random wizard with Nightmare Prone."],
      ["Round 3 onward", "Growth and school dispels return each round unless his cheats cleared Growth last turn. Three Growth charms at round end trigger a 1,000,000 damage team hit."],
    ],
    enemies: [{ id: 1628617, name: "Freddie Kroaker", rules: [
      ["Healing", "A heal, healing blade, healing global or outgoing healing aura clears his charms and the recipient’s wards."],
      ["All-allies spells", "Freddie casts Equalize to cap damage at 3,000."],
    ] }],
  },
  {
    title: "Aberrant Paradox · Standard", place: "Karamelle · Karamelle City",
    sources: [central("Aberrant_Paradox_(Standard)")],
    rules: [
      ["Rotating global", "The first global lasts two rounds, then each lasts three. It boosts one school and weakens its opposite. Balance weakens every other school."],
      ["Hand disruption", "Each rotation adds a harmful, undiscardable card. Reshuffle cannot remove it. Replacing the bubble yourself restores the previous one."],
    ],
    enemies: [{ id: 1505840, name: "Aberrant Paradox", rules: [["Late join", "Ra hits the late wizard for 25% of maximum HP through wards and resist."]] }],
  },
  {
    title: "The Shadow Palace", place: "Khrysalis · Morganthe’s Chamber",
    sources: [central("Morganthe_(Death)")],
    rules: [
      ["Every fourth round", "At round start Shadow Morganthe hits the party for 600 Shadow. Ice initiates the attack, then Death or Storm can take over."],
      ["Prisms & globals", "Death removes prisms and puts a one-round DoT on herself. Storm puts a DoT on herself when a global is cast."],
    ],
    enemies: [1283364, 1283365, 1283366, 1283367].map(id => ({ id, name: "Morganthe" })),
  },
  {
    title: "Grandfather Spider", place: "Mirage · North Time Dunes",
    sources: [central("Grandfather_Spider")],
    rules: [
      ["Round 1", "A Spiderling joins and intercepts 90% starting next round. A replacement arrives three rounds after defeat, up to one summon per wizard."],
      ["Every third round", "At round end Spider switches which side acts first."],
    ],
    enemies: [{ id: 1384906, name: "Grandfather Spider", rules: [["Join after round 2", "The new wizard takes 2,000 Shadow damage and loses three pips."]] }],
  },
  {
    title: "Castle Darkmoor", place: "Darkmoor · Graveyard", sources: [central("Malistaire_the_Undying_(Shadow)")],
    rules: [["Second form", "After the first defeat Malistaire returns as Haunted Malistaire."]],
    enemies: [{ id: 1336035, name: "Malistaire the Undying", rules: [
      ["Universal buffs", "Malistaire steals universal damage blades and universal positive damage wards."],
      ["Universal debuffs", "He cleanses universal traps such as Feint and universal negative charms. Mass Feint is exempt."],
      ["Weakness", "Empower deals 300 Death to himself and grants three pips."],
    ] }],
  },
  {
    title: "The Devourer", place: "Catacombs · Edge of the Spiral", sources: [central("The_Devourer")],
    rules: [
      ["Round 1", "Three random Bile minions join."],
      ["After rounds 1 and 6", "A random wizard is devoured, loses unprotected wards, charms and auras, and must pass while untargetable. Joining late also triggers Devour."],
    ],
    enemies: [{ id: 1489250, name: "The Devourer", rules: [["Feint", "He removes the last two traps. Indemnity can protect Feint. The Balance version is exempt."]] }],
  },
];
