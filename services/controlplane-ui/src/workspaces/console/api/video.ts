import { loadAuth } from "../../../auth";
import { ApiError } from "../../../platform/api/transport";
import type {
  ApplianceFileListResult,
  ApplianceFileUploadResult
} from "../../../types";

import type { ConsoleTransport } from "./transport";

function encodeVideoLibraryPath(path: string): string {
  const trimmed = path.trim().replace(/^\/+/, "").replace(/\/+$/, "");
  if (!trimmed) {
    return "/api/v1/video/library";
  }
  return `/api/v1/video/library/${trimmed
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/")}`;
}

function encodeVideoStreamPath(path: string): string {
  const trimmed = path.trim().replace(/^\/+/, "").replace(/\/+$/, "");
  return `/api/v1/video/stream/${trimmed
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/")}`;
}

export function createVideoClient({ request: send, baseUrl }: ConsoleTransport) {
  return {
    async listVideoLibrary(path = "", signal?: AbortSignal): Promise<ApplianceFileListResult> {
      return send(encodeVideoLibraryPath(path), { signal });
    },

    async uploadVideoLibraryFile(path: string, file: File): Promise<ApplianceFileUploadResult> {
      const auth = loadAuth();
      const headers: Record<string, string> = {
        Accept: "application/json",
        "Content-Type": "video/mp4"
      };
      if (auth?.accessToken) {
        headers.Authorization = `Bearer ${auth.accessToken}`;
      }
      const response = await fetch(`${baseUrl}${encodeVideoLibraryPath(path)}`, {
        method: "POST",
        headers,
        body: file
      });
      if (!response.ok) {
        throw await ApiError.fromResponse(response);
      }
      return (await response.json()) as ApplianceFileUploadResult;
    },

    async downloadVideoLibraryFile(path: string): Promise<Blob> {
      const auth = loadAuth();
      const headers: Record<string, string> = {
        Accept: "video/mp4"
      };
      if (auth?.accessToken) {
        headers.Authorization = `Bearer ${auth.accessToken}`;
      }
      const response = await fetch(`${baseUrl}${encodeVideoLibraryPath(path)}`, {
        method: "GET",
        headers
      });
      if (!response.ok) {
        throw await ApiError.fromResponse(response);
      }
      return response.blob();
    },

    async prepareVideoPlayback(): Promise<void> {
      await send("/api/v1/video/playback-session", { method: "POST" });
    },

    videoStreamURL(path: string): string {
      return `${baseUrl}${encodeVideoStreamPath(path)}`;
    },

    async deleteVideoLibraryFile(path: string): Promise<void> {
      await send(encodeVideoLibraryPath(path), { method: "DELETE" });
    }
  };
}
