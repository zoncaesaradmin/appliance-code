export const orderStatusLabels: Readonly<Record<string, string>> = {
  submitted: "Submitted",
  acknowledged: "Acknowledged",
  accepted: "Accepted",
  declined: "Declined",
  fulfilled: "Completed",
  cancelled: "Cancelled"
};

export function orderStatusLabel(status: string): string {
  return Object.hasOwn(orderStatusLabels, status) ? orderStatusLabels[status] : status;
}
