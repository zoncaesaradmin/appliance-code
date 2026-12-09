import React from "react";
import { Button } from "../../../components";

import type { InferenceController } from "./useInferenceController";

export function ClientSettingsDialog(props: Pick<InferenceController, "showClientSettings" | "clientSettings" | "setShowClientSettings" | "copiedKey" | "copyText">): React.JSX.Element | null {
  const { showClientSettings, clientSettings, setShowClientSettings, copiedKey, copyText } = props;
  return (
    showClientSettings && clientSettings ? (
        <div
          className="video-modal-scrim"
          role="presentation"
          onClick={() => setShowClientSettings(false)}
        >
          <div
            className="video-modal"
            role="dialog"
            aria-modal="true"
            aria-labelledby="openai-client-settings-title"
            onClick={(event) => event.stopPropagation()}
          >
            <h2 id="openai-client-settings-title">Copy OpenAI client settings</h2>
            <p>
              Use these values in your OpenAI-compatible client. Put the provider settings in one
              config file, and the model catalog JSON in a separate catalog file. Create an appliance
              API token with inference permissions and export it as <code>INFERENCE_API_KEY</code>.
            </p>
            <div className="stack">
              <div>
                <strong>Base URL</strong>
                <pre className="mt-2 overflow-x-auto rounded-lg bg-slate-100 p-3 text-xs">{clientSettings.baseURL}</pre>
              </div>
              <div>
                <strong>Model id</strong>
                <pre className="mt-2 overflow-x-auto rounded-lg bg-slate-100 p-3 text-xs">{clientSettings.modelId}</pre>
              </div>
              <div>
                <strong>Provider config</strong>
                <p className="video-modal__hint">
                  Example: paste into <code>~/.codex/zon.config.toml</code> and point{" "}
                  <code>model_catalog_json</code> at your catalog file.
                </p>
                <pre className="mt-2 max-h-48 overflow-auto rounded-lg bg-slate-100 p-3 text-xs whitespace-pre-wrap">
                  {clientSettings.providerToml}
                </pre>
                <div className="button-row mt-2">
                  <Button type="button" variant="ghost" onClick={() => void copyText("provider", clientSettings.providerToml)}>
                    {copiedKey === "provider" ? "Copied" : "Copy provider config"}
                  </Button>
                </div>
              </div>
              <div>
                <strong>Model catalog</strong>
                <p className="video-modal__hint">
                  Example: save as <code>~/.codex/zon_model_catalog.json</code>. Keep the slug equal
                  to the served model id.
                </p>
                <pre className="mt-2 max-h-48 overflow-auto rounded-lg bg-slate-100 p-3 text-xs whitespace-pre-wrap">
                  {clientSettings.catalogJson}
                </pre>
                <div className="button-row mt-2">
                  <Button type="button" variant="ghost" onClick={() => void copyText("catalog", clientSettings.catalogJson)}>
                    {copiedKey === "catalog" ? "Copied" : "Copy catalog JSON"}
                  </Button>
                </div>
              </div>
            </div>
            <div className="button-row mt-4">
              <Button type="button" onClick={() => void copyText("all", clientSettings.copyAll)}>
                {copiedKey === "all" ? "Copied" : "Copy all"}
              </Button>
              <Button type="button" variant="ghost" onClick={() => setShowClientSettings(false)}>
                Close
              </Button>
            </div>
          </div>
        </div>
      ) : null
  );
}
