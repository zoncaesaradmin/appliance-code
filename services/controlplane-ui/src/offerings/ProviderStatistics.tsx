import { ResourceLink } from "../platform/ResourceLink";
import type { ComponentType } from "react";
import "./provider-statistics.css";

export type OfferingMetric = {
  id: string;
  label: string;
  value: number;
};

export type ProviderOfferingStatistics = {
  summary: readonly OfferingMetric[];
  groups: readonly { id: string; title: string; metrics: readonly DetailMetric[] }[];
};

type DetailMetric = OfferingMetric & { breakdown?: readonly DetailMetric[]; href?: string };

/** Each module chooses the metrics, status labels and reporting periods it can support. */
export type ProviderOfferingDashboard = {
  loadStatistics: (providerID: string, signal: AbortSignal) => Promise<ProviderOfferingStatistics>;
  Summary?: ComponentType<{ statistics: ProviderOfferingStatistics }>;
  Detail?: ComponentType<{ statistics: ProviderOfferingStatistics }>;
};

const formatCount = new Intl.NumberFormat();

export function OfferingMetrics(props: { metrics: readonly OfferingMetric[] }) {
  if (!props.metrics.length) return null;
  return (
    <dl className="offering-metrics">
      {props.metrics.map((metric) => (
        <div className="offering-metrics__item" key={metric.id}>
          <dt>{metric.label}</dt>
          <dd>{formatCount.format(metric.value)}</dd>
        </div>
      ))}
    </dl>
  );
}

export function OfferingStatisticsDetail({ statistics }: { statistics: ProviderOfferingStatistics }) {
  return (
    <div className="offering-statistics">
      {statistics.groups.map((group) => (
        <section className="mobile-workspace__section offering-statistics__group" key={group.id}>
          <h2>{group.title}</h2>
          <StatisticsRows metrics={group.metrics} />
        </section>
      ))}
    </div>
  );
}

function StatisticsRows({ metrics }: { metrics: readonly DetailMetric[] }) {
  return (
    <ul className="offering-statistics__rows">
      {metrics.map((metric) => (
        <li key={metric.id}>
          {metric.breakdown?.length ? (
            <details className="offering-statistics__breakdown">
              <summary className="offering-statistics__row">
                <StatisticValue metric={metric} />
              </summary>
              <StatisticsRows metrics={metric.breakdown} />
            </details>
          ) : metric.href ? (
            <ResourceLink className="offering-statistics__row" href={metric.href}><StatisticValue metric={metric} /></ResourceLink>
          ) : (
            <div className="offering-statistics__row">
              <StatisticValue metric={metric} />
            </div>
          )}
        </li>
      ))}
    </ul>
  );
}

function StatisticValue({ metric }: { metric: OfferingMetric }) {
  return (
    <>
      <span className="offering-statistics__label">{metric.label}</span>
      <strong className="offering-statistics__value">{formatCount.format(metric.value)}</strong>
    </>
  );
}
