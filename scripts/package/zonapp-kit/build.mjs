import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { execFileSync } from 'node:child_process';
import { join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import yaml from 'js-yaml';
import { compose, json, publicSpec, root } from '../../api-contract/spec.mjs';

const outDir = resolve(process.argv[2] || `${root}/.run/mini-app-kit`);
const kitName = 'zonapp-kit-v1';
const kitSource = join(root, 'mini-apps/kit');
const version = process.argv[3] || readFileSync(join(kitSource, 'VERSION'), 'utf8').trim();
const sourceCommit = process.argv[4];
if (!/^(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$/.test(version)) throw new Error('invalid kit release version');
if (sourceCommit && !/^[0-9a-f]{40}$/.test(sourceCommit)) throw new Error('invalid kit source commit');
const work = mkdtempSync(join(tmpdir(), 'zonapp-kit-'));
try {
  const kit = join(work, kitName);
  cpSync(kitSource, kit, { recursive: true });
  writeFileSync(join(kit, 'VERSION'), `${version}\n`);
  if (sourceCommit) writeFileSync(join(kit, 'SOURCE_COMMIT'), `${sourceCommit}\n`);
  const source = compose(path => yaml.load(readFileSync(path, 'utf8'), { json: false }));
  const names = ['/api/app/v1/auth/session', '/api/provider/v1/auth/session'];
  const paths = Object.fromEntries(names.map(name => {
    if (!source.paths[name]?.get) throw new Error(`mini-app platform contract missing ${name} GET`);
    return [name, { get: source.paths[name].get }];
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
