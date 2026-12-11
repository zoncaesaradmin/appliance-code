import { lazy, Suspense, useState } from "react";
import type { MapLocation } from "../../components/LocationMap";
import { readCurrentLocation } from "../../lib/currentLocation";
import { useAction } from "../../platform/useResource";
import { ActionFeedback } from "./components";

const LocationMap = lazy(() => import("../../components/LocationMap").then(module => ({ default: module.LocationMap })));
const worldView = { latitude: 0, longitude: 0 };

export function ProviderZonityLocation({ location, onChange, disabled }: {
  location?: MapLocation;
  onChange: (location?: MapLocation) => void;
  disabled: boolean;
}) {
  const [map, setMap] = useState<{ pin?: MapLocation }>();
  const locate = useAction();
  return <>
    {map ? <>
      <Suspense fallback={<p role="status">Loading map…</p>}>
        <LocationMap location={map.pin ?? location ?? worldView} defaultZoom={location ? undefined : 2}
          interactive={!disabled} label="Zonity search map" markerLabel="Map pin" onSelect={pin => setMap({ pin })} />
      </Suspense>
      <div className="workspace-actions">
        <button type="button" className="button button--secondary" disabled={disabled || !map.pin} onClick={() => {
          onChange(map.pin);
          setMap(undefined);
        }}>Use this location</button>
        <button type="button" className="button button--secondary" disabled={disabled} onClick={() => setMap(undefined)}>Cancel map</button>
      </div>
    </> : <div className="workspace-actions">
      <button type="button" className="button button--secondary" disabled={disabled || locate.working} onClick={() => {
        void locate.run(readCurrentLocation, coords => onChange({ latitude: coords.latitude, longitude: coords.longitude }), "");
      }}>Use current location</button>
      <button type="button" className="button button--secondary" disabled={disabled || locate.working} onClick={() => setMap({})}>Choose on map</button>
      {location && <button type="button" className="button button--secondary" disabled={disabled || locate.working} onClick={() => onChange(undefined)}>Show all Zonities</button>}
    </div>}
    {locate.working && <p role="status">Reading location…</p>}
    <ActionFeedback {...locate} working={false} />
  </>;
}
