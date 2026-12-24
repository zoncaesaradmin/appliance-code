import { useRef, useState } from "react";
import type { components } from "../../openapi-types";
import { requestWithSession } from "../../platform/api/session";
import { requestJSON, type RequestOptions } from "../../platform/api/transport";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";

type Directory = components["schemas"]["ZonityUnitDirectory"];
type Premise = Directory["premises"][number];
type DraftPremise = Premise & { draftID?: number };
type DraftDirectory = Omit<Directory, "premises"> & { premises: DraftPremise[] };

export function UnitDirectoryEditor({ zonity, audience }: { zonity: string; audience: "operator" | "office" }) {
  const query = new URLSearchParams({ zonity_id: zonity });
  const request = (options: RequestOptions) => audience === "operator"
    ? requestWithSession<Directory>(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "", `/api/v1/operator/providers/unit-directory?${query}`, options)
    : requestJSON<Directory>("", `/api/provider/v1/office/unit-directory?${query}`, { ...options, credentials: "same-origin" });
  const resource = useResource(signal => request({ signal }), { key: [audience === "office" ? "provider" : audience, "unit-directory", zonity] });
  const action = useAction();
  const [draft, setDraft] = useState<DraftDirectory>();
  const nextDraftID = useRef(0);
  const saved = resource.data;
  const directory: DraftDirectory | undefined = draft ?? saved;
  const stale = !!draft && !!saved && draft.revision !== saved.revision;
  const apartment = directory?.layout !== "plotted";
  const groupLabel = apartment ? "Building" : "Plot or house";
  function emptyPremise(): DraftPremise {
    return { draftID: nextDraftID.current++, code: "", units: [] };
  }

  function editPremise(index: number, premise: DraftPremise) {
    if (!directory) return;
    setDraft({ ...directory, premises: directory.premises.map((item, position) => position === index ? premise : item) });
  }

  return <section className="workspace-section workspace-resource" aria-label="Units">
    <h2>Units</h2>
    <ResourceState {...resource} label="unit directory" />
    {directory && <form className="workspace-form" onSubmit={event => {
      event.preventDefault();
      if (!draft || stale) return;
      const body: Directory = {
        ...draft,
        premises: draft.premises.map(({ id, code, label, units }) => ({
          id, code, label, units: units.map(({ id, portion, retired }) => ({ id, portion, retired }))
        }))
      };
      void action.run(() => request({ method: "PATCH", body }), published => {
        resource.setData(published);
        setDraft(undefined);
      }, "Units published.", () => resource.retry());
    }}>
      {directory.revision === 0 && <label className="workspace-field">Layout
        <select className="workspace-input" value={directory.layout} required disabled={action.working} onChange={event => {
          const layout = event.target.value === "plotted" ? "plotted" : "apartment";
          setDraft({ ...directory, layout, premises: directory.premises.length ? directory.premises : [emptyPremise()] });
        }}><option value="">Choose apartment or plotted layout</option><option value="apartment">Apartment</option><option value="plotted">Plotted</option></select>
      </label>}
      {directory.premises.map((premise, index) => <PremiseEditor key={premise.id ?? premise.draftID} premise={premise}
        groupLabel={groupLabel} published={!draft}
        disabled={action.working} onChange={next => editPremise(index, next)}
        onRemove={premise.id || directory.premises.length === 1 ? undefined : () => setDraft({
          ...directory, premises: directory.premises.filter((_, position) => position !== index)
        })} />)}
      {!!directory.layout && <div className="workspace-actions">
        <button type="button" className="button button--secondary" disabled={action.working || directory.premises.length >= 100}
          onClick={() => setDraft({ ...directory, premises: [...directory.premises, emptyPremise()] })}>Add {apartment ? "building" : "plot"}</button>
        <button type="submit" className="button button--primary" disabled={!draft || stale || action.working || !!resource.error ||
          !directory.premises.length || directory.premises.some(premise => !premise.units.length)}>Publish units</button>
      </div>}
      {stale && <div className="workspace-actions">
        <p>The directory changed while you were editing.</p>
        <button type="button" className="button button--secondary" onClick={() => setDraft(undefined)}>Use published directory</button>
      </div>}
      <ActionFeedback {...action} workingLabel="Publishing units…" temporarySuccess />
    </form>}
  </section>;
}

function PremiseEditor({ premise, groupLabel, published, disabled, onChange, onRemove }: {
  premise: DraftPremise; groupLabel: string; published: boolean; disabled: boolean;
  onChange: (value: DraftPremise) => void; onRemove?: () => void;
}) {
  const batchEntry = useRef<HTMLTextAreaElement>(null);
  const [newUnits, setNewUnits] = useState("");
  const [showUnits, setShowUnits] = useState(false);
  const inputCodes = newUnits.split("\n").map(value => value.trim()).filter(Boolean);

  function updateBatch(value: string) {
    batchEntry.current?.setCustomValidity(value.trim() ? "Add these units to the list before publishing." : "");
    setNewUnits(value);
  }

  function changeUnit(index: number, patch: Partial<Premise["units"][number]>) {
    onChange({ ...premise, units: premise.units.map((unit, position) => position === index ? { ...unit, ...patch } : unit) });
  }

  return <fieldset className="workspace-form" disabled={disabled}>
    <legend>{premise.label || premise.code || groupLabel}</legend>
    <label className="workspace-field">{groupLabel} name
      <input className="workspace-input" maxLength={100} value={premise.label ?? ""}
        onChange={event => onChange({ ...premise, label: event.target.value })} />
    </label>
    <label className="workspace-field">{groupLabel} code
      <input className="workspace-input" maxLength={64} value={premise.code}
        onChange={event => onChange({ ...premise, code: event.target.value })} />
    </label>
    <label className="workspace-field">New unit codes, one per line
      <textarea ref={batchEntry} className="workspace-input" rows={3} value={newUnits} maxLength={82500}
        onChange={event => updateBatch(event.target.value)} />
    </label>
    <div className="workspace-actions">
      <button type="button" className="button button--secondary" disabled={!inputCodes.length}
        onClick={() => { onChange({ ...premise, units: [...premise.units, ...inputCodes.map(portion => ({ portion }))] }); updateBatch(""); setShowUnits(true); }}>
        Add to list
      </button>
      {!!premise.units.length && <button type="button" className="button button--secondary"
        aria-expanded={showUnits} onClick={() => setShowUnits(value => !value)}>
        {showUnits ? "Hide list" : "Review list"} ({premise.units.length})
      </button>}
      {onRemove && <button type="button" className="button button--secondary" onClick={onRemove}>Remove {groupLabel.toLowerCase()}</button>}
    </div>
    {showUnits && <ul className="workspace-list">{premise.units.map((unit, index) => <li className="workspace-actions" key={unit.id ?? index}>
      {published && unit.name && <strong>{unit.name}</strong>}
      <label className="workspace-field">Unit code
        <input className="workspace-input" required maxLength={32} value={unit.portion}
          onChange={event => changeUnit(index, { portion: event.target.value })} />
      </label>
      {unit.id
        ? <label><input type="checkbox" checked={!!unit.retired} onChange={event => changeUnit(index, { retired: event.target.checked })} /> Retired</label>
        : <button type="button" className="button button--secondary" onClick={() => onChange({
          ...premise, units: premise.units.filter((_, position) => position !== index)
        })}>Remove {unit.portion}</button>}
    </li>)}</ul>}
  </fieldset>;
}
