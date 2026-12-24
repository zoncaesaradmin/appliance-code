import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApplicationWorkspacePage } from "./ApplicationWorkspacePage";
import { ApplicationShell } from "../app/ApplicationShell";
import { ApiError } from "../platform/api/transport";
import { ApplicationAuthError } from "../lib/applicationAuth";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { resetDomStorage } from "../test/domStorage";
import { stubNativeDialog } from "../test/nativeDialog";

stubNativeDialog();

const api = vi.hoisted(() => ({ memberships: vi.fn(), nearby: vi.fn(), join: vi.fn(), session: vi.fn() }));
const navigate = vi.hoisted(() => vi.fn());
const commerce = vi.hoisted(() => ({ menus: vi.fn(), activity: vi.fn(), saveFeedback: vi.fn(), cart: vi.fn(), menu: vi.fn(), quantity: vi.fn(), checkout: vi.fn(), advertisements: vi.fn() }));
vi.mock("../workspaces/commerce/api", async (original) => ({ ...await original<typeof import("../workspaces/commerce/api")>(), commerceAPI: commerce }));
vi.mock("../lib/applicationAuth", async (original) => ({ ...await original<typeof import("../lib/applicationAuth")>(), applicationAuth: api }));
vi.mock("../lib/navigate", () => ({ navigate }));
vi.mock("../components", () => ({
  Card: ({ title, children }: { title: string; children: React.ReactNode }) => <section><h2>{title}</h2>{children}</section>,
  PageFrame: ({ children }: { children: React.ReactNode }) => <main>{children}</main>,
  LocationMap: ({ onSelect }: { onSelect: (location: { latitude: number; longitude: number }) => void }) => <button type="button" data-testid="map" onClick={() => onSelect({ latitude: 13, longitude: 78 })}>Pin another point</button>
}));

let element: HTMLDivElement;
let root: Root;
const getCurrentPosition = vi.fn();
const zone = { id: "zone-1", name: "Nearby community", latitude: 12, longitude: 77, distance_km: 1, inside_boundary: true };
const approved = { zone_id: zone.id, status: "approved", approval_mode: "auto_no_admin" };
beforeEach(() => {
  vi.resetAllMocks(); resetDomStorage();
  window.history.replaceState(null, "", "/app");
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  vi.stubGlobal("navigator", { geolocation: { getCurrentPosition } });
  getCurrentPosition.mockImplementation((success) => success({ coords: { latitude: 12, longitude: 77, accuracy: 10 } }));
  commerce.menus.mockResolvedValue({ menus: [], items: [] });
  commerce.activity.mockResolvedValue({ orders: [], summary: { total: 0, in_progress: 0, completed: 0 } });
  commerce.cart.mockResolvedValue({ version: 0, lines: [], groups: [] });
  commerce.advertisements.mockResolvedValue({ geo_zone_id: "north", advertisements: [
    { id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", title: "Water can delivery", href: "/app/offerings/water-can?zone_id=north", sponsored: false, image_url: "/promo.jpg" },
    { id: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", title: "Bills", href: "/app/offerings/bills?zone_id=north", sponsored: false, image_url: "/promo.jpg" }
  ] });
  api.memberships.mockResolvedValue({ memberships: [] });
  api.nearby.mockResolvedValue({ zones: [zone] });
  api.join.mockResolvedValue(approved);
  api.session.mockResolvedValue({ authenticated: true });
});
afterEach(() => { act(() => root.unmount()); element.remove(); vi.unstubAllGlobals(); });

async function open(pathname: string) {
  await act(async () => renderWorkspace(pathname));
}

function renderWorkspace(pathname: string) {
  root.render(<ResourceBoundary audience="customer"><ApplicationWorkspacePage pathname={pathname} authenticated /></ResourceBoundary>);
}

async function render(surface: "dialog" | "page") {
  await open(surface === "page" ? "/app/discover" : "/app/offerings");
  if (surface === "dialog") await click("Find a zonity");
}
async function click(label: string) {
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent?.includes(label))?.click());
}

async function chooseMembershipType(type: string) {
  await act(async () => {
    const option = element.querySelector<HTMLOptionElement>(`option[value="${type}"]`)!;
    const select = option.parentElement as HTMLSelectElement;
    select.value = type;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

it("offers membership retry instead of treating a failed read as an empty membership list", async () => {
  api.memberships.mockRejectedValue(new Error("Memberships unavailable"));
  await render("dialog");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Memberships unavailable");
  expect(api.nearby).not.toHaveBeenCalled();
  expect(element.textContent).not.toContain("Find a zonity");
  expect(element.textContent).toContain("Retry zonity memberships");
});

it("returns focus to the opener when the browser cancels the zonity dialog", async () => {
  await act(async () => root.render(<ApplicationWorkspacePage pathname="/app/offerings" authenticated />));
  const trigger = Array.from(element.querySelectorAll("button")).find((button) => button.textContent?.includes("Find a zonity"))!;
  trigger.focus();
  await click("Find a zonity");
  const dialog = element.querySelector('dialog[open]')!;
  expect(dialog.querySelector('button[aria-label="Close"]')).toBe(document.activeElement);
  await act(async () => dialog.dispatchEvent(new Event("cancel", { cancelable: true })));
  expect(element.querySelector('dialog')).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

it("lists every zonity without picking the first and remembers the explicit choice between destinations", async () => {
  api.memberships.mockResolvedValue({ memberships: [
    { zone_id: "north", name: "North Court" },
    { zone_id: "south", name: "South Court", membership_type: "non_resident" }
  ] });
  const open = async (pathname: string) => {
    await act(async () => root.render(<ApplicationWorkspacePage pathname={pathname} authenticated />));
  };
  await open("/app/offerings");
  const picker = element.querySelector("select")!;
  expect(Array.from(picker.options, (option) => option.label)).toEqual(["Choose a zonity", "North Court", "South Court · Non-resident"]);
  expect(picker.value).toBe("");
  await act(async () => {
    picker.value = picker.options[2].value;
    picker.dispatchEvent(new Event("change", { bubbles: true }));
  });
  expect(picker.selectedOptions[0].label).toBe("South Court · Non-resident");
  expect(element.textContent).toContain("No products or services are available here right now.");

  await open("/app/activity");
  expect(element.querySelector("h1")?.textContent).toBe("Activity");
  await open("/app/account");
  expect(Array.from(element.querySelectorAll("li > span:first-child"), (name) => name.textContent)).toEqual(["North Court", "South Court"]);
  expect(element.querySelector(".customer-profile__rows li .workspace-muted")?.textContent).toBe("Non-resident");
  expect(element.querySelector("progress")?.value).toBe(2);
  expect(element.querySelector(".customer-profile__progress strong")?.textContent).toBe("67%");
  await open("/app/offerings");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe("South Court · Non-resident");
});

it("distinguishes unavailable ordering from an empty offering list", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.menus.mockRejectedValue(new ApiError(404, "Unavailable"));
  await open("/app/offerings");
  expect(element.textContent).toContain("Products and services are unavailable right now.");
  expect(element.textContent).not.toContain("No products or services are available here");
});

it("refreshes offering availability when returning to the home page", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.menus.mockResolvedValueOnce({ menus: [], items: [] })
    .mockResolvedValue({ menus: [{ name: "Water cans", offering_slug: "water-can", provider_id: "one", provider_name: "Supplier" }], items: [] });
  await open("/app/offerings");
  expect(element.textContent).toContain("No products or services are available here right now.");
  await open("/app/activity");
  await open("/app/offerings");
  expect(element.textContent).toContain("Water cans");
});

it("shows a partial profile and an activity empty state without links to offerings", async () => {
  await open("/app/account");
  expect(element.querySelector("h1")?.textContent).toBe("Profile");
  expect(Array.from(element.querySelectorAll("dl dd"), (value) => value.textContent)).toEqual(["Not available yet", "Verified"]);
  expect(element.querySelector("progress")?.value).toBe(1);
  expect(element.querySelector("progress")?.max).toBe(3);
  expect(element.querySelector(".customer-profile__progress strong")?.textContent).toBe("33%");
  expect(element.textContent).toContain("You haven’t joined a zonity yet.");
  expect(element.querySelector('a[href="/app"]')).toBeNull();

  await open("/app/activity");
  const activity = element.querySelector(".workspace-page")!;
  expect(activity.querySelector("h1")?.textContent).toBe("Activity");
  expect(activity.querySelector('[role="status"]')?.textContent).toBe("No activity yet.");
  expect(activity.querySelector("a")).toBeNull();
  expect(api.memberships).toHaveBeenCalledOnce();
});

it("omits the profile percentage when memberships could not be loaded", async () => {
  api.memberships.mockRejectedValue(new Error("Unavailable"));
  await open("/app/account");
  expect(element.textContent).toContain("Completion unavailable");
  expect(element.querySelector("progress")).toBeNull();
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Could not load zonity memberships");
});

it.each(["dialog", "page"] as const)("keeps %s discovery list-first and searches a chosen pin only on request", async (surface) => {
  await render(surface);
  expect(getCurrentPosition).toHaveBeenCalledTimes(1);
  expect(api.nearby).toHaveBeenCalledWith(12, 77, "");
  expect(element.textContent).toContain("Nearby community");
  expect(element.textContent).toContain("This location is inside this zonity");
  expect(element.querySelector('[data-testid="map"]')).toBeNull();
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await chooseMembershipType("non_resident");
  await click("Choose another location");
  expect(element.querySelector('[data-testid="map"]')).not.toBeNull();
  await click("Pin another point");
  expect(api.nearby).toHaveBeenCalledTimes(1);
  expect(element.querySelector('input[type="radio"]')).toBeNull();
  await click("Search this location");
  expect(api.nearby).toHaveBeenLastCalledWith(13, 78, "");
  expect(element.textContent).toContain("This location is inside this zonity");
  expect(element.querySelector('[data-testid="map"]')).toBeNull();
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  expect(element.querySelector("select")?.value).toBe("resident");
});

it.each(["dialog", "page"] as const)("joins once as a resident by default from the %s and confirms without browsing offerings", async (surface) => {
  navigate.mockImplementation(renderWorkspace);
  await render(surface);
  await click("Request access");
  expect(api.join).not.toHaveBeenCalled();
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe("Resident");
  let finish!: (result: unknown) => void;
  api.join.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  await act(async () => {
    const button = Array.from(element.querySelectorAll("button")).find((item) => item.textContent === "Request access")!;
    button.click(); button.click();
  });
  expect(api.join).toHaveBeenCalledTimes(1);
  expect(api.join).toHaveBeenCalledWith("zone-1", 12, 77, "resident");
  api.memberships.mockResolvedValue({ memberships: [
    { zone_id: "other", name: "Another community" },
    { zone_id: zone.id, name: zone.name }
  ] });
  await act(async () => finish(approved));
  expect(navigate).toHaveBeenCalledExactlyOnceWith("/app/discover/result", true);
  expect(element.querySelector("h1.sr-only")?.textContent).toBe("Join result");
  expect(document.activeElement?.textContent).toBe(`You joined ${zone.name}.`);
  expect(element.querySelector('dialog, input[type="radio"]')).toBeNull();
  expect(element.textContent).toContain(`You joined ${zone.name}.`);
  expect(element.textContent).not.toContain("Choose a zonity");
  expect(element.textContent).not.toContain("Find a zonity");
  expect(element.querySelector("select, h2")).toBeNull();
  expect(commerce.menus).not.toHaveBeenCalled();
  await open("/app/offerings");
  expect(element.textContent).not.toContain("You joined");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe(zone.name);
  expect(Array.from(element.querySelectorAll("option"), (option) => option.label)).toEqual(["Another community", zone.name]);
  expect(commerce.menus).toHaveBeenCalledExactlyOnceWith(zone.id, "", "", expect.any(AbortSignal));
  expect(api.memberships).toHaveBeenCalledTimes(2);
});

it.each(["dialog", "page"] as const)("marks an existing membership and keeps other choices available on the %s", async surface => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: zone.id, name: zone.name, membership_type: "non_resident" }] });
  api.nearby.mockResolvedValue({ zones: [zone, { ...zone, id: "next", name: "Next community" }] });
  await open(surface === "dialog" ? "/app/memberships" : "/app/discover");
  if (surface === "dialog") await click("Join a Zonity");
  const choices = element.querySelector('[aria-label="Nearby zonities"]')!;
  expect(choices.querySelector(".application-zone-option--member")?.textContent).toBe(zone.name + "Already a member");
  expect(Array.from(choices.querySelectorAll("input"), input => input.value)).toEqual(["next"]);
  await click("Request access");
  expect(api.join).not.toHaveBeenCalled();
  await act(async () => choices.querySelector("input")!.click());
  expect(element.querySelector("select")?.value).toBe("resident");
});

it("closes the picker and shows the pending membership type on the join result page", async () => {
  api.join.mockResolvedValue({ zone_id: zone.id, status: "pending", approval_mode: "admin_review", membership_type: "resident" });
  await render("dialog");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await click("Request access");
  await open("/app/discover/result");
  expect(element.querySelector('dialog')).toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("Join result");
  expect(element.querySelector('[role="status"]')?.textContent).toBe(`Your request to join ${zone.name} as a resident is awaiting approval.`);
  expect(element.textContent).not.toContain("Find a zonity");
  expect(api.memberships).toHaveBeenCalledOnce();
  expect(commerce.menus).not.toHaveBeenCalled();
});

it("keeps the picker open when the join request fails", async () => {
  api.join.mockRejectedValue(new ApplicationAuthError(409, "This request could not be submitted."));
  await render("dialog");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await click("Request access");
  const dialog = element.querySelector('dialog');
  expect(dialog?.querySelector('[role="alert"]')?.textContent).toBe("This request could not be submitted.");
  expect(dialog?.querySelector('input[type="radio"]:checked')).not.toBeNull();
});

it("lets the customer retry membership refresh before opening offerings", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "other", name: "Another community" }] });
  await render("page");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await click("Request access");
  await open("/app/discover/result");
  expect(element.textContent).not.toContain("Another community");
  expect(element.textContent).toContain("Refresh zonity memberships");

  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "other", name: "Another community" }, { zone_id: zone.id, name: zone.name }] });
  await click("Refresh zonity memberships");
  expect(element.textContent).not.toContain("Refresh zonity memberships");
  expect(commerce.menus).not.toHaveBeenCalled();
  await open("/app/offerings");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe(zone.name);

  const nextZone = { ...zone, id: "next", name: "Next community" };
  api.nearby.mockResolvedValue({ zones: [nextZone] });
  api.join.mockResolvedValue({ zone_id: nextZone.id, status: "pending", approval_mode: "admin_review" });
  await render("page");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await chooseMembershipType("non_resident");
  await click("Request access");
  expect(api.join).toHaveBeenLastCalledWith(nextZone.id, 12, 77, "non_resident");
  await open("/app/discover/result");
  expect(element.textContent).toContain("Your request to join Next community is awaiting approval.");
  await open("/app/offerings");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe(zone.name);
});

it("preserves tokenized full-page discovery, cached fallback and fresh geolocation", async () => {
  window.history.replaceState(null, "", "/app/discover?token=invite");
  window.sessionStorage.setItem("zonited-onboarding-location:invite", JSON.stringify({ latitude: 10, longitude: 70 }));
  await render("page");
  expect(getCurrentPosition).toHaveBeenCalledTimes(1);
  expect(api.nearby).toHaveBeenCalledWith(12, 77, "invite");
  expect(JSON.parse(window.sessionStorage.getItem("zonited-onboarding-location:invite")!)).toMatchObject({ latitude: 12, longitude: 77 });
});

it("redirects an unauthenticated full-page join to sign-in with its return path", async () => {
  window.history.replaceState(null, "", "/app/discover?token=invite");
  api.session.mockRejectedValue(new ApplicationAuthError(401, "Sign in first."));
  await render("page");
  await act(async () => (element.querySelector('input[type="radio"]') as HTMLInputElement).click());
  await click("Request access");
  expect(api.join).not.toHaveBeenCalled();
  expect(navigate).toHaveBeenCalledWith(`/app/login?next=${encodeURIComponent("/app/discover?token=invite")}`);
});

it.each(["dialog", "page"] as const)("shows %s search failures without claiming no nearby zones", async (surface) => {
  api.nearby.mockRejectedValue(new Error("Unavailable"));
  await render(surface);
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Could not find nearby zonities");
  expect(element.textContent).not.toContain("There are no zonities");
  expect(element.textContent).not.toContain("No nearby zonities yet");
});

it("ignores a discovery response after navigating away", async () => {
  let finish!: (result: unknown) => void;
  api.nearby.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  await render("page");
  await act(async () => root.render(<ApplicationWorkspacePage pathname="/app/offerings" authenticated />));
  await act(async () => finish({ zones: [zone] }));
  expect(element.textContent).not.toContain("Nearby community");
});

it("keeps unregistered offering paths out of the discovery/landing fallback", async () => {
  await act(async () => root.render(<ApplicationWorkspacePage pathname="/app/offerings/definition-only/settings" authenticated />));
  expect(element.textContent).toContain("Page not found");
  expect(api.memberships).not.toHaveBeenCalled();
  expect(api.nearby).not.toHaveBeenCalled();
});


it("opens a sole provider’s menu directly without requesting the provider’s items twice", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.menus.mockResolvedValue({ menus: [{ name: "Water cans", offering_slug: "water-can", provider_id: "one", provider_name: "Local Waters" }], items: [{ id: "refill", product_id: "refill", name: "Refill", description: "Water delivery", variant: "20 L", price_minor: 4000, currency: "INR" }] });
  await open("/app/offerings/water-can");
  expect(element.querySelector("h1")?.textContent).toBe("Water cans (by Local Waters)");
  expect(element.textContent).toContain("20 L");
  expect(element.querySelector('[aria-label="Providers"]')).toBeNull();
  expect(commerce.menu).not.toHaveBeenCalled();
});

it("shows refreshed prices when reopening a sole provider's menu", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const menus = [{ name: "Water cans", offering_slug: "water-can", provider_id: "one", provider_name: "Local Waters" }];
  const item = { id: "refill", product_id: "refill", name: "Refill", variant: "20 L", price_minor: 4000, currency: "INR" };
  commerce.menus.mockResolvedValueOnce({ menus, items: [item] });
  await open("/app/offerings/water-can");
  const price = () => element.querySelector(".customer-menu-product__details")?.textContent;
  expect(price()).toContain("40.00");
  await open("/app/settings");
  commerce.menus.mockResolvedValueOnce({ menus, items: [{ ...item, price_minor: 5000 }] });
  await open("/app/offerings/water-can");
  expect(price()).toContain("50.00");
  expect(price()).not.toContain("40.00");
  expect(commerce.menus).toHaveBeenCalledTimes(2);
  expect(commerce.menu).not.toHaveBeenCalled();
});

it("distinguishes an unavailable offering menu from an empty provider list", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.menus.mockRejectedValueOnce(new ApiError(404, "Unavailable"));
  await open("/app/offerings/water-can");
  expect(element.textContent).toContain("Products and services are unavailable right now.");
  expect(element.textContent).not.toContain("No providers have a menu");
  await open("/app/settings");
  await open("/app/offerings/water-can");
  expect(element.textContent).toContain("No providers have a menu");
});

it("keeps several providers selectable on the same menu page", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const providers = ["First supplier", "Second supplier", "Third supplier", "Fourth supplier"].map((name, index) => ({ name: "Water cans", offering_slug: "water-can", provider_id: String(index), provider_name: name }));
  commerce.menus.mockResolvedValue({ menus: providers, items: [] });
  commerce.menu.mockResolvedValue({ menus: providers.slice(1, 2), items: [{ id: "bottle", product_id: "bottle", name: "Water bottle", description: "Delivery", price_minor: 5000, currency: "INR" }] });
  await open("/app/offerings/water-can");
  expect(commerce.menu).not.toHaveBeenCalled();
  await click("All providers");
  expect(Array.from(element.querySelectorAll("option"), option => option.textContent)).toContain("Fourth supplier");
  await click("Second supplier");
  expect(commerce.menu).toHaveBeenCalledWith("north", "water-can", "1", "", expect.any(AbortSignal));
  expect(element.textContent).toContain("Water bottle");
});


it("confirms an order directly from the cart", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const group = { provider_id: "one", provider_name: "Local Waters", currency: "INR", total_minor: 4000, quote: "quote", available: true };
  commerce.cart.mockResolvedValue({ version: 1, groups: [group], lines: [{ id: "refill", name: "Refill", provider_id: "one", quantity: 1, price_minor: 4000, currency: "INR", available: true }] });
  commerce.checkout.mockResolvedValue({ id: "receipt-1" });
  await open("/app/cart");
  expect(element.querySelector("textarea")).toBeNull();
  expect(commerce.checkout).not.toHaveBeenCalled();
  await click("Confirm order");
  expect(commerce.checkout).toHaveBeenCalledWith("north", group, expect.any(String), "");
});

it("refreshes Activity after checkout even when its previous result was empty", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const group = { provider_id: "one", provider_name: "Local Waters", currency: "INR", total_minor: 4000, quote: "quote", available: true };
  commerce.cart.mockResolvedValueOnce({ version: 1, groups: [group], lines: [{ id: "refill", name: "Refill", provider_id: "one", quantity: 1, price_minor: 4000, currency: "INR", available: true }] });
  commerce.checkout.mockImplementation(async () => {
    commerce.activity.mockResolvedValue({ orders: [{ id: "order-1", purchase_id: "receipt-1", provider_name: "Local Waters", created_at: "2026-12-10T00:00:00Z", offering_name: "Water cans", status: "submitted", currency: "INR", total_minor: 4000, lines: [] }] });
    return { id: "receipt-1" };
  });
  await open("/app/activity");
  expect(element.textContent).toContain("No activity yet");
  await open("/app/cart");
  await click("Confirm order");
  expect(commerce.checkout).toHaveBeenCalledWith("north", group, expect.any(String), "");
  await open("/app/activity");
  expect(element.textContent).toContain("Local Waters");
  expect(element.textContent).toContain("Water cans · Submitted");
  expect(element.textContent).not.toContain("No activity yet");
});


async function openShell(pathname: string) {
  await act(async () => renderShell(pathname));
}

function renderShell(pathname: string) {
  root.render(<ApplicationShell pathname={pathname} authenticated onLogout={async () => {}} />);
}

function headerCart() {
  return element.querySelector('header a[href="/app/cart"]');
}

it("shows the join result and opens the membership table from the customer header", async () => {
  navigate.mockImplementation(renderShell);
  await openShell("/app/offerings");
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart");
  const statusLink = () => element.querySelector<HTMLAnchorElement>('header a[href="/app/memberships"]')!;
  expect(statusLink().getAttribute("aria-label")).toBe("Zonity membership status");
  expect(commerce.cart).not.toHaveBeenCalled();
  await click("Find a zonity");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  api.join.mockImplementation(async () => {
    api.memberships.mockResolvedValue({ memberships: [{ zone_id: zone.id, name: zone.name, membership_type: "resident" }] });
    return approved;
  });
  await click("Request access");
  expect(element.querySelector('main [role="status"]')?.textContent).toBe(`You joined ${zone.name}.`);
  expect(element.querySelector("main table, main h2, main select")).toBeNull();
  expect(statusLink().getAttribute("aria-label")).toBe("Zonity membership status, active");
  expect(element.querySelector('main a[href="/app/cart"]')).toBeNull();
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart");
  expect(headerCart()?.querySelector(".customer-cart-shortcut__badge")).toBeNull();
  expect(commerce.cart).toHaveBeenCalledExactlyOnceWith(zone.id, expect.any(AbortSignal));
  expect(commerce.menus).not.toHaveBeenCalled();
  await act(async () => statusLink().click());
  expect(navigate).toHaveBeenLastCalledWith("/app/memberships");
  expect(statusLink().getAttribute("aria-current")).toBe("page");
  expect(element.querySelector("main h1")?.textContent).toBe("My Zonities");
  expect(Array.from(element.querySelectorAll("main thead th"), cell => cell.textContent)).toEqual(["Zonity", "Membership type"]);
  expect(Array.from(element.querySelectorAll("main tbody :is(th, td)"), cell => cell.textContent)).toEqual([zone.name, "Resident"]);
  expect(api.memberships).toHaveBeenCalledTimes(2);
});

it("lists every zonity with its recorded membership type and handles missing legacy types", async () => {
  api.memberships.mockResolvedValue({ memberships: [
    { zone_id: "north", name: "North Court", membership_type: "resident" },
    { zone_id: "south", name: "South Court", membership_type: "non_resident" },
    { zone_id: "east", name: "East Court" }
  ] });
  await open("/app/memberships");
  expect(Array.from(element.querySelectorAll("tbody tr"), row => Array.from(row.children, cell => cell.textContent))).toEqual([
    ["North Court", "Resident"], ["South Court", "Non-resident"], ["East Court", "Unspecified"]
  ]);
  expect(commerce.menus).not.toHaveBeenCalled();
});

it("opens My Zonities from Account and offers the first join above the empty state", async () => {
  navigate.mockImplementation(renderShell);
  await openShell("/app/settings");
  expect(element.querySelector("main a")).toBeNull();
  await click("Account");
  const link = element.querySelector<HTMLAnchorElement>('[aria-label="Account options"] a[href="/app/memberships"]')!;
  expect(link.textContent).toBe("My Zonities");
  await act(async () => link.click());
  expect(navigate).toHaveBeenLastCalledWith("/app/memberships");
  expect(element.querySelector("main h1")?.textContent).toBe("My Zonities");
  expect(element.querySelector("main")?.textContent).toContain("You haven’t joined a zonity yet.");
  const join = element.querySelector<HTMLButtonElement>("main header button")!;
  expect(join.textContent).toBe("Join a Zonity");
  expect(api.nearby).not.toHaveBeenCalled();
  join.focus();
  await act(async () => join.click());
  expect(element.querySelector('dialog h2')?.textContent).toBe("Choose a zonity");
  await act(async () => element.querySelector<HTMLButtonElement>('dialog button[aria-label="Close"]')!.click());
  expect(document.activeElement).toBe(join);
});

it("lets an existing resident join another zonity from My Zonities and refreshes the list", async () => {
  const current = { zone_id: "north", name: "North Court", membership_type: "resident" };
  api.memberships.mockResolvedValue({ memberships: [current] });
  api.join.mockImplementation(async () => {
    api.memberships.mockResolvedValue({ memberships: [current, { zone_id: zone.id, name: zone.name, membership_type: "non_resident" }] });
    return { ...approved, membership_type: "non_resident" };
  });
  navigate.mockImplementation(renderShell);
  await openShell("/app/memberships");
  expect(element.querySelector("main tbody tr")?.textContent).toBe("North CourtResident");
  await click("Join a Zonity");
  await act(async () => element.querySelector<HTMLInputElement>('dialog input[type="radio"]')!.click());
  await chooseMembershipType("non_resident");
  await click("Request access");
  expect(api.join).toHaveBeenCalledExactlyOnceWith(zone.id, 12, 77, "non_resident");
  expect(element.querySelector('dialog')).toBeNull();
  expect(element.querySelector('main [role="status"]')?.textContent).toBe(`You joined ${zone.name}.`);
  await openShell("/app/memberships");
  expect(Array.from(element.querySelectorAll("main tbody tr"), row => Array.from(row.children, cell => cell.textContent))).toEqual([
    ["North Court", "Resident"], [zone.name, "Non-resident"]
  ]);
  expect(commerce.menus).not.toHaveBeenCalled();
});

it("shares one cart read with the menu and updates the header when a quantity changes", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const item = { id: "refill", product_id: "refill", name: "Refill", description: "Water delivery", variant: "20 L", price_minor: 4000, currency: "INR" };
  const group = { provider_id: "one", provider_name: "Local Waters", currency: "INR", total_minor: 4000, quote: "quote", available: true };
  commerce.menus.mockResolvedValue({ menus: [{ name: "Water cans", offering_slug: "water-can", provider_id: "one", provider_name: "Local Waters" }], items: [item] });
  commerce.quantity.mockImplementation(async (_zone, _id, quantity) => {
    commerce.cart.mockResolvedValue({ version: 1, lines: quantity ? [{ ...item, provider_id: "one", quantity, available: true }] : [], groups: quantity ? [group] : [] });
  });
  await openShell("/app/offerings/water-can");
  expect(commerce.cart).toHaveBeenCalledTimes(1);
  await click("Add");
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart, 1 item");
  expect(headerCart()?.querySelector(".customer-cart-shortcut__badge")?.textContent).toBe("1");
  expect(element.querySelector('main a[href="/app/cart"]')).toBeNull();
  await act(async () => (headerCart() as HTMLAnchorElement).click());
  expect(navigate).toHaveBeenLastCalledWith("/app/cart");
  await openShell("/app/cart");
  expect(commerce.cart).toHaveBeenCalledTimes(2);
  expect(element.querySelector("main h1")?.textContent).toBe("Cart");
  expect(headerCart()?.getAttribute("aria-current")).toBe("page");
  await act(async () => element.querySelector<HTMLButtonElement>('[aria-label="Remove one Refill"]')!.click());
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart");
});

it("keeps a confirmed cart quantity after its refresh fails", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const item = { id: "refill", provider_id: "one", product_id: "refill", name: "Refill", variant: "20 L", price_minor: 4000, currency: "INR" };
  commerce.menus.mockResolvedValue({ menus: [{ offering_slug: "water-can", provider_id: "one", provider_name: "Local Waters" }], items: [item] });
  commerce.quantity.mockResolvedValue(undefined);
  await openShell("/app/offerings/water-can");
  commerce.cart.mockRejectedValueOnce(new Error("Read unavailable"));
  await click("Add");
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart, 1 item");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Could not refresh cart");
  expect(element.querySelector('[aria-label="Add one Refill 20 L"]')?.getAttribute("aria-disabled")).toBe("true");
  commerce.cart.mockResolvedValue({ version: 1, lines: [{ ...item, quantity: 1, available: true }], groups: [] });
  await click("Retry cart");
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart, 1 item");
  expect(element.querySelector('[role="alert"]')).toBeNull();
});

it("uses the selected zonity for the header count and handles unavailable ordering", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }, { zone_id: "south", name: "South Court" }] });
  commerce.cart.mockImplementation(async zoneID => {
    if (zoneID === "south") throw new ApiError(404, "Unavailable");
    return { version: 1, lines: [{ quantity: 2 }], groups: [] };
  });
  await openShell("/app/offerings");
  expect(commerce.cart).not.toHaveBeenCalled();
  const choose = async (name: string) => {
    await act(async () => {
      const picker = element.querySelector("select")!;
      picker.value = Array.from(picker.options).find(option => option.label === name)!.value;
      picker.dispatchEvent(new Event("change", { bubbles: true }));
    });
  };
  await choose("North Court");
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart, 2 items");
  const scroll = vi.spyOn(window, "scrollTo").mockImplementation(() => {});
  try {
    const offeringsTab = element.querySelector<HTMLAnchorElement>('nav[aria-label="Customer workspace"] a[href="/app/offerings"]')!;
    await act(async () => offeringsTab.click());
    expect(element.querySelector("select")?.selectedOptions[0]?.label).toBe("North Court");
    expect(headerCart()?.getAttribute("aria-label")).toBe("Cart, 2 items");
    expect(scroll).toHaveBeenCalledWith(0, 0);
  } finally {
    scroll.mockRestore();
  }
  await choose("South Court");
  expect(headerCart()?.getAttribute("aria-label")).toBe("Cart");
  await openShell("/app/cart");
  expect(element.querySelector("main")?.textContent).toContain("Ordering is unavailable on this appliance.");
  expect(commerce.cart).toHaveBeenCalledTimes(2);
});


it("opens the dashboard with accurate order highlights and shares the first page with Activity", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.activity.mockResolvedValue({ orders: [], next_cursor: "more", summary: { total: 42, in_progress: 3, completed: 36 } });
  await openShell("/app");
  expect(element.querySelector('nav a[href="/app"]')?.getAttribute("aria-current")).toBe("page");
  expect(element.querySelector('nav a[href="/app/offerings"]')?.textContent).toContain("Explore");
  const card = element.querySelector('main a[href="/app/activity"]')!;
  expect(card.textContent).toContain("Activity");
  expect(Array.from(card.querySelectorAll("dd"), n => n.textContent)).toEqual(["3", "36"]);
  await act(async () => undefined);
  expect(element.querySelector('[aria-label="Advertisements"]')).not.toBeNull();
  expect(card.compareDocumentPosition(element.querySelector('[aria-label="Advertisements"]')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  await openShell("/app/activity");
  expect(element.querySelector('main button')?.textContent).toBe("More orders");
  await openShell("/app");
  expect(commerce.activity).toHaveBeenCalledExactlyOnceWith("", expect.any(AbortSignal));
});

it("starts with advertisements when the member has no ongoing orders and keeps read errors visible", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  await open("/app");
  expect(element.querySelector(".dashboard-summary")).toBeNull();
  expect(element.querySelector(".dashboard-advertisement")).not.toBeNull();
  commerce.activity.mockRejectedValue(new Error("Unavailable"));
  const clock = vi.spyOn(Date, "now").mockReturnValue(Date.now() + 11_000);
  try {
    await open("/app/settings");
    await open("/app");
  } finally {
    clock.mockRestore();
  }
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("order summary");
  expect(element.querySelectorAll("dd")).toHaveLength(0);
  expect(commerce.activity).toHaveBeenCalledTimes(2);
});

it("switches the dashboard advertisement scope while keeping the dashboard available", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }, { zone_id: "south", name: "South Court" }] });
  commerce.advertisements.mockImplementation(async (zone: string) => ({ geo_zone_id: zone, advertisements: [
    { id: zone, title: "Water can delivery " + zone, href: "/app/offerings/water-can?source=ad#delivery", sponsored: false, image_url: "/promo.jpg" }
  ] }));
  await open("/app");
  expect(element.querySelector("h1")?.textContent).toBe("Dashboard");
  expect(element.textContent).toContain("Choose a Zonity");
  expect(commerce.advertisements).not.toHaveBeenCalled();
  const choose = async (name: string) => await act(async () => {
    const picker = element.querySelector("select")!;
    picker.value = Array.from(picker.options).find(option => option.label === name)!.value;
    picker.dispatchEvent(new Event("change", { bubbles: true }));
  });
  await choose("South Court");
  expect(commerce.advertisements).toHaveBeenCalledExactlyOnceWith("south", expect.any(AbortSignal));
  expect(element.querySelector('.dashboard-advertisement a')?.getAttribute("href")).toBe("/app/offerings/water-can?source=ad&zone_id=south#delivery");
  await choose("North Court");
  expect(commerce.advertisements).toHaveBeenLastCalledWith("north", expect.any(AbortSignal));
  expect(element.querySelector('.dashboard-advertisement a')?.textContent).toContain("Water can delivery north");
});

it("keeps a failed advertisement read visible and does not restore placeholder ads", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.advertisements.mockRejectedValue(new Error("Unavailable"));
  await open("/app");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("advertisements");
  expect(element.querySelector(".dashboard-advertisement")).toBeNull();
  expect(element.textContent).not.toContain("Water can delivery");
});

it("shares the unavailable purchase state between Dashboard and Activity", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.activity.mockRejectedValue(new ApiError(404, "Unavailable"));
  await open("/app");
  expect(element.textContent).toContain("Order summary is unavailable.");
  expect(element.querySelectorAll("dd")).toHaveLength(0);
  await open("/app/activity");
  expect(element.textContent).toContain("Order activity is unavailable");
  expect(element.textContent).not.toContain("No activity yet");
  expect(commerce.activity).toHaveBeenCalledOnce();
});

it("removes the former Bills link from the account menu", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  await openShell("/app");
  await act(async () => element.querySelector<HTMLButtonElement>(".workspace-header__account")!.click());
  expect(element.querySelector('[aria-label="Account options"] a[href="/app/bills"]')).toBeNull();
  expect(element.querySelector('nav a[href="/app/activity"]')?.textContent).toContain("Activity");
  await openShell("/app/bills");
  expect(element.querySelector("main h1")?.textContent).toBe("Page not found");
});

it("links only the selected customer mini-app documents", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  vi.stubGlobal("ZON_MINI_APPS", [
    { id: "bills", title: "Bills", audiences: ["customer"] },
    { id: "fixture-roster", title: "Roster", audiences: ["provider"] }
  ]);
  await open("/app");
  const links = Array.from(element.querySelectorAll(".dashboard-services a"));
  expect(links.map(link => link.getAttribute("href"))).toEqual(["/app/mini-apps/bills/"]);
  expect(links[0].textContent).toBe("Bills");
});

it.each([
  { id: "water-can", title: "Water Can" },
  { id: "fixture-delivery", title: "Fixture delivery" }
])("opens the installed $title document from discovery with the selected zonity", async ({ id, title }) => {
  vi.stubGlobal("ZON_MINI_APPS", [{ id, title, audiences: ["customer", "provider"] }]);
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  commerce.menus.mockResolvedValue({ menus: [{ name: `${title} service`, offering_slug: id, provider_id: "one" }], items: [] });
  const href = `/app/mini-apps/${id}/?zone_id=north`;
  await open("/app/offerings");
  expect(element.querySelector(`a[href="${href}"]`)?.textContent).toContain(`${title} service`);
  commerce.menus.mockClear();
  await open(`/app/offerings/${id}`);
  expect(element.querySelector(`a[href="${href}"]`)?.textContent).toBe(`Open ${title}`);
  expect(commerce.menus).not.toHaveBeenCalled();
});

it("opens the shared cart in the requested active zonity", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "south", name: "South Court" }, { zone_id: "north", name: "North Court" }] });
  window.history.replaceState(null, "", "/app/cart?zone_id=north");
  await open("/app/cart");
  expect(commerce.cart).toHaveBeenCalledExactlyOnceWith("north", expect.any(AbortSignal));
});

it("shows compact receipt headers and indented details without customer instructions", async () => {
  commerce.activity.mockResolvedValue({ orders: [{ id: "order-1", purchase_id: "receipt-1", provider_name: "Sravan Water", created_at: "2026-12-10T14:30:00Z", offering_name: "Water can service", status: "submitted", currency: "INR", total_minor: 6000, fulfillment_details: "Leave at the gate", lines: [{ line_number: 1, quantity: 2, offering_name: "Drinking water can · 20 L", line_total_minor: 6000 }] }] });
  await open("/app/activity");
  const card = element.querySelector(".order-receipt")!;
  expect(card.querySelector(".customer-order__header strong")?.textContent).toBe("Order RECEIPT-");
  expect(card.querySelector(".customer-order__header time")?.getAttribute("datetime")).toBe("2026-12-10T14:30:00Z");
  expect(card.querySelector(".customer-order__header")?.textContent).not.toContain("Sravan Water");
  expect(card.textContent).not.toContain("Leave at the gate");
  const details = card.querySelector("details")!;
  expect(details.open).toBe(false);
  expect(details.querySelector(".customer-order__details")?.textContent).toContain("Sravan Water");
  await act(async () => details.querySelector("summary")!.click());
  expect(details.open).toBe(true);
  expect(details.querySelector(".customer-order__details")?.textContent).toContain("Drinking water can · 20 L");
  expect(details.querySelector(".customer-order__details")?.textContent).toContain("Total");
});

it("collapses and reopens each customer menu item without changing the cart", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North Court" }] });
  const items = [
    { id: "refill-20", product_id: "refill", name: "Drinking water can", description: "Fresh water", variant: "20 L", price_minor: 3000, currency: "INR" },
    { id: "refill-25", product_id: "refill", name: "Drinking water can", description: "Fresh water", variant: "25 L", price_minor: 4000, currency: "INR" },
    { id: "bottle", product_id: "bottle", name: "Water bottle", description: "", variant: "1 L", price_minor: 1000, currency: "INR" }
  ];
  commerce.menus.mockResolvedValue({ menus: [{ name: "Water cans", offering_slug: "water-can", provider_id: "one", provider_name: "Local Waters" }], items });
  commerce.cart.mockResolvedValue({ version: 1, lines: [{ ...items[0], provider_id: "one", quantity: 2, available: true }], groups: [] });
  await open("/app/offerings/water-can");
  const toggles = element.querySelectorAll<HTMLButtonElement>(".customer-menu-product__toggle");
  const details = element.querySelectorAll<HTMLElement>(".customer-menu-product__details");
  expect(toggles[0].getAttribute("aria-expanded")).toBe("true");
  expect(details[0].hidden).toBe(false);
  await act(async () => toggles[0].click());
  expect(toggles[0].getAttribute("aria-expanded")).toBe("false");
  expect(details[0].hidden).toBe(true);
  expect(details[1].hidden).toBe(false);
  await act(async () => toggles[0].click());
  expect(toggles[0].getAttribute("aria-expanded")).toBe("true");
  expect(details[0].hidden).toBe(false);
  expect(details[0].querySelector("output")?.textContent).toBe("2");
  expect(commerce.quantity).not.toHaveBeenCalled();
});


it("shows submitted feedback as read-only on a completed order", async () => {
  const order = { id: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", purchase_id: "receipt", provider_name: "Provider", created_at: "2026-12-10T14:30:00Z", offering_name: "Water", status: "fulfilled", currency: "INR", total_minor: 3000, lines: [] };
  commerce.activity.mockResolvedValue({ orders: [order] });
  commerce.saveFeedback.mockImplementation(async () => {
    commerce.activity.mockResolvedValue({ orders: [{ ...order, feedback: { rating: 1, not_served: true, comment: "Not delivered" } }] });
  });
  await open("/app/activity");
  expect(element.querySelector("form")).toBeNull();
  await act(async () => element.querySelector<HTMLElement>("details summary")!.click());
  await click("Give feedback");
  const select = element.querySelector<HTMLSelectElement>("form select")!;
  await act(async () => { select.value = "1"; select.dispatchEvent(new Event("change", { bubbles: true })); });
  await act(async () => element.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click());
  await act(async () => {
    const field = element.querySelector<HTMLTextAreaElement>("form textarea")!;
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(field, "Not delivered");
    field.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => element.querySelector("form")!.requestSubmit());
  expect(commerce.saveFeedback).toHaveBeenCalledWith({ order_id: order.id, rating: 1, not_served: true, comment: "Not delivered" });
  expect(element.textContent).toContain("Feedback saved.");
  expect(element.querySelector(".order-feedback__saved")?.textContent).toBe("Feedback submitted1 / 5Order not servedNot delivered");
  expect(element.querySelector(".order-feedback button, .order-feedback form")).toBeNull();
});
