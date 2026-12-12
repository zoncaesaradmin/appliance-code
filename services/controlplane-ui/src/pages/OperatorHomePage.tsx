import { EmptyState } from "../components";
import { ResourceLink } from "../platform/ResourceLink";
import { ResourceState } from "../platform/components/AsyncFeedback";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { useResource } from "../platform/useResource";
import { operatorClient } from "../workspaces/operator/api";
import { operatorResources } from "../workspaces/operator/resources";
import "../workspaces/operator/overview.css";

const shortcuts = [
  { href: "/operator/providers", title: "Providers", detail: "View providers and manage Zonity administrators." },
  { href: "/operator/offerings", title: "Offering catalog", detail: "Set service availability by provider type." }
];

export function OperatorHomePage() {
  const overview = useResource(operatorClient.getOverview, { key: operatorResources.overview, staleTime: 15_000 });
  const { data, error, refreshing } = overview;
  const requests = data?.recent_pending_requests ?? [];

  return <section className="operator-workspace-page">
    <WorkspacePageHeading title="Overview" />
    <div className="operator-overview">
      <section className="operator-overview__section" aria-labelledby="overview-pending">
        <div className="operator-overview__queue-heading">
          <div className="operator-overview__queue-title">
            <h2 id="overview-pending">Pending requests</h2>
            {data && <span className="operator-overview__count">{data.pending_request_count.toLocaleString()}</span>}
          </div>
          <ResourceLink href="/operator/providers/requests" className="button button--primary">Open request queue</ResourceLink>
        </div>
        <ResourceState {...overview} label="overview" />
        {data && error && <p className="workspace-muted">Requests and counts are from the last successful load.</p>}
        {data && requests.length > 0 && <>
          {data.pending_request_count > requests.length &&
            <p className="workspace-muted">Showing the {requests.length} most recent requests.</p>}
          <ul className="workspace-list operator-workspace-list" aria-label="Recent pending offering requests">
            {requests.map(request => {
              const requestedAt = new Date(request.requested_at);
              return <li key={request.id} className="workspace-resource operator-overview__request">
                <div>
                  <strong>{request.provider_name || request.provider_id}</strong>
                  <p className="workspace-muted">{request.catalog_slug}</p>
                </div>
                {!Number.isNaN(requestedAt.valueOf()) && <time dateTime={request.requested_at} className="workspace-muted">
                  {requestedAt.toLocaleDateString(undefined, { month: "short", day: "numeric" })}
                </time>}
              </li>;
            })}
          </ul>
        </>}
        {data && requests.length === 0 && !error && !refreshing && <EmptyState message={data.pending_request_count === 0
          ? "No pending offering access requests."
          : "No recent requests to preview. Open the queue to review pending requests."} />}
      </section>
      <div className="operator-overview__aside">
        <nav className="operator-overview__section" aria-labelledby="overview-shortcuts">
          <h2 id="overview-shortcuts">Shortcuts</h2>
          <ul className="workspace-list operator-workspace-list">
            {shortcuts.map(({ href, title, detail }) => <li key={href}>
              <ResourceLink href={href} className="workspace-resource operator-overview__shortcut">
                <div>
                  <strong>{title}</strong>
                  <p className="workspace-muted">{detail}</p>
                </div>
                <span aria-hidden="true">→</span>
              </ResourceLink>
            </li>)}
          </ul>
        </nav>
        {data && <section className="operator-overview__section" aria-labelledby="overview-network">
          <h2 id="overview-network">Network summary</h2>
          <dl className="operator-overview__summary">
            <div>
              <dt>Active providers</dt>
              <dd>{data.provider_statistics_available && data.provider_count !== null
                ? data.provider_count.toLocaleString() : "Unavailable"}</dd>
            </div>
            <div>
              <dt>Enabled offerings</dt>
              <dd>{data.enabled_offering_count.toLocaleString()}</dd>
            </div>
          </dl>
        </section>}
      </div>
    </div>
  </section>;
}
