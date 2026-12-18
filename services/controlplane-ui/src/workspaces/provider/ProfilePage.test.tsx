import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ResourceBoundary } from "../../platform/ResourceBoundary";
import { ProviderContextBoundary } from "./ProviderContext";
import { ProviderProfilePage } from "./ProfilePage";

vi.mock("../../components/LocationMap", () => ({ LocationMap: ({ onSelect }: { onSelect: (position: { latitude: number; longitude: number }) => void }) =>
  <button type="button" onClick={() => onSelect({ latitude: 13, longitude: 77.6 })}>Pin this point</button> }));

const contextPath = "/api/provider/v1/provider/me";
const createPath = "/api/provider/v1/provider/providers";
const eligibilityPath = "/api/provider/v1/provider/eligible-zonities?latitude=12.9&longitude=77.6";
const mapEligibilityPath = "/api/provider/v1/provider/eligible-zonities?latitude=13&longitude=77.6";
const zonities = [
  { id: "63e48bb0-3f3a-4400-b97b-bb59ce77ab28", name: "North Court" },
  { id: "20bf3484-cd69-4377-97f4-2cd6fd517525", name: "South Court" }
];
const internalProfile = {
  id: "internal-provider", operator_account_id: "operator-one", provider_type: "internal",
  name: "South Court Administration", description: "", managed_zonities: [zonities[1]], active: true, created_at: "", updated_at: ""
};
const emptyContext = { user_id: "staff", providers: [] };
const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status, headers: { "Content-Type": "application/json" } });

let element: HTMLDivElement;
let root: Root;
beforeEach(() => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div");
  document.body.append(element);
  root = createRoot(element);
  vi.stubGlobal("navigator", { geolocation: { getCurrentPosition: (success: PositionCallback) => success({
    coords: { latitude: 12.9, longitude: 77.6 }, timestamp: Date.now()
  } as GeolocationPosition) } });
});
afterEach(() => {
  act(() => root.unmount());
  element.remove();
  vi.unstubAllGlobals();
});

async function render() {
  await act(async () => root.render(<ResourceBoundary audience="provider">
    <ProviderContextBoundary allowUnselectedProvider><ProviderProfilePage /></ProviderContextBoundary>
  </ResourceBoundary>));
}
async function click(label: string) {
  const button = Array.from(element.querySelectorAll("button")).find((item) => item.textContent === label);
  expect(button).toBeDefined();
  await act(async () => button!.click());
}
async function enterName(name: string) {
  const input = element.querySelector("input")!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, name);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}
async function choose(label: string, value: string) {
  const field = [...element.querySelectorAll("label")].find(item => item.firstChild?.textContent === label)!;
  const select = field.querySelector("select")!;
  await act(async () => {
    select.value = value;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

it("auto-approves a request for a nearby Zonity and refreshes the profile using the provider session", async () => {
  let created = false;
  const fetchMock = vi.fn(async (path: string, init: RequestInit) => {
    if (path === contextPath) return json(created ? { ...emptyContext, providers: [internalProfile], role: "provider-admin" } : emptyContext);
    if (path === eligibilityPath) return json({ zonities: created ? [zonities[0]] : zonities });
    if (path === createPath && init.method === "POST") {
      created = true;
      return json(internalProfile, 201);
    }
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);

  await render();
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath]);
  expect(Array.from(element.querySelectorAll("form label"), label => label.firstChild?.textContent))
    .toEqual(["Provider type", "Name", "Description (optional)"]);
  expect(element.querySelector("select")?.value).toBe("external");
  await enterName("An unfinished external provider name");
  await choose("Provider type", "internal");
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath]);
  await click("Use current location");
  const select = element.querySelectorAll("select")[1];
  expect(Array.from(select.options, (option) => option.textContent)).toEqual(["Choose a Zonity", "North Court", "South Court"]);
  expect(select.value).toBe("");
  expect(element.querySelector("input, textarea")).toBeNull();
  const submit = element.querySelector<HTMLButtonElement>('button[type="submit"]')!;
  expect(submit.disabled).toBe(true);

  await choose("Managed Zonity", zonities[1].id);
  await click("Request to manage");
  const writes = fetchMock.mock.calls.filter(([, init]) => init.method === "POST");
  expect(writes).toHaveLength(1);
  const [[path, init]] = writes;
  expect(path).toBe(createPath);
  expect(init.credentials).toBe("include");
  expect(new Headers(init.headers).has("Authorization")).toBe(false);
  expect(JSON.parse(String(init.body))).toEqual({ provider_type: "internal", zonity_id: zonities[1].id });
  expect(fetchMock.mock.calls.filter(([path]) => path === contextPath)).toHaveLength(2);
  expect(element.querySelector("dl")?.textContent).toContain("Internal provider");
  expect(element.querySelector("dl")?.textContent).toContain("South Court");
  expect(element.querySelector("dl")?.textContent).not.toContain("North Court");
  expect(element.querySelector("form")).toBeNull();
});

it("allows external registration after an internal provider has been set up", async () => {
  const external = { ...internalProfile, id: "external-provider", name: "Water Delivery", provider_type: "external", managed_zonities: [] };
  let created = false;
  const fetchMock = vi.fn(async (path: string, init: RequestInit) => {
    if (path === contextPath) return json({ ...emptyContext, role: "provider-admin", providers: created ? [internalProfile, external] : [internalProfile] });
    if (path === "/api/provider/v1/provider/providers" && init.method === "POST") {
      created = true;
      return json(external, 201);
    }
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await click("Add provider");
  expect(element.querySelector<HTMLInputElement>("input")?.value).toBe("");
  await enterName("Water Delivery");
  await click("Save provider profile");
  const writes = fetchMock.mock.calls.filter(([, init]) => init.method === "POST");
  expect(writes).toHaveLength(1);
  expect(JSON.parse(String(writes[0][1].body))).toEqual({ name: "Water Delivery", description: "" });
  expect([...element.querySelectorAll("option")].map(option => option.textContent)).toEqual(["Choose a provider", "South Court Administration", "Water Delivery"]);
  expect(element.querySelectorAll("form")).toHaveLength(0);
});

it("shows eligibility failures separately from an empty list and leaves external setup available", async () => {
  const fetchMock = vi.fn()
    .mockResolvedValueOnce(json(emptyContext))
    .mockResolvedValueOnce(json({ detail: "Eligibility unavailable" }, 503))
    .mockResolvedValueOnce(json({ zonities: [] }));
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await choose("Provider type", "internal");
  expect(element.querySelector("form a")?.getAttribute("href")).toBe("/app/discover");
  await click("Use current location");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Eligibility unavailable");
  expect(element.textContent).not.toContain("No nearby Zonities available");
  await click("Retry Zonities");
  expect(element.textContent).toContain("No nearby Zonities available to manage");
  expect(element.textContent).not.toMatch(/appliance|account reference|\bstaff\b/i);
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
  await choose("Provider type", "external");
  expect(element.querySelector("form")?.textContent).toContain("Save provider profile");
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath, eligibilityPath, eligibilityPath]);
});

it("links to customer discovery and checks the same location again after joining", async () => {
  vi.stubGlobal("ZON_WORKSPACE_HOSTS", { customer: "customers.example.test" });
  let joined = false;
  const fetchMock = vi.fn(async (path: string) => {
    if (path === contextPath) return json(emptyContext);
    if (path === mapEligibilityPath) return json({ zonities: joined ? zonities : [] });
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await choose("Provider type", "internal");
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath]);
  expect(element.querySelector('[role="alert"]')).toBeNull();
  expect(element.textContent).toContain("same mobile number");
  const link = element.querySelector<HTMLAnchorElement>("form a");
  expect(link?.hostname).toBe("customers.example.test");
  expect(link?.pathname).toBe("/app/discover");
  expect(link?.target).toBe("_blank");
  await click("Choose on map");
  await click("Pin this point");
  await click("Use this location");
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath, mapEligibilityPath]);
  expect(element.querySelector('[role="alert"]')).toBeNull();
  expect(element.textContent).toContain("No nearby Zonities available to manage.");
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
  joined = true;
  await click("Check again");
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath, mapEligibilityPath, mapEligibilityPath]);
  expect(element.textContent).not.toContain("No nearby Zonities available to manage.");
  await choose("Managed Zonity", zonities[0].id);
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false);
});

it("requires a new selection when the chosen Zonity becomes ineligible", async () => {
  let claimed = false;
  const fetchMock = vi.fn(async (path: string, init: RequestInit) => {
    if (path === contextPath) return json(emptyContext);
    if (path === eligibilityPath) return json({ zonities: claimed ? [zonities[1]] : zonities });
    if (path === createPath && init.method === "POST") {
      claimed = true;
      return json({ detail: "This Zonity already has an internal provider" }, 409);
    }
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);

  await render();
  await choose("Provider type", "internal");
  await click("Use current location");
  await choose("Managed Zonity", zonities[0].id);
  await click("Request to manage");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("already has an internal provider");
  expect(element.querySelector("input, textarea")).toBeNull();
  expect(element.querySelectorAll("select")[1]?.value).toBe("");
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
  expect(fetchMock.mock.calls.filter(([, init]) => init.method === "POST")).toHaveLength(1);
});

it("searches again after a map pin and clears the old Zonity selection", async () => {
  const fetchMock = vi.fn(async (path: string) => {
    if (path === contextPath) return json(emptyContext);
    if (path === eligibilityPath) return json({ zonities: [zonities[1]] });
    if (path === mapEligibilityPath) return json({ zonities: [zonities[0]] });
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await choose("Provider type", "internal");
  await click("Use current location");
  await choose("Managed Zonity", zonities[1].id);
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false);
  await click("Choose on map");
  await click("Pin this point");
  await click("Use this location");
  expect(element.querySelectorAll("select")[1].textContent).toContain("North Court");
  expect(element.querySelectorAll("select")[1].value).toBe("");
  expect(element.querySelector("input, textarea")).toBeNull();
  expect(element.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
});

it("opens the new internal profile when the account already has an external provider", async () => {
  const external = { ...internalProfile, id: "external-provider", name: "Water Delivery", provider_type: "external", managed_zonities: [] };
  const fetchMock = vi.fn(async (path: string) => {
    if (path === contextPath) return json({ ...emptyContext, role: "provider-admin", providers: [external] });
    if (path === eligibilityPath) return json({ zonities });
    if (path === createPath) return json(internalProfile, 201);
    if (path === contextPath + "?provider_id=" + internalProfile.id) return json({
      ...emptyContext, role: "provider-admin", providers: [external, internalProfile], selected_provider_id: internalProfile.id,
    });
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await click("Add provider");
  await click("Use current location");
  await choose("Managed Zonity", zonities[1].id);
  await click("Request to manage");
  expect(element.querySelector("dl")?.textContent).toContain("South Court");
  expect(element.querySelector("dl")?.textContent).toContain("South Court Administration");
  expect(element.querySelector("input")).toBeNull();
});

it("shows more nearby Zonities even when the current page is fully claimed", async () => {
  const fetchMock = vi.fn(async (path: string) => {
    if (path === contextPath) return json(emptyContext);
    if (path === eligibilityPath) return json({ zonities: [], next_offset: 25 });
    if (path === eligibilityPath + "&offset=25") return json({ zonities, previous_offset: 0 });
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await choose("Provider type", "internal");
  await click("Use current location");
  expect(element.textContent).toContain("No available Zonities on this page.");
  await click("More Zonities");
  expect(element.querySelectorAll("select")[1]?.textContent).toContain("South Court");
  await click("Previous Zonities");
  expect(element.textContent).toContain("No available Zonities on this page.");
});

it("reloads the profile when an approved request loses its response", async () => {
  let created = false;
  const fetchMock = vi.fn(async (path: string) => {
    if (path === contextPath) return json(created ? { ...emptyContext, providers: [internalProfile], role: "provider-admin" } : emptyContext);
    if (path === eligibilityPath) return json({ zonities: created ? [] : zonities });
    if (path === createPath) {
      created = true;
      throw new TypeError("Connection lost");
    }
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await choose("Provider type", "internal");
  await click("Use current location");
  await choose("Managed Zonity", zonities[1].id);
  await click("Request to manage");
  expect(element.querySelector("dl")?.textContent).toContain("South Court");
  expect(fetchMock.mock.calls.filter(([path]) => path === createPath)).toHaveLength(1);
});

it("shows the saved internal profile without an editor, even when an old description exists", async () => {
  const fetchMock = vi.fn(async (path: string) => {
    if (path === contextPath) return json({
      ...emptyContext, providers: [{ ...internalProfile, description: "Resident services" }], role: "provider-admin",
    });
    throw new Error(`Unexpected request: ${path}`);
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  expect(Array.from(element.querySelectorAll("dl dd"), item => item.textContent))
    .toEqual(["South Court Administration", "Internal provider", "South Court"]);
  expect(element.querySelector("form, textarea")).toBeNull();
  expect(element.textContent).not.toMatch(/Resident services|Save provider profile/);
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([contextPath]);
});
