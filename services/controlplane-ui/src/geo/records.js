import { clearAuth, loadAuth } from "../auth.ts";
import { client } from "../lib/api.ts";
import "./style.css";

const root = document.querySelector("#geo-app");
root.innerHTML = `
  <div class="records-page">
    <header class="records-header">
      <div class="brand"><span class="brand-mark">◈</span><span>GEO-ZONE<small>GEOGRAPHIC WORKSPACE</small></span></div>
      <a class="records-back" href="/geo">← Back to editor</a>
    </header>
    <main class="records-main">
      <p class="records-kicker">MICROZONE REGISTRY</p>
      <h1>All saved microzones.</h1>
      <p class="records-lede">Browse every boundary currently stored in PostgreSQL. Search by name, description, or stable ID when the registry grows.</p>
      <form id="records-search-form" class="records-toolbar">
        <label class="records-search">Search the registry<input id="records-search" type="search" placeholder="Name, description, or ID" autocomplete="off"></label>
        <button class="primary" type="submit">Search</button>
        <button id="records-clear" class="secondary" type="button">Clear</button>
        <button id="records-refresh" class="secondary" type="button">Refresh ↻</button>
      </form>
      <div class="records-meta"><span id="records-count">Loading records…</span><span id="records-status" class="records-status" role="status" aria-live="polite"></span></div>
      <div class="records-table-wrap"><table class="records-table"><thead><tr><th scope="col">Microzone</th><th scope="col">ID</th><th scope="col">Description</th><th scope="col">Area</th><th scope="col">Updated</th></tr></thead><tbody id="records-list"><tr><td class="records-empty" colspan="5">Loading records…</td></tr></tbody></table></div>
      <div class="records-pagination"><button id="records-previous" class="secondary" type="button">← Previous</button><span id="records-page" class="records-count"></span><button id="records-next" class="secondary" type="button">Next →</button></div>
    </main>
  </div>`;

const $ = (selector) => document.querySelector(selector);
const pageSize = 25;
let page = 0;
let total = 0;
let zones = [];

function formatArea(value) {
  return Number.isFinite(Number(value)) ? `${Math.round(Number(value)).toLocaleString()} m²` : "—";
}

function formatDate(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "—" : date.toLocaleString();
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
    return response.json();
  });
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
    cell.colSpan = 5;
    cell.textContent = $("#records-search").value.trim() ? "No microzones match this search." : "No saved microzones yet.";
    row.append(cell);
    list.append(row);
    return;
  }
  for (const zone of zones) {
    const row = document.createElement("tr");
    const name = document.createElement("td");
    const title = document.createElement("strong");
    title.textContent = zone.name || "Unnamed microzone";
    const open = document.createElement("a");
    open.className = "records-open";
    open.href = `/geo?zone=${encodeURIComponent(zone.id)}`;
    open.textContent = "Open in editor ↗";
    name.append(title, open);
    const id = document.createElement("td");
    id.className = "record-id";
    id.textContent = zone.id || "—";
    const description = document.createElement("td");
    description.textContent = zone.description || "—";
    const area = document.createElement("td");
    area.className = "record-number";
    area.textContent = formatArea(zone.area_sq_m);
    const updated = document.createElement("td");
    updated.textContent = formatDate(zone.updated_at);
    row.append(name, id, description, area, updated);
    list.append(row);
  }
}

async function loadPage(nextPage = page) {
  page = Math.max(0, nextPage);
  const term = $("#records-search").value.trim();
  $("#records-status").textContent = "Loading…";
  try {
    const params = new URLSearchParams({ limit: String(pageSize), offset: String(page * pageSize) });
    if (term) params.set("q", term);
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

$("#records-search-form").addEventListener("submit", (event) => { event.preventDefault(); void loadPage(0); });
$("#records-clear").addEventListener("click", () => { $("#records-search").value = ""; void loadPage(0); });
$("#records-refresh").addEventListener("click", () => { void loadPage(page); });
$("#records-previous").addEventListener("click", () => { void loadPage(page - 1); });
$("#records-next").addEventListener("click", () => { void loadPage(page + 1); });

try {
  await client.getSession();
  await loadPage(0);
} catch {
  clearAuth();
  window.location.href = `/geo/login?next=${encodeURIComponent(window.location.pathname)}`;
}
