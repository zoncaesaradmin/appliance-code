import type { SettingsObjectSchema, SettingsValidator } from "../../../platform/components/SettingsForm";
import type { ProviderSettings } from "./types";

export const settingsSchema: SettingsObjectSchema;
export const validate: SettingsValidator<ProviderSettings>;
