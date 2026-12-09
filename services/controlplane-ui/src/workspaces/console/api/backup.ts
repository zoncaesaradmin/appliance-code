import type {
  ConfigurationRevision
} from "../../../types";

import type { ConsoleTransport } from "./transport";
import type { SystemBackupOperation } from "./types";

export function createBackupClient({ request: send }: ConsoleTransport) {
  return {
    async captureConfiguration(): Promise<ConfigurationRevision> {
      return send("/api/v1/configuration/revisions", { method: "POST", body: {} });
    },

    async importConfigurationPayload(payload: unknown, replace: boolean): Promise<ConfigurationRevision> {
      return send("/api/v1/configuration/revisions/import", {
        method: "POST",
        body: { payload, replace }
      });
    },

    async createSystemBackup(archive: Uint8Array): Promise<SystemBackupOperation> { return send("/api/v1/system-backups", { method: "POST", body: { archive: btoa(String.fromCharCode(...archive)) } }); },

    async getSystemBackup(id: string, signal?: AbortSignal): Promise<SystemBackupOperation> { return send(`/api/v1/system-backups/${encodeURIComponent(id)}`, { signal }); },

    async restoreSystemBackup(id: string): Promise<SystemBackupOperation> { return send(`/api/v1/system-backups/${encodeURIComponent(id)}/restore`, { method: "POST", body: {} }); }
  };
}
