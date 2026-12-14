import React from "react";

export type StatusTone = "success" | "warning" | "error" | "info" | "neutral";

const statusTones = new Map<string, StatusTone>([
  ["approved", "success"], ["active", "success"], ["enabled", "success"], ["sent", "success"],
  ["fulfilled", "success"], ["paid", "success"], ["accepted", "info"],
  ["pending", "warning"], ["submitted", "warning"], ["acknowledged", "warning"], ["due", "warning"],
  ["unconfirmed", "warning"], ["declined", "error"], ["rejected", "error"], ["failed", "error"]
]);

export function StatusBadge({ status, label, tone = statusTones.get(status) ?? "neutral", title }: {
  status: string; label?: string; tone?: StatusTone; title?: string;
}) {
  const display = label ?? status.replace(/[_-]+/g, " ").replace(/^./, character => character.toUpperCase());
  return <span className={`workspace-status workspace-status--${tone}`} title={title}>{display}</span>;
}
