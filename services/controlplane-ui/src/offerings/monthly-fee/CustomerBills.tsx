import { useState } from "react";
import { ApiError } from "../../platform/api/transport";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { StatusBadge } from "../../platform/components/StatusBadge";
import { ResourceLink } from "../../platform/ResourceLink";
import { useResource } from "../../platform/useResource";
import { monthlyFee, type Bill } from "./api";
import "./billing.css";

const formatAmount = new Intl.NumberFormat(undefined, { style: "currency", currency: "INR" });
export function billAmount(paise: number) { return formatAmount.format(paise / 100); }

export const customerBillsPath = "/app/bills";
const billsKey = ["customer", "monthly-bills"];

function useBills(cursor?: number) {
  return useResource(async signal => {
    try { return await monthlyFee.bills(cursor, signal); }
    catch (error) {
      if (error instanceof ApiError && error.status === 404) return null;
      throw error;
    }
  }, { key: cursor === undefined ? billsKey : [...billsKey, cursor], staleTime: 0 });
}

export function BillsDueCard() {
  const bills = useBills();
  if (bills.error) return <ResourceState {...bills} label="bills" />;
  if (!bills.data?.bills.length) return null;
  const count = bills.data.due_count;
  return <ResourceLink href={customerBillsPath} className="workspace-resource monthly-bill-link">
    <strong>{count ? `${count} ${count === 1 ? "bill" : "bills"} due` : "Bills"}</strong><span aria-hidden="true">›</span>
  </ResourceLink>;
}

export function CustomerBills() {
  const [pages, setPages] = useState(1);
  return <section className="workspace-page">
    <h1>Bills</h1>
    <BillPage pages={pages} loadMore={() => setPages(current => current + 1)} />
  </section>;
}

function BillPage({ cursor, pages, loadMore }: { cursor?: number; pages: number; loadMore: () => void }) {
  const resource = useBills(cursor);
  const next = resource.data?.next_cursor;
  return <>
    <ResourceState {...resource} label="bills"
      empty={cursor === undefined && resource.data?.bills.length === 0 && !next ? "No bills yet." : undefined} />
    {resource.data === null && <p>Monthly billing is unavailable.</p>}
    {resource.data?.bills.map(bill => <BillCard key={bill.id} bill={bill} />)}
    {next && (pages > 1
      ? <BillPage key={next} cursor={next} pages={pages - 1} loadMore={loadMore} />
      : <button className="button button--secondary" type="button" onClick={loadMore}>More bills</button>)}
  </>;
}

function BillCard({ bill }: { bill: Bill }) {
  return <article className="workspace-resource monthly-billing">
    <div className="monthly-bill-line"><h2>{bill.description} · {bill.month}</h2><strong className="monthly-bill-amount">{billAmount(bill.amount_minor)}</strong></div>
    <p className="workspace-resource__meta">{bill.provider_name} · {bill.zonity_name}</p>
    <div className="monthly-bill-line">
      <span className="workspace-muted">Bill #{bill.id}</span>
      {bill.paid_at ? <StatusBadge status="paid" /> : <span className="monthly-bill-line"><StatusBadge status="due" /> <time dateTime={bill.due_date}>{bill.due_date}</time></span>}
    </div>
    {bill.paid_at ? <p>Recorded on {new Date(bill.paid_at).toLocaleDateString()} · {bill.payment_reference}</p>
      : <p>Pay {bill.provider_name} directly. Your provider will record the payment here.</p>}
  </article>;
}
