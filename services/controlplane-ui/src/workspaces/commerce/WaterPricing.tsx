import { useLayoutEffect, useRef, useState, type FormEvent } from "react";
import { MoreZonities, ZonityChoiceButton } from "../../platform/components/ZonityPicker";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { ApiError } from "../../platform/api/transport";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, currencyScale, minorAmount, money, type MenuItem, type MenuPricingScope, type Zonity, type ZonityPriceOverride } from "./api";

export function WaterPricing({ provider, item, opener, onClose }: {
  provider: string;
  item?: MenuItem;
  opener: HTMLElement;
  onClose: () => void;
}) {
  const action = useAction();
  const variantName = item && (item.variant ? `${item.name} · ${item.variant}` : item.name);
  return <WorkspaceDialog title={item ? "Zonity prices" : "Customer pricing"} subtitle={variantName}
    opener={opener} onDismiss={onClose} busy={action.working}>
    {item ? <ZonityPricing provider={provider} item={item} action={action} onSaved={onClose} />
      : <CustomerPricing provider={provider} action={action} onSaved={onClose} />}
  </WorkspaceDialog>;
}

export function WaterOrderAdjustment({ provider, orderID, opener, onClose, onSaved }: {
  provider: string; orderID: string; opener: HTMLElement; onClose: () => void; onSaved: () => void;
}) {
  const action = useAction();
  return <WorkspaceDialog title="Customer adjustment" opener={opener} onDismiss={onClose} busy={action.working}>
    <RateEditor scope={{ provider_id: provider, order_id: orderID }} action={action} onSaved={onSaved} />
  </WorkspaceDialog>;
}

function CustomerPricing({ provider, action, onSaved }: {
  provider: string; action: ReturnType<typeof useAction>; onSaved: () => void;
}) {
  const [orderID, setOrderID] = useState("");
  const people = useResource(signal => commerceAPI.pricingCustomers(provider, signal),
    { key: ["provider", "water-pricing-customers", provider], staleTime: 0 });
  const matches = people.data?.customers ?? [];
  const selected = matches.find(customer => customer.order_id === orderID);
  return <>
    <ResourceState {...people} label="customers"
      empty={matches.length ? undefined : "Customers appear here after their first Water Can order."} />
    {!!matches.length && !people.error && <label className="workspace-field">Customer
      <select className="workspace-input" value={orderID} disabled={people.refreshing || action.working} onChange={event => {
        setOrderID(event.target.value);
        action.clearFeedback();
      }}>
        <option value="">Choose a customer</option>
        {matches.map(customer => <option key={customer.order_id} value={customer.order_id}>
          Order {customer.order_reference.slice(0, 8).toUpperCase()} · {new Date(customer.ordered_at).toLocaleDateString()} · {customer.currency}
        </option>)}
      </select>
    </label>}
    {selected && !people.error && <>
      {selected.fulfillment_details && <p>{selected.fulfillment_details}</p>}
      <RateEditor key={selected.order_id} scope={{ provider_id: provider, order_id: selected.order_id }} action={action}
        onSaved={onSaved} />
    </>}
  </>;
}

type PricingEditor = { provider: string; item: MenuItem; action: ReturnType<typeof useAction>; onSaved: () => void };

function zonityPriceName(price: ZonityPriceOverride) {
  return price.name || `Unavailable Zonity (${price.geo_zone_id})`;
}

const pricingZonitiesKey = (provider: string, item: string) => ["provider", "water-pricing-zonities", provider, item];

function ZonityPricing({ provider, item, action, onSaved }: PricingEditor) {
  // Undefined is the list, null is the add form, and a row opens its editor.
  const [editing, setEditing] = useState<ZonityPriceOverride | null>();
  const [selectedZone, setSelectedZone] = useState<Zonity>();
  const overridesKey = ["provider", "water-zonity-prices", provider, item.id];
  const overrides = useResource(signal => commerceAPI.zonityPriceOverrides(provider, item.id, signal),
    { key: overridesKey, staleTime: 0 });
  const rows = [...(overrides.data ?? [])].sort((first, second) => zonityPriceName(first).localeCompare(zonityPriceName(second)));
  const heading = useRef<HTMLHeadingElement>(null);
  const listAction = useRef<HTMLButtonElement>(null);
  const restore = useRef<string | null>();

  useLayoutEffect(() => {
    if (editing !== undefined) heading.current?.focus();
    else if (restore.current !== undefined) {
      listAction.current?.focus();
      restore.current = undefined;
    }
  }, [editing, selectedZone]);

  function complete() {
    void overrides.invalidate([overridesKey, pricingZonitiesKey(provider, item.id)], false);
    onSaved();
  }

  if (editing !== undefined) {
    const scope = editing && { provider_id: provider, item_id: item.id, geo_zone_id: editing.geo_zone_id };
    return <>
      <div><button className="button button--secondary" type="button" disabled={action.working} onClick={() => {
        action.clearFeedback();
        if (selectedZone) {
          setSelectedZone(undefined);
          return;
        }
        restore.current = editing?.geo_zone_id ?? null;
        setEditing(undefined);
      }}>{selectedZone ? "Back to Zonities" : "Back to prices"}</button></div>
      <h3 ref={heading} tabIndex={-1} className="water-price-edit-heading">{editing ? zonityPriceName(editing) : selectedZone?.name ?? "Choose a Zonity"}</h3>
      {editing && scope ? editing.editable
        ? <RateEditor scope={scope} action={action} onSaved={complete} />
        : <>
          <p>This override is inactive. You can remove it to use the base price.</p>
          <div><button className="button button--secondary" type="button" disabled={action.working}
            onClick={() => void action.run(() => commerceAPI.saveMenuPricing(scope, null), complete, "")}>Use base price</button></div>
          <ActionFeedback {...action} />
        </>
        : <AddZonityPrice provider={provider} item={item} action={action} onSaved={complete}
          selected={selectedZone} onSelect={setSelectedZone} />}
    </>;
  }

  return <>
    <p>Base price is {money(item.price_minor, item.currency)} per can.</p>
    <ResourceState {...overrides} label="Zonity prices" empty={rows.length === 0 ? "No Zonity price overrides yet." : undefined} />
    {!!rows.length && <div className="workspace-resource workspace-table-surface">
      <table className="workspace-table water-price-table" aria-label="Saved Zonity prices">
        <thead><tr><th scope="col">Zonity</th><th scope="col">Price</th></tr></thead>
        <tbody>{rows.map(price => <tr key={price.geo_zone_id}>
          <th scope="row"><button type="button" className="workspace-inline-link water-price-link"
            ref={restore.current === price.geo_zone_id ? listAction : undefined}
            aria-label={`Manage price for ${zonityPriceName(price)}`} disabled={!!overrides.error || overrides.refreshing}
            onClick={() => setEditing(price)}>{zonityPriceName(price)}</button></th>
          <td>{money(price.amount_minor, price.currency)}</td>
        </tr>)}</tbody>
      </table>
    </div>}
    <div><button type="button" className="button button--primary" disabled={!overrides.data || !!overrides.error || overrides.refreshing}
      ref={restore.current === null ? listAction : undefined} onClick={() => setEditing(null)}>Add Zonity price</button></div>
  </>;
}

function AddZonityPrice({ provider, item, action, onSaved, selected, onSelect }: PricingEditor & {
  selected?: Zonity; onSelect: (zone: Zonity) => void;
}) {
  const zones = useResource(signal => commerceAPI.pricingZonities(provider, item.id, 0, signal),
    { key: pricingZonitiesKey(provider, item.id), staleTime: 0 });
  const pageAction = useAction();
  const offset = zones.data?.zonities.length ?? 0;
  const hasMore = !!zones.data && offset < zones.data.total;
  const options = [...new Map(zones.data?.zonities.map(zone => [zone.id, zone])).values()];

  function loadMore() {
    void pageAction.run(() => commerceAPI.pricingZonities(provider, item.id, offset), next => {
      zones.update(current => current.zonities.length === offset
        ? { ...next, zonities: [...current.zonities, ...next.zonities] }
        : current);
    }, "");
  }

  if (selected) {
    return <RateEditor key={selected.id} scope={{ provider_id: provider, geo_zone_id: selected.id, item_id: item.id }}
      action={action} onSaved={onSaved} />;
  }

  return <>
    <ResourceState {...zones} label="Zonities" empty={offset === 0 ? "No Zonities available for a new price." : undefined} />
    {!!options.length && <ul className="offering-menu-list zonity-choice-list" aria-label="Zonities available for pricing">
      {options.map(zone => <li key={zone.id}>
        <ZonityChoiceButton zone={zone} disabled={!!zones.error || zones.refreshing} onSelect={() => onSelect(zone)} />
      </li>)}
    </ul>}
    {hasMore && <MoreZonities disabled={pageAction.working || !!zones.error || zones.refreshing} onClick={loadMore} />}
    <ActionFeedback {...pageAction} workingLabel="Loading more Zonities…" />
  </>;
}

function RateEditor({ scope, action, onSaved }: {
  scope: MenuPricingScope; action: ReturnType<typeof useAction>; onSaved: () => void;
}) {
  const customer = Boolean(scope.order_id);
  const rateScope = ["provider", customer ? "water-customer-rate" : "water-zonity-rate", scope.provider_id];
  const rate = useResource(async signal => {
    try {
      return await commerceAPI.menuPricing(scope, signal);
    } catch (error) {
      if (scope.geo_zone_id && error instanceof ApiError && error.status === 404)
        throw new ApiError(404, "This variant is unavailable for delivery in that Zonity.");
      throw error;
    }
  }, { key: [...rateScope, scope.order_id ?? null, scope.item_id ?? null, scope.geo_zone_id ?? null], staleTime: 0 });
  const data = rate.data;
  const scale = data ? currencyScale(data.currency) : 1;
  const adjustmentInput = useRef<HTMLInputElement>(null);
  useLayoutEffect(() => {
    // Keep the step base when React reapplies the saved default during a render.
    const input = adjustmentInput.current;
    if (input) input.defaultValue = input.value;
  });
  const disabled = action.working || rate.refreshing || Boolean(rate.error);
  function save(event?: FormEvent<HTMLFormElement>) {
    event?.preventDefault();
    if (!data || disabled) return;
    const value = event ? Number(new FormData(event.currentTarget).get("amount")) : null;
    void action.run(async () => {
      const minor = value === null ? null : minorAmount(value, scale);
      const amount = customer && minor === 0 ? null : minor;
      await commerceAPI.saveMenuPricing(scope, amount);
    }, () => {
      // Other orders may identify the same customer. Revalidate their rates when reopened.
      void rate.invalidate(customer ? [rateScope, ["provider", "orders", scope.provider_id]] : [rateScope], false);
      onSaved();
    }, "");
  }
  return <>
    <ResourceState {...rate} label={customer ? "customer adjustment" : "variant price in this Zonity"} />
    {data && <form key={data.amount_minor ?? "default"} className="offering-menu-stack" onSubmit={save}>
      {customer ? <p>This adjustment applies to open and future orders. Use a positive amount for a surcharge, a negative amount for a discount, or zero for standard pricing.</p>
        : data.default_price_minor !== undefined && <p>Base price is {money(data.default_price_minor, data.currency)} per can.</p>}
      <label className="workspace-field">{customer ? "Adjustment per can" : "Price per can"} ({data.currency})
        <input className="workspace-input" type="number" name="amount" required min={customer ? undefined : 0}
          step={customer ? 1 : 1 / scale} disabled={disabled}
          ref={customer ? adjustmentInput : undefined}
          defaultValue={data.amount_minor === null && !customer ? "" : (data.amount_minor ?? 0) / scale}
          onInput={customer ? ({ currentTarget: input }) => {
            // Use the edited amount as the step base so each step keeps its fractional part.
            input.defaultValue = input.value;
          } : undefined} />
      </label>
      <div className="workspace-actions">
        <button className="button button--primary" type="submit" disabled={disabled}>Save rate</button>
        {(customer || data.amount_minor !== null) && <button className="button button--secondary" type="button"
          disabled={disabled || data.amount_minor === null || (customer && data.amount_minor === 0)} onClick={() => save()}>
          {customer ? "Remove adjustment" : "Use base price"}
        </button>}
      </div>
    </form>}
    <ActionFeedback {...action} />
  </>;
}
