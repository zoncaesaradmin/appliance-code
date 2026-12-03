import React, { FormEvent, useEffect, useMemo, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { OperatorAccount, Tenant } from "../types";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";
const adminTabs = [
  { label: "Tenants", path: "/admin/tenants" },
  { label: "Members", path: "/admin/members" }
];

export function TenantMembersPage(props: { pathname: string }): React.JSX.Element {
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [members, setMembers] = useState<OperatorAccount[]>([]);
  const [selectedID, setSelectedID] = useState("");
  const [memberUsername, setMemberUsername] = useState("");
  const [memberPassword, setMemberPassword] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const selected = useMemo(() => tenants.find((tenant) => tenant.id === selectedID) || null, [selectedID, tenants]);

  async function loadMembers(id: string): Promise<void> {
    setMembers(id ? await client.listTenantMembers(id) : []);
  }

  async function load(): Promise<void> {
    const items = await client.listTenants();
    setTenants(items);
    const nextID = selectedID && items.some((item) => item.id === selectedID) ? selectedID : items[0]?.id || "";
    setSelectedID(nextID);
    await loadMembers(nextID);
  }

  useEffect(() => {
    if (props.pathname !== "/admin/members") return;
    void load().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load tenant members."));
    // Preserve the selected tenant while refreshing the member list.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.pathname]);

  async function selectTenant(id: string): Promise<void> {
    setSelectedID(id);
    setError("");
    try {
      await loadMembers(id);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not load tenant members.");
    }
  }

  async function createMember(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (!selected) return;
    setWorking(true);
    setError("");
    setMessage("");
    try {
      const member = await client.createTenantMember(selected.id, {
        username: memberUsername.trim(),
        password: memberPassword
      });
      setMembers((current) => [...current, member]);
      setMemberUsername("");
      setMemberPassword("");
      setMessage(`Member ${member.username} created for ${selected.displayName}. They can sign in at /geo/login.`);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not create tenant member.");
    } finally {
      setWorking(false);
    }
  }

  return (
    <PageFrame
      title="Members"
      eyebrow="Administration"
      description="Create tenant members. Each member belongs to the tenant selected below."
      pathname={props.pathname}
      onNavigate={navigate}
      tabs={adminTabs}
    >
      <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.35fr)]">
        <Card title="Select tenant" subtitle="Members are always tied to one tenant.">
          <label className="block text-sm font-semibold text-slate-700">Tenant<select className={fieldClass} value={selectedID} onChange={(event) => void selectTenant(event.target.value)} disabled={tenants.length === 0}><option value="">Select a tenant</option>{tenants.map((tenant) => <option key={tenant.id} value={tenant.id}>{tenant.displayName}{tenant.isDefault ? " (Default)" : ""}</option>)}</select></label>
          {tenants.length === 0 ? <EmptyState message="No tenants are available. Create a tenant first." /> : null}
        </Card>

        <Card title={selected ? `Create member for ${selected.displayName}` : "Create tenant member"} subtitle={selected ? "The member will be tied to the selected tenant." : "Select a tenant first."}>
          {selected ? <form onSubmit={(event) => void createMember(event)} className="space-y-3"><label className="block text-sm font-semibold text-slate-700">Username<input className={fieldClass} value={memberUsername} onChange={(event) => setMemberUsername(event.target.value)} required autoComplete="username" /></label><label className="block text-sm font-semibold text-slate-700">Temporary password<input className={fieldClass} type="password" value={memberPassword} onChange={(event) => setMemberPassword(event.target.value)} required autoComplete="new-password" /></label><button className="button button--primary" type="submit" disabled={working}>Create member</button></form> : <EmptyState message="Select a tenant first." />}
          {selected ? <div className="mt-6 space-y-2">{members.length === 0 ? <EmptyState message="No members for this tenant yet." /> : members.map((member) => <div key={member.id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3"><div><strong className="block text-sm text-slate-900">{member.username}</strong><span className="text-xs text-slate-500">{member.tenantId}</span></div><span className="text-xs font-semibold text-slate-500">{member.state}</span></div>)}</div> : null}
        </Card>
      </div>
      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </PageFrame>
  );
}
