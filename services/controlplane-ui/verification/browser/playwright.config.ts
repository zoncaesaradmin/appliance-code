import { defineConfig } from "@playwright/test";
import { fileURLToPath } from "node:url";

const port = 5187;
const origin = `http://127.0.0.1:${port}`;
const uiDirectory = fileURLToPath(new URL("../../", import.meta.url));

export default defineConfig({
  testDir: ".",
  // Distinct extensions keep browser specs out of the existing Vitest runs.
  testMatch: process.env.UI_CAPTURE_BASELINE ? "baseline.e2e.ts" : ["accessibility.e2e.ts", "pwa.e2e.ts", "geo-editor.e2e.ts", "dashboard.e2e.ts", "commerce.e2e.ts", "buttons.e2e.ts", "navigation.e2e.ts", "dialogs.e2e.ts", "feedback.e2e.ts", "layout.e2e.ts", "operator*.e2e.ts"],
  snapshotPathTemplate: `{testDir}/snapshots/{platform}-${process.arch}/{arg}{ext}`,
  updateSnapshots: "none",
  outputDir: process.env.UI_RESULTS_DIR || "results",
  forbidOnly: !!process.env.CI,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: origin,
    browserName: "chromium",
    locale: "en-IN",
    timezoneId: "Asia/Kolkata",
    colorScheme: "light",
    reducedMotion: "reduce",
    serviceWorkers: "block",
    trace: "retain-on-failure",
    screenshot: "only-on-failure"
  },
  webServer: {
    command: "npm run dev:mock",
    cwd: uiDirectory,
    url: origin,
    reuseExistingServer: false,
    env: {
      VITE_HOST: "127.0.0.1",
      VITE_PORT: String(port),
      VITE_MAP_STYLE: "offline",
      VITE_CONTROL_PLANE_BASE_URL: ""
    }
  }
});
