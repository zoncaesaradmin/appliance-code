import type React from "react";
import { useEffect } from "react";
import { ProviderContextBoundary } from "../workspaces/provider/ProviderContext";
import { AccountPage } from "../pages/AccountPage";
import { AdminPage } from "../pages/AdminPage";
import { ArtifactsPage } from "../pages/ArtifactsPage";
import { FilesPage } from "../pages/FilesPage";
import { VideosPage } from "../pages/VideosPage";
import { AIServicePage } from "../pages/AIServicePage";
import { ApplicationWorkspacePage } from "../pages/ApplicationWorkspacePage";
import { CodingChatPage } from "../pages/CodingChatPage";
import { HomePage } from "../pages/HomePage";
import { navigate } from "../lib/navigate";
import { ProviderPage } from "../pages/ProviderPage";
import { OutreachPage } from "../pages/OutreachPage";
import { OperatorProvidersPage } from "../pages/OperatorProvidersPage";
import { OperatorUsersPage } from "../pages/OperatorUsersPage";
import { OperatorHomePage } from "../pages/OperatorHomePage";
import { OperatorAdvertisementsPage } from "../pages/OperatorAdvertisementsPage";
import { OperatorUnitsPage } from "../pages/OperatorUnitsPage";
import { ControlPlaneUsersPage } from "../pages/ControlPlaneUsersPage";
import type { Session } from "../types";

function Redirect(props: { to: string }): React.JSX.Element | null {
  useEffect(() => {
    navigate(props.to, true);
  }, [props.to]);
  return null;
}

export function RouteView(props: {
  pathname: string;
  session: Session;
  capabilities: string[];
  onSignedOut: () => void;
  operatorWorkspace?: boolean;
}): React.JSX.Element {
  if (props.pathname === "/app" || props.pathname.startsWith("/app/")) {
    return <ApplicationWorkspacePage pathname={props.pathname} />;
  }
  if (props.pathname === "/provider" || props.pathname.startsWith("/provider/")) {
    return <ProviderContextBoundary><ProviderPage pathname={props.pathname} /></ProviderContextBoundary>;
  }
  if (props.pathname === "/operator") {
    return <OperatorHomePage />;
  }
  if (props.pathname.startsWith("/operator/providers") || props.pathname.startsWith("/operator/offerings")) {
    return <OperatorProvidersPage pathname={props.pathname} />;
  }
  if (props.pathname === "/operator/advertisements") {
    return <OperatorAdvertisementsPage />;
  }
  if (props.pathname === "/operator/units") {
    return <OperatorUnitsPage />;
  }
  if (props.pathname === "/operator/users" || props.pathname.startsWith("/operator/users/")) {
    return <OperatorUsersPage pathname={props.pathname} permissions={props.session.permissions} />;
  }
  if (props.pathname === "/operator/outreach" || props.pathname.startsWith("/operator/outreach/")) {
    return <OutreachPage pathname={props.pathname} permissions={props.session.permissions} />;
  }
  if (props.pathname.startsWith("/account")) {
    return (
      <AccountPage
        pathname={props.pathname}
        session={props.session}
        onSignedOut={props.onSignedOut}
        operatorWorkspace={props.operatorWorkspace}
      />
    );
  }
  // Legacy Manage → DNS; now Admin → LAN Services.
  if (props.pathname === "/manage/dns" || props.pathname.startsWith("/manage/dns/")) {
    return <Redirect to="/admin/lan-services" />;
  }
  if (props.pathname.startsWith("/manage/files")) {
    return <FilesPage session={props.session} capabilities={props.capabilities} />;
  }
  if (props.pathname.startsWith("/manage/videos")) {
    return <VideosPage session={props.session} />;
  }
  if (props.pathname.startsWith("/manage/artifacts")) {
    return <ArtifactsPage pathname={props.pathname} />;
  }
  // Keep existing bookmarks working while the product wording and primary
  // route remain model-neutral.
  if (props.pathname.startsWith("/manage/coding-chat")) {
    return <Redirect to="/manage/ai-chat" />;
  }
  if (props.pathname.startsWith("/manage/ai-chat")) {
    return <CodingChatPage capabilities={props.capabilities} />;
  }
  if (props.pathname === "/admin/providers" || props.pathname.startsWith("/admin/providers/") || props.pathname === "/admin/offerings" || props.pathname.startsWith("/admin/offerings/")) {
    return <Redirect to={props.pathname.startsWith("/admin/offerings") ? "/operator/offerings" : "/operator/providers"} />;
  }
  if (props.pathname === "/admin/users" || props.pathname.startsWith("/admin/users/")) {
    return <ControlPlaneUsersPage pathname={props.pathname} />;
  }
  if (props.pathname.startsWith("/admin/ai-services")) {
    return <AIServicePage />;
  }
  if (props.pathname.startsWith("/admin/outreach")) {
    return <Redirect to="/operator/outreach" />;
  }
  if (props.pathname.startsWith("/admin")) {
    return <AdminPage pathname={props.pathname} capabilities={props.capabilities} />;
  }
  return <HomePage pathname={props.pathname} session={props.session} capabilities={props.capabilities} />;
}
