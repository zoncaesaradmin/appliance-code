import { afterEach, expect, it, vi } from "vitest";
import { providerAuth } from "./providerAuth";

afterEach(() => vi.unstubAllGlobals());

it("preserves provider Problem text and diagnostics", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({
    title: "Unauthorized", detail: "The code is invalid or expired.", code: "unauthorized", requestId: "provider-auth"
  }), { status: 401, headers: { "Content-Type": "application/problem+json" } })));
  await expect(providerAuth.verify("challenge", "000000")).rejects.toMatchObject({
    status: 401, message: "The code is invalid or expired.", code: "unauthorized", requestId: "provider-auth"
  });
});

it("uses safe provider copy while retaining diagnostic codes and header correlation", async () => {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(JSON.stringify({
    detail: "SQL private diagnostic", code: "service_unavailable"
  }), { status: 503, headers: { "X-Request-ID": "provider-header" } })));
  await expect(providerAuth.challenge("+919876543210")).rejects.toMatchObject({
    status: 503, message: "Could not send a code. Try again.", code: "service_unavailable", requestId: "provider-header"
  });
});

it("keeps the safe fallback for malformed responses and network errors", async () => {
  const fetch = vi.fn().mockResolvedValueOnce(new Response("not JSON", { status: 502 }))
    .mockRejectedValueOnce(new TypeError("Failed to fetch"));
  vi.stubGlobal("fetch", fetch);
  await expect(providerAuth.challenge("+919876543210")).rejects.toMatchObject({ status: 502, message: "Could not send a code. Try again." });
  await expect(providerAuth.challenge("+919876543210")).rejects.toMatchObject({ status: 0, message: "Could not send a code. Try again." });
});
