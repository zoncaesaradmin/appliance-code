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
export type SettingsEdits = Record<string, Scalar | undefined>;
type ValidationError = { instancePath: string; keyword: string; message?: string; params: { missingProperty?: string } };
export type SettingsValidator<T> = {
  (value: unknown): value is T;
  errors?: ValidationError[] | null;
};
type SetField = (path: string, value: Scalar | undefined) => void;
type RenderGroup = (context: {
  path: string;
  draft: Readonly<SettingsEdits>;
  errors: Readonly<Record<string, string>>;
  setField: SetField;
  renderField: (name: string, label?: string) => ReactNode;
}) => ReactNode | undefined;

function pointer(path: string, name: string) {
  return `${path}/${name.replaceAll("~", "~0").replaceAll("/", "~1")}`;
}

function object(value: unknown): SettingsDocument {
  return value && typeof value === "object" && !Array.isArray(value) ? value as SettingsDocument : {};
}

function settingsDraft(schema: SettingsObjectSchema, value: SettingsDocument, path: string): SettingsEdits {
  return Object.fromEntries(Object.entries(schema.properties).flatMap(([name, field]) => {
    const key = pointer(path, name);
    if (field.type === "object") return Object.entries(settingsDraft(field, object(value[name]), key));
    const saved = value[name];
    const initial = typeof saved === "boolean" || typeof saved === "string" || typeof saved === "number"
      ? saved : field.default ?? (field.type === "boolean" && schema.required?.includes(name) ? false : undefined);
    return [[key, initial]];
  }));
}

function settingsValues(schema: SettingsObjectSchema, draft: SettingsEdits, path: string): SettingsDocument {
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

export function SettingsForm<T extends SettingsDocument>({ schema, section, value, validate, onSave, disabled, saveDisabled, saveLabel = "Save settings", renderGroup, children, edits, onEdit }: {
  schema: SettingsObjectSchema; section?: string; value: T; validate: SettingsValidator<T>; onSave: (settings: T) => void;
  disabled?: boolean; saveDisabled?: boolean; saveLabel?: string; renderGroup?: RenderGroup; children?: ReactNode;
} & ({ edits: SettingsEdits; onEdit: SetField } | { edits?: never; onEdit?: never })) {
  const selected = section ? schema.properties[section] : schema;
  if (selected?.type !== "object") throw new Error(`Missing settings section: ${section}`);
  const group: SettingsObjectSchema = selected;
  const path = section ? pointer("", section) : "";
  const id = useId();
  const savedValues = section ? object(value[section]) : value;
  const [initialDraft] = useState(() => settingsDraft(group, savedValues, path));
  const [localEdits, setLocalEdits] = useState<SettingsEdits>({});
  const draft = edits ? { ...settingsDraft(group, savedValues, path), ...edits } : { ...initialDraft, ...localEdits };
  const [errors, setErrors] = useState<Record<string, string>>({});
  function setField(key: string, nextValue: Scalar | undefined) {
    if (onEdit) onEdit(key, nextValue);
    else setLocalEdits(current => ({ ...current, [key]: nextValue }));
    setErrors(current => {
      if (!(key in current)) return current;
      const next = { ...current };
      delete next[key];
      return next;
    });
  }
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (disabled || saveDisabled) return;
    const values = settingsValues(group, draft, path);
    const dirtySections = new Set(Object.keys(edits ?? localEdits).map(key => key.split("/", 2).join("/")));
    // A single PATCH saves the edited sections and preserves unrelated changes.
    const settings = section ? { [section]: values } : dirtySections.size
      ? Object.fromEntries(Object.entries(values).filter(([name]) => dirtySections.has(pointer("", name))))
      : values;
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
  return <form className="workspace-resource workspace-form" onSubmit={submit} noValidate>
    <fieldset className="settings-form__group" disabled={disabled}>
      <SettingsFields schema={group} path={path} id={id} draft={draft} errors={errors} setField={setField} renderGroup={renderGroup} />
      {Object.keys(errors).length > 0 && <p className="workspace-feedback workspace-feedback--error" role="alert">
        {errors[path] ?? errors[""] ?? "Review the settings and try again."}
      </p>}
      <div><button type="submit" className="button button--primary" disabled={saveDisabled}>{saveLabel}</button></div>
    </fieldset>
    {children}
  </form>;
}

function SettingsFields({ schema, path, id, title, draft, errors, setField, renderGroup }: {
  schema: SettingsObjectSchema; path: string; id: string; draft: SettingsEdits; errors: Record<string, string>;
  title?: string; setField: SetField; renderGroup?: RenderGroup;
}) {
  function renderField(name: string, labelOverride?: string) {
    const field = schema.properties[name];
    if (!field) return null;
    const key = pointer(path, name);
    const label = labelOverride ?? field.title ?? name;
    if (field.type === "object") {
      return <SettingsFields key={key} schema={field} path={key} id={id} title={label} draft={draft} errors={errors} setField={setField} renderGroup={renderGroup} />;
    }
    const fieldID = `${id}${key}`;
    const error = errors[key];
    return <div className="settings-form__field" key={key}>
      <label className="workspace-field" htmlFor={fieldID}>{label}</label>
      <SettingsControl field={field} id={fieldID} label={label} value={draft[key]} onChange={next => setField(key, next)}
        required={schema.required?.includes(name)} error={error} />
      {error && <p className="settings-form__error" id={`${fieldID}-error`}>{error}</p>}
    </div>;
  }
  const custom = renderGroup?.({ path, draft, errors, setField, renderField });
  if (custom !== undefined) return <>{custom}</>;
  const fields = Object.keys(schema.properties).map(name => renderField(name));
  return title ? <fieldset className="settings-form__group">
    <legend>{title}</legend>
    {fields}
    {errors[path] && <p className="settings-form__error">{errors[path]}</p>}
  </fieldset> : <>{fields}</>;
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
