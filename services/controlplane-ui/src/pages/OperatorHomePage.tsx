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

  useEffect(() => {
    let cancelled = false;
    void Promise.all([
      client.listOperatorProviders(),
      client.listProviderApplications(),
      client.listOfferingCatalog()
    ]).then(([providers, applications, catalog]) => {
      if (!cancelled) setData({ providers, applications, catalog });
    }).catch((reason) => {
      if (!cancelled) setError(reason instanceof Error ? reason.message : "Could not load the operator workspace.");
    }).finally(() => {
      if (!cancelled) setLoading(false);
    });
    return () => { cancelled = true; };
  }, []);

  const pendingApplications = data.applications.filter((item) => item.status === "pending" || item.status === "needs-info");
  const enabledOfferings = data.catalog.filter((item) => item.enabled);

  return (
    <section className="operator-home">
      <div className="operator-home__hero">
        <div>
          <span className="operator-home__eyebrow">SERVICE NETWORK / TODAY</span>
          <h1>Keep the local network moving.</h1>
          <p>Review provider access, keep the offering catalog current, and make sure every service is ready for the communities it serves.</p>
        </div>
        <div className="operator-home__hero-note">
          <span className="operator-home__signal-dot" aria-hidden="true" />
          <div>
            <strong>Operator workspace</strong>
            <span>Application operations only</span>
          </div>
        </div>
      </div>

      {error ? <div className="operator-home__error" role="alert">{error}</div> : null}

      <div className="operator-home__signals" aria-label="Operator workspace summary">
        <article className="operator-signal operator-signal--accent">
          <span>Needs review</span>
          <strong>{loading ? "—" : pendingApplications.length}</strong>
          <small>provider requests</small>
        </article>
        <article className="operator-signal">
          <span>Provider network</span>
          <strong>{loading ? "—" : data.providers.filter((item) => item.active).length}</strong>
          <small>active providers</small>
        </article>
        <article className="operator-signal">
          <span>Service catalog</span>
          <strong>{loading ? "—" : enabledOfferings.length}</strong>
          <small>enabled offerings</small>
        </article>
      </div>

      <div className="operator-home__work-grid">
        <section className="operator-work-panel operator-work-panel--queue">
          <div className="operator-work-panel__heading">
            <div>
              <span className="operator-home__eyebrow">WORK QUEUE</span>
              <h2>Provider requests</h2>
            </div>
            <button type="button" className="operator-link" onClick={() => navigate("/operator/providers/requests")}>View all <span aria-hidden="true">→</span></button>
          </div>
          {loading ? <p className="operator-home__muted">Loading the provider queue…</p> : null}
          {!loading && pendingApplications.length === 0 ? <p className="operator-home__muted">No provider requests need your attention.</p> : null}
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
          <span className="operator-home__eyebrow">OPERATOR MOVES</span>
          <h2>What do you want to do?</h2>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/providers/requests")}>
            <span><strong>Review provider requests</strong><small>Approve access or request more information</small></span><span aria-hidden="true">↗</span>
          </button>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/offerings")}>
            <span><strong>Configure offerings</strong><small>Enable services providers can claim</small></span><span aria-hidden="true">↗</span>
          </button>
          <button type="button" className="operator-action" onClick={() => navigate("/operator/providers")}>
            <span><strong>Browse provider network</strong><small>See approved providers and current status</small></span><span aria-hidden="true">↗</span>
          </button>
        </section>
      </div>

      <div className="operator-home__footer-note">
        <span className="operator-home__footer-rule" aria-hidden="true" />
        <p>Provider access and service coverage are managed separately. A provider can be active without serving a Zonity yet.</p>
      </div>
    </section>
  );
}
