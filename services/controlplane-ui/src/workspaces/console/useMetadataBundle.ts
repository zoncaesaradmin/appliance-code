import { client } from "../../lib/api";
import { requestViewSync } from "../../lib/viewSync";
import { useResourceClient } from "../../platform/ResourceBoundary";
import { useResource } from "../../platform/useResource";
import { reconcileMutationFailure } from "../../platform/mutationFailure";
import type { ApplianceMetadataBundleStatus } from "../../types";
import { consoleResources } from "./resources";

export function useMetadataBundle() {
  const scope = useResourceClient();
  const metadata = useResource((signal) => client.getMetadataBundleStatus(signal), { key: consoleResources.metadata });
  async function failed(error: unknown): Promise<never> {
    await reconcileMutationFailure(error, scope, () => {
      requestViewSync({ regions: ["shell.bootstrap", "shell.alerts"], tags: ["profiles", "setup", "licensing"] });
      return metadata.reconcile();
    });
    throw error;
  }
  function updated(status: ApplianceMetadataBundleStatus) {
    if (scope && !scope.current()) return;
    metadata.setData(status);
    requestViewSync({ regions: ["shell.bootstrap", "shell.alerts"], tags: ["profiles", "setup", "licensing"] });
  }
  async function install(file: File) {
    const result = await client.installMetadataBundle(file).catch(failed);
    updated(result.status);
    return result;
  }
  async function rollback() {
    const status = await client.rollbackMetadataBundle().catch(failed);
    updated(status);
    return status;
  }
  return { metadata, install, rollback };
}
