import type {
  ConfigurationRevision
} from "../../../types";

import type { ConsoleTransport } from "./transport";
import type {
  ConfigurationBackup, ConfigurationBackupList, ConfigurationRestorePreview, ConfigurationRestoreResult,
  ConfigurationRestoreSource, SystemBackupOperation
} from "./types";

const configurationBackups = "/api/v1/system-backups/configuration";

export function createBackupClient({ request: send }: ConsoleTransport) {
  return {
    listConfigurationBackups(signal?: AbortSignal): Promise<ConfigurationBackupList> {
      return send(configurationBackups, { signal });
    },

    createConfigurationBackup(): Promise<ConfigurationBackup> {
      return send(configurationBackups, { method: "POST" });
    },

    exportConfigurationBackup(archiveId?: string): Promise<ConfigurationRevision> {
      return send(`${configurationBackups}/export`, { method: "POST", body: { archiveId } });
    },

    previewConfigurationRestore(source: ConfigurationRestoreSource): Promise<ConfigurationRestorePreview> {
      return send(`${configurationBackups}/restore-preview`, { method: "POST", body: source });
    },

    restoreConfigurationBackup(source: ConfigurationRestoreSource, confirmation: string): Promise<ConfigurationRestoreResult> {
      return send(`${configurationBackups}/restore`, { method: "POST", body: { ...source, confirmation } });
    },

    async createSystemBackup(archive: string): Promise<SystemBackupOperation> { return send("/api/v1/system-backups", { method: "POST", body: { archive } }); },

    async getSystemBackup(id: string, signal?: AbortSignal): Promise<SystemBackupOperation> { return send(`/api/v1/system-backups/${encodeURIComponent(id)}`, { signal }); },

    async restoreSystemBackup(id: string): Promise<SystemBackupOperation> { return send(`/api/v1/system-backups/${encodeURIComponent(id)}/restore`, { method: "POST", body: {} }); }
  };
}
