import React, { FormEvent, useEffect, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { Tenant } from "../types";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";
const adminTabs = [
  { label: "Tenants", path: "/admin/tenants" },
  { label: "Members", path: "/admin/members" }
];

export function TenantsPage(props: { pathname: string }): React.JSX.Element {
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [tenantName, setTenantName] = useState("");
  const [tenantID, setTenantID] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function load(): Promise<void> {
    setTenants(await client.listTenants());
  }

  useEffect(() => {
    if (props.pathname !== "/admin/tenants") return;
    void load().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load tenants."));
  }, [props.pathname]);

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
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not create tenant.");
    } finally {
      setWorking(false);
    }
  }

  return (
    <PageFrame
      title="Tenants"
      eyebrow="Administration"
      description="Create and review tenant boundaries. The default tenant is retained and marked automatically."
      pathname={props.pathname}
      onNavigate={navigate}
      tabs={adminTabs}
    >
      <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.35fr)]">
        <Card title="Create tenant" subtitle="Only platform administrators can create tenants.">
          <form onSubmit={(event) => void createTenant(event)} className="space-y-3">
            <label className="block text-sm font-semibold text-slate-700">Display name<input className={fieldClass} value={tenantName} onChange={(event) => setTenantName(event.target.value)} required maxLength={120} /></label>
            <label className="block text-sm font-semibold text-slate-700">Tenant ID <span className="font-normal text-slate-400">(optional)</span><input className={fieldClass} value={tenantID} onChange={(event) => setTenantID(event.target.value)} placeholder="generated automatically" /></label>
            <button className="button button--primary" type="submit" disabled={working}>Create tenant</button>
          </form>
        </Card>

        <Card title="Available tenants" subtitle="Each tenant can have its own members.">
          {tenants.length === 0 ? <EmptyState message="No tenants are available." /> : <div className="space-y-2">{tenants.map((tenant) => <div key={tenant.id} className="flex items-center justify-between gap-3 rounded-xl border border-slate-200 px-3 py-3"><div><strong className="block text-sm text-slate-900">{tenant.displayName}</strong><span className="mt-1 block text-xs text-slate-500">{tenant.id} · {tenant.state}</span></div><div className="flex items-center gap-2">{tenant.isDefault ? <span className="rounded-full bg-amber-100 px-2 py-0.5 text-xs font-semibold text-amber-800">Default</span> : null}<button className="button" type="button" onClick={() => navigate("/admin/members")}>Manage members</button></div></div>)}</div>}
        </Card>
      </div>
      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </PageFrame>
  );
}
