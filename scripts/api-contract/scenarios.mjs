import { readFileSync } from 'node:fs';
import { root, operations, exchangeValidator } from './lib.mjs';

export function checkScenarioInventory(spec, manifest) {
  if (manifest.schemaVersion !== 1 || !manifest.operations) throw new Error('missing API scenario manifest');
  const ids = new Set(operations(spec).map((entry) => entry.id));
  const described = Object.keys(manifest.operations);
  if (described.length !== ids.size || described.some((id) => !ids.has(id))) throw new Error('API scenario operation inventory changed; review required scenarios/exclusions');
  for (const { id, operation } of operations(spec)) {
    const policy = manifest.operations[id];
    if (policy.owner !== operation['x-zon']?.owner) throw new Error(`${id}: scenario owner mismatch`);
    if (policy.statuses) {
      if (!policy.statuses.length || !policy.statuses.some((status) => status >= 200 && status < 300)) throw new Error(`${id}: successful scenario required`);
      if (policy.statuses.some((status) => !operation.responses[String(status)])) throw new Error(`${id}: scenario has undocumented response`);
    } else if (!policy.exclusion?.reason || !policy.exclusion?.tests?.length) throw new Error(`${id}: no required scenarios or explicit owner-test exclusion`);
  }
}

export function checkScenarioCoverage(spec, manifest, records) {
  checkScenarioInventory(spec, manifest);
  const validate = exchangeValidator(spec);
  const actual = new Map();
  let unknownRouteRejections = 0;
  for (const record of records) {
    const id = validate(record);
    if (id === '__unknown_route_404__') { unknownRouteRejections++; continue; }
    if (!actual.has(id)) actual.set(id, new Set());
    actual.get(id).add(record.status);
  }
  const missing = [];
  for (const [id, policy] of Object.entries(manifest.operations)) {
    for (const status of policy.statuses || []) if (!actual.get(id)?.has(status)) missing.push(`${id}:${status}`);
  }
  if (missing.length) throw new Error(`mandatory API scenarios not executed: ${missing.join(', ')}`);
  return { exchanges: records.length, measuredOperations: actual.size, unknownRouteRejections,
    requiredOperations: Object.values(manifest.operations).filter((p) => p.statuses).length,
    ownerTestExclusions: Object.values(manifest.operations).filter((p) => p.exclusion).length };
}

export function checkExclusionReferences(manifest) {
  for (const [id, policy] of Object.entries(manifest.operations)) {
    for (const test of policy.exclusion?.tests || []) {
      if (!test.file.startsWith('services/') || test.file.includes('..') || !test.file.endsWith('_test.go')) throw new Error(`${id}: invalid owner-test reference`);
      if (!/^Test[A-Za-z0-9_]+$/.test(test.name) || !readFileSync(`${root}/${test.file}`, 'utf8').includes(`func ${test.name}(`)) throw new Error(`${id}: missing owner test ${test.name}`);
    }
  }
}
