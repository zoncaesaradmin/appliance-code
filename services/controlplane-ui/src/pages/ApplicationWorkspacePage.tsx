import React, { useState } from "react";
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

const loadMemberships = (signal: AbortSignal) => applicationAuth.memberships(signal);

function formatLocation(location: GeoLocation): string {
  const coordinates = `${location.latitude.toFixed(4)}°, ${location.longitude.toFixed(4)}°`;
  return location.accuracy && Number.isFinite(location.accuracy) ? `${coordinates} · accuracy about ${Math.round(location.accuracy)} m` : coordinates;
}

/**
 * First application PWA shell. Business screens can be added here without
 * changing the operator console route tree or its API contracts.
 */
export function ApplicationWorkspacePage(props: { pathname: string; session: Session }): React.JSX.Element {
  const module = offeringModules.resolve(props.pathname);
  if (module) return module.Component ? <module.Component pathname={props.pathname} /> : <section><h1>Offering page not found</h1><a href="/app">Application home</a></section>;
  if (props.pathname === "/app/discover") {
    return <NearbyDiscoveryPage />;
  }
  return <ApplicationLandingPage />;
}

function ApplicationLandingPage(): React.JSX.Element {
  const cache = useResourceClient();
  const [activeTab, setActiveTab] = useState<"services" | "orders" | "payments">("services");
  const membership = useResource(loadMemberships, { key: customerResources.memberships });
  const memberships = membership.data?.memberships || [];
  const membershipLoading = membership.loading;
  const membershipError = membership.error;
  const [joinDialogOpen, setJoinDialogOpen] = useState(false);

  const refreshMemberships = membership.retry;

  const hasMembership = memberships.length > 0;
  const landingTitle = hasMembership ? "Welcome to your zonity." : "Discover local services.";
  return <main className="application-landing">
    <section className="application-landing__intro" aria-labelledby="application-landing-title">
      <h1 id="application-landing-title">{landingTitle}</h1>
    </section>
    {!membershipLoading && <ResourceState {...membership} label="zonity memberships" />}
    {membershipLoading ? <p className="application-membership-loading">Loading your zonity access…</p> : hasMembership ? <>
      <ActiveMembershipSummary memberships={memberships} />
      <nav className="application-landing__tabs" aria-label="Application sections" role="tablist">
        {([['services', 'Services'], ['orders', 'Orders'], ['payments', 'Payments']] as const).map(([id, label]) => <button key={id} type="button" role="tab" aria-selected={activeTab === id} className={activeTab === id ? "application-landing__tab application-landing__tab--active" : "application-landing__tab"} onClick={() => setActiveTab(id)}>{label}</button>)}
      </nav>
      {activeTab === "services" ? <section className="application-service-grid" aria-label="Services">
        <article className="application-service-card application-service-card--primary"><div className="application-service-card__number">01</div><h2>Discover local services</h2><p>Find another zonity or explore nearby communities.</p><button className="application-service-card__action" type="button" onClick={() => setJoinDialogOpen(true)}>Find a zonity <span aria-hidden="true">↗</span></button></article>
        <article className="application-service-card"><div className="application-service-card__number">02</div><h2>Offerings</h2><p>Browse local offerings and send a request when offerings become available in your zonity.</p><span className="application-service-card__status">Coming next</span></article>
        <article className="application-service-card"><div className="application-service-card__number">03</div><h2>Payments</h2><p>Keep payment methods and receipts in one private place as services come online.</p><span className="application-service-card__status">Coming next</span></article>
      </section> : null}
      {activeTab === "orders" ? <section className="application-tab-empty"><p className="application-landing__eyebrow">REQUESTS</p><h2>Your requests will appear here.</h2><p>When offerings are available, this is where you will see the progress of every request.</p></section> : null}
      {activeTab === "payments" ? <section className="application-tab-empty"><p className="application-landing__eyebrow">PAYMENTS</p><h2>Payments will stay simple.</h2><p>Payment methods and receipts will be available here when services need them.</p></section> : null}
    </> : <section className="application-join-prompt" aria-labelledby="application-join-title">
      <div className="application-join-prompt__copy">
        <p id="application-join-title">Join a zonity near you.</p>
        {membershipError ? <p className="form-error" role="alert">{membershipError}</p> : null}
      </div>
      <button className="application-join-prompt__action" type="button" onClick={() => setJoinDialogOpen(true)}>Find a zonity <span aria-hidden="true">↗</span></button>
    </section>}
    {joinDialogOpen ? <NearbyJoinDialog onClose={() => setJoinDialogOpen(false)} onJoined={() => { if (!cache) void refreshMemberships(); }} /> : null}
  </main>;
}

function ActiveMembershipSummary(props: { memberships: ActiveMembership[] }): React.JSX.Element {
  const [primary, ...more] = props.memberships;
  return <section className="application-membership-summary" aria-label="Active zonity memberships">
    <div className="application-membership-summary__status"><span className="application-membership-summary__dot" aria-hidden="true" />Active</div>
    <div className="application-membership-summary__tile" title={primary.name}>
      <span className="application-membership-summary__initials" aria-hidden="true">{primary.name.trim().slice(0, 2).toUpperCase()}</span>
      <strong>{primary.name}</strong>
      {more.length > 0 ? <span className="application-membership-summary__more">+{more.length} more</span> : null}
    </div>
  </section>;
}

function NearbyJoinDialog(props: { onClose: () => void; onJoined: () => void }): React.JSX.Element {
  const { zones, status, selected, setSelected, joinMode, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive, showLocationActions } = useNearbyDiscovery({ onJoined: props.onJoined });

  return <div className="application-modal-scrim" role="presentation" onMouseDown={(event) => { if (event.target === event.currentTarget) props.onClose(); }}>
    <section className="application-modal" role="dialog" aria-modal="true" aria-labelledby="application-nearby-title">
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

