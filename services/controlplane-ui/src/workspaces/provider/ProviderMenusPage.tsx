import { ProviderMenuContent } from "../commerce/ProviderMenu";
import { ResourceLink } from "../../platform/ResourceLink";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import type { ProviderSummary } from "./api/types";
import { ResourceState } from "./components";
import { isEnabledMenuOffering, useProviderOfferings } from "./useOfferings";

export function ProviderMenusPage({ provider }: { provider: ProviderSummary }) {
  const { catalog } = useProviderOfferings(provider.id);
  const menus = catalog.data?.filter(isEnabledMenuOffering);

  return <section className="workspace-page">
    <WorkspacePageHeading title="Menus">
      {provider.provider_type !== "internal" && <ResourceLink className="workspace-inline-link" href="/provider/zonities">Zonities we serve</ResourceLink>}
    </WorkspacePageHeading>
    <ResourceState {...catalog} label="menus"
      empty={menus?.length === 0 ? "No menus are enabled." : undefined} />
    {!!menus?.length && <ul className="provider-resource-list provider-menu-sections" aria-label="Menus">
        {menus.map(offering => <li className="workspace-resource provider-menu-card" key={offering.slug}>
          <ProviderMenuContent provider={provider.id} slug={offering.slug} offeringName={offering.name}
            catalogUnconfirmed={!!catalog.error || catalog.refreshing} />
        </li>)}
      </ul>}
  </section>;
}
