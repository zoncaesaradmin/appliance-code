import React, { useCallback, useEffect, useRef, useState } from "react";
import { Card, LocationMap } from "../components";
import { Icon } from "../components/Icon";
import { navigate } from "../lib/navigate";
import type { ActiveMembership, MembershipType, NearbyZone } from "../lib/applicationAuth";

import { useNearbyDiscovery, type GeoLocation, type ZonityJoinResult } from "../workspaces/customer/useNearbyDiscovery";
import { installedMiniApp } from "../offerings/MiniAppLinks";
import { FeedbackMessage, ResourceState } from "../platform/components/AsyncFeedback";
import { StatusBadge } from "../platform/components/StatusBadge";
import { ResourceLink } from "../platform/ResourceLink";
import { CustomerOfferingContext, selectedMembership, useCustomerMemberships, zonityKey, type CustomerZonitySelection } from "../workspaces/customer/OfferingContext";
import { membershipTypeLabels } from "../workspaces/customer/MembershipStatus";
import { customerJoinResultPath, customerMembershipStatusPath, isCustomerOfferingsHome } from "../workspaces/customer/routes";
import { CustomerCart, CustomerMenu, CustomerMenus, MiniAppOfferingEntry } from "../workspaces/commerce/CustomerMenu";
import { OrderList } from "../workspaces/commerce/Orders";
import { CustomerDashboard } from "../workspaces/customer/CustomerDashboard";
import { ActiveOrderSummary } from "../workspaces/customer/ActiveOrderSummary";
import { WorkspaceNotifications, WorkspaceSettings } from "../platform/components/WorkspaceAccountPages";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { WorkspaceDialog } from "../platform/components/WorkspaceDialog";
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
  const [selection, setSelection] = useState<CustomerZonitySelection>(() => ({
    key: "",
    preferredZoneID: props.pathname === "/app/cart" ? new URLSearchParams(window.location.search).get("zone_id") ?? undefined : undefined
  }));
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
    const offering = /^\/app\/offerings\/([a-z][a-z0-9-]*)$/.exec(props.pathname)?.[1];
    if (props.pathname === "/app/cart" || offering) {
      const app = offering ? installedMiniApp("customer", offering) : undefined;
      const Component = app ? MiniAppOfferingEntry : offering ? CustomerMenu : CustomerCart;
      return <CustomerOfferingPage key={props.pathname} Component={Component} pathname={props.pathname} selection={selection} onSelectZonity={selectZonity} />;
    }
    if (props.pathname.startsWith("/app/offerings/") && !isCustomerOfferingsHome(props.pathname)) {
      return <section className="workspace-page"><h1>Offering page not found</h1><ResourceLink href="/app/offerings">Back to offerings</ResourceLink></section>;
    }
    if (props.pathname === "/app/discover") {
      return <NearbyDiscoveryPage onJoined={finishJoin} />;
    }
    if (props.pathname === customerJoinResultPath && joinResult) return <ApplicationJoinResult result={joinResult} />;
    if (props.pathname === customerMembershipStatusPath || props.pathname === customerJoinResultPath) return <MyZonitiesPage onJoined={finishJoin} />;
    if (props.pathname === "/app/activity") return <OrderList />;
    if (["/", "/app", "/app/", "/app/login"].includes(props.pathname)) return <CustomerHomePage onJoined={finishJoin} />;
    if (props.pathname === "/app/account") return <ApplicationProfilePage signedIn={props.authenticated === true} />;
    if (props.pathname === "/app/notifications") return <WorkspaceNotifications />;
    if (props.pathname === "/app/settings") return <WorkspaceSettings />;
    // The router renders the workspace at the host root before replacing it with /app.
    if (isCustomerOfferingsHome(props.pathname)) {
      return <ApplicationLandingPage selection={selection} onSelectZonity={selectZonity} onJoined={finishJoin} />;
    }
    return <section className="workspace-page"><h1>Page not found</h1><ResourceLink href="/app/offerings">Back to offerings</ResourceLink></section>;
  }
}

function CustomerHomePage({ onJoined }: { onJoined: (result: ZonityJoinResult) => void }) {
  const membership = useCustomerMemberships();
  const [joinOpener, setJoinOpener] = useState<HTMLButtonElement | null>(null);
  const memberships = membership.data?.memberships;
  const needsMembership = memberships?.length === 0;
  if (memberships?.length && !membership.error) return <CustomerDashboard />;

  return <section className="workspace-page">
    <WorkspacePageHeading title={needsMembership ? "Find a Zonity" : "Your Zonity memberships"}
      description={needsMembership ? "Join a Zonity to see the services available in your community." : undefined} />
    <ResourceState {...membership} label="zonity memberships" quiet={needsMembership} />
    {needsMembership && <div className="workspace-actions">
      <button className="button button--primary" type="button" aria-haspopup="dialog" onClick={event => setJoinOpener(event.currentTarget)}>Find nearby Zonities</button>
    </div>}
    {joinOpener && <NearbyJoinDialog opener={joinOpener} onClose={() => setJoinOpener(null)} onJoined={(result) => {
      setJoinOpener(null);
      onJoined(result);
    }} />}
  </section>;
}

function CustomerOfferingPage(props: { Component: React.ComponentType<{ pathname: string }>; pathname: string; selection: CustomerZonitySelection; onSelectZonity: (key: string) => void }) {
  const membership = useCustomerMemberships();
  const memberships = membership.data?.memberships;
  const selected = selectedMembership(memberships, props.selection);
  return <section className="workspace-page">
    <ResourceState {...membership} label="zonity memberships" />
    {memberships && !membership.error && (selected
      ? <>
        {props.Component === CustomerMenu && <div className="customer-offerings__scope">
          <div className="workspace-scope"><span className="workspace-scope__label">Your locality</span><strong className="workspace-scope__name">{selected.name}</strong></div>
          <ResourceLink className="workspace-inline-link" href="/app/offerings">Back to offerings</ResourceLink>
        </div>}
        <CustomerOfferingContext membership={selected}><props.Component key={zonityKey(selected)} pathname={props.pathname} /></CustomerOfferingContext>
      </>
      : <div className="workspace-resource workspace-section"><h1>Choose a zonity</h1>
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
  return <section className="workspace-page">
    <h1 className="sr-only">Join result</h1>
    <FeedbackMessage ref={announcement} tone={status === "rejected" ? "error" : status === "approved" ? "success" : "pending"}
      tabIndex={-1}>{messages[status]}</FeedbackMessage>
    {result.status === "approved" && !joined && <>
      <ResourceState {...membership} label="zonity memberships" quiet />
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
  const [joinOpener, setJoinOpener] = useState<HTMLButtonElement | null>(null);
  const memberships = membership.data?.memberships;
  const selected = selectedMembership(memberships, selection);
  const canFindZonity = !memberships?.length && !membership.refreshing && Boolean(memberships || membership.error);
  useEffect(() => {
    if (selection.key && memberships && !memberships.some((item) => zonityKey(item) === selection.key)) onSelectZonity("");
  }, [memberships, selection.key, onSelectZonity]);
  const verified = !membership.error && selected;
  return <section className="workspace-page customer-offerings" aria-labelledby="customer-services-heading">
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
    <div className="workspace-section">
      <h1 id="customer-services-heading">Services near you</h1>
      <ResourceState {...membership} label="zonity memberships" />
      {verified ? <CustomerMenus key={zonityKey(verified)} zone={verified.zone_id} account={verified.operator_account_id} />
        : memberships && !membership.error && !membership.refreshing && <p>{memberships.length ? "Choose a zonity to see its offerings." : "Join a zonity to find offerings near you."}</p>}
      {canFindZonity && <div><button className="button button--primary" type="button" aria-haspopup="dialog" onClick={event => setJoinOpener(event.currentTarget)}>Find a zonity</button></div>}
    </div>
    {verified && <ActiveOrderSummary zone={verified.zone_id} account={verified.operator_account_id} />}
    {joinOpener && <NearbyJoinDialog opener={joinOpener} onClose={() => setJoinOpener(null)} onJoined={(result) => {
      setJoinOpener(null);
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
  return <section className="workspace-page customer-profile">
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
      <section className="workspace-resource customer-profile__section">
        <h2>Personal details</h2>
        <dl className="customer-profile__rows">
          <div><dt>Name</dt><dd className="workspace-muted">Not available yet</dd></div>
          <div><dt>Mobile sign-in</dt><dd><StatusBadge status={signedIn ? "active" : "unconfirmed"} label={signedIn ? "Verified" : "Not verified"} /></dd></div>
        </dl>
      </section>
      <section className="workspace-resource customer-profile__section">
        <h2>Your zonities</h2>
        <ResourceState {...membership} label="zonity memberships"
          empty={memberships?.length === 0 ? "You haven’t joined a zonity yet." : undefined} />
        {!!memberships?.length && <ul className="customer-profile__rows">
            {memberships.map((item) => <li key={zonityKey(item)}>
              <span className="workspace-row__title">{item.name}</span>
              {item.membership_type && <span className="workspace-muted">{membershipTypeLabels[item.membership_type]}</span>}
            </li>)}
          </ul>}
      </section>
    </div>
  </section>;
}

function MyZonitiesPage({ onJoined }: { onJoined: (result: ZonityJoinResult) => void }) {
  const membership = useCustomerMemberships();
  const memberships = membership.data?.memberships;
  const [joinOpener, setJoinOpener] = useState<HTMLButtonElement | null>(null);
  return <section className="workspace-page" aria-labelledby="my-zonities-heading">
    <WorkspacePageHeading title="My Zonities" id="my-zonities-heading">
      <button className="button button--primary" type="button" aria-haspopup="dialog" onClick={event => setJoinOpener(event.currentTarget)}>Join a Zonity</button>
    </WorkspacePageHeading>
    <ResourceState {...membership} label="zonity memberships"
      empty={memberships?.length === 0 ? "You haven’t joined a zonity yet." : undefined} />
    {!!memberships?.length && <div className="workspace-resource workspace-table-surface">
      <table className="workspace-table customer-membership-table" aria-labelledby="my-zonities-heading">
        <thead><tr><th scope="col">Zonity</th><th scope="col">Membership type</th></tr></thead>
        <tbody>
          {memberships.map(item => <tr key={zonityKey(item)}>
            <th scope="row">{item.name}</th>
            <td>{item.membership_type ? membershipTypeLabels[item.membership_type] : <span className="workspace-muted">Unspecified</span>}</td>
          </tr>)}
        </tbody>
      </table>
    </div>}
    {joinOpener && <NearbyJoinDialog opener={joinOpener} onClose={() => setJoinOpener(null)} onJoined={onJoined} />}
  </section>;
}

function NearbyJoinDialog(props: { opener: HTMLButtonElement; onClose: () => void; onJoined: (result: ZonityJoinResult) => void }): React.JSX.Element {
  const { zones, status, selected, selectZone, membershipType, selectMembershipType, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive, showLocationActions } = useNearbyDiscovery({ onJoined: props.onJoined });
  const ready = status === "ready" && !locationNeedsSearch && !choosingAnother;
  const showResults = ready && zones.length > 0;
  const showLocationAction = showLocationActions && !choosingAnother && !(ready && zones.length === 0);
  const mapOpen = !!location && choosingAnother;

  const actions = (ready || locationNeedsSearch || showLocationAction) && <>
    {locationNeedsSearch && <button className="button button--primary" type="button" onClick={() => { if (location) void findNearby(location, "pinned"); }}>Search this location</button>}
    {showResults && <button className="button button--primary" type="button" disabled={!selected || joining} onClick={() => void join()}>Request access</button>}
    {ready && !showResults && <button className="button button--primary" type="button" onClick={startMapPick}>Choose another location</button>}
    {showLocationAction && location && <button className="button button--secondary" type="button" onClick={startMapPick}>Choose another location</button>}
    {showLocationAction && !location && <button className="button button--secondary" type="button" onClick={() => void locate()}>Try current location</button>}
  </>;

  return <WorkspaceDialog title="Choose a zonity" opener={props.opener} onDismiss={props.onClose}
    busy={joining} size={mapOpen ? "wide" : "standard"} mobileFullScreen actions={actions}>
      {(status === "locating" || status === "loading") && <FeedbackMessage tone="pending">{status === "locating" ? "Getting your location…" : "Finding zonities near you…"}</FeedbackMessage>}
      {location && choosingAnother ? <div className="application-location-panel">
        <LocationMap location={location} zones={[]} interactive={mapInteractive} onSelect={selectAnother} label={locationSource === "current" ? "Current location map" : "Pinned location map"} />
        <p className="application-location-panel__details">{locationSource === "current" ? "This is your current location" : "Pinned location"} · {formatLocation(location)}.</p>
        {locationNeedsSearch ? <p className="application-location-panel__hint">Location selected. Search this location when you are ready.</p> : <p className="application-location-panel__hint">Move the pin to choose a different place, then search this location.</p>}
      </div> : null}
      {showResults && <div className="application-zone-list" role="group" aria-label="Nearby zonities">
        {zones.map((zone) => <label className="application-zone-option" key={zone.id}>
          <input className="workspace-choice__input" type="radio" name="landing-zone" value={zone.id} checked={selected === zone.id} disabled={joining} onChange={() => selectZone(zone.id)} />
          <span><strong>{zone.name}</strong><small>{nearbyZoneLocationLabel(zone)}</small></span>
        </label>)}
      </div>}
      {ready && !showResults && <FeedbackMessage tone="empty">There are no zonities within 10 km of this location yet.</FeedbackMessage>}
      {showResults && selected && <MembershipTypeField value={membershipType} onChange={selectMembershipType} disabled={joining} />}
      {error && <FeedbackMessage tone="error">{error}</FeedbackMessage>}
  </WorkspaceDialog>;
}

function NearbyDiscoveryPage(props: { onJoined: (result: ZonityJoinResult) => void }): React.JSX.Element {
  const discoveryToken = new URLSearchParams(window.location.search).get("token") || "";
  const { zones, status, selected, selectZone, membershipType, selectMembershipType, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive } = useNearbyDiscovery({ discoveryToken, locationStorageKey: `zonited-onboarding-location:${discoveryToken || "session"}`, verifySession: true, onJoined: props.onJoined });
  const showResults = status === "ready" && zones.length > 0 && !choosingAnother;

  if (status === "joined") return <FeedbackMessage tone="pending">Opening your join result…</FeedbackMessage>;

  return <section className="workspace-page">
    <WorkspacePageHeading title="Find nearby zonities" description="We’ll use your current location to find nearby zonities. Choose another location only if you need to search elsewhere." />
    <div className="workspace-section">
      <Card headingLevel={2} title={choosingAnother ? "Choose another location" : "Nearby zonities"} subtitle={choosingAnother ? "Move the pin to choose a different place, then search this location." : "Your current location is used to find nearby zonities."}>
        <div className="workspace-actions">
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
        {error && !showResults && <FeedbackMessage tone="error">{error}</FeedbackMessage>}
      </Card>
      {(status === "locating" || status === "loading") && <FeedbackMessage tone="pending">{status === "locating" ? "Getting your location…" : "Finding zonities near you…"}</FeedbackMessage>}
      {showResults && <Card headingLevel={2} title="Nearby zonities" subtitle="Choose a zonity to request access.">
        <div className="workspace-section">
          <div className="application-zone-list" role="group" aria-label="Nearby zonities">
            {zones.map((zone) => <label className="application-zone-option" key={zone.id}>
              <input className="workspace-choice__input" type="radio" name="zone" value={zone.id} checked={selected === zone.id} disabled={joining} onChange={() => selectZone(zone.id)} />
              <span><strong>{zone.name}</strong><small>{nearbyZoneLocationLabel(zone)}</small></span>
            </label>)}
          </div>
          {selected && <MembershipTypeField value={membershipType} onChange={selectMembershipType} disabled={joining} />}
          {error && <FeedbackMessage tone="error">{error}</FeedbackMessage>}
          <div className="workspace-actions"><button className="button button--primary" type="button" disabled={!selected || joining} onClick={() => void join()}>Request access</button></div>
        </div>
      </Card>}
      {status === "ready" && zones.length === 0 && !locationNeedsSearch && !choosingAnother ? <Card headingLevel={2} title="No nearby zonities yet" subtitle="Search another location if you need to look elsewhere."><p>We did not find a public zonity within 10 km of your current location.</p><button className="button button--primary" type="button" onClick={startMapPick}>Choose another location</button></Card> : null}
    </div>
  </section>;
}

