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
