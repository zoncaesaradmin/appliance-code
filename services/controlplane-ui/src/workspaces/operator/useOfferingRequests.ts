import { useCallback } from "react";
import type { OfferingAccessRequest } from "../../offerings/contracts";
import { useResourceClient } from "../../platform/ResourceBoundary";
import type { ReviewAction } from "../../platform/components/DecisionControls";
import { useAction, useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { operatorResources } from "./resources";

export function useOfferingRequests(cursor?: string) {
  const cache = useResourceClient();
  const requests = useResource(useCallback((signal: AbortSignal) => operatorClient.listOperatorOfferingAccessRequests({ limit: 50, ...(cursor ? { cursor } : {}) }, signal), [cursor]), { key: operatorResources.requestPage(cursor), staleTime: 15_000 });
  const action = useAction();
  const reconcile = () => Promise.all([requests.retry(), cache?.invalidate([operatorResources.overview])]);
  function review(request: OfferingAccessRequest, decision: ReviewAction, reason: string) {
    const status = decision === "approve" ? "approved" : "rejected";
    return action.run(
      () => operatorClient.reviewOperatorOfferingAccessRequest(request.id, { status, version: request.version, ...(reason ? { reason } : {}) }),
      async (saved) => {
        requests.update((current) => ({ ...current, requests: current.requests.map((item) => item.id === saved.id ? saved : item) }));
        // Keep the unfiltered page local; other pages and the bounded overview are stale.
        return Promise.all([
          cache?.invalidate([operatorResources.requests], false),
          cache?.invalidate([operatorResources.overview])
        ]);
      },
      `Offering access ${status} for ${request.provider_name || request.provider_id}.`, reconcile, request.id
    );
  }
  return { requests, action, review };
}
