import type { AddProviderMemberRequest } from "./api/types";

export const providerRoleLabels = {
  "provider-admin": "Admin",
  "provider-operator": "Staff",
  "provider-viewer": "Viewer"
} satisfies Record<AddProviderMemberRequest["role"], string>;

export function providerRoleLabel(role?: string) {
  return role && Object.hasOwn(providerRoleLabels, role) ? providerRoleLabels[role as keyof typeof providerRoleLabels] : undefined;
}
