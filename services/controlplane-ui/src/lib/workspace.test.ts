import { describe, expect, it } from "vitest";
import {
  consolePath,
  defaultAuthenticatedPath,
  defaultAuthenticatedPathForHost,
  defaultLoginPath,
  defaultLoginPathForHost,
  isApplicationHost,
  isApplicationEntryPath,
  isApplicationPath,
  isApplicationSession,
  isGeoPath,
  isProviderHost,
  isProviderEntryPath,
  isProviderHostPath,
  isOperatorHost,
  isOperatorHostPath,
  loginDestination,
  resolveWorkspace,
  safeNextPath,
  workspaceForPath
} from "./workspace";

describe("workspace routing", () => {
  it.each([
    ["/", "provider.example.test", "application-core", "provider"],
    ["/", "operator.example.test", "application-core", "operator"],
    ["/", "app.example.test", "core", "app"],
    ["/", "192.0.2.10", "application-core", "app"],
    ["/", "192.0.2.10", "core", "console"],
    ["/app/login", "provider.example.test", "core", "app"],
    ["/provider/login", "operator.example.test", "application-core", "provider"],
    ["/operator/login", "provider.example.test", "application-core", "operator"],
    ["/geo/login", "provider.example.test", "application-core", "geo"],
    ["/console/login", "provider.example.test", "application-core", "provider"],
    ["/home", "operator.example.test", "application-core", "operator"],
    ["/admin/system-status", "provider.example.test", "application-core", "console"],
    ["/console/admin/system-status", "provider.example.test", "application-core", "console"],
    ["/console/admin/system-status", "operator.example.test", "application-core", "console"],
    ["/console/manage/files", "provider.example.test", "application-core", "console"],
    ["/home/details", "operator.example.test", "application-core", "console"],
    ["/app/login", "192.0.2.10", "core", "app"],
    ["/provider/login", "192.0.2.10", "core", "provider"],
    ["/operator/login", "192.0.2.10", "core", "operator"]
  ])("resolves %s on %s with profile %s to %s", (path, host, profile, workspace) => {
    expect(resolveWorkspace(path, host, profile).workspace).toBe(workspace);
  });
  it("does not revive disabled audience roots from a shared host prefix", () => {
    const target = window as Window & { ZON_WORKSPACE_HOSTS?: { provider: string; operator: string; customer: string } };
    for (const hostname of ["provider.example.test", "operator.example.test"]) {
      target.ZON_WORKSPACE_HOSTS = { provider: "", operator: "", customer: hostname };
      try {
        expect(defaultLoginPathForHost(hostname, "core")).toBe("/app/login");
        expect(isProviderHost(hostname)).toBe(false);
        expect(isOperatorHost(hostname)).toBe(false);
      } finally { delete target.ZON_WORKSPACE_HOSTS; }
    }
  });
  it("uses install-time host names without changing explicit LAN paths", () => {
    const target = window as Window & { ZON_WORKSPACE_HOSTS?: { provider: string; operator: string } };
    target.ZON_WORKSPACE_HOSTS = { provider: "partners.example.test", operator: "desk.example.test" };
    try {
      expect(defaultLoginPathForHost("partners.example.test", "application-core")).toBe("/provider/login");
      expect(defaultLoginPathForHost("desk.example.test", "application-core")).toBe("/operator/login");
      expect(isProviderHost("provider.other.example.test")).toBe(false);
      expect(isProviderEntryPath("/provider/login", "192.168.1.101")).toBe(true);
      expect(workspaceForPath("/operator/login")).toBe("operator");
    } finally { delete target.ZON_WORKSPACE_HOSTS; }
  });
  it("treats the explicit app namespace as application context", () => {
    expect(workspaceForPath("/app")).toBe("app");
    expect(workspaceForPath("/app/discover")).toBe("app");
    expect(isApplicationPath("/app/login")).toBe(true);
    expect(workspaceForPath("/")).toBe("console");
    expect(workspaceForPath("/", "application-core")).toBe("app");
    expect(workspaceForPath("/geo")).toBe("geo");
    expect(isGeoPath("/geo/login")).toBe(true);
    expect(workspaceForPath("/", "geo-zone")).toBe("console");
  });

  it("does not treat an operator session as an application session", () => {
    expect(isApplicationSession({ domain: "local", authMethod: "password" })).toBe(false);
    expect(isApplicationSession({ domain: "local", authMethod: "session" })).toBe(false);
    expect(isApplicationSession({ domain: "application", authMethod: "mobile_otp" })).toBe(true);
  });

  it("keeps the app.* customer audience when only non-customer hosts are configured", () => {
    const target = window as Window & { ZON_WORKSPACE_HOSTS?: { customer: string; provider: string; operator: string } };
    target.ZON_WORKSPACE_HOSTS = { customer: "", provider: "provider.zonited.com", operator: "operator.zonited.com" };
    try {
      expect(isApplicationHost("app.zonited.com")).toBe(true);
      expect(defaultLoginPathForHost("app.zonited.com", "core")).toBe("/app/login");
    } finally {
      delete target.ZON_WORKSPACE_HOSTS;
    }
  });

  it("keeps legacy console paths on the provider host in the provider workspace", () => {
    expect(isProviderHost("provider.tenant.example.test")).toBe(true);
    expect(isProviderHost("provider.example.test:443")).toBe(true);
    expect(isProviderHost("app.customer.example.test")).toBe(false);
    expect(isOperatorHost("operator.other.example.test")).toBe(true);
    expect(isOperatorHost("app.customer.example.test")).toBe(false);
    expect(isProviderHostPath("/", "provider.tenant.example.test")).toBe(true);
    expect(isProviderHostPath("/home", "provider.tenant.example.test")).toBe(true);
    expect(isProviderHostPath("/console/login", "provider.tenant.example.test")).toBe(true);
    expect(isProviderHostPath("/provider/login", "provider.tenant.example.test")).toBe(true);
    expect(isProviderHostPath("/home", "app.customer.example.test")).toBe(false);
    expect(isProviderEntryPath("/provider/login", "192.168.1.20")).toBe(true);
    expect(isProviderEntryPath("/home", "192.168.1.20")).toBe(false);
    expect(isOperatorHostPath("/", "operator.other.example.test")).toBe(true);
    expect(isOperatorHostPath("/operator/login", "operator.other.example.test")).toBe(true);
    expect(isOperatorHostPath("/app/login", "operator.other.example.test")).toBe(false);
  });

  it("maps console paths to the existing shell without changing legacy URLs", () => {
    expect(consolePath("/console")).toBe("/home");
    expect(consolePath("/console/admin/system-status")).toBe("/admin/system-status");
    expect(consolePath("/console/manage/files")).toBe("/manage/files");
    expect(consolePath("/home")).toBe("/home");
  });

  it("uses a code-defined profile policy with a console fallback", () => {
    expect(defaultLoginPath("application-core")).toBe("/app/login");
    expect(defaultAuthenticatedPath("application-core")).toBe("/app");
    expect(defaultLoginPath("geo-zone")).toBe("/console/login");
    expect(defaultAuthenticatedPath("geo-zone")).toBe("/home");
    expect(isApplicationEntryPath("/", "application-core")).toBe(true);
    expect(defaultLoginPath("core")).toBe("/console/login");
    expect(defaultAuthenticatedPath("unknown-profile")).toBe("/home");
    expect(defaultLoginPathForHost("app.customer.example.test", "core")).toBe("/app/login");
    expect(defaultAuthenticatedPathForHost("app.customer.example.test", "core")).toBe("/app");
    expect(defaultLoginPathForHost("provider.tenant.example.test", "core")).toBe("/provider/login");
    expect(defaultLoginPathForHost("operator.other.example.test", "core")).toBe("/operator/login");
    expect(isApplicationEntryPath("/", "unknown-profile")).toBe(false);
  });

  it("rejects external, API, and authentication destinations", () => {
    expect(safeNextPath("//evil.example")).toBe("/home");
    expect(safeNextPath("/api/v1/auth/session")).toBe("/home");
    expect(safeNextPath("/login")).toBe("/home");
    expect(safeNextPath("/console/login")).toBe("/home");
    expect(safeNextPath("/app/login")).toBe("/home");
    expect(safeNextPath("/geo/login")).toBe("/home");
    expect(safeNextPath("/operator/login")).toBe("/home");
    expect(safeNextPath("/console")).toBe("/console");
  });

  it("preserves a direct console or app intent through login", () => {
    expect(loginDestination("/", "")).toBe("/home");
    expect(loginDestination("/", "", "application-core")).toBe("/app");
    expect(loginDestination("/console", "")).toBe("/home");
    expect(loginDestination("/login", "")).toBe("/home");
    expect(loginDestination("/console/login", "")).toBe("/home");
    expect(loginDestination("/app", "")).toBe("/app");
    expect(loginDestination("/app/login", "")).toBe("/app");
    expect(loginDestination("/geo", "")).toBe("/geo");
    expect(loginDestination("/geo/login", "")).toBe("/geo");
    expect(loginDestination("/operator/login", "")).toBe("/operator");
    expect(loginDestination("/console/login", "?next=%2Fconsole%2Fadmin%2Fprofiles")).toBe(
      "/console/admin/profiles"
    );
  });
});

