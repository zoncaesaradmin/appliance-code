import { client } from "../../lib/api";
import { useAction, useResource } from "../../platform/useResource";
import { operatorResources } from "./resources";

const loadUsers = (signal: AbortSignal) => client.listOperatorUsers(signal);
const skipList = async () => undefined;

export function useOperatorUsers(canRead: boolean) {
  const users = useResource(canRead ? loadUsers : skipList, { key: operatorResources.users });
  const action = useAction();
  function create(request: { username: string; password: string }, onSaved: () => void) {
    return action.run(() => client.createOperatorUser(request), (saved) => {
      onSaved();
      if (canRead) {
        // Keep the confirmed row visible if refreshing an already loaded list fails.
        users.update(current => current?.some(user => user.id === saved.id)
          ? current.map(user => user.id === saved.id ? saved : user)
          : current && [...current, saved]);
        return users.reconcile();
      }
    }, saved => `Created operator user ${saved.username}.`, canRead ? users.retry : undefined);
  }
  return { users, action, create };
}
