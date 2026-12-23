import { lazy, Suspense, useState, type Dispatch, type SetStateAction } from "react";
import type { MapLocation } from "../../components/LocationMap";
import { readCurrentLocation } from "../../lib/currentLocation";
import { SettingsForm, type SettingsEdits } from "../../platform/components/SettingsForm";
import { WorkspaceBack } from "../../platform/components/WorkspaceBack";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { TimeZoneField } from "../../platform/components/TimeZoneField";
import { useAction } from "../../platform/useResource";
import { providerClient } from "./api/provider";
import { settingsSchema, validate } from "./api/provider-settings-schema.generated.mjs";
import { ActionFeedback } from "./components";
import { useProviderContext } from "./ProviderContext";
import { providerWorkspaceBack } from "./routes";

const LocationMap = lazy(() => import("../../components/LocationMap").then(module => ({ default: module.LocationMap })));
const searchPath = "/zonities/search";
const latitudePath = `${searchPath}/latitude`;
const longitudePath = `${searchPath}/longitude`;
const timeZonePath = "/business/time_zone";
// The world view is a map starting point. It is never a selected location.
const worldView = { latitude: 0, longitude: 0 };

type MapPick = { center: MapLocation; zoom?: number; selected?: MapLocation };

export function ProviderSettingsPage({ fromCoverage, edits, setEdits }: {
  fromCoverage: boolean; edits: SettingsEdits; setEdits: Dispatch<SetStateAction<SettingsEdits>>;
}) {
  const { provider, canManage, role, updateSettings, refresh } = useProviderContext();
  const save = useAction();
  const location = useAction();
  const [mapPick, setMapPick] = useState<MapPick>();
  const [showLocationError, setShowLocationError] = useState(false);

  return <section className="workspace-page">
    {fromCoverage && provider && !mapPick
      ? <WorkspacePageHeading title="Settings" back={<WorkspaceBack spa disabled={save.working || location.working}
        {...providerWorkspaceBack(provider.id, "/provider/zonities", "Back to zonities we serve")} />} />
      : <h1>Settings</h1>}
    {provider?.active && role === "provider-admin" ? <SettingsForm
      schema={settingsSchema}
      value={provider.settings ?? {}}
      validate={validate}
      edits={edits}
      onEdit={(path, value) => setEdits(current => ({ ...current, [path]: value }))}
      disabled={!canManage || save.working || location.working}
      saveDisabled={!!mapPick}
      onSave={settings => {
        void save.run(() => providerClient.updateSettings(provider.id, settings), updated => {
          updateSettings(provider.id, updated);
          setEdits(current => current === edits ? {} : current);
        }, "Settings saved.", refresh);
      }}
      renderGroup={({ path, draft, errors, setField, renderField }) => {
        if (path === "/business") return <TimeZoneField label="Business time zone" value={String(draft[timeZonePath] ?? "")}
          error={errors[timeZonePath]} onChange={value => setField(timeZonePath, value.trim())} />;
        if (path === "/zonities") return renderField("search");
        if (path !== searchPath) return undefined;
        const latitude = draft[latitudePath];
        const longitude = draft[longitudePath];
        const current = typeof latitude === "number" && typeof longitude === "number" ? { latitude, longitude } : undefined;
        const shown = mapPick?.selected ?? current;
        const invalid = Boolean(errors[latitudePath] || errors[longitudePath]);
        const apply = (next: MapLocation) => {
          setField(latitudePath, next.latitude);
          setField(longitudePath, next.longitude);
        };

        return <>
          <fieldset className="settings-form__group provider-location" aria-invalid={invalid || undefined} tabIndex={-1}>
            <legend>Provider location</legend>
            {shown ? <dl className="workspace-details provider-location__coordinates">
              <div><dt>Latitude</dt><dd>{shown.latitude.toFixed(6)}°</dd></div>
              <div><dt>Longitude</dt><dd>{shown.longitude.toFixed(6)}°</dd></div>
            </dl> : <p className="workspace-muted">No location selected.</p>}
            {mapPick ? <>
              <Suspense fallback={<p role="status">Loading map…</p>}>
                <LocationMap location={mapPick.selected ?? mapPick.center} defaultZoom={mapPick.zoom}
                  interactive label="Provider location map" markerLabel="Map pin"
                  onSelect={selected => setMapPick(pick => pick && { ...pick, selected })} />
              </Suspense>
              <div className="workspace-actions">
                <button className="button button--primary" type="button" disabled={!mapPick.selected} onClick={() => {
                  if (!mapPick.selected) return;
                  apply(mapPick.selected);
                  setMapPick(undefined);
                }}>Use this location</button>
                <button className="button button--secondary" type="button" onClick={() => setMapPick(undefined)}>Cancel</button>
              </div>
            </> : <div className="workspace-actions">
              <button className="button button--secondary" type="button" onClick={() => {
                setShowLocationError(true);
                void location.run(readCurrentLocation, apply, "");
              }}>Use current location</button>
              <button className="button button--secondary" type="button" onClick={() => {
                setShowLocationError(false);
                setMapPick(current ? { center: current, selected: current } : { center: worldView, zoom: 2 });
              }}>Choose on map</button>
            </div>}
            {invalid && <p className="settings-form__error">Choose a provider location.</p>}
            {location.working && <p role="status">Reading location…</p>}
            {showLocationError && <ActionFeedback {...location} working={false} />}
          </fieldset>
          {renderField("radius_km", "Serving area radius (km)")}
        </>;
      }}
    >
      <ActionFeedback {...save} temporarySuccess />
    </SettingsForm> : <p>Only provider admins can manage these settings.</p>}
  </section>;
}
