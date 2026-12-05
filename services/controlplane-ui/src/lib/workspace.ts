import type { Session } from "../types";

export type Workspace = "app" | "console" | "geo" | "provider" | "operator";

type LandingPolicy = {
  loginPath: "/app/login" | "/console/login" | "/geo/login" | "/provider/login" | "/operator/login";
  authenticatedPath: "/app" | "/home" | "/geo" | "/provider" | "/operator";
};

const defaultLandingPolicy: LandingPolicy = {
  loginPath: "/console/login",
  authenticatedPath: "/home"
};

// Profile-specific entry behavior belongs in code, not in install-time
// configuration. Add a profile here when it needs a different public entry;
// every unlisted profile safely uses the operator console default.
const profileLandingPolicies: Record<string, LandingPolicy> = {
  "application-core": {
    loginPath: "/app/login",
    authenticatedPath: "/app"
  }
};

const INTERNAL_PATH = /^(?:\/(?:app|console|geo|provider|operator|home|manage|analyze|admin|account)(?:\/|$)|\/$)/;

function normalizedHostname(hostname: string): string {
  return hostname.trim().toLowerCase().split(":", 1)[0];
}

export function isApplicationHost(hostname: string): boolean {
  const normalized = normalizedHostname(hostname);
  return normalized === "app.zonited.com" || normalized.startsWith("app.");
}

export function isApplicationPath(pathname: string): boolean {
  return pathname === "/app" || pathname.startsWith("/app/");
}

export function isGeoPath(pathname: string): boolean {
  return pathname === "/geo" || pathname.startsWith("/geo/");
}

export function isProviderPath(pathname: string): boolean {
  return pathname === "/provider" || pathname.startsWith("/provider/");
}

export function isOperatorPath(pathname: string): boolean {
  return pathname === "/operator" || pathname.startsWith("/operator/");
}

/** Keep legacy console URLs on provider.zonited.com in the provider flow. */
export function isProviderHost(hostname: string): boolean {
  const normalized = normalizedHostname(hostname);
  return normalized === "provider.zonited.com" || normalized.startsWith("provider.");
}

export function isOperatorHost(hostname: string): boolean {
  const normalized = normalizedHostname(hostname);
  return normalized === "operator.zonited.com" || normalized.startsWith("operator.");
}

export function isProviderHostPath(pathname: string, hostname: string): boolean {
  if (!isProviderHost(hostname)) {
    return false;
  }
  return (
    isProviderPath(pathname) ||
    pathname === "/" ||
    pathname === "/home" ||
    pathname.startsWith("/home/") ||
    pathname === "/console" ||
    pathname.startsWith("/console/") ||
    pathname === "/login"
  );
}

/** Explicit provider paths select provider authentication even on a LAN IP;
 * the provider hostname only adds the root landing-page behavior. */
export function isProviderEntryPath(pathname: string, hostname: string): boolean {
  return isProviderPath(pathname) || isProviderHostPath(pathname, hostname);
}

/** Keep legacy console URLs on operator.zonited.com in the operator flow. */
export function isOperatorHostPath(pathname: string, hostname: string): boolean {
  if (!isOperatorHost(hostname)) {
    return false;
  }
  return (
    pathname === "/" ||
    pathname === "/home" ||
    pathname.startsWith("/home/") ||
    pathname === "/console" ||
    pathname.startsWith("/console/") ||
    pathname === "/login" ||
    pathname === "/operator" ||
    pathname.startsWith("/operator/")
  );
}

export function landingPolicyForProfile(profile: string | null | undefined): LandingPolicy {
  const normalized = (profile ?? "").trim().toLowerCase();
  return profileLandingPolicies[normalized] ?? defaultLandingPolicy;
}

export function defaultLoginPath(profile: string | null | undefined): LandingPolicy["loginPath"] {
  return landingPolicyForProfile(profile).loginPath;
}

export function defaultAuthenticatedPath(profile: string | null | undefined): LandingPolicy["authenticatedPath"] {
  return landingPolicyForProfile(profile).authenticatedPath;
}

/** Hostnames are the public product entrypoints; profiles remain the fallback
 * for appliance-local and legacy hostnames. */
export function landingPolicyForHost(hostname: string, profile: string | null | undefined): LandingPolicy {
  if (isApplicationHost(hostname)) {
    return { loginPath: "/app/login", authenticatedPath: "/app" };
  }
  if (isProviderHost(hostname)) {
    return { loginPath: "/provider/login", authenticatedPath: "/provider" };
  }
  if (isOperatorHost(hostname)) {
    return { loginPath: "/operator/login", authenticatedPath: "/operator" };
  }
  return landingPolicyForProfile(profile);
}

export function defaultLoginPathForHost(hostname: string, profile: string | null | undefined): LandingPolicy["loginPath"] {
  return landingPolicyForHost(hostname, profile).loginPath;
}

export function defaultAuthenticatedPathForHost(hostname: string, profile: string | null | undefined): LandingPolicy["authenticatedPath"] {
  return landingPolicyForHost(hostname, profile).authenticatedPath;
}

export function isApplicationEntryPath(pathname: string, profile: string | null | undefined): boolean {
  return pathname === "/" && defaultLoginPath(profile) === "/app/login";
}

export function isGeoEntryPath(pathname: string, profile: string | null | undefined): boolean {
  return pathname === "/" && defaultLoginPath(profile) === "/geo/login";
}

/**
 * Application sessions are intentionally a separate identity contract from
 * the appliance's local operator sessions. The application OTP service will
 * issue this domain/method pair when it is integrated.
 */
export function isApplicationSession(session: Pick<Session, "domain" | "authMethod"> | null): boolean {
  return session?.domain === "application" && session.authMethod === "mobile_otp";
}

export function workspaceForPath(pathname: string, profile?: string | null): Workspace {
  if (isApplicationPath(pathname) || isApplicationEntryPath(pathname, profile)) {
    return "app";
  }
  if (isGeoPath(pathname) || isGeoEntryPath(pathname, profile)) {
    return "geo";
  }
  if (isProviderPath(pathname)) {
    return "provider";
  }
  if (pathname === "/operator" || pathname.startsWith("/operator/")) {
    return "operator";
  }
  return "console";
}

/** Convert the new console entry point to the existing shell routes. */
export function consolePath(pathname: string): string {
  if (pathname === "/console" || pathname === "/console/") {
    return "/home";
  }
  if (pathname.startsWith("/console/")) {
    const suffix = pathname.slice("/console".length);
    if (
      suffix === "/home" ||
      suffix.startsWith("/home/") ||
      suffix === "/manage" ||
      suffix.startsWith("/manage/") ||
      suffix === "/analyze" ||
      suffix.startsWith("/analyze/") ||
      suffix === "/admin" ||
      suffix.startsWith("/admin/") ||
      suffix === "/account" ||
      suffix.startsWith("/account/")
    ) {
      return suffix;
    }
  }
  return pathname;
}

/** Accept only an internal UI path as a post-login destination. */
export function safeNextPath(raw: string | null | undefined, fallback = "/home"): string {
  const value = (raw ?? "").trim();
  if (!value || value.length > 512 || !value.startsWith("/") || value.startsWith("//")) {
    return fallback;
  }
  if (
    value.includes("\\") ||
    value.startsWith("/api/") ||
    value === "/login" ||
    value === "/console/login" ||
    value === "/app/login" ||
    value === "/geo/login" ||
    value === "/provider/login" ||
    value === "/operator/login" ||
    value === "/setup"
  ) {
    return fallback;
  }
  return INTERNAL_PATH.test(value) ? value : fallback;
}

export function loginDestination(pathname: string, search: string, profile?: string | null): string {
  const requested = new URLSearchParams(search).get("next");
  if (requested) {
    return safeNextPath(requested);
  }
  if (pathname === "/console/login") {
    return "/home";
  }
  if (pathname === "/console" || pathname.startsWith("/console/")) {
    return consolePath(pathname);
  }
  if (isApplicationPath(pathname)) {
    if (pathname === "/app/login") {
      return "/app";
    }
    return pathname;
  }
  if (isGeoPath(pathname)) {
    return pathname === "/geo/login" ? "/geo" : pathname;
  }
  if (isProviderPath(pathname)) {
    return pathname === "/provider/login" ? "/provider" : pathname;
  }
  if (pathname === "/operator/login" || pathname === "/operator" || pathname.startsWith("/operator/")) {
    return pathname === "/operator/login" ? "/operator" : pathname;
  }
  return pathname === "/" ? defaultAuthenticatedPath(profile) : "/home";
}

