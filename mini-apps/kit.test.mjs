import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { once } from 'node:events';
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { applicationDefinition, entryPoints, fixtureGateway, validateAppContract, validateManifest } from './kit/kit.mjs';

const source = JSON.parse(readFileSync(new URL('kit/starter/openapi.json', import.meta.url), 'utf8'));
const manifest = {
  apiVersion: 'zon.app/v1', id: 'example-notes', title: 'Example notes', version: '0.1.0',
  audiences: ['customer'], runAsUser: 12001,
};

test('the published kit validates and builds its starter offline outside the product workspace', t => {
  const work = mkdtempSync(join(tmpdir(), 'zon-kit-clean-room-'));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const builder = fileURLToPath(new URL('../scripts/package/build-mini-app-kit.mjs', import.meta.url));
  execFileSync(process.execPath, [builder, work], { cwd: work });
  execFileSync('tar', ['-xzf', 'zonapp-kit-v1.tar.gz'], { cwd: work });
  const kit = join(work, 'zonapp-kit-v1');
  assert.equal(readFileSync(join(kit, 'VERSION'), 'utf8'), readFileSync(new URL('kit/VERSION', import.meta.url), 'utf8'));
  const result = execFileSync(process.execPath, ['kit.mjs', 'validate', 'starter/openapi.json'], { cwd: kit });
  assert.deepEqual(JSON.parse(result), entryPoints(manifest));
  const generated = execFileSync(process.execPath, ['kit.mjs', 'manifest', '-'], { cwd: kit, input: JSON.stringify(source) });
  assert.deepEqual(JSON.parse(generated), manifest);
  const contract = execFileSync(process.execPath, ['kit.mjs', 'contract', 'starter/openapi.json'], { cwd: kit });
  writeFileSync(join(work, 'app.json'), generated);
  writeFileSync(join(work, 'openapi.json'), contract);
  const legacy = execFileSync(process.execPath, ['kit.mjs', 'validate', '../app.json', '../openapi.json'], { cwd: kit });
  assert.deepEqual(JSON.parse(legacy), JSON.parse(result));
  const platform = JSON.parse(readFileSync(join(kit, 'platform.openapi.json'), 'utf8'));
  assert.deepEqual(Object.keys(platform.paths).sort(), ['/api/app/v1/auth/session', '/api/provider/v1/auth/session']);

  const app = join(work, 'example-notes');
  cpSync(join(kit, 'starter'), app, { recursive: true });
  const sdk = join(app, 'miniapp-sdk');
  cpSync(join(kit, 'go'), sdk, { recursive: true });
  const env = { ...process.env, GOPROXY: 'off', GOSUMDB: 'off', GOWORK: 'off', GOTOOLCHAIN: 'local', CGO_ENABLED: '0' };
  execFileSync('go', ['test', './...'], { cwd: sdk, env });
  execFileSync('go', ['build', '-trimpath', '-o', 'app', '.'], { cwd: app, env: { ...env, GOOS: 'linux', GOARCH: 'amd64' } });
});

test('combined source derives only title and version from OpenAPI info', () => {
  const { 'x-application': metadata, ...contract } = source;
  assert.deepEqual(applicationDefinition(source), { manifest, contract });
  assert.throws(() => applicationDefinition({ ...source, 'x-application': { ...metadata, version: '9.0.0' } }), /OpenAPI info/);
  assert.throws(() => applicationDefinition({ ...source, 'x-application': { ...metadata, runAsUser: 0 } }), /runAsUser/);
});

test('manifest constrains route owners, version, audiences and workload identity', () => {
  assert.deepEqual(entryPoints(validateManifest(manifest)), [{
    audience: 'customer', ui: '/app/mini-apps/example-notes/', api: '/api/customer/v1/applications/example-notes/'
  }]);
  for (const patch of [{ id: '../console' }, { version: '01.0.0' }, { audiences: [] },
    { audiences: ['operator'] }, { audiences: ['customer', 'customer'] }, { apiVersion: 'zon.app/v2' },
    { title: 'newline\nbreak' }, { title: 'control\u0085character' }, { runAsUser: 0 }, { upstream: 'http://127.0.0.1:1/' }]) {
    assert.throws(() => validateManifest({ ...manifest, ...patch }));
  }
  assert.doesNotThrow(() => validateManifest({ ...manifest, title: '🌿'.repeat(60) }));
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
  assert.throws(() => validateAppContract(manifest, { ...spec, paths: { [api + '//list']: spec.paths[api] } }), /canonical/);
  assert.throws(() => validateAppContract(manifest, { ...spec, paths: { [api]: { description: 'No operation' } } }), /callable operation/);
  const twoAudiences = { ...manifest, audiences: ['customer', 'provider'] };
  assert.throws(() => validateAppContract(twoAudiences, spec), /missing operations for provider/);
  validateAppContract(twoAudiences, {
    ...spec,
    components: { securitySchemes: { ...spec.components.securitySchemes, provider: { type: 'apiKey', in: 'cookie', name: '__Host-provider_session' } } },
    paths: {
      ...spec.paths,
      [entryPoints(twoAudiences)[1].api]: { summary: 'Provider index', get: { operationId: 'providerIndex', security: [{ provider: [] }] } }
    }
  });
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
  const otherAccount = await session('customer-other-account');
  const provider = await session('provider');
  assert.equal((await fetch(path, { headers: { cookie: provider } })).status, 403);
  assert.equal((await fetch(path, { method: 'POST', headers: { cookie: customer, origin: 'http://elsewhere.invalid' } })).status, 403);
  assert.equal((await fetch(path, { method: 'OPTIONS', headers: { cookie: customer, origin } })).status, 403);
  assert.equal((await fetch(`${path}%2flist`, { headers: { cookie: customer } })).status, 400);
  assert.equal((await fetch(`${path}//list`, { headers: { cookie: customer } })).status, 400);
  const response = await fetch(path, { headers: { cookie: customer, 'x-appliance-operator-account-id': 'forged', authorization: 'Bearer forged' } });
  const headers = await response.json();
  assert.equal(headers['x-appliance-operator-account-id'], 'fixture-a');
  assert.equal(headers['x-appliance-auth-audience'], 'customer');
  assert.equal(headers.authorization, undefined);
  assert.equal(headers.cookie, undefined);
  assert.equal(response.headers.get('set-cookie'), null);
  const otherResponse = await fetch(path, { headers: { cookie: otherAccount } });
  assert.equal((await otherResponse.json())['x-appliance-operator-account-id'], 'fixture-b');
  assert.deepEqual(await (await fetch(`${origin}/api/app/v1/auth/session`, { headers: { cookie: customer } })).json(), { authenticated: true });
});
