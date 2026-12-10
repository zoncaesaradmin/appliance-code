import { ProviderMenuContent } from "../commerce/ProviderMenu";
import { ResourceState } from "./components";
import { useProviderOrderStatistics } from "./orderStatistics";
import { isEnabledMenuOffering, useProviderOfferings } from "./useOfferings";

export function ProviderMenusPage({ providerID }: { providerID: string }) {
  const { catalog } = useProviderOfferings(providerID);
  const availability = useProviderOrderStatistics(providerID);
  const menus = catalog.data?.filter(isEnabledMenuOffering);

  return <section className="mobile-workspace__page">
    <h1 className="sr-only">Offering menus</h1>
    <ResourceState {...availability} label="menu availability" />
    <ResourceState {...catalog} label="offerings" />
    {availability.data && !availability.error && !availability.data.commerce_enabled && <p className="workspace-muted">Offering menus are unavailable on this appliance.</p>}
    {availability.data?.commerce_enabled && !availability.error && menus && !catalog.error && (menus.length
      ? <ul className="provider-resource-list provider-menu-sections" aria-label="Offering menus">
        {menus.map(offering => <li className="workspace-resource provider-menu-card" key={offering.slug}>
          <ProviderMenuContent provider={providerID} slug={offering.slug} offeringName={offering.name} />
        </li>)}
      </ul>
      : <p className="workspace-muted">No offering menus are available.</p>)}
  </section>;
}
