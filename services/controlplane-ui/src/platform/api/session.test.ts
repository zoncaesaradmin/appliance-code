import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { captureAuthSession, clearAuth, loadAuth, saveAuth, setAuthPersist } from "../../auth";
import { RemoteControlPlaneClient } from "../../client";
import { resetDomStorage } from "../../test/domStorage";
import { createOperatorClient } from "../../workspaces/operator/api";
import { requestWithSession } from "./session";
import type { LoginResponse } from "../../types";

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((done) => { resolve = done; });
  return { promise, resolve };
}
const tokens = (name: string): LoginResponse => ({ accessToken: `${name}-access`, refreshToken: `${name}-refresh`, accessExpiresAt: "" });
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status });
const broad = new RemoteControlPlaneClient("");
const scoped = createOperatorClient();

beforeEach(() => { resetDomStorage(); saveAuth(tokens("A")); });
afterEach(() => vi.unstubAllGlobals());

describe("session generation across the broad and scoped clients", () => {
  it.each([
    { name: "broad", run: () => broad.createOperatorUser({ username: "new-user", password: "test-password" }) },
    { name: "scoped", run: () => scoped.updateOfferingCatalog([{ slug: "sample", provider_type: "external", enabled: true, version: 0 }]) }
  ])("never replays an old $name mutation as a new identity after a late 401", async ({ run }) => {
    const response = deferred<Response>();
    const fetchMock = vi.fn().mockReturnValue(response.promise);
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(run()).rejects.toMatchObject({ status: 401, message: expect.stringContaining("session changed") });
    clearAuth(); saveAuth(tokens("B"));
    response.resolve(json({}, 401));
    await result;
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(loadAuth()).toEqual(tokens("B"));
  });

  it.each([
    { name: "broad", run: () => broad.getSession() },
    { name: "scoped", run: () => scoped.listOperatorProviders() },
    { name: "explicit refresh", run: () => broad.refresh() }
  ])("discards a late $name refresh response after login replaces the stored session", async ({ run }) => {
    const response = deferred<Response>(), started = deferred<void>();
    const fetchMock = vi.fn().mockImplementation((url: string) => {
      if (url.endsWith("/auth/refresh")) { started.resolve(); return response.promise; }
      return Promise.resolve(json({}, 401));
    });
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(run()).rejects.toMatchObject({ status: 401 });
    await started.promise;
    saveAuth(tokens("B"));
    response.resolve(json(tokens("A-rotated")));
    await result;
    expect(loadAuth()).toEqual(tokens("B"));
    expect(fetchMock).toHaveBeenCalledTimes(fetchMock.mock.calls[0][0].endsWith("/auth/refresh") ? 1 : 2);
  });

  it("cannot restore a store-cleared session from a pending refresh", async () => {
    const response = deferred<Response>();
    const fetchMock = vi.fn().mockReturnValue(response.promise);
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(broad.refresh()).rejects.toMatchObject({ status: 401 });
    clearAuth();
    response.resolve(json(tokens("A-rotated")));
    await result;
    expect(loadAuth()).toBeNull();
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("invalidates pending work even when a new login stores identical token values", async () => {
    const response = deferred<Response>();
    const fetchMock = vi.fn().mockReturnValue(response.promise);
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(broad.refresh()).rejects.toMatchObject({ status: 401 });
    clearAuth(); saveAuth(tokens("A"));
    response.resolve(json(tokens("A-rotated")));
    await result;
    expect(loadAuth()).toEqual(tokens("A"));
  });

  it("invalidates pending refresh as soon as logout starts, before the server responds", async () => {
    const refresh = deferred<Response>(), logout = deferred<Response>();
    const fetchMock = vi.fn().mockImplementation((url: string) => url.endsWith("/logout") ? logout.promise : refresh.promise);
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(broad.refresh()).rejects.toMatchObject({ status: 401 });
    const signedOut = broad.logout();
    expect(loadAuth()).toBeNull();
    expect(fetchMock.mock.calls[1][1].headers.get("Authorization")).toBe("Bearer A-access");
    refresh.resolve(json(tokens("A-rotated")));
    await result;
    expect(loadAuth()).toBeNull();
    saveAuth(tokens("B"));
    logout.resolve(new Response(null, { status: 204 }));
    await signedOut;
    expect(loadAuth()).toEqual(tokens("B"));
  });

  it.each([
    { name: "console login", run: () => broad.login("B", "password") },
    { name: "operator login", run: () => broad.loginAsOperator("B", "password") },
    { name: "guest login", run: () => broad.loginAsGuest("Guest") }
  ])("invalidates old refresh when $name starts, before new credentials arrive", async ({ run }) => {
    const refresh = deferred<Response>(), login = deferred<Response>();
    vi.stubGlobal("fetch", vi.fn().mockImplementation((url: string) => url.endsWith("/refresh") ? refresh.promise : login.promise));
    const result = expect(broad.refresh()).rejects.toMatchObject({ status: 401 });
    const signedIn = run();
    refresh.resolve(json(tokens("A-rotated")));
    await result;
    expect(loadAuth()).toBeNull();
    login.resolve(json(tokens("B")));
    saveAuth(await signedIn);
    expect(loadAuth()).toEqual(tokens("B"));
  });

  it("detects a persisted session replacement made outside the auth-store helpers", async () => {
    setAuthPersist(true); saveAuth(tokens("A"));
    const response = deferred<Response>();
    vi.stubGlobal("fetch", vi.fn().mockReturnValue(response.promise));
    const result = expect(broad.refresh()).rejects.toMatchObject({ status: 401 });
    window.localStorage.setItem("appliance.controlplane-ui.auth", JSON.stringify(tokens("B")));
    response.resolve(json(tokens("A-rotated")));
    await result;
    expect(loadAuth()).toEqual(tokens("B"));
  });
});

describe("shared refresh and caller cancellation", () => {
  it("loads a binary operator advertisement image after refreshing the bearer session", async () => {
    const imagePath = "/api/v1/operator/advertisements/example/image";
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(json({}, 401))
      .mockResolvedValueOnce(json(tokens("A-rotated")))
      .mockResolvedValueOnce(new Response(new Uint8Array([1, 2, 3]), { headers: { "Content-Type": "image/jpeg" } }));
    vi.stubGlobal("fetch", fetchMock);
    const image = await scoped.advertisementImage("example", new AbortController().signal);
    expect(image.type).toBe("image/jpeg");
    expect(new Uint8Array(await image.arrayBuffer())).toEqual(new Uint8Array([1, 2, 3]));
    expect(fetchMock.mock.calls.map(([url]) => url)).toEqual([imagePath, "/api/v1/auth/refresh", imagePath]);
    expect(fetchMock.mock.calls[0][1].headers.get("Accept")).toBe("image/*");
    expect(fetchMock.mock.calls[2][1].headers.get("Authorization")).toBe("Bearer A-rotated-access");
  });

  it("shares one refresh for concurrent broad/scoped 401s and explicit refresh", async () => {
    const response = deferred<Response>(), started = deferred<void>();
    const fetchMock = vi.fn().mockImplementation((url: string, init: RequestInit) => {
      if (url.endsWith("/auth/refresh")) { started.resolve(); return response.promise; }
      if (new Headers(init.headers).get("Authorization") === "Bearer A-access") return Promise.resolve(json({}, 401));
      return Promise.resolve(json(url.endsWith("/providers") ? { providers: [] } : { username: "A" }));
    });
    vi.stubGlobal("fetch", fetchMock);
    const generation = captureAuthSession().generation;
    const session = broad.getSession(), providers = scoped.listOperatorProviders();
    await started.promise;
    const explicit = broad.refresh();
    response.resolve(json(tokens("A-rotated")));
    await expect(session).resolves.toMatchObject({ username: "A" });
    await expect(providers).resolves.toEqual([]);
    await expect(explicit).resolves.toEqual(tokens("A-rotated"));
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/refresh"))).toHaveLength(1);
    expect(loadAuth()).toEqual(tokens("A-rotated"));
    expect(captureAuthSession().generation).toBe(generation);
  });

  it("reuses the rotated token for a delayed same-session 401 instead of rotating again", async () => {
    const late = deferred<Response>();
    const fetchMock = vi.fn().mockImplementation((url: string, init: RequestInit) => {
      if (url.endsWith("/auth/refresh")) return Promise.resolve(json(tokens("A-rotated")));
      if (new Headers(init.headers).get("Authorization") === "Bearer A-access") return late.promise;
      return Promise.resolve(json({ providers: [] }));
    });
    vi.stubGlobal("fetch", fetchMock);
    const providers = scoped.listOperatorProviders();
    await broad.refresh();
    late.resolve(json({}, 401));
    await expect(providers).resolves.toEqual([]);
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/refresh"))).toHaveLength(1);
    expect(fetchMock.mock.calls[2][1].headers.get("Authorization")).toBe("Bearer A-rotated-access");
  });

  it("does not refresh or replay when cancelled before a delayed 401 arrives", async () => {
    const response = deferred<Response>(), controller = new AbortController();
    const fetchMock = vi.fn().mockReturnValue(response.promise);
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(requestWithSession("", "/api/v1/operator/providers", { signal: controller.signal })).rejects.toMatchObject({ name: "AbortError" });
    controller.abort(); response.resolve(json({}, 401));
    await result;
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(loadAuth()).toEqual(tokens("A"));
  });

  it("does not save or replay after the sole caller aborts, even if fetch ignores cancellation", async () => {
    const response = deferred<Response>(), started = deferred<void>(), controller = new AbortController();
    let refreshSignal: AbortSignal | undefined;
    const fetchMock = vi.fn().mockImplementation((url: string, init: RequestInit) => {
      if (url.endsWith("/auth/refresh")) { refreshSignal = init.signal!; started.resolve(); return response.promise; }
      return Promise.resolve(json({}, 401));
    });
    vi.stubGlobal("fetch", fetchMock);
    const result = expect(requestWithSession("", "/api/v1/operator/providers", { signal: controller.signal })).rejects.toMatchObject({ name: "AbortError" });
    await started.promise;
    controller.abort();
    await result;
    expect(refreshSignal?.aborted).toBe(true);
    response.resolve(json(tokens("A-rotated")));
    // Drain the late response's parsing/refresh continuations, despite ignored cancellation.
    await new Promise<void>((resolve) => setTimeout(resolve, 0));
    expect(loadAuth()).toEqual(tokens("A"));
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it("keeps shared refresh alive for a live caller while an aborted caller never replays", async () => {
    const response = deferred<Response>(), started = deferred<void>(), controller = new AbortController();
    let refreshSignal: AbortSignal | undefined;
    const fetchMock = vi.fn().mockImplementation((url: string, init: RequestInit) => {
      if (url.endsWith("/auth/refresh")) { refreshSignal = init.signal!; started.resolve(); return response.promise; }
      if (new Headers(init.headers).get("Authorization") === "Bearer A-access") return Promise.resolve(json({}, 401));
      return Promise.resolve(json({ username: "A" }));
    });
    vi.stubGlobal("fetch", fetchMock);
    const cancelled = expect(requestWithSession("", "/api/v1/operator/providers", { signal: controller.signal })).rejects.toMatchObject({ name: "AbortError" });
    await started.promise;
    const live = broad.refresh();
    controller.abort();
    await cancelled;
    expect(refreshSignal?.aborted).toBe(false);
    response.resolve(json(tokens("A-rotated")));
    await expect(live).resolves.toEqual(tokens("A-rotated"));
    expect(loadAuth()).toEqual(tokens("A-rotated"));
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/providers"))).toHaveLength(1);
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/refresh"))).toHaveLength(1);
  });

  it("replays a protected request at most once when refresh succeeds but authorization still fails", async () => {
    const fetchMock = vi.fn().mockImplementation((url: string) => Promise.resolve(url.endsWith("/auth/refresh") ? json(tokens("A-rotated")) : json({}, 401)));
    vi.stubGlobal("fetch", fetchMock);
    await expect(scoped.listOperatorProviders()).rejects.toMatchObject({ status: 401 });
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/refresh"))).toHaveLength(1);
  });
});
