import { useLayoutEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { randomUUID } from "../../lib/randomUUID";
import { FeedbackMessage } from "../../platform/components/AsyncFeedback";
import type { MenuItem, MenuProductUpdate } from "./api";

type VariantDraft = {
  key: string;
  item?: MenuItem;
  name: string;
  price: string;
  currency: string;
};

function minorDigits(currency: string) {
  if (!/^[A-Z]{3}$/.test(currency)) return 2;
  return new Intl.NumberFormat(undefined, { style: "currency", currency }).resolvedOptions().maximumFractionDigits ?? 2;
}

function minorPrice(price: string, currency: string) {
  const parts = /^(\d+)(?:[.,](\d+))?$/.exec(price.trim());
  const digits = minorDigits(currency);
  if (!parts || (parts[2]?.length ?? 0) > digits) return undefined;
  const amount = Number(parts[1]) * 10 ** digits + Number((parts[2] ?? "").padEnd(digits, "0"));
  return Number.isSafeInteger(amount) && amount <= 1_000_000_000 ? amount : undefined;
}

export function MenuProductEditor({ items, provider, slug, heading: Heading, disabled, saving, feedback, onSave, onSaveVariant, onClose }: {
  items?: MenuItem[];
  provider: string;
  slug: string;
  heading: "h2" | "h3";
  disabled: boolean;
  saving: boolean;
  feedback?: ReactNode;
  onSave: (input: MenuProductUpdate) => void;
  onSaveVariant?: (input: MenuItem, onSaved: (saved: MenuItem) => void) => void;
  onClose: () => void;
}) {
  const item = items?.[0];
  const [creationID] = useState(() => item ? "" : randomUUID().replaceAll("-", ""));
  const nextKey = useRef(1);
  const [variants, setVariants] = useState<VariantDraft[]>(() => items?.map(variant => ({
    key: variant.id, item: variant, name: variant.variant || "Standard",
    price: String(variant.price_minor / 10 ** minorDigits(variant.currency)), currency: variant.currency
  })) ?? [{ key: "variant-0", name: "", price: "", currency: "INR" }]);
  const [error, setError] = useState("");
  const itemName = useRef<HTMLInputElement>(null);
  const savedVersions = new Map(items?.map(variant => [variant.id, variant.version]));
  const savedDraft = variants.flatMap(variant => variant.item ? [variant.item] : []);
  const changed = !!items && (items.length !== savedDraft.length ||
    savedDraft.some(variant => savedVersions.get(variant.id) !== variant.version));
  const blocked = disabled || changed;

  useLayoutEffect(() => {
    const input = itemName.current;
    if (input?.matches(":focus") && input.getBoundingClientRect().bottom > window.innerHeight / 2) {
      input.form?.scrollIntoView({ block: "start" });
    }
  }, []);

  function updateVariant(key: string, values: Partial<VariantDraft>) {
    setVariants(current => current.map(row => row.key === key ? { ...row, ...values } : row));
  }

  function addVariant() {
    const key = `variant-${nextKey.current++}`;
    setVariants(current => [...current, { key, name: "", price: "", currency: current[0].currency }]);
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (blocked) return;
    setError("");
    const data = new FormData(event.currentTarget);
    const name = String(data.get("name") ?? "").trim();
    if (!name) {
      setError("Enter an item name.");
      return;
    }
    const rows: MenuProductUpdate["variants"] = [];
    const names = new Set<string>();
    for (const variant of variants) {
      const variantName = variant.name.trim();
      if (!variantName) {
        setError("Enter a name for each variant.");
        return;
      }
      if (names.has(variantName.toLowerCase())) {
        setError("Give each variant a different name.");
        return;
      }
      const price = minorPrice(variant.price, variant.currency);
      if (price === undefined) {
        setError(`Enter a valid price for ${variantName}.`);
        return;
      }
      names.add(variantName.toLowerCase());
      rows.push({
        ...(variant.item ? { id: variant.item.id, version: variant.item.version } : {}),
        name: variantName, price_minor: price, currency: variant.currency
      });
    }
    onSave({
      ...(item ? { product_id: item.product_id } : { creation_id: creationID }),
      provider_id: provider, offering_slug: slug, name,
      description: String(data.get("description") ?? "").trim(), variants: rows
    });
  }

  return <form className={item ? "offering-menu-stack" : "offering-menu-product offering-menu-stack"} onSubmit={submit}>
    <Heading>{item ? "Edit item" : "Add item"}</Heading>
    <fieldset className="offering-menu-stack offering-menu-fields" disabled={blocked}>
      <label className="workspace-field">Item name
        <input ref={itemName} autoFocus className="workspace-input" name="name" defaultValue={item?.name} required maxLength={160} />
      </label>
      <label className="workspace-field">
        <span>Description <span className="workspace-muted">optional</span></span>
        <textarea className="workspace-input" name="description" defaultValue={item?.description} maxLength={2000} />
      </label>
      <fieldset className="offering-menu-stack offering-menu-fields">
        <legend>Variants</legend>
        {variants.map((variant, index) => <div className="provider-menu-variant-editor" role="group" aria-label={`Variant ${index + 1}`} key={variant.key}>
          <label className="workspace-field">Variant name
            <input autoFocus={!variant.item && index > 0} className="workspace-input" name="variant" value={variant.name}
              onChange={event => updateVariant(variant.key, { name: event.target.value })} required maxLength={80} />
          </label>
          <div className="offering-menu-price-fields">
            <label className="workspace-field">Price
              <input className="workspace-input" inputMode="decimal" name="price" value={variant.price}
                onChange={event => updateVariant(variant.key, { price: event.target.value })} required />
            </label>
            <label className="workspace-field">Currency
              <input className="workspace-input" value={variant.currency}
                onChange={event => updateVariant(variant.key, { currency: event.target.value.toUpperCase() })} required pattern="[A-Z]{3}" maxLength={3} />
            </label>
          </div>
          {variant.item && onSaveVariant && <VariantPublication item={variant.item} disabled={disabled} onToggle={next => {
            onSaveVariant(next, saved => updateVariant(variant.key, { item: saved }));
          }} />}
          {!variant.item && variants.length > 1 && <div>
            <button type="button" className="button button--secondary" aria-label={`Remove variant ${index + 1}`}
              onClick={() => setVariants(current => current.filter(row => row.key !== variant.key))}>Remove variant</button>
          </div>}
        </div>)}
        <div><button type="button" className="button button--secondary" onClick={addVariant}>Add Another Variant</button></div>
      </fieldset>
    </fieldset>
    <div className="workspace-actions">
      <button type="submit" className="button button--primary" disabled={blocked}>Save item</button>
      <button type="button" className="button button--secondary" onClick={onClose} disabled={saving}>Cancel</button>
    </div>
    {error && <FeedbackMessage tone="error">{error}</FeedbackMessage>}
    {changed ? <FeedbackMessage tone="error">This item changed. Reopen it before saving again.</FeedbackMessage> : feedback}
  </form>;
}

function VariantPublication({ item, disabled, onToggle }: {
  item: MenuItem;
  disabled: boolean;
  onToggle: (next: MenuItem) => void;
}) {
  const hasCoverage = item.has_coverage ?? Boolean(item.zonities?.length);
  return <div className="workspace-actions">
    <span className="workspace-muted">{item.published ? "Published" : hasCoverage ? "Paused" : "Set zonities to publish"}</span>
    <button type="button" className="button button--secondary" disabled={disabled || !item.published && !hasCoverage}
      onClick={() => onToggle({ ...item, published: !item.published })}>{item.published ? "Pause" : "Publish"}</button>
  </div>;
}
