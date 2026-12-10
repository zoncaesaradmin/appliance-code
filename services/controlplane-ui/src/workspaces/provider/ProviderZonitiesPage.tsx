import { ResourceLink } from "../../platform/ResourceLink";
import { RowActionsMenu } from "../../components/RowActionsMenu";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, type Zonity } from "../commerce/api";
import { useNearbyProviderZonities } from "../commerce/useNearbyProviderZonities";
import type { CatalogOffering, ProviderSummary, ProviderZonitySearch } from "./api/types";
import { offeringStatus } from "./OfferingRow";
import { isEnabledMenuOffering, useProviderOfferings } from "./useOfferings";

export function ProviderZonitiesPage({ provider }: { provider: ProviderSummary }) {
  const search = provider.settings?.zonities?.search;
  return <section className="mobile-workspace__page">
    <h1>Zonities we serve</h1>
    {search ? <ProviderZonityList providerID={provider.id} search={search} /> : <div className="workspace-actions">
      <ResourceLink href="/provider/settings">Set a provider location and serving radius</ResourceLink>
    </div>}
  </section>;
}

function ProviderZonityList({ providerID, search }: { providerID: string; search: ProviderZonitySearch }) {
  const { catalog, canManage } = useProviderOfferings(providerID);
  const { resource, options, hasMore, loadMore, loadingMore, pageError } = useNearbyProviderZonities(providerID, search);
  const coverage = useResource(signal => commerceAPI.providerZonityCoverage(providerID, signal), {
    key: ["provider", "zonity-coverage", providerID, search.latitude, search.longitude, search.radius_km], staleTime: 0
  });
  const action = useAction();
  const offerings = catalog.data?.filter(offering => offering.menu_enabled && (offering.enabled || offering.participation)) ?? [];
  const configured = new Map<string, Set<string>>();
  for (const entry of coverage.data?.enabled ?? []) {
    const slugs = configured.get(entry.zonity_id) ?? new Set<string>();
    slugs.add(entry.offering_slug);
    configured.set(entry.zonity_id, slugs);
  }

  function setEnabled(zoneID: string, slug: string, enabled: boolean) {
    if (action.working || coverage.error || !canManage) return;
    void action.run(() => commerceAPI.setProviderZonityCoverage({ provider_id: providerID, zonity_id: zoneID, offering_slug: slug, enabled }), async () => {
      await coverage.invalidate([["provider", "menu", providerID, slug]], false);
      return coverage.reconcile();
    }, "Coverage saved.", coverage.retry);
  }

  function setServing(zoneID: string, serving: boolean) {
    if (action.working || coverage.error || !canManage) return;
    void action.run(() => commerceAPI.setZonityServing(providerID, zoneID, serving), async () => {
      await coverage.invalidate([["provider", "menu", providerID]], false);
      return coverage.reconcile();
    }, serving ? "Serving started." : "Serving stopped.", coverage.retry);
  }

  const ready = !!coverage.data && !!catalog.data && !coverage.error && !catalog.error;
  const nearbyIDs = new Set(options.map(zone => zone.id));
  const outside = coverage.data?.outside_range.filter(zone => !nearbyIDs.has(zone.id)).sort((a, b) =>
    (a.distance_km ?? Infinity) - (b.distance_km ?? Infinity) || a.id.localeCompare(b.id)) ?? [];
  const zonities = [...options, ...outside];
  const disabled = action.working || !canManage || coverage.refreshing;
  const serving = new Map(coverage.data?.zonities?.map(zone => [zone.zonity_id, zone.serving]) ?? []);
  return <div className="offering-menu-stack">
    <ResourceState {...resource} label="nearby zonities" />
    <ResourceState {...catalog} label="offerings" />
    <ResourceState {...coverage} label="zonity coverage" />
    {ready && !!zonities.length && <ul className="provider-resource-list" aria-label="Zonities">
      {zonities.map(zone => <ZonityCoverageRow key={zone.id} zone={zone} offerings={offerings} configured={configured.get(zone.id)}
        serving={serving.get(zone.id) !== false} disabled={disabled} onToggle={(slug, enabled) => setEnabled(zone.id, slug, enabled)}
        onServing={(next) => setServing(zone.id, next)} />)}
    </ul>}
    {ready && resource.data?.total === 0 && !resource.error && !zonities.length && <p>No zonities in this search range.</p>}
    {ready && hasMore && !resource.error && <div><button type="button" className="button button--secondary" disabled={loadingMore || resource.refreshing} onClick={loadMore}>More zonities</button></div>}
    {pageError && <p role="alert">{pageError}</p>}
    {action.error && <p className="workspace-feedback workspace-feedback--error" role="alert">{action.error}</p>}
    {action.message && <span className="sr-only" role="status">{action.message}</span>}
  </div>;
}

function ZonityCoverageRow({ zone, offerings, configured, serving, disabled, onToggle, onServing }: {
  zone: Zonity; offerings: CatalogOffering[]; configured?: Set<string>; serving: boolean; disabled: boolean;
  onToggle: (slug: string, enabled: boolean) => void;
  onServing: (serving: boolean) => void;
}) {
  const enabledCount = offerings.filter(offering => configured?.has(offering.slug) && isEnabledMenuOffering(offering)).length;
  return <li className="workspace-resource provider-zonity-card">
    <div className="provider-zonity-card__row">
    <details>
      <summary className="provider-zonity-card__summary">
        <strong>{zone.name}</strong>
        <span className={`provider-offering-row__status ${serving && enabledCount ? "workspace-status--success" : "workspace-muted"}`} aria-hidden="true">{serving ? enabledCount : "Stopped"}</span>
        <span className="sr-only">{serving ? `${enabledCount} enabled ${enabledCount === 1 ? "offering" : "offerings"}` : "Not serving"}</span>
      </summary>
      {offerings.length ? <ul className="offering-menu-list provider-zonity-card__offerings" aria-label={`Offerings in ${zone.name}`}>
        {offerings.map(offering => {
          const enabled = configured?.has(offering.slug) ?? false;
          const available = isEnabledMenuOffering(offering);
          const status = offeringStatus(offering);
          return <li className="offering-menu-row" key={offering.slug}>
            <div><strong>{offering.name}</strong>{!available && <p className="workspace-muted">{status.label === "Approved" ? "Enable offering first" : status.label}</p>}</div>
            <ToggleSwitch name={`${offering.name} in ${zone.name}`} enabled={enabled} disabled={disabled || !serving || (!available && !enabled)}
              onChange={() => onToggle(offering.slug, !enabled)} showState={false} />
          </li>;
        })}
      </ul> : <p className="workspace-muted provider-zonity-card__offerings">No offerings are available.</p>}
    </details>
    <RowActionsMenu label={`Actions for ${zone.name}`} actions={[{ id: "serving", label: serving ? "Stop serving" : "Start serving", disabled, onSelect: () => onServing(!serving) }]} />
    </div>
  </li>;
}
