import React, { FormEvent, useEffect, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import type { ProviderMembership, ProviderSummary } from "../client";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";

export function ProviderPage(props: { pathname: string }): React.JSX.Element {
  const [providers, setProviders] = useState<ProviderSummary[]>([]);
  const [selectedID, setSelectedID] = useState("");
  const [members, setMembers] = useState<ProviderMembership[]>([]);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [userID, setUserID] = useState("");
  const [role, setRole] = useState<"admin" | "operator">("operator");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function loadProviders(): Promise<void> {
    const items = await client.listProviders();
    setProviders(items);
    setSelectedID((current) => current || items[0]?.id || "");
  }

  async function loadMembers(providerID: string): Promise<void> {
    if (!providerID) {
      setMembers([]);
      return;
    }
    setMembers(await client.listProviderMembers(providerID));
  }

  useEffect(() => {
    void loadProviders().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load providers."));
  }, []);

  useEffect(() => {
    void loadMembers(selectedID).catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load provider members."));
  }, [selectedID]);

  async function createProvider(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setWorking(true);
    setError("");
    setMessage("");
    try {
      const item = await client.createProvider({ name: name.trim(), description: description.trim() });
      setName("");
      setDescription("");
      setSelectedID(item.id);
      setMessage(`Provider ${item.name} created.`);
      await loadProviders();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not create provider.");
    } finally {
      setWorking(false);
    }
  }

  async function addMember(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (!selectedID) return;
    setWorking(true);
    setError("");
    setMessage("");
    try {
      await client.addProviderMember(selectedID, { user_id: userID.trim(), role });
      setUserID("");
      setMessage("Provider membership saved.");
      await loadMembers(selectedID);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not save provider membership.");
    } finally {
      setWorking(false);
    }
  }

  const selected = providers.find((item) => item.id === selectedID);
  return (
    <PageFrame
      title="Providers"
      eyebrow="Provider workspace"
      description="Manage independent provider organizations, provider users, and their future offering workflows."
      pathname={props.pathname}
      onNavigate={navigate}
      tabs={[{ label: "Providers", path: "/provider" }]}
    >
      <div className="grid gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(0,1.35fr)]">
        <Card title="Create provider" subtitle="Provider onboarding does not require a customer or Zonity.">
          <form onSubmit={(event) => void createProvider(event)} className="space-y-3">
            <label className="block text-sm font-semibold text-slate-700">Provider name<input className={fieldClass} value={name} onChange={(event) => setName(event.target.value)} required maxLength={160} /></label>
            <label className="block text-sm font-semibold text-slate-700">Description <span className="font-normal text-slate-400">(optional)</span><textarea className={fieldClass} value={description} onChange={(event) => setDescription(event.target.value)} maxLength={2000} rows={3} /></label>
            <button className="button button--primary" type="submit" disabled={working}>Create provider</button>
          </form>
        </Card>
        <Card title="Provider organizations" subtitle="Select a provider to manage its provider-scoped members.">
          {providers.length === 0 ? <EmptyState message="No providers are available yet." /> : <div className="space-y-2">{providers.map((item) => <button key={item.id} type="button" onClick={() => setSelectedID(item.id)} className={`w-full rounded-xl border px-3 py-3 text-left ${item.id === selectedID ? "border-blue-500 bg-blue-50" : "border-slate-200 bg-white"}`}><strong className="block text-sm text-slate-900">{item.name}</strong><span className="mt-1 block text-xs text-slate-500">{item.description || "No description"}</span></button>)}</div>}
        </Card>
      </div>
      {selected ? <Card title={`${selected.name} members`} subtitle="Membership is explicitly tied to this provider.">
        <form onSubmit={(event) => void addMember(event)} className="grid gap-3 md:grid-cols-[minmax(0,1fr)_10rem_auto] md:items-end">
          <label className="block text-sm font-semibold text-slate-700">Appliance user ID<input className={fieldClass} value={userID} onChange={(event) => setUserID(event.target.value)} placeholder="32-character user ID" required pattern="[0-9a-fA-F]{32}" /></label>
          <label className="block text-sm font-semibold text-slate-700">Role<select className={fieldClass} value={role} onChange={(event) => setRole(event.target.value as "admin" | "operator")}><option value="operator">Operator</option><option value="admin">Admin</option></select></label>
          <button className="button button--primary" type="submit" disabled={working}>Save member</button>
        </form>
        {members.length === 0 ? <EmptyState message="No provider members yet." /> : <div className="mt-4 space-y-2">{members.map((member) => <div key={`${member.provider_id}-${member.user_id}`} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3 text-sm"><span className="font-mono text-xs text-slate-600">{member.user_id}</span><span className="rounded-full bg-slate-100 px-2 py-1 text-xs font-semibold text-slate-700">{member.role}</span></div>)}</div>}
      </Card> : null}
      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </PageFrame>
  );
}
