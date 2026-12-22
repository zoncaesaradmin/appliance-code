const storageKey = "zonited.water-can.checkout";

export function clearWaterCanCheckout() {
  try { window.sessionStorage.removeItem(storageKey); } catch { /* Storage can be unavailable. */ }
}

export function waterCanCheckout(zone: string, account: string) {
  const query = new URLSearchParams(window.location.search);
  const id = query.get("checkout_id");
  if (query.get("source") !== "water-can" || query.get("zone_id") !== zone || !id || !/^[0-9a-f]{32}$/.test(id)) return;
  const supplier = query.get("supplier_id");
  const destination = new URLSearchParams({ zone_id: zone, checkout_id: id });
  if (supplier) destination.set("supplier_id", supplier);
  const scope = JSON.stringify([id, account, zone]);
  return {
    href: `/app/mini-apps/water-can/?${destination}`,
    read(): Record<string, string> {
      try {
        const saved = JSON.parse(window.sessionStorage.getItem(storageKey) ?? "null");
        if (saved?.scope === scope && saved.details && typeof saved.details === "object")
          return Object.fromEntries(Object.entries(saved.details).filter((entry): entry is [string, string] =>
            typeof entry[1] === "string" && entry[1].length <= 300));
      } catch { /* Keep the current draft in memory when storage is unavailable. */ }
      return {};
    },
    write(details: Record<string, string>) {
      if (!Object.keys(details).length) return clearWaterCanCheckout();
      try { window.sessionStorage.setItem(storageKey, JSON.stringify({ scope, details })); } catch { /* Storage can be unavailable. */ }
    }
  };
}
