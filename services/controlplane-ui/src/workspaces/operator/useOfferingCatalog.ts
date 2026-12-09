import { useResourceClient } from "../../platform/ResourceBoundary";
import { useAction, useResource } from "../../platform/useResource";
import { operatorClient, type CatalogUpdate } from "./api";
import { operatorResources } from "./resources";

export function useOfferingCatalog() {
  const cache = useResourceClient();
  const catalog = useResource(operatorClient.listOfferingCatalog, { key: operatorResources.catalog });
  const action = useAction();
  const reconcile = () => Promise.all([catalog.retry(), cache?.invalidate([operatorResources.overview])]);
  function save(entries: CatalogUpdate[], onSaved: () => void) {
    return action.run(() => operatorClient.updateOfferingCatalog(entries), (saved) => {
      catalog.update(() => saved);
      onSaved();
      return cache?.invalidate([operatorResources.overview]);
    }, "Service catalog saved.", reconcile);
  }
  return { catalog, action, save };
}
