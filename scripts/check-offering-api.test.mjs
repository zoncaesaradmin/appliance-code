import { test } from 'node:test';
import assert from 'node:assert/strict';
import { checkOfferingAPI } from './check-offering-api.mjs';

test('commerce capability prerequisites cover ordinary and proxied operations without application annotations', () => {
  const production = { catalog_slugs: [], components: [{ name: 'commerce', required_capabilities: ['commerce'], route_prefixes: ['/api/provider/v1/offering/offerings/', '/api/operator/v1/offering-coverage/'] }] };
  for (const [path, upstreamPath] of [['/api/provider/v1/offering/offerings/{id}', undefined], ['/api/v1/operator/offering-coverage/{id}', '/api/operator/v1/offering-coverage/{id}']]) {
    const policy = { owner: 'offering-svc', audiences: ['provider'], ...(upstreamPath ? { upstreamPath } : {}) };
    const spec = { paths: { [path]: { get: { operationId: 'fixture', 'x-zon': policy } } } };
    assert.throws(() => checkOfferingAPI(production, spec), /capability prerequisite/);
    policy.capabilities = ['commerce'];
    checkOfferingAPI(production, spec);
  }
});

test('ordinary and proxy APIs cannot evade offering route ownership through owner drift', () => {
  const infrastructure = { catalog_slugs: [], components: [{ name: 'foundation', route_prefixes: ['/api/operator/v1/overview', '/api/provider/v1/offering/configurations/'] }] };
  for (const [path, upstreamPath] of [['/api/v1/operator/overview', '/api/operator/v1/overview'], ['/api/provider/v1/offering/configurations/{id}', undefined]]) {
    const operation = { operationId: 'wrongOwner', 'x-zon': { owner: 'provider-svc', audiences: ['operator'], ...(upstreamPath ? { upstreamPath } : {}) } };
    assert.throws(() => checkOfferingAPI(infrastructure, { paths: { [path]: { get: operation } } }), /service owner conflicts/);
  }
});

test('a standalone app private context listener is outside the offering dispatcher', () => {
  const policy = { owner: 'offering-svc', visibility: 'private', audiences: ['service'] };
  const context = { operationId: 'readContext', 'x-zon': policy };
  const withContext = { paths: { '/internal/v1/zonapps/fixture/context': { get: context } } };
  checkOfferingAPI({ components: [] }, withContext);
  policy.visibility = 'public';
  assert.throws(() => checkOfferingAPI({ components: [] }, withContext), /no unique offering owner/);
});
