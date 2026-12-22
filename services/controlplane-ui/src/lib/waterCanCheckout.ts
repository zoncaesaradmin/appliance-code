const storageKey = "zonited.water-can.checkout";

// Remove delivery notes saved by the previous cart UI.
export function clearWaterCanCheckout() {
  try { window.sessionStorage.removeItem(storageKey); } catch { /* Storage can be unavailable. */ }
}

export function waterCanCheckout(zone: string) {
  const query = new URLSearchParams(window.location.search);
  const id = query.get("checkout_id");
  if (query.get("source") !== "water-can" || query.get("zone_id") !== zone || !id || !/^[0-9a-f]{32}$/.test(id)) return;
  const supplier = query.get("supplier_id");
  const destination = new URLSearchParams({ zone_id: zone, checkout_id: id });
  if (supplier) destination.set("supplier_id", supplier);
  return `/app/mini-apps/water-can/?${destination}`;
}
