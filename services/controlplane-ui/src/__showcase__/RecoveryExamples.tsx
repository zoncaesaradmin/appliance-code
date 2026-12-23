import { useRef, useState } from "react";
import { ActionFeedback, FeedbackMessage, ResourceState } from "../platform/components/AsyncFeedback";
import { StatusBadge } from "../platform/components/StatusBadge";
import { ToggleSwitch } from "../platform/components/ToggleSwitch";

export function RecoveryExamples() {
  return <>
    <section className="showcase-section" aria-labelledby="showcase-reads">
      <h2 id="showcase-reads">Read recovery</h2>
      <div className="showcase-grid">
        <section className="workspace-resource" aria-labelledby="showcase-loading">
          <h3 id="showcase-loading">Initial load</h3>
          <ResourceState loading label="services" retry={() => undefined} />
        </section>
        <section className="workspace-resource" aria-labelledby="showcase-empty">
          <h3 id="showcase-empty">Confirmed empty</h3>
          <FeedbackMessage tone="empty">No work orders yet.</FeedbackMessage>
        </section>
        <ReadRetry id="showcase-read-error" title="Failed read" label="work" error="The service is temporarily unavailable." />
        <ReadRetry id="showcase-offline" title="Offline" label="services" error="You are offline. Reconnect to load the latest state." />
      </div>
    </section>
    <section className="showcase-section" aria-labelledby="showcase-writes">
      <h2 id="showcase-writes">Write recovery</h2>
      <div className="showcase-grid">
        <DraftRecovery />
        <VersionConflict />
        <ConfirmedSave />
        <section className="workspace-resource" aria-labelledby="showcase-read-only">
          <h3 id="showcase-read-only">Read-only access</h3>
          <p>You can see which items are available. An administrator can change availability.</p>
          <StatusBadge status="active" label="Enabled" />
        </section>
      </div>
    </section>
  </>;
}

function ReadRetry({ id, title, label, error }: { id: string; title: string; label: string; error: string }) {
  const [recovered, setRecovered] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  return <section className="workspace-resource" aria-labelledby={id}>
    <h3 id={id} ref={heading} tabIndex={-1}>{title}</h3>
    {recovered ? <FeedbackMessage tone="success">Loaded {label}.</FeedbackMessage>
      : <ResourceState loading={false} label={label} error={error} retry={() => {
        setRecovered(true);
        heading.current?.focus();
      }} />}
  </section>;
}

function DraftRecovery() {
  const [outcome, setOutcome] = useState<"rejected" | "saved" | "editing">("rejected");
  const instructions = useRef<HTMLTextAreaElement>(null);
  return <section className="workspace-resource" aria-labelledby="showcase-rejected">
    <h3 id="showcase-rejected">Write rejected</h3>
    <form className="workspace-form" onSubmit={event => {
      event.preventDefault();
      setOutcome("saved");
      instructions.current?.focus();
    }}>
      <label className="workspace-field">Pickup instructions
        <textarea ref={instructions} className="workspace-input" rows={2} required defaultValue="Collect from the reception desk."
          onChange={() => { if (outcome === "saved") setOutcome("editing"); }} />
      </label>
      <ActionFeedback working={false} error={outcome === "rejected" ? "Could not save. Your draft is still here." : ""}
        message={outcome === "saved" ? "Instructions saved." : ""} />
      <div><button type="submit" className="button button--primary" disabled={outcome === "saved"}>Save instructions</button></div>
    </form>
  </section>;
}

function VersionConflict() {
  const [reviewed, setReviewed] = useState(false);
  const [draft, setDraft] = useState("Entrance B");
  const [saved, setSaved] = useState("Main reception");
  const field = useRef<HTMLInputElement>(null);
  return <section className="workspace-resource" aria-labelledby="showcase-conflict">
    <h3 id="showcase-conflict">Version conflict</h3>
    <p>Currently saved: <strong>{saved}</strong></p>
    <form className="workspace-form" onSubmit={event => {
      event.preventDefault();
      if (!reviewed || !draft.trim()) return;
      setSaved(draft.trim());
      field.current?.focus();
    }}>
      <label className="workspace-field">Draft pickup point
        <input ref={field} className="workspace-input" value={draft} onChange={event => setDraft(event.target.value)} required />
      </label>
      <ActionFeedback working={false} error={reviewed ? "" : "The pickup point changed. Review the saved value before saving your draft."}
        message={saved !== "Main reception" && saved === draft.trim() ? "Pickup point saved." : ""} />
      <div className="workspace-actions">
        {!reviewed && <button type="button" className="button button--secondary" onClick={() => {
          setReviewed(true);
          field.current?.focus();
        }}>Use latest version</button>}
        <button type="submit" className="button button--primary" disabled={!reviewed || !draft.trim() || saved === draft.trim()}>Save pickup point</button>
      </div>
    </form>
  </section>;
}

function ConfirmedSave() {
  const [refreshFailed, setRefreshFailed] = useState(true);
  const [enabled, setEnabled] = useState(true);
  const heading = useRef<HTMLHeadingElement>(null);
  return <section className="workspace-resource" aria-labelledby="showcase-confirmed">
    <h3 id="showcase-confirmed" ref={heading} tabIndex={-1}>Saved with a failed refresh</h3>
    <div className="workspace-resource__heading">
      <strong>Laundry pickup</strong>
      <ToggleSwitch name="Laundry pickup coverage" enabled={enabled} disabled={refreshFailed} onChange={() => setEnabled(value => !value)} />
    </div>
    <ActionFeedback working={false} error="" message="Coverage saved." />
    <ResourceState loading={false} data={enabled} label="coverage"
      error={refreshFailed ? "The service is temporarily unavailable." : ""} retry={() => {
        setRefreshFailed(false);
        heading.current?.focus();
      }} />
  </section>;
}
