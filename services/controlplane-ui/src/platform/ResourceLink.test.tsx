import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { ResourceLink } from "./ResourceLink";
const navigate = vi.hoisted(() => vi.fn());
vi.mock("../lib/navigate", () => ({ navigate }));

it("preserves native modified link clicks and uses history navigation for internal clicks", () => {
  const node = document.createElement("div"), root = createRoot(node);
  const onNavigate = vi.fn();
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  act(() => root.render(<ResourceLink href="/provider/offerings" onNavigate={onNavigate}>Offerings</ResourceLink>));
  const modified = new MouseEvent("click", { bubbles: true, cancelable: true, ctrlKey: true });
  node.querySelector("a")!.dispatchEvent(modified);
  expect(modified.defaultPrevented).toBe(false); expect(navigate).not.toHaveBeenCalled();
  expect(onNavigate).not.toHaveBeenCalled();
  const regular = new MouseEvent("click", { bubbles: true, cancelable: true });
  node.querySelector("a")!.dispatchEvent(regular);
  expect(regular.defaultPrevented).toBe(true); expect(navigate).toHaveBeenCalledWith("/provider/offerings");
  expect(onNavigate).toHaveBeenCalledTimes(1);
  act(() => root.unmount());
});
