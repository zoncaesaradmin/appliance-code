import { loadAuth } from "../../../auth";
import { ApiError } from "../../../platform/api/transport";
import type {
  ApplianceMetadataBundleStatus,
  MetadataBundleInstallResponse,
  MetadataBundleValidationResult
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createMetadataClient({ request: send, baseUrl }: ConsoleTransport) {
  async function uploadMetadataBundle<T>(path: string, file: File, signature: string): Promise<T> {
    const form = new FormData();
    form.append("archive", file);
    form.append("signature", signature);
    const auth = loadAuth();
    const headers: Record<string, string> = {};
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${baseUrl}${path}`, {
      method: "POST",
      headers,
      body: form
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return (await response.json()) as T;
  }


  return {
    async getMetadataBundleStatus(signal?: AbortSignal): Promise<ApplianceMetadataBundleStatus> {
      return send("/api/v1/appliance/metadata-bundle", { signal });
    },

    async validateMetadataBundle(file: File, signature = "offline-dev"): Promise<MetadataBundleValidationResult> {
      return uploadMetadataBundle("/api/v1/appliance/metadata-bundle/validate", file, signature);
    },

    async installMetadataBundle(file: File, signature = "offline-dev"): Promise<MetadataBundleInstallResponse> {
      return uploadMetadataBundle("/api/v1/appliance/metadata-bundle/install", file, signature);
    },

    async rollbackMetadataBundle(): Promise<ApplianceMetadataBundleStatus> {
      return send("/api/v1/appliance/metadata-bundle/rollback", { method: "POST" });
    }
  };
}
