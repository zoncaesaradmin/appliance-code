import { Icon } from "../../components/Icon";
import type { MembershipType } from "../../lib/applicationAuth";
import { ResourceLink } from "../../platform/ResourceLink";
import { ResourceState } from "../../platform/components/AsyncFeedback";
import { useCustomerMemberships, zonityKey } from "./OfferingContext";
import { customerMembershipStatusPath } from "./routes";
import "./account-pages.css";

export const membershipTypeLabels: Record<MembershipType, string> = { resident: "Resident", non_resident: "Non-resident" };

export function MembershipStatusShortcut({ pathname }: { pathname: string }) {
  const membership = useCustomerMemberships();
  const active = !membership.error && !!membership.data?.memberships.length;
  const label = active ? "Zonity membership status, active" : "Zonity membership status";
  return <ResourceLink
    className={`workspace-header__icon-link${active ? " customer-membership-shortcut--active" : ""}`}
    href={customerMembershipStatusPath}
    aria-current={pathname === customerMembershipStatusPath ? "page" : undefined}
    aria-label={label}
    title={label}
  >
    <Icon name={active ? "check-circle" : "connectivity"} />
  </ResourceLink>;
}

export function MembershipStatusPage() {
  const membership = useCustomerMemberships();
  const memberships = membership.data?.memberships;
  return <section className="mobile-workspace__page" aria-labelledby="membership-status-heading">
    <h1 id="membership-status-heading">Membership status</h1>
    <ResourceState {...membership} label="zonity memberships" />
    {!!memberships?.length && <div className="mobile-workspace__section">
      <table className="customer-membership-table" aria-labelledby="membership-status-heading">
        <thead><tr><th scope="col">Zonity</th><th scope="col">Membership type</th></tr></thead>
        <tbody>
          {memberships.map(item => <tr key={zonityKey(item)}>
            <th scope="row">{item.name}</th>
            <td>{item.membership_type ? membershipTypeLabels[item.membership_type] : <span className="workspace-muted">Unspecified</span>}</td>
          </tr>)}
        </tbody>
      </table>
    </div>}
    {memberships?.length === 0 && !membership.error && <p>You haven’t joined a zonity yet.</p>}
  </section>;
}
