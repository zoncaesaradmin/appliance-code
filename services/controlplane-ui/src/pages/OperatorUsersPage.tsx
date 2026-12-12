import { useEffect, useRef, useState } from "react";
import { EmptyState } from "../components";
import { ActionFeedback, ResourceState } from "../platform/components/AsyncFeedback";
import { StatusBadge } from "../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { operatorUserAccess } from "../workspaces/operator/routes";
import { useOperatorUsers } from "../workspaces/operator/useUsers";
import "../workspaces/operator/users.css";

export function OperatorUsersPage({ pathname, permissions }: { pathname: string; permissions: readonly string[] }) {
  if (pathname !== "/operator/users") return <p role="alert">Operator page not found.</p>;
  const access = operatorUserAccess(permissions);
  if (!access.canRead && !access.canCreate) return <section className="operator-workspace-page">
    <WorkspacePageHeading title="Operator users" />
    <p role="alert">Your account does not have access to operator users.</p>
  </section>;
  return <OperatorUsersContent {...access} />;
}

function OperatorUsersContent({ canRead, canCreate }: ReturnType<typeof operatorUserAccess>) {
  const { users, action, create } = useOperatorUsers(canRead);
  const [formOpen, setFormOpen] = useState(false);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [invalidUsername, setInvalidUsername] = useState(false);
  const usernameField = useRef<HTMLInputElement>(null);
  const addButton = useRef<HTMLButtonElement>(null);
  const returnFocus = useRef(false);

  useEffect(() => {
    if (formOpen) usernameField.current?.focus();
  }, [formOpen]);
  useEffect(() => {
    if (!formOpen && !action.working && returnFocus.current) {
      addButton.current?.focus();
      returnFocus.current = false;
    }
  }, [formOpen, action.working]);

  function closeForm() {
    returnFocus.current = true;
    setFormOpen(false);
    setUsername("");
    setPassword("");
    setInvalidUsername(false);
  }

  return <section className="operator-workspace-page operator-users">
    <WorkspacePageHeading title="Operator users" description="Users in the current operator account.">
      {canCreate && <button ref={addButton} type="button" className="button button--primary"
        aria-expanded={formOpen} aria-controls="operator-user-form" disabled={action.working}
        onClick={() => {
          action.clearFeedback();
          if (formOpen) closeForm();
          else setFormOpen(true);
        }}>Add operator user</button>}
    </WorkspacePageHeading>
    {canCreate && <section id="operator-user-form" aria-labelledby={formOpen ? "operator-user-form-title" : undefined} hidden={!formOpen}>
      {formOpen && <form className="workspace-form workspace-resource operator-users__form" onSubmit={event => {
        event.preventDefault();
        if (action.working || !canCreate) return;
        const name = username.trim();
        if (!name) {
          setInvalidUsername(true);
          usernameField.current?.focus();
          return;
        }
        void create({ username: name, password }, closeForm);
      }}>
        <h2 id="operator-user-form-title">New operator user</h2>
        <p className="workspace-muted">This user will receive the operator-member role.</p>
        <label className="workspace-field">Username
          <input ref={usernameField} className="workspace-input" value={username} onChange={event => {
            setUsername(event.target.value);
            setInvalidUsername(false);
            action.clearFeedback();
          }} required disabled={action.working} autoComplete="username" autoCapitalize="none" spellCheck={false}
            aria-invalid={invalidUsername || undefined}
            aria-describedby={invalidUsername ? "operator-username-error operator-username-hint" : "operator-username-hint"} />
        </label>
        <p id="operator-username-hint" className="workspace-muted">
          Use 3–64 characters. Start with a letter and use letters, numbers, periods, underscores or hyphens.
        </p>
        {invalidUsername && <p id="operator-username-error" role="alert" className="workspace-feedback--error">Enter a username.</p>}
        <label className="workspace-field">Password
          <input className="workspace-input" type="password" value={password} onChange={event => {
            setPassword(event.target.value);
            action.clearFeedback();
          }} required disabled={action.working} autoComplete="new-password" aria-describedby="operator-password-hint" />
        </label>
        <p id="operator-password-hint" className="workspace-muted">Use 8–128 characters.</p>
        <ActionFeedback working={action.working && !action.error} error={action.error} message="" />
        <div className="workspace-actions">
          <button className="button button--primary" type="submit" disabled={action.working}>Create operator user</button>
          <button className="button button--secondary" type="button" disabled={action.working} onClick={() => {
            action.clearFeedback();
            closeForm();
          }}>Cancel</button>
        </div>
      </form>}
    </section>}
    {!formOpen && <ActionFeedback working={false} error={users.error ? "" : action.error} message={action.message} />}
    {canRead && <section className="operator-users__list" aria-labelledby="operator-team-members">
      <h2 id="operator-team-members">Team members</h2>
      <ResourceState {...users} label="operator users" />
      {!!users.data?.length && <ul className="workspace-list operator-workspace-list">{users.data.map(user =>
        <li key={user.id} className="workspace-resource operator-users__row">
          <div>
            <strong>{user.username}</strong>
            {user.displayName && user.displayName.trim().toLowerCase() !== user.username.toLowerCase() &&
              <p className="workspace-muted">{user.displayName}</p>}
          </div>
          <StatusBadge status={user.state} />
        </li>
      )}</ul>}
      {users.data?.length === 0 && !users.error && !users.refreshing && <EmptyState message="No operator users yet." />}
    </section>}
  </section>;
}
