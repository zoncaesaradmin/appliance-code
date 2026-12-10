import { useCallback, useEffect, useRef, useState } from "react";
import type { MapLocation } from "../../components/LocationMap";
import { applicationAuth, presentedAuthError, requiresSignIn, type MembershipType, type NearbyZone } from "../../lib/applicationAuth";
import { navigate } from "../../lib/navigate";
import { useResourceClient } from "../../platform/ResourceBoundary";
import { customerResources } from "./resources";

export type GeoLocation = MapLocation & { accuracy?: number };
export type ZonityJoinResult = {
  zoneID: string;
  name: string;
  status: "approved" | "pending" | "rejected";
  membershipType?: MembershipType;
};
type Source = "current" | "pinned";
type Status = "idle" | "locating" | "loading" | "ready" | "joined";
const defaultMembershipType: MembershipType = "resident";

function cachedLocation(key?: string): GeoLocation | null {
  if (!key) return null;
  try {
    const value = JSON.parse(window.sessionStorage.getItem(key) || "null") as GeoLocation | null;
    return value && Number.isFinite(value.latitude) && Number.isFinite(value.longitude) ? value : null;
  } catch { return null; }
}

/** Both customer discovery surfaces share location, search and join behavior. */
export function useNearbyDiscovery(options: {
  discoveryToken?: string;
  locationStorageKey?: string;
  verifySession?: boolean;
  onJoined: (result: ZonityJoinResult) => void;
}) {
  const cache = useResourceClient();
  const { discoveryToken = "", locationStorageKey, verifySession = false } = options;
  const onJoined = useRef(options.onJoined);
  onJoined.current = options.onJoined;
  const active = useRef(false);
  const revision = useRef(0);
  const joinBusy = useRef<number | null>(null);
  const [zones, setZones] = useState<NearbyZone[]>([]);
  const [status, setStatus] = useState<Status>("locating");
  const [selected, setSelected] = useState("");
  const [membershipType, setMembershipType] = useState<MembershipType>(defaultMembershipType);
  const [joining, setJoining] = useState(false);
  const [error, setError] = useState("");
  const [location, setLocation] = useState<GeoLocation | null>(() => cachedLocation(locationStorageKey));
  const [locationSource, setLocationSource] = useState<Source>("current");
  const [choosingAnother, setChoosingAnother] = useState(false);
  const [locationNeedsSearch, setLocationNeedsSearch] = useState(false);

  const findNearby = useCallback(async (nextLocation: GeoLocation, source: Source = "current") => {
    if (joinBusy.current !== null) return;
    const current = ++revision.current;
    setLocation(nextLocation); setLocationSource(source); setSelected(""); setMembershipType(defaultMembershipType); setZones([]); setError("");
    setChoosingAnother(false); setLocationNeedsSearch(false); setStatus("loading");
    if (locationStorageKey) {
      try { window.sessionStorage.setItem(locationStorageKey, JSON.stringify(nextLocation)); } catch { /* Storage is an optional map fallback. */ }
    }
    try {
      const result = await applicationAuth.nearby(nextLocation.latitude, nextLocation.longitude, discoveryToken);
      if (!active.current || current !== revision.current) return;
      setZones(result.zones); setStatus("ready");
    } catch (reason) {
      if (!active.current || current !== revision.current) return;
      setError(presentedAuthError(reason, "Could not find nearby zonities.")); setStatus("idle");
    }
  }, [discoveryToken, locationStorageKey]);

  const locate = useCallback(() => {
    if (joinBusy.current !== null) return;
    const current = ++revision.current;
    setError(""); setSelected(""); setMembershipType(defaultMembershipType); setZones([]); setChoosingAnother(false); setStatus("locating");
    if (!navigator.geolocation) {
      setError("Location is not available in this browser."); setStatus("idle"); return;
    }
    navigator.geolocation.getCurrentPosition((position) => {
      if (active.current && current === revision.current) void findNearby({ latitude: position.coords.latitude, longitude: position.coords.longitude, accuracy: position.coords.accuracy });
    }, () => {
      if (!active.current || current !== revision.current) return;
      setError("We could not read your location. Allow location access and try again."); setStatus("idle");
    }, { enableHighAccuracy: true, maximumAge: 60000, timeout: 15000 });
  }, [findNearby]);

  useEffect(() => {
    active.current = true;
    joinBusy.current = null;
    setJoining(false);
    setLocation(cachedLocation(locationStorageKey));
    setLocationNeedsSearch(false);
    locate();
    return () => { active.current = false; revision.current += 1; };
  }, [locate, locationStorageKey]);

  function startMapPick() {
    if (joinBusy.current !== null) return;
    if (!location) { locate(); return; }
    revision.current += 1;
    setChoosingAnother(true); setLocationNeedsSearch(false); setError(""); setStatus("ready");
  }
  function selectAnother(nextLocation: MapLocation) {
    if (joinBusy.current !== null) return;
    revision.current += 1;
    setChoosingAnother(true); setLocation({ ...nextLocation }); setLocationSource("pinned");
    setLocationNeedsSearch(true); setZones([]); setSelected(""); setMembershipType(defaultMembershipType);
  }
  function selectZone(zoneID: string) {
    setSelected(zoneID);
    setMembershipType(defaultMembershipType);
    setError("");
  }
  function selectMembershipType(type: MembershipType) {
    setMembershipType(type);
    setError("");
  }
  async function join() {
    const zone = zones.find((candidate) => candidate.id === selected);
    if (!zone || !location || joinBusy.current !== null || status !== "ready" || choosingAnother) return;
    const current = revision.current;
    joinBusy.current = current; setJoining(true); setError("");
    try {
      if (verifySession) await applicationAuth.session();
      if (!active.current || current !== revision.current) return;
      const result = await applicationAuth.join(zone.id, location.latitude, location.longitude, membershipType);
      if (result.zone_id !== zone.id || (result.status !== "approved" && result.status !== "pending" && result.status !== "rejected")) {
        if (active.current && current === revision.current) setError("Could not confirm the status of your join request.");
        return;
      }
      if (result.status === "approved" && cache?.current()) void cache.invalidate([customerResources.memberships]);
      if (!active.current || current !== revision.current) return;
      setStatus("joined");
      onJoined.current({ zoneID: zone.id, name: zone.name, status: result.status, membershipType: result.membership_type });
    } catch (reason) {
      if (!active.current || current !== revision.current) return;
      if (verifySession && requiresSignIn(reason)) navigate(`/app/login?next=${encodeURIComponent(window.location.pathname + window.location.search)}`);
      else setError(presentedAuthError(reason, "Could not submit the join request."));
    } finally {
      if (joinBusy.current === current) joinBusy.current = null;
      if (active.current && current === revision.current) setJoining(false);
    }
  }
  const mapInteractive = Boolean(location) && !joining && !["joined", "locating", "loading"].includes(status);
  const showLocationActions = !joining && !["joined", "locating", "loading"].includes(status);
  return { zones, status, selected, selectZone, membershipType, selectMembershipType, error, location, locationSource, choosingAnother, locationNeedsSearch, joining, findNearby, locate, join, startMapPick, selectAnother, mapInteractive, showLocationActions };
}
