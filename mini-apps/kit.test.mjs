import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { once } from 'node:events';
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';
import { applicationDefinition, entryPoints, fixtureGateway, validateAppContract, validateManifest } from './kit/kit.mjs';

const source = JSON.parse(readFileSync(new URL('kit/starter/openapi.json', import.meta.url), 'utf8'));
const manifest = {
  apiVersion: 'zon.app/v1', id: 'example-mini-app', title: 'Example mini-app', version: '0.1.0',
  audiences: ['customer'], runAsUser: 12001, storage: 'stateless', replicaSafe: true,
};

test('the published kit validates and builds its starter offline outside the product workspace', t => {
  const work = mkdtempSync(join(tmpdir(), 'zon-kit-clean-room-'));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const root = fileURLToPath(new URL('..', import.meta.url));
  const checkout = join(work, 'source');
  for (const path of ['docs/openapi/source', 'mini-apps/kit', 'scripts/api-contract/spec.mjs', 'scripts/package/zonapp-kit/build.mjs']) {
    const destination = join(checkout, path);
    mkdirSync(dirname(destination), { recursive: true });
    cpSync(join(root, path), destination, { recursive: true });
  }
  const git = args => execFileSync('git', args, { cwd: checkout, encoding: 'utf8' }).trim();
  git(['init', '-q']);
  git(['add', 'docs/openapi/source', 'mini-apps/kit']);
  git(['-c', 'user.name=Kit Test', '-c', 'user.email=kit-test@example.invalid', '-c', 'commit.gpgsign=false',
       '-c', 'core.hooksPath=/dev/null', 'commit', '-qm', 'Record kit source']);
  const commit = git(['rev-parse', 'HEAD']);
  writeFileSync(join(checkout, 'mini-apps/kit/VERSION'), '999.0.0\n');
  const tools = 'scripts/package/zonapp-kit';
  symlinkSync(join(root, tools, 'node_modules'), join(checkout, tools, 'node_modules'));
  const builder = join(checkout, tools, 'build.mjs');
  assert.throws(() => execFileSync(process.execPath, [builder, work, '', '0'.repeat(40)], { stdio: 'pipe' }),
                /kit source commit must match appliance-code HEAD/);
  execFileSync(process.execPath, [builder, work], { cwd: work });
  execFileSync('tar', ['-xzf', 'zonapp-kit-v1.tar.gz'], { cwd: work });
  const kit = join(work, 'zonapp-kit-v1');
  assert.equal(readFileSync(join(kit, 'VERSION'), 'utf8'), readFileSync(new URL('kit/VERSION', import.meta.url), 'utf8'));
  assert.equal(readFileSync(join(kit, 'SOURCE_COMMIT'), 'utf8').trim(), commit);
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
  assert.match(execFileSync(process.execPath, ['workspace.mjs', '--help'], { cwd: kit, encoding: 'utf8' }), /--simulator IMAGE/);
  const operations = Object.values(platform.paths).flatMap(item => Object.values(item).filter(operation => operation.operationId));
  assert.deepEqual(operations.map(operation => operation.operationId).sort(),
    [
      'getCustomerSession', 'getProviderSession',
      'createCustomerOTPChallenge', 'verifyCustomerOTP', 'logoutCustomer',
      'createProviderOTPChallenge', 'verifyProviderOTP', 'logoutProvider',
      'listCustomerMemberships', 'listOfficeZonities', 'getProviderContext',
      'listProviderOperatorOfferings', 'listProviderOrderStatistics', 'listProviderWork',
      'getProviderWaterDeliveryDay', 'changeProviderWaterDayWindow',
      'listCustomerAdvertisements', 'listCustomerMenus', 'readOfferingCart', 'changeOfferingCart',
      'listCustomerPurchases', 'checkoutOfferingCart', 'cancelCustomerChangedWaterOrder',
    ].sort());
  assert.ok(operations.every(operation => operation['x-zon'].visibility === 'public'));
  assert.ok(Object.keys(platform.paths).every(path => !path.startsWith('/internal/')));

  const app = join(work, 'example-mini-app');
  cpSync(join(kit, 'starter'), app, { recursive: true });
  const env = { ...process.env, KIT: kit, GOPROXY: 'off', GOSUMDB: 'off', GOWORK: 'off', GOTOOLCHAIN: 'local', CGO_ENABLED: '0' };
  delete env.ZON_WS;
  execFileSync('go', ['test', './...'], { cwd: join(kit, 'go'), env });
  execFileSync('make', ['test'], { cwd: app, env });

  symlinkSync(kit, join(work, 'zonapp-kit'));
  const build = join(kit, 'build-app.sh');
  const workspaceEnv = { ...env, KIT: '', ZON_WS: work };
  const options = { cwd: work, env: workspaceEnv, stdio: 'pipe' };
  execFileSync('bash', [build, 'test'], { ...options, cwd: app });
  const explicitKitEnv = { ...env, KIT: join(work, 'missing-kit') };
  execFileSync('bash', [build, 'test', '--kit-dir', kit], { ...options, cwd: app, env: explicitKitEnv });
  assert.throws(() => execFileSync('bash', [build, 'test'], options), /run from the app root/);
  assert.throws(() => execFileSync('bash', [build, 'test', '--app', 'example-mini-app'], options),
                /unknown argument --app/);
  assert.throws(() => execFileSync('bash', [build, 'test', '--kit-version', '1.0.7'], options),
                /unknown argument --kit-version/);

  const mockBin = join(work, 'bin');
  const buildArgs = join(work, 'podman-args');
  mkdirSync(mockBin);
  writeFileSync(join(mockBin, 'podman'), '#!/bin/sh\nprintf "%s\\n" "$@" > "$KIT_TEST_BUILD_ARGS"\nexit 41\n', { mode: 0o755 });
  assert.throws(() => execFileSync('bash', [build, 'package', '--target', 'amd64'], {
    ...options, cwd: app,
    env: { ...workspaceEnv, PATH: `${mockBin}:${env.PATH}`, KIT_TEST_BUILD_ARGS: buildArgs },
  }), { status: 41 });
  assert.ok(readFileSync(buildArgs, 'utf8').split('\n').includes(`miniapp.kit.source-commit=${commit}`));
});

test('combined source derives only title and version from OpenAPI info', () => {
  const { 'x-application': metadata, ...contract } = source;
  assert.deepEqual(applicationDefinition(source), { manifest, contract });
  assert.throws(() => applicationDefinition({ ...source, 'x-application': { ...metadata, version: '9.0.0' } }), /OpenAPI info/);
  assert.throws(() => applicationDefinition({ ...source, 'x-application': { ...metadata, runAsUser: 0 } }), /runAsUser/);
});

test('manifest constrains route owners, version, audiences and workload identity', () => {
  assert.deepEqual(entryPoints(validateManifest(manifest)), [{
    audience: 'customer', ui: '/app/mini-apps/example-mini-app/', api: '/api/customer/v1/applications/example-mini-app/'
  }]);
  for (const patch of [{ id: '../console' }, { version: '01.0.0' }, { audiences: [] },
    { audiences: ['operator'] }, { audiences: ['customer', 'customer'] }, { apiVersion: 'zon.app/v2' },
    { title: 'newline\nbreak' }, { title: 'control\u0085character' }, { runAsUser: 0 }, { upstream: 'http://127.0.0.1:1/' }]) {
    assert.throws(() => validateManifest({ ...manifest, ...patch }));
  }
  assert.doesNotThrow(() => validateManifest({ ...manifest, title: '🌿'.repeat(60) }));
});

test('storage metadata is required and replica-safe', () => {
  assert.deepEqual(validateManifest(manifest), manifest);
  for (const storage of ['stateless', 'postgres']) {
    assert.deepEqual(validateManifest({ ...manifest, storage, replicaSafe: true }), { ...manifest, storage, replicaSafe: true });
  }
  for (const options of [{ replicaSafe: false }, { storage: 'local' }, { storage: 'unknown' }, { storage: undefined }, { replicaSafe: undefined }, { storage: 'stateless', replicaSafe: 'true' }]) {
    assert.throws(() => validateManifest({ ...manifest, ...options }));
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

test('preview starts a starter app on available ports and stops both processes', { timeout: 30000 }, async t => {
  const kit = fileURLToPath(new URL('kit/', import.meta.url));
  const work = mkdtempSync(join(tmpdir(), 'zon-kit-preview-'));
  cpSync(join(kit, 'starter'), work, { recursive: true });
  const cases = [{ id: 'ready', label: 'Ready' }, { id: 'empty', label: 'Empty' }];
  writeFileSync(join(work, 'fixture-cases.json'), JSON.stringify(cases));
  const child = spawn('make', ['preview'], {
    cwd: work, detached: true, stdio: ['ignore', 'pipe', 'inherit'],
    env: { ...process.env, KIT: kit, GOPROXY: 'off', GOTOOLCHAIN: 'local', ZONAPP_PREVIEW_PORT: '0' }
  });
  const exited = once(child, 'exit');
  t.after(async () => {
    if (child.exitCode === null && child.signalCode === null) process.kill(-child.pid, 'SIGINT');
    await exited;
    rmSync(work, { recursive: true, force: true });
  });
  let origin;
  for await (const line of createInterface({ input: child.stdout, signal: t.signal })) {
    const match = /^Preview ready at (http:\/\/127\.0\.0\.1:\d+)$/.exec(line);
    if (match) {
      origin = match[1];
      break;
    }
  }
  assert.ok(origin, 'preview prints an available loopback URL');
  for (const scope of ['app', 'provider']) {
    const session = await fetch(`${origin}/api/${scope}/v1/auth/session`);
    assert.equal(session.headers.get('x-zonapp-fixture'), '1');
    assert.equal(session.headers.get('x-zonapp-fixture-case'), 'ready');
    assert.deepEqual(await session.json(), { authenticated: false });
  }
  const casesURL = `${origin}/_zon/fixture-cases`;
  const caseState = await fetch(casesURL);
  assert.deepEqual(await caseState.json(), { cases, selected: 'ready' });
  const selectCase = (id, requestOrigin = origin) => fetch(`${casesURL}/${id}`, { method: 'POST', headers: { origin: requestOrigin } });
  assert.equal((await selectCase('empty', 'http://elsewhere.invalid')).status, 403);
  assert.equal((await selectCase('unknown')).status, 404);
  const update = await selectCase('empty');
  assert.equal(update.status, 204);
  const cookie = update.headers.get('set-cookie').split(';')[0];
  const providerSession = await fetch(`${origin}/api/provider/v1/auth/session`, { headers: { cookie } });
  assert.equal(providerSession.headers.get('x-zonapp-fixture-case'), 'empty');
  assert.equal((await (await fetch(casesURL, { headers: { cookie } })).json()).selected, 'empty');
  assert.equal((await fetch(`${origin}/_zon/fixture-picker.mjs`)).headers.get('content-type'), 'text/javascript');
  const uiURL = origin + entryPoints(manifest)[0].ui;
  const ui = await fetch(uiURL);
  assert.match(await ui.text(), /class="zon-workspace-tile__label">My note</);
  const dashboard = await fetch(`${uiURL}workspace-header/dashboard.svg`);
  assert.equal(dashboard.status, 200);
  assert.equal(dashboard.headers.get('content-type'), 'image/svg+xml');
  process.kill(-child.pid, 'SIGINT');
  await exited;
  await assert.rejects(fetch(origin + entryPoints(manifest)[0].ui));
});
