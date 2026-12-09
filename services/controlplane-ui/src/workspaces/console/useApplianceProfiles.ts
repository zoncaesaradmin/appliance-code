import { client } from "../../lib/api";
import { requestViewSync } from "../../lib/viewSync";
import { useResourceClient } from "../../platform/ResourceBoundary";
import { useResource } from "../../platform/useResource";
import { reconcileMutationFailure } from "../../platform/mutationFailure";
import { consoleResources } from "./resources";
import { useLicensing } from "./useLicensing";

export function useApplianceProfiles() {
  const scope = useResourceClient();
  const { licensing: licensingRead } = useLicensing();
  const profilesRead = useResource((signal) => client.listApplianceProfiles(signal), { key: consoleResources.profiles });
  async function activate(id: string) {
    const result = await client.activateApplianceProfile(id).catch(async (error: unknown) => {
      await reconcileMutationFailure(error, scope, () => {
        // The existing view-sync subscriber invalidates and broadcasts these
        // resource tags once. Standalone hooks have no subscriber to do it.
        requestViewSync({ regions: ["shell.bootstrap"], tags: ["profiles", "setup", "licensing"], reason: "profiles.reconcile" });
        if (!scope) return Promise.all([profilesRead.reconcile(), licensingRead.reconcile()]);
      });
      throw error;
    });
    if (!scope || scope.current()) {
      requestViewSync({ regions: ["shell.bootstrap"], tags: ["profiles", "setup", "licensing"], reason: "profiles.activated" });
    }
    return result;
  }
  return { licensingRead, profilesRead, activate };
}
