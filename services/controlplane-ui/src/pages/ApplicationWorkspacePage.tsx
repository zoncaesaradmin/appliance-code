import { CustomerBills, customerBillsPath } from "../offerings/monthly-fee/CustomerBills";
import React, { useCallback, useEffect, useRef, useState } from "react";
import { Card, LocationMap, PageFrame } from "../components";
import { Icon } from "../components/Icon";
import { navigate } from "../lib/navigate";
import type { ActiveMembership, MembershipType, NearbyZone } from "../lib/applicationAuth";

import { useNearbyDiscovery, type GeoLocation, type ZonityJoinResult } from "../workspaces/customer/useNearbyDiscovery";
import { offeringModules } from "../offerings/registry";
import { ResourceState } from "../platform/components/AsyncFeedback";
import { ResourceLink } from "../platform/ResourceLink";
import { CustomerOfferingContext, selectedMembership, useCustomerMemberships, zonityKey, type CustomerZonitySelection } from "../workspaces/customer/OfferingContext";
import { membershipTypeLabels } from "../workspaces/customer/MembershipStatus";
import { customerJoinResultPath, customerMembershipStatusPath, isCustomerOfferingsHome } from "../workspaces/customer/routes";
import { CustomerCart, CustomerMenu, CustomerMenus } from "../workspaces/commerce/CustomerMenu";
import { OrderList } from "../workspaces/commerce/Orders";
import { CustomerDashboard } from "../workspaces/customer/CustomerDashboard";
import { ActiveOrderSummary } from "../workspaces/customer/ActiveOrderSummary";
import { WorkspaceNotifications, WorkspaceSettings } from "../platform/components/WorkspaceAccountPages";
import "../platform/components/workspace-dialog.css";
import "../workspaces/customer/offerings.css";

function zonityLabel(membership: ActiveMembership) {
  return membership.membership_type ? `${membership.name} · ${membershipTypeLabels[membership.membership_type]}` : membership.name;
}

function nearbyZoneLocationLabel(zone: NearbyZone) {
  return zone.inside_boundary ? "This location is inside this zonity" : `${zone.distance_km.toFixed(1)} km from center`;
}

function MembershipTypeField(props: { value: MembershipType; onChange: (value: MembershipType) => void; disabled: boolean }) {
  return <label className="workspace-field">Membership type
    <select className="workspace-input" value={props.value} disabled={props.disabled} onChange={(event) => props.onChange(event.target.value as MembershipType)}>
      <option value="resident">{membershipTypeLabels.resident}</option>
      <option value="non_resident">{membershipTypeLabels.non_resident}</option>
    </select>
  </label>;
}

function formatLocation(location: GeoLocation): string {
  const coordinates = `${location.latitude.toFixed(4)}°, ${location.longitude.toFixed(4)}°`;
  return location.accuracy && Number.isFinite(location.accuracy) ? `${coordinates} · accuracy about ${Math.round(location.accuracy)} m` : coordinates;
}

/**
 * First application PWA shell. Business screens can be added here without
 * changing the operator console route tree or its API contracts.
 */
export function ApplicationWorkspacePage(props: {
  pathname: string;
  authenticated?: boolean;
  layout?: (content: React.JSX.Element, selection: CustomerZonitySelection) => React.JSX.Element;
}): React.JSX.Element {
  const [selection, setSelection] = useState<CustomerZonitySelection>({ key: "" });
  const [joinResult, setJoinResult] = useState<ZonityJoinResult>();
  function finishJoin(result: ZonityJoinResult) {
    setJoinResult(result);
    if (result.status === "approved") setSelection({ key: "", preferredZoneID: result.zoneID });
    navigate(customerJoinResultPath, true);
  }
  const selectZonity = useCallback((key: string) => setSelection({ key }), []);
  const content = renderPage();
  return props.layout ? props.layout(content, selection) : content;

  function renderPage() {
    if (props.pathname === customerBillsPath) return <CustomerBills />;
    const module = offeringModules.resolve(props.pathname);
    if (module?.Component && module.customerScope === "account") return <module.Component pathname={props.pathname} />;
    if (module?.Component) return <CustomerOfferingPage Component={module.Component} pathname={props.pathname} selection={selection} onSelectZonity={selectZonity} />;
    const commercePage = props.pathname === "/app/cart" ? CustomerCart : /^\/app\/offerings\/[a-z][a-z0-9-]*$/.test(props.pathname) ? CustomerMenu : undefined;
    if (commercePage) return <CustomerOfferingPage key={props.pathname} Component={commercePage} pathname={props.pathname} selection={selection} onSelectZonity={selectZonity} />;
    if (module) return <section><h1>Offering page not found</h1><a href="/app">Application home</a></section>;
    if (props.pathname === "/app/discover") {
      return <NearbyDiscoveryPage onJoined={finishJoin} />;
    }
    if (props.pathname === customerJoinResultPath && joinResult) return <ApplicationJoinResult result={joinResult} />;
    if (props.pathname === customerMembershipStatusPath || props.pathname === customerJoinResultPath) return <MyZonitiesPage onJoined={finishJoin} />;
    if (props.pathname === "/app/activity") return <OrderList />;
    if (["/", "/app", "/app/", "/app/login"].includes(props.pathname)) return <CustomerDashboard />;
    if (props.pathname === "/app/account") return <ApplicationProfilePage signedIn={props.authenticated === true} />;
    if (props.pathname === "/app/notifications") return <WorkspaceNotifications />;
    if (props.pathname === "/app/settings") return <WorkspaceSettings />;
    // The router renders the workspace at the host root before replacing it with /app.
    if (isCustomerOfferingsHome(props.pathname)) {
      return <ApplicationLandingPage selection={selection} onSelectZonity={selectZonity} onJoined={finishJoin} />;
    }
    return <section className="mobile-workspace__page"><h1>Page not found</h1><ResourceLink href="/app/offerings">Back to offerings</ResourceLink></section>;
  }
}

function CustomerOfferingPage(props: { Component: React.ComponentType<{ pathname: string }>; pathname: string; selection: CustomerZonitySelection; onSelectZonity: (key: string) => void }) {
  const membership = useCustomerMemberships();
  const memberships = membership.data?.memberships;
  const selected = selectedMembership(memberships, props.selection);
  return <section className="mobile-workspace__page">
    <ResourceState {...membership} label="zonity memberships" />
    {memberships && !membership.error && (selected
      ? <>
        {props.Component === CustomerMenu && <div className="customer-offerings__scope">
          <div className="workspace-scope"><span className="workspace-scope__label">Your locality</span><strong className="workspace-scope__name">{selected.name}</strong></div>
          <ResourceLink className="workspace-inline-link" href="/app/offerings">Back to offerings</ResourceLink>
        </div>}
        <CustomerOfferingContext membership={selected}><props.Component key={zonityKey(selected)} pathname={props.pathname} /></CustomerOfferingContext>
      </>
      : <div className="mobile-workspace__section"><h1>Choose a zonity</h1>
        {memberships.length ? <label className="workspace-field">Zonity<select className="workspace-input" value="" onChange={(event) => props.onSelectZonity(event.target.value)}><option value="">Choose a zonity</option>{memberships.map((item) => <option key={zonityKey(item)} value={zonityKey(item)}>{zonityLabel(item)}</option>)}</select></label> : <p>Join a zonity to use offerings.</p>}
        <ResourceLink className="button button--secondary" href="/app/offerings">Back to offerings</ResourceLink>
      </div>)}
  </section>;
}

function ApplicationJoinResult({ result }: { result: ZonityJoinResult }) {
  const membership = useCustomerMemberships();
  const announcement = useRef<HTMLParagraphElement>(null);
  const joined = !membership.error && membership.data?.memberships.some(item => item.zone_id === result.zoneID &&
    (!result.membershipType || result.membershipType === item.membership_type));
  const type = result.membershipType && membershipTypeLabels[result.membershipType].toLowerCase();
  const messages = {
    approved: `You joined ${result.name}.`,
    pending: `Your request to join ${result.name}${type ? ` as a ${type}` : ""} is awaiting approval.`,
    rejected: `Your request to join ${result.name} was declined.`
  };
  const status = result.status === "pending" && joined ? "approved" : result.status;
  useEffect(() => { announcement.current?.focus(); }, [result]);
  return <section className="mobile-workspace__page">
    <h1 className="sr-only">Join result</h1>
    <p ref={announcement} role="status" tabIndex={-1}>{messages[status]}</p>
    {result.status === "approved" && !joined && <>
      {membership.error && <ResourceState {...membership} label="zonity memberships" />}
      {membership.data && !membership.refreshing && !membership.error && <div>
        <button className="button button--secondary" type="button" onClick={() => void membership.retry()}>Refresh zonity memberships</button>
      </div>}
    </>}
  </section>;
}

function ApplicationLandingPage({ selection, onSelectZonity, onJoined }: {
  selection: CustomerZonitySelection;
  onSelectZonity: (key: string) => void;
  onJoined: (result: ZonityJoinResult) => void;
}): React.JSX.Element {
  const membership = useCustomerMemberships();
  const [joinDialogOpen, setJoinDialogOpen] = useState(false);
  const memberships = membership.data?.memberships;
  const selected = selectedMembership(memberships, selection);
  const canFindZonity = !memberships?.length && !membership.refreshing && Boolean(memberships || membership.error);
  useEffect(() => {
    if (selection.key && memberships && !memberships.some((item) => zonityKey(item) === selection.key)) onSelectZonity("");
  }, [memberships, selection.key, onSelectZonity]);
  const verified = !membership.error && selected;
  return <section className="mobile-workspace__page customer-offerings" aria-labelledby="customer-services-heading">
    {!membership.error && !!memberships?.length && <div className="customer-offerings__scope">
      {verified && <div className="workspace-scope">
        <span className="workspace-scope__label">Your locality</span>
        <ResourceLink className="workspace-scope__name workspace-inline-link" href={customerMembershipStatusPath}
          aria-label={`${verified.name}, view My Zonities`}>{verified.name}</ResourceLink>
      </div>}
      {memberships.length > 1 && <label className="workspace-field">{verified ? "Change locality" : "Locality"}
        <select className="workspace-input" value={verified ? zonityKey(verified) : ""} onChange={event => onSelectZonity(event.target.value)}>
          {!verified && <option value="">Choose a zonity</option>}
          {memberships.map(item => <option key={zonityKey(item)} value={zonityKey(item)}>{zonityLabel(item)}</option>)}
        </select>
      </label>}
    </div>}
    <div className="customer-offerings__directory">
      <h1 id="customer-services-heading">Services near you</h1>
      <ResourceState {...membership} label="zonity memberships" />
      {verified ? <CustomerMenus key={zonityKey(verified)} zone={verified.zone_id} account={verified.operator_account_id} />
        : memberships && !membership.error && <p>{memberships.length ? "Choose a zonity to see its offerings." : "Join a zonity to find offerings near you."}</p>}
      {canFindZonity && <div><button className="button button--primary" type="button" onClick={() => setJoinDialogOpen(true)}>Find a zonity</button></div>}
    </div>
    {verified && <ActiveOrderSummary zone={verified.zone_id} />}
    {joinDialogOpen && <NearbyJoinDialog onClose={() => setJoinDialogOpen(false)} onJoined={(result) => {
      setJoinDialogOpen(false);
      onJoined(result);
    }} />}
  </section>;
}

function ApplicationProfilePage({ signedIn }: { signedIn: boolean }): React.JSX.Element {
  const membership = useCustomerMemberships();
  const memberships = membership.data?.memberships;
  // The profile name is the third milestone. The current customer session has no name field.
  const totalSteps = 3;
  const completedSteps = Number(signedIn) + Number(Boolean(memberships?.length));
  const completion = memberships && !membership.error ? Math.round(completedSteps / totalSteps * 100) : undefined;
  return <section className="mobile-workspace__page customer-profile">
    <header className="customer-profile__summary">
      <div className="customer-profile__title">
        <span className="customer-account__symbol"><Icon name="user" /></span>
        <h1>Profile</h1>
      </div>
      <div className="customer-profile__progress">
        <div className="customer-profile__progress-heading">
          <h2 id="customer-profile-completion">Profile completion</h2>
          {completion !== undefined && <strong>{completion}%</strong>}
        </div>
        {completion === undefined
          ? <p>{membership.error ? "Completion unavailable" : "Checking completion…"}</p>
          : <>
            <progress max={totalSteps} value={completedSteps} aria-labelledby="customer-profile-completion" aria-describedby="customer-profile-steps" />
            <p id="customer-profile-steps">{completedSteps} of {totalSteps} steps complete</p>
          </>}
      </div>
    </header>
    <div className="customer-profile__sections">
      <section className="mobile-workspace__section customer-profile__section">
        <h2>Personal details</h2>
        <dl className="customer-profile__rows">
          <div><dt>Name</dt><dd className="workspace-muted">Not available yet</dd></div>
          <div><dt>Mobile sign-in</dt><dd className={signedIn ? "customer-profile__verified" : "workspace-muted"}>{signedIn ? "Verified" : "Not verified"}</dd></div>
        </dl>
      </section>
      <section className="mobile-workspace__section customer-profile__section">
        <h2>Your zonities</h2>
        <ResourceState {...membership} label="zonity memberships" />
        {memberships && (memberships.length
          ? <ul className="customer-profile__rows">
            {memberships.map((item) => <li key={zonityKey(item)}>
              <span>{item.name}</span>
              {item.membership_type && <span className="customer-profile__membership-type">{membershipTypeLabels[item.membership_type]}</span>}
            </li>)}
          </ul>
          : !membership.error && <p className="workspace-muted">You haven’t joined a zonity yet.</p>)}
      </section>
    </div>
  </section>;
}

function MyZonitiesPage({ onJoined }: { onJoined: (result: ZonityJoinResult) => void }) {
  const membership = useCustomerMemberships();
  const memberships = membership.data?.memberships;
  const [joinDialogOpen, setJoinDialogOpen] = useState(false);
  return <section className="mobile-workspace__page" aria-labelledby="my-zonities-heading">
    <header className="workspace-resource__heading">
      <h1 id="my-zonities-heading">My Zonities</h1>
      <button className="button button--primary" type="button" onClick={() => setJoinDialogOpen(true)}>Join a Zonity</button>
    </header>
    <ResourceState {...membership} label="zonity memberships" />
    {!!memberships?.length && <div className="mobile-workspace__section">
      <table className="customer-membership-table" aria-labelledby="my-zonities-heading">
        <thead><tr><th scope="col">Zonity</th><th scope="col">Membership type</th></tr></thead>
        <tbody>
          {memberships.map(item => <tr key={zonityKey(item)}>
            <th scope="row">{item.name}</th>
            <td>{item.membership_type ? membershipTypeLabels[item.membership_type] : <span className="workspace-muted">Unspecified</span>}</td>
          </tr>)}
        </tbody>
      </table>
    </div>}
    {memberships?.length === 0 && !membership.error && <p className="workspace-muted">You haven’t joined a zonity yet.</p>}
    {joinDialogOpen && <NearbyJoinDialog onClose={() => setJoinDialogOpen(false)} onJoined={onJoined} />}
  </section>;
}

function NearbyJoinDialog(props: { onClose: () => void; onJoined: (result: ZonityJoinResult) => void }): React.JSX.Element {
  const { zones, status, selected, selectZone, membershipType, selectMembershipType, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive, showLocationActions } = useNearbyDiscovery({ onJoined: props.onJoined });
  const dialog = useRef<HTMLElement>(null);
  const close = useRef(props.onClose);
  close.current = () => { if (!joining) props.onClose(); };
  useEffect(() => {
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const node = dialog.current;
    node?.querySelector<HTMLButtonElement>("button")?.focus();
    function onKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") { event.preventDefault(); close.current(); return; }
      if (event.key !== "Tab" || !node) return;
      const controls = Array.from(node.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), select:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])'));
      if (!controls.length) { event.preventDefault(); return; }
      const index = controls.indexOf(document.activeElement as HTMLElement);
      if (event.shiftKey && index <= 0) { event.preventDefault(); controls[controls.length - 1].focus(); }
      else if (!event.shiftKey && (index === -1 || index === controls.length - 1)) { event.preventDefault(); controls[0].focus(); }
    }
    document.addEventListener("keydown", onKeyDown);
    return () => { document.removeEventListener("keydown", onKeyDown); previous?.focus(); };
  }, []);

  const ready = status === "ready" && !locationNeedsSearch && !choosingAnother;
  const showResults = ready && zones.length > 0;
  const showLocationAction = showLocationActions && !choosingAnother && !(ready && zones.length === 0);
  const mapOpen = !!location && choosingAnother;

  return <div className="workspace-dialog-backdrop" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) close.current(); }}>
    <section ref={dialog} className={mapOpen ? "workspace-dialog workspace-dialog--wide" : "workspace-dialog"} role="dialog" aria-modal="true" aria-labelledby="application-nearby-title">
      <header className="workspace-dialog__header">
        <h2 className="workspace-dialog__title" id="application-nearby-title">Choose a zonity</h2>
        <button className="workspace-dialog__close" type="button" disabled={joining} onClick={() => close.current()} aria-label="Close">×</button>
      </header>
      {status === "locating" || status === "loading" ? <p className="workspace-dialog__status" role="status">{status === "locating" ? "Getting your location…" : "Finding zonities near you…"}</p> : null}
      {location && choosingAnother ? <div className="application-location-panel">
        <LocationMap location={location} zones={[]} interactive={mapInteractive} onSelect={selectAnother} label={locationSource === "current" ? "Current location map" : "Pinned location map"} />
        <p className="application-location-panel__details">{locationSource === "current" ? "This is your current location" : "Pinned location"} · {formatLocation(location)}.</p>
        {locationNeedsSearch ? <p className="application-location-panel__hint">Location selected. Search this location when you are ready.</p> : <p className="application-location-panel__hint">Move the pin to choose a different place, then search this location.</p>}
      </div> : null}
      {showResults && <div className="application-zone-list" role="group" aria-label="Nearby zonities">
        {zones.map((zone) => <label className="application-zone-option" key={zone.id}>
          <input type="radio" name="landing-zone" value={zone.id} checked={selected === zone.id} disabled={joining} onChange={() => selectZone(zone.id)} />
          <span><strong>{zone.name}</strong><small>{nearbyZoneLocationLabel(zone)}</small></span>
        </label>)}
      </div>}
      {ready && !showResults && <p className="workspace-dialog__status">There are no zonities within 10 km of this location yet.</p>}
      {showResults && selected && <MembershipTypeField value={membershipType} onChange={selectMembershipType} disabled={joining} />}
      {error ? <p className="form-error" role="alert">{error}</p> : null}
      {(ready || locationNeedsSearch || showLocationAction) && <footer className="workspace-dialog__actions">
        {locationNeedsSearch && <button className="button button--primary" type="button" onClick={() => { if (location) void findNearby(location, "pinned"); }}>Search this location</button>}
        {showResults && <button className="button button--primary" type="button" disabled={!selected || joining} onClick={() => void join()}>Request access</button>}
        {ready && !showResults && <button className="button button--primary" type="button" onClick={startMapPick}>Choose another location</button>}
        {showLocationAction && location && <button className="button button--secondary" type="button" onClick={startMapPick}>Choose another location</button>}
        {showLocationAction && !location && <button className="button button--secondary" type="button" onClick={() => void locate()}>Try current location</button>}
      </footer>}
    </section>
  </div>;
}

function NearbyDiscoveryPage(props: { onJoined: (result: ZonityJoinResult) => void }): React.JSX.Element {
  const discoveryToken = new URLSearchParams(window.location.search).get("token") || "";
  const { zones, status, selected, selectZone, membershipType, selectMembershipType, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive } = useNearbyDiscovery({ discoveryToken, locationStorageKey: `zonited-onboarding-location:${discoveryToken || "session"}`, verifySession: true, onJoined: props.onJoined });
  const showResults = status === "ready" && zones.length > 0 && !choosingAnother;

  if (status === "joined") return <p role="status">Opening your join result…</p>;

  return <PageFrame title="Find nearby zonities" eyebrow="Discovery" description="We’ll use your current location to find nearby zonities. Choose another location only if you need to search elsewhere." pathname="/app/discover" onNavigate={navigate} tabs={[]}>
    <div className="application-home">
      <Card title={choosingAnother ? "Choose another location" : "Nearby zonities"} subtitle={choosingAnother ? "Move the pin to choose a different place, then search this location." : "Your current location is used to find nearby zonities."}>
        <div className="button-row">
          {!location && status !== "locating" && status !== "loading" ? <button className="button button--primary" type="button" onClick={() => void locate()}>Try current location</button> : null}
          {location && status !== "locating" && status !== "loading" && !choosingAnother ? <button className="button button--ghost" type="button" onClick={startMapPick}>Choose another location</button> : null}
          <button className="button button--ghost" type="button" onClick={() => navigate("/app")}>Back</button>
        </div>
        {location && choosingAnother ? <div className="application-location-panel">
          <LocationMap location={location} zones={[]} interactive={mapInteractive} onSelect={selectAnother} label={locationSource === "current" ? "Current location map" : "Pinned location map"} />
          <p className="application-location-panel__details">{locationSource === "current" ? "This is your current location" : "Pinned location"} · {formatLocation(location)}.</p>
          {locationNeedsSearch ? <p className="application-location-panel__hint">Location selected. Search this location when you are ready.</p> : <p className="application-location-panel__hint">Move the pin to choose a different place, then search this location.</p>}
        </div> : null}
        {locationNeedsSearch ? <button className="button button--primary" type="button" onClick={() => { if (location) void findNearby(location, "pinned"); }}>Search this location</button> : null}
        {error && !showResults && <p className="form-error" role="alert">{error}</p>}
      </Card>
      {status === "locating" || status === "loading" ? <p role="status">{status === "locating" ? "Getting your location…" : "Finding zonities near you…"}</p> : null}
      {showResults && <Card title="Nearby zonities" subtitle="Choose a zonity to request access.">
        <div className="application-zone-list" role="group" aria-label="Nearby zonities">
          {zones.map((zone) => <label className="application-zone-option" key={zone.id}>
            <input type="radio" name="zone" value={zone.id} checked={selected === zone.id} disabled={joining} onChange={() => selectZone(zone.id)} />
            <span><strong>{zone.name}</strong><small>{nearbyZoneLocationLabel(zone)}</small></span>
          </label>)}
        </div>
        {selected && <MembershipTypeField value={membershipType} onChange={selectMembershipType} disabled={joining} />}
        {error && <p className="form-error" role="alert">{error}</p>}
        <div className="button-row"><button className="button button--primary" type="button" disabled={!selected || joining} onClick={() => void join()}>Request access</button></div>
      </Card>}
      {status === "ready" && zones.length === 0 && !locationNeedsSearch && !choosingAnother ? <Card title="No nearby zonities yet" subtitle="Search another location if you need to look elsewhere."><p>We did not find a public zonity within 10 km of your current location.</p><button className="button button--primary" type="button" onClick={startMapPick}>Choose another location</button></Card> : null}
    </div>
  </PageFrame>;
}

