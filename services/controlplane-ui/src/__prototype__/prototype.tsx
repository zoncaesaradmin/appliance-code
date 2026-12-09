import React, { useEffect, useRef, useState } from "react";
import { ProviderList } from "../offerings/ProviderList";
import { OfferingMetrics, OfferingStatisticsDetail, type ProviderOfferingStatistics } from "../offerings/ProviderStatistics";

type Kind = "water" | "laundry";
type Provider = { id: string; name: string; kind: Kind; available: boolean; price: number };
type Draft = { address: string; slot: string; quantity: number };
type Request = Draft & { id: string; provider: Provider; status: Stage; receivedAt: number };
type Screen = "offerings" | "providers" | "form" | "review" | "confirmation" | "activity" | "tracking" | "dashboard" | "statistics" | "work" | "detail";
type Stage = "Requested" | "Confirmed" | "Completed";
type Route = {
  screen: Screen;
  kind?: Kind;
  providerID?: string;
  draftID?: number;
  requestID?: string;
  business?: string;
  filter?: Kind;
  stage?: Stage;
  visible?: number;
  scroll?: number;
};

const names: Record<Kind, string> = { water: "Water cans", laundry: "Laundry" };
const kinds: Kind[] = ["water", "laundry"];
const stages: { value: Stage; label: string }[] = [
  { value: "Requested", label: "Needs attention" },
  { value: "Confirmed", label: "In progress" },
  { value: "Completed", label: "History" }
];
const providers: Provider[] = [
  { id: "clear", name: "Clear Water", kind: "water", available: true, price: 50 },
  { id: "spring", name: "Spring Water", kind: "water", available: false, price: 55 },
  { id: "lake", name: "Lake Services", kind: "water", available: true, price: 45 },
  { id: "fresh", name: "Fresh Laundry", kind: "laundry", available: true, price: 120 },
  { id: "lake", name: "Lake Services", kind: "laundry", available: true, price: 130 },
  { id: "neat", name: "Neat Laundry", kind: "laundry", available: true, price: 150 }
];
const businesses = new Map(providers.map(({ id, name }) => [id, name]));
const initial: Route = { screen: "offerings" };
const pageSize = 2;

function sampleStatistics(kind: Kind, requests: Request[], now = new Date()): ProviderOfferingStatistics {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
  const month = new Date(now.getFullYear(), now.getMonth(), 1).getTime();
  const countStatus = (status: Stage) => requests.filter((request) => request.status === status).length;
  const completed = countStatus("Completed");
  const metrics = {
    today: { id: "today", label: "Received today", value: requests.filter((request) => request.receivedAt >= today).length },
    month: { id: "month", label: "Received this month", value: requests.filter((request) => request.receivedAt >= month).length },
    total: { id: "total", label: "Total received", value: requests.length },
    pending: { id: "pending", label: "Pending", value: requests.length - completed },
    completed: { id: "completed", label: "Completed", value: completed }
  };
  return {
    reportingTimeZone: new Intl.DateTimeFormat().resolvedOptions().timeZone,
    summary: [metrics.today, metrics.pending, metrics.completed],
    groups: [
      { id: "volume", title: kind === "water" ? "Delivery orders" : "Pickup requests", metrics: [metrics.today, metrics.month, metrics.total, metrics.pending] },
      { id: "statuses", title: "By status", metrics: [
        { id: "requested", label: "Awaiting confirmation", value: countStatus("Requested") },
        { id: "confirmed", label: kind === "water" ? "Delivery confirmed" : "Pickup confirmed", value: countStatus("Confirmed") },
        metrics.completed
      ] }
    ]
  };
}

export function Prototype() {
  const [route, setRoute] = useState<Route>(initial);
  const [drafts, setDrafts] = useState<Record<number, Draft>>({});
  const [requests, setRequests] = useState<Request[]>([]);
  const nextDraft = useRef(0);
  const submitted = useRef(new Map<number, string>());
  const historyRoutes = useRef<Route[]>([]);
  const [error, setError] = useState("");
  const { screen, kind, draftID, business = "", filter, stage = "Requested", visible = pageSize } = route;
  const provider = providers.find((candidate) => candidate.kind === kind && candidate.id === route.providerID);
  const draft = draftID === undefined ? undefined : drafts[draftID];
  const item = requests.find((request) => request.id === route.requestID);
  const active = requests.filter((request) => request.status !== "Completed");
  const businessRequests = requests.filter((request) => request.provider.id === business);
  const relevant = businessRequests.filter((request) => request.status === stage && (!filter || request.provider.kind === filter));
  const matched = providers.filter((candidate) => candidate.kind === kind);
  const providerMode = screen === "dashboard" || screen === "statistics" || screen === "work" || screen === "detail";

  useEffect(() => {
    // Only indexes enter browser history. Drafts and request data stay in memory.
    historyRoutes.current = [initial];
    window.history.replaceState({ offeringPrototype: 0 }, "", window.location.pathname);
    const back = (event: PopStateEvent) => {
      setRoute(historyRoutes.current[event.state?.offeringPrototype] ?? initial);
      setError("");
    };
    window.addEventListener("popstate", back);
    return () => window.removeEventListener("popstate", back);
  }, []);

  useEffect(() => {
    if (window.scrollY !== (route.scroll ?? 0)) window.scrollTo(0, route.scroll ?? 0);
  }, [route]);

  function go(next: Route, replace = false) {
    const current = window.history.state?.offeringPrototype as number | undefined;
    if (current !== undefined) historyRoutes.current[current] = { ...route, scroll: window.scrollY };
    const index = replace && current !== undefined ? current : historyRoutes.current.length;
    historyRoutes.current[index] = next;
    if (replace) window.history.replaceState({ offeringPrototype: index }, "", `#${next.screen}`);
    else window.history.pushState({ offeringPrototype: index }, "", `#${next.screen}`);
    setRoute(next);
    setError("");
  }

  function choose(candidate: Provider) {
    const id = ++nextDraft.current;
    setDrafts((current) => ({ ...current, [id]: { address: "", slot: "", quantity: 1 } }));
    go({ screen: "form", kind: candidate.kind, providerID: candidate.id, draftID: id, visible });
  }

  function edit(patch: Partial<Draft>) {
    if (draftID !== undefined) setDrafts((current) => ({ ...current, [draftID]: { ...current[draftID], ...patch } }));
  }

  function review(event: React.FormEvent) {
    event.preventDefault();
    if (!draft || !draft.address.trim() || !draft.slot.trim() || !Number.isInteger(draft.quantity) || draft.quantity < 1 || draft.quantity > 100) {
      setError("Enter an address, a time and a valid quantity.");
      return;
    }
    go({ ...route, screen: "review" });
  }

  function submit() {
    if (!provider || !draft || draftID === undefined) return;
    const existing = submitted.current.get(draftID);
    if (existing) {
      go({ screen: "confirmation", requestID: existing }, true);
      return;
    }
    if (!navigator.onLine) { setError("Reconnect before submitting."); return; }
    const id = `DEMO-${submitted.current.size + 1}`;
    submitted.current.set(draftID, id);
    const request: Request = { ...draft, id, provider, status: "Requested", receivedAt: Date.now() };
    setRequests((current) => [...current, request]);
    go({ screen: "confirmation", requestID: id }, true);
  }

  function advance(request: Request, status: Stage) {
    if (!navigator.onLine) { setError("Reconnect before updating the request."); return; }
    setRequests((current) => current.map((entry) => entry.id === request.id && entry.status === request.status ? { ...entry, status } : entry));
    setError("");
  }

  function showWork(offering?: Kind) {
    go({ screen: "work", business, filter: offering });
  }

  function openRequest(request: Request) {
    go({ ...route, screen: providerMode ? "detail" : "tracking", requestID: request.id });
  }

  function requestList(items: Request[]) {
    return <ul>{items.map((request) => <li className="card" key={request.id}>
      <strong>{names[request.provider.kind]} · {request.provider.name}</strong>
      <span>{request.id} · {request.status}</span>
      <button onClick={() => openRequest(request)}>Open request {request.id}</button>
    </li>)}</ul>;
  }

  let content: React.ReactNode;
  switch (screen) {
    case "offerings":
      content = <>
        <h1>Offerings</h1><p>Lakeview zonity</p>
        {active.length === 1 && <button onClick={() => openRequest(active[0])}>Track {active[0].id}</button>}
        {active.length > 1 && <button onClick={() => go({ screen: "activity" })}>View {active.length} active requests</button>}
        <div className="cards">{kinds.map((value) => (
          <button className="card" key={value} onClick={() => go({ screen: "providers", kind: value })}>
            <strong>{names[value]}</strong><span>Choose a provider ›</span>
          </button>
        ))}</div>
      </>;
      break;
    case "providers":
      content = <>
        <button onClick={() => window.history.back()}>‹ Offerings</button>
        <h1>{names[kind!]}</h1><p>Lakeview zonity</p>
        <ProviderList providers={matched.slice(0, visible).map((candidate) => ({
          id: candidate.id,
          name: candidate.name,
          availability: candidate.available ? "Available" : "Temporarily unavailable",
          details: candidate.available ? [`₹${candidate.price}${kind === "water" ? " per can" : " estimate"}`] : undefined,
          onChoose: candidate.available ? () => choose(candidate) : undefined
        }))} loading={false} hasMore={visible < matched.length}
          onLoadMore={() => go({ ...route, visible: visible + pageSize, scroll: window.scrollY }, true)}
          onRetry={() => undefined} />
      </>;
      break;
    case "form":
      if (provider && draft) content = <>
        <button onClick={() => window.history.back()}>‹ Providers</button>
        <h1>{names[provider.kind]}</h1><p>Provider: <strong>{provider.name}</strong></p>
        {submitted.current.has(draftID!) ? (
          <button onClick={submit}>View submitted request</button>
        ) : (
          <form onSubmit={review}>
            <label>{kind === "water" ? "Delivery address" : "Pickup address"}
              <input value={draft.address} onChange={(event) => edit({ address: event.target.value })} required />
            </label>
            <label>{kind === "water" ? "Delivery time" : "Pickup time"}
              <input value={draft.slot} onChange={(event) => edit({ slot: event.target.value })} required />
            </label>
            {kind === "water" && <label>Number of cans
              <input type="number" min="1" max="100" value={draft.quantity} onChange={(event) => edit({ quantity: Number(event.target.value) })} required />
            </label>}
            <button type="submit">Review request</button>
          </form>
        )}
      </>;
      break;
    case "review":
      if (provider && draft) content = <>
        <button onClick={() => window.history.back()}>‹ Edit request</button>
        <h1>Review request</h1><p>{names[provider.kind]} · <strong>{provider.name}</strong></p>
        <p>{draft.address} · {draft.slot}</p>
        <p>{kind === "water" ? `${draft.quantity} cans · ₹${provider.price * draft.quantity}` : `Estimated price ₹${provider.price}`}</p>
        <button onClick={submit}>Submit request</button>
      </>;
      break;
    case "confirmation":
      if (item) content = <>
        <h1>Request sent</h1><p>{item.id} · {item.provider.name}</p>
        <p>{item.status === "Requested" ? "The provider can now respond." : item.status}</p>
        <button onClick={() => openRequest(item)}>Track request</button>
      </>;
      break;
    case "activity":
      content = <><h1>Activity</h1>{requests.length ? requestList(requests) : <p>No requests yet.</p>}</>;
      break;
    case "dashboard":
      content = <>
        <h1>Dashboard</h1>
        {business ? <>
          <button onClick={() => showWork()}>{businessRequests.filter((request) => request.status === "Requested").length} to review</button>
          <div className="cards">{providers.filter((candidate) => candidate.id === business).map((candidate) => {
            const orders = businessRequests.filter((request) => request.provider.kind === candidate.kind);
            return <section className="card" key={candidate.kind}>
              <h2>{names[candidate.kind]}</h2>
              <OfferingMetrics metrics={sampleStatistics(candidate.kind, orders).summary} />
              <button onClick={() => go({ screen: "statistics", business, kind: candidate.kind })}>
                View {names[candidate.kind]} statistics
              </button>
            </section>;
          })}</div>
        </> : <p>Choose a provider to view its work.</p>}
      </>;
      break;
    case "statistics":
      if (kind && providers.some((candidate) => candidate.id === business && candidate.kind === kind)) {
        content = <>
          <button onClick={() => window.history.back()}>‹ Dashboard</button>
          <h1>{names[kind]} statistics</h1>
          <OfferingStatisticsDetail statistics={sampleStatistics(kind, businessRequests.filter((request) => request.provider.kind === kind))} />
          <button onClick={() => showWork(kind)}>View work</button>
        </>;
      }
      break;
    case "work":
      content = <>
        <h1>Work</h1>
        {business ? <>
          <label>Work status<select value={stage} onChange={(event) => go({ ...route, stage: event.target.value as Stage }, true)}>
            {stages.map(({ value, label }) => <option key={value} value={value}>{label}</option>)}
          </select></label>
          <label>Offering<select value={filter ?? ""} onChange={(event) => go({ ...route, filter: (event.target.value || undefined) as Kind | undefined }, true)}>
            <option value="">All offerings</option>
            {providers.filter((candidate) => candidate.id === business).map((candidate) => <option key={candidate.kind} value={candidate.kind}>{names[candidate.kind]}</option>)}
          </select></label>
          {relevant.length ? requestList(relevant) : <p>No requests in this view.</p>}
        </> : <p>Choose a provider to view its work.</p>}
      </>;
      break;
    case "detail":
    case "tracking":
      if (item && (!providerMode || item.provider.id === business)) content = <>
        <button onClick={() => window.history.back()}>‹ Back</button>
        <h1>{item.id}</h1><p>{names[item.provider.kind]} · {item.provider.name}</p>
        <p>{item.address} · {item.slot}</p><p role="status">Status: {item.status}</p>
        {providerMode && item.status === "Requested" && <button onClick={() => advance(item, "Confirmed")}>Confirm request</button>}
        {providerMode && item.status === "Confirmed" && <button onClick={() => advance(item, "Completed")}>Mark completed</button>}
      </>;
      break;
  }

  return <div className="prototype">
    <header><strong>Offering workflows</strong><small>Local prototype · sample data only</small></header>
    <main>
      {providerMode && <label>Provider<select value={business} onChange={(event) => go({
        screen: screen === "dashboard" ? "dashboard" : "work", business: event.target.value
      }, true)}>
        <option value="">Choose a provider</option>
        {[...businesses].map(([id, name]) => <option key={id} value={id}>{name}</option>)}
      </select></label>}
      {content ?? <p>This demo screen is unavailable. Use the navigation to continue.</p>}
      {error && <p role="alert">{error}</p>}
    </main>
    <nav aria-label={providerMode ? "Provider" : "Customer"}>
      {providerMode ? <>
        <button onClick={() => go({ screen: "dashboard", business })}>Dashboard</button>
        <button onClick={() => showWork()}>Work</button>
        <button onClick={() => go(initial)}>Customer view</button>
      </> : <>
        <button onClick={() => go(initial)}>Offerings</button>
        <button onClick={() => go({ screen: "activity" })}>Activity</button>
        <button onClick={() => go({ screen: "dashboard" })}>Provider view</button>
      </>}
    </nav>
  </div>;
}
