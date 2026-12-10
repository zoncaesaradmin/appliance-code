import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useNearbyProviderZonities } from "../commerce/useNearbyProviderZonities";
import type { ProviderSummary, ProviderZonitySearch } from "./api/types";
import { hasEnabledParticipation, useProviderOfferings } from "./useOfferings";

export function ProviderZonitiesPage({ provider }: { provider: ProviderSummary }) {
  const search = provider.settings?.zonities?.search;
  const { catalog } = useProviderOfferings(provider.id);
  const menus = catalog.data?.filter(offering => offering.menu_enabled && offering.enabled &&
    !offering.participation?.suspended && hasEnabledParticipation(offering));

  return <section className="mobile-workspace__page">
    <h1>Zonities</h1>
    {search ? <NearbyZonities provider={provider.id} search={search} /> : <div className="workspace-actions">
      <ResourceLink href="/provider/settings">Set a provider location and serving radius</ResourceLink>
    </div>}
    <ResourceState {...catalog} label="offering menus" />
    {!!menus?.length && !catalog.error && <section className="offering-menu-stack" aria-labelledby="provider-coverage-heading">
      <h2 id="provider-coverage-heading">Offering menu coverage</h2>
      <ul className="provider-resource-list">
        {menus.map(offering => <li className="workspace-resource" key={offering.slug}>
          <ResourceLink href={`/provider/dashboard/${offering.slug}/zonities`}>{offering.name}</ResourceLink>
        </li>)}
      </ul>
    </section>}
  </section>;
}

function NearbyZonities({ provider, search }: { provider: string; search: ProviderZonitySearch }) {
  const { resource, options, hasMore, loadMore, loadingMore, pageError } = useNearbyProviderZonities(provider, search);
  return <section className="offering-menu-stack" aria-labelledby="provider-nearby-heading">
    <h2 id="provider-nearby-heading">Nearby zonities · {resource.data?.radius_km ?? search.radius_km} km</h2>
    <ResourceState {...resource} label="nearby zonities" />
    {!!options.length && <ul className="provider-resource-list">
      {options.map(zone => <li className="workspace-resource provider-resource-row" key={zone.id}>
        <strong>{zone.name}</strong>
        {zone.distance_km !== undefined && <span className="workspace-muted">{zone.distance_km.toFixed(1)} km</span>}
      </li>)}
    </ul>}
    {resource.data?.total === 0 && !resource.error && <p>No zonities in this search range.</p>}
    {hasMore && !resource.error && <div><button type="button" className="button button--secondary" disabled={loadingMore || resource.refreshing} onClick={loadMore}>More zonities</button></div>}
    {pageError && <p role="alert">{pageError}</p>}
  </section>;
}
