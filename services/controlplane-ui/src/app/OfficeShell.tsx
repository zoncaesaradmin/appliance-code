import { useState, type ReactNode } from "react";
import { WorkspaceHeader } from "../platform/components/WorkspaceHeader";
import { WorkspaceMain, WorkspaceSkipLink } from "../platform/components/WorkspaceContent";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { ResourceBoundary } from "../platform/ResourceBoundary";
import { useAction, useResource } from "../platform/useResource";
import { requestJSON } from "../platform/api/transport";
import { customerWorkspaceHref } from "../lib/workspace";
import { workspaceApps } from "../offerings/MiniAppLinks";
import { ActionFeedback, ResourceState } from "../platform/components/AsyncFeedback";
import "../platform/components/workspace.css";
import "../workspaces/provider/shell.css";

const endpoint = "/api/provider/v1/office";
type Zonity = { id: string; name: string };
type Assignment = Zonity & { role: "admin" | "staff" };
type Office = {
  work_type: "" | "office";
  zonities: Assignment[];
  eligible_zonities: Zonity[];
  apps: string[];
  has_active_membership: boolean;
};

function WorkShell({ path, title, onLogout, children }: {
  path: string; title: string; onLogout: () => Promise<void>; children: ReactNode;
}) {
  return <ResourceBoundary audience="provider">
    <div className="provider-shell mobile-workspace">
      <WorkspaceSkipLink />
      <WorkspaceHeader pathname={path}
        home={{ path, logo: "/provider-logo-square.png", label: title }}
        accountLinks={[]} onLogout={onLogout} />
      <WorkspaceMain pathname={path}>{children}</WorkspaceMain>
    </div>
  </ResourceBoundary>;
}

export function WorkEntry({ onLogout }: { onLogout: () => Promise<void> }) {
  return <WorkShell path="/provider/work-type" title="Work sign-in" onLogout={onLogout}>
    <section className="workspace-page">
      <WorkspacePageHeading title="Choose your work type" />
      <p>Each mobile number can use one work type.</p>
      <div className="workspace-actions">
        <a className="button button--primary" href="/provider/office">Zonity Admin Team</a>
        <a className="button button--secondary" href="/provider/profile">Service Provider</a>
      </div>
    </section>
  </WorkShell>;
}

export function OfficeShell({ onLogout }: { onLogout: () => Promise<void> }) {
  return <WorkShell path="/provider/office" title="Zonity Admin Team home" onLogout={onLogout}><OfficePage /></WorkShell>;
}

function OfficePage() {
  const office = useResource(signal => requestJSON<Office>("", endpoint, { signal, credentials: "same-origin" }), { key: ["provider", "zonity-office"] });
  const action = useAction();
  const [selection, choose] = useState("");
  const [setupZone, setSetupZone] = useState("");
  const [phone, setPhone] = useState("");
  const [role, setRole] = useState<"staff" | "admin">("staff");
  const data = office.data;
  const assigned = data?.zonities ?? [];
  const eligible = data?.eligible_zonities ?? [];
  const selected = assigned.length === 1 ? assigned[0] : assigned.find(zone => zone.id === selection);
  const candidate = eligible.length === 1 ? eligible[0] : eligible.find(zone => zone.id === setupZone);
  const submit = (path: string, body: object, done: () => void) => {
    void action.run(() => requestJSON("", endpoint + path, {
      method: "POST", credentials: "same-origin", body
    }), () => { done(); return office.reconcile(); }, "Admin Team access approved.", () => office.retry());
  };

  return <section className="workspace-page">
    <WorkspacePageHeading title="Zonity Admin Team" />
    <ResourceState {...office} label="Zonity Admin Team" />
    {data && <>
      {assigned.length > 1 && <label className="workspace-field">Zonity
        <select className="workspace-input" value={selection} onChange={event => choose(event.target.value)}>
          <option value="">Choose a Zonity</option>
          {assigned.map(zone => <option key={zone.id} value={zone.id}>{zone.name}</option>)}
        </select>
      </label>}
      {selected && <section className="workspace-section workspace-resource">
        <h2>{selected.name}</h2>
        <p>{selected.role === "admin" ? "Admin" : "Staff"}</p>
        {workspaceApps("provider").filter(app => data.apps.includes(app.id)).map(app =>
          <p key={app.id}><a className="workspace-inline-link" href={`${app.path}?${new URLSearchParams({ zonity_id: selected.id })}`}>{app.title}</a></p>
        )}
        {selected.role === "admin" && <form className="workspace-form" onSubmit={event => {
          event.preventDefault();
          submit("/members", { zonity_id: selected.id, phone, role }, () => setPhone(""));
        }}>
          <label className="workspace-field">Mobile number with country code
            <input className="workspace-input" type="tel" autoComplete="tel" value={phone}
              required pattern="\+[1-9][0-9]{7,14}" onChange={event => setPhone(event.target.value)} />
          </label>
          <label className="workspace-field">Role
            <select className="workspace-input" value={role} onChange={event => setRole(event.target.value === "admin" ? "admin" : "staff")}>
              <option value="staff">Staff</option><option value="admin">Admin</option>
            </select>
          </label>
          <button className="button button--primary" disabled={action.working}>Add to team</button>
        </form>}
      </section>}
      {eligible.length > 0 && <form className="workspace-form workspace-resource" onSubmit={event => {
        event.preventDefault();
        if (candidate) submit("/setup", { zonity_id: candidate.id }, () => choose(candidate.id));
      }}>
        <h2>Set up Zonity Admin Team</h2>
        {eligible.length === 1 ? <p>You are a resident of <strong>{eligible[0].name}</strong>.</p> : <label className="workspace-field">Zonity where you are a resident
          <select className="workspace-input" value={setupZone} required onChange={event => setSetupZone(event.target.value)}>
            <option value="">Choose a Zonity</option>
            {eligible.map(zone => <option key={zone.id} value={zone.id}>{zone.name}</option>)}
          </select>
        </label>}
        <button className="button button--primary" disabled={action.working || !candidate}>Request Admin access</button>
      </form>}
      {!assigned.length && !eligible.length && <p>To set up an Admin Team, you need an active Resident membership in a Zonity without a team. To join an existing team, ask an Admin to invite you.</p>}
      {!assigned.length && !data.has_active_membership && <p>
        <a className="workspace-inline-link" href={customerWorkspaceHref("/app/discover")} target="_blank" rel="noreferrer">Find and join a Zonity (new tab)</a>
      </p>}
      {!data.work_type && <a className="workspace-inline-link" href="/provider/profile">Continue as a Service Provider</a>}
      <ActionFeedback {...action} />
    </>}
  </section>;
}
