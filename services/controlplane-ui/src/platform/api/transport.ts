import { randomUUID } from "../../lib/randomUUID";

const catalogProblemCopy = new Map([
  ["invalid offering input", "Check the product or service details and try again."],
  ["offering access forbidden", "You don’t have access to this item."],
  ["offering unavailable", "This item is unavailable right now."],
  ["offering catalog entry is disabled", "This item is disabled in the catalog."],
  ["offering not found", "This item could not be found."],
  ["provider offering not found", "This item is unavailable for the selected provider."],
  ["provider offering route not found", "This provider page is unavailable."],
  ["offering access route not found", "This access page is unavailable."],
  ["offering menu is unavailable", "This menu is unavailable."],
  ["offerings are required", "Select at least one product or service."],
  ["each offering enabled state and version are required", "Reload the catalog and try again."]
]);

export class ApiError extends Error {
  constructor(public status: number, public detail: string, public code?: string, public requestId?: string) {
    super(catalogProblemCopy.get(detail.trim().toLowerCase()) ?? detail);
    this.name = "ApiError";
  }

  static async fromResponse(response: Response): Promise<ApiError> {
    let detail = response.statusText || "Request failed";
    let code: string | undefined;
    let requestId = response.headers.get("X-Request-ID") || undefined;
    const text = await response.text();
    if (text.trim()) {
      try {
        const body = JSON.parse(text) as Record<string, unknown> | null;
        if (body && typeof body.code === "string") code = body.code;
        if (body && typeof body.requestId === "string" && body.requestId.trim()) requestId = body.requestId;
        const value = body && [body.detail, body.title, body.message, body.error].find((entry) => typeof entry === "string" && entry.trim());
        if (typeof value === "string") detail = value;
      } catch {
        detail = text;
      }
    }
    return new ApiError(response.status, detail, code, requestId);
  }
}

export type RequestOptions = {
  method?: string;
  body?: unknown;
  rawBody?: BodyInit;
  contentType?: string;
  credentials?: RequestCredentials;
  signal?: AbortSignal;
  accessToken?: string;
  idempotencyKey?: string;
};

/** Audience adapters supply credentials; this transport never reads session storage. */
async function requestResponse(baseURL: string, path: string, options: RequestOptions, accept = "application/json"): Promise<Response> {
  const headers = new Headers({ Accept: accept, "X-Request-ID": randomUUID() });
  if (options.rawBody !== undefined) headers.set("Content-Type", options.contentType || "application/yaml");
  else if (options.body !== undefined) headers.set("Content-Type", "application/json");
  if (options.idempotencyKey) headers.set("Idempotency-Key", options.idempotencyKey);
  if (options.accessToken) headers.set("Authorization", `Bearer ${options.accessToken}`);
  const timeout = typeof AbortSignal.timeout === "function" ? AbortSignal.timeout(120_000) : undefined;
  const signal = options.signal && timeout && typeof AbortSignal.any === "function"
    ? AbortSignal.any([options.signal, timeout]) : options.signal || timeout;
  let response: Response;
  try {
    response = await fetch(`${baseURL.replace(/\/$/, "")}${path}`, {
      method: options.method || "GET", headers, credentials: options.credentials, signal,
      body: options.rawBody !== undefined ? options.rawBody : options.body === undefined ? undefined : JSON.stringify(options.body)
    });
  } catch (error) {
    if (options.signal?.aborted) throw error;
    if (error instanceof DOMException && error.name === "TimeoutError") {
      throw new ApiError(0, "The appliance took too long to respond. Please try again.");
    }
    const message = error instanceof Error ? error.message : String(error);
    if (/networkerror|failed to fetch|load failed|aborted/i.test(message)) {
      throw new ApiError(0, "Could not reach the appliance API. Check network connectivity and that the control plane is healthy, then try again.");
    }
    throw error instanceof Error ? error : new Error(message);
  }
  if (!response.ok) throw await ApiError.fromResponse(response);
  return response;
}

export async function requestJSON<T>(baseURL: string, path: string, options: RequestOptions = {}): Promise<T> {
  const response = await requestResponse(baseURL, path, options);
  const text = await response.text();
  return text.trim() ? JSON.parse(text) as T : undefined as T;
}

export async function requestBlob(baseURL: string, path: string, options: RequestOptions = {}): Promise<Blob> {
  return (await requestResponse(baseURL, path, options, "image/*")).blob();
}
