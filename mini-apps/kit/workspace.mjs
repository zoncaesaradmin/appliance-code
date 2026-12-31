import { execFileSync } from "node:child_process";
import { createHash, randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { setTimeout as delay } from "node:timers/promises";
import { applicationDefinition } from "./kit.mjs";

const usage = "node workspace.mjs --simulator IMAGE [--ui IMAGE] [--app IMAGE OPENAPI]...";
const run = (...args) => execFileSync("podman", args, { encoding: "utf8" }).trim();
const inspect = ref => {
  const [image] = JSON.parse(run("image", "inspect", "--", ref));
  return image;
};
const digestLabel = "com.zonited.platform.contract-sha256";
const revisionLabel = "org.opencontainers.image.revision";

function parse(args) {
  const config = { apps: [] };
  while (args.length) {
    const flag = args.shift();
    const image = args.shift();
    if (!image || image.startsWith("-")) throw new Error(usage);
    if (flag === "--app") {
      const file = args.shift();
      if (!file || file.startsWith("-")) throw new Error(usage);
      const { manifest, contract } = applicationDefinition(JSON.parse(readFileSync(file, "utf8")));
      if (!contract) throw new Error("Use the mini app's OpenAPI with x-application metadata");
      if (config.apps.some(app => app.id === manifest.id)) throw new Error(`Duplicate app ID: ${manifest.id}`);
      const { id, title, audiences, runAsUser, storage } = manifest;
      config.apps.push({ image, id, title, audiences, runAsUser, storage, port: 8100 + config.apps.length });
    } else if (flag === "--simulator" && !config.simulator) {
      config.simulator = image;
    } else if (flag === "--ui" && !config.ui) {
      config.ui = image;
    } else throw new Error(usage);
  }
  if (!config.simulator || config.apps.length > 100) throw new Error(usage);
  return config;
}

async function ready(check, name) {
  for (let attempt = 0; attempt < 40; attempt++) {
    if (await check()) return;
    await delay(250);
  }
  throw new Error(`Workspace component did not become ready: ${name}`);
}

async function start(config) {
  const simulator = inspect(config.simulator);
  const ui = config.ui && inspect(config.ui);
  const apps = config.apps.map(app => ({ ...app, image: inspect(app.image) }));
  const contract = simulator.Labels?.[digestLabel];
  const platform = simulator.Labels?.[revisionLabel];
  if (!/^[a-f0-9]{64}$/.test(contract ?? "") || !/^[a-f0-9]{40}$/.test(platform ?? "")) {
    throw new Error("Simulator image needs a pinned platform revision and OpenAPI digest");
  }
  if (ui && (ui.Labels?.[digestLabel] !== contract || ui.Labels?.["com.zonited.platform.revision"] !== platform)) {
    throw new Error("The UI and simulator images require matching platform and OpenAPI pins");
  }
  for (const app of apps) {
    if (app.image.User !== `${app.runAsUser}:${app.runAsUser}`) {
      throw new Error(`Image user for ${app.id} does not match the app OpenAPI`);
    }
  }

  const pod = "zon-workspace-" + randomUUID().slice(0, 8);
  const api = pod + "-api";
  const components = [];
  run("pod", "create", "--name", pod, "-p", "127.0.0.1::8080");
  function launch(name, image, flags, env = process.env) {
    components.push(name);
    execFileSync("podman", ["run", "-d", "--pod", pod, "--pull", "never", "--read-only", "--cap-drop", "all",
      "--security-opt", "no-new-privileges", "--name", name, ...flags, image.Id], { encoding: "utf8", env });
  }
  const signalHandlers = ["SIGINT", "SIGTERM"].map(signal => {
    const cleanup = () => {
      try { run("pod", "rm", "-f", pod); } finally { process.exit(signal === "SIGINT" ? 130 : 143); }
    };
    process.once(signal, cleanup);
    return [signal, cleanup];
  });
  try {
    launch(api, simulator, ["-e", `SIMULATOR_UI=${ui ? 1 : 0}`, "-e",
      "SIMULATOR_APPS=" + JSON.stringify(apps.map(({ id, audiences, port }) => ({ id, audiences, port })))]);
    if (ui) {
      launch(pod + "-ui", ui, ["--mount", "type=tmpfs,destination=/data/zon/logs/ui,tmpfs-mode=0750,U",
        "-e", "APPLIANCE_UI_ADDR=127.0.0.1:8081",
        "-e", "APPLIANCE_CONTROL_PLANE_BASE_URL=http://127.0.0.1:8080",
        "-e", "APPLIANCE_CONTROL_PLANE_INTERNAL_BASE_URL=http://127.0.0.1:8080",
        "-e", "APPLIANCE_UI_MINI_APPS=" + JSON.stringify(apps.map(({ id, title, audiences }) => ({ id, title, audiences })))]);
    }
    for (const [index, app] of apps.entries()) {
      const variable = "ZONAPP_DATABASE_DSN_" + app.id.toUpperCase().replaceAll("-", "_");
      const dsn = app.storage === "postgres" ? process.env[variable] : undefined;
      if (app.storage === "postgres" && !dsn) throw new Error(`Set ${variable} to the app's development PostgreSQL connection`);
      launch(pod + "-app-" + index, app.image, [
        ...(dsn ? ["-e", "ZONAPP_DATABASE_DSN"] : []),
        "-e", "ZONAPP_LISTEN_ADDR=127.0.0.1:" + app.port,
        "-e", "ZONAPP_OFFICE_CONTEXT_ORIGIN=http://127.0.0.1:8090", ...(app.id === "bills" ? ["-e", "ZONAPP_PLATFORM_CONTEXT_ORIGIN=http://127.0.0.1:8090"] : [])],
        dsn ? { ...process.env, ZONAPP_DATABASE_DSN: dsn } : process.env);
    }
    const origin = "http://" + run("port", api, "8080/tcp");
    const get = path => fetch(origin + path, { signal: AbortSignal.timeout(1200) }).catch(() => null);
    await ready(async () => (await get("/health/ready"))?.ok, "simulator");
    if (ui) {
      let response;
      await ready(async () => (response = await get("/api-contract-v1.json"))?.ok, "standalone UI");
      const actual = createHash("sha256").update(Buffer.from(await response.arrayBuffer())).digest("hex");
      if (actual !== contract) throw new Error("The served UI contract digest differs from the simulator pin");
    }
    for (const app of apps) {
      const probe = `fetch("http://127.0.0.1:${app.port}/health/ready", {signal: AbortSignal.timeout(1200)}).then(r => r.text().then(() => console.log(r.status)))`;
      await ready(() => run("exec", api, "node", "-e", probe + '.catch(() => console.log(0))') === "200", app.id);
    }
    return {
      origin, pod, platformRevision: platform, contractSha256: contract,
      images: { simulator: simulator.Id, ...(ui && { ui: ui.Id }), ...Object.fromEntries(apps.map(app => [app.id, app.image.Id])) },
      ...(ui && { uiRevision: ui.Labels?.[revisionLabel] }),
    };
  } catch (error) {
    for (const component of components) {
      try { console.error(run("logs", component)); } catch { /* Startup can fail before the container exists. */ }
    }
    run("pod", "rm", "-f", pod);
    throw error;
  } finally {
    for (const [signal, cleanup] of signalHandlers) process.removeListener(signal, cleanup);
  }
}

if (process.argv.length === 3 && process.argv[2] === "--help") {
  console.log(usage);
} else {
  try {
    console.log(JSON.stringify(await start(parse(process.argv.slice(2))), null, 2));
  } catch (error) {
    console.error(error.message);
    process.exitCode = 1;
  }
}
