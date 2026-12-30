import {
  adaptEngineForecast, applyHydration, combatRequest, forecast, forecastKey, isEngineForecast, pipValue, spells,
  duelLineup, plannedBlade, projectedAttack, forecastChanged, partyOutcomes, summarizeOverTime, recentAction, castRecipients, extraPetCasts, estimateAttack,
} from "./forecast.js";
import { effectDescription, openCombatDB } from "./combatdb.js";
import { partySheets, battleRecord, enemyProfile, guideKey, indexCreatures } from "./guide.js";
import { encounters } from "./encounters.js";

const $ = id => document.getElementById(id);
const icon = name => `<svg class="icon" aria-hidden="true"><use href="#${name}"/></svg>`;
const int = n => Math.round(n).toLocaleString("en-US");
const range = ([a, b]) => int(a) === int(b) ? int(a) : `${int(a)}–${int(b)}`;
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

function spellIcon(name, fallback = "", exactURL = "", showTitle = true) {
  const src = exactURL || liveSnap?.combatdb?.spells?.[name]?.icon_url;
  const title = showTitle ? ` title="${escapeHTML(name)}"` : "";
  return src ? `<img class="spell-icon" src="${escapeHTML(src)}"${title} alt="">` : fallback;
}

function enchantLabel(spell) {
  if (spell.cloaked) return "";
  return spell.enchant_name || (spell.enchant_id ? "Enchanted" : "");
}

// Pick the most prominent saturated hue, ignoring transparent edges and
// neutral backgrounds. Keep the glow bright even on dark spell artwork.
function enchantHue(image) {
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = 24;
  const ctx = canvas.getContext("2d");
  if (!ctx) return null;
  ctx.drawImage(image, 0, 0, 24, 24);
  const pixels = ctx.getImageData(0, 0, 24, 24).data;
  const weights = Array(24).fill(0);
  for (let i = 0; i < pixels.length; i += 4) {
    const [r, g, b, alpha] = pixels.subarray(i, i + 4);
    const chroma = Math.max(r, g, b) - Math.min(r, g, b);
    if (chroma < 32 || alpha < 128) continue;
    const angle = Math.atan2(Math.sqrt(3) * (g - b), 2 * r - g - b);
    const bucket = Math.round(angle * 12 / Math.PI);
    weights[(bucket + 24) % 24] += chroma * chroma;
  }
  const peak = Math.max(...weights);
  return peak ? weights.indexOf(peak) * 15 : null;
}

// Share one sampled color across cards and effects, including those already
// on screen when the icon loads. Missing artwork keeps the fallback palette.
const enchantColors = new Map();
function enchantColor(name) {
  let fallback = "#ffce55";
  if (/sharpen|primordial|radical/i.test(name)) fallback = "#62eba1";
  else if (/potent|epic/i.test(name)) fallback = "#ff7963";
  else if (/accuracy|accurate|precision|unstoppable|infallible|extraordinary/i.test(name)) fallback = "#6edbff";
  else if (/aegis|indemnity|cloak/i.test(name)) fallback = "#ca93ff";
  const src = liveSnap?.combatdb?.spells?.[name]?.icon_url;
  if (!src?.startsWith("/api/icon?")) return fallback;
  if (!enchantColors.has(src)) {
    const property = `--enchant-icon-${enchantColors.size}`;
    enchantColors.set(src, property);
    const image = new Image();
    image.onload = () => {
      const hue = enchantHue(image);
      if (hue != null) document.documentElement.style.setProperty(property, `hsl(${hue} 98% 67%)`);
    };
    image.src = src;
  }
  return `var(${enchantColors.get(src)}, ${fallback})`;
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
let characterStats = null;
let lastUnitHP = new Map();
let prevUnitHPPct = new Map();
let inspectedAlly = "";
let bladePin = null;
const manualPairs = new Map();
const partyPins = new Map();
let partyRequest = null;

function resetParty() {
  $("overrides").open = false;
  manualPairs.clear();
  partyPins.clear();
  partyRequest = null;
}
let lastFeedSeq = 0;
let feedCollapsed = false;
let selectedStatsGID = "";
let activePage = window.location.hash.slice(1);
let lastBattle = null;
let selectedEnemy = "";
let creatureIndex = new Map();
let guideLoading = false;
let waitingMsg = engineTransport ? "Connecting to Duel Oracle…" : "";
let lastClientLog = "";
let selectedTargetId = "nightshade";
let healTargetId = "";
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

async function lookupSpells(names) {
  const response = await fetch("/api/spells/lookup", {
    method: "POST",
    headers: { "Accept": "application/json", "Content-Type": "application/json" },
    credentials: "same-origin",
    cache: "no-store",
    body: JSON.stringify({ names }),
  });
  if (!response.ok) throw new Error("Spell lookup unavailable");
  const data = await response.json();
  return data.loaded ? data.results : null;
}

function hydrateStandaloneSpells() {
  if (!engineTransport) return;
  // Probe status first so offline mode never emits a 503 console error.
  fetch("/api/combatdb/status", { credentials: "same-origin", cache: "no-store" })
    .then(r => r.ok ? r.json() : null)
    .then(status => {
      if (!status || status.loaded !== true) return;
      return lookupSpells(spells.map(s => s.name)).then(results => {
        if (applyHydration(spells, results) > 0 && !isLiveMode()) {
          renderBattle();
        }
      });
    }).catch(() => {});
}

// ---- live snapshot helpers ----

const isLiveMode = () => Boolean(liveSnap && liveSnap.duel && Array.isArray(liveSnap.duel.participants) && liveSnap.duel.participants.length > 0);
// JSON.parse normally rounds the high 64-bit IDs used by nearby enemies.
function parseBattleJSON(raw) {
  return JSON.parse(raw, function (key, value, context) {
    const participantTemplate = key === "template_id" && "team_id" in this;
    if (context?.source && (participantTemplate || /^(?:.*_)?gid$|^duel_id$/.test(key)) && typeof value === "number" && !Number.isSafeInteger(value)) {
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


// Only the team forecast requests a different caster. Inspecting a wizard
// must never change the cards or pinned spell in the local hand.
function liveContext(owner = "") {
  const d = liveSnap.duel;
  const localGid = liveSnap.local_player_gid || 0;
  const player = (localGid ? d.participants.find(p => p.gid === localGid) : null)
    || d.participants.find(p => p.is_player)
    || d.participants[0];
  const lineup = duelLineup(d, player);
  const caster = lineup.allies.find(p => p.is_player && String(p.gid) === owner) || player;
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
      originalTargets: projected && base?.targets,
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
      enchantName: enchantLabel(card),
      spellType,
      supported: t0 ? t0.supported !== false : true,
      artPath: nativeIcon ? "" : cardArtPath(card.name),
      creatureArt: nativeIcon || creatureArtPath(card.name),
    };
  });
  return { d, player, caster, ...lineup, preds, cards, blade };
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
  const sch = SCHOOL_IDS[e.damage_type] || "";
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
  const stat = {
    25: "healing in", 29: "healing out", 31: "pierce", 40: "accuracy",
    47: "crit", 48: "block", 98: "crit", 78: "power pip", 138: "DoT in", 139: "HoT in",
  }[e.effect_type];
  if (stat || src === "aura" || kind === "aura" || kind === "aura-modifier" || kind === "global") {
    const attribute = stat || { 28: "outgoing", 23: "incoming" }[e.effect_type];
    const label = attribute ? `${schPrefix}${attribute}` : (cleanName || "Aura");
    return { cls: "mod-aura", icon: "spark", school: sch, text: `${val ? mag + " " : ""}${label}${rounds}`, title: baseTitle("Aura") };
  }
  if (kind === "charm" || kind === "charm-related") {
    if (!val) return { cls: "mod-unknown", icon: "spark", text: cleanName || "Charm", title: baseTitle("Charm") };
    if (val < 0) {
      return { cls: "mod-weak", icon: "down", school: sch, text: `${mag} ${schPrefix}Weakness`, title: baseTitle("Weakness") };
    }
    return { cls: "mod-blade", icon: "sword", school: sch, text: `${mag} ${schPrefix}Blade`, title: baseTitle("Blade") };
  }
  if (kind === "ward" || kind === "ward-related") {
    if (!val) return { cls: "mod-unknown", icon: "shield", text: cleanName || "Ward", title: baseTitle("Ward") };
    if (val < 0) {
      return { cls: "mod-shield", icon: "shield", school: sch, text: `${mag} ${schPrefix}Shield`, title: baseTitle("Shield") };
    }
    return { cls: "mod-trap", icon: "reticle", school: sch, text: `${mag} ${schPrefix}Trap`, title: baseTitle("Trap") };
  }
  return { cls: "mod-aura", icon: "spark", school: sch, text: `${val ? mag + " " : ""}${cleanName || e.name || kind}${rounds}`, title: baseTitle(kind) };
}

function effectMatchesSchool(e, spellSchool) {
  if (e.effect_type === 24) return true;
  if (!spellSchool) return true;
  if (!e.damage_type) return true;
  const es = schoolName(e.damage_type).toLowerCase();
  return !es || es === "any" || es === spellSchool.toLowerCase();
}

function effectAttributes(effect, title) {
  const enchant = enchantLabel(effect);
  if (!enchant) return `title="${escapeHTML(title)}"`;
  return `title="${escapeHTML(title + " · " + enchant)}" data-enchanted style="--enchant: ${enchantColor(enchant)}"`;
}

function effectMarkup(effects, highlightSchool = "", compact = false) {
  if (!Array.isArray(effects) || !effects.length) return "";
  const blades = [], traps = [], defense = [], prisms = [], auras = [], other = [];
  for (const e of effects) {
    if (e.kind === "overtime" || e.kind === "overtime-related") continue;
    const m = effectChipMeta(e);
    if (m.cls === "mod-blade") blades.push({ e, m });
    else if (m.cls === "mod-trap") traps.push({ e, m });
    else if (m.cls === "mod-prism") prisms.push({ e, m });
    else if (m.cls === "mod-aura") auras.push({ e, m });
    else if (m.cls === "mod-absorb" || m.cls === "mod-shield" || m.icon === "shield") defense.push({ e, m });
    else other.push({ e, m });
  }
  const groups = [
    { label: "Blades · Outgoing", chips: blades, cls: "outgoing" },
    { label: "Traps · Incoming", chips: traps, cls: "incoming" },
    { label: "Defense · Wards", chips: defense, cls: "defense" },
    { label: "Prisms", chips: prisms, cls: "prisms" },
    { label: "Auras & field", chips: auras, cls: "auras" },
    { label: "Other effects", chips: other, cls: "other" },
  ].filter(group => group.chips.length);
  if (compact) {
    // Count identical displayed effects without combining their percentages.
    const stacks = new Map();
    for (const { chips } of groups) {
      for (const { e, m } of chips) {
        const enchant = e.cloaked ? "" : e.enchant_id || e.enchant_name || "";
        const key = `${m.cls}:${m.text}:${!!e.protected}:${enchant}`;
        if (!stacks.has(key)) stacks.set(key, { e, m, titles: [] });
        stacks.get(key).titles.push(m.title);
      }
    }
    return Array.from(stacks.values(), ({ e, m, titles }) => {
      const count = titles.length > 1 ? ` ×${titles.length}` : "";
      const lock = e.protected ? '<i class="mod-lock" title="Protected">P</i>' : "";
      return `<span class="mod-chip ${m.cls}" ${effectAttributes(e, titles.join("\n"))}>${icon(m.icon)}${escapeHTML(m.text)}${count}${lock}</span>`;
    }).join("");
  }
  return groups.map(({ label, chips, cls }) => {
    const markup = chips.map(({ e, m }) => {
      const dim = highlightSchool && !effectMatchesSchool(e, highlightSchool) ? " mod-dim" : "";
      const prot = e.protected ? `<i class="mod-lock" title="Protected">P</i>` : "";
      const image = e.cloaked ? icon(m.icon) : spellIcon(e.name, icon(m.icon), e.icon_url);
      return `<span class="mod-chip ${m.cls}${dim}" ${effectAttributes(e, m.title)}>${image}<span>${escapeHTML(m.text)}</span>${prot}</span>`;
    }).join("");
    return `<div class="mod-strip ${cls}">
      ${label ? `<span class="mod-heading">${label}</span>` : ""}
      ${markup}
    </div>`;
  }).join("");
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
  const below = rect.bottom;
  tip.style.top = (below + tip.offsetHeight <= innerHeight
    ? below : Math.max(6, rect.top - tip.offsetHeight)) + "px";
}
for (const type of ["pointerover", "pointerout", "focusin", "focusout"]) {
  document.addEventListener(type, updateTickTip);
}
document.addEventListener("keydown", event => {
  const tip = event.target.closest?.(".dot-badge")?.querySelector(".dot-tip");
  if (!tip) return;
  if (event.key === "Escape") tip.hidePopover?.();
  if (tip.scrollHeight > tip.clientHeight && (event.key === "ArrowDown" || event.key === "ArrowUp")) {
    event.preventDefault();
    tip.scrollTop += event.key === "ArrowDown" ? 40 : -40;
  }
});

function tickText(amount, heal = false) {
  return amount == null ? "?" : (heal ? "+" : "") + trimNumber(amount);
}

function tickBreakdown(summary, heal) {
  const { sources, rounds } = summary;
  const math = rounds.map((amount, i) => {
    const terms = sources.filter(source => !source.duration || i < source.duration)
      .map(source => tickText(source.amounts[i]));
    return `<span class="dot-tick-row">
      <span>${i === 0 ? "Next" : `Round +${i + 1}`}</span>
      <span>${terms.length > 1 ? terms.join(" + ") + " = " : ""}<b>${tickText(amount, heal)}</b></span>
    </span>`;
  }).join("");
  const spells = sources.map(({ dot, amounts, ticks, total }) => {
    const wards = amounts.map((_, i) => {
      const used = ticks.get(i + 1)?.consumed_wards;
      return Array.isArray(used) && used.length
        ? `<small>Tick ${i + 1} · ${escapeHTML(used.join(", "))}</small>` : "";
    }).join("");
    const name = dot.name || (heal ? "HoT" : "DoT");
    return `<span class="dot-tick-row">
      <span>${spellIcon(name)}${escapeHTML(name)}
        <small>${amounts.map(value => tickText(value)).join(" → ")}</small>${wards}
      </span>
      <b>${tickText(total, heal)}</b>
    </span>`;
  }).join("");
  return `<span class="dot-tip-ticks">${math}</span>
    <span class="dot-tip-head">By spell<span>Total</span></span>
    <span class="dot-tip-ticks">${spells}</span>`;
}

function activeDotMarkup(unit, location = "analysis") {
  if (!unit?.active_dots?.length) return "";
  const badges = [false, true].map(heal => {
    const summary = summarizeOverTime(unit.active_dots, heal);
    if (!summary) return "";
    const { sources, rounds, duration, total } = summary;
    const type = heal ? "HoT" : "DoT";
    const estimated = sources.some(({ dot }) => dot.unknown_pierce);
    const label = (sources.length > 1 ? `${sources.length} ${type}s` : type) + (estimated ? " est." : "");
    const id = escapeHTML(`${location}-${type}-${beliefKey(unit)}`.replace(/\s/g, "-"));
    const lethal = !heal && !unit.active_dots.some(dot => dot?.is_heal) &&
      (sources.some(({ dot }) => dot.kills_target) || (unit.hp > 0 && total != null && total >= unit.hp));
    const next = tickText(rounds[0], heal);
    const later = rounds.slice(1, 4).map(value => tickText(value, heal));
    if (rounds.length > 4) later.push(`… (${duration ?? "?"} rounds)`);
    else if (!duration) later.push("?");
    const first = sources[0].dot;
    const hp = sources.length === 1 && Number.isFinite(first.remaining_hp)
      ? `${int(first.remaining_hp)} HP after this ${type}` : "";
    const verdict = lethal ? "Lethal from DoTs alone" : hp;
    return `<span class="dot-badge ${heal ? "hot" : lethal ? "lethal" : "dot"}" tabindex="0"
        role="group" aria-label="${label}, ${next} next" aria-describedby="${id}">
      <span class="dot-pill">
        ${sources.length === 1 ? spellIcon(first.name) : ""}${label} · <b>${next} next</b> · ${tickText(total, heal)} total${lethal ? " · KO" : ""}
        ${later.length ? `<span class="dot-later">Then ${later.join(" → ")}</span>` : ""}
        ${estimated ? '<span class="dot-later">Caster pierce unknown</span>' : ""}
      </span>
      <span class="dot-tip" id="${id}" role="tooltip" popover="manual">
        <span class="dot-tip-head"><strong>${label} · ${tickText(total, heal)} total</strong>
          <span>${duration ?? "?"} round${duration === 1 ? "" : "s"} left</span>
        </span>
        ${tickBreakdown(summary, heal)}
        ${verdict ? `<span class="dot-tip-verdict ${lethal ? "lethal" : ""}">${verdict}</span>` : ""}
      </span>
    </span>`;
  }).join("");
  return badges ? `<div class="dot-strip">${badges}</div>` : "";
}

function unitRole(unit, player) {
  if (unit === player) return "You";
  if (unit.is_boss) return "Boss";
  if (unit.is_minion) return "Minion";
  return unit.team_id === player.team_id ? "Ally" : "Enemy";
}

function plateHTML(p, ctx) {
  if (!ctx) {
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
  const role = unitRole(p, ctx.player);
  const sch = schoolName(p.school_id);
  const hpPct = p.max_hp ? Math.max(0, Math.min(100, 100 * p.hp / p.max_hp)) : 0;
  const key = beliefKey(p);
  const ghostPct = prevUnitHPPct.has(key) ? Math.max(hpPct, prevUnitHPPct.get(key)) : hpPct;
  const labelName = displayUnitName(p);
  const you = p === ctx.player && labelName !== "You" ? '<span class="you-label">You</span> ' : "";
  const roleTag = p === ctx.player || role === labelName ? "" : `<small>${role}</small>`;
  const status = p.stunned ? '<span class="stun-tag">Stunned</span>' : roleTag;
  const effects = effectMarkup(p.effects, "", true);
  return `<span class="unit-name">${schoolBadge(sch)}<strong>${you}${escapeHTML(labelName)}</strong>${status}</span>
    <span class="health"><i class="hp-ghost" style="width:${ghostPct}%"></i><i class="hp-fill" style="width:${hpPct}%"></i><b>${int(p.hp)} / ${int(p.max_hp)}</b></span>
    <span class="plate-effects">
      <span class="lower-plate"><span class="pips">${pipMarkup(p.pips || {}, p.archmastery)}</span>${effects}</span>
      ${activeDotMarkup(p, "plate")}
    </span>
    ${p.team_id !== ctx.player.team_id ? lastCastHTML(p) : ""}`;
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
  const targetP = pool.find(p => beliefKey(p) === (isHeal ? healTargetId : selectedTargetId)) || pool[0];
  if (!targetP) return null;
  const tp = card.pred.targets.find(t => t.gid === targetP.gid);
  return tp && tp.supported ? { tp, isHeal } : null;
}

function synthCardInner(card, ctx = null) {
  const key = card.school.toLowerCase();
  const fam = card.isUtility ? card.typeName : (FAMILY_LABEL[card.spellType] || card.typeName || "");
  const tf = cardTargetForecast(card, ctx);
  let valText = card.high > 0 ? range([card.low, card.high]) : escapeHTML(fam || card.school);
  let footCls = "";
  let sub = card.enchantName || (card.accuracy ? `${Math.round(card.accuracy)}% acc` : card.school);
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
      sub = card.enchantName || "Live dmg";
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
      <span class="sc-pips">${escapeHTML(card.cost == null ? "?" : formatCardCostShort(card))}</span>
      ${artInner}
      ${card.enchantName ? spellIcon(card.enchantName) : ""}
      ${roleBadge}
      ${fam ? `<span class="sc-fam">${escapeHTML(fam)}</span>` : ""}
    </span>
    <span class="sc-foot${footCls}">${valText}<small>${escapeHTML(sub)}</small></span>`;
}

function activeCard(ctx = isLiveMode() ? liveContext() : null) {
  if (ctx) {
    const { cards } = ctx;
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

// Cast labels inside target and ally controls use the control's tab stop.
function renderCastGroup(group, html) {
  if (group.dataset.rendered === html) return;
  const focused = group.contains(document.activeElement) && castTrigger(document.activeElement);
  const preview = group.contains(castOwner) && castTrigger(castOwner);
  group.innerHTML = html;
  group.dataset.rendered = html;
  const replacement = label => group.querySelector(`[data-caster="${CSS.escape(label.dataset.caster)}"]`)
    ?.closest("button, [tabindex]");
  if (focused) replacement(focused)?.focus({ preventScroll: true });
  if (preview) castOwner = replacement(preview);
}

function showChapter(name) {
  const panel = $("analysis");
  if (panel.dataset.view !== name) panel.scrollTop = 0;
  panel.dataset.view = name;
  for (const button of $("chapters").children) {
    button.setAttribute("aria-pressed", button.dataset.view === name);
  }
}

function syncChapters(ctx) {
  const [forecast, party, recap] = $("chapters").children;
  party.hidden = ctx?.d.phase_name !== "Planning" ||
    !ctx.allies.some(a => a !== ctx.player && a.is_player && a.hp > 0 && !a.stunned);
  recap.hidden = $("round-recap").hidden;
  $("chapters").hidden = party.hidden && recap.hidden;
  const active = $("chapters").querySelector('[aria-pressed="true"]');
  const phaseKey = ctx ? `${ctx.d.duel_id}:${ctx.d.round}:${ctx.d.phase_name}` : "waiting";
  if ($("chapters").dataset.phase !== phaseKey && !recap.hidden &&
      (!ctx || ctx.d.phase_name === "Execution") && !inspectedAlly) {
    showChapter("recap");
  } else if (active.hidden) showChapter(forecast.dataset.view);
  if (ctx?.d.phase_name !== "Execution" || !recap.hidden) $("chapters").dataset.phase = phaseKey;
}

$("chapters").onclick = event => {
  const name = event.target.closest("button")?.dataset.view;
  if (!name) return;
  showChapter(name);
  updatePreview();
};

// Keep the button under the pointer (and keyboard focus) across SSE updates.
// Reconcile by the same caster/template/enchant/copy key used for pinning.
function renderLiveHand(ctx) {
  const { cards, caster } = ctx;
  const hand = $("spells");
  const keys = new Set(cards.map(card => card.key));
  if (!keys.has(previewCardKey)) previewCardKey = null;
  if (!keys.has(pinnedCardKey)) pinnedCardKey = activeCard(ctx)?.key ?? null;
  if (!cards.length) {
    hand.innerHTML = '<div class="hand-empty">In battle — no cards decoded in hand yet.</div>';
    $("count").textContent = "";
    return;
  }

  const existing = new Map();
  for (const button of [...hand.children]) {
    if (keys.has(button.dataset.card)) existing.set(button.dataset.card, button);
    else button.remove();
  }
  let ready = 0;
  cards.forEach((card, index) => {
    const button = existing.get(card.key) || document.createElement("button");
    const short = missingPips(caster, card);
    if (!short) ready++;
    button.classList.add("spell");
    button.classList.toggle("unready", !!short);
    button.classList.toggle("synth-card", !card.artPath);
    button.toggleAttribute("data-enchanted", !!card.enchantName);
    button.style.setProperty("--enchant", card.enchantName ? enchantColor(card.enchantName) : "");
    button.dataset.card = card.key;
    button.setAttribute("aria-keyshortcuts", index + 1);
    button.setAttribute("aria-label", card.enchantName ? `${card.name} + ${card.enchantName}` : card.name);
    if (hand.children[index] !== button) hand.insertBefore(button, hand.children[index] || null);
  });
  $("count").textContent = caster.stunned ? "Cannot cast" : `${ready} of ${cards.length} ready`;
}

function liveCardFace(card, ctx) {
  if (!card.artPath) return synthCardInner(card, ctx);
  const badge = card.enchantName ? `<span class="card-badge">${escapeHTML(card.enchantName)}</span>` : "";
  const face = `${badge}<img src="${card.artPath}" alt="${escapeHTML(card.name)}">`;
  const forecast = cardTargetForecast(card, ctx);
  if (!forecast) return face;
  const { tp, isHeal } = forecast;
  const ko = !isHeal && tp.kill_on_hit_probability >= 0.999999;
  const style = ko ? " lethal" : isHeal ? " heal" : "";
  const prefix = ko ? "KO · " : isHeal ? "+" : "";
  return `${face}<span class="card-live-dmg${style}">${prefix}${range([tp.min, tp.max])}</span>`;
}

function renderBattle() {
  scheduleCastTip();
  updateTopbar();
  const ctx = isLiveMode() ? liveContext() : null;
  const stun = $("hand-stun");
  const warning = ctx?.player.stunned ? "You are stunned" : "";
  if (stun.textContent !== warning) stun.textContent = warning;
  if (!ctx) $("pair-plan").hidden = true;
  renderPersonal(ctx);
  renderPetCasts();
  renderDraws(liveSnap?.draws);
  renderAllyDetail(ctx);
  $("arena-view").classList.toggle("in-duel", !!ctx);
  $("combatants").hidden = !ctx;
  syncChapters(ctx);
  const enemiesEl = $("enemies");
  const hitLabelsEl = $("hit-labels");
  hitLabelsEl.hidden = !!ctx;
  $("more").hidden = $("hand-forecast").hidden = isWaitingForLive();
  const targetSel = $("target");
  const casterEl = document.querySelector(".actor.caster");
  const playerPlate = $("player");
  let waitBanner = $("stage-waiting");

  if (isWaitingForLive()) {
    const globalBanner = $("global-banner");
    const liveFeed = $("live-feed");
    if (globalBanner) globalBanner.hidden = true;
    $("party-actors").hidden = true;
    if (liveFeed) liveFeed.hidden = true;
    if (casterEl) casterEl.hidden = true;
    if (playerPlate) { playerPlate.hidden = true; playerPlate.innerHTML = ""; }
    renderCastGroup(enemiesEl, "");
    hitLabelsEl.innerHTML = "";
    delete targetSel.dataset.rendered;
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

  if (isLiveMode()) {
    const { player, enemies, allies } = ctx;
    casterEl.hidden = playerPlate.hidden = true;
    hitLabelsEl.replaceChildren();
    const shownEnemies = enemies.slice(0, 4);
    enemiesEl.classList.toggle("has-attacks", ctx.d.phase_name === "Planning" &&
      ctx.cards.some(c => c.pred?.targets?.some(t => t.supported && shownEnemies.some(e => e.gid === t.gid))));
    renderCastGroup(enemiesEl, shownEnemies.map((e, i) => {
      const id = escapeHTML(beliefKey(e));
      return `<div class="enemy-slot" data-slot="${i}">
        <button class="plate enemy" data-target="${id}">${plateHTML(e, ctx)}</button>
        <button class="hit-label" data-slot="${i}" data-target="${id}" hidden></button>
      </div>`;
    }).join(""));

    renderGlobalBanner(liveSnap.duel);
    renderTeam(ctx, shownEnemies);
    renderLiveFeed(liveSnap.combat_log, { player, enemies, allies });

    renderLiveHand(ctx);
    reportClient("duel", `round=${liveSnap.duel.round} parts=${liveSnap.duel.participants.length} hand=${ctx.cards.length}`);
  } else {
    const { wizard, enemies, hand } = standaloneBattle;
    const casterImg = document.querySelector(".actor.caster img");
    if (casterImg) casterImg.src = "art/wizard.webp";
    $("player").innerHTML = plateHTML(wizard);
    const slotClasses = ["first", "second"];
    const actorClasses = ["boss", "minion"];
    enemiesEl.innerHTML = enemies.map((e, i) => `
      <button class="actor ${actorClasses[i]}" data-target="${e.id}" aria-label="Target ${escapeHTML(e.name)}">
        <img src="art/${e.id}.webp" alt="">
      </button>
      <button class="plate enemy ${slotClasses[i]}" data-target="${e.id}">${plateHTML(e)}</button>`).join("");
    hitLabelsEl.innerHTML = enemies.map((e, i) =>
      `<button class="hit-label" data-slot="${i}" data-target="${e.id}"></button>`).join("");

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
    el.onclick = () => selectBattleTarget(el.dataset.target);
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

function turnPath(changes) {
  if (!changes?.length) return "";
  const amount = (lo, hi) => lo === hi ? int(lo) : `${int(lo)}–${int(hi)}`;
  const showSchool = changes.some(t => t.school !== changes[0].school);
  const showAccuracy = changes.some(t => t.accuracy !== changes[0].accuracy);
  const showChance = changes.some(t => t.critical_chance !== changes[0].critical_chance);
  return "Estimate · " + changes.map(t => {
    const normal = amount(t.min, t.max);
    const critical = t.critical_chance || showChance ? ` / ${amount(t.crit_min, t.crit_max)} crit` : "";
    const school = showSchool && t.school ? ` ${t.school}` : "";
    const accuracy = showAccuracy ? ` · ${percentText(t.accuracy)} accuracy` : "";
    const chance = showChance ? ` (${probabilityText(t.critical_chance)})` : "";
    return `${t.name} ${normal}${school}${critical}${chance}${accuracy}`;
  }).join(" → ");
}

function hitExplanation(ev, withEstimate = true) {
  const pathEstimate = withEstimate ? turnPath(ev.changes) : "";
  const estimate = ev.base_card && pathEstimate ? `Base card estimate · ${pathEstimate}` : pathEstimate;
  if (!ev.hit) return estimate;
  const { before_hp, after_hp, stages = [] } = ev.hit;
  const hp = `HP ${int(before_hp)} → ${int(after_hp)}`;
  const path = stages.map(s => `${s.name} ${int(s.amount)}`).join(" → ");
  return [estimate, hp, stages.length > 1 && path].filter(Boolean).join(" · ");
}

function castResult(ev) {
  if (ev.kind === "damage") return `Damage ${recordedHit(ev)}`;
  if (ev.kind === "heal") return `Heal ${recordedHit(ev)}`;
  const mod = ev.modifier;
  if (!mod) return "";
  if (ev.kind === "effect_removed") return `Removed ${effectDescription(mod)}`;
  if (mod.kind === "ward" && mod.type === "kModifyIncomingDamage" && mod.param > 0) {
    const school = mod.damage_school && mod.damage_school !== "All" ? mod.damage_school : "";
    return [`+${mod.param}%`, school, "trap"].filter(Boolean).join(" ");
  }
  return effectDescription(mod);
}

function castTargets(action, events = liveSnap?.combat_log || lastBattle?.events || []) {
  const recipients = castRecipients(events, action);
  const targets = [];
  for (const [gid, results] of recipients) {
    const fallback = results[0]?.target_name || (gid === action.target_gid && action.target_name);
    const name = gid === action.caster_gid && gid !== lastLocalGID ? "Self" : resolveTargetName(gid, fallback);
    const target = { gid, name, results };
    if (gid === lastLocalGID) targets.unshift(target);
    else targets.push(target);
  }
  return targets;
}

function renderPetCasts() {
  const panel = $("pet-casts");
  const alerts = extraPetCasts(liveSnap).map(cast => {
    const owner = resolveTargetName(cast.caster_gid, cast.caster_name);
    const groups = new Map();
    for (const { name, results } of castTargets(cast)) {
      const effect = results.map(castResult).filter(Boolean).join(", ");
      if (!groups.has(effect)) groups.set(effect, []);
      groups.get(effect).push(name);
    }
    const targets = Array.from(groups, ([effect, names]) =>
      [names.join(", "), effect].filter(Boolean).join(" · "));
    const detail = targets.length ? " → " + targets.join(" / ") : "";
    return `<span>${escapeHTML(owner)} · <b>${escapeHTML(cleanCardTitle(cast.spell_name))}</b>${escapeHTML(detail)}</span>`;
  });
  panel.hidden = !alerts.length;
  renderCastGroup(panel, alerts.length ? `<strong>Pet cast</strong>${alerts.join("")}` : "");
}

function castDestination(action) {
  const names = castTargets(action).map(t => t.name);
  return names.length ? " → " + names.join(", ") : "";
}

function actionLabel(action) {
  if (action.kind === "cast") return `Cast ${action.spell_name}${castDestination(action)}`;
  return action.kind === "pass" ? "Passed" : "No cast observed";
}

function castAttributes(action) {
  return `data-cast="${escapeHTML(action.spell_name)}" data-caster="${escapeHTML(action.caster_gid)}"`;
}

function lastCastHTML(unit, standalone = false) {
  const action = recentAction(liveSnap, unit.gid);
  if (!action) return "";
  if (action.kind !== "cast") return `<span class="last-cast">R${action.round} · ${actionLabel(action)}</span>`;
  const attrs = `${castAttributes(action)} ${standalone ? 'tabindex="0"' : ""}`;
  const image = spellIcon(action.spell_name, "", "", false);
  const targets = castTargets(action);
  if (!targets.length) {
    return `<span class="last-cast" ${attrs}>
      R${action.round} · Cast ${image}${escapeHTML(action.spell_name)}</span>`;
  }
  const names = targets.map(t => t.name);
  const summary = names.length > 2 ? `${names[0]} +${names.length - 1}` : names.join(", ");
  const report = targets.map(({ name, results }) =>
    [name, ...results.map(castResult).filter(Boolean)].join(" · ")).join("\n");
  return `<span class="last-cast targeted" ${attrs} data-report="${escapeHTML(report)}">
    <span>R${action.round}</span>
    <span class="cast-spell">${image}${escapeHTML(cleanCardTitle(action.spell_name))}</span>
    <b class="cast-target ${targets[0].gid === lastLocalGID ? "on-you" : ""}">→ ${escapeHTML(summary)}</b>
  </span>`;
}

function castEffects(effects) {
  if (!effects?.length) return "";
  return `<ul>${effects.map(effect => {
    const target = effect.target?.replace(/^k(?=[A-Z])/, "").replace(/([a-z])([A-Z])/g, "$1 $2");
    const duration = effect.num_rounds && `${effect.num_rounds} round${effect.num_rounds === 1 ? "" : "s"}`;
    const text = [effectDescription(effect), target, duration].filter(Boolean).join(" · ");
    return `<li>${escapeHTML(text)}${castEffects(effect.effects)}</li>`;
  }).join("")}</ul>`;
}

function castTipHTML(name, detail, report) {
  const summary = detail?.summary || liveSnap?.combatdb?.spells?.[name];
  const spell = detail?.spell || summary;
  const damage = detail?.spell?.damage?.direct || summary?.damage;
  const card = {
    name, school: spell?.school || "Unknown", typeName: spell?.type_name,
    accuracy: spell?.accuracy, cost: spell?.cost?.regular_pips,
    schoolPips: spell?.cost?.school_pips, xPip: spell?.cost?.x_pip,
    low: damage?.min, high: damage?.max,
    creatureArt: summary?.icon_url || creatureArtPath(name),
  };
  const art = !summary?.icon_url && cardArtPath(name);
  const stats = [spell?.school, spell?.secondary_school, card.typeName, spell?.cost && formatCardCostLong(card),
    card.accuracy && `${card.accuracy}% accuracy`].filter(Boolean).join(" · ");
  const effects = castEffects(detail?.spell?.effects || summary?.modifiers);
  const fallback = detail === undefined ? "Loading effects…" : detail ? "No decoded effects" : "Spell details unavailable";
  return `<div aria-hidden="true" class="spell ${art ? "" : "synth-card"}">
    ${art ? `<img src="${art}" alt="">` : synthCardInner(card)}</div>
    <div><strong>${escapeHTML(name)}</strong>
      ${report ? `<div class="cast-report">${escapeHTML(report)}</div>` : ""}
      <p>${escapeHTML(stats)}</p>
      ${card.high > 0 ? `<p>Base · ${range([card.low, card.high])} ${escapeHTML(damage.school || "")}</p>` : ""}
      ${effects || `<p>${fallback}</p>`}
    </div>`;
}

// Keep one preview outside the scrollable plates. Reconcile after the live
// DOM update so replacing a label never tears down a visible card.
const castTip = document.createElement("div");
castTip.id = "cast-tip";
castTip.hidden = true;
castTip.setAttribute("role", "tooltip");
document.body.append(castTip);
const castDetails = new Map();
let castOwner = null;
let castFrame = 0;
let dismissedCast = "";

function castTrigger(el) {
  if (el.matches("[data-cast]")) return el;
  if (el.matches("button, [role=button]")) return el.querySelector("[data-cast]");
}

function scheduleCastTip() {
  if (!castFrame) castFrame = requestAnimationFrame(updateCastTip);
}

async function loadCastTip(name, report = "") {
  castTip.dataset.name = name;
  castTip.dataset.report = report;
  castTip.hidden = false;
  castTip.scrollTop = 0;
  castTip.innerHTML = castTipHTML(name, undefined, report);
  if (!castDetails.has(name)) castDetails.set(name, lookupSpells([name]));
  const request = castDetails.get(name);
  const results = await request.catch(() => null);
  if (castDetails.get(name) !== request) return;
  if (!results) castDetails.delete(name);
  if (castTip.hidden || castTip.dataset.name !== name || castTip.dataset.report !== report) return;
  castTip.innerHTML = castTipHTML(name, results?.[name.trim()]?.detail ?? null, report);
  scheduleCastTip();
}

function updateCastTip() {
  castFrame = 0;
  const focus = document.activeElement;
  const trigger = document.querySelector("[data-cast]:hover") ||
    (focus.matches(":focus-visible") && castTrigger(focus)) ||
    (castTip.matches(":hover") && castOwner?.isConnected && castTrigger(castOwner));
  const name = trigger?.dataset?.cast;
  if (name !== dismissedCast) dismissedCast = "";
  if (!name || dismissedCast || dialog.open || !isLiveMode() || activePage !== "arena" || !trigger.getClientRects().length) {
    castOwner?.removeAttribute("aria-describedby");
    castOwner = null;
    castTip.hidden = true;
    return;
  }
  const owner = trigger.closest("button, [tabindex]");
  if (owner !== castOwner || !owner.hasAttribute("aria-describedby")) {
    castOwner?.removeAttribute("aria-describedby");
    castOwner = owner;
    owner.setAttribute("aria-describedby", castTip.id);
  }
  const report = trigger.dataset.report || "";
  if (castTip.hidden || castTip.dataset.name !== name || castTip.dataset.report !== report) loadCastTip(name, report);
  const rect = trigger.getBoundingClientRect();
  const below = innerHeight - rect.bottom >= rect.top;
  castTip.style.left = Math.max(6, Math.min(rect.left, innerWidth - castTip.offsetWidth - 6)) + "px";
  castTip.style.maxHeight = Math.max(0, (below ? innerHeight - rect.bottom : rect.top) - 6) + "px";
  castTip.style.top = (below ? rect.bottom : rect.top - castTip.offsetHeight) + "px";
}

for (const type of ["pointerover", "pointerout", "focusin", "focusout"]) {
  document.addEventListener(type, event => {
    if (!castTip.hidden || event.target.closest("[data-cast]") || castTrigger(event.target)) scheduleCastTip();
  });
}
document.addEventListener("scroll", scheduleCastTip, true);
window.addEventListener("resize", scheduleCastTip);
document.addEventListener("keydown", event => {
  if (event.key === "Escape" && !castTip.hidden) {
    dismissedCast = castTip.dataset.name;
    scheduleCastTip();
  }
});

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
  const attacks = [];
  for (const gid of new Set([local, ...party.map(p => p.gid)])) {
    if (!gid) continue;
    const mine = gid === local;
    const byCaster = hits.filter(ev => ev.caster_gid === gid);
    const recent = byCaster.at(-1);
    const resolved = snap.bladed_attacks?.[gid];
    const damage = resolved && !["healing", "heal_over_time"].includes(resolved.targets[0]?.spell_type);
    const saved = damage && (!mine || !last || resolved.round >= last.round) ? resolved : mine ? last : null;
    const attack = saved && (!recent || saved.round > recent.round ||
      (saved.round === recent.round && saved.card.name === recent.spell_name)) ? saved : null;
    if (!recent && !attack) continue;
    const round = attack?.round ?? recent.round;
    const spell = attack?.card.name || recent?.spell_name || "Attack";
    const results = byCaster.filter(ev => ev.round === round && (ev.spell_name || "Attack") === spell);
    const targets = results.length ? [...new Set(results.map(ev => ev.target_gid))] : attack.targets.map(t => t.gid);
    const caster = mine ? "You" : resolveTargetName(gid);
    const title = attack?.card.enchant_name ? spell + " + " + attack.card.enchant_name : spell;
    const html = `<div class="attack"><strong>${spellIcon(spell, "", attack?.card.icon_url)}${escapeHTML(caster)} · ${escapeHTML(title)} <small>R${round}</small></strong>
      ${attack?.base_card ? '<div class="blade-note">Base card estimate</div>' : ""}
      ${targets.map(target => {
        const tp = attack?.targets.find(t => t.gid === target);
        const targetHits = results.filter(ev => ev.target_gid === target);
        const actual = targetHits.map(recordedHit).join(" + ");
        const path = turnPath(tp?.changes || targetHits[0]?.changes);
        const total = tp?.spell_type === "damage_over_time" ? "Full spell · " : "";
        return `<div class="hit-result"><span>${recapUnit(target)}</span>
          ${actual ? `<b>${actual}</b>` : ""}
          ${path ? `<small class="blade-note">${escapeHTML(path)}</small>` : ""}
          ${targetHits.map(ev => hitExplanation(ev, false)).filter(Boolean).map(line => `<small>${escapeHTML(line)}</small>`).join("")}
          ${tp ? `<small>${total}Normal ${range([tp.min, tp.max])} · Crit ${range([tp.crit_min, tp.crit_max])} (${probabilityText(critChance(tp))})</small>` : ""}
        </div>`;
      }).join("")}</div>`;
    // Follow resolver order within a round. An unresolved forecast belongs
    // after hits already recorded, even when it's the local wizard's spell.
    const position = results.length ? hits.indexOf(results[0]) : hits.length;
    attacks.push({ round, position, html });
  }
  attacks.sort((a, b) => b.round - a.round || a.position - b.position);
  const rows = attacks.map(attack => attack.html);
  const incoming = (snap.combat_log || []).filter(ev => ev.duel_id === duelID &&
    duelUnits.get(ev.target_gid)?.team_id === me?.team_id &&
    ["damage", "heal", "dot_tick", "hot_tick"].includes(ev.kind));
  const round = incoming.at(-1)?.round;
  if (incoming.length) {
    const changes = incoming.filter(ev => ev.round === round).map(ev => {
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
  const last = recentAction(liveSnap, enemy.gid);
  const revive = events.findLast(ev => ev.target_gid === enemy.gid && ev.possible_revive);
  const revealed = events.findLast(ev => ev.caster_gid === enemy.gid && ev.kind === "card_revealed" &&
    ev.round >= ctx.d.round - 1 && ev.round <= ctx.d.round);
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
  if (last) lines.push(`R${last.round} · ${actionLabel(last)}`);
  if (revive) lines.push(`R${revive.round} · Possible half-health revive`);
  const incoming = summarizeOverTime(ctx.player.active_dots);
  if (incoming) {
    const names = incoming.sources.map(({ dot }) => dot.name || "DoT");
    lines.push(`Next ticks on you · est. −${tickText(incoming.rounds[0])} HP (${names.join(", ")})`);
  }
  return `<div class="outlook"><strong>${portraitMarkup(enemy)}${escapeHTML(displayUnitName(enemy))}</strong>
    ${lines.map(line => `<span>${escapeHTML(line)}</span>`).join("")}</div>`;
}

async function fetchPair(snap, ally, spell, signal) {
  const params = new URLSearchParams({
    duel_id: snap.duel.duel_id, round: snap.duel.round, ally_gid: ally, spell_id: spell.id,
  });
  const res = await fetch("/api/forecast/pair?" + params, { signal, cache: "no-store" });
  if (res.status === 422) throw new Error("Choose a supported attack with an immediate hit. Both wizards need an attack.");
  if (!res.ok) throw new Error("Pair preview unavailable for this round.");
  return parseBattleJSON(await res.text());
}

function chooseAllyAttack(owner = inspectedAlly) {
  const { caster, d } = liveContext(owner);
  const pairWith = {
    name: displayUnitName(caster),
    async choose(spell, signal) {
      const snap = liveSnap;
      if (snap?.duel?.duel_id !== d.duel_id || snap.duel.round !== d.round || snap.duel.phase_name !== "Planning") {
        throw new Error("This planning round has ended.");
      }
      const pairs = await fetchPair(snap, caster.gid, spell, signal);
      if (signal.aborted) return;
      if (liveSnap?.duel?.duel_id !== d.duel_id || liveSnap.duel.round !== d.round || liveSnap.duel.phase_name !== "Planning") {
        throw new Error("This planning round has ended.");
      }
      const pairPin = `manual:${caster.gid}:${spell.id}`;
      manualPairs.set(caster.gid, { key: pairPin, gid: caster.gid, spell, pairs });
      partyPins.set(String(caster.gid), pairPin);
      bladePin = null;
      const cards = liveContext().cards;
      const pinned = cards.findIndex(c => c.key === pinnedCardKey);
      if (!pairs.some(p => p.local_index === pinned)) pinnedCardKey = cards[pairs[0].local_index]?.key;
      inspectedAlly = "";
      renderBattle();
      $("more").open = true;
      showChapter("party");
      updatePreview();
      $("more").scrollIntoView({ block: "nearest" });
    },
  };
  browseSpells(null, pairWith);
}

async function refreshManualPair(snap, plan) {
  try {
    const pairs = await fetchPair(snap, plan.gid, plan.spell);
    if (liveSnap !== snap || manualPairs.get(plan.gid) !== plan) return;
    plan.pairs = pairs;
    updatePreview();
  } catch {
    // Never carry a prior target or hand index into a changed snapshot.
    if (liveSnap === snap && manualPairs.get(plan.gid) === plan) {
      plan.pairs = null;
      updatePreview();
    }
  }
}

function pairChoices(ctx) {
  const choices = [];
  for (const ally of ctx.allies) {
    if (ally === ctx.player || !ally.is_player || ally.hp <= 0) continue;
    const previews = (liveSnap.ally_previews || []).filter(p => p.caster_gid === ally.gid && p.pairs?.length);
    const manualPair = manualPairs.get(ally.gid);
    if (manualPair?.gid === ally.gid && manualPair.pairs) {
      previews.push({ manual: true, spell_name: manualPair.spell.name, pairs: manualPair.pairs });
    }
    if (!previews?.length) continue;
    const hand = liveContext(String(ally.gid)).cards;
    for (const preview of previews) {
      const card = preview.repeat || preview.manual ? null : hand[preview.hand_index];
      if (!preview.repeat && !preview.manual && !card) continue;
      const key = preview.manual ? manualPair.key : card?.key || `repeat:${ally.gid}:${preview.spell_name}`;
      const info = preview.manual ? manualPair.spell : liveSnap.combatdb?.spells?.[preview.spell_name];
      const cost = info?.cost;
      const short = missingPips(ally, card || {
        school: info?.school || preview.targets?.[0]?.final_school, cost: cost?.regular_pips || 0,
        schoolPips: cost?.school_pips, xPip: cost?.x_pip,
      });
      choices.push({ key, ally, preview, short });
    }
  }
  return choices;
}

function partyMarkup(row, enemy, local, selected) {
  const names = [];
  const hits = row.hits.map((hit, i) => {
    const pick = selected.find(c => c.ally.gid === hit.caster_gid);
    const caster = pick ? displayUnitName(pick.ally) : "You";
    names.push(caster);
    const spell = pick?.preview.spell_name || local.name;
    const source = pick?.preview.manual ? " · Manual, base card" : pick?.preview.repeat ? " · Repeat estimate, base card" : pick ? " · Visible card" : "";
    const crit = hit.critical_chance > 0 ? ` · Crit ${range([hit.crit_min, hit.crit_max])} (${probabilityText(hit.critical_chance)})` : "";
    return `<div class="pair-hit"><strong>${i+1}. ${escapeHTML(caster)} · ${escapeHTML(spell)}</strong> · ${percentText(hit.accuracy)} accuracy
      <small>${hit.initial ? "Initial" : "Normal"} ${range([hit.min, hit.max])}${crit}${source}</small></div>`;
  }).join("");
  const rows = partyOutcomes(row.hits, enemy.hp);
  const outcomes = rows.map(r => {
    const crits = names.filter((_, i) => r.crits[i]).join(", ");
    const label = crits ? "Crit · " + escapeHTML(crits) : "Normal hits";
    const result = r.ko ? `KO in ${r.crits.length}` : r.possible ? `Possible KO · up to ${int(r.hpMax)} HP left` : `${range([r.hpMin,r.hpMax])} HP left`;
    return `<div class="pair-line"><span>${label} · ${range([r.min,r.max])}</span><b class="${r.ko ? "ko" : ""}">${result}</b></div>`;
  });
  return `<div class="pair-line pair-target"><strong>${escapeHTML(displayUnitName(enemy))} · ${int(enemy.hp)} HP</strong><b>If all land</b></div>
    <small>Auto uses each wizard’s strongest available normal hit on this target, or a repeat estimate.</small>
    ${hits}${outcomes[0]}${outcomes.length>1 ? `<details data-outcomes><summary>Critical outcomes (${outcomes.length-1})</summary>${outcomes.slice(1).join("")}</details>` : ""}`;
}

function partyRows(ctx, selected) {
  const params = new URLSearchParams({ duel_id: ctx.d.duel_id, round: ctx.d.round });
  for (const { ally, preview } of selected) {
    const kind = preview.manual ? "manual" : preview.repeat ? "repeat" : "hand";
    const id = preview.manual ? manualPairs.get(ally.gid).spell.id : preview.hand_index ?? 0;
    params.append("pick", `${ally.gid}:${kind}:${id}`);
  }
  const url = "/api/forecast/pair?" + params;
  if (partyRequest?.url === url && partyRequest.snap === liveSnap) return partyRequest;
  const request = { url, snap: liveSnap };
  partyRequest = request;
  fetch(url, { cache: "no-store" }).then(async res => {
    if (!res.ok) throw new Error();
    request.rows = parseBattleJSON(await res.text());
  }).catch(() => { request.error = true; }).finally(() => {
    if (partyRequest === request && liveSnap === request.snap) updatePreview();
  });
  return request;
}

function renderPartyPicker(allies, choices, index, enemy) {
  const picker = $("party-picker");
  const selected = [];
  const html = allies.map(ally => {
    const list = choices.filter(c => c.ally === ally);
    const owner = String(ally.gid);
    const inferred = estimateAttack(liveSnap, ally, list, index, enemy.gid);
    const action = recentAction(liveSnap, ally.gid);
    if (action?.round === liveSnap.duel.round) {
      const observed = action.kind === "pass" ? "Passed" : action.spell_name;
      return `<span>${escapeHTML(displayUnitName(ally))} · ${escapeHTML(observed)}</span>`;
    }
    const pin = partyPins.get(owner);
    const override = list.find(c => c.key === pin);
    const chosen = pin === "skip" ? null : override || inferred;
    if (chosen) selected.push(chosen);
    const options = list.map(c => {
      const source = c.preview.manual ? "Manual" : c.preview.repeat ? "Repeat" : "Card " + (c.preview.hand_index + 1);
      return `<option value="${escapeHTML(c.key)}" ${override === c ? "selected" : ""}>${escapeHTML(c.preview.spell_name)} · ${source}${c.short ? " · Pips short" : ""}</option>`;
    });
    return `<label><span>${escapeHTML(displayUnitName(ally))}</span><select data-plan="${owner}">
      <option value="">Auto · ${escapeHTML(inferred?.preview.spell_name || "Unknown")}</option>
      <option value="skip" ${pin === "skip" ? "selected" : ""}>Skip</option>
      ${options.join("")}<option value="browse">Combat DB…</option></select></label>`;
  }).join("");
  if (picker.dataset.rendered !== html) {
    picker.innerHTML = html;
    picker.dataset.rendered = html;
  }
  return selected;
}

function renderPair(ctx, card, enemy) {
  const panel = $("pair-plan");
  panel.hidden = true;
  if ($("analysis").dataset.view !== "party") return;
  if (ctx.d.phase_name !== "Planning" || !enemy || enemy.hp <= 0 || !card || ctx.caster !== ctx.player) return;
  const teammates = ctx.allies.filter(p => p !== ctx.player && p.is_player && p.hp > 0 && !p.stunned);
  if (!teammates.length || !card.pred?.targets?.some(t => t.supported)) return;
  const index = ctx.cards.findIndex(c => c.key === card.key);
  const choices = pairChoices(ctx).filter(c => c.preview.pairs.some(p => p.local_index === index));
  const selected = renderPartyPicker(teammates, choices, index, enemy);
  const results = $("pair-results");
  panel.hidden = false;
  if (!selected.length) {
    results.textContent = "No teammate attack available for this target.";
    return;
  }
  const short = selected.find(c => c.short);
  const need = missingPips(ctx.player, card);
  if (need || short) {
    results.textContent = `${need ? "You" : displayUnitName(short.ally)} · Need ${need || short.short}`;
    return;
  }

  let row;
  if (selected.length === 1) {
    const { ally, preview } = selected[0];
    const pair = preview.pairs.find(p => p.local_index === index && p.target_gid === enemy.gid);
    if (pair) {
      const actors = pair.ally_first ? [ally, ctx.player] : [ctx.player, ally];
      row = { hits: [pair.first, pair.second].map((hit, i) => ({ ...hit, caster_gid: actors[i].gid })) };
    }
  } else {
    const request = partyRows(ctx, selected);
    if (!request.rows && !request.error) {
      results.textContent = "Calculating…";
      return;
    }
    row = request.rows?.find(r => r.local_index === index && r.target_gid === enemy.gid);
  }
  if (!row) {
    results.textContent = "No shared immediate hit.";
    return;
  }
  const open = results.querySelector("[data-outcomes]")?.open;
  results.innerHTML = partyMarkup(row, enemy, card, selected);
  const details = results.querySelector("[data-outcomes]");
  if (open && details) details.open = true;
}

$("more").ontoggle = () => {
  if ($("more").open) updatePreview();
};

function renderHandForecast(card, note, normal, critical, chance, isHeal = false) {
  const inspect = $("hand-inspect");
  inspect.disabled = !card;
  const subtitle = normal && note ? `<small>${escapeHTML(note)}</small>` : "";
  inspect.innerHTML = card ? `${icon("magnifier")}<span>${escapeHTML(card.name)}${subtitle}</span>` : "";
  inspect.title = card ? [card.name, note].filter(Boolean).join(" · ") : "";
  const amount = values => values?.every(Number.isFinite) ? (isHeal ? "+" : "") + range(values) : "—";
  const odds = chance == null ? "" : ` · ${Math.round(chance * 100)}%`;
  const outcome = $("hand-outcome");
  const html = normal ? `<span>Normal${isHeal ? " heal" : ""}<b>${amount(normal)}</b></span>
    <span>Critical${odds}<b>${amount(critical)}</b></span>` : `<span class="spell-note">${escapeHTML(note)}</span>`;
  if (outcome.dataset.rendered !== html) {
    outcome.innerHTML = html;
    outcome.dataset.rendered = html;
  }
}

function syncLiveTarget(ctx, isHeal) {
  const select = $("target");
  const pool = isHeal ? ctx.allies : ctx.enemies;
  const id = isHeal ? healTargetId : selectedTargetId;
  const target = pool.find(p => beliefKey(p) === id) || pool[0];
  const html = pool.map(p => `<option value="${escapeHTML(beliefKey(p))}">${escapeHTML(displayUnitName(p))}</option>`).join("");
  if (select.dataset.rendered !== html) {
    select.innerHTML = html;
    select.dataset.rendered = html;
  }
  select.value = target ? beliefKey(target) : "";
  if (isHeal) healTargetId = select.value;
  else selectedTargetId = select.value;
  return target;
}

function renderLiveAnalysis(card, ctx, targetP, isHeal) {
  const player = ctx.caster;
  const casterName = player === ctx.player ? "You" : escapeHTML(displayUnitName(player));
  const tp = card.pred?.targets?.find(t => t.gid === targetP?.gid);
  const short = missingPips(player, card);
  const need = short ? "Need " + short : "";
  const before = card.originalTargets?.find(t => t.gid === tp?.gid);
  const projected = tp && before && forecastChanged(before, tp);
  if (tp?.supported) {
    const ot = tp.forecast?.over_time;
    const timing = ot?.ticks?.length ? `Total · ${ot.ticks.length} ticks` : "";
    const projection = projected ? "With " + card.projectedBlade : "";
    const note = [need, timing, projection].filter(Boolean).join(" · ");
    renderHandForecast(card, note, [tp.min, tp.max], [tp.crit_min, tp.crit_max], critChance(tp), isHeal);
  } else {
    const effect = card.dbInfo?.modifiers?.map(effectDescription).join(" · ");
    renderHandForecast(card, [effect || card.typeName || "No damage estimate", need].filter(Boolean).join(" · "));
  }

  if (!$("more").open) return;
  renderPair(ctx, card, isHeal ? null : targetP);

  // Spell header button.
  const thumb = card.artPath
    ? `<span class="thumb"><img src="${card.artPath}" alt=""></span>`
    : card.creatureArt
      ? `<span class="thumb synth-thumb"><img class="sc-creature" src="${escapeHTML(card.creatureArt)}" alt=""></span>`
      : `<span class="thumb synth-thumb">${schoolBadge(card.school)}</span>`;
  const famLabel = card.isUtility ? card.typeName : (FAMILY_LABEL[card.spellType] || card.typeName || "");
  const famTxt = famLabel ? ` <b>&middot;</b> ${escapeHTML(famLabel)}` : "";
  const enchant = card.enchantName
    ? ` <span class="enchantment">+ ${spellIcon(card.enchantName)}${escapeHTML(card.enchantName)}</span>`
    : "";
  $("inspect").innerHTML = `${thumb}<span><strong>${escapeHTML(card.name)}${enchant}</strong>
    <small>${schoolBadge(card.school)}${escapeHTML(card.school)} <b>&middot;</b> ${escapeHTML(formatCardCostLong(card))}${famTxt}</small></span>${icon("magnifier")}`;

  const activeModsHTML = enemyOutlook(ctx, targetP) + (() => {
    const myMods = effectMarkup(player.effects, card.school) + activeDotMarkup(player);
    const tgtMods = targetP && targetP !== player ? effectMarkup(targetP.effects, tp?.final_school || card.school) : "";
    const tgtDots = targetP && targetP !== player ? activeDotMarkup(targetP) : "";
    const globals = Array.isArray(liveSnap?.duel?.globals) ? liveSnap.duel.globals : [];
    const globalMods = globals.length ? effectMarkup(globals, card.school) : "";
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
      const hint = option && !short ? "Pin this card to preview its effect on later casts this round." : "Select a damage or healing card to see its forecast.";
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
  const stamp = f.over_time ? (isHeal ? "Total healing over time" : "Full spell damage") : (isHeal ? "Estimated heal" : "Solo damage");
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
    ${projected ? `<div class="blade-note">Preview with ${escapeHTML(card.projectedBlade)} this round</div>` : ""}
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

function dotForecastHTML(tp, badge) {
  const ot = tp.forecast?.over_time;
  if (!ot?.ticks?.length || ot.is_heal || ot.ticks.some(t => !t.forecast)) return "";
  const chance = critChance(tp);
  const row = critical => {
    const key = critical ? "crit" : "normal";
    const values = hit => [hit[key + "_min"], hit[key + "_max"]];
    const initial = ot.initial ? range(values(ot.initial.forecast)) : "—";
    const ticks = ot.ticks.map(t => values(t.forecast));
    const amounts = ticks.map(range);
    const sum = range([0, 1].map(i => ticks.reduce((total, t) => total + t[i], 0)));
    const equal = amounts.every(v => v === amounts[0]);
    const schedule = equal ? `${amounts[0]} × ${ticks.length}` : amounts.join(" + ");
    const total = critical ? range([tp.crit_min, tp.crit_max]) : range([tp.min, tp.max]);
    const title = critical ? `Crit ${Math.round(chance * 100)}%` : "Normal";
    return `<span class="dot-row${critical === (chance > .5) ? " favored" : ""}">
      <b>${title}</b><b>${initial}</b>
      <b>${schedule}<i> = ${sum}</i></b><b>${total}</b>
    </span>`;
  };
  return `<span class="dot-forecast">
    <em>${badge}</em><strong>Hit</strong><strong>DoT</strong><strong>Total</strong>
    ${row(false)}${chance > 0 ? row(true) : ""}
  </span>`;
}

function showEnemyForecast(label, tp, short) {
  const ko = tp.kill_on_hit_probability || 0;
  const badge = short ? "Pips short" : ko >= 0.999999 ? "Lethal" : ko > 0 ? "Possible KO" : "Survives";
  const chance = critChance(tp);
  const crit = chance > 0
    ? `<span class="${chance > .5 ? "likely" : ""}">Crit ${range([tp.crit_min, tp.crit_max])} · ${Math.round(chance * 100)}%</span>`
    : "";
  const timing = tp.forecast?.over_time ? " · Full duration" : "";
  label.className = "hit-label " + (badge === "Lethal" ? "lethal" : ko > 0 ? "" : "neutral");
  label.innerHTML = dotForecastHTML(tp, badge) ||
    `<span class="${chance <= .5 ? "likely" : ""}">Normal ${range([tp.min, tp.max])}</span>${crit}<em>${badge}${timing}</em>`;
  label.hidden = false;
}

function showEnemyHits(ctx, attack) {
  const last = liveSnap.last_attack;
  const executing = ctx.d.phase_name === "Execution";
  const short = attack && missingPips(ctx.caster, attack);
  const saved = liveSnap.bladed_attacks?.[ctx.caster.gid] || last;
  const current = executing && saved?.round === ctx.d.round && saved.caster_gid === ctx.caster.gid;
  for (const label of document.querySelectorAll(".hit-label")) {
    label.hidden = true;
    const enemy = ctx.enemies.find(p => beliefKey(p) === label.dataset.target);
    if (!enemy) continue;
    if (!executing && enemy.hp > 0) {
      const tp = attack?.pred?.targets?.find(t => t.gid === enemy.gid);
      if (tp?.supported) showEnemyForecast(label, tp, short);
      else label.replaceChildren();
      continue;
    }
    const hits = (liveSnap.combat_log || []).filter(ev => ev.source === "client_log" && ev.duel_id === ctx.d.duel_id &&
      ev.kind === "damage" && ev.target_gid === enemy.gid && ev.round === ctx.d.round);
    const prior = current && saved.targets.find(t => t.gid === enemy.gid);
    if (!prior && !hits.length) continue;
    label.hidden = false;
    label.className = "hit-label";
    label.innerHTML = hits.length ? hits.map(ev =>
      `<span class="${ev.caster_gid === ctx.player.gid ? "likely" : ""}">${escapeHTML(resolveTargetName(ev.caster_gid))} · ${recordedHit(ev)}</span>`
    ).join("") : `<span>Normal ${range([prior.min, prior.max])}</span><span>Crit ${range([prior.crit_min, prior.crit_max])}</span>`;
  }
}

function updatePreview() {
  if (isWaitingForLive()) return;
  const ctx = isLiveMode() ? liveContext() : null;
  const card = activeCard(ctx);
  const isHeal = card?.spellType === "healing" || card?.spellType === "heal_over_time";
  const target = ctx && syncLiveTarget(ctx, isHeal);
  for (const btn of $("spells").children) {
    btn.classList.toggle("preview", !!card && btn.dataset.card === (ctx ? card.key : card.id));
    btn.setAttribute("aria-pressed", btn.dataset.card === pinnedCardKey);
  }
  for (const el of document.querySelectorAll("[data-target]")) {
    el.setAttribute("aria-pressed", !isHeal && el.dataset.target === selectedTargetId);
  }

  if (ctx) {
    if (card) renderLiveAnalysis(card, ctx, target, isHeal);
    else {
      renderHandForecast(null, "No visible cards");
      $("pair-plan").hidden = true;
      $("inspect").textContent = "Waiting for cards";
      $("forecast").replaceChildren();
      $("results").innerHTML = enemyOutlook(ctx, target) + effectMarkup(ctx.caster.effects)
        + activeDotMarkup(ctx.caster) + effectMarkup(target?.effects) + activeDotMarkup(target);
    }
    showEnemyHits(ctx, isHeal ? null : card);
    ctx.cards.forEach((card, index) => {
      const button = $("spells").children[index];
      const face = liveCardFace(card, ctx);
      if (button.dataset.rendered !== face) {
        button.innerHTML = face;
        button.dataset.rendered = face;
      }
    });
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
  renderHandForecast(spell, r.missing ? `Need ${r.missing} more pips` : "", r.normal, r.critical);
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
  showChapter("forecast");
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
    if (ev.base_card && ev.predicted_max > 0) pred = `<small>Base card · enchant unknown</small><br>${pred}`;
    const hasDelta = ev.within_predicted === false && ev.delta_from_pred;
    const dCls = hasDelta ? "delta-warn" : (ev.within_predicted === true ? "delta-ok" : "");
    const dTxt = ev.within_predicted === true ? "In range" : (hasDelta ? `${ev.delta_from_pred > 0 ? "+" : ""}${ev.delta_from_pred}` : "&mdash;");
    const tier = ev.source === "client_log" ? "decoded" : ev.inference_applied ? "inferred" : (ev.confidence || "assumed");
    const reveal = ev.kind === "card_revealed";
    const recipients = ev.kind === "cast" ? castTargets(ev, events).map(t => t.name).join(", ") : "";
    const single = !reveal && (ev.target_gid || ev.target_name);
    const targetName = recipients || (single ? resolveTargetName(ev.target_gid, ev.target_name) : "—");
    const source = ev.caster_gid ? ` · ${escapeHTML(resolveTargetName(ev.caster_gid, ev.caster_name))}${reveal ? " revealed during execution" : ""}` : "";
    return `<tr>
      <td>${spellIcon(ev.spell_name)}<b>${escapeHTML(ev.spell_name || ev.kind)}</b> <small style="color:var(--muted)">R${ev.round}${source}</small></td>
      <td>${escapeHTML(targetName)}</td>
      <td>${ev.modifier ? escapeHTML(effectDescription(ev.modifier)) : ev.observed_amount || ev.kind === "damage" ? recordedHit(ev) : "&mdash;"}${ev.hit || ev.changes?.length ? `<br><small>${escapeHTML(hitExplanation(ev))}</small>` : ""}</td>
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
      return `<p>${escapeHTML(pName)}<br>Normal <b>${range([tp.min, tp.max])}</b> · Crit <b>${range([tp.crit_min, tp.crit_max])}</b> (${probabilityText(critChance(tp))})</p>
        ${tp.forecast?.over_time ? pulseTable(tp.forecast) : ""}`;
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

// Keep the operation and its feedback alive when the About dialog closes.
const updatePanel = document.createElement("div");
updatePanel.className = "oracle-update";

async function waitForRestart(tag, status) {
  status.textContent = "Waiting for Oracle to restart…";
  for (let attempt = 0; attempt < 45; attempt++) {
    await new Promise(resolve => setTimeout(resolve, 1000));
    try {
      const response = await fetch("/api/update/version", { cache: "no-store", signal: AbortSignal.timeout(2000) });
      if (response.ok && (await response.json()).current === tag) {
        location.reload();
        return;
      }
    } catch {
      // The listener closes briefly while Windows restarts Oracle.
    }
  }
  status.textContent = "Could not reconnect. Check the Oracle console and reopen the executable. If startup fails, close Oracle and restore the .previous backup beside it.";
  const retry = updatePanel.querySelector("button");
  retry.textContent = "Reload dashboard";
  retry.onclick = () => location.reload();
  retry.disabled = false;
}

async function loadUpdater() {
  let current;
  try {
    const response = await fetch("/api/update/version", { cache: "no-store" });
    if (!response.ok) return; // Offline arena or a non-local dashboard.
    ({ current } = await response.json());
  } catch {
    return;
  }
  updatePanel.innerHTML = `<b></b><button type="button" class="gold-button">Check for updates</button><span role="status"></span>`;
  updatePanel.querySelector("b").textContent = `Duel Oracle ${current}`;
  const button = updatePanel.querySelector("button");
  const status = updatePanel.querySelector("span");
  let offer;
  button.onclick = async () => {
    if (offer && !window.confirm(`Install Duel Oracle ${offer} from GitHub and restart now? This clears your current battle history.`)) return;
    button.disabled = true;
    status.textContent = offer ? "Downloading and verifying oracle.exe…" : "Checking GitHub for a stable release…";
    try {
      const response = await fetch(offer ? "/api/update/install" : "/api/update/check", {
        method: "POST", mode: "same-origin", headers: { "X-Oracle-Update": offer || "check" },
      });
      const result = await response.json();
      if (!response.ok) {
        status.textContent = result.error || "Update failed. Please try again.";
        offer = null;
      } else if (result.restarting) {
        return waitForRestart(result.latest, status);
      } else {
        offer = result.available ? result.latest : null;
        status.textContent = offer ? `GitHub has a new stable release, ${offer}.`
          : result.latest === current ? "You’re up to date." : `Your build is newer than the latest stable release (${result.latest}).`;
      }
    } catch {
      // The old process may have exited before the response arrived.
      if (offer) return waitForRestart(offer, status);
      status.textContent = "Could not reach Oracle. Check the console and try again.";
    }
    button.textContent = offer ? `Install ${offer} and restart` : "Check for updates";
    button.disabled = false;
  };
}

function help() {
  show("About Duel Oracle", `<div class="about">
    <img src="art/wizard101.webp" alt="Wizard101">
    <p>Read-only Wizard101 battle monitor and damage calculator. Tracks your hand, pips, hanging effects, and enemy resist automatically during a duel.</p>
    <p><b>Controls:</b> hover a card to preview the selected target, click or press 1&ndash;7 to pin a spell, press [ or ] (or click an enemy plate) to switch targets, and open <b>Battle log</b> for hit comparisons.</p>
    <p><b>Wizard101 &copy; KingsIsle Entertainment, Inc.</b> Unofficial fan tool.</p>
  </div>`);
  $("content").querySelector(".about").append(updatePanel);
  if (!updatePanel.childElementCount) loadUpdater();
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

// School vectors are additive to universal gear. Participant scalar caches
// already use percentage points, even when the gear vectors are fractions.
function personalStats(player) {
  const st = player.stats || liveSnap.player_stats || {};
  const index = POSITIONAL_SCHOOLS.indexOf(SCHOOL_IDS[player.school_id]);
  function stat(vector, universal, scalar, rating = false) {
    const value = vector?.valid && index >= 0 ? vector.values?.[index] : null;
    const convert = n => rating ? n : pctFromStat(n, st.unit_scale);
    if (!Number.isFinite(value) && !Number.isFinite(universal) && !Number.isFinite(scalar)) return "—";
    const base = convert(universal || 0);
    const total = Number.isFinite(value) ? base + convert(value) : scalar || base;
    return rating ? int(total) : percentText(total);
  }
  return [
    ["Damage", stat(st.damage_by_index, st.damage_all_pct ?? st.damage_pct, st.stat_damage)],
    ["Pierce", stat(st.pierce_by_index, st.pierce_all_pct ?? st.pierce, st.stat_pierce)],
    ["Crit rating", stat(st.crit_rating_by_index, st.crit_rating_all ?? st.crit_rating, null, true)],
    ["Resist", stat(st.resist_by_index, st.resist_all_pct ?? st.resist_pct, st.stat_resist)],
  ];
}

function renderPersonal(ctx) {
  $("personal").hidden = isWaitingForLive();
  if ($("personal").hidden) return;
  const player = ctx?.player || standaloneBattle.wizard;
  const school = ctx ? SCHOOL_IDS[player.school_id] : player.school;
  const stats = ctx ? personalStats(player) : [
    ["Damage", percentText(player.damage)], ["Pierce", percentText(player.pierce)],
    ["Accuracy", percentText(player.accuracy)],
  ];
  const button = $("personal-stats");
  button.innerHTML = `<strong>${school ? schoolBadge(school) : ""}My ${school || "wizard"} stats</strong>
    ${stats.map(([label, value]) => `<span>${label} <b>${value}</b></span>`).join("")}`;
  button.disabled = !ctx;
}

$("personal-stats").onclick = () => {
  selectedStatsGID = String(liveContext().player.gid);
  setPage("stats");
};

function setPage(page) {
  scheduleCastTip();
  activePage = ["stats", "guide"].includes(page) ? page : "arena";
  $("arena-view").hidden = activePage !== "arena";
  $("stats-page").hidden = activePage !== "stats";
  $("guide-page").hidden = activePage !== "guide";
  $("wizard-stats-btn").setAttribute("aria-pressed", activePage === "stats");
  $("guide-btn").setAttribute("aria-pressed", activePage === "guide");
  if (activePage === "stats") renderStatsPage();
  if (activePage === "guide") {
    renderGuide();
    loadGuide();
  }
  const hash = activePage === "arena" ? "" : activePage;
  if (window.location.hash.slice(1) !== hash) history.replaceState(null, "", "#" + hash);
  window.scrollTo(0, 0);
}

function renderStatsPage() {
  const body = $("stats-page-body");
  const pickerWrap = $("stats-unit-wrap");
  const picker = $("stats-unit");
  const sub = $("stats-page-sub");
  if (!body) return;

  // The last duel can outlive the equipment that was worn in it.
  const character = characterStats && {
    is_player: true,
    name: "Your Wizard",
    school_id: inferSchoolIDFromStats(characterStats),
    hp: Math.round(characterStats.current_hitpoints || 0),
    max_hp: Math.round(characterStats.base_hitpoints || characterStats.current_hitpoints || 0),
    mob_level: Math.round(characterStats.reference_level || 0),
    stats: characterStats,
  };
  const localGid = liveSnap?.local_player_gid || lastLocalGID;
  const list = partySheets(liveSnap?.duel?.participants || lastKnownParticipants, localGid, character);
  if (!list.length) {
    if (pickerWrap) pickerWrap.hidden = true;
    if (sub) sub.textContent = "Waiting for Wizard101.";
    body.innerHTML = `<div class="stats-empty">
      <strong>No wizard stats loaded yet</strong>
      <p>Start Wizard101 and log in to your wizard to read live base stats automatically.</p>
    </div>`;
    return;
  }

  const defaultUnit = list[0];
  const unitKey = p => String(p.gid || p.addr || p.name || "");
  if (!selectedStatsGID || !list.some(p => unitKey(p) === selectedStatsGID)) {
    selectedStatsGID = unitKey(defaultUnit);
  }
  const unit = list.find(p => unitKey(p) === selectedStatsGID) || defaultUnit;

  if (pickerWrap && picker) {
    pickerWrap.hidden = list.length <= 1;
    picker.innerHTML = list.map(p => {
      const role = unitRole(p, defaultUnit);
      const name = displayUnitName(p, list);
      const label = role === name ? name : `${name} (${role})`;
      return `<option value="${escapeHTML(unitKey(p))}">${escapeHTML(label)}</option>`;
    }).join("");
    picker.value = selectedStatsGID;
  }

  const st = unit.stats || {};
  const schoolName = SCHOOL_IDS[unit.school_id] || "Wizard";
  const level = unit.mob_level || Math.round(st.reference_level || 0);
  if (sub) {
    sub.textContent = isLiveMode()
      ? `Live duel · Round ${liveSnap.duel.round}`
      : (unit.stats === characterStats ? "Live character stats (out of battle)." : "Last observed in battle");
  }

  const masteryList = Object.entries(st.mastery || {}).filter(([, on]) => on).map(([s]) => s.charAt(0).toUpperCase() + s.slice(1));
  const hpHeadline = unit.max_hp && unit.max_hp >= unit.hp
    ? `${int(unit.hp)} / ${int(unit.max_hp)} HP`
    : `${int(unit.hp || unit.max_hp)} HP`;
  const hpSub = unit.stats !== characterStats && st.base_hitpoints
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
    ${statTables(st)}`;
}

function statTables(st) {
  const scale = st.unit_scale || "";
  const pct = v => Number.isFinite(v) ? percentText(pctFromStat(v, scale)) : "&mdash;";
  const scalar = v => Number.isFinite(v) ? int(v) : "&mdash;";
  const universalRows = [
    ["Universal damage", pct(st.damage_all_pct ?? st.damage_pct)],
    ["Flat damage (all)", scalar(st.damage_flat_all ?? st.damage_flat)],
    ["Universal resist", pct(st.resist_all_pct ?? st.resist_pct)],
    ["Flat resist (all)", scalar(st.resist_flat_all ?? st.resist_flat)],
    ["Universal accuracy", pct(st.accuracy_all_pct ?? st.accuracy)],
    ["Universal pierce", pct(st.pierce_all_pct ?? st.pierce)],
    ["Critical rating (all)", scalar(st.crit_rating_all ?? st.crit_rating)],
    ["Block rating (all)", scalar(st.block_rating_all ?? st.block_rating)],
    ["Outgoing healing", pct(st.heal_out_all_pct ?? st.heal_out_pct)],
    ["Incoming healing", pct(st.heal_in_all_pct ?? st.heal_in_pct)],
    Number.isFinite(st.power_pip_chance)
      ? ["Power pip chance", `${probabilityText(st.power_pip_chance)}<small>${probabilityText(st.power_pip_base)} base · ${probabilityText(st.power_pip_bonus_all)} bonus</small>`]
      : ["Power pip bonus", Number.isFinite(st.power_pip_bonus_all) ? probabilityText(st.power_pip_bonus_all) : "&mdash;"],
    ["Shadow pip rating", st.shadow_pip_rating ? trimNumber(st.shadow_pip_rating, 1) : pct(st.shadow_pip_bonus)],
    ["Stun resist", pct(st.stun_resist)],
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

  return `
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
    return `<span class="mod-chip mod-aura" ${effectAttributes(g, m.title)}>${image}<span>${escapeHTML(m.text)}</span></span>`;
  }).join("")}`;
}

function allyForecastHTML(ally, blade) {
  const forecasts = (liveSnap.ally_previews || []).filter(pr => pr.caster_gid === ally.gid);
  return forecasts.map(pr => {
    const projected = projectedAttack(blade, ally.gid, pr.hand_index, pr.repeat);
    if (!projected) return "";
    const targets = projected.targets.filter(t => t.supported !== false && duelUnits.get(t.gid)?.hp > 0);
    if (!targets.length) return "";
    const heal = ["healing", "heal_over_time"].includes(targets[0].spell_type);
    const label = pr.repeat ? "Repeat estimate · base card" : heal ? "Heal" : "Visible card";
    return `<div class="ally-estimate"><strong>${escapeHTML(pr.spell_name)}</strong> · ${label}
      <div class="blade-note">${escapeHTML(blade.name)} first · Preview</div>
      ${targets.map(t => {
        const before = pr.targets.find(base => base.gid === t.gid);
        const amount = (lo, hi) => (before && (before[lo] !== t[lo] || before[hi] !== t[hi]) ? `${range([before[lo], before[hi]])} → ` : "") + range([t[lo], t[hi]]);
        const crit = critChance(t) > 0 ? ` · Crit ${amount("crit_min", "crit_max")} (${probabilityText(critChance(t))})` : "";
        const school = before && t.final_school && before.final_school !== t.final_school ? ` · ${escapeHTML(t.final_school)}` : "";
        const accuracy = before && t.accuracy !== before.accuracy ? ` · ${percentText(t.accuracy)} accuracy` : "";
        return `<div>${escapeHTML(resolveTargetName(t.gid))} · Normal ${amount("min", "max")}${crit}${school}${accuracy}</div>`;
      }).join("")}</div>`;
  }).join("");
}

function renderAllyDetail(ctx) {
  const panel = $("ally-detail");
  const ally = ctx?.allies.find(p => p !== ctx.player && String(p.gid) === inspectedAlly);
  if (!ally) inspectedAlly = "";
  const blade = ctx?.blade;
  panel.hidden = !ally && !blade;
  if (panel.hidden) return;
  const events = ally ? (liveSnap.combat_log || []).filter(ev => ev.duel_id === lastDuelID &&
    ev.source === "client_log" && (ev.caster_gid === ally.gid || ev.target_gid === ally.gid) &&
    ["damage", "heal", "blade_applied", "effect_added", "effect_removed", "cast", "pass"].includes(ev.kind)).slice(-4).reverse() : [];
  const recipients = blade && ctx.allies.filter(p => blade.previews.some(pr => pr.caster_gid === p.gid));
  const target = recipients?.map(p => displayUnitName(p)).join(", ");
  const pickTarget = blade && !blade.team && blade.target !== "caster";
  const choices = pickTarget ? (blade.target === "enemy" ? ctx.enemies : ctx.allies).filter(p => p.hp > 0) : [];
  const html = `${blade ? `<div class="blade-plan">
    <strong>${escapeHTML(blade.name)} · This round</strong>
    ${pickTarget ? `<label>Apply to <select data-effect-target>${choices.map(p =>
      `<option value="${p.gid}" ${String(p.gid) === bladePin.recipient ? "selected" : ""}>${escapeHTML(displayUnitName(p))}</option>`).join("")}</select></label>` : ""}
    <span>${target ? `Preview → ${escapeHTML(target)}` : !pickTarget && !bladePin.recipient ? "Click a teammate to preview their cast" : "No forecast changes for this target"}</span>
    <button class="text-button" data-clear-blade>Clear preview</button></div>` : ""}
    ${ally ? `<div class="ally-summary"><div>
      <strong>${escapeHTML(displayUnitName(ally))} · ${escapeHTML(schoolName(ally.school_id))}</strong>
      <span>${int(ally.hp)} / ${int(ally.max_hp)} HP</span>
      ${lastCastHTML(ally, true)}
      ${ctx.d.phase_name === "Planning" ? '<button class="text-button" data-pair-attack>Choose attack from Combat DB</button>' : ""}
      <button class="text-button" data-ally-stats>Full stats</button>
    </div>${blade ? `<div>${allyForecastHTML(ally, blade)}</div>` : ""}
    <div>${events.map(ev => {
      const line = formatFeedEvent(ev, ctx);
      if (!line) return "";
      return `<div>R${ev.round} · ${line.text}${ev.changes?.length ? `<div class="blade-note">${escapeHTML(turnPath(ev.changes))}</div>` : ""}</div>`;
    }).join("")}</div></div>
    ${activeDotMarkup(ally, "detail")}
    ${effectMarkup(ally.effects)}` : ""}`;
  renderCastGroup(panel, html);
}

function wizardControl(unit, player) {
  if (!unit.is_player) return "";
  const owner = unit === player ? "" : String(unit.gid);
  return `data-ally="${owner}" aria-pressed="${owner === inspectedAlly}"`;
}

// Each position is the centre of a painted sigil, in percentages of the
// circle artwork, from left to right as seen by the local wizard.
const farSigils = [[10, 43], [26.5, 16], [57, 10], [83.5, 26]];
const nearSigils = [[16.5, 73], [43, 90], [73.5, 83], [90, 57]];

function circleFigure(unit, ctx, [x, y], enemy) {
  const label = displayUnitName(unit);
  const name = escapeHTML(unit === ctx.player && label !== "You" ? label + " (You)" : label);
  const control = enemy ? `data-target="${escapeHTML(beliefKey(unit))}"` : wizardControl(unit, ctx.player);
  const art = unit.is_player ? `<img src="${wizardArt(unit.school_id)}" alt="">` : portraitMarkup(unit);
  const cast = !enemy && recentAction(liveSnap, unit.gid);
  const badge = cast?.kind === "cast" ? `<span class="cast-card" ${castAttributes(cast)}>
    ${spellIcon(cast.spell_name, icon("cards"), "", false)}<span>${escapeHTML(cast.spell_name)}</span></span>` : "";
  const side = enemy ? "far" : x === 90 ? "near right" : x === 16.5 ? "near left" : "near";
  return `<button class="figure ${side} ${unit.hp <= 0 ? "defeated" : ""}"
      style="left:${x}%;top:${y}%" ${control} title="${name}" aria-label="${enemy ? "Target" : "Inspect"} ${name}">
    ${art}${badge}
    ${unit === ctx.player ? '<span class="you-label">You</span>' : ""}
  </button>`;
}

function renderTeam(ctx, enemies) {
  const { near, player } = ctx;
  const farStart = Math.min(2, farSigils.length - enemies.length);
  const far = enemies.map((unit, i) => circleFigure(unit, ctx, farSigils[farStart + i], true));
  // Keep gaps when a teammate leaves. Snapshots without distinct seats
  // still need a separate click target for each wizard.
  const slots = near.map(unit => 3 - ((unit.sub_circle ?? 0) % 4));
  const distinct = new Set(slots).size === near.length && slots.every(slot => nearSigils[slot]);
  const figures = near.map((unit, i) => {
    const slot = distinct ? slots[i] : nearSigils.length - near.length + i;
    return circleFigure(unit, ctx, nearSigils[slot], false);
  });
  renderCastGroup($("combatants"), [...far, ...figures].join(""));
  const actors = $("party-actors");
  actors.hidden = false;
  renderCastGroup(actors, near.map(unit => {
    return `<article class="team-slot ${unit.hp <= 0 ? "defeated" : ""}">
      <button class="plate teammate party-actor" ${wizardControl(unit, player)} data-unit="${escapeHTML(beliefKey(unit))}">
        ${plateHTML(unit, ctx)}
      </button>
    </article>`;
  }).join(""));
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
    case "pass":
      return { cls: "feed-cast", text: `<b>${escapeHTML(who(ev.caster_gid, ev.caster_name))}</b> passed` };
    case "cast": {
      const caster = who(ev.caster_gid, ev.caster_name);
      return {
        cls: "feed-cast",
        text: `<b>${escapeHTML(caster)}</b> cast <em>${escapeHTML(ev.spell_name || "a spell")}</em>${escapeHTML(castDestination(ev))}`,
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
    case "pips_changed":
      if (!ev.modifier) return null;
      return {
        cls: "feed-eff",
        text: `${escapeHTML(who(ev.caster_gid))} · ${escapeHTML(ev.spell_name)} → <b>${escapeHTML(who(ev.target_gid))}</b>`,
        sub: effectDescription(ev.modifier),
      };
    case "blade_applied":
      return {
        cls: "feed-eff",
        text: `${escapeHTML(who(ev.caster_gid))} · ${escapeHTML(ev.spell_name)} → <b>${escapeHTML(who(ev.target_gid))} +${int(ev.observed_amount)}%</b>`,
      };
    case "effect_added": {
      const tgt = who(ev.target_gid, ev.target_name);
      return {
        cls: "feed-eff",
        text: `${ev.caster_gid ? escapeHTML(who(ev.caster_gid)) + " · " : ""}<em>${escapeHTML(ev.spell_name || "Effect")}</em> applied to <b>${escapeHTML(tgt)}</b>`,
        sub: [ev.modifier && effectDescription(ev.modifier), turnPath(ev.changes)].filter(Boolean).join(" · "),
      };
    }
    case "effect_removed": {
      const tgt = who(ev.target_gid, ev.target_name);
      return {
        cls: "feed-eff-out",
        text: ev.modifier
          ? `${escapeHTML(who(ev.caster_gid))} · ${escapeHTML(ev.spell_name)} removed ${escapeHTML(ev.modifier.kind)} from <b>${escapeHTML(tgt)}</b>`
          : `<em>${escapeHTML(ev.spell_name || "Effect")}</em> removed on <b>${escapeHTML(tgt)}</b>`,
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
    if (["phase_change","round_change"].includes(ev.kind)) continue;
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
  // Match HP popups to this round's log when the values agree.
  const recentLog = (liveSnap?.combat_log || []).filter(ev => ev.duel_id === d.duel_id && ev.round === d.round);

  // Floating HP damage / heal deltas, ghost HP drain, and plate flash
  const nextHP = new Map();
  const nextPct = new Map();
  for (const p of d.participants || []) {
    const key = beliefKey(p);
    const hpPct = p.max_hp ? Math.max(0, Math.min(100, 100 * p.hp / p.max_hp)) : 0;
    nextHP.set(key, p.hp);
    nextPct.set(key, hpPct);

    const plateEl = document.querySelector(`.plate[data-target="${CSS.escape(key)}"], .plate[data-unit="${CSS.escape(key)}"]`);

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
  if (snap.duel && Array.isArray(snap.duel.participants) && snap.duel.participants.length > 0) {
    characterStats = null;
    if (liveSnap?.duel?.round !== snap.duel.round || snap.duel.phase_name !== "Planning") {
      resetParty();
      if (snap.duel.phase_name === "Planning") showChapter("forecast");
    }
    liveSnap = snap;
    if (lastBattle?.duel.duel_id !== snap.duel.duel_id) {
      selectedEnemy = "";
      $("guide-encounter").value = "";
    }
    lastBattle = battleRecord(lastBattle, snap);
    if (lastDuelID !== snap.duel.duel_id || lastLocalGID !== snap.local_player_gid) {
      if (lastDuelID !== snap.duel.duel_id || selectedStatsGID === String(lastLocalGID)) {
        selectedStatsGID = "";
      }
      $("more").open = false;
      selectedTargetId = healTargetId = "";
      castDetails.clear();
      castTip.hidden = true;
      inspectedAlly = "";
      resetParty();
      bladePin = null;
      pinnedCardKey = previewCardKey = null;
      duelNames.clear();
      duelUnits.clear();
      lastUnitHP.clear();
      prevUnitHPPct.clear();
    }
    lastDuelID = snap.duel.duel_id;
    lastLocalGID = snap.local_player_gid;
    for (const plan of manualPairs.values()) refreshManualPair(snap, plan);
    if (bladePin && !liveContext().blade) bladePin = null;
    lastKnownParticipants = snap.duel.participants;
    for (const p of lastKnownParticipants) {
      if (p.gid) duelUnits.set(p.gid, p);
      if (p.gid && (!duelNames.has(p.gid) || (p.name?.trim() && !isHexName(p.name)))) {
        duelNames.set(p.gid, displayUnitName(p));
      }
    }
    renderRecap(snap);
    waitingMsg = "";
    renderBattle();
    triggerLiveAnimations(snap.duel);
    if (activePage === "stats") renderStatsPage();
    if (activePage === "guide") renderGuide();
  } else if (snap.err || snap.player_stats) {
    characterStats = snap.player_stats || null;
    const wasLive = liveSnap !== null;
    liveSnap = null;
    resetParty();
    bladePin = null;
    renderRecap(snap);
    lastUnitHP.clear();
    prevUnitHPPct.clear();
    lastFeedSeq = 0;
    waitingMsg = snap.err || "Waiting for live duel";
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
    if (activePage === "guide" && wasLive) renderGuide();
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
function browseSpells(initial, pairWith) {
  openCombatDB({ show, dialog, escapeHTML, schoolBadge, schools: Object.values(SCHOOL_IDS).filter(Boolean), initial, pairWith });
}
$("combat-db").onclick = () => browseSpells();
function selectBattleTarget(id) {
  if ($("analysis").dataset.view === "recap") showChapter("forecast");
  if (isLiveMode() && liveContext().allies.some(p => beliefKey(p) === id)) {
    healTargetId = id;
    return updatePreview();
  }
  selectedTargetId = id;
  if (bladePin?.target === "enemy" && isLiveMode()) {
    const target = liveContext().enemies.find(p => beliefKey(p) === id && p.hp > 0);
    if (target) {
      bladePin.recipient = String(target.gid);
      return renderBattle();
    }
  }
  updatePreview();
}
$("target").onchange = event => selectBattleTarget(event.target.value);
function inspectAlly(owner) {
  if (owner == null) return;
  showChapter("forecast");
  if (owner && bladePin?.target === "caster") bladePin.recipient = owner;
  inspectedAlly = owner;
  renderBattle();
}
for (const id of ["party-actors", "combatants"]) {
  $(id).onclick = event => inspectAlly(event.target.closest("[data-ally]")?.dataset.ally);
}
$("ally-detail").onchange = event => {
  if (!bladePin || !event.target.matches("[data-effect-target]")) return;
  bladePin.recipient = event.target.value;
  const pool = bladePin.target === "enemy" ? liveContext().enemies : liveContext().allies;
  const unit = pool.find(p => String(p.gid) === bladePin.recipient);
  if (unit && bladePin.target === "enemy") selectedTargetId = beliefKey(unit);
  renderBattle();
};
$("ally-detail").onclick = event => {
  if (event.target.closest("[data-pair-attack]")) return chooseAllyAttack();
  if (event.target.closest("[data-clear-blade]")) {
    bladePin = null;
    renderBattle();
  } else if (event.target.closest("[data-ally-stats]")) {
    selectedStatsGID = inspectedAlly;
    setPage("stats");
  }
};
$("hand-inspect").onclick = inspectSpell;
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
$("party-picker").onchange = event => {
  const owner = event.target.dataset.plan;
  if (event.target.value === "browse") {
    event.target.value = partyPins.get(owner) || "";
    return chooseAllyAttack(owner);
  }
  if (event.target.value) partyPins.set(owner, event.target.value);
  else partyPins.delete(owner);
  updatePreview();
};
function pinCard(id) {
  if (!id) return;
  if ($("analysis").dataset.view === "recap") showChapter("forecast");
  pinnedCardKey = id;
  previewCardKey = null;
  if (isLiveMode()) {
    const { player, cards, allies, enemies, d } = liveContext();
    const index = cards.findIndex(c => c.key === id);
    const card = cards[index];
    const option = liveSnap.blade_options?.find(b => b.hand_index === index);
    const wasPinned = bladePin;
    bladePin = null;
    if (card && option && !missingPips(player, card)) {
      const others = allies.filter(a => a.is_player && a !== player && a.hp > 0);
      const target = option.target || "caster";
      const pool = (target === "enemy" ? enemies : allies).filter(p => p.hp > 0);
      const selected = pool.find(p => beliefKey(p) === selectedTargetId) || pool[0];
      const recipient = target === "caster" ? (others.length === 1 ? others[0] : null) : selected;
      bladePin = {
        template: card.raw.template_id, enchant: card.raw.enchant_id || 0, copy: card.copy,
        round: d.round, target, recipient: recipient ? String(recipient.gid) : "",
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
async function loadGuide() {
  if (guideLoading || creatureIndex.size) return;
  guideLoading = true;
  try {
    const response = await fetch("creatures.json");
    if (!response.ok) throw new Error(response.statusText);
    creatureIndex = indexCreatures((await response.json()).entries);
  } catch (error) {
    console.warn("Creature index unavailable", error);
  } finally {
    guideLoading = false;
  }
  if (activePage === "guide") renderGuide();
}

function guideSection(title, content) {
  return content ? `<section><h4 class="base-section-title">${title}</h4>${content}</section>` : "";
}

function guideRules(title, rules, fallback = "") {
  const content = rules?.length ? `<dl class="guide-rules">${rules.map(([trigger, result]) =>
    `<div><dt>${escapeHTML(trigger)}</dt><dd>${escapeHTML(result)}</dd></div>`).join("")}</dl>` : fallback;
  return guideSection(title, content);
}

function guideEffects(effects) {
  return (effects || []).map(effect => {
    const meta = effectChipMeta(effect);
    const label = effect.cloaked ? "Cloaked effect" : meta.title || meta.text;
    return `<div class="guide-effect" ${effectAttributes(effect, label)}>${icon(meta.icon || "spark")}${escapeHTML(label)}</div>`;
  }).join("");
}

function guideHistory(battle, enemy) {
  const rows = [];
  for (const ev of battle.events.slice().reverse()) {
    if (enemy && ev.caster_gid !== enemy.gid && ev.target_gid !== enemy.gid) continue;
    if (["round_change", "phase_change", "card_revealed"].includes(ev.kind)) continue;
    const line = formatFeedEvent(ev, { player: battle.local });
    if (!line) continue;
    rows.push(`<div><span>R${int(ev.round)}</span><div>${line.text}${line.sub ? `<small>${escapeHTML(line.sub)}</small>` : ""}</div></div>`);
    if (rows.length === 24) break;
  }
  return guideSection("Recent battle events", rows.length
    ? `<div class="guide-history">${rows.join("")}</div>` : "No events recorded yet.");
}

function guideSpells(names) {
  return names?.length ? `<div class="guide-spells">${names.map(name =>
    `<span>${spellIcon(name)}${escapeHTML(name)}</span>`).join("")}</div>` : "";
}

function guideLink(url, label) {
  return `<a href="${escapeHTML(url)}" target="_blank" rel="noopener noreferrer">${escapeHTML(label)}</a>`;
}

function guideReferences(encounter, entry) {
  const sources = new Set(encounter?.sources || []);
  if (entry?.profile.source) sources.add(entry.profile.source);
  const links = [...sources].map(url => guideLink(url, new URL(url).hostname.replace(/^www\./, "")));
  if (entry?.name && !entry.unit?.is_player && !entry.unknownName) {
    const title = encodeURIComponent(entry.name.replaceAll(" ", "_"));
    const wiki = "https://wiki.wizard101central.com/wiki/Creature:" + title;
    if (!sources.has(wiki)) links.push(guideLink(wiki, "Wiki · drops & more"));
  }
  if (entry?.profile.slug) {
    links.push(guideLink("https://wizard101.hivearchy.com/creatures/" + entry.profile.slug, "Hivearchy Wiki · adapted data"));
    links.push(guideLink("https://creativecommons.org/licenses/by-sa/4.0/", "CC BY-SA 4.0"));
  }
  return links.length ? `<footer class="guide-links">${links.join("")}</footer>` : "";
}

function guideEnemy(entry, battle, encounter) {
  const { unit, profile, name } = entry;
  const current = battle?.duel.participants.includes(unit);
  const level = unit?.mob_level || unit?.stats?.reference_level || profile.level;
  const school = profile.school || SCHOOL_IDS[unit?.school_id];
  const info = [unit?.is_boss ? "Boss" : unit?.is_minion ? "Minion" : "", school, level && `Level ${level}`,
    unit?.stunned && "Stunned", unit?.untargetable && "Untargetable"].filter(Boolean);
  const hp = unit?.max_hp ? `${int(unit.hp)} / ${int(unit.max_hp)} HP` : profile.hp ? `${int(profile.hp)} HP · Guide` : "";
  const subtitle = [info.join(" · "), hp, profile.place || encounter?.place].filter(Boolean);
  const personal = guideRules("Enemy cheats · Reference", profile.rules, encounter?.rules
    ? "See the shared mechanics below." : "No verified cheat entry for this enemy yet.");
  const heading = unit?.name && !isHexName(unit.name) ? displayUnitName(unit, [...battle.enemies.values()]) : name;
  let html = `<header class="guide-heading"><h3>${escapeHTML(heading)}</h3>
    ${subtitle.map(line => `<p>${escapeHTML(line)}</p>`).join("")}</header>
    ${personal}${guideRules("Battle-wide cheats · Reference", encounter?.rules)}${guideReferences(encounter, entry)}`;
  if (unit) {
    const state = current && liveSnap ? "Current effects" : "Last observed effects";
    const pips = unit.pips ? `<div class="pips">${pipMarkup(unit.pips, unit.archmastery)}</div>` : "";
    const dots = (unit.active_dots || []).map(dot =>
      `<p>${escapeHTML(dot.name)} · ${int(dot.next_tick_damage)} next · ${int(dot.total_remaining)} ${dot.is_heal ? "healing" : "damage"} remaining</p>`).join("");
    html += guideSection(state, pips + (guideEffects(unit.effects) || "No effects observed.") + dots);
    const casts = battle.events.filter(ev => ev.kind === "cast" && ev.caster_gid === unit.gid && ev.spell_name);
    html += guideSection("Observed casts", guideSpells([...new Set(casts.map(ev => ev.spell_name))]) || "No casts recorded yet.");
  }
  html += guideSection("Reference deck", guideSpells(profile.spells));
  if (unit) {
    const stats = unit.stats;
    const decoded = stats && (stats.damage_by_index?.valid || stats.resist_by_index?.valid || stats.reference_level ||
      stats.resist_all_pct || stats.damage_all_pct || stats.power_pip_chance != null);
    html += decoded ? statTables(stats) : guideSection("Combat stats", "Detailed stats unavailable for this enemy.");
    const belief = findBelief(battle, unit);
    const estimates = [];
    for (const [school, values] of Object.entries(belief?.schools || {})) {
      if (values.resist?.constrained) estimates.push([school + " resist", formatCandidateRanges(values.resist) + "%"]);
      if (values.flat_resist?.constrained) estimates.push([school + " flat resist", formatCandidateRanges(values.flat_resist)]);
    }
    if (belief?.block?.constrained) estimates.push(["Block", formatCandidateRanges(belief.block)]);
    html += guideRules("Inferred from hits", estimates) + guideHistory(battle, unit);
  }
  return html;
}

// Planning timers generate frequent snapshots. Preserve focus, text selections
// and the user's place in long entries when the visible content is identical.
const guideMarkup = new WeakMap();
function updateGuidePanel(panel, html) {
  if (guideMarkup.get(panel) === html) return;
  panel.innerHTML = html;
  guideMarkup.set(panel, html);
}

function renderGuide() {
  const picker = $("guide-encounter");
  const preset = encounters.find(item => item.title === picker.value);
  const battle = preset ? null : lastBattle;
  picker.options[0].textContent = liveSnap || !lastBattle ? "Current battle" : "Last battle";
  const entries = preset ? preset.enemies.map(profile => ({
    key: String(profile.id), name: profile.name, profile: enemyProfile({ template_id: profile.id }, creatureIndex),
  })) : [...(battle?.enemies.values() || [])].map(unit => {
    const profile = unit.is_player ? {} : enemyProfile(unit, creatureIndex);
    const name = unit.name && !isHexName(unit.name) ? unit.name : profile.name;
    return { unit, profile, name, key: guideKey(unit) };
  });
  const encounter = preset || entries.find(entry => entry.profile.encounter)?.profile.encounter;
  const selected = entries.find(entry => entry.key === selectedEnemy);
  const duel = battle?.duel;
  $("guide-sub").textContent = duel
    ? [liveSnap ? "Live" : "Last observed", "Round " + duel.round, duel.phase_name, duel.is_raid && "Raid", duel.is_pvp && "PvP"].filter(Boolean).join(" · ")
    : preset ? "Encounter reference" : "Join a duel or select an encounter to browse its mechanics.";
  const roster = $("guide-roster");
  const body = $("guide-body");
  if (!duel && !preset) {
    updateGuidePanel(roster, "");
    updateGuidePanel(body, `<div class="stats-empty"><strong>No battle loaded</strong><p>Choose an encounter above to look up boss cheats before a fight.</p></div>`);
    return;
  }
  const nav = `<button data-guide="" aria-pressed="${!selected}">${icon("sword")}Battle overview</button>` +
    entries.map(({ unit, profile, name, key }) => {
      const label = unit?.name && !isHexName(unit.name) ? displayUnitName(unit, [...battle.enemies.values()]) : name || displayUnitName(unit);
      const status = unit && !duel.participants.includes(unit) ? "Last seen" : unit?.stunned ? "Stunned" : "";
      const hp = unit?.max_hp ? `${int(unit.hp)} / ${int(unit.max_hp)} HP` : "";
      const details = [status, SCHOOL_IDS[unit?.school_id] || profile.school, hp].filter(Boolean);
      return `<button data-guide="${escapeHTML(key)}" aria-pressed="${key === selectedEnemy}">
        <span class="guide-face">${unit ? portraitMarkup(unit) : profile.school ? schoolBadge(profile.school.split(" / ")[0]) : icon("sword")}</span>
        <span>${escapeHTML(label)}<small>${escapeHTML(details.join(" · "))}</small></span>
      </button>`;
    }).join("");
  const focused = roster.contains(document.activeElement) && document.activeElement.dataset.guide;
  if (guideMarkup.get(roster) !== nav) {
    updateGuidePanel(roster, nav);
    if (typeof focused === "string") [...roster.children].find(b => b.dataset.guide === focused)?.focus({ preventScroll: true });
  }
  if (selected) {
    updateGuidePanel(body, guideEnemy({ ...selected, unknownName: !selected.name, name: selected.name || displayUnitName(selected.unit) }, battle, encounter));
    return;
  }
  const title = encounter?.title || entries.find(entry => entry.unit.is_boss)?.name || "Battle overview";
  const party = duel?.participants.filter(p => p.team_id === battle.team).map(p => displayUnitName(p)) || [];
  const rules = entries.filter(({ profile }) => profile.rules?.length).map(entry =>
    guideRules(escapeHTML(entry.name || "Enemy") + " · Cheats", entry.profile.rules) +
    (entry.profile.slug && !entry.profile.encounter ? guideReferences(null, entry) : "")
  ).join("");
  updateGuidePanel(body, `<header class="guide-heading"><h3>${escapeHTML(title)}</h3>
    <p>${escapeHTML(encounter?.place || entries.find(e => e.profile.place)?.profile.place || "")}</p>
    ${party.length ? `<p>Party · ${escapeHTML(party.join(", "))}</p>` : ""}</header>
    ${guideRules("Battle-wide cheats · Reference", encounter?.rules, "No shared rules documented for this lineup.")}
    ${rules}${guideReferences(encounter)}
    ${duel ? guideSection("Global effects", guideEffects(duel.globals) || "No active global observed.") + guideHistory(battle) : ""}`);
}

for (const entry of encounters) $("guide-encounter").add(new Option(entry.title, entry.title));
$("guide-encounter").onchange = () => {
  selectedEnemy = "";
  renderGuide();
};
$("guide-roster").onclick = event => {
  const button = event.target.closest("[data-guide]");
  if (!button) return;
  selectedEnemy = button.dataset.guide;
  renderGuide();
};
$("guide-btn").onclick = () => setPage(activePage === "guide" ? "arena" : "guide");
$("guide-back").onclick = () => setPage("arena");

$("wizard-stats-btn").onclick = () => setPage(activePage === "stats" ? "arena" : "stats");
$("back-to-arena").onclick = () => setPage("arena");
$("stats-unit").onchange = event => { selectedStatsGID = event.target.value; renderStatsPage(); };
window.addEventListener("hashchange", () => setPage(window.location.hash.slice(1)));
$("inspect").onclick = inspectSpell;
$("formula").onclick = explain;
$("close").onclick = () => dialog.close();
dialog.onclick = event => {
  if (event.target !== dialog) return;
  const box = dialog.getBoundingClientRect();
  if (event.clientX < box.left || event.clientX > box.right || event.clientY < box.top || event.clientY > box.bottom) dialog.close();
};
document.addEventListener("keydown", event => {
  if (activePage !== "arena" || dialog.open || event.altKey || event.ctrlKey || event.metaKey || event.target.matches("select, input")) return;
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
      selectBattleTarget(sel.value);
    }
  }
});

renderBattle();
setPage(activePage);
hydrateStandaloneSpells();
startLiveStream();
