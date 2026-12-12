export type ParsedOutreachPhones = {
  phones: string[];
  invalid: string[];
  duplicates: string[];
};

// The operator enters the full international number without a leading plus.
// Keep the UI contract digits-only, then add the plus only for the existing
// single-recipient API contract.
export function parseOutreachPhones(value: string): ParsedOutreachPhones {
  const phones: string[] = [];
  const invalid: string[] = [];
  const duplicates: string[] = [];
  const seen = new Set<string>();

  for (const raw of value.split(/[\n,]/)) {
    const phone = raw.trim();
    if (!phone) continue;
    if (!/^[1-9][0-9]{7,14}$/.test(phone)) {
      invalid.push(phone);
      continue;
    }
    if (seen.has(phone)) {
      duplicates.push(phone);
      continue;
    }
    seen.add(phone);
    phones.push(phone);
  }

  return { phones, invalid, duplicates };
}
import { ApiError } from "../platform/api/transport";


/** Only errors known to precede channel submission can be retried from this batch. */
export function isOutreachRejection(reason: unknown): boolean {
  if (!(reason instanceof ApiError)) return false;
  const detail = reason.detail.trim();
  return reason.status === 400 || reason.status === 415 ||
    (reason.status === 503 && detail === "outreach is unavailable") ||
    (reason.status === 502 && detail === "outreach preparation is unavailable");
}
