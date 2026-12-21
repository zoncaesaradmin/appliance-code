import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import assert from 'node:assert/strict';
import { test } from 'node:test';

const asset = (name) => readFileSync(new URL(`../services/controlplane-ui/public/${name}`, import.meta.url), 'utf8');

test('dynamic host policy bypasses PWA caching and prior shell caches retire', async () => {
  const handlers = new Map();
  const deleted = [];
  let networkFetches = 0;
  let networkAvailable = true;
  let precached;
  const scope = {
    location: { origin: 'https://partners.example.test' }, clients: { claim() {} }, skipWaiting() {},
    addEventListener: (name, handler) => handlers.set(name, handler)
  };
  runInNewContext(asset('sw.js'), {
    self: scope,
    URL,
    Request: class extends Request {
      constructor(path, options) { super(new URL(path, scope.location.origin), options); }
    },
    navigator: { onLine: false },
    caches: {
      open: async () => ({
        addAll: async (requests) => { precached = requests; },
        match: async (url) => url === '/offline.html' ? 'offline page' : undefined
      }),
      keys: async () => ['zonity-shell-v29', 'zonity-shell-v30', 'other-cache'],
      delete: async (key) => deleted.push(key)
    },
    fetch: async () => {
      networkFetches += 1;
      if (!networkAvailable) throw new Error('unavailable');
      return 'sign-in page';
    }
  });
  let completion;
  const waitUntil = (promise) => { completion = promise; };
  handlers.get('install')({ waitUntil }); await completion;
  assert.deepEqual(Array.from(precached, request => new URL(request.url).pathname), ['/offline.html', '/offline.css', '/offline.js']);
  assert(precached.every(request => request.cache === 'reload'));
  for (const [path, mode] of [['/host-metadata.js', 'no-cors'], ['/app/mini-apps/pilot/', 'navigate'],
    ['/provider/mini-apps/pilot/main.js', 'no-cors'], ['/api/customer/v1/applications/pilot/notes', 'cors']]) {
    handlers.get('fetch')({ request: { method: 'GET', url: `https://partners.example.test${path}`, mode }, respondWith() {
      assert.fail(`the shell worker must leave ${path} to the browser`);
    } });
  }
  handlers.get('activate')({ waitUntil }); await completion;
  assert.deepEqual(deleted, ['zonity-shell-v29', 'zonity-shell-v30']);
  assert.equal(networkFetches, 0);
  const navigate = (path) => {
    let response;
    handlers.get('fetch')({ request: { method: 'GET', mode: 'navigate', url: `https://partners.example.test${path}` }, respondWith(promise) { response = promise; } });
    return response;
  };
  const loginPaths = ['/app/login', '/provider/login', '/operator/login', '/geo/login'];
  for (const path of loginPaths) {
    assert.equal(await navigate(path), 'sign-in page');
  }
  networkAvailable = false;
  for (const path of loginPaths) {
    assert.equal(await navigate(path), 'offline page');
  }
  assert.equal(networkFetches, loginPaths.length * 2);
});

test('explicit runtime PWA identity wins; only unconfigured development uses prefix fallback', () => {
  for (const [hostname, hosts, title] of [
    ['partners.example.test', { provider: 'partners.example.test', operator: 'desk.example.test' }, 'Zonited Provider'],
    ['provider.example.test', { provider: '', operator: '', customer: 'provider.example.test' }, 'Customer'],
    ['provider.example.test', undefined, 'Zonited Provider']
  ]) {
    const document = { title: 'Customer', querySelector: () => null };
    runInNewContext(asset('host-metadata.js'), { window: { location: { hostname }, ZON_WORKSPACE_HOSTS: hosts }, document });
    assert.equal(document.title, title);
  }
});

test('explicit audience paths keep their own metadata across hosts and LAN access', () => {
  for (const [hostname, pathname, title] of [
    ['provider.example.test', '/app/login', 'Customer'],
    ['operator.example.test', '/provider/login', 'Zonited Provider'],
    ['provider.example.test', '/operator/login', 'Zonited Operator'],
    ['192.0.2.10', '/provider/login', 'Zonited Provider'],
    ['provider.example.test', '/console/login', 'Zonited Provider']
  ]) {
    const document = { title: 'Customer', querySelector: () => null };
    runInNewContext(asset('host-metadata.js'), { window: { location: { hostname, pathname } }, document });
    assert.equal(document.title, title);
  }
});

test('host aliases are narrow and explicit console paths retain their metadata', () => {
  for (const [hostname, hosts, title] of [
    ['provider.example.test', undefined, 'Zonited Provider'],
    ['operator.example.test', undefined, 'Zonited Operator'],
    ['partners.example.test', { provider: 'partners.example.test' }, 'Zonited Provider'],
    ['desk.example.test', { operator: 'desk.example.test' }, 'Zonited Operator']
  ]) {
    for (const pathname of ['/', '/console', '/console/', '/console/login', '/console/login/', '/home', '/home/', '/login']) {
      const document = { title: 'Console', querySelector: () => null };
      runInNewContext(asset('host-metadata.js'), { window: { location: { hostname, pathname }, ZON_WORKSPACE_HOSTS: hosts }, document });
      assert.equal(document.title, title, `${hostname}${pathname}`);
    }
    for (const pathname of ['/console/admin/system-status', '/console/manage/files', '/console/account/password', '/home/details', '/admin/system-status']) {
      const attributes = new Map();
      const document = { title: 'Console', querySelector: (selector) => ({ setAttribute: (name, value) => attributes.set(`${selector}:${name}`, value) }) };
      runInNewContext(asset('host-metadata.js'), { window: { location: { hostname, pathname }, ZON_WORKSPACE_HOSTS: hosts }, document });
      assert.equal(document.title, 'Console', `${hostname}${pathname}`);
      assert.equal(attributes.size, 0, `${hostname}${pathname} must keep title, theme, manifest and icons`);
    }
  }
});
