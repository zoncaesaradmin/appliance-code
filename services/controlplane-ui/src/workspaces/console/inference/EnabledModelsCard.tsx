import React from "react";
import { Button, Card, EmptyState } from "../../../components";

import { servingStatusLabel } from "./modelPresentation";
import type { InferenceController } from "./useInferenceController";

export function EnabledModelsCard(props: Pick<InferenceController, "status" | "enabledInstances" | "clientSettings" | "setShowClientSettings" | "readyModelId" | "readyCapabilities">): React.JSX.Element {
  const { status, enabledInstances, clientSettings, setShowClientSettings, readyModelId, readyCapabilities } = props;
  return (
    <Card
            className="ai-services-layout__status"
            title="Enabled models"
            subtitle="This appliance currently supports one enabled model per inference node."
          >
            {status ? (
              <div className="stack">
                <div className="detail-list">
                  <div>
                    <span>Runtime</span>
                    <strong>
                      {status.engine} · {status.architecture}
                    </strong>
                  </div>
                  <div>
                    <span>Acceleration</span>
                    <strong>
                      {status.acceleration || "unknown"}
                      {typeof status.gpuAvailable === "boolean"
                        ? status.gpuAvailable
                          ? " · GPU available"
                          : " · GPU unavailable"
                        : ""}
                    </strong>
                  </div>
                  <div>
                    <span>Runtime status</span>
                    <strong>{servingStatusLabel(status)}</strong>
                  </div>
                </div>
                {enabledInstances.length > 0 ? (
                  <div className="enabled-model-list" aria-label="Enabled models">
                    {enabledInstances.map((instance) => (
                      <section className="enabled-model-list__instance" key={instance.id}>
                        <div className="enabled-model-list__heading">
                          <strong>{instance.id === "default" ? "Default instance" : instance.id}</strong>
                          <span>
                            {[instance.nodeRef, instance.runtimeRef, instance.endpointRef, `${instance.replicas} replica${instance.replicas === 1 ? "" : "s"}`]
                              .filter(Boolean)
                              .join(" · ")}
                          </span>
                        </div>
                        {instance.models.map((modelID) => (
                          <div className="enabled-model-list__model" key={modelID}>
                            <strong>{modelID}</strong>
                            <span className="pill pill--navy">Enabled</span>
                          </div>
                        ))}
                      </section>
                    ))}
                  </div>
                ) : (
                  <EmptyState message="No enabled model. Enable a downloaded model to make it available to clients." />
                )}
                {clientSettings ? (
                  <div className="button-row">
                    <Button type="button" variant="ghost" onClick={() => setShowClientSettings(true)}>
                      Copy OpenAI client settings
                    </Button>
                  </div>
                ) : null}
				{readyModelId && !readyCapabilities.codexCompatible ? (
				  <p className="text-sm text-slate-600">
					This enabled model is chat-capable. Client settings are hidden because its runtime profile has not been configured for tool calling.
				  </p>
				) : null}
              </div>
            ) : (
              <EmptyState message="Inference runtime status is unavailable." />
            )}
          </Card>
  );
}
