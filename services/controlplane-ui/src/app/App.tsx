import React, { useEffect, useRef, useState } from "react";
import { captureAuthSession, clearAuth, isAuthSessionCurrent, loadAuth, saveAuth, setAuthPersist } from "../auth";
import { AuthLayout } from "./AuthLayout";
import { ApplicationLoginPage } from "./ApplicationLoginPage";
import { ProviderLoginPage } from "./ProviderLoginPage";
import { ApplicationShell } from "./ApplicationShell";
import { ProviderShell } from "./ProviderShell";
import { BootScreen } from "./BootScreen";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import {
  consolePath,
  defaultLoginPathForHost,
  isApplicationEntryPath,
  isApplicationPath,
  isGeoEntryPath,
  isGeoPath,
  isProviderHost,
  isProviderEntryPath,
  isProviderHostPath,
  isProviderPath,
  isOperatorHost,
  isOperatorHostPath,
  isOperatorPath,
  loginDestination,
  workspaceForPath
} from "../lib/workspace";
import { useViewSyncGeneration } from "../lib/viewSyncHooks";
import { applicationAuth } from "../lib/applicationAuth";
import { providerAuth } from "../lib/providerAuth";
import { Shell } from "../shell/Shell";
import { OperatorShell } from "./OperatorShell";
import { isOperatorUser, isSystemAdministrator } from "../navigation";
import type { CapabilitiesResponse, Session } from "../types";
import type { AppShellState } from "./AppShellState";
import { ApiError } from "../platform/api/transport";

export function App(): React.JSX.Element {
  const [location, setLocation] = useState({
    pathname: window.location.pathname || "/",
    search: window.location.search || ""
  });
  const [shellState, setShellState] = useState<AppShellState>({
    booting: true,
    initialized: true,
    profile: "",
    capabilities: [],
    session: null
  });
  const [bootError, setBootError] = useState("");
  const [applicationAuthenticated, setApplicationAuthenticated] = useState(false);
  const [providerAuthenticated, setProviderAuthenticated] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const bootstrapSync = useViewSyncGeneration("shell.bootstrap");
  const appSync = useViewSyncGeneration("app");
  const consumedSync = useRef([bootstrapSync, appSync]);
  const providerHost = isProviderHost(window.location.hostname);
  const operatorHost = isOperatorHost(window.location.hostname);

  useEffect(() => {
    const expired = (event: Event) => {
      const audience = (event as CustomEvent<string>).detail;
      if (audience === "provider") { setProviderAuthenticated(false); navigate("/provider/login", true); }
      else if (audience === "customer") { setApplicationAuthenticated(false); navigate("/app/login", true); }
      else if (audience === "console" || audience === "operator") {
        clearAuth(); setShellState((current) => ({ ...current, session: null }));
        navigate(audience === "operator" ? "/operator/login" : "/console/login", true);
      }
    };
    window.addEventListener("zon-resource-expired", expired);
    return () => window.removeEventListener("zon-resource-expired", expired);
  }, []);

  useEffect(() => {
    const onPopState = () =>
      setLocation({ pathname: window.location.pathname || "/", search: window.location.search || "" });
    window.addEventListener("popstate", onPopState);
    const storage = (event: StorageEvent) => {
      if (!event.key || event.key === "appliance.controlplane-ui.auth") {
        setShellState((current) => ({ ...current, booting: true, session: null }));
        setRefreshKey((value) => value + 1);
      }
    };
    window.addEventListener("storage", storage);
    return () => { window.removeEventListener("popstate", onPopState); window.removeEventListener("storage", storage); };
  }, []);

  useEffect(() => {
    const providerEntry = isProviderEntryPath(location.pathname, window.location.hostname);
    const operatorEntry = isOperatorPath(location.pathname) || (operatorHost && isOperatorHostPath(location.pathname, window.location.hostname));
    const applicationEntry = isApplicationPath(location.pathname) || isApplicationEntryPath(location.pathname, shellState.profile) || isGeoEntryPath(location.pathname, shellState.profile) || isGeoPath(location.pathname);
    document.title = providerEntry ? "Zonited provider" : operatorEntry ? "Zonited operator" : applicationEntry ? "Zonited" : "Zon Appliance";
  }, [location.pathname, shellState.profile, operatorHost, providerHost]);

  useEffect(() => {
    let ignore = false;
    async function boot() {
      setBootError("");
      try {
        const providerRoute = isProviderEntryPath(window.location.pathname, window.location.hostname);
        if (providerRoute) {
          try {
            const status = await providerAuth.session();
            setProviderAuthenticated(status.authenticated);
          } catch {
            setProviderAuthenticated(false);
          }
          if (!ignore) {
            setShellState({
              booting: false,
              initialized: true,
              profile: "",
              capabilities: [],
              session: null
            });
          }
          return;
        }
        const [setup, capabilities] = await Promise.all([
          client.getSetupStatus(),
          client.getCapabilities().catch(() => ({ profile: "", capabilities: [] } as CapabilitiesResponse))
        ]);
        let session: Session | null = null;
        const applicationRoute = isApplicationPath(window.location.pathname) || isApplicationEntryPath(window.location.pathname, capabilities.profile);
        if (applicationRoute) {
          try {
            const status = await applicationAuth.session();
            setApplicationAuthenticated(status.authenticated);
          } catch {
            setApplicationAuthenticated(false);
          }
        } else if (loadAuth()) {
          const sessionAtStart = captureAuthSession();
          try {
            session = await client.getSession();
          } catch (reason) {
            if (!ignore && isAuthSessionCurrent(sessionAtStart.generation) && reason instanceof ApiError && reason.status === 401) clearAuth();
          }
        }
        if (!ignore) {
          setShellState({
            booting: false,
            initialized: setup.initialized,
            profile: capabilities.profile,
            capabilities: capabilities.capabilities,
            session
          });
        }
      } catch (error) {
        if (!ignore) {
          setShellState((current) => ({ ...current, booting: false }));
          setBootError(error instanceof Error ? error.message : "Could not load appliance state.");
        }
      }
    }
    void boot();
    return () => {
      ignore = true;
    };
  }, [refreshKey]);

  // After mutations that declare shell.bootstrap / app, refresh capabilities
  // and session without returning to the boot screen.
  useEffect(() => {
    if (consumedSync.current[0] === bootstrapSync && consumedSync.current[1] === appSync) return;
    consumedSync.current = [bootstrapSync, appSync];
    if (bootstrapSync === 0 && appSync === 0) {
      return;
    }
    const sessionAtStart = captureAuthSession();
    if (!sessionAtStart.tokens) {
      return;
    }
    let ignore = false;
    void (async () => {
      try {
        const [capabilities, session] = await Promise.all([
          client.getCapabilities(),
          client.getSession()
        ]);
        if (ignore || !isAuthSessionCurrent(sessionAtStart.generation)) {
          return;
        }
        if (!session) {
          clearAuth();
          setShellState((current) => ({ ...current, session: null, capabilities: [] }));
          return;
        }
        setShellState((current) => ({
          ...current,
          profile: capabilities.profile || current.profile,
          capabilities: capabilities.capabilities,
          session
        }));
      } catch (reason) {
        if (!ignore && isAuthSessionCurrent(sessionAtStart.generation) && reason instanceof ApiError && reason.status === 401) {
          clearAuth();
          setShellState((current) => ({ ...current, session: null, capabilities: [] }));
        }
      }
    })();
    return () => {
      ignore = true;
    };
  }, [bootstrapSync, appSync]);

  useEffect(() => {
    const pathname = location.pathname;
    const applicationPath = isApplicationPath(pathname) || isApplicationEntryPath(pathname, shellState.profile);
    const geoPath = isGeoPath(pathname) || isGeoEntryPath(pathname, shellState.profile);
    const providerPath = isProviderEntryPath(pathname, window.location.hostname);
    const operatorPath = isOperatorHostPath(pathname, window.location.hostname);
    const discoveryPath = pathname === "/app/discover" && new URLSearchParams(location.search).get("token") !== null;
    if (shellState.booting) {
      return;
    }
    if (!applicationPath && !providerPath && applicationAuthenticated) {
      // Keep the operator and application identities separate when a user
      // moves between the two URL spaces in the same browser session.
      setApplicationAuthenticated(false);
      return;
    }
    if (!providerPath && providerAuthenticated) {
      setProviderAuthenticated(false);
      return;
    }
    if (providerHost && providerPath && !isProviderPath(pathname)) {
      navigate(providerAuthenticated ? "/provider" : "/provider/login", true);
      return;
    }
    if (operatorHost && operatorPath && !isOperatorPath(pathname)) {
      navigate(shellState.session ? "/operator" : "/operator/login", true);
      return;
    }
    if (!shellState.initialized && pathname !== "/setup") {
      navigate("/setup", true);
      return;
    }
    if (shellState.initialized && !shellState.session && !applicationAuthenticated && !providerAuthenticated && pathname === "/") {
      // The signed profile chooses the public entry. Unlisted profiles use the
      // operator console; application-core owns the application entry.
      navigate(defaultLoginPathForHost(window.location.hostname, shellState.profile), true);
      return;
    }
    if (shellState.initialized && !shellState.session && !applicationAuthenticated && !providerAuthenticated && !discoveryPath && !geoPath && pathname !== "/console/login" && pathname !== "/app/login" && pathname !== "/provider/login" && pathname !== "/operator/login") {
      const next = loginDestination(pathname, location.search, shellState.profile);
      if (isApplicationPath(pathname)) {
        navigate(`/app/login?next=${encodeURIComponent(next)}`, true);
        return;
      }
      if (providerPath) {
        navigate(next === "/provider" ? "/provider/login" : `/provider/login?next=${encodeURIComponent(pathname)}`, true);
        return;
      }
      navigate(next === "/home" ? "/console/login" : `/console/login?next=${encodeURIComponent(pathname)}`, true);
      return;
    }
    if (
      shellState.session &&
      (pathname === "/" || pathname === "/login" || pathname === "/home" || pathname === "/console/login" || pathname === "/app/login" || pathname === "/geo/login" || pathname === "/provider/login" || pathname === "/operator/login" || pathname === "/setup")
    ) {
      const destination = loginDestination(pathname, location.search, shellState.profile);
      navigate(!isSystemAdministrator(shellState.session) && destination === "/home" ? "/operator" : destination, true);
      return;
    }
    if (
      shellState.session &&
      isOperatorUser(shellState.session) &&
      (pathname === "/home" || pathname === "/manage" || pathname.startsWith("/manage/") || pathname === "/admin" || pathname.startsWith("/admin/") || pathname === "/analyze" || pathname.startsWith("/analyze/"))
    ) {
      navigate("/operator", true);
      return;
    }
    if (shellState.session && (pathname === "/console" || pathname.startsWith("/console/"))) {
      const legacyPath = consolePath(pathname);
      if (legacyPath !== pathname) {
        navigate(legacyPath, true);
      }
    }
    if (applicationAuthenticated && pathname === "/") {
      navigate("/app", true);
    }
    if (providerAuthenticated && pathname === "/provider/login") {
      navigate("/provider", true);
    }
  }, [location, shellState.booting, shellState.initialized, shellState.profile, shellState.session, applicationAuthenticated, providerAuthenticated]);

  async function handleLogin(username: string, password: string, persist: boolean): Promise<void> {
    // Login omits domain in the UI; client/backend default to local.
    const tokens = isOperatorPath(location.pathname)
      ? await client.loginAsOperator(username, password)
      : await client.login(username, password);
    setAuthPersist(persist);
    saveAuth(tokens);
    setRefreshKey((value) => value + 1);
  }

  async function handleSetup(username: string, password: string, persist: boolean): Promise<void> {
    await client.createFirstAdmin(username, password, "");
    const tokens = await client.login(username, password);
    setAuthPersist(persist);
    saveAuth(tokens);
    setRefreshKey((value) => value + 1);
  }

  async function handleGuest(name: string, persist: boolean): Promise<void> {
    const tokens = await client.loginAsGuest(name);
    setAuthPersist(persist);
    saveAuth(tokens);
    setRefreshKey((value) => value + 1);
  }

  async function handleLogout(): Promise<void> {
    await client.logout();
    setShellState((current) => ({ ...current, session: null }));
    navigate(isOperatorPath(location.pathname) ? "/operator/login" : "/console/login", true);
  }

  async function handleApplicationLogout(): Promise<void> {
    setApplicationAuthenticated(false);
    navigate("/app/login", true);
    await applicationAuth.logout().catch(() => undefined);
  }

  async function handleProviderLogout(): Promise<void> {
    setProviderAuthenticated(false);
    navigate("/provider/login", true);
    await providerAuth.logout().catch(() => undefined);
  }

  if (shellState.booting) {
    return <BootScreen message="Loading appliance control plane UI..." />;
  }

  if (bootError) {
    return <BootScreen message={bootError} error />;
  }

  const applicationPath = isApplicationPath(location.pathname) || isApplicationEntryPath(location.pathname, shellState.profile);
  const providerPath = isProviderEntryPath(location.pathname, window.location.hostname);
  const discoveryPath = location.pathname === "/app/discover" && new URLSearchParams(location.search).get("token") !== null;

  if (shellState.initialized && applicationPath && !applicationAuthenticated && !discoveryPath) {
    return <ApplicationLoginPage onAuthenticated={() => {
      setApplicationAuthenticated(true);
      const next = new URLSearchParams(location.search).get("next");
      navigate(next && next.startsWith("/app/") ? next : "/app", true);
    }} />;
  }

  if (shellState.initialized && providerPath && !providerAuthenticated) {
    return <ProviderLoginPage onAuthenticated={() => {
      setProviderAuthenticated(true);
      const next = new URLSearchParams(location.search).get("next");
      navigate(next && next.startsWith("/provider") ? next : "/provider", true);
    }} />;
  }

  if (!shellState.initialized || (!shellState.session && !applicationAuthenticated && !providerAuthenticated)) {
    const isSetup = !shellState.initialized;
    return (
      <AuthLayout
        mode={isSetup ? "setup" : "login"}
        onLogin={handleLogin}
        onSetup={handleSetup}
        guestAccess={shellState.capabilities.includes("guest-access")}
        onGuest={handleGuest}
        workspace={workspaceForPath(loginDestination(location.pathname, location.search, shellState.profile), shellState.profile)}
      />
    );
  }

  if (applicationPath && (applicationAuthenticated || discoveryPath)) {
    const applicationSession: Session = { operatorUserId: "", username: "Member", displayName: "Member", domain: "application", authMethod: "mobile_otp", permissions: [] };
    return (
      <ApplicationShell
        pathname={location.pathname}
        session={applicationSession}
        onLogout={handleApplicationLogout}
      />
    );
  }

  if (providerPath && providerAuthenticated) {
    return (
      <ProviderShell
        pathname={isProviderPath(location.pathname) ? location.pathname : "/provider"}
        onLogout={handleProviderLogout}
      />
    );
  }

  // The URL space owns the shell chrome. The backend still owns the security
  // decision; an operator session must be audience-checked before these APIs
  // return data. Keeping the shell route-led prevents an operator page from
  // falling back into the appliance Home/Manage/Admin chrome.
  if (isOperatorPath(location.pathname) || isOperatorUser(shellState.session!)) {
    return (
      <OperatorShell
        pathname={location.pathname}
        session={shellState.session!}
        capabilities={shellState.capabilities}
        onLogout={handleLogout}
        onSignedOut={() => {
          clearAuth();
          setShellState((current) => ({ ...current, session: null }));
          navigate("/operator/login", true);
        }}
      />
    );
  }

  return (
    <Shell
      pathname={location.pathname}
      session={shellState.session!}
      capabilities={shellState.capabilities}
      onLogout={handleLogout}
      onSignedOut={() => {
        clearAuth();
        setShellState((current) => ({ ...current, session: null }));
        navigate("/console/login", true);
      }}
    />
  );
}
