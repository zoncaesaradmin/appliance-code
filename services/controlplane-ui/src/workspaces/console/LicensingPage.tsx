import React, { FormEvent, useState } from "react";
import { Card, EmptyState, PageFrame } from "../../components";
import { formatTimestamp } from "../../lib/format";
import { navigate } from "../../lib/navigate";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useLicensing } from "./useLicensing";

export function LicensingPage(): React.JSX.Element {
  const { licensing, acceptBase: acceptBaseEntitlement, importLicense: saveLicense } = useLicensing();
  const status = licensing.data;
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [document, setDocument] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function acceptBase() {
    setSubmitting(true);
    setError("");
    setMessage("");
    try {
      await acceptBaseEntitlement();
      setMessage("Base/free entitlement accepted. Licensing is now resolved.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not accept base entitlement.");
    } finally {
      setSubmitting(false);
    }
  }

  async function importLicense(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSubmitting(true);
    setError("");
    setMessage("");
    try {
      await saveLicense(document);
      setDocument("");
      setMessage("Offline license imported successfully.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not import license.");
    } finally {
      setSubmitting(false);
    }
  }

  const licensingResolved = Boolean(status?.resolved);
  const acceptBaseDisabled = submitting || licensingResolved;
  const importDisabled = submitting || !document.trim();

  return (
    <PageFrame
      title="Licensing"
      eyebrow=""
      description="Resolve appliance licensing with an offline license or the base/free entitlement."
      pathname="/admin/licensing"
      onNavigate={navigate}
      tabs={[{ label: "Overview", path: "/admin/licensing" }]}
    >
      <ResourceState {...licensing} label="licensing status" />
      {error ? <div className="message message--error">{error}</div> : null}
      {message ? <div className="message">{message}</div> : null}
      <div className="grid-two">
        <Card title="Licensing status" subtitle="Current entitlement state">
          {status ? (
            <div className="detail-list">
              <div>
                <span>State</span>
                <strong>{status.state}</strong>
              </div>
              <div>
                <span>Resolved</span>
                <strong>{status.resolved ? "Yes" : "No"}</strong>
              </div>
              <div>
                <span>Profile activation</span>
                <strong>{status.profileActivationAvailable ? "Available" : "Locked"}</strong>
              </div>
              <div>
                <span>Accepted at</span>
                <strong>{formatTimestamp(status.acceptedAt)}</strong>
              </div>
            </div>
          ) : (
            <EmptyState message="Loading licensing status..." />
          )}
          <div className="badge-row" style={{ marginTop: "1rem" }}>
            {(status?.entitledCapabilities || []).map((capability) => (
              <span className="pill pill--navy" key={capability}>
                {capability}
              </span>
            ))}
          </div>
        </Card>
        <Card title="Accept base/free entitlement" subtitle="Continue without a fuller license">
          <p className="muted">
            Accepting base/free entitlement marks licensing as resolved and keeps advanced
            capabilities unavailable until a fuller offline license is imported.
          </p>
          {licensingResolved ? (
            <p className="muted">Base entitlement is already accepted (or a fuller license is active).</p>
          ) : null}
          <button
            className="button button--primary"
            disabled={acceptBaseDisabled}
            onClick={() => void acceptBase()}
          >
            {submitting ? "Working..." : licensingResolved ? "Base entitlement accepted" : "Accept base entitlement"}
          </button>
        </Card>
      </div>
      <Card title="Import offline license" subtitle="Paste a signed offline license document">
        <form className="stack-form" onSubmit={(event) => void importLicense(event)}>
          <label className="field">
            <span>License document (JSON)</span>
            <textarea
              rows={8}
              value={document}
              onChange={(event) => setDocument(event.target.value)}
              placeholder='{"version":1,"issuer":"zon","capabilities":["base"],"signature":"offline-dev"}'
              disabled={submitting}
            />
          </label>
          <button className="button button--primary" type="submit" disabled={importDisabled}>
            Import license
          </button>
        </form>
      </Card>
    </PageFrame>
  );
}
