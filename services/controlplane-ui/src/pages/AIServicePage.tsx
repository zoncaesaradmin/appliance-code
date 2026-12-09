import React from "react";
import { PageFrame } from "../components";
import { navigate } from "../lib/navigate";
import { useInferenceController } from "../workspaces/console/inference/useInferenceController";
import { ModelLibraryCard } from "../workspaces/console/inference/ModelLibraryCard";
import { EnabledModelsCard } from "../workspaces/console/inference/EnabledModelsCard";
import { ClientSettingsDialog } from "../workspaces/console/inference/ClientSettingsDialog";

export function AIServicePage(): React.JSX.Element {
  const controller = useInferenceController();
  const { error, inventory, message } = controller;
  return (
    <PageFrame
      title="AI Services"
      eyebrow="Admin"
      description="Download models to an inference node, then enable one model on that node."
      pathname="/admin/ai-services"
      onNavigate={navigate}
      tabs={[]}
    >
      <div className="stack">
        {error || inventory.error ? (
          <div className="message message--error" role="alert">
            {error || "Could not refresh downloaded models. Displayed download status may be outdated."}
          </div>
        ) : null}
        {message ? <div className="message" role="status">{message}</div> : null}
        <div className="ai-services-layout">
          <ModelLibraryCard {...controller} />
          <EnabledModelsCard {...controller} />
        </div>
      </div>
      <ClientSettingsDialog {...controller} />
    </PageFrame>
  );
}
