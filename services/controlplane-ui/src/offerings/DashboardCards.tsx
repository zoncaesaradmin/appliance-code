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
  statisticsPath?: string;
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
          <Link className="dashboard-service" href={tile.path}
            aria-label={tile.documentLink ? undefined : `${tile.title} statistics`}>
            <ServiceArtwork id={tile.id} />
            <span>{tile.title}</span>
          </Link>
          {tile.statisticsPath &&
            <ResourceLink className="workspace-icon-control dashboard-service__statistics" href={tile.statisticsPath}
              aria-label={`${tile.title} statistics`}><Icon name="analyze" /></ResourceLink>}
        </li>;
      })}
    </ul>
  </section>;
}

export type DashboardMetric = { label: string; value: number };

export function DashboardSummary({ title, href, metrics }: {
  title: "Activity" | "Work"; href: string; metrics: readonly DashboardMetric[];
}) {
  return <ResourceLink className="workspace-resource dashboard-summary" href={href}>
    <div className="dashboard-card-heading">
      <Icon name="files" />
      <h2>{title}</h2>
      <Icon name="chevron-right" className="dashboard-card-heading__end" />
    </div>
    {metrics.length > 0 && <dl className={`dashboard-summary__metrics dashboard-summary__metrics--${title.toLowerCase()}`}>
      {metrics.map(metric => <div key={metric.label}>
        <dt>{metric.label}</dt>
        <dd>{metric.value}</dd>
      </div>)}
    </dl>}
  </ResourceLink>;
}
