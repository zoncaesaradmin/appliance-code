import React from "react";
import "./async.css";

export function ResourceState(props: { loading: boolean; error?: string; label: string; retry: () => void }) {
  if (props.loading) return <p role="status">Loading {props.label}…</p>;
  if (props.error) return <div className="workspace-feedback workspace-feedback--error" role="alert"><p>Could not load {props.label}. {props.error}</p><button type="button" className="button button--secondary" onClick={props.retry}>Retry {props.label}</button></div>;
  return null;
}

export function ActionFeedback(props: { working: boolean; error: string; message: string }) {
  return <>{props.working && <p role="status">Saving…</p>}{props.error && <p className="workspace-feedback workspace-feedback--error" role="alert">{props.error}</p>}{props.message && <p className="workspace-feedback" role="status">{props.message}</p>}</>;
}
