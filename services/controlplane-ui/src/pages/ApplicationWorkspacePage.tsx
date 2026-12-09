import React, { useEffect, useRef, useState } from "react";
import { Card, LocationMap, PageFrame } from "../components";
import { navigate } from "../lib/navigate";
import { applicationAuth, type ActiveMembership, type MembershipType } from "../lib/applicationAuth";
import type { Session } from "../types";

import { useNearbyDiscovery, type GeoLocation, type ZonityJoinResult } from "../workspaces/customer/useNearbyDiscovery";
import { offeringModules } from "../offerings/registry";
import { useResource } from "../platform/useResource";
import { ResourceState } from "../platform/components/AsyncFeedback";
import { useResourceClient } from "../platform/ResourceBoundary";
import { customerResources } from "../workspaces/customer/resources";
import { ResourceLink } from "../platform/ResourceLink";
import { CustomerOfferingContext } from "../workspaces/customer/OfferingContext";
import { isCustomerOfferingsHome } from "../workspaces/customer/routes";
import { WorkspaceNotifications, WorkspaceSettings } from "../platform/components/WorkspaceAccountPages";
import "../platform/components/workspace-dialog.css";

const loadMemberships = (signal: AbortSignal) => applicationAuth.memberships(signal);
type JoinOutcome = { result: ZonityJoinResult; awaitingMembership: boolean };
const membershipTypeLabels: Record<MembershipType, string> = { resident: "Resident", non_resident: "Non-resident" };

function zonityLabel(membership: ActiveMembership) {
  return membership.membership_type ? `${membership.name} · ${membershipTypeLabels[membership.membership_type]}` : membership.name;
}

function MembershipTypeField(props: { value: MembershipType | ""; onChange: (value: MembershipType | "") => void; disabled: boolean }) {
  return <label className="workspace-field">Membership type
    <select className="workspace-input" value={props.value} disabled={props.disabled} onChange={(event) => props.onChange(event.target.value as MembershipType | "")}>
      <option value="">Choose a membership type</option>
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
export function ApplicationWorkspacePage(props: { pathname: string; session: Session }): React.JSX.Element {
  const [zonity, setZonity] = useState("");
  const [joinOutcome, setJoinOutcome] = useState<JoinOutcome>();
  const preferredZoneID = joinOutcome?.awaitingMembership ? joinOutcome.result.zoneID : undefined;
  function finishJoin(result: ZonityJoinResult) {
    setJoinOutcome({ result, awaitingMembership: result.status === "approved" });
    if (props.pathname !== "/app" || window.location.search) navigate("/app", true);
  }
  function selectJoinedZonity(key: string) {
    setZonity(key);
    setJoinOutcome((current) => current && { ...current, awaitingMembership: false });
  }
  const module = offeringModules.resolve(props.pathname);
  if (module) return module.Component ? <CustomerOfferingPage Component={module.Component} pathname={props.pathname} zonity={zonity} preferredZoneID={preferredZoneID} onSelectZonity={setZonity} /> : <section><h1>Offering page not found</h1><a href="/app">Application home</a></section>;
  if (props.pathname === "/app/discover") {
    return <NearbyDiscoveryPage onJoined={finishJoin} />;
  }
  if (props.pathname === "/app/activity") return <section className="mobile-workspace__page">
    <h1>Activity</h1>
    <div className="mobile-workspace__section">
      <p>Requests will appear here when an offering supports them.</p>
      <ResourceLink className="button button--secondary" href="/app">View offerings</ResourceLink>
    </div>
  </section>;
  if (props.pathname === "/app/account") return <ApplicationProfilePage />;
  if (props.pathname === "/app/notifications") return <WorkspaceNotifications />;
  if (props.pathname === "/app/settings") return <WorkspaceSettings links={[
    { label: "Your zonities", path: "/app/account" },
    { label: "Find a zonity", path: "/app/discover" }
  ]} />;
  // The router renders the workspace at the host root before replacing it with /app.
  if (isCustomerOfferingsHome(props.pathname)) {
    return <ApplicationLandingPage zonity={zonity} onSelectZonity={setZonity} joinOutcome={joinOutcome} onJoined={finishJoin} onConfirmMembership={selectJoinedZonity} />;
  }
  return <section className="mobile-workspace__page"><h1>Page not found</h1><ResourceLink href="/app">Back to offerings</ResourceLink></section>;
}

function zonityKey(membership: ActiveMembership): string {
  return JSON.stringify([membership.operator_account_id ?? "", membership.zone_id]);
}

function selectedMembership(memberships: ActiveMembership[] | undefined, key: string, preferredZoneID?: string) {
  return memberships?.find((item) => item.zone_id === preferredZoneID)
    ?? memberships?.find((item) => zonityKey(item) === key)
    ?? (memberships?.length === 1 ? memberships[0] : undefined);
}

function CustomerOfferingPage(props: { Component: React.ComponentType<{ pathname: string }>; pathname: string; zonity: string; preferredZoneID?: string; onSelectZonity: (key: string) => void }) {
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const memberships = membership.data?.memberships;
  const selected = selectedMembership(memberships, props.zonity, props.preferredZoneID);
  return <section className="mobile-workspace__page">
    <ResourceState {...membership} label="zonity memberships" />
    {memberships && !membership.error && (selected
      ? <CustomerOfferingContext membership={selected}><props.Component key={zonityKey(selected)} pathname={props.pathname} /></CustomerOfferingContext>
      : <div className="mobile-workspace__section"><h1>Choose a zonity</h1>
        {memberships.length ? <label className="workspace-field">Zonity<select className="workspace-input" value="" onChange={(event) => props.onSelectZonity(event.target.value)}><option value="">Choose a zonity</option>{memberships.map((item) => <option key={zonityKey(item)} value={zonityKey(item)}>{zonityLabel(item)}</option>)}</select></label> : <p>Join a zonity to use offerings.</p>}
        <ResourceLink className="button button--secondary" href="/app">Back to offerings</ResourceLink>
      </div>)}
  </section>;
}

function ApplicationLandingPage(props: {
  zonity: string;
  onSelectZonity: (key: string) => void;
  joinOutcome?: JoinOutcome;
  onJoined: (result: ZonityJoinResult) => void;
  onConfirmMembership: (key: string) => void;
}): React.JSX.Element {
  const cache = useResourceClient();
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const [joinDialogOpen, setJoinDialogOpen] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const memberships = membership.data?.memberships;
  const { zonity, onSelectZonity, joinOutcome, onConfirmMembership } = props;
  const joinResult = joinOutcome?.result;
  const awaitingMembership = joinOutcome?.awaitingMembership;
  const joinedZone = memberships?.find((item) => item.zone_id === joinResult?.zoneID);
  const selected = selectedMembership(memberships, zonity, awaitingMembership ? joinResult?.zoneID : undefined);
  const waitingForMembership = awaitingMembership && !joinedZone;
  const pending = joinResult?.status === "pending" && !joinedZone;
  const pendingType = joinResult?.membershipType ? membershipTypeLabels[joinResult.membershipType].toLowerCase() : "";
  const canFindZonity = !memberships?.length && !waitingForMembership && !pending;
  const showZonityPanel = Boolean(memberships?.length) || canFindZonity && Boolean(memberships || membership.error);
  useEffect(() => {
    if (joinResult) heading.current?.focus();
  }, [joinResult]);
  useEffect(() => {
    if (zonity && memberships && !memberships.some((item) => zonityKey(item) === zonity)) onSelectZonity("");
  }, [memberships, zonity, onSelectZonity]);
  useEffect(() => {
    if (awaitingMembership && joinedZone && !membership.error) onConfirmMembership(zonityKey(joinedZone));
  }, [awaitingMembership, joinedZone, membership.error, onConfirmMembership]);
  return <section className="mobile-workspace__page">
    <h1 ref={heading} tabIndex={-1}>Offerings</h1>
    {joinResult?.status === "approved" && (awaitingMembership || joinedZone) && <p role="status">You joined {joinResult.name}.</p>}
    {pending && <p role="status">Your request to join {joinResult.name}{pendingType && ` as a ${pendingType}`} is awaiting approval.</p>}
    {joinResult?.status === "rejected" && <p role="status">Your request to join {joinResult.name} was declined.</p>}
    <ResourceState {...membership} label="zonity memberships" />
    {waitingForMembership && !membership.loading && !membership.refreshing && !membership.error && <div>
      <p>Your updated membership hasn’t loaded yet.</p>
      <button className="button button--secondary" type="button" onClick={() => void membership.retry()}>Refresh zonity memberships</button>
    </div>}
    {showZonityPanel && (
      <section className="mobile-workspace__section">
        {memberships && <>
          {memberships.length > 1 && (
            <label className="workspace-field">Zonity
              <select className="workspace-input" value={selected ? zonityKey(selected) : ""} onChange={(event) => onSelectZonity(event.target.value)}>
                {!selected && <option value="">Choose a zonity</option>}
                {memberships.map((item) => <option key={zonityKey(item)} value={zonityKey(item)}>{zonityLabel(item)}</option>)}
              </select>
            </label>
          )}
          {selected ? <>
            {memberships.length === 1 && <h2>{zonityLabel(selected)}</h2>}
            <p>Orderable offerings aren’t available yet.</p>
          </> : <p>{memberships.length ? "Choose a zonity to see its offerings." : "Join a zonity to find offerings near you."}</p>}
        </>}
        {canFindZonity && <button className="button button--primary" type="button" onClick={() => setJoinDialogOpen(true)}>Find a zonity</button>}
      </section>
    )}
    {joinDialogOpen && <NearbyJoinDialog onClose={() => setJoinDialogOpen(false)} onJoined={(result) => {
      setJoinDialogOpen(false);
      props.onJoined(result);
      if (!cache && result.status === "approved") void membership.retry();
    }} />}
  </section>;
}

function ApplicationProfilePage(): React.JSX.Element {
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const memberships = membership.data?.memberships;
  return <section className="mobile-workspace__page">
    <h1>Profile</h1>
    <section className="mobile-workspace__section">
      <h2>Your zonities</h2>
      <ResourceState {...membership} label="zonity memberships" />
      {memberships && (memberships.length
        ? <ul>{memberships.map((item) => <li key={zonityKey(item)}>{zonityLabel(item)}</li>)}</ul>
        : <p>You haven’t joined a zonity yet.</p>)}
      <ResourceLink className="button button--secondary" href="/app">Go to offerings</ResourceLink>
    </section>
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
          <span><strong>{zone.name}</strong><small>{zone.inside_boundary ? "You’re inside this zonity" : `${zone.distance_km.toFixed(1)} km from center`}</small></span>
        </label>)}
      </div>}
      {ready && !showResults && <p className="workspace-dialog__status">There are no zonities within 10 km of your current location yet.</p>}
      {showResults && selected && <MembershipTypeField value={membershipType} onChange={selectMembershipType} disabled={joining} />}
      {error ? <p className="form-error" role="alert">{error}</p> : null}
      {(ready || locationNeedsSearch || showLocationAction) && <footer className="workspace-dialog__actions">
        {locationNeedsSearch && <button className="button button--primary" type="button" onClick={() => { if (location) void findNearby(location, "pinned"); }}>Search this location</button>}
        {showResults && <button className="button button--primary" type="button" disabled={!selected || !membershipType || joining} onClick={() => void join()}>Request access</button>}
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

  if (status === "joined") return <p role="status">Opening your offerings…</p>;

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
            <span><strong>{zone.name}</strong><small>{zone.inside_boundary ? "You’re inside this zonity" : `${zone.distance_km.toFixed(1)} km from center`}</small></span>
          </label>)}
        </div>
        {selected && <MembershipTypeField value={membershipType} onChange={selectMembershipType} disabled={joining} />}
        {error && <p className="form-error" role="alert">{error}</p>}
        <div className="button-row"><button className="button button--primary" type="button" disabled={!selected || !membershipType || joining} onClick={() => void join()}>Request access</button></div>
      </Card>}
      {status === "ready" && zones.length === 0 && !locationNeedsSearch && !choosingAnother ? <Card title="No nearby zonities yet" subtitle="Search another location if you need to look elsewhere."><p>We did not find a public zonity within 10 km of your current location.</p><button className="button button--primary" type="button" onClick={startMapPick}>Choose another location</button></Card> : null}
    </div>
  </PageFrame>;
}

