import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ResourceBoundary } from "../../platform/ResourceBoundary";
import { useResource } from "../../platform/useResource";
import { resetDomStorage } from "../../test/domStorage";
import { ApiError } from "../../platform/api/transport";
import type { OfferingAccessRequest } from "../../offerings/contracts";
import { operatorResources } from "./resources";
import { useOfferingCatalog } from "./useOfferingCatalog";
import { useOfferingRequests } from "./useOfferingRequests";

const api = vi.hoisted(() => ({ listOfferingCatalog: vi.fn(), updateOfferingCatalog: vi.fn(), listOperatorOfferingAccessRequests: vi.fn(), reviewOperatorOfferingAccessRequest: vi.fn() }));
vi.mock("./api", () => ({ operatorClient: api }));
let element: HTMLDivElement, root: Root;
let catalog: ReturnType<typeof useOfferingCatalog>, requests: ReturnType<typeof useOfferingRequests>;
const overview = vi.fn(), providerRead = vi.fn();
const request = (id: string): OfferingAccessRequest => ({ request_reason: "", suspended: false, current: true, requested_by: "user", requested_at: "2026-12-09T00:00:00Z", updated_at: "2026-12-09T00:00:00Z", id, provider_id: "provider", operator_account_id: "operator", catalog_slug: "sample", status: "pending", enabled: false, version: 1, authorized_actions: ["approve", "reject"] });
function Operator() {
  catalog = useOfferingCatalog(); requests = useOfferingRequests();
  const read = useResource(overview, { key: operatorResources.overview });
  return <p>{String(read.data)}</p>;
}
function Provider() { useResource(providerRead, { key: ["provider", "offerings", "provider"] }); return <p>Provider</p>; }
beforeEach(async () => {
  resetDomStorage(); vi.resetAllMocks(); Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  api.listOfferingCatalog.mockResolvedValue([]); api.updateOfferingCatalog.mockResolvedValue([]);
  api.listOperatorOfferingAccessRequests.mockResolvedValue({ requests: [request("one"), request("two")] });
  api.reviewOperatorOfferingAccessRequest.mockImplementation(async (id, body) => ({ ...request(id), status: body.status, version: 2 }));
  overview.mockResolvedValue("initial overview"); providerRead.mockResolvedValue([]);
  await act(async () => root.render(<><ResourceBoundary audience="operator:test"><Operator /></ResourceBoundary><ResourceBoundary audience="provider"><Provider /></ResourceBoundary></>));
});
afterEach(() => { act(() => root.unmount()); element.remove(); });

it("refreshes only the operator overview after a complete catalog save", async () => {
  overview.mockResolvedValue("saved overview");
  await act(async () => { await catalog.save([], vi.fn()); });
  expect(element.textContent).toContain("saved overview"); expect(overview).toHaveBeenCalledTimes(2);
  expect(api.listOfferingCatalog).toHaveBeenCalledTimes(1); expect(api.listOperatorOfferingAccessRequests).toHaveBeenCalledTimes(1);
  expect(providerRead).toHaveBeenCalledTimes(1);
});

it("applies two independent review completions and suppresses a duplicate row write", async () => {
  const finish: Record<string, (value: OfferingAccessRequest) => void> = {};
  api.reviewOperatorOfferingAccessRequest.mockImplementation((id: string) => new Promise((resolve) => { finish[id] = resolve; }));
  let first!: Promise<void>, second!: Promise<void>;
  await act(async () => {
    first = requests.review(request("one"), "approve", ""); second = requests.review(request("two"), "reject", "reason");
    void requests.review(request("one"), "approve", "");
  });
  expect(api.reviewOperatorOfferingAccessRequest).toHaveBeenCalledTimes(2);
  await act(async () => { finish.two({ ...request("two"), status: "rejected", version: 2 }); await second; });
  expect(requests.action.workingFor("one")).toBe(true); expect(requests.action.workingFor("two")).toBe(false);
  await act(async () => { finish.one({ ...request("one"), status: "approved", version: 2 }); await first; });
  expect(requests.requests.data?.requests.map((item) => item.status)).toEqual(["approved", "rejected"]);
  expect(requests.action.feedbackFor("one").message).toContain("approved");
  expect(requests.action.feedbackFor("two").message).toContain("rejected");
  expect(overview).toHaveBeenCalledTimes(3); expect(api.listOperatorOfferingAccessRequests).toHaveBeenCalledTimes(1);
  expect(providerRead).toHaveBeenCalledTimes(1);
});

it("reconciles a review conflict and its overview without replaying the decision", async () => {
  api.reviewOperatorOfferingAccessRequest.mockRejectedValueOnce(new ApiError(409, "Version conflict"));
  await act(async () => { await requests.review(request("one"), "approve", ""); });
  expect(requests.action.error).toBe("Version conflict"); expect(api.reviewOperatorOfferingAccessRequest).toHaveBeenCalledTimes(1);
  expect(api.listOperatorOfferingAccessRequests).toHaveBeenCalledTimes(2); expect(overview).toHaveBeenCalledTimes(2);
  expect(providerRead).toHaveBeenCalledTimes(1);
});
