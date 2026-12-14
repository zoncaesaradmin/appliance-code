import { constants, copyFileSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { describeArtifact, validateAppContract, validateManifest } from '../../mini-apps/kit/kit.mjs';

const [source, destination, architecture] = process.argv.slice(2);
const releaseSuffix = '.release.json';
const readJSON = path => JSON.parse(readFileSync(path, 'utf8'));
const files = readdirSync(source);
const compiledIDs = new Set(JSON.parse(readFileSync(new URL('../../services/controlplane-ui/src/offerings/modules.json', import.meta.url), 'utf8')).map(app => app.slug));
const consumed = new Set();
const uids = new Set();
const apps = [];
for (const name of files.filter(name => name.endsWith(releaseSuffix)).sort()) {
  const { archiveSha256, imageReference, architecture: arch, ...identity } = readJSON(join(source, name));
  const app = validateManifest(identity);
  if (name !== app.id + releaseSuffix || arch !== architecture || uids.has(app.runAsUser) || compiledIDs.has(app.id)) {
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
const catalog = { apps };
if (files.includes('compiled-applications.json')) {
  const compiled = readJSON(join(source, 'compiled-applications.json'));
  if (!Array.isArray(compiled) || new Set(compiled).size !== compiled.length ||
      compiled.some(id => !compiledIDs.has(id))) throw new Error('invalid compiled application selection');
  catalog.compiledApplications = compiled;
  consumed.add('compiled-applications.json');
}
if (files.some(file => !consumed.has(file)) || consumed.size === 0) throw new Error('mini-app input contains no selection or unpaired files');
writeFileSync(join(destination, 'mini-apps.json'), `${JSON.stringify(catalog, null, 2)}\n`, { flag: 'wx' });
for (const app of apps) console.log(`mini-app-${app.id}.oci.tar\t${app.imageReference}`);
