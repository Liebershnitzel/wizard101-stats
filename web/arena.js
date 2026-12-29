import {
  adaptEngineForecast, applyHydration, combatRequest, forecast, forecastKey, isEngineForecast, pipValue, spells,
  plannedBlade, projectedAttack,
} from "./forecast.js";
import { effectDescription, openCombatDB } from "./combatdb.js";

const $ = id => document.getElementById(id);
const icon = name => `<svg class="icon" aria-hidden="true"><use href="#${name}"/></svg>`;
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

const SCHOOL_IDS = {
  0: "", 1: "Fire", 2: "Ice", 3: "Storm", 4: "Myth", 5: "Life",
  6: "Death", 7: "Balance", 8: "Star", 9: "Sun", 10: "Moon", 11: "Shadow",
};
const SCHOOL_ART = new Set(["fire", "ice", "storm", "myth", "life", "death", "balance"]);
const SCHOOL_SVG = new Set(["shadow", "star", "sun", "moon"]);
const SCHOOL_GLYPH = {
  fire: "F", ice: "I", storm: "S", myth: "M", life: "L", death: "D",
  balance: "B", shadow: "S", star: "★", sun: "☼", moon: "☾",
};
const CLASSIC_CARD_ART = new Set([
  "fire-cat", "storm-shark", "helephant", "blizzard", "sunbird", "banshee", "centaur", "phoenix",
]);
const KIT_CARD_ART = new Set([
  "balefrost", "blood-bat", "colossus", "cyclops", "dark-sprite", "darkwind", "donate-power",
  "doom-and-gloom", "dream-shield", "earthquake", "evil-snowman", "feint", "fire-dragon",
  "fire-elf", "frost-beetle", "frost-giant", "ghoul", "glacial-shield", "hydra", "imp",
  "legend-shield", "leprechaun", "lightning-bats", "locust-swarm", "minotaur", "myth-trap",
  "orthrus", "power-nova", "rebirth", "sanctuary", "satyr", "scarab", "scarecrow", "scorpion",
  "snow-serpent", "spectral-blast", "sprite", "storm-lord", "stormzilla", "thermic-shield",
  "thunder-snake", "time-of-legend", "troll", "volcanic-shield", "weakness", "windstorm",
  "wraith", "wyldfire",
]);
const CARD_ALIASES = {
  nova: "power-nova",
  bloodbat: "blood-bat",
  firedragon: "fire-dragon",
  frostgiant: "frost-giant",
  stormlord: "storm-lord",
  thundersnake: "thunder-snake",
  doomandgloom: "doom-and-gloom",
};
const CREATURE_ART = new Set([
  "banshee", "blood-bat", "boar", "captain-roderick", "cat-thug", "catherine-the-cook",
  "crab-rock-star", "cyclops-bald-blue", "cyclops-bald-red", "cyclops-blue", "cyclops-red",
  "dryad", "fairy", "fire-cat", "firewing", "frost-giant", "ghost", "ghoul", "goblin",
  "green-man", "heckhound", "humongofrog", "hydra", "ice-serpent", "jacques-the-scratcher",
  "krok", "krok-pharaoh", "krokomummy", "leprechaun", "lightning-bat", "mooshu-emperor",
  "pixie", "scarecrow", "sea-monster-king", "sea-monster-scientist", "seraph", "sprite",
  "steel-golem", "storm-shark", "stormzilla", "thunder-snake", "treant", "triton", "unicorn",
  "vampire", "wraith",
]);
const FAMILY_LABEL = {
  direct_damage: "",
  healing: "Heal",
  heal_over_time: "HoT",
  drain: "Drain",
  damage_over_time: "DoT",
  multi_hit: "Multi-Hit",
  per_pip: "X-Pip",
  per_pip_scaling: "X-Pip",
  complex: "Unsupported",
  gambit: "Gambit",
  shadow_pact: "Shadow Pact",
  fusion: "Fusion",
};

const schoolName = idOrName => {
  if (typeof idOrName === "number") return SCHOOL_IDS[idOrName] || "Balance";
  const text = String(idOrName || "").trim();
  if (!text) return "Balance";
  return text.charAt(0).toUpperCase() + text.slice(1).toLowerCase();
};
const slugify = text => String(text || "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
const schoolBadge = school => {
  const s = schoolName(school);
  const key = s.toLowerCase();
  const image = liveSnap?.combatdb?.school_icons?.[key];
  if (image) return `<img src="${escapeHTML(image)}" alt="${escapeHTML(s)}">`;
  if (SCHOOL_ART.has(key)) return `<img src="art/${key}.webp" alt="${escapeHTML(s)}">`;
  if (SCHOOL_SVG.has(key)) {
    return `<span class="school-crest sc-${key}" aria-label="${escapeHTML(s)}">${icon(`sch-${key}`)}</span>`;
  }
  const glyph = SCHOOL_GLYPH[key] || "?";
  return `<span class="school-crest sc-${escapeHTML(SCHOOL_GLYPH[key] ? key : "any")}" aria-label="${escapeHTML(s)}">${glyph}</span>`;
};
const cleanCardTitle = name => String(name || "")
  .replace(/^FUSE\s*-\s*/i, "")
  .replace(/^Pet\s*-\s*/i, "")
  .replace(/\s*-\s*T\d+(?:\s*-\s*[A-Z0-9]+)?$/i, "")
  .replace(/\s*-\s*Amulet.*$/i, "")
  .replace(/\s*-\s*Shadow$/i, "")
  .replace(/\s*\([^)]*\)\s*/g, " ")
  .trim() || String(name || "");
const cardArtPath = name => {
  const candidates = [String(name || "").replace(/\s*\([^)]*\)\s*/g, " ").trim(), cleanCardTitle(name)];
  for (const c of candidates) {
    let slug = slugify(c);
    slug = CARD_ALIASES[slug] || slug;
    if (CLASSIC_CARD_ART.has(slug)) return `art/${slug}.jpg`;
    if (KIT_CARD_ART.has(slug)) return `art/cards/${slug}.webp`;
  }
  return "";
};
const creatureArtPath = name => {
  const candidates = [String(name || "").replace(/\s*\([^)]*\)\s*/g, " ").trim(), cleanCardTitle(name)];
  for (const c of candidates) {
    let slug = slugify(c);
    slug = CARD_ALIASES[slug] || slug;
    if (CREATURE_ART.has(slug)) return `art/creatures/${slug}.webp`;
  }
  return "";
};
const wizardArt = school => {
  const key = schoolName(school).toLowerCase();
  return SCHOOL_ART.has(key) ? `art/wizards/${key}.webp` : "art/wizard.webp";
};
const wizardHeadArt = school => {
  const key = schoolName(school).toLowerCase();
  return SCHOOL_ART.has(key) ? `art/wizards/${key}-head.webp` : "art/wizard-head.webp";
};
function portraitMarkup(unit) {
  const src = unit.is_player ? wizardHeadArt(unit.school_id) : unit.portrait_url;
  return src ? `<img src="${escapeHTML(src)}" data-school="${escapeHTML(schoolName(unit.school_id))}" alt="">` : schoolBadge(unit.school_id);
}

// The launcher can replace an archive while the dashboard is open.
document.addEventListener("error", event => {
  const img = event.target;
  if (!(img instanceof HTMLImageElement) || !img.getAttribute("src")?.startsWith("/api/icon?")) return;
  const school = img.dataset.school || img.alt;
  if (school && SCHOOL_ART.has(school.toLowerCase())) {
    img.src = `art/${school.toLowerCase()}.webp`;
  } else if (img.classList.contains("native-pip")) {
    const pip = document.createElement("i");
    pip.className = img.dataset.fallback;
    pip.title = img.title;
    img.replaceWith(pip);
  } else {
    img.remove();
  }
}, true);

function spellIcon(name, fallback = "", exactURL = "") {
  const src = exactURL || liveSnap?.combatdb?.spells?.[name]?.icon_url;
  return src ? `<img class="spell-icon" src="${escapeHTML(src)}" title="${escapeHTML(name)}" alt="">` : fallback;
}

// Standalone fallback battle when no live duel snapshot has been pushed yet.
// Single overall-battle view — no manual round-stepping or stat editing.
const standaloneBattle = {
  wizard: {
    id: "wizard", name: "You", role: "Fire", school: "Fire", max: 1520, hp: 1180,
    normal: 3, power: 2, shadow: 0, blade: 45, weakness: 20,
    damage: 32, pierce: 10, accuracy: 15, enchant: 0,
  },
  enemies: [
    {
      id: "nightshade", name: "Lord Nightshade", role: "Boss", school: "Death", max: 690, hp: 690,
      normal: 3, power: 0, shield: 50, trap: 0, resist: { Death: 50, Life: -20 }, crit: 1.65,
    },
    {
      id: "guard", name: "Field Guard", role: "Minion", school: "Storm", max: 395, hp: 395,
      normal: 1, power: 0, shield: 0, trap: 0, resist: { Storm: 10 }, crit: 1.85,
    },
  ],
  hand: ["fire-cat", "storm-shark", "helephant", "blizzard", "sunbird", "banshee", "centaur"]
    .map(id => spells.find(card => card.id === id)),
};

const engineTransport = typeof fetch === "function" && /^https?:$/.test(window.location.protocol);

let liveSnap = null;
let lastKnownParticipants = [];
let lastDuelID = null;
let lastLocalGID = null;
const duelNames = new Map();
const duelUnits = new Map();
let lastPlayerStats = null;
let lastUnitHP = new Map();
let prevUnitHPPct = new Map();
let lastHandKeys = new Set();
let inspectedAlly = "";
let localPin = null;
let bladePin = null;
let lastFeedSeq = 0;
let feedCollapsed = false;
let lastRoundPhaseKey = "";
let selectedStatsGID = "";
let activePage = window.location.hash === "#stats" ? "stats" : "arena";
let waitingMsg = engineTransport ? "Connecting to Duel Oracle…" : "";
let lastClientLog = "";
let selectedTargetId = "nightshade";
let pinnedCardKey = "helephant";
let previewCardKey = null;
let view = "math";
const dialog = $("dialog");

function isWaitingForLive() {
  return engineTransport && !isLiveMode();
}

function reportClient(event, detail) {
  if (!engineTransport) return;
  const key = `${event}|${detail || ""}`;
  if (key === lastClientLog) return;
  lastClientLog = key;
  fetch("/api/debug/client", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ event, detail, ts: new Date().toISOString() }),
  }).catch(() => {});
}

// Standalone /api/forecast response cache.
const engineCache = new Map();
const enginePending = new Set();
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
  while (engineCache.size > ENGINE_CACHE_LIMIT) engineCache.delete(engineCache.keys().next().value);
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
    if (!isEngineForecast(data)) throw new Error("invalid forecast payload");
    rememberEngineForecast(key, data);
    engineOffline = false;
    engineRetryAt = 0;
  }).catch(() => {
    engineOffline = true;
    engineRetryAt = Date.now() + ENGINE_RETRY_MS;
  }).finally(() => {
    enginePending.delete(key);
    if (!isLiveMode()) updatePreview();
  });
}

function forecastForStandalone(spell, wizard, enemy) {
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

function hydrateStandaloneSpells() {
  if (!engineTransport) return;
  // Probe status first so offline mode never emits a 503 console error.
  fetch("/api/combatdb/status", { credentials: "same-origin", cache: "no-store" })
    .then(r => r.ok ? r.json() : null)
    .then(status => {
      if (!status || status.loaded !== true) return;
      return fetch("/api/spells/lookup", {
        method: "POST",
        headers: { "Accept": "application/json", "Content-Type": "application/json" },
        credentials: "same-origin",
        cache: "no-store",
        body: JSON.stringify({ names: spells.map(s => s.name) }),
      }).then(r => r.ok ? r.json() : null).then(data => {
        if (data && data.loaded === true && data.results && applyHydration(spells, data.results) > 0 && !isLiveMode()) {
          renderBattle();
        }
      });
    }).catch(() => {});
}

// ---- live snapshot helpers ----

const isLiveMode = () => Boolean(liveSnap && liveSnap.duel && Array.isArray(liveSnap.duel.participants) && liveSnap.duel.participants.length > 0);
// JSON.parse normally rounds the high 64-bit IDs used by nearby enemies.
function parseBattleJSON(raw) {
  return JSON.parse(raw, (key, value, context) => {
    if (context?.source && /^(?:.*_)?gid$|^duel_id$/.test(key) && typeof value === "number" && !Number.isSafeInteger(value)) {
      return BigInt(context.source);
    }
    return value;
  });
}

const beliefKey = p => p.gid ? `0x${p.gid.toString(16)}` : (p.name || "");
const isHexName = s => /^0x[0-9a-f]+$/i.test(String(s || "").trim());

function displayUnitName(p, list = null) {
  if (!p) return "Combatant";
  const raw = String(p.name || "").trim();
  const localGid = liveSnap?.local_player_gid || lastLocalGID || 0;
  const all = Array.isArray(list) ? list : (liveSnap?.duel?.participants || lastKnownParticipants || []);
  if (raw && !isHexName(raw)) {
    const twins = all.filter(unit => unit.team_id === p.team_id && unit.name === p.name);
    const index = twins.findIndex(unit => unit.gid === p.gid);
    return twins.length > 1 && index >= 0 ? `${raw} ${index + 1}` : raw;
  }
  const localP = (localGid ? all.find(u => u.gid === localGid) : null) || all.find(u => u.is_player);
  if (localP && p.gid === localP.gid) return "You";
  const sch = p.school_id ? schoolName(p.school_id) : "";
  const prefix = sch && sch !== "Any" ? `${sch} ` : "";
  const sameTeam = localP ? p.team_id === localP.team_id : p.is_player;
  if (sameTeam) {
    const allies = all.filter(u => localP && u.team_id === localP.team_id && u.gid !== localP.gid);
    const idx = allies.findIndex(u => u.gid === p.gid);
    return `${prefix}Ally${allies.length > 1 && idx >= 0 ? ` ${idx + 1}` : ""}`.trim();
  }
  const role = p.is_boss ? "Boss" : p.is_minion ? "Minion" : "Enemy";
  const enemies = all.filter(u => !localP || u.team_id !== localP.team_id);
  const sameBase = enemies.filter(u => {
    const us = u.school_id ? schoolName(u.school_id) : "";
    const ur = u.is_boss ? "Boss" : u.is_minion ? "Minion" : "Enemy";
    return us === sch && ur === role;
  });
  const idx = sameBase.findIndex(u => u.gid === p.gid);
  return `${prefix}${role}${sameBase.length > 1 && idx >= 0 ? ` ${idx + 1}` : ""}`.trim();
}

function findBelief(snap, participant) {
  if (!snap || !Array.isArray(snap.beliefs)) return null;
  const key = beliefKey(participant);
  return snap.beliefs.find(b => b.target_id === key || (participant.name && b.target_id === participant.name)) || null;
}

function formatCandidateRanges(c) {
  if (!c || !Array.isArray(c.ranges) || !c.ranges.length) return "";
  if (c.conflict) return "conflict";
  return c.ranges.map(r => Math.round(r.min) === Math.round(r.max)
    ? `${Math.round(r.min)}`
    : `${Math.round(r.min)}–${Math.round(r.max)}`).join(", ");
}

function beliefSummary(belief) {
  if (!belief) return "";
  const parts = [];
  if (belief.schools) {
    for (const [sch, sb] of Object.entries(belief.schools)) {
      if (sb.resist && sb.resist.informative) parts.push(`${sch} res ${formatCandidateRanges(sb.resist)}%`);
      if (sb.flat_resist && sb.flat_resist.informative) parts.push(`${sch} flat ${formatCandidateRanges(sb.flat_resist)}`);
    }
  }
  if (belief.block && belief.block.informative) parts.push(`block ${formatCandidateRanges(belief.block)}`);
  return parts.join(" · ");
}

function liveContext() {
  const d = liveSnap.duel;
  const localGid = liveSnap.local_player_gid || 0;
  const player = (localGid ? d.participants.find(p => p.gid === localGid) : null)
    || d.participants.find(p => p.is_player)
    || d.participants[0];
  const myTeam = player.team_id;
  const bySeat = (a, b) => (a.sub_circle || 0) - (b.sub_circle || 0);
  const enemies = d.participants.filter(p => p.team_id !== myTeam).sort(bySeat);
  const allies = d.participants.filter(p => p.team_id === myTeam).sort(bySeat);
  const caster = allies.find(p => p.is_player && String(p.gid) === inspectedAlly) || player;
  const blade = plannedBlade(liveSnap, player, bladePin);
  const preds = (caster === player ? liveSnap.predictions : liveSnap.ally_predictions?.[caster.gid]) || [];
  const rawHand = caster === player
    ? (player.hand?.length ? player.hand : preds.map(p => p.card))
    : (caster.hand || []).filter(card => !card.cloaked);
  const dbSpells = liveSnap.combatdb?.spells || {};
  const copies = new Map();
  const cards = rawHand.map((card, idx) => {
    const identity = `live:${caster.gid}:${card.template_id || card.name}:${card.enchant_id || 0}`;
    const copy = copies.get(identity) || 0;
    copies.set(identity, copy + 1);
    const matches = p => p?.card && (card.template_id ? p.card.template_id === card.template_id : p.card.name === card.name)
      && (p.card.enchant_id || 0) === (card.enchant_id || 0);
    const base = matches(preds[idx]) ? preds[idx] : preds.find(matches);
    const projected = projectedAttack(blade, caster.gid, idx);
    const pred = projected && base ? { ...base, targets: projected.targets } : base;
    const t0 = pred && pred.targets && pred.targets[0];
    const spellType = (t0 && t0.supported === false ? (t0.spell_type || "complex") : (card.spell_type || (t0 && t0.spell_type) || ""));
    const dbInfo = card.name ? dbSpells[card.name] || null : null;
    const nativeIcon = card.icon_url || dbInfo?.icon_url;
    const typeName = dbInfo?.type_name || "";
    const schoolPips = dbInfo?.cost?.school_pips || null;
    const xPip = Boolean(dbInfo?.cost?.x_pip);
    const isUtility = Boolean(
      (card.db_matched || dbInfo) &&
      (!t0 || !t0.supported) &&
      /^(charm|ward|jinx|aura|enchantment|global|manipulation|polymorph|shadow_creature)$/i.test(typeName)
    );
    return {
      key: `${identity}:${copy}`,
      copy,
      projectedBlade: projected && blade.name,
      raw: card,
      pred,
      dbInfo,
      typeName,
      schoolPips,
      xPip,
      isUtility,
      name: card.name || `Card #${card.template_id}`,
      school: card.school || schoolName(card.damage_type),
      cost: dbInfo?.cost?.regular_pips ?? card.pip_cost ?? 0,
      low: card.base_min || 0,
      high: card.base_max || 0,
      accuracy: card.accuracy || 0,
      enchanted: Boolean(card.enchant_id),
      spellType,
      supported: t0 ? t0.supported !== false : true,
      artPath: nativeIcon ? "" : cardArtPath(card.name),
      creatureArt: nativeIcon || creatureArtPath(card.name),
    };
  });
  return { d, player, caster, allies, enemies, preds, cards, blade };
}

function formatCardCostShort(card) {
  if (card.xPip) return "X";
  const parts = [];
  if (card.cost > 0 || !card.schoolPips) parts.push(String(card.cost || 0));
  if (card.schoolPips) {
    for (const [sch, cnt] of Object.entries(card.schoolPips)) {
      if (cnt > 0) parts.push(`${cnt}${sch.charAt(0).toUpperCase()}`);
    }
  }
  return parts.join("+");
}

function formatCardCostLong(card) {
  if (card.xPip) return "X pips";
  const parts = [];
  if (card.cost > 0 || !card.schoolPips) parts.push(`${card.cost || 0} pip${card.cost === 1 ? "" : "s"}`);
  if (card.schoolPips) {
    for (const [sch, cnt] of Object.entries(card.schoolPips)) {
      if (cnt > 0) parts.push(`${cnt} ${schoolName(sch)} pip${cnt === 1 ? "" : "s"}`);
    }
  }
  return parts.join(" + ");
}

function livePipTotal(p, cardSchool, reserved = {}) {
  const pips = p.pips || {};
  const primary = schoolName(p.school_id).toLowerCase();
  const target = String(cardSchool || "").toLowerCase();
  let total = pips.normal || 0;
  total += (pips.power || 0) * (primary === target ? 2 : 1);
  if (pips.school) {
    for (const [sch, count] of Object.entries(pips.school)) {
      const available = Math.max(0, count - (reserved[sch.toLowerCase()] || 0));
      total += available * (sch.toLowerCase() === target || primary === target ? 2 : 1);
    }
  }
  return total;
}

function missingPips(player, card) {
  const reserved = {};
  const missing = [];
  for (const [school, count] of Object.entries(card.schoolPips || {})) {
    const key = school.toLowerCase();
    reserved[key] = count;
    const have = key === "shadow" ? player.pips?.shadow : player.pips?.school?.[key];
    const need = count - (have || 0);
    if (need > 0) missing.push(`${need} ${schoolName(key)} pip${need > 1 ? "s" : ""}`);
  }
  const need = (card.xPip ? 1 : card.cost) - livePipTotal(player, card.school, reserved);
  if (need > 0) missing.push(`${need} more pip${need > 1 ? "s" : ""}`);
  return missing.join(" + ");
}

function pipMarkup(pips, archmastery) {
  const n = Math.min(pips.normal || 0, 7);
  const pw = Math.min(pips.power || 0, 7);
  const sh = Math.min(pips.shadow || 0, 3);
  function renderPips(kind, count, css = kind) {
    const src = liveSnap?.combatdb?.pip_icons?.[kind];
    const label = escapeHTML(schoolName(kind) + " pip");
    const one = src ? `<img class="pip native-pip" data-fallback="pip ${escapeHTML(css)}" src="${escapeHTML(src)}" alt="${label}" title="${label}">`
      : `<i class="pip ${escapeHTML(css)}" title="${label}"></i>`;
    return one.repeat(Math.max(0, count));
  }
  let html = renderPips("power", pw) + renderPips("normal", n);
  for (const [school, count] of Object.entries(pips.school || {})) {
    const key = school.toLowerCase();
    html += renderPips(key, Math.min(count || 0, 7), "school sch-" + key);
  }
  html += renderPips("shadow", sh);
  if (!html) {
    for (let i = 0; i < 7; i++) html += '<i class="pip empty"></i>';
  }
  if (archmastery) {
    html += `<span class="arch-pill" title="Archmastery Power Orb">${archmastery.points || 0}/${archmastery.max_points || 0}</span>`;
  }
  return html;
}

function effectChipMeta(e) {
  const kind = String(e.kind || "").toLowerCase();
  const src = String(e.source_list || "").toLowerCase();
  const val = Math.round(e.amount_flat || e.amount_pct || 0);
  const unit = e.amount_flat ? "" : "%";
  const sign = val > 0 ? "+" : val < 0 ? "−" : "";
  const mag = `${sign}${Math.abs(val)}${unit}`;
  const sch = e.damage_type ? schoolName(e.damage_type) : "";
  const schPrefix = sch && sch !== "Any" ? `${sch} ` : "";
  const rounds = e.rounds_left > 0 ? ` ${e.rounds_left}r` : "";
  const flags = [e.protected ? "Protected" : "", e.cloaked ? "Cloaked" : ""].filter(Boolean).join(" · ");
  const cleanName = e.name && !/^k[A-Z]/.test(e.name) ? e.name : "";
  const baseTitle = (fallback) => {
    const bits = [cleanName || fallback];
    if (val) bits.push(`${val > 0 ? "+" : ""}${val}${unit}`);
    if (sch && sch !== "Any") bits.push(sch);
    if (e.rounds_left > 0) bits.push(`${e.rounds_left} round${e.rounds_left === 1 ? "" : "s"} left`);
    if (flags) bits.push(flags);
    return bits.join(" · ");
  };

  if (e.effect_type === 24) {
    return { cls: "mod-aura", icon: "shield", school: "", text: `Hit cap ${int(val)}`, title: cleanName || "Maximum incoming damage" };
  }
  if (kind === "prism" || e.effect_type === 30) {
    const conversion = e.convert_to ? ` → ${schoolName(e.convert_to)}` : "";
    return { cls: "mod-prism", icon: "reticle", school: sch, text: `${schPrefix}Prism${conversion}`, title: baseTitle("Prism") };
  }
  if (kind === "absorb") {
    return { cls: "mod-absorb", icon: "shield", school: sch, text: `Absorb ${int(Math.abs(e.amount_flat || val))}`, title: baseTitle("Absorb") };
  }
  if (src === "aura" || kind === "aura" || kind === "aura-modifier" || kind === "global") {
    const stat = { 28: "outgoing", 23: "incoming", 25: "healing in", 29: "healing out", 31: "pierce", 40: "accuracy", 47: "crit", 98: "crit", 78: "power pip" }[e.effect_type];
    const label = stat ? `${schPrefix}${stat}` : (cleanName || "Aura");
    return { cls: "mod-aura", icon: "spark", school: sch, text: `${val ? mag + " " : ""}${label}${rounds}`, title: baseTitle("Aura") };
  }
  if (kind === "charm" || kind === "charm-related") {
    if (val < 0) {
      return { cls: "mod-weak", icon: "down", school: sch, text: `${mag} Weak`, title: baseTitle("Weakness") };
    }
    return { cls: "mod-blade", icon: "sword", school: sch, text: `${mag} ${schPrefix}Blade`, title: baseTitle("Blade") };
  }
  if (kind === "ward" || kind === "ward-related") {
    if (val < 0) {
      return { cls: "mod-shield", icon: "shield", school: sch, text: `${mag} ${schPrefix}Shield`, title: baseTitle("Shield") };
    }
    return { cls: "mod-trap", icon: "reticle", school: sch, text: `${mag} ${schPrefix}Trap`, title: baseTitle("Trap") };
  }
  return { cls: "mod-aura", icon: "spark", school: sch, text: `${cleanName || e.name || kind}${rounds}`, title: baseTitle(kind) };
}

function effectMatchesSchool(e, spellSchool) {
  if (e.effect_type === 24) return true;
  if (!spellSchool) return true;
  if (!e.damage_type) return true;
  const es = schoolName(e.damage_type).toLowerCase();
  return !es || es === "any" || es === spellSchool.toLowerCase();
}

function effectMarkup(effects, maxChips = 10, highlightSchool = "") {
  if (!Array.isArray(effects) || !effects.length) return "";
  const visible = effects.filter(e => e.kind !== "overtime" && e.kind !== "overtime-related");
  if (!visible.length) return "";
  return `<div class="mod-strip">${visible.slice(0, maxChips).map(e => {
    const m = effectChipMeta(e);
    const dim = highlightSchool && !effectMatchesSchool(e, highlightSchool) ? " mod-dim" : "";
    const prot = e.protected ? `<i class="mod-lock" title="Protected">P</i>` : "";
    const image = e.cloaked ? icon(m.icon) : spellIcon(e.name, icon(m.icon), e.icon_url);
    return `<span class="mod-chip ${m.cls}${dim}" title="${escapeHTML(m.title)}">${image}<span>${escapeHTML(m.text)}</span>${prot}</span>`;
  }).join("")}${visible.length > maxChips ? `<span class="mod-chip mod-more">+${visible.length - maxChips}</span>` : ""}</div>`;
}

// Use the browser's top layer so a scrollable nameplate cannot clip ticks.
function updateTickTip(event) {
  const badge = event.target.closest?.(".dot-badge");
  const tip = badge?.querySelector(".dot-tip");
  if (!tip?.showPopover || badge.contains(event.relatedTarget)) return;
  if (event.type === "pointerout" || event.type === "focusout") {
    if (!badge.matches(":hover, :focus-within")) tip.hidePopover();
    return;
  }
  tip.showPopover();
  const rect = badge.getBoundingClientRect();
  tip.style.left = Math.max(6, Math.min(rect.left, innerWidth - tip.offsetWidth - 6)) + "px";
  const below = rect.bottom + 6;
  tip.style.top = (below + tip.offsetHeight <= innerHeight
    ? below : Math.max(6, rect.top - tip.offsetHeight - 6)) + "px";
}
for (const type of ["pointerover", "pointerout", "focusin", "focusout"]) {
  document.addEventListener(type, updateTickTip);
}

function activeDotMarkup(dots) {
  if (!Array.isArray(dots) || !dots.length) return "";
  return `<div class="dot-strip">${dots.map(dot => {
    const cls = dot.is_heal ? "hot" : dot.kills_target ? "lethal" : "dot";
    const sign = dot.is_heal ? "+" : "";
    const koTag = dot.kills_target ? " &middot; KO" : "";
    const ticksHTML = (dot.ticks || []).map(tk => {
      const wards = Array.isArray(tk.consumed_wards) && tk.consumed_wards.length
        ? `<small>${escapeHTML(tk.consumed_wards.join(", "))}</small>` : "";
      return `<div class="dot-tick-row">
        <span>${tk.tick === 1 ? "Next tick" : `Tick ${tk.tick}`}${wards}</span>
        <b>${sign}${int(tk.damage)}</b>
      </div>`;
    }).join("");
    const verdict = dot.is_heal
      ? `After HoT: ${int(dot.remaining_hp)} HP`
      : dot.kills_target
        ? `Lethal (${int(dot.total_remaining)} total)`
        : `${int(dot.remaining_hp)} HP left after DoT`;
    return `<span class="dot-badge ${cls}" tabindex="0">
      <span class="dot-pill">${spellIcon(dot.name)}${dot.is_heal ? "HoT" : "DoT"} ${sign}${int(dot.next_tick_damage)} next · ${int(dot.total_remaining)} over ${dot.rounds_left}t${koTag}</span>
      <span class="dot-tip" role="tooltip" popover="manual">
        <span class="dot-tip-head"><strong>${escapeHTML(dot.name)}</strong><span>${dot.rounds_left} round${dot.rounds_left === 1 ? "" : "s"} left</span></span>
        <span class="dot-tip-total">Total remaining: <b>${sign}${int(dot.total_remaining)}</b></span>
        <span class="dot-tip-ticks">${ticksHTML}</span>
        <span class="dot-tip-verdict ${dot.kills_target ? "lethal" : ""}">${verdict}</span>
      </span>
    </span>`;
  }).join("")}</div>`;
}

function plateHTML(p, isLive) {
  if (!isLive) {
    const effects = p.id === "wizard"
      ? [["sword", p.blade, "Fireblade"], ["down", -p.weakness, "Weakness"]]
      : [["shield", -p.shield, "Shield"], ["reticle", p.trap, "Trap"]];
    const mods = effects.filter(([, v]) => v).map(([sym, v, lbl]) =>
      `<span class="effect ${v > 0 ? "up" : "down"}" title="${lbl} ${signed(v)}">${icon(sym)}${signed(v)}</span>`).join("");
    const pips = Array.from({ length: 7 }, (_, i) =>
      `<i class="pip ${i < p.power ? "power" : i < p.power + p.normal ? "" : "empty"}"></i>`).join("");
    return `<span class="unit-name">${schoolBadge(p.school)}<strong>${escapeHTML(p.name)}</strong><small>${escapeHTML(p.role)}</small></span>
      <span class="health"><i style="width:${p.max ? 100 * p.hp / p.max : 0}%"></i><b>${int(p.hp)} / ${int(p.max)}</b></span>
      <span class="lower-plate"><span class="pips">${pips}</span>${mods}</span>`;
  }
  const localTeam = isLiveMode() ? liveContext().player.team_id : 0;
  const isEnemy = p.team_id !== localTeam;
  const role = p.is_player ? (p.gid === (liveSnap?.local_player_gid || 0) ? "You" : "Ally")
    : p.is_boss ? "Boss"
    : p.is_minion ? "Minion"
    : isEnemy ? "Enemy"
    : "Ally";
  const sch = schoolName(p.school_id);
  const bel = findBelief(liveSnap, p);
  const inf = beliefSummary(bel);
  const hpPct = p.max_hp ? Math.max(0, Math.min(100, 100 * p.hp / p.max_hp)) : 0;
  const key = beliefKey(p);
  const ghostPct = prevUnitHPPct.has(key) ? Math.max(hpPct, prevUnitHPPct.get(key)) : hpPct;
  const labelName = displayUnitName(p);
  return `<span class="unit-name">${schoolBadge(sch)}<strong>${escapeHTML(labelName)}</strong><small>${role}</small></span>
    <span class="health"><i class="hp-ghost" style="width:${ghostPct}%"></i><i class="hp-fill" style="width:${hpPct}%"></i><b>${int(p.hp)} / ${int(p.max_hp)}</b></span>
    <span class="lower-plate"><span class="pips">${pipMarkup(p.pips || {}, p.archmastery)}</span></span>
    ${effectMarkup(p.effects, 10)}
    ${activeDotMarkup(p.active_dots)}
    ${inf ? `<span class="inferred-line" title="Auto-inferred: ${escapeHTML(inf)}">Inferred: ${escapeHTML(inf)}</span>` : ""}`;
}

function cardRoleIcon(card) {
  const n = String(card.name || "").toLowerCase();
  const tn = String(card.typeName || "").toLowerCase();
  const st = String(card.spellType || "").toLowerCase();
  if (n.includes("prism")) return "role-prism";
  if (tn === "enchantment") return "role-enchant";
  if (tn === "aura" || tn === "global") return "spark";
  if (tn === "charm") return "sword";
  if (tn === "jinx" || n.includes("trap") || n.includes("feint")) return "reticle";
  if (tn === "ward" || n.includes("shield")) return "shield";
  if (st === "damage_over_time" || st === "heal_over_time") return "role-dot";
  if (tn === "aoe") return "role-aoe";
  if (st === "healing") return "spark";
  return "";
}

function cardTargetForecast(card, ctx) {
  if (!card?.pred?.targets?.length || !ctx) return null;
  const isHeal = card.spellType === "healing" || card.spellType === "heal_over_time";
  const pool = isHeal ? ctx.allies : ctx.enemies;
  const targetP = pool.find(p => beliefKey(p) === selectedTargetId) || pool[0];
  if (!targetP) return null;
  const tp = card.pred.targets.find(t => t.gid === targetP.gid);
  return tp && tp.supported ? { tp, isHeal } : null;
}

function synthCardInner(card, ctx = null) {
  const key = card.school.toLowerCase();
  const fam = card.isUtility ? card.typeName : (FAMILY_LABEL[card.spellType] || card.typeName || "");
  const tf = cardTargetForecast(card, ctx);
  let valText = card.high > 0 ? range([card.low, card.high]) : (fam || card.school);
  let footCls = "";
  let sub = card.enchanted ? "Enchanted" : (card.accuracy ? `${Math.round(card.accuracy)}% acc` : card.school);
  if (tf) {
    const ko = !tf.isHeal && (tf.tp.kill_on_hit_probability || 0) >= 0.999999;
    valText = tf.isHeal ? `+${range([tf.tp.min, tf.tp.max])}` : range([tf.tp.min, tf.tp.max]);
    if (ko) {
      footCls = " lethal";
      sub = "Lethal KO";
    } else if (tf.isHeal) {
      footCls = " heal";
      sub = "Heal";
    } else {
      sub = card.enchanted ? (card.raw.enchant_name || "Enchanted") : "Live dmg";
    }
    if (tf.tp.forecast?.over_time) sub = `Total · ${tf.tp.forecast.over_time.ticks.length} ticks`;
  }
  const roleSym = cardRoleIcon(card);
  const roleBadge = roleSym ? `<span class="sc-role-badge" aria-hidden="true">${icon(roleSym)}</span>` : "";
  const artInner = card.creatureArt
    ? `<img class="sc-creature" src="${escapeHTML(card.creatureArt)}" alt=""><span class="sc-school-corner">${schoolBadge(card.school)}</span>`
    : schoolBadge(card.school);
  return `<span class="sc-title" title="${escapeHTML(card.name)}">${escapeHTML(cleanCardTitle(card.name))}</span>
    <span class="sc-art sc-${escapeHTML(SCHOOL_GLYPH[key] ? key : "any")}">
      <span class="sc-pips">${escapeHTML(formatCardCostShort(card))}</span>
      ${artInner}
      ${card.enchanted ? spellIcon(card.raw.enchant_name) : ""}
      ${roleBadge}
      ${fam ? `<span class="sc-fam">${escapeHTML(fam)}</span>` : ""}
    </span>
    <span class="sc-foot${footCls}">${valText}<small>${escapeHTML(sub)}</small></span>`;
}

function activeCard() {
  if (isLiveMode()) {
    const { cards } = liveContext();
    const key = previewCardKey ?? pinnedCardKey;
    return cards.find(c => c.key === key) || cards.find(c => c.key === pinnedCardKey)
      || cards.find(c => c.pred?.targets?.some(t => t.supported)) || cards[0] || null;
  }
  if (isWaitingForLive()) return null;
  const key = previewCardKey ?? pinnedCardKey;
  return standaloneBattle.hand.find(c => c.id === key) || standaloneBattle.hand[0];
}

function updateTopbar() {
  const titleEl = $("battle-title");
  const statusEl = $("battle-status");
  const dotEl = $("status-dot");
  const txtEl = $("status-text");
  if (isLiveMode()) {
    const { d, enemies } = liveContext();
    const lead = enemies.find(e => e.is_boss) || enemies[0];
    titleEl.textContent = lead ? displayUnitName(lead) : "Active Duel";
    const parts = [];
    if (d.is_pvp) parts.push("PvP");
    if (d.round) parts.push(`Round ${d.round}`);
    if (d.phase_name) parts.push(d.phase_name);
    statusEl.hidden = false;
    dotEl.className = "status-dot live";
    txtEl.textContent = parts.length ? parts.join(" · ") : "Live duel";
  } else if (isWaitingForLive()) {
    titleEl.textContent = "Standing by";
    const humanMsg = !waitingMsg || /^no data yet$/i.test(waitingMsg.trim())
      ? "Waiting for live duel"
      : waitingMsg;
    statusEl.hidden = false;
    dotEl.className = "status-dot waiting";
    txtEl.textContent = humanMsg;
  } else {
    titleEl.textContent = standaloneBattle.enemies[0]?.name || "Practice Duel";
    statusEl.hidden = true;
  }
}

function renderDraws(draws) {
  const panel = $("draws");
  const { open_slots: slots = 0, round, received = [], next = [] } = draws || {};
  const rows = [];
  function orderedCards(cards) {
    return `<ol>${cards.map(card => {
      const name = card.name || `Card #${card.template_id}`;
      const enchant = card.enchant_name ? ` + ${card.enchant_name}` : "";
      const source = card.treasure_card || card.sideboard ? " (TC)" : "";
      return `<li>${spellIcon(name, "", card.icon_url)}${escapeHTML(name + enchant + source)}</li>`;
    }).join("")}</ol>`;
  }
  const open = slots ? `${slots} open slot${slots === 1 ? "" : "s"}` : "";
  if (next.length) {
    rows.push(`<div><strong>Next draws · estimate</strong>${open}${orderedCards(next)}</div>`);
  } else if (slots) {
    rows.push(`<div><strong>${open}</strong>Next draws unknown</div>`);
  }
  if (received.length) {
    rows.push(`<div><strong>R${Number(round)} · Received</strong>${orderedCards(received)}</div>`);
  }
  const html = rows.join("");
  panel.hidden = !html;
  if (panel.dataset.rendered !== html) {
    panel.innerHTML = html;
    panel.dataset.rendered = html;
  }
}

function renderHandOwners(ctx) {
  const group = $("hand-owners");
  const others = ctx?.allies.filter(p => p.is_player && p.gid && p !== ctx.player) || [];
  group.hidden = !others.length;
  const viewingAlly = ctx && ctx.caster !== ctx.player;
  $("hand-label").textContent = viewingAlly ? "Visible cards only" : "Your hand";
  $("analysis-title").textContent = viewingAlly ? `Spell analysis · ${displayUnitName(ctx.caster)}` : "Spell analysis";
  renderDraws(viewingAlly ? null : liveSnap?.draws);
  if (!viewingAlly && inspectedAlly) {
    inspectedAlly = "";
    pinnedCardKey = localPin;
    previewCardKey = null;
    lastHandKeys.clear();
  }
  if (!others.length) return;
  const options = [ctx.player, ...others].map(p => {
    const local = p === ctx.player;
    const hand = p.hand || [];
    const visible = hand.filter(c => !c.cloaked).length;
    const cloaked = hand.length - visible;
    const status = hand.length ? `${visible} visible${cloaked ? ` · ${cloaked} cloaked` : ""}` : "No hand data";
    const label = local ? "My hand" : `${displayUnitName(p)} · ${status}`;
    return `<button data-owner="${local ? "" : escapeHTML(String(p.gid))}">${schoolBadge(p.school_id)}${escapeHTML(label)}</button>`;
  }).join("");
  if (group.dataset.options !== options) {
    group.innerHTML = options;
    group.dataset.options = options;
  }
  for (const button of group.children) {
    button.setAttribute("aria-pressed", button.dataset.owner === inspectedAlly);
  }
}

function renderBattle() {
  updateTopbar();
  const ctx = isLiveMode() ? liveContext() : null;
  renderHandOwners(ctx);
  renderAllyDetail(ctx);
  const enemiesEl = $("enemies");
  const hitLabelsEl = $("hit-labels");
  const targetSel = $("target");
  const casterEl = document.querySelector(".actor.caster");
  const playerPlate = $("player");
  const orderEl = $("order");
  let waitBanner = $("stage-waiting");

  if (isWaitingForLive()) {
    const globalBanner = $("global-banner");
    const alliesStrip = $("allies-strip");
    const liveFeed = $("live-feed");
    if (globalBanner) globalBanner.hidden = true;
    if (alliesStrip) alliesStrip.hidden = true;
    $("party-actors").hidden = true;
    if (liveFeed) liveFeed.hidden = true;
    if (casterEl) casterEl.hidden = true;
    if (playerPlate) { playerPlate.hidden = true; playerPlate.innerHTML = ""; }
    if (orderEl) { orderEl.hidden = true; orderEl.innerHTML = ""; }
    enemiesEl.innerHTML = "";
    hitLabelsEl.innerHTML = "";
    targetSel.innerHTML = `<option value="">No target</option>`;
    if (!waitBanner) {
      waitBanner = document.createElement("div");
      waitBanner.id = "stage-waiting";
      waitBanner.className = "stage-waiting";
      document.querySelector(".stage")?.append(waitBanner);
    }
    const humanMsg = !waitingMsg || /^no data yet$/i.test(waitingMsg.trim())
      ? "Waiting for a live battle"
      : waitingMsg;
    waitBanner.hidden = false;
    waitBanner.innerHTML = `<strong>${escapeHTML(humanMsg)}</strong>
      <p>Enter a battle in Wizard101 to mirror your live hand and stats.</p>`;
    $("count").textContent = "0 cards";
    $("spells").innerHTML = `<div class="hand-empty">No cards &mdash; your live deck appears here once you enter a battle.</div>`;
    $("inspect").innerHTML = "";
    $("forecast").innerHTML = `<p class="stamp">Standing by</p>
      <div class="unsupported-box">No active duel yet.</div>`;
    $("results").innerHTML = `<p class="footnote">Battle math and inferred enemy stats appear automatically once a live duel starts.</p>`;
    reportClient("waiting", humanMsg);
    return;
  }

  if (waitBanner) waitBanner.hidden = true;
  if (casterEl) casterEl.hidden = false;
  if (playerPlate) playerPlate.hidden = false;
  if (orderEl) orderEl.hidden = false;

  if (isLiveMode()) {
    const { player, caster, enemies, allies, cards } = ctx;
    const casterImg = document.querySelector(".actor.caster img");
    if (casterImg) casterImg.src = wizardArt(player.school_id);
    $("player").innerHTML = plateHTML(player, true);
    const shownEnemies = enemies.slice(0, 4);
    enemiesEl.innerHTML = shownEnemies.map((e, i) => {
      const id = escapeHTML(beliefKey(e));
      const eName = displayUnitName(e);
      return `<div class="enemy-slot" data-slot="${i}">
        <button class="plate enemy" data-target="${id}">${plateHTML(e, true)}${lastCastHTML(e)}</button>
        <div class="portrait-space">
          <button class="actor live-portrait" data-target="${id}" aria-label="Target ${escapeHTML(eName)}">
            ${portraitMarkup(e)}
          </button>
        </div>
      </div>`;
    }).join("");
    hitLabelsEl.innerHTML = shownEnemies.map((e, i) =>
      `<button class="hit-label" data-slot="${i}" data-target="${escapeHTML(beliefKey(e))}"></button>`).join("");

    const firstTeam = ctx.d.first_team;
    const orderUnits = firstTeam === shownEnemies[0]?.team_id ? [...shownEnemies, ...allies] : [...allies, ...shownEnemies];
    const orderText = firstTeam == null ? "Unknown" : firstTeam === player.team_id ? "Allies first" : "Enemies first";
    $("order").innerHTML = `<div><small>Turn order</small><strong>${orderText}</strong></div>
      <div class="turn-sequence">${orderUnits.map(u => {
        const uName = displayUnitName(u);
        return `<button class="turn ${firstTeam === u.team_id ? "active" : ""}" data-turn="${escapeHTML(beliefKey(u))}" title="${escapeHTML(uName)}">
          ${portraitMarkup(u)}</button>`;
      }).join(icon("arrow"))}</div>`;

    // Sync target selection (include allies for healing cards).
    const card = activeCard();
    const isHeal = card && (card.spellType === "healing" || card.spellType === "heal_over_time");
    const targetPool = isHeal ? allies : shownEnemies;
    const targetOpts = targetPool.map(p => ({ id: beliefKey(p), name: displayUnitName(p) }));
    targetSel.innerHTML = targetOpts.map(o => `<option value="${escapeHTML(o.id)}">${escapeHTML(o.name)}</option>`).join("");
    if (!targetOpts.some(o => o.id === selectedTargetId)) selectedTargetId = targetOpts[0]?.id || "";
    targetSel.value = selectedTargetId;

    // Render global bubble banner, allies strip, and live battle feed.
    renderGlobalBanner(liveSnap.duel);
    renderAlliesStrip(allies, player, ctx.blade);
    renderLiveFeed(liveSnap.combat_log, { player, enemies, allies });

    // Render hand cards (animate newly drawn cards only) with instant live math pills.
    if (!cards.some(c => c.key === pinnedCardKey)) pinnedCardKey = card?.key ?? null;
    const ready = cards.filter(c => !missingPips(caster, c)).length;
    $("count").textContent = cards.length ? `${ready} of ${cards.length} ready` : "";
    const empty = caster === player ? "In battle — no cards decoded in hand yet."
      : caster.hand?.length ? "Only cloaked cards are visible." : "The client hasn't revealed any cards for this wizard.";
    const nextHandKeys = new Set(cards.map(c => c.key));
    $("spells").innerHTML = cards.length ? cards.map((c, idx) => {
      const short = missingPips(caster, c);
      const dealCls = lastHandKeys.size > 0 && !lastHandKeys.has(c.key) ? " deal-in" : "";
      if (c.artPath) {
        const badge = c.enchanted ? `<span class="card-badge">${escapeHTML(c.raw.enchant_name || "Ench")}</span>` : "";
        const tf = cardTargetForecast(c, ctx);
        let livePill = "";
        if (tf) {
          const ko = !tf.isHeal && (tf.tp.kill_on_hit_probability || 0) >= 0.999999;
          const pCls = ko ? " lethal" : tf.isHeal ? " heal" : "";
          const txt = tf.isHeal ? `+${range([tf.tp.min, tf.tp.max])}` : (ko ? `KO · ${range([tf.tp.min, tf.tp.max])}` : range([tf.tp.min, tf.tp.max]));
          livePill = `<span class="card-live-dmg${pCls}">${txt}</span>`;
        }
        return `<button class="spell ${short ? "unready" : ""}${dealCls}" data-card="${escapeHTML(c.key)}" aria-keyshortcuts="${idx + 1}"
          aria-label="${escapeHTML(c.name)}">${badge}<img src="${c.artPath}" alt="${escapeHTML(c.name)}">${livePill}</button>`;
      }
      return `<button class="spell synth-card ${short ? "unready" : ""}${dealCls}" data-card="${escapeHTML(c.key)}" aria-keyshortcuts="${idx + 1}"
        aria-label="${escapeHTML(c.name)}">${synthCardInner(c, ctx)}</button>`;
    }).join("") : `<div class="hand-empty">${empty}</div>`;
    lastHandKeys = nextHandKeys;
    reportClient("duel", `round=${liveSnap.duel.round} parts=${liveSnap.duel.participants.length} hand=${cards.length}`);
  } else {
    const { wizard, enemies, hand } = standaloneBattle;
    const casterImg = document.querySelector(".actor.caster img");
    if (casterImg) casterImg.src = "art/wizard.webp";
    $("player").innerHTML = plateHTML(wizard, false);
    const slotClasses = ["first", "second"];
    const actorClasses = ["boss", "minion"];
    enemiesEl.innerHTML = enemies.map((e, i) => `
      <button class="actor ${actorClasses[i]}" data-target="${e.id}" aria-label="Target ${escapeHTML(e.name)}">
        <img src="art/${e.id}.webp" alt="">
      </button>
      <button class="plate enemy ${slotClasses[i]}" data-target="${e.id}">${plateHTML(e, false)}</button>`).join("");
    hitLabelsEl.innerHTML = enemies.map((e, i) =>
      `<button class="hit-label" data-slot="${i}" data-target="${e.id}"></button>`).join("");
    $("order").innerHTML = `<div><small>Turn order</small><strong>Your turn</strong></div>
      <div class="turn-sequence">${[wizard, ...enemies].map((u, i) =>
        `<button class="turn ${i ? "" : "active"}" data-turn="${u.id}" title="${i + 1}. ${escapeHTML(u.name)}">
          <img src="art/${u.id}-head.webp" alt="${escapeHTML(u.name)}"></button>`).join(icon("arrow"))}</div>`;

    targetSel.innerHTML = enemies.map(e => `<option value="${e.id}">${escapeHTML(e.name)}</option>`).join("");
    if (!enemies.some(e => e.id === selectedTargetId)) selectedTargetId = enemies[0].id;
    targetSel.value = selectedTargetId;

    const ready = hand.filter(s => pipValue(wizard, s) >= s.cost).length;
    $("count").textContent = `${ready} of ${hand.length} ready`;
    $("spells").innerHTML = hand.map((s, idx) => {
      const short = Math.max(0, s.cost - pipValue(wizard, s));
      return `<button class="spell ${short ? "unready" : ""}" data-card="${s.id}" aria-keyshortcuts="${idx + 1}"
        aria-label="${escapeHTML(s.name)}"><img src="art/${s.id}.jpg" alt="${escapeHTML(s.name)}"></button>`;
    }).join("");
  }

  bindTargetHandlers();
  updatePreview();
}

function bindTargetHandlers() {
  for (const el of document.querySelectorAll("[data-target]")) {
    el.onclick = () => { selectedTargetId = el.dataset.target; updatePreview(); };
  }
}

function tierText(tier) {
  const map = {
    decoded: "Live", template: "Template", inferred: "Inferred",
    unvalidated: "Assumed", assumed: "Assumed", unsupported: "Unsupported", conflict: "Conflict",
  };
  return map[String(tier || "").toLowerCase()] || "Auto";
}

function renderTier(tier) {
  const key = String(tier || "").toLowerCase();
  const label = escapeHTML(tierText(key));
  if (key === "unsupported" || key === "conflict" || key === "assumed" || key === "unvalidated") {
    return `<span class="tier-pill ${escapeHTML(key)}">${label}</span>`;
  }
  return `<span class="tier-text ${escapeHTML(key)}">${label}</span>`;
}

function cleanStepNote(note) {
  if (!note) return "";
  let text = String(note).trim();
  const noise = [
    /^caster charm matched (original|card|damage) spell school$/i,
    /^target ward matched (final|damage) spell school$/i,
    /^caster aura$/i,
    /^target aura$/i,
  ];
  if (noise.some(re => re.test(text))) return "";
  text = text
    .replace(/raw\s+([0-9.]+)%\s*->\s*effective\s+([0-9.]+)%/i, (_, raw, eff) =>
      `${trimNumber(raw, 1)}% → ${trimNumber(eff, 1)}% after curve`)
    .replace(/->/g, "→")
    .replace(/(\d+\.\d{2,})%/g, (_, num) => `${trimNumber(num, 1)}%`);
  return text;
}

function resolveTargetName(idOrGid, fallbackName) {
  if (idOrGid && idOrGid === lastLocalGID) return "You";
  if (duelNames.has(idOrGid)) return duelNames.get(idOrGid);
  if (fallbackName && !isHexName(fallbackName)) return fallbackName;
  const participants = liveSnap?.duel?.participants || lastKnownParticipants;
  if (Array.isArray(participants)) {
    const key = typeof idOrGid === "number" || typeof idOrGid === "bigint" ? `0x${idOrGid.toString(16)}` : String(idOrGid || "");
    const found = participants.find(p => beliefKey(p) === key || (p.gid && p.gid === idOrGid) || p.name === key);
    if (found) return displayUnitName(found, participants);
  }
  return idOrGid ? "Combatant" : "Unknown";
}

function recordedHit(ev) {
  const crit = ev.blocked ? " · Blocked" : ev.critical ? " · Crit" : "";
  const sign = ev.kind === "heal" || ev.kind === "hot_tick" ? "+" : "";
  return sign + int(ev.observed_amount ?? 0) + crit;
}

function hitExplanation(ev) {
  if (!ev.hit) return "";
  const { before_hp, after_hp, stages = [] } = ev.hit;
  const hp = `HP ${int(before_hp)} → ${int(after_hp)}`;
  const path = stages.map(s => `${s.name} ${int(s.amount)}`).join(" → ");
  return stages.length > 1 ? `${hp} · ${path}` : hp;
}

function lastCast(unit) {
  return liveSnap.combat_log?.findLast(ev => ev.duel_id === lastDuelID &&
    ev.caster_gid === unit.gid && ev.kind === "cast" && ev.spell_name && ev.source === "client_log");
}

function lastCastHTML(unit) {
  const cast = lastCast(unit);
  if (!cast) return "";
  return `<span class="last-cast">R${cast.round} · Cast ${spellIcon(cast.spell_name)}${escapeHTML(cast.spell_name)}</span>`;
}

function recapUnit(gid) {
  const p = duelUnits.get(gid);
  return `${p ? portraitMarkup(p) : ""}${escapeHTML(resolveTargetName(gid))}`;
}

// Keep the original forecast and each party member's latest hit on screen
// independently of the hand. The game resolves HP before animations finish.
function renderRecap(snap) {
  const recap = $("round-recap");
  const last = snap.last_attack;
  const duelID = snap.duel?.duel_id ?? last?.duel_id ?? lastDuelID;
  const hits = (snap.combat_log || []).filter(ev => ev.duel_id === duelID &&
    ev.source === "client_log" && ev.kind === "damage");
  const local = snap.local_player_gid || last?.caster_gid || lastLocalGID;
  const me = duelUnits.get(local);
  const party = [...duelUnits.values()].filter(p => p.is_player && p.team_id === me?.team_id);
  const rows = [];
  for (const gid of new Set([local, ...party.map(p => p.gid)])) {
    if (!gid) continue;
    const mine = gid === local;
    const byCaster = hits.filter(ev => ev.caster_gid === gid);
    const recent = byCaster.at(-1);
    const saved = mine ? last : snap.bladed_attacks?.[gid];
    const attack = saved && (!recent || saved.round > recent.round ||
      (saved.round === recent.round && (mine || saved.card.name === recent.spell_name))) ? saved : null;
    if (!recent && !attack) continue;
    const round = attack?.round ?? recent.round;
    const spell = attack?.card.name || recent?.spell_name || "Attack";
    const results = byCaster.filter(ev => ev.round === round && ev.spell_name === spell);
    const targets = results.length ? [...new Set(results.map(ev => ev.target_gid))] : attack.targets.map(t => t.gid);
    const caster = mine ? "You" : resolveTargetName(gid);
    const title = attack?.card.enchant_name ? spell + " + " + attack.card.enchant_name : spell;
    rows.push(`<div class="attack"><strong>${spellIcon(spell, "", attack?.card.icon_url)}${escapeHTML(caster)} · ${escapeHTML(title)} <small>R${round}</small></strong>
      ${attack?.blade_name ? `<div class="blade-note">Estimate with ${escapeHTML(attack.blade_name)}${attack.base_card ? " · base attack" : ""}</div>` : ""}
      ${targets.map(target => {
        const tp = attack?.targets.find(t => t.gid === target);
        const targetHits = results.filter(ev => ev.target_gid === target);
        const actual = targetHits.map(recordedHit).join(" + ");
        const total = tp?.spell_type === "damage_over_time" ? "Full spell · " : "";
        return `<div class="hit-result"><span>${recapUnit(target)}</span>
          ${actual ? `<b>${actual}</b>` : ""}
          ${targetHits.map(hitExplanation).filter(Boolean).map(line => `<small>${escapeHTML(line)}</small>`).join("")}
          ${tp ? `<small>${total}Normal ${range([tp.min, tp.max])} · Crit ${range([tp.crit_min, tp.crit_max])} (${probabilityText(critChance(tp))})</small>` : ""}
        </div>`;
      }).join("")}</div>`);
  }
  const incoming = (snap.combat_log || []).filter(ev => ev.duel_id === duelID &&
    duelUnits.get(ev.target_gid)?.team_id === me?.team_id &&
    ["damage", "heal", "dot_tick", "hot_tick"].includes(ev.kind));
  const round = incoming.at(-1)?.round;
  if (incoming.length) {
    const changes = incoming.filter(ev => ev.round === round).reverse().map(ev => {
      const fmt = formatFeedEvent(ev, { player: me });
      return `<div class="party-change ${fmt.cls}">${fmt.text}${fmt.sub ? `<small>${escapeHTML(fmt.sub)}</small>` : ""}</div>`;
    });
    rows.push(`<div class="attack"><strong>Party HP · R${round}</strong>${changes.join("")}</div>`);
  }
  recap.hidden = !rows.length;
  recap.innerHTML = rows.length ? `<div class="recap-title">Last attacks <button type="button" class="text-button">Full log</button></div>${rows.join("")}` : "";
  if (rows.length) recap.querySelector("button").onclick = openLog;
}

function liveBranchesHTML(f) {
  if (!f || !Array.isArray(f.branches) || !f.branches.length || !Array.isArray(f.rolls) || !f.rolls.length) return "";
  const pairs = new Map(f.rolls.map(r => [r, {}]));
  for (const b of f.branches) {
    const pair = pairs.get(b.roll) || {};
    pair[b.critical ? "critical" : "normal"] = b;
    pairs.set(b.roll, pair);
  }
  const cell = b => b ? `${int(b.damage)} <small>${probabilityText(b.probability)} &middot; ${b.ko ? "KO" : "survives"}</small>` : "&mdash;";
  const rows = f.rolls.map(r => {
    const { normal, critical } = pairs.get(r) || {};
    const state = normal?.ko ? "KO" : critical?.ko ? "Critical KO" : "Survives";
    const cls = normal?.ko ? "up" : critical?.ko ? "crit-ko" : "";
    return `<div class="branch-row"><span>Roll ${int(r)}</span><span>${cell(normal)}</span><span>${cell(critical)}</span><span class="${cls}">${state}</span></div>`;
  }).join("");
  return `<details class="branches"><summary>Outcome branches <span>per hit</span></summary>
    <div class="branch-row branch-head"><span>Base roll</span><span>Normal</span><span>Critical</span><span>Outcome</span></div>${rows}</details>`;
}

function familyRowsHTML(f, row) {
  if (!f) return "";
  let extra = "";
  if (f.heal) {
    extra += row("Heal range (normal)", "", range([f.heal.normal_min, f.heal.normal_max])) +
      row("Heal range (critical)", "", range([f.heal.crit_min, f.heal.crit_max]));
  }
  if (f.drain) {
    extra += row("Drain heal return", `${Math.round((f.drain.heal_fraction || 0) * 100)}%`, int(f.drain.expected_heal || 0));
  }
  return extra;
}

function pulseTable(f) {
  const ot = f.over_time;
  const pulses = ot ? [ot.initial, ...ot.ticks].filter(Boolean) : f.multi_hit?.sub_hits;
  if (!pulses?.length) return "";
  return `<table class="pulses"><thead><tr><th>Stage</th><th>Normal</th><th>Critical</th></tr></thead>
    <tbody>${pulses.map((pulse, i) => {
      const hit = pulse.forecast;
      const label = ot ? (pulse.is_initial ? "Initial hit" : `Tick ${pulse.round}`) : `Hit ${i + 1}`;
      const wards = pulse.consumed_wards?.length ? `<small>${escapeHTML(pulse.consumed_wards.join(", "))}</small>` : "";
      return `<tr><th>${label}${wards}</th><td>${range([hit.normal_min, hit.normal_max])}</td>
        <td>${range([hit.crit_min, hit.crit_max])}</td></tr>`;
    }).join("")}</tbody></table>`;
}

function critChance(tp) {
  return tp.critical_chance ?? tp.forecast?.critical_chance ?? 0;
}

function outcomeMarkup(tp) {
  const crit = critChance(tp);
  const normal = tp.forecast?.multi_hit?.none_critical_chance ?? (1 - crit);
  const mixed = 1 - crit - normal;
  const option = (label, chance, min, max) => `<div class="outcome${chance > .5 ? " likely" : ""}">
    <span>${label}</span><b>${range([min, max])}</b><strong>${probabilityText(chance)} chance</strong></div>`;
  return `<div class="outcomes" title="Estimated chance on a successful cast, after block">
    ${option("Normal", normal, tp.min, tp.max)}
    ${option("Critical", crit, tp.crit_min, tp.crit_max)}
    </div>${mixed > .0001 ? `<small>Mixed hits · ${probabilityText(mixed)}</small>` : ""}`;
}

function enemyOutlook(ctx, target) {
  const enemy = ctx.enemies.includes(target) ? target : ctx.enemies.find(p => p.is_boss) || ctx.enemies[0];
  if (!enemy) return "";
  const school = schoolName(enemy.school_id);
  const events = (liveSnap.combat_log || []).filter(ev => !ev.duel_id || ev.duel_id === ctx.d.duel_id);
  const last = events.findLast(ev => ev.caster_gid === enemy.gid && ["cast", "damage", "heal"].includes(ev.kind));
  const revive = events.findLast(ev => ev.target_gid === enemy.gid && ev.possible_revive);
  const revealed = events.findLast(ev => ev.caster_gid === enemy.gid && ev.kind === "card_revealed");
  const lines = [];
  if (enemy.hp <= 0) lines.push("Defeated");
  else if (enemy.stunned) lines.push("Stunned");
  else {
    const pips = livePipTotal(enemy, school);
    lines.push(`${pips} ${school} pip value · ${enemy.pips?.shadow || 0} shadow`);
    const spells = liveSnap.combatdb?.spells || {};
    const affordable = card => {
      const info = spells[card.name];
      const cost = info?.cost?.regular_pips ?? card.pip_cost;
      const school = info?.school || card.school;
      return school && cost != null && !missingPips(enemy, {
        school, cost, schoolPips: info?.cost?.school_pips, xPip: info?.cost?.x_pip,
      });
    };
    const options = (enemy.hand || []).filter(c => c.name && !c.cloaked && affordable(c));
    const names = [...new Set(options.map(c => c.name))];
    if (ctx.d.phase_name === "Planning") {
      lines.push(names.length ? `Possible from hand · ${names.join(", ")}` : "Next cast unknown");
    }
    if (!names.length && ctx.enemies.length === 1) {
      const seen = events.filter(ev => ev.kind === "effect_added" && ev.target_gid === ctx.player.gid)
        .map(ev => ev.spell_name);
      const active = (ctx.player.active_dots || []).filter(dot => !dot.is_heal).map(dot => dot.name);
      const repeats = [...new Set([...active, ...seen.reverse()])].filter(name =>
        spells[name]?.damage?.has_over_time && affordable(spells[name]));
      if (repeats.length) lines.push(`Seen on you · within pip budget · ${repeats.join(", ")}`);
    }
  }
  if (revealed) lines.push(`R${revealed.round} · Revealed during execution · ${revealed.spell_name}`);
  if (last) {
    const action = last.spell_name || (last.kind === "damage" ? `${int(last.observed_amount)} HP lost by target` : last.kind);
    lines.push(`R${last.round} · ${last.confidence === "low" ? "Possible " : ""}${action}`);
  }
  if (revive) lines.push(`R${revive.round} · Possible half-health revive`);
  const incoming = (ctx.player.active_dots || []).filter(dot => !dot.is_heal);
  if (incoming.length) {
    const next = incoming.reduce((sum, dot) => sum + dot.next_tick_damage, 0);
    lines.push(`Next ticks on you · est. −${int(next)} HP (${incoming.map(dot => dot.name).join(", ")})`);
  }
  return `<div class="outlook"><strong>${portraitMarkup(enemy)}${escapeHTML(displayUnitName(enemy))}</strong>
    ${lines.map(line => `<span>${escapeHTML(line)}</span>`).join("")}</div>`;
}

function renderLiveAnalysis(card, ctx) {
  const { caster: player, enemies, allies } = ctx;
  const casterName = player === ctx.player ? "You" : escapeHTML(displayUnitName(player));
  const isHeal = card.spellType === "healing" || card.spellType === "heal_over_time";
  const pool = isHeal ? allies : enemies;
  const targetSel = $("target");
  const wantOpts = pool.map(p => ({ id: beliefKey(p), name: displayUnitName(p) }));
  if ([...targetSel.options].map(o => o.value).join("|") !== wantOpts.map(o => o.id).join("|")) {
    targetSel.innerHTML = wantOpts.map(o => `<option value="${escapeHTML(o.id)}">${escapeHTML(o.name)}</option>`).join("");
  }
  if (!wantOpts.some(o => o.id === selectedTargetId)) selectedTargetId = wantOpts[0]?.id || "";
  targetSel.value = selectedTargetId;

  const targetP = pool.find(p => beliefKey(p) === selectedTargetId) || pool[0];
  const tp = card.pred?.targets?.find(t => t.gid === targetP?.gid);
  const short = missingPips(player, card);

  // Floating enemy hit labels (never stamp "Unsup" over the boss's head).
  for (const label of document.querySelectorAll(".hit-label")) {
    const eId = label.dataset.target;
    const eP = enemies.find(e => beliefKey(e) === eId);
    const eTp = !isHeal && eP && card.pred?.targets?.find(t => t.gid === eP.gid);
    if (!eTp || !eTp.supported) {
      label.hidden = true;
      label.innerHTML = "";
      continue;
    }
    label.hidden = false;
    const ko = eTp.kill_on_hit_probability || 0;
    const badge = short ? "Pips short" : (ko >= 0.999999 ? "Lethal" : ko > 0 ? "Possible KO" : "Survives");
    label.className = "hit-label " + (badge === "Lethal" ? "lethal" : ko > 0 ? "" : "neutral");
    const chance = critChance(eTp);
    const crit = chance > 0 ? `<span class="${chance > .5 ? "likely" : ""}">Crit ${range([eTp.crit_min, eTp.crit_max])} · ${Math.round(chance * 100)}%</span>` : "";
    const timing = eTp.forecast?.over_time ? " · Full duration" : "";
    label.innerHTML = `<span class="${chance <= .5 ? "likely" : ""}">Normal ${range([eTp.min, eTp.max])}</span>${crit}<em>${badge}${timing}</em>`;
  }

  // Spell header button.
  const thumb = card.artPath
    ? `<span class="thumb"><img src="${card.artPath}" alt=""></span>`
    : card.creatureArt
      ? `<span class="thumb synth-thumb"><img class="sc-creature" src="${escapeHTML(card.creatureArt)}" alt=""></span>`
      : `<span class="thumb synth-thumb">${schoolBadge(card.school)}</span>`;
  const famLabel = card.isUtility ? card.typeName : (FAMILY_LABEL[card.spellType] || card.typeName || "");
  const famTxt = famLabel ? ` <b>&middot;</b> ${escapeHTML(famLabel)}` : "";
  const enchant = card.raw.enchant_name
    ? ` <span class="enchantment">+ ${spellIcon(card.raw.enchant_name)}${escapeHTML(card.raw.enchant_name)}</span>`
    : "";
  $("inspect").innerHTML = `${thumb}<span><strong>${escapeHTML(card.name)}${enchant}</strong>
    <small>${schoolBadge(card.school)}${escapeHTML(card.school)} <b>&middot;</b> ${escapeHTML(formatCardCostLong(card))}${famTxt}</small></span>${icon("magnifier")}`;

  const activeModsHTML = enemyOutlook(ctx, targetP) + (() => {
    const myMods = effectMarkup(player.effects, Infinity, card.school) + activeDotMarkup(player.active_dots);
    const tgtMods = targetP && targetP !== player ? effectMarkup(targetP.effects, Infinity, tp?.final_school || card.school) : "";
    const tgtDots = targetP && targetP !== player ? activeDotMarkup(targetP.active_dots) : "";
    const globals = Array.isArray(liveSnap?.duel?.globals) ? liveSnap.duel.globals : [];
    const globalMods = globals.length ? effectMarkup(globals, Infinity, card.school) : "";
    if (!myMods && !tgtMods && !tgtDots && !globalMods) return "";
    return `<div class="active-mods-box">
      ${globalMods ? `<div class="mods-group"><span class="mods-label">Global bubble</span>${globalMods}</div>` : ""}
      ${myMods ? `<div class="mods-group"><span class="mods-label">On ${player === ctx.player ? "you" : casterName}</span>${myMods}</div>` : ""}
      ${(tgtMods || tgtDots) ? `<div class="mods-group"><span class="mods-label">On ${escapeHTML(targetP ? displayUnitName(targetP) : "target")}</span>${tgtMods}${tgtDots}</div>` : ""}
    </div>`;
  })();

  if (!tp || !tp.supported) {
    if (card.isUtility || card.dbInfo?.modifiers?.length) {
      const roleMap = {
        Charm: "Applies a blade or weakness charm.",
        Ward: "Applies a trap or shield ward.",
        Jinx: "Applies a trap or debuff to the target.",
        Aura: "Applies a multi-round personal aura.",
        Enchantment: "Enhances another card in the caster’s hand.",
        Global: "Changes the battlefield global bubble.",
        Steal: "Manipulates or steals hanging effects.",
        Manipulation: "Modifies pips, wards, or turn state.",
      };
      const desc = card.dbInfo?.modifiers?.map(effectDescription).join(" · ") || roleMap[card.typeName] || "Conditional or multi-stage spell";
      $("forecast").innerHTML = `<p class="stamp">${escapeHTML(card.typeName || "Spell")}</p>
        <div class="utility-box"><strong>${escapeHTML(cleanCardTitle(card.name))}</strong><span>${escapeHTML(desc)}</span></div>
        ${short ? `<div class="notice">Need ${escapeHTML(short)}</div>` : ""}`;
      const option = player === ctx.player && liveSnap.blade_options?.find(b => b.hand_index === ctx.cards.findIndex(c => c.key === card.key));
      const hint = option && !short ? "Pin this blade and click a teammate to preview their hit this round." : "Select a damage or healing card to see its forecast.";
      $("results").innerHTML = `${activeModsHTML}<p class="footnote">${hint}</p>`;
      return;
    }
    const reason = tp?.unsupported_reason || "This spell's mechanics aren't modeled yet.";
    $("forecast").innerHTML = `<p class="stamp">${escapeHTML(FAMILY_LABEL[tp?.spell_type || card.spellType] || "Unsupported")}</p>
      <div class="unsupported-box">${escapeHTML(reason)}</div>`;
    $("results").innerHTML = `${activeModsHTML}<p class="footnote">Exact forecast isn't available for this spell yet.</p>`;
    return;
  }

  const f = tp.forecast || {};
  const tier = tp.evidence_tier || "template";
  const allNotes = (f.notes || []).join(" ");
  const stamp = f.over_time ? (isHeal ? "Total healing over time" : "Full spell damage") : (isHeal ? "Estimated heal" : "Estimated damage");
  const koHit = tp.kill_on_hit_probability || 0;
  const verdict = isHeal
    ? `Expected +${int(tp.expected_damage || 0)} HP`
    : (koHit >= 0.999999 ? (f.over_time ? "Lethal by final tick" : "Lethal on hit") : koHit > 0 ? "Possible KO" : "Survives");
  const second = isHeal
    ? `${probabilityText((tp.accuracy || 0) / 100)} accuracy`
    : `${probabilityText(tp.kill_probability || 0)} lethal after accuracy`;
  const metaParts = [];
  if (tier === "inferred") metaParts.push("Inferred enemy stats");
  else if (tier === "template") metaParts.push("Spell template · estimated target stats");
  else if (tier === "unvalidated" || tier === "assumed") metaParts.push("Assumed enemy stats");
  if (tp.final_school && tp.final_school !== card.school) metaParts.push(`${escapeHTML(card.school)} → ${escapeHTML(tp.final_school)}`);
  const sourceLine = metaParts.join(" &middot; ");

  $("forecast").innerHTML = `<p class="stamp">${stamp}</p>
    ${card.projectedBlade ? `<div class="blade-note">Preview with ${escapeHTML(card.projectedBlade)} this round</div>` : ""}
    ${outcomeMarkup(tp)}
    ${pulseTable(f)}
    <div class="verdict"><strong class="${isHeal || !koHit ? "life" : ""}">${verdict}</strong>
      <span class="divider"></span><span>${second}</span></div>
    <div class="odds">On hit, after block · Accuracy ${percentText(tp.accuracy || 0)} · Expected ${int(tp.expected_damage || 0)}</div>
    ${sourceLine ? `<div class="confidence" title="${escapeHTML(allNotes)}">${sourceLine}</div>` : ""}
    ${short ? `<div class="notice">Preview only &middot; Need ${escapeHTML(short)}</div>` : ""}`;

  const row = (name, change, val, cls = "") => `<div class="calc-row ${cls}"><span>${name}</span><span>${change}</span><span>${val}</span></div>`;
  if (view === "math") {
    const lowB = (f.branches || []).filter(b => !b.critical).sort((a, b) => a.roll - b.roll)[0];
    const highB = (f.branches || []).filter(b => !b.critical).sort((a, b) => a.roll - b.roll).at(-1);
    let body = row("Stage", "Factor", "Value", "small");
    if (card.high > 0 && !f.over_time) body += row("Base spell", "&mdash;", range([card.low, card.high]));
    if (lowB && Array.isArray(lowB.steps)) {
      const titleCase = s => s ? s.charAt(0).toUpperCase() + s.slice(1) : s;
      lowB.steps.forEach((st, idx) => {
        if (st.name === "base + enchant" && !st.add) return;
        const hi = highB?.steps?.[idx];
        const pct = typeof st.factor === "number" ? (st.factor - 1) * 100 : 0;
        const col = pct > 0 ? "up" : pct < 0 ? "down" : "";
        const note = cleanStepNote(st.note);
        body += row(`${escapeHTML(titleCase(st.name))}${note ? `<sub>${escapeHTML(note)}</sub>` : ""}`,
          st.add ? `${st.add > 0 ? "+" : ""}${int(st.add)}` : (pct ? `<span class="${col}">&times;${(1 + pct / 100).toFixed(2)}</span>` : "&mdash;"),
          range([st.after ?? st.before ?? 0, hi?.after ?? st.after ?? 0]));
      });
    }
    body += row("Normal total", "", range([tp.min, tp.max]), "total");
    body += row("Critical total", tp.critical_multiplier ? `&times;${trimNumber(tp.critical_multiplier)}` : "", range([tp.crit_min, tp.crit_max]));
    body += familyRowsHTML(f, row);
    body += liveBranchesHTML(f);
    $("results").innerHTML = activeModsHTML + body;
  } else {
    const pStats = player.stats || {};
    const tBel = targetP ? findBelief(liveSnap, targetP) : null;
    const infRes = tp.inferred_resist?.informative ? `${formatCandidateRanges(tp.inferred_resist)}%` : "Not yet observed";
    const infFlat = tp.inferred_flat_resist?.informative ? formatCandidateRanges(tp.inferred_flat_resist) : null;
    const infBlk = tp.inferred_block?.informative ? formatCandidateRanges(tp.inferred_block) : null;
    const ledger = f.pierce || { start: 0, aura: 0, wards: 0, resist: 0, unused: 0 };
    const combatantRows = [
      ["Health", int(player.hp), int(targetP?.hp || 0)],
      ["Damage / pierce", `${percentText(pStats.stat_damage || pStats.damage_pct || 0)} / ${percentText(pStats.stat_pierce || pStats.pierce || 0)}`, "&mdash;"],
      ["Crit / block rating", `${int(pStats.crit_rating || 0)} / ${int(pStats.block_rating || 0)}`, `${int(targetP?.stats?.crit_rating || 0)} / ${int(targetP?.stats?.block_rating || 0)}`],
    ];
    if (player.archmastery) {
      combatantRows.push(["Archmastery orb", `${player.archmastery.points}/${player.archmastery.max_points}`, "&mdash;"]);
    }
    const inferredRows = [
      [`${tp.final_school || card.school} resist`, "&mdash;", escapeHTML(infRes)],
    ];
    if (infFlat) inferredRows.push(["Flat resist", "&mdash;", escapeHTML(infFlat)]);
    if (infBlk) inferredRows.push(["Block rating", "&mdash;", escapeHTML(infBlk)]);
    inferredRows.push(["Stat source", "&mdash;", renderTier(tier)]);

    const pierceRows = [
      ["Pierce", `start ${percentText(ledger.start)}`, `unused ${percentText(ledger.unused)}`],
      ["Pierce spent", `aura ${percentText(ledger.aura)}`, `shields ${percentText(ledger.wards)} / res ${percentText(ledger.resist)}`],
      ["Expected value", "&mdash;", int(tp.expected_damage || 0)],
      ["Crit / multiplier", "&mdash;", `${trimNumber((tp.critical_chance || 0) * 100, 1)}% / &times;${trimNumber(tp.critical_multiplier || 2)}`],
    ];
    const renderRows = list => list.map(r => `<div class="calc-row">${r.map(c => `<span>${c}</span>`).join("")}</div>`).join("");
    const hitCount = tBel?.observation_ids?.length || 0;
    $("results").innerHTML = `${activeModsHTML}<div class="stats">
      <div class="calc-row small"><span>Combatants</span><span>${casterName}</span><span>${escapeHTML(targetP ? displayUnitName(targetP) : "Target")}</span></div>
      ${renderRows(combatantRows)}
      <div class="stats-group">Inferred target stats</div>
      ${renderRows(inferredRows)}
      <div class="stats-group">Pierce &amp; crit</div>
      ${renderRows(pierceRows)}
    </div>
    ${hitCount ? `<p class="footnote">Narrowed from ${hitCount} observed hit${hitCount === 1 ? "" : "s"} on this target.</p>` : ""}`;
  }
}

function showResolvedHits(ctx) {
  const last = liveSnap.last_attack;
  const executing = ctx.d.phase_name === "Execution";
  const saved = liveSnap.bladed_attacks?.[ctx.caster.gid] || last;
  const current = executing && saved?.round === ctx.d.round && saved.caster_gid === ctx.caster.gid;
  for (const label of document.querySelectorAll(".hit-label")) {
    const enemy = ctx.enemies.find(p => beliefKey(p) === label.dataset.target);
    if (!enemy || (!executing && enemy.hp > 0)) continue;
    const hits = (liveSnap.combat_log || []).filter(ev => ev.source === "client_log" && ev.duel_id === ctx.d.duel_id &&
      ev.kind === "damage" && ev.target_gid === enemy.gid && ev.round === ctx.d.round);
    const prior = current && saved.targets.find(t => t.gid === enemy.gid);
    if (!prior && (!hits.length || (enemy.hp > 0 && ctx.caster !== ctx.player && !hits.some(ev => ev.caster_gid === ctx.caster.gid)))) continue;
    label.hidden = false;
    label.className = "hit-label";
    label.innerHTML = hits.length ? hits.map(ev =>
      `<span class="${ev.caster_gid === ctx.player.gid ? "likely" : ""}">${escapeHTML(resolveTargetName(ev.caster_gid))} · ${recordedHit(ev)}</span>`
    ).join("") : `<span>Normal ${range([prior.min, prior.max])}</span><span>Crit ${range([prior.crit_min, prior.crit_max])}</span>`;
  }
}

function updatePreview() {
  if (isWaitingForLive()) return;
  const card = activeCard();
  for (const btn of $("spells").children) {
    btn.classList.toggle("preview", card && btn.dataset.card === (isLiveMode() ? card.key : card.id));
    btn.setAttribute("aria-pressed", btn.dataset.card === pinnedCardKey);
  }
  for (const el of document.querySelectorAll("[data-target]")) {
    el.setAttribute("aria-pressed", el.dataset.target === selectedTargetId);
  }

  if (isLiveMode()) {
    const ctx = liveContext();
    if (card) renderLiveAnalysis(card, ctx);
    else {
      $("inspect").textContent = ctx.caster === ctx.player ? "Waiting for cards" : "No visible cards";
      $("forecast").replaceChildren();
      const enemy = ctx.enemies.find(p => beliefKey(p) === selectedTargetId);
      $("target").value = selectedTargetId;
      $("results").innerHTML = enemyOutlook(ctx, enemy) + effectMarkup(ctx.caster.effects, Infinity)
        + activeDotMarkup(ctx.caster.active_dots) + effectMarkup(enemy?.effects, Infinity) + activeDotMarkup(enemy?.active_dots);
      for (const label of document.querySelectorAll(".hit-label")) label.hidden = true;
    }
    showResolvedHits(ctx);
    for (const c of ctx.cards) {
      const btn = $("spells").querySelector(`[data-card="${CSS.escape(c.key)}"]`);
      if (!btn) continue;
      if (c.artPath) {
        const old = btn.querySelector(".card-live-dmg");
        const tf = cardTargetForecast(c, ctx);
        if (!tf) {
          if (old) old.remove();
        } else {
          const ko = !tf.isHeal && (tf.tp.kill_on_hit_probability || 0) >= 0.999999;
          const pCls = ko ? " lethal" : tf.isHeal ? " heal" : "";
          const txt = tf.isHeal ? `+${range([tf.tp.min, tf.tp.max])}` : (ko ? `KO · ${range([tf.tp.min, tf.tp.max])}` : range([tf.tp.min, tf.tp.max]));
          if (old) {
            old.className = `card-live-dmg${pCls}`;
            old.innerHTML = txt;
          } else {
            btn.insertAdjacentHTML("beforeend", `<span class="card-live-dmg${pCls}">${txt}</span>`);
          }
        }
      } else {
        btn.innerHTML = synthCardInner(c, ctx);
      }
    }
    return;
  }

  // Standalone fallback battle rendering.
  const { wizard, enemies } = standaloneBattle;
  const spell = card;
  const results = {};
  for (const e of enemies) {
    const r = forecastForStandalone(spell, wizard, e);
    results[e.id] = r;
    const badge = document.querySelector(`.hit-label[data-target="${e.id}"]`);
    if (!badge) continue;
    const lbl = r.missing ? "Pips short" : (r.lethalChanceOnHit >= 0.999999 ? "Lethal" : r.lethalChanceOnHit > 0 ? "Possible KO" : "Survives");
    badge.className = "hit-label " + (lbl === "Lethal" ? "lethal" : r.lethalChanceOnHit ? "" : "neutral");
    badge.innerHTML = `<span>${range(r.normal)}</span><em>${lbl}</em>`;
  }
  const enemy = enemies.find(e => e.id === selectedTargetId) || enemies[0];
  const r = results[enemy.id];
  $("target").value = enemy.id;
  $("inspect").innerHTML = `<span class="thumb"><img src="art/${spell.id}.jpg" alt=""></span>
    <span><strong>${escapeHTML(spell.name)}</strong><small>${schoolBadge(spell.school)}${escapeHTML(spell.school)}
      <b>&middot;</b> ${spell.cost} pip${spell.cost === 1 ? "" : "s"} <b>&middot;</b> ${spell.all ? "All enemies" : "Single"}</small></span>${icon("magnifier")}`;
  const lethal = r.lethalChanceOnHit;
  const verdict = lethal >= 0.999999 ? "Lethal on hit" : lethal ? "Possible KO" : `${range(r.remaining)} HP left`;
  const offlineNote = r.source === "offline" ? `<div class="confidence">Offline estimate</div>` : "";
  $("forecast").innerHTML = `<p class="stamp">Estimated damage</p>
    <div class="damage">${icon("spark")}${range(r.normal)}${icon("spark")}</div>
    <div class="crit">${icon("bolt")} Critical: <b>${range(r.critical)}</b></div>
    <div class="verdict"><strong class="${!lethal ? "life" : ""}">${verdict}</strong>
      <span class="divider"></span><span>${probabilityText(r.accuracyAdjustedLethalChance)} lethal after accuracy</span></div>
    <div class="odds"><span>Five-roll KO <b>${r.kills}/${r.rolls}</b> = ${probabilityText(r.fiveRollKillProbability)}</span>
      <span>On-hit lethal <b>${probabilityText(lethal)}</b> &middot; acc ${percentText(r.accuracy)}</span></div>
    ${offlineNote}
    ${r.missing ? `<div class="notice">Preview only &middot; Need ${r.missing} more pip${r.missing > 1 ? "s" : ""}</div>` : ""}`;

  const row = (name, change, value, style = "") => `<div class="calc-row ${style}"><span>${name}</span><span>${change}</span><span>${value}</span></div>`;
  if (view === "math") {
    let html = row("Modifier", "Factor", "Damage", "small") +
      row("Base spell", "&mdash;", range([spell.low, spell.high])) +
      r.steps.map(({ name, percent, note, range: vals }) => {
        const col = percent === 0 ? "" : percent > 0 ? "up" : "down";
        const cleaned = cleanStepNote(note);
        return row(`${escapeHTML(name)} ${percent ? `<span class="${col}">${signed(percent)}</span>` : "0%"}${cleaned ? `<sub>${escapeHTML(cleaned)}</sub>` : ""}`,
          `<span class="${col}">&times;${(1 + percent / 100).toFixed(2)}</span>`, range(vals));
      }).join("") +
      row("Normal hit", "", range(r.normal), "total") +
      row("If critical", `&times;${r.criticalMultiplier.toFixed(2)}`, range(r.critical));
    $("results").innerHTML = html;
  } else {
    const l = r.pierceLedger;
    const combatantRows = [
      ["Health", int(wizard.hp), int(enemy.hp)],
      ["Damage / pierce", `${percentText(wizard.damage)} / ${percentText(wizard.pierce)}`, "&mdash;"],
      [`${r.finalSchool || spell.school} resist`, "&mdash;", percentText(r.resist)],
      ["After pierce", "&mdash;", percentText(r.effectiveResist)],
      ["Shield after pierce", "&mdash;", percentText(r.effectiveShield)],
    ];
    const summaryRows = [
      ["Pierce ledger", `start ${percentText(l.start)}`, `unused ${percentText(l.unused)}`],
      ["Expected damage", "&mdash;", int(r.expectedDamage)],
      ["Five-roll KO", "&mdash;", `${probabilityText(r.fiveRollKillProbability)} (${r.kills}/${r.rolls})`],
    ];
    const renderRows = list => list.map(x => `<div class="calc-row">${x.map(c => `<span>${c}</span>`).join("")}</div>`).join("");
    $("results").innerHTML = `<div class="stats">
      <div class="calc-row small"><span>Combatants</span><span>You</span><span>${escapeHTML(enemy.name)}</span></div>
      ${renderRows(combatantRows)}
      <div class="stats-group">Forecast summary</div>
      ${renderRows(summaryRows)}
    </div>`;
  }
}

function setTab(name) {
  view = name;
  for (const tab of document.querySelectorAll("[role=tab]")) {
    const sel = tab.id === `${view}-tab`;
    tab.setAttribute("aria-selected", sel);
    tab.tabIndex = sel ? 0 : -1;
  }
  $("results").setAttribute("aria-labelledby", `${view}-tab`);
  updatePreview();
}

function show(title, body, wide = false) {
  dialog.classList.toggle("wide", wide);
  $("dialog-title").textContent = title;
  $("content").innerHTML = body;
  dialog.showModal();
  dialog.scrollTop = 0;
}

async function openLog() {
  let events = Array.isArray(liveSnap?.combat_log) ? liveSnap.combat_log : [];
  let beliefs = Array.isArray(liveSnap?.beliefs) ? liveSnap.beliefs : [];
  if (engineTransport) {
    try {
      const [lr, br] = await Promise.all([
        fetch("/api/combatlog", { cache: "no-store" }),
        fetch("/api/infer/beliefs", { cache: "no-store" }),
      ]);
      if (lr.ok) events = parseBattleJSON(await lr.text()).events || events;
      if (br.ok) beliefs = (await br.json()).beliefs || beliefs;
    } catch {}
  }

  if (lastDuelID) events = events.filter(ev => !ev.duel_id || ev.duel_id === lastDuelID);
  const eventRows = events.length ? [...events].reverse().map(ev => {
    let pred = ev.predicted_max > 0 ? range([ev.predicted_min, ev.predicted_max]) : "&mdash;";
    if (ev.predicted_crit_max > 0) pred += `<br><small>Crit ${range([ev.predicted_crit_min, ev.predicted_crit_max])}</small>`;
    const hasDelta = ev.within_predicted === false && ev.delta_from_pred;
    const dCls = hasDelta ? "delta-warn" : (ev.within_predicted === true ? "delta-ok" : "");
    const dTxt = ev.within_predicted === true ? "In range" : (hasDelta ? `${ev.delta_from_pred > 0 ? "+" : ""}${ev.delta_from_pred}` : "&mdash;");
    const tier = ev.source === "client_log" ? "decoded" : ev.inference_applied ? "inferred" : (ev.confidence || "assumed");
    const reveal = ev.kind === "card_revealed";
    const targetName = reveal || !ev.target_gid && !ev.target_name ? "—" : resolveTargetName(ev.target_gid, ev.target_name);
    const source = ev.caster_gid ? ` · ${escapeHTML(resolveTargetName(ev.caster_gid, ev.caster_name))}${reveal ? " revealed during execution" : ""}` : "";
    return `<tr>
      <td>${spellIcon(ev.spell_name)}<b>${escapeHTML(ev.spell_name || ev.kind)}</b> <small style="color:var(--muted)">R${ev.round}${source}</small></td>
      <td>${escapeHTML(targetName)}</td>
      <td>${ev.observed_amount || ev.kind === "damage" ? recordedHit(ev) : "&mdash;"}${ev.hit ? `<br><small>${escapeHTML(hitExplanation(ev))}</small>` : ""}</td>
      <td>${pred}</td>
      <td class="${dCls}">${ev.possible_revive ? "Possible revive · net HP" : ev.net_hp_only ? "Net HP change" : escapeHTML(dTxt)}</td>
      <td>${renderTier(tier)}</td>
    </tr>`;
  }).join("") : `<tr><td colspan="6" style="text-align:center;color:var(--muted)">No combat hits recorded yet.</td></tr>`;

  const beliefRows = beliefs.length ? beliefs.map(b => {
    const sParts = [];
    if (b.schools) {
      for (const [sn, sb] of Object.entries(b.schools)) {
        if (sb.resist?.constrained) sParts.push(`${sn} res ${formatCandidateRanges(sb.resist)}%`);
        if (sb.flat_resist?.constrained) sParts.push(`${sn} flat ${formatCandidateRanges(sb.flat_resist)}`);
      }
    }
    const blk = b.block?.constrained ? formatCandidateRanges(b.block) : "&mdash;";
    const status = b.evidence?.label === "conflict" ? "conflict" : "inferred";
    const targetName = resolveTargetName(b.target_id, "");
    return `<tr>
      <td><b>${escapeHTML(targetName)}</b></td>
      <td>${escapeHTML(sParts.join(" · ") || "—")}</td>
      <td>${blk}</td>
      <td>${renderTier(status)}</td>
    </tr>`;
  }).join("") : `<tr><td colspan="4" style="text-align:center;color:var(--muted)">No enemy stats narrowed yet.</td></tr>`;

  const exportBar = (events.length || beliefs.length)
    ? `<div class="log-actions"><a class="gold-button" href="/api/infer/fixture" download="duel-oracle-log.json">Export battle log</a></div>`
    : "";

  show("Battle log & inferred stats", `
    <p class="intro">Compares actual hits against forecasts to narrow hidden enemy resist and block.</p>
    <h3>Observed vs. predicted</h3>
    <table class="log-table"><thead><tr><th>Event</th><th>Target</th><th>Observed</th><th>Predicted</th><th>Delta</th><th>Source</th></tr></thead><tbody>${eventRows}</tbody></table>
    <h3>Inferred enemy stats</h3>
    <table class="log-table"><thead><tr><th>Target</th><th>School resist / flat</th><th>Block</th><th>Status</th></tr></thead><tbody>${beliefRows}</tbody></table>
    ${exportBar}`, true);
}

function inspectSpell() {
  const card = activeCard();
  if (!card) return;
  if (isLiveMode()) {
    const { caster: player, enemies, allies } = liveContext();
    const isHeal = card.spellType === "healing" || card.spellType === "heal_over_time";
    const pool = isHeal ? allies : enemies;
    const art = card.artPath
      ? `<img src="${card.artPath}" alt="${escapeHTML(card.name)}">`
      : `<div class="spell synth-card">${synthCardInner(card)}</div>`;
    const rows = pool.map(p => {
      const tp = card.pred?.targets?.find(t => t.gid === p.gid);
      const pName = displayUnitName(p);
      if (!tp || !tp.supported) return `<p>${escapeHTML(pName)}<br><b>${escapeHTML(card.typeName || "Utility")}</b></p>`;
      return `<p>${escapeHTML(pName)}<br>Normal <b>${range([tp.min, tp.max])}</b> · Crit <b>${range([tp.crit_min, tp.crit_max])}</b> (${probabilityText(critChance(tp))})</p>`;
    }).join("");
    show(card.name, `<div class="inspect">${art}<div>
      <p><b>${escapeHTML(card.school)}${FAMILY_LABEL[card.spellType] ? ` &middot; ${FAMILY_LABEL[card.spellType]}` : ""}</b></p>
      <p>${card.high > 0 ? `${range([card.low, card.high])} base value<br>` : ""}${card.accuracy ? `${Math.round(card.accuracy)}% base accuracy<br>` : ""}${livePipTotal(player, card.school)} pip value &middot; costs ${escapeHTML(formatCardCostLong(card))}</p>
      ${rows}
      ${card.dbInfo ? '<button class="text-button" id="open-spell-db">View in Combat DB</button>' : ""}
    </div></div>`);
    if (card.dbInfo) $("open-spell-db").onclick = () => browseSpells(card.dbInfo);
    return;
  }
  const me = standaloneBattle.wizard;
  show(card.name, `<div class="inspect"><img src="art/${card.id}.jpg" alt="${escapeHTML(card.name)}"><div>
    <p><b>${escapeHTML(card.school)} &middot; ${card.all ? "All enemies" : "Single target"}</b></p>
    <p>${range([card.low, card.high])} base damage<br>${card.accuracy}% base accuracy</p>
    <p>${pipValue(me, card)} pips available &middot; costs ${card.cost}.</p>
    ${standaloneBattle.enemies.map(e => `<p>${escapeHTML(e.name)}<br><b>${range(forecastForStandalone(card, me, e).normal)}</b></p>`).join("")}
  </div></div>`);
}

function explain() {
  const card = activeCard();
  if (!card) return;
  show("How damage is calculated", `
    <p>Forecast assumptions for <b>${escapeHTML(card.name)}</b></p>
    <ul>
      <li>Five discrete base rolls plus Sun enchant (full on direct hits and drains, 50/50 on hybrid DoTs, split evenly across pure DoT ticks and multi-hit sub-hits)</li>
      <li>Card school determines your gear damage curve, flat damage jewels, pierce, accuracy, and critical rating</li>
      <li>Outgoing aura, oldest-first blades and weaknesses, school-matched global bubble, and target incoming aura</li>
      <li>Newest-first target traps, shields, prisms, and absorbs (drains bypass absorbs), followed by flat resist and percent resist</li>
      <li>After a prism converts the school, subsequent wards, resist, and block use the new school; critical and block roll independently (DoTs share cast-time crit; heals cannot be blocked)</li>
      <li>Pierce spends in order: target protective aura, shields, then raw percent resist before the resist curve (unused pierce adds no damage)</li>
    </ul>
    <p><b>Hidden enemy stats:</b> when enemy resist or block isn't visible, each landed hit narrows the possible range automatically. Open <b>Battle log</b> to review hit-by-hit comparisons.</p>`);
}

function help() {
  show("About Duel Oracle", `<div class="about">
    <img src="art/wizard101.webp" alt="Wizard101">
    <p>Read-only Wizard101 battle monitor and damage calculator. Tracks your hand, pips, hanging effects, and enemy resist automatically during a duel.</p>
    <p><b>Controls:</b> hover a card to preview all targets, click or press 1&ndash;7 to pin a spell, press [ or ] (or click an enemy plate) to switch targets, and open <b>Battle log</b> for hit comparisons.</p>
    <p><b>Wizard101 &copy; KingsIsle Entertainment, Inc.</b> Unofficial fan tool.</p>
  </div>`);
}

// Live-verified WizGameStats vector ordering:
// index 0=Fire (Ice mob -50% Fire boost), 2=Storm (Storm ally +134% dmg), 5=Death (Death wizard +100% dmg).
const POSITIONAL_SCHOOLS = ["Fire", "Ice", "Storm", "Myth", "Life", "Death", "Balance"];

function inferSchoolIDFromStats(st) {
  const vals = st?.damage_by_index?.valid ? st.damage_by_index.values : null;
  if (!Array.isArray(vals)) return 0;
  let bestIdx = -1, bestVal = 0;
  for (let i = 0; i < Math.min(7, vals.length); i++) {
    if (vals[i] > bestVal) { bestVal = vals[i]; bestIdx = i; }
  }
  return bestIdx >= 0 ? bestIdx + 1 : 0;
}

function pctFromStat(value, unitScale) {
  if (typeof value !== "number" || !Number.isFinite(value)) return 0;
  return (unitScale === "decimal_fraction" || unitScale === "fraction") ? value * 100 : value;
}

function setPage(page) {
  activePage = page === "stats" ? "stats" : "arena";
  const arenaEl = $("arena-view");
  const statsEl = $("stats-page");
  const btn = $("wizard-stats-btn");
  if (arenaEl) arenaEl.hidden = activePage !== "arena";
  if (statsEl) statsEl.hidden = activePage !== "stats";
  if (btn) btn.setAttribute("aria-pressed", activePage === "stats");
  if (activePage === "stats") {
    if (window.location.hash !== "#stats") history.replaceState(null, "", "#stats");
    renderStatsPage();
  } else if (window.location.hash === "#stats") {
    history.replaceState(null, "", "#");
  }
}

function renderStatsPage() {
  const body = $("stats-page-body");
  const pickerWrap = $("stats-unit-wrap");
  const picker = $("stats-unit");
  const sub = $("stats-page-sub");
  if (!body) return;

  const duelList = isLiveMode() ? (liveSnap.duel.participants || []) : lastKnownParticipants;
  const list = duelList.length ? duelList : (lastPlayerStats ? [{
    gid: 0,
    is_player: true,
    name: "Your Wizard",
    school_id: inferSchoolIDFromStats(lastPlayerStats),
    hp: Math.round(lastPlayerStats.current_hitpoints || 0),
    max_hp: Math.round(lastPlayerStats.base_hitpoints || lastPlayerStats.current_hitpoints || 0),
    mob_level: Math.round(lastPlayerStats.reference_level || 0),
    stats: lastPlayerStats,
  }] : []);
  if (!list.length) {
    if (pickerWrap) pickerWrap.hidden = true;
    if (sub) sub.textContent = "Waiting for Wizard101.";
    body.innerHTML = `<div class="stats-empty">
      <strong>No wizard stats loaded yet</strong>
      <p>Start Wizard101 and log in to your wizard to read live base stats automatically.</p>
    </div>`;
    return;
  }

  const localGid = liveSnap?.local_player_gid || 0;
  const defaultUnit = (localGid ? list.find(p => p.gid === localGid) : null) || list.find(p => p.is_player) || list[0];
  const unitKey = p => String(p.gid || p.addr || p.name || "");
  if (!selectedStatsGID || !list.some(p => unitKey(p) === selectedStatsGID)) {
    selectedStatsGID = unitKey(defaultUnit);
  }
  const unit = list.find(p => unitKey(p) === selectedStatsGID) || defaultUnit;

  if (pickerWrap && picker) {
    pickerWrap.hidden = list.length <= 1;
    picker.innerHTML = list.map(p => {
      const role = p.is_player ? "You" : p.is_boss ? "Boss" : p.is_minion ? "Minion" : p.is_monster ? "Enemy" : "Ally";
      const label = `${displayUnitName(p, list)} (${role})`;
      return `<option value="${escapeHTML(unitKey(p))}">${escapeHTML(label)}</option>`;
    }).join("");
    picker.value = selectedStatsGID;
  }

  const st = unit.stats || {};
  const scale = st.unit_scale || "";
  const pct = v => percentText(pctFromStat(v, scale));
  const schoolName = SCHOOL_IDS[unit.school_id] || "Wizard";
  const level = unit.mob_level || Math.round(st.reference_level || 0);
  if (sub) {
    sub.textContent = isLiveMode()
      ? `Live duel · Round ${liveSnap.duel.round}`
      : (duelList.length ? "Showing last observed battle stats." : "Live character stats (out of battle).");
  }

  const universalRows = [
    ["Universal damage", pct(st.damage_all_pct ?? st.damage_pct ?? 0)],
    ["Flat damage (all)", int(st.damage_flat_all ?? st.damage_flat ?? 0)],
    ["Universal resist", pct(st.resist_all_pct ?? st.resist_pct ?? 0)],
    ["Flat resist (all)", int(st.resist_flat_all ?? st.resist_flat ?? 0)],
    ["Universal accuracy", pct(st.accuracy_all_pct ?? st.accuracy ?? 0)],
    ["Universal pierce", pct(st.pierce_all_pct ?? st.pierce ?? 0)],
    ["Critical rating (all)", int(st.crit_rating_all ?? st.crit_rating ?? 0)],
    ["Block rating (all)", int(st.block_rating_all ?? st.block_rating ?? 0)],
    ["Outgoing healing", pct(st.heal_out_all_pct ?? st.heal_out_pct ?? 0)],
    ["Incoming healing", pct(st.heal_in_all_pct ?? st.heal_in_pct ?? 0)],
    ["Power pip chance", pct(st.power_pip_bonus_all ?? 0)],
    ["Shadow pip rating", st.shadow_pip_rating ? trimNumber(st.shadow_pip_rating, 1) : pct(st.shadow_pip_bonus ?? 0)],
    ["Stun resist", pct(st.stun_resist ?? 0)],
    ["Archmastery", st.archmastery_base || st.archmastery_flat ? `${trimNumber((st.archmastery_base || 0) + (st.archmastery_flat || 0), 1)}` : "&mdash;"],
  ];

  const vecVal = (vec, i) => (vec && vec.valid && Array.isArray(vec.values) && i < vec.values.length) ? vec.values[i] : null;
  const hasAnySchoolVec = [
    st.damage_by_index, st.resist_by_index, st.accuracy_by_index, st.pierce_by_index,
    st.crit_rating_by_index, st.block_rating_by_index, st.pip_conversion_by_index,
  ].some(v => v && v.valid && Array.isArray(v.values) && v.values.length > 0);

  const schoolRows = POSITIONAL_SCHOOLS.map((sch, idx) => {
    const dmgV = vecVal(st.damage_by_index, idx);
    const flatDmgV = vecVal(st.damage_flat_by_index, idx);
    const resV = vecVal(st.resist_by_index, idx);
    const flatResV = vecVal(st.resist_flat_by_index, idx);
    const accV = vecVal(st.accuracy_by_index, idx);
    const prcV = vecVal(st.pierce_by_index, idx);
    const critV = vecVal(st.crit_rating_by_index, idx);
    const blkV = vecVal(st.block_rating_by_index, idx);
    const pipV = vecVal(st.pip_conversion_by_index, idx);

    const fmtPct = (v, all) => v === null ? "&mdash;" : percentText(pctFromStat(v, scale) + pctFromStat(all || 0, scale));
    const fmtFlat = (v, all) => v === null ? "&mdash;" : int(v + (all || 0));
    return `<tr>
      <td><span class="school-cell">${schoolBadge(sch)}${sch}</span></td>
      <td>${fmtPct(dmgV, st.damage_all_pct)}</td>
      <td>${fmtFlat(flatDmgV, st.damage_flat_all)}</td>
      <td>${fmtPct(resV, st.resist_all_pct)}</td>
      <td>${fmtFlat(flatResV, st.resist_flat_all)}</td>
      <td>${fmtPct(accV, st.accuracy_all_pct)}</td>
      <td>${fmtPct(prcV, st.pierce_all_pct)}</td>
      <td>${fmtFlat(critV, st.crit_rating_all)}</td>
      <td>${fmtFlat(blkV, st.block_rating_all)}</td>
      <td>${pipV === null ? "&mdash;" : percentText(pctFromStat(pipV, scale))}</td>
    </tr>`;
  }).join("");

  const masteryList = st.mastery
    ? Object.entries(st.mastery).filter(([, on]) => on).map(([s]) => s.charAt(0).toUpperCase() + s.slice(1))
    : [];

  const hpHeadline = unit.max_hp && unit.max_hp >= unit.hp
    ? `${int(unit.hp)} / ${int(unit.max_hp)} HP`
    : `${int(unit.hp || unit.max_hp)} HP`;
  const hpSub = st.base_hitpoints
    ? `Base HP ${int(st.base_hitpoints)} (before gear)`
    : "Current / Max HP";

  body.innerHTML = `
    <div class="wiz-hero">
      <div class="wiz-portrait">${portraitMarkup(unit)}</div>
      <div class="wiz-meta">
        <h3>${escapeHTML(displayUnitName(unit, list))}</h3>
        <p>${schoolBadge(schoolName)}<span>${escapeHTML(schoolName)}</span>${level ? `<span>&middot; Level ${level}</span>` : ""}${masteryList.length ? `<span>&middot; Mastery: ${escapeHTML(masteryList.join(", "))}</span>` : ""}</p>
      </div>
      <div class="wiz-hp">
        <strong>${hpHeadline}</strong>
        <span>${hpSub}</span>
      </div>
    </div>

    <div>
      <h3 class="base-section-title">Base &amp; universal stats</h3>
      <div class="base-grid">
        ${universalRows.map(([label, val]) => `<div class="base-row"><span>${label}</span><b>${val}</b></div>`).join("")}
      </div>
    </div>

    <div>
      <h3 class="base-section-title">Per-school totals (universal + school)</h3>
      ${hasAnySchoolVec ? `<div class="school-table-wrap">
        <table class="school-table">
          <thead>
            <tr>
              <th>School</th><th>Damage</th><th>Flat Dmg</th><th>Resist</th><th>Flat Res</th>
              <th>Accuracy</th><th>Pierce</th><th>Crit</th><th>Block</th><th>Pip Conv</th>
            </tr>
          </thead>
          <tbody>${schoolRows}</tbody>
        </table>
      </div>` : `<p class="stats-note">Per-school stat vectors were not present on this combatant's stat block.</p>`}
    </div>`;
}

function renderGlobalBanner(d) {
  const el = $("global-banner");
  if (!el) return;
  const globals = Array.isArray(d?.globals) ? d.globals : [];
  if (!globals.length) { el.hidden = true; el.innerHTML = ""; return; }
  el.hidden = false;
  const names = [...new Set(globals.filter(g => !g.cloaked && g.name && !/^k[A-Z]/.test(g.name)).map(g => g.name))];
  el.innerHTML = `<span class="global-tag">Bubble · ${escapeHTML(names.join(" / ") || "Active")}</span>${globals.map(g => {
    const m = effectChipMeta({ ...g, kind: "global" });
    const image = g.cloaked ? icon("spark") : spellIcon(g.name, icon("spark"), g.icon_url);
    return `<span class="mod-chip mod-aura" title="${escapeHTML(m.title)}">${image}<span>${escapeHTML(m.text)}</span></span>`;
  }).join("")}`;
}

function allyForecastHTML(ally, blade) {
  const forecasts = (liveSnap.ally_previews || []).filter(pr => pr.caster_gid === ally.gid);
  return forecasts.map(pr => {
    const projected = projectedAttack(blade, ally.gid, pr.hand_index, pr.repeat);
    const targets = (projected || pr).targets.filter(t => t.supported !== false && duelUnits.get(t.gid)?.hp > 0);
    if (!targets.length) return "";
    const label = pr.repeat ? "Repeat estimate · base card" : "Visible card";
    return `<div class="ally-estimate"><strong>${escapeHTML(pr.spell_name)}</strong> · ${label}
      ${projected ? `<div class="blade-note">${escapeHTML(blade.name)} first · Preview</div>` : ""}
      ${targets.map(t => {
        const before = projected && pr.targets.find(base => base.gid === t.gid);
        const amount = (lo, hi) => (before ? `${range([before[lo], before[hi]])} → ` : "") + range([t[lo], t[hi]]);
        const crit = critChance(t) > 0 ? ` · Crit ${amount("crit_min", "crit_max")} (${probabilityText(critChance(t))})` : "";
        return `<div>${escapeHTML(resolveTargetName(t.gid))} · Normal ${amount("min", "max")}${crit}</div>`;
      }).join("")}</div>`;
  }).join("");
}

function renderAllyDetail(ctx) {
  const panel = $("ally-detail");
  const ally = ctx && ctx.caster !== ctx.player ? ctx.caster : null;
  const blade = ctx?.blade;
  panel.hidden = !ally && !blade;
  if (panel.hidden) return;
  const events = ally ? (liveSnap.combat_log || []).filter(ev => ev.duel_id === lastDuelID &&
    ev.source === "client_log" && (ev.caster_gid === ally.gid || ev.target_gid === ally.gid) &&
    ["damage", "heal", "blade_applied", "cast"].includes(ev.kind)).slice(-4).reverse() : [];
  const recipients = blade && ctx.allies.filter(p => blade.previews.some(pr => pr.caster_gid === p.gid));
  const target = recipients?.map(p => displayUnitName(p)).join(", ");
  const html = `${blade && (target || !bladePin.recipient) ? `<div class="blade-plan">
    <strong>${escapeHTML(blade.name)} · This round</strong>
    <span>${target ? `Preview → ${escapeHTML(target)}` : "Click a teammate to preview their hit"}</span>
    <button class="text-button" data-clear-blade>Clear preview</button></div>` : ""}
    ${ally ? `<div class="ally-summary"><div>
      <strong>${escapeHTML(displayUnitName(ally))} · ${escapeHTML(schoolName(ally.school_id))}</strong>
      <span>Seat ${(ally.sub_circle || 0) % 4 + 1} · ${int(ally.hp)} / ${int(ally.max_hp)} HP</span>
      ${lastCastHTML(ally)}
      <button class="text-button" data-ally-stats>Full stats</button>
    </div><div>${allyForecastHTML(ally, blade)}</div>
    <div>${events.map(ev => {
      const line = formatFeedEvent(ev, ctx);
      return `<div>R${ev.round} · ${line.text}</div>`;
    }).join("")}</div></div>` : ""}`;
  if (panel.dataset.rendered !== html) {
    panel.innerHTML = html;
    panel.dataset.rendered = html;
  }
}

function partyActor(ally) {
  const cast = lastCast(ally);
  const name = escapeHTML(displayUnitName(ally));
  const title = cast ? `${name} · R${cast.round} · ${escapeHTML(cast.spell_name)}` : name;
  const badge = cast ? `<span class="cast-card">
    <small>R${cast.round}</small>
    ${spellIcon(cast.spell_name, icon("cards"))}
    <span>${escapeHTML(cast.spell_name)}</span>
  </span>` : "";
  return `<button class="party-actor" data-ally="${ally.gid}" title="${title}"
    aria-label="Inspect ${title}" aria-pressed="${String(ally.gid) === inspectedAlly}">
    ${badge}<img class="wizard ${ally.hp > 0 ? "" : "defeated"}" src="${wizardArt(ally.school_id)}" alt="${name}">
  </button>`;
}

function renderAlliesStrip(allies, player, blade) {
  const el = $("allies-strip");
  if (!el) return;
  const others = (allies || []).filter(a => a.gid !== player.gid);
  const actors = $("party-actors");
  const wizards = others.filter(a => a.is_player);
  actors.hidden = !wizards.length;
  const figures = wizards.map(partyActor).join("");
  if (actors.dataset.rendered !== figures) {
    actors.innerHTML = figures;
    actors.dataset.rendered = figures;
  }
  if (!others.length) { el.hidden = true; el.innerHTML = ""; return; }
  el.hidden = false;
  const scrollLeft = el.scrollLeft;
  const offsets = new Map([...el.children].map(card => [card.dataset.unit, card.querySelector(".ally-body").scrollTop]));
  el.innerHTML = others.slice(0, 3).map(a => {
    const hpPct = a.max_hp ? Math.max(0, Math.min(100, 100 * a.hp / a.max_hp)) : 0;
    const image = a.is_player ? `<img src="${wizardArt(a.school_id)}" alt="${escapeHTML(schoolName(a.school_id))} wizard">` : portraitMarkup(a);
    const control = a.is_player ? `role="button" tabindex="0" data-ally="${a.gid}" aria-pressed="${String(a.gid) === inspectedAlly}"` : "";
    return `<div class="ally-card" data-unit="${escapeHTML(beliefKey(a))}" ${control}>
      <div class="ally-character">${image}</div>
      <div class="ally-body">
        <div class="ally-head">${schoolBadge(a.school_id)}<strong>${escapeHTML(displayUnitName(a))}</strong><span>${int(a.hp)} / ${int(a.max_hp)} HP</span></div>
        <span class="health ally-hp"><i class="hp-fill" style="width:${hpPct}%"></i></span>
        ${lastCastHTML(a)}
        ${allyForecastHTML(a, blade)}
        <span class="pips">${pipMarkup(a.pips || {}, a.archmastery)}</span>
        ${effectMarkup(a.effects, Infinity)}
        ${activeDotMarkup(a.active_dots)}
      </div>
    </div>`;
  }).join("");
  el.scrollLeft = scrollLeft;
  for (const card of el.children) card.querySelector(".ally-body").scrollTop = offsets.get(card.dataset.unit) || 0;
}

function formatFeedEvent(ev, ctx) {
  const localGid = ctx?.player?.gid || 0;
  const who = (gid, name) => {
    if (gid && gid === localGid) return "You";
    return resolveTargetName(gid, name);
  };
  const notes = Array.isArray(ev.notes) ? ev.notes : [];
  const earlyNote = notes.some(n => /pre-animation|Execution start/i.test(n));
  const pipNote = notes.find(n => /spent \d+ pip/i.test(n));

  switch (ev.kind) {
    case "dot_tick":
    case "hot_tick":
      return {
        cls: ev.kind === "dot_tick" ? "feed-dmg" : "feed-heal",
        sub: hitExplanation(ev),
        text: `${ev.kind === "dot_tick" ? "DoT" : "HoT"} · ${escapeHTML(who(ev.target_gid))} · <b>${recordedHit(ev)}</b>`,
      };
    case "card_revealed":
      return {
        cls: "feed-cast",
        text: `<b>${escapeHTML(who(ev.caster_gid, ev.caster_name))}</b> revealed <em>${escapeHTML(ev.spell_name)}</em>`,
        sub: "Seen in hand during execution",
      };
    case "cast": {
      const caster = who(ev.caster_gid, ev.caster_name);
      return {
        cls: "feed-cast",
        text: `<b>${escapeHTML(caster)}</b> cast <em>${escapeHTML(ev.spell_name || "a spell")}</em>`,
        sub: ev.school || "",
      };
    }
    case "damage": {
      const tgt = who(ev.target_gid, ev.target_name);
      if (ev.source === "client_log") {
        return {
          cls: "feed-dmg",
          sub: hitExplanation(ev),
          text: `<b>${escapeHTML(who(ev.caster_gid, ev.caster_name))}</b> · ${escapeHTML(ev.spell_name)} → ${escapeHTML(tgt)} <b class="down">${recordedHit(ev)}</b>`,
        };
      }
      const amt = int(ev.observed_amount || 0);
      const via = ev.net_hp_only ? " net" : ev.spell_name ? ` (${escapeHTML(ev.spell_name)})`
        : ev.caster_gid ? ` from ${escapeHTML(who(ev.caster_gid, ev.caster_name))}` : "";
      const subBits = [];
      if (ev.possible_revive) subBits.push("Possible revive · net HP change");
      if (ev.net_hp_only && ev.spell_name) subBits.push(`Spell observed · ${ev.spell_name}`);
      if (earlyNote) subBits.push("resolved before animation");
      if (pipNote) subBits.push(pipNote);
      if (Array.isArray(ev.consumed_effects) && ev.consumed_effects.length) {
        subBits.push(`consumed: ${ev.consumed_effects.slice(0, 2).join(", ")}`);
      }
      return {
        cls: "feed-dmg",
        text: `<b>${escapeHTML(tgt)}</b> <span class="down">&minus;${amt} HP</span>${via}`,
        sub: subBits.join(" · "),
      };
    }
    case "heal": {
      const tgt = who(ev.target_gid, ev.target_name);
      if (ev.source === "client_log") {
        return {
          cls: "feed-heal",
          text: `<b>${escapeHTML(who(ev.caster_gid, ev.caster_name))}</b> · ${escapeHTML(ev.spell_name)} → ${escapeHTML(tgt)} <b class="up">${recordedHit(ev)}</b>`,
          sub: hitExplanation(ev),
        };
      }
      const amt = int(ev.observed_amount || 0);
      const via = ev.spell_name ? ` (${escapeHTML(ev.spell_name)})` : "";
      return {
        cls: "feed-heal",
        text: `<b>${escapeHTML(tgt)}</b> <span class="up">+${amt} HP</span>${via}`,
        sub: "",
      };
    }
    case "blade_applied":
      return {
        cls: "feed-eff",
        text: `${escapeHTML(who(ev.caster_gid))} · ${escapeHTML(ev.spell_name)} → <b>${escapeHTML(who(ev.target_gid))} +${int(ev.observed_amount)}%</b>`,
      };
    case "effect_added": {
      const tgt = who(ev.target_gid, ev.target_name);
      return {
        cls: "feed-eff",
        text: `<em>${escapeHTML(ev.spell_name || "Effect")}</em> applied to <b>${escapeHTML(tgt)}</b>`,
        sub: "",
      };
    }
    case "effect_removed": {
      const tgt = who(ev.target_gid, ev.target_name);
      return {
        cls: "feed-eff-out",
        text: `<em>${escapeHTML(ev.spell_name || "Effect")}</em> removed on <b>${escapeHTML(tgt)}</b>`,
        sub: "",
      };
    }
    case "death": {
      const tgt = who(ev.target_gid, ev.target_name);
      return { cls: "feed-dmg", text: `<b>${escapeHTML(tgt)}</b> defeated`, sub: "" };
    }
    case "round_change":
      return { cls: "feed-phase", text: `Round ${ev.round} started`, sub: ev.phase || "" };
    case "phase_change":
      return { cls: "feed-phase", text: `Round ${ev.round} &middot; ${escapeHTML(ev.phase || "Phase")}`, sub: "" };
    case "other": {
      if (notes.some(n => /enchanted in hand/i.test(n))) {
        const withNote = notes.find(n => /^with /i.test(n)) || "";
        return {
          cls: "feed-eff",
          text: `<b>${escapeHTML(who(ev.caster_gid, ev.caster_name))}</b> enchanted <em>${escapeHTML(cleanCardTitle(ev.spell_name || "card"))}</em>${withNote ? ` ${escapeHTML(withNote)}` : ""}`,
          sub: "",
        };
      }
      return null;
    }
    default:
      return null;
  }
}

function renderLiveFeed(events, ctx) {
  const el = $("live-feed");
  if (!el) return;
  const list = (events || []).filter(ev => !ev.duel_id || ev.duel_id === lastDuelID);
  const meaningful = [];
  for (let i = list.length - 1; i >= 0 && meaningful.length < 24; i--) {
    const ev = list[i];
    if (["pips_changed","phase_change","round_change"].includes(ev.kind)) continue;
    const fmt = formatFeedEvent(ev, ctx);
    if (fmt) meaningful.push({ ev, fmt });
  }
  el.hidden = false;
  const newestSeq = meaningful[0]?.ev?.seq || 0;
  const rowsHTML = meaningful.length ? meaningful.map(({ ev, fmt }) => {
    const isNew = ev.seq > lastFeedSeq && lastFeedSeq > 0 ? " feed-new" : "";
    return `<div class="feed-row ${fmt.cls}${isNew}">
      <span class="feed-round">R${ev.round}</span>
      <span class="feed-body">${spellIcon(ev.spell_name)}${fmt.text}${fmt.sub ? `<small>${escapeHTML(fmt.sub)}</small>` : ""}</span>
    </div>`;
  }).join("") : `<div class="feed-empty">Watching live battle events&hellip;</div>`;
  const offset = newestSeq === lastFeedSeq ? el.querySelector(".feed-list")?.scrollTop : 0;
  lastFeedSeq = Math.max(lastFeedSeq, newestSeq);

  el.classList.toggle("collapsed", feedCollapsed);
  el.innerHTML = `<div class="feed-head">
      <button type="button" class="feed-toggle" data-feed-toggle>${feedCollapsed ? "Show battle feed" : "Live battle feed"}</button>
      <button type="button" class="feed-log-link" data-feed-log>Full log</button>
    </div>
    ${feedCollapsed ? "" : `<div class="feed-list">${rowsHTML}</div>`}`;
  if (offset) el.querySelector(".feed-list").scrollTop = offset;
  el.querySelector("[data-feed-toggle]")?.addEventListener("click", () => {
    feedCollapsed = !feedCollapsed;
    renderLiveFeed(liveSnap?.combat_log, liveContext());
  });
  el.querySelector("[data-feed-log]")?.addEventListener("click", openLog);
}

function triggerLiveAnimations(d) {
  const stage = $("stage");
  if (!stage || !d) return;

  // Phase / round transition banner
  const rpKey = `${d.duel_id || 0}|${d.round}|${d.phase}`;
  if (rpKey !== lastRoundPhaseKey) {
    lastRoundPhaseKey = rpKey;
    const old = stage.querySelector(".phase-banner");
    if (old) old.remove();
    const banner = document.createElement("div");
    banner.className = "phase-banner";
    const ph = d.phase_name || "";
    banner.textContent = ph ? `Round ${d.round} · ${ph}` : `Round ${d.round}`;
    stage.append(banner);
    setTimeout(() => banner.remove(), 2000);
  }

  // Recent combat_log events to label HP popups with spell/source
  const recentLog = (liveSnap?.combat_log || []).filter(ev => ev.duel_id === d.duel_id && ev.round === d.round);

  // Floating HP damage / heal deltas, ghost HP drain, and plate flash
  const nextHP = new Map();
  const nextPct = new Map();
  for (const p of d.participants || []) {
    const key = beliefKey(p);
    const hpPct = p.max_hp ? Math.max(0, Math.min(100, 100 * p.hp / p.max_hp)) : 0;
    nextHP.set(key, p.hp);
    nextPct.set(key, hpPct);

    const plateEl = p.gid === liveSnap?.local_player_gid
      ? $("player")
      : document.querySelector(`.plate[data-target="${CSS.escape(key)}"], .ally-card[data-unit="${CSS.escape(key)}"]`);

    if (plateEl) {
      const ghost = plateEl.querySelector(".hp-ghost");
      if (ghost) {
        requestAnimationFrame(() => {
          setTimeout(() => { ghost.style.width = `${hpPct}%`; }, 260);
        });
      }
    }

    if (!lastUnitHP.has(key)) continue;
    const delta = p.hp - lastUnitHP.get(key);
    if (delta === 0 || !plateEl) continue;

    plateEl.classList.remove("hit-flash", "heal-flash");
    void plateEl.offsetWidth;
    plateEl.classList.add(delta < 0 ? "hit-flash" : "heal-flash");

    const matchEv = recentLog.find(ev => ev.target_gid === p.gid &&
      ev.hit?.before_hp === lastUnitHP.get(key) && ev.hit.after_hp === p.hp);
    const tag = matchEv?.spell_name ? ` · ${resolveTargetName(matchEv.caster_gid)} · ${matchEv.spell_name}`
      : matchEv ? (delta < 0 ? " · DoT" : " · HoT") : " · Net HP";

    const pop = document.createElement("span");
    pop.className = `hp-delta ${delta < 0 ? "dmg" : "heal"}`;
    pop.textContent = `${delta > 0 ? "+" : ""}${int(delta)}${tag}`;
    plateEl.append(pop);
    setTimeout(() => pop.remove(), 1800);
  }
  lastUnitHP = nextHP;
  prevUnitHPPct = nextPct;
}

function applySnapshot(snap) {
  if (!snap || typeof snap !== "object") return;
  if (snap.player_stats && typeof snap.player_stats === "object") {
    lastPlayerStats = snap.player_stats;
  }
  if (snap.duel && Array.isArray(snap.duel.participants) && snap.duel.participants.length > 0) {
    liveSnap = snap;
    if (lastDuelID !== snap.duel.duel_id || lastLocalGID !== snap.local_player_gid) {
      inspectedAlly = "";
      bladePin = null;
      localPin = pinnedCardKey = previewCardKey = null;
      lastHandKeys.clear();
      duelNames.clear();
      duelUnits.clear();
      lastUnitHP.clear();
      prevUnitHPPct.clear();
    }
    lastDuelID = snap.duel.duel_id;
    lastLocalGID = snap.local_player_gid;
    if (bladePin && !liveContext().blade) bladePin = null;
    lastKnownParticipants = snap.duel.participants;
    for (const p of lastKnownParticipants) {
      if (p.gid) duelUnits.set(p.gid, p);
      if (p.gid && !duelNames.has(p.gid)) duelNames.set(p.gid, displayUnitName(p));
    }
    renderRecap(snap);
    waitingMsg = "";
    renderBattle();
    triggerLiveAnimations(snap.duel);
    if (activePage === "stats") renderStatsPage();
  } else if (snap.err) {
    const wasLive = liveSnap !== null;
    liveSnap = null;
    bladePin = null;
    renderRecap(snap);
    lastUnitHP.clear();
    prevUnitHPPct.clear();
    lastHandKeys.clear();
    lastFeedSeq = 0;
    lastRoundPhaseKey = "";
    waitingMsg = snap.err;
    if (wasLive || $("spells").querySelector(".spell") || !$("stage-waiting")) {
      renderBattle();
    } else {
      updateTopbar();
      const banner = $("stage-waiting");
      if (banner) {
        const humanMsg = /^no data yet$/i.test(waitingMsg.trim()) ? "Waiting for a live battle" : waitingMsg;
        banner.querySelector("strong").textContent = humanMsg;
      }
      reportClient("waiting", waitingMsg);
    }
    if (activePage === "stats") renderStatsPage();
  }
}

function startLiveStream() {
  if (!engineTransport) return;
  let lastRaw;
  function receive(raw) {
    if (!raw || raw === lastRaw) return;
    applySnapshot(parseBattleJSON(raw));
    lastRaw = raw;
  }
  fetch("/api/snapshot", { cache: "no-store" })
    .then(r => r.ok ? r.text() : null)
    .then(raw => { if (!lastRaw) receive(raw); })
    .catch(() => {});
  if (typeof EventSource === "function") {
    const es = new EventSource("/events");
    es.onopen = () => reportClient("sse_open", "connected");
    es.onmessage = ev => {
      try { receive(ev.data); } catch (e) { reportClient("sse_parse_error", String(e)); }
    };
    es.onerror = () => reportClient("sse_error", `readyState=${es.readyState}`);
  }
}

// Wire controls.
function browseSpells(initial) {
  openCombatDB({ show, dialog, escapeHTML, schoolBadge, schools: Object.values(SCHOOL_IDS).filter(Boolean), initial });
}
$("combat-db").onclick = () => browseSpells();
$("target").onchange = event => { selectedTargetId = event.target.value; updatePreview(); };
$("order").onclick = event => {
  const id = event.target.closest("[data-turn]")?.dataset.turn;
  if (!id) return;
  if (isLiveMode()) {
    const ctx = liveContext();
    const ally = ctx.allies.find(a => a.is_player && a !== ctx.player && beliefKey(a) === id);
    if (ally) return inspectHand(String(ally.gid));
  }
  if (document.querySelector(`.hit-label[data-target="${CSS.escape(id)}"]`)) selectedTargetId = id;
  setTab("stats");
};
function inspectHand(owner) {
  if (owner == null || owner === inspectedAlly) return;
  if (owner && bladePin) bladePin.recipient = owner;
  if (!inspectedAlly) localPin = pinnedCardKey;
  inspectedAlly = owner;
  pinnedCardKey = owner ? null : localPin;
  previewCardKey = null;
  lastHandKeys.clear();
  renderBattle();
}
$("hand-owners").onclick = event => inspectHand(event.target.closest("[data-owner]")?.dataset.owner);
for (const id of ["party-actors", "allies-strip"]) {
  $(id).onclick = event => inspectHand(event.target.closest("[data-ally]")?.dataset.ally);
}
$("allies-strip").onkeydown = event => {
  if (event.key !== "Enter" && event.key !== " ") return;
  event.preventDefault();
  inspectHand(event.target.closest("[data-ally]")?.dataset.ally);
};
$("ally-detail").onclick = event => {
  if (event.target.closest("[data-clear-blade]")) {
    bladePin = null;
    renderBattle();
  } else if (event.target.closest("[data-ally-stats]")) {
    selectedStatsGID = inspectedAlly;
    setPage("stats");
  }
};
$("spells").onpointerover = event => {
  const id = event.target.closest("[data-card]")?.dataset.card;
  if (event.pointerType === "touch" || !id || id === previewCardKey || dialog.open) return;
  previewCardKey = id;
  updatePreview();
};
$("spells").onpointerleave = () => {
  if (!previewCardKey) return;
  previewCardKey = null;
  updatePreview();
};
function pinCard(id) {
  if (!id) return;
  pinnedCardKey = id;
  previewCardKey = null;
  if (isLiveMode() && !inspectedAlly) {
    const { player, cards, allies, d } = liveContext();
    const index = cards.findIndex(c => c.key === id);
    const card = cards[index];
    const option = liveSnap.blade_options?.find(b => b.hand_index === index);
    const wasPinned = bladePin;
    bladePin = null;
    if (card && option && !missingPips(player, card)) {
      const others = allies.filter(a => a.is_player && a !== player && a.hp > 0);
      bladePin = {
        template: card.raw.template_id, enchant: card.raw.enchant_id || 0, copy: card.copy,
        round: d.round, recipient: others.length === 1 ? String(others[0].gid) : "",
      };
    }
    if (bladePin || wasPinned) return renderBattle();
  }
  updatePreview();
}
$("spells").onclick = event => pinCard(event.target.closest("[data-card]")?.dataset.card);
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
$("wizard-stats-btn").onclick = () => setPage(activePage === "stats" ? "arena" : "stats");
$("back-to-arena").onclick = () => setPage("arena");
$("stats-unit").onchange = event => { selectedStatsGID = event.target.value; renderStatsPage(); };
window.addEventListener("hashchange", () => setPage(window.location.hash === "#stats" ? "stats" : "arena"));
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
  if (/^[1-7]$/.test(event.key)) {
    const idx = Number(event.key) - 1;
    const btn = $("spells").children[idx];
    if (btn) {
      btn.scrollIntoView({ block: "nearest", inline: "nearest" });
      pinCard(btn.dataset.card);
    }
  } else if (event.key === "[" || event.key === "]") {
    const sel = $("target");
    if (sel.options.length > 1) {
      const step = event.key === "]" ? 1 : -1;
      sel.selectedIndex = (sel.selectedIndex + step + sel.options.length) % sel.options.length;
      selectedTargetId = sel.value;
      updatePreview();
    }
  }
});

renderBattle();
setPage(activePage);
hydrateStandaloneSpells();
startLiveStream();
