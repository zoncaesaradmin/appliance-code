import { execFileSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { compose, operations, root, yaml } from './api-contract/lib.mjs';

export function checkAgreement(manifest, ui, spec, productSelection = []) {
  const known = new Set(manifest.catalog_slugs);
  const components = new Map(manifest.components.map((component) => [component.name, component]));
  const owns = (prefix, route) => route === prefix || (prefix.endsWith('/') && route.startsWith(prefix));
  const requirements = new Map();
  for (const component of manifest.components) {
    const required = new Set(), visited = new Set();
    function visit(current) {
      if (visited.has(current.name)) return;
      visited.add(current.name);
      for (const capability of current.required_capabilities || []) required.add(capability);
      for (const dependency of current.dependencies || []) {
        const target = components.get(dependency);
        if (!target) throw new Error('Missing compiled component dependency');
        visit(target);
      }
    }
    visit(component);
    requirements.set(component.name, required);
  }
  const modules = new Map();
  for (const module of manifest.components.filter((item) => item.catalog_slug)) {
    if (!known.has(module.catalog_slug) || modules.has(module.catalog_slug)) throw new Error('Unknown or duplicate compiled catalog module');
    modules.set(module.catalog_slug, module);
  }
  if (!Array.isArray(productSelection) || new Set(productSelection).size !== productSelection.length || productSelection.some(slug => !modules.has(slug))) {
    throw new Error('Product selection contains an unknown or duplicate compiled application');
  }
  const seen = new Set();
  for (const entry of ui) {
    const module = modules.get(entry.slug);
    if (!module || seen.has(entry.slug) || !entry.audiences.length || entry.audiences.some((audience) => !module.audiences.includes(audience))) throw new Error('UI module/catalog/audience disagreement');
    seen.add(entry.slug);
  }
  const documented = new Map([...modules.keys()].map((slug) => [slug, new Set()]));
  for (const { path, operation } of operations(spec)) {
    const policy = operation['x-zon'];
    if (policy?.application && policy.owner !== 'offering-svc') throw new Error('API module ownership disagreement');
    const route = policy?.upstreamPath || path;
    const owners = manifest.components.filter((component) => component.route_prefixes.some((prefix) => owns(prefix, route)));
    if (policy?.owner !== 'offering-svc') {
      if (owners.length) throw new Error('API service owner conflicts with its compiled route owner');
      continue;
    }
    // Standalone app context listeners have their own registered private APIs
    // and are outside the compiled application dispatcher.
    if (!owners.length && !policy.application && !policy.upstreamPath &&
        policy.visibility === 'private' && policy.audiences?.length === 1 &&
        policy.audiences[0] === 'service' && path.startsWith('/internal/v1/zonapps/')) continue;
    if (owners.length !== 1) throw new Error('Offering API has no unique compiled owner');
    const owner = owners[0];
    if ([...requirements.get(owner.name)].some((capability) => !(policy.capabilities || []).includes(capability))) throw new Error('API omits a compiled component capability prerequisite');
    if (!owner.catalog_slug) {
      if (policy.application) throw new Error('Infrastructure cannot advertise an application identity');
      continue;
    }
    const audience = /^\/api\/([^/]+)\/v1\/applications\//.exec(route)?.[1];
    if (policy.application !== owner.catalog_slug || !policy.audiences?.length || policy.audiences.some((value) => value !== audience)) throw new Error('API module ownership/audience disagreement');
    for (const prefix of owner.route_prefixes.filter((prefix) => owns(prefix, route))) documented.get(owner.catalog_slug).add(prefix);
  }
  for (const [slug, module] of modules) {
    for (const prefix of module.route_prefixes) if (!documented.get(slug).has(prefix)) throw new Error(`Missing API contract for compiled module prefix ${slug}: ${prefix}`);
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const manifest = JSON.parse(execFileSync('go', ['run', '-mod=vendor', './cmd/module-manifest'], { cwd: `${root}/services/offering-svc`, env: { ...process.env, GOWORK: 'off', GOPROXY: 'off' }, encoding: 'utf8' }));
  // Match Helm's last-value-wins handling of unrelated chart defaults.
  const { config } = yaml.load(readFileSync(`${root}/deploy/charts/appliance-control-plane/values.yaml`, 'utf8'), { json: true });
  checkAgreement(manifest, JSON.parse(readFileSync(`${root}/services/controlplane-ui/src/offerings/modules.json`, 'utf8')), compose(), config.compiledApplications ?? null);
  console.log('Compiled backend, catalog, UI and application API ownership agree');
}
