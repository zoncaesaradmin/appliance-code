import type React from "react";
import { HostServicesPage } from "../workspaces/console/HostServicesPage";
import { SystemStatusPage } from "../workspaces/console/SystemStatusPage";
import { LicensingPage } from "../workspaces/console/LicensingPage";
import { ProfilesPage } from "../workspaces/console/ProfilesPage";
import { MetadataBundlePage } from "../workspaces/console/MetadataBundlePage";
import { DNSPage } from "./DNSPage";
import { BackupRestorePage } from "./BackupRestorePage";
import { ControlPlaneUsersPage } from "./ControlPlaneUsersPage";

export function AdminPage(props: { pathname: string; capabilities: string[] }): React.JSX.Element {
  const isProfiles = props.pathname === "/admin/profiles" || props.pathname.startsWith("/admin/profiles/");
  const isMetadata =
    props.pathname === "/admin/metadata-bundle" || props.pathname.startsWith("/admin/metadata-bundle/");
  const isLicensing =
    props.pathname === "/admin/licensing" || props.pathname.startsWith("/admin/licensing/");
  const isHostServices =
    props.pathname === "/admin/host-services" || props.pathname.startsWith("/admin/host-services/");
  const isLANServices =
    props.pathname === "/admin/lan-services" || props.pathname.startsWith("/admin/lan-services/");
  const isOperatorUsers = props.pathname === "/admin/users" || props.pathname.startsWith("/admin/users/");


  if (isProfiles) {
    return <ProfilesPage />;
  }
  if (isMetadata) {
    return <MetadataBundlePage />;
  }
  if (isLicensing) {
    return <LicensingPage />;
  }
  if (isHostServices) {
    return <HostServicesPage pathname={props.pathname} />;
  }
  if (isLANServices) {
    return <DNSPage />;
  }
  if (isOperatorUsers) {
    return <ControlPlaneUsersPage pathname={props.pathname} />;
  }
  if (props.pathname.startsWith("/admin/backup-restore")) {
    return <BackupRestorePage pathname={props.pathname} />;
  }
  return <SystemStatusPage pathname={props.pathname} capabilities={props.capabilities} />;
}
