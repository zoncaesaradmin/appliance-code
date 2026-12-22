import { clearAuth, loadAuth } from "../auth.ts";
import { client } from "../lib/api.ts";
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
            <button id="snapshots-create" class="primary" type="button">Create snapshot</button>
          </div>
        </div>
        <p class="snapshots-lede">Each snapshot is a verified copy of every saved zone. The newest one is the current copy. Zone count and size show what that copy contains.</p>
        <div class="records-meta"><span id="snapshots-count">Loading snapshots…</span><span id="snapshots-status" class="records-status" role="status" aria-live="polite"></span></div>
        <div class="records-table-wrap">
          <table class="records-table snapshots-table">
            <thead>
              <tr>
                <th scope="col">Taken</th>
                <th scope="col" class="record-number">Zones</th>
                <th scope="col" class="record-number">Size</th>
                <th scope="col">Snapshot ID</th>
                <th scope="col">Digest</th>
              </tr>
            </thead>
            <tbody id="snapshots-list"><tr><td class="records-empty" colspan="5">Loading snapshots…</td></tr></tbody>
          </table>
        </div>
      </div>
    </main>
  </div>`;

const $ = (selector) => document.querySelector(selector);

function formatDate(value) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "—" : date.toLocaleString();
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

function storageMessage(error, fallback) {
  return error.message.includes("(503)")
    ? "Snapshot storage is not configured. Ask an operator to configure the S3 target."
    : `${fallback}: ${error.message}`;
}

function renderSnapshots(snapshots, prefix) {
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
    if (index === 0) row.className = "snapshots-row--current";
    const taken = document.createElement("td");
    taken.textContent = formatDate(snapshot.exportedAt);
    if (index === 0) {
      const current = document.createElement("span");
      current.className = "snapshots-current";
      current.textContent = "Current";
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
    const digest = document.createElement("td");
    digest.className = "record-id";
    digest.title = snapshot.contentSha256 || "";
    digest.textContent = snapshot.contentSha256 ? `${snapshot.contentSha256.slice(0, 16)}…` : "—";
    row.append(taken, zones, size, id, digest);
    body.append(row);
  });
}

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
  $("#snapshots-status").textContent = "";
  try {
    const result = await request("snapshots");
    const snapshots = Array.isArray(result.snapshots) ? result.snapshots : [];
    renderSnapshots(snapshots, result.prefix || "");
  } catch (error) {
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
    const snapshot = await request("snapshots/export", { method: "POST" });
    await refreshSnapshots();
    $("#snapshots-status").textContent = `Snapshot ${snapshot.snapshotId} created.`;
  } catch (error) {
    $("#snapshots-status").textContent = storageMessage(error, "Could not create snapshot");
  } finally {
    button.disabled = false;
  }
}

$("#snapshots-refresh").addEventListener("click", () => { void refreshSnapshots(); });
$("#snapshots-create").addEventListener("click", () => { void createSnapshot(); });

try {
  await client.getSession();
  await refreshSnapshots();
} catch {
  clearAuth();
  window.location.href = `/geo/login?next=${encodeURIComponent(window.location.pathname)}`;
}
