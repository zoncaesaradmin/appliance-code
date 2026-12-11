import { ProviderMenuContent } from "../commerce/ProviderMenu";
import { ResourceState } from "./components";
import { isEnabledMenuOffering, useProviderOfferings } from "./useOfferings";

export function ProviderMenusPage({ providerID }: { providerID: string }) {
  const { catalog } = useProviderOfferings(providerID);
  const menus = catalog.data?.filter(isEnabledMenuOffering);

  return <section className="mobile-workspace__page">
    <h1 className="sr-only">Offering menus</h1>
    <ResourceState {...catalog} label="offerings" />
    {menus && !catalog.error && (menus.length
      ? <ul className="provider-resource-list provider-menu-sections" aria-label="Offering menus">
        {menus.map(offering => <li className="workspace-resource provider-menu-card" key={offering.slug}>
          <ProviderMenuContent provider={providerID} slug={offering.slug} offeringName={offering.name} />
        </li>)}
      </ul>
      : <p className="workspace-muted">No offering menus are enabled for this provider.</p>)}
  </section>;
}
