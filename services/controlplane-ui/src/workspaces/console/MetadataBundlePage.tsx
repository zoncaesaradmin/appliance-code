import React, { useState } from "react";
import { Card, EmptyState, PageFrame } from "../../components";
import { client } from "../../lib/api";
import { navigate } from "../../lib/navigate";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import type {
  MetadataBundleValidationResult
} from "../../types";
import { useMetadataBundle } from "./useMetadataBundle";

export function MetadataBundlePage(): React.JSX.Element {
  const { metadata, install, rollback: rollbackBundle } = useMetadataBundle();
  const status = metadata.data;
  const [validation, setValidation] = useState<MetadataBundleValidationResult | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);


  async function validateSelected() {
    if (!file) {
      return;
    }
    setError("");
    setMessage("");
    setSubmitting(true);
    try {
      setValidation(await client.validateMetadataBundle(file));
      setMessage("Metadata bundle validated.");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Validation failed.");
    } finally {
      setSubmitting(false);
    }
  }

  async function installSelected() {
    if (!file) {
      return;
    }
    setError("");
    setMessage("");
    setSubmitting(true);
    try {
      const result = await install(file);
      setValidation(result.validation);
      setMessage(`Installed metadata ${result.status.activeMetadataVersion}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Install failed.");
    } finally {
      setSubmitting(false);
    }
  }

  async function rollback() {
    setError("");
    setMessage("");
    setSubmitting(true);
    try {
      const next = await rollbackBundle();
      setMessage(`Rolled back to metadata ${next.activeMetadataVersion}.`);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Rollback failed.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <PageFrame
      title="Metadata"
      eyebrow=""
      description="Install or roll back the signed appliance metadata bundle that defines profiles and capabilities."
      pathname="/admin/metadata-bundle"
      onNavigate={navigate}
      tabs={[{ label: "Overview", path: "/admin/metadata-bundle" }]}
    >
      <ResourceState {...metadata} label="metadata" />
      {error ? <div className="message message--error">{error}</div> : null}
      {message ? <div className="message">{message}</div> : null}
      <Card title="Active metadata" subtitle="Installed metadata-bundle revisions">
        {status ? (
          <div className="detail-list">
            <div>
              <span>Software</span>
              <strong>{status.softwareVersion}</strong>
            </div>
            <div>
              <span>Active metadata</span>
              <strong>{status.activeMetadataVersion}</strong>
            </div>
            <div>
              <span>Previous metadata</span>
              <strong>{status.previousMetadataVersion || "None"}</strong>
            </div>
            <div>
              <span>Digest</span>
              <strong>{status.activeDigest || "—"}</strong>
            </div>
          </div>
        ) : (
          <EmptyState message="Loading metadata bundle status..." />
        )}
        <button
          className="button button--ghost"
          style={{ marginTop: "1rem" }}
          disabled={submitting || !status?.canRollback}
          onClick={() => void rollback()}
        >
          Roll back to previous
        </button>
      </Card>
      <Card title="Install metadata bundle" subtitle="Upload a signed .tar.zst archive">
        <label className="field">
          <span>Metadata archive</span>
          <input
            type="file"
            accept=".tar.zst,.zst"
            onChange={(event) => setFile(event.target.files?.[0] || null)}
          />
        </label>
        <div className="button-row">
          <button className="button button--ghost" disabled={!file || submitting} onClick={() => void validateSelected()}>
            Validate
          </button>
          <button className="button button--primary" disabled={!file || submitting} onClick={() => void installSelected()}>
            Install
          </button>
        </div>
        {validation ? (
          <div className="stack" style={{ marginTop: "1rem" }}>
            <strong>{validation.ok ? "Validation OK" : "Validation failed"}</strong>
            {validation.groups.map((group) => (
              <div key={group.name} className="status-box">
                <strong>
                  {group.name}: {group.ok ? "ok" : "failed"}
                </strong>
                <span>{group.message}</span>
                {(group.errors || []).map((item) => (
                  <span key={item}>{item}</span>
                ))}
              </div>
            ))}
          </div>
        ) : null}
      </Card>
    </PageFrame>
  );
}
