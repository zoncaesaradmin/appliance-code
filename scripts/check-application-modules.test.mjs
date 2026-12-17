import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkAgreement } from './check-application-modules.mjs';

const module = { name: 'synthetic', catalog_slug: 'synthetic', audiences: ['provider'], route_prefixes: ['/api/provider/v1/applications/synthetic/'] };
const manifest = { catalog_slugs: ['synthetic', 'definition-only'], components: [module] };
const ui = [{ slug: 'synthetic', audiences: ['provider'] }];
const operation = { operationId: 'syntheticAction', 'x-zon': { application: 'synthetic', owner: 'offering-svc', audiences: ['provider'] }, responses: { 200: { description: 'OK' } } };
const spec = { paths: { '/api/provider/v1/applications/synthetic/action': { get: operation } } };
test('synthetic noncommercial registration agrees without promoting definitions', () => checkAgreement(manifest, ui, spec));
test('product selection admits compiled implementations only', () => {
  checkAgreement(manifest, ui, spec, ['synthetic']);
  for (const selected of [['definition-only'], ['synthetic', 'synthetic'], null]) {
    assert.throws(() => checkAgreement(manifest, ui, spec, selected), /Product selection/);
  }
});
test('rejects unknown modules, audience drift, missing contracts and route ownership drift', () => {
  assert.throws(() => checkAgreement(manifest, [{ slug: 'definition-only', audiences: ['provider'] }], spec));
  assert.throws(() => checkAgreement(manifest, [{ slug: 'synthetic', audiences: ['operator'] }], spec));
  assert.throws(() => checkAgreement(manifest, ui, { paths: {} }));
  assert.throws(() => checkAgreement(manifest, ui, { paths: { '/other': { get: operation } } }));
});

test('commerce capability prerequisites cover ordinary and proxied operations without application annotations', () => {
  const production = { catalog_slugs: [], components: [{ name: 'commerce', required_capabilities: ['commerce'], route_prefixes: ['/api/provider/v1/offering/offerings/', '/api/operator/v1/offering-coverage/'] }] };
  for (const [path, upstreamPath] of [['/api/provider/v1/offering/offerings/{id}', undefined], ['/api/v1/operator/offering-coverage/{id}', '/api/operator/v1/offering-coverage/{id}']]) {
    const policy = { owner: 'offering-svc', audiences: ['provider'], ...(upstreamPath ? { upstreamPath } : {}) };
    const spec = { paths: { [path]: { get: { operationId: 'fixture', 'x-zon': policy } } } };
    assert.throws(() => checkAgreement(production, [], spec), /capability prerequisite/);
    policy.capabilities = ['commerce'];
    checkAgreement(production, [], spec);
  }
});

test('every mounted application audience needs its own correctly annotated API contract', () => {
  const customerPrefix = '/api/customer/v1/applications/synthetic/';
  const both = { ...manifest, components: [{ ...module, audiences: ['provider', 'customer'], route_prefixes: [...module.route_prefixes, customerPrefix] }] };
  assert.throws(() => checkAgreement(both, ui, spec), /Missing API contract.*customer/);
  const customerOperation = { ...operation, operationId: 'syntheticCustomer', 'x-zon': { ...operation['x-zon'], audiences: ['customer'] } };
  const complete = { paths: { ...spec.paths, [customerPrefix + 'notes']: { get: customerOperation } } };
  checkAgreement(both, ui, complete);
  customerOperation['x-zon'].audiences = ['provider'];
  assert.throws(() => checkAgreement(both, ui, complete), /audience disagreement/);
  customerOperation['x-zon'].audiences = ['customer'];
  delete customerOperation['x-zon'].application;
  assert.throws(() => checkAgreement(both, ui, complete), /ownership\/audience disagreement/);
});

test('application APIs inherit capability prerequisites from compiled dependencies', () => {
  const dependent = { ...manifest, components: [{ name: 'commerce', required_capabilities: ['commerce'], route_prefixes: ['/commerce/'] }, { ...module, dependencies: ['commerce'] }] };
  assert.throws(() => checkAgreement(dependent, ui, spec), /capability prerequisite/);
  const allowed = { ...operation, 'x-zon': { ...operation['x-zon'], capabilities: ['commerce'] } };
  checkAgreement(dependent, ui, { paths: { '/api/provider/v1/applications/synthetic/action': { get: allowed } } });
});

test('ordinary and proxy APIs cannot evade compiled ownership through owner drift', () => {
  const infrastructure = { catalog_slugs: [], components: [{ name: 'foundation', route_prefixes: ['/api/operator/v1/overview', '/api/provider/v1/offering/configurations/'] }] };
  for (const [path, upstreamPath] of [['/api/v1/operator/overview', '/api/operator/v1/overview'], ['/api/provider/v1/offering/configurations/{id}', undefined]]) {
    const operation = { operationId: 'wrongOwner', 'x-zon': { owner: 'provider-svc', audiences: ['operator'], ...(upstreamPath ? { upstreamPath } : {}) } };
    assert.throws(() => checkAgreement(infrastructure, [], { paths: { [path]: { get: operation } } }), /service owner conflicts/);
  }
  const unannotated = { ...operation, 'x-zon': { owner: 'provider-svc', audiences: ['provider'] } };
  assert.throws(() => checkAgreement(manifest, ui, { paths: { '/api/provider/v1/applications/synthetic/action': { get: unannotated } } }), /service owner conflicts/);
});

test('a standalone app private context listener is outside the compiled dispatcher', () => {
  const policy = { owner: 'offering-svc', visibility: 'private', audiences: ['service'] };
  const context = { operationId: 'readContext', 'x-zon': policy };
  const withContext = { paths: { ...spec.paths, '/internal/v1/zonapps/fixture/context': { get: context } } };
  checkAgreement(manifest, ui, withContext);
  policy.visibility = 'public';
  assert.throws(() => checkAgreement(manifest, ui, withContext), /no unique compiled owner/);
});
