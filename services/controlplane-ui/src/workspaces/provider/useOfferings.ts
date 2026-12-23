import { useCallback } from "react";
import { providerOfferingsClient } from "./api/offerings";
import { useProviderContext } from "./ProviderContext";
import { useAction, useResource } from "../../platform/useResource";
import { providerResources } from "./resources";
import type { CatalogOffering, OfferingAccessRequest } from "./api/types";

export function hasEnabledParticipation(item: CatalogOffering) {
  return item.participation?.status === "approved" && item.participation.enabled;
}

export function isEnabledProviderOffering(item: CatalogOffering) {
  return item.enabled && !item.participation?.suspended && hasEnabledParticipation(item);
}

export function isEnabledMenuOffering(item: CatalogOffering) {
  return item.menu_enabled && isEnabledProviderOffering(item);
}

export function useProviderOfferings(providerID: string) {
  const { canManage } = useProviderContext();
  const catalog = useResource(useCallback((signal: AbortSignal) => providerOfferingsClient.listOperatorOfferings(providerID, signal), [providerID]), { key: providerResources.offerings(providerID) });
  const action = useAction();
  function reconcileAccess(slug: string, saved: OfferingAccessRequest) {
    catalog.update(items => items.map(item => item.slug === slug ? { ...item, participation: saved } : item));
    return catalog.reconcile();
  }
  function setEnabled(slug: string, enabled: boolean) {
    const entry = catalog.data?.find((item) => item.slug === slug);
    if (!canManage || !entry?.authorized_actions.includes(enabled ? "enable" : "disable")) return;
    void action.run(() => providerOfferingsClient.setProviderOfferingAccess(providerID, slug, enabled), saved => reconcileAccess(slug, saved), (saved) => `${entry.name} ${saved.enabled ? "enabled" : "disabled"}.`, catalog.retry, slug);
  }
  function requestAccess(slug: string) {
    const entry = catalog.data?.find((item) => item.slug === slug);
    if (!canManage || !entry?.authorized_actions.includes("request")) return;
    void action.run(() => providerOfferingsClient.requestProviderOfferingAccess(providerID, slug), saved => reconcileAccess(slug, saved), (saved) => saved.enabled ? `${entry.name} enabled.` : `${entry.name} access request sent to the operator.`, catalog.retry, slug);
  }
  return { catalog, action, canManage: canManage && !catalog.error, setEnabled, requestAccess };
}
