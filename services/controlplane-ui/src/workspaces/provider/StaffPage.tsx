import { useState } from "react";
import { EmptyState } from "../../components";
import { StatusBadge } from "../../platform/components/StatusBadge";
import type { AddProviderMemberRequest, ProviderSummary } from "./api/types";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderStaff } from "./useStaff";
import { useProviderContext } from "./ProviderContext";

const roleLabels = {
  "provider-admin": "Admin",
  "provider-operator": "Staff",
  "provider-viewer": "Viewer"
} satisfies Record<AddProviderMemberRequest["role"], string>;
const memberDate = new Intl.DateTimeFormat(undefined, { dateStyle: "medium" });

function roleLabel(role?: string) {
  return role && Object.hasOwn(roleLabels, role) ? roleLabels[role as keyof typeof roleLabels] : "Role unavailable";
}

export function ProviderStaffPage({ provider }: { provider: ProviderSummary }) {
  const { userID: signedInUserID } = useProviderContext();
  const { canManage, members, action, save } = useProviderStaff(provider.id);
  const [userID, setUserID] = useState("");
  const [role, setRole] = useState<AddProviderMemberRequest["role"]>("provider-operator");
  return <section className="mobile-workspace__page">
    <header>
      <h1>Staff</h1>
      <p>{provider.name}</p>
    </header>
    <ReadOnlyNotice canManage={canManage} subject="staff" />
    {canManage && <details className="mobile-workspace__section">
      <summary className="provider-staff__add">Add staff</summary>
      <form className="workspace-form" onSubmit={(event) => {
        event.preventDefault();
        void save({ user_id: userID.trim().toLowerCase(), role }, () => setUserID(""));
      }}>
        <label className="workspace-field">Account reference
          <input className="workspace-input" value={userID} onChange={(event) => setUserID(event.target.value)}
            required pattern="[0-9a-fA-F]{32}|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}"
            autoComplete="off" autoCapitalize="none" spellCheck={false} aria-describedby="provider-account-reference-help" />
        </label>
        <p id="provider-account-reference-help" className="workspace-resource__meta">Enter the person’s existing account reference.</p>
        <label className="workspace-field">Role
          <select className="workspace-input" value={role} onChange={(event) => setRole(event.target.value as typeof role)}>
            <option value="provider-operator">{roleLabels["provider-operator"]}</option>
            <option value="provider-viewer">{roleLabels["provider-viewer"]}</option>
            <option value="provider-admin">{roleLabels["provider-admin"]}</option>
          </select>
        </label>
        <button className="button button--primary" disabled={action.working} type="submit">Save staff member</button>
      </form>
    </details>}
    <ActionFeedback {...action} />
    <section aria-labelledby="provider-team-heading">
      <h2 id="provider-team-heading">Team members</h2>
      <ResourceState {...members} label="provider staff" />
      {members.data && (members.data.length ? <ul className="workspace-list">
        {members.data.map((member) => {
          const addedAt = Date.parse(member.created_at);
          return <li className="workspace-resource workspace-resource__heading" key={member.user_id}>
            <div>
              <h3>{member.user_id === signedInUserID ? "You" : "Staff member"}</h3>
              <p className="workspace-resource__meta">{roleLabel(member.role)}</p>
              {Number.isFinite(addedAt) && <small className="workspace-resource__meta">Added <time dateTime={member.created_at}>{memberDate.format(addedAt)}</time></small>}
            </div>
            <StatusBadge status={member.active ? "active" : "inactive"} label={member.active ? "Active" : "Inactive"} />
          </li>;
        })}
      </ul> : <EmptyState message="No provider staff yet." />)}
    </section>
  </section>;
}

export function ProviderRolesPage() {
  const { provider, providerCount, role } = useProviderContext();
  return <section className="mobile-workspace__page">
    <h1>My roles</h1>
    {provider ? <section className="mobile-workspace__section workspace-resource__heading">
      <div>
        <h2>{provider.name}</h2>
        <p>{roleLabel(role)}</p>
      </div>
      {role && <StatusBadge status={provider.active ? "active" : "inactive"} label={provider.active ? "Active" : "Inactive"} />}
    </section> : <p>{providerCount ? "Choose a provider to see your role there." : "You aren’t on a provider team yet."}</p>}
  </section>;
}
