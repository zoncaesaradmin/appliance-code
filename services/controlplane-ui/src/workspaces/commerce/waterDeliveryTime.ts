import type { WaterWindow } from "./api";
import { savedMemberTimeZone } from "../../platform/timeZone";

const formatters = new Map<string | undefined, { day: Intl.DateTimeFormat; time: Intl.DateTimeFormat }>();

function deliveryFormat(timeZone?: string) {
  timeZone ??= savedMemberTimeZone() || undefined;
  let format = formatters.get(timeZone);
  if (!format) {
    format = {
      day: new Intl.DateTimeFormat(undefined, { weekday: "short", day: "numeric", month: "short", timeZone }),
      time: new Intl.DateTimeFormat(undefined, { timeStyle: "short", timeZone })
    };
    formatters.set(timeZone, format);
  }
  return format;
}

export function deliveryTime(window: WaterWindow, timeZone?: string) {
  const format = deliveryFormat(timeZone);
  const start = new Date(window.start);
  const end = new Date(window.end);
  const endDay = format.day.format(end);
  const endLabel = endDay === format.day.format(start) ? "" : `${endDay}, `;
  return `${format.time.format(start)} – ${endLabel}${format.time.format(end)}`;
}

export function deliveryDateTime(window: WaterWindow, timeZone?: string) {
  timeZone ??= savedMemberTimeZone() || undefined;
  const { day } = deliveryFormat(timeZone);
  return `${day.format(new Date(window.start))}, ${deliveryTime(window, timeZone)}`;
}

export function deliverySlotLabels(window: WaterWindow) {
  const { day, time } = deliveryFormat();
  const start = new Date(window.start);
  const end = new Date(window.end);
  const date = day.format(start);
  const calendar = Object.fromEntries(day.formatToParts(start).map(part => [part.type, part.value]));
  const hours = date === day.format(end) ? time.formatRange(start, end) : deliveryTime(window);
  return { date, calendar, hours };
}

export function deliveryOrderBy(window: WaterWindow) {
  const { day, time } = deliveryFormat();
  const start = new Date(window.start);
  const cutoff = new Date(start.getTime() - 3600_000);
  const cutoffDay = day.format(cutoff);
  return cutoffDay === day.format(start) ? time.format(cutoff) : `${cutoffDay}, ${time.format(cutoff)}`;
}
