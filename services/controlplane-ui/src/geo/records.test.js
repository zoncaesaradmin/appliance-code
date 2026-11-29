import { beforeEach, expect, test, vi } from "vitest";

vi.mock("../auth.ts", () => ({
  clearAuth: vi.fn(),
  loadAuth: () => ({ accessToken: "test-token" }),
}));

vi.mock("../lib/api.ts", () => ({
  client: {
    getSession: vi.fn().mockResolvedValue({}),
    refresh: vi.fn().mockResolvedValue({}),
  },
}));

beforeEach(() => {
  vi.restoreAllMocks();
  vi.resetModules();
  document.body.innerHTML = '<div id="geo-app"></div>';
  globalThis.fetch = vi.fn().mockResolvedValue({
    ok: true,
    status: 200,
    json: async () => ({ zones: [], total: 0 }),
  });
});

test("refresh clears the active search and reloads the complete first page", async () => {
  await import("./records.js");
  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));

  const input = document.querySelector("#records-search");
  input.value = "Brindavan";
  document.querySelector("#records-search-form").dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));

  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
  expect(fetch.mock.calls[1][0]).toBe("/api/v1/geo/zones/search?limit=20&offset=0&q=Brindavan");
  expect(input.value).toBe("");

  document.querySelector("#records-refresh").click();

  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(3));
  expect(fetch.mock.calls[2][0]).toBe("/api/v1/geo/zones/search?limit=20&offset=0");
});

test("row actions delete only the selected stable zone ID", async () => {
  const zone = {
    id: "5d50c6e5-2217-47e5-b3e3-02d0d9eeea52",
    name: "Duplicate place",
    area_sq_m: 120,
    updated_at: "2026-11-29T16:00:00Z",
  };
  fetch
    .mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ zones: [zone], total: 1 }) })
    .mockResolvedValueOnce({ ok: true, status: 204 })
    .mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ zones: [], total: 0 }) });
  vi.spyOn(window, "confirm").mockReturnValue(true);

  await import("./records.js");
  await vi.waitFor(() => expect(document.querySelector(".record-actions__trigger")).not.toBeNull());
  document.querySelector(".record-actions__trigger").click();
  document.querySelector(".record-actions__delete").click();

  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(3));
  expect(fetch.mock.calls[1][0]).toBe(`/api/v1/geo/zones/${zone.id}`);
  expect(fetch.mock.calls[1][1].method).toBe("DELETE");
  expect(document.querySelector("#records-status").textContent).toBe("Duplicate place deleted.");
});
