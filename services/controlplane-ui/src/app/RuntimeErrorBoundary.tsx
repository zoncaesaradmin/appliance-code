import React from "react";
import { BrandMark } from "../components/BrandMark";

type RuntimeErrorBoundaryState = { failed: boolean };

/** Keep one client-side render failure from turning the whole appliance UI blank. */
export class RuntimeErrorBoundary extends React.Component<React.PropsWithChildren, RuntimeErrorBoundaryState> {
  state: RuntimeErrorBoundaryState = { failed: false };

  static getDerivedStateFromError(): RuntimeErrorBoundaryState {
    return { failed: true };
  }

  componentDidCatch(error: unknown): void {
    // Keep the diagnostic in the browser console for operators without
    // exposing implementation details in the member-facing UI.
    console.error("controlplane UI render failed", error);
  }

  render(): React.JSX.Element {
    if (this.state.failed) {
      return <div className="boot-screen">
        <div className="boot-card">
          <BrandMark />
          <h1>We could not open this view</h1>
          <p>Reload the page and try again. If the problem continues, ask an operator to check the UI service logs.</p>
          <button className="button button--primary" type="button" onClick={() => window.location.reload()}>Reload page</button>
        </div>
      </div>;
    }
    return this.props.children as React.JSX.Element;
  }
}
