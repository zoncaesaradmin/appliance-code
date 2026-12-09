import { loadAuth } from "../../../auth";
import { ApiError } from "../../../platform/api/transport";
import type {
  FocusContent
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createFocusClient({ request: send, baseUrl }: ConsoleTransport) {
  return {
    async getFocusContent(signal?: AbortSignal): Promise<FocusContent | null> {
      const auth = loadAuth();
      const headers: Record<string, string> = { Accept: "application/json" };
      if (auth?.accessToken) headers.Authorization = `Bearer ${auth.accessToken}`;
      const response = await fetch(`${baseUrl}/api/v1/focus-content`, { headers, signal });
      if (response.status === 204) return null;
      if (!response.ok) throw await ApiError.fromResponse(response);
      return (await response.json()) as FocusContent;
    },

    async putFocusContent(content: Pick<FocusContent, "resourceType" | "resourcePath" | "title" | "message">): Promise<FocusContent> {
      return send("/api/v1/focus-content", { method: "PUT", body: content });
    },

    async clearFocusContent(): Promise<void> {
      await send("/api/v1/focus-content", { method: "DELETE" });
    }
  };
}
