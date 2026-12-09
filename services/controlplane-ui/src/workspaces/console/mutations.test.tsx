import React, { act, useState } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { clearAuth, saveAuth } from "../../auth";
import { getLastViewSyncRequest, resetViewSyncForTests } from "../../lib/viewSync";
import { ResourceBoundary } from "../../platform/ResourceBoundary";
import { ApiError } from "../../platform/api/transport";
import { useResource } from "../../platform/useResource";
import { resetDomStorage } from "../../test/domStorage";
import { useDNSRecords } from "./useDNSRecords";
import { useLicensing } from "./useLicensing";
import { useMetadataBundle } from "./useMetadataBundle";
import { useRegistryGrants } from "./useRegistryGrants";

const api = vi.hoisted(() => ({
  listDNSRecords: vi.fn(), upsertDNSRecord: vi.fn(), deleteDNSRecord: vi.fn(),
  listRegistryGrants: vi.fn(), createRegistryGrant: vi.fn(), deleteRegistryGrant: vi.fn(),
  getLicensingStatus: vi.fn(), acceptBaseEntitlement: vi.fn(), importLicense: vi.fn(),
  getMetadataBundleStatus: vi.fn(), installMetadataBundle: vi.fn(), rollbackMetadataBundle: vi.fn()
}));
vi.mock("../../lib/api", () => ({ client: api }));
let element: HTMLDivElement, root: Root;
let dns: ReturnType<typeof useDNSRecords>, grants: ReturnType<typeof useRegistryGrants>;
let licensing: ReturnType<typeof useLicensing>, metadata: ReturnType<typeof useMetadataBundle>;
const unrelatedRead = vi.fn();
function DNS() {
  dns = useDNSRecords();
  const [draft] = useState("unsaved hostname");
  return <article><input value={draft} readOnly /><p>{dns.resource.data?.zone}</p><p>{dns.action.message}</p><p>{dns.action.error}</p></article>;
}
function Grants() { grants = useRegistryGrants(true); return <p>{grants.grantsRead.data?.map((item) => item.id).join(",")}</p>; }
function Licensing() { licensing = useLicensing(); return <p>{licensing.licensing.data?.state}</p>; }
function Metadata() { metadata = useMetadataBundle(); return <p>{metadata.metadata.data?.activeMetadataVersion}</p>; }
function Other() { useResource(unrelatedRead, { key: ["console", "unrelated"] }); return <p>Other card</p>; }
async function render(children: React.ReactNode, boundary = true) {
  await act(async () => root.render(boundary ? <ResourceBoundary audience="console:test">{children}<Other /></ResourceBoundary> : <>{children}</>));
}
beforeEach(() => {
  vi.resetAllMocks(); resetDomStorage(); resetViewSyncForTests();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  saveAuth({ accessToken: "first", refreshToken: "refresh", accessExpiresAt: "" });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  api.listDNSRecords.mockResolvedValue({ zone: "original", items: [] }); api.upsertDNSRecord.mockResolvedValue({});
  api.listRegistryGrants.mockResolvedValue([]); api.createRegistryGrant.mockResolvedValue({ id: "saved" });
  api.getLicensingStatus.mockResolvedValue({ state: "pending" }); api.acceptBaseEntitlement.mockResolvedValue({ state: "resolved" });
  api.getMetadataBundleStatus.mockResolvedValue({ activeMetadataVersion: "before" });
  api.installMetadataBundle.mockResolvedValue({ status: { activeMetadataVersion: "installed" }, validation: {} });
  api.rollbackMetadataBundle.mockResolvedValue({ activeMetadataVersion: "previous" });
  unrelatedRead.mockResolvedValue("other");
});
afterEach(() => { act(() => root.unmount()); element.remove(); clearAuth(); });

it("reconciles a DNS conflict without discarding drafts or fetching unrelated cards", async () => {
  await render(<DNS />); const input = element.querySelector("input");
  api.upsertDNSRecord.mockRejectedValueOnce(new ApiError(409, "Version conflict"));
  const onSaved = vi.fn();
  await act(async () => dns.save("name", { ipv4: "192.168.1.2", ttl: 300 }, onSaved));
  expect(dns.action.error).toBe("Version conflict"); expect(onSaved).not.toHaveBeenCalled();
  expect(api.listDNSRecords).toHaveBeenCalledTimes(2); expect(unrelatedRead).toHaveBeenCalledTimes(1);
  expect(element.querySelector("input")).toBe(input); expect(input?.value).toBe("unsaved hostname");
});

it("deduplicates a pending DNS save and separates its success from refresh failure", async () => {
  await render(<DNS />);
  let finish!: () => void;
  api.upsertDNSRecord.mockReturnValueOnce(new Promise<void>((resolve) => { finish = resolve; }));
  api.listDNSRecords.mockRejectedValueOnce(new Error("offline read"));
  const onSaved = vi.fn(); let pending!: Promise<void>;
  await act(async () => {
    pending = dns.save("name", { ipv4: "192.168.1.2", ttl: 300 }, onSaved);
    void dns.save("name", { ipv4: "192.168.1.2", ttl: 300 }, onSaved);
  });
  expect(api.upsertDNSRecord).toHaveBeenCalledTimes(1);
  await act(async () => { finish(); await pending; });
  expect(onSaved).toHaveBeenCalledTimes(1);
  expect(dns.action.message).toBe("DNS record saved."); expect(dns.action.error).toContain("Saved, but the latest view");
  expect(unrelatedRead).toHaveBeenCalledTimes(1);
});

it("does not replay an offline DNS mutation on reconnect", async () => {
  await render(<DNS />);
  api.upsertDNSRecord.mockRejectedValueOnce(new ApiError(0, "offline"));
  api.listDNSRecords.mockRejectedValueOnce(new ApiError(0, "offline"));
  await act(async () => dns.save("name", { ipv4: "192.168.1.2", ttl: 300 }, vi.fn()));
  expect(dns.action.error).toBe("offline");
  api.listDNSRecords.mockResolvedValue({ zone: "reconnected", items: [] });
  await act(async () => window.dispatchEvent(new Event("online")));
  expect(api.upsertDNSRecord).toHaveBeenCalledTimes(1);
  expect(dns.resource.data?.zone).toBe("reconnected");
});

it("keeps a completed grant in the cache after navigation during its write", async () => {
  await render(<Grants />);
  let finish!: (value: { id: string }) => void;
  api.createRegistryGrant.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  let pending!: Promise<void>;
  await act(async () => { pending = grants.create({ subjectType: "operator", subjectId: "admin", pathPrefix: "repo/", actions: ["pull"] }); });
  await render(<p>Other route</p>);
  await act(async () => { finish({ id: "saved-after-navigation" }); await pending; });
  await render(<Grants />);
  expect(element.textContent).toContain("saved-after-navigation");
  expect(api.listRegistryGrants).toHaveBeenCalledTimes(1); expect(unrelatedRead).toHaveBeenCalledTimes(1);
});

it("ignores a grant completion after bearer identity changes", async () => {
  await render(<Grants />);
  let finish!: (value: { id: string }) => void;
  api.createRegistryGrant.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  let pending!: Promise<void>;
  await act(async () => { pending = grants.create({ subjectType: "operator", subjectId: "admin", pathPrefix: "repo/", actions: ["pull"] }); });
  saveAuth({ accessToken: "second", refreshToken: "other-refresh", accessExpiresAt: "" });
  await act(async () => { finish({ id: "old-user-grant" }); await pending; });
  expect(grants.grantsRead.data).toEqual([]); expect(grants.action.message).toBe("");
});

it("uses a complete licensing response with no shared boundary", async () => {
  await render(<Licensing />, false);
  await act(async () => { await licensing.acceptBase(); });
  expect(licensing.licensing.data?.state).toBe("resolved"); expect(api.getLicensingStatus).toHaveBeenCalledTimes(1);
  expect(getLastViewSyncRequest()).toEqual({ regions: ["shell.alerts", "shell.bootstrap"], tags: ["setup"], reason: "licensing.base-accepted" });
});

it("shares metadata install/rollback effects without refetching metadata or unrelated cards", async () => {
  await render(<><Metadata /><Licensing /></>);
  await act(async () => { await metadata.install(new File(["bundle"], "metadata.tar")); });
  expect(metadata.metadata.data?.activeMetadataVersion).toBe("installed");
  expect(getLastViewSyncRequest()).toEqual({ regions: ["shell.bootstrap", "shell.alerts"], tags: ["profiles", "setup", "licensing"] });
  expect(api.getLicensingStatus).toHaveBeenCalledTimes(2);
  await act(async () => { await metadata.rollback(); });
  expect(metadata.metadata.data?.activeMetadataVersion).toBe("previous");
  expect(api.getMetadataBundleStatus).toHaveBeenCalledTimes(1); expect(unrelatedRead).toHaveBeenCalledTimes(1);
});

it("does not publish old-session metadata effects into a new login", async () => {
  await render(<Metadata />);
  let finish!: (value: { activeMetadataVersion: string }) => void;
  api.rollbackMetadataBundle.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  let pending!: Promise<unknown>;
  await act(async () => { pending = metadata.rollback(); });
  saveAuth({ accessToken: "second", refreshToken: "other-refresh", accessExpiresAt: "" });
  await act(async () => { finish({ activeMetadataVersion: "old-user-result" }); await pending; });
  expect(metadata.metadata.data?.activeMetadataVersion).toBe("before"); expect(getLastViewSyncRequest()).toBeUndefined();
});
