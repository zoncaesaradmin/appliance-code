import { expect, it } from "vitest";
import { ApiError } from "./transport";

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
