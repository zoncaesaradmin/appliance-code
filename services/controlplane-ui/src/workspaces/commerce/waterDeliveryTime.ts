import type { WaterWindow } from "./api";

const timeZone = "Asia/Kolkata";
const time = new Intl.DateTimeFormat(undefined, { timeStyle: "short", timeZone });
const day = new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", timeZone });
const dateInput = new Intl.DateTimeFormat("en-CA", { year: "numeric", month: "2-digit", day: "2-digit", timeZone });

export function todayInIndia() {
  const parts = Object.fromEntries(dateInput.formatToParts(new Date()).map(({ type, value }) => [type, value]));
  return `${parts.year}-${parts.month}-${parts.day}`;
}

export function deliveryTime(window: WaterWindow) {
  return `${time.format(new Date(window.start))} – ${time.format(new Date(window.end))}`;
}

export function deliveryDateTime(window: WaterWindow) {
  return `${day.format(new Date(window.start))}, ${deliveryTime(window)}`;
}

export function deliveryOrderBy(window: WaterWindow) {
  return time.format(new Date(Date.parse(window.start) - 3600_000));
}
