import { createSessionClient } from "./workspaces/console/api/session";
import { createAccessClient } from "./workspaces/console/api/access";
import { createSystemClient } from "./workspaces/console/api/system";
import { createDNSClient } from "./workspaces/console/api/dns";
import { createRegistryClient } from "./workspaces/console/api/registry";
import { createFilesClient } from "./workspaces/console/api/files";
import { createVideoClient } from "./workspaces/console/api/video";
import { createFocusClient } from "./workspaces/console/api/focus";
import { createLicensingClient } from "./workspaces/console/api/licensing";
import { createProfilesClient } from "./workspaces/console/api/profiles";
import { createMetadataClient } from "./workspaces/console/api/metadata";
import { createHostClient } from "./workspaces/console/api/host";
import { createInferenceClient } from "./workspaces/console/api/inference";
import { createBackupClient } from "./workspaces/console/api/backup";
import { createConsoleTransport } from "./workspaces/console/api/transport";
import type { ControlPlaneClient } from "./workspaces/console/api/types";

export { ApiError } from "./platform/api/transport";
export type { ControlPlaneClient, OperatorOutreachRequest, SystemBackupOperation } from "./workspaces/console/api/types";

// The public client composes canonical domain implementations without forwarding methods.
export interface RemoteControlPlaneClient extends ControlPlaneClient {}
export class RemoteControlPlaneClient {
  constructor(baseUrl: string) {
    const transport = createConsoleTransport(baseUrl);
    Object.assign(this, {
      ...createSessionClient(transport),
      ...createAccessClient(transport),
      ...createSystemClient(transport),
      ...createDNSClient(transport),
      ...createRegistryClient(transport),
      ...createFilesClient(transport),
      ...createVideoClient(transport),
      ...createFocusClient(transport),
      ...createLicensingClient(transport),
      ...createProfilesClient(transport),
      ...createMetadataClient(transport),
      ...createHostClient(transport),
      ...createInferenceClient(transport),
      ...createBackupClient(transport)
    } satisfies ControlPlaneClient);
  }
}

export function createControlPlaneClient(): ControlPlaneClient {
  return new RemoteControlPlaneClient(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "");
}
