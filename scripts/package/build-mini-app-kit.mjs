import { cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { compose, json, publicSpec, root } from '../api-contract/lib.mjs';

const outDir = resolve(process.argv[2] || `${root}/.run/mini-app-kit`);
const version = 'zon-app-kit-v1';
const work = mkdtempSync(join(tmpdir(), 'zon-app-kit-'));
try {
  const kit = join(work, version);
  cpSync(join(root, 'mini-apps/kit'), kit, { recursive: true });
  const source = compose();
  const names = ['/api/app/v1/auth/session', '/api/provider/v1/auth/session'];
  const paths = Object.fromEntries(names.map(name => {
    if (!source.paths[name]?.get) throw new Error(`mini-app platform contract missing ${name} GET`);
    return [name, { get: source.paths[name].get }];
  }));
  const contract = publicSpec({ ...source, paths });
  writeFileSync(join(kit, 'platform.openapi.json'), json(contract));
  mkdirSync(outDir, { recursive: true });
  const archive = join(outDir, `${version}.tar.gz`);
  execFileSync('tar', ['-czf', archive, '-C', work, version]);
  console.log(archive);
} finally {
  rmSync(work, { recursive: true });
}
