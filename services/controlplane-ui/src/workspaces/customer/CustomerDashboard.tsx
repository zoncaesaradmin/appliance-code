import type { ReactNode } from "react";
import { DashboardServices, DashboardSummary } from "../../offerings/DashboardCards";
import { DashboardAdvertisements, type DashboardAdvertisement } from "../../offerings/DashboardAdvertisements";
import { workspaceApps } from "../../offerings/MiniAppLinks";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useResource } from "../../platform/useResource";
import { commerceAPI } from "../commerce/api";
import { customerResources } from "./resources";
import { useCustomerPurchases } from "./useCustomerPurchases";

function advertisementHref(href: string, zoneID: string) {
  if (!href.startsWith("/")) return href;
  const url = new URL(href, window.location.origin);
  if (url.origin !== window.location.origin || !/^\/app\/offerings(?:\/|$)/.test(url.pathname) || url.searchParams.has("zone_id")) return href;
  url.searchParams.set("zone_id", zoneID);
  return url.pathname + url.search + url.hash;
}

export function CustomerDashboard({ zoneID, zonityPicker }: { zoneID?: string; zonityPicker?: ReactNode }) {
  const activity = useCustomerPurchases();
  const summary = activity.data?.summary;
  const tiles = workspaceApps("customer").map(app => ({ ...app, documentLink: true }));
  return <section className="workspace-page dashboard">
    <h1 className="sr-only">Dashboard</h1>
    {summary && summary.in_progress > 0 && <DashboardSummary title="Activity" href="/app/activity" metrics={[
      { label: "In progress", value: summary.in_progress }, { label: "Completed", value: summary.completed }
    ]} />}
    {zonityPicker}
    {zoneID && <ZonityAdvertisements key={zoneID} zoneID={zoneID} />}
    <DashboardServices tiles={tiles} />
    <ResourceState {...activity} label="order summary" quiet />
    {!activity.error && (activity.data === null || (activity.data && !summary)) && <p className="workspace-muted">Order summary is unavailable.</p>}
  </section>;
}

function ZonityAdvertisements({ zoneID }: { zoneID: string }) {
  const advertisements = useResource(signal => commerceAPI.advertisements(zoneID, signal), { key: customerResources.advertisements(zoneID), staleTime: 0 });
  const cards: DashboardAdvertisement[] = (advertisements.error ? [] : advertisements.data?.advertisements ?? []).map(advertisement => ({
    id: advertisement.id, title: advertisement.title, href: advertisementHref(advertisement.href, zoneID),
    image: advertisement.image_url, sponsored: advertisement.sponsored
  }));
  return <>
    <ResourceState {...advertisements} label="advertisements" quiet />
    <DashboardAdvertisements advertisements={cards} />
  </>;
}
