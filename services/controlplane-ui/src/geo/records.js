import * as maplibregl from "maplibre-gl";
import workerUrl from "maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url";
import { loadAuth } from "../auth.ts";
import { client } from "../lib/api.ts";
import { redirectIfGeoSessionExpired, returnToGeoSignIn } from "./session.js";
import { createOfflineBasemapStyle, updateOfflineGrid } from "./basemap.js";
import { featureCollectionBounds, formatCenterCoordinates as formatMapCenterCoordinates, registryMapDefaultCenter, zoneCenterCoordinates, zoneFeatureCollection } from "./records-map.js";
import "maplibre-gl/dist/maplibre-gl.css";
import "./style.css";
import "./records.css";

maplibregl.setWorkerUrl(workerUrl);

const root = document.querySelector("#geo-app");
root.innerHTML = `
  <div class="records-page">
    <header class="records-header">
      <div class="brand"><span class="brand-mark">◈</span><span>GEO-ZONE<small>GEOGRAPHIC WORKSPACE</small></span></div>
      <nav class="records-header__links" aria-label="Geo workspace">
        <a class="records-back" href="/geo/snapshots">Snapshots</a>
        <a class="records-back" href="/geo">← Editor</a>
      </nav>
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
        <div class="records-tabs" role="tablist" aria-label="Registry view">
          <button id="records-list-tab" type="button" role="tab" aria-selected="true" aria-controls="records-list-panel">List</button>
          <button id="records-map-tab" type="button" role="tab" aria-selected="false" aria-controls="records-map-panel" tabindex="-1">Map</button>
        </div>
        <div id="records-list-panel" role="tabpanel" aria-labelledby="records-list-tab">
          <form id="records-search-form" class="records-toolbar" role="search">
          <label class="records-search" for="records-search">Search by name or zone ID</label>
          <div class="records-search__controls">
            <input id="records-search" type="search" placeholder="Search microzones" autocomplete="off">
            <button class="primary" type="submit">Search</button>
          </div>
          <div id="records-bulk-actions" class="records-bulk-actions">
            <button id="records-bulk-actions-trigger" class="records-bulk-actions__trigger" type="button" aria-haspopup="menu" aria-expanded="false" aria-label="Actions">Actions</button>
            <div id="records-bulk-menu" class="records-bulk-actions__menu" role="menu" hidden>
              <button id="records-bulk-delete" class="records-bulk-actions__delete" type="button" role="menuitem">Delete selected</button>
            </div>
          </div>
          </form>
          <div class="records-meta"><span id="records-count">Loading records…</span><span id="records-status" class="records-status" role="status" aria-live="polite"></span></div>
          <div class="records-table-wrap">
          <table class="records-table registry-table" role="table" aria-label="Saved microzones">
            <thead role="rowgroup"><tr role="row"><th scope="col" role="columnheader" class="record-select-heading"><input id="records-select-all" type="checkbox" aria-label="Select all visible microzones"><label class="record-field-label" for="records-select-all">Select all</label></th><th scope="col" role="columnheader">Name</th><th scope="col" role="columnheader">Type</th><th scope="col" role="columnheader">Access scope</th><th scope="col" role="columnheader">Center (lat, long)</th><th scope="col" role="columnheader">Zone ID</th><th scope="col" role="columnheader" class="record-number">Area (sq ft)</th><th scope="col" role="columnheader">Updated</th></tr></thead>
            <tbody id="records-list" role="rowgroup"><tr role="row"><td class="records-empty" role="cell" colspan="8">Loading records…</td></tr></tbody>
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
        <div id="records-map-panel" class="records-map-panel" role="tabpanel" aria-labelledby="records-map-tab" hidden>
          <div class="records-map-meta"><span id="records-map-count">Open the map to load all microzones.</span><span id="records-map-status" role="status" aria-live="polite"></span></div>
          <div id="records-map" aria-label="Map of all saved microzones"></div>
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
          <div><dt>Zone type</dt><dd id="zone-details-type"></dd></div>
          <div><dt>Access scope</dt><dd id="zone-details-access-scope"></dd></div>
          <div><dt>Revision</dt><dd id="zone-details-revision"></dd></div>
          <div><dt>Area (sq ft)</dt><dd id="zone-details-area"></dd></div>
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
const savedView = window.history.state?.geoRegistry;
let page = Number.isSafeInteger(savedView?.page) && savedView.page >= 0 ? savedView.page : 0;
let total = 0;
let zones = [];
let activeTerm = typeof savedView?.term === "string" ? savedView.term : "";
let previouslyFocused = null;
let selectedZoneIDs = new Set();
let openActions = null;
let activeView = "list";
let allZones = null;
let registryMap = null;
let registryMapReady = null;
let selectedMapZoneID = null;
let mapPopup = null;
let listRead = 0;

function rememberRegistry() {
  window.history.replaceState({ ...window.history.state, geoRegistry: { page, term: activeTerm, view: activeView } }, "");
}

function recordField(label, text, className) {
  const cell = document.createElement("td");
  if (className) cell.className = className;
  const heading = document.createElement("span");
  heading.className = "record-field-label";
  heading.setAttribute("aria-hidden", "true");
  heading.textContent = label;
  const value = document.createElement("span");
  value.className = "record-field-value";
  value.textContent = text;
  cell.append(heading, value);
  return cell;
}

function formatArea(value) {
  if (value === null || value === undefined || value === "") return "—";
  const squareFeet = Number(value) * 10.763910416709722;
  return Number.isFinite(squareFeet) ? `${Math.round(squareFeet).toLocaleString()} sq ft` : "—";
}

function formatCenter(zone) {
  const center = zoneCenterCoordinates(zone);
  return center ? `${center[1].toFixed(6)}, ${center[0].toFixed(6)}` : "—";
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
      } catch (error) { if (error?.status !== 401) throw error; }
    }
    if (response.status === 401) {
      returnToGeoSignIn();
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

function updateSelectionUI() {
  const selectedCount = selectedZoneIDs.size;
  const bulkTrigger = $("#records-bulk-actions-trigger");
  const bulkDelete = $("#records-bulk-delete");
  const selectAll = $("#records-select-all");
  bulkTrigger.textContent = "Actions";
  bulkTrigger.setAttribute("aria-label", selectedCount ? `Actions for ${selectedCount} selected microzones` : "Actions");
  bulkDelete.disabled = selectedCount === 0;
  selectAll.checked = zones.length > 0 && zones.every((zone) => selectedZoneIDs.has(zone.id));
  selectAll.indeterminate = selectedCount > 0 && !selectAll.checked;
  for (const row of document.querySelectorAll("#records-list tr[data-zone-id]")) {
    const selected = selectedZoneIDs.has(row.dataset.zoneId);
    row.classList.toggle("is-selected", selected);
    const input = row.querySelector('input[type="checkbox"]');
    if (input) input.checked = selected;
  }
}

function setZoneSelected(id, selected) {
  if (selected) selectedZoneIDs.add(id);
  else selectedZoneIDs.delete(id);
  updateSelectionUI();
}

function toggleAllZones(selected) {
  for (const zone of zones) {
    if (selected) selectedZoneIDs.add(zone.id);
    else selectedZoneIDs.delete(zone.id);
  }
  updateSelectionUI();
}

async function deleteSelectedZones() {
  closeActions();
  const selectedZones = zones.filter((zone) => selectedZoneIDs.has(zone.id));
  if (!selectedZones.length) return;
  const count = selectedZones.length;
  if (!window.confirm(`Delete ${count} selected microzones? This permanently removes them and cannot be undone.`)) return;
  $("#records-status").textContent = `Deleting ${count} microzones…`;
  const results = await Promise.allSettled(selectedZones.map((zone) => request(`zones/${encodeURIComponent(zone.id)}`, { method: "DELETE" })));
  const failed = results.filter((result) => result.status === "rejected").length;
  const deleted = count - failed;
  allZones = null;
  selectedZoneIDs.clear();
  if (deleted === zones.length && page > 0) page -= 1;
  await loadPage(page);
  $("#records-status").textContent = failed
    ? `${deleted} microzones deleted; ${failed} could not be deleted.`
    : `${deleted} microzones deleted.`;
}

function registryMapStyle() {
  const configured = import.meta.env.VITE_MAP_STYLE?.trim();
  return configured === "offline"
    ? createOfflineBasemapStyle(registryMapDefaultCenter)
    : (configured || "https://tiles.openfreemap.org/styles/bright");
}

function ensureRegistryMap() {
  if (registryMapReady) return registryMapReady;
  const offline = import.meta.env.VITE_MAP_STYLE?.trim() === "offline";
  registryMap = new maplibregl.Map({
    container: "records-map",
    style: registryMapStyle(),
    center: registryMapDefaultCenter,
    zoom: 11,
  });
  registryMap.addControl(new maplibregl.NavigationControl(), "bottom-right");
  registryMap.addControl(new maplibregl.AttributionControl({ customAttribution: offline ? "Offline coordinate map" : undefined }), "bottom-left");
  if (offline) registryMap.on("moveend", () => updateOfflineGrid(registryMap));
  registryMap.on("error", () => {
    $("#records-map-status").textContent = "The basemap could not load. Check the configured map style or tile source.";
  });
  registryMapReady = new Promise((resolve) => registryMap.once("load", resolve));
  return registryMapReady;
}

function showZonePopup(feature, clickCoordinates) {
  const properties = feature.properties || {};
  const longitude = properties.centerLongitude === null || properties.centerLongitude === "" ? NaN : Number(properties.centerLongitude);
  const latitude = properties.centerLatitude === null || properties.centerLatitude === "" ? NaN : Number(properties.centerLatitude);
  const popupCoordinates = Number.isFinite(longitude) && Number.isFinite(latitude) ? [longitude, latitude] : clickCoordinates;
  const content = document.createElement("div");
  content.className = "records-map-popup";
  const name = document.createElement("strong");
  name.textContent = properties.name || "Unnamed microzone";
  const zoneType = properties.zoneType || "residential";
  const scope = document.createElement("span");
  scope.textContent = zoneType;
  const coordinates = document.createElement("span");
  coordinates.textContent = formatMapCenterCoordinates(properties);
  content.append(name, scope, coordinates);
  mapPopup?.remove();
  mapPopup = new maplibregl.Popup({ offset: 10 }).setLngLat(popupCoordinates).setDOMContent(content).addTo(registryMap);
  mapPopup.on("close", () => {
    if (selectedMapZoneID != null) registryMap.setFeatureState({ source: "registry-zones", id: selectedMapZoneID }, { selected: false });
    selectedMapZoneID = null;
  });
}

async function renderRegistryMap(zoneData) {
  await ensureRegistryMap();
  mapPopup?.remove();
  mapPopup = null;
  selectedMapZoneID = null;
  const collection = zoneFeatureCollection(zoneData);
  const source = registryMap.getSource("registry-zones");
  if (source) {
    source.setData(collection);
  } else {
    registryMap.addSource("registry-zones", { type: "geojson", data: collection });
    registryMap.addLayer({
      id: "registry-zone-fill",
      type: "fill",
      source: "registry-zones",
      paint: {
        "fill-color": "#0b6f6b",
        "fill-opacity": ["case", ["boolean", ["feature-state", "selected"], false], 0.42, 0.22],
      },
    });
    registryMap.addLayer({
      id: "registry-zone-outline",
      type: "line",
      source: "registry-zones",
      paint: {
        "line-color": ["case", ["boolean", ["feature-state", "selected"], false], "#c35222", "#0b6f6b"],
        "line-width": ["case", ["boolean", ["feature-state", "selected"], false], 3, 1.5],
      },
    });
    registryMap.on("mouseenter", "registry-zone-fill", () => { registryMap.getCanvas().style.cursor = "pointer"; });
    registryMap.on("mouseleave", "registry-zone-fill", () => { registryMap.getCanvas().style.cursor = ""; });
    registryMap.on("click", "registry-zone-fill", (event) => {
      const feature = event.features?.[0];
      if (!feature) return;
      if (selectedMapZoneID != null) registryMap.setFeatureState({ source: "registry-zones", id: selectedMapZoneID }, { selected: false });
      selectedMapZoneID = feature.id;
      registryMap.setFeatureState({ source: "registry-zones", id: selectedMapZoneID }, { selected: true });
      showZonePopup(feature, [event.lngLat.lng, event.lngLat.lat]);
    });
  }
  const bounds = featureCollectionBounds(collection);
  requestAnimationFrame(() => {
    registryMap.resize();
    if (bounds) registryMap.fitBounds(bounds, { padding: 56, maxZoom: 16, duration: 0 });
  });
}

async function loadMapZones(force = false) {
  $("#records-map-status").textContent = "Loading…";
  try {
    if (force || !allZones) {
      const result = await request("zones");
      allZones = Array.isArray(result) ? result : [];
    }
    $("#records-map-count").textContent = allZones.length === 1 ? "1 saved microzone" : `${allZones.length.toLocaleString()} saved microzones`;
    await renderRegistryMap(allZones);
    $("#records-map-status").textContent = allZones.length ? "Select a boundary for its center coordinates." : "No saved microzones to display.";
  } catch (error) {
    $("#records-map-status").textContent = error instanceof Error ? error.message : "Could not load the map view.";
  }
}

function switchRegistryView(view, focus = false) {
  activeView = view;
  rememberRegistry();
  const listSelected = view === "list";
  $("#records-list-tab").setAttribute("aria-selected", String(listSelected));
  $("#records-list-tab").tabIndex = listSelected ? 0 : -1;
  $("#records-map-tab").setAttribute("aria-selected", String(!listSelected));
  $("#records-map-tab").tabIndex = listSelected ? -1 : 0;
  $("#records-list-panel").hidden = !listSelected;
  $("#records-map-panel").hidden = listSelected;
  const selectedTab = listSelected ? $("#records-list-tab") : $("#records-map-tab");
  if (focus) selectedTab.focus();
  if (!listSelected) void loadMapZones();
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
    row.setAttribute("role", "row");
    cell.setAttribute("role", "cell");
    cell.colSpan = 8;
    cell.textContent = activeTerm ? "No microzones match this search." : "No saved microzones yet.";
    row.append(cell);
    list.append(row);
    return;
  }
  for (const zone of zones) {
    const row = document.createElement("tr");
    row.setAttribute("role", "row");
    row.dataset.zoneId = zone.id;
    const selection = document.createElement("td");
    selection.className = "record-select";
    const checkbox = document.createElement("input");
    checkbox.type = "checkbox";
    checkbox.checked = selectedZoneIDs.has(zone.id);
    checkbox.setAttribute("aria-label", `Select ${zone.name || "unnamed microzone"}`);
    checkbox.addEventListener("change", () => setZoneSelected(zone.id, checkbox.checked));
    selection.append(checkbox);
    const name = document.createElement("td");
    name.className = "record-name";
    const title = document.createElement("button");
    title.type = "button";
    title.className = "record-open-details";
    title.textContent = zone.name || "Unnamed microzone";
    title.addEventListener("click", () => openDetails(zone));
    name.append(title);
    const type = recordField("Type", zone.zone_type || "residential");
    const accessScope = recordField("Access scope", zone.access_scope === "platform_shared" ? "Platform-shared" : "Operator-only");
    const center = recordField("Center (lat, long)", formatCenter(zone), "record-coordinate");
    const id = recordField("Zone ID", zone.id || "—", "record-id");
    const area = recordField("Area", formatArea(zone.area_sq_m), "record-number");
    const updated = recordField("Updated", formatDate(zone.updated_at));
    row.append(selection, name, type, accessScope, center, id, area, updated);
    for (const cell of row.cells) cell.setAttribute("role", "cell");
    list.append(row);
  }
  updateSelectionUI();
}

function openDetails(zone) {
  previouslyFocused = document.activeElement;
  $("#zone-details-title").textContent = zone.name || "Unnamed microzone";
  $("#zone-details-id").textContent = zone.id || "—";
  $("#zone-details-type").textContent = zone.zone_type || "residential";
  $("#zone-details-access-scope").textContent = zone.access_scope === "platform_shared" ? "Platform-shared" : "Operator-only";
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
  const read = ++listRead;
  page = Math.max(0, nextPage);
  rememberRegistry();
  closeActions();
  selectedZoneIDs.clear();
  updateSelectionUI();
  $("#records-status").textContent = "Loading…";
  try {
    const params = new URLSearchParams({ limit: String(pageSize), offset: String(page * pageSize) });
    if (activeTerm) params.set("q", activeTerm);
    const result = await request(`zones/search?${params.toString()}`);
    if (read !== listRead) return;
    zones = Array.isArray(result.zones) ? result.zones : [];
    total = Number.isFinite(Number(result.total)) ? Number(result.total) : zones.length;
    const lastPage = Math.max(0, Math.ceil(total / pageSize) - 1);
    if (page > lastPage) return loadPage(lastPage);
    $("#records-status").textContent = "";
    render();
  } catch (error) {
    if (read !== listRead) return;
    zones = [];
    total = 0;
    render();
    $("#records-status").textContent = error instanceof Error ? error.message : "Could not load records.";
  }
}

$("#records-select-all").addEventListener("change", (event) => toggleAllZones(event.target.checked));
$("#records-bulk-actions-trigger").addEventListener("click", () => {
  const button = $("#records-bulk-actions-trigger");
  const menu = $("#records-bulk-menu");
  const opening = menu.hidden;
  closeActions();
  if (opening) {
    menu.hidden = false;
    button.setAttribute("aria-expanded", "true");
    openActions = { button, menu };
    $("#records-bulk-delete").focus();
  }
});
$("#records-bulk-delete").addEventListener("click", () => { void deleteSelectedZones(); });

$("#records-search-form").addEventListener("submit", (event) => {
  event.preventDefault();
  activeTerm = $("#records-search").value.trim();
  $("#records-search").value = "";
  void loadPage(0);
});
$("#records-refresh").addEventListener("click", () => {
  if (activeView === "map") {
    void loadMapZones(true);
    return;
  }
  activeTerm = "";
  $("#records-search").value = "";
  void loadPage(0);
});
window.addEventListener("pageshow", event => {
  if (!event.persisted) return;
  allZones = undefined;
  $("#records-search").value = activeTerm;
  if (activeView === "map") void loadMapZones(true);
  else void loadPage();
});
$("#records-list-tab").addEventListener("click", () => switchRegistryView("list"));
$("#records-map-tab").addEventListener("click", () => switchRegistryView("map"));
for (const tab of [$("#records-list-tab"), $("#records-map-tab")]) {
  tab.addEventListener("keydown", (event) => {
    if (!["ArrowLeft", "ArrowRight"].includes(event.key)) return;
    event.preventDefault();
    switchRegistryView(activeView === "list" ? "map" : "list", true);
  });
}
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
  $("#records-search").value = activeTerm;
  if (savedView?.view === "map") switchRegistryView("map");
  await loadPage();
} catch (error) {
  if (!redirectIfGeoSessionExpired(error)) {
    $("#records-count").textContent = "Microzone registry unavailable";
    $("#records-status").textContent = "Could not check the session. Try Refresh.";
    $(".records-empty").textContent = "";
  }
}
