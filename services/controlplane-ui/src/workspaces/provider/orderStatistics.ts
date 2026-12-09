import type { OfferingMetric, ProviderOfferingStatistics } from "../../offerings/ProviderStatistics";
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
export function orderStatistics(row: OfferingOrderStatistics | undefined, reportingTimeZone: string): ProviderOfferingStatistics {
  const counts = row?.by_status;
  const today = { id: "today", label: "Received today", value: row?.received_today ?? 0 };
  const pending = { id: "pending", label: "Pending", value: counts ? counts.submitted + counts.acknowledged + counts.accepted : 0 };
  const completed = { id: "fulfilled", label: statusLabels.fulfilled, value: counts?.fulfilled ?? 0 };
  const month = { id: "month", label: "Received this month", value: row?.received_this_month ?? 0 };
  const total = { id: "total", label: "All-time orders", value: row?.total ?? 0 };
  const byStatus: OfferingMetric[] = (Object.keys(statusLabels) as (keyof typeof statusLabels)[]).map((status) => ({
    id: status,
    label: statusLabels[status],
    value: counts?.[status] ?? 0
  }));
  return {
    summary: [today, pending, completed, month],
    reportingTimeZone,
    groups: [
      { id: "overview", title: "Order overview", metrics: [today, month, total, pending] },
      { id: "status", title: "Current order status", metrics: byStatus }
    ]
  };
}
