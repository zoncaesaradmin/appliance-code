import type { Route } from "@playwright/test";
import type { components } from "../../src/openapi-types";

type Operator = components["schemas"]["Operator"];
type CreateOperator = components["schemas"]["CreateOperatorRequest"];

const timestamp = "2026-12-10T05:30:00Z";
export const existingOperator = "mira.operations";
export const newOperator = "rohan.support";

export function operatorUsersFixtures(options: {
  failRead?: boolean;
  failRefresh?: boolean;
  readOnly?: boolean;
  empty?: boolean;
  longName?: boolean;
}) {
  let failRead = options.failRead;
  const users: Operator[] = options.empty ? [] : [
    { id: "mira", username: existingOperator, displayName: "Mira Rao", state: "active", createdAt: timestamp, updatedAt: timestamp },
    { id: "former", username: options.longName ? "formeroncalloperatorstaffwhomanagedtheeveningresidentsupportdesk" : "former.on-call.operator",
      displayName: "", state: "disabled", createdAt: timestamp, updatedAt: timestamp }
  ];
  return async (route: Route) => {
    const request = route.request();
    if (request.headers().authorization !== "Bearer browser-test") {
      return route.fulfill({ status: 401, json: { title: "Sign in required" } });
    }
    if (request.method() === "GET") {
      if (failRead) {
        failRead = false;
        return route.fulfill({ status: 503, json: { title: "User list temporarily unavailable" } });
      }
      return route.fulfill({ json: { items: users } });
    }
    if (options.readOnly) return route.fulfill({ status: 403, json: { title: "Forbidden" } });
    const body: CreateOperator = request.postDataJSON();
    const username = body.username.trim().toLowerCase();
    if (users.some(user => user.username === username)) {
      return route.fulfill({ status: 400, json: { title: "Validation failed", detail: "That username is already in use." } });
    }
    if (!/^[a-z][a-z0-9._-]{2,63}$/.test(username) || [...body.password].length < 8) {
      return route.fulfill({ status: 400, json: { title: "Validation failed" } });
    }
    const user: Operator = { id: username, username, displayName: body.username, state: "active", createdAt: timestamp, updatedAt: timestamp };
    users.push(user);
    failRead = options.failRefresh;
    return route.fulfill({ status: 201, json: user });
  };
}
