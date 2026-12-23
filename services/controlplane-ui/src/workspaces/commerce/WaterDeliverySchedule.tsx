import { useRef, useState, type RefObject } from "react";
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
  provider: string; zonity: Zonity; opener: HTMLButtonElement; onClose: () => void; onSaved?: () => void;
  fallbackFocus?: RefObject<HTMLElement>;
};

export function WaterScheduleEditor({ provider, zonity, opener, onClose, onSaved, fallbackFocus }: EditorProps) {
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
      onSaved?.();
    }, "Delivery schedule saved.");
  }
  return <WorkspaceDialog title="Delivery schedule" subtitle={zonity.name}
    description="Water Can · India Standard Time · Orders close 1 hour before each window."
    opener={opener} fallbackFocus={fallbackFocus} busy={action.working} onDismiss={onClose}
    actions={<>
      <button className="button button--secondary" type="button" disabled={action.working} onClick={onClose}>Close</button>
      <button className="button button--primary" type="submit" form="water-schedule"
        disabled={!draft || action.working || resource.refreshing}>Save schedule</button>
    </>}>
    <ResourceState {...resource} label="delivery schedule" />
    {current && <form id="water-schedule" className="water-schedule" onSubmit={event => { event.preventDefault(); void save(); }}>
      <label className="water-schedule__choice"><input type="checkbox" checked={current.enabled}
        disabled={action.working} onChange={event => change(schedule => ({ ...schedule, enabled: event.target.checked }))} /> Take scheduled orders</label>
      {!current.enabled && current.version > 0 && <p className="workspace-muted">
        {draft && resource.data?.enabled ? "Saving pauses new orders. Booked orders keep their windows." : "Paused. Booked orders keep their windows."}
      </p>}
      {!current.enabled && current.version === 0 && <p className="workspace-muted">Saving a paused schedule stops new orders for this Zonity until you enable it.</p>}
      <section className="water-schedule__section" aria-label="Weekly windows">
        <h3>Weekly windows</h3>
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
      <section className="water-schedule__section" aria-label="Date exceptions">
        <h3>Date exceptions</h3>
        <p className="workspace-muted">Close a date or replace that day’s weekly windows.</p>
        {current.exceptions.map((exception, index) => {
          const updateException = (update: (entry: typeof exception) => typeof exception) => change(schedule => ({
            ...schedule, exceptions: schedule.exceptions.map((entry, i) => i === index ? update(entry) : entry),
          }));
          return <fieldset className="water-schedule__window" key={index}>
            <legend>Date exception {index + 1}</legend>
            <label className="workspace-field">Date
              <input type="date" className="workspace-input" required value={exception.date}
                onChange={event => updateException(entry => ({ ...entry, date: event.target.value }))} />
            </label>
            <label className="workspace-field">Delivery that day
              <select className="workspace-input" value={exception.windows.length ? "custom" : "closed"}
                onChange={event => updateException(entry => ({ ...entry, windows: event.target.value === "custom" ? [initialHours] : [] }))}>
                <option value="closed">Closed all day</option><option value="custom">Custom windows</option>
              </select>
            </label>
            {exception.windows.map((window, row) => <div className="water-schedule__section" key={row}>
              <Hours hours={window} setHours={hours => updateException(entry => ({
                ...entry, windows: entry.windows.map((value, i) => i === row ? hours : value),
              }))} />
              <button type="button" className="button button--secondary" aria-label={`Remove custom window ${row + 1}`}
                onClick={() => updateException(entry => ({ ...entry, windows: entry.windows.filter((_, i) => i !== row) }))}>Remove window</button>
            </div>)}
            <div className="water-schedule__actions">
              {exception.windows.length > 0 && <button type="button" className="button button--secondary"
                onClick={() => updateException(entry => ({ ...entry, windows: [...entry.windows, initialHours] }))}>Add custom window</button>}
              <button type="button" className="button button--secondary" aria-label={`Remove date exception ${index + 1}`}
                onClick={() => change(schedule => ({ ...schedule, exceptions: schedule.exceptions.filter((_, i) => i !== index) }))}>Remove exception</button>
            </div>
          </fieldset>;
        })}
        <button type="button" className="button button--secondary"
          onClick={() => change(schedule => ({ ...schedule, exceptions: [...schedule.exceptions, { date: "", windows: [] }] }))}>Add date exception</button>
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
  const dates = new Set<string>();
  for (const exception of schedule.exceptions) {
    if (!exception.date || dates.has(exception.date)) throw new Error("Choose a different date for each exception.");
    dates.add(exception.date);
    verify(exception.windows, exception.date);
  }
}

export function WaterDeliveryDayView({ provider, date, setDate, canManage, onOrders }: {
  provider: string; date: string; setDate: (date: string) => void; canManage: boolean;
  onOrders: (run: WaterDay["runs"][number]) => void;
}) {
  const resource = useResource(signal => commerceAPI.waterDeliveryDay(provider, date, signal), {
    key: ["provider", "water-delivery-day", provider, date], staleTime: 0,
  });
  const heading = useRef<HTMLHeadingElement>(null);
  const [editor, setEditor] = useState<{ zone: Zonity; opener: HTMLButtonElement }>();
  const runs = resource.data?.runs;
  function moveDate(days: number) {
    const next = new Date(date + "T12:00:00Z");
    next.setUTCDate(next.getUTCDate() + days);
    setDate(next.toISOString().slice(0, 10));
  }
  return <section className="water-schedule" aria-labelledby="water-delivery-heading">
    <h1 id="water-delivery-heading" ref={heading} tabIndex={-1}>Water Can delivery schedule</h1>
    <div className="water-schedule__date">
      <label className="workspace-field">Delivery date
        <input className="workspace-input" type="date" value={date} onChange={event => {
          if (/^\d{4}-\d{2}-\d{2}$/.test(event.target.value)) setDate(event.target.value);
        }} />
      </label>
      <div className="water-schedule__actions">
        <button className="button button--secondary" type="button" aria-label="Previous day" onClick={() => moveDate(-1)}>Previous</button>
        <button className="button button--secondary" type="button" aria-label="Next day" onClick={() => moveDate(1)}>Next</button>
        <button className="button button--secondary" type="button" onClick={() => setDate(todayInIndia())}>Today</button>
      </div>
    </div>
    <p className="workspace-muted">India Standard Time · Straight-line distance from your saved location to each Zonity centre.</p>
    <ResourceState {...resource} label="delivery day" empty={runs?.length === 0 ? "No delivery windows or booked orders for this date." : undefined} />
    {!!runs?.length && <ol className="water-runs" aria-label="Delivery windows in time order">
      {runs.map(run => <li className="workspace-resource water-runs__row" key={`${run.zonity.id}:${run.start}:${run.end}`}>
        <strong><time dateTime={run.start}>{deliveryTime(run)}</time></strong>
        <div><strong>{run.zonity.name}</strong><p className="workspace-muted">
          {run.zonity.distance_km === undefined ? "Distance unavailable" : `${new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 }).format(run.zonity.distance_km)} km`}
        </p></div>
        <div><span>{run.orders} {run.orders === 1 ? "order" : "orders"} · {run.cans} {run.cans === 1 ? "can" : "cans"}</span>
          <p className="workspace-muted">{run.open_orders > 0 && `${run.open_orders} open`}{!run.scheduled && <>{run.open_orders > 0 && " · "}Booked window</>}</p>
        </div>
        <div className="water-schedule__actions">
          {run.orders > 0 && <button type="button" className="button button--secondary" aria-label={`View orders for ${run.zonity.name} at ${deliveryTime(run)}`} onClick={() => onOrders(run)}>View orders</button>}
          {canManage && <button type="button" className="button button--secondary" aria-label={`Edit delivery schedule for ${run.zonity.name}`}
            onClick={event => setEditor({ zone: run.zonity, opener: event.currentTarget })}>Edit schedule</button>}
        </div>
      </li>)}
    </ol>}
    {canManage && <ResourceLink className="workspace-inline-link"
      href={`/provider/zonities?${new URLSearchParams({ provider_id: provider })}`}>Zonities we serve</ResourceLink>}
    {editor && <WaterScheduleEditor provider={provider} zonity={editor.zone} opener={editor.opener} fallbackFocus={heading}
      onClose={() => setEditor(undefined)} onSaved={() => { void resource.reconcile(); }} />}
  </section>;
}
