import type {
  LicensingStatus
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createLicensingClient({ request: send }: ConsoleTransport) {
  return {
    async getLicensingStatus(signal?: AbortSignal): Promise<LicensingStatus> {
      return send("/api/v1/licensing/status", { signal });
    },

    async getLicensingEntitlements(): Promise<string[]> {
      const response = await send<{ capabilities: string[] }>("/api/v1/licensing/entitlements");
      return response.capabilities;
    },

    async acceptBaseEntitlement(): Promise<LicensingStatus> {
      return send("/api/v1/licensing/base-entitlement/accept", { method: "POST" });
    },

    async importLicense(document: string): Promise<LicensingStatus> {
      return send("/api/v1/licensing/license", {
        method: "PUT",
        body: { document }
      });
    }
  };
}
