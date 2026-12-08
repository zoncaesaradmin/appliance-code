import { useCallback } from "react";
import { providerOfferingsClient } from "./api/offerings";
import { useProviderContext } from "./ProviderContext";
import { useAction, useResource } from "../../platform/useResource";

export function useProviderOfferings(providerID: string) {
  const { canManage } = useProviderContext();
  const catalog = useResource(useCallback((signal: AbortSignal) => providerOfferingsClient.listOperatorOfferings(providerID, signal), [providerID]));
  const action = useAction();
  function setEnabled(slug: string, enabled: boolean) {
    const entry = catalog.data?.find((item) => item.slug === slug);
    if (!canManage || !entry?.authorized_actions.includes(enabled ? "enable" : "disable")) return;
    void action.run(() => providerOfferingsClient.setProviderOfferingAccess(providerID, slug, enabled), catalog.retry, (saved) => `${entry.name} ${saved.enabled ? "enabled" : "disabled"}.`);
  }
  function requestAccess(slug: string) {
    if (!canManage || !catalog.data?.find((item) => item.slug === slug)?.authorized_actions.includes("request")) return;
    void action.run(() => providerOfferingsClient.requestProviderOfferingAccess(providerID, slug), catalog.retry, "Offering access request sent to the operator.");
  }
  return { catalog, action, canManage, setEnabled, requestAccess };
}
