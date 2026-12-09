import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { App } from "../../app/App";
import { clearAuth } from "../../auth";
import { resetDomStorage } from "../../test/domStorage";
import { resetViewSyncForTests } from "../../lib/viewSync";

const api = vi.hoisted(() => ({ getSetupStatus: vi.fn(), getCapabilities: vi.fn() }));
vi.mock("../../lib/api", () => ({ client: api }));
// Keep App's real logout handlers and both real cookie adapters. Only the
// presentation shells are replaced so the test can invoke their logout prop.
vi.mock("../../app/ApplicationShell", () => ({ ApplicationShell: (props: { onLogout: () => Promise<void> }) => <button onClick={() => void props.onLogout()}>Customer sign out</button> }));
vi.mock("../../app/ProviderShell", () => ({ ProviderShell: (props: { onLogout: () => Promise<void> }) => <button onClick={() => void props.onLogout()}>Provider sign out</button> }));
vi.mock("../../app/ApplicationLoginPage", () => ({ ApplicationLoginPage: () => <p>Customer sign in</p> }));
vi.mock("../../app/ProviderLoginPage", () => ({ ProviderLoginPage: () => <p>Provider sign in</p> }));
vi.mock("../../app/OperatorShell", () => ({ OperatorShell: () => null }));
vi.mock("../../shell/Shell", () => ({ Shell: () => null }));

let element: HTMLDivElement, root: Root;
beforeEach(() => {
  vi.resetAllMocks(); resetDomStorage(); resetViewSyncForTests(); clearAuth();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  api.getSetupStatus.mockResolvedValue({ initialized: true });
  api.getCapabilities.mockResolvedValue({ profile: "core", capabilities: [] });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
});
afterEach(() => { act(() => root.unmount()); element.remove(); clearAuth(); vi.unstubAllGlobals(); });

it.each([
  ["Customer", "/app", "/api/app/v1/auth"],
  ["Provider", "/provider", "/api/provider/v1/auth"]
] as const)("sends the real App %s logout after another document releases its audience lock", async (label, path, base) => {
  let serverCookieValid = true;
  const fetch = vi.fn(async (target: string) => {
    if (target === `${base}/logout`) {
      serverCookieValid = false;
      return new Response("{}");
    }
    expect(target).toBe(`${base}/session`);
    return new Response(JSON.stringify({ authenticated: serverCookieValid }));
  });
  vi.stubGlobal("fetch", fetch);
  window.history.replaceState({}, "", path);
  await act(async () => root.render(<App />));
  expect(element.textContent).toBe(`${label} sign out`);

  let release!: () => void;
  const heldByAnotherDocument = new Promise<void>((resolve) => { release = resolve; });
  const request = vi.fn(async (_name, options, callback) => {
    if (options.ifAvailable) return callback(null);
    await heldByAnotherDocument;
    return callback({});
  });
  vi.stubGlobal("navigator", { locks: { request } });
  await act(async () => element.querySelector("button")!.click());
  expect(element.textContent).toBe(`${label} sign in`);
  expect(serverCookieValid).toBe(true);
  expect(fetch.mock.calls.filter(([target]) => target === `${base}/logout`)).toHaveLength(0);
  await act(async () => release());
  expect(fetch.mock.calls.filter(([target]) => target === `${base}/logout`)).toHaveLength(1);
  expect(serverCookieValid).toBe(false);
  expect(element.textContent).toBe(`${label} sign in`);
});
