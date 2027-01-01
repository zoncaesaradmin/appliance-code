import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { createReadStream, readFileSync, realpathSync, writeFileSync } from "node:fs";
import { createServer, request } from "node:http";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const schema = JSON.parse(readFileSync(new URL("manifest.schema.json", import.meta.url), "utf8"));
const applicationMethods = new Set(["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"]);
const pathItemFields = new Set(["parameters", "summary", "description"]);
const casePath = "/_zon/fixture-cases";
const fixtureSessions = {
  customer: { audience: "customer", account: "fixture-a", user: "11111111111111111111111111111111" },
  "customer-other-account": { audience: "customer", account: "fixture-b", user: "11111111111111111111111111111111" },
  provider: { audience: "provider", account: "fixture-a", user: "22222222222222222222222222222222" },
};

export function validateManifest(manifest) {
  const properties = schema.properties;
  if (!manifest || typeof manifest !== "object" || Array.isArray(manifest) ||
      Object.keys(manifest).some(key => !Object.hasOwn(properties, key)) || schema.required.some(key => !Object.hasOwn(manifest, key))) {
    throw new Error("manifest fields do not match zon.app/v1");
  }
  for (const [key, rule] of Object.entries(properties)) {
    const value = manifest[key];
    if (rule.enum && !rule.enum.includes(value)) throw new Error(`invalid ${key}`);
    if (rule.const !== undefined && value !== rule.const) throw new Error(`unsupported ${key}`);
    if (rule.type === "string" && (typeof value !== "string" || value.trim() !== value || !new RegExp(rule.pattern).test(value) ||
        (rule.minLength !== undefined && [...value].length < rule.minLength) || (rule.maxLength !== undefined && [...value].length > rule.maxLength))) {
      throw new Error(`invalid ${key}`);
    }
    if (rule.type === "integer" && (!Number.isInteger(value) || value < rule.minimum || value > rule.maximum)) throw new Error(`invalid ${key}`);
    if (rule.type === "array" && (!Array.isArray(value) || value.length < rule.minItems || new Set(value).size !== value.length ||
        value.some(item => !rule.items.enum.includes(item)))) throw new Error(`invalid ${key}`);
  }
  return manifest;
}

export function entryPoints(manifest) {
  return manifest.audiences.map(audience => ({
    audience,
    ui: `/${audience === "customer" ? "app" : "provider"}/mini-apps/${manifest.id}/`,
    api: `/api/${audience}/v1/applications/${manifest.id}/`,
  }));
}

function readOCIFile(archive, path) {
  return execFileSync("tar", ["-xOf", resolve(archive), path], { maxBuffer: 2 * 1024 * 1024 });
}

function canonicalPath(path) {
  return !/[%\\\x00\r\n]/.test(path) && !path.includes("//") && !/(?:^|\/)\.{1,2}(?:\/|$)/.test(path);
}

export function validateAppContract(manifest, contract) {
  const paths = Object.entries(contract?.paths ?? {});
  const entries = entryPoints(manifest);
  if (!/^3\.1\.\d+$/.test(contract?.openapi ?? "") || contract?.info?.version !== manifest.version || !paths.length) {
    throw new Error("expected a nonempty OpenAPI 3.1 contract with the app version");
  }
  const seen = new Set();
  const coveredAudiences = new Set();
  for (const [path, operations] of paths) {
    const owner = entries.find(entry => path.startsWith(entry.api));
    if (!owner || /[?#]/.test(path) || !canonicalPath(path)) throw new Error(`API path is outside its app audience or is not canonical: ${path}`);
    if (!operations || typeof operations !== "object" || Array.isArray(operations)) throw new Error(`invalid API path item: ${path}`);
    const before = seen.size;
    for (const [method, operation] of Object.entries(operations)) {
      if (pathItemFields.has(method) || method.startsWith("x-")) continue;
      if (method !== method.toLowerCase() || !applicationMethods.has(method.toUpperCase()) || typeof operation?.operationId !== "string" ||
          !operation.operationId.trim() || seen.has(operation.operationId)) {
        throw new Error(`invalid or duplicate API operation: ${method} ${path}`);
      }
      const security = operation.security ?? contract.security;
      const cookie = owner.audience === "customer" ? "__Host-app_session" : "__Host-provider_session";
      if (!Array.isArray(security) || !security.length || security.some(requirement => !Object.keys(requirement).some(key => {
        const scheme = contract.components?.securitySchemes?.[key];
        return scheme?.type === "apiKey" && scheme.in === "cookie" && scheme.name === cookie;
      }))) throw new Error(`API operation requires its audience session: ${method} ${path}`);
      seen.add(operation.operationId);
    }
    if (seen.size === before) throw new Error(`API path must declare a callable operation: ${path}`);
    coveredAudiences.add(owner.audience);
  }
  const missing = manifest.audiences.filter(audience => !coveredAudiences.has(audience));
  if (missing.length) throw new Error(`app OpenAPI is missing operations for ${missing.join(", ")}`);
}

export function applicationDefinition(source) {
  if (!source || !Object.hasOwn(source, "x-application")) {
    return { manifest: validateManifest(source) };
  }
  const { "x-application": metadata, ...contract } = source;
  if (!metadata || typeof metadata !== "object" || Array.isArray(metadata) ||
      Object.hasOwn(metadata, "title") || Object.hasOwn(metadata, "version")) {
    throw new Error("x-application must contain application metadata; put title and version in OpenAPI info");
  }
  const manifest = validateManifest({ ...metadata, title: contract.info?.title, version: contract.info?.version });
  validateAppContract(manifest, contract);
  return { manifest, contract };
}

export async function describeArtifact(manifest, archive, architecture, builtImageID) {
  if (!["amd64", "arm64"].includes(architecture)) throw new Error("architecture must be amd64 or arm64");
  const repository = `registry.local/mini-app-${manifest.id}`;
  const index = JSON.parse(readOCIFile(archive, "index.json"));
  const image = index.manifests?.[0];
  if (index.manifests?.length !== 1 || image.annotations?.["org.opencontainers.image.ref.name"] !== `${repository}:bundled` ||
      !/^sha256:[a-f0-9]{64}$/.test(image.digest) || image.mediaType !== "application/vnd.oci.image.manifest.v1+json") {
    throw new Error(`expected a single OCI manifest annotated ${repository}:bundled`);
  }
  const verifyJSON = digest => {
    if (!/^sha256:[a-f0-9]{64}$/.test(digest)) throw new Error("invalid OCI descriptor digest");
    const data = readOCIFile(archive, `blobs/sha256/${digest.slice(7)}`);
    if (`sha256:${createHash("sha256").update(data).digest("hex")}` !== digest) throw new Error("OCI descriptor digest mismatch");
    return JSON.parse(data);
  };
  const imageManifest = verifyJSON(image.digest);
  const imageConfig = verifyJSON(imageManifest.config.digest);
  if (builtImageID !== undefined && imageManifest.config.digest !== `sha256:${builtImageID.replace(/^sha256:/, "")}`) {
    throw new Error("OCI archive does not match the built image ID. Run the package command again.");
  }
  if (imageConfig.os !== "linux" || imageConfig.architecture !== architecture ||
      imageConfig.config?.User !== `${manifest.runAsUser}:${manifest.runAsUser}`) throw new Error("OCI platform or numeric user does not match the app manifest");
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(archive)) hash.update(chunk);
  return { ...manifest, architecture, imageReference: `${repository}@${image.digest}`, archiveSha256: hash.digest("hex") };
}

// A loopback-only fixture gateway. Only its cookie may identify a test actor.
// Production ingress reconstructs the same headers from real product sessions.
export function fixtureGateway(manifest, backendPort, cases = []) {
  const entries = entryPoints(manifest);
  const caseIDs = new Set(cases.map(item => item.id));
  const casePicker = cases.length ? readFileSync(new URL("fixture-picker.mjs", import.meta.url)) : null;
  return createServer((incoming, outgoing) => {
    const path = (incoming.url ?? "").split("?", 1)[0];
    const method = incoming.method;
    const write = method !== "GET" && method !== "HEAD";
    const origin = `http://127.0.0.1:${outgoing.socket?.localPort}`;
    if (write && incoming.headers.origin !== origin) { outgoing.writeHead(403).end(); return; }

    let fixtureCase;
    if (cases.length) {
      const cookie = `zon_case_${manifest.id}_${outgoing.socket.localPort}`;
      const prefix = `${cookie}=`;
      const selected = incoming.headers.cookie?.split(/;\s*/).find(value => value.startsWith(prefix))?.slice(prefix.length);
      fixtureCase = caseIDs.has(selected) ? selected : cases[0].id;
      if (path === casePath && method === "GET") {
        outgoing.writeHead(200, { "Content-Type": "application/json", "Cache-Control": "no-store" });
        outgoing.end(JSON.stringify({ cases, selected: fixtureCase }));
        return;
      }
      if (path === "/_zon/fixture-picker.mjs" && method === "GET") {
        outgoing.writeHead(200, { "Content-Type": "text/javascript", "Cache-Control": "no-store" });
        outgoing.end(casePicker);
        return;
      }
      if (path.startsWith(`${casePath}/`) && method === "POST") {
        const id = path.slice(casePath.length + 1);
        if (!caseIDs.has(id)) { outgoing.writeHead(404).end(); return; }
        outgoing.writeHead(204, { "Set-Cookie": `${prefix}${id}; HttpOnly; SameSite=Strict; Path=/` }).end();
        return;
      }
    }

    if (path.startsWith("/_zon/fixture-session/") && method === "POST") {
      const name = path.slice("/_zon/fixture-session/".length);
      if (!Object.hasOwn(fixtureSessions, name)) { outgoing.writeHead(404).end(); return; }
      outgoing.writeHead(204, { "Set-Cookie": `zon_fixture=${name}; HttpOnly; SameSite=Strict; Path=/` }).end();
      return;
    }

    const name = /(?:^|;\s*)zon_fixture=([a-z-]+)(?:;|$)/.exec(incoming.headers.cookie ?? "")?.[1];
    const session = Object.hasOwn(fixtureSessions, name) ? fixtureSessions[name] : undefined;
    if (method === "GET" && (path === "/api/app/v1/auth/session" || path === "/api/provider/v1/auth/session")) {
      const audience = path.includes("/provider/") ? "provider" : "customer";
      const headers = { "Content-Type": "application/json", "Cache-Control": "no-store", "X-Zonapp-Fixture": "1" };
      if (fixtureCase) headers["X-Zonapp-Fixture-Case"] = fixtureCase;
      outgoing.writeHead(200, headers);
      outgoing.end(JSON.stringify({ authenticated: session?.audience === audience }));
      return;
    }
    const entry = entries.find(item => path.startsWith(item.api) || path.startsWith(item.ui));
    if (!entry) { outgoing.writeHead(404).end(); return; }
    const apiRequest = path.startsWith(entry.api);
    if (apiRequest && !session) { outgoing.writeHead(401).end(); return; }
    if (apiRequest && session.audience !== entry.audience) { outgoing.writeHead(403).end(); return; }
    if (apiRequest && !applicationMethods.has(method)) { outgoing.writeHead(403).end(); return; }
    if (apiRequest) {
      try {
        if (!canonicalPath(decodeURIComponent(path)) || /%2f/i.test(path)) throw new Error("invalid app path");
      } catch {
        outgoing.writeHead(400).end();
        return;
      }
    } else if (write) { outgoing.writeHead(405).end(); return; }
    const headers = { ...incoming.headers };
    for (const key of Object.keys(headers)) {
      if (key.startsWith("x-appliance-") || key.startsWith("x-forwarded-") || key === "authorization" || key === "cookie" || key === "connection") delete headers[key];
    }
    if (apiRequest) {
      headers["x-appliance-operator-user-id"] = session.user;
      headers["x-appliance-operator-account-id"] = session.account;
      headers["x-appliance-auth-audience"] = session.audience;
      headers["x-appliance-auth-domain"] = "application";
      headers["x-appliance-auth-method"] = "mobile_otp";
      headers["x-appliance-channel-id"] = `${session.audience}-web`;
    }
    const proxied = request({ hostname: "127.0.0.1", port: backendPort, path: incoming.url, method, headers }, response => {
      const responseHeaders = { ...response.headers };
      delete responseHeaders["set-cookie"];
      outgoing.writeHead(response.statusCode ?? 502, responseHeaders);
      response.pipe(outgoing);
    });
    proxied.on("error", () => outgoing.writeHead(502).end());
    incoming.pipe(proxied);
  });
}

async function main() {
  const [command, sourcePath, first, second, third, fourth] = process.argv.slice(2);
  if (!["validate", "run", "package", "manifest", "contract"].includes(command) || !sourcePath) {
    throw new Error("Usage: node kit.mjs validate SOURCE [OPENAPI] | run SOURCE BACKEND_PORT [GATEWAY_PORT] | package SOURCE ARCHIVE ARCH DESCRIPTOR [IMAGE_ID] | manifest SOURCE | contract OPENAPI. Use - for stdin.");
  }
  const { manifest, contract } = applicationDefinition(JSON.parse(readFileSync(sourcePath === "-" ? 0 : sourcePath, "utf8")));
  if (command === "manifest") console.log(JSON.stringify(manifest, null, 2));
  if (command === "contract") {
    if (!contract) throw new Error("contract requires OpenAPI with x-application metadata");
    console.log(JSON.stringify(contract, null, 2));
  }
  if (command === "validate") {
    if (first) {
      const legacyContract = JSON.parse(readFileSync(first, "utf8"));
      if (contract || Object.hasOwn(legacyContract ?? {}, "x-application")) {
        throw new Error("use the single OpenAPI file when x-application metadata is present");
      }
      validateAppContract(manifest, legacyContract);
    }
    console.log(JSON.stringify(entryPoints(manifest), null, 2));
  }
  if (command === "package" && first && second && third) {
    writeFileSync(third, `${JSON.stringify(await describeArtifact(manifest, first, second, fourth), null, 2)}\n`, { flag: "wx" });
  } else if (command === "package") {
    throw new Error("package requires ARCHIVE ARCH DESCRIPTOR");
  }
  if (command === "run") {
    const ports = [first, second ?? "8080"].map(Number);
    if (ports.some(port => !Number.isInteger(port) || port < 1024 || port > 65535) || ports[0] === ports[1]) throw new Error("invalid fixture ports");
    fixtureGateway(manifest, ports[0]).listen(ports[1], "127.0.0.1", () => console.log(`Mini-app fixture gateway at http://127.0.0.1:${ports[1]}`));
  }
}

if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) {
  main().catch(error => { console.error(error.message); process.exitCode = 1; });
}
