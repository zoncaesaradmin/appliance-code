import type { Route } from "@playwright/test";
import type { components, operations } from "../../src/openapi-types";

type ProviderSummary = components["schemas"]["ProviderSummary"];
type Zonity = components["schemas"]["OperatorZonityAdministrator"];
type Assignment = operations["assignOperatorZonityAdministrator"]["requestBody"]["content"]["application/json"];

export const terraceCommons = { id: "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae", name: "Terrace Commons" };
const ridgeCourt = { id: "774fe76f-1745-4e36-8f96-2fa4626d4740", name: "Ridge Court Apartments and East Courtyard Residences" };
export const assignmentPhone = "+12025550101";
export const transferPhone = "+12025550102";

export function operatorProviderFixtures(failRead: boolean, failUpdate: boolean) {
  const timestamp = "2026-12-10T05:30:00Z";
  let failedZonities = false;
  let providers: ProviderSummary[] = [{
    id: "greenwood-laundry", name: "Greenwood Laundry", provider_type: "external",
    operator_account_id: "fixture-operator", managed_zonities: [],
    description: "Doorstep pickup and return.", active: true, created_at: timestamp, updated_at: timestamp
  }, {
    id: "ridge-court-administration", name: "Ridge Court Administration", provider_type: "internal",
    operator_account_id: "fixture-operator", managed_zonities: [ridgeCourt],
    description: "", active: true, created_at: timestamp, updated_at: timestamp
  }, {
    id: "lakeside-repairs", name: "Lakeside Repairs", provider_type: "external",
    operator_account_id: "fixture-operator", managed_zonities: [],
    description: "", active: false, created_at: timestamp, updated_at: timestamp
  }];
  let terrace: Zonity = { ...terraceCommons, revision: "unassigned" };
  const ridge: Zonity = { ...ridgeCourt, provider_name: "Ridge Court Administration", revision: "ridge-court:2" };

  return async (route: Route, url: URL) => {
    const request = route.request();
    const reply = async (json: unknown, status = 200) => {
      await route.fulfill({ status, json });
      return true;
    };
    const method = request.method();
    if (url.pathname === "/api/v1/operator/providers" && method === "GET") {
      if (failRead) { failRead = false; return reply({ title: "Provider network unavailable" }, 503); }
      return reply({ providers });
    }
    if (url.pathname !== "/api/v1/operator/providers/zonity-administrators") return undefined;
    if (method === "GET") {
      if (failUpdate && !failedZonities) {
        failedZonities = true;
        return reply({ title: "Zonity search unavailable" }, 503);
      }
      const term = url.searchParams.get("q")?.toLowerCase() || "";
      const matches = [terrace, ridge].filter(zone => zone.name.toLowerCase().includes(term));
      const offset = Number(url.searchParams.get("offset") || "0");
      return reply({
        zonities: matches.slice(offset, offset + 1),
        ...(offset ? { previous_offset: 0 } : {}),
        ...(matches.length > offset + 1 ? { next_offset: offset + 1 } : {})
      });
    }
    if (method === "PUT") {
      const body: Assignment = request.postDataJSON();
      if (body.zonity_id !== terrace.id || body.revision !== terrace.revision) {
        return reply({ title: "Assignment does not match the fixture" }, 422);
      }
      if (body.phone !== assignmentPhone && body.phone !== transferPhone) {
        return reply({ title: "The administrator must be an active member of this Zonity." }, 403);
      }
      if (terrace.revision === "unassigned") {
        terrace = { ...terrace, provider_name: "Terrace Commons Administration", revision: "terrace:1" };
        providers = [...providers, {
          ...providers[1], id: "terrace-commons-administration", name: terrace.provider_name!, managed_zonities: [terraceCommons]
        }];
      } else if (failUpdate) {
        failUpdate = false;
        terrace = { ...terrace, revision: "terrace:2" };
        return reply({ title: "The Zonity administrator changed. Review the latest assignment and try again." }, 409);
      } else {
        terrace = { ...terrace, revision: "terrace:3" };
      }
      return reply(terrace);
    }
    return undefined;
  };
}
