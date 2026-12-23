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
  window.history.replaceState({}, "");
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

test("bulk actions delete all selected stable zone IDs", async () => {
  const zones = [
    {
      id: "5d50c6e5-2217-47e5-b3e3-02d0d9eeea52",
      name: "Duplicate place",
      area_sq_m: 120,
      updated_at: "2026-11-29T16:00:00Z",
    },
    {
      id: "8f9c5c1a-bf33-4d60-8ba4-02d0d9eeea53",
      name: "Second place",
      area_sq_m: 240,
      updated_at: "2026-11-29T16:00:00Z",
    },
  ];
  fetch
    .mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ zones, total: zones.length }) })
    .mockResolvedValueOnce({ ok: true, status: 204 })
    .mockResolvedValueOnce({ ok: true, status: 204 })
    .mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ zones: [], total: 0 }) });
  vi.spyOn(window, "confirm").mockReturnValue(true);

  await import("./records.js");
  await vi.waitFor(() => expect(document.querySelectorAll(".record-select input[type=checkbox]")).toHaveLength(2));
  expect(document.querySelector("#records-bulk-actions").hidden).toBe(false);
  expect(document.querySelector("#records-bulk-delete").disabled).toBe(true);
  const checkboxes = document.querySelectorAll(".record-select input[type=checkbox]");
  checkboxes[0].click();
  checkboxes[1].click();
  expect(document.querySelector("#records-bulk-delete").disabled).toBe(false);
  document.querySelector("#records-bulk-actions-trigger").click();
  document.querySelector("#records-bulk-delete").click();

  await vi.waitFor(() => expect(fetch).toHaveBeenCalledTimes(4));
  expect(fetch.mock.calls[1][0]).toBe(`/api/v1/geo/zones/${zones[0].id}`);
  expect(fetch.mock.calls[1][1].method).toBe("DELETE");
  expect(fetch.mock.calls[2][0]).toBe(`/api/v1/geo/zones/${zones[1].id}`);
  expect(fetch.mock.calls[2][1].method).toBe("DELETE");
  expect(document.querySelector("#records-status").textContent).toBe("2 microzones deleted.");
});

test("renders center coordinates and square-foot area in the registry", async () => {
  const zone = {
    id: "5d50c6e5-2217-47e5-b3e3-02d0d9eeea52",
    name: "Brindavan Gardens",
    zone_type: "commercial",
    operator_account_id: "default-operator-account",
    access_scope: "platform_shared",
    center_latitude: 12.9716,
    center_longitude: 77.5946,
    area_sq_m: 120,
    updated_at: "2026-11-29T16:00:00Z",
  };
  fetch.mockResolvedValueOnce({ ok: true, status: 200, json: async () => ({ zones: [zone], total: 1 }) });

  await import("./records.js");
  await vi.waitFor(() => expect(document.querySelectorAll("#records-list tr[data-zone-id]")).toHaveLength(1));

  const cells = document.querySelectorAll("#records-list tr[data-zone-id] td");
  expect(document.querySelector(".records-table th:nth-child(3)").textContent).toBe("Type");
  const value = index => cells[index].querySelector(".record-field-value").textContent;
  expect(value(2)).toBe("commercial");
  expect(value(3)).toBe("Platform-shared");
  expect(value(4)).toBe("12.971600, 77.594600");
  expect(value(6)).toBe("1,292 sq ft");
});
