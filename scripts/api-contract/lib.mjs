import { createRequire } from 'node:module';
import { readFileSync, readdirSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { resolve } from 'node:path';

// Reuse the lockfile-provisioned OpenAPI toolchain. No network resolver is used.
export const root = resolve(import.meta.dirname, '../..');
const require = createRequire(`${root}/services/controlplane-ui/package.json`);
export const yaml = require('js-yaml');
const Ajv = require('@redocly/ajv/dist/2020.js');
const { createConfig, lintFromString } = require('@redocly/openapi-core');
export const methods = new Set(['get', 'post', 'put', 'patch', 'delete', 'head', 'options']);
export const json = (value) => `${JSON.stringify(value, null, 2)}\n`;
export const hash = (value) => createHash('sha256').update(typeof value === 'string' ? value : JSON.stringify(value)).digest('hex');
export const readYaml = (path) => yaml.load(readFileSync(path, 'utf8'), { json: false });
export const dump = (value) => yaml.dump(value, { noRefs: true, lineWidth: 110, sortKeys: false });
export const canonicalPath = (path) => path.replace(/\{[^}]+\}/g, '{}');

export function compose() {
  const source = `${root}/docs/openapi/source`;
  const spec = readYaml(`${source}/shared.yaml`);
  spec.paths = {};
  for (const name of readdirSync(`${source}/domains`).filter((v) => v.endsWith('.yaml')).sort()) {
    const domain = readYaml(`${source}/domains/${name}`);
    for (const [kind, definitions] of Object.entries(domain.components || {})) {
      spec.components[kind] ||= {};
      for (const [key, value] of Object.entries(definitions)) {
        if (spec.components[kind][key]) throw new Error(`duplicate component ${kind}/${key}`);
        spec.components[kind][key] = value;
      }
    }
    for (const [path, item] of Object.entries(domain.paths)) {
      if (spec.paths[path]) throw new Error(`duplicate path ${path}`);
      spec.paths[path] = item;
    }
  }
  return spec;
}

export function operations(spec) {
  return Object.entries(spec.paths).flatMap(([path, item]) => Object.entries(item)
    .filter(([method]) => methods.has(method))
    .map(([method, operation]) => ({ path, method, item, operation, id: operation.operationId })));
}

export function dereference(spec, node, seen = new Set()) {
  if (!node || typeof node !== 'object') return node;
  if (node.$ref) {
    if (!node.$ref.startsWith('#/')) throw new Error(`external reference forbidden: ${node.$ref}`);
    if (seen.has(node.$ref)) return { $ref: node.$ref }; // JSON Schema recursion remains a local reference.
    const target = node.$ref.slice(2).split('/').reduce((v, k) => v?.[k.replace(/~1/g, '/').replace(/~0/g, '~')], spec);
    if (!target) throw new Error(`unresolved reference ${node.$ref}`);
    const siblings = Object.fromEntries(Object.entries(node).filter(([k]) => k !== '$ref'));
    const visited = new Set([...seen, node.$ref]);
    if (node.$ref.startsWith('#/components/schemas/') && Object.keys(siblings).length) {
      // JSON Schema $ref siblings constrain the target; they do not replace it.
      return { allOf: [dereference(spec, target, visited), dereference(spec, siblings, visited)] };
    }
    return dereference(spec, { ...target, ...siblings }, visited);
  }
  if (Array.isArray(node)) return node.map((v) => dereference(spec, v, seen));
  return Object.fromEntries(Object.entries(node).map(([k, v]) => [k, dereference(spec, v, seen)]));
}

function semantic(node, namedMap = false, literal = false) {
  if (Array.isArray(node)) return node.map((value) => semantic(value, namedMap, literal));
  if (!node || typeof node !== 'object') return node;
  return Object.fromEntries(Object.entries(node).filter(([k]) => literal || namedMap || !['summary', 'description', 'example', 'examples', 'externalDocs', 'tags'].includes(k))
    .sort(([a], [b]) => a.localeCompare(b)).map(([k, v]) => [k, semantic(v,
      !namedMap && ['properties', 'patternProperties', '$defs', 'schemas', 'responses', 'headers', 'content', 'credentialSchemes', 'security'].includes(k),
      literal || (!namedMap && ['const', 'enum', 'default'].includes(k)))]));
}

export function inventory(spec) {
  return operations(spec).map(({ path, method, item, operation, id }) => {
    const policy = operation['x-zon'];
    if (!id || !policy?.owner || !['public', 'private'].includes(policy?.visibility) || !Array.isArray(policy?.audiences) || !Array.isArray(policy?.permissions)) throw new Error(`operation policy missing: ${method} ${path}`);
    const security = operation.security ?? spec.security ?? [];
    const names = [...new Set(security.flatMap(Object.keys))];
    const credentialSchemes = Object.fromEntries(names.map((name) => {
      const scheme = spec.components?.securitySchemes?.[name];
      if (!scheme) throw new Error(`${id}: undefined security scheme ${name}`);
      return [name, scheme];
    }));
    const wire = dereference(spec, { ...operation, parameters: [...(item.parameters || []), ...(operation.parameters || [])], security, credentialSchemes });
    return { operationId: id, method: method.toUpperCase(), path, ...policy, wireSha256: hash(semantic(wire)) };
  }).sort((a, b) => a.operationId.localeCompare(b.operationId));
}

export function checkCompatibility(baseline, current) {
  if (!baseline.operations?.length || baseline.schemaVersion !== 1) throw new Error('missing or invalid independent API baseline');
  const byID = new Map(current.map((v) => [v.operationId, v]));
  for (const old of baseline.operations) {
    const next = byID.get(old.operationId);
    if (!next || old.wireSha256 !== next.wireSha256 || old.path !== next.path || old.method !== next.method) {
      throw new Error(`API baseline changed: ${old.operationId}; review the contract/version and baseline diff explicitly`);
    }
  }
}

export async function validateSpec(spec) {
  // Reject nonlocal refs before the linter could attempt to resolve a URL.
  dereference(spec, spec);
  const problems = await lintFromString({ source: dump(spec), config: await createConfig({ rules: {
    struct: 'error', 'no-unresolved-refs': 'error', 'operation-operationId-unique': 'error',
    'operation-parameters-unique': 'error', 'path-parameters-defined': 'error'
  } }) });
  const failures = problems.filter((p) => p.severity === 'error');
  if (failures.length) throw new Error(failures.map((p) => `${p.ruleId}: ${p.message}`).join('\n'));
  const ids = operations(spec).map((v) => v.id);
  if (new Set(ids).size !== ids.length) throw new Error('duplicate operation IDs');
  for (const { id, operation, path } of operations(spec)) {
    for (const requirement of operation.security ?? spec.security ?? []) for (const name of Object.keys(requirement)) {
      if (!spec.components?.securitySchemes?.[name]) throw new Error(`${id}: undefined security scheme ${name}`);
    }
    if (operation['x-zon'] && path.startsWith('/internal/') && operation['x-zon'].visibility !== 'private') {
      throw new Error(`${id}: inconsistent public/private exposure`);
    }
  }
  const check = validator(spec);
  function examples(value) {
    if (!value || typeof value !== 'object') return;
    if (value.schema && value.example !== undefined) check(value.schema, value.example, 'OpenAPI example');
    if (value.schema && value.examples) for (const example of Object.values(value.examples)) {
      if (example?.value !== undefined) check(value.schema, example.value, 'OpenAPI example');
    }
    if (value.type && value.example !== undefined) check(value, value.example, 'OpenAPI schema example');
    for (const child of Object.values(value)) examples(child);
  }
  examples(dereference(spec, spec));
}

function validator(spec) {
  const ajv = new Ajv({ strict: false, allErrors: true, validateFormats: true,
    logger: { log() {}, error: console.error, warn(message) { throw new Error(`unsupported schema validation: ${message}`); } } });
  // OpenAPI annotation formats do not impose additional wire validation.
  for (const name of ['int32', 'int64', 'float', 'double', 'password', 'binary']) ajv.addFormat(name, true);
  ajv.addFormat('date-time', (s) => /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/i.test(s) && !Number.isNaN(Date.parse(s)));
  ajv.addFormat('uri', (s) => { try { return Boolean(new URL(s).protocol); } catch { return false; } });
  ajv.addFormat('uuid', /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i);
  const cache = new Map();
  return (schema, value, label) => {
    const key = JSON.stringify(schema);
    if (!cache.has(key)) cache.set(key, ajv.compile({ ...schema, components: spec.components }));
    const check = cache.get(key);
    if (!check(value)) throw new Error(`${label}: ${ajv.errorsText(check.errors)}`);
  };
}

export function publicSpec(spec) {
  const output = structuredClone(spec);
  output.paths = Object.fromEntries(Object.entries(output.paths).flatMap(([path, item]) => {
    const kept = Object.fromEntries(Object.entries(item).filter(([method, operation]) => !methods.has(method) ||
      (operation['x-zon']?.visibility === 'public' && !path.startsWith('/internal/'))));
    return Object.keys(kept).some((key) => methods.has(key)) ? [[path, kept]] : [];
  }));
  // Keep only definitions transitively referenced by public operations/security.
  const needed = new Set();
  const walk = (value) => {
    if (!value || typeof value !== 'object') return;
    if (value.$ref) {
      const ref = value.$ref;
      if (!needed.has(ref)) {
        needed.add(ref);
        walk(ref.slice(2).split('/').reduce((v, k) => v?.[k], spec));
      }
    }
    for (const child of Object.values(value)) walk(child);
  };
  walk(output.paths);
  const schemes = new Set((output.security || []).flatMap(Object.keys));
  for (const { operation } of operations(output)) for (const security of operation.security || []) for (const key of Object.keys(security)) schemes.add(key);
  output.components = Object.fromEntries(Object.entries(spec.components).map(([kind, entries]) => [kind,
    Object.fromEntries(Object.entries(entries).filter(([name]) => kind === 'securitySchemes' ? schemes.has(name) : needed.has(`#/components/${kind}/${name}`))) ]));
  return output;
}

export function privateSpec(spec) {
  const output = structuredClone(spec);
  output.paths = Object.fromEntries(Object.entries(output.paths).flatMap(([path, item]) => {
    const kept = Object.fromEntries(Object.entries(item).filter(([method, operation]) =>
      !methods.has(method) || operation['x-zon']?.visibility === 'private'));
    return Object.keys(kept).some((key) => methods.has(key)) ? [[path, kept]] : [];
  }));
  return output;
}

// These registered catch-all handlers dispatch protocols or documented greedy
// leaf operations. Explicit names prevent a broad prefix from hiding new APIs.
const transportRoutes = new Map([
  ['GET /ai/v1/models', 'OpenAI-compatible native proxy; streaming/protocol contract'],
  ['GET /api/v1/registry/token', 'OCI bearer-token exchange'],
  ['GET /api/v1/registry/repositories/{}', 'repository-path tags/referrers dispatch']
]);

// Recognize executable mux registrations and path dispatch conditions, rather
// than treating any quoted URL (including comments/dead constants) as a route.
function goRegistrationSource(source) {
  // Keep interpreted route literals (including URL //), but hide comments,
  // raw strings and runes. Examples/SQL/raw docs must never look executable.
  return source.replace(/"(?:\\.|[^"\\])*"|`[^`]*`|'(?:\\.|[^'\\])*'|\/\/[^\n]*|\/\*[\s\S]*?\*\//g,
    (token) => token.startsWith('"') ? token : token.replace(/[^\n]/g, ' '));
}

function sourceRegistrations(source) {
  source = goRegistrationSource(source);
  const found = new Set();
  for (const match of source.matchAll(/\b\w+\.Handle(?:Func)?\(\s*"([^"]+)"\s*,/g)) found.add(match[1]);
  // offering-svc builds the same checked owner-route map before mounting its
  // compiled components. Only calls count; strings/comments remain insufficient.
  for (const match of source.matchAll(/\bregister\(\s*"([^"]+)"\s*,/g)) found.add(match[1]);
  for (const match of source.matchAll(/\b\w+\.URL\.Path\s*==\s*"([^"]+)"/g)) found.add(match[1]);
  for (const match of source.matchAll(/\bcase\s+((?:"[^"\n]+"\s*,?\s*)+):/g)) {
    for (const value of match[1].matchAll(/"(\/[^"\n]+)"/g)) found.add(value[1]);
  }
  return found;
}

export function checkRoutes(spec, routerSource, moduleCatalog, serviceSources = {}) {
  routerSource = goRegistrationSource(routerSource);
  const entries = operations(spec);
  const documented = new Set(entries.map(({ method, path }) => `${method.toUpperCase()} ${canonicalPath(path)}`));
  const registered = [...routerSource.matchAll(/(?:pattern: |Handle(?:Func)?\()"(GET|HEAD|POST|PUT|PATCH|DELETE|OPTIONS) ([^"]+)"/g)]
    .map(([, method, path]) => ({ method, path })).filter(({ path }) => path.startsWith('/api/') || path.startsWith('/ai/'));
  for (const { method, path } of registered) {
    const route = `${method} ${canonicalPath(path)}`;
    if (!documented.has(route) && !transportRoutes.has(route)) throw new Error(`registered public route absent from OpenAPI: ${route}`);
  }
  const matchesRoute = (template, path) => canonicalPath(template) === canonicalPath(path) ||
    (template.includes('{rest...}') && path.startsWith(template.split('{rest...}')[0])) ||
    (template.includes('{path...}') && path.startsWith(template.split('{path...}')[0]));
  for (const { path, method, operation } of entries) {
    const direct = registered.some((route) => route.method === method.toUpperCase() && matchesRoute(route.path, path));
    const proxy = (moduleCatalog.modules || []).some((module) => (module.routes || []).some((route) =>
      route.method === method.toUpperCase() && matchesRoute(route.externalPath, path)));
    const implementation = operation['x-zon']?.implementation;
    const source = implementation && serviceSources[implementation.file];
    const declared = implementation && /^(?:(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) )?(\/.*)$/.exec(implementation.registration);
    const registration = declared?.[2];
    const upstreamPath = operation['x-zon']?.upstreamPath || path;
    const explicitService = source && typeof implementation.registration === 'string' &&
      declared && (!declared[1] || declared[1].toLowerCase() === method) &&
      (canonicalPath(upstreamPath) === canonicalPath(registration) || (registration.endsWith('/') && upstreamPath.startsWith(registration))) &&
      sourceRegistrations(source).has(implementation.registration);
    if (proxy && !explicitService) throw new Error(`proxy operation lacks a registered upstream implementation: ${operation.operationId}`);
    if ((!direct && !proxy && !explicitService) || (implementation && !explicitService)) throw new Error(`documented operation lacks a registered implementation: ${operation.operationId}`);
  }
  const gatewayDecisions = new Set(['/internal/v1/provider-auth/check', '/internal/v1/customer-auth/check']);
  for (const [file, source] of Object.entries(serviceSources)) {
    for (const registration of sourceRegistrations(source)) {
      const [, declaredMethod, path] = /^(?:(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS) )?(\/.*)$/.exec(registration) || [];
      if (!path || (!path.startsWith('/api/') && !path.startsWith('/internal/')) || gatewayDecisions.has(path)) continue;
      const described = entries.some(({ path: publicPath, method, operation }) => {
        const policy = operation['x-zon'];
        if ((policy?.implementation?.file !== file && !file.startsWith(`services/${policy?.owner}/`)) ||
          (declaredMethod && declaredMethod.toLowerCase() !== method)) return false;
        const target = operation['x-zon'].upstreamPath || publicPath;
        return canonicalPath(path) === canonicalPath(target) || (path.endsWith('/') && target.startsWith(path));
      });
      if (!described) throw new Error(`registered service route absent from OpenAPI: ${file}: ${registration}`);
    }
  }
  for (const module of moduleCatalog.modules || []) {
    for (const route of module.routes || []) {
      if (!['provider-svc', 'offering-svc'].includes(module.name)) continue;
      const leaf = route.externalPath.includes('{path...}');
      const matches = entries.filter(({ path, method }) => method.toUpperCase() === route.method &&
        (leaf ? path.startsWith(route.externalPath.split('{path...}')[0]) : canonicalPath(path) === canonicalPath(route.externalPath)));
      if (!matches.length) throw new Error(`proxy route absent from OpenAPI: ${route.method} ${route.externalPath}`);
      for (const { operation, path } of matches) {
        if (!(operation['x-zon']?.permissions || []).includes(route.permission)) throw new Error(`${operation.operationId}: proxy permission drift`);
        const upstream = leaf ? path.replace(route.externalPath.split('{path...}')[0], route.upstreamPath.split('{path...}')[0]) : route.upstreamPath;
        if (canonicalPath(operation['x-zon'].upstreamPath || '') !== canonicalPath(upstream)) throw new Error(`${operation.operationId}: upstream path drift`);
      }
    }
  }
}

const header = (headers, key) => {
  const value = Object.entries(headers || {}).find(([k]) => k.toLowerCase() === key.toLowerCase())?.[1];
  return Array.isArray(value) ? value.join(', ') : value;
};
const bodyValue = (body) => typeof body === 'string' && body.trim() ? JSON.parse(body) : body;

export function exchangeValidator(spec) {
  const check = validator(spec);
  return (exchange) => {
    const url = new URL(exchange.path, 'http://fixture.invalid');
    const method = exchange.method.toLowerCase();
    let found;
    // Prefer exact routes ahead of templated ones, matching HTTP routing semantics.
    for (const entry of operations(spec).sort((a, b) => (a.path.includes('{') - b.path.includes('{')))) {
      if (entry.method !== method) continue;
      const templates = [entry.path, entry.operation['x-zon']?.upstreamPath].filter(Boolean);
      const declaredParameters = dereference(spec, [...(entry.item.parameters || []), ...(entry.operation.parameters || [])]);
      const match = templates.map((template) => {
        const pattern = template.split('/').map((part) => part.startsWith('{')
          ? declaredParameters.some((p) => p.in === 'path' && p.name === part.slice(1, -1) && p['x-zon-greedy']) ? '(.+)' : '([^/]+)'
          : part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('/');
        return new RegExp(`^${pattern}$`).exec(url.pathname);
      }).find(Boolean);
      if (match) { found = { ...entry, match }; break; }
    }
    if (!found) {
      // Tests of deliberately removed/unknown routes are transport assertions,
      // never evidence that a documented business operation was exercised.
      if (exchange.status === 404 && spec.components?.schemas?.Problem &&
        String(header(exchange.responseHeaders, 'content-type')).split(';')[0] === 'application/problem+json') {
        const problem = bodyValue(exchange.responseBody);
        check(spec.components.schemas.Problem, problem, 'unknown route response');
        if (problem.status === 404 && problem.code === 'not_found') return '__unknown_route_404__';
      }
      throw new Error(`undocumented operation: ${exchange.method} ${url.pathname}`);
    }
    const { operation, item, path, match, id } = found;
    if (exchange.operationId && exchange.operationId !== id) throw new Error(`wrong operationId: ${exchange.operationId}, expected ${id}`);
    const parameters = dereference(spec, [...(item.parameters || []), ...(operation.parameters || [])]);
    const pathNames = [...path.matchAll(/\{([^}]+)\}/g)].map((v) => v[1]);
    // Rejected requests intentionally contain malformed inputs; validate their
    // actual error response but require schema-valid input for successful calls.
    if (exchange.status < 400) {
      for (const parameter of parameters) {
        const raw = parameter.in === 'query' ? url.searchParams.get(parameter.name)
          : parameter.in === 'path' ? decodeURIComponent(match[pathNames.indexOf(parameter.name) + 1])
          : parameter.in === 'header' ? header(exchange.requestHeaders, parameter.name) : undefined;
        if ((raw === undefined || raw === null) && parameter.required) throw new Error(`${id}: missing ${parameter.in} ${parameter.name}`);
        if (raw !== undefined && raw !== null && parameter.schema) {
          let value = raw;
          if (['integer', 'number'].includes(parameter.schema.type)) value = Number(raw);
          if (parameter.schema.type === 'boolean') value = raw === 'true' ? true : raw === 'false' ? false : raw;
          check(parameter.schema, value, `${id} ${parameter.name}`);
        }
      }
      if (operation.requestBody) {
        const request = dereference(spec, operation.requestBody);
        const media = String(header(exchange.requestHeaders, 'content-type') || '').split(';')[0];
        const schema = request.content?.[media]?.schema;
        if (request.required && exchange.requestBody === undefined) throw new Error(`${id}: missing request body`);
        if (exchange.requestBody !== undefined && !schema) throw new Error(`${id}: undocumented request media type ${media}`);
        if (schema) check(schema, bodyValue(exchange.requestBody), `${id} request`);
      }
    }
    const response = dereference(spec, operation.responses?.[String(exchange.status)] || operation.responses?.[`${Math.floor(exchange.status / 100)}XX`] || operation.responses?.default);
    if (!response) throw new Error(`${id}: undocumented HTTP ${exchange.status}`);
    const empty = exchange.responseBody === undefined || exchange.responseBody === null || exchange.responseBody === '';
    if (exchange.status === 204 || method === 'head') {
      if (!empty) throw new Error(`${id}: unexpected body on empty response`);
    } else if (response.content) {
      const media = String(header(exchange.responseHeaders, 'content-type') || '').split(';')[0];
      const schema = response.content[media]?.schema;
      if (!schema) throw new Error(`${id}: undocumented response media type ${media}`);
      if (empty) throw new Error(`${id}: missing response body`);
      check(schema, media.includes('json') ? bodyValue(exchange.responseBody) : exchange.responseBody, `${id} response`);
    }
    return id;
  };
}
