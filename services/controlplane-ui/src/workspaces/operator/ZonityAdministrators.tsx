import { useEffect, useRef, useState } from "react";
import { EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { useAction, useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { operatorResources } from "./resources";

const phonePattern = /^\+[1-9][0-9]{7,14}$/;

export function OperatorZonityAdministrators() {
  const [search, setSearch] = useState("");
  const [term, setTerm] = useState("");
  const [offset, setOffset] = useState(0);
  const [draft, setDraft] = useState<{ id: string; revision: string }>();
  const [phone, setPhone] = useState("");
  const [invalidPhone, setInvalidPhone] = useState(false);
  const phoneField = useRef<HTMLInputElement>(null);
  const opener = useRef<HTMLButtonElement | null>(null);
  const action = useAction();
  const resource = useResource(signal => operatorClient.listZonityAdministrators(term, offset, signal),
    { key: operatorResources.zonityAdministratorPage(term, offset) });
  const { zonities = [], previous_offset: previous, next_offset: next } = resource.data ?? {};
  const selected = zonities.find(zone => zone.id === draft?.id);
  const selectedID = selected?.id;
  const staleDraft = !!selected && draft?.revision !== selected.revision;
  const working = action.working || resource.loading || resource.refreshing;
  const canEdit = !working && !resource.error;

  useEffect(() => { if (selectedID) phoneField.current?.focus(); }, [selectedID]);
  useEffect(() => {
    if (!draft && !working && opener.current) {
      opener.current.focus();
      opener.current = null;
    }
  }, [draft, working]);

  function resetForm() {
    setDraft(undefined);
    setPhone("");
    setInvalidPhone(false);
  }

  function cancelForm() {
    resetForm();
    action.clearFeedback();
  }

  function openPage(page: number) {
    opener.current = null;
    cancelForm();
    setOffset(page);
  }

  function submitAssignment(event: React.FormEvent) {
    event.preventDefault();
    if (!draft || !selected || !canEdit || staleDraft) return;
    const mobile = phone.trim();
    if (!phonePattern.test(mobile)) {
      setInvalidPhone(true);
      phoneField.current?.focus();
      return;
    }
    void action.run(() => operatorClient.assignZonityAdministrator({
      zonity_id: draft.id, phone: mobile, revision: draft.revision
    }), saved => {
      // Cached results for another search may show the same Zonity.
      void resource.invalidate([operatorResources.zonityAdministrators], false);
      resource.update(page => ({ ...page, zonities: page.zonities.map(row => row.id === saved.id ? saved : row) }));
      resetForm();
      return resource.invalidate([operatorResources.providers, operatorResources.overview]);
    }, selected.provider_name ? "Administrator transferred." : "Administrator assigned.", resource.retry, draft.id);
  }

  return <section className="operator-assignments operator-provider-section" aria-labelledby="operator-assignments-heading">
    <h2 id="operator-assignments-heading">Zonity administrators</h2>
    <form className="workspace-form operator-assignments__search" onSubmit={event => {
      event.preventDefault();
      if (working) return;
      const query = search.trim();
      if (term === query && offset === 0) {
        void resource.retry();
        return;
      }
      setTerm(query);
      openPage(0);
    }}>
      <label className="workspace-field">Find a Zonity
        <input className="workspace-input" type="search" value={search} maxLength={120}
          onChange={event => setSearch(event.target.value)} />
      </label>
      <button type="submit" className="button button--secondary" disabled={working}>Search</button>
    </form>

    <ResourceState {...resource} label="Zonities" />
    {resource.data && !zonities.length && !resource.error && !working && <EmptyState message="No matching Zonities." />}
    {draft && !selected && !working && !resource.error && <ActionFeedback working={false} message=""
      error="This Zonity is no longer in these results. Search for it again to review its assignment." />}
    {zonities.length > 0 && <ul className="workspace-list operator-workspace-list">{zonities.map(zone => {
      const editing = selectedID === zone.id;
      const formID = `administrator-form-${zone.id}`;
      const transfer = !!zone.provider_name;
      const error = action.errorKey === zone.id && !staleDraft ? action.error : "";
      const message = action.messageKey === zone.id ? action.message : "";
      return <li className="workspace-resource operator-assignment-row" key={zone.id}>
        <div className="operator-assignment-row__heading">
          <div>
            <strong>{zone.name}</strong>
            {transfer && <p className="workspace-muted">{zone.provider_name}</p>}
          </div>
          <div className="operator-assignment-row__actions">
            <StatusBadge status={transfer ? "active" : "unassigned"} label={transfer ? "Assigned" : "Unassigned"} />
            <button type="button" className="button button--secondary"
              aria-label={`${transfer ? "Transfer" : "Assign"} administrator for ${zone.name}`}
              aria-expanded={editing} aria-controls={formID} disabled={!canEdit}
              onClick={event => {
                if (editing) { cancelForm(); return; }
                opener.current = event.currentTarget;
                cancelForm();
                setDraft({ id: zone.id, revision: zone.revision });
              }}>{transfer ? "Transfer" : "Assign"}</button>
          </div>
        </div>
        {editing && <form id={formID} aria-label={`${transfer ? "Transfer" : "Assign"} administrator`}
          className="workspace-form operator-assignment-form" onSubmit={submitAssignment} noValidate>
          {transfer && <p className="operator-assignment-form__warning">The previous primary administrator will lose access to {zone.provider_name}.</p>}
          {staleDraft && <div>
            <p className="workspace-feedback workspace-feedback--error" role="alert">
              The Zonity assignment changed. Review the current assignment above before continuing.
            </p>
            <button type="button" className="button button--secondary" disabled={!canEdit} onClick={() => {
              setDraft({ id: zone.id, revision: zone.revision });
              action.clearFeedback();
              phoneField.current?.focus();
            }}>Use latest assignment</button>
          </div>}
          <label className="workspace-field">{transfer ? "New administrator mobile number" : "Administrator mobile number"}
            <input ref={phoneField} className="workspace-input" type="tel" inputMode="tel" autoComplete="off" maxLength={16}
              value={phone} onChange={event => {
                setPhone(event.target.value);
                setInvalidPhone(false);
                if (action.errorKey === zone.id) action.clearFeedback();
              }}
              required disabled={action.working} aria-invalid={invalidPhone || undefined}
              aria-describedby={invalidPhone ? "operator-administrator-phone-help operator-administrator-phone-error" : "operator-administrator-phone-help"} />
          </label>
          <p id="operator-administrator-phone-help" className="workspace-muted">Include the country code. Use the number of an active member of this Zonity.</p>
          {invalidPhone && <p id="operator-administrator-phone-error" role="alert" className="workspace-feedback--error">
            Enter + followed by the country code and mobile number.
          </p>}
          <div className="workspace-actions">
            <button type="submit" className="button button--primary" disabled={!canEdit || staleDraft}>
              {transfer ? "Transfer administrator" : "Assign administrator"}
            </button>
            <button type="button" className="button button--secondary" onClick={cancelForm} disabled={action.working}>Cancel</button>
          </div>
        </form>}
        {!editing && <div id={formID} hidden />}
        <ActionFeedback working={action.workingFor(zone.id) && !error && !message} error={error} message={message} />
      </li>;
    })}</ul>}
    {(previous !== undefined || next !== undefined) && <nav className="workspace-actions" aria-label="Zonity result pages">
      {previous !== undefined && <button type="button" className="button button--secondary" disabled={working} onClick={() => openPage(previous)}>Previous Zonities</button>}
      {next !== undefined && <button type="button" className="button button--secondary" disabled={!canEdit} onClick={() => openPage(next)}>More Zonities</button>}
    </nav>}
  </section>;
}
