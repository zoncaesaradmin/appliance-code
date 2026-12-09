import { requestWithSession } from "../../../platform/api/session";
import { requestJSON } from "../../../platform/api/transport";

export type ConsoleRequestOptions = {
  signal?: AbortSignal;
  method?: string;
  body?: unknown;
  rawBody?: string;
  contentType?: string;
  auth?: boolean;
  credentials?: RequestCredentials;
  retryAuth?: boolean;
};

export function createConsoleTransport(baseURL: string) {
  const baseUrl = baseURL.replace(/\/$/, "");
  return {
    baseUrl,
    request<T>(path: string, options: ConsoleRequestOptions = {}): Promise<T> {
      return options.auth === false
        ? requestJSON<T>(baseUrl, path, options)
        : requestWithSession<T>(baseUrl, path, options, options.retryAuth !== false);
    }
  };
}

export type ConsoleTransport = ReturnType<typeof createConsoleTransport>;
