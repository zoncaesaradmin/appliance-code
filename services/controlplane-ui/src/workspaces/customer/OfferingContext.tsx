import React, { createContext, useContext } from "react";
import type { ActiveMembership } from "../../lib/applicationAuth";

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
