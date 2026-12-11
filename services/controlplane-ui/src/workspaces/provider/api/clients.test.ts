import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { saveAuth } from "../../../auth";
import { resetDomStorage } from "../../../test/domStorage";
import { ApiError } from "../../../platform/api/transport";
import { createOperatorClient } from "../../operator/api";
import { createProviderClient } from "./provider";
import { createProviderOfferingsClient } from "./offerings";

const json = (value: unknown, status = 200) => new Response(JSON.stringify(value), { status, headers: { "Content-Type": "application/json" } });
beforeEach(() => resetDomStorage());
afterEach(() => vi.unstubAllGlobals());

it("uses the provider cookie audience, encoded context query, cancellation and correlation", async () => {
  saveAuth({ accessToken: "appliance-token", refreshToken: "refresh", accessExpiresAt: "" });
  const fetchMock = vi.fn().mockResolvedValue(json({ providers: [], selected_provider_id: "", role: "" }));
  vi.stubGlobal("fetch", fetchMock);
  const controller = new AbortController();
  await createProviderClient("https://local.example/").getProviderContext("provider/one", controller.signal);
  const [url, init] = fetchMock.mock.calls[0];
  expect(url).toBe("https://local.example/api/provider/v1/provider/me?provider_id=provider%2Fone");
  expect(init.credentials).toBe("include");
  expect(init.headers.has("Authorization")).toBe(false);
  expect(init.headers.get("X-Request-ID")).toMatch(/^[\da-f-]{36}$/);
  controller.abort();
  expect(init.signal.aborted).toBe(true);
});

it("lists the separate catalog and participation contracts at the offering owner", async () => {
  const definitions = [{ slug: "sample", name: "Sample", enabled: true, version: 4 }];
  const requests = [{ id: "request", catalog_slug: "sample", status: "approved", enabled: false, version: 3 }];
  const fetchMock = vi.fn().mockResolvedValueOnce(json({ offerings: definitions })).mockResolvedValueOnce(json({ requests }));
  vi.stubGlobal("fetch", fetchMock);
  const api = createProviderOfferingsClient();
  await expect(api.listOperatorOfferings("provider/one")).resolves.toEqual(definitions);
  await expect(api.listProviderOfferingAccess("provider/one")).resolves.toEqual({ requests });
  expect(fetchMock.mock.calls.map((call) => call[0])).toEqual([
    "/api/provider/v1/offering/operator-offerings?provider_id=provider%2Fone&limit=100",
    "/api/provider/v1/offering/offering-access/provider%2Fone"
  ]);
});

it("requests and updates participation through canonical offering routes", async () => {
  const fetchMock = vi.fn().mockImplementation(() => json({ version: 1 }));
  vi.stubGlobal("fetch", fetchMock);
  const api = createProviderOfferingsClient();
  await api.requestProviderOfferingAccess("provider/one", "sample/slug");
  await api.setProviderOfferingAccess("provider/one", "sample/slug", false);
  expect(fetchMock.mock.calls[0][0]).toBe("/api/provider/v1/offering/operator-offerings/sample%2Fslug/request");
  expect(fetchMock.mock.calls[0][1].method).toBe("POST");
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ provider_id: "provider/one" });
  expect(fetchMock.mock.calls[1][0]).toBe("/api/provider/v1/offering/offering-access/provider%2Fone/sample%2Fslug");
  expect(fetchMock.mock.calls[1][1].method).toBe("PATCH");
  expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ enabled: false });
});

it("keeps profile, staff and tool calls within the provider domain", async () => {
  const member = { provider_id: "provider/one", user_id: "staff", role: "provider-viewer", active: true, created_at: "" };
  const fetchMock = vi.fn().mockImplementation((url: string, init: RequestInit) => {
    if (url === "/api/provider/v1/provider/providers/provider%2Fone/users") return json(init.method === "POST" ? member : { members: [member] });
    if (url === "/api/provider/v1/provider/tools" || url === "/api/provider/v1/provider/providers/provider%2Fone/tools") return json({ tools: [] });
    if (url === "/api/provider/v1/provider/providers/provider%2Fone/tools/tool%2Fone") return json({});
    return json({ error: "provider resource not found" }, 404);
  });
  vi.stubGlobal("fetch", fetchMock);
  const api = createProviderClient();
  await expect(api.listProviderMembers("provider/one")).resolves.toEqual([member]);
  await expect(api.addProviderMember("provider/one", { user_id: "staff", role: "provider-viewer" })).resolves.toEqual(member);
  await api.listBusinessTools();
  await api.listProviderTools("provider/one");
  await api.setProviderTool("provider/one", "tool/one", { enabled: true });
  expect(fetchMock.mock.calls.map((call) => call[0])).toEqual([
    "/api/provider/v1/provider/providers/provider%2Fone/users",
    "/api/provider/v1/provider/providers/provider%2Fone/users",
    "/api/provider/v1/provider/tools",
    "/api/provider/v1/provider/providers/provider%2Fone/tools",
    "/api/provider/v1/provider/providers/provider%2Fone/tools/tool%2Fone"
  ]);
  expect(fetchMock.mock.calls[0][1].method).toBe("GET");
  expect(fetchMock.mock.calls[1][1].method).toBe("POST");
  expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ user_id: "staff", role: "provider-viewer" });
  for (const [, init] of fetchMock.mock.calls) {
    expect(init.credentials).toBe("include");
    expect(init.headers.has("Authorization")).toBe(false);
  }
});

it("sends review versions and catalog row versions without changing provider enablement", async () => {
  const fetchMock = vi.fn().mockResolvedValueOnce(json({ id: "request", version: 8, status: "approved", enabled: true })).mockResolvedValueOnce(json({ offerings: [] }));
  vi.stubGlobal("fetch", fetchMock);
  saveAuth({ accessToken: "operator-token", refreshToken: "refresh", accessExpiresAt: "" });
  const api = createOperatorClient();
  await expect(api.reviewOperatorOfferingAccessRequest("request/one", { status: "approved", reason: "Reviewed", version: 7 })).resolves.toMatchObject({ enabled: true, version: 8 });
  const updates = [
    { slug: "sample", provider_type: "external", enabled: true, version: 4 },
    { slug: "sample", provider_type: "internal", enabled: false, version: 2 }
  ] as const;
  await api.updateOfferingCatalog([...updates]);
  expect(fetchMock.mock.calls[0][0]).toBe("/api/v1/operator/offering-access-requests/request%2Fone");
  expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual({ status: "approved", reason: "Reviewed", version: 7 });
  expect(JSON.parse(fetchMock.mock.calls[1][1].body)).toEqual({ offerings: updates });
  expect(fetchMock.mock.calls[0][1].headers.get("Authorization")).toBe("Bearer operator-token");
});

it("preserves typed conflicts and does not retry provider calls with appliance credentials", async () => {
  saveAuth({ accessToken: "appliance-token", refreshToken: "refresh", accessExpiresAt: "" });
  const fetchMock = vi.fn().mockResolvedValueOnce(json({ detail: "Request changed. Reload before reviewing." }, 409)).mockResolvedValueOnce(json({ detail: "Provider session expired" }, 401));
  vi.stubGlobal("fetch", fetchMock);
  await expect(createOperatorClient().reviewOperatorOfferingAccessRequest("request", { status: "approved", version: 1 })).rejects.toMatchObject({ status: 409, detail: "Request changed. Reload before reviewing." });
  await expect(createProviderClient().getProviderContext()).rejects.toBeInstanceOf(ApiError);
  expect(fetchMock).toHaveBeenCalledTimes(2);
  expect(fetchMock.mock.calls[1][1].headers.has("Authorization")).toBe(false);
});

it("propagates caller cancellation without presenting it as a connectivity failure", async () => {
  const controller = new AbortController();
  controller.abort();
  const aborted = new DOMException("Aborted", "AbortError");
  vi.stubGlobal("fetch", vi.fn().mockRejectedValue(aborted));
  await expect(createProviderClient().getProviderContext(undefined, controller.signal)).rejects.toBe(aborted);
});

it("collects every catalog cursor for provider cards and atomic operator catalog editing", async () => {
  const fetchMock = vi.fn()
    .mockResolvedValueOnce(json({ offerings: [{ slug: "first" }], next_cursor: "provider-next" }))
    .mockResolvedValueOnce(json({ offerings: [{ slug: "second" }] }))
    .mockResolvedValueOnce(json({ offerings: [{ slug: "one", provider_type: "external", version: 1 }], next_cursor: "operator-next" }))
    .mockResolvedValueOnce(json({ offerings: [{ slug: "one", provider_type: "internal", version: 2 }] }));
  vi.stubGlobal("fetch", fetchMock);
  await expect(createProviderOfferingsClient().listOperatorOfferings("provider-1")).resolves.toEqual([{ slug: "first" }, { slug: "second" }]);
  await expect(createOperatorClient().listOfferingCatalog()).resolves.toEqual([
    { slug: "one", provider_type: "external", version: 1 }, { slug: "one", provider_type: "internal", version: 2 }
  ]);
  expect(fetchMock.mock.calls[1][0]).toContain("provider_id=provider-1&limit=100&cursor=provider-next");
  expect(fetchMock.mock.calls[3][0]).toBe("/api/v1/operator/offerings?limit=100&cursor=operator-next");
});

it("preserves queue cursors and never returns a partial catalog as a successful list", async () => {
  const fetchMock = vi.fn()
    .mockResolvedValueOnce(json({ requests: [], next_cursor: "next" }))
    .mockResolvedValueOnce(json({ offerings: [{ slug: "first" }], next_cursor: "next" }))
    .mockResolvedValueOnce(json({ error: "Catalog temporarily unavailable" }, 503));
  vi.stubGlobal("fetch", fetchMock);
  await expect(createOperatorClient().listOperatorOfferingAccessRequests({ status: "pending", cursor: "opaque", limit: 50 })).resolves.toEqual({ requests: [], next_cursor: "next" });
  expect(fetchMock.mock.calls[0][0]).toBe("/api/v1/operator/offering-access-requests?status=pending&cursor=opaque&limit=50");
  await expect(createProviderOfferingsClient().listOperatorOfferings("provider-1")).rejects.toMatchObject({ status: 503, detail: "Catalog temporarily unavailable" });
});
