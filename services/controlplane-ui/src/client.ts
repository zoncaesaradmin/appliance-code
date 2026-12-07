import { clearAuth, loadAuth, saveAuth } from "./auth";
import type {
  APIToken,
  ApplianceIdentity,
  CapabilitiesResponse,
  CreateRegistryGrantRequest,
  CreateTokenRequest,
  CreateTokenResponse,
  DNSRecord,
  DNSRecordsResult,
  Health,
  LicensingStatus,
  LoginResponse,
  NotificationItem,
  ControlPlaneUser,
  OperatorUser,
  ProfileActivationResponse,
  ProfileValidationResult,
  RegistryDescriptor,
  RegistryGrant,
  Session,
  SetupStatus,
  UpsertDNSRecordRequest,
  Version,
  ApplianceCapabilityInfo,
  ApplianceProfile,
  ApplianceMetadataBundleStatus,
  ApplianceSetupState,
  MetadataBundleInstallResponse,
  MetadataBundleValidationResult,
  HostInfo,
  HostHealth,
  HostWifiStatus,
  HostWifiApplyRequest,
  HostWifiScanResult,
  HostWifiAPStatus,
  HostWifiAPApplyRequest,
  HostMDNSStatus,
  HostMDNSApplyRequest,
  ApplianceFileListResult,
  ApplianceFileUploadResult,
  AuditEventsResult,
  FocusContent,
  InferenceRuntimeStatus,
  InferenceCatalog,
  InferenceModel,
  ImportInferenceModelRequest,
  InferenceImportProgress,
  InferenceLoadProgress,
  InferenceNode,
  ConfigurationRevision
} from "./types";

function encodeApplianceFilePath(path: string): string {
  const trimmed = path.trim().replace(/^\/+/, "").replace(/\/+$/, "");
  if (!trimmed) {
    return "/api/v1/files";
  }
  return `/api/v1/files/${trimmed
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/")}`;
}

function encodeVideoLibraryPath(path: string): string {
  const trimmed = path.trim().replace(/^\/+/, "").replace(/\/+$/, "");
  if (!trimmed) {
    return "/api/v1/video/library";
  }
  return `/api/v1/video/library/${trimmed
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/")}`;
}

function encodeVideoStreamPath(path: string): string {
  const trimmed = path.trim().replace(/^\/+/, "").replace(/\/+$/, "");
  return `/api/v1/video/stream/${trimmed
    .split("/")
    .filter(Boolean)
    .map((segment) => encodeURIComponent(segment))
    .join("/")}`;
}

export class ApiError extends Error {
  status: number;
  detail: string;

  constructor(status: number, detail: string) {
    super(detail);
    this.status = status;
    this.detail = detail;
  }

  static async fromResponse(response: Response): Promise<ApiError> {
    let detail = response.statusText || "Request failed";
    const text = await response.text();
    if (!text.trim()) {
      return new ApiError(response.status, detail);
    }
    try {
      const body = JSON.parse(text) as { detail?: string; title?: string };
      detail = body.detail || body.title || detail;
    } catch {
      detail = text;
    }
    return new ApiError(response.status, detail);
  }
}

export type ProviderSummary = {
  id: string;
  name: string;
  description: string;
  active: boolean;
  created_at: string;
  updated_at: string;
};

export type ProviderMembership = {
  provider_id: string;
  user_id: string;
  role: string;
  active: boolean;
  created_at: string;
};

export type CreateProviderRequest = {
  name: string;
  description?: string;
  admin_user_id?: string;
};

export type AddProviderMemberRequest = {
  user_id: string;
  role: "provider-admin" | "provider-operator" | "provider-viewer";
};

export type ProviderApplication = {
  id: string;
  applicant_user_id: string;
  provider_id?: string;
  business_name: string;
  description: string;
  contact_notes?: string;
  status: "pending" | "needs-info" | "approved" | "rejected";
  review_reason?: string;
  requested_at: string;
  updated_at: string;
  reviewed_at?: string;
  reviewed_by?: string;
};
export type CatalogOffering = { slug: string; name: string; description: string; enabled: boolean; updated_at: string };
export type OfferingAccessRequest = {
  id: string;
  provider_id: string;
  provider_name?: string;
  operator_account_id: string;
  catalog_slug: string;
  requested_by: string;
  status: "pending" | "approved" | "rejected";
  review_reason?: string;
  requested_at: string;
  updated_at: string;
  reviewed_at?: string;
  reviewed_by?: string;
};
export type ProviderContext = { user_id: string; role?: string; operator: boolean; providers: ProviderSummary[]; application?: ProviderApplication };
export type BusinessTool = { tool_id: string; name: string; description: string; category: string };
export type ProviderTool = BusinessTool & { provider_id: string; enabled: boolean; configuration: Record<string, unknown>; updated_at?: string };
export type ProviderChannel = { provider_id: string; channel_id: string; audience: "provider"; secret_ref: string; enabled: boolean; created_at: string; updated_at: string };
export type OfferingSummary = {
  id: string;
  provider_id: string;
  catalog_slug: string;
  name: string;
  description: string;
  price_minor: number;
  currency: string;
  active: boolean;
  status: "draft" | "published" | "archived";
  version: number;
  capabilities?: string[];
  availability?: Record<string, unknown>;
  created_at: string;
  updated_at: string;
};
export type OfferingInput = Pick<OfferingSummary, "catalog_slug" | "name" | "description" | "price_minor" | "currency"> & { capabilities?: string[]; availability?: Record<string, unknown> };
export type OfferingCoverage = { offering_id: string; geo_zone_id: string };
export type OperatorOutreachRequest = { phone: string; channel_id?: string; opt_in_confirmed: boolean };

export interface ControlPlaneClient {
  getSetupStatus(): Promise<SetupStatus>;
  getCapabilities(): Promise<CapabilitiesResponse>;
  createFirstAdmin(username: string, password: string, displayName: string): Promise<void>;
  listOperatorUsers(): Promise<OperatorUser[]>;
  createOperatorUser(request: { username: string; password: string }): Promise<OperatorUser>;
  listUsers(): Promise<ControlPlaneUser[]>;
  createUser(request: { username: string; password: string }): Promise<ControlPlaneUser>;
  listProviders(): Promise<ProviderSummary[]>;
  listOperatorProviders(): Promise<ProviderSummary[]>;
  listProviderApplications(): Promise<ProviderApplication[]>;
  reviewProviderApplication(applicationID: string, request: { status: "approved" | "rejected" | "needs-info"; reason?: string }): Promise<ProviderApplication>;
  getProviderApplication(): Promise<ProviderApplication | null>;
  submitProviderApplication(request: { business_name: string; description?: string; contact_notes?: string }): Promise<ProviderApplication>;
  listOfferingCatalog(): Promise<CatalogOffering[]>;
  updateOfferingCatalog(updates: Array<Pick<CatalogOffering, "slug" | "enabled">>): Promise<CatalogOffering[]>;
  createProvider(request: CreateProviderRequest): Promise<ProviderSummary>;
  listProviderMembers(providerID: string): Promise<ProviderMembership[]>;
  addProviderMember(providerID: string, request: AddProviderMemberRequest): Promise<ProviderMembership>;
  getProviderContext(): Promise<ProviderContext>;
  listBusinessTools(): Promise<BusinessTool[]>;
  listOperatorOfferings(): Promise<CatalogOffering[]>;
  listProviderOfferingAccess(providerID: string): Promise<OfferingAccessRequest[]>;
  requestProviderOfferingAccess(providerID: string, catalogSlug: string): Promise<OfferingAccessRequest>;
  listOperatorOfferingAccessRequests(status?: OfferingAccessRequest["status"]): Promise<OfferingAccessRequest[]>;
  reviewOperatorOfferingAccessRequest(requestID: string, request: { status: "approved" | "rejected"; reason?: string }): Promise<OfferingAccessRequest>;
  updateProvider(providerID: string, request: { name?: string; description?: string; active?: boolean }): Promise<ProviderSummary>;
  listProviderTools(providerID: string): Promise<ProviderTool[]>;
  setProviderTool(providerID: string, toolID: string, request: { enabled: boolean; configuration?: Record<string, unknown> }): Promise<ProviderTool>;
  listProviderChannels(providerID: string): Promise<ProviderChannel[]>;
  setProviderChannel(providerID: string, request: { channel_id: string; secret_ref: string; enabled: boolean }): Promise<ProviderChannel>;
  listOfferings(providerID: string): Promise<OfferingSummary[]>;
  createOffering(providerID: string, request: OfferingInput): Promise<OfferingSummary>;
  updateOffering(providerID: string, offeringID: string, request: OfferingInput): Promise<OfferingSummary>;
  setOfferingStatus(providerID: string, offeringID: string, action: "publish" | "archive" | "draft"): Promise<OfferingSummary>;
  listOfferingCoverage(providerID: string, offeringID: string): Promise<OfferingCoverage[]>;
  addOfferingCoverage(providerID: string, offeringID: string, geoZoneID: string): Promise<OfferingCoverage>;
  deleteOfferingCoverage(providerID: string, offeringID: string, geoZoneID: string): Promise<void>;
  sendOperatorOutreach(request: OperatorOutreachRequest): Promise<{ status: string; user_state?: string; reason?: string }>;
  login(username: string, password: string, domain?: string): Promise<LoginResponse>;
  loginAsOperator(username: string, password: string, domain?: string): Promise<LoginResponse>;
  loginAsGuest(name: string): Promise<LoginResponse>;
  refresh(): Promise<LoginResponse>;
  logout(): Promise<void>;
  changePassword(currentPassword: string, newPassword: string): Promise<void>;
  getSession(): Promise<Session>;
  getVersion(): Promise<Version>;
  getReady(): Promise<Health>;
  getIdentity(): Promise<ApplianceIdentity>;
  downloadApplianceCA(): Promise<Blob>;
  listTokens(): Promise<APIToken[]>;
  createToken(request: CreateTokenRequest): Promise<CreateTokenResponse>;
  deleteToken(id: string): Promise<void>;
  listDNSRecords(): Promise<DNSRecordsResult>;
  upsertDNSRecord(name: string, request: UpsertDNSRecordRequest): Promise<DNSRecord>;
  deleteDNSRecord(name: string): Promise<void>;
  listRepositories(): Promise<string[]>;
  listRepositoryTags(repository: string): Promise<string[]>;
  listRepositoryReferrers(repository: string, digest: string): Promise<RegistryDescriptor[]>;
  listRegistryGrants(): Promise<RegistryGrant[]>;
  createRegistryGrant(request: CreateRegistryGrantRequest): Promise<RegistryGrant>;
  deleteRegistryGrant(id: string): Promise<void>;
  listApplianceFiles(path?: string): Promise<ApplianceFileListResult>;
  uploadApplianceFile(path: string, file: File): Promise<ApplianceFileUploadResult>;
  downloadApplianceFile(path: string): Promise<Blob>;
  deleteApplianceFile(path: string): Promise<void>;
  listVideoLibrary(path?: string): Promise<ApplianceFileListResult>;
  uploadVideoLibraryFile(path: string, file: File): Promise<ApplianceFileUploadResult>;
  downloadVideoLibraryFile(path: string): Promise<Blob>;
  prepareVideoPlayback(): Promise<void>;
  videoStreamURL(path: string): string;
  deleteVideoLibraryFile(path: string): Promise<void>;
  getFocusContent(): Promise<FocusContent | null>;
  putFocusContent(content: Pick<FocusContent, "resourceType" | "resourcePath" | "title" | "message">): Promise<FocusContent>;
  clearFocusContent(): Promise<void>;
  getLicensingStatus(): Promise<LicensingStatus>;
  getLicensingEntitlements(): Promise<string[]>;
  acceptBaseEntitlement(): Promise<LicensingStatus>;
  importLicense(document: string): Promise<LicensingStatus>;
  getApplianceSetupState(): Promise<ApplianceSetupState>;
  listNotifications(): Promise<NotificationItem[]>;
  acknowledgeNotification(id: string): Promise<void>;
  listApplianceCapabilities(): Promise<ApplianceCapabilityInfo[]>;
  listApplianceProfiles(): Promise<ApplianceProfile[]>;
  validateApplianceProfile(id: string): Promise<ProfileValidationResult>;
  activateApplianceProfile(id: string): Promise<ProfileActivationResponse>;
  getMetadataBundleStatus(): Promise<ApplianceMetadataBundleStatus>;
  validateMetadataBundle(file: File, signature?: string): Promise<MetadataBundleValidationResult>;
  installMetadataBundle(file: File, signature?: string): Promise<MetadataBundleInstallResponse>;
  rollbackMetadataBundle(): Promise<ApplianceMetadataBundleStatus>;
  getHostInfo(): Promise<HostInfo>;
  getHostHealth(): Promise<HostHealth>;
  getHostWifi(): Promise<HostWifiStatus>;
  enableHostWifi(): Promise<HostWifiStatus>;
  scanHostWifi(): Promise<HostWifiScanResult>;
  applyHostWifi(request: HostWifiApplyRequest): Promise<HostWifiStatus>;
  getHostWifiAP(): Promise<HostWifiAPStatus>;
  applyHostWifiAP(request: HostWifiAPApplyRequest): Promise<HostWifiAPStatus>;
  getHostMDNS(): Promise<HostMDNSStatus>;
  applyHostMDNS(request: HostMDNSApplyRequest): Promise<HostMDNSStatus>;
  getInferenceStatus(): Promise<InferenceRuntimeStatus>;
  getInferenceCatalog(params?: { sort?: "parameters" | "memory" | "name"; order?: "asc" | "desc" }): Promise<InferenceCatalog>;
  listInferenceModels(): Promise<InferenceModel[]>;
	listInferenceNodes(): Promise<InferenceNode[]>;
  importInferenceModel(request: ImportInferenceModelRequest): Promise<InferenceImportProgress>;
  getInferenceImportProgress(nodeRef?: string): Promise<InferenceImportProgress>;
  loadInferenceModel(modelId: string, nodeRef?: string): Promise<InferenceLoadProgress>;
  getInferenceLoadProgress(nodeRef?: string): Promise<InferenceLoadProgress>;
  deleteInferenceModel(modelId: string, nodeRef?: string): Promise<void>;
  launchAIWorkspace(): Promise<void>;
  captureConfiguration(): Promise<ConfigurationRevision>;
  importConfigurationPayload(payload: unknown, replace: boolean): Promise<ConfigurationRevision>;
  createSystemBackup(archive: Uint8Array): Promise<SystemBackupOperation>;
  getSystemBackup(id: string): Promise<SystemBackupOperation>;
  restoreSystemBackup(id: string): Promise<SystemBackupOperation>;
  listAuditEvents(params?: { limit?: number; cursor?: string }): Promise<AuditEventsResult>;
}
export type SystemBackupOperation = { id: string; status: string; message?: string; recoverySetPath?: string };

type RequestOptions = {
  method?: string;
  body?: unknown;
  rawBody?: string;
  contentType?: string;
  auth?: boolean;
  credentials?: RequestCredentials;
  retryAuth?: boolean;
};

export class RemoteControlPlaneClient implements ControlPlaneClient {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl.replace(/\/$/, "");
  }

  async getSetupStatus(): Promise<SetupStatus> {
    return this.request("/api/v1/setup/status");
  }

  async getCapabilities(): Promise<CapabilitiesResponse> {
    return this.request("/api/v1/capabilities");
  }

  async createFirstAdmin(username: string, password: string, displayName: string): Promise<void> {
    await this.request("/api/v1/setup/first-admin", {
      method: "POST",
      body: { username, password, displayName }
    });
  }

  async listOperatorUsers(): Promise<OperatorUser[]> {
    const response = await this.request<{ items: OperatorUser[] }>("/api/v1/operators");
    return response.items || [];
  }

  async createOperatorUser(request: { username: string; password: string }): Promise<OperatorUser> {
    return this.request<OperatorUser>("/api/v1/operators", { method: "POST", body: request });
  }

  async listUsers(): Promise<ControlPlaneUser[]> {
    const response = await this.request<{ items: ControlPlaneUser[] }>("/api/v1/users");
    return response.items || [];
  }

  async createUser(request: { username: string; password: string }): Promise<ControlPlaneUser> {
    return this.request<ControlPlaneUser>("/api/v1/users", { method: "POST", body: request });
  }

  async listProviders(): Promise<ProviderSummary[]> {
    const response = await this.request<{ providers: ProviderSummary[] }>("/api/provider/v1/providers", { auth: false, credentials: "include" });
    return response.providers || [];
  }

  async listOperatorProviders(): Promise<ProviderSummary[]> {
    const response = await this.request<{ providers: ProviderSummary[] }>("/api/v1/operator/providers");
    return response.providers || [];
  }

  async listProviderApplications(): Promise<ProviderApplication[]> {
    const response = await this.request<{ applications: ProviderApplication[] }>("/api/v1/operator/provider-applications");
    return response.applications || [];
  }

  async reviewProviderApplication(applicationID: string, request: { status: "approved" | "rejected" | "needs-info"; reason?: string }): Promise<ProviderApplication> {
    return this.request<ProviderApplication>(`/api/v1/operator/provider-applications/${encodeURIComponent(applicationID)}`, { method: "POST", body: request });
  }

  async getProviderApplication(): Promise<ProviderApplication | null> {
    try {
      return await this.request<ProviderApplication>("/api/provider/v1/onboarding/application", { auth: false, credentials: "include" });
    } catch (reason) {
      if (reason instanceof ApiError && reason.status === 404) return null;
      throw reason;
    }
  }

  async submitProviderApplication(request: { business_name: string; description?: string; contact_notes?: string }): Promise<ProviderApplication> {
    return this.request<ProviderApplication>("/api/provider/v1/onboarding/application", { method: "POST", body: request, auth: false, credentials: "include" });
  }

  async listOfferingCatalog(): Promise<CatalogOffering[]> {
    const response = await this.request<{ offerings: CatalogOffering[] }>("/api/v1/operator/offerings");
    return response.offerings || [];
  }

  async updateOfferingCatalog(updates: Array<Pick<CatalogOffering, "slug" | "enabled">>): Promise<CatalogOffering[]> {
    const response = await this.request<{ offerings: CatalogOffering[] }>("/api/v1/operator/offerings", { method: "PUT", body: { offerings: updates } });
    return response.offerings || [];
  }

  async createProvider(request: CreateProviderRequest): Promise<ProviderSummary> {
    return this.request<ProviderSummary>("/api/provider/v1/providers", { method: "POST", body: request, auth: false, credentials: "include" });
  }

  async listProviderMembers(providerID: string): Promise<ProviderMembership[]> {
    const response = await this.request<{ members: ProviderMembership[] }>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/members`, { auth: false, credentials: "include" });
    return response.members || [];
  }

  async addProviderMember(providerID: string, request: AddProviderMemberRequest): Promise<ProviderMembership> {
    return this.request<ProviderMembership>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/members`, { method: "POST", body: request, auth: false, credentials: "include" });
  }

  async getProviderContext(): Promise<ProviderContext> {
    return this.request<ProviderContext>("/api/provider/v1/me", { auth: false, credentials: "include" });
  }

  async listBusinessTools(): Promise<BusinessTool[]> {
    const response = await this.request<{ tools: BusinessTool[] }>("/api/provider/v1/tools", { auth: false, credentials: "include" });
    return response.tools || [];
  }

  async listOperatorOfferings(): Promise<CatalogOffering[]> {
    const response = await this.request<{ offerings: CatalogOffering[] }>("/api/provider/v1/operator-offerings", { auth: false, credentials: "include" });
    return response.offerings || [];
  }

  async listProviderOfferingAccess(providerID: string): Promise<OfferingAccessRequest[]> {
    const response = await this.request<{ requests: OfferingAccessRequest[] }>(`/api/provider/v1/offering-access/${encodeURIComponent(providerID)}`, { auth: false, credentials: "include" });
    return response.requests || [];
  }

  async requestProviderOfferingAccess(providerID: string, catalogSlug: string): Promise<OfferingAccessRequest> {
    return this.request<OfferingAccessRequest>(`/api/provider/v1/operator-offerings/${encodeURIComponent(catalogSlug)}/request`, { method: "POST", body: { provider_id: providerID }, auth: false, credentials: "include" });
  }

  async listOperatorOfferingAccessRequests(status?: OfferingAccessRequest["status"]): Promise<OfferingAccessRequest[]> {
    const query = status ? `?status=${encodeURIComponent(status)}` : "";
    const response = await this.request<{ requests: OfferingAccessRequest[] }>(`/api/v1/operator/offering-access-requests${query}`);
    return response.requests || [];
  }

  async reviewOperatorOfferingAccessRequest(requestID: string, request: { status: "approved" | "rejected"; reason?: string }): Promise<OfferingAccessRequest> {
    return this.request<OfferingAccessRequest>(`/api/v1/operator/offering-access-requests/${encodeURIComponent(requestID)}`, { method: "POST", body: request });
  }

  async updateProvider(providerID: string, request: { name?: string; description?: string; active?: boolean }): Promise<ProviderSummary> {
    return this.request<ProviderSummary>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}`, { method: "PATCH", body: request, auth: false, credentials: "include" });
  }

  async listProviderTools(providerID: string): Promise<ProviderTool[]> {
    const response = await this.request<{ tools: ProviderTool[] }>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/tools`, { auth: false, credentials: "include" });
    return response.tools || [];
  }

  async setProviderTool(providerID: string, toolID: string, request: { enabled: boolean; configuration?: Record<string, unknown> }): Promise<ProviderTool> {
    return this.request<ProviderTool>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/tools/${encodeURIComponent(toolID)}`, { method: "PATCH", body: request, auth: false, credentials: "include" });
  }

  async listProviderChannels(providerID: string): Promise<ProviderChannel[]> {
    const response = await this.request<{ channels: ProviderChannel[] }>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/channels`, { auth: false, credentials: "include" });
    return response.channels || [];
  }

  async setProviderChannel(providerID: string, request: { channel_id: string; secret_ref: string; enabled: boolean }): Promise<ProviderChannel> {
    return this.request<ProviderChannel>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/channels`, { method: "POST", body: request, auth: false, credentials: "include" });
  }

  async listOfferings(providerID: string): Promise<OfferingSummary[]> {
    const response = await this.request<{ offerings: OfferingSummary[] }>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings`, { auth: false, credentials: "include" });
    return response.offerings || [];
  }

  async createOffering(providerID: string, request: OfferingInput): Promise<OfferingSummary> {
    return this.request<OfferingSummary>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings`, { method: "POST", body: request, auth: false, credentials: "include" });
  }

  async updateOffering(providerID: string, offeringID: string, request: OfferingInput): Promise<OfferingSummary> {
    return this.request<OfferingSummary>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings/${encodeURIComponent(offeringID)}`, { method: "PATCH", body: request, auth: false, credentials: "include" });
  }

  async setOfferingStatus(providerID: string, offeringID: string, action: "publish" | "archive" | "draft"): Promise<OfferingSummary> {
    return this.request<OfferingSummary>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings/${encodeURIComponent(offeringID)}/${action}`, { method: "POST", auth: false, credentials: "include" });
  }

  async listOfferingCoverage(providerID: string, offeringID: string): Promise<OfferingCoverage[]> {
    const response = await this.request<{ coverage: OfferingCoverage[] }>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings/${encodeURIComponent(offeringID)}/coverage`, { auth: false, credentials: "include" });
    return response.coverage || [];
  }

  async addOfferingCoverage(providerID: string, offeringID: string, geoZoneID: string): Promise<OfferingCoverage> {
    return this.request<OfferingCoverage>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings/${encodeURIComponent(offeringID)}/coverage/${encodeURIComponent(geoZoneID)}`, { method: "PUT", auth: false, credentials: "include" });
  }

  async deleteOfferingCoverage(providerID: string, offeringID: string, geoZoneID: string): Promise<void> {
    await this.request<void>(`/api/provider/v1/providers/${encodeURIComponent(providerID)}/offerings/${encodeURIComponent(offeringID)}/coverage/${encodeURIComponent(geoZoneID)}`, { method: "DELETE", auth: false, credentials: "include" });
  }

  async sendOperatorOutreach(request: OperatorOutreachRequest): Promise<{ status: string; user_state?: string; reason?: string }> {
    return this.request<{ status: string; user_state?: string; reason?: string }>("/api/v1/outreach/zonity-onboarding", { method: "POST", body: request });
  }

  async login(username: string, password: string, domain?: string): Promise<LoginResponse> {
    // Login UI omits domain; empty/omitted values become local here and on the server.
    const resolvedDomain = (domain ?? "").trim().toLowerCase() || "local";
    return this.request("/api/v1/auth/login", {
      method: "POST",
      body: { username, password, domain: resolvedDomain },
      auth: false,
      retryAuth: false
    });
  }

  async loginAsOperator(username: string, password: string, domain?: string): Promise<LoginResponse> {
    const resolvedDomain = (domain ?? "").trim().toLowerCase() || "local";
    return this.request("/api/v1/operator/auth/login", {
      method: "POST",
      body: { username, password, domain: resolvedDomain },
      auth: false,
      retryAuth: false
    });
  }

  async loginAsGuest(name: string): Promise<LoginResponse> {
    return this.request("/api/v1/auth/guest", {
      method: "POST",
      body: { name },
      auth: false,
      retryAuth: false
    });
  }

  async refresh(): Promise<LoginResponse> {
    const current = loadAuth();
    if (!current?.refreshToken) {
      throw new ApiError(401, "Refresh token is not available");
    }
    const refreshed = await this.request<LoginResponse>("/api/v1/auth/refresh", {
      method: "POST",
      body: { refreshToken: current.refreshToken },
      auth: false,
      retryAuth: false
    });
    saveAuth(refreshed);
    return refreshed;
  }

  async logout(): Promise<void> {
    try {
      await this.request("/api/v1/auth/logout", { method: "POST" });
    } finally {
      clearAuth();
    }
  }

  async changePassword(currentPassword: string, newPassword: string): Promise<void> {
    await this.request("/api/v1/auth/password", {
      method: "POST",
      body: { currentPassword, newPassword },
      retryAuth: false
    });
    clearAuth();
  }

  async getSession(): Promise<Session> {
    return this.request("/api/v1/auth/session");
  }

  async getVersion(): Promise<Version> {
    return this.request("/version", { auth: false, retryAuth: false });
  }

  async getReady(): Promise<Health> {
    return this.request("/health/ready", { auth: false, retryAuth: false });
  }

  async getIdentity(): Promise<ApplianceIdentity> {
    return this.request("/api/v1/appliance/identity");
  }

  async downloadApplianceCA(): Promise<Blob> {
    const auth = loadAuth();
    const headers: Record<string, string> = {
      Accept: "application/x-pem-file, application/octet-stream, */*"
    };
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${this.baseUrl}/api/v1/appliance/tls/ca`, {
      method: "GET",
      headers
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return response.blob();
  }

  async listTokens(): Promise<APIToken[]> {
    const response = await this.request<{ items: APIToken[] }>("/api/v1/tokens");
    return (response.items || []).filter((token) => !token.revokedAt);
  }

  async createToken(request: CreateTokenRequest): Promise<CreateTokenResponse> {
    return this.request("/api/v1/tokens", { method: "POST", body: request });
  }

  async deleteToken(id: string): Promise<void> {
    await this.request(`/api/v1/tokens/${encodeURIComponent(id)}`, { method: "DELETE" });
  }

  async listDNSRecords(): Promise<DNSRecordsResult> {
    return this.request("/api/v1/dns/records");
  }

  async upsertDNSRecord(name: string, request: UpsertDNSRecordRequest): Promise<DNSRecord> {
    return this.request(`/api/v1/dns/records/${encodeURIComponent(name)}`, {
      method: "PUT",
      body: request
    });
  }

  async deleteDNSRecord(name: string): Promise<void> {
    await this.request(`/api/v1/dns/records/${encodeURIComponent(name)}`, { method: "DELETE" });
  }


  async listRepositories(): Promise<string[]> {
    const response = await this.request<{ items: string[] }>("/api/v1/registry/repositories");
    return response.items;
  }

  async listRepositoryTags(repository: string): Promise<string[]> {
    const response = await this.request<{ items: string[] }>(
      `/api/v1/registry/repositories/${repository
        .split("/")
        .map(encodeURIComponent)
        .join("/")}/tags`
    );
    return response.items;
  }

  async listRepositoryReferrers(
    repository: string,
    digest: string
  ): Promise<RegistryDescriptor[]> {
    const response = await this.request<{ items: RegistryDescriptor[] }>(
      `/api/v1/registry/repositories/${repository
        .split("/")
        .map(encodeURIComponent)
        .join("/")}/referrers?digest=${encodeURIComponent(digest)}`
    );
    return response.items;
  }

  async listRegistryGrants(): Promise<RegistryGrant[]> {
    const response = await this.request<{ items: RegistryGrant[] }>("/api/v1/registry/grants");
    return response.items;
  }

  async createRegistryGrant(
    request: CreateRegistryGrantRequest
  ): Promise<RegistryGrant> {
    return this.request("/api/v1/registry/grants", { method: "POST", body: request });
  }

  async deleteRegistryGrant(id: string): Promise<void> {
    await this.request(`/api/v1/registry/grants/${encodeURIComponent(id)}`, {
      method: "DELETE"
    });
  }

  async listApplianceFiles(path = ""): Promise<ApplianceFileListResult> {
    return this.request(encodeApplianceFilePath(path));
  }

  async uploadApplianceFile(path: string, file: File): Promise<ApplianceFileUploadResult> {
    const auth = loadAuth();
    const headers: Record<string, string> = {
      Accept: "application/json",
      "Content-Type": "application/octet-stream"
    };
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${this.baseUrl}${encodeApplianceFilePath(path)}`, {
      method: "POST",
      headers,
      body: file
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return (await response.json()) as ApplianceFileUploadResult;
  }

  async downloadApplianceFile(path: string): Promise<Blob> {
    const auth = loadAuth();
    const headers: Record<string, string> = {
      Accept: "application/octet-stream"
    };
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${this.baseUrl}${encodeApplianceFilePath(path)}`, {
      method: "GET",
      headers
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return response.blob();
  }

  async deleteApplianceFile(path: string): Promise<void> {
    await this.request(encodeApplianceFilePath(path), { method: "DELETE" });
  }

  async listVideoLibrary(path = ""): Promise<ApplianceFileListResult> {
    return this.request(encodeVideoLibraryPath(path));
  }

  async uploadVideoLibraryFile(path: string, file: File): Promise<ApplianceFileUploadResult> {
    const auth = loadAuth();
    const headers: Record<string, string> = {
      Accept: "application/json",
      "Content-Type": "video/mp4"
    };
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${this.baseUrl}${encodeVideoLibraryPath(path)}`, {
      method: "POST",
      headers,
      body: file
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return (await response.json()) as ApplianceFileUploadResult;
  }

  async downloadVideoLibraryFile(path: string): Promise<Blob> {
    const auth = loadAuth();
    const headers: Record<string, string> = {
      Accept: "video/mp4"
    };
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${this.baseUrl}${encodeVideoLibraryPath(path)}`, {
      method: "GET",
      headers
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return response.blob();
  }

  async prepareVideoPlayback(): Promise<void> {
    await this.request("/api/v1/video/playback-session", { method: "POST" });
  }

  videoStreamURL(path: string): string {
    return `${this.baseUrl}${encodeVideoStreamPath(path)}`;
  }

  async deleteVideoLibraryFile(path: string): Promise<void> {
    await this.request(encodeVideoLibraryPath(path), { method: "DELETE" });
  }

  async getFocusContent(): Promise<FocusContent | null> {
    const auth = loadAuth();
    const headers: Record<string, string> = { Accept: "application/json" };
    if (auth?.accessToken) headers.Authorization = `Bearer ${auth.accessToken}`;
    const response = await fetch(`${this.baseUrl}/api/v1/focus-content`, { headers });
    if (response.status === 204) return null;
    if (!response.ok) throw await ApiError.fromResponse(response);
    return (await response.json()) as FocusContent;
  }

  async putFocusContent(content: Pick<FocusContent, "resourceType" | "resourcePath" | "title" | "message">): Promise<FocusContent> {
    return this.request("/api/v1/focus-content", { method: "PUT", body: content });
  }

  async clearFocusContent(): Promise<void> {
    await this.request("/api/v1/focus-content", { method: "DELETE" });
  }

  async getLicensingStatus(): Promise<LicensingStatus> {
    return this.request("/api/v1/licensing/status");
  }

  async getLicensingEntitlements(): Promise<string[]> {
    const response = await this.request<{ capabilities: string[] }>("/api/v1/licensing/entitlements");
    return response.capabilities;
  }

  async acceptBaseEntitlement(): Promise<LicensingStatus> {
    return this.request("/api/v1/licensing/base-entitlement/accept", { method: "POST" });
  }

  async importLicense(document: string): Promise<LicensingStatus> {
    return this.request("/api/v1/licensing/license", {
      method: "PUT",
      body: { document }
    });
  }

  async getApplianceSetupState(): Promise<ApplianceSetupState> {
    return this.request("/api/v1/appliance/setup-state");
  }

  async listNotifications(): Promise<NotificationItem[]> {
    const response = await this.request<{ items: NotificationItem[] }>("/api/v1/notifications");
    return response.items;
  }

  async acknowledgeNotification(id: string): Promise<void> {
    await this.request(`/api/v1/notifications/${encodeURIComponent(id)}/acknowledge`, {
      method: "POST"
    });
  }

  async listApplianceCapabilities(): Promise<ApplianceCapabilityInfo[]> {
    const response = await this.request<{ items: ApplianceCapabilityInfo[] }>(
      "/api/v1/appliance/capabilities"
    );
    return response.items;
  }

  async listApplianceProfiles(): Promise<ApplianceProfile[]> {
    const response = await this.request<{ items: ApplianceProfile[] }>("/api/v1/appliance/profiles");
    return response.items;
  }

  async validateApplianceProfile(id: string): Promise<ProfileValidationResult> {
    return this.request(`/api/v1/appliance/profiles/${encodeURIComponent(id)}/validate`, {
      method: "POST"
    });
  }

  async activateApplianceProfile(id: string): Promise<ProfileActivationResponse> {
    return this.request(`/api/v1/appliance/profiles/${encodeURIComponent(id)}/activate`, {
      method: "POST"
    });
  }

  async getMetadataBundleStatus(): Promise<ApplianceMetadataBundleStatus> {
    return this.request("/api/v1/appliance/metadata-bundle");
  }

  async validateMetadataBundle(file: File, signature = "offline-dev"): Promise<MetadataBundleValidationResult> {
    return this.uploadMetadataBundle("/api/v1/appliance/metadata-bundle/validate", file, signature);
  }

  async installMetadataBundle(file: File, signature = "offline-dev"): Promise<MetadataBundleInstallResponse> {
    return this.uploadMetadataBundle("/api/v1/appliance/metadata-bundle/install", file, signature);
  }

  async rollbackMetadataBundle(): Promise<ApplianceMetadataBundleStatus> {
    return this.request("/api/v1/appliance/metadata-bundle/rollback", { method: "POST" });
  }

  async getHostInfo(): Promise<HostInfo> {
    return this.request("/api/v1/host/info");
  }

  async getHostHealth(): Promise<HostHealth> {
    return this.request("/api/v1/host/health");
  }

  async getHostWifi(): Promise<HostWifiStatus> {
    return this.request("/api/v1/host/wifi");
  }

  async enableHostWifi(): Promise<HostWifiStatus> {
    return this.request("/api/v1/host/wifi/enable", { method: "PUT" });
  }

  async scanHostWifi(): Promise<HostWifiScanResult> {
    return this.request("/api/v1/host/wifi/scan");
  }

  async applyHostWifi(request: HostWifiApplyRequest): Promise<HostWifiStatus> {
    return this.request("/api/v1/host/wifi", { method: "PUT", body: request });
  }

  async getHostWifiAP(): Promise<HostWifiAPStatus> {
    return this.request("/api/v1/host/wifi-ap");
  }

  async applyHostWifiAP(request: HostWifiAPApplyRequest): Promise<HostWifiAPStatus> {
    return this.request("/api/v1/host/wifi-ap", { method: "PUT", body: request });
  }

  async getHostMDNS(): Promise<HostMDNSStatus> {
    return this.request("/api/v1/host/mdns");
  }

  async applyHostMDNS(request: HostMDNSApplyRequest): Promise<HostMDNSStatus> {
	return this.request("/api/v1/host/mdns", { method: "PUT", body: request });
  }

  async getInferenceStatus(): Promise<InferenceRuntimeStatus> {
	return this.request("/api/v1/inference/status");
  }

  async getInferenceCatalog(
    params: { sort?: "parameters" | "memory" | "name"; order?: "asc" | "desc" } = { sort: "parameters", order: "desc" }
  ): Promise<InferenceCatalog> {
    const query = new URLSearchParams();
    query.set("sort", params.sort ?? "parameters");
    query.set("order", params.order ?? "desc");
    return this.request(`/api/v1/inference/models/catalog?${query.toString()}`);
  }

  async listInferenceModels(): Promise<InferenceModel[]> {
	const result = await this.request<{ items?: InferenceModel[] }>("/api/v1/inference/models");
	return result.items || [];
  }

  async listInferenceNodes(): Promise<InferenceNode[]> {
	const result = await this.request<{ items?: InferenceNode[] }>("/api/v1/inference/nodes");
	return result.items || [];
  }

  async importInferenceModel(request: ImportInferenceModelRequest): Promise<InferenceImportProgress> {
	return this.request("/api/v1/inference/models/imports", { method: "POST", body: request });
  }

  async getInferenceImportProgress(nodeRef?: string): Promise<InferenceImportProgress> {
    return this.request(`/api/v1/inference/models/imports/progress${nodeRef ? `?nodeRef=${encodeURIComponent(nodeRef)}` : ""}`);
  }

  async loadInferenceModel(modelId: string, nodeRef?: string): Promise<InferenceLoadProgress> {
    return this.request(`/api/v1/inference/models/load`, { method: "POST", body: { modelId, ...(nodeRef ? { nodeRef } : {}) } });
  }

  async getInferenceLoadProgress(nodeRef?: string): Promise<InferenceLoadProgress> {
    return this.request(`/api/v1/inference/models/load/progress${nodeRef ? `?nodeRef=${encodeURIComponent(nodeRef)}` : ""}`);
  }

  async deleteInferenceModel(modelId: string, nodeRef?: string): Promise<void> {
    await this.request(`/api/v1/inference/models/delete`, { method: "POST", body: { modelId, ...(nodeRef ? { nodeRef } : {}) } });
  }

  async launchAIWorkspace(): Promise<void> {
    // The grant is intentionally kept in this stack frame only. It is posted
    // as a form field to the gateway, never placed in a URL or browser storage.
    const response = await this.request<{ grant: string }>("/api/v1/webui/launch", { method: "POST" });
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

  async captureConfiguration(): Promise<ConfigurationRevision> {
    return this.request("/api/v1/configuration/revisions", { method: "POST", body: {} });
  }

  async importConfigurationPayload(payload: unknown, replace: boolean): Promise<ConfigurationRevision> {
    return this.request("/api/v1/configuration/revisions/import", {
      method: "POST",
      body: { payload, replace }
    });
  }
  async createSystemBackup(archive: Uint8Array): Promise<SystemBackupOperation> { return this.request("/api/v1/system-backups", { method: "POST", body: { archive: btoa(String.fromCharCode(...archive)) } }); }
  async getSystemBackup(id: string): Promise<SystemBackupOperation> { return this.request(`/api/v1/system-backups/${encodeURIComponent(id)}`); }
  async restoreSystemBackup(id: string): Promise<SystemBackupOperation> { return this.request(`/api/v1/system-backups/${encodeURIComponent(id)}/restore`, { method: "POST", body: {} }); }

  async listAuditEvents(params?: { limit?: number; cursor?: string }): Promise<AuditEventsResult> {
    const query = new URLSearchParams();
    query.set("limit", String(params?.limit ?? 10));
    if (params?.cursor) {
      query.set("cursor", params.cursor);
    }
    return this.request(`/api/v1/audit/events?${query.toString()}`);
  }

  private async uploadMetadataBundle<T>(path: string, file: File, signature: string): Promise<T> {
    const form = new FormData();
    form.append("archive", file);
    form.append("signature", signature);
    const auth = loadAuth();
    const headers: Record<string, string> = {};
    if (auth?.accessToken) {
      headers.Authorization = `Bearer ${auth.accessToken}`;
    }
    const response = await fetch(`${this.baseUrl}${path}`, {
      method: "POST",
      headers,
      body: form
    });
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }
    return (await response.json()) as T;
  }

  private async request<T>(path: string, options: RequestOptions = {}): Promise<T> {
    const {
      method = "GET",
      body,
      rawBody,
      contentType,
      auth = true,
      credentials,
      retryAuth = true
    } = options;
    const headers = new Headers();
    headers.set("Accept", "application/json");

    if (rawBody !== undefined) {
      headers.set("Content-Type", contentType || "application/yaml");
    } else if (body !== undefined) {
      headers.set("Content-Type", "application/json");
    }
    if (auth) {
      const current = loadAuth();
      if (current?.accessToken) {
        headers.set("Authorization", `Bearer ${current.accessToken}`);
      }
    }

    let response: Response;
    try {
      const init: RequestInit = {
        method,
        headers,
        credentials,
        body:
          rawBody !== undefined
            ? rawBody
            : body === undefined
              ? undefined
              : JSON.stringify(body)
      };
      if (typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function") {
        init.signal = AbortSignal.timeout(120_000);
      }
      response = await fetch(`${this.baseUrl}${path}`, init);
    } catch (error) {
      throw networkRequestError(error);
    }

    if (response.status === 401 && auth && retryAuth && loadAuth()?.refreshToken) {
      await this.refresh();
      return this.request(path, { ...options, retryAuth: false });
    }
    if (!response.ok) {
      throw await ApiError.fromResponse(response);
    }

    const text = await response.text();
    if (!text.trim()) {
      return undefined as T;
    }
    return JSON.parse(text) as T;
  }
}

function networkRequestError(error: unknown): Error {
  if (error instanceof DOMException && error.name === "TimeoutError") {
    return new ApiError(0, "The appliance took too long to respond. Please try again.");
  }
  const message = error instanceof Error ? error.message : String(error);
  if (/networkerror|failed to fetch|load failed|aborted/i.test(message)) {
    return new ApiError(
      0,
      "Could not reach the appliance API. Check network connectivity and that the control plane is healthy, then try again."
    );
  }
  return error instanceof Error ? error : new Error(message);
}

export function createControlPlaneClient(): ControlPlaneClient {
  return new RemoteControlPlaneClient(import.meta.env.VITE_CONTROL_PLANE_BASE_URL || "");
}
