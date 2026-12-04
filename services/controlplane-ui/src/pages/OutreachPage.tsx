import React, { FormEvent, useState } from "react";
import { Card, PageFrame } from "../components";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import { parseOutreachPhones } from "../lib/outreach";

const fieldClass = "mt-2 w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm text-slate-900";

type OutreachResult = {
  phone: string;
  status: "sent" | "skipped" | "failed";
  detail?: string;
};

export function OutreachPage(props: { pathname: string }): React.JSX.Element {
  const [phoneList, setPhoneList] = useState("");
  const [channelID, setChannelID] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [working, setWorking] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [results, setResults] = useState<OutreachResult[]>([]);

  async function submit(event: FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    setMessage("");
    setError("");
    setResults([]);
    const parsed = parseOutreachPhones(phoneList);
    if (parsed.phones.length === 0) {
      setError(parsed.invalid.length > 0 ? `Enter digits-only phone numbers without +. Invalid: ${parsed.invalid.join(", ")}` : "Enter at least one phone number.");
      return;
    }
    if (parsed.invalid.length > 0) {
      setError(`Remove invalid entries before sending: ${parsed.invalid.join(", ")}`);
      return;
    }
    setWorking(true);
    try {
      const nextResults: OutreachResult[] = [];
      for (const phone of parsed.phones) {
        try {
          const result = await client.sendOperatorOutreach({ phone: `+${phone}`, channel_id: channelID.trim() || undefined, opt_in_confirmed: confirmed });
          nextResults.push({ phone, status: result.status === "sent" || result.status === "skipped" ? result.status : "failed", detail: result.reason });
        } catch (reason) {
          nextResults.push({ phone, status: "failed", detail: reason instanceof Error ? reason.message : "Could not send the message." });
        }
        setResults([...nextResults]);
      }
      const sent = nextResults.filter((result) => result.status === "sent").length;
      const skipped = nextResults.filter((result) => result.status === "skipped").length;
      const failed = nextResults.filter((result) => result.status === "failed").length;
      setMessage(`${sent} sent · ${skipped} skipped · ${failed} failed.`);
    } finally {
      setWorking(false);
    }
  }

  const count = parseOutreachPhones(phoneList).phones.length;

  return (
    <PageFrame title="Customer outreach" eyebrow="Administration" description="Start an audited onboarding campaign for opted-in customers. Review the result for every number before trying again." pathname={props.pathname} onNavigate={navigate} tabs={[{ label: "Customer Outreach", path: "/admin/outreach" }]}>
      <Card title="Send onboarding message" subtitle="Paste one or more full international numbers as digits only. Separate numbers with commas or new lines; do not include + signs.">
        <form onSubmit={(event) => void submit(event)} className="max-w-xl space-y-4">
          <label className="block text-sm font-semibold text-slate-700">Phone numbers<textarea className={`${fieldClass} min-h-32 resize-y py-3`} value={phoneList} onChange={(event) => setPhoneList(event.target.value)} placeholder="919008098363, 919876543210" inputMode="numeric" rows={4} required aria-describedby="outreach-phone-help" /></label>
          <p id="outreach-phone-help" className="-mt-2 text-xs leading-5 text-slate-500">Example: <span className="font-semibold text-slate-700">919008098363</span>. The country code is included in the number.</p>
          <label className="block text-sm font-semibold text-slate-700">Customer WhatsApp channel <span className="font-normal text-slate-400">(optional)</span><input className={fieldClass} value={channelID} onChange={(event) => setChannelID(event.target.value)} placeholder="customer-whatsapp-main" /></label>
          <label className="flex items-start gap-2 text-sm text-slate-700"><input className="mt-1" type="checkbox" checked={confirmed} onChange={(event) => setConfirmed(event.target.checked)} required /><span>I confirm every number in this batch has opted in to receive the onboarding message.</span></label>
          <button className="button button--primary" type="submit" disabled={working}>{working ? `Sending ${count} message${count === 1 ? "" : "s"}…` : `Send to ${count || "customers"}`}</button>
        </form>
      </Card>
      {error ? <p className="mt-5 text-sm text-red-700">{error}</p> : null}
      {message ? <p className="mt-5 text-sm text-emerald-700" role="status">{message}</p> : null}
      {results.length > 0 ? <Card className="mt-5 max-w-xl" title="Batch results" subtitle="Each number is processed independently; skipped recipients were not sent a duplicate message.">
        <ul className="divide-y divide-slate-200" aria-live="polite">
          {results.map((result) => <li className="flex items-start justify-between gap-4 py-3 first:pt-0 last:pb-0" key={result.phone}>
            <span className="font-mono text-sm text-slate-800">+{result.phone}</span>
            <span className={`text-right text-sm font-semibold ${result.status === "sent" ? "text-emerald-700" : result.status === "skipped" ? "text-amber-700" : "text-red-700"}`}>
              {result.status}{result.detail ? <span className="block max-w-xs text-xs font-normal text-slate-500">{result.detail}</span> : null}
            </span>
          </li>)}
        </ul>
      </Card> : null}
    </PageFrame>
  );
}
