import React, { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ProviderShell } from "./ProviderShell";

const navigate = vi.hoisted(() => vi.fn());

vi.mock("../lib/navigate", () => ({ navigate }));
vi.mock("../workspaces/provider/ProviderContext", () => ({
  ProviderContextBoundary: ({ children }: { children: React.ReactNode }) => <>{children}</>
}));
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

it("shows the provider destinations and keeps the current offering highlighted", async () => {
  await act(async () => {
    root.render(<ProviderShell pathname="/provider/offerings/example" onLogout={vi.fn(async () => undefined)} />);
  });

  const nav = element.querySelector('nav[aria-label="Provider workspace"]');
  expect(Array.from(nav?.querySelectorAll("a") ?? [], (link) => link.textContent)).toEqual(["Dashboard", "Work", "Offerings", "Tools"]);
  expect(nav?.querySelector('[aria-current="page"]')?.textContent).toBe("Offerings");
});

it("keeps profile and sign out in the predictable account menu", async () => {
  const onLogout = vi.fn(async () => undefined);
  await act(async () => {
    root.render(<ProviderShell pathname="/provider" onLogout={onLogout} />);
  });

  await act(async () => (element.querySelector(".provider-shell__user") as HTMLButtonElement).click());
  expect(element.querySelector('[role="menu"]')?.textContent).toContain("Profile");
  expect(element.querySelector('[role="menu"]')?.textContent).toContain("Staff");
  expect(element.querySelector('[role="menu"]')?.textContent).toContain("Sign out");
  await act(async () => (element.querySelector('[role="menuitem"]') as HTMLButtonElement).click());
  expect(navigate).toHaveBeenCalledWith("/provider/profile");

  await act(async () => (element.querySelector(".provider-shell__user") as HTMLButtonElement).click());
  await act(async () => Array.from(element.querySelectorAll<HTMLButtonElement>('[role="menuitem"]')).find((item) => item.textContent === "Sign out")?.click());
  expect(onLogout).toHaveBeenCalledTimes(1);
});
