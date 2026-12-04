import React, { FormEvent, useState } from "react";
import { Card, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";

export function OutreachPage(props: { pathname: string }): React.JSX.Element {
  const [phone, setPhone] = useState("");
  const [channelID, setChannelID] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [working, setWorking] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  async function submit(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setWorking(true);
    setMessage("");
    setError("");
    try {
      const result = await client.sendOperatorOutreach({ phone: phone.trim(), channel_id: channelID.trim() || undefined, opt_in_confirmed: confirmed });
      setMessage(result.status === "sent" ? "Marketing message sent." : `Message ${result.status}.`);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "Could not send the message.");
    } finally {
      setWorking(false);
    }
  }

  return (
    <PageFrame title="Customer outreach" eyebrow="Administration" description="Send the approved Zonity onboarding message to an opted-in customer. Every send is authenticated and audited." pathname={props.pathname} onNavigate={navigate} tabs={[{ label: "Customer Outreach", path: "/admin/outreach" }]}>
      <Card title="Send onboarding message" subtitle="Use an international phone number and confirm that the customer opted in.">
        <form onSubmit={(event) => void submit(event)} className="max-w-xl space-y-4">
          <label className="block text-sm font-semibold text-slate-700">Phone number<input className={fieldClass} value={phone} onChange={(event) => setPhone(event.target.value)} placeholder="+919876543210" required /></label>
          <label className="block text-sm font-semibold text-slate-700">Customer WhatsApp channel <span className="font-normal text-slate-400">(optional)</span><input className={fieldClass} value={channelID} onChange={(event) => setChannelID(event.target.value)} placeholder="customer-whatsapp-main" /></label>
          <label className="flex items-center gap-2 text-sm text-slate-700"><input type="checkbox" checked={confirmed} onChange={(event) => setConfirmed(event.target.checked)} required />Customer opt-in is recorded.</label>
          <button className="button button--primary" type="submit" disabled={working}>{working ? "Sending…" : "Send onboarding message"}</button>
        </form>
      </Card>
      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700">{message}</p> : null}
    </PageFrame>
  );
}
