import React, { lazy, Suspense, useEffect, useRef, useState } from "react";
import { captureAuthSession, clearAuth, isAuthSessionCurrent, loadAuth, saveAuth, setAuthPersist } from "../auth";
import { AuthLayout } from "./AuthLayout";
import { ApplicationLoginPage } from "./ApplicationLoginPage";
import { ProviderLoginPage } from "./ProviderLoginPage";
import { BootScreen } from "./BootScreen";
import { client } from "../lib/api";
import { navigate } from "../lib/navigate";
import {
  consolePath,
  isApplicationPath,
  isProviderPath,
  isOperatorPath,
  loginDestination,
  resolveWorkspace,
  safeNextPath,
  type Workspace,
  workspaceForPath,
  workspaceSignInPath
} from "../lib/workspace";
import { useViewSyncGeneration } from "../lib/viewSyncHooks";
import { applicationAuth, requiresSignIn } from "../lib/applicationAuth";
import { providerAuth, ProviderAuthError, type ProviderSessionStatus } from "../lib/providerAuth";
import { clearWaterCanCheckout } from "../lib/waterCanCheckout";
import { isOperatorUser, isSystemAdministrator } from "../navigation";
import type { CapabilitiesResponse, Session } from "../types";
import type { AppShellState } from "./AppShellState";
import { ApiError } from "../platform/api/transport";

const ApplicationShell = lazy(() => import("./ApplicationShell").then((module) => ({ default: module.ApplicationShell })));
const OfficeShell = lazy(() => import("./OfficeShell").then((module) => ({ default: module.OfficeShell })));
const ProviderShell = lazy(() => import("./ProviderShell").then((module) => ({ default: module.ProviderShell })));
const OperatorShell = lazy(() => import("./OperatorShell").then((module) => ({ default: module.OperatorShell })));
const Shell = lazy(() => import("../shell/Shell").then((module) => ({ default: module.Shell })));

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
  const [workType, setWorkType] = useState<ProviderSessionStatus["work_type"]>();
  const [refreshKey, setRefreshKey] = useState(0);
  const bootstrapSync = useViewSyncGeneration("shell.bootstrap");
  const appSync = useViewSyncGeneration("app");
  const consumedSync = useRef([bootstrapSync, appSync]);
  const entry = resolveWorkspace(location.pathname, window.location.hostname, shellState.profile);
  const audience = entry.workspace;
  // Console and operator share bearer mechanics, while cookie audiences do not.
  const authAudience = audience === "operator" ? "console" : audience;
  const completedBoot = useRef<{ audience: Workspace; refreshKey: number }>();
  const cookieGeneration = useRef({ app: 0, provider: 0 });

  useEffect(() => {
    const expired = (event: Event) => {
      const expiredAudience = (event as CustomEvent<string>).detail;
      const entry = resolveWorkspace(window.location.pathname, window.location.hostname, shellState.profile);
      if (expiredAudience !== (entry.workspace === "app" ? "customer" : entry.workspace)) return;
      const destination = window.location.pathname + window.location.search + window.location.hash;
      if (expiredAudience === "provider") { cookieGeneration.current.provider++; setProviderAuthenticated(false); }
      else if (expiredAudience === "customer") {
        clearWaterCanCheckout();
        cookieGeneration.current.app++;
        setApplicationAuthenticated(false);
      }
      else if (expiredAudience === "console" || expiredAudience === "operator") {
        clearAuth(); setShellState((current) => ({ ...current, session: null }));
      }
      navigate(workspaceSignInPath(entry.loginPath, destination), true);
    };
    const reset = (event: Event) => {
      const audience = (event as CustomEvent<string>).detail;
      if (audience === "provider") { cookieGeneration.current.provider++; setProviderAuthenticated(false); }
      else if (audience === "customer") {
        clearWaterCanCheckout();
        cookieGeneration.current.app++;
        setApplicationAuthenticated(false);
      }
    };
    window.addEventListener("zon-resource-expired", expired);
    window.addEventListener("zon-resource-session", reset);
    return () => { window.removeEventListener("zon-resource-expired", expired); window.removeEventListener("zon-resource-session", reset); };
  }, [shellState.profile]);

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
    const office = audience === "provider" && (workType === "office" || location.pathname === "/provider/office");
    document.title = office ? "Zonity Admin Team" : audience === "provider" ? "Zonited provider" : audience === "operator" ? "Zonited operator" : audience === "app" || audience === "geo" ? "Zonited" : "Zon Appliance";
  }, [location.pathname, audience, workType]);

  useEffect(() => {
    if (completedBoot.current?.audience === authAudience && completedBoot.current.refreshKey === refreshKey) return;
    completedBoot.current = undefined;
    let ignore = false;
    async function boot() {
      setBootError("");
      try {
        if (authAudience === "provider") {
          const generation = cookieGeneration.current.provider;
          try {
            const status = await providerAuth.session();
            if (!ignore && generation === cookieGeneration.current.provider) {
              setProviderAuthenticated(status.authenticated);
              setWorkType(status.work_type);
            }
          } catch (reason) {
            if (!(reason instanceof ProviderAuthError && reason.status === 401)) throw reason;
            if (!ignore && generation === cookieGeneration.current.provider) setProviderAuthenticated(false);
          }
          if (!ignore) {
            completedBoot.current = { audience: "provider", refreshKey };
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
        const generation = cookieGeneration.current.app;
        const [setup, capabilities, customerSession] = await Promise.all([
          client.getSetupStatus(),
          client.getCapabilities().catch(() => ({ profile: "", capabilities: [] } as CapabilitiesResponse)),
          authAudience === "app" ? applicationAuth.session().catch(reason => {
            if (!requiresSignIn(reason)) throw reason;
            return { authenticated: false };
          }) : null
        ]);
        if (ignore) return;
        let session: Session | null = null;
        const resolved = resolveWorkspace(window.location.pathname, window.location.hostname, capabilities.profile).workspace;
        if (resolved === "app") {
          try {
            const status = await (customerSession ?? applicationAuth.session());
            if (!ignore && generation === cookieGeneration.current.app) setApplicationAuthenticated(status.authenticated);
          } catch (reason) {
            if (!requiresSignIn(reason)) throw reason;
            if (!ignore && generation === cookieGeneration.current.app) setApplicationAuthenticated(false);
          }
        } else if (loadAuth()) {
          const sessionAtStart = captureAuthSession();
          try {
            session = await client.getSession();
            if (!isAuthSessionCurrent(sessionAtStart.generation)) return;
          } catch (reason) {
            if (!ignore && isAuthSessionCurrent(sessionAtStart.generation) && reason instanceof ApiError && reason.status === 401) clearAuth();
          }
        }
        if (!ignore) {
          completedBoot.current = { audience: resolved === "operator" ? "console" : resolved, refreshKey };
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
  }, [refreshKey, authAudience]);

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
    const applicationPath = audience === "app";
    const geoPath = audience === "geo";
    const providerPath = audience === "provider";
    const operatorPath = audience === "operator";
    const discoveryPath = pathname === "/app/discover" && new URLSearchParams(location.search).get("token") !== null;
    if (shellState.booting || bootError) {
      return;
    }
    if (!applicationPath && applicationAuthenticated) {
      // Keep the operator and application identities separate when a user
      // moves between the two URL spaces in the same browser session.
      setApplicationAuthenticated(false);
      return;
    }
    if (!providerPath && providerAuthenticated) {
      setProviderAuthenticated(false);
      return;
    }
    if (providerPath && !isProviderPath(pathname)) {
      navigate(providerAuthenticated ? (workType === "" ? "/provider/profile" : entry.authenticatedPath) : entry.loginPath, true);
      return;
    }
    if (operatorPath && !isOperatorPath(pathname)) {
      navigate(shellState.session ? entry.authenticatedPath : entry.loginPath, true);
      return;
    }
    if (!shellState.initialized && pathname !== "/setup") {
      navigate("/setup", true);
      return;
    }
    if (shellState.initialized && !shellState.session && !applicationAuthenticated && !providerAuthenticated && pathname === "/") {
      navigate(entry.loginPath, true);
      return;
    }
    if (shellState.initialized && !shellState.session && !applicationAuthenticated && !providerAuthenticated && !discoveryPath && !geoPath && pathname !== "/console/login" && pathname !== "/app/login" && pathname !== "/provider/login" && pathname !== "/operator/login") {
      // On audience hosts, /console/login is a legacy audience alias. Keep the
      // console sign-in form on an explicit console deep link instead.
      if (audience === "console" && resolveWorkspace("/console/login", window.location.hostname).workspace !== "console") return;
      navigate(workspaceSignInPath(entry.loginPath, pathname + location.search + window.location.hash), true);
      return;
    }
    if (
      shellState.session &&
      (pathname === "/" || pathname === "/login" || pathname === "/home" || pathname === "/console/login" || pathname === "/app/login" || pathname === "/geo/login" || pathname === "/provider/login" || pathname === "/operator/login" || pathname === "/setup")
    ) {
      const destination = pathname === "/" ? entry.authenticatedPath : loginDestination(pathname, location.search, shellState.profile);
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
    if (applicationPath && applicationAuthenticated && (pathname === "/" || pathname === "/app/login")) {
      const next = safeNextPath(pathname === "/app/login" ? new URLSearchParams(location.search).get("next") : null, "/app");
      navigate(isApplicationPath(next.split(/[?#]/)[0]) ? next : "/app", true);
      return;
    }
    if (!providerAuthenticated) return;
    if (workType === "office" && isProviderPath(pathname) && !pathname.startsWith("/provider/office")) {
      navigate("/provider/office", true);
    } else if (pathname === "/provider/work-type") {
      navigate("/provider/profile", true);
    } else if (pathname === "/provider/login") {
      const next = loginDestination(pathname, location.search, shellState.profile);
      const nextPath = next.split(/[?#]/)[0];
      if (workType === "" && nextPath !== "/provider/office") {
        navigate("/provider/profile", true);
      } else {
        navigate(isProviderPath(nextPath) && nextPath !== pathname ? next : "/provider", true);
      }
    }
  }, [location, shellState.booting, shellState.initialized, shellState.profile, shellState.session, applicationAuthenticated, providerAuthenticated, workType, bootError]);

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
    clearWaterCanCheckout();
    setApplicationAuthenticated(false);
    navigate("/app/login", true);
    await applicationAuth.logout().catch(() => undefined);
  }

  async function handleProviderLogout(): Promise<void> {
    setWorkType(undefined);
    setProviderAuthenticated(false);
    navigate("/provider/login", true);
    await providerAuth.logout().catch(() => undefined);
  }

  if (shellState.booting) {
    return <BootScreen audience={audience} message="Loading appliance control plane UI..." />;
  }

  if (bootError) {
    return <BootScreen audience={audience} message={bootError} error onRetry={() => {
      setShellState(current => ({ ...current, booting: true }));
      setRefreshKey(value => value + 1);
    }} />;
  }

  const applicationPath = audience === "app";
  const providerPath = audience === "provider";
  const discoveryPath = location.pathname === "/app/discover" && new URLSearchParams(location.search).get("token") !== null;

  if (shellState.initialized && applicationPath && !applicationAuthenticated && !discoveryPath) {
    return <ApplicationLoginPage onAuthenticated={() => setApplicationAuthenticated(true)} />;
  }

  if (shellState.initialized && providerPath && !providerAuthenticated) {
    return <ProviderLoginPage onAuthenticated={async () => {
      const status = await providerAuth.session();
      setWorkType(status.work_type);
      setProviderAuthenticated(status.authenticated);
    }} />;
  }

  if (!shellState.initialized || !(applicationPath ? applicationAuthenticated : providerPath ? providerAuthenticated : shellState.session)) {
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
    return (
      <Suspense fallback={<BootScreen audience={audience} message="Loading..." />}><ApplicationShell
        pathname={location.pathname}
        authenticated={applicationAuthenticated}
        onLogout={handleApplicationLogout}
      /></Suspense>
    );
  }

  if (providerPath && providerAuthenticated) {
    if (location.pathname === "/provider/office" || workType === "office") {
      return <Suspense fallback={<BootScreen audience={audience} message="Loading…" />}>
        <OfficeShell onLogout={handleProviderLogout} />
      </Suspense>;
    }
    return (
      <Suspense fallback={<BootScreen audience={audience} message="Loading..." />}><ProviderShell
        pathname={isProviderPath(location.pathname) ? location.pathname : "/provider"}
        choosingWorkType={workType === ""}
        onLogout={handleProviderLogout}
      /></Suspense>
    );
  }

  // The URL space owns the shell chrome. The backend still owns the security
  // decision; an operator session must be audience-checked before these APIs
  // return data. Keeping the shell route-led prevents an operator page from
  // falling back into the appliance Home/Manage/Admin chrome.
  if (isOperatorPath(location.pathname) || isOperatorUser(shellState.session!)) {
    return (
      <Suspense fallback={<BootScreen audience={audience} message="Loading..." />}><OperatorShell
        pathname={location.pathname}
        session={shellState.session!}
        capabilities={shellState.capabilities}
        onLogout={handleLogout}
        onSignedOut={() => {
          clearAuth();
          setShellState((current) => ({ ...current, session: null }));
          navigate("/operator/login", true);
        }}
      /></Suspense>
    );
  }

  return (
    <Suspense fallback={<BootScreen audience={audience} message="Loading..." />}><Shell
      pathname={location.pathname}
      session={shellState.session!}
      capabilities={shellState.capabilities}
      onLogout={handleLogout}
      onSignedOut={() => {
        clearAuth();
        setShellState((current) => ({ ...current, session: null }));
        navigate("/console/login", true);
      }}
    /></Suspense>
  );
}
