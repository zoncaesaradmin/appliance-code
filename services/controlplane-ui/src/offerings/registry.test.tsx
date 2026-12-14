import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it } from "vitest";
import { createOfferingModuleRegistry, offeringModules } from "./registry";
import declaredModules from "./modules.json";

it("keeps the compiled UI entries consistent with the checked build manifest", () => {
  expect(offeringModules.describe()).toEqual(declaredModules);
});

it("supports a synthetic module for both audiences using only pathname", () => {
  const Synthetic = ({ pathname }: { pathname: string }) => <p>{pathname}</p>;
  const registry = createOfferingModuleRegistry([{ slug: "synthetic", entries: { customer: Synthetic, provider: Synthetic } }]);
  for (const pathname of ["/app/offerings/synthetic", "/provider/offerings/synthetic/settings"]) {
    const route = registry.resolve(pathname)!;
    expect(route.Component).toBe(Synthetic);
    const element = document.createElement("div");
    const root = createRoot(element);
    Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
    act(() => root.render(route.Component ? <route.Component pathname={pathname} /> : null));
    expect(element.textContent).toBe(pathname);
    act(() => root.unmount());
  }
});

it("rejects duplicate and invalid slugs instead of replacing registrations", () => {
  const Component = () => null;
  const entry = { slug: "synthetic", entries: { provider: Component } };
  expect(() => createOfferingModuleRegistry([entry, entry])).toThrow("Duplicate");
  for (const slug of ["", "../other", "Bad-Slug", "has space", "a/b", "trailing-"]) {
    expect(() => createOfferingModuleRegistry([{ ...entry, slug }])).toThrow("Invalid");
  }
});

it("does not promote catalog definitions or another audience into module routes", () => {
  const Component = () => null;
  const registry = createOfferingModuleRegistry([{ slug: "synthetic", entries: { provider: Component } }]);
  expect(registry.resolve("/app/offerings/synthetic")?.Component).toBeUndefined();
  expect(offeringModules.resolve("/provider/offerings/definition-only")?.Component).toBeUndefined();
  expect(registry.resolve("/provider/offerings")).toBeUndefined();
  expect(registry.resolve("/provider/tools/synthetic")).toBeUndefined();
});

it("advertises dashboard statistics only for offerings with a provider entry", () => {
  const Component = () => null;
  const dashboard = { loadStatistics: async () => ({ summary: [], groups: [] }) };
  expect(() => createOfferingModuleRegistry([{ slug: "no-audience", entries: {} }])).toThrow("Invalid offering audiences");
  expect(() => createOfferingModuleRegistry([{
    slug: "customer-only", entries: { customer: Component }, providerDashboard: dashboard
  }])).toThrow("Provider dashboard requires a provider entry");

  const registry = createOfferingModuleRegistry([{
    slug: "provider-dashboard", entries: { provider: Component }, providerDashboard: dashboard
  }]);
  expect(registry.describe()).toEqual([{ slug: "provider-dashboard", audiences: ["provider"] }]);
  expect(registry.providerDashboard("provider-dashboard")).toBe(dashboard);
  expect(registry.providerDashboard("customer-only")).toBeUndefined();
});

it("reserves app routes even when the signed selection omits their handlers", () => {
  const Page = () => null;
  const app = { slug: "synthetic", entries: { customer: Page, provider: Page }, customerDashboard: Page, customerAccountLink: { label: "Example", path: "/app/example" } };
  expect(() => createOfferingModuleRegistry([{ ...app, customerAccountLink: { label: "Settings", path: "/app/settings" } }])).toThrow("alias");
  let selected = [app.slug];
  const registry = createOfferingModuleRegistry([app], () => selected);
  expect(registry.customerDashboard()).toHaveLength(1);
  expect(registry.customerAccountLinks()).toEqual([app.customerAccountLink]);
  expect(registry.resolve(app.customerAccountLink.path)?.Component).toBe(Page);
  selected = [];
  expect(registry.customerDashboard()).toEqual([]);
  expect(registry.customerAccountLinks()).toEqual([]);
  for (const route of [app.customerAccountLink.path, "/app/offerings/synthetic", "/provider/offerings/synthetic"]) {
    expect(registry.resolve(route)).toMatchObject({ registered: true, Component: undefined });
  }
  expect(registry.resolve("/app/offerings/water-can")?.registered).toBe(false);
});
