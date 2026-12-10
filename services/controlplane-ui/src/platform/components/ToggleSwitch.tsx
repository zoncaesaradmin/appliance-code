import React from "react";

export function ToggleSwitch(props: { name: string; enabled: boolean; disabled?: boolean; showState?: boolean; onChange: () => void; id?: string; invalid?: boolean; describedBy?: string }) {
  return <button id={props.id} type="button" role="switch" aria-checked={props.enabled} aria-label={`${props.enabled ? "Disable" : "Enable"} ${props.name}`} aria-invalid={props.invalid} aria-describedby={props.describedBy} disabled={props.disabled} className="workspace-switch" onClick={props.onChange}><span className="workspace-switch__track" aria-hidden="true"><span /></span>{props.showState !== false && <span>{props.enabled ? "Enabled" : "Disabled"}</span>}</button>;
}
