import { useRef, useState, type FormEvent } from "react";
import { randomUUID } from "../../lib/randomUUID";
import type { components } from "../../openapi-types";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, currencyScale, minorAmount, money } from "./api";

const monthLabel = new Intl.DateTimeFormat(undefined, { month: "long", year: "numeric", timeZone: "UTC" });
const monthName = new Intl.DateTimeFormat(undefined, { month: "short", timeZone: "UTC" });

export function WaterKhata({ provider, orderID, canRecord, opener, onClose }: {
  provider: string; orderID: string; canRecord: boolean; opener: HTMLElement; onClose: () => void;
}) {
  const [month, setMonth] = useState("");
  const action = useAction();
  const statement = useResource(signal => commerceAPI.waterKhata(provider, orderID, month, signal),
    { key: ["provider", "water-khata", provider, orderID, month], staleTime: 0 });
  const data = statement.data;

  return <WorkspaceDialog title="Customer khata" opener={opener} busy={action.working} onDismiss={onClose}>
    <ResourceState {...statement} label="customer khata" />
    {data && <>
      <PeriodPicker key={data.month} month={data.month} current={data.current_month} disabled={action.working || statement.refreshing}
        onSelect={period => { action.clearFeedback(); setMonth(period === data.current_month ? "" : period); }} />
      <h3>{monthLabel.format(new Date(`${data.month}-01T00:00:00Z`))}</h3>
      {data.accounts.map(account => <section key={account.currency} className="offering-menu-stack">
        <dl className="water-khata-totals">
          {([
            ["Cans delivered", String(account.cans)],
            ["Opening balance", money(account.opening_minor, account.currency)],
            ["Monthly total", money(account.charges_minor, account.currency)],
            ["Payments recorded", money(account.payments_minor, account.currency)],
            ["Balance due", money(account.balance_minor, account.currency)]
          ] as const).map(([label, value]) => <div key={label}><dt>{label}</dt><dd>{value}</dd></div>)}
        </dl>
        {canRecord && data.month === data.current_month && account.balance_minor > 0 &&
          <PaymentForm account={account} orderID={orderID} action={action}
            disabled={Boolean(statement.error) || statement.refreshing} onRecorded={statement.retry} />}
      </section>)}
    </>}
    <ActionFeedback {...action} resourceReportsRefresh />
  </WorkspaceDialog>;
}

function PeriodPicker({ month, current, disabled, onSelect }: {
  month: string; current: string; disabled: boolean; onSelect: (month: string) => void;
}) {
  const currentYear = current.slice(0, 4);
  const [year, setYear] = useState(month.slice(0, 4));
  const [selectedMonth, setSelectedMonth] = useState(month.slice(5));
  const limit = year === currentYear ? current.slice(5) : "12";
  const displayMonth = selectedMonth > limit ? limit : selectedMonth;
  return <form className="workspace-actions water-khata-period" onSubmit={event => {
    event.preventDefault();
    onSelect(`${year.padStart(4, "0")}-${displayMonth}`);
  }}>
    <label className="workspace-field">Month
      <select className="workspace-input" value={displayMonth} onChange={event => setSelectedMonth(event.target.value)} disabled={disabled}>
        {Array.from({ length: Number(limit) }, (_, index) => {
          const value = String(index + 1).padStart(2, "0");
          return <option key={value} value={value}>{monthName.format(new Date(`2000-${value}-01T00:00:00Z`))}</option>;
        })}
      </select>
    </label>
    <label className="workspace-field">Year
      <input className="workspace-input" type="number" value={year} min="1" max={currentYear} required
        onChange={event => setYear(event.target.value)} disabled={disabled} />
    </label>
    <button className="button button--secondary" type="submit" disabled={disabled}>Show month</button>
  </form>;
}

function PaymentForm({ account, orderID, action, disabled, onRecorded }: {
  account: components["schemas"]["WaterKhataAccount"]; orderID: string; action: ReturnType<typeof useAction>;
  disabled: boolean; onRecorded: () => unknown;
}) {
  const attempt = useRef<{ amount: number; reference: string; key: string } | null>(null);
  const scale = currencyScale(account.currency);
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled || action.working) return;
    const form = event.currentTarget;
    const fields = new FormData(form);
    const value = form.querySelector<HTMLInputElement>('[name="amount"]')!.valueAsNumber;
    const reference = String(fields.get("reference")).trim();
    void action.run(async () => {
      const amount = minorAmount(value, scale);
      if (amount <= 0) throw new Error("Enter a payment amount greater than zero.");
      if (amount > account.balance_minor) throw new Error("The payment cannot exceed the balance due.");
      if (attempt.current?.amount !== amount || attempt.current.reference !== reference) {
        attempt.current = { amount, reference, key: randomUUID() };
      }
      await commerceAPI.recordWaterPayment({
        provider_id: account.provider_id, order_id: orderID, amount_minor: amount, reference
      }, attempt.current.key);
    }, () => {
      attempt.current = null;
      form.reset();
      return onRecorded();
    }, "Payment recorded.");
  }
  return <form className="offering-menu-stack" noValidate onSubmit={submit}>
    <label className="workspace-field">Payment amount ({account.currency})
      <input className="workspace-input" type="number" name="amount" step="1" min="0" max={account.balance_minor / scale}
        required disabled={disabled || action.working} />
    </label>
    <label className="workspace-field">Payment reference (optional)
      <input className="workspace-input" name="reference" maxLength={120} disabled={disabled || action.working} />
    </label>
    <div><button className="button button--primary" type="submit" disabled={disabled || action.working}>Record payment</button></div>
  </form>;
}
