const memberTimeZoneKey = "zonited.member.time-zone";

export function deviceTimeZone() {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
}

export function sameTimeZone(first: string, second: string) {
  if (first === second) return true;
  const resolved = (timeZone: string) => Intl.DateTimeFormat(undefined, { timeZone }).resolvedOptions().timeZone;
  return resolved(first) === resolved(second);
}

export function isTimeZone(value: string) {
  try {
    new Intl.DateTimeFormat(undefined, { timeZone: value });
    return value === "UTC" || /^[A-Za-z_+-]+(?:\/[A-Za-z0-9_+.-]+)+$/.test(value);
  } catch {
    return false;
  }
}

export function savedMemberTimeZone() {
  try {
    const saved = localStorage.getItem(memberTimeZoneKey);
    return saved && isTimeZone(saved) ? saved : "";
  } catch {
    return "";
  }
}

export function saveMemberTimeZone(timeZone: string) {
  if (timeZone) localStorage.setItem(memberTimeZoneKey, timeZone);
  else localStorage.removeItem(memberTimeZoneKey);
}

export function currentDateIn(timeZone: string) {
  const format = new Intl.DateTimeFormat("en-CA", { year: "numeric", month: "2-digit", day: "2-digit", timeZone });
  const parts = Object.fromEntries(format.formatToParts(new Date()).map(({ type, value }) => [type, value]));
  return `${parts.year}-${parts.month}-${parts.day}`;
}
