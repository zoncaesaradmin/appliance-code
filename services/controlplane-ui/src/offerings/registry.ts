import { BillsDueCard, CustomerBills, customerBillsPath } from "./monthly-fee/CustomerBills";
import { ProviderBilling } from "./monthly-fee/ProviderBilling";
import type { ComponentType } from "react";
import type { ProviderOfferingDashboard } from "./ProviderStatistics";
import { customerWorkspacePaths } from "../workspaces/customer/routes";

export type OfferingAudience = "customer" | "provider";
export type OfferingModule = {
  slug: string;
  entries: Partial<Record<OfferingAudience, ComponentType<{ pathname: string }>>>;
  providerDashboard?: ProviderOfferingDashboard;
  providerHomeLink?: { label: string; keepAfterDisable?: boolean };
  customerScope?: "account" | "zonity";
  customerAccountLink?: { label: string; path: string };
  customerDashboard?: ComponentType;
};

/** Compiled navigation only; authorization and business state stay with module APIs. */
export function createOfferingModuleRegistry(registrations: readonly OfferingModule[], selection?: () => readonly string[] | undefined) {
  const modules = new Map<string, OfferingModule>();
  const accountRoutes = new Map<string, string>();
  for (const registration of registrations) {
    if (registration.slug.length < 2 || registration.slug.length > 64 || !/^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(registration.slug)) throw new Error(`Invalid offering module slug: ${registration.slug}`);
    if (modules.has(registration.slug)) throw new Error(`Duplicate offering module slug: ${registration.slug}`);
    const audiences = Object.keys(registration.entries);
    if (!audiences.length || audiences.some((audience) => !["customer", "provider"].includes(audience) || !registration.entries[audience as OfferingAudience])) throw new Error(`Invalid offering audiences: ${registration.slug}`);
    if ((registration.providerDashboard || registration.providerHomeLink) && !registration.entries.provider) throw new Error(`Provider dashboard requires a provider entry: ${registration.slug}`);
    if ((registration.customerAccountLink || registration.customerDashboard) && !registration.entries.customer) throw new Error(`Customer contributions require a customer entry: ${registration.slug}`);
    if (registration.customerAccountLink) {
      const { path } = registration.customerAccountLink;
      if (!/^\/app\/[a-z][a-z0-9-]*$/.test(path) || accountRoutes.has(path) || customerWorkspacePaths.includes(path)) {
        throw new Error(`Invalid or duplicate customer app alias: ${path}`);
      }
      accountRoutes.set(path, registration.slug);
    }
    modules.set(registration.slug, {
      ...registration,
      entries: Object.freeze({ ...registration.entries })
    });
  }
  function active(slug: string) {
    const selected = selection?.();
    return selected === undefined || selected.includes(slug) ? modules.get(slug) : undefined;
  }
  function entry(slug: string, audience: OfferingAudience) { return active(slug)?.entries[audience]; }
  function providerDashboard(slug: string) { return active(slug)?.providerDashboard; }
  function providerHomeLink(slug: string) { return active(slug)?.providerHomeLink; }
  function customerAccountLinks() { return [...modules.keys()].flatMap(slug => active(slug)?.customerAccountLink ?? []); }
  function customerDashboard() {
    return [...modules.keys()].flatMap(slug => {
      const Component = active(slug)?.customerDashboard;
      return Component ? [{ slug, Component }] : [];
    });
  }
  function resolve(pathname: string) {
    const alias = accountRoutes.get(pathname);
    if (alias) return { slug: alias, audience: "customer" as const, registered: true, Component: entry(alias, "customer"), customerScope: active(alias)?.customerScope };
    const match = /^\/(provider|app)\/offerings\/([^/]+)(?:\/.*)?$/.exec(pathname);
    if (!match) return undefined;
    const audience: OfferingAudience = match[1] === "provider" ? "provider" : "customer";
    const slug = match[2];
    return { slug, audience, registered: modules.has(slug), Component: entry(slug, audience), customerScope: active(slug)?.customerScope };
  }
  function describe() { return [...modules].map(([slug, module]) => ({ slug, audiences: Object.keys(module.entries).sort() })); }
  return Object.freeze({ entry, providerDashboard, providerHomeLink, customerAccountLinks, customerDashboard, resolve, describe });
}

declare global {
  interface Window { ZON_COMPILED_APPLICATIONS?: readonly string[] }
}

// Add an entry only when the signed product includes an implemented module.
export const offeringModules = createOfferingModuleRegistry([{
  slug: "monthly-fee",
  entries: { customer: CustomerBills, provider: ProviderBilling },
  customerScope: "account",
  customerAccountLink: { label: "Bills", path: customerBillsPath },
  customerDashboard: BillsDueCard,
  providerHomeLink: { label: "Monthly bills", keepAfterDisable: true }
}], () => window.ZON_COMPILED_APPLICATIONS);
