import { captureAuthSession, isAuthSessionCurrent, saveRefreshedAuth } from "../../auth";
import type { LoginResponse } from "../../types";
import { ApiError, requestBlob, requestJSON, type RequestOptions } from "./transport";

type AuthSession = ReturnType<typeof captureAuthSession>;
type RefreshFlight = {
  generation: number;
  controller: AbortController;
  consumers: number;
  promise: Promise<LoginResponse>;
};
const refreshes = new Map<string, RefreshFlight>();

function assertSession(session: AuthSession, signal?: AbortSignal) {
  signal?.throwIfAborted();
  if (!isAuthSessionCurrent(session.generation)) throw new ApiError(401, "The sign-in session changed. Please try again.");
}

/** Both explicit refresh and 401 recovery share this session-scoped rotation. */
export async function refreshSession(baseURL: string, signal?: AbortSignal, session = captureAuthSession()): Promise<LoginResponse> {
  assertSession(session, signal);
  const current = captureAuthSession().tokens;
  if (!current?.refreshToken) return Promise.reject(new ApiError(401, "Refresh token is not available"));
  // A concurrent request already rotated the token after this request was sent.
  if (current.accessToken !== session.tokens?.accessToken || current.refreshToken !== session.tokens?.refreshToken) return Promise.resolve(current);
  const key = baseURL.replace(/\/$/, "");
  let flight = refreshes.get(key);
  if (!flight || flight.generation !== session.generation || flight.controller.signal.aborted) {
    const controller = new AbortController();
    const created: RefreshFlight = {
      generation: session.generation, controller, consumers: 0,
      promise: requestJSON<LoginResponse>(key, "/api/v1/auth/refresh", {
        method: "POST", body: { refreshToken: current.refreshToken }, signal: controller.signal
      })
    };
    created.promise = created.promise.then((tokens) => {
      assertSession(session, controller.signal);
      if (!saveRefreshedAuth(session.generation, tokens)) throw new ApiError(401, "The sign-in session changed. Please try again.");
      return tokens;
    }).finally(() => { if (refreshes.get(key) === created) refreshes.delete(key); });
    refreshes.set(key, created);
    flight = created;
  }
  const shared = flight;
  shared.consumers += 1;
  return new Promise<LoginResponse>((resolve, reject) => {
    function cleanup() {
      signal?.removeEventListener("abort", onAbort);
      shared.consumers -= 1;
      if (!shared.consumers) shared.controller.abort();
    }
    function onAbort() { cleanup(); reject(signal!.reason); }
    signal?.addEventListener("abort", onAbort, { once: true });
    shared.promise.then((tokens) => {
      if (signal?.aborted) return;
      cleanup();
      try { assertSession(session, signal); resolve(tokens); } catch (error) { reject(error); }
    }, (error) => {
      if (signal?.aborted) return;
      cleanup(); reject(error);
    });
  });
}

/** Appliance/operator bearer audience. Provider clients never import this adapter. */
export async function requestWithSession<T>(baseURL: string, path: string, options: RequestOptions = {}, retryAuth = true,
  request = requestJSON<T>): Promise<T> {
  const session = captureAuthSession();
  assertSession(session, options.signal);
  try {
    const result = await request(baseURL, path, { ...options, accessToken: session.tokens?.accessToken });
    assertSession(session, options.signal);
    return result;
  } catch (error) {
    assertSession(session, options.signal);
    if (!(error instanceof ApiError) || error.status !== 401 || !retryAuth || !session.tokens?.refreshToken) throw error;
    const tokens = await refreshSession(baseURL, options.signal, session);
    assertSession(session, options.signal);
    const result = await request(baseURL, path, { ...options, accessToken: tokens.accessToken });
    assertSession(session, options.signal);
    return result;
  }
}

export function requestBlobWithSession(baseURL: string, path: string, options: RequestOptions): Promise<Blob> {
  return requestWithSession(baseURL, path, options, true, requestBlob);
}
