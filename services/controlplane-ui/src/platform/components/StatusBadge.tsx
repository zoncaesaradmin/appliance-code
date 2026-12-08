import React from "react";

export function StatusBadge(props: { status: string; label?: string }) {
  const tone = ["approved", "active", "enabled", "sent"].includes(props.status) ? "success"
    : ["pending", "skipped"].includes(props.status) ? "warning"
      : ["rejected", "failed"].includes(props.status) ? "error" : "neutral";
  return <span className={`workspace-status workspace-status--${tone}`}>{props.label || props.status}</span>;
}
