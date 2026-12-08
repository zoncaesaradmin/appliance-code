#!/usr/bin/env python3
"""Statement-weighted package coverage from Go's atomic profile (stdlib only)."""
import json
import pathlib
import sys
from coverage_profile import objects, read_profile


def report(directory, suite, exit_code):
    directory = pathlib.Path(directory)
    packages = {p['ImportPath']: dict(covered=0, statements=0, percent=None)
                for p in objects((directory / 'packages.json').read_text())}
    profile = directory / 'coverage.out'
    if exit_code == 0:
        packages = read_profile(profile, packages)
    events = [json.loads(line) for line in (directory / 'tests.jsonl').read_text().splitlines() if line.strip()]
    counts = {action: sum(e.get('Action') == action and 'Test' in e for e in events)
              for action in ('pass', 'fail', 'skip')}
    # Dependencies are not in this module's ./...; no product package exclusion.
    result = dict(status='passed' if exit_code == 0 else 'failed', suite=suite,
                  exit_code=exit_code, tests=counts, packages=packages,
                  toolchain=(directory / 'toolchain.txt').read_text(),
                  revision=(directory / 'revision.txt').read_text().strip(),
                  exclusions='External dependencies are outside ./...; zero-statement packages reported as null.')
    (directory / 'summary.json').write_text(json.dumps(result, indent=2) + '\n')
    rows = ['package\tcovered\tstatements\tpercent\n']
    for package, stats in sorted(packages.items()):
        covered, statements = stats['covered'], stats['statements']
        percent = f'{100*covered/statements:.2f}' if statements else 'n/a'
        rows.append(f'{package}\t{covered}\t{statements}\t{percent}\n')
    (directory / 'packages.tsv').write_text(''.join(rows))
    if exit_code == 0 and not counts['pass']:
        raise ValueError('no tests executed')


if __name__ == '__main__':
    report(sys.argv[1], sys.argv[2], int(sys.argv[3]))
