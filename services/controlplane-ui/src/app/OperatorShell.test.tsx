import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Session } from "../types";
import { OperatorShell } from "./OperatorShell";

const navigate = vi.hoisted(() => vi.fn());
const pageAction = vi.hoisted(() => vi.fn());
vi.mock("../lib/navigate", () => ({ navigate }));
vi.mock("../shell/RouteView", () => ({
  RouteView: () => <button type="button" onClick={pageAction}>Page action</button>
}));

const session: Session = { operatorUserId: "operator", username: "operator-admin", domain: "local", authMethod: "password", permissions: [] };
let element: HTMLDivElement;
let root: Root;

beforeEach(() => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  vi.clearAllMocks();
  element = document.createElement("div");
  document.body.append(element);
  root = createRoot(element);
});

afterEach(() => {
  act(() => root.unmount());
  element.remove();
});

async function render(pathname = "/operator/providers/requests") {
  await act(async () => root.render(<OperatorShell pathname={pathname} session={session} capabilities={[]}
    onLogout={async () => undefined} onSignedOut={() => undefined} />));
}

it("dismisses the account menu on outside clicks and navigation", async () => {
  await render();
  const trigger = element.querySelector<HTMLButtonElement>(".operator-shell__user")!;
  const menu = () => element.querySelector('[aria-label="Account options"]');
  const outside = element.querySelector<HTMLButtonElement>("main button")!;
  const offerings = [...element.querySelectorAll<HTMLButtonElement>("nav button")].find(button => button.textContent === "Offerings")!;

  await act(async () => trigger.click());
  expect(menu()?.id).toBe(trigger.getAttribute("aria-controls"));
  await act(async () => {
    outside.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    outside.click();
  });
  expect(menu()).toBeNull();
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  expect(pageAction).toHaveBeenCalledOnce();

  await act(async () => trigger.click());
  await act(async () => outside.click());
  expect(menu()).toBeNull();
  expect(pageAction).toHaveBeenCalledTimes(2);

  await act(async () => trigger.click());
  await act(async () => offerings.click());
  expect(navigate).toHaveBeenCalledWith("/operator/offerings");
  await render("/operator/offerings");
  expect(menu()).toBeNull();
});

it("keeps the menu open when interacting inside and returns focus on Escape", async () => {
  await render();
  const trigger = element.querySelector<HTMLButtonElement>(".operator-shell__user")!;
  await act(async () => { trigger.focus(); trigger.click(); });
  const profile = element.querySelector<HTMLButtonElement>('[aria-label="Account options"] button')!;
  await act(async () => {
    profile.dispatchEvent(new Event("pointerdown", { bubbles: true }));
    profile.focus();
  });
  expect(trigger.getAttribute("aria-expanded")).toBe("true");
  await act(async () => profile.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true })));
  expect(trigger.getAttribute("aria-expanded")).toBe("false");
  expect(document.activeElement).toBe(trigger);
});
