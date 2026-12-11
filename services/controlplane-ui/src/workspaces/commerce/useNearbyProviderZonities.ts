import { useState } from "react";
import { useAction, useResource } from "../../platform/useResource";
import type { ProviderZonitySearch } from "../provider/api/types";
import { commerceAPI, type Zonity } from "./api";

export function useNearbyProviderZonities(provider: string, search: ProviderZonitySearch, saved: string[] = []) {
  const { latitude, longitude, radius_km: radius } = search;
  const key = ["provider", "nearby-menu-zonities", provider, latitude, longitude, radius, saved.join(",")];
  const resource = useResource(signal => commerceAPI.nearbyZonities(provider, 0, saved, signal), { key, staleTime: 0 });
  const [more, setMore] = useState<{ first: string; zones: Zonity[] }>();
  const action = useAction();
  const first = JSON.stringify([key, resource.data?.zonities.map(zone => zone.id)]);
  const pages = [...resource.data?.zonities ?? [], ...(more && more.first === first ? more.zones : [])];
  const options = [...new Map(pages.map(zone => [zone.id, zone])).values()];
  const hasMore = !!resource.data && pages.length < resource.data.total;
  function loadMore() {
    void action.run(() => commerceAPI.nearbyZonities(provider, pages.length, saved), next => {
      setMore(previous => ({ first, zones: [...(previous && previous.first === first ? previous.zones : []), ...next.zonities] }));
    }, "");
  }
  return { resource, options, hasMore, loadMore, loadingMore: action.working, pageError: action.error };
}
