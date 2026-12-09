import { client } from "../../lib/api";
import { requestViewSync } from "../../lib/viewSync";
import { useResourceClient } from "../../platform/ResourceBoundary";
import { useResource } from "../../platform/useResource";
import { reconcileMutationFailure } from "../../platform/mutationFailure";
import { consoleResources } from "./resources";

export function useLicensing() {
  const scope = useResourceClient();
  const licensing = useResource((signal) => client.getLicensingStatus(signal), { key: consoleResources.licensing });
  async function resolve(operation: () => ReturnType<typeof client.importLicense>, reason: string) {
    const status = await operation().catch(async (error: unknown) => {
      await reconcileMutationFailure(error, scope, () => {
        requestViewSync({ regions: ["shell.alerts", "shell.bootstrap"], tags: ["setup"], reason: "licensing.reconcile" });
        return licensing.reconcile();
      });
      throw error;
    });
    if (!scope || scope.current()) {
      requestViewSync({ regions: ["shell.alerts", "shell.bootstrap"], tags: ["setup"], reason });
      licensing.setData(status);
    }
    return status;
  }
  return {
    licensing,
    acceptBase: () => resolve(() => client.acceptBaseEntitlement(), "licensing.base-accepted"),
    importLicense: (document: string) => resolve(() => client.importLicense(document), "licensing.import")
  };
}
