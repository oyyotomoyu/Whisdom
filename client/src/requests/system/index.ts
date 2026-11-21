import { request } from "../core";
import type { ModelInfo, SystemConfig } from "./types";

export async function listModels(): Promise<ModelInfo[]> {
  return request<ModelInfo[]>("/models");
}

export async function getCurrentModel(): Promise<ModelInfo> {
  return request<ModelInfo>("/models/current");
}

export async function activateModel(id: string): Promise<void> {
  await request<void>(`/models/${id}/activate`, { method: "POST" });
}

export async function getSystemConfig(): Promise<SystemConfig> {
  return request<SystemConfig>("/config");
}

export async function updateSystemConfig(trainingMaterialPath: string): Promise<SystemConfig> {
  return request<SystemConfig>("/config", {
    method: "PATCH",
    body: JSON.stringify({ training_material_path: trainingMaterialPath }),
  });
}

export type * from "./types";
