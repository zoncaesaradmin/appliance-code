import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { RowActionsMenu } from "./RowActionsMenu";

let element: HTMLDivElement;
let root: Root;
const select = vi.fn();
beforeEach(() => {
  select.mockClear();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  element = document.createElement("div"); document.body.append(element); root = createRoot(element);
  act(() => root.render(<RowActionsMenu label="Offering options" actions={[
    { id: "unavailable", label: "Unavailable", disabled: true, onSelect: select },
    { id: "disable", label: "Disable", onSelect: select },
    { id: "other", label: "Other action", onSelect: select }
  ]} />));
});
afterEach(() => { act(() => root.unmount()); element.remove(); });

function key(target: Element, value: string) {
  act(() => target.dispatchEvent(new KeyboardEvent("keydown", { key: value, bubbles: true, cancelable: true })));
}

it("focuses enabled actions, handles arrow keys, and returns focus on Escape", () => {
  const trigger = element.querySelector("button")!;
  key(trigger, "ArrowDown");
  expect(document.activeElement?.textContent).toBe("Disable");
  key(document.activeElement!, "ArrowDown");
  expect(document.activeElement?.textContent).toBe("Other action");
  key(document.activeElement!, "Home");
  expect(document.activeElement?.textContent).toBe("Disable");
  key(document.activeElement!, "Escape");
  expect(element.querySelector('[role="menu"]')).toBeNull();
  expect(document.activeElement).toBe(trigger);
  expect(select).not.toHaveBeenCalled();
});

it("opens the last action with ArrowUp and closes after selecting an action", () => {
  const trigger = element.querySelector("button")!;
  key(trigger, "ArrowUp");
  expect(document.activeElement?.textContent).toBe("Other action");
  act(() => (document.activeElement as HTMLButtonElement).click());
  expect(select).toHaveBeenCalledTimes(1);
  expect(element.querySelector('[role="menu"]')).toBeNull();
  expect(document.activeElement).toBe(trigger);
});

it("dismisses on outside pointer interaction without activating an action", () => {
  const trigger = element.querySelector("button")!;
  act(() => trigger.click());
  expect(element.querySelector('[role="menu"]')).not.toBeNull();
  act(() => document.body.dispatchEvent(new Event("pointerdown", { bubbles: true })));
  expect(element.querySelector('[role="menu"]')).toBeNull();
  expect(select).not.toHaveBeenCalled();
});
