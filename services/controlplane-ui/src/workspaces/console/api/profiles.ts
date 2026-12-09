import type {
  ApplianceCapabilityInfo,
  ApplianceProfile,
  ProfileActivationResponse,
  ProfileValidationResult
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createProfilesClient({ request: send }: ConsoleTransport) {
  return {
    async listApplianceCapabilities(): Promise<ApplianceCapabilityInfo[]> {
      const response = await send<{ items: ApplianceCapabilityInfo[] }>(
        "/api/v1/appliance/capabilities"
      );
      return response.items;
    },

    async listApplianceProfiles(signal?: AbortSignal): Promise<ApplianceProfile[]> {
      const response = await send<{ items: ApplianceProfile[] }>("/api/v1/appliance/profiles", { signal });
      return response.items;
    },

    async validateApplianceProfile(id: string): Promise<ProfileValidationResult> {
      return send(`/api/v1/appliance/profiles/${encodeURIComponent(id)}/validate`, {
        method: "POST"
      });
    },

    async activateApplianceProfile(id: string): Promise<ProfileActivationResponse> {
      return send(`/api/v1/appliance/profiles/${encodeURIComponent(id)}/activate`, {
        method: "POST"
      });
    }
  };
}
