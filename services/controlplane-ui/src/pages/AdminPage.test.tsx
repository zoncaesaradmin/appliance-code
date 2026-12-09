import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AdminPage } from "./AdminPage";

const api = vi.hoisted(() => ({
  getVersion: vi.fn(), getReady: vi.fn(), getIdentity: vi.fn(), getHostInfo: vi.fn(), getHostHealth: vi.fn(),
  getHostWifi: vi.fn(), getHostWifiAP: vi.fn(), getHostMDNS: vi.fn(), getLicensingStatus: vi.fn(),
  listApplianceProfiles: vi.fn(), getMetadataBundleStatus: vi.fn(), listDNSRecords: vi.fn()
}));
vi.mock("../lib/api", () => ({ client: api }));
let element: HTMLDivElement, root: Root;
beforeEach(() => {
  vi.resetAllMocks(); Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  api.getVersion.mockResolvedValue({ version: "test-release" });
  api.getReady.mockResolvedValue({ status: "ok" });
  api.getIdentity.mockResolvedValue({ applianceName: "test-appliance", fqdn: "test.local" });
  api.getHostInfo.mockResolvedValue({}); api.getHostHealth.mockResolvedValue({});
  api.getHostWifi.mockResolvedValue({ actual: "inactive" });
  api.getHostWifiAP.mockResolvedValue({ actual: "inactive" });
  api.getHostMDNS.mockResolvedValue({ actual: "inactive" });
  api.getLicensingStatus.mockResolvedValue({ state: "pending", resolved: false, profileActivationAvailable: false });
  api.listApplianceProfiles.mockResolvedValue([]);
  api.getMetadataBundleStatus.mockResolvedValue({ activeMetadataVersion: "test-metadata" });
  api.listDNSRecords.mockResolvedValue({ zone: "test.local", items: [] });
});
afterEach(() => { act(() => root.unmount()); element.remove(); });

it.each([
  ["/admin", "System Status", "test-release"],
  ["/admin/system-status/resources", "System Status", "Resource utilization"],
  ["/admin/licensing/details", "Licensing", "Accept base/free entitlement"],
  ["/admin/profiles", "Profiles", "Licensing required"],
  ["/admin/metadata-bundle/history", "Metadata", "test-metadata"],
  ["/admin/lan-services", "LAN Services", "test.local"],
  ["/admin/host-services", "Host Services", "Wi-Fi"],
  ["/admin/host-services/mdns", "Host Services", "mDNS"]
])("preserves console dispatch and chrome for %s", async (pathname, title, content) => {
  await act(async () => root.render(<AdminPage pathname={pathname} capabilities={["console-test"]} />));
  expect(element.querySelector("h1")?.textContent).toBe(title);
  expect(element.textContent).toContain(content);
  expect(element.querySelector(".workspace-page-frame")).not.toBeNull();
  expect(element.querySelector(".provider-workspace, .operator-workspace")).toBeNull();
  if (!pathname.startsWith("/admin/host-services")) expect(api.getHostWifi).not.toHaveBeenCalled();
  if (!pathname.startsWith("/admin/licensing") && pathname !== "/admin/profiles") expect(api.getLicensingStatus).not.toHaveBeenCalled();
});
