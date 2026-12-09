import { useState } from "react";
import { Card, EmptyState } from "../../components";
import { StatusBadge } from "../../platform/components/StatusBadge";
import type { AddProviderMemberRequest } from "./api/types";
import { ActionFeedback, ReadOnlyNotice, ResourceState } from "./components";
import { useProviderStaff } from "./useStaff";

export function ProviderStaffPage(props: { providerID: string }) {
  const { canManage, members, action, save } = useProviderStaff(props.providerID);
  const [userID, setUserID] = useState("");
  const [role, setRole] = useState<AddProviderMemberRequest["role"]>("provider-operator");
  return <Card title="Provider staff" subtitle="Membership and roles belong to this provider."><ReadOnlyNotice canManage={canManage} subject="staff" />
    {canManage && <form className="workspace-form" onSubmit={(event) => {
      event.preventDefault();
      void save({ user_id: userID.trim(), role }, () => setUserID(""));
    }}><label className="workspace-field">Application user ID<input className="workspace-input" value={userID} onChange={(event) => setUserID(event.target.value)} required pattern="[0-9a-fA-F]{32}" /></label><label className="workspace-field">Role<select className="workspace-input" value={role} onChange={(event) => setRole(event.target.value as typeof role)}><option value="provider-admin">Provider admin</option><option value="provider-operator">Provider operator</option><option value="provider-viewer">Provider viewer</option></select></label><button className="button button--primary" disabled={action.working} type="submit">Save user</button></form>}
    <ResourceState {...members} label="provider staff" />
    {members.data && (members.data.length ? <ul className="workspace-list">{members.data.map((member) => <li className="workspace-resource" key={member.user_id}><span>{member.user_id}</span><StatusBadge status={member.active ? "active" : "inactive"} label={`${member.role} · ${member.active ? "Active" : "Inactive"}`} /></li>)}</ul> : <EmptyState message="No provider staff yet." />)}
    <ActionFeedback {...action} />
  </Card>;
}
