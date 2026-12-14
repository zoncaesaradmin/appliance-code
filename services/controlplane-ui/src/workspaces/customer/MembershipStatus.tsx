import { Icon } from "../../components/Icon";
import type { MembershipType } from "../../lib/applicationAuth";
import { ResourceLink } from "../../platform/ResourceLink";
import { useCustomerMemberships } from "./OfferingContext";
import { customerMembershipStatusPath } from "./routes";
import "./account-pages.css";

export const membershipTypeLabels: Record<MembershipType, string> = { resident: "Resident", non_resident: "Non-resident" };

export function MembershipStatusShortcut({ pathname }: { pathname: string }) {
  const membership = useCustomerMemberships();
  const active = !membership.error && !!membership.data?.memberships.length;
  const label = active ? "Zonity membership status, active" : "Zonity membership status";
  return <ResourceLink
    className={`workspace-icon-control workspace-header__icon-link${active ? " customer-membership-shortcut--active" : ""}`}
    href={customerMembershipStatusPath}
    aria-current={pathname === customerMembershipStatusPath ? "page" : undefined}
    aria-label={label}
    title={label}
  >
    <Icon name={active ? "check-circle" : "connectivity"} />
  </ResourceLink>;
}
