import { json, methods, operations, publicSpec, validateSpec } from './lib.mjs';

const commonRef = './common.openapi.json';
const labels = { customer: 'Customer', provider: 'Provider', operator: 'Operator', console: 'Console', platform: 'Platform' };
const pointer = (value) => value.replaceAll('~', '~0').replaceAll('/', '~1');
const operatorSessionPaths = new Set(['/api/v1/auth/session', '/api/v1/auth/refresh', '/api/v1/auth/logout', '/api/v1/auth/password']);

// Anonymous login operations are classified by their public path. Shared APIs
// can belong to several client audiences; this never grants runtime authority.
export function clientCategories(path, operation) {
  if (path === '/api/v1/capabilities') return ['customer', 'provider', 'operator', 'console'];
  const audiences = operation['x-zon']?.audiences || [];
  const categories = [];
  if (path.startsWith('/api/app/') || path.startsWith('/api/offering/') || audiences.includes('customer')) categories.push('customer');
  if (path.startsWith('/api/provider/') || audiences.includes('provider')) categories.push('provider');
  if (path.startsWith('/api/v1/operator/') || audiences.includes('operator') || operatorSessionPaths.has(path)) categories.push('operator');
  if (audiences.some((audience) => ['appliance', 'console'].includes(audience)) ||
    (path.startsWith('/api/v1/') && !path.startsWith('/api/v1/operator/'))) categories.push('console');
  if (!categories.length) throw new Error(`public operation needs a client category: ${operation.operationId}`);
  return categories;
}

function mapReferences(value, rewrite) {
  if (Array.isArray(value)) return value.map((item) => mapReferences(item, rewrite));
  if (!value || typeof value !== 'object') return value;
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key,
    key === '$ref' ? rewrite(item) : mapReferences(item, rewrite)]));
}

// Common definitions are the only dependency permitted in a modular export.
// Reconstitute a local document for offline validation without a URL resolver.
export function localDeveloperContract(document, common) {
  const local = mapReferences(document, (ref) => {
    if (!ref.startsWith(`${commonRef}#/components/`)) throw new Error(`unexpected developer contract reference: ${ref}`);
    return ref.slice(commonRef.length);
  });
  local.components = structuredClone(common.components);
  return local;
}

export function developerContracts(spec) {
  const publicAPI = publicSpec(spec);
  const common = { openapi: spec.openapi, info: { title: 'Zon Public API Common Definitions', version: spec.info.version },
    paths: {}, components: structuredClone(publicAPI.components) };
  const documents = new Map([['common.openapi.json', common]]);
  const membership = new Map(operations(publicAPI).map(({ path, operation }) => [operation.operationId, clientCategories(path, operation)]));
  for (const [category, label] of Object.entries(labels)) {
    const selected = structuredClone(publicAPI);
    selected.paths = Object.fromEntries(Object.entries(selected.paths).flatMap(([path, item]) => {
      const keep = Object.fromEntries(Object.entries(item).filter(([method, operation]) =>
        !methods.has(method) ||
        category === 'platform' || membership.get(operation.operationId).includes(category)));
      return Object.values(keep).some((value) => value?.operationId) ? [[path, keep]] : [];
    }));
    const bundled = publicSpec(selected);
    bundled.info = { ...bundled.info, title: `Zon ${label} API` };
    documents.set(`bundled/${category}.openapi.json`, bundled);
    const modular = mapReferences(bundled, (ref) => {
      if (!ref.startsWith('#/components/')) throw new Error(`unexpected component reference: ${ref}`);
      return `${commonRef}${ref}`;
    });
    // Security requirements refer to scheme names, so those names stay locally
    // declared as aliases to the common definitions. Other refs are explicit.
    modular.components = { securitySchemes: Object.fromEntries(Object.keys(bundled.components.securitySchemes || {}).map((name) =>
      [name, { $ref: `${commonRef}#/components/securitySchemes/${pointer(name)}` }])) };
    documents.set(`${category}.openapi.json`, modular);
  }
  return documents;
}

export function developerReadme(version) {
  return `# Zon API developer contracts — ${version}

Generated from the owned OpenAPI sources. Regenerate with
\`node scripts/api-contract.mjs bundle\`; do not edit these files.

| File | Use |
| --- | --- |
| customer.openapi.json | Customer authentication, onboarding and commerce |
| provider.openapi.json | Provider authentication, profiles, staff, tools and offerings |
| operator.openapi.json | Operator login, shared session lifecycle and operations |
| console.openapi.json | Appliance administration and shared console APIs |
| platform.openapi.json | All public APIs |
| common.openapi.json | Reusable public schemas, parameters, responses and authentication definitions |

The files above reference common.openapi.json using relative file references.
Keep that file alongside them. The bundled/ directory provides the same five
contracts with all required definitions included for single-file tools and SDK
generation. Both forms are generated from the same definitions.

Private service operations and their unused definitions are excluded. Audience
bundles may share operations. Inclusion describes the interface; runtime login,
permissions, capabilities and resource ownership determine access.
Capability discovery is included in all client categories. Operator and console
clients share session/refresh/logout/password APIs while retaining distinct login.

Set the API base URL for your environment: appliance.local is a placeholder.
Provider/customer browser flows require their configured Origin and secure
cookie behavior; serving a new UI from another origin requires an explicit
deployment configuration decision. Console and operator credentials are separate.
The contract does not provision users, expose private services, or implement new
application business logic. Native MCP, OCI and streaming use their own protocols.

After deployment these files are served under /api-contracts/v1/. The complete
public single-file contract also remains at /api-contract-v1.json. A local copy
of this entire directory works offline; reference resolution needs no internet.
`;
}

export async function developerOutputs(spec) {
  const documents = developerContracts(spec);
  const common = documents.get('common.openapi.json');
  for (const [name, document] of documents) {
    await validateSpec(name === 'common.openapi.json' || name.startsWith('bundled/')
      ? document : localDeveloperContract(document, common));
  }
  return new Map([...documents].map(([name, document]) => [name, json(document)])
    .concat([['README.md', developerReadme(spec.info.version)]]));
}
