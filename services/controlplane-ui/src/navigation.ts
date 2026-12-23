import type { IconName } from "./components";
import type { Session } from "./types";

export type ModeFeature = {
  label: string;
  path: string;
  description: string;
  icon: IconName;
  /** When set, the feature is shown only if this capability is enabled. */
  requiredCapability?: string;
};

export type Mode = {
  id: string;
  label: string;
  shortLabel: string;
  icon: IconName;
  defaultPath: string;
  features: ModeFeature[];
  visibleWhen: (context: NavigationContext) => boolean;
};

export type NavigationContext = {
  session: Pick<Session, "permissions" | "username">;
  capabilities?: string[];
  workspace?: "provider";
};

const ADMIN_USERNAMES = new Set(["admin", "administrator"]);
const ADMIN_PERMISSION_MARKERS = new Set([
  "audit.export",
  "audit.read",
  "roles.create",
  "roles.delete",
  "system.operate",
  "operators.create",
  "operators.disable"
]);

function alwaysVisible(): boolean {
  return true;
}

export function isSystemAdministrator(session: NavigationContext["session"]): boolean {
  const username = session.username.trim().toLowerCase();
  if (ADMIN_USERNAMES.has(username)) {
    return true;
  }
  return session.permissions.some((permission) =>
    ADMIN_PERMISSION_MARKERS.has(permission.trim().toLowerCase())
  );
}

/** Application-facing operator sessions are identified by their service
 * network permission; appliance administrators are handled separately. */
export function isOperatorUser(session: NavigationContext["session"]): boolean {
  return !isSystemAdministrator(session) && session.permissions.some(
    (permission) => permission.trim().toLowerCase() === "providers.manage"
  );
}

export const MODES: Mode[] = [
  {
    id: "provider",
    label: "Provider",
    shortLabel: "PV",
    icon: "manage",
    defaultPath: "/provider",
    features: [],
    visibleWhen: (context) => context.workspace === "provider"
  },
  {
    id: "operator",
    label: "Operator",
    shortLabel: "OP",
    icon: "admin",
    defaultPath: "/operator",
    features: [
      { label: "Providers", path: "/operator/providers", description: "Review active provider profiles", icon: "admin" },
      { label: "Access requests", path: "/operator/providers/requests", description: "Review provider access requests", icon: "admin" },
      { label: "Catalog", path: "/operator/offerings", description: "Set product and service availability", icon: "manage" },
      { label: "Advertisements", path: "/operator/advertisements", description: "Publish advertisements for selected Zonities", icon: "manage" },
      { label: "Operator users", path: "/operator/users", description: "Create and manage operator users", icon: "admin" },
      { label: "Outreach", path: "/operator/outreach", description: "Send audited customer outreach", icon: "status" }
    ],
    // Local sessions that are not appliance administrators belong to the
    // operator workspace. The administrator shell remains a separate product
    // surface for the bootstrap/system administrator.
    visibleWhen: (context) => context.workspace !== "provider" && isOperatorUser(context.session)
  },
  {
    id: "home",
    label: "Home",
    shortLabel: "HM",
    icon: "home",
    defaultPath: "/home",
    features: [],
    visibleWhen: alwaysVisible
  },
  {
    id: "manage",
    label: "Manage",
    shortLabel: "MG",
    icon: "manage",
    defaultPath: "/manage/files",
    features: [
      {
        label: "Files",
        path: "/manage/files",
        description: "Upload and browse named appliance file spaces",
        icon: "files"
      },
      {
        label: "Videos",
        path: "/manage/videos",
        description: "Upload, browse, and play videos on this appliance",
        icon: "video",
        requiredCapability: "video"
      },
      {
        label: "Artifacts",
        path: "/manage/artifacts",
        description: "Artifact catalog, registry grants, and API-token access",
        icon: "artifacts"
      },
      {
        label: "AI Chat",
        path: "/manage/ai-chat",
        description: "Open the appliance-hosted chat workspace",
        icon: "analyze",
        requiredCapability: "inference"
      }
    ],
    visibleWhen: alwaysVisible
  },
  {
    id: "admin",
    label: "Admin",
    shortLabel: "AD",
    icon: "admin",
    defaultPath: "/admin/system-status",
    features: [
      {
        label: "System Status",
        path: "/admin/system-status",
        description: "Version, readiness, and appliance identity",
        icon: "status"
      },
      {
        label: "Metadata",
        path: "/admin/metadata-bundle",
        description: "Install and roll back signed appliance metadata bundles",
        icon: "profiles"
      },
      {
        label: "Profiles",
        path: "/admin/profiles",
        description: "Activate profiles from the active metadata bundle",
        icon: "profiles"
      },
      {
        label: "Licensing",
        path: "/admin/licensing",
        description: "License and entitlement management",
        icon: "license"
      },
      {
        label: "Host Services",
        path: "/admin/host-services",
        description: "Configure this host: mDNS and management Wi-Fi AP",
        icon: "status"
      },
      {
        label: "Backup & Restore",
        path: "/admin/backup-restore",
        description: "Export and import configuration; inspect system-backup readiness",
        icon: "status"
      },
      {
        label: "Customer Outreach",
        path: "/operator/outreach",
        description: "Send audited, opted-in Zonity onboarding messages",
        icon: "status"
      },
      {
        label: "Control-plane Users",
        path: "/admin/users",
        description: "Create and manage appliance control-plane users",
        icon: "admin"
      },
      {
        label: "AI Services",
        path: "/admin/ai-services",
        description: "Inspect the inference runtime and manage installed models",
        icon: "analyze",
        requiredCapability: "inference"
      },
      {
        label: "LAN Services",
        path: "/admin/lan-services",
        description: "Manage LAN DNS records for the appliance zone",
        icon: "dns"
      }
    ],
    visibleWhen: (context) => context.workspace !== "provider" && isSystemAdministrator(context.session)
  }
];

export function visibleModes(context: NavigationContext): Mode[] {
  return MODES.filter((mode) => mode.visibleWhen(context));
}

export function visibleFeatures(mode: Mode, capabilities: string[] = []): ModeFeature[] {
  return mode.features.filter(
    (feature) =>
      !feature.requiredCapability || capabilities.includes(feature.requiredCapability)
  );
}

export function currentMode(pathname: string, modes: Mode[] = MODES): Mode {
  return (
    modes.find((mode) => pathname === mode.defaultPath || pathname.startsWith(`/${mode.id}/`)) ??
    modes.find((mode) => mode.id === "home") ??
    modes[0] ??
    MODES[0]
  );
}

export function modeUsesFeatureSelector(mode: Mode): boolean {
  return mode.features.length > 0;
}
