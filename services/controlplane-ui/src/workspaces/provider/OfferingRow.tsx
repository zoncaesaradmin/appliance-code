import { ResourceLink } from "../../platform/ResourceLink";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { StatusBadge, type StatusTone } from "../../platform/components/StatusBadge";
import type { CatalogOffering } from "./api/types";

export function offeringStatus(offering: CatalogOffering): { label: string; tone: StatusTone; hint: string } {
  const access = offering.participation;
  if (access?.suspended) return { label: "Suspended", tone: "error", hint: "The operator suspended this provider’s participation." };
  if (!offering.enabled) return { label: "Unavailable", tone: "error", hint: "Currently unavailable from the operator." };
  if (access?.status === "pending") return { label: "Pending review", tone: "warning", hint: "The operator is reviewing this request." };
  if (access?.status === "rejected") return { label: "Declined", tone: "error", hint: "The operator declined this request." };
  if (access?.status !== "approved") return { label: "Approval required", tone: "neutral", hint: "Approval is required before this provider can offer it." };
  if (!access.enabled) return { label: "Disabled", tone: "neutral", hint: "This offering is disabled." };
  return { label: "Active", tone: "success", hint: "This offering is active." };
}

export function OfferingRow({ offering, canManage, saving, onToggle, onRequest, openPath }: {
  offering: CatalogOffering;
  canManage: boolean;
  saving: boolean;
  onToggle: (enabled: boolean) => void;
  onRequest: () => void;
  openPath?: string;
}) {
  const access = offering.participation;
  const enabled = access?.enabled === true;
  const status = offeringStatus(offering);
  const canRequest = canManage && offering.authorized_actions.includes("request");
  const canToggle = canManage && offering.authorized_actions.includes(enabled ? "disable" : "enable");
  const reviewNote = access?.reviewed_by !== "system:approval-policy" && access?.review_reason?.trim();
  const description = offering.description?.trim();
  return <li className="workspace-resource workspace-row provider-resource-row provider-offering-row">
    <h2 className="workspace-row__title">{openPath ? <ResourceLink href={openPath} aria-label={`Open ${offering.name}`}>{offering.name}</ResourceLink> : offering.name}</h2>
    <div className="provider-resource-row__controls" role="group" aria-label="Status">
      <StatusBadge status={status.label} label={status.label} tone={status.tone} title={status.hint} />
      <ToggleSwitch name={offering.name} enabled={enabled} disabled={(!canToggle && !(canRequest && !enabled)) || saving} showState={false}
        onChange={() => { if (!enabled && canRequest) onRequest(); else onToggle(!enabled); }} />
    </div>
    {(description || reviewNote) && <p className="provider-offering-row__description">{description}{description && reviewNote && " "}{reviewNote && <span className="workspace-muted">Operator note · {reviewNote}</span>}</p>}
  </li>;
}
