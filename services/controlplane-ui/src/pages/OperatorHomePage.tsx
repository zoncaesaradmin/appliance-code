import React from "react";
import { useResource } from "../platform/useResource";
import { collectPages } from "../platform/api/pagination";
import { operatorClient as client } from "../workspaces/operator/api";
import { navigate } from "../lib/navigate";
import type { CatalogOffering, OfferingAccessRequest } from "../offerings/contracts";
import type { components } from "../openapi-types";

type ProviderSummary = components["schemas"]["ProviderSummary"];

type OperatorData = {
  providers: ProviderSummary[];
  offeringAccessRequests: OfferingAccessRequest[];
  catalog: CatalogOffering[];
};

const emptyData: OperatorData = { providers: [], offeringAccessRequests: [], catalog: [] };

async function loadOverview(signal: AbortSignal): Promise<OperatorData> {
  const [providers, offeringAccessRequests, catalog] = await Promise.all([
    client.listOperatorProviders(signal),
    collectPages(async (cursor) => {
      const page = await client.listOperatorOfferingAccessRequests({ status: "pending", limit: 100, ...(cursor ? { cursor } : {}) }, signal);
      return { items: page.requests, nextCursor: page.next_cursor };
    }, signal),
    client.listOfferingCatalog(signal)
  ]);
  return { providers, offeringAccessRequests, catalog };
}

function formatRequestDate(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.valueOf()) ? "Recently" : date.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export function OperatorHomePage(): React.JSX.Element {
  const resource = useResource(loadOverview);
  const data = resource.data || emptyData;
  const hasData = !!resource.data;
  const { loading, error } = resource;

  const enabledOfferings = data.catalog.filter((item) => item.enabled);

  return (
    <section className="operator-home">
      <div className="operator-home__hero">
        <div>
          <span className="operator-home__eyebrow">OPERATOR DESK / TODAY</span>
          <h1>Make the next service ready.</h1>
          <p>Your working view of providers, offerings, and the communities they serve. Pick up the next item that needs a decision.</p>
        </div>
        <div className="operator-home__hero-note">
          <span className="operator-home__signal-dot" aria-hidden="true" />
          <div>
            <strong>Operator Dashboard</strong>
            <span>Provider operations only</span>
          </div>
        </div>
      </div>

      {error ? (
        <div className="operator-home__error" role="alert">
          <div>
            <strong>We couldn’t load your operator dashboard.</strong>
            <span>{error}</span>
          </div>
          <button type="button" onClick={resource.retry}>Try again</button>
        </div>
      ) : null}

      <div className="operator-home__brief" aria-label="Operator Dashboard summary">
        <article className="operator-home__brief-lead">
          <span className="operator-home__eyebrow">OPEN WORK</span>
          <strong>{!hasData ? "—" : data.offeringAccessRequests.length}</strong>
          <span>offering access requests need a decision</span>
        </article>
        <article className="operator-home__brief-item">
          <span>Providers live</span>
          <strong>{!hasData ? "—" : data.providers.filter((item) => item.active).length}</strong>
          <small>active provider profiles</small>
        </article>
        <article className="operator-home__brief-item">
          <span>Offerings on</span>
          <strong>{!hasData ? "—" : enabledOfferings.length}</strong>
          <small>ready for provider claims</small>
        </article>
        <button type="button" className="operator-home__brief-action" onClick={() => navigate("/operator/providers/requests")}>
          Open request queue <span aria-hidden="true">→</span>
        </button>
      </div>

      <div className="operator-home__work-grid">
        <section className="operator-work-panel operator-work-panel--queue">
          <div className="operator-work-panel__heading">
            <div>
              <span className="operator-home__eyebrow">NEXT UP</span>
              <h2>Offering access</h2>
            </div>
            <button type="button" className="operator-link" onClick={() => navigate("/operator/providers/requests")}>Open queue <span aria-hidden="true">→</span></button>
          </div>
          {loading ? <p className="operator-home__muted">Checking the network…</p> : null}
          {hasData && data.offeringAccessRequests.length === 0 ? <p className="operator-home__empty"><strong>Nothing is waiting.</strong><span>New offering access requests will appear here when providers ask to serve an enabled service.</span></p> : null}
          {hasData && data.offeringAccessRequests.length > 0 ? (
            <div className="operator-request-list">
              {data.offeringAccessRequests.slice(0, 4).map((request) => (
                <button type="button" className="operator-request-row" key={request.id} onClick={() => navigate("/operator/providers/requests")}>
                  <span className="operator-request-row__marker" aria-hidden="true" />
                  <span className="operator-request-row__body">
                    <strong>{request.provider_name || request.provider_id}</strong>
                    <small>{request.catalog_slug} · {formatRequestDate(request.requested_at)}</small>
                  </span>
                  <span className="operator-request-row__arrow" aria-hidden="true">→</span>
                </button>
              ))}
            </div>
          ) : null}
        </section>

        <section className="operator-work-panel operator-work-panel--moves">
          <span className="operator-home__eyebrow">SHORTCUTS</span>
          <h2>Keep the network ready</h2>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/providers/requests")}>
            <span><strong>Review offering access</strong><small>Approve or reject provider service requests</small></span><span aria-hidden="true">↗</span>
          </button>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/offerings")}>
            <span><strong>Shape the service catalog</strong><small>Enable the services providers can claim</small></span><span aria-hidden="true">↗</span>
          </button>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/providers")}>
            <span><strong>Check provider network</strong><small>See active provider profiles and current status</small></span><span aria-hidden="true">↗</span>
          </button>
        </section>
      </div>

      <div className="operator-home__footer-note">
        <span className="operator-home__footer-rule" aria-hidden="true" />
        <p>Access and coverage are separate decisions. A provider can be active before serving its first Zonity.</p>
      </div>
    </section>
  );
}
