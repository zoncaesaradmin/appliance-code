import type { ProviderOfferingStatistics } from "../../offerings/ProviderStatistics";
import { useResource } from "../../platform/useResource";
import { providerOfferingsClient } from "./api/offerings";
import type { OfferingOrderStatistics } from "./api/types";
import { providerResources } from "./resources";

export function useProviderOrderStatistics(providerID: string) {
  return useResource((signal) => providerOfferingsClient.listOrderStatistics(providerID, signal), {
    key: providerResources.orderStatistics(providerID)
  });
}

const statusLabels = {
  submitted: "Submitted",
  acknowledged: "Acknowledged",
  accepted: "Accepted",
  fulfilled: "Completed",
  declined: "Declined",
  cancelled: "Cancelled"
} satisfies Record<keyof OfferingOrderStatistics["by_status"], string>;

// A missing row in a successful, commerce-enabled response means the offering
// has no order history. Disabled commerce and request failures are handled by
// the calling screen before it renders metrics.
export function orderStatistics(row: OfferingOrderStatistics | undefined, offeringSlug?: string): ProviderOfferingStatistics {
  const counts = row?.by_status;
  const statusMetric = (status: keyof typeof statusLabels) => ({
    id: status,
    label: statusLabels[status],
    value: counts?.[status] ?? 0,
    href: offeringSlug ? `/provider/work?${new URLSearchParams({ offering: offeringSlug, status })}` : undefined
  });
  const pendingStages = (["submitted", "acknowledged", "accepted"] as const).map(statusMetric);
  const today = { id: "today", label: "Received today", value: row?.received_today ?? 0 };
  const pending = { id: "pending", label: "Pending", value: pendingStages.reduce((total, stage) => total + stage.value, 0) };
  const completed = statusMetric("fulfilled");
  const month = { id: "month", label: "Received this month", value: row?.received_this_month ?? 0 };
  const total = { id: "total", label: "All-time orders", value: row?.total ?? 0 };
  return {
    summary: [today, pending, completed, month],
    groups: [
      { id: "overview", title: "Order overview", metrics: [today, month, total] },
      { id: "status", title: "Current order status", metrics: [
        { ...pending, breakdown: pendingStages }, completed, statusMetric("declined"), statusMetric("cancelled")
      ] }
    ]
  };
}
