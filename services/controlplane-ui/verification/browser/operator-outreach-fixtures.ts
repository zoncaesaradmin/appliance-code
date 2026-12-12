import type { Route } from "@playwright/test";
import type { OperatorOutreachRequest } from "../../src/workspaces/console/api/types";

export const outreachEndpoint = "/api/v1/outreach/zonity-onboarding";
export const outreachPhones = {
  accepted: "12025550101",
  skipped: "12025550102",
  rejected: "12025550103",
  unconfirmed: "12025550104"
};
export const outreachChannel = "fixture-customer-whatsapp";

export function operatorOutreachFixture(failUpdate: boolean) {
  return async (route: Route) => {
    const request = route.request();
    const payload: OperatorOutreachRequest = request.postDataJSON();
    const phone = payload.phone.slice(1);
    const text = (body: string, status: number) => route.fulfill({ body, status, contentType: "text/plain" });
    if (request.headers().authorization !== "Bearer browser-test") return text("Sign in required", 401);
    if (payload.opt_in_confirmed !== true || !Object.values(outreachPhones).includes(phone)) {
      return text("a valid opted-in phone number is required", 400);
    }
    if (phone === outreachPhones.skipped) {
      return route.fulfill({ json: { status: "skipped", reason: "already_member" } });
    }
    if (failUpdate && phone === outreachPhones.rejected && payload.channel_id !== outreachChannel) {
      return text("channel is unavailable", 400);
    }
    if (failUpdate && phone === outreachPhones.unconfirmed) return text("outreach delivery failed", 502);
    return route.fulfill({ json: { status: "sent" } });
  };
}
