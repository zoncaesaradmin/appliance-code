import { useCallback } from "react";
import { useAction, useResource } from "../../platform/useResource";
import { providerClient } from "./api/provider";
import type { AddProviderMemberRequest } from "./api/types";
import { useProviderContext } from "./ProviderContext";
import { providerResources } from "./resources";

export function useProviderStaff(providerID: string) {
  const { canManage, refresh } = useProviderContext();
  const members = useResource(useCallback((signal: AbortSignal) => providerClient.listProviderMembers(providerID, signal), [providerID]), { key: providerResources.staff(providerID) });
  const action = useAction();
  function save(request: AddProviderMemberRequest, onSaved: () => void) {
    return action.run(() => providerClient.addProviderMember(providerID, request), () => {
      onSaved();
      return Promise.all([members.reconcile(), refresh()]);
    }, "Provider staff member saved.", () => Promise.all([members.retry(), refresh()]));
  }
  return { canManage, members, action, save };
}
