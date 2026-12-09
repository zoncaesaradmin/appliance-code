import type {
  APIToken,
  ControlPlaneUser,
  CreateTokenRequest,
  CreateTokenResponse,
  OperatorUser
} from "../../../types";

import type { ConsoleTransport } from "./transport";
import type { OperatorOutreachRequest } from "./types";

export function createAccessClient({ request: send }: ConsoleTransport) {
  return {
    async listOperatorUsers(signal?: AbortSignal): Promise<OperatorUser[]> {
      const response = await send<{ items: OperatorUser[] }>("/api/v1/operators", { signal });
      return response.items || [];
    },

    async createOperatorUser(request: { username: string; password: string }): Promise<OperatorUser> {
      return send<OperatorUser>("/api/v1/operators", { method: "POST", body: request });
    },

    async listUsers(signal?: AbortSignal): Promise<ControlPlaneUser[]> {
      const response = await send<{ items: ControlPlaneUser[] }>("/api/v1/users", { signal });
      return response.items || [];
    },

    async createUser(request: { username: string; password: string }): Promise<ControlPlaneUser> {
      return send<ControlPlaneUser>("/api/v1/users", { method: "POST", body: request });
    },

    async sendOperatorOutreach(request: OperatorOutreachRequest): Promise<{ status: string; user_state?: string; reason?: string }> {
      return send<{ status: string; user_state?: string; reason?: string }>("/api/v1/outreach/zonity-onboarding", { method: "POST", body: request });
    },

    async listTokens(signal?: AbortSignal): Promise<APIToken[]> {
      const response = await send<{ items: APIToken[] }>("/api/v1/tokens", { signal });
      return (response.items || []).filter((token) => !token.revokedAt);
    },

    async createToken(request: CreateTokenRequest): Promise<CreateTokenResponse> {
      return send("/api/v1/tokens", { method: "POST", body: request });
    },

    async deleteToken(id: string): Promise<void> {
      await send(`/api/v1/tokens/${encodeURIComponent(id)}`, { method: "DELETE" });
    }
  };
}
