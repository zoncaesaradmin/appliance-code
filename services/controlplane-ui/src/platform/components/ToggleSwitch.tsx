import React from "react";

export function ToggleSwitch(props: { name: string; enabled: boolean; disabled?: boolean; onChange: () => void }) {
  return <button type="button" role="switch" aria-checked={props.enabled} aria-label={`${props.enabled ? "Disable" : "Enable"} ${props.name}`} disabled={props.disabled} className="workspace-switch" onClick={props.onChange}><span className="workspace-switch__track" aria-hidden="true"><span /></span><span>{props.enabled ? "Enabled" : "Disabled"}</span></button>;
}
