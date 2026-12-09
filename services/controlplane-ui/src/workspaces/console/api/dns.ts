import type {
  DNSRecord,
  DNSRecordsResult,
  UpsertDNSRecordRequest
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createDNSClient({ request: send }: ConsoleTransport) {
  return {
    async listDNSRecords(signal?: AbortSignal): Promise<DNSRecordsResult> {
      return send("/api/v1/dns/records", { signal });
    },

    async upsertDNSRecord(name: string, request: UpsertDNSRecordRequest): Promise<DNSRecord> {
      return send(`/api/v1/dns/records/${encodeURIComponent(name)}`, {
        method: "PUT",
        body: request
      });
    },

    async deleteDNSRecord(name: string): Promise<void> {
      await send(`/api/v1/dns/records/${encodeURIComponent(name)}`, { method: "DELETE" });
    }
  };
}
