import { useId } from "react";
import { deviceTimeZone } from "../timeZone";

export function TimeZoneField({ label, value, onChange, error }: {
  label: string; value: string; onChange: (value: string) => void; error?: string;
}) {
  const id = useId();
  const choices = [...new Set(["UTC", deviceTimeZone(), ...(Intl.supportedValuesOf?.("timeZone") ?? [])])].sort();
  return <div className="settings-form__field">
    <label className="workspace-field">{label}
      <input type="text" list={id} className="workspace-input" autoComplete="off"
        aria-invalid={Boolean(error)} aria-describedby={error ? `${id}-error` : undefined}
        placeholder={deviceTimeZone()} value={value} onChange={event => onChange(event.target.value)} />
    </label>
    <datalist id={id}>{choices.map(zone => <option key={zone} value={zone} />)}</datalist>
    {error && <p id={`${id}-error`} className="settings-form__error" role="alert">{error}</p>}
  </div>;
}
