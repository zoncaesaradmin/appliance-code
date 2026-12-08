import React, { useId } from "react";

export type ReviewAction = "approve" | "reject";

/** Domain adapters supply the permitted actions; this component supplies presentation. */
export function DecisionControls(props: {
  actions: readonly ReviewAction[];
  disabled: boolean;
  reason: string;
  onReasonChange: (reason: string) => void;
  onDecide: (action: ReviewAction) => void;
}) {
  const reasonID = useId();
  if (!props.actions.length) return null;
  return <div className="workspace-decision">
    <label className="workspace-field" htmlFor={reasonID}>Decision reason (optional)<textarea id={reasonID} className="workspace-input" rows={2} maxLength={2000} value={props.reason} disabled={props.disabled} onChange={(event) => props.onReasonChange(event.target.value)} /></label>
    <div className="workspace-actions">{props.actions.map((action) => <button key={action} type="button" className={action === "approve" ? "button button--primary" : "button button--secondary"} disabled={props.disabled} onClick={() => props.onDecide(action)}>{action === "approve" ? "Approve" : "Reject"}</button>)}</div>
  </div>;
}
