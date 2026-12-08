import test from 'node:test';
import assert from 'node:assert/strict';
import { checkScenarioCoverage, checkScenarioInventory } from './scenarios.mjs';

const spec = { openapi: '3.1.0', components: {}, paths: { '/api/example': { get: {
  operationId: 'example', 'x-zon': { owner: 'fixture' }, responses: { 200: { description: 'OK', content: { 'application/json': { schema: { type: 'object', required: ['ok'], properties: { ok: { const: true } } } } } }, 403: { description: 'Denied' } }
} } } };
const manifest = { schemaVersion: 1, operations: { example: { owner: 'fixture', statuses: [200, 403] } } };
const success = { method: 'GET', path: '/api/example', status: 200, responseHeaders: { 'content-type': 'application/json' }, responseBody: { ok: true } };
test('nonempty but incomplete exchanges cannot satisfy the API gate', () => {
  assert.throws(() => checkScenarioCoverage(spec, manifest, [success]), /not executed.*403/);
  const result = checkScenarioCoverage(spec, manifest, [success, { ...success, status: 403 }]);
  assert.equal(result.requiredOperations, 1);
  assert.equal(result.measuredOperations, 1);
});
test('new operation, wrong owner and silent exclusions fail the inventory', () => {
  assert.throws(() => checkScenarioInventory(spec, { schemaVersion: 1, operations: {} }), /inventory changed/);
  assert.throws(() => checkScenarioInventory(spec, { schemaVersion: 1, operations: { example: { owner: 'other', statuses: [200] } } }), /owner mismatch/);
  assert.throws(() => checkScenarioInventory(spec, { schemaVersion: 1, operations: { example: { owner: 'fixture' } } }), /no required/);
});
