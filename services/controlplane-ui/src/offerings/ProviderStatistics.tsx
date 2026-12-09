import type { ComponentType } from "react";
import "./provider-statistics.css";

export type OfferingMetric = {
  id: string;
  label: string;
  value: number;
};

export type ProviderOfferingStatistics = {
  summary: readonly OfferingMetric[];
  groups: readonly { id: string; title: string; metrics: readonly OfferingMetric[] }[];
  reportingTimeZone?: string;
};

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
      {statistics.reportingTimeZone && <p>Reporting time zone: {statistics.reportingTimeZone}</p>}
      {statistics.groups.map((group) => (
        <section className="mobile-workspace__section" key={group.id}>
          <h2>{group.title}</h2>
          <OfferingMetrics metrics={group.metrics} />
        </section>
      ))}
    </div>
  );
}
