import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { providerAuth, ProviderAuthError } from "../../lib/providerAuth";
import { applicationAuth, ApplicationAuthError } from "../../lib/applicationAuth";
import { saveAuth, clearAuth } from "../../auth";
import { resetResourceSession } from "../resourceSession";

import { resetDomStorage } from "../../test/domStorage";

const fetchMock = vi.fn();
beforeEach(() => {
  resetDomStorage();
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
  saveAuth({ accessToken: "console-secret", refreshToken: "console-refresh", accessExpiresAt: "" });
});
afterEach(() => { clearAuth(); vi.unstubAllGlobals(); });

it.each([
  ["provider", providerAuth, "/api/provider/v1/auth"],
  ["customer", applicationAuth, "/api/app/v1/auth"]
] as const)("keeps %s cookies, endpoints, Origin and reset timing separate", async (audience, auth, base) => {
  const resets: string[] = [];
  const listener = (event: Event) => resets.push((event as CustomEvent<string>).detail);
  window.addEventListener("zon-resource-session", listener);
  try {
    fetchMock.mockImplementation(async () => new Response("{}"));
    await auth.session();
    await auth.challenge("+919876543210");
    expect(resets).toEqual([]);
    await auth.verify("challenge", "123456");
    expect(resets).toEqual([audience]);
    let finish!: (value: Response) => void;
    fetchMock.mockReturnValueOnce(new Promise<Response>((resolve) => { finish = resolve; }));
    const logout = auth.logout();
    expect(resets).toEqual([audience, audience]);
    finish(new Response("{}"));
    await logout;
    expect(resets).toEqual([audience, audience]);
    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/session`, `${base}/otp/challenges`, `${base}/otp/verify`, `${base}/logout`]);
    for (const [, options] of fetchMock.mock.calls) {
      expect(options.credentials).toBe("include");
      expect(new Headers(options.headers).has("Authorization")).toBe(false);
    }
    expect(new Headers(fetchMock.mock.calls[1][1].headers).get("Origin")).toBe(window.location.origin);
    expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ phone: "+919876543210" });
    expect(JSON.parse(fetchMock.mock.calls[2][1].body)).toEqual({ challenge_id: "challenge", code: "123456" });
  } finally {
    window.removeEventListener("zon-resource-session", listener);
  }
});

it("retains different audience copy policies for the same Problem detail", async () => {
  fetchMock.mockImplementation(async () => new Response(JSON.stringify({ detail: "Memberships are unavailable.", code: "unavailable" }), { status: 503 }));
  await expect(applicationAuth.session()).rejects.toMatchObject({ message: "Memberships are unavailable.", code: "unavailable" });
  await expect(providerAuth.session()).rejects.toMatchObject({ message: "Sign-in is unavailable.", code: "unavailable" });
});

it.each([[providerAuth, ProviderAuthError], [applicationAuth, ApplicationAuthError]] as const)("does not retry or reset identity after a failed verify", async (auth, ErrorType) => {
  const reset = vi.fn();
  window.addEventListener("zon-resource-session", reset);
  try {
    fetchMock.mockRejectedValueOnce(new TypeError("offline"));
    await expect(auth.verify("challenge", "123456")).rejects.toBeInstanceOf(ErrorType);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(reset).not.toHaveBeenCalled();
    fetchMock.mockResolvedValueOnce(new Response("{}"));
    await auth.session();
    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(reset).not.toHaveBeenCalled();
  } finally { window.removeEventListener("zon-resource-session", reset); }
});

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: Error) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

const audiences = [
  ["customer", applicationAuth, "/api/app/v1/auth"],
  ["provider", providerAuth, "/api/provider/v1/auth"]
] as const;

it.each(audiences)("orders %s logout headers before a new verify and its completion", async (audience, auth, base) => {
  const response = deferred<Response>();
  // Model the browser applying Set-Cookie before fetch resolves. Returning only
  // after the old response prevents its expiry header deleting the new cookie.
  let browserCookie = "old";
  fetchMock.mockImplementation((path: string) => path.endsWith("/logout")
    ? response.promise.then((result) => { browserCookie = ""; return result; })
    : Promise.resolve().then(() => { browserCookie = "new"; return new Response("{}"); }));
  const resets: string[] = [];
  const listener = (event: Event) => resets.push((event as CustomEvent<string>).detail);
  window.addEventListener("zon-resource-session", listener);
  try {
    const logout = auth.logout();
    const verify = auth.verify("new-challenge", "123456");
    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/logout`]);
    expect(resets).toEqual([audience]);
    response.resolve(new Response("{}"));
    await Promise.all([logout, verify]);
    expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/logout`, `${base}/otp/verify`]);
    expect(browserCookie).toBe("new");
    expect(resets).toEqual([audience, audience]);
  } finally { window.removeEventListener("zon-resource-session", listener); }
});

it.each(audiences)("waits for %s logout before reading the cookie session", async (_audience, auth, base) => {
  const response = deferred<Response>();
  fetchMock.mockReturnValueOnce(response.promise).mockResolvedValue(new Response('{"authenticated":false}'));
  const logout = auth.logout();
  const session = auth.session();
  expect(fetchMock).toHaveBeenCalledTimes(1);
  response.resolve(new Response("{}"));
  await logout;
  await expect(session).resolves.toEqual({ authenticated: false });
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/logout`, `${base}/session`]);
});

it.each(audiences)("rejects queued %s credentials after a scope reset without sending them", async (audience, auth) => {
  const response = deferred<Response>();
  fetchMock.mockReturnValueOnce(response.promise);
  const logout = auth.logout();
  const verify = auth.verify("old-challenge", "123456");
  const outcomes = Promise.allSettled([logout, verify]);
  resetResourceSession(audience);
  response.resolve(new Response("{}"));
  const results = await outcomes;
  expect(results).toEqual([
    { status: "rejected", reason: expect.objectContaining({ code: "session_changed" }) },
    { status: "rejected", reason: expect.objectContaining({ code: "session_changed" }) }
  ]);
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

it.each(audiences)("drops a superseded %s verify callback then logs out its resulting cookie", async (_audience, auth, base) => {
  const response = deferred<Response>();
  let browserCookie = "old";
  fetchMock.mockImplementation((path: string) => path.endsWith("/otp/verify")
    ? response.promise.then((result) => { browserCookie = "verified"; return result; })
    : Promise.resolve().then(() => { browserCookie = ""; return new Response("{}"); }));
  const authenticated = vi.fn();
  const verify = auth.verify("old-challenge", "123456").then(authenticated);
  const logout = auth.logout();
  const outcomes = Promise.allSettled([verify, logout]);
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/otp/verify`]);
  response.resolve(new Response("{}"));
  const results = await outcomes;
  expect(results[0]).toMatchObject({ status: "rejected", reason: { code: "session_changed" } });
  expect(results[1]).toMatchObject({ status: "fulfilled" });
  expect(authenticated).not.toHaveBeenCalled();
  expect(browserCookie).toBe("");
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/otp/verify`, `${base}/logout`]);
});

it.each(audiences)("does not block %s on the other audience's cookie operation", async (_audience, auth) => {
  const other = auth === applicationAuth ? providerAuth : applicationAuth;
  const response = deferred<Response>();
  fetchMock.mockReturnValueOnce(response.promise).mockResolvedValue(new Response("{}"));
  const logout = other.logout();
  await auth.verify("challenge", "123456");
  expect(fetchMock).toHaveBeenCalledTimes(2);
  response.resolve(new Response("{}"));
  await logout;
});

it.each(audiences)("releases %s ordering after logout failure without replaying the logout", async (_audience, auth, base) => {
  const response = deferred<Response>();
  fetchMock.mockReturnValueOnce(response.promise).mockResolvedValue(new Response("{}"));
  const logout = auth.logout();
  const failed = expect(logout).rejects.toMatchObject({ status: 0 });
  const verify = auth.verify("new-challenge", "123456");
  response.reject(new TypeError("offline"));
  await failed;
  await verify;
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/logout`, `${base}/otp/verify`]);
});

it.each(audiences)("ignores a late %s session failure after expiration", async (audience, auth) => {
  const response = deferred<Response>();
  fetchMock.mockReturnValueOnce(response.promise);
  const session = auth.session();
  const changed = expect(session).rejects.toMatchObject({ code: "session_changed" });
  window.dispatchEvent(new CustomEvent("zon-resource-expired", { detail: audience }));
  response.reject(new TypeError("old network failure"));
  await changed;
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

it.each(audiences)("holds the %s browser lock until the response settles", async (audience, auth) => {
  const response = deferred<Response>();
  const released = vi.fn();
  const request = vi.fn(async (_name, options, callback) => {
    expect(options).toEqual({ ifAvailable: false });
    try { return await callback({}); } finally { released(); }
  });
  vi.stubGlobal("navigator", { locks: { request } });
  fetchMock.mockReturnValueOnce(response.promise);
  const logout = auth.logout();
  expect(request).toHaveBeenCalledWith(`zon-cookie-session:${audience}`, expect.anything(), expect.any(Function));
  expect(released).not.toHaveBeenCalled();
  response.resolve(new Response("{}"));
  await logout;
  expect(released).toHaveBeenCalledTimes(1);
});

it.each(audiences)("rejects a busy %s browser lock without sending or queuing credentials", async (_audience, auth) => {
  const request = vi.fn(async (_name, _options, callback) => callback(null));
  vi.stubGlobal("navigator", { locks: { request } });
  await expect(auth.verify("challenge", "123456")).rejects.toMatchObject({ status: 409, code: "session_busy" });
  await expect(auth.session()).rejects.toMatchObject({ status: 409, code: "session_busy" });
  expect(request.mock.calls.every(([, options]) => options.ifAvailable === true)).toBe(true);
  expect(fetchMock).not.toHaveBeenCalled();
});

it.each(audiences)("fences the original %s scope while logout waits for another document", async (audience, auth) => {
  const released = deferred<void>();
  const request = vi.fn(async (_name, options, callback) => {
    expect(options.ifAvailable).toBe(false);
    await released.promise;
    return callback({});
  });
  vi.stubGlobal("navigator", { locks: { request } });
  const logout = auth.logout();
  const stale = expect(logout).rejects.toMatchObject({ code: "session_changed" });
  resetResourceSession(audience);
  released.resolve();
  await stale;
  expect(request).toHaveBeenCalledTimes(1);
  expect(fetchMock).not.toHaveBeenCalled();
});

it.each(audiences)("orders a new %s verify after a contended browser-lock logout without replay", async (_audience, auth, base) => {
  const released = deferred<void>();
  const request = vi.fn(async (_name, options, callback) => {
    if (!options.ifAvailable) await released.promise;
    return callback({});
  });
  vi.stubGlobal("navigator", { locks: { request } });
  fetchMock.mockImplementation(async () => new Response("{}"));
  const logout = auth.logout();
  const verify = auth.verify("new-challenge", "123456");
  expect(fetchMock).not.toHaveBeenCalled();
  released.resolve();
  await logout;
  await verify;
  expect(request.mock.calls.map(([, options]) => options.ifAvailable)).toEqual([false, true]);
  expect(fetchMock.mock.calls.map(([path]) => path)).toEqual([`${base}/logout`, `${base}/otp/verify`]);
});

it.each(audiences)("does not run a second queued %s verify after the first replaces the scope", async (_audience, auth) => {
  const response = deferred<Response>();
  fetchMock.mockReturnValueOnce(response.promise);
  const first = auth.verify("first-challenge", "123456");
  const second = auth.verify("obsolete-challenge", "123456");
  const outcomes = Promise.allSettled([first, second]);
  response.resolve(new Response("{}"));
  const results = await outcomes;
  expect(results[0]).toMatchObject({ status: "fulfilled" });
  expect(results[1]).toMatchObject({ status: "rejected", reason: { code: "session_changed" } });
  expect(fetchMock).toHaveBeenCalledTimes(1);
});

it.each(audiences)("uses safe %s copy if a successful response has malformed JSON", async (_audience, auth) => {
  fetchMock.mockResolvedValueOnce(new Response("not JSON"));
  await expect(auth.session()).rejects.toMatchObject({ status: 200, message: "Sign-in is unavailable." });
});
