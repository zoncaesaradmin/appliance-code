import React from "react";
import { Button, Card, EmptyState } from "../../../components";

import { capabilitiesFor, experienceLabel, formatGiB, loadInFlight, progressLabel } from "./modelPresentation";
import type { InferenceController } from "./useInferenceController";

export function ModelLibraryCard(props: Pick<InferenceController, "nodes" | "selectedNodeRef" | "setSelectedNodeRef" | "busy" | "catalogStatus" | "options" | "catalog" | "models" | "setSelectedId" | "enabledModelIDs" | "selectableOptions" | "selectedId" | "downloaded" | "selected" | "selectedSummary" | "selectedCapabilities" | "showProgress" | "importProgress" | "loadProgress" | "selectedDownloaded" | "selectedEnabled" | "startLoad" | "loadButtonLabel" | "removeModel" | "startDownload">): React.JSX.Element {
  const { nodes, selectedNodeRef, setSelectedNodeRef, busy, catalogStatus, options, catalog, models, setSelectedId, enabledModelIDs, selectableOptions, selectedId, downloaded, selected, selectedSummary, selectedCapabilities, showProgress, importProgress, loadProgress, selectedDownloaded, selectedEnabled, startLoad, loadButtonLabel, removeModel, startDownload } = props;
  return (
    <Card
            className="ai-services-layout__models"
            title="Model library"
			subtitle="Downloaded models stay on the selected inference node. Each node serves one model at a time."
          >
			{nodes.length > 0 ? (
				<label className="flex flex-col gap-1">
					Inference node
					<select className="rounded-lg border border-slate-300 px-3 py-2" value={selectedNodeRef} onChange={(event) => setSelectedNodeRef(event.target.value)} disabled={busy !== ""} aria-label="Select inference node">
						{nodes.map((node) => <option key={node.ref} value={node.ref}>{`${node.name}${node.ready ? "" : " (not ready)"}`}</option>)}
					</select>
				</label>
			) : null}
            {catalogStatus.text ? (
              <p
                className={catalogStatus.tone === "error" ? "message message--error" : "message"}
                role={catalogStatus.tone === "error" ? "alert" : "status"}
              >
                {catalogStatus.text}
              </p>
            ) : null}
            {options.length === 0 ? (
              <EmptyState
                message={
                  catalog?.refreshing
                    ? "Discovering models…"
                    : (catalog?.items?.length ?? 0) > 0
                      ? "No catalog models currently fit this appliance's estimated memory or storage. Downloaded models still appear here."
                      : "No models are available yet. Downloaded models still appear here."
                }
              />
            ) : (
              <div className="stack">
                <section className="model-inventory" aria-labelledby="downloaded-models-title">
                  <div className="model-inventory__heading">
                    <div>
                      <h3 id="downloaded-models-title">Downloaded models</h3>
                      <p>Stored locally. One model can be enabled on this inference node.</p>
                    </div>
                    <span className="pill">{models.length}</span>
                  </div>
                  {models.length > 0 ? (
                    <div className="model-inventory__list">
                      {models.map((model) => (
                        <button
                          className="model-inventory__item"
                          type="button"
                          key={model.id}
                          onClick={() => setSelectedId(model.id)}
                          disabled={busy !== ""}
                        >
                          <strong>{model.id}</strong>
                          <span className={enabledModelIDs.has(model.id) ? "pill pill--navy" : "pill"}>
                            {enabledModelIDs.has(model.id)
                              ? `Downloaded · enabled · ${experienceLabel(capabilitiesFor(model))}`
                              : `Downloaded · ${experienceLabel(capabilitiesFor(model))}`}
                          </span>
                        </button>
                      ))}
                    </div>
                  ) : (
                    <p className="model-inventory__empty">No models have been downloaded yet.</p>
                  )}
                </section>
                <label className="flex flex-col gap-1">
                  Choose a model
                  <select
                    className="rounded-lg border border-slate-300 px-3 py-2"
                    value={selectableOptions.some((entry) => entry.id === selectedId) ? selectedId : ""}
                    onChange={(event) => setSelectedId(event.target.value)}
                    aria-label="Select model"
                    disabled={busy !== ""}
                  >
                    <option value="" disabled>
                      {selectableOptions.length > 0 ? "Choose a fitting model" : "No models currently fit"}
                    </option>
                    {selectableOptions.map((entry) => (
                      <option key={entry.id} value={entry.id}>
                        {`${entry.id} (${experienceLabel(capabilitiesFor(models.find((model) => model.id === entry.id), entry))}${
                          enabledModelIDs.has(entry.id) ? " · downloaded · enabled" : downloaded.has(entry.id) ? " · downloaded" : ""
                        })`}
                      </option>
                    ))}
                  </select>
                </label>
                {selected ? (
                  <>
                    <p className="text-sm text-slate-600" role="status" aria-live="polite">
                      {selectedSummary}
                    </p>
							<p className="text-sm text-slate-600" role="status">
								{selectedCapabilities.verification === "unverified"
									? "Capability unverified: registry metadata was unavailable. Download the model to check its tool support with the local runtime."
									: selectedCapabilities.codexCompatible
									? "Tool-capable: workspace tools and compatible client settings are available after this model is enabled."
									: "Chat-capable: this model can answer questions but is not configured for workspace tools or Codex."}
							</p>
                    {showProgress && importProgress ? (
                      <div className="import-progress" role="status" aria-live="polite">
                        <div className="import-progress__label">{progressLabel(importProgress)}</div>
                        {typeof importProgress.percent === "number" ? (
                          <progress className="import-progress__bar" max={100} value={importProgress.percent} />
                        ) : (
                          <progress className="import-progress__bar" max={100} />
                        )}
                        <div className="import-progress__detail">
                          {typeof importProgress.percent === "number"
                            ? `${importProgress.percent}%`
                            : "Progress updating…"}
                          {importProgress.bytesDownloaded || importProgress.bytesTotal
                            ? ` · ${formatGiB(importProgress.bytesDownloaded || 0)}${
                                importProgress.bytesTotal ? ` / ${formatGiB(importProgress.bytesTotal)}` : ""
                              }`
                            : ""}
                        </div>
                      </div>
                    ) : null}
                    {loadInFlight(loadProgress?.state) ? (
                      <div className="import-progress" role="status" aria-live="polite">
                        <div className="import-progress__label">
                          {loadProgress?.message || "Loading model into the inference engine"}
                        </div>
                        <progress className="import-progress__bar" max={100} />
                        <div className="import-progress__detail">
                          {loadProgress?.oomKilled
                            ? "Engine pod was OOMKilled"
                            : loadProgress?.enginePhase
                              ? `Engine pod phase: ${loadProgress.enginePhase}`
                              : "Waiting for the engine Deployment to become ready…"}
                        </div>
                      </div>
                    ) : null}
                    <div className="button-row">
                      {selectedDownloaded ? (
                        <>
                          <Button
                            type="button"
                            disabled={busy !== "" || selectedEnabled}
                            onClick={() => void startLoad(selected.id)}
                          >
                            {loadButtonLabel}
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            disabled={busy !== ""}
                            onClick={() =>
							void removeModel(selected.id)
                            }
                          >
                            Remove
                          </Button>
                        </>
                      ) : (
                        <Button
                          type="button"
                          disabled={busy !== "" || !selected.eligible}
                          onClick={() => void startDownload(selected)}
                        >
                          {busy === `download:${selected.id}` ? "Downloading…" : "Download"}
                        </Button>
                      )}
                    </div>
                  </>
                ) : null}
              </div>
            )}
          </Card>
  );
}
