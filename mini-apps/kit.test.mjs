import assert from 'node:assert/strict';
import { once } from 'node:events';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { test } from 'node:test';
import { entryPoints, fixtureGateway, validateAppContract, validateManifest } from './kit/kit.mjs';

const manifest = JSON.parse(readFileSync(new URL('kit/starter/app.json', import.meta.url), 'utf8'));

test('manifest constrains route owners, version, audiences and workload identity', () => {
  assert.deepEqual(entryPoints(validateManifest(manifest)), [{
    audience: 'customer', ui: '/app/mini-apps/example-notes/', api: '/api/customer/v1/applications/example-notes/'
  }]);
  for (const patch of [{ id: '../console' }, { version: '01.0.0' }, { audiences: [] },
    { audiences: ['operator'] }, { audiences: ['customer', 'customer'] }, { apiVersion: 'zon.app/v2' },
    { title: 'newline\nbreak' }, { runAsUser: 0 }, { upstream: 'http://127.0.0.1:1/' }]) {
    assert.throws(() => validateManifest({ ...manifest, ...patch }));
  }
});

test('app contracts keep endpoint ownership and require the audience cookie', () => {
  const api = entryPoints(manifest)[0].api + 'notes';
  const spec = {
    openapi: '3.1.0', info: { version: manifest.version }, security: [{ customer: [] }],
    components: { securitySchemes: { customer: { type: 'apiKey', in: 'cookie', name: '__Host-app_session' } } },
    paths: { [api]: { get: { operationId: 'getNotes' } } },
  };
  validateAppContract(manifest, spec);
  assert.throws(() => validateAppContract(manifest, { ...spec, paths: { '/api/offering/v1/orders': spec.paths[api] } }), /outside/);
  assert.throws(() => validateAppContract(manifest, { ...spec, security: [{}] }), /audience session/);
});

test('fixture gateway supplies scoped identities without forwarding client-asserted identity', async t => {
  const backend = createServer((req, res) => {
    res.setHeader('Set-Cookie', 'appCookie=ignored');
    res.end(JSON.stringify(req.headers));
  });
  t.after(() => backend.close());
  backend.listen(0, '127.0.0.1');
  await once(backend, 'listening');
  const gateway = fixtureGateway(manifest, backend.address().port);
  t.after(() => gateway.close());
  gateway.listen(0, '127.0.0.1');
  await once(gateway, 'listening');
  const origin = `http://127.0.0.1:${gateway.address().port}`;
  const path = origin + entryPoints(manifest)[0].api + 'notes';
  const session = async name => {
    const response = await fetch(`${origin}/_zon/fixture-session/${name}`, { method: 'POST', headers: { origin } });
    assert.equal(response.status, 204);
    return response.headers.get('set-cookie').split(';')[0];
  };
  assert.equal((await fetch(path, { headers: { 'x-appliance-auth-audience': 'customer' } })).status, 401);
  const customer = await session('customer');
  const provider = await session('provider');
  assert.equal((await fetch(path, { headers: { cookie: provider } })).status, 403);
  assert.equal((await fetch(path, { method: 'POST', headers: { cookie: customer, origin: 'http://elsewhere.invalid' } })).status, 403);
  const response = await fetch(path, { headers: { cookie: customer, 'x-appliance-operator-account-id': 'forged', authorization: 'Bearer forged' } });
  const headers = await response.json();
  assert.equal(headers['x-appliance-operator-account-id'], 'fixture-a');
  assert.equal(headers['x-appliance-auth-audience'], 'customer');
  assert.equal(headers.authorization, undefined);
  assert.equal(headers.cookie, undefined);
  assert.equal(response.headers.get('set-cookie'), null);
  assert.deepEqual(await (await fetch(`${origin}/api/app/v1/auth/session`, { headers: { cookie: customer } })).json(), { authenticated: true });
});
