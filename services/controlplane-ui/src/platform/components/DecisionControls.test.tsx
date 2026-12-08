import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { DecisionControls } from "./DecisionControls";

it("renders only supplied decisions with an associated reason field and saving state", () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div");
  const root = createRoot(element);
  const decide = vi.fn();
  const reason = vi.fn();
  const props = { actions: ["reject"] as const, reason: "Explain the decision", onReasonChange: reason, onDecide: decide };
  act(() => root.render(<DecisionControls {...props} disabled={false} />));
  const input = element.querySelector("textarea")!;
  expect(element.querySelector("label")?.htmlFor).toBe(input.id);
  expect(input.value).toBe("Explain the decision");
  expect(element.querySelectorAll("button")).toHaveLength(1);
  act(() => element.querySelector("button")!.click());
  expect(decide).toHaveBeenCalledWith("reject");
  act(() => root.render(<DecisionControls {...props} disabled />));
  expect(input.disabled).toBe(true);
  expect(element.querySelector("button")!.disabled).toBe(true);
  act(() => root.render(<DecisionControls {...props} actions={[]} disabled={false} />));
  expect(element.textContent).toBe("");
  act(() => root.unmount());
});
