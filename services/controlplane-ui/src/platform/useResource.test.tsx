import React, { act, useState } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useAction, useResource } from "./useResource";
import { ResourceBoundary } from "./ResourceBoundary";
import { ActionFeedback, ResourceState } from "./components/AsyncFeedback";
import { ApiError } from "./api/transport";
import { resetResourceSession } from "./resourceSession";
import { saveAuth } from "../auth";

let element: HTMLDivElement, root: Root;
const read = vi.fn(), write = vi.fn();
function Card() {
  const resource = useResource(read, { key: ["card"] }), action = useAction();
  const [draft, setDraft] = useState("draft");
  return <article><input value={draft} onChange={(event) => setDraft(event.target.value)} />
    <p>{resource.data as string}</p><ResourceState {...resource} label="card" />
    <button disabled={action.working} onClick={() => void action.run(write, resource.retry, "Saved.", resource.retry)}>Save</button>
    <ActionFeedback {...action} /></article>;
}
async function render(show = true) { await act(async () => root.render(<ResourceBoundary audience="provider">{show ? <Card /> : <p>Other route</p>}</ResourceBoundary>)); }
beforeEach(() => {
  vi.resetAllMocks(); Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  read.mockResolvedValue("original"); write.mockResolvedValue({});
});
afterEach(() => { act(() => root.unmount()); element.remove(); });
async function save() { await act(async () => (element.querySelector("button") as HTMLButtonElement).click()); }

it("preserves the mounted card and edited input during a post-write read", async () => {
  let finish!: (value: string) => void;
  read.mockResolvedValueOnce("original").mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  await render(); const card = element.querySelector("article"), input = element.querySelector("input");
  await save();
  expect(element.querySelector("article")).toBe(card); expect(element.querySelector("input")).toBe(input);
  expect(element.textContent).toContain("original"); expect(element.textContent).toContain("Updating card");
  expect((element.querySelector("button") as HTMLButtonElement).disabled).toBe(true);
  await act(async () => finish("latest"));
  expect(element.textContent).toContain("latest"); expect(input?.value).toBe("draft");
});

it("separates an acknowledged save from a failed refresh and does not repeat the write", async () => {
  read.mockResolvedValueOnce("original").mockRejectedValueOnce(new Error("read unavailable"));
  await render(); await save();
  expect(element.textContent).toContain("Saved."); expect(element.textContent).toContain("Saved, but the latest view");
  expect(element.textContent).toContain("original"); expect(write).toHaveBeenCalledTimes(1);
});

it("does not refetch a rejected validation but reconciles a version conflict", async () => {
  await render();
  write.mockRejectedValueOnce(new ApiError(400, "Invalid input")); await save();
  expect(read).toHaveBeenCalledTimes(1);
  write.mockRejectedValueOnce(new ApiError(409, "Version conflict")); await save();
  expect(read).toHaveBeenCalledTimes(2); expect(element.querySelector("input")?.value).toBe("draft");
});

it.each([502, 503])("reconciles commit-then-%s without replaying the mutation", async (status) => {
  await render();
  let reject!: (reason: Error) => void;
  write.mockReturnValueOnce(new Promise((_, fail) => { reject = fail; }));
  await save();
  read.mockResolvedValue("committed");
  await act(async () => reject(new ApiError(status, "Gateway lost the acknowledgement")));
  expect(element.textContent).toContain("committed");
  expect(element.textContent).toContain("Gateway lost the acknowledgement");
  expect(element.querySelector("input")?.value).toBe("draft");
  expect(read).toHaveBeenCalledTimes(2); expect(write).toHaveBeenCalledTimes(1);
});

it("marks an unmounted mutation resource stale and fetches once on the next visit", async () => {
  let finish!: (value: object) => void;
  write.mockReturnValueOnce(new Promise((resolve) => { finish = resolve; }));
  await render(); await save(); await render(false);
  await act(async () => finish({}));
  expect(read).toHaveBeenCalledTimes(1);
  read.mockResolvedValue("after navigation"); await render();
  expect(read).toHaveBeenCalledTimes(2); expect(element.textContent).toContain("after navigation");
});

it("clears both resource data and form drafts when a cookie identity is replaced", async () => {
  await render();
  await act(async () => {
    const input = element.querySelector("input")!;
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, "old user's edit");
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
  read.mockResolvedValue("new user");
  await act(async () => resetResourceSession("provider", false));
  expect(read).toHaveBeenCalledTimes(2); expect(element.textContent).toContain("new user");
  expect(element.querySelector("input")?.value).toBe("draft");
});

it("ignores a late unauthorized mutation response from a replaced session", async () => {
  let reject!: (reason: Error) => void;
  write.mockReturnValueOnce(new Promise((_, fail) => { reject = fail; }));
  await render(); await save();
  await act(async () => resetResourceSession("provider", false));
  const expired = vi.fn(); window.addEventListener("zon-resource-expired", expired);
  await act(async () => reject(new ApiError(401, "Old session expired")));
  expect(expired).not.toHaveBeenCalled();
  expect(element.textContent).toContain("original");
  window.removeEventListener("zon-resource-expired", expired);
});

it("fences a bearer login change before React has replaced its resource boundary", async () => {
  saveAuth({ accessToken: "first-login", refreshToken: "first-refresh", accessExpiresAt: "" });
  await act(async () => root.render(<ResourceBoundary audience="console:first"><Card /></ResourceBoundary>));
  let reject!: (reason: Error) => void;
  write.mockReturnValueOnce(new Promise((_, fail) => { reject = fail; }));
  await save();
  const expired = vi.fn(); window.addEventListener("zon-resource-expired", expired);
  saveAuth({ accessToken: "second-login", refreshToken: "second-refresh", accessExpiresAt: "" });
  await act(async () => reject(new ApiError(401, "Old login expired")));
  expect(expired).not.toHaveBeenCalled();
  window.removeEventListener("zon-resource-expired", expired);
});
