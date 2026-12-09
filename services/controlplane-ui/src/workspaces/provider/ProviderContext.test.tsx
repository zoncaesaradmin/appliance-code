import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderContextBoundary, useProviderContext } from "./ProviderContext";
import { resetDomStorage } from "../../test/domStorage";
import { ResourceBoundary } from "../../platform/ResourceBoundary";

const providers = [
  { id: "one", name: "First provider", active: true },
  { id: "two", name: "Second provider", active: true }
];
const context = { user_id: "staff", providers };
const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status });
let element: HTMLDivElement;
let root: Root;

function Workspace() {
  const { provider, role, canManage } = useProviderContext();
  return <article><h1>{provider?.name}</h1><p>{role}</p><button disabled={!canManage}>Manage provider</button></article>;
}
async function render() {
  await act(async () => root.render(<ProviderContextBoundary><Workspace /></ProviderContextBoundary>));
}
async function choose(id: string) {
  await act(async () => {
    const select = element.querySelector("select")!;
    select.value = id;
    select.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

beforeEach(() => {
  resetDomStorage();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
});
afterEach(() => { act(() => root.unmount()); element.remove(); vi.unstubAllGlobals(); });

it("requires an explicit provider and obtains its role from the scoped backend context", async () => {
  const fetchMock = vi.fn().mockImplementation((url: string) => {
    const id = new URL(url, "https://local.example").searchParams.get("provider_id");
    return Promise.resolve(json(id ? { ...context, selected_provider_id: id, role: id === "one" ? "provider-admin" : "provider-viewer" } : context));
  });
  vi.stubGlobal("fetch", fetchMock);
  await render();
  expect(element.querySelector("article")).toBeNull();
  expect(element.querySelector("select")?.value).toBe("");
  expect(fetchMock).toHaveBeenCalledTimes(1);
  await choose("two");
  expect(fetchMock.mock.calls[1][0]).toBe("/api/provider/v1/provider/me?provider_id=two");
  expect(element.querySelector("h1")?.textContent).toBe("Second provider");
  expect(element.querySelector("article")?.textContent).toContain("provider-viewer");
  expect(element.querySelector("button")?.disabled).toBe(true);
  await choose("one");
  expect(element.querySelector("h1")?.textContent).toBe("First provider");
  expect(element.querySelector("button")?.disabled).toBe(false);
});

it("lets an invalid server selection recover by explicitly selecting a known provider", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json({ ...context, selected_provider_id: "missing", role: "provider-admin" }))
    .mockResolvedValueOnce(json({ ...context, selected_provider_id: "two", role: "provider-operator" }));
  vi.stubGlobal("fetch", fetchMock);
  await render();
  expect(element.querySelector("article")).toBeNull();
  expect(element.querySelector("select")?.value).toBe("");
  await choose("two");
  expect(element.querySelector("h1")?.textContent).toBe("Second provider");
  expect(element.querySelector("button")?.disabled).toBe(true);
});

it("can reload an invalid selection even when there are no provider choices", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json({ user_id: "staff", providers: [], selected_provider_id: "missing", role: "provider-admin" }))
    .mockResolvedValueOnce(json({ ...context, providers: [providers[0]], selected_provider_id: "one", role: "provider-viewer" }));
  vi.stubGlobal("fetch", fetchMock);
  await render();
  expect(element.querySelector("article")).toBeNull();
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Reload providers")!.click());
  expect(fetchMock.mock.calls[1][0]).toBe("/api/provider/v1/provider/me");
  expect(element.querySelector("h1")?.textContent).toBe("First provider");
  expect(element.querySelector("button")?.disabled).toBe(true);
});

it("can discard a forbidden selection and reload the current provider memberships", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json(context))
    .mockResolvedValueOnce(json({ error: "provider access forbidden" }, 403))
    .mockResolvedValueOnce(json({ ...context, providers: [providers[0]], selected_provider_id: "one", role: "provider-viewer" }));
  vi.stubGlobal("fetch", fetchMock);
  await render(); await choose("two");
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent === "Reload providers")!.click());
  expect(fetchMock.mock.calls[2][0]).toBe("/api/provider/v1/provider/me");
  expect(element.querySelector("select")).toBeNull();
  expect(element.querySelector("h1")?.textContent).toBe("First provider");
  expect(element.querySelector("button")?.disabled).toBe(true);
});

it("keeps provider selection available after a scoped read fails and allows another selection", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json(context))
    .mockResolvedValueOnce(json({ error: "provider access forbidden" }, 403))
    .mockResolvedValueOnce(json({ ...context, selected_provider_id: "one", role: "provider-admin" }));
  vi.stubGlobal("fetch", fetchMock);
  await render();
  await choose("two");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("provider access forbidden");
  expect(element.querySelector("article")).toBeNull();
  expect(element.querySelector("select")).not.toBeNull();
  await choose("one");
  expect(element.querySelector("h1")?.textContent).toBe("First provider");
  expect(element.querySelector("button")?.disabled).toBe(false);
});

it("rejects a mismatched scoped response without applying its role to the selected provider", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json(context))
    .mockResolvedValueOnce(json({ ...context, selected_provider_id: "one", role: "provider-admin" }));
  vi.stubGlobal("fetch", fetchMock);
  await render(); await choose("two");
  expect(element.querySelector("article")).toBeNull();
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("incomplete");
  expect(element.querySelector("select")?.value).toBe("two");
});

it("hides the prior workspace during selection and ignores late roles from an abandoned selection", async () => {
  let finish!: (value: Response) => void;
  const fetchMock = vi.fn().mockResolvedValueOnce(json({ ...context, selected_provider_id: "one", role: "provider-admin" }))
    .mockImplementationOnce(() => new Promise<Response>((resolve) => { finish = resolve; }))
    .mockResolvedValueOnce(json({ ...context, selected_provider_id: "one", role: "provider-viewer" }));
  vi.stubGlobal("fetch", fetchMock);
  await render();
  expect(element.querySelector("button")?.disabled).toBe(false);
  await choose("two");
  expect(element.querySelector("article")).toBeNull();
  expect(element.querySelector('[role="status"]')?.textContent).toContain("Loading provider context");
  const signal = fetchMock.mock.calls[1][1].signal;
  await choose("one");
  expect(signal.aborted).toBe(true);
  await act(async () => finish(json({ ...context, selected_provider_id: "two", role: "provider-admin" })));
  expect(element.querySelector("h1")?.textContent).toBe("First provider");
  expect(element.querySelector("button")?.disabled).toBe(true);
});

it("does not persist a selected provider across authenticated shell mounts", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json(context))
    .mockResolvedValueOnce(json({ ...context, selected_provider_id: "two", role: "provider-admin" }))
    .mockResolvedValueOnce(json(context));
  vi.stubGlobal("fetch", fetchMock);
  await render(); await choose("two");
  act(() => root.unmount()); root = createRoot(element);
  await render();
  expect(fetchMock.mock.calls[2][0]).toBe("/api/provider/v1/provider/me");
  expect(element.querySelector("article")).toBeNull();
  expect(element.querySelector("select")?.value).toBe("");
  expect(window.localStorage.length).toBe(0);
  expect(window.sessionStorage.length).toBe(0);
});

it("does not revive an old profile from another cached selection after a save", async () => {
  let renamed = false;
  const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(json({ ...context, providers: providers.map((item) => item.id === "one" && renamed ? { ...item, name: "Renamed provider" } : item), selected_provider_id: "one", role: "provider-admin" })));
  vi.stubGlobal("fetch", fetchMock);
  function Profile() {
    const { provider, updateProfile } = useProviderContext();
    return <article><h1>{provider?.name}</h1><button onClick={() => { renamed = true; updateProfile({ ...provider!, name: "Renamed provider" }); }}>Rename</button></article>;
  }
  await act(async () => root.render(<ResourceBoundary><ProviderContextBoundary><Profile /></ProviderContextBoundary></ResourceBoundary>));
  await choose("one"); await choose("");
  expect(fetchMock).toHaveBeenCalledTimes(2);
  await act(async () => element.querySelector("button")!.click());
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(element.querySelector("h1")?.textContent).toBe("Renamed provider");
  await choose("one");
  expect(fetchMock).toHaveBeenCalledTimes(3);
  expect(element.querySelector("h1")?.textContent).toBe("Renamed provider");
});
