import { useState, type FormEvent } from "react";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { ApiError } from "../../platform/api/transport";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, currencyScale, minorAmount, money, type MenuItem, type MenuPricingScope } from "./api";

export function WaterPricing({ provider, target, opener, onClose }: {
  provider: string;
  target: { item: MenuItem } | { orderID: string };
  opener: HTMLElement;
  onClose: () => void;
}) {
  const action = useAction();
  return <WorkspaceDialog title={"item" in target ? `Zonity price · ${target.item.name}${target.item.variant ? ` · ${target.item.variant}` : ""}` : "Customer adjustment"}
    opener={opener} onDismiss={onClose} busy={action.working}>
    {"item" in target ? <ZonityPricing provider={provider} item={target.item} action={action} />
      : <RateEditor scope={{ provider_id: provider, order_id: target.orderID }} action={action} />}
  </WorkspaceDialog>;
}

function ZonityPricing({ provider, item, action }: { provider: string; item: MenuItem; action: ReturnType<typeof useAction> }) {
  const [search, setSearch] = useState("");
  const [zone, setZone] = useState("");
  const zones = useResource(signal => commerceAPI.pricingZonities(provider, search, signal), { key: ["provider", "pricing-zonities", provider, search] });
  return <>
    <form className="offering-menu-stack" onSubmit={event => {
      event.preventDefault();
      setSearch(String(new FormData(event.currentTarget).get("query")).trim());
      setZone("");
      action.clearFeedback();
    }}>
      <label className="workspace-field">Find a Zonity
        <input className="workspace-input" type="search" name="query" maxLength={120} disabled={action.working} />
      </label>
      <div><button type="submit" className="button button--secondary" disabled={action.working}>Search</button></div>
    </form>
    <ResourceState {...zones} label="Zonities" empty={zones.data?.zonities.length === 0 ? "No matching Zonities." : undefined} />
    {!!zones.data?.zonities.length && !zones.error && <label className="workspace-field">Zonity
      <select className="workspace-input" value={zone} disabled={action.working || zones.refreshing} onChange={event => {
        setZone(event.target.value);
        action.clearFeedback();
      }}>
        <option value="">Choose a Zonity</option>
        {zones.data.zonities.map(entry => <option key={entry.id} value={entry.id}>{entry.name}</option>)}
      </select>
    </label>}
    {zones.data && zones.data.total > zones.data.zonities.length && <p>Refine your search to find other Zonities.</p>}
    {zone && <RateEditor key={zone} scope={{ provider_id: provider, geo_zone_id: zone, item_id: item.id }} action={action} />}
  </>;
}

function RateEditor({ scope, action }: { scope: MenuPricingScope; action: ReturnType<typeof useAction> }) {
  const rate = useResource(async signal => {
    try {
      return await commerceAPI.menuPricing(scope, signal);
    } catch (error) {
      if (scope.geo_zone_id && error instanceof ApiError && error.status === 404)
        throw new ApiError(404, "This variant is unavailable for delivery in that Zonity.");
      throw error;
    }
  }, { key: ["provider", "water-rate", scope.provider_id, scope.order_id ?? null, scope.item_id ?? null, scope.geo_zone_id ?? null], staleTime: 0 });
  const data = rate.data;
  const customer = Boolean(scope.order_id);
  const scale = data ? currencyScale(data.currency) : 1;
  const disabled = action.working || rate.refreshing || Boolean(rate.error);
  function save(event?: FormEvent<HTMLFormElement>) {
    event?.preventDefault();
    if (!data || disabled) return;
    const value = event ? Number(new FormData(event.currentTarget).get("amount")) : null;
    void action.run(async () => {
      const minor = value === null ? null : minorAmount(value, scale);
      const amount = customer && minor === 0 ? null : minor;
      await commerceAPI.saveMenuPricing(scope, amount);
      return amount;
    }, amount => rate.update(current => ({ ...current, amount_minor: amount })), "Rate saved for future orders.");
  }
  return <>
    <ResourceState {...rate} label={customer ? "customer adjustment" : "variant price in this Zonity"} />
    {data && <form key={data.amount_minor ?? "default"} className="offering-menu-stack" onSubmit={save}>
      {customer ? <p>Enter a positive amount for a surcharge or a negative amount for a discount on future orders.</p>
        : data.default_price_minor !== undefined && <p>Supplier default is {money(data.default_price_minor, data.currency)} per can.</p>}
      <label className="workspace-field">{customer ? "Adjustment per can" : "Price per can"} ({data.currency})
        <input className="workspace-input" type="number" name="amount" required min={customer ? undefined : 0}
          step={1 / scale} defaultValue={data.amount_minor === null ? "" : data.amount_minor / scale} disabled={disabled} />
      </label>
      <div className="workspace-actions">
        <button className="button button--primary" type="submit" disabled={disabled}>Save rate</button>
        {data.amount_minor !== null && <button className="button button--secondary" type="button" disabled={disabled} onClick={() => save()}>
          {customer ? "Remove adjustment" : "Use supplier default"}
        </button>}
      </div>
    </form>}
    <ActionFeedback {...action} />
  </>;
}
