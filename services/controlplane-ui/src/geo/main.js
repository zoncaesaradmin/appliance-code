import * as maplibregl from 'maplibre-gl';
import { clearAuth, loadAuth } from "../auth.ts";
import { client } from "../lib/api.ts";
import workerUrl from 'maplibre-gl/dist/maplibre-gl-worker.mjs?worker&url';
import 'maplibre-gl/dist/maplibre-gl.css';
import { TerraDraw, TerraDrawPolygonMode, TerraDrawSelectMode } from 'terra-draw';
import { TerraDrawMapLibreGLAdapter } from 'terra-draw-maplibre-gl-adapter';
import { createOfflineBasemapStyle, updateOfflineGrid } from './basemap.js';
import { parseCoordinates } from './coordinates.js';
import { zoneSaveIntent } from './editor-state.js';
import './style.css';
import './vertices.css';
import './location.css';
maplibregl.setWorkerUrl(workerUrl);

document.querySelector('#geo-app').innerHTML = `
<header><div class="brand"><span class="brand-mark">◈</span><span>GEO-ZONE<small>GEOGRAPHIC WORKSPACE</small></span></div><span class="header-note">Microzone registry <span class="dot">●</span> <button id="sign-out" class="text-button" type="button">Sign out</button></span></header>
<main><aside><div class="section-label">WORKSPACE / 01</div><h1>Microzones<span>.</span></h1><p class="intro">Define the boundaries that connect a place to its community.</p>
<section><div class="section-heading"><h2>Latitude and Longitude</h2><span>WGS 84</span></div><form id="navigate"><label for="coordinates">Coordinates<input id="coordinates" type="text" placeholder="12.9716, 77.5946" autocomplete="off" spellcheck="false" aria-describedby="coordinate-help coordinate-status" required></label><p id="coordinate-help" class="coordinate-help">Paste latitude, longitude separated by a comma or space.</p><div class="coordinate-actions"><button class="secondary" type="submit">Show on map ↗</button><button id="current-location" class="secondary" type="button">◎ Current location</button></div><p id="coordinate-status" class="coordinate-status" role="status" aria-live="polite"></p></form></section>
<section class="registry"><div class="section-heading"><h2>Saved zones</h2><button id="refresh" class="text-button">Refresh ↻</button></div><p class="registry-summary">Use this quick picker, or open the full registry for every saved microzone.</p><a class="registry-link" href="/geo/zones">Open full registry ↗</a><label class="sr-only" for="search">Search saved zones</label><input id="search" placeholder="Search by name or ID"><div id="zones" class="zone-list">Loading zones…</div></section>
<section class="snapshots"><div class="section-heading"><h2>Snapshots</h2><button id="refresh-snapshots" class="text-button">Refresh ↻</button></div><p class="snapshot-help">Create a verified copy of every saved zone in the configured S3 target.</p><button id="create-snapshot" class="primary snapshot-create" type="button">Create snapshot</button><p id="snapshot-status" class="snapshot-status" role="status" aria-live="polite"></p><div id="snapshots" class="snapshot-list">Loading snapshots…</div></section>
<div class="aside-foot">GEO-ZONE <span> / </span> GEO DATA SERVICES</div></aside>
<div class="workspace"><div id="map" aria-label="Interactive map"></div><div class="map-label"><span>MAP EXPLORER</span><strong>Define a place.</strong><small id="hint">Navigate to a location, then draw its boundary.</small></div>
<div class="tools" role="group" aria-label="Map editing tools"><button id="new" title="Start a new zone">＋ New zone</button><button id="draw" title="Draw a polygon">⌁ Draw</button><button id="edit" title="Select and edit vertices">✥ Edit vertices</button><button id="clear" title="Clear the current boundary">Clear</button></div>
<div class="editor"><div class="section-heading"><div><div class="section-label">ZONE DETAILS</div><h2 id="editor-title">New microzone</h2></div><span class="badge" id="state">UNSAVED</span></div><form id="save"><label>Microzone name<input id="name" maxlength="120" placeholder="e.g. Riverside community" required></label><label>Description <span class="optional">optional</span><textarea id="description" rows="2" placeholder="Add a note about this area"></textarea></label><fieldset class="zone-context"><legend>ZONE CLASSIFICATION</legend><label for="zone-type">Type<select id="zone-type" aria-describedby="zone-type-help"><option value="residential">Residential</option><option value="commercial">Commercial</option></select></label><p id="zone-type-help" class="field-help">Residential is the default. Choose Commercial only when this area has been authorized as commercial.</p><label for="access-scope">Access scope<select id="access-scope" aria-describedby="access-scope-help"><option value="platform_shared">Platform-shared</option><option value="tenant">Tenant-only</option></select></label><p id="access-scope-help" class="field-help">Platform-shared zones remain owned by this tenant but can be used by other tenants.</p><label for="tenant-id">Operator tenant<input id="tenant-id" value="default-tenant" readonly aria-describedby="tenant-help"></label><p id="tenant-help" class="field-help">Resolved from your console authorization. It cannot be entered or changed here.</p></fieldset><div id="metrics" class="metrics">Draw a polygon to begin.</div><details><summary>View vertices</summary><pre id="vertices">No vertices yet.</pre></details><div class="actions"><button id="save-zone" type="submit" class="primary">Save microzone</button><button id="export" type="button" class="secondary">Export GeoJSON ↓</button></div></form><p id="status" role="status" aria-live="polite"></p></div></div></main>`;

const $ = (selector) => document.querySelector(selector);
async function ensureSession() { try { const session = await client.getSession(); operatorTenantID = session.tenantId || defaultTenantID; $('#tenant-id').value = operatorTenantID; const shared = $('#access-scope').querySelector('option[value="platform_shared"]'); shared.disabled = operatorTenantID !== defaultTenantID; if (shared.disabled) $('#access-scope').value = 'tenant'; return session; } catch { clearAuth(); window.location.href = '/geo/login?next=' + encodeURIComponent(window.location.pathname); return null; } }
const defaultTenantID = "default-tenant";
let operatorTenantID = defaultTenantID;
let draw, selected = null, zones = [], snapshots = [], dirty = false, loadingZone = false;
let pendingOpenZoneID = new URLSearchParams(window.location.search).get('zone');
function selectZone(zone) { selected = zone; $('#save-zone').textContent = zone ? 'Update microzone' : 'Save microzone'; }
function setDirty(value) { dirty = value; $('#state').textContent = value ? 'UNSAVED' : selected ? 'SAVED' : 'UNSAVED'; }
function canDiscard() { return !dirty || window.confirm('Discard your unsaved changes?'); }
window.addEventListener('beforeunload', (event) => { if (dirty) event.preventDefault(); });
const initialCenter = [77.5946, 12.9716];
// Keep the standalone Zone Studio behavior as the usable default. A release
// can override this with its local signed style through VITE_MAP_STYLE; the
// explicit "offline" value remains available for development without tiles.
const defaultMapStyle = 'https://tiles.openfreemap.org/styles/bright';
const configuredMapStyle = import.meta.env.VITE_MAP_STYLE?.trim();
const offlineMap = configuredMapStyle === 'offline';
const mapStyle = offlineMap ? createOfflineBasemapStyle(initialCenter) : (configuredMapStyle || defaultMapStyle);
const map = new maplibregl.Map({container:'map',style:mapStyle,center:initialCenter,zoom:13});
map.addControl(new maplibregl.NavigationControl(), 'bottom-right');
map.addControl(new maplibregl.AttributionControl({customAttribution: offlineMap ? 'Offline coordinate map' : undefined}), 'bottom-left');
if (offlineMap) $('#hint').textContent = 'Offline coordinate map · navigate to a location, then draw its boundary.';
if (!offlineMap) $('#hint').textContent = 'Loading map…';
map.on('moveend', () => { if (offlineMap) updateOfflineGrid(map); });
map.on('load', () => {
  // The Geo entry can be opened while the shell is still laying out the
  // workspace. Resize after the first paint so the canvas and interactions
  // cover the full map pane instead of a zero-sized initial measurement.
  requestAnimationFrame(() => map.resize());
  if (!offlineMap) $('#hint').textContent = 'Navigate to a location, then draw its boundary.';
});
if (typeof ResizeObserver !== 'undefined') {
  const resizeObserver = new ResizeObserver(() => map.resize());
  resizeObserver.observe($('#map'));
  map.once('remove', () => resizeObserver.disconnect());
}
let locationMarker, locationRequest = 0;
function locationStatus(message, error = false) {
  $('#coordinate-status').textContent = message;
  $('#coordinate-status').classList.toggle('error', error);
}
function showLocation(lat, lon) {
  if (!locationMarker) {
    locationMarker = new maplibregl.Marker({color: '#c35222'});
    locationMarker.getElement().setAttribute('aria-label', 'Selected location');
    locationMarker.getElement().setAttribute('title', 'Selected location');
  }
  locationMarker.setLngLat([lon, lat]).addTo(map);
  map.flyTo({center:[lon, lat], zoom:15});
}
map.on('load', () => {
  draw = new TerraDraw({adapter:new TerraDrawMapLibreGLAdapter({map}),modes:[new TerraDrawPolygonMode(),new TerraDrawSelectMode({flags:{polygon:{feature:{draggable:true,coordinates:{draggable:true,midpoints:true,deletable:true}}}}})]});
  draw.start(); draw.setMode('select');
  openRequestedZone();
  draw.on('finish', () => { draw.setMode('select'); $('#hint').textContent = 'Select the boundary to move its vertices.'; });
  draw.on('change', () => { if (!loadingZone) setDirty(true); updateGeometryReadout(); });
});
map.on('error', () => {
  $('#status').textContent = 'The basemap could not load. Check the map style, tile source, and network.';
  $('#status').classList.add('error');
  $('#hint').textContent = 'Basemap unavailable · check the map style and tile source.';
});
function polygon() { return draw?.getSnapshot().find(f => f.geometry.type === 'Polygon' && f.properties.mode === 'polygon'); }
function updateGeometryReadout() {
  const points = polygon()?.geometry.coordinates[0];
  if (points?.length) {
    $('#metrics').textContent = `${Math.max(points.length - 1, 0)} vertices · Save to calculate area`;
    $('#vertices').textContent = points.slice(0, -1).map((p, i) => `${i + 1}. ${p[1].toFixed(6)}, ${p[0].toFixed(6)}`).join('\n');
  } else {
    $('#metrics').textContent = 'Draw a polygon to begin.';
    $('#vertices').textContent = 'No vertices yet.';
  }
}
function status(text, error=false) { $('#status').textContent=text; $('#status').classList.toggle('error',error); }
async function request(path, options = {}, retryAuth = true) { const auth = loadAuth(); const headers = new Headers(options.headers || {}); if (auth?.accessToken) headers.set('Authorization', `Bearer ${auth.accessToken}`); const response = await fetch('/api/v1/geo/' + path, {...options, headers}); if (response.status === 401 && retryAuth && auth?.refreshToken) { try { await client.refresh(); return request(path, options, false); } catch { /* fall through to the login redirect below */ } } if (response.status === 401) { clearAuth(); window.location.href = '/geo/login?next=' + encodeURIComponent(window.location.pathname); throw new Error('Authentication required.'); } if(!response.ok){let data;try{data=await response.json();}catch{data={};}throw new Error(data.message || `Request failed (${response.status})`);} return response.json(); }
async function refresh(){try{zones=await request('zones?order=name.asc');render();openRequestedZone();}catch(e){status('Could not load zones: '+e.message,true);}}
function render(){const term=$('#search').value.trim().toLowerCase();const list=$('#zones');list.replaceChildren();const matches=zones.filter(z=>z.name.toLowerCase().includes(term)||z.id.toLowerCase().includes(term));if(!matches.length){list.textContent='No matching microzones yet.';return;}for(const z of matches){const b=document.createElement('button');b.className='zone-item';const title=document.createElement('strong');title.textContent=z.name;const sub=document.createElement('small');sub.textContent=`${z.id} · ${Math.round(z.area_sq_m).toLocaleString()} m² · revision ${z.revision}`;b.append(title,sub);b.addEventListener('click',()=>{if(canDiscard())openZone(z);});list.append(b);}}
function openRequestedZone(){if(!pendingOpenZoneID||!draw)return;const zone=zones.find((candidate)=>candidate.id===pendingOpenZoneID);if(!zone)return;pendingOpenZoneID=null;if(canDiscard())openZone(zone);}
function formatBytes(bytes){if(!Number.isFinite(bytes)||bytes<1024)return `${bytes||0} B`;const units=['KB','MB','GB'];let value=bytes/1024;let unit=units[0];for(let i=1;i<units.length&&value>=1024;i++){value/=1024;unit=units[i];}return `${value.toFixed(value>=10?0:1)} ${unit}`;}
function formatSnapshotDate(value){const date=new Date(value);return Number.isNaN(date.getTime())?value:date.toLocaleString();}
function renderSnapshots(){const list=$('#snapshots');list.replaceChildren();if(!snapshots.length){list.textContent='No snapshots have been created yet.';return;}for(const snapshot of snapshots){const item=document.createElement('article');item.className='snapshot-item';const title=document.createElement('strong');title.textContent=snapshot.snapshotId;title.title=snapshot.contentSha256;const meta=document.createElement('small');meta.textContent=`${formatSnapshotDate(snapshot.exportedAt)} · ${snapshot.zoneCount.toLocaleString()} zones · ${formatBytes(snapshot.compressedBytes)}`;const digest=document.createElement('small');digest.textContent=`SHA-256 ${snapshot.contentSha256.slice(0,16)}…`;item.append(title,meta,digest);list.append(item);}}
async function refreshSnapshots(){try{const result=await request('snapshots');snapshots=Array.isArray(result.snapshots)?result.snapshots:[];renderSnapshots();$('#snapshot-status').textContent='';}catch(e){snapshots=[];renderSnapshots();$('#snapshot-status').textContent=e.message.includes('(503)')?'Snapshot storage is not configured. Ask an operator to configure the S3 target.':'Could not load snapshots: '+e.message;}}
async function createSnapshot(){const button=$('#create-snapshot');button.disabled=true;$('#snapshot-status').textContent='Creating snapshot…';try{const snapshot=await request('snapshots/export',{method:'POST'});await refreshSnapshots();$('#snapshot-status').textContent=`Snapshot ${snapshot.snapshotId} created.`;}catch(e){$('#snapshot-status').textContent=e.message.includes('(503)')?'Snapshot storage is not configured. Ask an operator to configure the S3 target.':'Could not create snapshot: '+e.message;}finally{button.disabled=false;}}
function openZone(z){if(!draw){status('Map is still loading.',true);return;}const geom=z.geometry.type==='MultiPolygon'&&z.geometry.coordinates.length===1?{type:'Polygon',coordinates:z.geometry.coordinates[0]}:z.geometry;if(geom.type!=='Polygon'){status('Editing multiple polygon parts is not yet supported.',true);return;}loadingZone=true;draw.clear();const result=draw.addFeatures([{type:'Feature',id:z.id,properties:{mode:'polygon'},geometry:geom}]);loadingZone=false;if(result.some(r=>r.valid===false)){status('This boundary cannot be opened in the editor.',true);return;}selectZone(z);$('#name').value=z.name;$('#description').value=z.description;$('#zone-type').value=z.zone_type||'residential';$('#access-scope').value=z.access_scope||((z.tenant_id||operatorTenantID)==='default-tenant'?'platform_shared':'tenant');$('#tenant-id').value=z.tenant_id||operatorTenantID;$('#editor-title').textContent=z.name;setDirty(false);updateGeometryReadout();$('#metrics').textContent=`${Math.round(z.area_sq_m).toLocaleString()} m² · ${Math.round(z.perimeter_m).toLocaleString()} m perimeter`;const bounds=new maplibregl.LngLatBounds();for(const ring of geom.coordinates) for(const point of ring)bounds.extend(point);map.fitBounds(bounds,{padding:100,maxZoom:16});draw.setMode('select');status('Zone loaded. Select the boundary to edit.');}
$('#navigate').addEventListener('submit', e => {
  e.preventDefault();
  ++locationRequest;
  $('#current-location').disabled = false;
  try {
    const {lat, lon} = parseCoordinates($('#coordinates').value);
    $('#coordinates').removeAttribute('aria-invalid');
    showLocation(lat, lon);
    locationStatus('Location marked on the map.');
  } catch (error) {
    $('#coordinates').setAttribute('aria-invalid', 'true');
    locationStatus(error.message, true);
  }
});
$('#coordinates').addEventListener('input', () => {
  ++locationRequest;
  $('#current-location').disabled = false;
  $('#coordinates').removeAttribute('aria-invalid');
  locationStatus('');
});
$('#current-location').addEventListener('click', () => {
  if (!window.isSecureContext || !navigator.geolocation) {
    locationStatus('Current location requires HTTPS or localhost and browser location access.', true);
    return;
  }
  const requestId = ++locationRequest;
  const button = $('#current-location');
  button.disabled = true;
  locationStatus('Finding your location…');
  navigator.geolocation.getCurrentPosition(position => {
    if (requestId !== locationRequest) return;
    button.disabled = false;
    const {latitude, longitude} = position.coords;
    $('#coordinates').value = `${latitude.toFixed(6)}, ${longitude.toFixed(6)}`;
    $('#coordinates').removeAttribute('aria-invalid');
    showLocation(latitude, longitude);
    locationStatus('Current location marked on the map.');
  }, error => {
    if (requestId !== locationRequest) return;
    button.disabled = false;
    const message = error.code === 1 ? 'Location access was denied. Allow it in your browser settings.' : error.code === 3 ? 'Location request timed out. Please try again.' : 'Could not determine your location. Please try again.';
    locationStatus(message, true);
  }, {enableHighAccuracy: true, timeout: 15000, maximumAge: 60000});
});
$('#new').addEventListener('click',()=>{if(!draw||!canDiscard())return;loadingZone=true;draw.clear();loadingZone=false;selectZone(null);$('#save').reset();$('#zone-type').value='residential';$('#access-scope').value=operatorTenantID===defaultTenantID?'platform_shared':'tenant';$('#tenant-id').value=operatorTenantID;setDirty(false);$('#editor-title').textContent='New microzone';updateGeometryReadout();status('');draw.setMode('polygon');});
$('#draw').addEventListener('click',()=>{if(!draw)return;if(polygon()){status('Clear the current polygon before drawing a new one.',true);return;}draw.setMode('polygon');$('#hint').textContent='Click to add vertices. Close the polygon at its first point.';});
$('#edit').addEventListener('click',()=>{if(!draw)return;if(!polygon()){status('Draw a polygon before editing vertices.',true);return;}draw.setMode('select');$('#hint').textContent='Click the boundary to show vertices. Drag points to move them; drag midpoints to add points.';status('Click the boundary to edit its vertices.');});
$('#clear').addEventListener('click',()=>{if(!draw||!canDiscard())return;draw.clear();setDirty(true);updateGeometryReadout();$('#hint').textContent='Boundary cleared. Draw a replacement, or choose New zone for another microzone.';status(selected?`Boundary cleared for ${selected.name}. Choose New zone to create a separate record; otherwise Update microzone will replace this zone.`:'Boundary cleared. Draw a polygon to continue.');});
$('#name').addEventListener('input',()=>setDirty(true));
$('#description').addEventListener('input',()=>setDirty(true));
$('#zone-type').addEventListener('change',()=>setDirty(true));
$('#access-scope').addEventListener('change',()=>setDirty(true));
$('#refresh').addEventListener('click',refresh);$('#search').addEventListener('input',render);$('#refresh-snapshots').addEventListener('click',refreshSnapshots);$('#create-snapshot').addEventListener('click',createSnapshot);
$('#sign-out').addEventListener('click',async()=>{await client.logout().catch(()=>undefined);window.location.replace('/geo/login');});
$('#save').addEventListener('submit',async e=>{e.preventDefault();const feature=polygon();if(!feature){status('Draw a polygon before saving.',true);return;}const intent=zoneSaveIntent(selected,feature);if(intent==='replace'&&!window.confirm(`Replace the saved boundary for “${selected.name}”? Choose Cancel, then New zone, to create a separate microzone instead.`)){status('Update cancelled. Choose New zone to save this boundary as a separate microzone.');return;}try{const id=await request('editor/rpc/save_zone',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({p_name:$('#name').value.trim(),p_description:$('#description').value,p_zone_type:$('#zone-type').value,p_access_scope:$('#access-scope').value,p_geometry:feature.geometry,p_id:selected?.id||null,p_revision:selected?.revision||null})});await refresh();const saved=zones.find(z=>z.id===id);if(saved)openZone(saved);status(intent==='create'?'Microzone created. Choose New zone before drawing another boundary.':'Microzone updated.');}catch(err){status(err.message,true);}});
$('#export').addEventListener('click',()=>{if(!selected||dirty){status('Save your changes before exporting.',true);return;}const blob=new Blob([JSON.stringify({type:'FeatureCollection',features:[{type:'Feature',id:selected.id,properties:{name:selected.name,description:selected.description,tenant_id:selected.tenant_id||defaultTenantID,zone_type:selected.zone_type||'residential',access_scope:selected.access_scope||'tenant',revision:selected.revision},geometry:selected.geometry}]},null,2)],{type:'application/geo+json'});const url=URL.createObjectURL(blob);const a=document.createElement('a');a.href=url;a.download=`microzone-${selected.id}.geojson`;a.click();URL.revokeObjectURL(url);});
ensureSession().then((session) => { if (session) { refresh(); refreshSnapshots(); } });
