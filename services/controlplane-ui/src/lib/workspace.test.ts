import { describe, expect, it } from "vitest";
import {
  consolePath,
  defaultAuthenticatedPath,
  defaultAuthenticatedPathForHost,
  defaultLoginPath,
  defaultLoginPathForHost,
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
  safeNextPath,
  workspaceForPath
} from "./workspace";

describe("workspace routing", () => {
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

