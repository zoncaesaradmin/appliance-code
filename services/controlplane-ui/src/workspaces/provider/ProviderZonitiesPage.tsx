import { useState } from "react";
import { Icon } from "../../components/Icon";
import { ResourceLink } from "../../platform/ResourceLink";
import { ActionFeedback, FeedbackMessage, ResourceState } from "../../platform/components/AsyncFeedback";
import { compareZonityDistances, MoreZonities, zonityDistance } from "../../platform/components/ZonityPicker";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { WorkspaceBack } from "../../platform/components/WorkspaceBack";
import { deviceTimeZone } from "../../platform/timeZone";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, type Zonity } from "../commerce/api";
import { WaterScheduleEditor } from "../commerce/WaterDeliverySchedule";
import { useNearbyProviderZonities } from "../commerce/useNearbyProviderZonities";
import type { CatalogOffering, ProviderSummary, ProviderZonitySearch } from "./api/types";
import { offeringStatus } from "./OfferingRow";
import { isEnabledMenuOffering, useProviderOfferings } from "./useOfferings";
import { providerActivityRoute, providerWorkspaceBack } from "./routes";

const coverageSettings = "/provider/settings/zonities";
const coverageSources = {
  "/provider/menus": "Back to menus",
  "/provider": "Back to dashboard",
  [providerActivityRoute]: "Back to activity",
  "/provider/tools": "Back to tools",
  "/provider/profile": "Back to profile",
  "/provider/offerings": "Back to products & services",
  "/provider/users": "Back to staff",
  "/provider/notifications": "Back to notifications",
  "/provider/settings": "Back to settings"
};

export function ProviderZonitiesPage({ provider }: { provider: ProviderSummary }) {
  const search = provider.settings?.zonities?.search;
  return <section className="workspace-page">
    <WorkspacePageHeading title="Zonities we serve" scope={{ label: "Business", name: provider.name }}
      back={<WorkspaceBack spa {...providerWorkspaceBack(provider.id, "/provider/menus", "Back to menus", coverageSources)} />} />
    {search ? <ProviderZonityList providerID={provider.id} timeZone={provider.settings?.business?.time_zone || deviceTimeZone()} search={search} /> : <div className="workspace-actions">
      <ResourceLink className="workspace-inline-link" href={coverageSettings}>Set a provider location and serving radius</ResourceLink>
    </div>}
  </section>;
}

function ProviderZonityList({ providerID, timeZone, search }: { providerID: string; timeZone: string; search: ProviderZonitySearch }) {
  const { catalog, canManage } = useProviderOfferings(providerID);
  const { resource, options, hasMore, loadMore, loadingMore, pageError } = useNearbyProviderZonities(providerID, search);
  const coverage = useResource(signal => commerceAPI.providerZonityCoverage(providerID, signal), {
    key: ["provider", "zonity-coverage", providerID, search.latitude, search.longitude, search.radius_km], staleTime: 0
  });
  const action = useAction();
  const [changedZone, setChangedZone] = useState("");
  const [scheduleSaved, setScheduleSaved] = useState("");
  const [schedule, setSchedule] = useState<{ zone: Zonity; opener: HTMLButtonElement }>();
  const offerings = catalog.data?.filter(offering => offering.menu_enabled && (offering.enabled || offering.participation)) ?? [];
  const configured = new Map<string, Set<string>>();
  for (const entry of coverage.data?.enabled ?? []) {
    const slugs = configured.get(entry.zonity_id) ?? new Set<string>();
    slugs.add(entry.offering_slug);
    configured.set(entry.zonity_id, slugs);
  }

  function setEnabled(zoneID: string, slug: string, enabled: boolean) {
    if (action.working || coverage.error || coverage.refreshing || catalog.refreshing || !canManage) return;
    setChangedZone(zoneID);
    void action.run(() => commerceAPI.setProviderZonityCoverage({ provider_id: providerID, zonity_id: zoneID, offering_slug: slug, enabled }), async () => {
      coverage.update(current => {
        const entries = current.enabled.filter(item => item.zonity_id !== zoneID || item.offering_slug !== slug);
        return { ...current, enabled: enabled ? [...entries, { zonity_id: zoneID, offering_slug: slug }] : entries };
      });
      await coverage.invalidate([["provider", "menu", providerID, slug]], false);
      return coverage.reconcile();
    }, "Coverage saved.", coverage.retry);
  }

  const ready = !!coverage.data && !!catalog.data;
  const nearbyIDs = new Set(options.map(zone => zone.id));
  const retained = coverage.data?.outside_range.filter(zone => !nearbyIDs.has(zone.id)) ?? [];
  const zonities = [...options, ...retained].sort(compareZonityDistances);
  const disabled = action.working || !canManage || !!coverage.error || coverage.refreshing || catalog.refreshing;
  const feedback = <ActionFeedback {...action} resourceReportsRefresh announceSuccessOnly />;
  return <div className="offering-menu-stack">
    <div className="workspace-actions provider-coverage__context">
      <span className="workspace-muted">Serving radius · {search.radius_km} km</span>
      <ResourceLink className="workspace-inline-link" href={coverageSettings}>Location settings</ResourceLink>
    </div>
    <ResourceState {...resource} label="nearby zonities" />
    <ResourceState {...catalog} label="products and services" />
    <ResourceState {...coverage} label="zonity coverage" />
    {ready && !!zonities.length && <ul className="provider-resource-list" aria-label="Zonities">
      {zonities.map(zone => <ZonityCoverageRow key={zone.id} zone={zone}
        offerings={offerings} configured={configured.get(zone.id)} disabled={disabled}
        onToggle={(slug, enabled) => setEnabled(zone.id, slug, enabled)}
        onSchedule={canManage ? opener => {
          setScheduleSaved("");
          setSchedule({ zone, opener });
        } : undefined}
        feedback={<>
          {zone.id === changedZone && feedback}
          <ActionFeedback message={scheduleSaved === zone.id ? "Delivery schedule saved." : ""} temporarySuccess />
        </>} />)}
    </ul>}
    {ready && resource.data?.total === 0 && !resource.error && !coverage.error && !catalog.error &&
      !resource.refreshing && !coverage.refreshing && !catalog.refreshing && !zonities.length && !hasMore &&
      <FeedbackMessage tone="empty">No zonities in this search range.</FeedbackMessage>}
    {ready && hasMore && !resource.error && <MoreZonities disabled={loadingMore || resource.refreshing} onClick={loadMore} />}
    {pageError && <FeedbackMessage tone="error">{pageError}</FeedbackMessage>}
    {(!ready || !zonities.some(zone => zone.id === changedZone)) && feedback}
    {schedule && <WaterScheduleEditor provider={providerID} timeZone={timeZone} zonity={schedule.zone} opener={schedule.opener}
      onClose={() => setSchedule(undefined)} onSaved={() => {
        setScheduleSaved(schedule.zone.id);
        setSchedule(undefined);
      }} />}
  </div>;
}

function ZonityCoverageRow({ zone, offerings, configured, disabled, onToggle, onSchedule, feedback }: {
  zone: Zonity; offerings: CatalogOffering[]; configured?: Set<string>; disabled: boolean;
  onToggle: (slug: string, enabled: boolean) => void;
  onSchedule?: (opener: HTMLButtonElement) => void; feedback?: React.ReactNode;
}) {
  const enabledCount = offerings.filter(offering => configured?.has(offering.slug) && isEnabledMenuOffering(offering)).length;
  const serving = enabledCount > 0;
  return <li className="workspace-resource provider-zonity-card">
    <details>
      <summary className="provider-zonity-card__summary">
        <span className="provider-zonity-card__name">
          <strong>{zone.name}</strong>
          {zone.distance_km !== undefined && <span className="workspace-muted">
            {zonityDistance(zone.distance_km)}
          </span>}
        </span>
        <StatusBadge status={serving ? "enabled" : "disabled"} label={`${enabledCount} enabled`} />
        <span className="sr-only">{enabledCount === 1 ? " item" : " items"}</span>
      </summary>
      {offerings.length ? <ul className="offering-menu-list provider-zonity-card__offerings" aria-label={`Products and services in ${zone.name}`}>
        {offerings.map(offering => {
          const enabled = configured?.has(offering.slug) ?? false;
          const available = isEnabledMenuOffering(offering);
          const status = offeringStatus(offering);
          return <li className="provider-zonity-card__service" key={offering.slug}>
            <div className="provider-zonity-card__service-header">
              <div>
                <strong>{offering.name}</strong>
                {!available && <p className="workspace-muted">{status.label === "Disabled" ? "Enable this item first" : status.label}</p>}
              </div>
              <ToggleSwitch name={`${offering.name} in ${zone.name}`} enabled={enabled} disabled={disabled || (!available && !enabled)}
                onChange={() => onToggle(offering.slug, !enabled)} />
            </div>
            {offering.slug === "water-can" && available && onSchedule && <div className="provider-zonity-card__settings">
              <button type="button" className="button button--secondary" disabled={disabled || !enabled}
                aria-label={`Delivery schedule for ${zone.name}`} onClick={event => onSchedule(event.currentTarget)}>
                Delivery schedule <Icon name="chevron-right" className="h-4 w-4" />
              </button>
            </div>}
          </li>;
        })}
      </ul> : <p className="workspace-muted provider-zonity-card__offerings">No products or services are available.</p>}
      {feedback}
    </details>
  </li>;
}
