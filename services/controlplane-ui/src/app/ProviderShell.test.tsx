import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderShell } from "./ProviderShell";

const navigate = vi.hoisted(() => vi.fn());
const getProviderContext = vi.hoisted(() => vi.fn());
const admin = { id: "admin-business", name: "Admin business", active: true };
const staff = { id: "staff-business", name: "Staff business", active: true };

vi.mock("../lib/navigate", () => ({ navigate }));
vi.mock("../workspaces/provider/api/provider", () => ({
  providerClient: { getProviderContext }
}));
vi.mock("../pages/ProviderPage", () => ({
  ProviderPage: () => <div data-testid="provider-page" />
}));

let element: HTMLDivElement;
let root: Root;
let previousURL: string;
let previousHistoryState: unknown;

beforeEach(() => {
  vi.clearAllMocks();
  previousURL = window.location.href;
  previousHistoryState = window.history.state;
  window.history.replaceState(null, "", "/provider");
  getProviderContext.mockResolvedValue({ providers: [admin], selected_provider_id: admin.id, role: "provider-admin" });
  element = document.createElement("div");
  document.body.append(element);
  root = createRoot(element);
});

afterEach(() => {
  act(() => root.unmount());
  element.remove();
  window.history.replaceState(previousHistoryState, "", previousURL);
});

it("keeps operational offering pages highlighted under Dashboard", async () => {
  await act(async () => {
    root.render(<ProviderShell pathname="/provider/offerings/example" onLogout={vi.fn(async () => undefined)} />);
  });

  const nav = element.querySelector('nav[aria-label="Provider workspace"]');
  expect(Array.from(nav?.querySelectorAll("a") ?? [], (link) => link.textContent)).toEqual(["Dashboard", "Activity", "Menus", "Tools"]);
  expect(nav?.querySelector('[aria-current="location"]')?.textContent).toBe("Dashboard");
});

it.each([
  ["/provider/menus", "page"],
  ["/provider/dashboard/water-can/menu", "location"],
  ["/provider/dashboard/water-can/zonities", "location"]
])("highlights Menus for %s", async (pathname, current) => {
  await act(async () => root.render(<ProviderShell pathname={pathname} onLogout={vi.fn()} />));
  expect(element.querySelector(`nav[aria-label="Provider workspace"] [aria-current="${current}"]`)?.textContent).toBe("Menus");
});

it("switches between admin links and My roles with the selected provider", async () => {
  getProviderContext.mockImplementation(async (id?: string) => ({
    providers: [admin, staff],
    selected_provider_id: id,
    role: id === admin.id ? "provider-admin" : id ? "provider-operator" : undefined
  }));
  await act(async () => root.render(<ProviderShell pathname="/provider" onLogout={vi.fn()} />));
  const trigger = element.querySelector<HTMLButtonElement>(".workspace-header__account")!;
  const menuOffering = () => element.querySelector<HTMLAnchorElement>('.workspace-header__menu a[href="/provider/offerings"]');
  const menuZonities = () => element.querySelector<HTMLAnchorElement>('.workspace-header__menu a[href="/provider/zonities"]');
  const menuStaff = () => element.querySelector<HTMLAnchorElement>('.workspace-header__menu a[href="/provider/users"]');
  const menuRoles = () => element.querySelector<HTMLAnchorElement>('.workspace-header__menu a[href="/provider/roles"]');
  const menusTab = () => element.querySelector('nav a[href="/provider/menus"]');
  const choose = async (id: string) => {
    await act(async () => {
      const select = element.querySelector("select")!;
      select.value = id;
      select.dispatchEvent(new Event("change", { bubbles: true }));
    });
  };
  await act(async () => trigger.click());
  expect(menuOffering()).toBeNull();
  expect(menuZonities()).toBeNull();
  expect(menuStaff()).toBeNull();
  expect(menuRoles()?.textContent).toBe("My roles");
  expect(menusTab()).toBeNull();
  await choose(admin.id);
  expect(new URLSearchParams(window.location.search).get("provider_id")).toBe(admin.id);
  expect(trigger.textContent).toContain(admin.name);
  expect(menuStaff()?.textContent).toBe("Staff");
  expect(menuZonities()?.textContent).toBe("Zonities we serve");
  expect(menuRoles()).toBeNull();
  expect(menusTab()?.textContent).toBe("Menus");
  await act(async () => menuOffering()!.click());
  expect(navigate).toHaveBeenCalledWith("/provider/offerings");
  await act(async () => trigger.click());
  await choose(staff.id);
  expect(new URLSearchParams(window.location.search).get("provider_id")).toBe(staff.id);
  expect(trigger.textContent).toContain(staff.name);
  expect(menuOffering()).toBeNull();
  expect(menuZonities()).toBeNull();
  expect(menuStaff()).toBeNull();
  expect(menusTab()).toBeNull();
  await act(async () => menuRoles()!.click());
  expect(navigate).toHaveBeenCalledWith("/provider/roles");
});

it("puts Settings and Zonities in the account dropdown", async () => {
  const onLogout = vi.fn(async () => undefined);
  await act(async () => {
    root.render(<ProviderShell pathname="/provider" onLogout={onLogout} />);
  });

  const brand = element.querySelector('a[aria-label="Provider workspace home"]')!;
  expect(brand.getAttribute("href")).toBe("/provider");
  expect(brand.querySelector("img")?.getAttribute("src")).toBe("/provider-logo-square.png");
  expect(element.querySelector('a[aria-label="Notifications"]')?.getAttribute("href")).toBe("/provider/notifications");

  const trigger = element.querySelector<HTMLButtonElement>(".workspace-header__account")!;
  await act(async () => trigger.click());
  const choices = () => Array.from(element.querySelectorAll<HTMLElement>(".workspace-header__menu a, .workspace-header__menu button"));
  expect(choices().map((item) => item.textContent)).toEqual(["Profile", "Products & services", "Zonities we serve", "Staff", "Settings", "Sign out"]);
  expect(element.querySelector('nav a[href="/provider/zonities"]')).toBeNull();
  await act(async () => element.querySelector("main")!.dispatchEvent(new Event("pointerdown", { bubbles: true })));
  expect(choices()).toEqual([]);
  await act(async () => trigger.click());
  await act(async () => choices().find((item) => item.textContent === "Settings")!.click());
  expect(navigate).toHaveBeenCalledWith("/provider/settings");

  await act(async () => trigger.click());
  await act(async () => choices().find((item) => item.textContent === "Zonities we serve")!.click());
  expect(navigate).toHaveBeenCalledWith("/provider/zonities");

  await act(async () => trigger.click());
  await act(async () => choices().find((item) => item.textContent === "Sign out")!.click());
  expect(onLogout).toHaveBeenCalledTimes(1);
});

it.each([[admin, staff], [staff]])("uses the verified provider from a mini-app return link with %j", async (...providers) => {
  const previous = window.location.href;
  window.history.replaceState({}, "", `/provider/zonities?provider_id=${staff.id}`);
  getProviderContext.mockResolvedValue({ providers, selected_provider_id: staff.id, role: "provider-operator" });
  try {
    await act(async () => root.render(<ProviderShell pathname="/provider/zonities" onLogout={vi.fn()} />));
    expect(getProviderContext.mock.calls[0][0]).toBe(staff.id);
    expect(element.querySelector(".workspace-header__account")?.textContent).toContain(staff.name);
    expect(element.querySelector("select")?.value).toBe(providers.length > 1 ? staff.id : undefined);
  } finally {
    window.history.replaceState({}, "", previous);
  }
});

it("keeps Profile available and hides location and coverage controls for an internal provider", async () => {
  getProviderContext.mockResolvedValue({
    providers: [{ ...admin, provider_type: "internal" }], selected_provider_id: admin.id, role: "provider-admin"
  });
  await act(async () => root.render(<ProviderShell pathname="/provider" onLogout={vi.fn()} />));
  await act(async () => element.querySelector<HTMLButtonElement>(".workspace-header__account")!.click());
  expect(element.querySelector('.workspace-header__menu a[href="/provider/profile"]')).not.toBeNull();
  expect(element.querySelector('.workspace-header__menu a[href="/provider/zonities"]')).toBeNull();
  expect(element.querySelector('.workspace-header__menu a[href="/provider/settings"]')).toBeNull();
});
