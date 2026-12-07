import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderShell } from "./ProviderShell";

const navigate = vi.hoisted(() => vi.fn());

vi.mock("../lib/navigate", () => ({ navigate }));
vi.mock("../pages/ProviderPage", () => ({
  ProviderPage: () => <div data-testid="provider-page" />
}));

let element: HTMLDivElement;
let root: Root;

beforeEach(() => {
  vi.clearAllMocks();
  element = document.createElement("div");
  document.body.append(element);
  root = createRoot(element);
});

afterEach(() => {
  act(() => root.unmount());
  element.remove();
});

it("shows provider service navigation without operator-only tabs", async () => {
  await act(async () => {
    root.render(<ProviderShell pathname="/provider" onLogout={vi.fn(async () => undefined)} />);
  });

  expect(element.textContent).toContain("Offerings");
  expect(element.textContent).toContain("Business tools");
  expect(element.textContent).not.toContain("Channels");
  expect(element.textContent).not.toContain("Providers");
  expect(element.textContent).not.toContain("Users");
  expect(element.querySelector(".provider-shell__nav-inner")?.className).toBe("provider-shell__nav-inner");
});
