import React, { useEffect, useState } from "react";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { CatalogOffering, ProviderApplication, ProviderSummary } from "../client";

type OperatorData = {
  providers: ProviderSummary[];
  applications: ProviderApplication[];
  catalog: CatalogOffering[];
};

const emptyData: OperatorData = { providers: [], applications: [], catalog: [] };

function formatRequestDate(value: string): string {
  const date = new Date(value);
  return Number.isNaN(date.valueOf()) ? "Recently" : date.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export function OperatorHomePage(): React.JSX.Element {
  const [data, setData] = useState<OperatorData>(emptyData);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  async function loadWorkspace(): Promise<void> {
    setLoading(true);
    setError("");
    try {
      const [providers, applications, catalog] = await Promise.all([
        client.listOperatorProviders(),
        client.listProviderApplications(),
        client.listOfferingCatalog()
      ]);
      setData({ providers, applications, catalog });
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not load the operator dashboard.");
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadWorkspace();
  }, []);

  const pendingApplications = data.applications.filter((item) => item.status === "pending" || item.status === "needs-info");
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
          <button type="button" onClick={() => void loadWorkspace()}>Try again</button>
        </div>
      ) : null}

      <div className="operator-home__brief" aria-label="Operator Dashboard summary">
        <article className="operator-home__brief-lead">
          <span className="operator-home__eyebrow">OPEN WORK</span>
          <strong>{loading ? "—" : pendingApplications.length}</strong>
          <span>provider requests need a decision</span>
        </article>
        <article className="operator-home__brief-item">
          <span>Providers live</span>
          <strong>{loading ? "—" : data.providers.filter((item) => item.active).length}</strong>
          <small>approved and active</small>
        </article>
        <article className="operator-home__brief-item">
          <span>Offerings on</span>
          <strong>{loading ? "—" : enabledOfferings.length}</strong>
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
              <h2>Provider access</h2>
            </div>
            <button type="button" className="operator-link" onClick={() => navigate("/operator/providers/requests")}>Open queue <span aria-hidden="true">→</span></button>
          </div>
          {loading ? <p className="operator-home__muted">Checking the network…</p> : null}
          {!loading && pendingApplications.length === 0 ? <p className="operator-home__empty"><strong>Nothing is waiting.</strong><span>New provider applications will appear here when they arrive.</span></p> : null}
          {!loading && pendingApplications.length > 0 ? (
            <div className="operator-request-list">
              {pendingApplications.slice(0, 4).map((application) => (
                <button type="button" className="operator-request-row" key={application.id} onClick={() => navigate("/operator/providers/requests")}>
                  <span className="operator-request-row__marker" aria-hidden="true" />
                  <span className="operator-request-row__body">
                    <strong>{application.business_name}</strong>
                    <small>{application.status === "needs-info" ? "Information requested" : "New application"} · {formatRequestDate(application.requested_at)}</small>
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
            <span><strong>Review provider access</strong><small>Approve an application or ask for more information</small></span><span aria-hidden="true">↗</span>
          </button>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/offerings")}>
            <span><strong>Shape the service catalog</strong><small>Enable the services providers can claim</small></span><span aria-hidden="true">↗</span>
          </button>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/providers")}>
            <span><strong>Check provider network</strong><small>See approved providers and current status</small></span><span aria-hidden="true">↗</span>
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
