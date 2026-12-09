// @vitest-environment-options {"url":"https://entry.example.test/"}
import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "./App";
import { clearAuth, saveAuth } from "../auth";
import { navigate } from "../lib/navigate";
import { resetResourceSession } from "../platform/resourceSession";
import { resetDomStorage } from "../test/domStorage";
import { resetViewSyncForTests } from "../lib/viewSync";
import { ApiError } from "../platform/api/transport";

const api = vi.hoisted(() => ({ getSetupStatus: vi.fn(), getCapabilities: vi.fn(), getSession: vi.fn() }));
const customer = vi.hoisted(() => ({ session: vi.fn() }));
const provider = vi.hoisted(() => ({ session: vi.fn() }));
vi.mock("../lib/api", () => ({ client: api }));
vi.mock("../lib/applicationAuth", () => ({ applicationAuth: customer }));
vi.mock("../lib/providerAuth", () => ({ providerAuth: provider }));
vi.mock("../shell/Shell", () => ({ Shell: () => <p>Appliance console</p> }));
vi.mock("./OperatorShell", () => ({ OperatorShell: () => <p>Operator workspace</p> }));
vi.mock("./ApplicationShell", () => ({ ApplicationShell: () => <p>Customer workspace</p> }));
vi.mock("./ProviderShell", () => ({ ProviderShell: () => <p>Provider workspace</p> }));
vi.mock("./BootScreen", () => ({ BootScreen: ({ audience }: { audience?: string }) => <p>{audience && audience !== "console" ? `${audience} loading` : "Appliance loading"}</p> }));
vi.mock("./ApplicationLoginPage", () => ({ ApplicationLoginPage: () => <p>Customer sign in</p> }));
vi.mock("./ProviderLoginPage", () => ({ ProviderLoginPage: () => <p>Provider sign in</p> }));
vi.mock("./AuthLayout", () => ({ AuthLayout: ({ workspace }: { workspace: string }) => <p>{workspace} sign in</p> }));

const hosts = window as Window & { ZON_WORKSPACE_HOSTS?: { customer: string; provider: string; operator: string } };
const environment = globalThis as unknown as { jsdom: { reconfigure(options: { url: string }): void } };
let element: HTMLDivElement, root: Root;
function selectHost(audience: "customer" | "provider" | "operator") {
  hosts.ZON_WORKSPACE_HOSTS = { customer: "customers.example.test", provider: "partners.example.test", operator: "desk.example.test", [audience]: window.location.hostname };
}
async function render(path: string) {
  window.history.replaceState({}, "", path);
  await act(async () => root.render(<App />));
}
beforeEach(() => {
  environment.jsdom.reconfigure({ url: "https://entry.example.test/" });
  vi.resetAllMocks(); resetDomStorage(); resetViewSyncForTests();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  window.history.replaceState({}, "", "/");
  selectHost("operator");
  saveAuth({ accessToken: "operator-token", refreshToken: "refresh", accessExpiresAt: "" });
  api.getSetupStatus.mockResolvedValue({ initialized: true });
  api.getCapabilities.mockResolvedValue({ profile: "application-core", capabilities: [] });
  api.getSession.mockResolvedValue({ operatorUserId: "staff", username: "staff", permissions: ["providers.manage"] });
  customer.session.mockResolvedValue({ authenticated: true });
  provider.session.mockResolvedValue({ authenticated: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
});
afterEach(() => { act(() => root.unmount()); element.remove(); delete hosts.ZON_WORKSPACE_HOSTS; clearAuth(); });

it("uses application loading identity before customer bootstrap completes", async () => {
  selectHost("customer");
  api.getSetupStatus.mockReturnValue(new Promise(() => {}));
  await act(async () => root.render(<App />));
  expect(element.textContent).toBe("app loading");
});

it("restores an operator bearer session at a custom host root under application-core", async () => {
  await render("/");
  expect(window.location.pathname).toBe("/operator");
  expect(element.textContent).toBe("Operator workspace");
  expect(api.getSession).toHaveBeenCalledTimes(1);
  expect(customer.session).not.toHaveBeenCalled(); expect(provider.session).not.toHaveBeenCalled();
});

it.each(["customer", "provider"] as const)("restores only the %s cookie audience at its configured root", async (audience) => {
  selectHost(audience);
  if (audience === "customer") api.getCapabilities.mockResolvedValue({ profile: "core", capabilities: [] });
  await render("/");
  expect(window.location.pathname).toBe(audience === "customer" ? "/app" : "/provider");
  expect(element.textContent).toBe(audience === "customer" ? "Customer workspace" : "Provider workspace");
  expect((audience === "customer" ? customer : provider).session).toHaveBeenCalledTimes(1);
  expect((audience === "customer" ? provider : customer).session).not.toHaveBeenCalled();
  expect(api.getSession).not.toHaveBeenCalled();
});

it.each([
  ["provider", "/app/login", "Customer workspace", "customer"],
  ["operator", "/provider/login", "Provider workspace", "provider"],
  ["customer", "/operator/login", "Operator workspace", "operator"],
  ["customer", "/provider/login", "Provider workspace", "provider"],
  ["provider", "/operator/login", "Operator workspace", "operator"],
  ["operator", "/app/login", "Customer workspace", "customer"]
] as const)("uses explicit %s-host %s authentication instead of the host audience", async (host, path, screen, audience) => {
  selectHost(host);
  await render(path);
  expect(element.textContent).toBe(screen);
  expect(customer.session).toHaveBeenCalledTimes(audience === "customer" ? 1 : 0);
  expect(provider.session).toHaveBeenCalledTimes(audience === "provider" ? 1 : 0);
  expect(api.getSession).toHaveBeenCalledTimes(audience === "operator" ? 1 : 0);
});

it.each([
  ["provider", "/app/login", "Customer sign in", "customer"],
  ["customer", "/provider/login", "Provider sign in", "provider"],
  ["provider", "/operator/login", "operator sign in", "operator"]
] as const)("does not substitute the %s host's credentials after %s denies its own audience", async (host, path, screen, audience) => {
  selectHost(host);
  if (audience === "customer") customer.session.mockResolvedValue({ authenticated: false });
  else if (audience === "provider") provider.session.mockResolvedValue({ authenticated: false });
  else api.getSession.mockRejectedValue(new ApiError(401, "Wrong audience"));
  await render(path);
  expect(element.textContent).toBe(screen);
  expect(window.location.pathname).toBe(path);
  expect(customer.session).toHaveBeenCalledTimes(audience === "customer" ? 1 : 0);
  expect(provider.session).toHaveBeenCalledTimes(audience === "provider" ? 1 : 0);
  expect(api.getSession).toHaveBeenCalledTimes(audience === "operator" ? 1 : 0);
});

it.each(["customer", "provider"] as const)("keeps navigation within the authenticated %s audience local", async (audience) => {
  selectHost(audience);
  await render("/");
  await act(async () => navigate(audience === "customer" ? "/app/profile" : "/provider/profile"));
  expect((audience === "customer" ? customer : provider).session).toHaveBeenCalledTimes(1);
  expect(api.getSetupStatus).toHaveBeenCalledTimes(audience === "customer" ? 1 : 0);
  expect(api.getCapabilities).toHaveBeenCalledTimes(audience === "customer" ? 1 : 0);
});

it.each([
  ["/app/login", "Customer workspace", "customer"],
  ["/provider/login", "Provider workspace", "provider"],
  ["/operator/login", "Operator workspace", "operator"]
] as const)("preserves explicit LAN %s authentication", async (path, screen, audience) => {
  environment.jsdom.reconfigure({ url: "https://192.0.2.10/" });
  hosts.ZON_WORKSPACE_HOSTS = { customer: "", provider: "", operator: "" };
  await render(path);
  expect(element.textContent).toBe(screen);
  expect(customer.session).toHaveBeenCalledTimes(audience === "customer" ? 1 : 0);
  expect(provider.session).toHaveBeenCalledTimes(audience === "provider" ? 1 : 0);
  expect(api.getSession).toHaveBeenCalledTimes(audience === "operator" ? 1 : 0);
});

it.each(["core", "application-core"])("keeps profile %s as the LAN root fallback", async (profile) => {
  environment.jsdom.reconfigure({ url: "https://192.0.2.10/" });
  hosts.ZON_WORKSPACE_HOSTS = { customer: "", provider: "", operator: "" };
  api.getCapabilities.mockResolvedValue({ profile, capabilities: [] });
  api.getSession.mockResolvedValue({ operatorUserId: "admin", username: "admin", permissions: [] });
  await render("/");
  expect(element.textContent).toBe(profile === "core" ? "Appliance console" : "Customer workspace");
  expect(customer.session).toHaveBeenCalledTimes(profile === "core" ? 0 : 1);
  expect(api.getSession).toHaveBeenCalledTimes(profile === "core" ? 1 : 0);
});

it.each([
  ["provider", "/console/login"], ["provider", "/home"], ["provider", "/console"], ["provider", "/login"],
  ["operator", "/console/login"], ["operator", "/home"], ["operator", "/console"], ["operator", "/login"]
] as const)("preserves the %s host's legacy %s alias", async (audience, path) => {
  selectHost(audience);
  await render(path);
  expect(window.location.pathname).toBe(`/${audience}`);
  expect(element.textContent).toBe(audience === "provider" ? "Provider workspace" : "Operator workspace");
  expect(customer.session).not.toHaveBeenCalled();
});

it.each((["customer", "provider", "operator"] as const).flatMap((audience) => ["/admin/system-status", "/console/admin/system-status", "/console/manage/files", "/console/account/password", "/home/details"].map((path) => ({ audience, path }))))("keeps explicit console $path on the $audience host", async ({ audience, path }) => {
  selectHost(audience);
  api.getSession.mockResolvedValue({ operatorUserId: "admin", username: "admin", permissions: [] });
  await render(path);
  expect(element.textContent).toBe("Appliance console"); expect(document.title).toBe("Zon Appliance");
  expect(customer.session).not.toHaveBeenCalled(); expect(provider.session).not.toHaveBeenCalled();
});

it.each((["provider", "operator"] as const).flatMap((audience) => ["/console/admin/system-status", "/console/manage/files", "/admin/system-status"].map((path) => ({ audience, path }))))("keeps signed-out console $path out of the $audience host's legacy login alias", async ({ audience, path }) => {
  clearAuth(); selectHost(audience);
  await render(path);
  expect(element.textContent).toBe("console sign in");
  expect(window.location.pathname).toBe(path);
  expect(customer.session).not.toHaveBeenCalled(); expect(provider.session).not.toHaveBeenCalled();
  expect(api.getSession).not.toHaveBeenCalled();
});

it.each(["customer", "provider"] as const)("does not restore a deferred %s session after its identity resets", async (audience) => {
  const cookie = audience === "customer" ? customer : provider;
  const path = audience === "customer" ? "/app/login" : "/provider/login";
  let finish!: (value: { authenticated: boolean }) => void;
  cookie.session.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  await render(path);
  await act(async () => resetResourceSession(audience));
  await act(async () => finish({ authenticated: true }));
  expect(element.textContent).toBe(audience === "customer" ? "Customer sign in" : "Provider sign in");
  expect(window.location.pathname).toBe(path);
  expect(cookie.session).toHaveBeenCalledTimes(1);
});

it.each(["customer", "provider"] as const)("ignores a deferred %s session after leaving its audience", async (audience) => {
  selectHost("customer");
  clearAuth();
  const cookie = audience === "customer" ? customer : provider;
  const path = audience === "customer" ? "/app/login" : "/provider/login";
  let finish!: (value: { authenticated: boolean }) => void;
  cookie.session.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; })).mockResolvedValue({ authenticated: false });
  await render(path);
  await act(async () => navigate("/console/login"));
  await act(async () => finish({ authenticated: true }));
  expect(element.textContent).toBe("console sign in");
  await act(async () => navigate(path));
  expect(element.textContent).toBe(audience === "customer" ? "Customer sign in" : "Provider sign in");
  expect(cookie.session).toHaveBeenCalledTimes(2);
});

it.each([
  ["customer", "resolve"], ["customer", "reject"],
  ["provider", "resolve"], ["provider", "reject"]
] as const)("does not let an abandoned %s session %s overwrite the next visit", async (audience, completion) => {
  clearAuth(); selectHost("customer");
  const cookie = audience === "customer" ? customer : provider;
  const path = audience === "customer" ? "/app/login" : "/provider/login";
  let finish!: (value: { authenticated: boolean }) => void, fail!: (reason: Error) => void;
  cookie.session.mockReturnValueOnce(new Promise((resolve, reject) => { finish = resolve; fail = reject; }));
  await render(path);
  await act(async () => navigate("/console/login"));
  await act(async () => navigate(path));
  expect(element.textContent).toBe(audience === "customer" ? "Customer workspace" : "Provider workspace");
  await act(async () => { if (completion === "resolve") finish({ authenticated: false }); else fail(new Error("Old session unavailable")); });
  expect(element.textContent).toBe(audience === "customer" ? "Customer workspace" : "Provider workspace");
  expect(cookie.session).toHaveBeenCalledTimes(2);
});
