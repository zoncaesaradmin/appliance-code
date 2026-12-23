import type {
  APIToken,
  ApplianceCapabilityInfo,
  ApplianceFileListResult,
  ApplianceFileUploadResult,
  ApplianceIdentity,
  ApplianceMetadataBundleStatus,
  ApplianceProfile,
  ApplianceSetupState,
  AuditEventsResult,
  CapabilitiesResponse,
  ConfigurationRevision,
  ControlPlaneUser,
  CreateRegistryGrantRequest,
  CreateTokenRequest,
  CreateTokenResponse,
  DNSRecord,
  DNSRecordsResult,
  FocusContent,
  Health,
  HostHealth,
  HostInfo,
  HostMDNSApplyRequest,
  HostMDNSStatus,
  HostWifiAPApplyRequest,
  HostWifiApplyRequest,
  HostWifiAPStatus,
  HostWifiScanResult,
  HostWifiStatus,
  ImportInferenceModelRequest,
  InferenceCatalog,
  InferenceImportProgress,
  InferenceLoadProgress,
  InferenceModel,
  InferenceNode,
  InferenceRuntimeStatus,
  LicensingStatus,
  LoginResponse,
  MetadataBundleInstallResponse,
  MetadataBundleValidationResult,
  NotificationItem,
  OperatorUser,
  ProfileActivationResponse,
  ProfileValidationResult,
  RegistryDescriptor,
  RegistryGrant,
  Session,
  SetupStatus,
  UpsertDNSRecordRequest,
  Version
} from "../../../types";

export type OperatorOutreachRequest = { phone: string; channel_id?: string; opt_in_confirmed: boolean };

export interface ControlPlaneClient {
  getSetupStatus(): Promise<SetupStatus>;
  getCapabilities(): Promise<CapabilitiesResponse>;
  createFirstAdmin(username: string, password: string, displayName: string): Promise<void>;
  listOperatorUsers(signal?: AbortSignal): Promise<OperatorUser[]>;
  createOperatorUser(request: { username: string; password: string }): Promise<OperatorUser>;
  listUsers(signal?: AbortSignal): Promise<ControlPlaneUser[]>;
  createUser(request: { username: string; password: string }): Promise<ControlPlaneUser>;
  sendOperatorOutreach(request: OperatorOutreachRequest): Promise<{ status: string; user_state?: string; reason?: string }>;
  login(username: string, password: string, domain?: string): Promise<LoginResponse>;
  loginAsOperator(username: string, password: string, domain?: string): Promise<LoginResponse>;
  loginAsGuest(name: string): Promise<LoginResponse>;
  refresh(): Promise<LoginResponse>;
  logout(): Promise<void>;
  changePassword(currentPassword: string, newPassword: string): Promise<void>;
  getSession(): Promise<Session>;
  getVersion(signal?: AbortSignal): Promise<Version>;
  getReady(signal?: AbortSignal): Promise<Health>;
  getIdentity(signal?: AbortSignal): Promise<ApplianceIdentity>;
  downloadApplianceCA(): Promise<Blob>;
  listTokens(signal?: AbortSignal): Promise<APIToken[]>;
  createToken(request: CreateTokenRequest): Promise<CreateTokenResponse>;
  deleteToken(id: string): Promise<void>;
  listDNSRecords(signal?: AbortSignal): Promise<DNSRecordsResult>;
  upsertDNSRecord(name: string, request: UpsertDNSRecordRequest): Promise<DNSRecord>;
  deleteDNSRecord(name: string): Promise<void>;
  listRepositories(signal?: AbortSignal): Promise<string[]>;
  listRepositoryTags(repository: string, signal?: AbortSignal): Promise<string[]>;
  listRepositoryReferrers(repository: string, digest: string): Promise<RegistryDescriptor[]>;
  listRegistryGrants(signal?: AbortSignal): Promise<RegistryGrant[]>;
  createRegistryGrant(request: CreateRegistryGrantRequest): Promise<RegistryGrant>;
  deleteRegistryGrant(id: string): Promise<void>;
  listApplianceFiles(path?: string, signal?: AbortSignal): Promise<ApplianceFileListResult>;
  uploadApplianceFile(path: string, file: File): Promise<ApplianceFileUploadResult>;
  downloadApplianceFile(path: string): Promise<Blob>;
  deleteApplianceFile(path: string): Promise<void>;
  listVideoLibrary(path?: string, signal?: AbortSignal): Promise<ApplianceFileListResult>;
  uploadVideoLibraryFile(path: string, file: File): Promise<ApplianceFileUploadResult>;
  downloadVideoLibraryFile(path: string): Promise<Blob>;
  prepareVideoPlayback(): Promise<void>;
  videoStreamURL(path: string): string;
  deleteVideoLibraryFile(path: string): Promise<void>;
  getFocusContent(signal?: AbortSignal): Promise<FocusContent | null>;
  putFocusContent(content: Pick<FocusContent, "resourceType" | "resourcePath" | "title" | "message">): Promise<FocusContent>;
  clearFocusContent(): Promise<void>;
  getLicensingStatus(signal?: AbortSignal): Promise<LicensingStatus>;
  getLicensingEntitlements(): Promise<string[]>;
  acceptBaseEntitlement(): Promise<LicensingStatus>;
  importLicense(document: string): Promise<LicensingStatus>;
  getApplianceSetupState(signal?: AbortSignal): Promise<ApplianceSetupState>;
  listNotifications(signal?: AbortSignal): Promise<NotificationItem[]>;
  acknowledgeNotification(id: string): Promise<void>;
  listApplianceCapabilities(): Promise<ApplianceCapabilityInfo[]>;
  listApplianceProfiles(signal?: AbortSignal): Promise<ApplianceProfile[]>;
  validateApplianceProfile(id: string): Promise<ProfileValidationResult>;
  activateApplianceProfile(id: string): Promise<ProfileActivationResponse>;
  getMetadataBundleStatus(signal?: AbortSignal): Promise<ApplianceMetadataBundleStatus>;
  validateMetadataBundle(file: File, signature?: string): Promise<MetadataBundleValidationResult>;
  installMetadataBundle(file: File, signature?: string): Promise<MetadataBundleInstallResponse>;
  rollbackMetadataBundle(): Promise<ApplianceMetadataBundleStatus>;
  getHostInfo(): Promise<HostInfo>;
  getHostHealth(): Promise<HostHealth>;
  getHostWifi(signal?: AbortSignal): Promise<HostWifiStatus>;
  enableHostWifi(): Promise<HostWifiStatus>;
  scanHostWifi(): Promise<HostWifiScanResult>;
  applyHostWifi(request: HostWifiApplyRequest): Promise<HostWifiStatus>;
  getHostWifiAP(): Promise<HostWifiAPStatus>;
  applyHostWifiAP(request: HostWifiAPApplyRequest): Promise<HostWifiAPStatus>;
  getHostMDNS(): Promise<HostMDNSStatus>;
  applyHostMDNS(request: HostMDNSApplyRequest): Promise<HostMDNSStatus>;
  getInferenceStatus(signal?: AbortSignal): Promise<InferenceRuntimeStatus>;
  getInferenceCatalog(params?: { sort?: "parameters" | "memory" | "name"; order?: "asc" | "desc" }, signal?: AbortSignal): Promise<InferenceCatalog>;
  listInferenceModels(signal?: AbortSignal): Promise<InferenceModel[]>;
	listInferenceNodes(signal?: AbortSignal): Promise<InferenceNode[]>;
  importInferenceModel(request: ImportInferenceModelRequest): Promise<InferenceImportProgress>;
  getInferenceImportProgress(nodeRef?: string, signal?: AbortSignal): Promise<InferenceImportProgress>;
  loadInferenceModel(modelId: string, nodeRef?: string): Promise<InferenceLoadProgress>;
  getInferenceLoadProgress(nodeRef?: string, signal?: AbortSignal): Promise<InferenceLoadProgress>;
  deleteInferenceModel(modelId: string, nodeRef?: string): Promise<void>;
  launchAIWorkspace(): Promise<void>;
  listConfigurationBackups(signal?: AbortSignal): Promise<ConfigurationBackupList>;
  createConfigurationBackup(): Promise<ConfigurationBackup>;
  exportConfigurationBackup(archiveId?: string): Promise<ConfigurationRevision>;
  previewConfigurationRestore(source: ConfigurationRestoreSource): Promise<ConfigurationRestorePreview>;
  restoreConfigurationBackup(source: ConfigurationRestoreSource, confirmation: string): Promise<ConfigurationRestoreResult>;
  createSystemBackup(archive: string): Promise<SystemBackupOperation>;
  getSystemBackup(id: string, signal?: AbortSignal): Promise<SystemBackupOperation>;
  restoreSystemBackup(id: string): Promise<SystemBackupOperation>;
  listAuditEvents(params?: { limit?: number; cursor?: string }, signal?: AbortSignal): Promise<AuditEventsResult>;
}
export type SystemBackupOperation = { id: string; status: string; message?: string; recoverySetPath?: string };
type BackupSchemas = import("../../../openapi-types").components["schemas"];
export type ConfigurationBackup = BackupSchemas["ConfigurationBackup"];
export type ConfigurationBackupList = BackupSchemas["ConfigurationBackupList"];
export type ConfigurationRestorePreview = BackupSchemas["ConfigurationRestorePreview"];
export type ConfigurationRestoreResult = BackupSchemas["ConfigurationRestoreResult"];
export type ConfigurationRestoreSource = { archiveId: string; payload?: never } | { archiveId?: never; payload: unknown };
