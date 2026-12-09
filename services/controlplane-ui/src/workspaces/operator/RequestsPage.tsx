import React, { useCallback, useState } from "react";
import { Card, EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { DecisionControls, type ReviewAction } from "../../platform/components/DecisionControls";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { useAction, useResource } from "../../platform/useResource";
import type { OfferingAccessRequest } from "../../offerings/contracts";
import { operatorClient } from "./api";
import { operatorResources } from "./resources";
import { useResourceClient } from "../../platform/ResourceBoundary";

function RequestReview(props: {
  request: OfferingAccessRequest;
  working: boolean;
  onReview: (request: OfferingAccessRequest, action: ReviewAction, reason: string) => void;
}) {
  const { request } = props;
  const [reason, setReason] = useState("");
  const actions = request.authorized_actions.filter((action): action is ReviewAction => action === "approve" || action === "reject");
  return <article className="workspace-resource">
    <div className="workspace-resource__heading"><strong>{request.provider_name || request.provider_id}</strong><StatusBadge status={request.status} /></div>
    <p>{request.catalog_slug}</p>
    <p className="workspace-muted">Requested by {request.requested_by}</p>
    {request.review_reason && <p>Decision reason: {request.review_reason}</p>}
    {request.request_reason && <p>Request reason: {request.request_reason}</p>}
    <details>
      <summary>Request details</summary>
      <dl className="workspace-details">
        <div><dt>Request</dt><dd>{request.id}</dd></div>
        <div><dt>Provider</dt><dd>{request.provider_name || request.provider_id}</dd></div>
        <div><dt>Operator account</dt><dd>{request.operator_account_id}</dd></div>
        <div><dt>Requested</dt><dd>{request.requested_at || "Not supplied"}</dd></div>
        {request.reviewed_by && <div><dt>Reviewed by</dt><dd>{request.reviewed_by}</dd></div>}
        {request.reviewed_at && <div><dt>Reviewed</dt><dd>{request.reviewed_at}</dd></div>}
      </dl>
    </details>
    <DecisionControls actions={actions} disabled={props.working} reason={reason} onReasonChange={setReason} onDecide={(action) => props.onReview(request, action, reason.trim())} />
  </article>;
}

export function OperatorOfferingRequestsPage() {
  const [cursor, setCursor] = useState<string | undefined>();
  const [previous, setPrevious] = useState<Array<string | undefined>>([]);
  const cache = useResourceClient();
  const requests = useResource(useCallback((signal: AbortSignal) => operatorClient.listOperatorOfferingAccessRequests({ limit: 50, ...(cursor ? { cursor } : {}) }, signal), [cursor]), { key: operatorResources.requestPage(cursor), staleTime: 15_000 });
  const action = useAction();
  function review(request: OfferingAccessRequest, decision: ReviewAction, reason: string) {
    const status = decision === "approve" ? "approved" : "rejected";
    void action.run(
      () => operatorClient.reviewOperatorOfferingAccessRequest(request.id, { status, version: request.version, ...(reason ? { reason } : {}) }),
      async (saved) => {
        requests.update((current) => ({ ...current, requests: current.requests.map((item) => item.id === saved.id ? saved : item) }));
        // The unfiltered page's membership is unchanged. Other filters/counts are stale.
        await cache?.invalidate([operatorResources.requests], false);
      },
      `Offering access ${status}.`, requests.retry, request.id
    );
  }
  return <Card title="Offering access requests" subtitle="Review offering participation independently of provider profiles and enablement.">
    <ResourceState {...requests} label="offering access requests" />
    {requests.data && (requests.data.requests.length ? <div className="workspace-list">{requests.data.requests.map((request) => <RequestReview key={request.id} request={request} working={action.workingFor(request.id) || !!requests.error || requests.refreshing} onReview={review} />)}</div> : <EmptyState message="No offering access requests on this page." />)}
    <nav className="workspace-actions" aria-label="Offering request pages"><button className="button button--secondary" type="button" disabled={!previous.length || action.working || requests.loading} onClick={() => { setCursor(previous[previous.length - 1]); setPrevious((items) => items.slice(0, -1)); }}>Previous requests</button><button className="button button--secondary" type="button" disabled={!requests.data?.next_cursor || action.working || requests.loading} onClick={() => { setPrevious((items) => [...items, cursor]); setCursor(requests.data?.next_cursor); }}>Next requests</button></nav>
    <ActionFeedback {...action} />
    {action.error && <button className="button button--secondary" type="button" onClick={requests.retry}>Reload requests</button>}
  </Card>;
}
