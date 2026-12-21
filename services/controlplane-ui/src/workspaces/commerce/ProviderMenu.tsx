import { useLayoutEffect, useRef, useState } from "react";
import { Icon } from "../../components/Icon";
import { RowActionsMenu } from "../../components/RowActionsMenu";
import { ResourceLink } from "../../platform/ResourceLink";
import { ActionFeedback, ResourceState } from "../../platform/components/AsyncFeedback";
import { WorkspaceDialog } from "../../platform/components/WorkspaceDialog";
import { WorkspaceNavigation } from "../../platform/components/WorkspaceNavigation";
import { ApiError } from "../../platform/api/transport";
import { useAction, useResource } from "../../platform/useResource";
import { commerceAPI, money, type MenuItem, type MenuProductUpdate } from "./api";
import { MenuProductEditor } from "./MenuProductEditor";
import { ProviderMenuZonities } from "./ProviderMenuZonities";
import { WaterPricing } from "./WaterPricing";
import type { ProviderZonitySearch } from "../provider/api/types";
import "./commerce.css";

type ProviderMenuScope = { provider: string; slug: string; zonities?: boolean; search?: ProviderZonitySearch };

export function ProviderMenu(props: ProviderMenuScope) {
  const base = `/provider/dashboard/${props.slug}`;
  return <section className="workspace-page">
    <div className="workspace-section">
      <h1>{props.zonities ? "Zonities" : "Offering menu"}</h1>
      <WorkspaceNavigation label="Offering management" placement="inline" pathname={`${base}/${props.zonities ? "zonities" : "menu"}`}
        destinations={[{ label: "Menu", path: `${base}/menu` }, { label: "Zonities", path: `${base}/zonities` }]} />
    </div>
    <ProviderMenuContent {...props} />
  </section>;
}

export function ProviderMenuContent({ provider, slug, zonities, search, offeringName, catalogUnconfirmed }: ProviderMenuScope & {
  offeringName?: string; catalogUnconfirmed?: boolean;
}) {
  const resource = useResource(signal => commerceAPI.providerMenu(provider, slug, signal), { key: ["provider", "menu", provider, slug] });
  const [editor, setEditor] = useState<{ productID?: string }>();
  const editorOpener = useRef<HTMLButtonElement | null>(null);
  const [expanded, setExpanded] = useState<Set<string>>(() => new Set());
  const [pendingDelete, setPendingDelete] = useState<{ id: string; name: string; opener: HTMLButtonElement | null }>();
  const [zonityPrice, setZonityPrice] = useState<{ item: MenuItem; opener: HTMLButtonElement }>();
  const [customerPrices, setCustomerPrices] = useState<HTMLButtonElement>();
  const [customerPricingMessage, setCustomerPricingMessage] = useState("");
  const deleteCancel = useRef<HTMLButtonElement>(null);
  const menuHeader = useRef<HTMLElement>(null);
  const action = useAction();
  const stale = !!resource.error || !!resource.refreshing || !!catalogUnconfirmed;
  const feedback = <ActionFeedback {...action} />;
  useLayoutEffect(() => {
    if (editor || !editorOpener.current) return;
    const opener = editorOpener.current;
    editorOpener.current = null;
    if (document.activeElement !== document.body) return;
    const target = opener.isConnected && !opener.disabled ? opener : menuHeader.current;
    target?.focus();
  }, [editor]);

  function openEditor(next: { productID?: string }, opener: HTMLButtonElement | null) {
    editorOpener.current = opener;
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
  function confirmDelete() {
    if (!pendingDelete || stale || action.working || !products.has(pendingDelete.id)) return;
    const { id } = pendingDelete;
    void action.run(() => commerceAPI.deleteProduct(provider, slug, id), () => {
      resource.update(current => current.filter(item => item.product_id !== id));
      setPendingDelete(undefined);
    }, "Item deleted.", resource.retry);
  }
  function dismissDelete() {
    setPendingDelete(undefined);
    action.clearFeedback();
  }
  return <div className="offering-menu-stack">
    {(offeringName || (!zonities && resource.data)) && <header ref={menuHeader} tabIndex={-1}
      aria-label={offeringName ? `${offeringName} menu` : "Offering menu"} className="offering-menu-row provider-menu-card__header">
      {offeringName && <h2>{offeringName}</h2>}
      {!zonities && resource.data && <div className="workspace-actions provider-menu-actions">
        <span className="workspace-muted provider-menu-count">{products.size} {products.size === 1 ? "item" : "items"}</span>
        {slug === "water-can" && <button type="button" className="button button--secondary" disabled={stale || action.working || !!editor}
          onClick={event => setCustomerPrices(event.currentTarget)}>Customer pricing</button>}
        <button type="button" className="button button--primary"
          aria-label={offeringName ? `Add item to ${offeringName}` : undefined}
          onClick={event => openEditor({}, event.currentTarget)} disabled={stale || action.working || !!editor}>Add item</button>
      </div>}
    </header>}
    {slug === "water-can" && !zonities && <ActionFeedback message={customerPricingMessage} />}
    <ResourceState {...resource} label="offering menu"
      empty={!zonities && resource.data?.length === 0 ? "No menu items yet." : undefined} />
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
            <RowActionsMenu workspace label={`Actions for ${product.name}`} actions={[
              { id: "edit", label: "Edit", disabled: stale || action.working || !!editor, onSelect: opener => openEditor({ productID: id }, opener) },
              { id: "delete", label: "Delete item", danger: true, disabled: stale || action.working || !!editor,
                onSelect: opener => { action.clearFeedback(); setPendingDelete({ id, name: product.name, opener }); } }
            ]} />
          </div>
          <div id={detailsID} className="provider-menu-item__details" hidden={!isExpanded}>
            {product.description && <p>{product.description}</p>}
            <ul className="offering-menu-list" aria-label={`${product.name} variants`}>
              {items.map(item => <li key={item.id} className="offering-menu-row">
                <span>{item.variant || "Standard"}{!item.published && <span className="workspace-muted"> · Paused</span>}</span>
                <strong>{money(item.price_minor, item.currency)}</strong>
                {slug === "water-can" && <button type="button" className="button button--secondary"
                  aria-label={`Zonity price for ${item.name} · ${item.variant || "Standard"}`}
                  disabled={stale || action.working || !!editor}
                  onClick={event => setZonityPrice({ item, opener: event.currentTarget })}>Zonity price</button>}
              </li>)}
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
    {!editor && !pendingDelete && feedback}
    {zonityPrice && <WaterPricing provider={provider} item={zonityPrice.item}
      opener={zonityPrice.opener} onClose={() => setZonityPrice(undefined)} />}
    {customerPrices && <WaterPricing provider={provider} opener={customerPrices} onClose={() => setCustomerPrices(undefined)}
      onAdjustmentSaved={setCustomerPricingMessage} />}
    {pendingDelete && <WorkspaceDialog title="Delete menu item?" size="compact" opener={pendingDelete.opener}
      fallbackFocus={menuHeader} initialFocus={deleteCancel} busy={action.working} onDismiss={dismissDelete}
      description={<>This will delete <strong>{pendingDelete.name}</strong> and all its variants.</>}
      actions={<>
        <button type="button" className="button button--danger" disabled={stale || action.working || !products.has(pendingDelete.id)} onClick={confirmDelete}>Delete item</button>
        <button type="button" className="button button--secondary" ref={deleteCancel} disabled={action.working} onClick={dismissDelete}>Cancel</button>
      </>}>
      <ActionFeedback {...action} workingLabel="Deleting item…" />
      {resource.error && <ResourceState {...resource} label="offering menu" />}
    </WorkspaceDialog>}
  </div>;
}
