import { client } from "../../lib/api";
import { useAction, useResource } from "../../platform/useResource";
import type { UpsertDNSRecordRequest } from "../../types";
import { consoleResources } from "./resources";

const loadDNS = (signal: AbortSignal) => client.listDNSRecords(signal);

export function useDNSRecords() {
  const resource = useResource(loadDNS, { key: consoleResources.dns });
  const action = useAction();
  function save(name: string, request: UpsertDNSRecordRequest, onSaved: () => void) {
    return action.run(() => client.upsertDNSRecord(name, request), () => {
      onSaved();
      return resource.reconcile();
    }, "DNS record saved.", resource.retry);
  }
  function remove(name: string) {
    return action.run(() => client.deleteDNSRecord(name), resource.reconcile, "DNS record deleted.", resource.retry);
  }
  return { resource, action, save, remove };
}
