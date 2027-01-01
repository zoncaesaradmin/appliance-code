import { createRequire } from 'node:module';
import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { compose as composeSpec, methods, operations, root } from './spec.mjs';

export { json, methods, operations, publicSpec, root } from './spec.mjs';

// Reuse the lockfile-provisioned OpenAPI toolchain. No network resolver is used.
const require = createRequire(import.meta.url);
export const yaml = require('js-yaml');
const Ajv = require('@redocly/ajv/dist/2020.js');
const { createConfig, lintFromString } = require('@redocly/openapi-core');
export const hash = (value) => createHash('sha256').update(typeof value === 'string' ? value : JSON.stringify(value)).digest('hex');
export const readYaml = (path) => yaml.load(readFileSync(path, 'utf8'), { json: false });
export const dump = (value) => yaml.dump(value, { noRefs: true, lineWidth: 110, sortKeys: false });
export const canonicalPath = (path) => path.replace(/\{[^}]+\}/g, '{}');

export function compose() {
  return composeSpec(readYaml);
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

const header = (headers, key) => {
  const value = Object.entries(headers || {}).find(([k]) => k.toLowerCase() === key.toLowerCase())?.[1];
  return Array.isArray(value) ? value.join(', ') : value;
};
const bodyValue = (body) => typeof body === 'string' && body.trim() ? JSON.parse(body) : body;
const jsonMedia = (media) => media === 'application/json' || media.endsWith('+json');

export function exchangeValidator(spec, alternatePaths = () => []) {
  const check = validator(spec);
  return (exchange) => {
    const url = new URL(exchange.path, 'http://fixture.invalid');
    const method = exchange.method.toLowerCase();
    let found;
    // Prefer exact routes ahead of templated ones, matching HTTP routing semantics.
    for (const entry of operations(spec).sort((a, b) => (a.path.includes('{') - b.path.includes('{')))) {
      if (entry.method !== method) continue;
      const templates = [entry.path, ...alternatePaths(entry)].filter(Boolean);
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
        const raw = parameter.in === 'query' ? (parameter.schema?.type === 'array' && url.searchParams.has(parameter.name) ? url.searchParams.getAll(parameter.name) : url.searchParams.get(parameter.name))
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
        if (request.required && (exchange.requestBody === undefined || (!jsonMedia(media) && (exchange.requestBody === null || exchange.requestBody === '')))) throw new Error(`${id}: missing request body`);
        if (exchange.requestBody !== undefined && !schema) throw new Error(`${id}: undocumented request media type ${media}`);
        if (schema) check(schema, jsonMedia(media) ? bodyValue(exchange.requestBody) : exchange.requestBody, `${id} request`);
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
      check(schema, jsonMedia(media) ? bodyValue(exchange.responseBody) : exchange.responseBody, `${id} response`);
    }
    return id;
  };
}
