import React, { useEffect, useRef, useState } from "react";
import { Card, LocationMap, PageFrame } from "../components";
import { navigate } from "../lib/navigate";
import { applicationAuth, type ActiveMembership } from "../lib/applicationAuth";
import type { Session } from "../types";

import { useNearbyDiscovery, type GeoLocation } from "../workspaces/customer/useNearbyDiscovery";
import { offeringModules } from "../offerings/registry";
import { useResource } from "../platform/useResource";
import { ResourceState } from "../platform/components/AsyncFeedback";
import { useResourceClient } from "../platform/ResourceBoundary";
import { customerResources } from "../workspaces/customer/resources";
import { ResourceLink } from "../platform/ResourceLink";
import { CustomerOfferingContext } from "../workspaces/customer/OfferingContext";
import { isCustomerOfferingsHome } from "../workspaces/customer/routes";

const loadMemberships = (signal: AbortSignal) => applicationAuth.memberships(signal);

function formatLocation(location: GeoLocation): string {
  const coordinates = `${location.latitude.toFixed(4)}°, ${location.longitude.toFixed(4)}°`;
  return location.accuracy && Number.isFinite(location.accuracy) ? `${coordinates} · accuracy about ${Math.round(location.accuracy)} m` : coordinates;
}

/**
 * First application PWA shell. Business screens can be added here without
 * changing the operator console route tree or its API contracts.
 */
export function ApplicationWorkspacePage(props: { pathname: string; session: Session; onLogout?: () => Promise<void> }): React.JSX.Element {
  const [zonity, setZonity] = useState("");
  const module = offeringModules.resolve(props.pathname);
  if (module) return module.Component ? <CustomerOfferingPage Component={module.Component} pathname={props.pathname} zonity={zonity} onSelectZonity={setZonity} /> : <section><h1>Offering page not found</h1><a href="/app">Application home</a></section>;
  if (props.pathname === "/app/discover") {
    return <NearbyDiscoveryPage />;
  }
  if (props.pathname === "/app/activity") return <section className="mobile-workspace__page">
    <h1>Activity</h1>
    <div className="mobile-workspace__section">
      <p>Requests will appear here when an offering supports them.</p>
      <ResourceLink className="button button--secondary" href="/app">View offerings</ResourceLink>
    </div>
  </section>;
  if (props.pathname === "/app/account") return <ApplicationAccountPage onLogout={props.onLogout} />;
  // The router renders the workspace at the host root before replacing it with /app.
  if (isCustomerOfferingsHome(props.pathname)) {
    return <ApplicationLandingPage zonity={zonity} onSelectZonity={setZonity} />;
  }
  return <section className="mobile-workspace__page"><h1>Page not found</h1><ResourceLink href="/app">Back to offerings</ResourceLink></section>;
}

function zonityKey(membership: ActiveMembership): string {
  return JSON.stringify([membership.operator_account_id ?? "", membership.zone_id]);
}

function CustomerOfferingPage(props: { Component: React.ComponentType<{ pathname: string }>; pathname: string; zonity: string; onSelectZonity: (key: string) => void }) {
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const memberships = membership.data?.memberships;
  const selected = memberships?.length === 1 ? memberships[0] : memberships?.find((item) => zonityKey(item) === props.zonity);
  return <section className="mobile-workspace__page">
    <ResourceState {...membership} label="zonity memberships" />
    {memberships && !membership.error && (selected
      ? <CustomerOfferingContext membership={selected}><props.Component key={zonityKey(selected)} pathname={props.pathname} /></CustomerOfferingContext>
      : <div className="mobile-workspace__section"><h1>Choose a zonity</h1>
        {memberships.length ? <label className="workspace-field">Zonity<select className="workspace-input" value="" onChange={(event) => props.onSelectZonity(event.target.value)}><option value="">Choose a zonity</option>{memberships.map((item) => <option key={zonityKey(item)} value={zonityKey(item)}>{item.name}</option>)}</select></label> : <p>Join a zonity to use offerings.</p>}
        <ResourceLink className="button button--secondary" href="/app">Back to offerings</ResourceLink>
      </div>)}
  </section>;
}

function ApplicationLandingPage(props: { zonity: string; onSelectZonity: (key: string) => void }): React.JSX.Element {
  const cache = useResourceClient();
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const [joinDialogOpen, setJoinDialogOpen] = useState(false);
  const memberships = membership.data?.memberships;
  const selected = memberships?.length === 1
    ? memberships[0]
    : memberships?.find((item) => zonityKey(item) === props.zonity);
  const { zonity, onSelectZonity } = props;
  useEffect(() => {
    if (zonity && memberships && !memberships.some((item) => zonityKey(item) === zonity)) onSelectZonity("");
  }, [memberships, zonity, onSelectZonity]);
  return <section className="mobile-workspace__page">
    <h1>Offerings</h1>
    <ResourceState {...membership} label="zonity memberships" />
    {(memberships || membership.error) && (
      <section className="mobile-workspace__section">
        {memberships && <>
          {memberships.length > 1 && (
            <label className="workspace-field">Zonity
              <select className="workspace-input" value={selected ? zonityKey(selected) : ""} onChange={(event) => onSelectZonity(event.target.value)}>
                <option value="">Choose a zonity</option>
                {memberships.map((item) => <option key={zonityKey(item)} value={zonityKey(item)}>{item.name}</option>)}
              </select>
            </label>
          )}
          {selected ? <>
            {memberships.length === 1 && <h2>{selected.name}</h2>}
            <p>Orderable offerings aren’t available yet.</p>
          </> : <p>{memberships.length ? "Choose a zonity to see its offerings." : "Join a zonity to find offerings near you."}</p>}
        </>}
        <button className={memberships?.length ? "button button--secondary" : "button button--primary"} type="button" onClick={() => setJoinDialogOpen(true)}>Find a zonity</button>
      </section>
    )}
    {joinDialogOpen && <NearbyJoinDialog onClose={() => setJoinDialogOpen(false)} onJoined={() => { if (!cache) void membership.retry(); }} />}
  </section>;
}

function ApplicationAccountPage(props: { onLogout?: () => Promise<void> }): React.JSX.Element {
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const memberships = membership.data?.memberships;
  return <section className="mobile-workspace__page">
    <h1>Account</h1>
    <section className="mobile-workspace__section">
      <h2>Your zonities</h2>
      <ResourceState {...membership} label="zonity memberships" />
      {memberships && (memberships.length
        ? <ul>{memberships.map((item) => <li key={zonityKey(item)}>{item.name}</li>)}</ul>
        : <p>You haven’t joined a zonity yet.</p>)}
      <ResourceLink className="button button--secondary" href="/app">Go to offerings</ResourceLink>
    </section>
    {props.onLogout && <div><button className="button button--secondary" type="button" onClick={() => void props.onLogout?.()}>Sign out</button></div>}
  </section>;
}

function NearbyJoinDialog(props: { onClose: () => void; onJoined: () => void }): React.JSX.Element {
  const { zones, status, selected, setSelected, joinMode, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive, showLocationActions } = useNearbyDiscovery({ onJoined: props.onJoined });
  const dialog = useRef<HTMLElement>(null);
  const close = useRef(props.onClose);
  close.current = props.onClose;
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

  return <div className="application-modal-scrim" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) props.onClose(); }}>
    <section ref={dialog} className="application-modal" role="dialog" aria-modal="true" aria-labelledby="application-nearby-title">
      <header className="application-modal__header">
        <div><p className="application-landing__eyebrow application-landing__eyebrow--sentence">zonity access</p><h2 id="application-nearby-title">Choose a zonity</h2></div>
        <button className="application-modal__close" type="button" onClick={props.onClose} aria-label="Close">×</button>
      </header>
      {status === "locating" || status === "loading" ? <p className="application-modal__status">{status === "locating" ? "Getting your location…" : "Finding zonities near you…"}</p> : null}
      {location && choosingAnother ? <div className="application-location-panel">
        <LocationMap location={location} zones={[]} interactive={mapInteractive} onSelect={selectAnother} label={locationSource === "current" ? "Current location map" : "Pinned location map"} />
        <p className="application-location-panel__details">{locationSource === "current" ? "This is your current location" : "Pinned location"} · {formatLocation(location)}.</p>
        {locationNeedsSearch ? <p className="application-location-panel__hint">Location selected. Search this location when you are ready.</p> : <p className="application-location-panel__hint">Move the pin to choose a different place, then search this location.</p>}
      </div> : null}
      {locationNeedsSearch ? <button className="button button--primary application-modal__primary" type="button" onClick={() => { if (location) void findNearby(location, "pinned"); }}>Search this location</button> : null}
      {status === "ready" && zones.length > 0 && !locationNeedsSearch && !choosingAnother ? <>
        <div className="application-zone-list">{zones.map((zone) => <label className="application-zone-option" key={zone.id}><input type="radio" name="landing-zone" value={zone.id} checked={selected === zone.id} disabled={joining} onChange={() => setSelected(zone.id)} /><span><strong>{zone.name}</strong><small>{zone.inside_boundary ? "You’re inside this zonity" : `${zone.distance_km.toFixed(1)} km from center`}</small></span></label>)}</div>
        <button className="button button--primary application-modal__primary" type="button" disabled={!selected || joining} onClick={() => void join()}>Request access</button>
      </> : null}
      {status === "ready" && zones.length === 0 && !locationNeedsSearch && !choosingAnother ? <div className="application-modal__empty"><p>There are no zonities within 10 km of your current location yet.</p><button className="button button--primary application-modal__primary" type="button" onClick={startMapPick}>Choose another location</button></div> : null}
      {status === "joined" ? <p className="application-modal__empty">{joinMode === "auto_no_admin" ? "You joined this zonity." : "Your request was sent to the zonity admin."}</p> : null}
      {error ? <p className="form-error" role="alert">{error}</p> : null}
      {status === "joined" || (showLocationActions && (!location || !choosingAnother)) ? <footer className="application-modal__footer">
        {showLocationActions && location && !choosingAnother ? <button className="button button--ghost application-modal__action" type="button" onClick={startMapPick}>Choose another location</button> : null}
        {showLocationActions && !location ? <button className="button button--ghost application-modal__action" type="button" onClick={() => void locate()}>Try current location</button> : null}
        {status === "joined" ? <button className="button button--ghost application-modal__action" type="button" onClick={props.onClose}>Done</button> : null}
      </footer> : null}
    </section>
  </div>;
}

function NearbyDiscoveryPage(): React.JSX.Element {
  const discoveryToken = new URLSearchParams(window.location.search).get("token") || "";
  const { zones, status, selected, setSelected, joinMode, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive } = useNearbyDiscovery({ discoveryToken, locationStorageKey: `zonited-onboarding-location:${discoveryToken || "session"}`, verifySession: true });

  return <PageFrame title="Find nearby zonities" eyebrow="Discovery" description="We’ll use your current location to find nearby zonities. Choose another location only if you need to search elsewhere." pathname="/app/discover" onNavigate={navigate} tabs={[]}>
    <div className="application-home">
      <Card title={choosingAnother ? "Choose another location" : "Nearby zonities"} subtitle={choosingAnother ? "Move the pin to choose a different place, then search this location." : "Your current location is used to find nearby zonities."}>
        <div className="button-row">
          {!location && status !== "locating" && status !== "loading" ? <button className="button button--primary" type="button" onClick={() => void locate()}>Try current location</button> : null}
          {location && status !== "joined" && status !== "locating" && status !== "loading" && !choosingAnother ? <button className="button button--ghost" type="button" onClick={startMapPick}>Choose another location</button> : null}
          <button className="button button--ghost" type="button" onClick={() => navigate("/app")}>Back</button>
        </div>
        {location && choosingAnother ? <div className="application-location-panel">
          <LocationMap location={location} zones={[]} interactive={mapInteractive} onSelect={selectAnother} label={locationSource === "current" ? "Current location map" : "Pinned location map"} />
          <p className="application-location-panel__details">{locationSource === "current" ? "This is your current location" : "Pinned location"} · {formatLocation(location)}.</p>
          {locationNeedsSearch ? <p className="application-location-panel__hint">Location selected. Search this location when you are ready.</p> : <p className="application-location-panel__hint">Move the pin to choose a different place, then search this location.</p>}
        </div> : null}
        {locationNeedsSearch ? <button className="button button--primary" type="button" onClick={() => { if (location) void findNearby(location, "pinned"); }}>Search this location</button> : null}
        {error ? <p className="form-error" role="alert">{error}</p> : null}
      </Card>
      {status === "locating" || status === "loading" ? <p role="status">{status === "locating" ? "Getting your location…" : "Finding zonities near you…"}</p> : null}
      {status === "joined" ? <Card title={joinMode === "auto_no_admin" ? "You are in" : "Request sent"} subtitle={joinMode === "auto_no_admin" ? "This zonity does not have a zonity admin yet." : "The zonity admin can review your request."}><p>{joinMode === "auto_no_admin" ? "Your request was approved automatically because there is no active zonity admin." : "Your request is pending zonity admin approval."}</p></Card> : null}
      {status === "ready" && zones.length > 0 && !choosingAnother ? <Card title="Nearby zones" subtitle="Choose one to request access."><div className="application-zone-list">{zones.map((zone) => <label className="application-zone-option" key={zone.id}><input type="radio" name="zone" value={zone.id} checked={selected === zone.id} disabled={joining} onChange={() => setSelected(zone.id)} /><span><strong>{zone.name}</strong><small>{zone.inside_boundary ? "You’re inside this zonity" : `${zone.distance_km.toFixed(1)} km from center`}</small></span></label>)}</div><button className="button button--primary" type="button" disabled={!selected || joining} onClick={() => void join()}>Request access</button></Card> : null}
      {status === "ready" && zones.length === 0 && !locationNeedsSearch && !choosingAnother ? <Card title="No nearby zonities yet" subtitle="Search another location if you need to look elsewhere."><p>We did not find a public zonity within 10 km of your current location.</p><button className="button button--primary" type="button" onClick={startMapPick}>Choose another location</button></Card> : null}
    </div>
  </PageFrame>;
}

