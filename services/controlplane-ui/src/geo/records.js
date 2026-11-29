import { clearAuth, loadAuth } from "../auth.ts";
import { client } from "../lib/api.ts";
import "./style.css";
import "./records.css";

const root = document.querySelector("#geo-app");
root.innerHTML = `
  <div class="records-page">
    <header class="records-header">
      <div class="brand"><span class="brand-mark">◈</span><span>GEO-ZONE<small>GEOGRAPHIC WORKSPACE</small></span></div>
      <a class="records-back" href="/geo">← Back to editor</a>
    </header>
    <main class="records-main">
      <div class="records-card">
        <div class="records-card__header">
          <div>
            <p class="records-kicker">MICROZONE REGISTRY</p>
            <h1>Saved microzones</h1>
          </div>
          <button id="records-refresh" class="records-refresh" type="button">Refresh <span aria-hidden="true">↻</span></button>
        </div>
        <form id="records-search-form" class="records-toolbar" role="search">
          <label class="records-search" for="records-search">Search by name or zone ID</label>
          <div class="records-search__controls">
            <input id="records-search" type="search" placeholder="Search microzones" autocomplete="off">
            <button class="primary" type="submit">Search</button>
          </div>
        </form>
        <div class="records-meta"><span id="records-count">Loading records…</span><span id="records-status" class="records-status" role="status" aria-live="polite"></span></div>
        <div class="records-table-wrap">
          <table class="records-table">
            <thead><tr><th scope="col" class="record-select-heading"><span class="sr-only">Select</span></th><th scope="col">Name</th><th scope="col">Zone ID</th><th scope="col" class="record-number">Area</th><th scope="col">Updated</th><th scope="col" class="record-actions-heading"><span class="sr-only">Actions</span></th></tr></thead>
            <tbody id="records-list"><tr><td class="records-empty" colspan="6">Loading records…</td></tr></tbody>
          </table>
        </div>
        <div class="records-pagination">
          <span id="records-page" class="records-page-count"></span>
          <div class="records-page-controls" aria-label="Pagination">
            <button id="records-previous" type="button" aria-label="Previous page">←</button>
            <button id="records-next" type="button" aria-label="Next page">→</button>
          </div>
        </div>
      </div>
    </main>
    <div id="zone-details" class="records-dialog" hidden>
      <div class="records-dialog__backdrop" data-close-details></div>
      <section class="records-dialog__panel" role="dialog" aria-modal="true" aria-labelledby="zone-details-title">
        <button id="zone-details-close" class="records-dialog__close" type="button" aria-label="Close details">×</button>
        <p class="records-kicker">MICROZONE DETAILS</p>
        <h2 id="zone-details-title">Microzone</h2>
        <dl class="records-details">
          <div><dt>Zone ID</dt><dd id="zone-details-id"></dd></div>
          <div><dt>Revision</dt><dd id="zone-details-revision"></dd></div>
          <div><dt>Area</dt><dd id="zone-details-area"></dd></div>
          <div><dt>Perimeter</dt><dd id="zone-details-perimeter"></dd></div>
          <div><dt>Updated</dt><dd id="zone-details-updated"></dd></div>
        </dl>
        <p id="zone-details-description" class="records-details__description"></p>
        <div class="records-dialog__actions"><a id="zone-details-editor" class="primary" href="/geo">Open in editor ↗</a><button id="zone-details-dismiss" class="secondary" type="button">Close</button></div>
      </section>
    </div>
  </div>`;

const $ = (selector) => document.querySelector(selector);
const pageSize = 20;
let page = 0;
let total = 0;
let zones = [];
let activeTerm = "";
let previouslyFocused = null;
let selectedZoneID = null;
let openActions = null;

function formatArea(value) {
  return Number.isFinite(Number(value)) ? `${Math.round(Number(value)).toLocaleString()} m²` : "—";
}

function formatDate(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "—" : date.toLocaleString();
}

function formatLength(value) {
  return Number.isFinite(Number(value)) ? `${Math.round(Number(value)).toLocaleString()} m` : "—";
}

function request(path, options = {}, retryAuth = true) {
  const auth = loadAuth();
  const headers = new Headers(options.headers || {});
  if (auth?.accessToken) headers.set("Authorization", `Bearer ${auth.accessToken}`);
  return fetch(`/api/v1/geo/${path}`, { ...options, headers }).then(async (response) => {
    if (response.status === 401 && retryAuth && auth?.refreshToken) {
      try {
        await client.refresh();
        return request(path, options, false);
      } catch {
        // Let the normal login redirect below handle the expired session.
      }
    }
    if (response.status === 401) {
      clearAuth();
      window.location.href = `/geo/login?next=${encodeURIComponent(window.location.pathname)}`;
      throw new Error("Authentication required.");
    }
    if (!response.ok) throw new Error(`Request failed (${response.status})`);
    if (response.status === 204) return null;
    return response.json();
  });
}

function closeActions(restoreFocus = false) {
  if (!openActions) return;
  const trigger = openActions.button;
  openActions.menu.hidden = true;
  trigger.setAttribute("aria-expanded", "false");
  openActions = null;
  if (restoreFocus) trigger.focus();
}

function selectZone(id) {
  selectedZoneID = id;
  for (const row of document.querySelectorAll("#records-list tr[data-zone-id]")) {
    const selected = row.dataset.zoneId === id;
    row.classList.toggle("is-selected", selected);
    const input = row.querySelector('input[type="radio"]');
    if (input) input.checked = selected;
  }
}

async function deleteZone(zone) {
  closeActions();
  if (!window.confirm(`Delete “${zone.name || "Unnamed microzone"}”? This permanently removes only zone ${zone.id} and cannot be undone.`)) return;
  $("#records-status").textContent = `Deleting ${zone.name || "microzone"}…`;
  try {
    await request(`zones/${encodeURIComponent(zone.id)}`, { method: "DELETE" });
    if (zones.length === 1 && page > 0) page -= 1;
    selectedZoneID = null;
    await loadPage(page);
    $("#records-status").textContent = `${zone.name || "Microzone"} deleted.`;
  } catch (error) {
    $("#records-status").textContent = error instanceof Error ? error.message : "Could not delete the microzone.";
  }
}

function render() {
  const list = $("#records-list");
  list.replaceChildren();
  $("#records-count").textContent = total === 0 ? "No saved microzones" : `Showing ${page * pageSize + 1}–${Math.min((page + 1) * pageSize, total)} of ${total.toLocaleString()} microzones`;
  $("#records-page").textContent = total === 0 ? "" : `Page ${page + 1} of ${Math.ceil(total / pageSize)}`;
  $("#records-previous").disabled = page === 0;
  $("#records-next").disabled = (page + 1) * pageSize >= total;
  if (!zones.length) {
    const row = document.createElement("tr");
    const cell = document.createElement("td");
    cell.className = "records-empty";
    cell.colSpan = 6;
    cell.textContent = activeTerm ? "No microzones match this search." : "No saved microzones yet.";
    row.append(cell);
    list.append(row);
    return;
  }
  for (const zone of zones) {
    const row = document.createElement("tr");
    row.dataset.zoneId = zone.id;
    row.classList.toggle("is-selected", selectedZoneID === zone.id);
    const selection = document.createElement("td");
    selection.className = "record-select";
    const radio = document.createElement("input");
    radio.type = "radio";
    radio.name = "zone-selection";
    radio.checked = selectedZoneID === zone.id;
    radio.setAttribute("aria-label", `Select ${zone.name || "unnamed microzone"}`);
    radio.addEventListener("change", () => selectZone(zone.id));
    selection.append(radio);
    const name = document.createElement("td");
    const title = document.createElement("button");
    title.type = "button";
    title.className = "record-open-details";
    title.textContent = zone.name || "Unnamed microzone";
    title.addEventListener("click", () => openDetails(zone));
    name.append(title);
    const id = document.createElement("td");
    id.className = "record-id";
    id.textContent = zone.id || "—";
    const area = document.createElement("td");
    area.className = "record-number";
    area.textContent = formatArea(zone.area_sq_m);
    const updated = document.createElement("td");
    updated.textContent = formatDate(zone.updated_at);
    const actions = document.createElement("td");
    actions.className = "record-actions";
    const actionsButton = document.createElement("button");
    actionsButton.type = "button";
    actionsButton.className = "record-actions__trigger";
    actionsButton.setAttribute("aria-label", `Actions for ${zone.name || "unnamed microzone"}`);
    actionsButton.setAttribute("aria-haspopup", "menu");
    actionsButton.setAttribute("aria-expanded", "false");
    actionsButton.textContent = "⋯";
    const menu = document.createElement("div");
    menu.className = "record-actions__menu";
    menu.setAttribute("role", "menu");
    menu.hidden = true;
    const deleteButton = document.createElement("button");
    deleteButton.type = "button";
    deleteButton.className = "record-actions__delete";
    deleteButton.setAttribute("role", "menuitem");
    deleteButton.textContent = "Delete microzone";
    deleteButton.addEventListener("click", () => { void deleteZone(zone); });
    menu.append(deleteButton);
    actionsButton.addEventListener("click", () => {
      const opening = menu.hidden;
      closeActions();
      selectZone(zone.id);
      if (opening) {
        menu.hidden = false;
        actionsButton.setAttribute("aria-expanded", "true");
        openActions = { button: actionsButton, menu };
        deleteButton.focus();
      }
    });
    actions.append(actionsButton, menu);
    row.append(selection, name, id, area, updated, actions);
    list.append(row);
  }
}

function openDetails(zone) {
  previouslyFocused = document.activeElement;
  $("#zone-details-title").textContent = zone.name || "Unnamed microzone";
  $("#zone-details-id").textContent = zone.id || "—";
  $("#zone-details-revision").textContent = zone.revision == null ? "—" : String(zone.revision);
  $("#zone-details-area").textContent = formatArea(zone.area_sq_m);
  $("#zone-details-perimeter").textContent = formatLength(zone.perimeter_m);
  $("#zone-details-updated").textContent = formatDate(zone.updated_at);
  $("#zone-details-description").textContent = zone.description || "No description provided.";
  $("#zone-details-editor").href = `/geo?zone=${encodeURIComponent(zone.id)}`;
  $("#zone-details").hidden = false;
  $("#zone-details-close").focus();
}

function closeDetails() {
  $("#zone-details").hidden = true;
  if (previouslyFocused instanceof HTMLElement) previouslyFocused.focus();
}

async function loadPage(nextPage = page) {
  page = Math.max(0, nextPage);
  closeActions();
  selectedZoneID = null;
  $("#records-status").textContent = "Loading…";
  try {
    const params = new URLSearchParams({ limit: String(pageSize), offset: String(page * pageSize) });
    if (activeTerm) params.set("q", activeTerm);
    const result = await request(`zones/search?${params.toString()}`);
    zones = Array.isArray(result.zones) ? result.zones : [];
    total = Number.isFinite(Number(result.total)) ? Number(result.total) : zones.length;
    $("#records-status").textContent = "";
    render();
  } catch (error) {
    zones = [];
    total = 0;
    render();
    $("#records-status").textContent = error instanceof Error ? error.message : "Could not load records.";
  }
}

$("#records-search-form").addEventListener("submit", (event) => {
  event.preventDefault();
  activeTerm = $("#records-search").value.trim();
  $("#records-search").value = "";
  void loadPage(0);
});
$("#records-refresh").addEventListener("click", () => {
  activeTerm = "";
  $("#records-search").value = "";
  void loadPage(0);
});
$("#records-previous").addEventListener("click", () => { void loadPage(page - 1); });
$("#records-next").addEventListener("click", () => { void loadPage(page + 1); });
$("#zone-details-close").addEventListener("click", closeDetails);
$("#zone-details-dismiss").addEventListener("click", closeDetails);
$("[data-close-details]").addEventListener("click", closeDetails);
document.addEventListener("keydown", (event) => {
  const dialog = $("#zone-details");
  if (dialog.hidden && event.key === "Escape") {
    closeActions(true);
    return;
  }
  if (dialog.hidden) return;
  if (event.key === "Escape") {
    closeDetails();
    return;
  }
  if (event.key !== "Tab") return;
  const focusable = [...dialog.querySelectorAll("button:not([disabled]), a[href]")];
  if (!focusable.length) return;
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
});
document.addEventListener("click", (event) => {
  if (!openActions || openActions.button.contains(event.target) || openActions.menu.contains(event.target)) return;
  closeActions();
});

try {
  await client.getSession();
  await loadPage(0);
} catch {
  clearAuth();
  window.location.href = `/geo/login?next=${encodeURIComponent(window.location.pathname)}`;
}
