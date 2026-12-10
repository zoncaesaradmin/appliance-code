import { ResourceLink } from "../../platform/ResourceLink";
import { SettingsForm } from "../../platform/components/SettingsForm";
import { useAction } from "../../platform/useResource";
import { providerClient } from "./api/provider";
import { settingsSchema, validate } from "./api/provider-settings-schema.generated.mjs";
import { ActionFeedback } from "./components";
import { useProviderContext } from "./ProviderContext";

export const providerSettingSections = Object.entries(settingsSchema.properties)
  .filter(([, group]) => group.type === "object")
  .map(([name, group]) => ({ name, label: group.title ?? name, path: `/provider/settings/${encodeURIComponent(name)}` }));

export function ProviderSettingsPage({ section }: { section: typeof providerSettingSections[number] }) {
  const isZonities = section.name === "zonities";
  const { provider, canManage, role, updateSettings, refresh } = useProviderContext();
  const save = useAction();
  const location = useAction();

  function readCurrentLocation(setCoordinates: (coords: GeolocationCoordinates) => void) {
    void location.run(() => new Promise<GeolocationCoordinates>((resolve, reject) => {
      if (!navigator.geolocation) {
        reject(new Error("Location is unavailable. Enter coordinates instead."));
        return;
      }
      navigator.geolocation.getCurrentPosition(
        position => resolve(position.coords),
        () => reject(new Error("Location could not be read. Enter coordinates instead.")),
        { timeout: 8000 }
      );
    }), setCoordinates, "");
  }

  return <section className="mobile-workspace__page">
    <div className="provider-settings">
      <ResourceLink href="/provider/settings">Settings</ResourceLink>
      <h1>{section.label}</h1>
      {provider?.active && role === "provider-admin" ? <SettingsForm
        schema={settingsSchema}
        section={section.name}
        value={provider.settings ?? {}}
        validate={validate}
        disabled={!canManage || save.working || location.working}
        saveLabel={isZonities ? "Save zonity settings" : "Save settings"}
        onSave={settings => {
          void save.run(() => providerClient.updateSettings(provider.id, settings), updated => {
            updateSettings(provider.id, updated);
          }, isZonities ? "Zonity settings saved." : "Settings saved.", refresh);
        }}
        beforeField={(path, setField) => isZonities && path === "/zonities/search/latitude" && <div>
          <button className="button button--secondary" type="button" onClick={() => readCurrentLocation(coords => {
            setField("/zonities/search/latitude", coords.latitude);
            setField("/zonities/search/longitude", coords.longitude);
          })}>Use current location</button>
        </div>}
      >
        {location.working && <p role="status">Reading location…</p>}
        <ActionFeedback {...location} working={false} />
        <ActionFeedback {...save} />
      </SettingsForm> : <p>Only provider admins can manage these settings.</p>}
    </div>
  </section>;
}
