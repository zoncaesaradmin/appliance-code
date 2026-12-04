import { describe, expect, it } from "vitest";
import {
  MODES,
  currentMode,
  isOperatorUser,
  isSystemAdministrator,
  modeUsesFeatureSelector,
  visibleFeatures,
  visibleModes
} from "./navigation";

describe("navigation model", () => {
  it("keeps Home as the direct landing page without a feature selector", () => {
    const home = MODES.find((mode) => mode.id === "home");

    expect(home?.defaultPath).toBe("/home");
    expect(home?.features).toHaveLength(0);
    expect(home && modeUsesFeatureSelector(home)).toBe(false);
  });

  it("uses transient feature selectors for Manage and Admin", () => {
    for (const id of ["manage", "admin"]) {
      const mode = MODES.find((entry) => entry.id === id);

      expect(mode, `${id} mode should exist`).toBeDefined();
      expect(mode?.features.length).toBeGreaterThan(0);
      expect(mode && modeUsesFeatureSelector(mode)).toBe(true);
    }
  });

  it("maps nested paths to the owning mode", () => {
    expect(currentMode("/manage/files").id).toBe("manage");
    expect(currentMode("/manage/videos").id).toBe("manage");
    expect(currentMode("/admin/system-status").id).toBe("admin");
    expect(currentMode("/admin/system-status/resources").id).toBe("admin");
    expect(currentMode("/admin/profiles").id).toBe("admin");
    expect(currentMode("/admin/licensing").id).toBe("admin");
    expect(currentMode("/admin/host-services").id).toBe("admin");
    expect(currentMode("/admin/host-services/mdns").id).toBe("admin");
    expect(currentMode("/admin/lan-services").id).toBe("admin");
    expect(currentMode("/admin/users").id).toBe("admin");
  });

  it("exposes operator user administration in the Operator mode", () => {
    const operator = MODES.find((mode) => mode.id === "operator");
    const userFeatures = operator?.features.filter((feature) => feature.path === "/operator/users") ?? [];

    expect(userFeatures).toHaveLength(1);
    expect(userFeatures[0]).toMatchObject({
      label: "Operator users",
      path: "/operator/users"
    });
  });

  it("lists Videos under Manage only when the video capability is enabled", () => {
    const manage = MODES.find((mode) => mode.id === "manage");
    expect(manage?.features.some((feature) => feature.path === "/manage/videos")).toBe(true);
    expect(visibleFeatures(manage!, []).some((feature) => feature.path === "/manage/videos")).toBe(
      false
    );
    expect(
      visibleFeatures(manage!, ["video"]).some((feature) => feature.path === "/manage/videos")
    ).toBe(true);
  });

  it("lists AI Chat under Manage for every inference-capable appliance user", () => {
    const manage = MODES.find((mode) => mode.id === "manage");
    expect(manage?.features.some((feature) => feature.path === "/manage/ai-chat")).toBe(true);
    expect(visibleFeatures(manage!, []).some((feature) => feature.path === "/manage/ai-chat")).toBe(false);
    expect(visibleFeatures(manage!, ["inference"]).some((feature) => feature.path === "/manage/ai-chat")).toBe(true);
    // open-webui is not required to see the nav entry; the Coding Chat page
    // explains when the Web UI is not enabled in the profile.
    expect(visibleFeatures(manage!, ["inference", "open-webui"]).some((feature) => feature.path === "/manage/ai-chat")).toBe(true);
  });

  it("lists LAN Services under Admin and not under Manage", () => {
    const manage = MODES.find((mode) => mode.id === "manage");
    const admin = MODES.find((mode) => mode.id === "admin");
    expect(manage?.features.some((feature) => feature.path.includes("dns"))).toBe(false);
    expect(admin?.features.some((feature) => feature.path === "/admin/lan-services")).toBe(true);
    expect(admin?.features.find((feature) => feature.path === "/admin/lan-services")?.label).toBe(
      "LAN Services"
    );
  });

  it("falls back to Home for unknown paths", () => {
    expect(currentMode("/does-not-exist").id).toBe("home");
  });

  it("keeps Admin visible for system administrator sessions", () => {
    const modes = visibleModes({
      session: { username: "admin", permissions: [] }
    });

    expect(modes.map((mode) => mode.id)).toContain("admin");
  });

  it("hides Admin for non-administrator sessions", () => {
    const modes = visibleModes({
      session: { username: "developer", permissions: ["builds.create", "artifacts.read"] }
    });

    expect(modes.map((mode) => mode.id)).toEqual(["home", "manage"]);
    expect(currentMode("/admin/system-status", modes).id).toBe("home");
  });

  it("shows the Operator mode for service-network operator sessions", () => {
    const session = { username: "op1", permissions: ["providers.manage"] };
    expect(isOperatorUser(session)).toBe(true);
    expect(visibleModes({ session }).map((mode) => mode.id)).toEqual(["operator", "home", "manage"]);
  });

  it("recognizes administrator sessions from system permissions", () => {
    expect(
      isSystemAdministrator({
        username: "operator",
        permissions: ["system.operate"]
      })
    ).toBe(true);
  });
});
