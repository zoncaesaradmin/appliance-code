import * as maplibregl from 'maplibre-gl';
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url';
import 'maplibre-gl/dist/maplibre-gl.css';
import { TerraDraw, TerraDrawModeUndoRedo, TerraDrawPolygonMode, TerraDrawSelectMode } from 'terra-draw';
import { TerraDrawMapLibreGLAdapter } from 'terra-draw-maplibre-gl-adapter';
import { loadAuth } from '../auth.ts';
import { client } from '../lib/api.ts';
import { redirectIfGeoSessionExpired, returnToGeoSignIn } from './session.js';
import { createOfflineBasemapStyle, updateOfflineGrid } from './basemap.js';
import { parseCoordinates } from './coordinates.js';
import { zoneSaveIntent } from './editor-state.js';
import { editorView } from './editor-view.js';
import './style.css';
import './vertices.css';
import './editor.css';

maplibregl.setWorkerUrl(workerUrl);
document.querySelector('#geo-app').innerHTML = editorView;

const $ = selector => document.querySelector(selector);
const defaultOperatorAccountID = 'default-operator-account';
const finishKey = 'Enter';
let draw, selected = null, zones = [], dirty = false, loadingZone = false;
let canWrite = false, saving = false, drawing = false, drafting = false;
let confirmedSaveID = null;
let listRequest;
let openPanel = '';
let pendingOpenZoneID = new URLSearchParams(window.location.search).get('zone');
let openFromPicker = false;

const panels = {
  zones: { toggle: $('#show-zones'), panel: $('#zones-panel'), heading: $('#zones-heading') },
  details: { toggle: $('#show-details'), panel: $('#details-panel'), heading: $('#details-heading') },
};

function setPanel(name, returnFocus = true) {
  const previous = panels[openPanel];
  openPanel = name;
  $('.geo-workspace').dataset.panel = name;
  for (const [key, {toggle, panel}] of Object.entries(panels)) {
    const visible = key === name;
    toggle.setAttribute('aria-expanded', String(visible));
    panel.hidden = !visible;
  }
  if (name) {
    panels[name].heading.focus({preventScroll: true});
  } else if (returnFocus && previous) {
    previous.toggle.focus({preventScroll: true});
  }
}

for (const [name, {toggle, panel}] of Object.entries(panels)) {
  toggle.addEventListener('click', () => setPanel(openPanel === name ? '' : name));
  panel.querySelector('.geo-panel-close').addEventListener('click', () => setPanel(''));
}
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && openPanel) {
    event.preventDefault();
    setPanel('');
  }
});

function feedback(selector, message, error = false) {
  const element = $(selector);
  element.textContent = message;
  element.classList.toggle('error', error);
}

function polygon() {
  return draw?.getSnapshot().find(feature => feature.geometry.type === 'Polygon' && feature.properties.mode === 'polygon');
}

function updateControls(feature = polygon()) {
  const locked = saving || !!confirmedSaveID;
  $('#boundary-actions').hidden = !canWrite;
  $('#new').disabled = !draw || locked;
  $('#draw').disabled = !draw || locked || drawing || !!feature;
  $('#edit').disabled = locked || drawing || !feature;
  $('#clear').disabled = locked || !feature;
  $('#draw-controls').hidden = !drawing;
  $('#zone-summary').hidden = drawing || (!selected && !drafting);
  $('#save-zone').hidden = !canWrite;
  $('#save-zone').disabled = locked || !feature || drawing;
  $('#save-zone').textContent = saving ? 'Saving…' : selected ? 'Update microzone' : 'Save microzone';
  $('#export').disabled = !selected || dirty || locked;
  for (const selector of ['#name', '#description', '#zone-type', '#access-scope']) {
    $(selector).disabled = !canWrite || locked;
  }

  const title = $('#name').value.trim() || 'New microzone';
  $('#zone-name').textContent = title;
  $('#editor-title').textContent = title;
  const state = dirty || (!selected && !confirmedSaveID) ? 'Unsaved' : 'Saved';
  $('#state').textContent = state.toUpperCase();
  $('#zone-state').textContent = state;

  if (drawing) {
    const count = feature?.properties.committedCoordinateCount ?? 0;
    $('#draw-help').textContent = count < 3
      ? `Click or tap the corners. ${count} of 3 minimum.`
      : `${count} vertices. Add more or finish the boundary.`;
    $('#finish').disabled = count < 3;
    $('#undo').disabled = !draw.canUndo();
  }
}

function canDiscard() {
  return !saving && !confirmedSaveID && (!dirty || window.confirm('Discard your unsaved changes?'));
}
window.addEventListener('beforeunload', event => {
  if (dirty) event.preventDefault();
});

const initialCenter = [77.5946, 12.9716];
// Release builds can provide a local signed basemap through VITE_MAP_STYLE.
const defaultMapStyle = 'https://tiles.openfreemap.org/styles/bright';
const configuredMapStyle = import.meta.env.VITE_MAP_STYLE?.trim();
const offlineMap = configuredMapStyle === 'offline';
const mapStyle = offlineMap ? createOfflineBasemapStyle(initialCenter) : (configuredMapStyle || defaultMapStyle);
const map = new maplibregl.Map({container: 'map', style: mapStyle, center: initialCenter, zoom: 13});
map.addControl(new maplibregl.NavigationControl(), 'bottom-right');
map.addControl(new maplibregl.AttributionControl({customAttribution: offlineMap ? 'Offline coordinate map' : undefined}), 'bottom-left');
map.on('moveend', () => { if (offlineMap) updateOfflineGrid(map); });
if (typeof ResizeObserver !== 'undefined') {
  const resizeObserver = new ResizeObserver(() => map.resize());
  resizeObserver.observe($('#map'));
  map.once('remove', () => resizeObserver.disconnect());
}
map.on('load', () => {
  requestAnimationFrame(() => map.resize());
  draw = new TerraDraw({
    adapter: new TerraDrawMapLibreGLAdapter({map}),
    modes: [
      new TerraDrawPolygonMode({keyEvents: {cancel: null, finish: finishKey}, showCoordinatePoints: true}),
      new TerraDrawSelectMode({flags: {polygon: {feature: {draggable: true, coordinates: {draggable: true, midpoints: true, deletable: true}}}}}),
    ],
    undoRedo: {modeLevel: new TerraDrawModeUndoRedo()},
  });
  draw.start();
  draw.setMode('static');
  draw.on('finish', (_id, context) => {
    if (!drawing || context.action !== 'draw') return;
    drawing = false;
    draw.setMode('static');
    feedback('#map-status', '');
    updateEditor();
    setPanel('details');
  });
  draw.on('change', (_ids, _event, context) => {
    if (loadingZone) return;
    if (drawing || context?.target === 'geometry' || (drafting && !polygon())) dirty = true;
    // Terra Draw records the mode's undo step after the store emits its change.
    queueMicrotask(updateEditor);
  });
  updateControls();
  openRequestedZone();
});
map.on('error', () => {
  feedback('#map-status', 'Basemap unavailable. Check the map style and tile source.', true);
});

let locationMarker, locationRequest = 0;
const currentLocationButton = $('#current-location');

function showLocation(lat, lon) {
  if (!locationMarker) {
    locationMarker = new maplibregl.Marker({color: '#c35222'});
    locationMarker.getElement().setAttribute('aria-label', 'Selected location');
    locationMarker.getElement().setAttribute('title', 'Selected location');
  }
  locationMarker.setLngLat([lon, lat]).addTo(map);
  map.flyTo({center: [lon, lat], zoom: 15});
}

function updateEditor() {
  const feature = polygon();
  const points = feature?.geometry.coordinates[0];
  if (points?.length) {
    $('#metrics').textContent = selected && !dirty
      ? `${Math.round(selected.area_sq_m).toLocaleString()} m² · ${Math.round(selected.perimeter_m).toLocaleString()} m perimeter`
      : `${points.length - 1} vertices · Save to calculate area`;
    $('#vertices').textContent = points.slice(0, -1).map((point, index) =>
      `${index + 1}. ${point[1].toFixed(6)}, ${point[0].toFixed(6)}`).join('\n');
  } else {
    $('#metrics').textContent = 'Draw a boundary to continue.';
    $('#vertices').textContent = 'No vertices yet.';
  }
  updateControls(feature);
}

async function request(path, options = {}, retryAuth = true) {
  const headers = new Headers(options.headers);
  const auth = loadAuth();
  if (auth?.accessToken) headers.set('Authorization', `Bearer ${auth.accessToken}`);
  const response = await fetch('/api/v1/geo/' + path, {...options, headers});
  if (response.status === 401 && retryAuth && auth?.refreshToken) {
    try {
      await client.refresh();
      return request(path, options, false);
    } catch (error) { if (error?.status !== 401) throw error; }
  }
  if (response.status === 401) {
    returnToGeoSignIn();
    throw new Error('Authentication required.');
  }
  if (!response.ok) {
    const body = await response.text();
    let message = body;
    try { message = JSON.parse(body).message; } catch { /* Geo errors may be plain text. */ }
    throw new Error(message || `Request failed (${response.status})`);
  }
  return response.json();
}

async function refreshZones() {
  $('#refresh').disabled = true;
  try {
    zones = await request('zones?order=name.asc');
    renderZones();
    if (confirmedSaveID) {
      const saved = zones.find(zone => zone.id === confirmedSaveID);
      if (saved && openZone(saved, false)) confirmedSaveID = null;
    }
    openRequestedZone();
    return true;
  } catch (error) {
    feedback('#zones-status', 'Could not load zones. ' + error.message, true);
    return false;
  } finally {
    $('#refresh').disabled = false;
    updateControls();
  }
}

function refresh() {
  listRequest ??= refreshZones().finally(() => { listRequest = null; });
  return listRequest;
}

function renderZones(searching = false) {
  const term = $('#search').value.trim().toLowerCase();
  const list = $('#zones');
  list.replaceChildren();
  const matches = zones.filter(zone => zone.name.toLowerCase().includes(term) || zone.id.toLowerCase().includes(term));
  if (!searching || !$('#zones-status').classList.contains('error')) {
    feedback('#zones-status', matches.length ? '' : term ? 'No matching microzones.' : 'No saved microzones yet.');
  }
  for (const zone of matches) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'zone-item';
    const title = document.createElement('strong');
    title.textContent = zone.name;
    const meta = document.createElement('small');
    meta.textContent = `${zone.id} · ${Math.round(zone.area_sq_m).toLocaleString()} m² · revision ${zone.revision}`;
    button.append(title, meta);
    button.addEventListener('click', () => {
      if (saving || confirmedSaveID) return;
      pendingOpenZoneID = zone.id;
      openFromPicker = true;
      if (!draw) feedback('#zones-status', 'Opening zone when the map is ready…');
      openRequestedZone();
    });
    list.append(button);
  }
}

function openRequestedZone() {
  if (!pendingOpenZoneID || !draw || saving || confirmedSaveID) return;
  const zone = zones.find(candidate => candidate.id === pendingOpenZoneID);
  if (!zone) return;
  const fromPicker = openFromPicker;
  pendingOpenZoneID = null;
  openFromPicker = false;
  if (canDiscard() && openZone(zone) && fromPicker) {
    feedback('#zones-status', '');
    if (openPanel === 'zones') {
      setPanel('', false);
      $('#show-details').focus();
    }
  }
}

function openZone(zone, fit = true) {
  const geometry = zone.geometry?.type === 'MultiPolygon' && zone.geometry.coordinates.length === 1
    ? {type: 'Polygon', coordinates: zone.geometry.coordinates[0]}
    : zone.geometry;
  if (geometry?.type !== 'Polygon') {
    feedback('#zones-status', 'Editing multiple polygon parts is not yet supported.', true);
    feedback('#map-status', 'Editing multiple polygon parts is not yet supported.', true);
    return false;
  }

  // Add/validate first so an unsupported boundary cannot destroy an open draft.
  const previous = polygon();
  loadingZone = true;
  try {
    if (previous?.id === zone.id) {
      draw.updateFeatureGeometry(zone.id, geometry);
    } else {
      const [result] = draw.addFeatures([{type: 'Feature', id: zone.id, properties: {mode: 'polygon'}, geometry}]);
      if (!result?.valid) throw new Error('Invalid boundary');
    }
    drawing = false;
    draw.setMode('static');
    if (previous && previous.id !== zone.id && draw.hasFeature(previous.id)) draw.removeFeatures([previous.id]);
  } catch {
    feedback('#zones-status', 'This boundary cannot be opened in the editor.', true);
    feedback('#map-status', 'This boundary cannot be opened in the editor.', true);
    return false;
  } finally {
    loadingZone = false;
  }
  selected = zone;
  drafting = true;
  dirty = false;
  $('#name').value = zone.name;
  $('#description').value = zone.description ?? '';
  $('#zone-type').value = zone.zone_type || 'residential';
  $('#access-scope').value = zone.access_scope || ((zone.operator_account_id || defaultOperatorAccountID) === defaultOperatorAccountID ? 'platform_shared' : 'operator');
  feedback('#map-status', '');
  feedback('#status', '');
  updateEditor();
  if (fit) {
    const bounds = new maplibregl.LngLatBounds();
    for (const ring of geometry.coordinates) for (const point of ring) bounds.extend(point);
    const padding = Math.min(84, Math.max(8, Math.min(map.getContainer().clientWidth, map.getContainer().clientHeight) / 4));
    map.fitBounds(bounds, {padding, maxZoom: 16});
  }
  return true;
}

function startDrawing() {
  feedback('#status', '');
  feedback('#map-status', '');
  setPanel('', false);
  drafting = true;
  drawing = true;
  draw.setMode('polygon');
  updateControls();
  map.getCanvas().focus();
}

function resetDraft() {
  loadingZone = true;
  drawing = false;
  draw.setMode('static');
  draw.clear();
  loadingZone = false;
  selected = null;
  drafting = false;
  dirty = false;
  $('#save').reset();
  feedback('#status', '');
  updateEditor();
}

$('#new').addEventListener('click', () => {
  if (!canWrite || !draw || !canDiscard()) return;
  resetDraft();
  startDrawing();
});
$('#draw').addEventListener('click', startDrawing);
$('#undo').addEventListener('click', () => {
  draw.undo();
  updateEditor();
});
$('#finish').addEventListener('click', () => {
  // Use the same Terra Draw finish path as Enter in the map or tapping the first point.
  map.getCanvas().dispatchEvent(new KeyboardEvent('keyup', {key: finishKey}));
});
$('#cancel-draw').addEventListener('click', () => {
  if (!canDiscard()) return;
  if (selected && openZone(selected, false)) {
    $('#show-details').focus();
  } else {
    resetDraft();
    $('#new').focus();
  }
});
$('#edit').addEventListener('click', () => {
  const feature = polygon();
  if (!feature) return;
  setPanel('', false);
  draw.selectFeature(feature.id);
  feedback('#map-status', 'Drag a vertex to move it or a midpoint to add a corner.');
  $('#show-details').focus();
});
$('#clear').addEventListener('click', () => {
  if (!window.confirm(selected ? 'Clear this boundary? The saved zone will remain until you update it.' : 'Clear this boundary?')) return;
  loadingZone = true;
  drawing = false;
  draw.setMode('static');
  draw.clear();
  loadingZone = false;
  dirty = true;
  setPanel('', false);
  feedback('#status', '');
  feedback('#map-status', 'Boundary cleared. Choose Draw to start again.');
  updateEditor();
  $('#draw').focus();
});
$('#save').addEventListener('input', () => {
  dirty = true;
  feedback('#status', '');
  updateControls();
});

$('#navigate').addEventListener('submit', event => {
  event.preventDefault();
  ++locationRequest;
  currentLocationButton.disabled = false;
  try {
    const {lat, lon} = parseCoordinates($('#coordinates').value);
    $('#coordinates').removeAttribute('aria-invalid');
    feedback('#coordinate-error', '');
    showLocation(lat, lon);
    setPanel('');
    feedback('#coordinate-status', 'Location marked on the map.');
  } catch (error) {
    $('#coordinates').setAttribute('aria-invalid', 'true');
    feedback('#coordinate-error', error.message, true);
  }
});
$('#coordinates').addEventListener('input', () => {
  ++locationRequest;
  currentLocationButton.disabled = false;
  $('#coordinates').removeAttribute('aria-invalid');
  feedback('#coordinate-error', '');
  feedback('#coordinate-status', '');
});
currentLocationButton.addEventListener('click', () => {
  if (!window.isSecureContext || !navigator.geolocation) {
    feedback('#coordinate-status', 'Current location requires HTTPS or localhost and browser location access.', true);
    return;
  }
  const requestID = ++locationRequest;
  currentLocationButton.disabled = true;
  feedback('#coordinate-status', 'Finding your location…');
  navigator.geolocation.getCurrentPosition(position => {
    if (requestID !== locationRequest) return;
    currentLocationButton.disabled = false;
    const {latitude, longitude} = position.coords;
    $('#coordinates').value = `${latitude.toFixed(6)}, ${longitude.toFixed(6)}`;
    $('#coordinates').removeAttribute('aria-invalid');
    feedback('#coordinate-error', '');
    showLocation(latitude, longitude);
    if (openPanel === 'zones') setPanel('');
    feedback('#coordinate-status', 'Current location marked on the map.');
  }, error => {
    if (requestID !== locationRequest) return;
    currentLocationButton.disabled = false;
    const message = error.code === 1 ? 'Location access was denied. Allow it in your browser settings.'
      : error.code === 3 ? 'Location request timed out. Please try again.' : 'Could not determine your location. Please try again.';
    feedback('#coordinate-status', message, true);
  }, {enableHighAccuracy: true, timeout: 15000, maximumAge: 60000});
});

$('#refresh').addEventListener('click', () => refreshEditor());
$('#search').addEventListener('input', () => renderZones(true));
window.addEventListener('pageshow', async event => {
  if (!event.persisted) return;
  if (!await refreshEditor() || !selected || dirty || saving || confirmedSaveID) return;
  const current = zones.find(zone => zone.id === selected.id);
  if (!current) {
    resetDraft();
    setPanel('');
    feedback('#map-status', 'The previously selected zone is no longer in the registry.');
  } else if (current.revision !== selected.revision) {
    openZone(current);
  }
});
$('#sign-out').addEventListener('click', async () => {
  await client.logout().catch(() => undefined);
  window.location.replace('/geo/login');
});

$('#save').addEventListener('submit', async event => {
  event.preventDefault();
  const feature = polygon();
  if (!canWrite || saving || confirmedSaveID || drawing || !feature) return;
  const intent = zoneSaveIntent(selected, feature);
  if (intent === 'replace' && !window.confirm(`Replace the saved boundary for “${selected.name}”? Choose Cancel, then New zone, to create a separate microzone instead.`)) return;
  const name = $('#name').value.trim();
  if (!name) {
    feedback('#status', 'Enter a microzone name.', true);
    $('#name').focus();
    return;
  }
  saving = true;
  draw.setMode('static');
  feedback('#status', '');
  updateControls();
  try {
    const savedID = await request('editor/rpc/save_zone', {
      method: 'POST',
      headers: {'Content-Type': 'application/json'},
      body: JSON.stringify({
        p_name: name,
        p_description: $('#description').value,
        p_zone_type: $('#zone-type').value,
        p_access_scope: $('#access-scope').value,
        p_geometry: feature.geometry,
        p_id: selected?.id || null,
        p_revision: selected?.revision || null,
      }),
    });
    dirty = false;
    // A list request started before the write may still hold an older revision.
    if (listRequest) await listRequest;
    confirmedSaveID = savedID;
    await refresh();
    const message = intent === 'create' ? 'Microzone created.' : 'Microzone updated.';
    feedback('#status', confirmedSaveID ? message + ' Refresh saved zones in the Zones drawer to continue editing.' : message);
    if (openPanel !== 'details') feedback('#map-status', message);
  } catch (error) {
    feedback('#status', error.message, true);
    if (openPanel !== 'details') feedback('#map-status', error.message, true);
  } finally {
    saving = false;
    updateControls();
    if (openPanel === 'details' && document.activeElement === document.body) {
      const target = confirmedSaveID ? $('#details-heading') : $('#save-zone');
      target.focus({preventScroll: true});
    }
  }
});

$('#export').addEventListener('click', () => {
  if (!selected || dirty) return;
  const blob = new Blob([JSON.stringify({
    type: 'FeatureCollection',
    features: [{
      type: 'Feature',
      id: selected.id,
      properties: {
        name: selected.name,
        description: selected.description,
        operator_account_id: selected.operator_account_id || defaultOperatorAccountID,
        zone_type: selected.zone_type || 'residential',
        access_scope: selected.access_scope || 'operator',
        revision: selected.revision,
      },
      geometry: selected.geometry,
    }],
  }, null, 2)], {type: 'application/geo+json'});
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `microzone-${selected.id}.geojson`;
  link.click();
  URL.revokeObjectURL(url);
});

async function refreshEditor() {
  try {
    const session = await client.getSession();
    canWrite = session.permissions?.includes('geo.write') ?? false;
    updateControls();
    return await refresh();
  } catch (error) {
    if (!redirectIfGeoSessionExpired(error)) feedback('#map-status', 'Could not check the session. Try Refresh in Zones.', true);
    return false;
  }
}

void refreshEditor();
