import { beforeEach, expect, test, vi } from "vitest";

vi.mock("../auth.ts", () => ({
  clearAuth: vi.fn(),
  loadAuth: () => ({ accessToken: "test-token" }),
}));

vi.mock("../lib/api.ts", () => ({
  client: {
    getSession: vi.fn().mockResolvedValue({ permissions: ["geo.read", "geo.write"] }),
    refresh: vi.fn().mockResolvedValue({}),
  },
}));

const snapshots = [
  {
    snapshotId: "20261221T054000Z-bbbbbbbbbbbbbbbb",
    exportedAt: "2026-12-21T05:40:00Z",
    zoneCount: 12,
    compressedBytes: 4096,
    contentSha256: "b".repeat(64),
  },
  {
    snapshotId: "20261220T120000Z-aaaaaaaaaaaaaaaa",
    exportedAt: "2026-12-20T12:00:00Z",
    zoneCount: 9,
    compressedBytes: 2048,
    contentSha256: "a".repeat(64),
  },
];

beforeEach(() => {
  vi.restoreAllMocks();
  vi.resetModules();
  document.body.innerHTML = '<div id="geo-app"></div>';
  globalThis.fetch = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: async () => ({ prefix: "geo/zones", snapshots }),
  });
});

test("lists saved snapshots with a load action for each row", async () => {
  await import("./snapshots.js");
  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
  expect(fetch.mock.calls[0][0]).toBe("/api/v1/geo/snapshots");

  const rows = document.querySelectorAll("#snapshots-list tr");
  expect(rows).toHaveLength(2);
  expect(rows[0].textContent).toContain("12");
  expect(rows[0].textContent).toContain("4.0 KB");
  expect(rows[0].textContent).toContain("20261221T054000Z-bbbbbbbbbbbbbbbb");
  expect(rows[0].textContent).not.toContain("Digest");
  expect(document.querySelector(".snapshots-table thead").textContent).not.toContain("Digest");
  expect(rows[0].textContent).toContain("Latest");
  expect(rows[1].textContent).not.toContain("Latest");
  expect(rows[0].querySelector("button").getAttribute("aria-label")).toBe(`Load snapshot ${snapshots[0].snapshotId}`);
  expect(rows[1].querySelector("button").getAttribute("aria-label")).toBe(`Load snapshot ${snapshots[1].snapshotId}`);
  expect(document.querySelector("#snapshots-count").textContent).toBe("2 snapshots under geo/zones");
});

test("create snapshot posts an export and reloads the list", async () => {
  await import("./snapshots.js");
  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));

  fetch.mockResolvedValueOnce({
    ok: true,
    status: 201,
    json: async () => snapshots[0],
  });
  document.querySelector("#snapshots-create").click();

  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(3));
  expect(fetch.mock.calls[1][0]).toBe("/api/v1/geo/snapshots/export");
  expect(fetch.mock.calls[1][1].method).toBe("POST");
  expect(fetch.mock.calls[2][0]).toBe("/api/v1/geo/snapshots");
  await vi.waitFor(() => expect(document.querySelector("#snapshots-status").textContent).toBe(""));
  expect(document.body.textContent).not.toContain("created.");
});

test("unconfigured storage is shown on the snapshots page", async () => {
  fetch.mockResolvedValue({
    ok: false,
    status: 503,
    json: async () => ({}),
  });
  await import("./snapshots.js");
  await vi.waitFor(() => expect(document.querySelector("#snapshots-status").textContent).toBe("Snapshot storage is unavailable."));
  expect(document.querySelector("#snapshots-list").textContent).toContain("Snapshot storage is unavailable");
});
