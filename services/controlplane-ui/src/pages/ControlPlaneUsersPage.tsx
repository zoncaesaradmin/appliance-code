import React, { FormEvent, useEffect, useState } from "react";
import { Card, EmptyState, PageFrame } from "../components";
import { client } from "../lib/api";
import type { ControlPlaneUser } from "../types";

const fieldClass = "mt-1 block w-full rounded-xl border border-slate-300 px-3 py-2";

export function ControlPlaneUsersPage(props: { pathname: string }): React.JSX.Element {
  const [users, setUsers] = useState<ControlPlaneUser[]>([]);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [working, setWorking] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function load(): Promise<void> {
    setUsers(await client.listUsers());
  }

  useEffect(() => {
    if (props.pathname !== "/admin/users" && !props.pathname.startsWith("/admin/users/")) return;
    void load().catch((reason) => setError(reason instanceof Error ? reason.message : "Could not load control-plane users."));
  }, [props.pathname]);

  async function createUser(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault(); setWorking(true); setError(""); setMessage("");
    try {
      const user = await client.createUser({ username: username.trim(), password });
      setUsers((current) => [...current, user]); setUsername(""); setPassword(""); setMessage(`Control-plane user ${user.username} created.`);
    } catch (reason) { setError(reason instanceof Error ? reason.message : "Could not create control-plane user."); }
    finally { setWorking(false); }
  }

  return <PageFrame title="Control-plane users" eyebrow="APPLIANCE ADMINISTRATION" description="Create general appliance users. Operator users are managed separately in the Operator workspace." pathname={props.pathname} onNavigate={() => undefined} tabs={[]}>
    {error ? <p className="mb-4 text-sm text-red-700">{error}</p> : null}
    {message ? <p className="mb-4 text-sm text-emerald-700">{message}</p> : null}
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <Card title="Create control-plane user" subtitle="Username and password are required. Assign additional roles through the administrator controls.">
        <form onSubmit={(event) => void createUser(event)} className="space-y-3">
          <label className="block text-sm font-semibold text-slate-700">Username<input className={fieldClass} value={username} onChange={(event) => setUsername(event.target.value)} required autoComplete="username" /></label>
          <label className="block text-sm font-semibold text-slate-700">Temporary password<input className={fieldClass} type="password" value={password} onChange={(event) => setPassword(event.target.value)} required autoComplete="new-password" /></label>
          <button className="button button--primary" type="submit" disabled={working}>{working ? "Creating…" : "Create user"}</button>
        </form>
      </Card>
      <Card title="Control-plane users" subtitle="These users are not operator staff unless they are explicitly admitted to the operator account.">
        {users.length === 0 ? <EmptyState message="No control-plane users yet." /> : <div className="space-y-2">{users.map((user) => <div key={user.id} className="flex items-center justify-between rounded-xl border border-slate-200 px-3 py-3"><strong className="text-sm text-slate-900">{user.username}</strong><span className="text-xs font-semibold text-slate-500">{user.state}</span></div>)}</div>}
      </Card>
    </div>
  </PageFrame>;
}
