import { expect, it } from "vitest";
import { ApiError } from "./transport";

it("retains the Problem machine code and request ID independently of English detail", async () => {
  const error = await ApiError.fromResponse(new Response(JSON.stringify({
    status: 400, code: "last_administrator", detail: "Keep an active administrator", requestId: "body-request"
  }), { status: 409, headers: { "Content-Type": "application/problem+json", "X-Request-ID": "header-request" } }));
  expect(error.status).toBe(409);
  expect(error.code).toBe("last_administrator");
  expect(error.requestId).toBe("body-request");
  expect(error.message).toBe("Keep an active administrator");
});

it("uses response correlation for unstructured errors and ignores invalid extensions", async () => {
  const error = await ApiError.fromResponse(new Response(JSON.stringify({code: {}, requestId: 42, title: "Unavailable"}), {
    status: 503, headers: { "X-Request-ID": "header-request" }
  }));
  expect(error.code).toBeUndefined();
  expect(error.requestId).toBe("header-request");
  expect(error.detail).toBe("Unavailable");
});

it("presents backend error strings and preserves their status", async () => {
  const error = await ApiError.fromResponse(new Response(JSON.stringify({ error: "approval request version conflict" }), { status: 409 }));
  expect(error.status).toBe(409);
  expect(error.message).toBe("approval request version conflict");
  expect(error.detail).toBe("approval request version conflict");
});

it("ignores non-string fields and retains meaningful error precedence", async () => {
  const error = await ApiError.fromResponse(new Response(JSON.stringify({ detail: { internal: true }, title: "", message: false, error: "Provider is inactive" }), { status: 403 }));
  expect(error.detail).toBe("Provider is inactive");
  const problem = await ApiError.fromResponse(new Response(JSON.stringify({ detail: "Version changed", error: "less specific" }), { status: 409 }));
  expect(problem.detail).toBe("Version changed");
});
