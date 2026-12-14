import { Icon } from "../../components/Icon";
import type { ActiveMembership } from "../../lib/applicationAuth";
import { ResourceLink } from "../../platform/ResourceLink";
import { useCustomerCart } from "../commerce/useCustomerCart";
import { selectedMembership, useCustomerMemberships, type CustomerZonitySelection } from "./OfferingContext";
import "./cart-shortcut.css";

export function CartShortcut({ pathname, selection }: { pathname: string; selection: CustomerZonitySelection }) {
  const memberships = useCustomerMemberships();
  const membership = memberships.error ? undefined : selectedMembership(memberships.data?.memberships, selection);
  const current = pathname === "/app/cart";
  return membership ? <ZonityCartShortcut current={current} membership={membership} /> : <CartLink current={current} />;
}

function ZonityCartShortcut({ current, membership }: { current: boolean; membership: ActiveMembership }) {
  const { data, error } = useCustomerCart(membership.zone_id, membership.operator_account_id ?? "");
  const count = error ? 0 : data?.lines.reduce((total, line) => total + line.quantity, 0) ?? 0;
  return <CartLink current={current} count={count} />;
}

function CartLink({ current, count = 0 }: { current: boolean; count?: number }) {
  const label = count ? `Cart, ${count} ${count === 1 ? "item" : "items"}` : "Cart";
  return <ResourceLink className="workspace-icon-control workspace-header__icon-link customer-cart-shortcut" href="/app/cart" aria-label={label} title={label} aria-current={current ? "page" : undefined}>
    <Icon name="cart" />
    {count > 0 && <span className="customer-cart-shortcut__badge" aria-hidden="true">{count > 99 ? "99+" : count}</span>}
  </ResourceLink>;
}
