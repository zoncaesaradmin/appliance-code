import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { ProviderList } from "./ProviderList";

it("keeps the supplied ranking, includes unavailable providers, and lets customers choose a later result", () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div"); document.body.append(element);
  const root = createRoot(element);
  const load = vi.fn(), retry = vi.fn();
  act(() => root.render(<ProviderList providers={[
    { id: "one", name: "First", availability: "Available", href: "/app/offerings/test/one" },
    { id: "two", name: "Second", availability: "Temporarily unavailable" },
    { id: "three", name: "Third", availability: "Available", href: "/app/offerings/test/three" }
  ]} loading={false} hasMore onLoadMore={load} onRetry={retry} />));
  expect(Array.from(element.querySelectorAll("h3"), (node) => node.textContent)).toEqual(["First", "Second", "Third"]);
  expect(element.textContent).toContain("Temporarily unavailable");
  expect(element.querySelector('a[href="/app/offerings/test/three"]')?.textContent).toBe("Choose Third");
  expect(element.textContent).not.toContain("Choose Second");
  act(() => element.querySelector("button")!.click());
  expect(load).toHaveBeenCalledOnce();
  act(() => root.unmount()); element.remove();
});

it("retains results on a later-page failure and exposes retry", () => {
  Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
  const element = document.createElement("div"); document.body.append(element);
  const root = createRoot(element), retry = vi.fn();
  act(() => root.render(<ProviderList providers={[{ id: "one", name: "First", availability: "Available" }]} loading={false} error="Try again." hasMore onLoadMore={vi.fn()} onRetry={retry} />));
  expect(element.textContent).toContain("First");
  expect(element.querySelector('[role="alert"]')?.textContent).toContain("Try again.");
  act(() => element.querySelector("button")!.click());
  expect(retry).toHaveBeenCalledOnce();
  act(() => root.unmount()); element.remove();
});
