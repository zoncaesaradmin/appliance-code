import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ResourceBoundary } from "./ResourceBoundary";
import { ProviderContextBoundary } from "../workspaces/provider/ProviderContext";
import { ProviderPage } from "../pages/ProviderPage";

// Actual domain clients and HTTP transport; only the server is a local fixture.
const id = "2".repeat(32), actor = "1".repeat(32);
const profile = { id, operator_account_id: "operator-one", name: "Neighbourhood Services", description: "Local service", active: true, created_at: "", updated_at: "" };
let element: HTMLDivElement, root: Root;
let participation: unknown;
let enabled: boolean;
let role: string;
let calls: Array<{ method: string; path: string }>;
const json = (value: unknown) => new Response(JSON.stringify(value), { status: 200, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  calls = []; participation = undefined; enabled = false; role = "provider-admin";
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  vi.stubGlobal("fetch", vi.fn(async (input: string, init?: RequestInit) => {
    const path = new URL(input, "https://fixture.invalid").pathname;
    const method = init?.method || "GET";
    calls.push({ method, path });
    if (path.endsWith("/provider/me")) return json({ user_id: actor, selected_provider_id: id, providers: [profile], role });
    if (path.endsWith("/offering/operator-offerings")) return json({ offerings: [{ slug: "sample", name: "Sample service", description: "Sample service definition", enabled: true, runnable: false, version: 1, updated_at: "", authorized_actions: participation ? ["disable"] : ["request"], participation }] });
    if (path.endsWith("/sample/request")) {
      participation = { id: "3".repeat(32), provider_id: id, catalog_slug: "sample", operator_account_id: "operator-one", requested_by: actor, status: "approved", enabled: true, suspended: false, current: true, authorized_actions: ["disable"], version: 2, requested_at: "", updated_at: "" };
      return json(participation);
    }
    const tool = { tool_id: "planning", name: "Planning", category: "operations", enabled, configuration: {} };
    if (path.endsWith("/tools/planning") && method === "PATCH") { enabled = !enabled; return json({ ...tool, enabled }); }
    if (path.endsWith("/tools")) return json({ tools: [tool] });
    if (path.endsWith("/users")) {
      if (method === "POST") role = "provider-viewer";
      return json(method === "POST" ? { user_id: actor, role, active: true } : { members: [{ user_id: actor, role, active: true }] });
    }
    throw new Error(`Unexpected fixture call: ${method} ${path}`);
  }));
});
afterEach(() => { act(() => root.unmount()); element.remove(); vi.unstubAllGlobals(); });
async function render(pathname: string) {
  await act(async () => root.render(<ResourceBoundary><ProviderContextBoundary><ProviderPage pathname={pathname} /></ProviderContextBoundary></ResourceBoundary>));
}
async function click(selector: string) { await act(async () => (element.querySelector(selector) as HTMLButtonElement).click()); }

it("enables an offering with one write and one composed read, keeping warm route navigation local", async () => {
  await render("/provider/offerings");
  await render("/provider/operator-offerings");
  expect(calls.filter((call) => call.path.endsWith("/operator-offerings"))).toHaveLength(1);
  await click("button.button--primary");
  expect(element.querySelector(".provider-offering-row__status")?.textContent).toBe("Active");
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("true");
  await render("/provider/offerings");
  expect(Array.from(element.querySelectorAll(".provider-resource-list > li h2"), (item) => item.textContent)).toEqual(["Sample service"]);
  await render("/provider");
  expect(Array.from(element.querySelectorAll(".provider-offering-card h2"), (item) => item.textContent)).toEqual(["Sample service"]);
  expect(calls.filter((call) => call.method === "POST")).toHaveLength(1);
  expect(calls.filter((call) => call.path.endsWith("/operator-offerings"))).toHaveLength(2);
  expect(calls.filter((call) => call.path.endsWith("/provider/me"))).toHaveLength(1);
  expect(calls.some((call) => call.path.endsWith("/tools") || call.path.endsWith("/users"))).toBe(false);
});

it("updates tool cards from the saved response without a follow-up GET or duplicate write", async () => {
  await render("/provider/tools");
  await act(async () => { const toggle = element.querySelector('[role="switch"]') as HTMLButtonElement; toggle.click(); toggle.click(); });
  expect(element.querySelector('[role="switch"]')?.getAttribute("aria-checked")).toBe("true");
  expect(element.querySelector(".workspace-status")?.textContent).toBe("Enabled");
  await render("/provider/tools/catalog");
  expect(element.textContent).toContain("Planning");
  expect(calls.filter((call) => call.method === "PATCH")).toHaveLength(1);
  expect(calls.filter((call) => call.method === "GET" && call.path.endsWith("/tools"))).toHaveLength(1);
  expect(calls.some((call) => call.path.includes("/offering/"))).toBe(false);
});

it("preserves independent tool saves when their responses arrive in reverse order", async () => {
  const tools = ["first", "second"].map((tool_id) => ({ tool_id, name: tool_id, category: "operations", enabled: false, configuration: {} }));
  const finish: Record<string, (response: Response) => void> = {};
  vi.stubGlobal("fetch", vi.fn((input: string, init?: RequestInit) => {
    const path = new URL(input, "https://fixture.invalid").pathname, method = init?.method || "GET";
    calls.push({ path, method });
    if (path.endsWith("/provider/me")) return Promise.resolve(json({ user_id: actor, selected_provider_id: id, providers: [profile], role }));
    if (path.endsWith("/tools")) return Promise.resolve(json({ tools }));
    if (method === "PATCH") return new Promise<Response>((resolve) => { finish[path.split("/").at(-1)!] = resolve; });
    throw new Error(`Unexpected fixture call: ${method} ${path}`);
  }));
  await render("/provider/tools");
  await act(async () => { element.querySelectorAll<HTMLButtonElement>('[role="switch"]').forEach((button) => button.click()); });
  await act(async () => finish.second(json({ ...tools[1], enabled: true })));
  await act(async () => finish.first(json({ ...tools[0], enabled: true })));
  expect(Array.from(element.querySelectorAll('[role="switch"]')).map((toggle) => toggle.getAttribute("aria-checked"))).toEqual(["true", "true"]);
  expect(calls.filter((call) => call.method === "PATCH")).toHaveLength(2);
  expect(calls.filter((call) => call.path.endsWith("/tools") && call.method === "GET")).toHaveLength(1);
});

it("reconciles staff and self-demotion permissions explicitly without refetching unrelated cards", async () => {
  await render("/provider/users");
  await act(async () => {
    const input = element.querySelector("input")!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, actor);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await act(async () => element.querySelector("form")!.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true })));
  expect(element.querySelector("form")).toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("My roles");
  expect(element.querySelector(".mobile-workspace__page p")?.textContent).toBe("Viewer");
  expect(calls.filter((call) => call.method === "GET" && call.path.endsWith("/users"))).toHaveLength(2);
  expect(calls.filter((call) => call.path.endsWith("/provider/me"))).toHaveLength(2);
  expect(calls.some((call) => call.path.includes("/offering/") || call.path.endsWith("/tools"))).toBe(false);
});
