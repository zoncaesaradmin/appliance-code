import { loadAuth } from "../../../auth";
import { ApiError } from "../../../platform/api/transport";
import type {
  ApplianceIdentity,
  ApplianceSetupState,
  AuditEventsResult,
  Health,
  NotificationItem,
  Version
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createSystemClient({ request: send, baseUrl }: ConsoleTransport) {
  return {
    async getVersion(signal?: AbortSignal): Promise<Version> {
      return send("/version", { auth: false, retryAuth: false, signal });
    },

    async getReady(signal?: AbortSignal): Promise<Health> {
      return send("/health/ready", { auth: false, retryAuth: false, signal });
    },

    async getIdentity(signal?: AbortSignal): Promise<ApplianceIdentity> {
      return send("/api/v1/appliance/identity", { signal });
    },

    async downloadApplianceCA(): Promise<Blob> {
      const auth = loadAuth();
      const headers: Record<string, string> = {
        Accept: "application/x-pem-file, application/octet-stream, */*"
      };
      if (auth?.accessToken) {
        headers.Authorization = `Bearer ${auth.accessToken}`;
      }
      const response = await fetch(`${baseUrl}/api/v1/appliance/tls/ca`, {
        method: "GET",
        headers
      });
      if (!response.ok) {
        throw await ApiError.fromResponse(response);
      }
      return response.blob();
    },

    async getApplianceSetupState(signal?: AbortSignal): Promise<ApplianceSetupState> {
      return send("/api/v1/appliance/setup-state", { signal });
    },

    async listNotifications(signal?: AbortSignal): Promise<NotificationItem[]> {
      const response = await send<{ items: NotificationItem[] }>("/api/v1/notifications", { signal });
      return response.items;
    },

    async acknowledgeNotification(id: string): Promise<void> {
      await send(`/api/v1/notifications/${encodeURIComponent(id)}/acknowledge`, {
        method: "POST"
      });
    },

    async listAuditEvents(params?: { limit?: number; cursor?: string }, signal?: AbortSignal): Promise<AuditEventsResult> {
      const query = new URLSearchParams();
      query.set("limit", String(params?.limit ?? 10));
      if (params?.cursor) {
        query.set("cursor", params.cursor);
      }
      return send(`/api/v1/audit/events?${query.toString()}`, { signal });
    }
  };
}
