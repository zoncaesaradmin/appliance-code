import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { clearAuth, saveAuth } from "../../../auth";
import { RemoteControlPlaneClient } from "../../../client";
import { resetDomStorage } from "../../../test/domStorage";
import { createDNSClient } from "./dns";
import { createConsoleTransport } from "./transport";

const fetchMock = vi.fn();
let client: RemoteControlPlaneClient;
beforeEach(() => {
  resetDomStorage(); saveAuth({ accessToken: "operator-token", refreshToken: "refresh", accessExpiresAt: "" });
  fetchMock.mockReset(); vi.stubGlobal("fetch", fetchMock);
  client = new RemoteControlPlaneClient("https://appliance.test/");
});
afterEach(() => { clearAuth(); vi.unstubAllGlobals(); });

it.each([
  ["host", "/api/v1/host/wifi", () => client.applyHostWifi({ desired: false }), "PUT", { desired: false }],
  ["licensing", "/api/v1/licensing/license", () => client.importLicense("offline-document"), "PUT", { document: "offline-document" }],
  ["profiles", "/api/v1/appliance/profiles/profile%2Fone/activate", () => client.activateApplianceProfile("profile/one"), "POST", undefined],
  ["inference", "/api/v1/inference/models/load", () => client.loadInferenceModel("model", "node"), "POST", { modelId: "model", nodeRef: "node" }],
  ["users", "/api/v1/users", () => client.createUser({ username: "member", password: "protected-input" }), "POST", { username: "member", password: "protected-input" }],
  ["operators", "/api/v1/operators", () => client.createOperatorUser({ username: "staff", password: "protected-input" }), "POST", { username: "staff", password: "protected-input" }],
  ["registry", "/api/v1/registry/grants/grant%2Fone", () => client.deleteRegistryGrant("grant/one"), "DELETE", undefined],
  ["files", "/api/v1/files/a%20b/c", () => client.deleteApplianceFile("/a b/c/"), "DELETE", undefined],
  ["videos", "/api/v1/video/playback-session", () => client.prepareVideoPlayback(), "POST", undefined],
  ["focus", "/api/v1/focus-content", () => client.clearFocusContent(), "DELETE", undefined],
  ["backup", "/api/v1/system-backups/set%2Fone/restore", () => client.restoreSystemBackup("set/one"), "POST", {}],
  ["configuration backups", "/api/v1/system-backups/configuration", () => client.createConfigurationBackup(), "POST", undefined],
  ["configuration restore preview", "/api/v1/system-backups/configuration/restore-preview", () => client.previewConfigurationRestore({ archiveId: "saved" }), "POST", { archiveId: "saved" }],
  ["configuration restore", "/api/v1/system-backups/configuration/restore", () => client.restoreConfigurationBackup({ archiveId: "saved" }, "reviewed"), "POST", { archiveId: "saved", confirmation: "reviewed" }],
  ["notifications", "/api/v1/notifications/note%2Fone/acknowledge", () => client.acknowledgeNotification("note/one"), "POST", undefined]
] as const)("preserves %s domain wire behavior", async (_domain, path, call, method, body) => {
  fetchMock.mockResolvedValueOnce(new Response("{}"));
  await call();
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const [url, init] = fetchMock.mock.calls[0];
  expect(url).toBe(`https://appliance.test${path}`); expect(init.method).toBe(method);
  expect(new Headers(init.headers).get("Authorization")).toBe("Bearer operator-token");
  expect(init.body === undefined ? undefined : JSON.parse(init.body)).toEqual(body);
});

it("lets a scoped adapter call the existing transport without a forwarding client", async () => {
  const dns = createDNSClient(createConsoleTransport("https://appliance.test/"));
  const { upsertDNSRecord } = dns;
  fetchMock.mockResolvedValueOnce(new Response('{"name":"saved"}'));
  await expect(upsertDNSRecord("name/one", { ipv4: "192.168.1.2", ttl: 300 })).resolves.toEqual({ name: "saved" });
  expect(fetchMock.mock.calls[0][0]).toBe("https://appliance.test/api/v1/dns/records/name%2Fone");
});

it("preserves multipart metadata upload signatures and raw file/video upload types", async () => {
  fetchMock.mockImplementation(async () => new Response("{}"));
  const file = new File(["data"], "bundle.tar");
  await client.installMetadataBundle(file, "signature");
  const metadata = fetchMock.mock.calls[0][1];
  expect(metadata.body.get("archive")).toBe(file); expect(metadata.body.get("signature")).toBe("signature");
  expect(new Headers(metadata.headers).has("Content-Type")).toBe(false);
  expect(new Headers(metadata.headers).get("Authorization")).toBe("Bearer operator-token");
  await client.uploadApplianceFile("dir/file name", file); await client.uploadVideoLibraryFile("dir/video.mp4", file);
  expect(fetchMock.mock.calls[1][0]).toBe("https://appliance.test/api/v1/files/dir/file%20name");
  expect(fetchMock.mock.calls[1][1].headers["Content-Type"]).toBe("application/octet-stream");
  expect(fetchMock.mock.calls[2][1].headers["Content-Type"]).toBe("video/mp4");
});

it("retains empty focus responses and segment-encoded playback URLs", async () => {
  fetchMock.mockResolvedValueOnce(new Response(null, { status: 204 }));
  await expect(client.getFocusContent()).resolves.toBeNull();
  expect(client.videoStreamURL("/dir/video one.mp4/")).toBe("https://appliance.test/api/v1/video/stream/dir/video%20one.mp4");
});
