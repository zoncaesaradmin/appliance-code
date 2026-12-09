import { client } from "../../lib/api";
import { useAction, useResource } from "../../platform/useResource";
import { operatorResources } from "./resources";

const loadUsers = (signal: AbortSignal) => client.listOperatorUsers(signal);

export function useOperatorUsers() {
  const users = useResource(loadUsers, { key: operatorResources.users });
  const action = useAction();
  function create(request: { username: string; password: string }, onSaved: () => void) {
    return action.run(() => client.createOperatorUser(request), () => {
      onSaved();
      return users.reconcile();
    }, "Operator user created.", users.retry);
  }
  return { users, action, create };
}
