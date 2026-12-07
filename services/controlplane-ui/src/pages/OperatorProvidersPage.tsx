import React, { useEffect, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import type { CatalogOffering, OfferingAccessRequest, ProviderApplication, ProviderSummary } from "../client";
import { client } from "../lib/api";

type OperatorTab = "providers" | "requests" | "offerings";

function tabForPath(pathname: string): OperatorTab {
  if (pathname.includes("/requests")) return "requests";
  if (pathname.includes("/offerings")) return "offerings";
  return "providers";
}

export function OperatorProvidersPage(props: { pathname: string }): React.JSX.Element {
  const tab = tabForPath(props.pathname);
  const [providers, setProviders] = useState<ProviderSummary[]>([]);
  const [applications, setApplications] = useState<ProviderApplication[]>([]);
  const [offeringAccessRequests, setOfferingAccessRequests] = useState<OfferingAccessRequest[]>([]);
  const [catalog, setCatalog] = useState<CatalogOffering[]>([]);
  const [savedCatalog, setSavedCatalog] = useState<CatalogOffering[]>([]);
  const [offeringAccessError, setOfferingAccessError] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [workingID, setWorkingID] = useState("");

  async function load(): Promise<void> {
    const [providersResult, applicationsResult, catalogResult, offeringAccessResult] = await Promise.allSettled([
      client.listOperatorProviders(),
      client.listProviderApplications(),
      client.listOfferingCatalog(),
      client.listOperatorOfferingAccessRequests()
    ]);
    if (providersResult.status !== "fulfilled") throw providersResult.reason;
    if (applicationsResult.status !== "fulfilled") throw applicationsResult.reason;
    if (catalogResult.status !== "fulfilled") throw catalogResult.reason;
    setProviders(providersResult.value);
    setApplications(applicationsResult.value);
    setCatalog(catalogResult.value);
    setSavedCatalog(catalogResult.value);
    if (offeringAccessResult.status === "fulfilled") {
      setOfferingAccessRequests(offeringAccessResult.value);
      setOfferingAccessError("");
    } else {
      setOfferingAccessRequests([]);
      setOfferingAccessError("Offering access requests are temporarily unavailable.");
    }
  }

  async function reviewOfferingAccess(request: OfferingAccessRequest, status: "approved" | "rejected"): Promise<void> {
    setWorkingID(request.id);
    setError("");
    setMessage("");
    try {
      await client.reviewOperatorOfferingAccessRequest(request.id, { status });
      setMessage(`Offering access ${status}.`);
      await load();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not review offering access request.");
    } finally {
      setWorkingID("");
    }
  }

  useEffect(() => {
    void load().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load operator provider data."));
  }, []);

  async function review(application: ProviderApplication, status: "approved" | "rejected" | "needs-info"): Promise<void> {
    setWorkingID(application.id);
    setError("");
    setMessage("");
    try {
      await client.reviewProviderApplication(application.id, { status });
      setMessage(`Application ${status}.`);
      await load();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not review provider application.");
    } finally {
      setWorkingID("");
    }
  }

  function toggleOffering(item: CatalogOffering): void {
    setCatalog((current) => current.map((entry) => entry.slug === item.slug ? { ...entry, enabled: !entry.enabled } : entry));
  }

  async function saveCatalog(): Promise<void> {
    setWorkingID("catalog");
    setError("");
    setMessage("");
    try {
      const updated = await client.updateOfferingCatalog(catalog.map((item) => ({ slug: item.slug, enabled: item.enabled })));
      setCatalog(updated);
      setSavedCatalog(updated);
      setMessage("Service catalog saved. Provider access follows the enabled services.");
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not save the service catalog.");
    } finally {
      setWorkingID("");
    }
  }

  const catalogDirty = catalog.some((item, index) => item.slug !== savedCatalog[index]?.slug || item.enabled !== savedCatalog[index]?.enabled);

  return <PageFrame title="Operator" eyebrow="OPERATOR" description="Manage providers, provider applications, and the offering catalog for this appliance." pathname={props.pathname} onNavigate={() => undefined} tabs={[]}>
    {error ? <p className="mb-4 text-sm text-red-700">{error}</p> : null}
    {message ? <p className="mb-4 text-sm text-emerald-700">{message}</p> : null}
    {tab === "providers" ? <Card title="Approved providers" subtitle="A provider can exist without an offering claim or Zonity coverage.">
      {providers.length === 0 ? <EmptyState message="No approved providers yet." /> : <div className="space-y-2">{providers.map((provider) => <div key={provider.id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3"><div><strong className="text-sm text-slate-900">{provider.name}</strong><p className="text-xs text-slate-500">{provider.description || "No description"}</p></div><span className="text-xs font-semibold text-slate-500">{provider.active ? "Active" : "Inactive"}</span></div>)}</div>}
    </Card> : null}
    {tab === "requests" ? <div className="space-y-5"><Card title="Provider applications" subtitle="Approve a provider before any provider-scoped data access is granted.">
      {applications.length === 0 ? <EmptyState message="No provider applications." /> : <div className="space-y-3">{applications.map((application) => <div key={application.id} className="rounded-xl border border-slate-200 p-4"><div className="flex items-start justify-between gap-3"><div><strong className="text-sm text-slate-900">{application.business_name}</strong><p className="mt-1 text-sm text-slate-600">{application.description || "No description"}</p><p className="mt-1 text-xs text-slate-500">Applicant {application.applicant_user_id} · {application.status}</p></div><span className="text-xs font-semibold uppercase text-slate-500">{application.status}</span></div>{application.contact_notes ? <p className="mt-3 text-sm text-slate-600">{application.contact_notes}</p> : null}{application.status !== "approved" ? <div className="mt-4 flex flex-wrap gap-2"><button className="button button--primary" type="button" onClick={() => void review(application, "approved")} disabled={workingID === application.id}>Approve</button><button className="button button--secondary" type="button" onClick={() => void review(application, "needs-info")} disabled={workingID === application.id}>Request information</button><button className="button button--secondary" type="button" onClick={() => void review(application, "rejected")} disabled={workingID === application.id}>Reject</button></div> : null}</div>)}</div>}
    </Card><Card title="Offering access requests" subtitle="Providers request individual operator-enabled services. Approve a request before it appears in the provider's active offerings tab.">
      {offeringAccessError ? <p className="text-sm text-red-700">{offeringAccessError}</p> : offeringAccessRequests.length === 0 ? <EmptyState message="No offering access requests." /> : <div className="space-y-3">{offeringAccessRequests.map((request) => <div key={request.id} className="rounded-xl border border-slate-200 p-4"><div className="flex items-start justify-between gap-3"><div><strong className="text-sm text-slate-900">{request.provider_name || request.provider_id}</strong><p className="mt-1 text-sm text-slate-600">{request.catalog_slug}</p><p className="mt-1 text-xs text-slate-500">Requested by {request.requested_by} · {request.status}</p>{request.review_reason ? <p className="mt-2 text-sm text-slate-600">{request.review_reason}</p> : null}</div><span className="text-xs font-semibold uppercase text-slate-500">{request.status}</span></div>{request.status === "pending" ? <div className="mt-4 flex flex-wrap gap-2"><button className="button button--primary" type="button" onClick={() => void reviewOfferingAccess(request, "approved")} disabled={workingID === request.id}>Approve</button><button className="button button--secondary" type="button" onClick={() => void reviewOfferingAccess(request, "rejected")} disabled={workingID === request.id}>Reject</button></div> : null}</div>)}</div>}
    </Card></div> : null}
    {tab === "offerings" ? <Card title="Platform offerings" subtitle="Enable a catalog offering before providers can request participation. All changes are saved together; disabled services cannot be claimed or discovered.">
      {catalog.length === 0 ? <EmptyState message="No platform offerings are available." /> : <><div className="space-y-3">{catalog.map((item) => <div key={item.slug} className="flex items-center justify-between rounded-xl border border-slate-200 px-4 py-3"><div><strong className="text-sm text-slate-900">{item.name}</strong><p className="text-sm text-slate-600">{item.description}</p><p className="mt-1 font-mono text-xs text-slate-500">{item.slug}</p></div><button className={item.enabled ? "button button--secondary" : "button button--primary"} type="button" onClick={() => toggleOffering(item)} disabled={workingID === "catalog"} aria-label={`${item.enabled ? "Disable" : "Enable"} ${item.name}`}>{item.enabled ? "Disable" : "Enable"}</button></div>)}</div><div className="mt-5 flex items-center justify-between gap-3 border-t border-slate-200 pt-4"><p className="text-sm text-slate-500">{catalogDirty ? "Unsaved changes" : "Catalog is up to date"}</p><button className="button button--primary" type="button" onClick={() => void saveCatalog()} disabled={!catalogDirty || workingID === "catalog"}>Save service catalog</button></div></>}
    </Card> : null}
  </PageFrame>;
}
