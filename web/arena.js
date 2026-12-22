import {
  adaptEngineForecast, applyHydration, combatRequest, forecast, forecastKey, isEngineForecast, pipValue, spells,
} from "./forecast.js";

const $ = id => document.getElementById(id);
const icon = name => `<svg class="icon" aria-hidden="true"><use href="#${name}"/></svg>`;
const schoolIcon = school => `<img src="art/${school.toLowerCase()}.webp" alt="${school}">`;
const int = n => Math.round(n).toLocaleString("en-US");
const range = ([a, b]) => int(a) === int(b) ? int(a) : `${int(a)}&ndash;${int(b)}`;
const trimNumber = (n, digits = 2) => {
  const value = Number(Number(n).toFixed(digits));
  return Object.is(value, -0) ? "0" : value.toLocaleString("en-US", { maximumFractionDigits: digits });
};
const percentText = n => `${trimNumber(n)}%`;
const probabilityText = fraction => percentText(fraction * 100);
const signed = n => `${n > 0 ? "+" : n < 0 ? "&minus;" : ""}${trimNumber(Math.abs(n))}%`;
const escapeHTML = value => String(value).replace(/[&<>"]/g, character =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[character]));
const enemyIds = ["nightshade", "guard"];
const spellById = id => spells.find(card => card.id === id);

// Each practice round is a separate, editable snapshot. Previewing never spends a pip.
const timeline = [
  { normal: 2, power: 1, hp: 1520, blade: 0, weakness: 0, shield: 0, trap: 0, pips: [1, 1],
    event: "The duel opens. Your Fire wizard has two regular pips and one power pip." },
  { normal: 2, power: 2, hp: 1380, blade: 45, weakness: 0, shield: 0, trap: 0, pips: [2, 2],
    event: "Fireblade is active. You gain a power pip and take 140 damage." },
  { normal: 3, power: 2, hp: 1180, blade: 45, weakness: 20, shield: 50, trap: 0, pips: [3, 1],
    event: "A shield protects Lord Nightshade. Weakness reduces your next hit. You take 200 damage." },
  { normal: 3, power: 3, hp: 1015, blade: 45, weakness: 20, shield: 50, trap: 30, pips: [1, 2],
    event: "A trap is set on Lord Nightshade. You gain a power pip and take 165 damage." },
  { normal: 4, power: 3, hp: 905, blade: 45, weakness: 0, shield: 50, trap: 30, pips: [2, 3],
    event: "Weakness clears. You take 110 damage and draw Phoenix in place of Fire Cat." },
];

function scenario(turn) {
  return {
    wizard: {
      id: "wizard", name: "You", role: "Fire", school: "Fire", max: 1520, hp: turn.hp,
      normal: turn.normal, power: turn.power, blade: turn.blade, weakness: turn.weakness,
      damage: 32, pierce: 10, accuracy: 15, enchant: 0,
    },
    nightshade: {
      id: "nightshade", name: "Lord Nightshade", role: "Boss", school: "Death", max: 690, hp: 690,
      normal: turn.pips[0], power: 0, shield: turn.shield, trap: turn.trap,
      resist: { Death: 50, Life: -20 }, crit: 1.65,
    },
    guard: {
      id: "guard", name: "Field Guard", role: "Minion", school: "Storm", max: 395, hp: 395,
      normal: turn.pips[1], power: 0, shield: 0, trap: 0, resist: { Storm: 10 }, crit: 1.85,
    },
    hand: [turn === timeline.at(-1) ? "phoenix" : "fire-cat", "storm-shark", "helephant", "blizzard",
      "sunbird", "banshee", "centaur"].map(spellById),
  };
}
const rounds = timeline.map(scenario);
let current = 2;
let target = "nightshade";
let pinned = "helephant";
let preview = null;
let view = "math";
const round = () => rounds[current];
const active = () => spellById(preview ?? pinned);
const dialog = $("dialog");

// Engine responses are immutable and keyed by the complete POST body. A miss
// renders the synchronous local mirror immediately, then this cache is filled
// and updatePreview() is called when the canonical Go result arrives.
const engineCache = new Map();
const enginePending = new Set();
const engineTransport = typeof fetch === "function" && /^https?:$/.test(window.location.protocol);
const ENGINE_CACHE_LIMIT = 160;
const ENGINE_RETRY_MS = 15000;
let engineOffline = !engineTransport;
let engineRetryAt = 0;

function canUseEngine() {
  if (!engineTransport) return false;
  if (engineOffline && engineRetryAt && Date.now() >= engineRetryAt) {
    engineOffline = false;
    engineRetryAt = 0;
  }
  return !engineOffline;
}

function rememberEngineForecast(key, value) {
  if (engineCache.has(key)) engineCache.delete(key);
  engineCache.set(key, value);
  while (engineCache.size > ENGINE_CACHE_LIMIT) {
    engineCache.delete(engineCache.keys().next().value);
  }
}

function requestEngineForecast(key, request) {
  if (engineCache.has(key) || enginePending.has(key) || !canUseEngine()) return;
  enginePending.add(key);
  fetch("/api/forecast", {
    method: "POST",
    headers: { "Accept": "application/json", "Content-Type": "application/json" },
    credentials: "same-origin",
    cache: "no-store",
    body: JSON.stringify(request),
  }).then(response => {
    if (!response.ok) throw new Error(`forecast HTTP ${response.status}`);
    return response.json();
  }).then(data => {
    if (!isEngineForecast(data)) throw new Error("forecast response did not match internal/combat");
    rememberEngineForecast(key, data);
    engineOffline = false;
    engineRetryAt = 0;
  }).catch(() => {
    engineOffline = true;
    engineRetryAt = Date.now() + ENGINE_RETRY_MS;
  }).finally(() => {
    enginePending.delete(key);
    updatePreview();
  });
}

function forecastFor(spell, wizard, enemy) {
  const request = combatRequest(spell, wizard, enemy);
  const key = forecastKey(request);
  const cached = engineCache.get(key);
  if (cached) return adaptEngineForecast(cached, spell, wizard, enemy, "engine");

  const fallback = forecast(spell, wizard, enemy);
  if (canUseEngine()) {
    fallback.source = "pending";
    requestEngineForecast(key, request);
  } else {
    fallback.source = "offline";
  }
  return fallback;
}

window.addEventListener("online", () => {
  engineOffline = false;
  engineRetryAt = 0;
  updatePreview();
});

// Combatdb hydration: when the server carries the mined spell database,
// exact-name matches replace classic printed values with real client data.
// Failure is silent by design — the classic cards are the offline fallback,
// not a degraded state worth surfacing.
function hydratePracticeSpells() {
  if (!engineTransport) return;
  fetch("/api/spells/lookup", {
    method: "POST",
    headers: { "Accept": "application/json", "Content-Type": "application/json" },
    credentials: "same-origin",
    cache: "no-store",
    body: JSON.stringify({ names: spells.map(spell => spell.name) }),
  }).then(response => {
    if (!response.ok) throw new Error(`lookup HTTP ${response.status}`);
    return response.json();
  }).then(data => {
    if (!data || data.loaded !== true || !data.results) return;
    if (applyHydration(spells, data.results) > 0) renderRound();
  }).catch(() => {});
}

function plate(person) {
  const { id, name, role, school, hp, max, normal, power } = person;
  const effects = id === "wizard"
    ? [["sword", person.blade, "Fireblade"], ["down", -person.weakness, "Weakness"]]
    : [["shield", -person.shield, "Shield"], ["reticle", person.trap, "Trap"]];
  const modifiers = effects.filter(([, value]) => value).map(([symbol, value, label]) =>
    `<span class="effect ${value > 0 ? "up" : "down"}" title="${label} ${signed(value)}" aria-label="${label} ${signed(value)}">
      ${icon(symbol)}${signed(value)}</span>`).join("");
  const pips = Array.from({ length: 7 }, (_, i) =>
    `<i class="pip ${i < power ? "power" : i < power + normal ? "" : "empty"}"></i>`).join("");
  return `<span class="unit-name">${schoolIcon(school)}<strong>${name}</strong><small>${role}</small></span>
    <span class="health"><i style="width:${100 * hp / max}%"></i><b>${int(hp)} / ${int(max)}</b></span>
    <span class="lower-plate">
      <span class="pips" role="img" title="${normal} regular, ${power} power pips" aria-label="${normal} regular and ${power} power pips">${pips}</span>
      ${modifiers}
    </span>`;
}

function renderRound() {
  const state = round();
  $("round").textContent = `Round ${current + 1}`;
  $("prev").disabled = current === 0;
  $("next").disabled = current === timeline.length - 1;
  [...$("track").children].forEach((btn, i) => {
    btn.classList.toggle("past", i < current);
    if (i === current) btn.setAttribute("aria-current", "step");
    else btn.removeAttribute("aria-current");
  });
  $("player").innerHTML = plate(state.wizard);
  for (const id of enemyIds) $(id).innerHTML = plate(state[id]);
  $("order").innerHTML = `<div><small>Turn order</small><strong>Your turn</strong></div>
    <div class="turn-sequence">${[state.wizard, state.nightshade, state.guard].map((unit, i) =>
      `<button class="turn ${i ? "" : "active"}" data-turn="${unit.id}" title="${i + 1}. ${unit.name} &middot; View stats">
        <img src="art/${unit.id}-head.webp" alt="${unit.name}"></button>`).join(icon("arrow"))}</div>`;
  const ready = state.hand.filter(s => pipValue(state.wizard, s) >= s.cost).length;
  $("count").textContent = `${ready} of ${state.hand.length} ready`;
  $("spells").innerHTML = state.hand.map((s, index) => {
    const short = Math.max(0, s.cost - pipValue(state.wizard, s));
    return `<button class="spell ${short ? "unready" : ""}" data-card="${s.id}" aria-keyshortcuts="${index + 1}"
      aria-label="${s.name}, ${s.school}, ${s.cost} pips, ${s.low} to ${s.high} damage${short ? `, short ${short} pips` : ""}">
        <img src="art/${s.id}.jpg" alt="${s.name}"></button>`;
  }).join("");
  updatePreview();
}

function setRound(index) {
  if (index < 0 || index >= timeline.length) return;
  current = index;
  preview = null;
  if (!round().hand.some(s => s.id === pinned)) pinned = round().hand[0].id;
  renderRound();
}

function outcome(result) {
  if (result.lethalChanceOnHit >= .999999) return "Lethal";
  return result.lethalChanceOnHit > 0 ? "Possible KO" : "Survives";
}

function confidenceText(value) {
  const text = String(value || "unknown").replace(/[-_]/g, " ").replace(/\bpve\b/gi, "PvE");
  return text.charAt(0).toUpperCase() + text.slice(1);
}

function forecastSource(result) {
  return {
    engine: "Go engine",
    pending: "Local fallback &middot; engine pending",
    offline: "Local fallback &middot; offline",
    local: "Local fallback",
  }[result.source] || "Local fallback";
}

function branchDetails(result) {
  if (!result.branches.length) return "";
  const pairs = new Map(result.rollValues.map(roll => [roll, {}]));
  for (const branch of result.branches) {
    const pair = pairs.get(branch.roll) || {};
    pair[branch.critical ? "critical" : "normal"] = branch;
    pairs.set(branch.roll, pair);
  }
  const cell = branch => branch
    ? `${int(branch.damage)} <small>${probabilityText(branch.probability)} &middot; ${branch.ko ? "KO" : "survives"}</small>`
    : "&mdash;";
  const rows = result.rollValues.map(roll => {
    const { normal, critical } = pairs.get(roll) || {};
    const state = normal?.ko ? "KO" : critical?.ko ? "Critical KO" : "Survives";
    const style = normal?.ko ? "up" : critical?.ko ? "crit-ko" : "";
    return `<div class="branch-row"><span>Roll ${int(roll)}</span><span>${cell(normal)}</span>
      <span>${cell(critical)}</span><span class="${style}">${state}</span></div>`;
  }).join("");
  return `<details class="branches">
    <summary>Outcome branches <span>per successful cast</span></summary>
    <div class="branch-row branch-head"><span>Base roll</span><span>Normal</span><span>Critical</span><span>Outcome</span></div>
    ${rows}
    <p>Branch percentages are conditional on a successful cast. Zero-probability critical branches are legacy damage scenarios; the practice inputs do not invent critical odds.</p>
  </details>`;
}

function pierceAllocationList(ledger) {
  const allocations = ledger.allocations || [];
  if (!allocations.length) return "";
  return `<ul>${allocations.map(allocation => `<li><b>${escapeHTML(allocation.name || "Defense")}</b>
    (${escapeHTML(allocation.layer || "layer")}): pierced ${percentText(allocation.used || 0)}
    of ${percentText(allocation.available || 0)}; ${percentText(allocation.remaining || 0)} remains</li>`).join("")}</ul>`;
}

function summary(result) {
  const { missing, normal, critical, remaining, accuracy, kills, rolls } = result;
  const lethalOnHit = result.lethalChanceOnHit;
  const verdict = lethalOnHit >= .999999 ? "Lethal on hit" : lethalOnHit ? "Possible KO" : `${range(remaining)} HP left`;
  const notes = escapeHTML(result.notes.join(" "));
  return `<p class="stamp">Estimated damage</p>
    <div class="damage">${icon("spark")}${range(normal)}${icon("spark")}</div>
    <div class="crit">${icon("bolt")} Critical: <b>${range(critical)}</b></div>
    <div class="verdict"><strong class="${!lethalOnHit ? "life" : ""}">${verdict}</strong>
      <span class="divider"></span><span>${probabilityText(result.accuracyAdjustedLethalChance)} lethal after accuracy</span></div>
    <div class="odds"><span>Five-roll KO <b>${kills}/${rolls}</b> = ${probabilityText(result.fiveRollKillProbability)}</span>
      <span>On-hit lethal <b>${probabilityText(lethalOnHit)}</b> &middot; accuracy ${percentText(accuracy)}</span></div>
    <div class="confidence" title="${notes}">${forecastSource(result)} &middot; Confidence: ${escapeHTML(confidenceText(result.confidence))}${result.evidenceTier ? ` &middot; Tier: ${escapeHTML(confidenceText(result.evidenceTier))}` : ""}</div>
    ${missing ? `<div class="notice">Preview only &middot; Need ${missing} more pip${missing > 1 ? "s" : ""}</div>` : ""}`;
}

function familyBreakdownRows(result, row) {
  let extra = "";
  if (result.heal) {
    extra += row("Heal range (normal)", "", range([result.heal.normal_min, result.heal.normal_max])) +
      row("Heal range (critical)", "", range([result.heal.crit_min, result.heal.crit_max]));
  }
  if (result.drain) {
    extra += row("Drain heal return", `${Math.round((result.drain.heal_fraction || 0) * 100)}%`, int(result.drain.expected_heal || 0));
  }
  if (result.overTime && Array.isArray(result.overTime.ticks)) {
    for (const tick of result.overTime.ticks) {
      const lbl = tick.initial ? "Initial hit" : `Round ${tick.round} tick`;
      extra += row(escapeHTML(lbl), tick.critical_chance ? `${probabilityText(tick.critical_chance)} crit` : "&mdash;", range([tick.normal_min, tick.normal_max]));
    }
  }
  if (result.multiHit && Array.isArray(result.multiHit.hits)) {
    for (const h of result.multiHit.hits) {
      extra += row(`Sub-hit ${h.index + 1} (${escapeHTML(h.school || "")})`, "", range([h.normal_min, h.normal_max]));
    }
  }
  return extra;
}

function ledger(result) {
  const { wizard } = round();
  const { low, high } = active();
  const mult = factor => `&times;${factor.toFixed(2)}`;
  const row = (name, change, value, style = "") =>
    `<div class="calc-row ${style}"><span>${name}</span><span>${change}</span><span>${value}</span></div>`;
  return row("Modifier", "Factor", "Damage", "small") +
    row("Base spell", "&mdash;", range([low, high])) +
    (wizard.enchant ? row("Enchant", `+${wizard.enchant}`, range([low + wizard.enchant, high + wizard.enchant])) : "") +
    result.steps.map(({ name, percent, note, range: values }) => {
      const color = percent === 0 ? "" : percent > 0 ? "up" : "down";
      const label = `${escapeHTML(name)} ${percent ? `<span class="${color}">${signed(percent)}</span>` : "0%"}
        ${note ? `<sub>${escapeHTML(note)}</sub>` : ""}`;
      return row(label, `<span class="${color}">${mult(1 + percent / 100)}</span>`, range(values));
    }).join("") +
    row("Normal hit", "", range(result.normal), "total") +
    row("If critical", mult(result.criticalMultiplier), range(result.critical)) +
    familyBreakdownRows(result, row) +
    branchDetails(result);
}

function stats(result) {
  const me = round().wizard;
  const s = active();
  const enemy = round()[target];
  const ledger = result.pierceLedger;
  const rows = [
    ["Health", `${int(me.hp)}`, `${int(enemy.hp)}`],
    ["Regular / power", `${me.normal} / ${me.power}`, `${enemy.normal} / ${enemy.power}`],
    ["Pips for spell", `${pipValue(me, s)} / ${s.cost}`, "&mdash;"],
    ["Damage / pierce", `${percentText(me.damage)} / ${percentText(me.pierce)}`, "&mdash;"],
    [`${result.finalSchool || s.school} resist`, "&mdash;", percentText(result.resist)],
    ["After pierce", "&mdash;", percentText(result.effectiveResist)],
    ["Curved resist", "&mdash;", percentText(result.curvedResist)],
    ["Shield after pierce", "&mdash;", percentText(result.effectiveShield)],
    ["Pierce start", percentText(ledger.start), "&mdash;"],
    ["Pierce spent: aura", "&mdash;", percentText(ledger.aura)],
    ["Pierce spent: wards", "&mdash;", percentText(ledger.wards)],
    ["Pierce spent: resist", "&mdash;", percentText(ledger.resist)],
    ["Pierce unused", percentText(ledger.unused), "&mdash;"],
    ["Normal HP left", "&mdash;", range(result.remaining)],
    ["Critical HP left", "&mdash;", range(result.critRemaining)],
    ["Successful crit / multiplier", "&mdash;", `${probabilityText(result.criticalChance)} / &times;${trimNumber(result.criticalMultiplier)}`],
    ["Five-roll normal KO", "&mdash;", `${probabilityText(result.fiveRollKillProbability)} (${result.kills}/${result.rolls})`],
    ["Lethal chance on hit", "&mdash;", probabilityText(result.lethalChanceOnHit)],
    ["Accuracy-adjusted lethal", "&mdash;", probabilityText(result.accuracyAdjustedLethalChance)],
    ["Expected damage", "&mdash;", int(result.expectedDamage)],
  ];
  return `<div class="stats"><div class="calc-row small"><span>Battle stats</span><span>Wizard</span><span>Target</span></div>
    ${rows.map(row => `<div class="calc-row">${row.map(cell => `<span>${cell}</span>`).join("")}</div>`).join("")}</div>
    <p class="footnote">Five-roll KO counts the discrete non-critical base rolls. Lethal chance folds in the Go engine's critical branches; the accuracy-adjusted value also accounts for fizzles. Confidence: ${escapeHTML(confidenceText(result.confidence))}.</p>`;
}

function updatePreview() {
  const state = round();
  const spell = active();
  for (const button of $("spells").children) {
    button.classList.toggle("preview", button.dataset.card === spell.id);
    button.setAttribute("aria-pressed", button.dataset.card === pinned);
  }
  for (const item of document.querySelectorAll("[data-enemy]")) {
    item.setAttribute("aria-pressed", item.dataset.enemy === target);
  }
  const results = {};
  for (const id of enemyIds) {
    const enemy = state[id];
    const result = forecastFor(spell, state.wizard, enemy);
    results[id] = result;
    const badge = $(`hit-${id}`);
    const label = result.missing ? "Pips short" : outcome(result);
    badge.className = "hit-label " + (label === "Lethal" ? "lethal" : result.lethalChanceOnHit ? "" : "neutral");
    badge.innerHTML = `<span>${range(result.normal)}</span><em>${label}</em>`;
    badge.setAttribute("aria-label", `${enemy.name}: ${result.normal.join(" to ")} on hit, ${label}`);
  }
  $("inspect").innerHTML = `<span class="thumb"><img src="art/${spell.id}.jpg" alt=""></span>
    <span><strong>${spell.name}</strong><small>${schoolIcon(spell.school)}${spell.school}
      <b>&middot;</b> ${spell.cost} pip${spell.cost === 1 ? "" : "s"} <b>&middot;</b> ${spell.all ? "All enemies" : "Single"}</small></span>${icon("magnifier")}`;
  $("target").value = target;
  $("forecast").innerHTML = summary(results[target]);
  $("results").innerHTML = view === "math" ? ledger(results[target]) : stats(results[target]);
}

function setTab(name) {
  view = name;
  for (const tab of document.querySelectorAll("[role=tab]")) {
    const selected = tab.id === `${view}-tab`;
    tab.setAttribute("aria-selected", selected);
    tab.tabIndex = selected ? 0 : -1;
  }
  $("results").setAttribute("aria-labelledby", `${view}-tab`);
  updatePreview();
}

function selectEnemy(id) {
  target = id;
  preview = null;
  updatePreview();
}

function pin(id) {
  pinned = id;
  preview = null;
  updatePreview();
}

function show(title, body) {
  $("dialog-title").textContent = title;
  $("content").innerHTML = body;
  dialog.showModal();
  dialog.scrollTop = 0;
}

function openLog() {
  show("Battle log", `<p class="intro">Choose a round to review its starting stats and hand. Adjustments stay with that round.</p>
    <ol class="log">${timeline.map(({ event }, i) => `<li>
      <button data-round="${i}" ${i === current ? 'aria-current="step"' : ""}>
        <img class="head" src="art/${["wizard", "wizard", "nightshade", "wizard", "guard"][i]}-head.webp" alt="">
        <span><b>Round ${i+1}</b>${i === current ? " &middot; Viewing" : ""}${rounds[i].edited ? " &middot; Adjusted" : ""}
          <small>${event}</small></span>${icon("arrow")}
      </button></li>`).join("")}</ol>`);
  $("content").querySelectorAll("[data-round]").forEach(btn => btn.onclick = () => {
    dialog.close();
    setRound(Number(btn.dataset.round));
  });
}

function inspectSpell() {
  const spell = active();
  const me = round().wizard;
  const pips = pipValue(me, spell);
  // Provenance is additive only: one honest line about whether real client
  // data backs this card's numbers, never a layout change.
  const db = spell.db;
  const provenance = db ? `<p class="provenance">${db.adopted
    ? `Live client data &middot; ${escapeHTML(db.id)} &middot; ${escapeHTML(confidenceText(db.confidence))} confidence`
    : `Classic print &middot; client data not applied (${escapeHTML(db.type)})`}${db.tier?.number ? ` &middot; Tier ${db.tier.number}` : ""}</p>` : "";
  show(spell.name, `<div class="inspect">
    <img src="art/${spell.id}.jpg" alt="Classic ${spell.name} card">
    <div><p><b>${spell.school} &middot; ${spell.all ? "All enemies" : "Single target"}</b></p>
      <p>${range([spell.low,spell.high])} base damage<br>${spell.accuracy}% base accuracy</p>
      ${provenance}
      <p>${pips} pips available &middot; costs ${spell.cost}. ${me.school === spell.school
        ? "Each power pip counts twice for your school." : "Power pips count once off-school."}</p>
      <p>Normal hit estimates:</p>
      ${enemyIds.map(id => `<p>${round()[id].name}<br><b>${range(forecastFor(spell, me, round()[id]).normal)}</b></p>`).join("")}
    </div></div>`);
}

function help() {
  show("About Duel Oracle", `<div class="about">
    <img src="art/wizard101.webp" alt="Wizard101">
    <p>Explore five practice rounds against Lord Nightshade and a Field Guard. This offline fan dashboard uses example stats, not a connection to the game.</p>
    <p><b>Compare spells.</b> Hover to preview both enemies. Click, tap or press 1&ndash;7 to pin a card. Select a creature to see its math. Select the spell name to enlarge its original card.</p>
    <p><b>Explore rounds.</b> Use the arrows, diamonds, [ and ] keys or Battle log. The portraits show the practice turn order and open Battle stats.</p>
    <p><b>Wizard101 &copy; KingsIsle Entertainment, Inc.</b> Unofficial fan tool. Artwork and printed card values from the
      <a href="https://eu.wizard101.com/game/community/fansitekit" target="_blank" rel="noopener noreferrer">Community Fan Kit</a>. The classic cards can differ from current play.</p>
    </div>`);
}

function explain() {
  const { wizard } = round();
  const enemy = round()[target];
  const spell = active();
  const r = forecastFor(spell, wizard, enemy);
  const ledger = r.pierceLedger;
  show("How the estimate works", `
    <p><b>${spell.name} against ${enemy.name}</b> &middot; Round ${current + 1}</p>
    <p><b>Source:</b> ${forecastSource(r)}. Responses are keyed by the complete spell, caster, target and rules input;
      a fallback render is replaced automatically when the matching Go engine response arrives.</p>
    <p>(${range([spell.low, spell.high])}${wizard.enchant ? ` + ${wizard.enchant}` : ""})
      ${r.steps.map(s => `&times; ${(1 + s.percent / 100).toFixed(2)}`).join(" ")} = <b>${range(r.normal)}</b> on a normal hit.</p>
    <p>Flat enchant damage goes on first. Percentages multiply, not add: +45% and &minus;20% together give
      1.45 &times; 0.80 = 1.16, or +16%. The canonical engine truncates after each stage before the next one. Fireblade affects only Fire spells.</p>
    <p><b>Pierce ledger:</b> start ${percentText(ledger.start)}; aura ${percentText(ledger.aura)},
      wards ${percentText(ledger.wards)}, resist ${percentText(ledger.resist)}, unused ${percentText(ledger.unused)}.
      Unused pierce adds no damage. Negative resistance is passed through the canonical engine rather than reinterpreted by the practice UI.</p>
    ${pierceAllocationList(ledger)}
    <p><b>Critical:</b> the engine reports ${probabilityText(r.criticalChance)} successful critical chance
      (roll ${probabilityText(r.criticalRollChance)}, block ${probabilityText(r.blockChance)}) and a
      &times;${trimNumber(r.criticalMultiplier)} multiplier. Practice inputs carry only the legacy multiplier, so critical rows are
      zero-probability damage scenarios rather than invented critical odds.</p>
    <p><b>KO rolls:</b> ${r.kills} of ${r.rolls} non-critical branches reach ${int(enemy.hp)} HP
      (${probabilityText(r.fiveRollKillProbability)} on hit). On-hit lethal chance is ${probabilityText(r.lethalChanceOnHit)}
      after critical branches are folded in; accuracy-adjusted lethal chance is ${probabilityText(r.accuracyAdjustedLethalChance)}
      because a lethal hit can still fizzle.</p>
    <p><b>Confidence:</b> ${escapeHTML(confidenceText(r.confidence))}. ${r.notes.map(escapeHTML).join(" ")}</p>
    <p>Stats are editable examples. The model covers direct damage, not other actions, interrupts, multi-hit mechanics, or server-specific rounding.</p>`);
}

function edit() {
  const state = round();
  const enemy = state[target];
  const spell = active();
  const fields = (items, source) => items.map(([id, label, min = 0, max = 100, step = 1]) =>
    `<label>${label}<input type="number" name="${id}" required min="${min}" max="${max}" step="${step}" value="${source[id]}"></label>`).join("");
  const caster = [
    ["damage","Damage bonus %",0,500], ["pierce","Pierce %"], ["blade","Fireblade %"],
    ["weakness","Weakness %"], ["enchant","Enchant damage",0,999], ["accuracy","Accuracy bonus %"],
    ["normal","Regular pips",0,7], ["power","Power pips",0,7],
  ];
  const defense = [
    ["hp","Current HP",1,enemy.max], ["resistance",`${spell.school} resist %`,-100,100],
    ["shield","Shield %"], ["trap","Trap %",0,300], ["crit","Critical multiplier",1,2,0.01],
  ];
  show(`Adjust stats - Round ${current + 1}`, `
    <form id="settings">
      <p class="intro">What if the stats change? Enter reductions as positive amounts. Negative resistance is sent to the canonical engine without practice-side reinterpretation.</p>
      <fieldset><legend>Your wizard</legend><div class="fields">${fields(caster, state.wizard)}</div></fieldset>
      <fieldset><legend>${enemy.name} &middot; vs. ${spell.school}</legend><div class="fields">${fields(defense, {
        ...enemy, resistance: enemy.resist[spell.school] ?? 0,
      })}</div></fieldset>
      <div class="form-actions"><button class="text-button" type="button" id="restore">Reset this round</button>
      <button class="gold-button" type="submit">Apply changes</button></div>
    </form>`);
  const form = $("settings");
  const { normal, power } = form.elements;
  form.oninput = () => power.setCustomValidity(normal.valueAsNumber + power.valueAsNumber > 7
    ? "Choose at most seven regular and power pips in total." : "");
  form.onsubmit = event => {
    event.preventDefault();
    const num = key => form.elements.namedItem(key).valueAsNumber;
    for (const [id] of caster) state.wizard[id] = num(id);
    for (const [id] of defense) {
      if (id === "resistance") enemy.resist[spell.school] = num(id);
      else enemy[id] = num(id);
    }
    state.edited = true;
    dialog.close();
    renderRound();
  };
  $("restore").onclick = () => {
    rounds[current] = scenario(timeline[current]);
    dialog.close();
    renderRound();
  };
}

for (const id of enemyIds) {
  const label = document.createElement("button");
  label.id = `hit-${id}`;
  label.dataset.enemy = id;
  document.querySelector(".stage").append(label);
  $("target").add(new Option(round()[id].name, id));
}
for (const el of document.querySelectorAll("[data-enemy]")) el.onclick = () => selectEnemy(el.dataset.enemy);
$("target").onchange = event => selectEnemy(event.target.value);
$("track").innerHTML = timeline.map((_, i) => `<button title="Round ${i + 1}" aria-label="Round ${i + 1}"></button>`).join("");
[...$("track").children].forEach((button, index) => button.onclick = () => setRound(index));
$("prev").onclick = () => setRound(current - 1);
$("next").onclick = () => setRound(current + 1);
$("order").onclick = event => {
  const unit = event.target.closest("[data-turn]")?.dataset.turn;
  if (!unit) return;
  if (unit !== "wizard") target = unit;
  setTab("stats");
};
$("spells").onpointerover = event => {
  const id = event.target.closest("[data-card]")?.dataset.card;
  if (event.pointerType === "touch" || !id || id === preview || dialog.open) return;
  preview = id;
  updatePreview();
};
$("spells").onpointerleave = () => {
  if (!preview) return;
  preview = null;
  updatePreview();
};
$("spells").onclick = event => {
  const id = event.target.closest("[data-card]")?.dataset.card;
  if (id) pin(id);
};
for (const tab of ["math", "stats"]) {
  const btn = $(`${tab}-tab`);
  btn.onclick = () => setTab(tab);
  btn.onkeydown = event => {
    if (!["ArrowLeft", "ArrowRight"].includes(event.key)) return;
    event.preventDefault();
    setTab(view === "math" ? "stats" : "math");
    $(`${view}-tab`).focus();
  };
}
$("help").onclick = help;
$("log").onclick = openLog;
$("edit").onclick = edit;
$("inspect").onclick = inspectSpell;
$("formula").onclick = explain;
$("close").onclick = () => dialog.close();
dialog.onclick = event => {
  if (event.target !== dialog) return;
  const box = dialog.getBoundingClientRect();
  if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) dialog.close();
};
document.addEventListener("keydown", event => {
  if (dialog.open || event.altKey || event.ctrlKey || event.metaKey || event.target.matches("select, input")) return;
  if (event.key === "[") setRound(current - 1);
  if (event.key === "]") setRound(current + 1);
  if (/^[1-7]$/.test(event.key)) {
    pin(round().hand[Number(event.key) - 1].id);
    $("spells").children[Number(event.key) - 1].scrollIntoView({ block: "nearest", inline: "nearest" });
  }
});
renderRound();
hydratePracticeSpells();
