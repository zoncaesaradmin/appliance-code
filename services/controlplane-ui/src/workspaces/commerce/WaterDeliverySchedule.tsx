import { useState } from "react";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { ResourceLink } from "../../platform/ResourceLink";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, type WaterDay, type WaterSchedule, type Zonity } from "./api";
import { deliveryTime, todayInIndia } from "./waterDeliveryTime";
import "./water-delivery.css";

const weekdays = ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"];
const weekdayOrder = [1, 2, 3, 4, 5, 6, 0];
const initialHours = { start: "07:00", end: "09:00" };

type EditorProps = {
  provider: string; zonity: Zonity; opener: HTMLButtonElement; onClose: () => void;
};

export function WaterScheduleEditor({ provider, zonity, opener, onClose }: EditorProps) {
  const resource = useResource(signal => commerceAPI.waterSchedule(provider, zonity.id, signal), {
    key: ["provider", "water-schedule", provider, zonity.id], staleTime: 0,
  });
  const [draft, setDraft] = useState<WaterSchedule>();
  const action = useAction();
  const current = draft ?? resource.data;
  const change = (update: (schedule: WaterSchedule) => WaterSchedule) => {
    if (current && !action.working) setDraft(update(current));
  };
  async function save() {
    if (!current || action.working) return;
    await action.run(async () => {
      validateSchedule(current);
      return commerceAPI.saveWaterSchedule(provider, zonity.id, current);
    }, saved => {
      resource.setData(saved);
      setDraft(undefined);
    }, "Delivery schedule saved.");
  }
  return <WorkspaceDialog title="Weekly delivery schedule" subtitle={zonity.name}
    description="Times are in IST. Orders close 1 hour before each window."
    opener={opener} busy={action.working} onDismiss={onClose}
    actions={<>
      <button className="button button--secondary" type="button" disabled={action.working} onClick={onClose}>Close</button>
      <button className="button button--primary" type="submit" form="water-schedule"
        disabled={!draft || action.working || resource.refreshing}>Save schedule</button>
    </>}>
    <ResourceState {...resource} label="delivery schedule" />
    {current && <form id="water-schedule" className="water-schedule" onSubmit={event => { event.preventDefault(); void save(); }}>
      <section className="water-schedule__section" aria-label="Weekly windows">
        {current.weekly.map((window, index) => <fieldset className="water-schedule__window" key={index}>
          <legend>Weekly window {index + 1}</legend>
          <Hours hours={window} setHours={hours => change(schedule => ({
            ...schedule, weekly: schedule.weekly.map((row, i) => i === index ? { ...row, ...hours } : row),
          }))} />
          <div className="water-schedule__days" role="group" aria-label="Days of the week">
            {weekdayOrder.map(day => <label className="water-schedule__choice" key={day}>
              <input type="checkbox" checked={window.days.includes(day)} onChange={event => change(schedule => ({
                ...schedule, weekly: schedule.weekly.map((row, i) => i === index ? { ...row,
                  days: event.target.checked ? [...row.days, day] : row.days.filter(value => value !== day),
                } : row),
              }))} /> {weekdays[day]}</label>)}
          </div>
          <div className="water-schedule__actions">
            <label className="water-schedule__choice"><input type="checkbox" checked={window.enabled}
              onChange={event => change(schedule => ({ ...schedule,
                weekly: schedule.weekly.map((row, i) => i === index ? { ...row, enabled: event.target.checked } : row),
              }))} /> Enabled</label>
            <button type="button" className="button button--secondary" aria-label={`Remove weekly window ${index + 1}`}
              onClick={() => change(schedule => ({ ...schedule, weekly: schedule.weekly.filter((_, i) => i !== index) }))}>Remove</button>
          </div>
        </fieldset>)}
        <button type="button" className="button button--secondary"
          onClick={() => change(schedule => ({ ...schedule, weekly: [...schedule.weekly, { ...initialHours, days: [1], enabled: true }] }))}>Add weekly window</button>
      </section>
    </form>}
    <ActionFeedback {...action} workingLabel="Saving delivery schedule…" />
    {draft && action.error && <button type="button" className="button button--secondary"
      onClick={() => void resource.retry().then(result => { if (!result.error) { setDraft(undefined); action.clearFeedback(); } })}>
      Discard changes and reload schedule
    </button>}
  </WorkspaceDialog>;
}

function Hours({ hours, setHours }: { hours: { start: string; end: string }; setHours: (hours: { start: string; end: string }) => void }) {
  return <div className="water-schedule__hours">
    <label className="workspace-field">Start time<input type="time" className="workspace-input"
      required value={hours.start} onChange={event => setHours({ ...hours, start: event.target.value })} /></label>
    <label className="workspace-field">End time<input type="time" className="workspace-input"
      required value={hours.end} onChange={event => setHours({ ...hours, end: event.target.value })} /></label>
  </div>;
}

function validateSchedule(schedule: WaterSchedule) {
  const verify = (windows: { start: string; end: string }[], label: string) => {
    let end = "";
    for (const window of [...windows].sort((a, b) => a.start.localeCompare(b.start))) {
      if (!window.start || !window.end || window.start >= window.end) throw new Error(`${label}: enter an end time after the start time.`);
      if (end > window.start) throw new Error(`${label}: delivery windows overlap.`);
      end = window.end;
    }
  };
  if (schedule.weekly.some(window => !window.days.length)) throw new Error("Choose at least one day for each weekly window.");
  for (const window of schedule.weekly.filter(window => !window.enabled)) verify([window], "Weekly windows");
  for (const day of weekdayOrder) verify(schedule.weekly.filter(window => window.enabled && window.days.includes(day)), weekdays[day]);
}

type DeliveryRun = WaterDay["runs"][number];
const runKey = (run: DeliveryRun) => `${run.zonity.id}:${run.start}:${run.end}`;

export function WaterDeliveryDayView({ provider, date, setDate, canManage, onOrders }: {
  provider: string; date: string; setDate: (date: string) => void; canManage: boolean;
  onOrders: (run: WaterDay["runs"][number]) => void;
}) {
  const resource = useResource(signal => commerceAPI.waterDeliveryDay(provider, date, signal), {
    key: ["provider", "water-delivery-day", provider, date], staleTime: 0,
  });
  const action = useAction();
  const runs = resource.data?.runs;
  function changeWindow(run: DeliveryRun) {
    if (!run.can_change || !canManage || action.working || resource.refreshing) return;
    const key = runKey(run);
    const enabled = !!run.skipped;
    void action.run(() => commerceAPI.changeWaterDayWindow(provider, date, {
      zonity_id: run.zonity.id, start: run.start, end: run.end, enabled,
    }), async () => {
      resource.update(current => ({
        ...current, runs: current.runs.map(row => runKey(row) === key ? { ...row, scheduled: enabled, skipped: !enabled } : row),
      }));
      await resource.invalidate([["provider", "orders", provider], ["provider", "water-delivery-day", provider]], false, false);
      return resource.reconcile();
    }, enabled ? "Window restored for this date." : run.open_orders
      ? "Window turned off. Open orders will use the next available window."
      : "Window turned off for this date.", resource.retry, key);
  }
  function moveDate(days: number) {
    const next = new Date(date + "T12:00:00Z");
    next.setUTCDate(next.getUTCDate() + days);
    setDate(next.toISOString().slice(0, 10));
  }
  return <section className="water-schedule" aria-labelledby="water-delivery-heading">
    <h1 id="water-delivery-heading">Water Can delivery schedule</h1>
    <div className="water-schedule__date">
      <label className="workspace-field">Delivery date (IST)
        <input className="workspace-input" type="date" value={date} onChange={event => {
          if (/^\d{4}-\d{2}-\d{2}$/.test(event.target.value)) setDate(event.target.value);
        }} />
      </label>
      <div className="water-schedule__actions">
        <button className="button button--secondary" type="button" aria-label="Previous day" onClick={() => moveDate(-1)}>Previous</button>
        <button className="button button--secondary" type="button" aria-label="Next day" onClick={() => moveDate(1)}>Next</button>
        <button className="button button--secondary" type="button" onClick={() => setDate(todayInIndia())}>Today</button>
      </div>
      {canManage && <ResourceLink className="workspace-inline-link"
        href={`/provider/zonities?${new URLSearchParams({ provider_id: provider })}`}>Plan weekly schedule</ResourceLink>}
    </div>
    <ResourceState {...resource} label="delivery day" empty={runs?.length === 0 ? "No delivery windows or booked orders for this date." : undefined} />
    {!!runs?.length && <ol className="water-runs" aria-label="Delivery windows in time order">
      {runs.map(run => <li className="workspace-resource water-runs__row" key={runKey(run)}>
        <strong><time dateTime={run.start}>{deliveryTime(run)}</time></strong>
        <div><strong>{run.zonity.name}</strong><p className="workspace-muted">
          {run.zonity.distance_km === undefined ? "Distance unavailable" : `${new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(run.zonity.distance_km)} km to centre`}
        </p></div>
        <div><span>{run.orders} {run.orders === 1 ? "order" : "orders"} · {run.cans} {run.cans === 1 ? "can" : "cans"}</span>
          <p className="workspace-muted">
            {run.open_orders > 0 && `${run.open_orders} open`}
            {run.skipped && <>{run.open_orders > 0 && " · "}Off for this date</>}
            {!run.scheduled && !run.skipped && <>{run.open_orders > 0 && " · "}Booked window</>}
          </p>
        </div>
        <div className="water-schedule__actions">
          {run.orders > 0 && <button type="button" className="button button--secondary" aria-label={`View orders for ${run.zonity.name} at ${deliveryTime(run)}`} onClick={() => onOrders(run)}>View orders</button>}
          {canManage && run.can_change && <button type="button" className="button button--secondary"
            aria-disabled={action.working || resource.refreshing}
            aria-label={`${run.skipped ? "Turn on" : "Turn off"} window for ${run.zonity.name} at ${deliveryTime(run)}`}
            onClick={() => changeWindow(run)}>{run.skipped ? "Turn on" : "Turn off"}</button>}
        </div>
        <div className="water-runs__feedback">
          <ActionFeedback {...action.feedbackFor(runKey(run))} working={action.workingFor(runKey(run))}
            workingLabel="Saving window…" resourceReportsRefresh />
        </div>
      </li>)}
    </ol>}
  </section>;
}
