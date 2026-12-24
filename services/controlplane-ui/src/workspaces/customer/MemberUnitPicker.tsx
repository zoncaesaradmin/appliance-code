import { useState } from "react";
import type { ActiveMembership } from "../../lib/applicationAuth";
import type { components } from "../../openapi-types";
import { requestJSON } from "../../platform/api/transport";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { useAction, useResource } from "../../platform/useResource";
import { useCustomerMemberships, zonityKey } from "./OfferingContext";
import "./unit-directory.css";

type Directory = components["schemas"]["MemberUnitDirectory"];
type Unit = components["schemas"]["MemberUnitChoice"];
const tilesPerPage = 24;

export function MemberUnitControl({ membership }: { membership: ActiveMembership }) {
  const [opener, setOpener] = useState<HTMLButtonElement>();
  const memberships = useCustomerMemberships();
  if (!membership.has_unit_directory) return null;
  return <>
    <button type="button" className="button button--secondary" aria-haspopup="dialog"
      aria-label={membership.unit_name ? `${membership.unit_name}, your unit in ${membership.name}` : `Your unit in ${membership.name}`}
      onClick={event => setOpener(event.currentTarget)}>
      {membership.unit_name ?? "Your unit"}
    </button>
    {opener && <MemberUnitPicker membership={membership} opener={opener}
      close={() => setOpener(undefined)} onSaved={unit => {
        memberships.update(current => ({ ...current, memberships: current.memberships.map(item =>
          zonityKey(item) === zonityKey(membership) ? { ...item, unit_name: unit.name } : item) }));
        setOpener(undefined);
      }} />}
  </>;
}

function MemberUnitPicker({ membership, opener, close, onSaved }: {
  membership: ActiveMembership; opener: HTMLButtonElement; close: () => void; onSaved: (unit: Unit) => void;
}) {
  const path = `/api/app/v1/onboarding/units?${new URLSearchParams({ zonity_id: membership.zone_id })}`;
  const directory = useResource(signal => requestJSON<Directory>("", path, { signal, credentials: "same-origin" }),
    { key: ["customer", "unit-directory", membership.operator_account_id ?? "", membership.zone_id] });
  const action = useAction();
  const [unitID, setUnitID] = useState("");
  const [visibleUnits, setVisibleUnits] = useState(tilesPerPage);
  const units = directory.data?.units ?? [];
  const saved = directory.data?.selected;
  const selected = units.find(unit => unit.id === (unitID || saved?.id));

  return <WorkspaceDialog title="Your unit" subtitle={membership.name} opener={opener} onDismiss={close} busy={action.working}
    actions={selected && <button type="button" className="button button--primary" disabled={action.working || !!directory.error}
      onClick={() => void action.run(() => requestJSON<Unit>("", path, {
        method: "PUT", credentials: "same-origin", body: { unit_id: selected.id }
      }), unit => {
        directory.update(data => ({ ...data, selected: unit }));
        onSaved(unit);
      }, "Unit saved.", () => directory.retry())}>
      Confirm {selected.name}
    </button>}>
    <ResourceState {...directory} label="units" empty={directory.data && !units.length ? "Units aren’t listed yet." : undefined} />
    {saved?.retired && <p>{saved.name} is no longer listed. Choose your current unit.</p>}
    {!!units.length && <fieldset className="unit-directory-choices">
      <legend className="sr-only">Units</legend>
      <div className="unit-directory-tiles">
        {units.slice(0, visibleUnits).map(unit => <button key={unit.id} type="button" className="button button--secondary"
          aria-pressed={selected?.id === unit.id} disabled={action.working} onClick={() => setUnitID(unit.id)}>{unit.name}</button>)}
      </div>
      {units.length > visibleUnits && <button type="button" className="button button--secondary"
        onClick={() => setVisibleUnits(count => count + tilesPerPage)}>More units</button>}
    </fieldset>}
    <ActionFeedback {...action} workingLabel="Saving your unit…" />
  </WorkspaceDialog>;
}
