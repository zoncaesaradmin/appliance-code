import React, { useState } from "react";
import { Card, EmptyState, PageFrame } from "../../components";
import { client } from "../../lib/api";
import { navigate } from "../../lib/navigate";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import type {
  ProfileValidationResult
} from "../../types";
import { useApplianceProfiles } from "./useApplianceProfiles";

export function ProfilesPage(): React.JSX.Element {
  const { licensingRead, profilesRead, activate } = useApplianceProfiles();
  const licensing = licensingRead.data;
  const profiles = profilesRead.data || [];
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [validation, setValidation] = useState<ProfileValidationResult | null>(null);
  const [pendingActivate, setPendingActivate] = useState<string | null>(null);

  async function validateProfile(id: string) {
    setError("");
    setValidation(await client.validateApplianceProfile(id));
  }

  async function confirmActivate(id: string) {
    setError("");
    setMessage("");
    try {
      const result = await activate(id);
      setValidation(result.validation);
      setPendingActivate(null);
      setMessage(result.activation.message);

    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not activate profile.");
    }
  }

  const locked = licensing && !licensing.profileActivationAvailable;

  return (
    <PageFrame
      title="Profiles"
      eyebrow=""
      description="Profiles come from the active metadata bundle. Activate after licensing is resolved."
      pathname="/admin/profiles"
      onNavigate={navigate}
      tabs={[{ label: "Overview", path: "/admin/profiles" }]}
    >
      <ResourceState {...licensingRead} label="licensing status" />
      <ResourceState {...profilesRead} label="profiles" />
      {error ? <div className="message message--error">{error}</div> : null}
      {message ? <div className="message">{message}</div> : null}
      {locked ? (
        <Card title="Licensing required" subtitle="Profile activation is locked">
          <EmptyState message="Resolve licensing before activating appliance profiles." />
          <button className="button button--primary" onClick={() => navigate("/admin/licensing")}>
            Open Licensing
          </button>
        </Card>
      ) : (
        <>
          <Card title="Appliance profiles" subtitle="Catalog from the active metadata bundle">
            <div className="table-list">
              {profiles.map((profile) => (
                <div className="table-list__row" key={profile.id}>
                  <div>
                    <strong>
                      {profile.displayName} {profile.active ? "(active)" : ""}
                    </strong>
                    <span>
                      Built-in · {profile.capabilities.join(", ")}
                      {profile.metadataVersion ? ` · metadata ${profile.metadataVersion}` : ""}
                    </span>
                  </div>
                  <div className="button-row">
                    <button className="button button--ghost" onClick={() => void validateProfile(profile.id)}>
                      Validate
                    </button>
                    <button
                      className="button button--primary"
                      onClick={() => {
                        setPendingActivate(profile.id);
                        void validateProfile(profile.id);
                      }}
                    >
                      Activate
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </Card>
          <Card title="Validation / activation" subtitle="Grouped fail-closed checks">
            {validation ? (
              <div className="stack">
                <div className="detail-list">
                  <div>
                    <span>Profile</span>
                    <strong>{validation.profileId}</strong>
                  </div>
                  <div>
                    <span>Overall</span>
                    <strong>{validation.ok ? "OK" : "Failed"}</strong>
                  </div>
                </div>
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
                {pendingActivate ? (
                  <button
                    className="button button--primary"
                    disabled={!validation.ok}
                    onClick={() => void confirmActivate(pendingActivate)}
                  >
                    Confirm activate {pendingActivate}
                  </button>
                ) : null}
              </div>
            ) : (
              <EmptyState message="Validate a profile to review definition, bundle, and entitlement checks." />
            )}
          </Card>
        </>
      )}
    </PageFrame>
  );
}
