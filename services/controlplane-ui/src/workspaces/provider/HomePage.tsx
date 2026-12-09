import type { ProviderSummary } from "./api/types";
import { EnabledOfferingsPage } from "./EnabledOfferingsPage";

export function ProviderHomePage({ provider }: { provider: ProviderSummary }) {
  return (
    <section className="mobile-workspace__page">
      <header>
        <h1>Dashboard</h1>
        <p>{provider.name}</p>
      </header>
      <EnabledOfferingsPage providerID={provider.id} dashboard />
    </section>
  );
}
