import { spawn } from "node:child_process";
import { once } from "node:events";
import { readFileSync } from "node:fs";
import { createServer } from "node:net";
import { setTimeout as delay } from "node:timers/promises";
import { applicationDefinition, entryPoints, fixtureGateway } from "./kit.mjs";

const host = "127.0.0.1";

function readFixtureCases() {
  let cases;
  try {
    cases = JSON.parse(readFileSync("fixture-cases.json", "utf8"));
  } catch (error) {
    if (error.code === "ENOENT") return [];
    throw new Error(`fixture-cases.json: ${error.message}`);
  }
  if (!Array.isArray(cases) || !cases.length || cases.some(item =>
    typeof item?.id !== "string" || !/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(item.id) || item.id.length > 64 ||
    typeof item.label !== "string" || !item.label.trim()
  ) || new Set(cases.map(item => item.id)).size !== cases.length) {
    throw new Error("fixture-cases.json must list cases with unique lowercase IDs and nonempty labels");
  }
  return cases.map(({ id, label }) => ({ id, label }));
}

async function listen(server, port) {
  await once(server.listen(port, host), "listening");
  return server.address().port;
}

function close(server) {
  return new Promise(resolve => {
    server.close(resolve);
    server.closeAllConnections?.();
  });
}

async function waitForApp(port, signal) {
  const deadline = Date.now() + 15_000;
  const url = `http://${host}:${port}/health/ready`;
  while (!signal.aborted && Date.now() < deadline) {
    const response = await fetch(url, {
      signal: AbortSignal.any([signal, AbortSignal.timeout(1_000)])
    }).catch(() => null);
    if (response?.ok) return true;
    await response?.body?.cancel().catch(() => {});
    await delay(100);
  }
  if (signal.aborted) return false;
  throw new Error(`app did not become ready at ${url}`);
}

async function main() {
  const [source, binary] = process.argv.slice(2);
  const { manifest } = applicationDefinition(JSON.parse(readFileSync(source, "utf8")));
  const cases = readFixtureCases();
  const port = process.env.ZONAPP_PREVIEW_PORT || "0";
  if (!/^\d+$/.test(port) || Number(port) > 65535 || (Number(port) !== 0 && Number(port) < 1024)) {
    throw new Error("ZONAPP_PREVIEW_PORT must be 0 or a port from 1024 to 65535");
  }

  const reservation = createServer(socket => socket.destroy());
  const backendPort = await listen(reservation, 0);
  const gateway = fixtureGateway(manifest, backendPort, cases);
  await close(reservation);

  const app = spawn(binary, [], {
    detached: true,
    stdio: ["ignore", "inherit", "inherit"],
    env: { ...process.env, ZONAPP_LOCAL_FIXTURE: "1", ZONAPP_LISTEN_ADDR: `${host}:${backendPort}` }
  });
  const exited = once(app, "exit");
  const shutdown = new AbortController();
  const stop = () => shutdown.abort();
  process.on("SIGINT", stop);
  process.on("SIGTERM", stop);
  const interrupted = once(shutdown.signal, "abort");
  const ended = Promise.race([exited, interrupted]);
  try {
    if (await Promise.race([waitForApp(backendPort, shutdown.signal), ended.then(() => false)])) {
      const gatewayPort = await listen(gateway, Number(port));
      const origin = `http://${host}:${gatewayPort}`;
      console.log(`Preview ready at ${origin}`);
      for (const { audience, ui } of entryPoints(manifest)) {
        console.log(`  ${audience}: ${origin}${ui}`);
      }
    }
    const [code, signal] = await ended;
    if (!shutdown.signal.aborted) throw new Error(`app exited (${signal ?? code})`);
  } finally {
    stop();
    app.kill("SIGTERM");
    const forceStop = setTimeout(() => app.kill("SIGKILL"), 2_000).unref();
    await Promise.all([close(gateway), exited.catch(() => {})]);
    clearTimeout(forceStop);
    process.off("SIGINT", stop);
    process.off("SIGTERM", stop);
  }
}

main().catch(error => { console.error(`preview: ${error.message}`); process.exitCode = 1; });
