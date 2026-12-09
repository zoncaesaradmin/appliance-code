import React, { useEffect, useRef, useState } from "react";
import { Card, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { SystemBackupOperation } from "../client";
import { useResource } from "../platform/useResource";
import { ResourceState } from "../platform/components/AsyncFeedback";
import { pollVisible } from "../platform/visiblePolling";
import { requestViewSync } from "../lib/viewSync";

const format = "configuration-archive.zon/v1";
type Manifest = { format: string; archiveId: string; createdAt: string; revisionId: string; schemaVersion: string; payloadDigest: string; keyId: string };
type Envelope = { manifest: Manifest; nonce: string; ciphertext: string };
const text = new TextEncoder();
const b64 = (bytes: Uint8Array) => btoa(String.fromCharCode(...bytes));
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
  const manifest: Manifest = { format, archiveId: `archive-${crypto.randomUUID().replaceAll("-", "")}`, createdAt: new Date().toISOString().replace(".000Z", "Z"), revisionId, schemaVersion, payloadDigest: `sha256:${hex(await hash(payloadBytes))}`, keyId: hex((await hash(material)).slice(0, 8)) };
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

export function BackupRestorePage(props: { pathname: string }): React.JSX.Element {
  const archive = useRef<HTMLInputElement>(null), importKey = useRef<HTMLInputElement>(null);
  const [working, setWorking] = useState(false), [error, setError] = useState(""), [message, setMessage] = useState(""), [recoverySetId, setRecoverySetId] = useState("");
  const [operation, setOperation] = useState<SystemBackupOperation>();
  const download = (data: BlobPart, name: string, type: string) => { const url = URL.createObjectURL(new Blob([data], { type })); const a = document.createElement("a"); a.href = url; a.download = name; a.click(); window.setTimeout(() => URL.revokeObjectURL(url), 0); };
  const exportConfig = async () => { try { setWorking(true); setError(""); const revision = await client.captureConfiguration(); if (!revision.payload || !revision.id) throw new Error("No exportable configuration was returned."); const material = crypto.getRandomValues(new Uint8Array(32)); const value = await seal(revision.payload, revision.id, revision.schemaVersion, material); download(material, `${value.manifest.archiveId}.key`, "application/octet-stream"); download(JSON.stringify(value), `${value.manifest.archiveId}.zonconfig`, "application/vnd.zon.configuration-archive+json"); setMessage("Configuration archive and key downloaded. Store the key separately; it is required for import."); } catch (e) { setError(e instanceof Error ? e.message : "Export failed."); } finally { setWorking(false); } };
  const takeSystemBackup = async () => { try { setWorking(true); setError(""); const revision = await client.captureConfiguration(); const material = crypto.getRandomValues(new Uint8Array(32)); const value = await seal(revision.payload, revision.id, revision.schemaVersion, material); download(material, `${value.manifest.archiveId}.key`, "application/octet-stream"); const op = await client.createSystemBackup(text.encode(JSON.stringify(value))); setOperation(op); setMessage(`System backup ${op.id} was accepted.`); } catch (e) { setError(e instanceof Error ? e.message : "System backup failed."); } finally { setWorking(false); } };
  const restoreSystemBackup = async () => { if (!recoverySetId.trim() || !window.confirm("Restore this system backup? PostgreSQL and blob data will be replaced.")) return; try { setWorking(true); setError(""); const op = await client.restoreSystemBackup(recoverySetId.trim()); setOperation(op); setMessage(`System restore ${op.id} was accepted. The appliance will restart affected services.`); } catch (e) { setError(e instanceof Error ? e.message : "System restore failed."); } finally { setWorking(false); } };
  const importConfig = async () => { const source = archive.current?.files?.[0], material = importKey.current?.files?.[0]; if (!source || !material) return setError("Choose both an archive and its key file."); if (!window.confirm("Replace the active desired configuration? Data is not restored.")) return; try { setWorking(true); setError(""); const revision = await client.importConfigurationPayload(await open(source, await key(material)), true); setMessage(`Configuration replacement completed as ${revision.id}. ${revision.applyMessage || "Configuration reconciled."}`); requestViewSync({ regions: ["shell.bootstrap"], resources: [["console"]] }); } catch (e) { setError(e instanceof Error ? e.message : "Import failed."); } finally { setWorking(false); } };
  return <PageFrame title="Backup & Restore" eyebrow="Administration" description="Configuration exports are portable encrypted files. System backups include PostgreSQL and blob-storage data." pathname={props.pathname} onNavigate={navigate} tabs={[{ label: "Backup & Restore", path: "/admin/backup-restore" }]}><div className="grid gap-5 xl:grid-cols-2"><Card title="Configuration export" subtitle="Downloads an encrypted archive and a new key file. Keep the key separately; it is never sent to the appliance."><button className="button button--primary mt-4" disabled={working} onClick={() => void exportConfig()}>Export configuration</button></Card><Card title="Configuration import" subtitle="Replace active desired configuration; application and pipeline data are not changed."><input ref={archive} type="file" accept=".zonconfig,application/json" /><input ref={importKey} className="mt-3" type="file" /><button className="button mt-4" disabled={working} onClick={() => void importConfig()}>Replace configuration</button></Card><Card title="Take system backup" subtitle="Creates a verified PostgreSQL, configuration, and blob-storage recovery set."><button className="button button--primary mt-4" disabled={working} onClick={() => void takeSystemBackup()}>Take system backup</button></Card><Card title="Restore existing backup" subtitle="Restoration replaces PostgreSQL and blob data; import the matching configuration archive after recovery."><input value={recoverySetId} onChange={e => setRecoverySetId(e.target.value)} placeholder="Recovery set ID" /><button className="button mt-4" disabled={working} onClick={() => void restoreSystemBackup()}>Restore system backup</button></Card></div>{operation && <BackupOperationCard key={operation.id} operation={operation} />}{error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}{message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}</PageFrame>;
}
