import type {
  CreateRegistryGrantRequest,
  RegistryDescriptor,
  RegistryGrant
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createRegistryClient({ request: send }: ConsoleTransport) {
  return {
    async listRepositories(signal?: AbortSignal): Promise<string[]> {
      const response = await send<{ items: string[] }>("/api/v1/registry/repositories", { signal });
      return response.items;
    },

    async listRepositoryTags(repository: string, signal?: AbortSignal): Promise<string[]> {
      const response = await send<{ items: string[] }>(
        `/api/v1/registry/repositories/${repository
          .split("/")
          .map(encodeURIComponent)
          .join("/")}/tags`, { signal }
      );
      return response.items;
    },

    async listRepositoryReferrers(
      repository: string,
      digest: string
    ): Promise<RegistryDescriptor[]> {
      const response = await send<{ items: RegistryDescriptor[] }>(
        `/api/v1/registry/repositories/${repository
          .split("/")
          .map(encodeURIComponent)
          .join("/")}/referrers?digest=${encodeURIComponent(digest)}`
      );
      return response.items;
    },

    async listRegistryGrants(signal?: AbortSignal): Promise<RegistryGrant[]> {
      const response = await send<{ items: RegistryGrant[] }>("/api/v1/registry/grants", { signal });
      return response.items;
    },

    async createRegistryGrant(
      request: CreateRegistryGrantRequest
    ): Promise<RegistryGrant> {
      return send("/api/v1/registry/grants", { method: "POST", body: request });
    },

    async deleteRegistryGrant(id: string): Promise<void> {
      await send(`/api/v1/registry/grants/${encodeURIComponent(id)}`, {
        method: "DELETE"
      });
    }
  };
}
