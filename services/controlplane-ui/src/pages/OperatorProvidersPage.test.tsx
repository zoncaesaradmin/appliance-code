import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { OperatorProvidersPage } from "./OperatorProvidersPage";
import { stubNativeDialog } from "../test/nativeDialog";

stubNativeDialog();

const api = vi.hoisted(() => ({ listOperatorProviders: vi.fn(), listZonityAdministrators: vi.fn(), assignZonityAdministrator: vi.fn(), listOfferingCatalog: vi.fn(), updateOfferingCatalog: vi.fn(), listOperatorOfferingAccessRequests: vi.fn(), reviewOperatorOfferingAccessRequest: vi.fn() }));
vi.mock("../workspaces/operator/api", () => ({ operatorClient: api }));
let element: HTMLDivElement;
let root: Root;
beforeEach(() => {
  vi.resetAllMocks();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  api.listOperatorProviders.mockResolvedValue([]);
  api.listOfferingCatalog.mockResolvedValue([]);
  api.listOperatorOfferingAccessRequests.mockResolvedValue({ requests: [] });
  api.reviewOperatorOfferingAccessRequest.mockImplementation(async (id, body) => ({ id, provider_id: "provider-1", catalog_slug: "sample", requested_by: "staff", ...body, authorized_actions: [], version: body.version + 1 }));
});
afterEach(() => { act(() => root.unmount()); element.remove(); });

it("sends the displayed request version for review", async () => {
  api.listOperatorOfferingAccessRequests.mockResolvedValue({ requests: [{ id: "request-1", provider_id: "provider-1", catalog_slug: "sample", requested_by: "staff", authorized_actions: ["approve", "reject"], status: "pending", enabled: false, version: 12 }] });
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers/requests" />));
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Approve")?.click());
  expect(api.reviewOperatorOfferingAccessRequest).toHaveBeenCalledWith("request-1", { status: "approved", version: 12 });
});

it("shows request details and submits the trimmed reviewer reason with its version", async () => {
  api.listOperatorOfferingAccessRequests.mockResolvedValue({ requests: [{ id: "request-1", provider_id: "provider-1", operator_account_id: "operator-one", catalog_slug: "sample", requested_by: "staff", requested_at: "2026-12-08", authorized_actions: ["approve", "reject"], status: "pending", enabled: false, version: 12 }] });
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers/requests" />));
  expect(element.querySelector("summary")?.textContent).toContain("Review request");
  expect(element.textContent).toContain("operator-one");
  const input = element.querySelector("textarea")!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")?.set?.call(input, "  Needs more information  ");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Reject")?.click());
  expect(api.reviewOperatorOfferingAccessRequest).toHaveBeenCalledWith("request-1", { status: "rejected", reason: "Needs more information", version: 12 });
});

it("toggles one eligible provider type and includes every pair and version in the replacement", async () => {
  const catalog = [
    { slug: "sample", name: "Sample", description: "A sample service.", provider_type: "external", enabled: false, authorized_actions: ["set_availability"], version: 5 },
    { slug: "sample", name: "Sample", provider_type: "internal", enabled: false, authorized_actions: ["set_availability"], version: 9 },
    { slug: "other", name: "Other", provider_type: "internal", enabled: true, authorized_actions: [], version: 4 }
  ];
  api.listOfferingCatalog.mockResolvedValue(catalog);
  api.updateOfferingCatalog.mockResolvedValue(catalog);
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/offerings" />));
  const external = element.querySelector('section[aria-label="External provider"]')!;
  const internal = element.querySelector('section[aria-label="Internal provider"]')!;
  expect(external.querySelector("li strong")?.textContent).toBe("Sample");
  expect(external.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("false");
  expect(external.querySelectorAll('[role="switch"]')).toHaveLength(1);
  expect(internal.querySelectorAll('[role="switch"]')).toHaveLength(2);
  await act(async () => external.querySelector<HTMLButtonElement>('[role="switch"]')!.click());
  expect(internal.querySelector('[aria-label="Sample for internal providers"]')?.getAttribute("aria-checked")).toBe("false");
  expect(internal.querySelector<HTMLButtonElement>('[role="switch"][aria-label="Other for internal providers"]')?.disabled).toBe(true);
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Save service catalog")?.click());
  expect(api.updateOfferingCatalog).toHaveBeenCalledWith([
    { slug: "sample", provider_type: "external", enabled: true, version: 5 },
    { slug: "sample", provider_type: "internal", enabled: false, version: 9 },
    { slug: "other", provider_type: "internal", enabled: true, version: 4 }
  ]);
});

it("loads only the resource displayed by each exact operator route", async () => {
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers" />));
  expect(api.listOperatorProviders).toHaveBeenCalledTimes(1);
  expect(api.listOfferingCatalog).not.toHaveBeenCalled();
  expect(api.listOperatorOfferingAccessRequests).not.toHaveBeenCalled();
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers/requests" />));
  expect(api.listOperatorOfferingAccessRequests).toHaveBeenCalledTimes(1);
  expect(api.listOperatorProviders).toHaveBeenCalledTimes(1);
  expect(api.listOfferingCatalog).not.toHaveBeenCalled();
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/offerings" />));
  expect(api.listOfferingCatalog).toHaveBeenCalledTimes(1);
  expect(api.listOperatorOfferingAccessRequests).toHaveBeenCalledTimes(1);
});

it("does not guess a page for an unknown operator route", async () => {
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers/requests/unknown" />));
  expect(element.textContent).toContain("Operator page not found");
  expect(api.listOperatorProviders).not.toHaveBeenCalled();
  expect(api.listOperatorOfferingAccessRequests).not.toHaveBeenCalled();
});

it("shows failed reads as errors and retries only the active resource", async () => {
  api.listOperatorProviders.mockRejectedValueOnce(new Error("Network unavailable"));
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers" />));
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Network unavailable");
  expect(element.textContent).not.toContain("No providers yet");
  await act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === "Retry provider network")!.click());
  expect(api.listOperatorProviders).toHaveBeenCalledTimes(2);
  expect(api.listOfferingCatalog).not.toHaveBeenCalled();
});

it("uses server-supplied review actions without inferring approval permission", async () => {
  api.listOperatorOfferingAccessRequests.mockResolvedValue({ requests: [{ id: "one", provider_id: "provider", catalog_slug: "sample", status: "pending", authorized_actions: ["reject"], version: 1 }] });
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers/requests" />));
  expect(Array.from(element.querySelectorAll("button")).some((button) => button.textContent === "Approve")).toBe(false);
  expect(Array.from(element.querySelectorAll("button")).some((button) => button.textContent === "Reject")).toBe(true);
});

it("uses opaque next/previous cursors without prefetching other operator resources", async () => {
  api.listOperatorOfferingAccessRequests.mockResolvedValueOnce({ requests: [], next_cursor: "opaque-next" }).mockResolvedValueOnce({ requests: [] }).mockResolvedValueOnce({ requests: [], next_cursor: "opaque-next" });
  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers/requests" />));
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Next requests")?.click());
  expect(api.listOperatorOfferingAccessRequests).toHaveBeenLastCalledWith({ limit: 50, cursor: "opaque-next" }, expect.any(AbortSignal));
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Previous requests")?.click());
  // Returning to a fresh cursor page reuses its cached resource.
  expect(api.listOperatorOfferingAccessRequests).toHaveBeenCalledTimes(2);
  expect(api.listOfferingCatalog).not.toHaveBeenCalled();
  expect(api.listOperatorProviders).not.toHaveBeenCalled();
});

it("assigns and transfers a Zonity administrator using the displayed revision", async () => {
  const zone = { id: "53efcd7e-c95b-4c5a-a94b-6f7df0b937ae", name: "Terrace Commons" };
  const created = { ...zone, provider_name: "Terrace Commons Administration", revision: "provider:1" };
  api.listZonityAdministrators.mockResolvedValue({ zonities: [{ ...zone, revision: "unassigned" }] });
  api.assignZonityAdministrator.mockResolvedValueOnce(created).mockResolvedValueOnce({ ...created, revision: "provider:2" });

  const click = async (text: string) => {
    const button = [...element.querySelectorAll("button")].find(item => item.textContent === text)!;
    await act(async () => button.click());
  };
  const enterPhone = async (phone: string) => {
    const input = element.querySelector<HTMLInputElement>('input[type="tel"]')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, phone);
      input.dispatchEvent(new Event("input", { bubbles: true }));
    });
  };

  await act(async () => root.render(<OperatorProvidersPage pathname="/operator/providers" />));
  expect(api.listZonityAdministrators).not.toHaveBeenCalled();
  await click("Zonity administrators");
  await click("Assign");
  await enterPhone("+19999990002");
  await click("Assign administrator");
  expect(api.assignZonityAdministrator).toHaveBeenNthCalledWith(1, { zonity_id: zone.id, phone: "+19999990002", revision: "unassigned" });
  expect(element.textContent).toContain("Administrator assigned.");

  await click("Transfer");
  expect(element.textContent).toContain("The previous primary administrator will lose access");
  await enterPhone("+19999990003");
  await click("Transfer administrator");
  expect(api.assignZonityAdministrator).toHaveBeenNthCalledWith(2, { zonity_id: zone.id, phone: "+19999990003", revision: "provider:1" });
  expect(element.querySelector('input[type="tel"]')).toBeNull();
  expect(element.textContent).toContain("Administrator transferred.");
});
