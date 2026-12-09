import { ApiError } from "../../../platform/api/transport";
import type {
  ImportInferenceModelRequest,
  InferenceCatalog,
  InferenceImportProgress,
  InferenceLoadProgress,
  InferenceModel,
  InferenceNode,
  InferenceRuntimeStatus
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createInferenceClient({ request: send }: ConsoleTransport) {
  return {
    async getInferenceStatus(signal?: AbortSignal): Promise<InferenceRuntimeStatus> {
    return send("/api/v1/inference/status", { signal });
    },

    async getInferenceCatalog(
      params: { sort?: "parameters" | "memory" | "name"; order?: "asc" | "desc" } = { sort: "parameters", order: "desc" }, signal?: AbortSignal
    ): Promise<InferenceCatalog> {
      const query = new URLSearchParams();
      query.set("sort", params.sort ?? "parameters");
      query.set("order", params.order ?? "desc");
      return send(`/api/v1/inference/models/catalog?${query.toString()}`, { signal });
    },

    async listInferenceModels(signal?: AbortSignal): Promise<InferenceModel[]> {
    const result = await send<{ items?: InferenceModel[] }>("/api/v1/inference/models", { signal });
    return result.items || [];
    },

    async listInferenceNodes(signal?: AbortSignal): Promise<InferenceNode[]> {
    const result = await send<{ items?: InferenceNode[] }>("/api/v1/inference/nodes", { signal });
    return result.items || [];
    },

    async importInferenceModel(request: ImportInferenceModelRequest): Promise<InferenceImportProgress> {
    return send("/api/v1/inference/models/imports", { method: "POST", body: request });
    },

    async getInferenceImportProgress(nodeRef?: string, signal?: AbortSignal): Promise<InferenceImportProgress> {
      return send(`/api/v1/inference/models/imports/progress${nodeRef ? `?nodeRef=${encodeURIComponent(nodeRef)}` : ""}`, { signal });
    },

    async loadInferenceModel(modelId: string, nodeRef?: string): Promise<InferenceLoadProgress> {
      return send(`/api/v1/inference/models/load`, { method: "POST", body: { modelId, ...(nodeRef ? { nodeRef } : {}) } });
    },

    async getInferenceLoadProgress(nodeRef?: string, signal?: AbortSignal): Promise<InferenceLoadProgress> {
      return send(`/api/v1/inference/models/load/progress${nodeRef ? `?nodeRef=${encodeURIComponent(nodeRef)}` : ""}`, { signal });
    },

    async deleteInferenceModel(modelId: string, nodeRef?: string): Promise<void> {
      await send(`/api/v1/inference/models/delete`, { method: "POST", body: { modelId, ...(nodeRef ? { nodeRef } : {}) } });
    },

    async launchAIWorkspace(): Promise<void> {
      // The grant is intentionally kept in this stack frame only. It is posted
      // as a form field to the gateway, never placed in a URL or browser storage.
      const response = await send<{ grant: string }>("/api/v1/webui/launch", { method: "POST" });
      if (!response.grant) throw new ApiError(500, "Workspace launch did not return a grant");
      const form = document.createElement("form");
      form.method = "POST";
      form.action = "/webui/launch";
      const grant = document.createElement("input");
      grant.type = "hidden";
      grant.name = "grant";
      grant.value = response.grant;
      form.append(grant);
      document.body.append(form);
      form.submit();
    }
  };
}
