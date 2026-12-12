import type { Route } from "@playwright/test";
import type { OfferingAccessRequest } from "../../src/offerings/contracts";
import type { CatalogUpdate, OperatorCatalogOffering, ReviewOfferingAccess } from "../../src/workspaces/operator/api";

export type OperatorJourney = "requests" | "catalog" | "overview";

const timestamp = "2026-12-10T05:30:00Z";
const firstRequest: OfferingAccessRequest = {
  id: "request-laundry", provider_id: "laundry-shop", provider_name: "Greenwood Laundry",
  operator_account_id: "fixture-operator", catalog_slug: "laundry", status: "pending",
  enabled: false, suspended: false, current: true, version: 3, authorized_actions: ["approve", "reject"],
  requested_by: "greenwood-staff", request_reason: "We offer doorstep pickup at Greenwood Residency.",
  requested_at: timestamp, updated_at: timestamp
};
const laundry: OperatorCatalogOffering = {
  slug: "laundry", name: "Laundry pickup", description: "Pickup and return from local laundry providers.",
  provider_type: "external", enabled: true, runnable: false, version: 3, updated_at: timestamp,
  authorized_actions: ["set_availability"]
};

export function operatorFixtures(journey: OperatorJourney, failRead: boolean, failUpdate: boolean, empty = false) {
  let requests = empty ? [] : [firstRequest, {
    ...firstRequest, id: "request-meals", provider_id: "meal-shop", provider_name: "East Courtyard Kitchen",
    catalog_slug: "meals", version: 8, requested_by: "kitchen-staff",
    request_reason: "We prepare home-style weekday meals."
  }];
  const history = {
    ...firstRequest, id: "request-repair", provider_id: "repair-shop", provider_name: "Lakeside Repairs",
    catalog_slug: "repairs", status: "approved", authorized_actions: [], reviewed_by: "fixture-operator"
  };
  let catalog: OperatorCatalogOffering[] = [laundry, {
    ...laundry, slug: "meals", name: "Home-style meals", description: "Prepared meals from nearby kitchens.",
    version: 8, enabled: false
  }, {
    ...laundry, provider_type: "internal", version: 6, enabled: false
  }, {
    ...laundry, provider_type: "internal", slug: "concierge", name: "Resident concierge",
    description: "Help with building services.", version: 10, authorized_actions: []
  }];

  return async (route: Route, url: URL) => {
    const request = route.request();
    const method = request.method();
    const reply = async (json: unknown, status = 200) => {
      await route.fulfill({ status, json });
      return true;
    };
    const unavailable = () => reply({ title: "Temporarily unavailable", status: 503 }, 503);
    const cursor = url.searchParams.get("cursor");
    if (url.pathname === "/api/v1/operator/overview" && method === "GET") {
      if (journey === "overview" && failRead) { failRead = false; return unavailable(); }
      const pending = requests.filter(request => request.status === "pending");
      return reply({
        pending_request_count: pending.length, enabled_offering_count: 2,
        provider_count: empty ? null : 3, provider_statistics_available: !empty, recent_pending_requests: pending
      });
    }
    if ((journey === "requests" || journey === "overview") && url.pathname === "/api/v1/operator/offering-access-requests" && method === "GET") {
      if (failRead) { failRead = false; return unavailable(); }
      return cursor === "request-history" ? reply({ requests: [history] })
        : reply({ requests, next_cursor: "request-history" });
    }
    const reviewPrefix = "/api/v1/operator/offering-access-requests/";
    if (journey === "requests" && url.pathname.startsWith(reviewPrefix) && method === "POST") {
      const old = requests.find(item => item.id === url.pathname.slice(reviewPrefix.length));
      const body: ReviewOfferingAccess = request.postDataJSON();
      const decision = body.status === "approved" ? "approve" : "reject";
      if (!old?.authorized_actions.includes(decision) || old.version !== body.version) {
        return reply({ title: "Review does not match the fixture", status: 422 }, 422);
      }
      if (failUpdate) { failUpdate = false; return unavailable(); }
      const saved = {
        ...old, status: body.status, review_reason: body.reason, reviewed_by: "fixture-operator",
        reviewed_at: timestamp, authorized_actions: [], version: old.version + 1
      };
      requests = requests.map(item => item.id === saved.id ? saved : item);
      return reply(saved);
    }
    if (journey === "catalog" && url.pathname === "/api/v1/operator/offerings" && method === "GET") {
      if (failRead) { failRead = false; return unavailable(); }
      return cursor === "internal-offerings" ? reply({ offerings: catalog.slice(2) })
        : reply({ offerings: catalog.slice(0, 2), next_cursor: "internal-offerings" });
    }
    if (journey === "catalog" && url.pathname === "/api/v1/operator/offerings" && method === "PUT") {
      const { offerings }: { offerings: CatalogUpdate[] } = request.postDataJSON();
      const pairs = catalog.map(item => ({
        item, update: offerings.find(update => update.slug === item.slug && update.provider_type === item.provider_type)
      }));
      if (offerings.length !== catalog.length || pairs.some(({ item, update }) =>
        update?.version !== item.version || (!item.authorized_actions.includes("set_availability") && update.enabled !== item.enabled)
      )) return reply({ title: "Catalog replacement does not match the fixture", status: 422 }, 422);
      if (failUpdate) {
        failUpdate = false;
        catalog = catalog.map(item => item === catalog[0] ? { ...item, version: item.version + 1 } : item);
        return reply({ title: "Catalog changed", status: 409 }, 409);
      }
      catalog = pairs.map(({ item, update }) => ({
        ...item, enabled: update!.enabled, version: item.version + Number(item.enabled !== update!.enabled)
      }));
      return reply({ offerings: catalog });
    }
    return undefined;
  };
}
