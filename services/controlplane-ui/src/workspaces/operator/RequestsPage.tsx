import React, { useState } from "react";
import { EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { DecisionControls, type ReviewAction } from "../../platform/components/DecisionControls";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import { useOfferingRequests } from "./useOfferingRequests";
import type { OfferingAccessRequest } from "../../offerings/contracts";
import "./offerings.css";

function RequestReview(props: {
  request: OfferingAccessRequest;
  working: boolean;
  onReview: (request: OfferingAccessRequest, action: ReviewAction, reason: string) => void;
}) {
  const { request } = props;
  const [reason, setReason] = useState("");
  const actions = request.authorized_actions.filter((action): action is ReviewAction => action === "approve" || action === "reject");
  return <details className="workspace-resource operator-offering-request">
    <summary>
      <span className="operator-offering-request__title">
        <strong>{request.provider_name || request.provider_id}</strong>
        <span className="workspace-muted">{request.catalog_slug}</span>
      </span>
      <StatusBadge status={request.status} />
      <span className="operator-offering-request__label">{actions.length ? "Review request" : "Request details"}</span>
    </summary>
    <div className="operator-offering-request__body">
      <dl className="workspace-details">
        {request.request_reason && <div><dt>Request reason</dt><dd>{request.request_reason}</dd></div>}
        {request.review_reason && <div><dt>Decision reason</dt><dd>{request.review_reason}</dd></div>}
        <div><dt>Requested by</dt><dd>{request.requested_by}</dd></div>
      </dl>
      <DecisionControls actions={actions} disabled={props.working} reason={reason} onReasonChange={setReason} onDecide={(action) => props.onReview(request, action, reason.trim())} />
      <dl className="workspace-details">
        <div><dt>Request</dt><dd>{request.id}</dd></div>
        <div><dt>Operator account</dt><dd>{request.operator_account_id}</dd></div>
        <div><dt>Requested</dt><dd>{request.requested_at || "Not supplied"}</dd></div>
        {request.reviewed_by && <div><dt>Reviewed by</dt><dd>{request.reviewed_by}</dd></div>}
        {request.reviewed_at && <div><dt>Reviewed</dt><dd>{request.reviewed_at}</dd></div>}
      </dl>
    </div>
  </details>;
}

export function OperatorOfferingRequestsPage() {
  const [cursor, setCursor] = useState<string | undefined>();
  const [previous, setPrevious] = useState<Array<string | undefined>>([]);
  const { requests, action, review } = useOfferingRequests(cursor);
  const next = requests.data?.next_cursor;
  const pagingBlocked = action.working || requests.loading || requests.refreshing;
  return <section className="operator-workspace-page">
    <WorkspacePageHeading title="Offering access requests" description="Review which services providers can offer." />
    <ResourceState {...requests} label="offering access requests" />
    {action.error && !requests.data?.requests.some((request) => request.id === action.errorKey) &&
      <ActionFeedback working={false} error={action.error} message="" />}
    {!!requests.data?.requests.length && <ul className="workspace-list operator-workspace-list">
      {requests.data.requests.map((request) => {
        const working = action.workingFor(request.id);
        const { error, message } = action.feedbackFor(request.id);
        return <li key={request.id}>
          <RequestReview request={request} working={working || !!requests.error || requests.refreshing} onReview={review} />
          <ActionFeedback working={working} error={error} message={message} />
          {error && !requests.error && <button className="button button--secondary" type="button"
            disabled={pagingBlocked} onClick={requests.retry}>Reload requests</button>}
        </li>;
      })}
    </ul>}
    {requests.data && !requests.data.requests.length && !requests.error && !requests.refreshing &&
      <EmptyState message="No offering access requests on this page." />}
    {(previous.length > 0 || next) && <nav className="workspace-actions" aria-label="Offering request pages">
      <button className="button button--secondary" type="button" disabled={!previous.length || pagingBlocked} onClick={() => {
        action.clearFeedback();
        setCursor(previous[previous.length - 1]);
        setPrevious((items) => items.slice(0, -1));
      }}>Previous requests</button>
      <button className="button button--secondary" type="button" disabled={!next || pagingBlocked || !!requests.error} onClick={() => {
        action.clearFeedback();
        setPrevious((items) => [...items, cursor]);
        setCursor(next);
      }}>Next requests</button>
    </nav>}
  </section>;
}
