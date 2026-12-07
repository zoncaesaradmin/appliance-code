import React, { FormEvent, useEffect, useState } from "react";
import { Card, EmptyState } from "../components";
import type { BusinessTool, CatalogOffering, OfferingAccessRequest, OfferingSummary, ProviderMembership, ProviderSummary, ProviderTool } from "../client";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";

type Tab = "providers" | "users" | "offerings" | "operator-offerings" | "tools" | "tool-catalog";

function tabForPath(pathname: string): Tab {
  if (pathname.includes("/users")) return "users";
  if (pathname.includes("/operator-offerings")) return "operator-offerings";
  if (pathname.includes("/offerings")) return "offerings";
  if (pathname.includes("/tools/catalog")) return "tool-catalog";
  if (pathname.includes("/tools")) return "tools";
  return "providers";
}

export function ProviderPage(props: { pathname: string }): React.JSX.Element {
  const [providers, setProviders] = useState<ProviderSummary[]>([]);
  const [selectedID, setSelectedID] = useState("");
  const [members, setMembers] = useState<ProviderMembership[]>([]);
  const [offerings, setOfferings] = useState<OfferingSummary[]>([]);
  const [accessRequests, setAccessRequests] = useState<OfferingAccessRequest[]>([]);
  const [catalog, setCatalog] = useState<CatalogOffering[]>([]);
  const [tools, setTools] = useState<ProviderTool[]>([]);
  const [platformTools, setPlatformTools] = useState<BusinessTool[]>([]);
  const [providerRole, setProviderRole] = useState("");
  const [businessName, setBusinessName] = useState("");
  const [profileDescription, setProfileDescription] = useState("");
  const [userID, setUserID] = useState("");
  const [role, setRole] = useState<"provider-admin" | "provider-operator" | "provider-viewer">("provider-operator");
  const [zoneID, setZoneID] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [operatorCatalogError, setOperatorCatalogError] = useState("");
  const [toolCatalogError, setToolCatalogError] = useState("");
  const tab = tabForPath(props.pathname);

  async function loadProviderContext(): Promise<void> {
    const context = await client.getProviderContext();
    setProviders(context.providers);
    setSelectedID(context.providers[0]?.id || "");
    setProviderRole(context.role || "");
    const [operatorOfferingsResult, businessToolsResult] = await Promise.allSettled([client.listOperatorOfferings(), client.listBusinessTools()]);
    if (operatorOfferingsResult.status === "fulfilled") {
      setCatalog(operatorOfferingsResult.value);
      setOperatorCatalogError("");
    } else {
      setCatalog([]);
      setOperatorCatalogError("Operator offerings are temporarily unavailable.");
    }
    if (businessToolsResult.status === "fulfilled") {
      setPlatformTools(businessToolsResult.value);
      setToolCatalogError("");
    } else {
      setPlatformTools([]);
      setToolCatalogError("Platform business tools are temporarily unavailable.");
    }
  }

  async function loadSelected(providerID: string): Promise<void> {
    if (!providerID) return;
    const [membersResult, offeringsResult, accessResult] = await Promise.allSettled([
      client.listProviderMembers(providerID),
      client.listOfferings(providerID),
      client.listProviderOfferingAccess(providerID)
    ]);
    setMembers(membersResult.status === "fulfilled" ? membersResult.value : []);
    setOfferings(offeringsResult.status === "fulfilled" ? offeringsResult.value : []);
    setAccessRequests(accessResult.status === "fulfilled" ? accessResult.value : []);
    if (accessResult.status === "rejected") {
      setError("Provider offering access is temporarily unavailable.");
    }
    try {
      setTools(await client.listProviderTools(providerID));
      setToolCatalogError("");
    } catch {
      setTools([]);
      setToolCatalogError("Provider business tools are temporarily unavailable.");
    }
  }

  useEffect(() => {
    void loadProviderContext().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load provider access."));
  }, []);

  useEffect(() => {
    void loadSelected(selectedID).catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load provider data."));
  }, [selectedID]);

  const selected = providers.find((item) => item.id === selectedID);
  const enabledCatalog = catalog.filter((item) => accessRequests.some((request) => request.catalog_slug === item.slug && request.status === "approved" && request.enabled));
  const catalogTools: ProviderTool[] = selected ? tools : platformTools.map((tool) => ({ ...tool, provider_id: "", enabled: false, configuration: {} }));
  const enabledTools = selected ? tools.filter((tool) => tool.enabled) : [];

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

  async function requestOfferingAccess(slug: string): Promise<void> {
    if (!selectedID) return;
    await run(async () => {
      const request = await client.requestProviderOfferingAccess(selectedID, slug);
      setAccessRequests((current) => {
        const existing = current.findIndex((item) => item.catalog_slug === request.catalog_slug);
        if (existing < 0) return [...current, request];
        return current.map((item, index) => index === existing ? request : item);
      });
      setMessage(`${catalog.find((item) => item.slug === slug)?.name || slug} access request sent to the operator.`);
    });
  }

  async function setOfferingEnabled(slug: string, enabled: boolean): Promise<void> {
    if (!selectedID) return;
    await run(async () => {
      const request = await client.setProviderOfferingAccess(selectedID, slug, enabled);
      setAccessRequests((current) => current.map((item) => item.catalog_slug === request.catalog_slug ? request : item));
      setMessage(`${catalog.find((item) => item.slug === slug)?.name || slug} ${enabled ? "enabled" : "disabled"}.`);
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

  async function toggleTool(tool: ProviderTool): Promise<void> {
    if (!selectedID) return;
    await run(async () => {
      await client.setProviderTool(selectedID, tool.tool_id, { enabled: !tool.enabled, configuration: tool.configuration });
      setMessage(`${tool.name} ${tool.enabled ? "disabled" : "enabled"}.`);
      await loadSelected(selectedID);
    });
  }

  async function saveProfile(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    await run(async () => {
      await client.createProvider({ name: businessName.trim(), description: profileDescription.trim() });
      setMessage("Provider profile saved. You can now configure services and tools.");
      await loadProviderContext();
    });
  }

  return (
    <div className="provider-workspace">
      {tab === "providers" && <section className="provider-landing" aria-labelledby="provider-landing-title">
        <p className="provider-landing__eyebrow">Provider</p>
        <h1 id="provider-landing-title">{selected?.name || "Provider workspace"}</h1>
        {!selected ? <Card title="Complete your provider profile" subtitle="Add your business details to start using the provider workspace. No approval is required.">
          <form onSubmit={(event) => void saveProfile(event)} className="space-y-3">
            <label className="block text-sm font-semibold text-slate-700">Business or provider name<input className={fieldClass} value={businessName} onChange={(event) => setBusinessName(event.target.value)} required maxLength={160} /></label>
            <label className="block text-sm font-semibold text-slate-700">Description<textarea className={fieldClass} value={profileDescription} onChange={(event) => setProfileDescription(event.target.value)} rows={3} maxLength={2000} /></label>
            <button className="button button--primary" type="submit" disabled={working}>Save provider profile</button>
          </form>
        </Card> : null}
      </section>}

      {selected && tab === "users" && <Card title={`${selected.name} users`} subtitle="A provider user is explicitly tied to this provider and has a provider-scoped role.">
        <form onSubmit={(event) => void addMember(event)} className="grid gap-3 md:grid-cols-[minmax(0,1fr)_12rem_auto] md:items-end">
          <label className="block text-sm font-semibold text-slate-700">Application user ID<input className={fieldClass} value={userID} onChange={(event) => setUserID(event.target.value)} placeholder="32-character user ID" required pattern="[0-9a-fA-F]{32}" /></label>
          <label className="block text-sm font-semibold text-slate-700">Role<select className={fieldClass} value={role} onChange={(event) => setRole(event.target.value as typeof role)}><option value="provider-admin">Provider admin</option><option value="provider-operator">Provider operator</option><option value="provider-viewer">Provider viewer</option></select></label>
          <button className="button button--primary" type="submit" disabled={working}>Save user</button>
        </form>
        {members.length === 0 ? <EmptyState message="No provider users yet." /> : <div className="mt-4 space-y-2">{members.map((member) => <div key={`${member.provider_id}-${member.user_id}`} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3 text-sm"><span className="font-mono text-xs text-slate-600">{member.user_id}</span><span className="rounded-full bg-slate-100 px-2 py-1 text-xs font-semibold text-slate-700">{member.role}</span></div>)}</div>}
      </Card>}

      {selected && tab === "offerings" && <div className="space-y-5">
        <Card title="Enabled offerings" subtitle="These are the operator-approved services this provider has enabled for its workspace.">
          {operatorCatalogError ? <p className="text-sm text-red-700">{operatorCatalogError}</p> : <>
            {enabledCatalog.length === 0 ? <EmptyState message="No offerings are enabled for this provider yet." /> : <div className="grid gap-4 md:grid-cols-2">{enabledCatalog.map((item) => {
              const access = accessRequests.find((request) => request.catalog_slug === item.slug);
              const configured = offerings.find((offering) => offering.catalog_slug === item.slug);
              return <article key={item.slug} className="relative rounded-2xl border border-slate-200 bg-white p-5">
                <div className="flex items-start justify-between gap-3">
                  <div>
                    <p className="text-xs font-semibold uppercase tracking-[0.14em] text-slate-500">Enabled service</p>
                    <h3 className="mt-2 text-lg font-semibold text-slate-900">{item.name}</h3>
                  </div>
                  <details className="relative shrink-0">
                    <summary className="flex h-9 w-9 cursor-pointer list-none items-center justify-center rounded-full text-lg font-bold leading-none text-slate-500 hover:bg-slate-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-emerald-700" aria-label={`More options for ${item.name}`}><span aria-hidden="true">•••</span></summary>
                    <div className="absolute right-0 z-10 mt-2 w-40 rounded-xl border border-slate-200 bg-white p-1 shadow-lg" role="menu">
                      <button className="w-full rounded-lg px-3 py-2 text-left text-sm font-semibold text-red-700 hover:bg-red-50" type="button" role="menuitem" onClick={() => void setOfferingEnabled(item.slug, false)} disabled={working}>Disable</button>
                    </div>
                  </details>
                </div>
                <p className="mt-3 text-sm leading-6 text-slate-600">{item.description || "No description"}</p>
                <p className="mt-4 font-mono text-xs text-slate-500">{item.slug}</p>
                {access ? <p className="mt-3 text-xs font-semibold text-emerald-700">Approved and enabled for this provider</p> : null}
                {configured ? <>
                  <p className="mt-3 border-t border-slate-100 pt-3 text-xs text-slate-500">Provider configuration: {configured.currency} {configured.price_minor} · {configured.status}</p>
                  <div className="mt-4 flex flex-wrap gap-2"><button className="button button--secondary" type="button" onClick={() => void changeStatus(configured, configured.status === "published" ? "archive" : "publish")} disabled={working}>{configured.status === "published" ? "Archive" : "Publish"}</button><button className="button button--secondary" type="button" onClick={() => void changeStatus(configured, "draft")} disabled={working}>Return to draft</button></div>
                  <form onSubmit={(event) => void addCoverage(event, configured.id)} className="mt-4 flex gap-2"><input className={fieldClass} value={zoneID} onChange={(event) => setZoneID(event.target.value)} placeholder="Geo zone / Zonity ID" required /><button className="button button--secondary" type="submit" disabled={working}>Add coverage</button></form>
                </> : null}
              </article>;
            })}</div>}
            <button className="button button--secondary mt-5" type="button" onClick={() => navigate("/provider/operator-offerings")}>Enable offering <span aria-hidden="true">+</span></button>
          </>}
        </Card>
      </div>}

      {selected && tab === "operator-offerings" && <div className="space-y-5">
        <Card title="Operator offerings" subtitle="Browse every service enabled by the operator. Approved services can be enabled for this provider; other services require approval first.">
          {operatorCatalogError ? <p className="text-sm text-red-700">{operatorCatalogError}</p> : catalog.length === 0 ? <EmptyState message="No offerings are currently enabled by the operator." /> : <div className="grid gap-4 md:grid-cols-2">{catalog.map((item) => {
            const request = accessRequests.find((entry) => entry.catalog_slug === item.slug);
            const approved = request?.status === "approved";
            const pending = request?.status === "pending";
            const enabled = request?.status === "approved" && request.enabled;
            return <article key={item.slug} className="rounded-2xl border border-slate-200 bg-white p-5"><div className="flex items-start justify-between gap-4"><div><strong className="text-sm text-slate-900">{item.name}</strong><p className="mt-1 text-sm text-slate-600">{item.description || "No description"}</p><p className="mt-2 font-mono text-xs text-slate-500">{item.slug}</p>{request?.status === "rejected" && request.review_reason ? <p className="mt-2 text-xs text-red-700">Operator note: {request.review_reason}</p> : null}</div><button className={`relative inline-flex h-7 w-12 shrink-0 items-center rounded-full p-1 transition ${enabled ? "bg-emerald-700" : "bg-slate-300"}`} type="button" role="switch" aria-checked={enabled} aria-label={`${enabled ? "Disable" : "Enable"} ${item.name}`} onClick={() => void setOfferingEnabled(item.slug, !enabled)} disabled={!approved || providerRole !== "provider-admin" || working}><span className={`h-5 w-5 rounded-full bg-white shadow-sm transition ${enabled ? "translate-x-5" : "translate-x-0"}`} /></button></div><div className="mt-4 text-xs font-semibold">{approved ? <span className={enabled ? "text-emerald-700" : "text-slate-500"}>{enabled ? "Enabled for this provider" : "Approved; not enabled"}</span> : pending ? <span className="text-amber-700">Approval pending</span> : providerRole === "provider-admin" ? <button className="button button--primary" type="button" onClick={() => void requestOfferingAccess(item.slug)} disabled={working}>{request?.status === "rejected" ? "Request again" : "Request approval"}</button> : <span className="text-slate-500">Provider admin approval required</span>}</div></article>;
          })}</div>}
          <button className="button button--secondary mt-5" type="button" onClick={() => navigate("/provider/offerings")}>Back to approved offerings</button>
        </Card>
      </div>}

      {tab === "tools" && <Card title={selected ? `${selected.name} business tools` : "Business tools"} subtitle={selected ? "These are the platform tools currently enabled for this provider." : "Business tools become available after you complete your provider profile."}>{toolCatalogError ? <p className="text-sm text-red-700">{toolCatalogError}</p> : <>{enabledTools.length === 0 ? <EmptyState message={selected ? "No business tools are enabled for this provider yet." : "Complete your provider profile to enable business tools."} /> : <div className="space-y-3">{enabledTools.map((tool) => <div key={tool.tool_id} className="flex items-start justify-between gap-4 rounded-xl border border-slate-200 px-4 py-3"><div><strong className="text-sm text-slate-900">{tool.name}</strong><p className="mt-1 text-sm text-slate-600">{tool.description}</p><p className="mt-2 text-xs font-semibold uppercase tracking-[0.12em] text-slate-500">{tool.category} · enabled for this provider</p></div>{selected && providerRole === "provider-admin" ? <button className="button button--secondary" type="button" onClick={() => void toggleTool(tool)} disabled={working} aria-label={`Disable ${tool.name}`}>Disable</button> : <span className="text-xs font-semibold text-slate-500">Provider admin only</span>}</div>)}</div>}<button className="button button--secondary mt-5" type="button" onClick={() => navigate("/provider/tools/catalog")}>View all platform tools</button></>}</Card>}

      {tab === "tool-catalog" && <Card title="Platform business tools" subtitle="Browse every business tool supported by the platform. Provider admins can enable the tools this provider uses.">{toolCatalogError ? <p className="text-sm text-red-700">{toolCatalogError}</p> : catalogTools.length === 0 ? <EmptyState message="No platform business tools are available." /> : <div className="space-y-3">{catalogTools.map((tool) => <div key={tool.tool_id} className="flex items-start justify-between gap-4 rounded-xl border border-slate-200 px-4 py-3"><div><strong className="text-sm text-slate-900">{tool.name}</strong><p className="mt-1 text-sm text-slate-600">{tool.description}</p><p className="mt-2 text-xs font-semibold uppercase tracking-[0.12em] text-slate-500">{tool.category} · {tool.enabled ? "enabled for this provider" : "available to enable"}</p></div>{selected && providerRole === "provider-admin" ? <button className={tool.enabled ? "button button--secondary" : "button button--primary"} type="button" onClick={() => void toggleTool(tool)} disabled={working} aria-label={`${tool.enabled ? "Disable" : "Enable"} ${tool.name}`}>{tool.enabled ? "Disable" : "Enable"}</button> : <span className="text-xs font-semibold text-slate-500">{selected ? "Provider admin only" : "Complete your profile first"}</span>}</div>)}</div>}<button className="button button--secondary mt-5" type="button" onClick={() => navigate("/provider/tools")}>Back to enabled tools</button></Card>}

      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </div>
  );
}
