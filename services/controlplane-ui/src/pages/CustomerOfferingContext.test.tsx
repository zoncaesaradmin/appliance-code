import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ApplicationWorkspacePage } from "./ApplicationWorkspacePage";
import { useCustomerOfferingContext } from "../workspaces/customer/OfferingContext";

const api = vi.hoisted(() => ({ memberships: vi.fn() }));
vi.mock("../lib/applicationAuth", () => ({ applicationAuth: api }));
vi.mock("../offerings/registry", () => ({ offeringModules: { resolve: (path: string) => {
  if (path === "/app/offerings/account-fixture") return { Component: () => <p>Account history</p>, customerScope: "account" };
  return path === "/app/offerings/test" ? { Component: Fixture } : undefined;
} } }));
function Fixture() {
  const zonity = useCustomerOfferingContext();
  return <p>Selected: {zonity.name}</p>;
}
let element: HTMLDivElement;
let root: ReturnType<typeof createRoot>;
beforeEach(() => {
  vi.resetAllMocks();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
});
afterEach(() => { act(() => root.unmount()); element.remove(); });
async function open(pathname: string) {
  await act(async () => root.render(<ApplicationWorkspacePage pathname={pathname} authenticated />));
}

it("requires a zonity selection for a module and retains it when navigating back", async () => {
  api.memberships.mockResolvedValue({ memberships: [{ zone_id: "north", name: "North" }, { zone_id: "south", name: "South" }] });
  await open("/app/offerings/test");
  expect(element.textContent).not.toContain("Selected:");
  const select = element.querySelector("select")!;
  await act(async () => { select.value = select.options[2].value; select.dispatchEvent(new Event("change", { bubbles: true })); });
  expect(element.textContent).toContain("Selected: South");
  await open("/app/activity");
  await open("/app/offerings/test");
  expect(element.textContent).toContain("Selected: South");
});

it("does not open a module when membership loading fails", async () => {
  api.memberships.mockRejectedValue(new Error("Unavailable"));
  await open("/app/offerings/test");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Unavailable");
  expect(element.textContent).not.toContain("Selected:");
});


it("opens account-scoped offering history after leaving a zonity", async () => {
  await open("/app/offerings/account-fixture");
  expect(element.textContent).toContain("Account history");
  expect(api.memberships).not.toHaveBeenCalled();
});
