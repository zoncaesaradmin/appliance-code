import React, { FormEvent, useState } from "react";
import { Card, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { DNSRecord } from "../types";
import { useAction, useResource } from "../platform/useResource";
import { ActionFeedback, ResourceState } from "../platform/components/AsyncFeedback";

const loadDNS = (signal: AbortSignal) => client.listDNSRecords(signal);

/** Admin → LAN Services → DNS: LAN DNS zone records for the appliance. */
export function DNSPage(): React.JSX.Element {
  const resource = useResource(loadDNS, { key: ["console", "dns"] });
  const zone = resource.data?.zone || "";
  const records: DNSRecord[] = resource.data?.items || [];
  const action = useAction();
  const [name, setName] = useState("");
  const [ipv4, setIPv4] = useState("");
  const [ttl, setTTL] = useState("300");

  async function submitRecord(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await action.run(() => client.upsertDNSRecord(name, { ipv4, ttl: Number(ttl) }), () => {
      setName(""); setIPv4(""); setTTL("300");
      return resource.reconcile();
    }, "DNS record saved.", resource.retry);
  }

  async function removeRecord(recordName: string) {
    await action.run(() => client.deleteDNSRecord(recordName), resource.reconcile, "DNS record deleted.", resource.retry);
  }

  return (
    <PageFrame
      title="LAN Services"
      eyebrow=""
      description="Managed LAN DNS records for the appliance zone."
      pathname="/admin/lan-services"
      onNavigate={navigate}
      tabs={[{ label: "DNS", path: "/admin/lan-services" }]}
    >
      <ActionFeedback {...action} />
      <div className="grid-two">
        <Card title="DNS zone records" subtitle={`Zone: ${zone}`}>
          <ResourceState {...resource} label="DNS records" />
          <div className="table-list">
            {records.map((record) => (
              <div className="table-list__row" key={record.fqdn}>
                <div>
                  <strong>{record.name}</strong>
                  <span>
                    {record.ipv4} · TTL {record.ttl}
                  </span>
                </div>
                <button className="button button--ghost" disabled={action.working} onClick={() => void removeRecord(record.name)}>
                  Delete
                </button>
              </div>
            ))}
          </div>
        </Card>
        <Card title="Add or update DNS record" subtitle="Single-record management flow">
          <form className="stack-form" onSubmit={submitRecord}>
            <label className="field">
              <span>Hostname</span>
              <input value={name} onChange={(event) => setName(event.target.value)} />
            </label>
            <label className="field">
              <span>IPv4 address</span>
              <input value={ipv4} onChange={(event) => setIPv4(event.target.value)} />
            </label>
            <label className="field">
              <span>TTL (seconds)</span>
              <input value={ttl} onChange={(event) => setTTL(event.target.value)} />
            </label>
            <button className="button button--primary" type="submit" disabled={action.working}>
              Save record
            </button>
          </form>
        </Card>
      </div>
    </PageFrame>
  );
}
