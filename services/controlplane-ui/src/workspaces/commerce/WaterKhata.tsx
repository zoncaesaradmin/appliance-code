import { useEffect, useRef, useState, type FormEvent } from "react";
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
  const [selection, setSelection] = useState<{ month: string; current: string }>();
  const month = selection && selection.month !== selection.current ? selection.month : "";
  const action = useAction();
  const statement = useResource(signal => commerceAPI.waterKhata(provider, orderID, month, signal),
    { key: ["provider", "water-khata", provider, orderID, month], staleTime: 0 });
  const data = statement.data;
  const current = data?.current_month ?? selection?.current;
  const selected = data?.month ?? selection?.month;

  return <WorkspaceDialog title="Customer khata" opener={opener} busy={action.working} onDismiss={onClose}>
    {selected && current && <PeriodPicker month={selected} current={current} disabled={action.working}
      onSelect={period => {
        if (period === selected) return;
        action.clearFeedback();
        setSelection({ month: period, current });
      }} />}
    <ResourceState {...statement} label="customer khata"
      empty={data?.accounts.length === 0 ? "No Water Can khata activity for this period." : undefined} />
    {data && <>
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
    <ActionFeedback {...action} resourceReportsRefresh temporarySuccess />
  </WorkspaceDialog>;
}

function PeriodPicker({ month, current, disabled, onSelect }: {
  month: string; current: string; disabled: boolean; onSelect: (month: string) => void;
}) {
  const currentYear = current.slice(0, 4);
  const year = month.slice(0, 4);
  const selectedMonth = month.slice(5);
  const limit = year === currentYear ? current.slice(5) : "12";
  const yearInput = useRef<HTMLInputElement>(null);

  useEffect(() => {
    yearInput.current!.value = String(Number(year));
  }, [year]);

  function selectPeriod(input: HTMLInputElement, monthValue: string) {
    if (disabled || !input.reportValidity()) return;
    const selectedYear = String(input.valueAsNumber).padStart(4, "0");
    const lastMonth = selectedYear === currentYear ? current.slice(5) : "12";
    onSelect(`${selectedYear}-${monthValue > lastMonth ? lastMonth : monthValue}`);
  }

  // The native change event commits the year without requesting partial input as it is typed.
  useEffect(() => {
    const input = yearInput.current!;
    const commit = () => selectPeriod(input, selectedMonth);
    input.addEventListener("change", commit);
    return () => input.removeEventListener("change", commit);
  });

  return <form className="workspace-actions water-khata-period" onSubmit={event => {
    event.preventDefault();
    selectPeriod(yearInput.current!, selectedMonth);
  }}>
    <label className="workspace-field">Month
      <select className="workspace-input" value={selectedMonth}
        onChange={event => selectPeriod(yearInput.current!, event.target.value)} disabled={disabled}>
        {Array.from({ length: Number(limit) }, (_, index) => {
          const value = String(index + 1).padStart(2, "0");
          return <option key={value} value={value}>{monthName.format(new Date(`2000-${value}-01T00:00:00Z`))}</option>;
        })}
      </select>
    </label>
    <label className="workspace-field">Year
      <input ref={yearInput} className="workspace-input" type="number" defaultValue={Number(year)}
        min="1" max={currentYear} required disabled={disabled} />
    </label>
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
