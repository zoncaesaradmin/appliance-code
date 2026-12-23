import type { Session } from "../types";

export type Workspace = "app" | "console" | "geo" | "provider" | "operator";

type LandingPolicy = {
  loginPath: "/app/login" | "/console/login" | "/geo/login" | "/provider/login" | "/operator/login";
  authenticatedPath: "/app" | "/home" | "/geo" | "/provider" | "/operator";
};

const workspaceLandingPolicies: Record<Workspace, LandingPolicy> = {
  console: { loginPath: "/console/login", authenticatedPath: "/home" },
  app: { loginPath: "/app/login", authenticatedPath: "/app" },
  geo: { loginPath: "/geo/login", authenticatedPath: "/geo" },
  provider: { loginPath: "/provider/login", authenticatedPath: "/provider" },
  operator: { loginPath: "/operator/login", authenticatedPath: "/operator" }
};
const defaultLandingPolicy = workspaceLandingPolicies.console;

// Profile-specific entry behavior belongs in code, not in install-time
// configuration. Add a profile here when it needs a different public entry;
// every unlisted profile safely uses the appliance console default.
const profileLandingPolicies: Record<string, LandingPolicy> = {
  "application-core": workspaceLandingPolicies.app
};

const INTERNAL_PATH = /^(?:\/(?:app|console|geo|provider|operator|home|manage|analyze|admin|account)(?:\/|$)|\/$)/;

function normalizedHostname(hostname: string): string {
  return hostname.trim().toLowerCase().split(":", 1)[0];
}

export function isApplicationHost(hostname: string): boolean {
  const normalized = normalizedHostname(hostname);
  const hosts = workspaceHosts();
  return hosts
    ? hosts.customer
      ? normalized === normalizedHostname(hosts.customer)
      : normalized.startsWith("app.")
    : normalized.startsWith("app.");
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

/** Keep only legacy entry aliases on audience hosts; deep console links retain
 * their explicit appliance workspace. Ignore one optional trailing slash. */
function isWorkspaceHostAlias(pathname: string): boolean {
  return ["/", "/home", "/console", "/console/login", "/login"].includes(pathname.replace(/\/$/, "") || "/");
}

/** Keep legacy entry URLs on provider hosts in the provider flow. */
export function isProviderHost(hostname: string): boolean {
  const normalized = normalizedHostname(hostname);
  const hosts = workspaceHosts();
  return hosts ? !!hosts.provider && normalized === normalizedHostname(hosts.provider) : normalized.startsWith("provider.");
}

export function isOperatorHost(hostname: string): boolean {
  const normalized = normalizedHostname(hostname);
  const hosts = workspaceHosts();
  return hosts ? !!hosts.operator && normalized === normalizedHostname(hosts.operator) : normalized.startsWith("operator.");
}

function workspaceHosts(): { provider?: string; operator?: string; customer?: string } | undefined {
  return (window as Window & { ZON_WORKSPACE_HOSTS?: { provider?: string; operator?: string; customer?: string } }).ZON_WORKSPACE_HOSTS;
}

export function customerWorkspaceHref(path: string): string {
  const hostname = workspaceHosts()?.customer;
  if (!hostname) return path;
  const url = new URL(path, window.location.origin);
  url.hostname = hostname;
  return url.href;
}

export function isProviderHostPath(pathname: string, hostname: string): boolean {
  if (!isProviderHost(hostname)) {
    return false;
  }
  return isProviderPath(pathname) || isWorkspaceHostAlias(pathname);
}

/** Explicit provider paths select provider authentication even on a LAN IP;
 * the provider hostname only adds the root landing-page behavior. */
export function isProviderEntryPath(pathname: string, hostname: string): boolean {
  return isProviderPath(pathname) || isProviderHostPath(pathname, hostname);
}

/** Keep legacy entry URLs on operator hosts in the operator flow. */
export function isOperatorHostPath(pathname: string, hostname: string): boolean {
  if (!isOperatorHost(hostname)) {
    return false;
  }
  return isOperatorPath(pathname) || isWorkspaceHostAlias(pathname);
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
  if (isProviderHost(hostname)) {
    return workspaceLandingPolicies.provider;
  }
  if (isOperatorHost(hostname)) {
    return workspaceLandingPolicies.operator;
  }
  if (isApplicationHost(hostname)) {
    return workspaceLandingPolicies.app;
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

/** Explicit audience namespaces win over hosts. Legacy console/home aliases
 * remain audience entrypoints on provider/operator hosts; other console paths
 * keep appliance chrome. Only root navigation falls back to the profile. */
export function resolveWorkspace(pathname: string, hostname: string, profile?: string | null): LandingPolicy & { workspace: Workspace } {
  let workspace = workspaceForPath(pathname);
  if (workspace === "console") {
    if (isProviderHostPath(pathname, hostname)) workspace = "provider";
    else if (isOperatorHostPath(pathname, hostname)) workspace = "operator";
    else if (pathname === "/") workspace = workspaceForPath(landingPolicyForHost(hostname, profile).authenticatedPath);
  }
  return { workspace, ...workspaceLandingPolicies[workspace] };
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
  if (/[\\\u0000-\u0020]/.test(value)) return fallback;
  const url = new URL(value, "https://workspace.invalid");
  const path = url.pathname.replace(/\/$/, "") || "/";
  if (["/login", "/console/login", "/app/login", "/geo/login", "/provider/login", "/operator/login", "/setup"].includes(path)) return fallback;
  return INTERNAL_PATH.test(url.pathname) ? url.pathname + url.search + url.hash : fallback;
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

/** Replace an expired page with its audience's sign-in and keep its local return path. */
export function workspaceSignInPath(loginPath: LandingPolicy["loginPath"], destination: string): string {
  const fallback = Object.values(workspaceLandingPolicies).find(policy => policy.loginPath === loginPath)!.authenticatedPath;
  const next = safeNextPath(destination, fallback);
  return next === fallback ? loginPath : `${loginPath}?${new URLSearchParams({ next })}`;
}

