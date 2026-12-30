const prismSchools = {
  2343174: "Fire", 72777: "Ice", 83375795: "Storm", 2448141: "Myth",
  2330892: "Life", 78318724: "Death", 1027491821: "Balance",
};

function words(raw) {
  return String(raw || "").replace(/^k(?=[A-Z])/, "").replace(/([a-z])([A-Z])/g, "$1 $2").replaceAll("_", " ");
}

export function effectDescription(effect) {
  const type = effect.type;
  const school = effect.damage_school === "All" ? "Universal" : effect.damage_school;
  const param = effect.param || 0;
  const signed = (param > 0 ? "+" : "") + param;
  if (type === "kModifyIncomingDamageType" || type === "kModifyOutgoingDamageType") {
    return (school || "Any") + " → " + (prismSchools[param] || "unknown school") + " prism";
  }
  if (type === "kInvalidSpellEffect" || !type) {
    return [words(effect.class || "Conditional effect"), "unresolved", param > 0 && ("parameter " + param)].filter(Boolean).join(" · ");
  }
  const stat = {
    kModifyIncomingDamage: "incoming damage", kModifyOutgoingDamage: "outgoing damage",
    kModifyCardOutgoingDamage: "blade strength", kModifyCardIncomingDamage: "ward strength",
    kModifyPowerPipChance: "power pip chance", kModifyAccuracy: "accuracy",
  }[type];
  if (stat) return [signed + "%", school, stat].filter(Boolean).join(" ");
  if (type === "kModifyCardDamage") return signed + " base damage";
  const label = [words(type), school, param || "", effect.param_per_round && (effect.param_per_round + " per round")];
  if (type === "kStealHealth" && effect.heal_modifier) label.push(Math.round(effect.heal_modifier * 100) + "% returned");
  return label.filter(Boolean).join(" · ");
}

function spellCost(cost) {
  if (!cost) return "Cost unknown";
  const parts = Object.entries(cost.school_pips || {}).map(([key, value]) => value + " " + key);
  if (cost.x_pip) parts.unshift("X pips");
  else if (cost.regular_pips || !parts.length) parts.unshift(cost.regular_pips + (cost.regular_pips === 1 ? " pip" : " pips"));
  return parts.join(" + ");
}

export function openCombatDB({ show, dialog, escapeHTML, schoolBadge, schools, initial, pairWith }) {
  const pageSize = 24;
  show("Combat DB", `<div class="catalog">
    <div class="catalog-filters">
      <input type="search" aria-label="Search spells" placeholder="Search all spells" autocomplete="off">
      <select aria-label="Filter by school"><option value="">All schools</option>
        ${schools.map(s => `<option>${escapeHTML(s)}</option>`).join("")}
      </select>
    </div>
    <div class="catalog-pages">
      <button data-prev disabled>Previous</button><span role="status"></span><button data-next disabled>Next</button>
    </div>
    <div class="catalog-grid">
      <div class="catalog-list" aria-label="Spell results"></div>
      <section class="catalog-detail" aria-label="Selected spell"></section>
    </div>
  </div>`, true);
  const root = dialog.querySelector(".catalog");
  const query = root.querySelector("input");
  const school = root.querySelector("select");
  const prev = root.querySelector("[data-prev]");
  const next = root.querySelector("[data-next]");
  const count = root.querySelector('[role="status"]');
  const list = root.querySelector(".catalog-list");
  const detail = root.querySelector(".catalog-detail");
  let offset = 0;
  let timer, searchRequest, detailRequest;

  function effectsMarkup(effects) {
    if (!effects?.length) return "";
    return `<ul>${effects.map(effect => {
      const extra = [words(effect.target), effect.num_rounds && (effect.num_rounds + " rounds")].filter(Boolean);
      return `<li>${escapeHTML(effectDescription(effect))}
        <small>${escapeHTML(extra.join(" · "))}</small>${effectsMarkup(effect.effects)}</li>`;
    }).join("")}</ul>`;
  }

  function links(ids) {
    return ids.map(id => `<button class="catalog-link" data-id="${escapeHTML(id)}">${escapeHTML(id)}</button>`).join("");
  }

  function artwork(summary) {
    return summary?.icon_url
      ? `<img class="catalog-icon" src="${escapeHTML(summary.icon_url)}" data-school="${escapeHTML(summary.school || "")}" alt="">`
      : schoolBadge(summary?.school);
  }

  function detailMarkup({ spell, summary, tier, fusion, forecast_input: input }) {
    const stats = [spell.school, spell.secondary_school, spell.type_name, spellCost(spell.cost), spell.accuracy && spell.accuracy + "% accuracy"];
    const damage = spell.damage?.direct;
    const rolls = (spell.damage?.per_pip || []).map(({ pips, min, max }) =>
      `<li>${pips} pip${pips === 1 ? "" : "s"} · ${min === max ? min : min + "–" + max}</li>`
    ).join("");
    const tiers = [...(spell.previous_spell_ids || []), ...(spell.next_tier_spell_ids || [])];
    const recipes = (fusion?.definitions || []).map(def => {
      const ingredients = [def.primary_ingredient, def.secondary_ingredient].filter(Boolean);
      const parts = ingredients.map(i => i.spell_template || i.adjective || i.candidate_spell_ids?.join(" / ")).filter(Boolean);
      return `<p>${escapeHTML(parts.join(" + ") || def.debug_name || def.id)}</p>`;
    }).join("");
    const usedIn = fusion?.used_in || [];
    return `<div class="catalog-heading">${artwork(summary)}<div><h3>${escapeHTML(spell.name)}</h3>
      <p>${escapeHTML(stats.filter(Boolean).join(" · "))}</p></div></div>
      ${damage ? `<p><b>Base</b> ${damage.min}${damage.max !== damage.min ? "–" + damage.max : ""} ${escapeHTML(damage.school || "")}</p>` : ""}
      ${rolls ? "<h3>Damage by pip count</h3><ul>" + rolls + "</ul>" : ""}
      ${spell.effects?.length ? "<h3>Effects</h3>" + effectsMarkup(spell.effects) : "<p>No decoded effects</p>"}
      ${tier?.number || tiers.length ? `<h3>Tier ${tier?.number || ""} ${escapeHTML(tier?.variant || "")}</h3>${links(tiers)}` : ""}
      ${recipes || usedIn.length ? `<h3>Fusions</h3>${recipes}${usedIn.length ? `<p>Used in ${escapeHTML(usedIn.join(", "))}</p>` : ""}` : ""}
      ${input ? `<p>Forecast · ${input.supported ? escapeHTML(words(input.type)) : "Unavailable"}</p>` : ""}
      <small>${escapeHTML([...(spell.collections || []), ...(spell.flags || [])].join(" · "))}</small>`;
  }

  async function selectSpell(id) {
    detailRequest?.abort();
    detailRequest = new AbortController();
    const { signal } = detailRequest;
    detail.textContent = "Loading spell…";
    list.querySelectorAll("button").forEach(btn => btn.setAttribute("aria-pressed", btn.dataset.id === id));
    try {
      const res = await fetch("/api/spells/" + encodeURIComponent(id), { signal });
      if (!res.ok) throw new Error("Spell details unavailable.");
      const data = await res.json();
      if (signal.aborted) return;
      detail.innerHTML = detailMarkup(data);
      if (pairWith) {
        const button = document.createElement("button");
        button.className = "catalog-link";
        button.textContent = `Preview ${data.summary.name} for ${pairWith.name}`;
        button.onclick = async () => {
          button.disabled = true;
          try {
            await pairWith.choose(data.summary, signal);
            if (!signal.aborted) dialog.close();
          } catch (error) {
            button.textContent = error.message;
            button.disabled = false;
          }
        };
        detail.prepend(button);
      }
      detail.scrollTop = 0;
    } catch (error) {
      if (!signal.aborted) detail.textContent = "Spell details unavailable.";
    }
  }

  function search(start, delay = 0, selected = "") {
    clearTimeout(timer);
    searchRequest?.abort();
    detailRequest?.abort();
    offset = start;
    prev.disabled = next.disabled = true;
    count.textContent = "Searching…";
    list.replaceChildren();
    detail.replaceChildren();
    searchRequest = new AbortController();
    const { signal } = searchRequest;
    timer = setTimeout(async () => {
      const params = new URLSearchParams({ q: query.value.trim(), school: school.value, offset, limit: pageSize });
      try {
        const res = await fetch("/api/spells?" + params, { signal });
        if (res.status === 503) {
          count.textContent = "Database offline";
          detail.textContent = "For a custom Wizard101 installation, set WIZARD101_ROOT_WAD to the full path of Root.wad and restart.";
          return;
        }
        if (!res.ok) throw new Error("Search failed");
        const { total, results } = await res.json();
        if (signal.aborted) return;
        const end = offset + results.length;
        prev.disabled = offset === 0;
        next.disabled = end >= total;
        count.textContent = total ? `${offset + 1}–${end} of ${total.toLocaleString()}` : "No matching spells";
        list.innerHTML = results.map(sp => `<button data-id="${escapeHTML(sp.id)}">
          ${artwork(sp)}<span>${escapeHTML(sp.name)}<small>${escapeHTML([sp.school, sp.type_name, spellCost(sp.cost)].filter(Boolean).join(" · "))}</small></span>
        </button>`).join("");
        list.scrollTop = 0;
        if (selected || results.length) selectSpell(selected || results[0].id);
      } catch (error) {
        if (!signal.aborted) count.textContent = "Search unavailable";
      }
    }, delay);
  }

  root.onclick = event => {
    const button = event.target.closest("[data-id]");
    if (button) selectSpell(button.dataset.id);
  };
  prev.onclick = () => search(offset - pageSize);
  next.onclick = () => search(offset + pageSize);
  query.oninput = () => search(0, 160);
  school.onchange = () => search(0);
  dialog.addEventListener("close", () => {
    clearTimeout(timer);
    searchRequest?.abort();
    detailRequest?.abort();
  }, { once: true });
  query.value = initial?.name || "";
  query.focus();
  search(0, 0, initial?.id);
}
