import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { compose, operations, root } from './api-contract/lib.mjs';

export function checkOfferingAPI(manifest, spec) {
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
        if (!target) throw new Error('Missing offering component dependency');
        visit(target);
      }
    }
    visit(component);
    requirements.set(component.name, required);
  }
  for (const { path, operation } of operations(spec)) {
    const policy = operation['x-zon'];
    const route = policy?.upstreamPath || path;
    const owners = manifest.components.filter((component) => component.route_prefixes.some((prefix) => owns(prefix, route)));
    if (policy?.owner !== 'offering-svc') {
      if (owners.length) throw new Error('API service owner conflicts with its offering route owner');
      continue;
    }
    // Standalone app context listeners have their own registered private APIs
    // and are outside the offering dispatcher.
    if (!owners.length && !policy.application && !policy.upstreamPath &&
        policy.visibility === 'private' && policy.audiences?.length === 1 &&
        policy.audiences[0] === 'service' && path.startsWith('/internal/v1/zonapps/')) continue;
    if (owners.length !== 1) throw new Error('Offering API has no unique offering owner');
    const owner = owners[0];
    if ([...requirements.get(owner.name)].some((capability) => !(policy.capabilities || []).includes(capability))) throw new Error('API omits a offering component capability prerequisite');
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const manifest = JSON.parse(execFileSync('go', ['run', '-mod=vendor', './cmd/module-manifest'], { cwd: `${root}/services/offering-svc`, env: { ...process.env, GOWORK: 'off', GOPROXY: 'off' }, encoding: 'utf8' }));
  checkOfferingAPI(manifest, compose());
  console.log('Offering API route owners and required capabilities agree');
}
