import React, { FormEvent, useEffect, useMemo, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { OperatorAccount, Tenant } from "../types";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";

export function TenantsPage(props: { pathname: string }): React.JSX.Element {
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [members, setMembers] = useState<OperatorAccount[]>([]);
  const [selectedID, setSelectedID] = useState("");
  const [tenantName, setTenantName] = useState("");
  const [tenantID, setTenantID] = useState("");
  const [memberUsername, setMemberUsername] = useState("");
  const [memberDisplayName, setMemberDisplayName] = useState("");
  const [memberPassword, setMemberPassword] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const selected = useMemo(() => tenants.find((tenant) => tenant.id === selectedID) || null, [selectedID, tenants]);

  async function load(): Promise<void> {
    const items = await client.listTenants();
    setTenants(items);
    const nextID = selectedID && items.some((item) => item.id === selectedID) ? selectedID : items[0]?.id || "";
    setSelectedID(nextID);
    if (nextID) {
      setMembers(await client.listTenantMembers(nextID));
    } else {
      setMembers([]);
    }
  }

  useEffect(() => {
    if (props.pathname !== "/admin/tenants") return;
    void load().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load tenants."));
    // The selected tenant is intentionally preserved while the page refreshes.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.pathname]);

  async function selectTenant(id: string): Promise<void> {
    setSelectedID(id);
    setError("");
    try {
      setMembers(await client.listTenantMembers(id));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not load tenant members.");
    }
  }

  async function createTenant(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setWorking(true);
    setError("");
    setMessage("");
    try {
      const tenant = await client.createTenant({ id: tenantID.trim() || undefined, displayName: tenantName.trim() });
      setTenantName("");
      setTenantID("");
      setMessage(`Tenant ${tenant.displayName} created.`);
      await load();
      setSelectedID(tenant.id);
      setMembers([]);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not create tenant.");
    } finally {
      setWorking(false);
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
        displayName: memberDisplayName.trim(),
        password: memberPassword
      });
      setMembers((current) => [...current, member]);
      setMemberUsername("");
      setMemberDisplayName("");
      setMemberPassword("");
      setMessage(`Tenant member ${member.username} created. They can sign in at /geo/login.`);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not create tenant member.");
    } finally {
      setWorking(false);
    }
  }

  return (
    <PageFrame
      title="Tenants & Members"
      eyebrow="Administration"
      description="Create tenant boundaries and provision tenant members. The default tenant is retained and marked automatically."
      pathname={props.pathname}
      onNavigate={navigate}
      tabs={[{ label: "Tenants & Members", path: "/admin/tenants" }]}
    >
      <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.35fr)]">
        <Card title="Tenants" subtitle="Only platform administrators can create or change tenants.">
          <form onSubmit={(event) => void createTenant(event)} className="space-y-3">
            <label className="block text-sm font-semibold text-slate-700">Display name<input className={fieldClass} value={tenantName} onChange={(event) => setTenantName(event.target.value)} required maxLength={120} /></label>
            <label className="block text-sm font-semibold text-slate-700">Tenant ID <span className="font-normal text-slate-400">(optional)</span><input className={fieldClass} value={tenantID} onChange={(event) => setTenantID(event.target.value)} placeholder="generated automatically" /></label>
            <button className="button button--primary" type="submit" disabled={working}>Create tenant</button>
          </form>
          <div className="mt-6 space-y-2">
            {tenants.length === 0 ? <EmptyState message="No tenants are available." /> : tenants.map((tenant) => <button key={tenant.id} type="button" onClick={() => void selectTenant(tenant.id)} className={`block w-full rounded-xl border px-3 py-3 text-left ${tenant.id === selectedID ? "border-blue-700 bg-blue-50" : "border-slate-200 bg-white"}`}><span className="flex items-center justify-between gap-3"><strong className="text-sm text-slate-900">{tenant.displayName}</strong>{tenant.isDefault ? <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-semibold text-amber-800">Default</span> : null}</span><span className="mt-1 block text-xs text-slate-500">{tenant.id} · {tenant.state}</span></button>)}
          </div>
        </Card>

        <Card title={selected ? `${selected.displayName} members` : "Tenant members"} subtitle={selected ? `Members are scoped to ${selected.id} and receive only the tenant-member role.` : "Select a tenant to manage its members."}>
          {selected ? <>
            <form onSubmit={(event) => void createMember(event)} className="grid gap-3 md:grid-cols-2">
              <label className="block text-sm font-semibold text-slate-700">Username<input className={fieldClass} value={memberUsername} onChange={(event) => setMemberUsername(event.target.value)} required /></label>
              <label className="block text-sm font-semibold text-slate-700">Display name<input className={fieldClass} value={memberDisplayName} onChange={(event) => setMemberDisplayName(event.target.value)} required /></label>
              <label className="block text-sm font-semibold text-slate-700 md:col-span-2">Temporary password<input className={fieldClass} type="password" value={memberPassword} onChange={(event) => setMemberPassword(event.target.value)} required autoComplete="new-password" /></label>
              <div><button className="button button--primary" type="submit" disabled={working}>Create tenant member</button></div>
            </form>
            <div className="mt-6 space-y-2">{members.length === 0 ? <EmptyState message="No tenant members yet." /> : members.map((member) => <div key={member.id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3"><div><strong className="block text-sm text-slate-900">{member.displayName}</strong><span className="text-xs text-slate-500">{member.username}</span></div><span className="text-xs font-semibold text-slate-500">{member.state}</span></div>)}</div>
          </> : <EmptyState message="Create or select a tenant first." />}
        </Card>
      </div>
      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </PageFrame>
  );
}
