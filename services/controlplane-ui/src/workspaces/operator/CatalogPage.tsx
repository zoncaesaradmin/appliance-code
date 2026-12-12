import React, { useState } from "react";
import { EmptyState } from "../../components";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { ToggleSwitch } from "../../platform/components/ToggleSwitch";
import { WorkspacePageHeading } from "../../platform/components/WorkspacePageHeading";
import type { OperatorCatalogOffering } from "./api";
import { useOfferingCatalog } from "./useOfferingCatalog";
import "./offerings.css";

const groups = [
  { type: "external", label: "External provider" },
  { type: "internal", label: "Internal provider" }
] as const;

const rowKey = (item: Pick<OperatorCatalogOffering, "provider_type" | "slug">) => `${item.provider_type}:${item.slug}`;

type Draft = {
  baseline: OperatorCatalogOffering[];
  changes: Map<string, boolean>;
};

export function OperatorOfferingCatalogPage() {
  const { catalog, action, save } = useOfferingCatalog();
  const [draft, setDraft] = useState<Draft>();
  const savedRows = catalog.data;
  const savedByKey = new Map(savedRows?.map((item) => [rowKey(item), item]));
  const baselineChanged = !!draft && (
    draft.baseline.length !== savedByKey.size ||
    draft.baseline.some((item) => {
      const key = rowKey(item);
      const saved = savedByKey.get(key);
      return !saved || saved.version !== item.version ||
        (draft.changes.has(key) && !saved.authorized_actions.includes("set_availability"));
    })
  );
  const displayRows = baselineChanged ? [
    ...(savedRows ?? []),
    ...draft.baseline.filter((item) => draft.changes.has(rowKey(item)) && !savedByKey.has(rowKey(item)))
  ] : savedRows;
  const unconfirmed = !!catalog.error || catalog.refreshing || action.working;
  const canSave = !!draft && !unconfirmed && !baselineChanged;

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
    action.clearFeedback();
  }

  return <section className="operator-workspace-page">
    <WorkspacePageHeading title="Platform offerings" description="Set availability by provider type. Changes take effect when you save the catalog." />
    <ResourceState {...catalog} label="offering catalog" />
    {!!displayRows?.length && groups.map(({ type, label }) => {
      const rows = displayRows.filter((item) => item.provider_type === type);
      return <section key={type} aria-label={label} className="operator-catalog-group">
        <h2>{label}</h2>
        {rows.length ? <ul className="workspace-list operator-workspace-list">
          {rows.map((item) => {
            const saved = savedByKey.get(rowKey(item));
            const pending = draft?.changes.get(rowKey(item));
            const editable = saved?.authorized_actions.includes("set_availability");
            return <li key={rowKey(item)} className="workspace-resource operator-catalog-row">
              <div>
                <strong>{item.name}</strong>
                {item.description && <p className="workspace-muted">{item.description}</p>}
                {saved && !editable && <p className="workspace-muted">Read only</p>}
                {pending !== undefined && <p className="operator-catalog-row__draft">
                  {saved ? `Saved as ${saved.enabled ? "enabled" : "disabled"} · ` : "Removed from the saved catalog · "}
                  {editable ? `Will ${pending ? "enable" : "disable"} on save` : "Edit cannot be applied"}
                </p>}
              </div>
              <ToggleSwitch name={`${item.name} for ${label.toLowerCase()}s`} enabled={pending ?? item.enabled}
                disabled={unconfirmed || baselineChanged || !editable} onChange={() => toggle(item)} />
            </li>;
          })}
        </ul> : <p className="workspace-muted">No offerings for this provider type.</p>}
      </section>;
    })}
    {displayRows && !displayRows.length && !catalog.error && !catalog.refreshing &&
      <EmptyState message="No platform offerings are available." />}
    {!!displayRows?.length && <div className="operator-catalog-save">
      {baselineChanged && <div className="operator-catalog-conflict">
        <p className="workspace-feedback workspace-feedback--error" role="alert">
          The saved catalog changed. Review the saved values above. You can keep edits you still have permission to make.
        </p>
        <button className="button button--secondary" type="button" disabled={unconfirmed} onClick={rebase}>Keep edits on latest catalog</button>
      </div>}
      <div className="workspace-save-bar">
        <p>{draft ? `${draft.changes.size} unsaved ${draft.changes.size === 1 ? "change" : "changes"}`
          : catalog.error ? "Catalog needs a refresh" : "Catalog is up to date"}</p>
        <div className="workspace-actions">
          {draft && <button className="button button--secondary" type="button" disabled={action.working} onClick={() => {
            setDraft(undefined);
            action.clearFeedback();
          }}>Discard edits</button>}
          <button className="button button--primary" type="button" disabled={!canSave} onClick={() => {
            if (!canSave) return;
            void save(draft.baseline.map(({ slug, provider_type, enabled, version }) => ({
              slug, provider_type, enabled: draft.changes.get(rowKey({ slug, provider_type })) ?? enabled, version
            })), () => setDraft(undefined));
          }}>Save service catalog</button>
        </div>
      </div>
      <ActionFeedback {...action} error={baselineChanged ? "" : action.error} />
      {action.error && !baselineChanged && !catalog.error && <button className="button button--secondary" type="button"
        disabled={unconfirmed} onClick={catalog.retry}>Reload catalog</button>}
    </div>}
  </section>;
}
