import { useState } from "react";
import { createRoot } from "react-dom/client";
import { WorkspacePageHeading } from "../platform/components/WorkspacePageHeading";
import { WorkspaceDialog } from "../platform/components/WorkspaceDialog";
import { ResourceLink } from "../platform/ResourceLink";
import { RecoveryExamples } from "./RecoveryExamples";
import "../styles.css";
import "../platform/components/workspace.css";
import "../platform/components/workspace-navigation.css";
import "../workspaces/commerce/commerce.css";
import "../workspaces/customer/offerings.css";
import "./showcase.css";

function Showcase() {
  const [opener, setOpener] = useState<HTMLButtonElement | null>(null);
  return <div className="application-shell mobile-workspace">
    <main className="workspace-main">
      <div className="workspace-page">
        <WorkspacePageHeading title="Zonited UI showcase" />
        <nav className="workspace-resource__heading" aria-label="Showcase sections">
          <a className="workspace-inline-link" href="#showcase-controls">Controls</a>
          <a className="workspace-inline-link" href="#showcase-reads">Read recovery</a>
          <a className="workspace-inline-link" href="#showcase-writes">Write recovery</a>
        </nav>
        <section className="workspace-resource workspace-list" aria-labelledby="showcase-controls">
          <h2 id="showcase-controls">Controls and scope</h2>
          <div className="workspace-scope">
            <span className="workspace-scope__label">Your locality</span>
            <strong className="workspace-scope__name">Greenwood Residency Phase Two, East Courtyard Apartments</strong>
          </div>
          <label className="workspace-field">Business name
            <input className="workspace-input" defaultValue="Greenwood Laundry" />
          </label>
          <label className="workspace-choice">
            <input type="checkbox" className="workspace-choice__input" defaultChecked />
            <span>Send order updates</span>
          </label>
          <div className="workspace-actions">
            <button className="button button--primary" type="button" aria-haspopup="dialog" onClick={event => setOpener(event.currentTarget)}>Open dialog</button>
            <button className="button button--secondary" type="button" disabled>Unavailable action</button>
          </div>
          {opener && <WorkspaceDialog title="Choose a locality" size="compact" opener={opener} onDismiss={() => setOpener(null)} actions={<>
            <button type="button" className="button button--primary" onClick={() => setOpener(null)}>Done</button>
            <button type="button" className="button button--secondary" onClick={() => setOpener(null)}>Cancel</button>
          </>}>
            <label className="workspace-field">Locality<select className="workspace-input"><option>Greenwood Residency</option></select></label>
          </WorkspaceDialog>}
        </section>
        <section className="customer-offerings workspace-list" aria-labelledby="showcase-rows">
          <h2 id="showcase-rows">Service row</h2>
          <div className="offering-menu-list">
            <ResourceLink className="offering-menu-entry" href="#showcase-writes">Laundry pickup <span aria-hidden="true">›</span></ResourceLink>
          </div>
        </section>
        <RecoveryExamples />
      </div>
    </main>
  </div>;
}

if (import.meta.env.DEV) {
  createRoot(document.getElementById("root")!).render(<Showcase />);
}
