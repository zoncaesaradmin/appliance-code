import React, { FormEvent, useEffect, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import type { RegistryDescriptor } from "../types";
import { useResource, useAction } from "../platform/useResource";
import { ResourceState, ActionFeedback } from "../platform/components/AsyncFeedback";

export function ArtifactsPage(props: { pathname: string }): React.JSX.Element {
  const isGrants = props.pathname === "/manage/artifacts/grants";
  const repositoriesRead = useResource((signal) => isGrants ? Promise.resolve([]) : client.listRepositories(signal), { key: ["console", "registry", "repositories", !isGrants] });
  const repositories = repositoriesRead.data || [];
  const [selectedRepository, setSelectedRepository] = useState("");
  const tagsRead = useResource((signal) => selectedRepository && !isGrants ? client.listRepositoryTags(selectedRepository, signal) : Promise.resolve([]), { key: ["console", "registry", "tags", isGrants ? "" : selectedRepository] });
  const tags = tagsRead.data || [];
  const [digest, setDigest] = useState("");
  const [referrers, setReferrers] = useState<RegistryDescriptor[]>([]);
  const grantsRead = useResource((signal) => isGrants ? client.listRegistryGrants(signal) : Promise.resolve([]), { key: ["console", "registry", "grants", isGrants] });
  const grants = grantsRead.data || [];
  const action = useAction();
  const [subjectType, setSubjectType] = useState("operator");
  const [subjectId, setSubjectID] = useState("admin");
  const [pathPrefix, setPathPrefix] = useState("appliance/");
  const [actions, setActions] = useState({ pull: true, push: false });

  useEffect(() => {
    if (!selectedRepository && repositories.length) setSelectedRepository(repositories[0]);
  }, [repositoriesRead.data, selectedRepository]);

  async function loadReferrers() {
    setReferrers(await client.listRepositoryReferrers(selectedRepository, digest));
  }

  async function createGrant(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    await action.run(() => client.createRegistryGrant({
      subjectType,
      subjectId,
      pathPrefix,
      actions: Object.entries(actions)
        .filter((entry) => entry[1])
        .map((entry) => entry[0])
    }), (saved) => grantsRead.update((current) => [...current, saved]), "Registry grant created.", grantsRead.retry);
  }

  async function deleteGrant(id: string) {
    await action.run(() => client.deleteRegistryGrant(id), () => grantsRead.update((current) => current.filter((item) => item.id !== id)), "Registry grant deleted.", grantsRead.retry);
  }

  return (
    <PageFrame
      title="Artifacts"
      eyebrow=""
      description="Registry catalog visibility, grants, and client access credentials."
      pathname={props.pathname}
      onNavigate={navigate}
      tabs={[
        { label: "Catalog", path: "/manage/artifacts" },
        { label: "Grants", path: "/manage/artifacts/grants" }
      ]}
    >
      <div className="stack">
        <ActionFeedback {...action} />
        <Card
          title="Client API tokens"
          subtitle="Registry login uses your username plus an API token from Account → API Keys"
        >
          <p className="m-0 text-sm leading-6 text-slate-600">
            Create or revoke artifact-server API tokens under Account → API Keys (operator menu → Manage API keys).
            Grants below only authorize repository path prefixes after that token authenticates.
          </p>
          <div className="button-row mt-3">
            <button className="button button--primary" type="button" onClick={() => navigate("/account/api-keys")}>
              Manage API keys
            </button>
          </div>
        </Card>
        {props.pathname === "/manage/artifacts/grants" ? (
          <div className="grid-two">
            <Card title="Create registry grant" subtitle="Operator or role-scoped grant creation">
              <form className="stack-form" onSubmit={createGrant}>
                <label className="field">
                  <span>Subject type</span>
                  <select value={subjectType} onChange={(event) => setSubjectType(event.target.value)}>
                    <option value="operator">Operator</option>
                    <option value="role">Role</option>
                  </select>
                </label>
                <label className="field">
                  <span>Subject ID</span>
                  <input value={subjectId} onChange={(event) => setSubjectID(event.target.value)} />
                </label>
                <label className="field">
                  <span>Path prefix</span>
                  <input value={pathPrefix} onChange={(event) => setPathPrefix(event.target.value)} />
                </label>
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={actions.pull}
                    onChange={(event) => setActions((current) => ({ ...current, pull: event.target.checked }))}
                  />
                  <span>Pull</span>
                </label>
                <label className="checkbox-row">
                  <input
                    type="checkbox"
                    checked={actions.push}
                    onChange={(event) => setActions((current) => ({ ...current, push: event.target.checked }))}
                  />
                  <span>Push</span>
                </label>
                <button className="button button--primary" type="submit" disabled={action.working}>
                  Create grant
                </button>
              </form>
            </Card>
            <Card title="Current grants" subtitle="Existing registry grant entries">
              <ResourceState {...grantsRead} label="registry grants" />
              {grants.length === 0 ? (
                <EmptyState message="No registry grants yet." />
              ) : (
                <div className="table-list">
                  {grants.map((grant) => (
                    <div className="table-list__row" key={grant.id}>
                      <div>
                        <strong>
                          {grant.subjectType}:{grant.subjectId}
                        </strong>
                        <span>
                          {grant.pathPrefix} · {grant.actions.join(", ")}
                        </span>
                      </div>
                      <button className="button button--ghost" disabled={action.working} onClick={() => void deleteGrant(grant.id)}>
                        Delete
                      </button>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          </div>
        ) : (
          <div className="grid-two">
            <Card title="Repository catalog" subtitle="Browse available repositories and tags">
              <ResourceState {...repositoriesRead} label="repositories" />
              <ResourceState {...tagsRead} label="repository tags" />
              <label className="field">
                <span>Repository</span>
                <select
                  value={selectedRepository}
                  onChange={(event) => setSelectedRepository(event.target.value)}
                >
                  {repositories.map((repository) => (
                    <option key={repository} value={repository}>
                      {repository}
                    </option>
                  ))}
                </select>
              </label>
              <div className="badge-row">
                {tags.map((tag) => (
                  <span className="pill" key={tag}>
                    {tag}
                  </span>
                ))}
              </div>
            </Card>
            <Card title="Artifact referrers" subtitle="Digest-based referrer lookup">
              <label className="field">
                <span>Digest</span>
                <input value={digest} onChange={(event) => setDigest(event.target.value)} />
              </label>
              <button className="button button--primary" onClick={() => void loadReferrers()}>
                Load referrers
              </button>
              <div className="table-list">
                {referrers.map((referrer) => (
                  <div className="table-list__row" key={referrer.digest}>
                    <div>
                      <strong>{referrer.artifactType || referrer.mediaType}</strong>
                      <span>{referrer.digest}</span>
                    </div>
                    <span>{referrer.size} bytes</span>
                  </div>
                ))}
              </div>
            </Card>
          </div>
        )}
      </div>
    </PageFrame>
  );
}
