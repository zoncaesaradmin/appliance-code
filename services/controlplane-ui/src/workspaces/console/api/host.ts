import type {
  HostHealth,
  HostInfo,
  HostMDNSApplyRequest,
  HostMDNSStatus,
  HostWifiAPApplyRequest,
  HostWifiApplyRequest,
  HostWifiAPStatus,
  HostWifiScanResult,
  HostWifiStatus
} from "../../../types";

import type { ConsoleTransport } from "./transport";

export function createHostClient({ request: send }: ConsoleTransport) {
  return {
    async getHostInfo(): Promise<HostInfo> {
      return send("/api/v1/host/info");
    },

    async getHostHealth(): Promise<HostHealth> {
      return send("/api/v1/host/health");
    },

    async getHostWifi(signal?: AbortSignal): Promise<HostWifiStatus> {
      return send("/api/v1/host/wifi", { signal });
    },

    async enableHostWifi(): Promise<HostWifiStatus> {
      return send("/api/v1/host/wifi/enable", { method: "PUT" });
    },

    async scanHostWifi(): Promise<HostWifiScanResult> {
      return send("/api/v1/host/wifi/scan");
    },

    async applyHostWifi(request: HostWifiApplyRequest): Promise<HostWifiStatus> {
      return send("/api/v1/host/wifi", { method: "PUT", body: request });
    },

    async getHostWifiAP(): Promise<HostWifiAPStatus> {
      return send("/api/v1/host/wifi-ap");
    },

    async applyHostWifiAP(request: HostWifiAPApplyRequest): Promise<HostWifiAPStatus> {
      return send("/api/v1/host/wifi-ap", { method: "PUT", body: request });
    },

    async getHostMDNS(): Promise<HostMDNSStatus> {
      return send("/api/v1/host/mdns");
    },

    async applyHostMDNS(request: HostMDNSApplyRequest): Promise<HostMDNSStatus> {
    return send("/api/v1/host/mdns", { method: "PUT", body: request });
    }
  };
}
