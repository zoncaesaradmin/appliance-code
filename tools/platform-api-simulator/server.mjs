import { randomUUID } from "node:crypto";
import { createServer, request as upstreamRequest } from "node:http";
import { paymentScenario } from "./scenarios/payments.mjs";
import { date, waterCanScenario, provider } from "./scenarios/water-can.mjs";
import { fixturePrincipal, personas } from "./scenarios/community.mjs";
import { platformScenario } from "./scenarios/platform.mjs";
import { operatorSessions } from "./scenarios/operator-session.mjs";

const revision = process.env.PLATFORM_REVISION ?? "source";
const contract = process.env.PLATFORM_CONTRACT_SHA256 ?? "";
const address = process.env.PILOT_LISTEN ?? "127.0.0.1";
const port = Number(process.env.PILOT_LISTEN_PORT ?? 8080);
const ui = process.env.SIMULATOR_UI === "1" ? loopback(8081) : null;
const apps = new Map();
for (const app of JSON.parse(process.env.SIMULATOR_APPS ?? "[]")) {
  if (!/^[a-z][a-z0-9-]{0,62}$/.test(app.id) || apps.has(app.id) ||
      !Array.isArray(app.audiences) || !app.audiences.length ||
      app.audiences.some(audience => !["customer", "provider"].includes(audience)) ||
      !Number.isInteger(app.port) || app.port < 8100 || app.port > 8199) {
    throw new Error("Invalid simulator app configuration");
  }
  apps.set(app.id, app);
}

const entrypoints = Object.fromEntries(Object.entries(personas).map(([name, persona]) => [name, persona.home]));
const authRoute = /^\/api\/(app|provider)\/v1\/auth\/(capabilities|session|otp\/challenges|otp\/verify|logout)$/;
const appRoute = /^\/(app|provider)\/mini-apps\/([a-z0-9-]+)\//;
const appAPI = /^\/api\/(customer|provider)\/v1\/applications\/([a-z0-9-]+)\//;
const orderRoute = /^\/api\/offering\/v1\/orders\/([a-f0-9]{32})$/;
const methods = new Set(["GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"]);
const grants = new Map();
const challenges = new Map();
const sessions = new Map();
const cookieName = audience => "zon_sim_" + audience;
let scenario = waterCanScenario();
let payments=paymentScenario(()=>scenario);
const platform = platformScenario(apps.has("bills"));
const operatorAuth = operatorSessions(issueToken, lookup);
const routes = [...operatorAuth.routes, ...platform.routes].map(([method, path, access, handler]) => ({
  method, path, access, handler,
  match: path.includes("{id}") ? new RegExp("^" + path.replace("{id}", "([^/]+)") + "$") : null,
}));

function loopback(port) {
  return new URL("http://127.0.0.1:" + port);
}

function reply(res, status, payload) {
  res.setHeader("Cache-Control", "no-store");
  if (payload === undefined) return res.writeHead(status).end();
  res.writeHead(status, { "Content-Type": status >= 400 ? "application/problem+json" : "application/json" });
  res.end(JSON.stringify(payload));
}

function issueToken(store, value, lifetime) {
  const now = Date.now();
  for (const [token, entry] of store) if (entry.expires <= now) store.delete(token);
  if (store.size >= 1024) store.delete(store.keys().next().value);
  const token = randomUUID().replaceAll("-", "");
  store.set(token, { value, expires: now + lifetime });
  return token;
}

function lookup(store, token) {
  const entry = store.get(token);
  if (!entry) return;
  if (entry.expires > Date.now()) return entry.value;
  store.delete(token);
}

function setSession(res, persona) {
  const token = issueToken(sessions, persona, 8 * 60 * 60 * 1000);
  res.setHeader("Set-Cookie", `${cookieName(persona.audience)}=${token}; HttpOnly; SameSite=Strict; Path=/`);
}

function proxy(req, res, target, path, identity = {}) {
  const headers = { ...req.headers };
  for (const key of Object.keys(headers)) {
    if (key.startsWith("x-appliance-") || key.startsWith("x-forwarded-") ||
        ["x-zonapp-provider-grant", "x-zonapp-fixture", "x-zonapp-fixture-case", "forwarded",
          "host", "cookie", "authorization", "connection", "upgrade"].includes(key)) {
      delete headers[key];
    }
  }
  Object.assign(headers, identity);
  const forward = upstreamRequest(target, { method: req.method, headers, path }, result => {
    delete result.headers["set-cookie"];
    res.writeHead(result.statusCode, result.headers);
    result.pipe(res);
  });
  forward.setTimeout(10_000, () => forward.destroy(new Error("upstream timed out")));
  forward.on("error", error => {
    console.error("Simulator upstream", target.port, error.message);
    if (res.headersSent) res.destroy();
    else reply(res, 502, { title: "Workspace upstream unavailable" });
  });
  res.on("close", () => forward.destroy());
  req.pipe(forward);
}

async function jsonInput(req, maxBytes = 16_384) {
  if (!req.headers["content-type"]?.startsWith("application/json")) throw new Error("Expected JSON");
  let size = 0;
  const chunks = [];
  for await (const chunk of req.iterator({ destroyOnReturn: false })) {
    size += chunk.length;
    if (size > maxBytes) throw new Error("Body too large");
    chunks.push(chunk);
  }
  const input = JSON.parse(Buffer.concat(chunks).toString("utf8"));
  if (!input || typeof input !== "object" || Array.isArray(input)) throw new Error("Expected JSON object");
  return input;
}

async function authenticate(req, res, route, cookieFor) {
  const audience = route[1] === "app" ? "customer" : "provider";
  const operation = route[2];
  if (operation === "capabilities" && req.method === "GET") {
    return reply(res, 200, { service: "auth-service", authentication: { methods: ["otp"], deliveryChannels: ["local"] } });
  }
  if (operation === "session" && req.method === "GET") {
    const persona = lookup(sessions, cookieFor(audience));
    if (!persona) return reply(res, 401, { status: 401, title: "Sign-in required" });
    return reply(res, 200, { authenticated: true, ...(audience === "provider" && { work_type: platform.workType(persona) }) });
  }
  if (["session", "capabilities"].includes(operation) || req.method !== "POST") return reply(res, 405, { title: "Method not allowed" });
  if (req.headers.origin !== "http://" + req.headers.host) return reply(res, 403, { title: "Expected the workspace origin" });
  if (operation === "logout") {
    sessions.delete(cookieFor(audience));
    res.setHeader("Set-Cookie", `${cookieName(audience)}=; Max-Age=0; HttpOnly; SameSite=Strict; Path=/`);
    return reply(res, 200, {});
  }
  let input;
  try {
    input = await jsonInput(req);
  } catch {
    return reply(res, 400, { title: "Expected a small JSON object" });
  }
  if (operation === "otp/challenges") {
    const persona = Object.values(personas).find(item => item.phone === input.phone && item.audience === audience);
    if (!persona) return reply(res, 400, { title: "Use a simulator phone number for this audience" });
    const challenge_id = issueToken(challenges, persona, 5 * 60 * 1000);
    return reply(res, 201, { challenge_id });
  }
  const persona = lookup(challenges, input.challenge_id);
  if (persona?.audience !== audience || input.code !== "123456") return reply(res, 401, { title: "Invalid simulator code" });
  challenges.delete(input.challenge_id);
  setSession(res, persona);
  return reply(res, 200, {});
}

async function handle(req, res) {
  if (!/^(127\.0\.0\.1|localhost)(:\d+)?$/.test(req.headers.host ?? "") ||
      !req.url?.startsWith("/") || req.url.startsWith("//")) {
    return reply(res, 403, { title: "Loopback workspace only" });
  }
  const origin = "http://" + req.headers.host;
  if (req.headers.origin && req.headers.origin !== origin) return reply(res, 403, { title: "Unexpected origin" });
  const rawPath = req.url.split("?", 1)[0];
  if (/%(?:2f|5c|2e)|\\|(?:^|\/)\.{1,2}(?:\/|$)|\/\//i.test(rawPath)) {
    return reply(res, 400, { title: "Invalid path" });
  }
  const url = new URL(req.url, origin);
  const { pathname: path, searchParams } = url;
  const method = req.method;
  const respond = (status, payload) => reply(res, status, payload);
  const problem = (status, title, code = "simulator_request") =>
    respond(status, { type: "about:blank", title, status, code, instance: path });
  const text = (status, message) => res.writeHead(status, { "Content-Type": "text/plain; charset=utf-8",
    "Cache-Control": "no-store" }).end(message + "\n");
  const cookies = (req.headers.cookie ?? "").split(/;\s*/);
  const cookieFor = audience => {
    const prefix = cookieName(audience) + "=";
    return cookies.find(cookie => cookie.startsWith(prefix))?.slice(prefix.length);
  };
  const actor = audience => lookup(sessions, cookieFor(audience));

  if (method === "GET" && path === "/_pilot") {
    return respond(200, { revision, contract, date, entrypoints, ui: !!ui, apps: [...apps.keys()],
      operations: [...new Set([...routes.map(route => route.method + " " + route.path), ...scenario.keys()])] });
  }
  if (method === "GET" && path.startsWith("/_pilot/session/")) {
    const name = path.slice("/_pilot/session/".length);
    if (!Object.hasOwn(personas, name)) return respond(404, { title: "Unknown simulator persona" });
    const persona = personas[name];
    setSession(res, persona);
    return res.writeHead(303, { "Location": persona.home, "Cache-Control": "no-store" }).end();
  }
  if (method === "POST" && path === "/_pilot/reset") {
    const selected = searchParams.get("scenario") ?? "water-can";
    if (!["water-can", "no-slot"].includes(selected)) return respond(400, { title: "Unknown scenario" });
    scenario = waterCanScenario(selected);
    payments=paymentScenario(()=>scenario);
    return respond(204);
  }
  if (path.startsWith("/internal/")) return respond(404, { title: "Route not found" });
  const auth = authRoute.exec(path);
  if (auth) return authenticate(req, res, auth, cookieFor);

  if (method === "GET") {
    if (path === "/health/ready") return respond(200, { status: "ok" });
    if (path === "/version" || path === "/api/v1/version") return respond(200, { version: "dev-simulator", commit: revision });
    if (path === "/api/v1/setup/status") return respond(200, { initialized: true });
    if (path === "/api/v1/capabilities") return respond(200, { profile: "application-core",
      capabilities: ["provider-management", "geo-data-api"] });
  }

  const operation = appAPI.exec(path);
  const mounted = operation ?? appRoute.exec(path);
  if (mounted) {
    const expected = mounted[1] === "provider" ? "provider" : "customer";
    const app = apps.get(mounted[2]);
    if (!app?.audiences.includes(expected)) return respond(404, { title: "Mini app is not mounted for this audience" });
    if (!methods.has(method) || (!operation && !["GET", "HEAD"].includes(method))) return respond(405, { title: "Method not allowed" });
    const persona = actor(expected);
    // App HTML and assets use the production entrypoint. API operations require an audience session.
    if (!operation) return proxy(req, res, loopback(app.port), path + url.search);
    if (!persona) return respond(401, { title: "Select the matching simulator session" });
    const headers = fixturePrincipal(persona);
    if (expected === "provider" && app.id === "bills") {
      const zonityID = searchParams.get("zonity_id");
      if (searchParams.has("provider_id") || searchParams.getAll("zonity_id").length !== 1 ||
          !platform.billingOffice(persona, zonityID, method, false)) {
        return respond(403, { title: "Bills office access requires an assigned Zonity" });
      }
      headers["x-zonapp-provider-grant"] = issueToken(grants, { persona, zonityID, method }, 15_000);
    }
    if (expected === "customer" && app.id === "bills") headers["x-zonapp-provider-grant"]=issueToken(grants,{persona,method},15_000);
    return proxy(req, res, loopback(app.port), path + url.search, headers);
  }
  if (!path.startsWith("/api/")) {
    if (!ui) return respond(404, { title: "Standalone UI is not mounted in this workspace" });
    return proxy(req, res, ui, path + url.search);
  }
  const customerPay="/api/offering/v1/payments/",providerPay="/api/provider/v1/offering/payments/";
  if(path.startsWith(customerPay)||path.startsWith(providerPay)||path.endsWith("/water-khata/payment-context")){
    const audience=path.startsWith("/api/provider/")?"provider":"customer", persona=actor(audience);
    if(!persona||persona!==(audience==="provider"?personas.provider:personas.customer))return problem(403,"Payment scope denied.");
    let input={};if(method!=="GET"){try{input=await jsonInput(req,3<<20);}catch{return problem(400,"Invalid payment input.");}}
    if(path.endsWith("/water-khata/payment-context"))return payments.waterOpen(input,persona,respond);
    if(audience==="customer")return payments.customer(path.slice(customerPay.length),method,input,searchParams,persona,respond,res);
    if(searchParams.get("provider_id")!==provider.id)return problem(403,"Payment scope denied.");
    return payments.collect(path.slice(providerPay.length),method,input,"provider/"+provider.id,persona.user,respond,res);
  }
  const route = routes.find(item => item.method === method && (item.path === path || item.match?.test(path)));
  if (route) {
    const { access } = route;
    let persona;
    let operator;
    if (access === "customer" || access === "provider") {
      persona = actor(access);
      if (!persona) return problem(401, "Select the matching simulator session.", "unauthorized");
      if (method !== "GET" && req.headers.origin !== origin) return problem(403, "Expected the workspace origin.", "forbidden");
    } else if (access !== "public") {
      operator = operatorAuth.actor(req.headers);
      if (!operator) return problem(401, "Operator sign-in required.", "unauthorized");
      if (access !== "operator" && !operator.permissions.includes(access)) return problem(403, "Permission required.", "forbidden");
    }
    let input = {};
    if (method !== "GET" && (req.headers["content-type"] || req.headers["transfer-encoding"] || Number(req.headers["content-length"]))) {
      try {
        input = await jsonInput(req, path === "/api/v1/geo/editor/rpc/save_zone" ? 2 * 1024 * 1024 : undefined);
      } catch {
        return problem(400, "Expected a valid JSON object.");
      }
    }
    const pass = Symbol();
    const result = await route.handler({ input, actor: persona, operator, headers: req.headers, query: searchParams,
      id: route.match?.exec(path)?.[1], method, reply: respond, problem, text, next: () => pass });
    if (result !== pass) return result;
  }
  const order = orderRoute.exec(path);
  const routeKey = method + " " + (order ? "/api/offering/v1/orders/{orderID}" : path);
  const handler = scenario.get(routeKey);
  if (!handler) {
    console.error("Unimplemented simulator operation", routeKey);
    return respond(501, { title: "API operation is outside the simulator scenario" });
  }
  const expected = path.startsWith("/api/provider/") ? "provider" : "customer";
  const persona = actor(expected);
  if (!persona) return respond(401, { title: "Select the matching simulator session" });
  if ((expected === "provider" && persona !== personas.provider) || (expected === "customer" && persona !== personas.customer)) {
    return problem(403, "This commerce operation requires access to the Water Can scenario.", "forbidden");
  }
  let input = {};
  if (method !== "GET") {
    try {
      input = await jsonInput(req);
    } catch {
      return respond(400, { title: "Expected a small JSON object" });
    }
  }
  return handler(input, searchParams, req.headers, respond, order?.[1]);
}

const server = createServer((req, res) => {
  handle(req, res).catch(error => {
    console.error("Simulator request failed", error.message);
    if (res.headersSent) res.destroy();
    else reply(res, 500, { title: "Simulator request failed" });
  });
});
server.requestTimeout = 15_000;
server.listen(port, address, () => console.log(`Platform API Simulator on ${address}:${port} (${revision})`));

// This listener is reachable by app containers in the pod only, never by a browser.
const internal = createServer(async (req, res) => {
  const url = new URL("http://127.0.0.1" + (req.url?.startsWith("/") ? req.url : "/"));
  const paymentPrefix="/internal/v1/zonapps/payments/";
  if(url.pathname.startsWith(paymentPrefix)){
    const grant=lookup(grants,/^Bearer ([a-f0-9]{32})$/.exec(req.headers.authorization??"")?.[1]);let input={};if(req.method!=="GET"){try{input=await jsonInput(req,3<<20);}catch{return reply(res,400,{title:"Invalid payment request"});}}
    return payments.internal(url.pathname.slice(paymentPrefix.length),req.method,input,url.searchParams,grant,(code,data)=>reply(res,code,data),res);
  }
  if (req.method !== "GET" || url.pathname !== "/internal/v1/zonapps/office-context") {
    return reply(res, 404, { title: "Internal route not found" });
  }
  const grant = lookup(grants, /^Bearer ([a-f0-9]{32})$/.exec(req.headers.authorization ?? "")?.[1]);
  const roster = url.searchParams.getAll("roster_zonity_id");
  if (!grant || (roster.length && (roster.length !== 1 || roster[0] !== grant.zonityID))) {
    return reply(res, 403, { title: "Invalid workspace grant" });
  }
  const scope = platform.billingOffice(grant.persona, grant.zonityID, grant.method, roster.length === 1);
  return scope ? reply(res, 200, scope) : reply(res, 403, { title: "Office assignment is no longer available" });
});
internal.requestTimeout = 15_000;
internal.listen(8090, "127.0.0.1");
