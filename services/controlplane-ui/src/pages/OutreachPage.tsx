import { useEffect, useRef, useState } from "react";
import { client } from "../lib/api";
import { isOutreachRejection, parseOutreachPhones } from "../lib/outreach";
import { useResourceClient } from "../platform/ResourceBoundary";
import { ApiError } from "../platform/api/transport";
import { ActionFeedback } from "../platform/components/AsyncFeedback";
import { StatusBadge } from "../platform/components/StatusBadge";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { useAction } from "../platform/useResource";
import { canSendOutreach } from "../workspaces/operator/routes";
import "../workspaces/operator/outreach.css";

type OutreachResult = {
  status: "accepted" | "skipped" | "rejected" | "unconfirmed";
  detail?: string;
};

const outcomeBadges = {
  accepted: { status: "sent", label: "Accepted" },
  skipped: { status: "skipped", label: "Skipped" },
  rejected: { status: "failed", label: "Rejected" },
  unconfirmed: { status: "pending", label: "Unconfirmed" }
};

const skipReasons = new Map([
  ["already_member", "This customer already belongs to a Zonity."],
  ["join_pending", "This customer has a pending join request."],
  ["suspended", "This customer account is suspended."]
]);

export function OutreachPage({ pathname, permissions }: { pathname: string; permissions: readonly string[] }) {
  if (pathname !== "/operator/outreach") return <p role="alert">Operator page not found.</p>;
  return <section className="operator-workspace-page">
    <WorkspacePageHeading title="Customer outreach" />
    {canSendOutreach(permissions) ? <OutreachForm /> : <p role="alert">Your account does not have permission to send onboarding messages.</p>}
  </section>;
}

function OutreachForm() {
  const [phoneList, setPhoneList] = useState("");
  const [channelID, setChannelID] = useState("");
  const [confirmed, setConfirmed] = useState(false);
  const [invalidField, setInvalidField] = useState<"phones" | "consent">();
  const [results, setResults] = useState(() => new Map<string, OutreachResult>());
  const phonesField = useRef<HTMLTextAreaElement>(null);
  const consentField = useRef<HTMLInputElement>(null);
  const mounted = useRef(false);
  const scope = useResourceClient();
  const action = useAction();
  const parsed = parseOutreachPhones(phoneList);
  const newPhones = parsed.phones.filter(phone => !results.has(phone));
  const retryPhones = parsed.phones.filter(phone => results.get(phone)?.status === "rejected");
  const counts = { accepted: 0, skipped: 0, rejected: 0, unconfirmed: 0 };
  for (const result of results.values()) counts[result.status]++;

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  function send(phones: string[]) {
    if (action.working) return;
    if (parsed.invalid.length || !parsed.phones.length) {
      setInvalidField("phones");
      phonesField.current?.focus();
      return;
    }
    if (!confirmed) {
      setInvalidField("consent");
      consentField.current?.focus();
      return;
    }
    if (!phones.length) return;
    setInvalidField(undefined);
    const channel = channelID.trim() || undefined;
    const next = new Map(results);
    const current = () => mounted.current && (!scope || scope.current());
    void action.run(async () => {
      for (const phone of phones) {
        if (!current()) return;
        try {
          const reply = await client.sendOperatorOutreach({ phone: `+${phone}`, channel_id: channel, opt_in_confirmed: true });
          if (reply.status === "sent") next.set(phone, { status: "accepted" });
          else if (reply.status === "skipped") next.set(phone, {
            status: "skipped", detail: skipReasons.get(reply.reason ?? "") || reply.reason || "This recipient is ineligible for onboarding."
          });
          else next.set(phone, { status: "unconfirmed", detail: "The channel response could not be confirmed." });
        } catch (reason) {
          if (reason instanceof ApiError && (reason.status === 401 || reason.status === 403)) throw reason;
          if (reason instanceof ApiError && isOutreachRejection(reason)) {
            const detail = reason.detail.trim();
            next.set(phone, { status: "rejected", detail: detail === "channel is unavailable"
              ? "Choose a configured customer WhatsApp channel." : detail });
          } else {
            next.set(phone, { status: "unconfirmed", detail: "The channel did not confirm this send." });
          }
        }
        if (current()) setResults(new Map(next));
      }
    }, () => undefined, "");
  }

  return <div className="operator-outreach">
    <form className="workspace-form workspace-resource operator-outreach__form" aria-labelledby="outreach-form-title"
      onSubmit={event => { event.preventDefault(); send(newPhones); }} noValidate>
      <h2 id="outreach-form-title">Send onboarding message</h2>
      <label className="workspace-field">Phone numbers
        <textarea ref={phonesField} className="workspace-input" rows={3} inputMode="numeric" required
          value={phoneList} disabled={action.working} onChange={event => {
            setPhoneList(event.target.value);
            setConfirmed(false);
            setInvalidField(undefined);
            action.clearFeedback();
          }} aria-invalid={invalidField === "phones" || undefined}
          aria-describedby={invalidField === "phones" ? "outreach-phone-help outreach-phone-error" : "outreach-phone-help"} />
      </label>
      <p className="workspace-muted" id="outreach-phone-help">Include the country code and enter digits only. Separate numbers with commas or new lines.</p>
      {invalidField === "phones" && <p className="workspace-feedback--error" id="outreach-phone-error" role="alert">
        {parsed.invalid.length ? `Correct the invalid phone numbers before sending. ${parsed.invalid.join(", ")}` : "Enter at least one phone number."}
      </p>}
      {parsed.duplicates.length > 0 && <p className="workspace-muted">Duplicate numbers count as one recipient.</p>}
      <details className="operator-outreach__channel">
        <summary>Choose a WhatsApp channel</summary>
        <label className="workspace-field">WhatsApp channel ID
          <input className="workspace-input" value={channelID} disabled={action.working}
            onChange={event => { setChannelID(event.target.value); action.clearFeedback(); }}
            aria-describedby="outreach-channel-help" />
        </label>
        <p className="workspace-muted" id="outreach-channel-help">Leave blank when one customer channel is configured.</p>
      </details>
      <label className="operator-outreach__consent">
        <input ref={consentField} type="checkbox" required checked={confirmed} disabled={action.working}
          onChange={event => { setConfirmed(event.target.checked); setInvalidField(undefined); }}
          aria-invalid={invalidField === "consent" || undefined}
          aria-describedby={invalidField === "consent" ? "outreach-consent-error" : undefined} />
        <span>Every recipient has opted in to this onboarding message.</span>
      </label>
      {invalidField === "consent" && <p className="workspace-feedback--error" id="outreach-consent-error" role="alert">Confirm recipient opt-in before sending.</p>}
      <ActionFeedback working={false} message="" error={action.error} />
      {action.working && <p role="status">Sending onboarding messages…</p>}
      {parsed.phones.length > 0 && !parsed.invalid.length && !newPhones.length &&
        <p className="workspace-muted">These recipients already have results.</p>}
      <div className="workspace-actions">
        <button className="button button--primary" type="submit"
          disabled={action.working || (parsed.phones.length > 0 && !parsed.invalid.length && !newPhones.length)}>
          {newPhones.length > 1 ? `Send to ${newPhones.length} recipients` : "Send onboarding message"}
        </button>
      </div>
    </form>
    {results.size > 0 && <section className="operator-outreach__results" aria-labelledby="outreach-results-title">
      <h2 id="outreach-results-title">Send results</h2>
      <p role="status">
        {counts.accepted} accepted · {counts.skipped} skipped · {counts.rejected} rejected
        {counts.unconfirmed > 0 && ` · ${counts.unconfirmed} unconfirmed`}
      </p>
      {counts.accepted > 0 && <p className="workspace-muted">Accepted means WhatsApp took the message for processing.</p>}
      <ul className="workspace-list operator-workspace-list">
        {[...results].map(([phone, result]) => <li className="workspace-resource operator-outreach__result" key={phone}>
          <div className="workspace-resource__heading">
            <strong>+{phone}</strong>
            <StatusBadge {...outcomeBadges[result.status]} />
          </div>
          {result.detail && <p className="workspace-muted">{result.detail}</p>}
        </li>)}
      </ul>
      {counts.unconfirmed > 0 && <p className="workspace-muted">Check the WhatsApp channel for unconfirmed messages before contacting those recipients again.</p>}
      {retryPhones.length > 0 && <div className="workspace-actions">
        <button type="button" className="button button--secondary" disabled={action.working} onClick={() => send(retryPhones)}>
          Retry rejected recipients
        </button>
      </div>}
    </section>}
  </div>;
}
