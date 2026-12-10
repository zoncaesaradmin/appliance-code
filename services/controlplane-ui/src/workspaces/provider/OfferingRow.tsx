import { ResourceLink } from "../../platform/ResourceLink";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import type { CatalogOffering } from "./api/types";

export function offeringStatus(offering: CatalogOffering) {
  const access = offering.participation;
  if (access?.suspended) return { label: "Suspended", tone: "error", hint: "The operator suspended this provider’s participation." };
  if (!offering.enabled) return { label: "Unavailable", tone: "error", hint: "Currently unavailable from the operator." };
  if (access?.status === "pending") return { label: "Pending review", tone: "warning", hint: "The operator is reviewing this request." };
  if (access?.status === "rejected") return { label: "Declined", tone: "error", hint: "The operator declined this request." };
  if (access?.status !== "approved") return { label: "Approval required", tone: "neutral", hint: "Approval is required before this provider can offer it." };
  if (!access.enabled) return { label: "Approved", tone: "neutral", hint: "Approved by the operator. Provider enablement is off." };
  return { label: "Active", tone: "success", hint: "Access is active. Approved by the operator and enabled by this provider." };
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
  const reviewNote = access?.review_reason?.trim();
  const description = offering.description?.trim();
  return <li className="workspace-resource provider-resource-row provider-offering-row">
    <h2>{openPath ? <ResourceLink href={openPath} aria-label={`Open ${offering.name}`}>{offering.name}</ResourceLink> : offering.name}</h2>
    <div className="provider-resource-row__controls" role="group" aria-label="Status">
      {status.label !== "Approval required" && <span className={`provider-offering-row__status workspace-status--${status.tone}`} title={status.hint}>
        <span className={status.tone === "success" ? "provider-offering-row__active-label" : undefined}>{status.label}</span>
      </span>}
      {canRequest ? <button type="button" className="button button--primary" aria-label={`${access?.status === "rejected" ? "Enable again" : "Enable"} ${offering.name}`} disabled={saving} onClick={onRequest}>
        {access?.status === "rejected" ? "Enable again" : "Enable"}
      </button> : <ToggleSwitch name={offering.name} enabled={enabled} disabled={!canToggle || saving} showState={false} onChange={() => onToggle(!enabled)} />}
    </div>
    {(description || reviewNote) && <p className="provider-offering-row__description">{description}{description && reviewNote && " "}{reviewNote && <span className="workspace-muted">Operator note · {reviewNote}</span>}</p>}
  </li>;
}
