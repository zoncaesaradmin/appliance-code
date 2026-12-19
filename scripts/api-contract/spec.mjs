import { readdirSync } from 'node:fs';
import { resolve } from 'node:path';

export const root = resolve(import.meta.dirname, '../..');
export const methods = new Set(['get', 'post', 'put', 'patch', 'delete', 'head', 'options']);
export const json = (value) => `${JSON.stringify(value, null, 2)}\n`;

export function compose(readYaml) {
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
