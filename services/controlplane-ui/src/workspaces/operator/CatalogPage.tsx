import React, { useState } from "react";
import { Card, EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import type { OperatorCatalogOffering } from "./api";
import { useOfferingCatalog } from "./useOfferingCatalog";

const groups = [
  { type: "external", label: "External provider" },
  { type: "internal", label: "Internal provider" }
] as const;

const rowKey = (item: OperatorCatalogOffering) => `${item.provider_type}:${item.slug}`;

type Draft = {
  baseline: OperatorCatalogOffering[];
  changes: Map<string, boolean>;
};

export function OperatorOfferingCatalogPage() {
  const { catalog, action, save } = useOfferingCatalog();
  const [draft, setDraft] = useState<Draft>();
  const savedRows = catalog.data;
  const entries = (draft?.baseline ?? savedRows)?.map((item) => ({
    ...item,
    enabled: draft?.changes.get(rowKey(item)) ?? item.enabled
  }));
  const savedByKey = new Map(savedRows?.map((item) => [rowKey(item), item]));
  const baselineChanged = !!draft && (
    draft.baseline.length !== savedByKey.size ||
    draft.baseline.some((item) => {
      const key = rowKey(item);
      const saved = savedByKey.get(key);
      return saved?.version !== item.version || (draft.changes.has(key) && !saved.authorized_actions.includes("set_availability"));
    })
  );
  const canSave = !!entries && !!draft && !catalog.error && !catalog.refreshing && !action.working && !baselineChanged;

  function toggle(item: OperatorCatalogOffering) {
    const key = rowKey(item);
    setDraft((current) => {
      const baseline = current?.baseline ?? savedRows;
      const original = baseline?.find((row) => rowKey(row) === key);
      if (!baseline || !original) return current;
      const changes = new Map(current?.changes);
      const enabled = !(changes.get(key) ?? original.enabled);
      if (enabled === original.enabled) changes.delete(key);
      else changes.set(key, enabled);
      return changes.size ? { baseline, changes } : undefined;
    });
  }

  function rebase() {
    if (!draft || !savedRows) return;
    const changes = new Map<string, boolean>();
    for (const item of savedRows) {
      const key = rowKey(item);
      const enabled = draft.changes.get(key);
      if (enabled !== undefined && enabled !== item.enabled && item.authorized_actions.includes("set_availability")) {
        changes.set(key, enabled);
      }
    }
    setDraft(changes.size ? { baseline: savedRows, changes } : undefined);
  }

  return <Card title="Platform offerings" subtitle="Set availability for each provider type. All changes are saved together.">
    <ResourceState {...catalog} label="offering catalog" />
    {baselineChanged && <div className="workspace-feedback workspace-feedback--error" role="alert">
      <p>The saved catalog changed. Review your edits against the latest eligible rows before saving.</p>
      <button className="button button--secondary" type="button" onClick={rebase}>Keep edits on latest catalog</button>
    </div>}
    {entries && (entries.length ? <>
      <div className="workspace-list">
        {groups.map(({ type, label }) => {
          const rows = entries.filter((item) => item.provider_type === type);
          return <section key={type} aria-label={label}>
            <h4>{label}</h4>
            {rows.length ? <ul className="workspace-list">
              {rows.map((item) => <li key={rowKey(item)} className="workspace-resource workspace-resource__heading">
                <div><strong>{item.name}</strong>{item.description && <p>{item.description}</p>}<p className="workspace-muted">{item.slug}</p></div>
                <ToggleSwitch name={`${item.name} for ${label.toLowerCase()}s`} enabled={item.enabled}
                  disabled={action.working || !savedByKey.get(rowKey(item))?.authorized_actions.includes("set_availability")}
                  onChange={() => toggle(item)} />
              </li>)}
            </ul> : <p className="workspace-muted">No eligible offerings.</p>}
          </section>;
        })}
      </div>
      <div className="workspace-save-bar">
        <p>{draft ? "Unsaved changes" : "Catalog is up to date"}</p>
        <button className="button button--primary" type="button" disabled={!canSave} onClick={() => {
          if (!canSave) return;
          void save(entries.map(({ slug, provider_type, enabled, version }) => ({ slug, provider_type, enabled, version })), () => setDraft(undefined));
        }}>Save service catalog</button>
      </div>
    </> : <EmptyState message="No platform offerings are available." />)}
    <ActionFeedback {...action} />
    {action.error && <button className="button button--secondary" type="button" onClick={() => void catalog.retry()}>Reload catalog</button>}
  </Card>;
}
