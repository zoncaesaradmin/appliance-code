import { useState } from "react";
import { Icon } from "../../components/Icon";
import { RowActionsMenu } from "../../components/RowActionsMenu";
import { ResourceLink } from "../../platform/ResourceLink";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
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

export function ProviderMenuContent({ provider, slug, zonities, search, offeringName, catalogUnconfirmed }: ProviderMenuScope & {
  offeringName?: string; catalogUnconfirmed?: boolean;
}) {
  const resource = useResource(signal => commerceAPI.providerMenu(provider, slug, signal), { key: ["provider", "menu", provider, slug] });
  const [editor, setEditor] = useState<{ productID?: string }>();
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const action = useAction();
  const stale = !!resource.error || !!resource.refreshing || !!catalogUnconfirmed;
  const feedback = <ActionFeedback {...action} />;
  function openEditor(next: { productID?: string }) {
    action.clearFeedback();
    setEditor(next);
  }
  function closeEditor() {
    action.clearFeedback();
    setEditor(undefined);
  }
  const ItemHeading = offeringName ? "h3" : "h2";
  const products = new Map<string, MenuItem[]>();
  for (const item of resource.data ?? []) products.set(item.product_id, [...products.get(item.product_id) ?? [], item]);
  const missingEditorItem = !!editor?.productID && !!resource.data && !products.has(editor.productID);
  function save(input: MenuItem, onSaved?: (saved: MenuItem) => void) {
    void action.run(() => commerceAPI.saveItem(input), saved => {
      resource.update(current => current.map(item => {
        if (item.id === saved.id) return saved;
        return item.product_id === saved.product_id ? { ...item, name: saved.name, description: saved.description } : item;
      }));
      onSaved?.(saved);
    }, zonities ? "Zonities saved." : "Menu saved.", resource.retry);
  }
  function saveProduct(input: MenuProductUpdate) {
    void action.run(async () => {
      try {
        return await commerceAPI.saveProduct(input);
      } catch (error) {
        if (error instanceof ApiError && error.status === 409) throw new ApiError(409, "This item changed. Reopen it before saving again.");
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
  function deleteProduct(id: string, name: string) {
    if (!window.confirm(`Delete ${name} and all its variants?`)) return;
    void action.run(() => commerceAPI.deleteProduct(provider, slug, id), () => {
      resource.update(current => current.filter(item => item.product_id !== id));
    }, "Item deleted.", resource.retry);
  }
  return <div className="offering-menu-stack">
    {(offeringName || (!zonities && resource.data)) && <header className="offering-menu-row provider-menu-card__header">
      {offeringName && <h2>{offeringName}</h2>}
      {!zonities && resource.data && <div className="offering-menu-quantity provider-menu-actions">
        <span className="workspace-muted provider-menu-count">{products.size} {products.size === 1 ? "item" : "items"}</span>
        <button type="button" className="button button--primary"
          aria-label={offeringName ? `Add item to ${offeringName}` : undefined}
          onClick={() => openEditor({})} disabled={stale || action.working || !!editor}>Add item</button>
      </div>}
    </header>}
    <ResourceState {...resource} label="offering menu" />
    {resource.data && (zonities ? <ProviderMenuZonities provider={provider} items={resource.data} saving={stale || action.working} onSave={save} search={search} /> : <>
      {editor && !editor.productID && <MenuProductEditor provider={provider} slug={slug} heading={ItemHeading}
        disabled={stale || action.working} saving={action.working} feedback={feedback} onSave={saveProduct} onClose={closeEditor} />}
      {missingEditorItem && <div className="workspace-feedback" role="alert">
        <p>This item is no longer in the menu.</p>
        <button type="button" className="button button--secondary" onClick={closeEditor}>Close editor</button>
      </div>}
      {!!products.size && <ul className="offering-menu-list provider-menu-items" aria-label={offeringName ? `${offeringName} items` : "Menu items"}>{[...products].map(([id, items]) => {
        const product = items.find(item => item.id === id) ?? items[0];
        const editing = editor?.productID === id;
        const editorID = `menu-editor-${provider}-${slug}-${id}`;
        const detailsID = `menu-details-${provider}-${slug}-${id}`;
        const isExpanded = expanded.has(id);
        const prices = items.filter(item => item.currency === product.currency).map(item => item.price_minor);
        const minimum = prices.reduce((lowest, price) => Math.min(lowest, price), product.price_minor);
        const from = prices.some(price => price > minimum);
        return <li key={id} className="provider-menu-item-entry">
          <div className="provider-menu-item">
            <button type="button" className="provider-menu-item__summary" aria-expanded={isExpanded} aria-controls={detailsID}
              onClick={() => setExpanded(current => { const next = new Set(current); if (next.has(id)) next.delete(id); else next.add(id); return next; })}>
              <span className="provider-menu-item__icon"><Icon name="artifacts" /></span>
              <span className="provider-menu-item__name" title={product.name}>{product.name}</span>
              <span className="provider-menu-item__price">{from && <span className="sr-only">From </span>}{money(minimum, product.currency)}{from && <span aria-hidden="true">+</span>}</span>
            </button>
            <RowActionsMenu label={`Actions for ${product.name}`} actions={[
              { id: "edit", label: "Edit", disabled: stale || action.working || !!editor, onSelect: () => openEditor({ productID: id }) },
              { id: "delete", label: "Delete item", disabled: stale || action.working || !!editor, onSelect: () => deleteProduct(id, product.name) }
            ]} />
          </div>
          <div id={detailsID} className="provider-menu-item__details" hidden={!isExpanded}>
            {product.description && <p>{product.description}</p>}
            <ul className="offering-menu-list" aria-label={`${product.name} variants`}>
              {items.map(item => <li key={item.id} className="offering-menu-row"><span>{item.variant || "Standard"}{!item.published && <span className="workspace-muted"> · Paused</span>}</span><strong>{money(item.price_minor, item.currency)}</strong></li>)}
            </ul>
          </div>
          {items.some(item => !item.published) && <p className="workspace-muted">Some variants are paused. Edit the item to publish them.</p>}
          {editing && <div id={editorID} className="offering-menu-product">
            <MenuProductEditor items={items} provider={provider} slug={slug} heading={ItemHeading} disabled={stale || action.working}
              saving={action.working} feedback={feedback} onSave={saveProduct} onSaveVariant={save} onClose={closeEditor} />
          </div>}
        </li>;
      })}</ul>}
    </>)}
    {!editor && feedback}
  </div>;
}
