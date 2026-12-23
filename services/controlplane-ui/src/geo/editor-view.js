export const editorView = `
<a class="geo-skip-link" href="#map">Skip to map</a>
<header class="geo-editor-header">
  <div class="brand"><span class="brand-mark" aria-hidden="true">◈</span><span>GEO-ZONE</span></div>
  <h1>Microzone editor</h1>
  <button id="sign-out" class="text-button" type="button">Sign out</button>
</header>
<main class="geo-workspace" data-panel="">
  <div id="map" aria-label="Interactive map" tabindex="-1"></div>
  <div class="geo-map-start">
    <div role="group" aria-label="Map controls">
      <button id="show-zones" class="secondary" type="button" aria-controls="zones-panel" aria-expanded="false"><span aria-hidden="true">☰</span> Zones</button>
      <button class="secondary" type="button" data-current-location><span aria-hidden="true">◎</span> Current location</button>
    </div>
    <div id="boundary-actions" role="group" aria-label="Map editing tools" hidden>
      <button id="new" class="primary" type="button" disabled><span aria-hidden="true">＋</span> New zone</button>
      <button id="draw" class="secondary" type="button" disabled>Draw</button>
      <button id="edit" class="secondary" type="button" disabled>Edit vertices</button>
      <button id="clear" class="secondary geo-clear" type="button" disabled>Clear</button>
    </div>
  </div>
  <div class="geo-map-context">
    <p id="coordinate-status" class="geo-feedback" role="status"></p>
    <p id="map-status" class="geo-feedback" role="status"></p>
    <div id="draw-controls" class="geo-context-card" hidden>
      <p id="draw-help" role="status"></p>
      <div role="group" aria-label="Boundary drawing">
        <button id="cancel-draw" class="secondary" type="button">Cancel</button>
        <button id="undo" class="secondary" type="button" disabled>Undo</button>
        <button id="finish" class="primary" type="button" disabled>Finish boundary</button>
      </div>
    </div>
    <div id="zone-summary" class="geo-context-card" hidden>
      <div class="geo-summary-row">
        <div class="geo-summary-label"><strong id="zone-name"></strong><span id="zone-state"></span></div>
        <button id="show-details" class="secondary" type="button" aria-controls="details-panel" aria-expanded="false">Details</button>
      </div>
    </div>
  </div>
  <aside id="zones-panel" class="geo-panel" aria-labelledby="zones-heading" hidden>
    <div class="geo-panel-heading">
      <h2 id="zones-heading" tabindex="-1">Zones</h2>
      <button class="secondary geo-panel-close" type="button" aria-label="Close Zones">×</button>
    </div>
    <div class="geo-panel-body">
      <section class="geo-coordinates" aria-labelledby="coordinate-heading">
        <h3 id="coordinate-heading">Latitude and longitude</h3>
        <form id="navigate">
          <label for="coordinates">Coordinates</label>
          <input id="coordinates" type="text" placeholder="12.9716, 77.5946" autocomplete="off" spellcheck="false" aria-describedby="coordinate-help coordinate-error" required>
          <p id="coordinate-help">Separate latitude and longitude with a comma or space.</p>
          <p id="coordinate-error" class="geo-inline-feedback" role="status"></p>
          <div class="actions">
            <button class="secondary" type="submit">Show on map</button>
            <button class="secondary" type="button" data-current-location><span aria-hidden="true">◎</span> Current location</button>
          </div>
        </form>
      </section>
      <section aria-labelledby="saved-zones-heading">
        <div class="section-heading">
          <h3 id="saved-zones-heading">Saved zones</h3>
          <button id="refresh" class="text-button" type="button">Refresh</button>
        </div>
        <nav class="registry-links" aria-label="Geo records">
          <a class="registry-link" href="/geo/zones">Registry</a>
          <a class="registry-link" href="/geo/snapshots">Snapshots</a>
        </nav>
        <label class="sr-only" for="search">Search saved zones</label>
        <input id="search" type="search" placeholder="Search by name or ID">
        <p id="zones-status" class="geo-inline-feedback" role="status">Loading zones…</p>
        <div id="zones" class="zone-list"></div>
      </section>
    </div>
  </aside>
  <aside id="details-panel" class="geo-panel" aria-labelledby="details-heading" hidden>
    <div class="geo-panel-heading">
      <h2 id="details-heading" tabindex="-1">Zone details</h2>
      <button class="secondary geo-panel-close" type="button" aria-label="Close zone details">×</button>
    </div>
    <form id="save">
      <div class="geo-panel-body">
        <div class="section-heading geo-detail-title">
          <h3 id="editor-title">New microzone</h3>
          <span class="badge" id="state">UNSAVED</span>
        </div>
        <label for="name">Microzone name<input id="name" maxlength="120" placeholder="e.g. Riverside community" required></label>
        <label for="description">Description <span class="optional">optional</span><textarea id="description" rows="2" placeholder="Add a note about this area"></textarea></label>
        <fieldset class="zone-context">
          <legend>Zone classification</legend>
          <label for="zone-type">Type<select id="zone-type" aria-describedby="zone-type-help"><option value="residential">Residential</option><option value="commercial">Commercial</option></select></label>
          <p id="zone-type-help" class="field-help">Choose Commercial only when this area has been authorized as commercial.</p>
          <label for="access-scope">Access scope<select id="access-scope" aria-describedby="access-scope-help"><option value="platform_shared">Platform-shared</option><option value="operator">Operator-only</option></select></label>
          <p id="access-scope-help" class="field-help">Choose Operator-only to restrict access.</p>
        </fieldset>
        <p id="metrics" class="metrics"></p>
        <details><summary>View vertices</summary><pre id="vertices">No vertices yet.</pre></details>
      </div>
      <div class="geo-panel-footer">
        <p id="status" role="status"></p>
        <div class="actions">
          <button id="save-zone" type="submit" class="primary">Save microzone</button>
          <button id="export" type="button" class="secondary">Export GeoJSON</button>
        </div>
      </div>
    </form>
  </aside>
</main>`;
