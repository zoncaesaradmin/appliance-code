import React, { useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import { ActionFeedback, ResourceState } from "../platform/components/AsyncFeedback";
import { StatusBadge } from "../platform/components/StatusBadge";
import { useAction, useResource } from "../platform/useResource";
import { operatorResources } from "../workspaces/operator/resources";

const loadUsers = (signal: AbortSignal) => client.listOperatorUsers(signal);

export function OperatorUsersPage(props: { pathname: string }): React.JSX.Element {
  return props.pathname === "/operator/users" ? <OperatorUsersContent pathname={props.pathname} /> : <p role="alert">Operator page not found.</p>;
}

function OperatorUsersContent(props: { pathname: string }) {
  const users = useResource(loadUsers, { key: operatorResources.users });
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const action = useAction();
  return <PageFrame title="Operator users" eyebrow="OPERATOR ADMINISTRATION" description="Manage users who can operate this appliance. All users belong to this operator account." pathname={props.pathname} onNavigate={() => undefined} tabs={[]}>
    <ActionFeedback {...action} />
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <Card title="Create operator user" subtitle="Username and password are required. The new user receives the operator-member role.">
        <form className="workspace-form" onSubmit={(event) => {
          event.preventDefault();
          void action.run(() => client.createOperatorUser({ username: username.trim(), password }), () => { setUsername(""); setPassword(""); return users.reconcile(); }, "Operator user created.", users.retry);
        }}>
          <label className="workspace-field">Username<input className="workspace-input" value={username} onChange={(event) => setUsername(event.target.value)} required autoComplete="username" /></label>
          <label className="workspace-field">Temporary password<input className="workspace-input" type="password" value={password} onChange={(event) => setPassword(event.target.value)} required autoComplete="new-password" /></label>
          <button className="button button--primary" type="submit" disabled={action.working}>{action.working ? "Creating…" : "Create operator user"}</button>
        </form>
      </Card>
      <Card title="Operator users" subtitle="These users can access operator workflows according to their roles.">
        <ResourceState {...users} label="operator users" />
        {users.data && (users.data.length ? <ul className="workspace-list">{users.data.map((user) => <li key={user.id} className="workspace-resource workspace-resource__heading"><strong>{user.username}</strong><StatusBadge status={user.state} /></li>)}</ul> : <EmptyState message="No operator users yet." />)}
      </Card>
    </div>
  </PageFrame>;
}
