import { useState, type FormEvent } from "react";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { useAction, useResource } from "../../platform/useResource";
import { useProviderContext } from "../../workspaces/provider/ProviderContext";
import { billAmount } from "./CustomerBills";
import { monthlyFee, type Bill, type BillingView } from "./api";
import "./billing.css";

function currentMonth() {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

export function ProviderBilling() {
  const { provider } = useProviderContext();
  return provider?.active ? <BillingWorkspace provider={provider.id} /> : <p>Complete your provider profile to manage monthly bills.</p>;
}

function BillingWorkspace({ provider }: { provider: string }) {
  const [zone, setZone] = useState("");
  const [month, setMonth] = useState(currentMonth);
  const overview = useResource(signal => monthlyFee.provider(provider, "", "", signal),
    { key: ["provider", "monthly-fee", provider, "zonities"], staleTime: 0 });
  const action = useAction();
  const zonities = overview.data?.zonities ?? [];
  return <section className="mobile-workspace__page monthly-billing">
    <h1>Monthly bills</h1>
    <div className="monthly-bill-line">
      <label className="workspace-field">Zonity
        <select className="workspace-input" value={zone} disabled={action.working} onChange={event => setZone(event.target.value)}>
          <option value="">Choose a Zonity</option>
          {zonities.map(item => <option key={item.id} value={item.id}>{item.name}{item.active ? "" : " · inactive"}</option>)}
        </select>
      </label>
      <label className="workspace-field">Billing month
        <input className="workspace-input" type="month" value={month} disabled={action.working} onChange={event => setMonth(event.target.value)} />
      </label>
    </div>
    <ResourceState {...overview} label="billing Zonities" />
    <ActionFeedback {...action} />
    {overview.data && !overview.error && !zonities.some(item => item.active) &&
      <p>Link this internal provider to a Zonity to issue new bills.</p>}
    {zone && month && <BillingPeriod key={`${zone}:${month}`} provider={provider} zone={zone} month={month} action={action} />}
  </section>;
}

function BillingPeriod({ provider, zone, month, action }: { provider: string; zone: string; month: string; action: ReturnType<typeof useAction> }) {
  const resource = useResource(signal => monthlyFee.provider(provider, zone, month, signal),
    { key: ["provider", "monthly-fee", provider, zone, month], staleTime: 0 });
  const view = resource.data;
  const working = action.working || resource.refreshing || Boolean(resource.error);
  return <>
    <ResourceState {...resource} label="monthly bills" />
    {view && (view.bills.length > 0
      ? <div className="monthly-billing">
          <h2>Issued bills · {view.bills.filter(bill => bill.paid_at).length} of {view.bills.length} paid</h2>
          {view.bills.map(bill => <PaymentRow bill={bill} key={bill.id} canRecord={view.can_record} working={working}
            save={payment_reference => void action.run(() => monthlyFee.record(provider, { bill_id: bill.id, payment_reference }), resource.reconcile, "Payment recorded.", resource.retry)} />)}
        </div>
      : view.can_issue
        ? <IssueForm view={view} month={month} working={working}
            issue={input => void action.run(() => monthlyFee.issue(provider, { ...input, zonity_id: zone, month, revision: view.revision }), resource.reconcile, "Bills issued.", resource.retry)} />
        : !resource.error && <p>No bills were issued for this month.</p>)}
  </>;
}

type Draft = { amount_minor: number; due_date: string; description: string; excluded: string[] };

type IssueFormProps = { view: BillingView; month: string; issue: (input: Draft) => void; working: boolean };
type BillFields = { amount: string; due: string; description: string };

function IssueForm(props: IssueFormProps) {
  const [fields, setFields] = useState<BillFields>({ amount: "", due: "", description: "Monthly fee" });
  const [recipientEdits, setRecipientEdits] = useState(() => new Map<string, boolean>());
  const excluded = new Set(props.view.recipients.filter(member => recipientEdits.get(member.id) ?? member.excluded).map(member => member.id));
  return <IssueReview {...props} key={props.view.revision} fields={fields} excluded={excluded}
    change={(name, value) => setFields(current => ({ ...current, [name]: value }))}
    changeRecipient={(member, exclude) => setRecipientEdits(current => {
      const next = new Map(current);
      if (exclude === member.excluded) next.delete(member.id);
      else next.set(member.id, exclude);
      return next;
    })} />;
}

function IssueReview({ view, month, issue, working, fields, change, excluded, changeRecipient }: IssueFormProps & {
  fields: BillFields;
  change: (name: keyof BillFields, value: string) => void;
  excluded: Set<string>;
  changeRecipient: (member: BillingView["recipients"][number], exclude: boolean) => void;
}) {
  const { amount, due, description } = fields;
  const [confirm, setConfirm] = useState(false);
  const [search, setSearch] = useState("");
  const count = view.recipients.length - excluded.size;
  const amountMinor = Math.round(Number(amount) * 100);
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (working || !count || !description.trim()) return;
    if (!confirm) { setConfirm(true); return; }
    issue({ amount_minor: amountMinor, due_date: due, description, excluded: [...excluded] });
  }
  if (!view.recipients.length) return <p>No active members in this Zonity.</p>;
  return <form className="workspace-form monthly-billing" onSubmit={submit}>
    <fieldset disabled={working || confirm} className="monthly-fee-fields monthly-billing">
      <label className="workspace-field">Description<input className="workspace-input" required maxLength={200} value={description} onChange={event => change("description", event.target.value)} /></label>
      <div className="monthly-bill-line">
        <label className="workspace-field">Amount per member (₹)<input className="workspace-input" required type="number" min="0.01" max="10000000" step="0.01" value={amount} onChange={event => change("amount", event.target.value)} /></label>
        <label className="workspace-field">Due date<input className="workspace-input" required type="date" min={`${month}-01`} value={due} onChange={event => change("due", event.target.value)} /></label>
      </div>
      <h2>Recipients · {count} of {view.recipients.length}</h2>
      <p>Excluded members stay off future bills until you include them again.</p>
      {view.recipients.length > 8 && <label className="workspace-field">Find a recipient
        <input className="workspace-input" value={search} onChange={event => setSearch(event.target.value)} placeholder="Phone ending or member reference" />
      </label>}
      <ul className="provider-resource-list">
        {view.recipients.filter(member => !search.trim() || member.phone_suffix.includes(search.trim()) || member.id.slice(-8).includes(search.trim().toLowerCase())).map(member => <li className="workspace-resource" key={member.id}>
          <label className="monthly-bill-line"><span>Phone ending {member.phone_suffix} · {member.id.slice(-8)}</span>
            <span><input type="checkbox" checked={!excluded.has(member.id)} onChange={event => changeRecipient(member, !event.target.checked)} /> Include</span>
          </label>
        </li>)}
      </ul>
    </fieldset>
    {confirm && <p role="status">Issue {count} {count === 1 ? "bill" : "bills"} for {month} at {billAmount(amountMinor)} each?</p>}
    <div className="monthly-bill-line">
      <button className="button button--primary" disabled={!count || working} type="submit">{confirm ? "Issue bills" : "Review bills"}</button>
      {confirm && <button className="button button--secondary" disabled={working} type="button" onClick={() => setConfirm(false)}>Edit details</button>}
    </div>
  </form>;
}

function PaymentRow({ bill, canRecord, working, save }: { bill: Bill; canRecord: boolean; working: boolean; save: (reference: string) => void }) {
  const [reference, setReference] = useState("");
  return <article className="workspace-resource monthly-billing">
    <div className="monthly-bill-line"><strong>Bill #{bill.id} · Phone ending {bill.phone_suffix} · {bill.member_ref}</strong><span>{billAmount(bill.amount_minor)}</span></div>
    {bill.paid_at ? <p className="workspace-status--success">Paid · {bill.payment_reference}</p> : <>
      <p>Due <time dateTime={bill.due_date}>{bill.due_date}</time></p>
      {canRecord && <details><summary>Record payment received</summary>
        <form className="workspace-form" onSubmit={event => { event.preventDefault(); if (!working && reference.trim()) save(reference.trim()); }}>
          <label className="workspace-field">Payment reference<input className="workspace-input" required maxLength={100} value={reference} onChange={event => setReference(event.target.value)} /></label>
          <button className="button button--primary" type="submit" disabled={working || !reference.trim()}>Record payment</button>
        </form>
      </details>}
    </>}
  </article>;
}
