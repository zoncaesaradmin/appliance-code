import { mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import yaml from 'js-yaml';
import { compose, json, publicSpec, root } from '../../api-contract/spec.mjs';

const outDir = resolve(process.argv[2] || `${root}/.run/mini-app-kit`);
const kitName = 'zonapp-kit-v1';
const kitSource = 'mini-apps/kit';
const openAPISource = 'docs/openapi/source';
const sourceCommit = execFileSync('git', ['rev-parse', '--verify', 'HEAD'], { cwd: root, encoding: 'utf8' }).trim();
if (!/^[0-9a-f]{40}$/.test(sourceCommit) || (process.argv[4] && process.argv[4] !== sourceCommit)) {
  throw new Error('kit source commit must match appliance-code HEAD');
}
const work = mkdtempSync(join(tmpdir(), 'zonapp-kit-'));
try {
  const snapshot = join(work, 'source.tar');
  execFileSync('git', ['archive', '--format=tar', `--output=${snapshot}`, sourceCommit, kitSource, openAPISource], { cwd: root });
  execFileSync('tar', ['-xf', snapshot, '-C', work]);
  const kit = join(work, kitName);
  renameSync(join(work, kitSource), kit);
  const version = process.argv[3] || readFileSync(join(kit, 'VERSION'), 'utf8').trim();
  if (!/^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$/.test(version)) throw new Error('invalid kit release version');
  writeFileSync(join(kit, 'VERSION'), `${version}\n`);
  writeFileSync(join(kit, 'SOURCE_COMMIT'), `${sourceCommit}\n`);
  const source = compose(path => yaml.load(readFileSync(path, 'utf8'), { json: false }), join(work, openAPISource));
  const surface = {
    '/api/app/v1/auth/otp/challenges': ['post'],
    '/api/app/v1/auth/otp/verify': ['post'],
    '/api/app/v1/auth/session': ['get'],
    '/api/app/v1/auth/logout': ['post'],
    '/api/app/v1/onboarding/memberships': ['get'],
    '/api/provider/v1/auth/otp/challenges': ['post'],
    '/api/provider/v1/auth/otp/verify': ['post'],
    '/api/provider/v1/auth/session': ['get'],
    '/api/provider/v1/auth/logout': ['post'],
    '/api/provider/v1/office': ['get'],
    '/api/provider/v1/provider/me': ['get'],
    '/api/provider/v1/offering/operator-offerings': ['get'],
    '/api/provider/v1/offering/order-statistics': ['get'],
    '/api/provider/v1/offering/work': ['get'],
    '/api/provider/v1/offering/water-delivery-day': ['get', 'patch'],
    '/api/offering/v1/advertisements': ['get'],
    '/api/offering/v1/menus': ['get'],
    '/api/offering/v1/cart': ['get', 'put'],
    '/api/offering/v1/purchases': ['get', 'post'],
    '/api/offering/v1/orders/{orderID}': ['patch'],
  };
  const paths = Object.fromEntries(Object.entries(surface).map(([path, methods]) => {
    const item = source.paths[path];
    const selected = methods.map(method => {
      if (item?.[method]?.['x-zon']?.visibility !== 'public') {
        throw new Error(`mini-app platform contract missing public ${method.toUpperCase()} ${path}`);
      }
      return [method, item[method]];
    });
    if (item.parameters) selected.push(['parameters', item.parameters]);
    return [path, Object.fromEntries(selected)];
  }));
  const contract = publicSpec({ ...source, paths });
  writeFileSync(join(kit, 'platform.openapi.json'), json(contract));
  mkdirSync(outDir, { recursive: true });
  const archive = join(outDir, `${kitName}.tar.gz`);
  execFileSync('tar', ['-czf', archive, '-C', work, kitName]);
  console.log(archive);
} finally {
  rmSync(work, { recursive: true });
}
