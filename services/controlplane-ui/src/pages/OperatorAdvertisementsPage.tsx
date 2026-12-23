import { useEffect, useRef, useState } from "react";
import { ActionFeedback, FeedbackMessage, ResourceState } from "../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../platform/components/WorkspaceDialog";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { compareZonityNames, MoreZonities } from "../platform/components/ZonityPicker";
import { useAction, useResource } from "../platform/useResource";
import { operatorClient } from "../workspaces/operator/api";
import { operatorResources } from "../workspaces/operator/resources";
import type { components } from "../openapi-types";
import "../workspaces/operator/advertisements.css";

type Advertisement = components["schemas"]["OperatorAdvertisement"];
type ZonityAdvertisement = components["schemas"]["OperatorZonityAdvertisement"];
type AdvertisementDetails = Pick<Advertisement, "title" | "href" | "enabled" | "sponsored" | "version">;
type ZonityDraft = { version: number; rows: ZonityAdvertisement[] };
const zonityListLimit = 50;

function AdvertisementPreview({ advertisement }: { advertisement: Advertisement }) {
  const [src, setSrc] = useState<string>();
  const [unavailable, setUnavailable] = useState(false);
  useEffect(() => {
    setSrc(undefined);
    setUnavailable(false);
    if (!advertisement.has_image) return;
    const controller = new AbortController();
    let objectURL: string | undefined;
    void operatorClient.advertisementImage(advertisement.id, controller.signal).then(image => {
      if (controller.signal.aborted) return;
      objectURL = URL.createObjectURL(image);
      setSrc(objectURL);
    }).catch(() => { if (!controller.signal.aborted) setUnavailable(true); });
    return () => {
      controller.abort();
      if (objectURL) URL.revokeObjectURL(objectURL);
    };
  }, [advertisement.has_image, advertisement.id, advertisement.version]);
  return src
    ? <img className="operator-advertisement__image" src={src} alt="" onError={() => { setSrc(undefined); setUnavailable(true); }} />
    : <span className="operator-advertisement__image operator-advertisement__image--empty">{unavailable ? "Preview unavailable" : !advertisement.has_image && "No image"}</span>;
}

function AdvertisementEditor({ advertisement, canEdit, onSaved, onReload, onDelete }: {
  advertisement: Advertisement;
  canEdit: boolean;
  onSaved: (advertisement: Advertisement) => void;
  onReload: () => unknown;
  onDelete: (opener: HTMLButtonElement) => void;
}) {
  const action = useAction();
  const [draft, setDraft] = useState<AdvertisementDetails>();
  const details = draft ?? advertisement;
  const stale = !!draft && draft.version !== advertisement.version;
  const changed = details.title.trim() !== advertisement.title || details.href.trim() !== advertisement.href ||
    details.enabled !== advertisement.enabled || details.sponsored !== advertisement.sponsored;
  const disabled = !canEdit || action.working;

  function edit(fields: Partial<AdvertisementDetails>) {
    setDraft(current => ({ ...(current ?? advertisement), ...fields }));
    action.clearFeedback();
  }

  return <li className="workspace-resource operator-advertisement">
    <AdvertisementPreview advertisement={advertisement} />
    <form className="operator-advertisement__fields" aria-label={"Edit " + advertisement.title} onSubmit={event => {
      event.preventDefault();
      if (disabled || stale || !changed) return;
      const { title, href, enabled, sponsored, version } = details;
      void action.run(() => operatorClient.updateAdvertisement(advertisement.id, {
        title: title.trim(), href: href.trim(), enabled, sponsored, version
      }), saved => { onSaved(saved); setDraft(undefined); }, "Advertisement saved.", onReload);
    }}>
      <label className="workspace-field">Title
        <input className="workspace-input" value={details.title} onChange={event => edit({ title: event.target.value })}
          maxLength={80} required disabled={disabled} />
      </label>
      <label className="workspace-field">Link
        <input className="workspace-input" value={details.href} onChange={event => edit({ href: event.target.value })}
          maxLength={500} required disabled={disabled} />
      </label>
      <div className="workspace-actions">
        <label className="operator-advertisement__check">
          <input type="checkbox" checked={details.enabled} onChange={event => edit({ enabled: event.target.checked })} disabled={disabled} />
          Enabled
        </label>
        <label className="operator-advertisement__check">
          <input type="checkbox" checked={details.sponsored} onChange={event => edit({ sponsored: event.target.checked })} disabled={disabled} />
          Sponsored
        </label>
      </div>
      {stale && <FeedbackMessage tone="error">This advertisement changed. Load the saved details before editing again.</FeedbackMessage>}
      <div className="workspace-actions">
        <button type="submit" className="button button--primary" disabled={disabled || stale || !changed || !details.title.trim() || !details.href.trim()}>Save details</button>
        {draft && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => {
          setDraft(undefined);
          action.clearFeedback();
        }}>{stale ? "Use saved details" : "Discard changes"}</button>}
        <button type="button" className="button button--secondary" disabled={disabled} onClick={event => onDelete(event.currentTarget)}>Delete</button>
      </div>
      <ActionFeedback {...action} temporarySuccess />
    </form>
    <label className="workspace-field operator-advertisement__upload">Replace image
      <input type="file" accept="image/jpeg,image/png,image/webp" disabled={disabled || changed || stale} onChange={event => {
        const file = event.target.files?.[0];
        event.target.value = "";
        if (!file) return;
        void action.run(async () => {
          if (file.size > 2 * 1024 * 1024) throw new Error("Choose an image under 2 MB.");
          return operatorClient.replaceAdvertisementImage(advertisement.id, file);
        }, saved => { onSaved(saved); setDraft(undefined); }, "Advertisement image saved.", onReload);
      }} />
    </label>
  </li>;
}

export function OperatorAdvertisementsPage() {
  const library = useResource(signal => operatorClient.listAdvertisements(signal), { key: operatorResources.advertisements });
  const zonities = useResource(signal => operatorClient.listZonityAdministrators("", 0, signal), { key: operatorResources.advertisementZonities });
  const [selectedZonity, setSelectedZonity] = useState("");
  const [drafts, setDrafts] = useState<Record<string, ZonityDraft | undefined>>({});
  const [title, setTitle] = useState("");
  const [href, setHref] = useState("/app/offerings");
  const [deletion, setDeletion] = useState<{ advertisement: Advertisement; opener: HTMLButtonElement }>();
  const titleField = useRef<HTMLInputElement>(null);
  const action = useAction();
  const pageAction = useAction();
  const deleteAction = useAction();
  const advertisements = library.data?.advertisements ?? [];
  const libraryReady = !!library.data && !library.error && !library.refreshing;
  const optionPage = zonities.data;
  const next = optionPage?.next_offset;

  function applyAdvertisement(saved: Advertisement) {
    library.update(page => ({ ...page, advertisements: page.advertisements.map(item => item.id === saved.id ? saved : item) }));
  }

  return <section className="workspace-page operator-advertisements">
    <WorkspacePageHeading title="Advertisements" />
    <section className="workspace-section" aria-labelledby="advertisement-library">
      <h2 id="advertisement-library">Library</h2>
      <ResourceState {...library} label="advertisements" empty={library.data && !advertisements.length ? "No advertisements yet." : undefined} />
      <form className="operator-advertisement__form" aria-label="Add advertisement" onSubmit={event => {
        event.preventDefault();
        if (!libraryReady || action.working) return;
        void action.run(() => operatorClient.createAdvertisement({ title: title.trim(), href: href.trim() }), saved => {
          setTitle("");
          library.update(page => ({ ...page, advertisements: [...page.advertisements, saved] }));
        }, "Advertisement created.");
      }}>
        <label className="workspace-field">Title<input ref={titleField} className="workspace-input" value={title} onChange={event => setTitle(event.target.value)} required maxLength={80} /></label>
        <label className="workspace-field">Link<input className="workspace-input" value={href} onChange={event => setHref(event.target.value)} required maxLength={500} /></label>
        <button className="button button--primary" type="submit" disabled={!libraryReady || action.working || !title.trim() || !href.trim()}>Add advertisement</button>
      </form>
      <ActionFeedback {...action} temporarySuccess />
      <ActionFeedback working={false} error="" message={deleteAction.message} temporarySuccess />
      <ul className="workspace-list operator-advertisement__list">
        {advertisements.map(advertisement => <AdvertisementEditor key={advertisement.id} advertisement={advertisement}
          canEdit={libraryReady} onSaved={applyAdvertisement} onReload={library.retry}
          onDelete={opener => { deleteAction.clearFeedback(); setDeletion({ advertisement, opener }); }} />)}
      </ul>
    </section>
    <section className="workspace-section" aria-labelledby="advertisement-zonity">
      <h2 id="advertisement-zonity">Zonity list</h2>
      <ResourceState {...zonities} label="Zonities" empty={optionPage && !optionPage.zonities.length ? "No Zonities available." : undefined} />
      <label className="workspace-field">Zonity
        <select className="workspace-input" value={selectedZonity} onChange={event => setSelectedZonity(event.target.value)} disabled={!optionPage || !!zonities.error}>
          <option value="">Choose a Zonity</option>
          {optionPage && [...optionPage.zonities].sort(compareZonityNames).map(zone => <option key={zone.id} value={zone.id}>{zone.name}</option>)}
        </select>
      </label>
      {next !== undefined && !zonities.error && <MoreZonities disabled={pageAction.working || zonities.refreshing} onClick={() => {
        void pageAction.run(() => operatorClient.listZonityAdministrators("", next), page => {
          zonities.update(current => current.next_offset === next ? {
            ...page, zonities: [...new Map([...current.zonities, ...page.zonities].map(zone => [zone.id, zone])).values()],
            next_offset: page.next_offset !== undefined && page.next_offset > next ? page.next_offset : undefined
          } : current);
        }, "");
      }} />}
      <ActionFeedback {...pageAction} workingLabel="Loading more Zonities…" />
      {selectedZonity && <ZonityAdvertisements key={selectedZonity} zonity={selectedZonity} library={advertisements} libraryReady={libraryReady}
        draft={drafts[selectedZonity]} setDraft={draft => setDrafts(current => ({ ...current, [selectedZonity]: draft }))} />}
    </section>
    {deletion && <WorkspaceDialog title="Delete advertisement?" subtitle={deletion.advertisement.title}
      description="This removes the advertisement from every Zonity." opener={deletion.opener} fallbackFocus={titleField}
      busy={deleteAction.working} onDismiss={() => { setDeletion(undefined); deleteAction.clearFeedback(); }}
      actions={<button type="button" className="button button--primary" disabled={deleteAction.working} onClick={() => {
        void deleteAction.run(() => operatorClient.deleteAdvertisement(deletion.advertisement.id), () => {
          setDeletion(undefined);
          library.update(page => ({ ...page, advertisements: page.advertisements.filter(item => item.id !== deletion.advertisement.id) }));
          return library.invalidate([operatorResources.zonityAdvertisementLists]);
        }, "Advertisement deleted.");
      }}>Delete advertisement</button>}>
      <ActionFeedback {...deleteAction} />
    </WorkspaceDialog>}
  </section>;
}

function ZonityAdvertisements({ zonity, library, libraryReady, draft, setDraft }: {
  zonity: string; library: Advertisement[]; libraryReady: boolean; draft?: ZonityDraft; setDraft: (draft?: ZonityDraft) => void;
}) {
  const list = useResource(signal => operatorClient.listZonityAdvertisements(zonity, signal),
    { key: operatorResources.zonityAdvertisements(zonity) });
  const action = useAction();
  const saved = list.data;
  const rows = draft?.rows ?? saved?.advertisements ?? [];
  const stale = !!draft && draft.version !== saved?.version;
  const disabled = !saved || !!list.error || list.refreshing || action.working || stale;
  const assigned = new Set(rows.map(row => row.id));
  const byID = new Map(library.map(item => [item.id, item]));
  const available = library.filter(item => !assigned.has(item.id));
  function edit(next: ZonityAdvertisement[]) {
    if (!saved || disabled) return;
    setDraft({ version: saved.version, rows: next });
    action.clearFeedback();
  }

  function move(index: number, offset: number) {
    const next = [...rows];
    const target = index + offset;
    [next[index], next[target]] = [next[target], next[index]];
    edit(next);
  }

  return <>
    <ResourceState {...list} label="Zonity advertisements" />
    {stale && <FeedbackMessage tone="error">This Zonity list changed. Load the saved list before editing again.</FeedbackMessage>}
    <ul className="workspace-list">
      {rows.map((row, index) => {
        const details = byID.get(row.id) ?? row;
        return <li key={row.id} className="workspace-resource workspace-row">
          <div>
            <strong>{details.title}</strong>
            <p className="workspace-resource__meta">{!row.assigned ? "Hidden in this Zonity" :
              !details.enabled ? "Disabled in library" : !details.has_image ? "Image needed" : "Shown in this Zonity"}</p>
          </div>
          <div className="workspace-actions">
            <button className="button button--secondary" type="button" onClick={() => move(index, -1)} disabled={disabled || index === 0}>Move up<span className="sr-only">{" " + details.title}</span></button>
            <button className="button button--secondary" type="button" onClick={() => move(index, 1)} disabled={disabled || index === rows.length - 1}>Move down<span className="sr-only">{" " + details.title}</span></button>
            <button className="button button--secondary" type="button" disabled={disabled} onClick={() => edit(rows.map(item => item.id === row.id ? { ...item, assigned: !item.assigned } : item))}>{row.assigned ? "Hide here" : "Show here"}<span className="sr-only">{" " + details.title}</span></button>
            <button className="button button--secondary" type="button" disabled={disabled} onClick={() => edit(rows.filter(item => item.id !== row.id))}>Remove<span className="sr-only">{" " + details.title}</span></button>
          </div>
        </li>;
      })}
    </ul>
    <label className="workspace-field">Add from library
      <select className="workspace-input" value="" disabled={disabled || !libraryReady || !available.length || rows.length >= zonityListLimit} onChange={event => {
        const advertisement = available.find(item => item.id === event.target.value);
        if (advertisement) edit([...rows, { ...advertisement, sort_order: rows.length, assigned: true }]);
      }}>
        <option value="">{rows.length >= zonityListLimit ? "List full" : "Choose an advertisement"}</option>
        {available.map(advertisement => <option key={advertisement.id} value={advertisement.id}>{advertisement.title}</option>)}
      </select>
    </label>
    <div className="workspace-actions">
      <button className="button button--primary" type="button" disabled={disabled || !draft} onClick={() => {
        if (!draft || disabled) return;
        void action.run(() => operatorClient.replaceZonityAdvertisements(zonity, {
          version: draft.version,
          advertisements: draft.rows.map(row => ({ id: row.id, enabled: row.assigned }))
        }), result => {
          list.setData(result);
          setDraft(undefined);
        }, "Zonity advertisements saved.", list.retry);
      }}>Save Zonity list</button>
      {draft && <button type="button" className="button button--secondary" disabled={action.working} onClick={() => {
        setDraft(undefined);
        action.clearFeedback();
      }}>{stale ? "Use saved list" : "Discard list changes"}</button>}
    </div>
    <ActionFeedback {...action} temporarySuccess />
  </>;
}
