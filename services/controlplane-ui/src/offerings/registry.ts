import { CustomerBills } from "./monthly-fee/CustomerBills";
import { ProviderBilling } from "./monthly-fee/ProviderBilling";
import type { ComponentType } from "react";
import type { ProviderOfferingDashboard } from "./ProviderStatistics";

export type OfferingAudience = "customer" | "provider";
export type OfferingModule = {
  slug: string;
  entries: Partial<Record<OfferingAudience, ComponentType<{ pathname: string }>>>;
  providerDashboard?: ProviderOfferingDashboard;
  providerHomeLink?: { label: string; keepAfterDisable?: boolean };
  customerScope?: "account" | "zonity";
};

/** Compiled navigation only; authorization and business state stay with module APIs. */
export function createOfferingModuleRegistry(registrations: readonly OfferingModule[]) {
  const modules = new Map<string, OfferingModule>();
  for (const registration of registrations) {
    if (registration.slug.length < 2 || registration.slug.length > 64 || !/^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$/.test(registration.slug)) throw new Error(`Invalid offering module slug: ${registration.slug}`);
    if (modules.has(registration.slug)) throw new Error(`Duplicate offering module slug: ${registration.slug}`);
    const audiences = Object.keys(registration.entries);
    if (!audiences.length || audiences.some((audience) => !["customer", "provider"].includes(audience) || !registration.entries[audience as OfferingAudience])) throw new Error(`Invalid offering audiences: ${registration.slug}`);
    if ((registration.providerDashboard || registration.providerHomeLink) && !registration.entries.provider) throw new Error(`Provider dashboard requires a provider entry: ${registration.slug}`);
    modules.set(registration.slug, {
      ...registration,
      entries: Object.freeze({ ...registration.entries })
    });
  }
  function entry(slug: string, audience: OfferingAudience) { return modules.get(slug)?.entries[audience]; }
  function providerDashboard(slug: string) { return modules.get(slug)?.providerDashboard; }
  function providerHomeLink(slug: string) { return modules.get(slug)?.providerHomeLink; }
  function resolve(pathname: string) {
    const match = /^\/(provider|app)\/offerings\/([^/]+)(?:\/.*)?$/.exec(pathname);
    if (!match) return undefined;
    const audience: OfferingAudience = match[1] === "provider" ? "provider" : "customer";
    const slug = match[2];
    return { slug, audience, Component: entry(slug, audience), customerScope: modules.get(slug)?.customerScope };
  }
  function describe() { return [...modules].map(([slug, module]) => ({ slug, audiences: Object.keys(module.entries).sort() })); }
  return Object.freeze({ entry, providerDashboard, providerHomeLink, resolve, describe });
}

// Add an entry only when the signed product includes an implemented module.
export const offeringModules = createOfferingModuleRegistry([{
  slug: "monthly-fee",
  entries: { customer: CustomerBills, provider: ProviderBilling },
  customerScope: "account",
  providerHomeLink: { label: "Monthly bills", keepAfterDisable: true }
}]);
