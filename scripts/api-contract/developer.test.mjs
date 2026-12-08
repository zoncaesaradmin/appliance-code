import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { compose, inventory, json, operations, publicSpec, root, validateSpec } from './lib.mjs';
import { clientCategories, developerContracts, developerOutputs, localDeveloperContract } from './developer.mjs';

function fixture() {
  const op = (id, audiences, visibility = 'public') => ({ operationId: id,
    'x-zon': { owner: 'test', audiences, visibility, permissions: [] },
    responses: { 200: { description: 'Result', content: { 'application/json': { schema: { $ref: '#/components/schemas/Result' } } } } } });
  return { openapi: '3.1.0', info: { title: 'Fixture', version: '1.0.0' }, security: [{ bearerAuth: [] }],
    components: {
      securitySchemes: { bearerAuth: { type: 'http', scheme: 'bearer' }, privateKey: { type: 'apiKey', in: 'header', name: 'X-Private' } },
      schemas: { Result: { type: 'object', properties: { child: { $ref: '#/components/schemas/Child' } } },
        Child: { type: 'object', properties: { next: { $ref: '#/components/schemas/Child' } } },
        Private: { type: 'string', const: 'private-only' } }
    }, paths: {
      '/api/app/v1/auth/otp/challenges': { post: { ...op('customerLogin', ['anonymous']), security: [] } },
      '/api/offering/v1/orders': { post: op('customerOrder', ['customer']) },
      '/api/provider/v1/auth/otp/challenges': { post: { ...op('providerLogin', ['anonymous']), security: [] } },
      '/api/provider/v1/provider/tools': { get: op('providerTools', ['provider']) },
      '/api/v1/operator/auth/login': { post: { ...op('operatorLogin', ['anonymous']), security: [] } },
      '/api/v1/operator/providers': { get: op('operatorProviders', ['operator']) },
      '/api/v1/operators': { post: op('consoleCreatesStaff', ['appliance']) },
      '/api/v1/geo/zones': { get: op('sharedGeo', ['console', 'operator']) },
      '/api/v1/auth/login': { post: { ...op('consoleLogin', ['anonymous']), security: [] } },
      '/api/v1/auth/session': { get: op('sharedSession', ['appliance']) },
      '/api/v1/capabilities': { get: { ...op('capabilities', ['anonymous']), security: [] } },
      '/api/v1/webui/bridge/consume': { post: { ...op('privateBridge', ['service'], 'private'), security: [{ privateKey: [] }],
        responses: { 200: { description: 'Private', content: { 'application/json': { schema: { $ref: '#/components/schemas/Private' } } } } } } }
    } };
}

test('client categories include their anonymous login and shared declared APIs', () => {
  const docs = developerContracts(fixture());
  const ids = (category) => operations(docs.get(`bundled/${category}.openapi.json`)).map((op) => op.id);
  assert.deepEqual(ids('customer'), ['customerLogin', 'customerOrder', 'capabilities']);
  assert.deepEqual(ids('provider'), ['providerLogin', 'providerTools', 'capabilities']);
  assert.deepEqual(ids('operator'), ['operatorLogin', 'operatorProviders', 'sharedGeo', 'sharedSession', 'capabilities']);
  assert.deepEqual(ids('console'), ['consoleCreatesStaff', 'sharedGeo', 'consoleLogin', 'sharedSession', 'capabilities']);
  assert.equal(ids('platform').length, 11);
  assert.throws(() => clientCategories('/api/unknown', { operationId: 'newAPI', 'x-zon': { audiences: ['anonymous'] } }), /needs a client category/);
});

test('one common definition file serves modular and equivalent standalone contracts offline', async () => {
  const spec = fixture(), before = json(spec), documents = developerContracts(spec);
  const common = documents.get('common.openapi.json');
  assert.ok(common.components.schemas.Child);
  assert.equal(common.components.schemas.Private, undefined);
  assert.equal(common.components.securitySchemes.privateKey, undefined);
  await validateSpec(common);
  for (const category of ['customer', 'provider', 'operator', 'console', 'platform']) {
    const modular = documents.get(`${category}.openapi.json`);
    assert.deepEqual(Object.keys(modular.components), ['securitySchemes']);
    assert.equal(modular.components.securitySchemes.bearerAuth.$ref, './common.openapi.json#/components/securitySchemes/bearerAuth');
    const resolved = localDeveloperContract(modular, common);
    const bundled = documents.get(`bundled/${category}.openapi.json`);
    await validateSpec(resolved);
    await validateSpec(bundled);
    assert.deepEqual(inventory(resolved), inventory(bundled));
    assert.ok(!operations(bundled).some((op) => op.id === 'privateBridge'));
  }
  assert.equal(json(spec), before);
  assert.deepEqual(await developerOutputs(spec), await developerOutputs(spec));
});

test('common schema edits propagate and broken or unexpected file dependencies fail', async () => {
  const before = developerContracts(fixture());
  const changed = fixture();
  changed.components.schemas.Child.properties.value = { type: 'boolean' };
  const after = developerContracts(changed);
  for (const category of ['customer', 'provider', 'operator', 'console', 'platform']) {
    assert.notDeepEqual(inventory(before.get(`bundled/${category}.openapi.json`)), inventory(after.get(`bundled/${category}.openapi.json`)));
  }
  const modular = after.get('provider.openapi.json');
  modular.components.securitySchemes.bearerAuth.$ref = 'https://example.invalid/credentials.json';
  assert.throws(() => localDeveloperContract(modular, after.get('common.openapi.json')), /unexpected.*reference/);
  const broken = before.get('common.openapi.json');
  delete broken.components.schemas.Child;
  await assert.rejects(validateSpec(localDeveloperContract(before.get('provider.openapi.json'), broken)), /unresolved reference/);
});

test('every public production operation is exported and no private operation is distributed', async () => {
  const source = compose(), expected = inventory(publicSpec(source));
  const documents = developerContracts(source);
  const operatorIDs = operations(documents.get('bundled/operator.openapi.json')).map((entry) => entry.id);
  for (const id of ['operatorLogin', 'getSession', 'refreshSession', 'logout', 'changePassword', 'listCapabilities']) assert.ok(operatorIDs.includes(id), id);
  assert.deepEqual(inventory(documents.get('bundled/platform.openapi.json')), expected);
  const union = new Set();
  for (const category of ['customer', 'provider', 'operator', 'console']) {
    const document = documents.get(`bundled/${category}.openapi.json`);
    for (const { id, operation } of operations(document)) {
      assert.equal(operation['x-zon'].visibility, 'public');
      union.add(id);
    }
  }
  assert.deepEqual([...union].sort(), expected.map((entry) => entry.operationId).sort());
  const outputs = await developerOutputs(source);
  assert.equal(outputs.size, 12);
});

test('the locked TypeScript generator consumes every modular category and common file', () => {
  const dir = mkdtempSync(join(tmpdir(), 'zon-developer-contract-'));
  try {
    for (const category of ['customer', 'provider', 'operator', 'console', 'platform']) {
      const input = `${root}/services/controlplane-ui/public/api-contracts/v1/${category}.openapi.json`;
      const output = join(dir, `${category}.ts`);
      execFileSync(`${root}/services/controlplane-ui/node_modules/.bin/openapi-typescript`, [input, '-o', output],
        { cwd: root, stdio: 'pipe', timeout: 30_000 });
      const types = readFileSync(output, 'utf8');
      for (const { id } of operations(JSON.parse(readFileSync(input, 'utf8')))) assert.ok(types.includes(`${id}:`), id);
      assert.ok(!types.includes('/internal/v1/'));
    }
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test('the development API proxy leaves public contract files with the UI host', async () => {
  const { createViteConfig } = await import('../../services/controlplane-ui/scripts/vite-common.mjs');
  const saved = { target: process.env.VITE_CONTROL_PLANE_PROXY_TARGET, mode: process.env.VITE_CONTROL_PLANE_MODE };
  try {
    process.env.VITE_CONTROL_PLANE_PROXY_TARGET = 'http://127.0.0.1:1';
    process.env.VITE_CONTROL_PLANE_MODE = 'local';
    const { proxy } = createViteConfig('production').server;
    const proxied = (path) => Object.keys(proxy).some((key) => key.startsWith('^') ? new RegExp(key).test(path) : path.startsWith(key));
    for (const path of ['/api', '/api?query=1', '/api/v1/auth/session', '/api/provider/v1/provider/me', '/api/offering/v1/offerings', '/api/app/v1/auth/session', '/health/ready', '/version']) {
      assert.equal(proxied(path), true, path);
    }
    for (const path of ['/api-contract-v1.json', '/api-contracts/v1/common.openapi.json', '/api-contracts/v1/bundled/provider.openapi.json', '/api-docs/logo.png']) {
      assert.equal(proxied(path), false, path);
    }
  } finally {
    for (const [key, value] of [['VITE_CONTROL_PLANE_PROXY_TARGET', saved.target], ['VITE_CONTROL_PLANE_MODE', saved.mode]]) {
      if (value === undefined) delete process.env[key]; else process.env[key] = value;
    }
  }
});
