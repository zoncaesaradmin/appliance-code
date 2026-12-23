import { loadAuth } from "../auth.ts";
import { client } from "../lib/api.ts";
import { redirectIfGeoSessionExpired, returnToGeoSignIn } from "./session.js";
import "./style.css";
import "./records.css";
import "./snapshots.css";

const root = document.querySelector("#geo-app");
root.innerHTML = `
  <div class="records-page">
    <header class="records-header">
      <div class="brand"><span class="brand-mark">◈</span><span>GEO-ZONE<small>GEOGRAPHIC WORKSPACE</small></span></div>
      <nav class="records-header__links" aria-label="Geo workspace">
        <a class="records-back" href="/geo/zones">Registry</a>
        <a class="records-back" href="/geo">← Editor</a>
      </nav>
    </header>
    <main class="records-main">
      <div class="records-card">
        <div class="records-card__header">
          <div>
            <p class="records-kicker">ZONE SNAPSHOTS</p>
            <h1>Snapshots</h1>
          </div>
          <div class="snapshots-actions">
            <button id="snapshots-refresh" class="records-refresh" type="button">Refresh <span aria-hidden="true">↻</span></button>
            <button id="snapshots-create" class="primary" type="button" hidden>Create snapshot</button>
          </div>
        </div>
        <p class="snapshots-lede">A snapshot is a saved copy of your Geo zones. Open a row’s actions to load or delete that copy.</p>
        <div class="records-meta"><span id="snapshots-count">Loading snapshots…</span><span id="snapshots-status" class="records-status" role="status" aria-live="polite"></span></div>
        <div class="records-table-wrap">
          <table class="records-table snapshots-table">
            <thead>
              <tr>
                <th scope="col">Taken</th>
                <th scope="col" class="record-number">Zones</th>
                <th scope="col" class="record-number">Size</th>
                <th scope="col">Snapshot ID</th>
                <th scope="col" class="snapshots-row-actions"><span class="sr-only">Actions</span></th>
              </tr>
            </thead>
            <tbody id="snapshots-list"><tr><td class="records-empty" colspan="5">Loading snapshots…</td></tr></tbody>
          </table>
        </div>
      </div>
    </main>
  </div>`;

const $ = (selector) => document.querySelector(selector);
let canWrite = false;
let working = false;
let selected;
let actionMenu;
let listedSnapshots = [];
let listedPrefix = "";
let listRequest = 0;

root.insertAdjacentHTML("beforeend", `
  <dialog id="snapshot-load-dialog" class="snapshot-load-dialog" aria-labelledby="snapshot-load-title" aria-describedby="snapshot-load-description">
    <form id="snapshot-load-form">
      <h2 id="snapshot-load-title">Load this snapshot?</h2>
      <p id="snapshot-load-details"></p>
      <p id="snapshot-load-description">This replaces the Geo zones owned by your operator account. Zones added since this snapshot will be removed.</p>
      <p id="snapshot-load-error" role="alert" hidden></p>
      <div class="snapshots-actions">
        <button id="snapshot-load-cancel" type="button" class="records-refresh">Cancel</button>
        <button id="snapshot-load-confirm" type="submit" class="primary">Load snapshot</button>
      </div>
    </form>
  </dialog>`);
const loadDialog = $("#snapshot-load-dialog");

class SnapshotRequestError extends Error {
  constructor(status) {
    super(`Request failed (${status})`);
    this.status = status;
  }
}

function formatDate(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "—" : date.toLocaleString();
}

function formatZoneCount(count) {
  const value = Number(count);
  return `${value.toLocaleString()} ${value === 1 ? "zone" : "zones"}`;
}

function formatBytes(bytes) {
  if (!Number.isFinite(bytes) || bytes < 1024) return `${bytes || 0} B`;
  const units = ["KB", "MB", "GB"];
  let value = bytes / 1024;
  let unit = units[0];
  for (let index = 1; index < units.length && value >= 1024; index += 1) {
    value /= 1024;
    unit = units[index];
  }
  return `${value.toFixed(value >= 10 ? 0 : 1)} ${unit}`;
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
    if (!response.ok) throw new SnapshotRequestError(response.status);
    return response.status === 204 ? undefined : response.json();
  });
}

function storageMessage(error, fallback) {
  return error.status === 503
    ? "Snapshot storage is unavailable."
    : `${fallback}: ${error.message}`;
}

function renderSnapshots(snapshots, prefix) {
  listedSnapshots = snapshots;
  listedPrefix = prefix;
  const body = $("#snapshots-list");
  body.replaceChildren();
  const place = prefix ? ` under ${prefix}` : "";
  $("#snapshots-count").textContent = snapshots.length === 1
    ? `1 snapshot${place}`
    : `${snapshots.length.toLocaleString()} snapshots${place}`;
  if (!snapshots.length) {
    const row = document.createElement("tr");
    const cell = document.createElement("td");
    cell.className = "records-empty";
    cell.colSpan = 5;
    cell.textContent = "No snapshots have been created yet.";
    row.append(cell);
    body.append(row);
    return;
  }
  snapshots.forEach((snapshot, index) => {
    const row = document.createElement("tr");
    if (index === 0) row.className = "snapshots-row--latest";
    const taken = document.createElement("td");
    taken.textContent = formatDate(snapshot.exportedAt);
    if (index === 0) {
      const current = document.createElement("span");
      current.className = "snapshots-latest";
      current.textContent = "Latest";
      taken.append(current);
    }
    const zones = document.createElement("td");
    zones.className = "record-number";
    zones.textContent = Number(snapshot.zoneCount || 0).toLocaleString();
    const size = document.createElement("td");
    size.className = "record-number";
    size.textContent = formatBytes(snapshot.compressedBytes);
    const id = document.createElement("td");
    id.className = "record-id";
    id.textContent = snapshot.snapshotId || "—";
    const actions = document.createElement("td");
    actions.className = "snapshots-row-actions";
    if (canWrite && snapshot.snapshotId) actions.append(snapshotActions(snapshot));
    row.append(taken, zones, size, id, actions);
    body.append(row);
  });
}

function snapshotActions(snapshot) {
  const actions = document.createElement("details");
  actions.className = "snapshot-actions-menu";
  actions.setAttribute("name", "snapshot-actions");
  const trigger = document.createElement("summary");
  trigger.textContent = "⋯";
  trigger.setAttribute("aria-label", `Actions for snapshot ${snapshot.snapshotId}`);
  actions.append(trigger, snapshotAction("Load", snapshot, actions));
  if (snapshot.operatorAccountId) actions.append(snapshotAction("Delete", snapshot, actions));
  return actions;
}

function snapshotAction(label, snapshot, actions) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = label === "Delete" ? "records-refresh snapshot-delete-action" : "records-refresh";
  button.textContent = label;
  button.setAttribute("aria-label", `${label} snapshot ${snapshot.snapshotId}`);
  button.addEventListener("click", () => {
    const deleting = label === "Delete";
    selected = { snapshot, deleting };
    actionMenu = actions;
    $("#snapshot-load-title").textContent = `${label} this snapshot?`;
    $("#snapshot-load-details").textContent = `${formatDate(snapshot.exportedAt)} · ${formatZoneCount(snapshot.zoneCount)} · ${snapshot.snapshotId}`;
    $("#snapshot-load-description").textContent = deleting
      ? "This permanently deletes the saved copy. Your live Geo zones will stay in the registry."
      : "This replaces the Geo zones owned by your operator account. Zones added since this snapshot will be removed.";
    const confirm = $("#snapshot-load-confirm");
    confirm.textContent = `${label} snapshot`;
    confirm.classList.toggle("snapshot-delete-confirm", deleting);
    $("#snapshot-load-error").hidden = true;
    loadDialog.showModal();
    $("#snapshot-load-cancel").focus();
  });
  return button;
}

function snapshotActionMessage(error, deleting) {
  switch (error.status) {
    case 403: return `You need Geo write access to ${deleting ? "delete" : "load"} a snapshot.`;
    case 404: return "This snapshot is no longer available.";
    case 409: return deleting ? "Another snapshot operation is in progress. Try again." : "Another Geo update is in progress. Try again.";
    case 422: return "This snapshot’s zones cannot be restored for your operator account.";
    case 503: return deleting ? "Snapshot storage is unavailable." : "The snapshot load could not be confirmed. Check the registry before trying again.";
    default: return deleting ? "The snapshot could not be deleted. Try again." : "The snapshot load could not be confirmed. Check the registry before trying again.";
  }
}

loadDialog.addEventListener("cancel", event => { if (working) event.preventDefault(); });
loadDialog.addEventListener("close", () => {
  if (actionMenu) {
    actionMenu.open = false;
    (actionMenu.isConnected ? actionMenu.querySelector("summary") : $("#snapshots-refresh")).focus();
  }
  selected = undefined;
  actionMenu = undefined;
});
$("#snapshot-load-cancel").addEventListener("click", () => loadDialog.close());
$("#snapshot-load-form").addEventListener("submit", async event => {
  event.preventDefault();
  if (!selected || working) return;
  const { snapshot, deleting } = selected;
  const path = `snapshots/${encodeURIComponent(snapshot.snapshotId)}`;
  working = true;
  const cancel = $("#snapshot-load-cancel");
  const confirm = $("#snapshot-load-confirm");
  const error = $("#snapshot-load-error");
  cancel.disabled = true;
  confirm.disabled = true;
  confirm.textContent = deleting ? "Deleting…" : "Loading…";
  error.hidden = true;
  try {
    if (deleting) {
      await request(path, { method: "DELETE" });
      listRequest += 1;
      renderSnapshots(listedSnapshots.filter(item => item.snapshotId !== snapshot.snapshotId), listedPrefix);
      $("#snapshots-status").textContent = `Deleted snapshot from ${formatDate(snapshot.exportedAt)}.`;
    } else {
      const result = await request(`${path}/load`, { method: "POST" });
      $("#snapshots-status").textContent = `Loaded ${formatZoneCount(result.zoneCount)} from ${formatDate(snapshot.exportedAt)}.`;
    }
    loadDialog.close();
  } catch (failure) {
    error.textContent = snapshotActionMessage(failure, deleting);
    error.hidden = false;
  } finally {
    working = false;
    cancel.disabled = false;
    confirm.disabled = false;
    confirm.textContent = deleting ? "Delete snapshot" : "Load snapshot";
    if (loadDialog.open) confirm.focus();
  }
});

function showListError(message) {
  $("#snapshots-count").textContent = "Snapshots unavailable";
  const body = $("#snapshots-list");
  body.replaceChildren();
  const row = document.createElement("tr");
  const cell = document.createElement("td");
  cell.className = "records-empty";
  cell.colSpan = 5;
  cell.textContent = message;
  row.append(cell);
  body.append(row);
}

async function refreshSnapshots() {
  const requestID = ++listRequest;
  $("#snapshots-status").textContent = "";
  try {
    const result = await request("snapshots");
    if (requestID !== listRequest) return;
    const snapshots = Array.isArray(result.snapshots) ? result.snapshots : [];
    renderSnapshots(snapshots, result.prefix || "");
  } catch (error) {
    if (requestID !== listRequest) return;
    const message = storageMessage(error, "Could not load snapshots");
    showListError(message);
    $("#snapshots-status").textContent = message;
  }
}

async function createSnapshot() {
  const button = $("#snapshots-create");
  button.disabled = true;
  $("#snapshots-status").textContent = "Creating snapshot…";
  try {
    await request("snapshots/export", { method: "POST" });
    await refreshSnapshots();
  } catch (error) {
    $("#snapshots-status").textContent = storageMessage(error, "Could not create snapshot");
  } finally {
    button.disabled = false;
  }
}

$("#snapshots-refresh").addEventListener("click", () => { void openSnapshots(); });
$("#snapshots-create").addEventListener("click", () => { void createSnapshot(); });
window.addEventListener("pageshow", event => { if (event.persisted) void openSnapshots(); });

async function openSnapshots() {
  try {
    const session = await client.getSession();
    canWrite = session.permissions?.includes("geo.write") ?? false;
    $("#snapshots-create").hidden = !canWrite;
    await refreshSnapshots();
  } catch (error) {
    if (!redirectIfGeoSessionExpired(error)) $("#snapshots-status").textContent = "Could not check the session. Try Refresh.";
  }
}

await openSnapshots();
