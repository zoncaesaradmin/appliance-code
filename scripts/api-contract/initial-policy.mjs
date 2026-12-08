// One-time inventory import. Generated policies are then reviewed and owned in
// the domain source files; normal bundle/check commands never infer authority.
import { readFileSync } from 'node:fs';
import { canonicalPath, methods, readYaml, root } from './lib.mjs';

export function initialPolicy(path, method, operation) {
  const file = (name) => readFileSync(`${root}/${name}`, 'utf8');
  const privateAPI = path.startsWith('/internal/');
  let owner = 'controlplane';
  if (path.startsWith('/api/provider/v1/provider/') || path.startsWith('/internal/v1/providers/')) owner = 'provider-svc';
  else if (path.startsWith('/api/provider/v1/offering/') || path.startsWith('/api/offering/') || path.includes('/operator/offering')) owner = 'offering-svc';
  else if (path.includes('/auth/') && (path.startsWith('/api/app/') || path.startsWith('/api/provider/') || privateAPI)) owner = 'auth-service';
  else if (path.startsWith('/api/app/') || privateAPI) owner = 'application-identity';
  const anonymous = Array.isArray(operation.security) && operation.security.length === 0;
  const audiences = privateAPI ? ['service'] : anonymous ? ['anonymous'] : path.startsWith('/api/provider/') ? ['provider']
    : path.startsWith('/api/app/') || path.startsWith('/api/offering/') ? ['customer'] : path.includes('/operator/') ? ['operator'] : ['appliance'];
  const policy = { owner, visibility: privateAPI ? 'private' : 'public', audiences, permissions: [] };
  const catalog = readYaml(`${root}/metadata-bundle/base/modules/catalog.yaml`);
  for (const module of catalog.modules) for (const route of module.routes || []) {
    if (route.method !== method.toUpperCase()) continue;
    const prefix = route.externalPath.split('{path...}')[0];
    if (canonicalPath(route.externalPath) === canonicalPath(path) || (route.externalPath.includes('{path...}') && path.startsWith(prefix))) {
      policy.owner = module.name;
      policy.permissions = route.permission ? [route.permission] : [];
      policy.upstreamPath = route.externalPath.includes('{path...}') ? path.replace(prefix, route.upstreamPath.split('{path...}')[0]) : route.upstreamPath;
      policy.capabilities = module.requiredCapabilities || [];
    }
  }
  if (path.startsWith('/api/v1/')) {
    const router = file('services/controlplane/internal/httpapi/router.go');
    const roles = new Map([...file('services/controlplane/internal/roles/catalog.go').matchAll(/(Perm\w+)\s*=\s*"([^"]+)"/g)].map((m) => [m[1], m[2]]));
    const pattern = `${method.toUpperCase()} ${path}`;
    const at = router.indexOf(`"${pattern}"`);
    if (at >= 0) {
      const block = router.slice(at, Math.min(router.indexOf('\n\t\t{', at + 1) < 0 ? router.length : router.indexOf('\n\t\t{', at + 1), at + 900));
      const protect = /w\.protect\(roles\.(Perm\w+)/.exec(block);
      if (protect) policy.permissions = [roles.get(protect[1])];
    }
  }
  if (!path.startsWith('/api/v1/') || privateAPI) {
    const candidates = owner === 'provider-svc' ? ['services/provider-svc/internal/httpapi/handler.go']
      : owner === 'offering-svc' ? ['services/offering-svc/internal/httpapi/handler.go']
      : ['services/application-identity/internal/identity/http.go', 'services/auth-service/cmd/auth-service/http.go'];
    for (const sourceFile of candidates) {
      const source = file(sourceFile);
      const registrations = [...source.matchAll(/"(\/(?:api|internal)\/[^"?]*)"/g)].map((m) => m[1])
        .filter((p) => path === p || path.startsWith(p.endsWith('/') ? p : `${p}/`)).sort((a, b) => b.length - a.length);
      if (registrations.length) { policy.implementation = { file: sourceFile, registration: registrations[0] }; break; }
    }
  }
  return policy;
}

export function annotate(spec) {
  for (const [path, item] of Object.entries(spec.paths)) for (const [method, operation] of Object.entries(item)) {
    if (methods.has(method) && !operation['x-zon']) operation['x-zon'] = initialPolicy(path, method, operation);
  }
}
