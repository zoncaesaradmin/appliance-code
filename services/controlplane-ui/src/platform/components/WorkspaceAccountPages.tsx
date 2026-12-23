import { useId, useState } from "react";
import { isTimeZone, savedMemberTimeZone, saveMemberTimeZone } from "../timeZone";
import { ActionFeedback } from "./AsyncFeedback";
import { TimeZoneField } from "./TimeZoneField";

export function WorkspaceSettings() {
  const [timeZone, setTimeZone] = useState(savedMemberTimeZone);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const scope = useId();
  return (
    <section className="workspace-page">
      <h1>Settings</h1>
      <form className="workspace-resource workspace-form" aria-describedby={scope} onSubmit={event => {
        event.preventDefault();
        const value = timeZone.trim();
        if (value && !isTimeZone(value)) {
          setError("Choose a valid time zone.");
          return;
        }
        try {
          saveMemberTimeZone(value);
          setTimeZone(value);
          setError("");
          setSaved(true);
        } catch {
          setError("Settings could not be saved on this device.");
        }
      }}>
        <TimeZoneField label="Time zone" value={timeZone} error={error} onChange={value => {
          setTimeZone(value);
          setError("");
          setSaved(false);
        }} />
        <p id={scope} className="workspace-muted">Leave blank to use this device’s time zone.</p>
        <div><button className="button button--primary" type="submit">Save settings</button></div>
        <ActionFeedback message={saved ? "Settings saved on this device." : ""} temporarySuccess />
      </form>
    </section>
  );
}

export function WorkspaceNotifications() {
  return (
    <section className="workspace-page">
      <h1>Notifications</h1>
      <p>Notifications will appear here.</p>
    </section>
  );
}
