import React, { FormEvent, useEffect, useMemo, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import type { OfferingSummary, ProviderChannel, ProviderMembership, ProviderSummary, ProviderTool } from "../client";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";

type Tab = "providers" | "users" | "offerings" | "tools" | "channels";

function tabForPath(pathname: string): Tab {
  if (pathname.includes("/users")) return "users";
  if (pathname.includes("/offerings")) return "offerings";
  if (pathname.includes("/tools")) return "tools";
  if (pathname.includes("/channels")) return "channels";
  return "providers";
}

export function ProviderPage(props: { pathname: string }): React.JSX.Element {
  const [providers, setProviders] = useState<ProviderSummary[]>([]);
  const [selectedID, setSelectedID] = useState("");
  const [members, setMembers] = useState<ProviderMembership[]>([]);
  const [offerings, setOfferings] = useState<OfferingSummary[]>([]);
  const [tools, setTools] = useState<ProviderTool[]>([]);
  const [channels, setChannels] = useState<ProviderChannel[]>([]);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [userID, setUserID] = useState("");
  const [role, setRole] = useState<"provider-admin" | "provider-operator" | "provider-viewer">("provider-operator");
  const [offeringName, setOfferingName] = useState("");
  const [offeringDescription, setOfferingDescription] = useState("");
  const [priceMinor, setPriceMinor] = useState("0");
  const [currency, setCurrency] = useState("INR");
  const [zoneID, setZoneID] = useState("");
  const [channelID, setChannelID] = useState("");
  const [secretRef, setSecretRef] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const tab = tabForPath(props.pathname);

  async function loadProviders(): Promise<void> {
    const items = await client.listProviders();
    setProviders(items);
    setSelectedID((current) => current || items[0]?.id || "");
  }

  async function loadSelected(providerID: string): Promise<void> {
    if (!providerID) return;
    const [newMembers, newOfferings, newTools, newChannels] = await Promise.all([
      client.listProviderMembers(providerID),
      client.listOfferings(providerID),
      client.listProviderTools(providerID),
      client.listProviderChannels(providerID)
    ]);
    setMembers(newMembers);
    setOfferings(newOfferings);
    setTools(newTools);
    setChannels(newChannels);
  }

  useEffect(() => {
    void loadProviders().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load providers."));
  }, []);

  useEffect(() => {
    void loadSelected(selectedID).catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load provider data."));
  }, [selectedID]);

  const selected = useMemo(() => providers.find((item) => item.id === selectedID), [providers, selectedID]);

  async function run(action: () => Promise<void>): Promise<void> {
    setWorking(true);
    setError("");
    setMessage("");
    try {
      await action();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "The provider request failed.");
    } finally {
      setWorking(false);
    }
  }

  async function createProvider(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    await run(async () => {
      const item = await client.createProvider({ name: name.trim(), description: description.trim() });
      setName("");
      setDescription("");
      setSelectedID(item.id);
      setMessage(`Provider ${item.name} created. Add a provider user before handing over access.`);
      await loadProviders();
    });
  }

  async function addMember(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (!selectedID) return;
    await run(async () => {
      await client.addProviderMember(selectedID, { user_id: userID.trim(), role });
      setUserID("");
      setMessage("Provider user saved.");
      await loadSelected(selectedID);
    });
  }

  async function createOffering(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (!selectedID) return;
    await run(async () => {
      await client.createOffering(selectedID, { name: offeringName.trim(), description: offeringDescription.trim(), price_minor: Number(priceMinor), currency: currency.trim().toUpperCase(), capabilities: [], availability: {} });
      setOfferingName("");
      setOfferingDescription("");
      setPriceMinor("0");
      setMessage("Offering created as a draft.");
      await loadSelected(selectedID);
    });
  }

  async function changeStatus(item: OfferingSummary, action: "publish" | "archive" | "draft"): Promise<void> {
    if (!selectedID) return;
    await run(async () => {
      await client.setOfferingStatus(selectedID, item.id, action);
      setMessage(`Offering ${action} action completed.`);
      await loadSelected(selectedID);
    });
  }

  async function addCoverage(event: FormEvent<HTMLFormElement>, offeringID: string): Promise<void> {
    event.preventDefault();
    if (!selectedID || !zoneID.trim()) return;
    await run(async () => {
      await client.addOfferingCoverage(selectedID, offeringID, zoneID.trim());
      setZoneID("");
      setMessage("Offering coverage saved.");
    });
  }

  async function addChannel(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (!selectedID) return;
    await run(async () => {
      await client.setProviderChannel(selectedID, { channel_id: channelID.trim(), secret_ref: secretRef.trim(), enabled: true });
      setChannelID("");
      setSecretRef("");
      setMessage("Provider channel saved. The secret reference is not a secret value.");
      await loadSelected(selectedID);
    });
  }

  const tabs = [
    { label: "Providers", path: "/provider" },
    { label: "Users", path: "/provider/users" },
    { label: "Offerings", path: "/provider/offerings" },
    { label: "Tools", path: "/provider/tools" },
    { label: "Channels", path: "/provider/channels" }
  ];

  return (
    <PageFrame title="Provider workspace" eyebrow="Provider" description="Providers are independent of customers and Zonity coverage. Select a provider to manage its users, offerings, tools, and channels." pathname={props.pathname} onNavigate={navigate} tabs={tabs}>
      <Card title="Active provider" subtitle="All provider users, offerings, tools, and channels are scoped to this provider.">
        <select className={fieldClass} value={selectedID} onChange={(event) => setSelectedID(event.target.value)} aria-label="Select provider">
          <option value="">Select a provider</option>
          {providers.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select>
        {!selected && <p className="mt-3 text-sm text-slate-500">Create a provider organization first.</p>}
      </Card>

      {tab === "providers" && <div className="mt-5 grid gap-5 xl:grid-cols-2">
        <Card title="Create provider" subtitle="This does not require a customer or Zonity.">
          <form onSubmit={(event) => void createProvider(event)} className="space-y-3">
            <label className="block text-sm font-semibold text-slate-700">Provider name<input className={fieldClass} value={name} onChange={(event) => setName(event.target.value)} required maxLength={160} /></label>
            <label className="block text-sm font-semibold text-slate-700">Description<textarea className={fieldClass} value={description} onChange={(event) => setDescription(event.target.value)} maxLength={2000} rows={3} /></label>
            <button className="button button--primary" type="submit" disabled={working}>Create provider</button>
          </form>
        </Card>
        <Card title="Provider organizations" subtitle="Provider lifecycle is separate from operator-user administration.">
          {providers.length === 0 ? <EmptyState message="No providers are available yet." /> : <div className="space-y-2">{providers.map((item) => <button key={item.id} type="button" onClick={() => setSelectedID(item.id)} className={`w-full rounded-xl border px-3 py-3 text-left ${item.id === selectedID ? "border-blue-500 bg-blue-50" : "border-slate-200 bg-white"}`}><strong className="block text-sm text-slate-900">{item.name}</strong><span className="mt-1 block text-xs text-slate-500">{item.description || "No description"}</span></button>)}</div>}
        </Card>
      </div>}

      {selected && tab === "users" && <Card title={`${selected.name} users`} subtitle="A provider user is explicitly tied to this provider and has a provider-scoped role.">
        <form onSubmit={(event) => void addMember(event)} className="grid gap-3 md:grid-cols-[minmax(0,1fr)_12rem_auto] md:items-end">
          <label className="block text-sm font-semibold text-slate-700">Application user ID<input className={fieldClass} value={userID} onChange={(event) => setUserID(event.target.value)} placeholder="32-character user ID" required pattern="[0-9a-fA-F]{32}" /></label>
          <label className="block text-sm font-semibold text-slate-700">Role<select className={fieldClass} value={role} onChange={(event) => setRole(event.target.value as typeof role)}><option value="provider-admin">Provider admin</option><option value="provider-operator">Provider operator</option><option value="provider-viewer">Provider viewer</option></select></label>
          <button className="button button--primary" type="submit" disabled={working}>Save user</button>
        </form>
        {members.length === 0 ? <EmptyState message="No provider users yet." /> : <div className="mt-4 space-y-2">{members.map((member) => <div key={`${member.provider_id}-${member.user_id}`} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3 text-sm"><span className="font-mono text-xs text-slate-600">{member.user_id}</span><span className="rounded-full bg-slate-100 px-2 py-1 text-xs font-semibold text-slate-700">{member.role}</span></div>)}</div>}
      </Card>}

      {selected && tab === "offerings" && <div className="space-y-5">
        <Card title="Create offering" subtitle="New offerings start as drafts and can be published independently of coverage.">
          <form onSubmit={(event) => void createOffering(event)} className="grid gap-3 md:grid-cols-2">
            <label className="block text-sm font-semibold text-slate-700">Name<input className={fieldClass} value={offeringName} onChange={(event) => setOfferingName(event.target.value)} required maxLength={160} /></label>
            <label className="block text-sm font-semibold text-slate-700">Currency<input className={fieldClass} value={currency} onChange={(event) => setCurrency(event.target.value)} required maxLength={3} /></label>
            <label className="block text-sm font-semibold text-slate-700">Price in minor units<input className={fieldClass} type="number" min="0" value={priceMinor} onChange={(event) => setPriceMinor(event.target.value)} required /></label>
            <label className="block text-sm font-semibold text-slate-700 md:col-span-2">Description<textarea className={fieldClass} value={offeringDescription} onChange={(event) => setOfferingDescription(event.target.value)} rows={3} /></label>
            <button className="button button--primary md:col-span-2" type="submit" disabled={working}>Create draft offering</button>
          </form>
        </Card>
        {offerings.length === 0 ? <EmptyState message="No offerings yet." /> : offerings.map((item) => <Card key={item.id} title={item.name} subtitle={`${item.currency} ${item.price_minor} · version ${item.version} · ${item.status}`}>
          <p className="text-sm text-slate-600">{item.description || "No description"}</p>
          <div className="mt-4 flex flex-wrap gap-2"><button className="button button--secondary" type="button" onClick={() => void changeStatus(item, item.status === "published" ? "archive" : "publish")} disabled={working}>{item.status === "published" ? "Archive" : "Publish"}</button><button className="button button--secondary" type="button" onClick={() => void changeStatus(item, "draft")} disabled={working}>Return to draft</button></div>
          <form onSubmit={(event) => void addCoverage(event, item.id)} className="mt-4 flex gap-2"><input className={fieldClass} value={zoneID} onChange={(event) => setZoneID(event.target.value)} placeholder="Geo zone / Zonity ID" required /><button className="button button--secondary" type="submit" disabled={working}>Add coverage</button></form>
        </Card>)}
      </div>}

      {selected && tab === "tools" && <Card title={`${selected.name} tools`} subtitle="Tool state is provider-owned and does not grant provider authority by itself.">{tools.length === 0 ? <EmptyState message="No provider tools configured." /> : <div className="space-y-2">{tools.map((tool) => <div key={tool.tool_id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3"><span className="font-mono text-sm">{tool.tool_id}</span><span className="text-sm text-slate-600">{tool.enabled ? "Enabled" : "Disabled"}</span></div>)}</div>}</Card>}

      {selected && tab === "channels" && <Card title={`${selected.name} channels`} subtitle="Provider channels declare the provider audience and reference protected secret material by name."><form onSubmit={(event) => void addChannel(event)} className="grid gap-3 md:grid-cols-3 md:items-end"><label className="block text-sm font-semibold text-slate-700">Channel ID<input className={fieldClass} value={channelID} onChange={(event) => setChannelID(event.target.value)} placeholder="provider-whatsapp-main" required /></label><label className="block text-sm font-semibold text-slate-700">Secret reference<input className={fieldClass} value={secretRef} onChange={(event) => setSecretRef(event.target.value)} placeholder="provider-whatsapp-main-secret" required /></label><button className="button button--primary" type="submit" disabled={working}>Save channel</button></form>{channels.length === 0 ? <EmptyState message="No provider channels configured." /> : <div className="mt-4 space-y-2">{channels.map((channel) => <div key={channel.channel_id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3 text-sm"><span>{channel.channel_id}</span><span className="text-slate-500">{channel.audience} · {channel.enabled ? "enabled" : "disabled"}</span></div>)}</div>}</Card>}

      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </PageFrame>
  );
}
