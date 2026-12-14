import React from "react";
import ReactDOM from "react-dom/client";
import { App } from "./app/App";
import { RuntimeErrorBoundary } from "./app/RuntimeErrorBoundary";
import "./styles.css";
import "./platform/components/workspace.css";

if (import.meta.env.PROD && "serviceWorker" in navigator) {
  window.addEventListener("load", () => {
    void navigator.serviceWorker.register("/sw.js", { scope: "/" });
  });
}

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <RuntimeErrorBoundary>
      <App />
    </RuntimeErrorBoundary>
  </React.StrictMode>
);
