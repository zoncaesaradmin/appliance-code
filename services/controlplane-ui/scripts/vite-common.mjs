import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { loadEnv } from "vite";
import { resolve } from "node:path";

const mockGeoZones = [
  {
    id: "cef6bf7f-05f7-4397-80f3-a759ef163f69", name: "Janaadhar Shubha Phase 1", revision: 3,
    area_sq_m: 18420, perimeter_m: 690, updated_at: "2026-11-29T12:42:00Z",
    center_latitude: 12.9716, center_longitude: 77.5946,
    geometry: { type: "Polygon", coordinates: [[[77.584, 12.963], [77.602, 12.963], [77.604, 12.978], [77.587, 12.981], [77.584, 12.963]]] }
  },
  {
    id: "68f35964-4fd0-4e89-8a9e-1d8af901be2a", name: "Riverside Community", revision: 1,
    area_sq_m: 12680, perimeter_m: 510, updated_at: "2026-11-28T08:15:00Z",
    center_latitude: 12.9864, center_longitude: 77.6121,
    geometry: { type: "Polygon", coordinates: [[[77.605, 12.980], [77.621, 12.981], [77.620, 12.993], [77.608, 12.994], [77.605, 12.980]]] }
  },
  {
    id: "3a504b9b-9779-4bb4-b404-2aa7af041187", name: "Market Road Enclave", revision: 2,
    area_sq_m: 9350, perimeter_m: 430, updated_at: "2026-11-27T16:10:00Z",
    center_latitude: 12.9552, center_longitude: 77.5753,
    geometry: { type: "Polygon", coordinates: [[[77.568, 12.949], [77.582, 12.949], [77.581, 12.961], [77.570, 12.962], [77.568, 12.949]]] }
  }
];

const mockGeoSnapshots = [
  {
    snapshotId: "20261221T054000Z-bbbbbbbbbbbbbbbb",
    exportedAt: "2026-12-21T05:40:00Z",
    zoneCount: 12,
    compressedBytes: 4096,
    contentSha256: "b".repeat(64)
  },
  {
    snapshotId: "20261220T120000Z-aaaaaaaaaaaaaaaa",
    exportedAt: "2026-12-20T12:00:00Z",
    zoneCount: 9,
    compressedBytes: 2048,
    contentSha256: "a".repeat(64)
  }
];

function json(res, status, body) {
  res.statusCode = status;
  res.setHeader("Content-Type", "application/json");
  res.end(JSON.stringify(body));
}

function geoEntryPlugin() {
  return {
    name: "appliance-ui-geo-entry",
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        const [path, query = ""] = (req.url || "").split("?", 2);
        const hostname = (req.headers.host || "").split(":", 1)[0].toLowerCase();
        const hostUsesProviderRoot = hostname.startsWith("provider.");
        const hostUsesControlPlaneRoot = hostUsesProviderRoot || hostname.startsWith("operator.");
        const providerPath = path === "/" || path === "/login" || path === "/home" || path.startsWith("/home/") || path === "/console" || path.startsWith("/console/") || path === "/provider" || path.startsWith("/provider/");
        if (req.method === "GET" && hostUsesProviderRoot && providerPath) {
          req.url = `/provider.html${query ? `?${query}` : ""}`;
        }
        if (req.method === "GET" && ["/geo", "/geo/login", "/geo/zones", "/geo/snapshots"].includes(path)) {
          req.url = `/geo.html${query ? `?${query}` : ""}`;
        }
        if (req.method === "GET" && !hostUsesControlPlaneRoot && (path === "/" || path === "/app" || path.startsWith("/app/"))) {
          req.url = `/app.html${query ? `?${query}` : ""}`;
        }
        next();
      });
    }
  };
}

function mockApiPlugin(enabled) {
  return {
    name: "appliance-ui-mock-api",
    configureServer(server) {
      if (!enabled) {
        return;
      }
      server.middlewares.use((req, res, next) => {
        const path = (req.url || "").split("?")[0];
        if (req.method === "GET" && path === "/api/v1/setup/status") {
          return json(res, 200, { initialized: true });
        }
        if (req.method === "GET" && path === "/api/v1/capabilities") {
          return json(res, 200, { profile: "application-core", capabilities: [] });
        }
        if (req.method === "GET" && (path === "/version" || path === "/api/v1/version")) {
          return json(res, 200, {
            version: "0.1.0-dev",
            commit: "mock",
            buildTime: "2026-11-27T00:00:00Z",
            goVersion: "go1.25"
          });
        }
        if (req.method === "GET" && path === "/api/v1/health") {
          return json(res, 200, { status: "ok" });
        }
        if (req.method === "POST" && path === "/api/v1/auth/login") {
          return json(res, 200, {
            accessToken: "mock-access-token",
            refreshToken: "mock-refresh-token",
            accessExpiresAt: "2099-01-01T00:00:00Z"
          });
        }
        if (req.method === "GET" && path === "/api/v1/auth/session") {
          return json(res, 200, {
            operatorUserId: "mock-operator",
            username: "admin",
            domain: "local",
            authMethod: "password",
            permissions: ["geo.read", "geo.write"]
          });
        }
        if (req.method === "GET" && path === "/api/v1/geo/zones/search") {
          return json(res, 200, {
            total: mockGeoZones.length,
            zones: mockGeoZones
          });
        }
        if (req.method === "GET" && path === "/api/v1/geo/zones") {
          return json(res, 200, mockGeoZones);
        }
        if (req.method === "GET" && path === "/api/v1/geo/snapshots") {
          return json(res, 200, {
            prefix: "geo/zones",
            snapshots: mockGeoSnapshots
          });
        }
        if (req.method === "POST" && path === "/api/v1/geo/snapshots/export") {
          const created = {
            snapshotId: "20261221T054500Z-cccccccccccccccc",
            exportedAt: "2026-12-21T05:45:00Z",
            zoneCount: 12,
            compressedBytes: 4096,
            contentSha256: "c".repeat(64),
            operatorAccountId: "default-operator-account"
          };
          mockGeoSnapshots.unshift(created);
          return json(res, 201, created);
        }
        if (req.method === "DELETE" && path.startsWith("/api/v1/geo/snapshots/")) {
          const id = path.split("/").at(-1);
          const index = mockGeoSnapshots.findIndex(snapshot => snapshot.snapshotId === id && snapshot.operatorAccountId);
          if (index === -1) return json(res, 404, { detail: "Snapshot not found." });
          mockGeoSnapshots.splice(index, 1);
          res.statusCode = 204;
          return res.end();
        }
        if (req.method === "GET" && path === "/api/app/v1/auth/session") {
          return json(res, 200, { authenticated: false });
        }
        if (req.method === "POST" && path === "/api/app/v1/auth/otp/challenges") {
          return json(res, 200, { challenge_id: "mock-challenge" });
        }
        if (req.method === "POST" && path === "/api/app/v1/auth/otp/verify") {
          return json(res, 200, {});
        }
        return next();
      });
    }
  };
}

export function createViteConfig(mode) {
  const env = loadEnv(mode, process.cwd(), "");
  const proxyTarget = env.VITE_CONTROL_PLANE_PROXY_TARGET?.trim();
  const outDir = process.env.APPLIANCE_UI_OUT_DIR?.trim() || "bin/dist";
  const host = process.env.VITE_HOST || "127.0.0.1";
  const devPort = Number(process.env.VITE_PORT || "5173");
  const previewPort = Number(process.env.VITE_PREVIEW_PORT || process.env.VITE_PORT || "4173");
  const mockEnabled = mode === "mock" || env.VITE_CONTROL_PLANE_MODE === "mock";

  return {
    plugins: [geoEntryPlugin(), tailwindcss(), react(), mockApiPlugin(mockEnabled)],
    build: {
      outDir,
      sourcemap: true,
      emptyOutDir: false,
      rollupOptions: {
        input: {
          appliance: resolve(process.cwd(), "index.html"),
          app: resolve(process.cwd(), "app.html"),
          geo: resolve(process.cwd(), "geo.html"),
          provider: resolve(process.cwd(), "provider.html")
        }
      }
    },
    server: {
      host,
      port: devPort,
      proxy: !mockEnabled && proxyTarget
        ? {
            "^/api(?:[/?]|$)": proxyTarget,
            "/health": proxyTarget,
            "/version": proxyTarget
          }
        : undefined
    },
    preview: {
      host,
      port: previewPort
    }
  };
}
