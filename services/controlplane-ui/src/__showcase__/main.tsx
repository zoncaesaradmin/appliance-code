import { useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { ResourceState, ActionFeedback } from "../platform/components/AsyncFeedback";
import { StatusBadge } from "../platform/components/StatusBadge";
import { ResourceLink } from "../platform/ResourceLink";
import "../styles.css";
import "../platform/components/workspace.css";
import "../platform/components/workspace-navigation.css";
import "../platform/components/workspace-dialog.css";
import "../workspaces/commerce/commerce.css";
import "../workspaces/customer/offerings.css";

function Showcase() {
  const dialog = useRef<HTMLDialogElement>(null);
  const [error, setError] = useState("Reconnect to load the latest state.");
  return <div className="application-shell mobile-workspace">
    <main className="workspace-main">
      <div className="mobile-workspace__page">
        <h1>Zonited UI showcase</h1>
        <p>Development examples with synthetic data.</p>
        <section className="workspace-resource workspace-list" aria-labelledby="showcase-controls">
          <h2 id="showcase-controls">Controls and scope</h2>
          <div className="workspace-scope">
            <span className="workspace-scope__label">Your locality</span>
            <strong className="workspace-scope__name">Greenwood Residency Phase Two, East Courtyard Apartments</strong>
          </div>
          <label className="workspace-field">Business name
            <input className="workspace-input" defaultValue="Greenwood Laundry" />
          </label>
          <div className="workspace-actions">
            <button className="button button--primary" type="button" onClick={() => dialog.current?.showModal()}>Open dialog</button>
            <button className="button button--secondary" type="button" disabled>Unavailable action</button>
            <ResourceLink className="workspace-inline-link" href="#showcase-feedback">See feedback</ResourceLink>
          </div>
          <dialog ref={dialog} className="workspace-dialog" aria-labelledby="showcase-dialog-title">
            <form method="dialog" className="workspace-form">
              <h2 id="showcase-dialog-title">Choose a locality</h2>
              <label className="workspace-field">Locality<select className="workspace-input"><option>Greenwood Residency</option></select></label>
              <button className="button button--secondary">Close</button>
            </form>
          </dialog>
        </section>
        <section className="customer-offerings workspace-list" aria-labelledby="showcase-rows">
          <h2 id="showcase-rows">Service row</h2>
          <div className="offering-menu-list">
            <ResourceLink className="offering-menu-entry" href="#showcase-feedback">Laundry pickup <span aria-hidden="true">›</span></ResourceLink>
          </div>
        </section>
        <section className="workspace-resource workspace-list" aria-labelledby="showcase-feedback">
          <h2 id="showcase-feedback">Feedback</h2>
          <ResourceState loading label="services" retry={() => undefined} />
          <p className="workspace-muted">No work orders yet.</p>
          <ResourceState loading={false} error={error} label="work" retry={() => setError("")} />
          <ActionFeedback working={false} error="" message="Status updated." />
          <div className="workspace-actions">
            <StatusBadge status="pending" label="Awaiting review" />
            <StatusBadge status="active" label="Enabled" />
          </div>
        </section>
      </div>
    </main>
  </div>;
}

if (import.meta.env.DEV) {
  createRoot(document.getElementById("root")!).render(<Showcase />);
}
