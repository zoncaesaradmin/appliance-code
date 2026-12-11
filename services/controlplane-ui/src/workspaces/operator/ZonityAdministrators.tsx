import { useState } from "react";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { operatorClient } from "./api";
import { operatorResources } from "./resources";

const phonePattern = /^\+[1-9][0-9]{7,14}$/;

export function OperatorZonityAdministrators() {
  const [search, setSearch] = useState("");
  const [term, setTerm] = useState("");
  const [offset, setOffset] = useState(0);
  const [selectedID, setSelectedID] = useState("");
  const [phone, setPhone] = useState("");
  const action = useAction();
  const resource = useResource(signal => operatorClient.listZonityAdministrators(term, offset, signal),
    { key: operatorResources.zonityAdministratorPage(term, offset) });
  const { zonities = [], previous_offset: previous, next_offset: next } = resource.data ?? {};
  const selected = zonities.find(zone => zone.id === selectedID);
  const working = action.working || resource.loading || resource.refreshing;
  const closeForm = () => {
    setSelectedID("");
    setPhone("");
  };
  function openPage(page: number) {
    closeForm();
    setOffset(page);
  }
  return <section aria-label="Zonity administrator assignments">
    <form className="workspace-form" onSubmit={event => {
      event.preventDefault();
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
      <div className="workspace-actions">
        <button type="submit" className="button button--secondary" disabled={working}>Search</button>
      </div>
    </form>

    <ResourceState {...resource} label="Zonities" />
    {resource.data && !zonities.length && !resource.error && <p>No matching Zonities.</p>}
    {zonities.length > 0 && <ul className="workspace-list">{zonities.map(zone => (
      <li className="workspace-resource" key={zone.id}>
        <div className="workspace-resource__heading">
          <strong>{zone.name}</strong>
          <button type="button" className="button button--secondary"
            aria-label={`${zone.provider_name ? "Transfer" : "Assign"} administrator for ${zone.name}`}
            aria-expanded={selectedID === zone.id} disabled={working || !!resource.error}
            onClick={() => {
              setPhone("");
              setSelectedID(current => current === zone.id ? "" : zone.id);
            }}>{zone.provider_name ? "Transfer" : "Assign"}</button>
        </div>
        {selected?.id === zone.id && <form className="workspace-form" onSubmit={event => {
          event.preventDefault();
          const mobile = phone.trim();
          if (working || resource.error || !phonePattern.test(mobile)) return;
          void action.run(() => operatorClient.assignZonityAdministrator({
            zonity_id: selected.id, phone: mobile, revision: selected.revision,
          }), saved => {
            resource.update(page => ({ ...page, zonities: page.zonities.map(row => row.id === saved.id ? saved : row) }));
            closeForm();
            return resource.invalidate([operatorResources.providers, operatorResources.overview]);
          }, selected.provider_name ? "Administrator transferred." : "Administrator assigned.", resource.retry);
        }}>
          {selected.provider_name && <p className="workspace-muted">The previous primary administrator will lose access to this provider.</p>}
          <label className="workspace-field">{selected.provider_name ? "New administrator mobile number" : "Administrator mobile number"}
            <input className="workspace-input" type="tel" inputMode="tel" autoComplete="off" placeholder="+91" maxLength={16}
              value={phone} onChange={event => setPhone(event.target.value)} required disabled={working}
              aria-describedby="zonity-administrator-membership" />
          </label>
          <p id="zonity-administrator-membership" className="workspace-muted">Use the mobile number of an active member of this Zonity.</p>
          <div className="workspace-actions">
            <button type="submit" className="button button--primary" disabled={working || !!resource.error || !phonePattern.test(phone.trim())}>
              {selected.provider_name ? "Transfer administrator" : "Assign administrator"}
            </button>
            <button type="button" className="button button--secondary" onClick={closeForm} disabled={working}>Cancel</button>
          </div>
        </form>}
      </li>
    ))}</ul>}
    {(previous !== undefined || next !== undefined) && <div className="workspace-actions">
      {previous !== undefined && <button type="button" className="button button--secondary" disabled={working} onClick={() => openPage(previous)}>Previous Zonities</button>}
      {next !== undefined && <button type="button" className="button button--secondary" disabled={working} onClick={() => openPage(next)}>More Zonities</button>}
    </div>}
    <ActionFeedback {...action} />
  </section>;
}
