import React, { FormEvent, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { navigate } from "../lib/navigate";
import type { APIToken, CreateTokenResponse, Session } from "../types";
import { useResource } from "../platform/useResource";
import { ResourceState } from "../platform/components/AsyncFeedback";
import { WorkspaceNavigation } from "../platform/components/WorkspaceNavigation";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";

const accountSections = [
  { label: "Profile", path: "/account/profile" },
  { label: "Session", path: "/account/session" },
  { label: "Password", path: "/account/password" },
  { label: "API Keys", path: "/account/api-keys" }
];

function activeTokens(tokens: APIToken[]): APIToken[] {
  return tokens.filter((token) => !token.revokedAt);
}

export function AccountPage(props: {
  pathname: string;
  session: Session;
  onSignedOut: () => void;
  operatorWorkspace?: boolean;
}): React.JSX.Element {
  const tokenRead = useResource((signal) => props.pathname === "/account/api-keys" ? client.listTokens(signal) : Promise.resolve([]), { key: ["console", "tokens", props.pathname === "/account/api-keys"] });
  const tokens = activeTokens(tokenRead.data || []);
  const [tokenName, setTokenName] = useState("");
  const [createdToken, setCreatedToken] = useState<CreateTokenResponse | null>(null);
  const [message, setMessage] = useState("");
  const [messageTone, setMessageTone] = useState<"ok" | "error">("ok");
  const [creating, setCreating] = useState(false);
  const [revokingID, setRevokingID] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [passwordMessage, setPasswordMessage] = useState("");
  const [passwordError, setPasswordError] = useState("");
  const [passwordSubmitting, setPasswordSubmitting] = useState(false);
  const [caDownloading, setCaDownloading] = useState(false);
  const [caMessage, setCaMessage] = useState("");
  const [caMessageTone, setCaMessageTone] = useState<"ok" | "error">("ok");

  async function createToken(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const name = tokenName.trim();
    if (!name) {
      setMessageTone("error");
      setMessage("Token name is required.");
      return;
    }
    setMessage("");
    setCopied(false);
    setCreating(true);
    try {
      // Omit scopes so the token inherits this operator's full permissions.
      // Artifact-only scopes break seed-build-deps: OCI needs artifacts.*,
      // while /api/v1/files uploads need files.write.
      const response = await client.createToken({
        name,
        lifetimeSeconds: 90 * 24 * 60 * 60
      });
      setCreatedToken(response);
      setTokenName("");
      await tokenRead.reconcile();
      setMessageTone("ok");
      setMessage("API token created. Copy the secret now; it is only shown once.");
    } catch (error) {
      setMessageTone("error");
      setMessage(error instanceof Error ? error.message : "Could not create the API token.");
    } finally {
      setCreating(false);
    }
  }

  async function revokeToken(id: string) {
    setMessage("");
    setRevokingID(id);
    try {
      await client.deleteToken(id);
      if (createdToken?.id === id) {
        setCreatedToken(null);
        setCopied(false);
      }
      tokenRead.update((current) => current.filter((item) => item.id !== id));
      setMessageTone("ok");
      setMessage("API token revoked.");
    } catch (error) {
      setMessageTone("error");
      setMessage(error instanceof Error ? error.message : "Could not revoke the API token.");
    } finally {
      setRevokingID(null);
    }
  }

  async function copySecret() {
    if (!createdToken?.token) {
      return;
    }
    try {
      await navigator.clipboard.writeText(createdToken.token);
      setCopied(true);
    } catch {
      setMessageTone("error");
      setMessage("Could not copy the secret. Select and copy it manually.");
    }
  }

  async function downloadApplianceCA() {
    setCaMessage("");
    setCaDownloading(true);
    try {
      const blob = await client.downloadApplianceCA();
      const url = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = "appliance-ca.pem";
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(url);
      setCaMessageTone("ok");
      setCaMessage("Downloaded appliance-ca.pem. Point CLI tools at this file (for example CODEX_CA_CERTIFICATE or SSL_CERT_FILE).");
    } catch (error) {
      setCaMessageTone("error");
      setCaMessage(error instanceof Error ? error.message : "Could not download the appliance CA certificate.");
    } finally {
      setCaDownloading(false);
    }
  }

  async function changePassword(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPasswordError("");
    setPasswordMessage("");
    if (newPassword !== confirmPassword) {
      setPasswordError("New password and confirmation do not match.");
      return;
    }
    setPasswordSubmitting(true);
    try {
      await client.changePassword(currentPassword, newPassword);
      setPasswordMessage("Password changed. Sign in again with your new password.");
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      props.onSignedOut();
    } catch (error) {
      setPasswordError(error instanceof Error ? error.message : "Could not change the password.");
    } finally {
      setPasswordSubmitting(false);
    }
  }

  const headingLevel = props.operatorWorkspace ? 2 : 3;
  const content = (
    <>
      {props.pathname === "/account/api-keys" ? (
        <div className="stack">
          <ResourceState {...tokenRead} label="API tokens" />
          <Card
            headingLevel={headingLevel}
            title="Appliance CA certificate"
            subtitle="Download the private CA so CLI clients can trust HTTPS to this appliance"
          >
            <p className="m-0 text-sm leading-6 text-slate-600">
              Browsers can click through an untrusted certificate warning. CLI tools such as Codex, curl,
              and Podman need this CA file instead. Use it with <code>CODEX_CA_CERTIFICATE</code>,{" "}
              <code>SSL_CERT_FILE</code>, or your client&apos;s CA bundle setting. Prefer a hostname from
              the certificate (not a bare IP) when configuring the base URL.
            </p>
            <div className="button-row mt-3">
              <button
                className="button button--primary"
                type="button"
                disabled={caDownloading}
                onClick={() => void downloadApplianceCA()}
              >
                {caDownloading ? "Downloading..." : "Download CA certificate"}
              </button>
            </div>
            {caMessage ? (
              <div className={caMessageTone === "error" ? "message message--error" : "message"}>{caMessage}</div>
            ) : null}
          </Card>
          <div className="grid-two">
            <Card headingLevel={headingLevel} title="Create API token" subtitle="Shown once at creation; 90-day lifetime; inherits your permissions">
              <form className="stack-form" onSubmit={(event) => void createToken(event)}>
                <label className="field">
                  <span>Token name</span>
                  <input
                    value={tokenName}
                    onChange={(event) => setTokenName(event.target.value)}
                    placeholder="e.g. build-host-seed"
                    required
                    autoComplete="off"
                  />
                </label>
                <p className="m-0 text-sm leading-6 text-slate-600">
                  Use this token as <code>DEV_REGISTRY_TOKEN</code> for registry login and file API uploads
                  (<code>make seed-build-deps</code>, publish). It covers both OCI (<code>/v2</code>) and files
                  (<code>/api/v1/files</code>).
                </p>
                <button
                  className="button button--primary"
                  type="submit"
                  disabled={creating || !tokenName.trim()}
                >
                  {creating ? "Creating..." : "Create token"}
                </button>
              </form>
              {message ? (
                <div className={messageTone === "error" ? "message message--error" : "message"}>{message}</div>
              ) : null}
              {createdToken ? (
                <div className="secret-panel">
                  <strong>New secret</strong>
                  <code>{createdToken.token}</code>
                  <div className="button-row">
                    <button className="button button--primary" type="button" onClick={() => void copySecret()}>
                      {copied ? "Copied" : "Copy secret"}
                    </button>
                  </div>
                </div>
              ) : null}
            </Card>
            <Card headingLevel={headingLevel} title="Current API tokens" subtitle="Active tokens for this account">
              {tokens.length === 0 ? (
                <EmptyState message="No active API tokens yet. Create one to access the artifact server from a client." />
              ) : (
                <div className="table-list">
                  {tokens.map((token) => (
                    <div className="table-list__row" key={token.id}>
                      <div>
                        <strong>{token.name}</strong>
                        <span>Expires {formatTimestamp(token.expiresAt)}</span>
                      </div>
                      <button
                        className="button button--ghost"
                        type="button"
                        disabled={revokingID === token.id}
                        onClick={() => void revokeToken(token.id)}
                      >
                        {revokingID === token.id ? "Revoking..." : "Revoke"}
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
          <Card
            headingLevel={headingLevel}
            title="Artifact server access"
            subtitle="Use these API tokens as the password when logging registry clients into the appliance artifact server"
          >
            <p className="m-0 text-sm leading-6 text-slate-600">
              Clients such as Podman, Skopeo, Helm, and ORAS authenticate with your appliance username and an
              API token (never your interactive password). Registry path permissions still come from Artifacts →
              Grants.
            </p>
            <div className="button-row mt-3">
              <button className="button button--ghost" type="button" onClick={() => navigate("/manage/artifacts/grants")}>
                Open registry grants
              </button>
            </div>
          </Card>
        </div>
      ) : props.pathname === "/account/password" ? (
        <Card headingLevel={headingLevel} className={props.operatorWorkspace ? "workspace-form-width" : undefined}
          title="Change password" subtitle="Update your local appliance password">
          <form className="stack-form" onSubmit={(event) => void changePassword(event)}>
            <label className="field">
              <span>Current password</span>
              <input
                type="password"
                name="currentPassword"
                autoComplete="current-password"
                value={currentPassword}
                onChange={(event) => setCurrentPassword(event.target.value)}
                required
              />
            </label>
            <label className="field">
              <span>New password</span>
              <input
                type="password"
                name="newPassword"
                autoComplete="new-password"
                value={newPassword}
                onChange={(event) => setNewPassword(event.target.value)}
                required
              />
            </label>
            <label className="field">
              <span>Confirm new password</span>
              <input
                type="password"
                name="confirmPassword"
                autoComplete="new-password"
                value={confirmPassword}
                onChange={(event) => setConfirmPassword(event.target.value)}
                required
              />
            </label>
            {passwordError ? <div className="message message--error">{passwordError}</div> : null}
            {passwordMessage ? <div className="message">{passwordMessage}</div> : null}
            <button className="button button--primary" type="submit" disabled={passwordSubmitting}>
              {passwordSubmitting ? "Updating..." : "Update password"}
            </button>
          </form>
        </Card>
      ) : props.pathname === "/account/session" ? (
        <Card headingLevel={headingLevel} title="Session information" subtitle="Details for the current interactive sign-in">
          <div className="detail-list">
            <div>
              <span>Username</span>
              <strong>{props.session.username}</strong>
            </div>
            <div>
              <span>Auth method</span>
              <strong>{props.session.authMethod}</strong>
            </div>
            <div>
              <span>Domain</span>
              <strong>{props.session.domain}</strong>
            </div>
          </div>
        </Card>
      ) : (
        <div className="grid-two">
          <Card headingLevel={headingLevel} title="Profile" subtitle="Your operator account identity">
            <div className="detail-list">
              <div>
                <span>Display name</span>
                <strong>{props.session.displayName || props.session.username}</strong>
              </div>
              <div>
                <span>Username</span>
                <strong>{props.session.username}</strong>
              </div>
              <div>
                <span>Operator ID</span>
                <strong>{props.session.operatorUserId}</strong>
              </div>
              <div>
                <span>Domain</span>
                <strong>{props.session.domain}</strong>
              </div>
            </div>
          </Card>
          <Card headingLevel={headingLevel} title="Permissions" subtitle="Resolved control-plane permissions">
            <div className="badge-row">
              {props.session.permissions.map((permission) => (
                <span className="pill" key={permission}>
                  {permission}
                </span>
              ))}
            </div>
          </Card>
        </div>
      )}
    </>
  );

  if (props.operatorWorkspace) return <section className="workspace-page">
    <WorkspacePageHeading title={props.session.username} eyebrow="Account" />
    <WorkspaceNavigation label="Account sections" placement="inline" pathname={props.pathname} destinations={accountSections} />
    {content}
  </section>;

  return <PageFrame title={props.session.username} eyebrow="Account" pathname={props.pathname}
    onNavigate={navigate} tabs={accountSections}>{content}</PageFrame>;
}
