import { ApiError } from "./transport";

type CookieError = new (status: number, message: string, code?: string, requestId?: string) => Error;

/** Shared cookie mechanics; each audience owns its endpoints, copy and resets. */
export function createCookieRequest(ErrorType: CookieError, messages: ReadonlySet<string>) {
  return async function request<T>(path: string, fallback: string, init: RequestInit = {}): Promise<T> {
    const headers = new Headers(init.headers);
    headers.set("Accept", "application/json");
    if (init.body) headers.set("Content-Type", "application/json");
    let response: Response;
    try {
      response = await fetch(path, { ...init, headers, credentials: "include" });
    } catch {
      throw new ErrorType(0, fallback);
    }
    if (!response.ok) {
      let error: ApiError | undefined;
      try {
        error = await ApiError.fromResponse(response);
      } catch {
        // Unreadable responses retain the audience's safe fallback.
      }
      const detail = error?.detail.trim() || "";
      throw new ErrorType(response.status, messages.has(detail) ? detail : fallback, error?.code,
        error?.requestId || response.headers.get("X-Request-ID") || undefined);
    }
    try {
      return (await response.json()) as T;
    } catch {
      throw new ErrorType(response.status, fallback);
    }
  };
}
