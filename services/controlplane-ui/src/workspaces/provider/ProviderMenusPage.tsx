import { ProviderMenuContent } from "../commerce/ProviderMenu";
import { ResourceLink } from "../../platform/ResourceLink";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import type { ProviderSummary } from "./api/types";
import { ResourceState } from "./components";
import { isEnabledMenuOffering, useProviderOfferings } from "./useOfferings";

export function ProviderMenusPage({ provider }: { provider: ProviderSummary }) {
  const { catalog } = useProviderOfferings(provider.id);
  const menus = catalog.data?.filter(isEnabledMenuOffering);

  return <section className="mobile-workspace__page">
    <WorkspacePageHeading title="Offering menus" scope={{ label: "Business", name: provider.name }}>
      {provider.provider_type !== "internal" && <ResourceLink className="workspace-inline-link" href="/provider/zonities">Zonities we serve</ResourceLink>}
    </WorkspacePageHeading>
    <ResourceState {...catalog} label="offerings" />
    {menus && (menus.length
      ? <ul className="provider-resource-list provider-menu-sections" aria-label="Offering menus">
        {menus.map(offering => <li className="workspace-resource provider-menu-card" key={offering.slug}>
          <ProviderMenuContent provider={provider.id} slug={offering.slug} offeringName={offering.name}
            catalogUnconfirmed={!!catalog.error || catalog.refreshing} />
        </li>)}
      </ul>
      : !catalog.error && !catalog.refreshing && <p className="workspace-muted">No offering menus are enabled for this provider.</p>)}
  </section>;
}
