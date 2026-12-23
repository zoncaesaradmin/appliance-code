import { Icon } from "../../components/Icon";
import "./zonity-picker.css";

export type ZonityChoice = { id: string; name: string; distance_km?: number };

const distanceFormat = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });

export function zonityDistance(distance: number) {
  return distanceFormat.format(distance) + " km";
}

export function compareZonityNames(first: { name: string }, second: { name: string }) {
  return first.name.localeCompare(second.name);
}

export function compareZonityDistances(first: ZonityChoice, second: ZonityChoice) {
  return (first.distance_km ?? Infinity) - (second.distance_km ?? Infinity) ||
    compareZonityNames(first, second) || first.id.localeCompare(second.id);
}

export function ZonityChoiceButton({ zone, onSelect, disabled, add = false }: {
  zone: ZonityChoice; onSelect: () => void; disabled?: boolean; add?: boolean;
}) {
  return <button type="button" className="button button--secondary zonity-choice-button" disabled={disabled} onClick={onSelect}>
    <span className="zonity-choice-name">
      <span>{add ? "Add " : ""}{zone.name}</span>
      {zone.distance_km !== undefined && <small>{zonityDistance(zone.distance_km)}</small>}
    </span>
    <Icon name={add ? "plus" : "chevron-right"} className="h-4 w-4 shrink-0" />
  </button>;
}

export function MoreZonities({ onClick, disabled }: { onClick: () => void; disabled?: boolean }) {
  return <div><button type="button" className="button button--secondary" disabled={disabled} onClick={onClick}>More Zonities</button></div>;
}
