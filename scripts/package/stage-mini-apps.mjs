import { constants, copyFileSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { describeArtifact, validateAppContract, validateManifest } from './zonapp-validator/kit.mjs';

execFileSync('python3', [fileURLToPath(new URL('../developer-sources.py', import.meta.url)), 'verify'], { stdio: ['ignore', 'pipe', 'inherit'] });
const [source, destination, architecture] = process.argv.slice(2);
const releaseSuffix = '.release.json';
const readJSON = path => JSON.parse(readFileSync(path, 'utf8'));
const files = readdirSync(source);
const consumed = new Set();
const uids = new Set();
const apps = [];
for (const name of files.filter(name => name.endsWith(releaseSuffix)).sort()) {
  const { archiveSha256, imageReference, architecture: arch, ...identity } = readJSON(join(source, name));
  const app = validateManifest(identity);
  if (name !== app.id + releaseSuffix || arch !== architecture || uids.has(app.runAsUser)) {
    throw new Error(`mini-app input name, target architecture or UID is invalid: ${name}`);
  }
  const archiveName = `${app.id}.oci.tar`;
  const contractName = `${app.id}.openapi.json`;
  validateAppContract(app, readJSON(join(source, contractName)));
  const archive = join(source, archiveName);
  const descriptor = await describeArtifact(app, archive, architecture);
  if (descriptor.imageReference !== imageReference || descriptor.archiveSha256 !== archiveSha256) throw new Error(`mini-app image pin mismatch: ${app.id}`);
  const bundledArchive = `mini-app-${app.id}.oci.tar`;
  copyFileSync(archive, join(destination, bundledArchive), constants.COPYFILE_EXCL);
  const evidence = join(destination, 'tests', 'mini-apps');
  mkdirSync(evidence, { recursive: true });
  copyFileSync(join(source, contractName), join(evidence, contractName), constants.COPYFILE_EXCL);
  apps.push(descriptor);
  consumed.add(name).add(archiveName).add(contractName);
  uids.add(app.runAsUser);
}
if (files.some(file => !consumed.has(file)) || apps.length === 0) throw new Error('mini-app input contains no apps or unpaired files');
writeFileSync(join(destination, 'mini-apps.json'), `${JSON.stringify({ apps }, null, 2)}\n`, { flag: 'wx' });
for (const app of apps) console.log(`mini-app-${app.id}.oci.tar\t${app.imageReference}`);
