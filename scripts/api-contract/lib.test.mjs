import test from 'node:test';
import assert from 'node:assert/strict';
import { checkCompatibility, checkRoutes, compose, dereference, exchangeValidator, inventory, publicSpec, privateSpec, validateSpec } from './lib.mjs';

function fixture() {
  return {
    openapi: '3.1.0', info: { title: 'Test API', version: '1.0.0' }, security: [{ session: [] }],
    components: { securitySchemes: { session: { type: 'http', scheme: 'bearer' }, private: { type: 'apiKey', in: 'header', name: 'X-Key' } },
      schemas: { Item: { type: 'object', required: ['id', 'enabled'], properties: { id: { type: 'string' }, enabled: { type: 'boolean' } } },
        Private: { type: 'object', properties: { secretPolicy: { type: 'string' } } } } },
    paths: {
      '/api/items/{id}': { get: { operationId: 'getItem', 'x-zon': { owner: 'test', visibility: 'public', audiences: ['operator'], permissions: [] },
        parameters: [{ in: 'path', name: 'id', required: true, schema: { type: 'string', pattern: '^[a-z]+$' } }],
        responses: { 200: { description: 'Item', content: { 'application/json': { schema: { $ref: '#/components/schemas/Item' } } } },
          403: { description: 'Denied', content: { 'application/problem+json': { schema: { type: 'object', required: ['code'], properties: { code: { type: 'string' } } } } } } } } },
      '/internal/private': { post: { operationId: 'private', 'x-zon': { owner: 'test', visibility: 'private', audiences: ['service'], permissions: [] }, security: [{ private: [] }], responses: { 204: { description: 'Allowed' } } } }
    }
  };
}

test('reviewer responses distinguish validated human identifiers and the exact automatic-policy actor', () => {
  const actual = compose().components.schemas.OfferingAccessRequest.properties;
  for (const [name, valid] of [['reviewed_by', ['1'.repeat(32), '11111111-1111-1111-1111-111111111111', 'system:approval-policy']], ['requested_by', ['1'.repeat(32)]]]) {
    const spec = fixture();
    spec.components.schemas.Item = actual[name];
    const check = exchangeValidator(spec);
    const response = { method: 'GET', path: '/api/items/example', status: 200, responseHeaders: { 'content-type': 'application/json' } };
    for (const value of valid) check({ ...response, responseBody: JSON.stringify(value) });
    for (const value of ['', 'unvalidated-user', 'system:other-policy', ...(name === 'requested_by' ? ['system:approval-policy'] : [])]) assert.throws(() => check({ ...response, responseBody: JSON.stringify(value) }));
  }
});

test('valid specification and complete policy inventory', async () => {
  const spec = fixture();
  await validateSpec(spec);
  assert.equal(inventory(spec).length, 2);
  delete spec.paths['/api/items/{id}'].get['x-zon'];
  assert.throws(() => inventory(spec), /policy missing/);
});

test('no network or unresolved reference can satisfy validation', async () => {
  const spec = fixture();
  assert.throws(() => dereference(spec, { $ref: 'https://example.invalid/schema' }), /external reference forbidden/);
  assert.throws(() => dereference(spec, { $ref: '#/components/schemas/Missing' }), /unresolved reference/);
});

test('baseline rejects changes but permits additive operations and prose edits', () => {
  const original = fixture();
  const baseline = { schemaVersion: 1, operations: inventory(original) };
  const next = fixture();
  next.paths['/api/items/{id}'].get.description = 'New wording';
  next.paths['/api/items'] = { get: { ...next.paths['/api/items/{id}'].get, operationId: 'listItems', parameters: [] } };
  checkCompatibility(baseline, inventory(next));
  next.components.schemas.Item.properties.enabled.type = 'string';
  assert.throws(() => checkCompatibility(baseline, inventory(next)), /baseline changed/);
  delete next.paths['/api/items/{id}'];
  assert.throws(() => checkCompatibility(baseline, inventory(next)), /baseline changed/);
  assert.throws(() => checkCompatibility({}, inventory(original)), /baseline/);
});

test('public bundle excludes private operations and unreferenced private definitions', () => {
  const output = publicSpec(fixture());
  assert.deepEqual(Object.keys(output.paths), ['/api/items/{id}']);
  assert.deepEqual(Object.keys(output.components.schemas), ['Item']);
  assert.deepEqual(Object.keys(output.components.securitySchemes), ['session']);
});

test('real exchanges reject response drift, wrong operation and unexpected status', () => {
  const check = exchangeValidator(fixture());
  const exchange = { method: 'GET', path: '/api/items/abc', status: 200, responseHeaders: { 'Content-Type': 'application/json; charset=utf-8' }, responseBody: { id: 'abc', enabled: true } };
  assert.equal(check(exchange), 'getItem');
  assert.throws(() => check({ ...exchange, responseBody: { id: 'abc' } }), /required property/);
  assert.throws(() => check({ ...exchange, responseBody: { id: 'abc', enabled: 'yes' } }), /boolean/);
  assert.throws(() => check({ ...exchange, status: 201 }), /undocumented HTTP/);
  assert.throws(() => check({ ...exchange, responseHeaders: { 'content-type': 'text/plain' } }), /media type/);
  assert.throws(() => check({ ...exchange, path: '/api/deleted/abc' }), /undocumented operation/);
  assert.throws(() => check({ ...exchange, operationId: 'private' }), /wrong operationId/);
  assert.throws(() => check({ ...exchange, path: '/api/items/123' }), /pattern/);
  assert.equal(check({ ...exchange, path: '/api/items/123', status: 403, responseHeaders: { 'content-type': 'application/problem+json' }, responseBody: { code: 'forbidden' } }), 'getItem');
});

test('private upstream paths use the same public exchange validation', () => {
  const spec = fixture();
  spec.paths['/api/items/{id}'].get['x-zon'].upstreamPath = '/internal/items/{id}';
  const check = exchangeValidator(spec);
  const exchange = { method: 'GET', status: 200, responseHeaders: { 'Content-Type': 'application/json' },
    responseBody: { id: 'abc', enabled: true } };
  assert.equal(check({ ...exchange, path: '/api/items/abc' }), 'getItem');
  assert.equal(check({ ...exchange, path: '/internal/items/abc' }), 'getItem');
  assert.throws(() => check({ ...exchange, path: '/internal/items/123' }), /pattern/);
});

test('binary request exchanges validate media and body presence without parsing recorded bytes as JSON', () => {
  const spec = fixture();
  const item = spec.paths['/api/items/{id}'];
  item.put = { ...item.get, operationId: 'replaceImage', requestBody: {
    required: true, content: { 'image/jpeg': { schema: { type: 'string', format: 'binary' } } }
  } };
  const check = exchangeValidator(spec);
  const exchange = { method: 'PUT', path: '/api/items/abc', status: 200,
    requestHeaders: { 'content-type': 'image/jpeg' }, requestBody: '[non-JSON body omitted]',
    responseHeaders: { 'content-type': 'application/json' }, responseBody: { id: 'abc', enabled: true } };
  assert.equal(check(exchange), 'replaceImage');
  assert.throws(() => check({ ...exchange, requestBody: null }), /missing request body/);
  assert.throws(() => check({ ...exchange, requestHeaders: { 'content-type': 'text/plain' } }), /undocumented request media type/);
});

test('registered routes and proxy permission/upstream mappings cannot drift', () => {
  const spec = fixture();
  delete spec.paths['/internal/private'];
  checkRoutes(spec, 'pattern: "GET /api/items/{id}"', { modules: [] });
  assert.throws(() => checkRoutes(spec, '// pattern: "GET /api/items/{id}"', { modules: [] }), /lacks a registered implementation/);
  assert.throws(() => checkRoutes(spec, 'pattern: "POST /api/new"', { modules: [] }), /absent from OpenAPI/);
  const route = { method: 'GET', externalPath: '/api/items/{id}', upstreamPath: '/internal/items/{id}', permission: 'items.read' };
  const catalog = { modules: [{ name: 'provider-svc', routes: [route] }] };
  assert.throws(() => checkRoutes(spec, '', catalog), /registered upstream implementation/);
  const policy = spec.paths['/api/items/{id}'].get['x-zon'];
  policy.implementation = { file: 'services/test/handler.go', registration: 'GET /api/items/{id}' };
  const sources = { 'services/test/handler.go': 'mux.HandleFunc("GET /api/items/{id}", handler)' };
  assert.throws(() => checkRoutes(spec, '', catalog, sources), /permission drift/);
  spec.paths['/api/items/{id}'].get['x-zon'].permissions = ['items.read'];
  assert.throws(() => checkRoutes(spec, '', catalog, sources), /upstream path drift/);
  spec.paths['/api/items/{id}'].get['x-zon'].upstreamPath = '/internal/items/{id}';
  policy.implementation.registration = 'GET /internal/items/{id}';
  sources['services/test/handler.go'] = 'mux.HandleFunc("GET /internal/items/{id}", handler)';
  checkRoutes(spec, '', catalog, sources);
  sources['services/test/handler.go'] = 'register("GET /internal/items/{id}", handler)';
  checkRoutes(spec, '', catalog, sources);
  assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': '// register("GET /internal/items/{id}", handler)' }), /registered upstream implementation/);
  for (const example of ['register("GET /internal/items/{id}", handler)', 'mux.HandleFunc("GET /internal/items/{id}", handler)']) {
    assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': 'const example = `' + example + '`' }), /registered upstream implementation/);
  }
  assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': '// mux.HandleFunc("GET /internal/items/{id}", handler)' }), /registered upstream implementation/);
  assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': '/* mux.HandleFunc("GET /internal/items/{id}", handler) */' }), /registered upstream implementation/);
  assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': sources['services/test/handler.go'] + '\nmux.HandleFunc("POST /internal/new", handler)' }), /service route absent from OpenAPI/);
  assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': 'const unused = "GET /internal/items/{id}"' }), /registered upstream implementation/);
  policy.implementation.registration = 'GET /internal/items';
  assert.throws(() => checkRoutes(spec, '', catalog, { 'services/test/handler.go': 'mux.HandleFunc("GET /internal/items", handler)' }), /registered upstream implementation/);
  delete policy.implementation;
  assert.throws(() => checkRoutes(spec, '', { modules: [] }), /lacks a registered implementation/);
});

test('direct router registrations are executable while identical raw-string examples are not', () => {
  const spec = fixture();
  delete spec.paths['/internal/private'];
  const registration = 'pattern: "GET /api/items/{id}"';
  checkRoutes(spec, registration, { modules: [] });
  assert.throws(() => checkRoutes(spec, 'const example = `' + registration + '`', { modules: [] }), /lacks a registered implementation/);
});

test('JSON Schema reference siblings cannot erase target constraints', () => {
  const spec = fixture();
  spec.paths['/api/items/{id}'].get.responses[200].content['application/json'].schema = {
    $ref: '#/components/schemas/Item', properties: { enabled: { type: 'string' } }
  };
  const check = exchangeValidator(spec);
  assert.throws(() => check({ method: 'GET', path: '/api/items/a', status: 200,
    responseHeaders: { 'content-type': 'application/json' }, responseBody: { id: 'a', enabled: 'yes' } }), /boolean/);
});

test('compatibility includes properties named like annotations and credential definitions', () => {
  for (const name of ['description', 'summary', 'tags', 'examples']) {
    const spec = fixture();
    spec.components.schemas.Item.properties[name] = { type: 'string' };
    const baseline = { schemaVersion: 1, operations: inventory(spec) };
    spec.components.schemas.Item.properties[name].type = 'integer';
    assert.throws(() => checkCompatibility(baseline, inventory(spec)), /baseline changed/);
  }
  const spec = fixture();
  const baseline = { schemaVersion: 1, operations: inventory(spec) };
  spec.components.securitySchemes.private.name = 'X-New-Key';
  assert.throws(() => checkCompatibility(baseline, inventory(spec)), /baseline changed/);
  for (const keyword of ['const', 'enum', 'default']) {
    const literal = fixture();
    literal.components.schemas.Item[keyword] = keyword === 'enum' ? [{ description: 'a', nested: { tags: ['x'] } }] : { description: 'a', nested: { tags: ['x'] } };
    const before = { schemaVersion: 1, operations: inventory(literal) };
    const value = keyword === 'enum' ? literal.components.schemas.Item[keyword][0] : literal.components.schemas.Item[keyword];
    value.description = 'changed';
    assert.throws(() => checkCompatibility(before, inventory(literal)), /baseline changed/);
  }
});

test('invalid security references, invalid examples, and inconsistent exposure fail', async () => {
  const spec = fixture();
  spec.paths['/api/items/{id}'].get.security = [{ missing: [] }];
  await assert.rejects(validateSpec(spec), /undefined security scheme/);
  delete spec.paths['/api/items/{id}'].get.security;
  spec.paths['/api/items/{id}'].get.responses[200].content['application/json'].example = { id: 'a', enabled: 'yes' };
  await assert.rejects(validateSpec(spec), /boolean/);
  delete spec.paths['/api/items/{id}'].get.responses[200].content['application/json'].example;
  spec.paths['/api/items/{id}'].get['x-zon'].visibility = 'private';
  assert.deepEqual(Object.keys(publicSpec(spec).paths), []);
  await validateSpec(spec);
  assert.ok(privateSpec(spec).paths['/api/items/{id}']);
  spec.paths['/internal/private'].post['x-zon'].visibility = 'public';
  await assert.rejects(validateSpec(spec), /inconsistent.*exposure/);
});
