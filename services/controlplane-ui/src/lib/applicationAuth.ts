import { createCookieRequest } from "../platform/api/cookieRequest";
import { createCookieSession } from "../platform/api/cookieSession";
import type { components } from "../openapi-types";

export type MembershipType = components["schemas"]["ZonityMembershipType"];

export interface ApplicationSessionStatus {
  authenticated: boolean;
}

export interface NearbyZone {
  id: string;
  name: string;
  operator_account_id?: string;
  zone_type?: "residential" | "commercial";
  access_scope?: "operator" | "platform_shared";
  latitude: number;
  longitude: number;
  distance_km: number;
  inside_boundary?: boolean;
}

export interface ActiveMembership {
	operator_account_id?: string;
	zone_id: string;
	name: string;
	zone_type?: "residential" | "commercial";
  membership_type?: MembershipType;
  has_unit_directory?: boolean;
  unit_portion?: string;
}

function normalizeMemberships(value: unknown): ActiveMembership[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((candidate) => {
    if (!candidate || typeof candidate !== "object") return [];
    const raw = candidate as Record<string, unknown>;
    const zoneID = typeof raw.zone_id === "string" ? raw.zone_id.trim() : "";
    const name = typeof raw.name === "string" ? raw.name.trim() : "";
    const operatorAccountID = typeof raw.operator_account_id === "string" ? raw.operator_account_id.trim() : "";
    const zoneType = raw.zone_type === "residential" || raw.zone_type === "commercial" ? raw.zone_type : undefined;
    const membershipType = raw.membership_type === "resident" || raw.membership_type === "non_resident" ? raw.membership_type : undefined;
    const unitPortion = typeof raw.unit_portion === "string" ? raw.unit_portion.trim() : "";
    return zoneID && name ? [{ zone_id: zoneID, name,
      ...(operatorAccountID ? { operator_account_id: operatorAccountID } : {}),
      ...(zoneType ? { zone_type: zoneType } : {}), ...(membershipType ? { membership_type: membershipType } : {}),
      ...(raw.has_unit_directory === true ? { has_unit_directory: true } : {}), ...(unitPortion ? { unit_portion: unitPortion } : {}) }] : [];
  });
}

function normalizeNearbyZones(value: unknown): NearbyZone[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((candidate) => {
    if (!candidate || typeof candidate !== "object") return [];
    const raw = candidate as Record<string, unknown>;
    const id = typeof raw.id === "string" ? raw.id.trim() : "";
    const name = typeof raw.name === "string" ? raw.name.trim() : "";
    const latitude = typeof raw.latitude === "number" ? raw.latitude : Number(raw.latitude);
    const longitude = typeof raw.longitude === "number" ? raw.longitude : Number(raw.longitude);
    const distanceKM = typeof raw.distance_km === "number" ? raw.distance_km : Number(raw.distance_km);
    if (!id || !name || !Number.isFinite(latitude) || !Number.isFinite(longitude) || !Number.isFinite(distanceKM)) return [];
    if (latitude < -90 || latitude > 90 || longitude < -180 || longitude > 180 || distanceKM < 0) return [];
    const insideBoundary = typeof raw.inside_boundary === "boolean" ? raw.inside_boundary : undefined;
    const operatorAccountID = typeof raw.operator_account_id === "string" ? raw.operator_account_id.trim() : "";
    const zoneType = raw.zone_type === "residential" || raw.zone_type === "commercial" ? raw.zone_type : undefined;
    const accessScope = raw.access_scope === "operator" || raw.access_scope === "platform_shared" ? raw.access_scope : undefined;
    return [{ id, name, latitude, longitude, distance_km: distanceKM, ...(operatorAccountID ? { operator_account_id: operatorAccountID } : {}), ...(zoneType ? { zone_type: zoneType } : {}), ...(accessScope ? { access_scope: accessScope } : {}), ...(insideBoundary === undefined ? {} : { inside_boundary: insideBoundary }) }];
  });
}

// Sentences the identity service writes for the person using the app.
// Transport failures, HTTP reason phrases, and operator diagnostics stay off the page.
const memberMessages = new Set([
  "Enter a valid mobile number with country code.",
  "Too many attempts. Try again later.",
  "Could not send a code. Try again.",
  "The code is invalid or expired.",
  "Could not verify the code. Try again.",
  "Sign-in is unavailable.",
  "Too many requests. Try again later.",
  "Send a valid location within the search radius.",
  "This link has expired. Start again from your channel.",
  "Nearby zone discovery is unavailable.",
  "Sign in first.",
  "Memberships are unavailable.",
  "Choose a valid zone and share your location.",
  "You are outside this zonity's join radius.",
  "Your membership in this zonity is no longer active.",
  "Choose a membership type.",
  "You already have an active membership of this type in another zonity.",
  "You already have a membership or join request for this zonity.",
  "You are already a member of this Zonity.",
  "Could not submit the zone request.",
  "Enter a zone name between 2 and 100 characters.",
  "Sign in before requesting a new zonity.",
  "Could not submit the zonity request.",
  "Onboarding is unavailable."
]);

export class ApplicationAuthError extends Error {
  readonly status: number;

  constructor(status: number, message: string, public readonly code?: string, public readonly requestId?: string) {
    super(message);
    this.name = "ApplicationAuthError";
    this.status = status;
  }
}

export function presentedAuthError(reason: unknown, fallback: string): string {
  return reason instanceof ApplicationAuthError ? reason.message : fallback;
}

export function requiresSignIn(reason: unknown): boolean {
  return reason instanceof ApplicationAuthError && reason.status === 401;
}

const request = createCookieRequest(ApplicationAuthError, memberMessages);
const cookieSession = createCookieSession("customer", ApplicationAuthError);

export const applicationAuth = {
  session(): Promise<ApplicationSessionStatus> {
    return cookieSession.session(() => request<ApplicationSessionStatus>("/api/app/v1/auth/session", "Sign-in is unavailable."));
  },
  async memberships(signal?: AbortSignal): Promise<{ memberships: ActiveMembership[] }> {
    const result = await request<{ memberships?: unknown }>("/api/app/v1/onboarding/memberships", "Could not load your zonity memberships.", { signal });
    return { memberships: normalizeMemberships(result?.memberships) };
  },
  challenge(phone: string): Promise<{ challenge_id: string }> {
    return request<{ challenge_id: string }>("/api/app/v1/auth/otp/challenges", "Could not send a code. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ phone })
    });
  },
  verify(challengeId: string, code: string): Promise<void> {
    return cookieSession.verify(() => request<void>("/api/app/v1/auth/otp/verify", "Could not verify the code. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ challenge_id: challengeId, code })
    }));
  },
  logout(): Promise<void> {
    return cookieSession.logout(() => request<void>("/api/app/v1/auth/logout", "Could not sign out. Try again.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: "{}"
    }));
  },
  async nearby(latitude: number, longitude: number, discoveryToken = "", offset = 0): Promise<{ zones: NearbyZone[]; next_offset?: number }> {
    const result = await request<{ zones?: unknown; next_offset?: number }>("/api/app/v1/onboarding/nearby", "Could not find nearby zonities.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ latitude, longitude, radius_km: 10, ...(offset ? { offset } : {}), ...(discoveryToken ? { discovery_token: discoveryToken } : {}) })
    });
    const next = result?.next_offset;
    return { zones: normalizeNearbyZones(result?.zones), ...(next != null && Number.isInteger(next) && next > offset ? { next_offset: next } : {}) };
  },
  join(zoneID: string, latitude: number, longitude: number, membershipType: MembershipType): Promise<{ zone_id: string; status: string; approval_mode: string; membership_type?: MembershipType }> {
    return request<{ zone_id: string; status: string; approval_mode: string; membership_type?: MembershipType }>("/api/app/v1/onboarding/join", "Could not submit the join request.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ zone_id: zoneID, latitude, longitude, membership_type: membershipType })
    });
  },
  requestZone(name: string): Promise<{ name: string; status: string }> {
    return request<{ name: string; status: string }>("/api/app/v1/onboarding/zone-requests", "Could not submit the zonity request.", {
      method: "POST",
      headers: { Origin: window.location.origin },
      body: JSON.stringify({ name })
    });
  }
};
