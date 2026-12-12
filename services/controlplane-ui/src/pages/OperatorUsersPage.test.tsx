import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { OperatorUsersPage } from "./OperatorUsersPage";

const api = vi.hoisted(() => ({ listOperatorUsers: vi.fn(), createOperatorUser: vi.fn() }));
vi.mock("../lib/api", () => ({ client: api }));
let element: HTMLDivElement;
let root: Root;
const permissions = ["operators.read", "operators.create"];
beforeEach(() => {
  vi.resetAllMocks();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
});
afterEach(() => { act(() => root.unmount()); element.remove(); });

it("shows a failed operator-user read without a false empty state and retries", async () => {
  api.listOperatorUsers.mockRejectedValueOnce(new Error("Users unavailable")).mockResolvedValueOnce([{ id: "staff", username: "Staff", state: "active" }]);
  await act(async () => root.render(<OperatorUsersPage pathname="/operator/users" permissions={permissions} />));
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Users unavailable");
  expect(element.textContent).not.toContain("No operator users yet");
  await act(async () => Array.from(element.querySelectorAll("button")).find((button) => button.textContent?.includes("Retry operator users"))?.click());
  expect(element.textContent).toContain("Staff");
  expect(element.textContent).toContain("active");
});

it("does not load user administration for an unknown child route", async () => {
  await act(async () => root.render(<OperatorUsersPage pathname="/operator/users/unknown" permissions={permissions} />));
  expect(element.textContent).toContain("not found");
  expect(api.listOperatorUsers).not.toHaveBeenCalled();
});

it("does not load the list when the session only has create permission", async () => {
  await act(async () => root.render(<OperatorUsersPage pathname="/operator/users" permissions={["operators.create"]} />));
  expect(element.textContent).toContain("Add operator user");
  expect(api.listOperatorUsers).not.toHaveBeenCalled();
});
