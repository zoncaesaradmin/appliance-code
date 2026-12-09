#!/usr/bin/env python3
"""Compare local SDK package sources with the copies used by offline builds."""
from pathlib import Path
import sys


def check(root):
    errors = []
    packages = 0
    for inventory in sorted(root.glob('**/vendor/modules.txt')):
        for package in inventory.read_text().splitlines():
            if not package.startswith('appliance-code/sdk/golang/'):
                continue
            packages += 1
            source = root / package.removeprefix('appliance-code/')
            copied = inventory.parent / package
            # Tests and package-local tooling are not shipped Go sources.
            shipped = {p.name: p.read_bytes() for p in copied.glob('*.go') if not p.name.endswith('_test.go')}
            required = {p.name for p in source.glob('*.go') if not p.name.endswith('_test.go')}
            for name in sorted(required | set(shipped)):
                original = source / name
                if name not in shipped or not original.is_file() or shipped[name] != original.read_bytes():
                    errors.append(f'{copied.relative_to(root)}/{name}')
    if not packages:
        errors.append('no local SDK vendor packages found')
    return errors, packages


if __name__ == '__main__':
    errors, packages = check(Path(__file__).resolve().parent.parent)
    if errors:
        print('SDK vendor drift; regenerate the affected consumer vendor directory:', file=sys.stderr)
        print('\n'.join(errors), file=sys.stderr)
        sys.exit(1)
    print(f'SDK vendor consistency passed: {packages} package copies')
