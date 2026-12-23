import React, { forwardRef, useEffect, useLayoutEffect, useRef, useState, type ComponentPropsWithoutRef, type ReactNode } from "react";
import "./async.css";

type FeedbackTone = "pending" | "empty" | "error" | "success";

export const FeedbackMessage = forwardRef<HTMLParagraphElement, ComponentPropsWithoutRef<"p"> & { tone: FeedbackTone }>(
  function FeedbackMessage({ tone, className, ...props }, ref) {
    return <p {...props} ref={ref} className={`workspace-feedback workspace-feedback--${tone}${className ? ` ${className}` : ""}`}
      role={tone === "error" ? "alert" : "status"} aria-atomic="true" />;
  }
);

function FeedbackStatus({ tone, hidden = false, children }: {
  tone: Exclude<FeedbackTone, "error">; hidden?: boolean; children?: ReactNode;
}) {
  // Keep the live region in the accessibility tree before inserting a message.
  return <FeedbackMessage tone={tone} className={!children || hidden ? "sr-only" : undefined}>{children}</FeedbackMessage>;
}

export function ResourceState({ loading, refreshing, data, error, label, empty, quiet = false, retry }: {
  loading: boolean; refreshing?: boolean; data?: unknown; error?: string; label: string; empty?: string; quiet?: boolean; retry: () => unknown;
}) {
  const [retryPhase, setRetryPhase] = useState<"idle" | "requesting" | "awaiting-result" | "finished">("idle");
  const inFlight = useRef(false);
  const retryButton = useRef<HTMLButtonElement>(null);
  const hasData = data !== undefined;
  const busy = retryPhase === "requesting" || loading || refreshing;
  const handoff = retryPhase === "awaiting-result" && !busy;

  useLayoutEffect(() => {
    if (!handoff) return;
    const button = retryButton.current;
    const main = button?.closest<HTMLElement>("main.workspace-main");
    // Move focus while the button is still mounted, and leave any newer focus alone.
    if (!error && button && main && button === document.activeElement) {
      const section = button.closest(".workspace-section, .workspace-page, section, main");
      const headingID = section?.getAttribute("aria-labelledby");
      const target = (headingID && document.getElementById(headingID)) || section?.querySelector<HTMLElement>("h1, h2, h3") || main;
      target.tabIndex = -1;
      target.focus();
    }
    setRetryPhase("finished");
  }, [handoff, error]);

  async function retryRead() {
    if (inFlight.current || retryPhase === "awaiting-result" || (busy && !error)) return;

    // An accessibility click can arrive without DOM focus. If resuming the window
    // already started a read, attach focus recovery to that same request.
    retryButton.current?.focus({ preventScroll: true });
    if (busy) {
      setRetryPhase("awaiting-result");
      return;
    }

    inFlight.current = true;
    setRetryPhase("requesting");
    try { await retry(); }
    finally {
      inFlight.current = false;
      setRetryPhase("awaiting-result");
    }
  }

  const recovery = retryPhase === "requesting" || retryPhase === "awaiting-result" || !!error;
  const passiveRecovery = busy && !!error && retryPhase !== "requesting" && retryPhase !== "awaiting-result";
  const pending = busy && (recovery || !quiet);
  const confirmedEmpty = !busy && !error && hasData ? empty : undefined;
  const restored = !busy && !error && (handoff || retryPhase === "finished") && data != null;
  const status = pending ? `${hasData ? "Updating" : "Loading"} ${label}…` : confirmedEmpty ??
    (restored ? `Loaded ${label}.` : undefined);

  return <div className={recovery ? "workspace-feedback workspace-feedback--recovery" : "workspace-feedback-slot"}>
    <FeedbackStatus tone={pending ? "pending" : confirmedEmpty ? "empty" : "success"} hidden={passiveRecovery || (restored && !confirmedEmpty)}>
      {status}
    </FeedbackStatus>
    {recovery && <>
      {error && (!busy || passiveRecovery) && <FeedbackMessage tone="error"><strong>{hasData ? "Could not refresh" : "Could not load"} {label}.</strong>{` ${error}`}</FeedbackMessage>}
      <button ref={retryButton} type="button" className="button button--secondary" aria-disabled={busy || handoff || undefined} onClick={() => void retryRead()}>Retry {label}</button>
    </>}
  </div>;
}

export function ActionFeedback({ working, error, errorKey, message, messageKey, workingLabel = "Saving…", resourceReportsRefresh = false, announceSuccessOnly = false, temporarySuccess = false }: {
  working?: boolean; error?: string; errorKey?: string; message?: string; messageKey?: string;
  workingLabel?: string; resourceReportsRefresh?: boolean; announceSuccessOnly?: boolean; temporarySuccess?: boolean;
}) {
  const [expired, setExpired] = useState(false);
  useEffect(() => {
    setExpired(false);
    if (!temporarySuccess || !message || working) return;
    const timer = window.setTimeout(() => setExpired(true), 5000);
    return () => window.clearTimeout(timer);
  }, [message, temporarySuccess, working]);

  // A write can succeed while its subsequent read fails. Show that failure with the read retry.
  const inlineError = resourceReportsRefresh && message && errorKey === messageKey ? undefined : error;
  return <>
    <FeedbackStatus tone={message ? "success" : "pending"} hidden={!!message && (announceSuccessOnly || expired)}>
      {message || (working && !inlineError ? workingLabel : undefined)}
    </FeedbackStatus>
    {inlineError && <FeedbackMessage tone="error">{inlineError}</FeedbackMessage>}
  </>;
}
