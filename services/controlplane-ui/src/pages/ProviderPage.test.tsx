import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderShell } from "../app/ProviderShell";
import { ProviderPage } from "./ProviderPage";
import { ProviderContextBoundary } from "../workspaces/provider/ProviderContext";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { money } from "../workspaces/commerce/api";
import type { CatalogOffering, OfferingAccessRequest } from "../workspaces/provider/api/types";

const api = vi.hoisted(() => ({
  getProviderContext: vi.fn(), listOperatorOfferings: vi.fn(), listProviderOfferingAccess: vi.fn(), listOrderStatistics: vi.fn(),
  requestProviderOfferingAccess: vi.fn(), setProviderOfferingAccess: vi.fn(), listBusinessTools: vi.fn(),
  listProviderMembers: vi.fn(), listOfferings: vi.fn(), listProviderTools: vi.fn(), createProvider: vi.fn(),
  updateProvider: vi.fn(), updateSettings: vi.fn(), addProviderMember: vi.fn(), setProviderTool: vi.fn()
}));
const loadStatistics = vi.hoisted(() => vi.fn());
const commerce = vi.hoisted(() => ({ work: vi.fn(), providerMenu: vi.fn(), saveItem: vi.fn(), saveProduct: vi.fn(), deleteProduct: vi.fn(), nearbyZonities: vi.fn(), providerZonityCoverage: vi.fn(), setProviderZonityCoverage: vi.fn() }));
vi.mock("../workspaces/commerce/api", async (original) => ({ ...await original<typeof import("../workspaces/commerce/api")>(), commerceAPI: commerce }));
vi.mock("../offerings/registry", async (original) => {
  const { createOfferingModuleRegistry } = await original<typeof import("../offerings/registry")>();
  return { offeringModules: createOfferingModuleRegistry([{
    slug: "stats-fixture", entries: { provider: () => null }, providerDashboard: { loadStatistics }
  }, {
    slug: "billing-fixture", entries: { provider: () => <p>Billing fixture</p> },
    providerHomeLink: { label: "Monthly bills", keepAfterDisable: true }
  }]) };
});
vi.mock("../workspaces/provider/api/provider", () => ({ providerClient: api }));
vi.mock("../workspaces/provider/api/offerings", () => ({ providerOfferingsClient: api }));
vi.mock("../components", () => ({
  Card: ({ title, children }: { title: string; children: React.ReactNode }) => <section><h2>{title}</h2>{children}</section>,
  EmptyState: ({ message }: { message: string }) => <p>{message}</p>
}));

const provider = { id: "provider-1", operator_account_id: "operator-one", name: "Local Services", description: "", active: true, created_at: "", updated_at: "" };
const zonitySettings = { zonities: { search: { latitude: 12.72, longitude: 77.71, radius_km: 20 } } };
const context = { user_id: "staff", selected_provider_id: provider.id, role: "provider-admin", providers: [provider] };
function access(values: Partial<OfferingAccessRequest> = {}): OfferingAccessRequest {
  return { id: "request-one", provider_id: provider.id, operator_account_id: "operator-one", catalog_slug: "sample", requested_by: "staff", request_reason: "", status: "approved", enabled: true, current: true, suspended: false, authorized_actions: ["disable"], version: 2, requested_at: "", updated_at: "", ...values };
}
function offering(values: Partial<CatalogOffering> = {}): CatalogOffering {
  return { slug: "sample", name: "Sample", description: "Sample definition", enabled: true, runnable: false, version: 4, updated_at: "", authorized_actions: ["disable"], participation: access(), ...values };
}
function TestPage(props: { pathname: string }) { return <ResourceBoundary><ProviderContextBoundary allowUnselectedProvider={props.pathname === "/provider/roles"}><ProviderPage {...props} /></ProviderContextBoundary></ResourceBoundary>; }
let element: HTMLDivElement;
let root: Root;
beforeEach(() => {
  vi.resetAllMocks();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  commerce.work.mockResolvedValue({ orders: [] });
  commerce.providerMenu.mockResolvedValue([]);
  commerce.nearbyZonities.mockResolvedValue({ zonities: [], total: 0 });
  commerce.providerZonityCoverage.mockResolvedValue({ enabled: [], outside_range: [] });
  api.getProviderContext.mockResolvedValue(context);
  api.listOperatorOfferings.mockResolvedValue([]);
  api.listOrderStatistics.mockResolvedValue({ commerce_enabled: true, reporting_time_zone: "UTC", offerings: [] });
  api.listBusinessTools.mockResolvedValue([]);
  api.listProviderMembers.mockResolvedValue([]);
  api.listProviderTools.mockResolvedValue([]);
});
afterEach(() => { act(() => root.unmount()); element.remove(); vi.unstubAllGlobals(); });
async function render(pathname: string) { await act(async () => root.render(<TestPage pathname={pathname} />)); }
async function click(selector: string) { await act(async () => (element.querySelector(selector) as HTMLButtonElement)?.click()); }

it("keeps an approved standalone offering reachable when disabled", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    offering({ slug: "billing-fixture", name: "Monthly fee", runnable: true, participation: access({ enabled: false }) }),
    offering({ slug: "disabled-menu", name: "Disabled menu", participation: access({ enabled: false }) })
  ]);
  await render("/provider");
  const billing = element.querySelector('a[aria-label="Monthly fee · Monthly bills"]');
  expect(billing?.getAttribute("href")).toBe("/provider/offerings/billing-fixture");
  expect(api.listOrderStatistics).not.toHaveBeenCalled();
  expect(billing?.closest("li")?.textContent).toContain("Disabled");
  expect(element.textContent).not.toContain("Disabled menu");
  await render("/provider/offerings/billing-fixture");
  expect(element.textContent).toContain("Billing fixture");
});

it("opens each provider tab at its main view and closes an unsaved menu edit when reselected", async () => {
  api.listOperatorOfferings.mockResolvedValue([offering({ name: "Water can", menu_enabled: true })]);
  const originalURL = window.location.href;
  const scroll = vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  const showPage = () => root.render(<ProviderShell pathname={window.location.pathname} onLogout={async () => {}} />);
  const selectTab = (path: string) => click(`nav[aria-label="Provider workspace"] a[href="${path}"]`);
  window.history.replaceState(null, "", "/provider/menus");
  window.addEventListener("popstate", showPage);
  try {
    await act(async () => showPage());
    await click('button[aria-label="Add item to Water can"]');
    const draft = element.querySelector<HTMLInputElement>('main form input[name="name"]')!;
    draft.value = "Unsaved item";
    const historyLength = window.history.length;
    await selectTab("/provider/menus");
    expect(window.history.length).toBe(historyLength);
    expect(element.querySelector("main form")).toBeNull();
    expect(element.querySelector("main h1")?.textContent).toBe("Offering menus");

    await click('button[aria-label="Add item to Water can"]');
    for (const [path, heading] of [["/provider/tools", "Tools"], ["/provider/work", "Work"], ["/provider", "Dashboard"], ["/provider/menus", "Offering menus"]]) {
      await selectTab(path);
      expect(window.location.pathname).toBe(path);
      expect(element.querySelector("main h1")?.textContent).toBe(heading);
      expect(element.querySelector("main form")).toBeNull();
    }
    expect(scroll).toHaveBeenCalledTimes(5);
    expect(scroll).toHaveBeenLastCalledWith(0, 0);
    expect(commerce.saveProduct).not.toHaveBeenCalled();
    expect(commerce.providerMenu).toHaveBeenCalledTimes(1);
    expect(api.getProviderContext).toHaveBeenCalledTimes(1);
  } finally {
    window.removeEventListener("popstate", showPage);
    window.history.replaceState(null, "", originalURL);
    scroll.mockRestore();
  }
});

it("loads context once and only the resource required by each route", async () => {
  await render("/provider");
  expect(element.querySelector("h1.sr-only")?.textContent).toBe("Dashboard");
  expect(element.querySelector("select")).toBeNull();
  expect(element.querySelector("form")).toBeNull();
  expect(element.textContent).not.toContain("Your offerings");
  expect(element.textContent).not.toContain(provider.name);
  expect(api.listOperatorOfferings).toHaveBeenCalledTimes(1);
  await render("/provider/work");
  const workPage = element.querySelector(".mobile-workspace__page")!;
  expect(workPage.querySelector("h1.sr-only")?.textContent).toBe("Work");
  expect(workPage.querySelector(":scope > :not(.sr-only)")).toBeNull();
  expect(api.listOperatorOfferings).toHaveBeenCalledTimes(1);
  await render("/provider/offerings");
  expect(api.listOperatorOfferings).toHaveBeenCalledWith(provider.id, expect.any(AbortSignal));
  expect(api.listProviderOfferingAccess).not.toHaveBeenCalled();
  expect(api.listOfferings).not.toHaveBeenCalled();
  expect(api.listProviderMembers).not.toHaveBeenCalled();
  await render("/provider/users");
  expect(api.listProviderMembers).toHaveBeenCalledTimes(1);
  await render("/provider/tools");
  expect(api.listProviderTools).toHaveBeenCalledTimes(1);
  expect(api.listBusinessTools).not.toHaveBeenCalled();
  expect(api.listOperatorOfferings).toHaveBeenCalledTimes(1);
  expect(api.getProviderContext).toHaveBeenCalledTimes(1);
});

it("shows scoped order metrics and a detail link in each dashboard card", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    offering({ slug: "water", name: "Water cans" }),
    offering({ slug: "laundry", name: "Laundry", enabled: false, runnable: true }),
    offering({ slug: "pickup", name: "Pickup", participation: access({ enabled: false }) })
  ]);
  api.listOrderStatistics.mockResolvedValue({
    commerce_enabled: true, reporting_time_zone: "UTC", offerings: [{
      catalog_slug: "water", received_today: 6, received_this_month: 9, total: 12,
      by_status: { submitted: 2, acknowledged: 1, accepted: 3, fulfilled: 4, declined: 1, cancelled: 1 }
    }]
  });
  await render("/provider");
  const [water, laundry] = element.querySelectorAll(".provider-offering-card");
  expect(water.querySelector("h2")?.textContent).toBe("Water cans");
  expect(water.querySelector("a")?.getAttribute("href")).toBe("/provider/dashboard/water");
  expect(water.querySelector("button")).toBeNull();
  expect(water.querySelector(".provider-offering-state .sr-only")?.textContent).toBe("Enabled");
  expect(Array.from(water.querySelectorAll("dd"), (value) => value.textContent)).toEqual(["6", "6", "4", "9"]);
  expect(laundry.querySelector("h2")?.textContent).toBe("Laundry");
  expect(laundry.querySelector(".provider-offering-state--limited")?.textContent).toBe("Unavailable");
  expect(Array.from(laundry.querySelectorAll("dd"), (value) => value.textContent)).toEqual(["0", "0", "0", "0"]);
  expect(element.textContent).not.toContain("Sample definition");
  expect(element.querySelectorAll(".provider-offering-card")).toHaveLength(2);
  expect(api.listOrderStatistics).toHaveBeenCalledWith(provider.id, expect.any(AbortSignal));

  await render("/provider/dashboard/water");
  expect(element.querySelector("h1")?.textContent).toBe("Water cans statistics");
  expect(element.textContent).toContain("Current order status");
  expect(element.textContent).toContain("All-time orders");
  expect(element.textContent).not.toContain("Reporting time zone");
  const [, statuses] = element.querySelectorAll(".offering-statistics__group");
  expect(Array.from(statuses.querySelectorAll(":scope > ul > li .offering-statistics__row"), (row) => row.textContent))
    .toEqual(["Pending6", "Submitted2", "Acknowledged1", "Accepted3", "Completed4", "Declined1", "Cancelled1"]);
  expect(statuses.querySelector('a[href="/provider/work?offering=water&status=fulfilled"]')?.textContent).toBe("Completed4");
  expect(statuses.querySelector("details")?.open).toBe(false);
  expect(statuses.querySelector("summary")?.textContent).toBe("Pending6");
  expect(api.listOrderStatistics).toHaveBeenCalledTimes(1);
});

it("does not suggest browsing offerings while the dashboard is loading or has failed", async () => {
  let reject!: (reason: Error) => void;
  api.listOperatorOfferings.mockReturnValue(new Promise((_resolve, fail) => { reject = fail; }));
  await render("/provider");
  expect(element.querySelector('a[href="/provider/operator-offerings"]')).toBeNull();
  await act(async () => reject(new Error("Unavailable")));
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Unavailable");
  expect(element.querySelector('a[href="/provider/operator-offerings"]')).toBeNull();
});

it("shares an authorized offering's measured zero between its card and statistics page", async () => {
  api.listOrderStatistics.mockResolvedValue({ commerce_enabled: false, reporting_time_zone: "UTC", offerings: [] });
  api.listOperatorOfferings.mockResolvedValue([
    offering({ slug: "stats-fixture", runnable: true, authorized_actions: ["open"] }),
    offering({ slug: "definition-only", name: "Catalog entry" })
  ]);
  const metric = { id: "today", label: "Orders today", value: 0 };
  loadStatistics.mockResolvedValue({ summary: [metric], groups: [{ id: "orders", title: "Orders received", metrics: [metric] }] });
  await render("/provider");
  expect(element.querySelector('a[href="/provider/dashboard/stats-fixture"]')).not.toBeNull();
  expect(element.querySelectorAll("dd")).toHaveLength(1);
  expect(element.querySelector("dd")?.textContent).toBe("0");
  expect(loadStatistics).toHaveBeenCalledWith(provider.id, expect.any(AbortSignal));
  await render("/provider/dashboard/stats-fixture");
  expect(element.querySelector("h1")?.textContent).toBe("Sample statistics");
  expect(element.textContent).toContain("Orders received");
  expect(loadStatistics).toHaveBeenCalledTimes(1);

  await render("/provider/dashboard/definition-only");
  expect(element.textContent).toContain("Order reporting is unavailable");
  expect(element.querySelector("dd")).toBeNull();
  await render("/provider/dashboard/other-provider-offering");
  expect(element.textContent).toContain("isn’t enabled for the selected provider");
  expect(loadStatistics).toHaveBeenCalledTimes(1);
});

it("keeps the offering visible when counts fail without substituting zeros", async () => {
  api.listOperatorOfferings.mockResolvedValue([offering()]);
  api.listOrderStatistics.mockRejectedValue(new Error("Reporting is temporarily down"));
  await render("/provider");
  expect(element.querySelector('a[href="/provider/dashboard/sample"]')).not.toBeNull();
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Reporting is temporarily down");
  expect(element.querySelector("dd")).toBeNull();
});

it.each(["/provider/tools/catalog/unknown", "/provider/offerings/definition-only/settings"])("rejects unknown route %s without loading a guessed tab", async (path) => {
  await render(path);
  expect(element.textContent).toContain("page not found");
  expect(api.listOperatorOfferings).not.toHaveBeenCalled();
  expect(api.listProviderTools).not.toHaveBeenCalled();
});

it("does not show onboarding during context loading or failure", async () => {
  let reject!: (reason: Error) => void;
  api.getProviderContext.mockReturnValue(new Promise((_resolve, fail) => { reject = fail; }));
  await render("/provider");
  expect(element.textContent).toContain("Loading provider context");
  expect(element.querySelector("form")).toBeNull();
  await act(async () => reject(new Error("Context unavailable")));
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Context unavailable");
  expect(element.querySelector("form")).toBeNull();
});

it("uses the explicit selected provider and its scoped role", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, selected_provider_id: "two", role: "provider-viewer", providers: [provider, { ...provider, id: "two" }] });
  await render("/provider");
  expect(api.listOperatorOfferings).toHaveBeenCalledWith("two", expect.any(AbortSignal));
});

it.each([
  [{ ...context, selected_provider_id: "", providers: [provider, { ...provider, id: "two" }] }, "Choose a provider to open its workspace."],
  [{ ...context, selected_provider_id: "missing" }, "Provider context is incomplete."]
])("keeps provider resources closed until there is a valid selection", async (value, message) => {
  api.getProviderContext.mockResolvedValue(value);
  await render("/provider/offerings");
  expect(element.textContent).toContain(message);
  expect(api.listOperatorOfferings).not.toHaveBeenCalled();
});

it("creates a provider directly from a completed profile", async () => {
  api.getProviderContext.mockResolvedValueOnce({ user_id: "staff", providers: [] }).mockResolvedValueOnce(context);
  api.createProvider.mockResolvedValue(provider);
  await render("/provider");
  await act(async () => {
    const input = element.querySelector("input")!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set?.call(input, "Local Services");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => element.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })));
  expect(api.createProvider).toHaveBeenCalledWith({ name: "Local Services", description: "" });
  expect(element.querySelector("form")).toBeNull();
  expect(element.textContent).toContain("Dashboard");
});

it("keeps the editable profile on its own route", async () => {
  await render("/provider/profile");
  expect(element.querySelector("form")).not.toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("Profile");
});

it("uses one direct list with distinct loading, failure and empty states", async () => {
  let reject!: (reason: Error) => void;
  api.listOperatorOfferings.mockReturnValueOnce(new Promise((_resolve, fail) => { reject = fail; })).mockResolvedValueOnce([]);
  await render("/provider/offerings");
  expect(element.querySelector("h1.sr-only")?.textContent).toBe("Offerings");
  expect(element.textContent).toContain("Loading offerings");
  expect(element.textContent).not.toContain("No offerings are available.");
  await act(async () => reject(new Error("Catalog unavailable")));
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Catalog unavailable");
  expect(element.textContent).not.toContain("No offerings are available.");
  await click("button");
  expect(element.querySelector(".mobile-workspace__page p")?.textContent).toBe("No offerings are available.");
  expect(element.querySelector(".mobile-workspace__page :is(a, button)")).toBeNull();
});

it("keeps enabled participation visible and disableable when operator availability is off", async () => {
  api.listOperatorOfferings.mockResolvedValueOnce([offering({ enabled: false })]).mockResolvedValueOnce([offering({ enabled: false, participation: access({ enabled: false }), authorized_actions: [] })]);
  api.setProviderOfferingAccess.mockResolvedValue(access({ enabled: false }));
  await render("/provider/offerings");
  expect(element.querySelectorAll(".workspace-resource")).toHaveLength(1);
  expect(element.querySelector(".provider-offering-row__status")?.getAttribute("title")).toBe("Currently unavailable from the operator.");
  await click('[role="switch"]');
  expect(api.setProviderOfferingAccess).toHaveBeenCalledWith(provider.id, "sample", false);
  expect(element.querySelectorAll(".workspace-resource")).toHaveLength(0);
  expect(element.textContent).toContain("No offerings are available.");
});

it("shows enabled and disabled offerings in one list on both routes", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    offering(),
    offering({ slug: "other", name: "Other", participation: access({ enabled: false }), authorized_actions: ["enable"] })
  ]);
  const names = () => Array.from(element.querySelectorAll(".provider-offering-row h2"), heading => heading.textContent);
  await render("/provider/offerings");
  expect(names()).toEqual(["Sample", "Other"]);
  expect(Array.from(element.querySelectorAll('[role="switch"]'), control => control.getAttribute("aria-checked"))).toEqual(["true", "false"]);
  expect(element.querySelector(".mobile-workspace__page a")).toBeNull();
  await render("/provider/operator-offerings");
  expect(names()).toEqual(["Sample", "Other"]);
  expect(api.listOperatorOfferings).toHaveBeenCalledTimes(1);
});

it.each(["provider-viewer", "provider-operator", undefined])("blocks direct management links for %s while keeping dashboard offerings", async (role) => {
  api.getProviderContext.mockResolvedValue({ ...context, role });
  await render("/provider/offerings");
  expect(element.textContent).toContain("Only provider admins");
  await render("/provider/operator-offerings");
  expect(element.textContent).toContain("Only provider admins");
  expect(api.listOperatorOfferings).not.toHaveBeenCalled();
  api.listOperatorOfferings.mockResolvedValue([offering({ authorized_actions: [] })]);
  await render("/provider");
  expect(element.querySelector(".provider-offering-card h2")?.textContent).toBe("Sample");
  expect(element.querySelector('a[href="/provider/offerings"]')).toBeNull();
});

it("uses authorized actions rather than inferring permission from approved state", async () => {
  api.listOperatorOfferings.mockResolvedValue([offering({ participation: access({ enabled: false }), authorized_actions: [] })]);
  await render("/provider/offerings");
  expect((element.querySelector('[role="switch"]') as HTMLButtonElement).disabled).toBe(true);
  expect(element.textContent).not.toContain("Request approval");
});

it("requests and enables participation in one action when approval is automatic", async () => {
  api.listOperatorOfferings.mockResolvedValueOnce([offering({ participation: undefined, authorized_actions: ["request"] })]).mockResolvedValueOnce([offering({ participation: access({ status: "approved", enabled: true }), authorized_actions: ["disable"] })]);
  api.requestProviderOfferingAccess.mockResolvedValue(access({ status: "approved", enabled: true }));
  await render("/provider/offerings");
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("false");
  await click('[role="switch"]');
  expect(api.requestProviderOfferingAccess).toHaveBeenCalledWith(provider.id, "sample");
  expect(element.querySelector(".provider-offering-row__status")?.getAttribute("aria-label")).toBe("Active");
  expect(element.textContent).toContain("Sample enabled.");
  expect(api.listProviderOfferingAccess).not.toHaveBeenCalled();
});

it("keeps saved switch state when enablement fails", async () => {
  api.listOperatorOfferings.mockResolvedValue([offering({ participation: access({ enabled: false }), authorized_actions: ["enable"] })]);
  api.setProviderOfferingAccess.mockRejectedValue(new Error("Enable failed"));
  await render("/provider/offerings");
  await click('[role="switch"]');
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Enable failed");
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("false");
});

it("toggles approved participation and reloads the saved state without a visible status label", async () => {
  const disabled = offering({ participation: access({ enabled: false }), authorized_actions: ["enable"] });
  api.listOperatorOfferings.mockResolvedValueOnce([disabled]).mockResolvedValueOnce([offering()]).mockResolvedValueOnce([disabled]);
  api.setProviderOfferingAccess.mockResolvedValueOnce(access()).mockResolvedValueOnce(access({ enabled: false }));
  await render("/provider/offerings");
  await click('[role="switch"]');
  expect(api.setProviderOfferingAccess).toHaveBeenCalledWith(provider.id, "sample", true);
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("true");
  await click('[role="switch"]');
  expect(api.setProviderOfferingAccess).toHaveBeenLastCalledWith(provider.id, "sample", false);
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("false");
  const dot = element.querySelector(".provider-offering-row__status");
  expect(dot?.getAttribute("aria-label")).toBe("Disabled");
  expect(dot?.textContent).toBe("");
  expect(element.textContent).not.toContain("Approved");
  expect(api.listProviderOfferingAccess).not.toHaveBeenCalled();
});

it("does not advertise runnable definitions without registered UI implementation", async () => {
  api.listOperatorOfferings.mockResolvedValue([offering({ runnable: true, authorized_actions: ["disable", "open"] })]);
  await render("/provider/offerings");
  expect(element.querySelector('a[href="/provider/offerings/sample"]')).toBeNull();
  expect(element.textContent).not.toContain("Catalog definition only");
});

it("omits unavailable offerings with no enabled participation", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    offering({ enabled: false, participation: undefined, authorized_actions: [] }),
    offering({ slug: "available", name: "Available" })
  ]);
  await render("/provider/offerings");
  expect(element.querySelectorAll(".provider-offering-row")).toHaveLength(1);
  expect(element.textContent).toContain("Available");
});

it("shows platform access and the saved provider setting independently in compact rows", async () => {
  api.listOperatorOfferings.mockResolvedValue([
    offering({ slug: "water-can", name: "Water cans", description: "Water delivery.", participation: access({ reviewed_by: "system:approval-policy", review_reason: "auto-approved by policy" }) }),
    offering({ slug: "pending", name: "Pending offering", participation: access({ status: "pending", enabled: false }), authorized_actions: [] }),
    offering({ slug: "declined", name: "Declined offering", participation: access({ status: "rejected", enabled: false, review_reason: "Supply a service area." }), authorized_actions: ["request"] }),
    offering({ slug: "suspended", name: "Suspended offering", participation: access({ suspended: true }) }),
    offering({ slug: "available", name: "Available offering", participation: access({ enabled: false }), authorized_actions: ["enable"] })
  ]);
  await render("/provider/offerings");
  const rows = Array.from(element.querySelectorAll(".provider-offering-row"));
  const dots = rows.map(row => row.querySelector(".provider-offering-row__status"));
  expect(dots.map(dot => dot?.textContent)).toEqual(["", "", "", "", ""]);
  expect(dots.map(dot => dot?.getAttribute("aria-label"))).toEqual(["Active", "Pending review", "Declined", "Suspended", "Disabled"]);
  expect(dots[0]?.classList.contains("workspace-status--success")).toBe(true);
  expect(rows[0].querySelector(".provider-offering-row__description")?.textContent).toBe("Water delivery.");
  expect(rows[2].querySelector(".provider-offering-row__description")?.textContent).toContain("Operator note · Supply a service area.");
  expect(rows[0].textContent).not.toContain("water-can");
  expect(rows[1].querySelector<HTMLButtonElement>('[role="switch"]')?.disabled).toBe(true);
  expect(rows[2].querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("false");
  expect(rows[2].querySelector<HTMLButtonElement>('[role="switch"]')?.disabled).toBe(false);
  expect(rows[3].querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("true");
  expect(rows[4].querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("false");
});

it("ignores late catalog responses after route navigation and aborts their signal", async () => {
  let finish!: (items: CatalogOffering[]) => void;
  api.listOperatorOfferings.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  await render("/provider/offerings");
  const signal = api.listOperatorOfferings.mock.calls[0][1] as AbortSignal;
  await render("/provider/tools");
  expect(signal.aborted).toBe(true);
  await act(async () => finish([offering()]));
  expect(element.textContent).not.toContain("Sample definition");
});

it("keeps staff failures distinct from empty membership and inactive profiles read-only", async () => {
  api.listProviderMembers.mockRejectedValue(new Error("Staff unavailable"));
  await render("/provider/users");
  expect(element.textContent).not.toContain("No provider staff");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Staff unavailable");
  act(() => root.unmount());
  root = createRoot(element);
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{ ...provider, active: false }] });
  await render("/provider/users");
  expect(element.querySelector("form")).toBeNull();
});

it("shows a readable team roster and keeps the existing add form collapsed by default", async () => {
  const viewerID = "f".repeat(32);
  api.listProviderMembers.mockResolvedValue([
    { user_id: context.user_id, provider_id: provider.id, role: "provider-admin", active: true, created_at: "2026-12-01T08:00:00Z" },
    { user_id: viewerID, provider_id: provider.id, role: "provider-viewer", active: false, created_at: "2026-12-07T08:00:00Z" }
  ]);
  await render("/provider/users");
  expect(element.querySelector('h1')?.textContent).toBe("Staff");
  expect(Array.from(element.querySelectorAll("li h2"), (heading) => heading.textContent)).toEqual(["You", "Staff member"]);
  expect(Array.from(element.querySelectorAll("li .workspace-status"), (status) => status.textContent)).toEqual(["Active", "Inactive"]);
  expect(element.querySelector("li p")?.textContent).toContain("Admin · Added");
  expect(element.querySelectorAll("time")).toHaveLength(2);
  expect(element.textContent).not.toContain(viewerID);
  expect(element.querySelector('[aria-controls="provider-add-staff"]')?.getAttribute("aria-expanded")).toBe("false");
  expect(element.querySelector<HTMLElement>("#provider-add-staff")?.hidden).toBe(true);
});

it("shows the scoped role for each provider without fetching a staff roster", async () => {
  const second = { ...provider, id: "two", name: "Other provider" };
  const providers = [provider, second];
  api.getProviderContext.mockImplementation(async (id?: string) => ({
    user_id: context.user_id, providers, selected_provider_id: id,
    role: id === provider.id ? "provider-operator" : id ? "provider-viewer" : undefined
  }));
  await render("/provider/roles");
  expect(element.querySelector("h1")?.textContent).toBe("My roles");
  expect(element.textContent).toContain("Choose a provider to see your role there.");
  expect(element.querySelector('[role="alert"]')).toBeNull();
  const select = element.querySelector("select")!;
  expect(Array.from(select.options, (option) => option.label)).toEqual(["Choose a provider", provider.name, second.name]);
  const choose = async (id: string) => act(async () => {
    select.value = id;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await choose(provider.id);
  expect(element.querySelector("h2")?.textContent).toBe(provider.name);
  expect(element.querySelector(".mobile-workspace__page p")?.textContent).toBe("Staff");
  await choose(second.id);
  expect(element.querySelector("h2")?.textContent).toBe(second.name);
  expect(element.querySelector(".mobile-workspace__page p")?.textContent).toBe("Viewer");
  await render("/provider/users");
  expect(element.querySelector("h1")?.textContent).toBe("My roles");
  expect(api.listProviderMembers).not.toHaveBeenCalled();
});

it("reloads the selected provider role after saving staff so self-demotion removes management controls", async () => {
  const actor = "a".repeat(32);
  const providers = [provider, { ...provider, id: "two", name: "Other provider" }];
  api.getProviderContext.mockResolvedValueOnce({ user_id: actor, providers })
    .mockResolvedValueOnce({ ...context, user_id: actor, providers })
    .mockResolvedValueOnce({ ...context, user_id: actor, providers, role: "provider-viewer" });
  api.addProviderMember.mockResolvedValue({ provider_id: provider.id, user_id: actor, role: "provider-viewer", active: true });
  await render("/provider/users");
  await act(async () => {
    const select = element.querySelector("select")!;
    select.value = provider.id;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
  expect(element.querySelector("form")).not.toBeNull();
  await act(async () => {
    const input = element.querySelector("form input")!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")?.set?.call(input, actor);
    input.dispatchEvent(new Event("input", { bubbles: true }));
    const role = element.querySelector("form select") as HTMLSelectElement;
    role.value = "provider-viewer";
    role.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await act(async () => element.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })));
  expect(api.addProviderMember).toHaveBeenCalledWith(provider.id, { user_id: actor, role: "provider-viewer" });
  expect(api.getProviderContext.mock.calls.map(([id]) => id)).toEqual([undefined, provider.id, provider.id]);
  expect(api.listProviderMembers).toHaveBeenCalledTimes(2);
  expect(element.querySelector("form")).toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("My roles");
  expect(element.querySelector(".mobile-workspace__page p")?.textContent).toBe("Viewer");
  api.listOperatorOfferings.mockResolvedValue([offering({ authorized_actions: ["enable"], participation: access({ enabled: false }) })]);
  await render("/provider/operator-offerings");
  expect(element.textContent).toContain("Only provider admins");
});

it("lists supported tools in platform order with their provider status and toggle", async () => {
  api.listProviderTools.mockResolvedValue([
    { tool_id: "one", name: "Records", enabled: true, category: "operations", description: "Tool description", configuration: {} },
    { tool_id: "two", name: "Planning", enabled: false, category: "operations", description: "", configuration: {} }
  ]);
  await render("/provider/tools");
  expect(element.querySelector("h1.sr-only")?.textContent).toBe("Tools");
  expect(element.textContent).not.toContain("Tool description");
  const rows = Array.from(element.querySelectorAll(".provider-tool-row"));
  expect(rows.map(row => row.querySelector("h2")?.textContent)).toEqual(["Records", "Planning"]);
  expect(rows.map(row => row.querySelector(".workspace-status")?.textContent)).toEqual(["Enabled", "Disabled"]);
  expect(rows.map(row => row.querySelector('[aria-label="Status"] [role="switch"]')?.getAttribute("aria-checked"))).toEqual(["true", "false"]);
  expect(element.querySelector(".mobile-workspace__page a")).toBeNull();
  await render("/provider/tools/catalog");
  expect(element.querySelectorAll(".provider-tool-row")).toHaveLength(2);
  expect(api.listProviderTools).toHaveBeenCalledTimes(1);
});

it("shows a concise empty state when the platform returns no tools", async () => {
  await render("/provider/tools");
  const page = element.querySelector(".mobile-workspace__page")!;
  expect(page.querySelector(":scope > p")?.textContent).toBe("No business tools are available.");
  expect(page.querySelector("a")).toBeNull();
});

it("shows platform tools read-only before profile completion", async () => {
  api.getProviderContext.mockResolvedValue({ user_id: "staff", providers: [] });
  api.listBusinessTools.mockResolvedValue([{ tool_id: "one", name: "Planning", category: "operations", description: "" }]);
  await render("/provider/tools");
  expect(element.textContent).toContain("Planning");
  expect(element.querySelector(".workspace-status")?.textContent).toBe("Available");
  expect(element.querySelector('[role="switch"]')).toBeNull();
});

it("shows provider tool status to staff with read-only access", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, role: "provider-viewer" });
  api.listProviderTools.mockResolvedValue([{ tool_id: "one", name: "Planning", enabled: true, configuration: {} }]);
  await render("/provider/tools");
  expect(element.querySelector(".workspace-status")?.textContent).toBe("Enabled");
  expect(element.querySelector('[role="switch"]')).toBeNull();
});

it("retries tool failures without reloading unrelated resources", async () => {
  api.listProviderTools.mockRejectedValueOnce(new Error("Tools unavailable")).mockResolvedValueOnce([]);
  await render("/provider/tools");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Tools unavailable");
  expect(element.textContent).not.toContain("No business tools");
  await click("button");
  expect(api.listProviderTools).toHaveBeenCalledTimes(2);
  expect(api.listOperatorOfferings).not.toHaveBeenCalled();
});


it("edits each offering's items in one form with independent variant prices and an optional description", async () => {
  const item = { id: "refill", product_id: "refill", name: "Refill", description: "Water delivery", variant: "20 L", provider_id: provider.id, offering_slug: "water-can", price_minor: 4000, currency: "INR", published: true, version: 1, zonities: ["zone-a"] };
  const variant = { ...item, id: "small-refill", variant: "10 L", price_minor: 2500 };
  api.listOperatorOfferings.mockResolvedValue([
    offering({ slug: "water-can", name: "Water can", menu_enabled: true }),
    offering({ slug: "laundry", name: "Laundry", menu_enabled: true }),
    offering({ slug: "suspended", menu_enabled: true, participation: access({ suspended: true }) }),
    offering({ slug: "disabled", menu_enabled: true, participation: access({ enabled: false }) }),
    offering({ slug: "no-menu" })
  ]);
  commerce.providerMenu.mockImplementation(async (_providerID, slug) => slug === "water-can" ? [item, variant] : []);
  commerce.saveProduct.mockImplementation(async input => ({ items: input.variants.map((row: { id?: string; version?: number; name: string; price_minor: number; currency: string }, i: number) => ({
    id: row.id ?? `wash-${i}`, product_id: input.product_id ?? "wash", name: input.name, description: input.description,
    variant: row.name, price_minor: row.price_minor, currency: row.currency, provider_id: input.provider_id, offering_slug: input.offering_slug,
    published: !!row.id, version: (row.version ?? 0) + 1
  })) }));

  await render("/provider");
  expect(element.querySelector('[href="/provider/dashboard/water-can/menu"]')).toBeNull();
  expect(commerce.providerMenu).not.toHaveBeenCalled();
  api.listOrderStatistics.mockClear();
  api.listOrderStatistics.mockRejectedValue(new Error("Reporting is temporarily down"));
  await render("/provider/menus");
  expect(api.listOrderStatistics).not.toHaveBeenCalled();
  expect(element.querySelector("h1.sr-only")?.textContent).toBe("Offering menus");
  const cards = [...element.querySelectorAll(".provider-menu-sections > li.workspace-resource")];
  expect(cards.map(card => card.querySelector("header h2")?.textContent)).toEqual(["Water can", "Laundry"]);
  expect(cards[0].querySelector("header button")?.textContent).toBe("Add item");
  expect(cards.map(card => card.querySelector(".provider-menu-count")?.textContent)).toEqual(["1 item", "0 items"]);
  expect(cards[1].querySelector(".provider-menu-items")).toBeNull();
  expect(element.textContent).not.toContain("Your menu is empty");
  expect(commerce.providerMenu.mock.calls.map(([id, slug]) => [id, slug])).toEqual([[provider.id, "water-can"], [provider.id, "laundry"]]);

  const menuRows = cards[0].querySelectorAll(".provider-menu-items > li");
  expect(menuRows).toHaveLength(1);
  expect(menuRows[0].querySelector(".provider-menu-item__price")?.textContent).toBe(`From ${money(2500, "INR")}+`);
  const actions = menuRows[0].querySelector('button[aria-label="Actions for Refill"]')!;
  expect(actions.querySelector('svg[aria-hidden="true"]')).not.toBeNull();
  const summary = menuRows[0].querySelector<HTMLButtonElement>(".provider-menu-item__summary")!;
  const details = menuRows[0].querySelector<HTMLElement>(".provider-menu-item__details")!;
  expect(details.hidden).toBe(true);
  expect(summary.getAttribute("aria-expanded")).toBe("false");
  await act(async () => summary.click());
  expect(details.hidden).toBe(false);
  expect(details.textContent).toContain("Water delivery");
  expect(details.textContent).toContain("20 L");
  expect(details.textContent).toContain("10 L");
  await act(async () => summary.click());
  expect(details.hidden).toBe(true);
  await click('button[aria-label="Actions for Refill"]');
  await click('[role="menuitem"]');
  const form = element.querySelector("form")!;
  expect(menuRows[0].querySelector("form")).toBe(form);
  expect(form.querySelectorAll('input[name="price"]')).toHaveLength(2);
  const fill = (field: HTMLInputElement, value: string) => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(field, value);
    field.dispatchEvent(new Event("input", { bubbles: true }));
  };
  await act(async () => fill(form.querySelector<HTMLInputElement>('input[name="price"]')!, "45"));
  await click('button[aria-label="Add another variant"]');
  await act(async () => {
    fill(form.querySelectorAll<HTMLInputElement>('input[name="variant"]')[2], "30 L");
    fill(form.querySelectorAll<HTMLInputElement>('input[name="price"]')[2], "60");
  });
  await act(async () => form.requestSubmit());
  expect(commerce.saveProduct).toHaveBeenCalledWith(expect.objectContaining({ product_id: item.product_id, offering_slug: "water-can", variants: [
    { id: item.id, version: 1, name: "20 L", price_minor: 4500, currency: "INR" },
    { id: variant.id, version: 1, name: "10 L", price_minor: 2500, currency: "INR" },
    { name: "30 L", price_minor: 6000, currency: "INR" }
  ] }));
  expect(element.textContent).toContain("Menu saved.");

  await click('button[aria-label="Add item to Laundry"]');
  const addForm = element.querySelector("form")!;
  expect(addForm.querySelector("textarea")?.required).toBe(false);
  expect(addForm.querySelectorAll('input[name="variant"]')).toHaveLength(1);
  await click('button[aria-label="Add another variant"]');
  await act(async () => {
    addForm.querySelector<HTMLInputElement>('input[name="name"]')!.value = "Wash and fold";
    const names = addForm.querySelectorAll<HTMLInputElement>('input[name="variant"]');
    const prices = addForm.querySelectorAll<HTMLInputElement>('input[name="price"]');
    expect(Array.from(names).every(name => name.required)).toBe(true);
    expect(Array.from(prices).every(price => price.required)).toBe(true);
    fill(names[0], "Small bag");
    fill(prices[0], "120");
    fill(names[1], "Large bag");
    fill(prices[1], "200");
  });
  await act(async () => addForm.requestSubmit());
  expect(commerce.saveProduct).toHaveBeenLastCalledWith(expect.objectContaining({
    provider_id: provider.id, offering_slug: "laundry", name: "Wash and fold", description: "", variants: [
      { name: "Small bag", price_minor: 12000, currency: "INR" }, { name: "Large bag", price_minor: 20000, currency: "INR" }
    ]
  }));
  expect(commerce.saveItem).not.toHaveBeenCalled();
  expect(element.querySelector(".provider-menu-sections > li:last-child .provider-menu-item__name")?.textContent).toBe("Wash and fold");
  expect(cards.map(card => card.querySelector(".provider-menu-count")?.textContent)).toEqual(["1 item", "1 item"]);
});

it("shows an unavailable menu as a failure without reporting zero items or enabling edits", async () => {
  api.listOperatorOfferings.mockResolvedValue([offering({ menu_enabled: true })]);
  const { commerceAPI } = await vi.importActual<typeof import("../workspaces/commerce/api")>("../workspaces/commerce/api");
  const fetchMenu = vi.fn().mockResolvedValue(new Response("Not found", { status: 404 }));
  vi.stubGlobal("fetch", fetchMenu);
  commerce.providerMenu.mockImplementation(commerceAPI.providerMenu);
  await render("/provider/menus");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("This offering menu is unavailable.");
  expect(element.textContent).not.toContain("0 items");
  expect(element.textContent).not.toContain("Add item");
  expect(commerce.providerMenu).toHaveBeenCalledOnce();
  expect(api.listOrderStatistics).not.toHaveBeenCalled();
});

it("skips menu reads when the provider has no enabled menu offerings", async () => {
  await render("/provider/menus");
  expect(element.textContent).toContain("No offering menus are enabled for this provider.");
  expect(commerce.providerMenu).not.toHaveBeenCalled();
  expect(api.listOrderStatistics).not.toHaveBeenCalled();
});

it("blocks staff from loading the Menus page by URL", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, role: "provider-operator" });
  await render("/provider/menus");
  expect(element.textContent).toContain("Only provider admins");
  expect(api.listOperatorOfferings).not.toHaveBeenCalled();
  expect(commerce.providerMenu).not.toHaveBeenCalled();
});


it("filters the full Work queue when opening an order-status link", async () => {
  window.history.replaceState(null, "", "/provider/work?offering=water-can&status=accepted");
  try {
    await render("/provider/work");
    expect(commerce.work).toHaveBeenCalledWith(provider.id, { offering: "water-can", status: "accepted" }, "", expect.any(AbortSignal));
    expect(element.textContent).toContain("No orders match these filters");
  } finally {
    window.history.replaceState(null, "", "/");
  }
});

it("confirms deleting an item and removes all its variants from the menu", async () => {
  const item = { id: "refill", product_id: "refill", name: "Refill", description: "", variant: "20 L", provider_id: provider.id, offering_slug: "water-can", price_minor: 4000, currency: "INR", published: true, version: 1 };
  commerce.providerMenu.mockResolvedValue([item, { ...item, id: "small", variant: "10 L" }]);
  commerce.deleteProduct.mockResolvedValue(undefined);
  const confirm = vi.spyOn(window, "confirm").mockReturnValueOnce(false).mockReturnValueOnce(true);
  try {
    await render("/provider/dashboard/water-can/menu");
    await click('button[aria-label="Actions for Refill"]');
    await click('[role="menuitem"]:last-child');
    expect(commerce.deleteProduct).not.toHaveBeenCalled();
    await click('button[aria-label="Actions for Refill"]');
    await click('[role="menuitem"]:last-child');
    expect(commerce.deleteProduct).toHaveBeenCalledExactlyOnceWith(provider.id, "water-can", "refill");
    expect(element.querySelector(".provider-menu-item-entry")).toBeNull();
    expect(element.textContent).toContain("Item deleted.");
  } finally { confirm.mockRestore(); }
});

it("keeps draft item editing and zonity management on separate routes", async () => {
  const item = { id: "refill", product_id: "refill", name: "Refill", description: "Water delivery", variant: "20 L", provider_id: provider.id, offering_slug: "water-can", price_minor: 4000, currency: "INR", published: false, version: 1 };
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{ ...provider, settings: zonitySettings }] });
  commerce.providerMenu.mockResolvedValue([item]);
  commerce.nearbyZonities.mockResolvedValue({ zonities: [{ id: "north", name: "North Court" }], total: 1 });
  const covered = { ...item, version: 2, zonities: ["north"] };
  const published = { ...covered, version: 3, published: true };
  commerce.saveItem.mockResolvedValueOnce(covered).mockResolvedValueOnce(published);
  await render("/provider/dashboard/water-can/menu");
  await click('button[aria-label="Actions for Refill"]');
  await click('[role="menuitem"]');
  expect(element.querySelector('input[name="name"]')).not.toBeNull();
  expect(element.querySelector('input[type="search"]')).toBeNull();
  expect(commerce.nearbyZonities).not.toHaveBeenCalled();
  expect(element.querySelector('nav a[href="/provider/dashboard/water-can/zonities"]')?.textContent).toBe("Zonities");

  await render("/provider/dashboard/water-can/zonities");
  expect(element.querySelector('nav a[aria-current="page"]')?.textContent).toBe("Zonities");
  expect(element.querySelector('input[name="name"]')).toBeNull();
  await act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === "Add North Court")?.click());
  await act(async () => element.querySelector("form")?.requestSubmit());
  expect(commerce.saveItem).toHaveBeenCalledWith({ ...item, zonities: ["north"] });
  expect(element.textContent).toContain("Zonities saved.");

  await render("/provider/dashboard/water-can/menu");
  expect(element.textContent).not.toContain("Publish");
  await click('button[aria-label="Actions for Refill"]');
  await click('[role="menuitem"]');
  const form = element.querySelector("form")!;
  const price = form.querySelector<HTMLInputElement>('input[name="price"]')!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(price, "45");
    price.dispatchEvent(new Event("input", { bubbles: true }));
  });
  const publish = [...form.querySelectorAll("button")].find(button => button.textContent === "Publish")!;
  expect(publish.disabled).toBe(false);
  await act(async () => publish.click());
  expect(commerce.saveItem).toHaveBeenLastCalledWith({ ...covered, published: true });
  expect(price.value).toBe("45");
  expect(form.textContent).toContain("Published");
  commerce.saveProduct.mockResolvedValue({ items: [{ ...published, price_minor: 4500, version: 4 }] });
  await act(async () => form.requestSubmit());
  expect(commerce.saveProduct).toHaveBeenCalledWith(expect.objectContaining({ variants: [
    { id: item.id, version: 3, name: item.variant, price_minor: 4500, currency: "INR" }
  ] }));
  expect(commerce.providerMenu).toHaveBeenCalledTimes(1);
});

it("saves the provider settings document and uses the updated range on the standalone Zonities page", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{ ...provider, settings: zonitySettings }] });
  const settings = { zonities: { search: { ...zonitySettings.zonities.search, radius_km: 35 } } };
  api.updateSettings.mockResolvedValue(settings);
  commerce.nearbyZonities.mockResolvedValue({ zonities: [{ id: "north", name: "North Court", distance_km: 25 }], total: 1, radius_km: 35 });

  await render("/provider/settings");
  expect(element.querySelector("h1")?.textContent).toBe("Settings");
  expect(element.querySelector(".mobile-workspace__page a")).toBeNull();
  expect(commerce.nearbyZonities).not.toHaveBeenCalled();
  expect(element.querySelectorAll("form input")).toHaveLength(1);
  expect(element.textContent).toContain("12.720000°");
  expect(element.textContent).toContain("77.710000°");
  expect(element.textContent).toContain("Serving area radius (km)");
  const input = element.querySelector<HTMLInputElement>('input[max="100"]')!;
  expect(input.value).toBe("20");
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, "35");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => element.querySelector("form")?.requestSubmit());
  expect(api.updateSettings).toHaveBeenCalledWith(provider.id, settings);
  expect(element.textContent).toContain("Settings saved.");

  await render("/provider/zonities");
  expect(element.querySelector("h1")?.textContent).toBe("Zonities we serve");
  expect(element.querySelector("form")).toBeNull();
  expect(commerce.nearbyZonities).toHaveBeenCalledWith(provider.id, 0, [], expect.any(AbortSignal));
  expect(element.querySelector("summary strong")?.textContent).toBe("North Court");
  expect(element.querySelector("summary .workspace-status--error")).not.toBeNull();
  expect(element.textContent).not.toContain("25.0 km");
});

it("uses offering switches to start and stop serving", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{ ...provider, settings: zonitySettings }] });
  api.listOperatorOfferings.mockResolvedValue([offering({ slug: "water-can", name: "Water can", menu_enabled: true })]);
  commerce.nearbyZonities.mockResolvedValue({ zonities: [{ id: "north", name: "North Court" }], total: 1 });
  const enabled = [{ zonity_id: "north", offering_slug: "water-can" }];
  commerce.providerZonityCoverage.mockResolvedValueOnce({ enabled: [], outside_range: [] })
    .mockResolvedValueOnce({ enabled, outside_range: [] })
    .mockResolvedValueOnce({ enabled: [], outside_range: [] });
  await render("/provider/zonities");
  expect(element.querySelector("summary .workspace-status--error")).not.toBeNull();
  expect(element.querySelector('[aria-label="0 enabled offerings"]')).not.toBeNull();
  expect(element.querySelector('button[aria-label="Actions for North Court"]')).toBeNull();
  await click("summary");
  await click('[aria-label="Enable Water can in North Court"]');
  expect(commerce.setProviderZonityCoverage).toHaveBeenCalledWith({ provider_id: provider.id, zonity_id: "north", offering_slug: "water-can", enabled: true });
  expect(element.querySelector("summary .workspace-status--success")).not.toBeNull();
  expect(element.querySelector('[aria-label="1 enabled offering"]')).not.toBeNull();
  await click('[aria-label="Disable Water can in North Court"]');
  expect(element.querySelector("summary .workspace-status--error")).not.toBeNull();
});

it("expands zonities into scoped switches, updates counts after saving, and preserves paging", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{ ...provider, settings: zonitySettings }] });
  api.listOperatorOfferings.mockResolvedValue([
    offering({ slug: "water-can", name: "Water can", menu_enabled: true }),
    offering({ slug: "laundry", name: "Laundry", menu_enabled: true }),
    offering({ slug: "delivery", name: "Delivery", menu_enabled: true, participation: access({ enabled: false }) })
  ]);
  commerce.nearbyZonities.mockImplementation(async (_provider, offset) => ({
    total: 2,
    zonities: offset === 0 ? [{ id: "near", name: "Near Court", distance_km: 2 }] : [{ id: "far", name: "Far Court", distance_km: 5 }]
  }));
  const outside = { id: "outside", name: "Outside Court", distance_km: 30 };
  const closerOutside = { id: "closer-outside", name: "West Court", distance_km: 25 };
  const enabled = ["near", outside.id, closerOutside.id].map(zonity_id => ({ zonity_id, offering_slug: "water-can" }));
  const outside_range = [outside, closerOutside];
  const zonities = ["near", "far", "outside", "closer-outside"].map(zonity_id => ({ zonity_id, serving: true }));
  commerce.providerZonityCoverage.mockResolvedValueOnce({ enabled, outside_range, zonities })
    .mockResolvedValueOnce({ enabled: [...enabled, { zonity_id: "near", offering_slug: "laundry" }], outside_range, zonities });
  await render("/provider/zonities");
  const near = element.querySelector<HTMLDetailsElement>("details")!;
  expect(near.open).toBe(false);
  expect(near.querySelector("summary .workspace-status--success")?.textContent).toBe("");
  expect(near.querySelector('[aria-label="1 enabled offering"]')?.textContent).toBe("1");
  await act(async () => near.querySelector("summary")?.click());
  expect(near.open).toBe(true);
  expect(near.querySelector<HTMLButtonElement>('[aria-label="Enable Delivery in Near Court"]')?.disabled).toBe(true);
  await click('[aria-label="Enable Laundry in Near Court"]');
  expect(commerce.setProviderZonityCoverage).toHaveBeenCalledWith({ provider_id: provider.id, zonity_id: "near", offering_slug: "laundry", enabled: true });
  expect(near.querySelector("summary .workspace-status--success")?.textContent).toBe("");
  expect(near.querySelector('[aria-label="2 enabled offerings"]')?.textContent).toBe("2");
  expect(near.querySelector('[aria-label="Disable Laundry in Near Court"]')?.getAttribute("aria-checked")).toBe("true");
  await act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === "More zonities")?.click());
  expect(commerce.nearbyZonities).toHaveBeenCalledWith(provider.id, 1, []);
  const list = element.querySelector('ul[aria-label="Zonities"]')!;
  expect(Array.from(list.querySelectorAll("summary strong"), item => item.textContent)).toEqual(["Near Court", "Far Court", "West Court", "Outside Court"]);
  expect(list.querySelectorAll('summary [aria-label="0 enabled offerings"]')).toHaveLength(1);
  expect(element.querySelector("h2")).toBeNull();
  expect(commerce.providerMenu).not.toHaveBeenCalled();
});

it.each(["/provider/zonities", "/provider/dashboard/water-can/zonities", "/provider/settings", "/provider/settings/zonities"])("shows Profile for an internal provider at the old %s bookmark", async path => {
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{
    ...provider, provider_type: "internal", managed_zonities: [{ id: "north", name: "North Court" }]
  }] });
  await render(path);
  expect(element.querySelector("h1")?.textContent).toBe("Profile");
  expect(Array.from(element.querySelectorAll("dl dd"), item => item.textContent)).toContain("North Court");
  expect(commerce.nearbyZonities).not.toHaveBeenCalled();
  expect(commerce.providerZonityCoverage).not.toHaveBeenCalled();
});

it("requires a saved location before discovering nearby zonities", async () => {
  await render("/provider/zonities");
  expect(element.querySelector('a[href="/provider/settings"]')?.textContent).toBe("Set a provider location and serving radius");
  expect(commerce.nearbyZonities).not.toHaveBeenCalled();
});

it("protects the standalone Zonities route for provider admins", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, role: "provider-operator", providers: [{ ...provider, settings: zonitySettings }] });
  await render("/provider/zonities");
  expect(element.textContent).toContain("Only provider admins can manage zonities.");
  expect(commerce.nearbyZonities).not.toHaveBeenCalled();
  expect(api.listOperatorOfferings).not.toHaveBeenCalled();
});

it("prompts for provider settings before loading nearby zonities", async () => {
  commerce.providerMenu.mockResolvedValue([{ id: "refill", name: "Refill", version: 1 }]);
  await render("/provider/dashboard/water-can/zonities");
  expect(element.querySelector('a[href="/provider/settings"]')?.textContent).toBe("Set a provider location and serving radius");
  expect(commerce.nearbyZonities).not.toHaveBeenCalled();
});

it("opens the one-page settings form for the old bookmark and reports a missing location", async () => {
  await render("/provider/settings/zonities");
  expect(element.querySelector("h1")?.textContent).toBe("Settings");
  expect(element.querySelector<HTMLInputElement>('input[max="100"]')?.value).toBe("10");
  await act(async () => element.querySelector("form")?.requestSubmit());
  expect(element.querySelector('fieldset[aria-invalid="true"]')?.textContent).toContain("Choose a provider location.");
  expect(element.querySelectorAll("form input")).toHaveLength(1);
  expect(api.updateSettings).not.toHaveBeenCalled();
});

it("uses current location without exposing coordinate inputs", async () => {
  const coords = { latitude: 12.123456789, longitude: 77.987654321 };
  const saved = { zonities: { search: { ...coords, radius_km: 10 } } };
  api.updateSettings.mockResolvedValue(saved);
  vi.stubGlobal("navigator", { geolocation: { getCurrentPosition: (done: PositionCallback) => done({ coords } as GeolocationPosition) } });
  await render("/provider/settings");
  await act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === "Use current location")?.click());
  expect(element.textContent).toContain("12.123457°");
  expect(element.textContent).toContain("77.987654°");
  expect(api.updateSettings).not.toHaveBeenCalled();
  await act(async () => element.querySelector("form")?.requestSubmit());
  expect(api.updateSettings).toHaveBeenCalledWith(provider.id, saved);
});

it("can choose a map pin without device location and only saves after confirmation", async () => {
  const press = async (label: string) => act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === label)?.click());
  api.updateSettings.mockImplementation((_id, settings) => Promise.resolve(settings));
  await render("/provider/settings");
  await press("Choose on map");
  await act(async () => vi.dynamicImportSettled());
  expect([...element.querySelectorAll("button")].find(button => button.textContent === "Use this location")?.disabled).toBe(true);
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);

  const map = element.querySelector('[aria-label="Provider location map"]')!;
  vi.spyOn(map, "getBoundingClientRect").mockReturnValue(new DOMRect(0, 0, 320, 240));
  await act(async () => map.dispatchEvent(new MouseEvent("click", { bubbles: true, clientX: 200, clientY: 140 })));
  expect([...element.querySelectorAll("button")].find(button => button.textContent === "Use this location")?.disabled).toBe(false);
  await press("Use this location");
  expect(element.querySelector('[aria-label="Provider location map"]')).toBeNull();
  expect(api.updateSettings).not.toHaveBeenCalled();

  await act(async () => element.querySelector("form")?.requestSubmit());
  expect(api.updateSettings).toHaveBeenCalledWith(provider.id, {
    zonities: { search: { latitude: expect.any(Number), longitude: expect.any(Number), radius_km: 10 } }
  });
});

it("appends nearby pages in distance order and names already served zonities outside the range", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, providers: [{ ...provider, settings: zonitySettings }] });
  const outside = { id: "west", name: "West Court", distance_km: 30 };
  commerce.providerMenu.mockResolvedValue([{ id: "refill", name: "Refill", version: 1, zonities: [outside.id] }]);
  commerce.nearbyZonities.mockImplementation((_provider, offset) => Promise.resolve({
    zonities: offset === 0 ? [{ id: "north", name: "North Court", distance_km: 2 }] : [{ id: "east", name: "East Court", distance_km: 5 }],
    selected: [outside], total: 2
  }));
  await render("/provider/dashboard/water-can/zonities");
  await act(async () => [...element.querySelectorAll("button")].find(button => button.textContent === "More zonities")?.click());
  expect(commerce.nearbyZonities).toHaveBeenLastCalledWith(provider.id, 1, [outside.id]);
  const labels = [...element.querySelectorAll("button")].map(b => b.textContent?.trim()).filter(label => label?.startsWith("Add "));
  expect(labels).toEqual(["Add North Court · 2.0 km", "Add East Court · 5.0 km"]);
  expect(element.querySelector('[aria-label="Remove West Court"]')).not.toBeNull();
});

it("retains customer instructions in provider work orders", async () => {
  commerce.work.mockResolvedValue({ orders: [{ id: "order-1", purchase_id: "receipt-1", provider_id: provider.id, created_at: "2026-12-10T14:30:00Z", offering_name: "Water can service", offering_slug: "water-can", status: "submitted", currency: "INR", total_minor: 6000, fulfillment_details: "Leave at the gate", lines: [] }] });
  await render("/provider/work");
  expect(element.textContent).toContain("Leave at the gate");
});


it("lets provider staff complete orders and see customer feedback", async () => {
  api.getProviderContext.mockResolvedValue({ ...context, role: "provider-operator" });
  commerce.work.mockResolvedValue({ orders: [{ id: "order-1", purchase_id: "receipt-1", provider_id: provider.id, created_at: "2026-12-10T14:30:00Z", offering_name: "Water can service", offering_slug: "water-can", status: "accepted", currency: "INR", total_minor: 6000, fulfillment_details: "", lines: [], feedback: { rating: 1, not_served: true, comment: "Not delivered" } }] });
  await render("/provider/work");
  await act(async () => element.querySelector<HTMLElement>("details summary")!.click());
  expect(element.textContent).toContain("Mark completed");
  expect(element.textContent).toContain("Order not served");
  expect(element.textContent).toContain("Not delivered");
});
