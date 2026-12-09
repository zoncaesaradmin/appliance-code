import { client } from "../../lib/api";
import { useAction, useResource } from "../../platform/useResource";
import type { CreateRegistryGrantRequest } from "../../types";
import { consoleResources } from "./resources";

export function useRegistryGrants(enabled: boolean) {
  const grantsRead = useResource((signal) => enabled ? client.listRegistryGrants(signal) : Promise.resolve([]), { key: consoleResources.registryGrants(enabled) });
  const action = useAction();
  function create(request: CreateRegistryGrantRequest) {
    return action.run(() => client.createRegistryGrant(request), (saved) => grantsRead.update((current) => [...current, saved]), "Registry grant created.", grantsRead.retry);
  }
  function remove(id: string) {
    return action.run(() => client.deleteRegistryGrant(id), () => grantsRead.update((current) => current.filter((item) => item.id !== id)), "Registry grant deleted.", grantsRead.retry);
  }
  return { grantsRead, action, create, remove };
}
