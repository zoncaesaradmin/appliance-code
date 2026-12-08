import React from "react";

export { ResourceState, ActionFeedback } from "../../platform/components/AsyncFeedback";

export function ReadOnlyNotice(props: { canManage: boolean; subject?: string }) {
  return props.canManage ? null : <p className="workspace-muted">Read-only access. An active provider administrator can manage {props.subject || "this provider"}.</p>;
}

export { ToggleSwitch as OfferingSwitch } from "../../platform/components/ToggleSwitch";
