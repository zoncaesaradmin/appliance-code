import { useAction } from "../../platform/useResource";
import { providerClient } from "./api/provider";
import type { ProviderSummary } from "./api/types";
import { useProviderContext } from "./ProviderContext";

export function useProviderProfile() {
  const { provider, canManage, refresh, updateProfile } = useProviderContext();
  const action = useAction();
  function save(request: { name: string; description: string }, onSaved: (saved: ProviderSummary) => void) {
    return action.run(() => provider ? providerClient.updateProvider(provider.id, request) : providerClient.createProvider(request), (saved) => {
      onSaved(saved);
      if (provider) updateProfile(saved);
      else return refresh();
    }, "Provider profile saved.", refresh);
  }
  return { provider, canManage, action, save };
}
