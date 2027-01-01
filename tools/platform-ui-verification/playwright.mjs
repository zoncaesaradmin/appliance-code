import { createRequire } from "node:module";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export function playwright() {
  const defaultDirectory = fileURLToPath(new URL("../../../appliance-ui/verification/browser/", import.meta.url));
  const directory = process.env.PLATFORM_SIMULATOR_BROWSER_DIR || defaultDirectory;
  const require = createRequire(resolve(directory, "package.json"));
  try {
    return require("@playwright/test");
  } catch (error) {
    throw new Error(
      `Could not load Playwright from ${directory}. Install the appliance-ui browser dependencies or set PLATFORM_SIMULATOR_BROWSER_DIR.`,
      { cause: error },
    );
  }
}
