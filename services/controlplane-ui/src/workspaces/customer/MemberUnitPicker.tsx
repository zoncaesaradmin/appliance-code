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
      aria-label={membership.unit_portion ? `${membership.unit_portion}, your unit in ${membership.name}` : `Your unit in ${membership.name}`}
      onClick={event => setOpener(event.currentTarget)}>
      {membership.unit_portion ?? "Your unit"}
    </button>
    {opener && <MemberUnitPicker membership={membership} opener={opener}
      close={() => setOpener(undefined)} onSaved={unit => {
        memberships.update(current => ({ ...current, memberships: current.memberships.map(item =>
          zonityKey(item) === zonityKey(membership) ? { ...item, unit_portion: unit.portion } : item) }));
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
  const [premiseID, setPremiseID] = useState("");
  const [unitID, setUnitID] = useState("");
  const [visiblePremises, setVisiblePremises] = useState(tilesPerPage);
  const [visibleUnits, setVisibleUnits] = useState(tilesPerPage);
  const groups = directory.data?.premises ?? [];
  const saved = directory.data?.selected;
  const premise = groups.length === 1 ? groups[0] :
    groups.find(group => group.id === premiseID) ?? (!premiseID ? groups.find(group => group.units.some(unit => unit.id === saved?.id)) : undefined);
  const selected = premise?.units.find(unit => unit.id === (unitID || saved?.id));
  const apartment = directory.data?.layout === "apartment";
  const unitLabel = apartment ? "Flat" : "Portion";

  return <WorkspaceDialog title="Your unit" subtitle={membership.name} opener={opener} onDismiss={close} busy={action.working}
    actions={selected && <button type="button" className="button button--primary" disabled={action.working || !!directory.error}
      onClick={() => void action.run(() => requestJSON<Unit>("", path, {
        method: "PUT", credentials: "same-origin", body: { unit_id: selected.id }
      }), unit => {
        directory.update(data => ({ ...data, selected: unit }));
        onSaved(unit);
      }, "Unit saved.", () => directory.retry())}>
      Confirm {selected.portion}
    </button>}>
    <ResourceState {...directory} label="units" empty={directory.data && !groups.length ? "Units aren’t listed yet." : undefined} />
    {saved?.retired && <p>{unitLabel} {saved.portion} is no longer listed. Choose your current unit.</p>}
    {groups.length > 1 && <fieldset className="unit-directory-choices">
      <legend>{apartment ? "Building" : "Plot or house"}</legend>
      <div className="unit-directory-tiles unit-directory-tiles--groups">
        {groups.slice(0, visiblePremises).map(group => <button key={group.id} type="button"
          className="button button--secondary" aria-pressed={premise?.id === group.id} disabled={action.working}
          onClick={() => { setPremiseID(group.id); setUnitID(""); setVisibleUnits(tilesPerPage); }}>
          {group.label}
        </button>)}
      </div>
      {groups.length > visiblePremises && <button type="button" className="button button--secondary"
        onClick={() => setVisiblePremises(count => count + tilesPerPage)}>More {apartment ? "buildings" : "plots"}</button>}
    </fieldset>}
    {premise && <fieldset className="unit-directory-choices">
      <legend>{unitLabel}</legend>
      <div className="unit-directory-tiles">
        {premise.units.slice(0, visibleUnits).map(unit => <button key={unit.id} type="button" className="button button--secondary"
          aria-pressed={selected?.id === unit.id} disabled={action.working} onClick={() => setUnitID(unit.id)}>{unit.portion}</button>)}
      </div>
      {premise.units.length > visibleUnits && <button type="button" className="button button--secondary"
        onClick={() => setVisibleUnits(count => count + tilesPerPage)}>More {apartment ? "flats" : "portions"}</button>}
    </fieldset>}
    <ActionFeedback {...action} workingLabel="Saving your unit…" />
  </WorkspaceDialog>;
}
