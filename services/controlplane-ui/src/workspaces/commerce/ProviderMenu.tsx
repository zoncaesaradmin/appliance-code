import { useState } from "react";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { ApiError } from "../../platform/api/transport";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, money, type MenuItem, type MenuProductUpdate } from "./api";
import { MenuProductEditor } from "./MenuProductEditor";
import { ProviderMenuZonities } from "./ProviderMenuZonities";
import type { ProviderZonitySearch } from "../provider/api/types";
import "./commerce.css";

type ProviderMenuScope = { provider: string; slug: string; zonities?: boolean; search?: ProviderZonitySearch };

export function ProviderMenu(props: ProviderMenuScope) {
  const base = `/provider/dashboard/${props.slug}`;
  return <section className="mobile-workspace__page offering-menu-stack">
    <header>
      <h1>{props.zonities ? "Zonities" : "Offering menu"}</h1>
      <nav className="offering-management-tabs" aria-label="Offering management">
        <ResourceLink href={`${base}/menu`} aria-current={!props.zonities ? "page" : undefined}>Menu</ResourceLink>
        <ResourceLink href={`${base}/zonities`} aria-current={props.zonities ? "page" : undefined}>Zonities</ResourceLink>
      </nav>
    </header>
    <ProviderMenuContent {...props} />
  </section>;
}

export function ProviderMenuContent({ provider, slug, zonities, search, offeringName }: ProviderMenuScope & { offeringName?: string }) {
  const resource = useResource(signal => commerceAPI.providerMenu(provider, slug, signal), { key: ["provider", "menu", provider, slug] });
  const [editor, setEditor] = useState<{ productID?: string }>();
  const action = useAction();
  const ItemHeading = offeringName ? "h3" : "h2";
  const products = new Map<string, MenuItem[]>();
  for (const item of resource.data ?? []) products.set(item.product_id, [...products.get(item.product_id) ?? [], item]);
  function save(input: MenuItem) {
    void action.run(() => commerceAPI.saveItem(input), saved => {
      if (resource.data) resource.setData([...resource.data.filter(item => item.id !== saved.id), saved].map(item => item.product_id === saved.product_id ? { ...item, name: saved.name, description: saved.description } : item));
    }, zonities ? "Zonities saved." : "Menu saved.", resource.retry);
  }
  function saveProduct(input: MenuProductUpdate) {
    void action.run(async () => {
      try {
        return await commerceAPI.saveProduct(input);
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) throw new Error("This item changed. Reopen it before saving again.");
        throw error;
      }
    }, ({ items }) => {
      const productID = items[0]?.product_id;
      resource.update(current => {
        const first = current.findIndex(item => item.product_id === productID);
        return first < 0 ? [...current, ...items]
          : [...current.slice(0, first), ...items, ...current.slice(first).filter(item => item.product_id !== productID)];
      });
      setEditor(undefined);
    }, "Menu saved.", resource.retry);
  }
  return <div className="offering-menu-stack">
    {(offeringName || (!zonities && resource.data)) && <div className="offering-menu-row">
      {offeringName && <h2>{offeringName}</h2>}
      {!zonities && resource.data && <div className="offering-menu-quantity provider-menu-actions">
        <span className="workspace-muted provider-menu-count">{products.size} {products.size === 1 ? "item" : "items"}</span>
        <button type="button" className="button button--primary"
          aria-label={offeringName ? `Add item to ${offeringName}` : undefined}
          onClick={() => setEditor({})} disabled={action.working || !!editor}>Add item</button>
      </div>}
    </div>}
    <ResourceState {...resource} label="offering menu" />
    {resource.data && (zonities ? <ProviderMenuZonities provider={provider} items={resource.data} saving={action.working} onSave={save} search={search} /> : <>
      {editor && !editor.productID && <MenuProductEditor provider={provider} slug={slug} heading={ItemHeading} disabled={action.working} onSave={saveProduct} onClose={() => setEditor(undefined)} />}
      {!!products.size && <ul className="offering-menu-list provider-menu-items">{[...products].map(([id, items]) => {
        const product = items.find(item => item.id === id) ?? items[0];
        if (editor?.productID === id) return <li key={id} className="offering-menu-product">
          <MenuProductEditor items={items} provider={provider} slug={slug} heading={ItemHeading} disabled={action.working} onSave={saveProduct} onClose={() => setEditor(undefined)} />
        </li>;
        return <li key={id} className="offering-menu-product">
          <div className="offering-menu-row"><div><ItemHeading>{product.name}</ItemHeading>{product.description && <p>{product.description}</p>}</div>
            <button type="button" className="button button--secondary" aria-label={`Edit item ${product.name}`}
              disabled={action.working || !!editor} onClick={() => setEditor({ productID: id })}>Edit item</button>
          </div>
          <ul className="offering-menu-list">{items.map(item => <li className="offering-menu-row" key={item.id}>
            <div><strong>{item.variant || "Standard"}</strong><div>{item.published ? "Published" : hasCoverage(item) ? "Paused" : "Set zonities to publish"}</div></div>
            <div className="offering-menu-quantity">
              <strong>{money(item.price_minor, item.currency)}</strong>
              <button type="button" className="button button--secondary" disabled={action.working || !!editor || !item.published && !hasCoverage(item)} onClick={() => save({ ...item, published: !item.published })}>{item.published ? "Pause" : "Publish"}</button>
            </div>
          </li>)}</ul>
        </li>;
      })}</ul>}
    </>)}
    {action.message && <p role="status">{action.message}</p>}
    {action.error && <p role="alert">{action.error}</p>}
  </div>;
}

function hasCoverage(item: MenuItem) {
  return item.has_coverage ?? Boolean(item.zonities?.length);
}
