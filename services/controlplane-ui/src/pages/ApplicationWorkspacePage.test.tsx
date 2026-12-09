import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApplicationWorkspacePage } from "./ApplicationWorkspacePage";
import { ApplicationAuthError } from "../lib/applicationAuth";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { resetDomStorage } from "../test/domStorage";
import type { Session } from "../types";

const api = vi.hoisted(() => ({ memberships: vi.fn(), nearby: vi.fn(), join: vi.fn(), session: vi.fn() }));
const navigate = vi.hoisted(() => vi.fn());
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
  api.memberships.mockResolvedValue({ memberships: [] });
  api.nearby.mockResolvedValue({ zones: [zone] });
  api.join.mockResolvedValue(approved);
  api.session.mockResolvedValue({ authenticated: true });
});
afterEach(() => { act(() => root.unmount()); element.remove(); vi.unstubAllGlobals(); });

async function open(pathname: string) {
  await act(async () => root.render(<ResourceBoundary audience="customer"><ApplicationWorkspacePage pathname={pathname} session={{} as Session} /></ResourceBoundary>));
}

async function render(surface: "dialog" | "page") {
  await open(surface === "page" ? "/app/discover" : "/app");
  if (surface === "dialog") await click("Find a zonity");
}
async function click(label: string) {
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent?.includes(label))?.click());
}

async function chooseMembershipType(type = "resident") {
  await act(async () => {
    const option = element.querySelector<HTMLOptionElement>(`option[value="${type}"]`)!;
    const select = option.parentElement as HTMLSelectElement;
    select.value = type;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

it("keeps nearby discovery available if the membership service fails", async () => {
  api.memberships.mockRejectedValue(new Error("Memberships unavailable"));
  await render("dialog");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Memberships unavailable");
  expect(api.nearby).toHaveBeenCalledOnce();
});

it("keeps keyboard focus in the zonity dialog and returns it on Escape", async () => {
  await act(async () => root.render(<ApplicationWorkspacePage pathname="/app" session={{} as Session} />));
  const trigger = Array.from(element.querySelectorAll("button")).find((button) => button.textContent?.includes("Find a zonity"))!;
  trigger.focus();
  await click("Find a zonity");
  const dialog = element.querySelector('[role="dialog"]')!;
  expect(dialog.contains(document.activeElement)).toBe(true);
  const first = dialog.querySelector<HTMLButtonElement>("button")!;
  first.focus();
  await act(async () => document.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", shiftKey: true, bubbles: true, cancelable: true })));
  expect(dialog.contains(document.activeElement)).toBe(true);
  expect(document.activeElement).not.toBe(first);
  await act(async () => document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true })));
  expect(element.querySelector('[role="dialog"]')).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

it("lists every zonity without picking the first and remembers the explicit choice between destinations", async () => {
  api.memberships.mockResolvedValue({ memberships: [
    { zone_id: "north", name: "North Court" },
    { zone_id: "south", name: "South Court", membership_type: "non_resident" }
  ] });
  const open = async (pathname: string) => {
    await act(async () => root.render(<ApplicationWorkspacePage pathname={pathname} session={{} as Session} />));
  };
  await open("/app");
  const picker = element.querySelector("select")!;
  expect(Array.from(picker.options, (option) => option.label)).toEqual(["Choose a zonity", "North Court", "South Court · Non-resident"]);
  expect(picker.value).toBe("");
  await act(async () => {
    picker.value = picker.options[2].value;
    picker.dispatchEvent(new Event("change", { bubbles: true }));
  });
  expect(picker.selectedOptions[0].label).toBe("South Court · Non-resident");
  expect(element.textContent).toContain("Orderable offerings");

  await open("/app/activity");
  expect(element.querySelector("h1")?.textContent).toBe("Activity");
  await open("/app/account");
  expect(Array.from(element.querySelectorAll("li"), (row) => row.textContent)).toEqual(["North Court", "South Court · Non-resident"]);
  await open("/app");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe("South Court · Non-resident");
});

it.each(["dialog", "page"] as const)("keeps %s discovery list-first and searches a chosen pin only on request", async (surface) => {
  await render(surface);
  expect(getCurrentPosition).toHaveBeenCalledTimes(1);
  expect(api.nearby).toHaveBeenCalledWith(12, 77, "");
  expect(element.textContent).toContain("Nearby community");
  expect(element.textContent).toContain("You’re inside this zonity");
  expect(element.querySelector('[data-testid="map"]')).toBeNull();
  await click("Choose another location");
  expect(element.querySelector('[data-testid="map"]')).not.toBeNull();
  await click("Pin another point");
  expect(api.nearby).toHaveBeenCalledTimes(1);
  expect(element.querySelector('input[type="radio"]')).toBeNull();
  await click("Search this location");
  expect(api.nearby).toHaveBeenLastCalledWith(13, 78, "");
  expect(element.querySelector('[data-testid="map"]')).toBeNull();
});

it.each(["dialog", "page"] as const)("joins once from the %s and returns to Offerings with the new zonity selected", async (surface) => {
  await render(surface);
  await act(async () => (element.querySelector('input[type="radio"]') as HTMLInputElement).click());
  await click("Request access");
  expect(api.join).not.toHaveBeenCalled();
  await chooseMembershipType("non_resident");
  let finish!: (result: unknown) => void;
  api.join.mockReturnValue(new Promise((resolve) => { finish = resolve; }));
  await act(async () => {
    const button = Array.from(element.querySelectorAll("button")).find((item) => item.textContent === "Request access")!;
    button.click(); button.click();
  });
  expect(api.join).toHaveBeenCalledTimes(1);
  expect(api.join).toHaveBeenCalledWith("zone-1", 12, 77, "non_resident");
  api.memberships.mockResolvedValue({ memberships: [
    { zone_id: "other", name: "Another community" },
    { zone_id: zone.id, name: zone.name }
  ] });
  await act(async () => finish(approved));
  if (surface === "page") {
    expect(navigate).toHaveBeenCalledExactlyOnceWith("/app", true);
    await open("/app");
  }
  const heading = element.querySelector("h1");
  expect(heading?.textContent).toBe("Offerings");
  expect(document.activeElement).toBe(heading);
  expect(element.querySelector('[role="dialog"], input[type="radio"]')).toBeNull();
  expect(element.textContent).toContain(`You joined ${zone.name}.`);
  expect(element.textContent).not.toContain("Choose a zonity");
  expect(element.textContent).not.toContain("Find a zonity");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe(zone.name);
  expect(Array.from(element.querySelectorAll("option"), (option) => option.label)).toEqual(["Another community", zone.name]);
  expect(api.memberships).toHaveBeenCalledTimes(surface === "dialog" ? 2 : 1);
});

it("closes the picker and shows the pending membership type on Offerings", async () => {
  api.join.mockResolvedValue({ zone_id: zone.id, status: "pending", approval_mode: "admin_review", membership_type: "resident" });
  await render("dialog");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await chooseMembershipType();
  await click("Request access");
  expect(element.querySelector('[role="dialog"]')).toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("Offerings");
  expect(element.querySelector('[role="status"]')?.textContent).toBe(`Your request to join ${zone.name} as a resident is awaiting approval.`);
  expect(element.textContent).not.toContain("Find a zonity");
  expect(api.memberships).toHaveBeenCalledOnce();
});

it("keeps the picker open when the join request fails", async () => {
  api.join.mockRejectedValue(new ApplicationAuthError(409, "This request could not be submitted."));
  await render("dialog");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await chooseMembershipType();
  await click("Request access");
  const dialog = element.querySelector('[role="dialog"]');
  expect(dialog?.querySelector('[role="alert"]')?.textContent).toBe("This request could not be submitted.");
  expect(dialog?.querySelector('input[type="radio"]:checked')).not.toBeNull();
});

it("keeps other memberships usable while a new membership refresh is incomplete", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "other", name: "Another community" }] });
  await render("page");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await chooseMembershipType();
  await click("Request access");
  await open("/app");
  expect(element.querySelector("h2")?.textContent).toBe("Another community");
  expect(element.textContent).toContain("Refresh zonity memberships");

  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "other", name: "Another community" }, { zone_id: zone.id, name: zone.name }] });
  await click("Refresh zonity memberships");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe(zone.name);

  const nextZone = { ...zone, id: "next", name: "Next community" };
  api.nearby.mockResolvedValue({ zones: [nextZone] });
  api.join.mockResolvedValue({ zone_id: nextZone.id, status: "pending", approval_mode: "admin_review" });
  await render("page");
  await act(async () => element.querySelector<HTMLInputElement>('input[type="radio"]')!.click());
  await chooseMembershipType("non_resident");
  await click("Request access");
  await open("/app");
  expect(element.querySelector("select")?.selectedOptions[0].label).toBe(zone.name);
  expect(element.textContent).toContain("Your request to join Next community is awaiting approval.");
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
  await chooseMembershipType();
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
  await act(async () => root.render(<ApplicationWorkspacePage pathname="/app" session={{} as Session} />));
  await act(async () => finish({ zones: [zone] }));
  expect(element.textContent).not.toContain("Nearby community");
});

it("keeps unregistered offering paths out of the discovery/landing fallback", async () => {
  await act(async () => root.render(<ApplicationWorkspacePage pathname="/app/offerings/definition-only/settings" session={{} as Session} />));
  expect(element.textContent).toContain("Offering page not found");
  expect(api.memberships).not.toHaveBeenCalled();
  expect(api.nearby).not.toHaveBeenCalled();
});
