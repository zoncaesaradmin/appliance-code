import { readdirSync } from 'node:fs';
import { resolve } from 'node:path';
import { methods, operations } from './zon-api/spec.mjs';

export { methods, operations, publicSpec, json } from './zon-api/spec.mjs';
export const root = resolve(import.meta.dirname, '../..');

// The imported public contract owns every public declaration. Product sources
// supply only private definitions, routes and implementation bindings.
export function compose(readYaml, source = `${root}/docs/openapi/source`) {
  const spec = readYaml(`${root}/docs/openapi/public/api-contract-v1.json`);
  const addComponents = (components = {}) => {
    for (const [kind, definitions] of Object.entries(components)) {
      spec.components[kind] ||= {};
      for (const [key, value] of Object.entries(definitions)) {
        if (Object.hasOwn(spec.components[kind], key)) throw new Error(`duplicate component ${kind}/${key}`);
        spec.components[kind][key] = value;
      }
    }
  };
  addComponents(readYaml(`${source}/shared.yaml`).components);
  for (const name of readdirSync(`${source}/domains`).filter(v => v.endsWith('.yaml')).sort()) {
    const domain = readYaml(`${source}/domains/${name}`);
    addComponents(domain.components);
    for (const [path, item] of Object.entries(domain.paths || {})) {
      spec.paths[path] ||= {};
      for (const [key, value] of Object.entries(item)) {
        if (Object.hasOwn(spec.paths[path], key)) throw new Error(`duplicate path entry ${path} ${key}`);
        if (methods.has(key) && value['x-zon']?.visibility !== 'private') throw new Error(`public operation must be defined in Zon API: ${path} ${key}`);
        spec.paths[path][key] = value;
      }
    }
  }
  const bindings = readYaml(`${source}/public-bindings.yaml`);
  const publicOperations = new Map(operations(spec).filter(({operation}) => operation['x-zon']?.visibility === 'public').map(entry => [entry.id, entry.operation]));
  for (const [id, binding] of Object.entries(bindings || {})) {
    const operation = publicOperations.get(id);
    if (!operation || Object.keys(binding).some(key => !['implementation', 'upstreamPath'].includes(key))) {
      throw new Error(`invalid public implementation binding: ${id}`);
    }
    Object.assign(operation['x-zon'], binding);
  }
  return spec;
}
