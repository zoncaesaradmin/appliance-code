import { compose as composeSpec, methods, operations } from './spec.mjs';
import { readYaml, canonicalPath, exchangeValidator as validateExchanges } from './zon-api/lib.mjs';

export { json, methods, operations, publicSpec, root } from './spec.mjs';
export { yaml, hash, readYaml, dump, canonicalPath, dereference, inventory, checkCompatibility, validateSpec } from './zon-api/lib.mjs';

export function compose() {
  return composeSpec(readYaml);
}

export function exchangeValidator(spec) {
  return validateExchanges(spec, entry => [entry.operation['x-zon']?.upstreamPath]);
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
