import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ResourceBoundary, useResourceClient } from "../../platform/ResourceBoundary";
import type { ResourceClient } from "../../platform/resources";
import { OperatorOfferingCatalogPage } from "./CatalogPage";
import { OperatorHomePage } from "../../pages/OperatorHomePage";
import { operatorResources } from "./resources";

const api = vi.hoisted(() => ({ getOverview: vi.fn(), listOperatorProviders: vi.fn(), listOfferingCatalog: vi.fn(), updateOfferingCatalog: vi.fn(), listOperatorOfferingAccessRequests: vi.fn() }));
vi.mock("./api", () => ({ operatorClient: api }));
let element: HTMLDivElement, root: Root, cache: ResourceClient;
const catalog = (version: number, enabled = false) => [{ slug: "sample", name: "Sample", provider_type: "external", enabled, version, authorized_actions: ["set_availability"] }];
function Capture() { cache = useResourceClient()!; return null; }
async function render(home = false) { await act(async () => root.render(<ResourceBoundary><Capture />{home ? <OperatorHomePage /> : <OperatorOfferingCatalogPage />}</ResourceBoundary>)); }
async function click(text: string) { await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === text)?.click()); }
beforeEach(() => {
  vi.resetAllMocks(); Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  api.listOperatorProviders.mockResolvedValue([{ active: true }]);
  api.listOfferingCatalog.mockResolvedValue(catalog(1));
  api.listOperatorOfferingAccessRequests.mockResolvedValue({ requests: [] });
  api.getOverview.mockResolvedValue({ pending_request_count: 300, enabled_offering_count: 2, provider_count: 125, provider_statistics_available: true, recent_pending_requests: [] });
});
afterEach(() => { act(() => root.unmount()); element.remove(); });

it("keeps dirty edits paired with their original version until explicit conflict resolution", async () => {
  await render();
  await act(async () => (element.querySelector('[role="switch"]') as HTMLButtonElement).click());
  const newRow = { ...catalog(7)[0], provider_type: "internal" };
  api.listOfferingCatalog.mockResolvedValue([...catalog(2), newRow]);
  await act(async () => { await cache.invalidate([operatorResources.catalog]); });
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("true");
  const save = Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Save service catalog")!;
  expect(save.disabled).toBe(true);
  await click("Keep edits on latest catalog");
  api.updateOfferingCatalog.mockResolvedValue([...catalog(3, true), newRow]);
  await click("Save service catalog");
  expect(api.updateOfferingCatalog).toHaveBeenCalledWith([
    { slug: "sample", provider_type: "external", enabled: true, version: 2 },
    { slug: "sample", provider_type: "internal", enabled: false, version: 7 }
  ]);
  expect(api.listOfferingCatalog).toHaveBeenCalledTimes(2);
  expect(element.textContent).toContain("Catalog is up to date");
});

it("loads dashboard counts with one bounded read and distinguishes an unavailable owner from zero", async () => {
  api.getOverview.mockResolvedValueOnce({ pending_request_count: 300, enabled_offering_count: 2, provider_count: null, provider_statistics_available: false, recent_pending_requests: [] });
  await render(true);
  const counts = () => Array.from(element.querySelectorAll('[aria-labelledby="overview-network"] dd')).map((item) => item.textContent);
  expect(counts()).toEqual(["Unavailable", "2"]);
  expect(api.getOverview).toHaveBeenCalledTimes(1);
  expect(api.listOperatorProviders).not.toHaveBeenCalled();
  expect(api.listOperatorOfferingAccessRequests).not.toHaveBeenCalled();
  expect(api.listOfferingCatalog).not.toHaveBeenCalled();
  await act(async () => { await cache.invalidate([operatorResources.overview]); });
  expect(counts()).toEqual(["125", "2"]);
});

it("retries the overview without traversing providers or request pages", async () => {
  api.getOverview.mockRejectedValueOnce(new Error("Overview unavailable"));
  await render(true);
  expect(element.textContent).toContain("Overview unavailable");
  await click("Retry overview");
  expect(api.getOverview).toHaveBeenCalledTimes(2);
  expect(api.listOperatorProviders).not.toHaveBeenCalled();
  expect(api.listOperatorOfferingAccessRequests).not.toHaveBeenCalled();
  expect(api.listOfferingCatalog).not.toHaveBeenCalled();
});

it("marks retained counts after a refresh failure and suppresses the successful empty state", async () => {
  api.getOverview.mockResolvedValueOnce({ pending_request_count: 0, enabled_offering_count: 2, provider_count: 0,
    provider_statistics_available: true, recent_pending_requests: [] });
  await render(true);
  expect(element.textContent).toContain("No pending offering access requests.");
  api.getOverview.mockRejectedValueOnce(new Error("Overview unavailable"));
  await act(async () => { await cache.invalidate([operatorResources.overview]); });
  expect(element.textContent).toContain("Requests and counts are from the last successful load.");
  expect(element.textContent).not.toContain("No pending offering access requests.");
  expect(element.querySelector('[aria-labelledby="overview-network"] dd')?.textContent).toBe("0");
  await click("Retry overview");
  expect(element.textContent).not.toContain("last successful load");
  expect(api.getOverview).toHaveBeenCalledTimes(3);
});
