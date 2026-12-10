import { useId, useState, type FormEvent, type ReactNode } from "react";
import { ToggleSwitch } from "./ToggleSwitch";
import "./settings-form.css";

type Scalar = string | number | boolean;
type FieldSchema = {
  type: "boolean" | "string" | "integer" | "number";
  title?: string;
  default?: Scalar;
  enum?: Scalar[];
  minimum?: number;
  maximum?: number;
  minLength?: number;
  maxLength?: number;
};
export type SettingsObjectSchema = {
  type: "object";
  title?: string;
  properties: Record<string, SettingsObjectSchema | FieldSchema>;
  required?: string[];
};
type SettingsDocument = Record<string, unknown>;
type Draft = Record<string, Scalar | undefined>;
type ValidationError = { instancePath: string; keyword: string; message?: string; params: { missingProperty?: string } };
export type SettingsValidator<T> = {
  (value: unknown): value is T;
  errors?: ValidationError[] | null;
};
type SetField = (path: string, value: Scalar | undefined) => void;
type BeforeField = (path: string, setField: SetField) => ReactNode;

function pointer(path: string, name: string) {
  return `${path}/${name.replaceAll("~", "~0").replaceAll("/", "~1")}`;
}

function object(value: unknown): SettingsDocument {
  return value && typeof value === "object" && !Array.isArray(value) ? value as SettingsDocument : {};
}

function settingsDraft(schema: SettingsObjectSchema, value: SettingsDocument, path: string): Draft {
  return Object.fromEntries(Object.entries(schema.properties).flatMap(([name, field]) => {
    const key = pointer(path, name);
    if (field.type === "object") return Object.entries(settingsDraft(field, object(value[name]), key));
    const saved = value[name];
    const initial = typeof saved === "boolean" || typeof saved === "string" || typeof saved === "number"
      ? saved : field.default ?? (field.type === "boolean" && schema.required?.includes(name) ? false : undefined);
    return [[key, initial]];
  }));
}

function settingsValues(schema: SettingsObjectSchema, draft: Draft, path: string): SettingsDocument {
  const values: SettingsDocument = {};
  for (const [name, field] of Object.entries(schema.properties)) {
    const key = pointer(path, name);
    if (field.type === "object") {
      const value = settingsValues(field, draft, key);
      if (Object.keys(value).length || schema.required?.includes(name)) values[name] = value;
      continue;
    }
    const input = draft[key];
    if (input === undefined) continue;
    if (field.type === "integer" || field.type === "number") {
      if (input === "") continue;
      const number = typeof input === "string" ? Number(input) : input;
      // Keep invalid input as a schema error. JSON serialization would turn NaN into null.
      values[name] = typeof number === "number" && Number.isFinite(number) ? number : input;
    } else {
      values[name] = input;
    }
  }
  return values;
}

export function SettingsForm<T extends SettingsDocument>({ schema, section, value, validate, onSave, disabled, saveLabel = "Save settings", beforeField, children }: {
  schema: SettingsObjectSchema; section: string; value: T; validate: SettingsValidator<T>; onSave: (settings: T) => void;
  disabled?: boolean; saveLabel?: string; beforeField?: BeforeField; children?: ReactNode;
}) {
  const selected = schema.properties[section];
  if (selected?.type !== "object") throw new Error(`Missing settings section: ${section}`);
  const group: SettingsObjectSchema = selected;
  const path = pointer("", section);
  const id = useId();
  const [draft, setDraft] = useState(() => settingsDraft(group, object(value[section]), path));
  const [errors, setErrors] = useState<Record<string, string>>({});
  function setField(key: string, nextValue: Scalar | undefined) {
    setDraft(current => ({ ...current, [key]: nextValue }));
    setErrors(current => {
      if (!(key in current)) return current;
      const next = { ...current };
      delete next[key];
      return next;
    });
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled) return;
    // Each section is saved independently so concurrent edits to other sections survive.
    const settings = { [section]: settingsValues(group, draft, path) };
    if (!validate(settings)) {
      const form = event.currentTarget;
      const messages: Record<string, string> = {};
      for (const error of validate.errors ?? []) {
        const key = error.keyword === "required" && error.params.missingProperty
          ? pointer(error.instancePath, error.params.missingProperty) : error.instancePath;
        messages[key] ??= error.keyword === "required" ? "Enter a value." : `This value ${error.message ?? "is invalid"}.`;
      }
      setErrors(messages);
      requestAnimationFrame(() => form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus());
      return;
    }
    setErrors({});
    onSave(settings);
  }
  return <form className="mobile-workspace__section workspace-form" onSubmit={submit} noValidate>
    <fieldset className="settings-form__group" disabled={disabled}>
      <SettingsFields schema={group} path={path} id={id} draft={draft} errors={errors} setField={setField} beforeField={beforeField} />
      {Object.keys(errors).length > 0 && <p className="workspace-feedback workspace-feedback--error" role="alert">
        {errors[path] ?? errors[""] ?? "Review the settings and try again."}
      </p>}
      <div><button type="submit" className="button button--primary">{saveLabel}</button></div>
    </fieldset>
    {children}
  </form>;
}

function SettingsFields({ schema, path, id, draft, errors, setField, beforeField }: {
  schema: SettingsObjectSchema; path: string; id: string; draft: Draft; errors: Record<string, string>;
  setField: SetField; beforeField?: BeforeField;
}) {
  return <>{Object.entries(schema.properties).map(([name, field]) => {
    const key = pointer(path, name);
    const label = field.title ?? name;
    if (field.type === "object") {
      return <fieldset className="settings-form__group" key={key}>
        <legend>{label}</legend>
        <SettingsFields schema={field} path={key} id={id} draft={draft} errors={errors} setField={setField} beforeField={beforeField} />
        {errors[key] && <p className="settings-form__error">{errors[key]}</p>}
      </fieldset>;
    }
    const fieldID = `${id}${key}`;
    const error = errors[key];
    return <div className="settings-form__field" key={key}>
      {beforeField?.(key, setField)}
      <label className="workspace-field" htmlFor={fieldID}>{label}</label>
      <SettingsControl field={field} id={fieldID} label={label} value={draft[key]} onChange={next => setField(key, next)}
        required={schema.required?.includes(name)} error={error} />
      {error && <p className="settings-form__error" id={`${fieldID}-error`}>{error}</p>}
    </div>;
  })}</>;
}

function SettingsControl({ field, id, label, value, onChange, required, error }: {
  field: FieldSchema; id: string; label: string; value?: Scalar; required?: boolean; error?: string;
  onChange: (value: Scalar | undefined) => void;
}) {
  const describedBy = error ? `${id}-error` : undefined;
  const attributes = { id, "aria-invalid": !!error, "aria-describedby": describedBy };
  if (field.enum) {
    const options = field.enum;
    const selection = options.findIndex(option => option === value);
    return <select {...attributes} className="workspace-input" required={required}
      value={selection === -1 ? "" : String(selection)}
      onChange={event => onChange(event.target.value === "" ? undefined : options[Number(event.target.value)])}>
      <option value="">Choose an option</option>
      {options.map((option, index) => <option key={index} value={index}>{String(option)}</option>)}
    </select>;
  }
  if (field.type === "boolean") {
    return <div><ToggleSwitch id={id} name={label} enabled={value === true} invalid={!!error} describedBy={describedBy}
      onChange={() => onChange(value !== true)} /></div>;
  }
  const numeric = field.type === "number" || field.type === "integer";
  return <input {...attributes} className="workspace-input" type={numeric ? "number" : "text"} required={required}
    value={value === undefined ? "" : String(value)} onChange={event => onChange(event.target.value)}
    min={field.minimum} max={field.maximum} step={numeric ? field.type === "integer" ? 1 : "any" : undefined}
    minLength={field.minLength} maxLength={field.maxLength} />;
}
