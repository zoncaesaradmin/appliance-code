import { useId, useState } from "react";
import { Icon } from "../components/Icon";
import { ResourceLink } from "../platform/ResourceLink";
import { ServiceArtwork } from "./ServiceArtwork";
import "./dashboard.css";

export type ServiceTile = {
  id: string;
  title: string;
  path: string;
  documentLink?: boolean;
};

const initialTileCount = 6;

export function DashboardServices({ tiles }: { tiles: readonly ServiceTile[] }) {
  const headingID = useId();
  const gridID = useId();
  const [expanded, setExpanded] = useState(false);
  if (!tiles.length) return null;
  return <section className="workspace-resource dashboard-services" aria-labelledby={headingID}>
    <div className="dashboard-card-heading">
      <Icon name="service-grid" />
      <h2 id={headingID}>Products &amp; services</h2>
      {tiles.length > initialTileCount &&
        <button type="button" className="dashboard-services__toggle" aria-controls={gridID} aria-expanded={expanded}
          onClick={() => setExpanded(value => !value)}>{expanded ? "Show less" : "Show all"}</button>}
    </div>
    <ul className="dashboard-services__grid" id={gridID}>
      {(expanded ? tiles : tiles.slice(0, initialTileCount)).map(tile => {
        const Link = tile.documentLink ? "a" : ResourceLink;
        return <li key={tile.id}>
          <Link className="dashboard-service" href={tile.path}>
            <ServiceArtwork id={tile.id} />
            <span>{tile.title}</span>
          </Link>
        </li>;
      })}
    </ul>
  </section>;
}

export type DashboardMetric = { label: string; value: number };

export function DashboardSummary({ href, metrics, inlineMetrics = false }: {
  href: string; metrics: readonly DashboardMetric[]; inlineMetrics?: boolean;
}) {
  return <ResourceLink className="workspace-resource dashboard-summary" href={href}>
    <div className="dashboard-card-heading">
      <Icon name="files" />
      <h2>Activity</h2>
      <Icon name="chevron-right" className="dashboard-card-heading__end" />
    </div>
    {metrics.length > 0 && <dl className={inlineMetrics ? "dashboard-summary__metrics dashboard-summary__metrics--inline" : "dashboard-summary__metrics"}>
      {metrics.map(metric => <div key={metric.label}>
        <dt>{metric.label}</dt>
        <dd>{metric.value}</dd>
      </div>)}
    </dl>}
  </ResourceLink>;
}
