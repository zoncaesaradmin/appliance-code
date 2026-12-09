import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, expectTypeOf, it, vi } from "vitest";
import { clearAuth, saveAuth } from "../../auth";
import { getLastViewSyncRequest, resetViewSyncForTests } from "../../lib/viewSync";
import { ResourceBoundary, useResourceClient } from "../../platform/ResourceBoundary";
import { ApiError } from "../../platform/api/transport";
import { useResource } from "../../platform/useResource";
import { resetDomStorage } from "../../test/domStorage";
import { useLicensing } from "./useLicensing";
import { useMetadataBundle } from "./useMetadataBundle";
import { useApplianceProfiles } from "./useApplianceProfiles";
import { App } from "../../app/App";
import type { ApplianceMetadataBundleStatus, LicensingStatus, MetadataBundleInstallResponse, ProfileActivationResponse } from "../../types";

const api = vi.hoisted(() => ({
  getLicensingStatus: vi.fn(), acceptBaseEntitlement: vi.fn(), importLicense: vi.fn(),
  getMetadataBundleStatus: vi.fn(), installMetadataBundle: vi.fn(), rollbackMetadataBundle: vi.fn(),
  listApplianceProfiles: vi.fn(), activateApplianceProfile: vi.fn(),
  getSetupStatus: vi.fn(), getCapabilities: vi.fn(), getSession: vi.fn()
}));
vi.mock("../../lib/api", () => ({ client: api }));
vi.mock("../../shell/Shell", () => ({ Shell: () => <ResourceBoundary audience="console:first"><Panel /></ResourceBoundary> }));
let licensing: ReturnType<typeof useLicensing>, metadata: ReturnType<typeof useMetadataBundle>, profiles: ReturnType<typeof useApplianceProfiles>;
let scope: ReturnType<typeof useResourceClient>;
let element: HTMLDivElement, root: Root;
const unrelatedRead = vi.fn(), expired = vi.fn();
const license: LicensingStatus = { state: "licensed", resolved: true, profileActivationAvailable: true, entitledCapabilities: ["base"] };
const metadataStatus: ApplianceMetadataBundleStatus = { softwareVersion: "test", activeMetadataVersion: "after", canRollback: true };
const installed: MetadataBundleInstallResponse = { status: metadataStatus, validation: { ok: true, groups: [] } };
const activated: ProfileActivationResponse = { activation: { profileId: "new", status: "active", message: "Activated", requiresRestart: false }, validation: { profileId: "new", ok: true, groups: [] } };
function Panel() {
  licensing = useLicensing(); metadata = useMetadataBundle(); profiles = useApplianceProfiles(); scope = useResourceClient();
  useResource(unrelatedRead, { key: ["console", "unrelated"] });
  return <input defaultValue="unsaved draft" />;
}
async function render(show = true, identity = "first") {
  await act(async () => root.render(<ResourceBoundary key={identity} audience={`console:${identity}`}>{show ? <Panel /> : <p>Other route</p>}</ResourceBoundary>));
}
const operations = [
  { name: "accept base", write: api.acceptBaseEntitlement, invoke: () => licensing.acceptBase(), result: license, reads: [2, 1, 1] },
  { name: "import license", write: api.importLicense, invoke: () => licensing.importLicense("protected document"), result: license, reads: [2, 1, 1] },
  { name: "install metadata", write: api.installMetadataBundle, invoke: () => metadata.install(new File(["bundle"], "metadata.tar")), result: installed, reads: [2, 2, 2] },
  { name: "rollback metadata", write: api.rollbackMetadataBundle, invoke: () => metadata.rollback(), result: metadataStatus, reads: [2, 2, 2] },
  { name: "activate profile", write: api.activateApplianceProfile, invoke: () => profiles.activate("new"), result: activated, reads: [2, 1, 2] }
];
function readCounts() { return [api.getLicensingStatus.mock.calls.length, api.getMetadataBundleStatus.mock.calls.length, api.listApplianceProfiles.mock.calls.length]; }
function committed() {
  api.getLicensingStatus.mockResolvedValue(license);
  api.getMetadataBundleStatus.mockResolvedValue(metadataStatus);
  api.listApplianceProfiles.mockResolvedValue([{ id: "new", active: true }]);
}
function deferredFailure(operation: typeof operations[number]) {
  let fail!: (reason: unknown) => void;
  operation.write.mockReturnValueOnce(new Promise((_, reject) => { fail = reject; }));
  // Attach the rejection handler before releasing the deferred response.
  const outcome = operation.invoke().then(() => undefined, (reason: unknown) => reason);
  return { fail, outcome };
}
beforeEach(async () => {
  vi.resetAllMocks(); resetDomStorage(); resetViewSyncForTests();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  saveAuth({ accessToken: "first", refreshToken: "refresh", accessExpiresAt: "" });
  api.getLicensingStatus.mockResolvedValue({ ...license, state: "before" });
  api.getMetadataBundleStatus.mockResolvedValue({ ...metadataStatus, activeMetadataVersion: "before" });
  api.listApplianceProfiles.mockResolvedValue([{ id: "before", active: true }]);
  api.getSetupStatus.mockResolvedValue({ initialized: true });
  api.getCapabilities.mockResolvedValue({ profile: "core", capabilities: [] });
  api.getSession.mockResolvedValue({ operatorUserId: "admin", username: "admin", permissions: [] });
  unrelatedRead.mockResolvedValue("unrelated");
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  window.addEventListener("zon-resource-expired", expired);
  await render();
});
afterEach(() => { act(() => root.unmount()); element.remove(); window.removeEventListener("zon-resource-expired", expired); clearAuth(); });

it.each(operations.flatMap((operation) => [502, 503].map((status) => ({ ...operation, status }))))("reconciles $name after commit-then-$status without replay or duplicate reads", async (operation) => {
  const input = element.querySelector("input");
  const pending = deferredFailure(operation), reason = new ApiError(operation.status, "Acknowledgement lost at the gateway");
  committed();
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(readCounts()).toEqual(operation.reads);
  expect(licensing.licensing.data?.state).toBe("licensed");
  if (operation.reads[1] === 2) expect(metadata.metadata.data?.activeMetadataVersion).toBe("after");
  if (operation.reads[2] === 2) expect(profiles.profilesRead.data?.[0].id).toBe("new");
  expect(operation.write).toHaveBeenCalledTimes(1); expect(unrelatedRead).toHaveBeenCalledTimes(1);
  expect(getLastViewSyncRequest()?.regions).toContain("shell.bootstrap"); expect(element.querySelector("input")).toBe(input);
});

it.each(operations)("reconciles $name network loss and retains the original error when its read fails", async (operation) => {
  const pending = deferredFailure(operation), reason = new ApiError(0, "Lost response");
  api.getLicensingStatus.mockRejectedValueOnce(new Error("Read unavailable"));
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(readCounts()).toEqual(operation.reads);
  expect(licensing.licensing.error).toBe("Read unavailable");
  await act(async () => window.dispatchEvent(new Event("online")));
  expect(operation.write).toHaveBeenCalledTimes(1);
});

it.each(operations)("expires only the current scope after a terminal 401 from $name", async (operation) => {
  const pending = deferredFailure(operation), reason = new ApiError(401, "Sign in again");
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(scope?.current()).toBe(false); expect(expired).toHaveBeenCalledTimes(1);
  expect(readCounts()).toEqual([1, 1, 1]); expect(operation.write).toHaveBeenCalledTimes(1);
  expect(getLastViewSyncRequest()).toBeUndefined();
});

it.each(operations.flatMap((operation) => [0, 401, 502].map((status) => ({ ...operation, status }))))("ignores the deferred $status failure of $name after a new login", async (operation) => {
  const pending = deferredFailure(operation), reason = new ApiError(operation.status, "Old session response");
  saveAuth({ accessToken: "second", refreshToken: "new refresh", accessExpiresAt: "" });
  // Deliberately leave React's old boundary mounted: the bearer generation must fence it immediately.
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(readCounts()).toEqual([1, 1, 1]); expect(expired).not.toHaveBeenCalled();
  await render(true, "second");
  expect(scope?.current()).toBe(true); expect(readCounts()).toEqual([2, 2, 2]);
  expect(getLastViewSyncRequest()).toBeUndefined(); expect(operation.write).toHaveBeenCalledTimes(1);
});

it.each(operations)("marks $name's inactive resources stale after a lost acknowledgement during navigation", async (operation) => {
  const pending = deferredFailure(operation), reason = new ApiError(0, "Lost response");
  await render(false); committed();
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(readCounts()).toEqual([1, 1, 1]);
  await render();
  expect(readCounts()).toEqual(operation.reads); expect(operation.write).toHaveBeenCalledTimes(1);
  expect(unrelatedRead).toHaveBeenCalledTimes(1);
});

it.each(operations.flatMap((operation) => [400, 404, 422, 429].map((status) => ({ ...operation, status }))))("does not reread or replay $name after a $status rejection", async (operation) => {
  const reason = new ApiError(operation.status, "Rejected");
  operation.write.mockRejectedValueOnce(reason);
  await act(async () => { await expect(operation.invoke()).rejects.toBe(reason); });
  expect(readCounts()).toEqual([1, 1, 1]); expect(operation.write).toHaveBeenCalledTimes(1);
  expect(expired).not.toHaveBeenCalled(); expect(getLastViewSyncRequest()).toBeUndefined();
});

it.each(operations)("preserves $name's typed success result and existing read budget", async (operation) => {
  operation.write.mockResolvedValueOnce(operation.result);
  await act(async () => { expect(await operation.invoke()).toBe(operation.result); });
  expect(readCounts()).toEqual(operation.name.includes("metadata") || operation.name === "activate profile" ? [2, 1, 2] : [1, 1, 1]);
  expect(operation.write).toHaveBeenCalledTimes(1); expect(unrelatedRead).toHaveBeenCalledTimes(1);
  expect(getLastViewSyncRequest()?.regions).toContain("shell.bootstrap");
});

it("reconciles a native metadata upload fetch failure without changing the thrown error", async () => {
  const pending = deferredFailure(operations[2]), reason = new TypeError("Failed to fetch");
  committed();
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(readCounts()).toEqual([2, 2, 2]); expect(api.installMetadataBundle).toHaveBeenCalledTimes(1);
});

it("retains the direct result types consumed by lifecycle pages", () => {
  expectTypeOf(licensing.acceptBase).returns.toEqualTypeOf<Promise<LicensingStatus>>();
  expectTypeOf(licensing.importLicense).returns.toEqualTypeOf<Promise<LicensingStatus>>();
  expectTypeOf(metadata.install).returns.toEqualTypeOf<Promise<MetadataBundleInstallResponse>>();
  expectTypeOf(metadata.rollback).returns.toEqualTypeOf<Promise<ApplianceMetadataBundleStatus>>();
  expectTypeOf(profiles.activate).returns.toEqualTypeOf<Promise<ProfileActivationResponse>>();
});

it.each([operations[0], operations[2], operations[4]])("reconciles $name's actual App bootstrap once after a lost acknowledgement", async (operation) => {
  window.history.replaceState({}, "", "/admin/system-status");
  await act(async () => root.render(<App />));
  api.getSetupStatus.mockClear(); api.getCapabilities.mockClear(); api.getSession.mockClear();
  api.getLicensingStatus.mockClear(); api.getMetadataBundleStatus.mockClear(); api.listApplianceProfiles.mockClear(); unrelatedRead.mockClear();
  const pending = deferredFailure(operation), reason = new ApiError(502, "Committed but acknowledgement lost");
  committed();
  await act(async () => { pending.fail(reason); expect(await pending.outcome).toBe(reason); });
  expect(api.getCapabilities).toHaveBeenCalledTimes(1); expect(api.getSession).toHaveBeenCalledTimes(1);
  expect(api.getSetupStatus).not.toHaveBeenCalled(); expect(unrelatedRead).not.toHaveBeenCalled();
  expect(readCounts()).toEqual(operation.reads.map((count) => count - 1));
  expect(operation.write).toHaveBeenCalledTimes(1);
});

it.each([operations[0], operations[2], operations[4]])("broadcasts only $name's affected resource invalidations", async (operation) => {
  const invalidate = vi.spyOn(scope!, "invalidate");
  const pending = deferredFailure(operation);
  await act(async () => { pending.fail(new ApiError(0, "Lost acknowledgement")); await pending.outcome; });
  const prefixes = invalidate.mock.calls.flatMap(([keys]) => keys);
  expect(prefixes).toContainEqual(["console", "licensing"]);
  if (operation.reads[1] === 2) expect(prefixes).toContainEqual(["console", "metadata"]);
  if (operation.reads[2] === 2) expect(prefixes).toContainEqual(["console", "profiles"]);
  expect(invalidate.mock.calls.every((call) => call[2] !== false)).toBe(true);
  expect(readCounts()).toEqual(operation.reads);
});
