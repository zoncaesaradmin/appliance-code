import { clearAuth, loadAuth } from "../../../auth";
import { refreshSession } from "../../../platform/api/session";
import { requestJSON } from "../../../platform/api/transport";
import type {
  CapabilitiesResponse,
  LoginResponse,
  Session,
  SetupStatus
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createSessionClient({ request: send, baseUrl }: ConsoleTransport) {
  return {
    async getSetupStatus(): Promise<SetupStatus> {
      return send("/api/v1/setup/status");
    },

    async getCapabilities(): Promise<CapabilitiesResponse> {
      return send("/api/v1/capabilities");
    },

    async createFirstAdmin(username: string, password: string, displayName: string): Promise<void> {
      await send("/api/v1/setup/first-admin", {
        method: "POST",
        body: { username, password, displayName }
      });
    },

    async login(username: string, password: string, domain?: string): Promise<LoginResponse> {
      clearAuth();
      // Login UI omits domain; empty/omitted values become local here and on the server.
      const resolvedDomain = (domain ?? "").trim().toLowerCase() || "local";
      return send("/api/v1/auth/login", {
        method: "POST",
        body: { username, password, domain: resolvedDomain },
        auth: false,
        retryAuth: false
      });
    },

    async loginAsOperator(username: string, password: string, domain?: string): Promise<LoginResponse> {
      clearAuth();
      const resolvedDomain = (domain ?? "").trim().toLowerCase() || "local";
      return send("/api/v1/operator/auth/login", {
        method: "POST",
        body: { username, password, domain: resolvedDomain },
        auth: false,
        retryAuth: false
      });
    },

    async loginAsGuest(name: string): Promise<LoginResponse> {
      clearAuth();
      return send("/api/v1/auth/guest", {
        method: "POST",
        body: { name },
        auth: false,
        retryAuth: false
      });
    },

    async refresh(): Promise<LoginResponse> {
      return refreshSession(baseUrl);
    },

    async logout(): Promise<void> {
      const accessToken = loadAuth()?.accessToken;
      clearAuth();
      await requestJSON(baseUrl, "/api/v1/auth/logout", { method: "POST", accessToken });
    },

    async changePassword(currentPassword: string, newPassword: string): Promise<void> {
      await send("/api/v1/auth/password", {
        method: "POST",
        body: { currentPassword, newPassword },
        retryAuth: false
      });
      clearAuth();
    },

    async getSession(): Promise<Session> {
      return send("/api/v1/auth/session");
    }
  };
}
