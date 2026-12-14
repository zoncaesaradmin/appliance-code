import React, { FormEvent, useEffect, useState } from "react";
import { isAuthPersisted } from "../auth";
import { BrandMark } from "../components";
import { client } from "../lib/api";
import { displayProductVersion } from "../productVersion";
import type { Workspace } from "../lib/workspace";

export function AuthLayout(props: {
  mode: "login" | "setup";
  onLogin: (username: string, password: string, persist: boolean) => Promise<void>;
  onSetup: (username: string, password: string, persist: boolean) => Promise<void>;
  guestAccess: boolean;
  onGuest: (name: string, persist: boolean) => Promise<void>;
  workspace: Workspace;
}): React.JSX.Element {
  const [username, setUsername] = useState(() => props.workspace === "operator" ? "" : "admin");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [domain, setDomain] = useState("local");
  const [guestName, setGuestName] = useState("");
  const [persistSession, setPersistSession] = useState(() => isAuthPersisted());
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState("");
  const [productVersion, setProductVersion] = useState<string>("");

  useEffect(() => {
    setUsername(props.workspace === "operator" ? "" : "admin");
  }, [props.workspace]);

  useEffect(() => {
    let cancelled = false;
    client
      .getVersion()
      .then((info) => {
        if (!cancelled) {
          setProductVersion(displayProductVersion(info.version));
        }
      })
      .catch(() => {
        if (!cancelled) {
          setProductVersion("");
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    event.stopPropagation();
    if (submitting) return;
    setError("");
    setSubmitting(true);
    try {
      if (props.mode === "setup") {
        if (password !== confirmPassword) {
          throw new Error("Passwords do not match.");
        }
        await props.onSetup(username, password, persistSession);
      } else {
        await props.onLogin(username, password, persistSession);
      }
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : "Authentication failed.");
    } finally {
      setSubmitting(false);
    }
  }

  async function handleGuest(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      await props.onGuest(guestName, persistSession);
    } catch (submitError) {
      setError(submitError instanceof Error ? submitError.message : "Authentication failed.");
    } finally {
      setSubmitting(false);
    }
  }

  const year = new Date().getFullYear();
  const versionLabel = productVersion ? `Version ${productVersion}` : "Version unavailable";
  const isConsole = props.workspace === "console";
  const isGeo = props.workspace === "geo";
  const isProvider = props.workspace === "provider";
  const isOperator = props.workspace === "operator";
  const isOperatorLogin = isOperator && props.mode === "login";
  const Welcome = isOperatorLogin ? "h1" : "p";

  return (
    <div className={isOperatorLogin ? "auth-layout workspace-auth" : "auth-layout"}>
      <section className="auth-visual" aria-hidden={isOperatorLogin || undefined}>
        <div className="auth-visual__panel">
          <span className="eyebrow">Zon</span>
          <h1>
            {isConsole
              ? "Operations, clearly in one place."
              : isGeo
                ? "Boundaries, clearly mapped."
                : isProvider
                  ? "Provider operations, clearly separated."
                : isOperator
                  ? "Local services, clearly coordinated."
                : "Your Zonited workspace, ready when you are."}
          </h1>
          <p>
            {isConsole
              ? "A focused operations console for the appliance and the services that run it."
            : isGeo
                ? "The Geo-Zone workspace for creating and managing geographic boundaries."
                : isProvider
                  ? "The provider workspace for managing your organization and offerings."
                : isOperator
                  ? "The operator workspace for coordinating providers, offerings, and local service coverage."
                : "A single place to discover, manage, and use the Zonited application."}
          </p>
          <div className="hero-diagram" aria-hidden="true">
            <div className="hero-diagram__frame">
              <div className="hero-diagram__sidebar" />
              <div className="hero-diagram__content">
                <div className="hero-diagram__header" />
                <div className="hero-diagram__cards">
                  <span />
                  <span />
                  <span />
                </div>
              </div>
            </div>
          </div>
        </div>
      </section>
      <section className="auth-form">
        <header className="auth-form__logo">
          <BrandMark size="lg" />
        </header>
        <div className="auth-form__center" role={isOperatorLogin ? "main" : undefined}>
          <div className="auth-form__intro">
            <Welcome className="auth-form__welcome">
              {isConsole ? "Operations Console" : isGeo ? "Geo-Zone" : isProvider ? "Provider Workspace" : isOperator ? "Operator Workspace" : "Welcome to Zonited"}
            </Welcome>
            <p className="auth-form__version" aria-live="polite">
              {versionLabel}
            </p>
            {props.mode === "setup" ? (
              <p className="auth-form__lede">Create the first administrator to finish setup.</p>
            ) : null}
          </div>
            <form className="stack-form auth-form__fields" method="post" onSubmit={handleSubmit}>
              <label className={isOperatorLogin ? "workspace-field" : "field"}>
                <span>{isOperator ? "Operator username" : "Username"}</span>
                <input
                  className={isOperatorLogin ? "workspace-input" : undefined}
                  name="username"
                  value={username}
                  onChange={(event) => setUsername(event.target.value)}
                  autoComplete="username"
                  required
                />
              </label>
              <label className={isOperatorLogin ? "workspace-field" : "field"}>
                <span>{isOperator ? "Operator password" : "Password"}</span>
                <input
                  className={isOperatorLogin ? "workspace-input" : undefined}
                  name="password"
                  type="password"
                  value={password}
                  onChange={(event) => setPassword(event.target.value)}
                  autoComplete={props.mode === "setup" ? "new-password" : "current-password"}
                  required
                />
              </label>
            {props.mode === "setup" ? (
              <label className="field">
                <span>Confirm password</span>
                <input
                  type="password"
                  value={confirmPassword}
                  onChange={(event) => setConfirmPassword(event.target.value)}
                  autoComplete="new-password"
                />
              </label>
            ) : null}
            {props.mode === "setup" ? (
              <label className="field">
                <span>Domain</span>
                <select value={domain} onChange={(event) => setDomain(event.target.value)}>
                  <option value="local">local</option>
                </select>
              </label>
            ) : null}
            <label className={isOperatorLogin ? "workspace-choice" : "checkbox-row"}>
              <input
                className={isOperatorLogin ? "workspace-choice__input" : undefined}
                type="checkbox"
                checked={persistSession}
                onChange={(event) => setPersistSession(event.target.checked)}
              />
              <span>Keep me signed in on this device</span>
            </label>
            {error ? <div className="message message--error" role={isOperatorLogin ? "alert" : undefined}>{error}</div> : null}
            <button className="button button--primary" disabled={!isOperatorLogin && submitting}
              aria-disabled={isOperatorLogin && submitting || undefined} type="submit">
              {submitting ? "Working..." : props.mode === "setup" ? "Create administrator" : isOperator ? "Sign in to operator workspace" : "Continue"}
            </button>
          </form>
          {props.mode === "login" && props.guestAccess && !isOperator ? (
            <form className="stack-form auth-form__guest" method="post" onSubmit={handleGuest}>
              <div className="auth-form__guest-heading">
                <span>Guest access</span>
                <p>Enter your name to continue as a guest.</p>
              </div>
              <label className="field">
                <span>Name</span>
                <input
                  name="guest-name"
                  value={guestName}
                  onChange={(event) => setGuestName(event.target.value)}
                  autoComplete="name"
                  required
                />
              </label>
              <button className="button button--secondary" disabled={submitting} type="submit">
                {submitting ? "Working..." : "Continue as guest"}
              </button>
            </form>
          ) : null}
        </div>
        <footer className="auth-form__footer">
          <p className="auth-form__copyright">© {year} Zon. All rights reserved.</p>
          {!isOperatorLogin && <nav className="auth-form__legal" aria-label="Legal and support">
            <a href="#terms-and-conditions">Terms &amp; Conditions</a>
            <span aria-hidden="true">·</span>
            <a href="#help-center">Help Center</a>
          </nav>}
        </footer>
      </section>
    </div>
  );
}
