import React, { useEffect, useRef, useState } from "react";
import { Card, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { SystemBackupOperation } from "../client";
import { useResource } from "../platform/useResource";
import { ActionFeedback, ResourceState } from "../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../platform/components/WorkspaceDialog";
import { pollVisible } from "../platform/visiblePolling";
import { requestViewSync } from "../lib/viewSync";
import type { ConfigurationRestorePreview, ConfigurationRestoreSource } from "../workspaces/console/api/types";
import { consoleResources } from "../workspaces/console/resources";

const format = "configuration-archive.zon/v1";
type Manifest = { format: string; archiveId: string; createdAt: string; revisionId: string; schemaVersion: string; payloadDigest: string; keyId: string };
type Envelope = { manifest: Manifest; nonce: string; ciphertext: string };
const text = new TextEncoder();
const b64 = (bytes: Uint8Array) => {
  let binary = "";
  for (let offset = 0; offset < bytes.length; offset += 8192) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + 8192));
  }
  return btoa(binary);
};
const unb64 = (value: string) => Uint8Array.from(atob(value), c => c.charCodeAt(0));
const hex = (bytes: Uint8Array) => Array.from(bytes, b => b.toString(16).padStart(2, "0")).join("");
const buffer = (bytes: Uint8Array): ArrayBuffer => bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength) as ArrayBuffer;
const hash = async (bytes: Uint8Array) => new Uint8Array(await crypto.subtle.digest("SHA-256", buffer(bytes)));

async function key(file: File): Promise<Uint8Array> {
  const raw = new Uint8Array(await file.arrayBuffer());
  const parsed = raw.length === 32 ? raw : unb64(new TextDecoder().decode(raw).trim());
  if (parsed.length !== 32) throw new Error("Archive key must be 32 raw bytes or base64 for 32 bytes.");
  return parsed;
}
async function seal(payload: unknown, revisionId: string, schemaVersion: string, material: Uint8Array): Promise<Envelope> {
  const payloadBytes = text.encode(JSON.stringify(payload));
  const createdAt = new Date(Math.floor(Date.now() / 1000) * 1000).toISOString().replace(".000Z", "Z");
  const manifest: Manifest = { format, archiveId: `archive-${crypto.randomUUID().replaceAll("-", "")}`, createdAt, revisionId, schemaVersion, payloadDigest: `sha256:${hex(await hash(payloadBytes))}`, keyId: hex((await hash(material)).slice(0, 8)) };
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const cryptoKey = await crypto.subtle.importKey("raw", buffer(material), "AES-GCM", false, ["encrypt"]);
  const ciphertext = new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv: nonce, additionalData: text.encode(JSON.stringify(manifest)) }, cryptoKey, payloadBytes));
  return { manifest, nonce: b64(nonce), ciphertext: b64(ciphertext) };
}
async function open(file: File, material: Uint8Array): Promise<unknown> {
  const value = JSON.parse(await file.text()) as Envelope;
  if (!value?.manifest || value.manifest.format !== format) throw new Error("Unsupported configuration archive.");
  if (value.manifest.keyId !== hex((await hash(material)).slice(0, 8))) throw new Error("Selected key does not match the archive.");
  const cryptoKey = await crypto.subtle.importKey("raw", buffer(material), "AES-GCM", false, ["decrypt"]);
  const payload = new Uint8Array(await crypto.subtle.decrypt({ name: "AES-GCM", iv: unb64(value.nonce), additionalData: text.encode(JSON.stringify(value.manifest)) }, cryptoKey, unb64(value.ciphertext)));
  if (`sha256:${hex(await hash(payload))}` !== value.manifest.payloadDigest) throw new Error("Configuration archive digest does not match.");
  return JSON.parse(new TextDecoder().decode(payload));
}

export function BackupOperationCard({ operation }: { operation: SystemBackupOperation }) {
  const resource = useResource((signal) => client.getSystemBackup(operation.id, signal), { key: ["console", "backup-operation", operation.id], staleTime: 3000 });
  useEffect(() => { resource.setData(operation); }, [operation, resource.setData]);
  const current = resource.data || operation;
  useEffect(() => {
    if (current.status !== "running" || resource.error) return;
    return pollVisible(() => resource.revalidate(), 3000);
  }, [current.status, resource.error, resource.revalidate]);
  return <Card title="System backup operation" subtitle={current.id}>
    <p role="status">{current.status}{current.message ? `: ${current.message}` : ""}</p>
    <ResourceState {...resource} label="backup operation" />
  </Card>;
}

type RestoreReview = {
  source: ConfigurationRestoreSource;
  preview: ConfigurationRestorePreview;
  label: string;
  opener: HTMLButtonElement;
};

function download(data: BlobPart, name: string, type: string) {
  const url = URL.createObjectURL(new Blob([data], { type }));
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 0);
}

async function portableBackup(archiveId?: string) {
  const revision = await client.exportConfigurationBackup(archiveId);
  if (!revision.payload || !revision.id) throw new Error("No exportable configuration was returned.");
  const material = crypto.getRandomValues(new Uint8Array(32));
  const value = await seal(revision.payload, revision.id, revision.schemaVersion, material);
  download(b64(material), `${value.manifest.archiveId}.key`, "text/plain");
  return { archiveId: value.manifest.archiveId, data: JSON.stringify(value) };
}

function ConfigurationBackups() {
  const archive = useRef<HTMLInputElement>(null), importKey = useRef<HTMLInputElement>(null);
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [review, setReview] = useState<RestoreReview>();
  const backups = useResource(signal => client.listConfigurationBackups(signal), {
    key: ["console", "configuration-backups"],
  });

  async function run(action: () => Promise<void>) {
    setWorking(true);
    setError("");
    setMessage("");
    try {
      await action();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Configuration backup request failed.");
    } finally {
      setWorking(false);
    }
  }

  async function saveBackup() {
    const backup = await client.createConfigurationBackup();
    backups.setData({ ...backups.data, backups: [backup, ...(backups.data?.backups ?? []).filter(item => item.id !== backup.id)] });
    setMessage("Configuration backup saved.");
    await backups.reconcile();
  }

  async function exportBackup(archiveId?: string) {
    const { archiveId: exportedID, data } = await portableBackup(archiveId);
    download(data, `${exportedID}.zonconfig`, "application/vnd.zon.configuration-archive+json");
    setMessage("Configuration archive and key downloaded. Store the key separately.");
  }

  async function reviewRestore(source: ConfigurationRestoreSource, label: string, opener: HTMLButtonElement) {
    const preview = await client.previewConfigurationRestore(source);
    setReview({ source, preview, label, opener });
  }

  async function reviewPortableRestore(opener: HTMLButtonElement) {
    const file = archive.current?.files?.[0];
    const keyFile = importKey.current?.files?.[0];
    if (!file || !keyFile) throw new Error("Choose both an archive and its key file.");
    await reviewRestore({ payload: await open(file, await key(keyFile)) }, file.name, opener);
  }

  async function restoreConfiguration(selected: RestoreReview) {
    const result = await client.restoreConfigurationBackup(selected.source, selected.preview.confirmation);
    setReview(undefined);
    setMessage(`Configuration restored as revision ${result.revisionId}.`);
    requestViewSync({
      regions: ["shell.bootstrap"],
      resources: [consoleResources.profiles, consoleResources.dns],
    });
  }

  return <>
    <div className="min-w-0 xl:col-span-2">
      <Card headingLevel={2} className="max-sm:p-3" title="Configuration backups" subtitle="Save or restore appliance settings. Application data and Geo zones are preserved.">
        <div className="mt-4 flex flex-wrap gap-3">
          <button className="button button--primary" disabled={working} onClick={() => void run(saveBackup)}>Save configuration backup</button>
          <button className="button" disabled={working} onClick={() => void run(() => exportBackup())}>Download current settings</button>
        </div>
        <ResourceState {...backups} label="configuration backups"
          empty={backups.data?.backups.length === 0 && !backups.data.unavailable?.length ? "No configuration backups saved." : undefined} />
        {!!backups.data?.backups.length && <ul className="mt-3 divide-y">
          {backups.data.backups.map(backup => {
            const label = new Date(backup.archive.createdAt).toLocaleString();
            return <li key={backup.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
              <div className="min-w-0">
                <time dateTime={backup.archive.createdAt}>{label}</time>
                <p className="break-all text-sm">{backup.id}</p>
              </div>
              <div className="flex flex-wrap gap-2">
                <button className="button" disabled={working} aria-label={`Download portable backup for ${label} (${backup.id})`}
                  onClick={() => void run(() => exportBackup(backup.id))}>Download</button>
                <button className="button" disabled={working} aria-label={`Review restore for ${label} (${backup.id})`}
                  onClick={event => { const opener = event.currentTarget; void run(() => reviewRestore({ archiveId: backup.id }, label, opener)); }}>
                  Review restore
                </button>
              </div>
            </li>;
          })}
        </ul>}
        {!!backups.data?.unavailable?.length && <div className="mt-3">
          <p>These configuration backups could not be verified and are unavailable for restore.</p>
          <ul className="text-sm">
            {backups.data.unavailable.map(id => <li className="break-all" key={id}>{id}</li>)}
          </ul>
        </div>}
        {!review && <ActionFeedback working={working} workingLabel="Working on configuration…" message={message} error={error} />}
      </Card>
    </div>
    <div className="min-w-0 xl:col-span-2">
      <Card headingLevel={2} className="max-sm:p-3" title="Restore a portable backup" subtitle="Use a configuration archive and the key downloaded with it.">
        <div className="mt-4 flex flex-wrap items-end gap-4">
          <label className="min-w-0 max-w-full space-y-2"><span className="block">Configuration archive</span><input className="block max-w-full" ref={archive} type="file" accept=".zonconfig,application/json" /></label>
          <label className="min-w-0 max-w-full space-y-2"><span className="block">Archive key</span><input className="block max-w-full" ref={importKey} type="file" /></label>
          <button className="button" disabled={working}
            onClick={event => { const opener = event.currentTarget; void run(() => reviewPortableRestore(opener)); }}>Review portable restore</button>
        </div>
      </Card>
    </div>
    {review && <WorkspaceDialog title="Restore configuration" subtitle={review.label}
      description="This replaces saved appliance settings. Application data and Geo zones are preserved."
      opener={review.opener} busy={working} onDismiss={() => setReview(undefined)}
      actions={<>
        <button className="button" disabled={working} onClick={() => setReview(undefined)}>Cancel</button>
        <button className="button button--primary" aria-disabled={working || undefined} onClick={() => {
          if (working) return;
          void run(error ? () => reviewRestore(review.source, review.label, review.opener) : () => restoreConfiguration(review));
        }}>{error ? "Review again" : "Restore configuration"}</button>
      </>}>
      <dl className="grid gap-2">
        <div><dt>Custom profiles</dt><dd>{review.preview.current.customProfiles} → {review.preview.incoming.customProfiles}</dd></div>
        <div><dt>Desired profile</dt><dd>{review.preview.current.desiredProfileId || "Default"} → {review.preview.incoming.desiredProfileId || "Default"}</dd></div>
        <div><dt>Administrator DNS records</dt><dd>{review.preview.current.dnsRecords} → {review.preview.incoming.dnsRecords}</dd></div>
        {review.preview.incoming.metadataVersion && <div><dt>Required metadata</dt><dd>{review.preview.incoming.metadataVersion}</dd></div>}
      </dl>
      {review.preview.current.desiredProfileId !== review.preview.incoming.desiredProfileId &&
        <p>Profile changes take effect after the appliance restarts.</p>}
      <ActionFeedback working={working} workingLabel="Applying configuration…" error={error} />
    </WorkspaceDialog>}
  </>;
}

export function BackupRestorePage(props: { pathname: string }): React.JSX.Element {
  const [working, setWorking] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState(""), [recoverySetId, setRecoverySetId] = useState("");
  const [operation, setOperation] = useState<SystemBackupOperation>();
  const takeSystemBackup = async () => {
    try {
      setWorking(true);
      setError("");
      const { data } = await portableBackup();
      const op = await client.createSystemBackup(b64(text.encode(data)));
      setOperation(op);
      setMessage(`System backup ${op.id} was accepted.`);
    } catch (e) {
      setError(e instanceof Error ? e.message : "System backup failed.");
    } finally {
      setWorking(false);
    }
  };
  const restoreSystemBackup = async () => { if (!recoverySetId.trim() || !window.confirm("Restore this system backup? PostgreSQL and blob data will be replaced.")) return; try { setWorking(true); setError(""); const op = await client.restoreSystemBackup(recoverySetId.trim()); setOperation(op); setMessage(`System restore ${op.id} was accepted. The appliance will restart affected services.`); } catch (e) { setError(e instanceof Error ? e.message : "System restore failed."); } finally { setWorking(false); } };
  return <PageFrame title="Backup & Restore" eyebrow="Administration" description="Restore appliance configuration or recover a system backup." className="max-sm:p-3" pathname={props.pathname} onNavigate={navigate} tabs={[{ label: "Backup & Restore", path: "/admin/backup-restore" }]}>
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
      <ConfigurationBackups />
      <Card headingLevel={2} className="max-sm:p-3" title="Take system backup" subtitle="Creates a verified PostgreSQL, configuration, and blob-storage recovery set."><button className="button button--primary mt-4" disabled={working} onClick={() => void takeSystemBackup()}>Take system backup</button></Card>
      <Card headingLevel={2} className="max-sm:p-3" title="Restore existing backup" subtitle="Restores PostgreSQL data, saved database settings, and blob data from the recovery set."><input className="max-w-full" aria-label="Recovery set ID" value={recoverySetId} onChange={e => setRecoverySetId(e.target.value)} placeholder="Recovery set ID" /><button className="button mt-4" disabled={working} onClick={() => void restoreSystemBackup()}>Restore system backup</button></Card>
    </div>
    {operation && <BackupOperationCard key={operation.id} operation={operation} />}
    <ActionFeedback error={error} message={message} />
  </PageFrame>;
}
