"""Content identity shared by coverage producers and the gate (stdlib only)."""
import hashlib
import json
import os
from pathlib import Path
import stat
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
IGNORED_DIRS = {'.git', '.run', 'bin', 'node_modules', '__pycache__', '.cache'}


def fingerprint(root=ROOT):
    root = Path(root)
    names = subprocess.check_output([
        'git', '-C', str(root), 'ls-files', '-z', '--cached', '--others', '--exclude-standard'
    ]).split(b'\0')
    digest = hashlib.sha256(b'zon-coverage-workspace-v2\0')
    count = 0
    for name in sorted(set(names) - {b''}):
        relative = Path(os.fsdecode(name))
        if IGNORED_DIRS.intersection(relative.parts) or relative.name == 'coverage.out' or relative.suffix == '.coverprofile':
            continue
        path = root / relative
        digest.update(name + b'\0')
        try:
            info = path.lstat()
        except FileNotFoundError:
            digest.update(b'deleted\0')
        else:
            if stat.S_ISLNK(info.st_mode):
                digest.update(b'link\0' + os.fsencode(os.readlink(path)) + b'\0')
            elif stat.S_ISREG(info.st_mode):
                content = hashlib.sha256()
                with path.open('rb') as stream:
                    for chunk in iter(lambda: stream.read(1024 * 1024), b''):
                        content.update(chunk)
                digest.update(b'executable\0' if info.st_mode & 0o111 else b'file\0')
                digest.update(content.digest())
            else:
                raise ValueError(f'unsupported workspace entry: {relative}')
        count += 1
    return {'version': 2, 'sha256': digest.hexdigest(), 'files': count}


def check(snapshot, root=ROOT):
    expected = json.loads(Path(snapshot).read_text())
    if expected != fingerprint(root):
        raise ValueError(f'{snapshot}: stale workspace content (tracked or untracked source changed)')


def react_inventory(root=ROOT):
    source = Path(root) / 'services/controlplane-ui'
    return sorted(str(path.relative_to(source)) for path in (source / 'src').rglob('*')
                  if path.suffix in {'.ts', '.tsx'} and not path.name.endswith(('.d.ts', '.test.ts', '.test.tsx'))
                  and path.name != 'openapi-types.ts')


if __name__ == '__main__':
    try:
        if len(sys.argv) == 2:
            check(sys.argv[1])
        else:
            print(json.dumps(fingerprint(), sort_keys=True))
    except (OSError, ValueError) as error:
        sys.exit(str(error))
