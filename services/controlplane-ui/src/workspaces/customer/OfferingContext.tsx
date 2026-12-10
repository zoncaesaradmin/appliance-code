import React, { createContext, useContext } from "react";
import { applicationAuth, type ActiveMembership } from "../../lib/applicationAuth";
import { useResource } from "../../platform/useResource";
import { customerResources } from "./resources";

const Context = createContext<ActiveMembership | undefined>(undefined);

/** Session-scoped UI selection only. Module APIs must independently authorize membership. */
export function CustomerOfferingContext(props: { membership: ActiveMembership; children: React.ReactNode }) {
  return <Context.Provider value={props.membership}>{props.children}</Context.Provider>;
}

export function useCustomerOfferingContext(): ActiveMembership {
  const membership = useContext(Context);
  if (!membership) throw new Error("Customer offering screens require a selected zonity.");
  return membership;
}

export type CustomerZonitySelection = { key: string; preferredZoneID?: string };

const loadMemberships = (signal: AbortSignal) => applicationAuth.memberships(signal);

export function useCustomerMemberships() {
  return useResource(loadMemberships, { key: customerResources.memberships });
}

export function zonityKey(membership: ActiveMembership): string {
  return JSON.stringify([membership.operator_account_id ?? "", membership.zone_id]);
}

export function selectedMembership(memberships: ActiveMembership[] | undefined, { key, preferredZoneID }: CustomerZonitySelection) {
  return memberships?.find((item) => item.zone_id === preferredZoneID)
    ?? memberships?.find((item) => zonityKey(item) === key)
    ?? (memberships?.length === 1 ? memberships[0] : undefined);
}
