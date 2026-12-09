import { loadAuth } from "../../../auth";
import { ApiError } from "../../../platform/api/transport";
import type {
  ApplianceFileListResult,
  ApplianceFileUploadResult
} from "../../../types";

import type { ConsoleTransport } from "./transport";

function encodeApplianceFilePath(path: string): string {
  const trimmed = path.trim().replace(/^\/+/, "").replace(/\/+$/, "");
  if (!trimmed) {
    return "/api/v1/files";
  }
  return `/api/v1/files/${trimmed
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/")}`;
}

export function createFilesClient({ request: send, baseUrl }: ConsoleTransport) {
  return {
    async listApplianceFiles(path = "", signal?: AbortSignal): Promise<ApplianceFileListResult> {
      return send(encodeApplianceFilePath(path), { signal });
    },

    async uploadApplianceFile(path: string, file: File): Promise<ApplianceFileUploadResult> {
      const auth = loadAuth();
      const headers: Record<string, string> = {
        Accept: "application/json",
        "Content-Type": "application/octet-stream"
      };
      if (auth?.accessToken) {
        headers.Authorization = `Bearer ${auth.accessToken}`;
      }
      const response = await fetch(`${baseUrl}${encodeApplianceFilePath(path)}`, {
        method: "POST",
        headers,
        body: file
      });
      if (!response.ok) {
        throw await ApiError.fromResponse(response);
      }
      return (await response.json()) as ApplianceFileUploadResult;
    },

    async downloadApplianceFile(path: string): Promise<Blob> {
      const auth = loadAuth();
      const headers: Record<string, string> = {
        Accept: "application/octet-stream"
      };
      if (auth?.accessToken) {
        headers.Authorization = `Bearer ${auth.accessToken}`;
      }
      const response = await fetch(`${baseUrl}${encodeApplianceFilePath(path)}`, {
        method: "GET",
        headers
      });
      if (!response.ok) {
        throw await ApiError.fromResponse(response);
      }
      return response.blob();
    },

    async deleteApplianceFile(path: string): Promise<void> {
      await send(encodeApplianceFilePath(path), { method: "DELETE" });
    }
  };
}
