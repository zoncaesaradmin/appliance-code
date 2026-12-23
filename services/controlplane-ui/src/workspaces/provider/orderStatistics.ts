import { useResource } from "../../platform/useResource";
import { providerOfferingsClient } from "./api/offerings";
import { providerResources } from "./resources";

export function useProviderOrderStatistics(providerID: string) {
  return useResource((signal) => providerOfferingsClient.listOrderStatistics(providerID, signal), {
    key: providerResources.orderStatistics(providerID)
  });
}
