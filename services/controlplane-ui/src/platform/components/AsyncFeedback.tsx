import React from "react";
import "./async.css";

export function ResourceState(props: { loading: boolean; refreshing?: boolean; data?: unknown; error?: string; label: string; retry: () => unknown }) {
  if (props.loading) return <p role="status">Loading {props.label}…</p>;
  if (props.error) return <div className="workspace-feedback workspace-feedback--error" role="alert"><p>{props.data === undefined ? "Could not load" : "Could not refresh"} {props.label}. {props.error}</p><button type="button" className="button button--secondary" onClick={() => void props.retry()}>Retry {props.label}</button></div>;
  if (props.refreshing) return <p className="resource-refreshing">Updating {props.label}…</p>;
  return null;
}

export function ActionFeedback(props: { working: boolean; error: string; message: string }) {
  return <>{props.working && !props.error && !props.message && <p role="status">Saving…</p>}{props.error && <p className="workspace-feedback workspace-feedback--error" role="alert">{props.error}</p>}{props.message && <p className="workspace-feedback" role="status">{props.message}</p>}</>;
}
