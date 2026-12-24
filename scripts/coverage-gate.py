#!/usr/bin/env python3
"""Check measured coverage against reviewed package baselines. Never rewrites them."""
import json
import pathlib
import subprocess
import sys
import coverage_workspace as workspace
from coverage_profile import objects, read_profile

ROOT = pathlib.Path(__file__).resolve().parents[1]
BASELINE = ROOT / 'scripts/coverage-baseline.json'


def check_percent(actual, baseline, label):
    if actual is None:
        raise ValueError(f'{label}: no measured statements')
    required = max(baseline['floor'], baseline['percent'] - 0.5)
    if actual + 0.000001 < required:
        raise ValueError(f'{label}: {actual:.2f}% < {required:.2f}% (floor/0.5pp regression allowance)')


def check(index, baseline_path=BASELINE):
    baseline = json.loads(pathlib.Path(baseline_path).read_text())
    revision = subprocess.check_output(['git', '-C', str(ROOT), 'rev-parse', 'HEAD'], text=True).strip()
    identity = workspace.fingerprint(ROOT)
    results = {}
    for entry in pathlib.Path(index).read_text().splitlines():
        directory = pathlib.Path(entry)
        if (directory / 'revision.txt').read_text().strip() != revision:
            raise ValueError(f'{directory}: stale source revision')
        if json.loads((directory / 'workspace.json').read_text()) != identity:
            raise ValueError(f'{directory}: stale workspace content')
        if json.loads((directory / 'runner.json').read_text())['exit_code'] != 0:
            raise ValueError(f'{directory}: coverage producer failed')
        summary = json.loads((directory / 'summary.json').read_text())
        if summary['status'] != 'passed' or summary['tests']['fail'] or summary['tests']['skip'] or not summary['tests']['pass']:
            raise ValueError(f'{directory}: failed/skipped required tests: {summary["tests"]}')
        packages = [p['ImportPath'] for p in objects((directory / 'packages.json').read_text())]
        measured = read_profile(directory / 'coverage.out', packages)
        if measured != summary['packages']:
            raise ValueError(f'{directory}: coverage summary does not match retained profile')
        for package, stats in measured.items():
            if package in results:
                raise ValueError(f'duplicate suite/package: {package}')
            results[package] = stats
        if any('/provider-svc/' in p or '/offering-svc/' in p for p in summary['packages']):
            if summary['suite'] != 'integration':
                raise ValueError(f'{directory}: PostgreSQL integration coverage required')
    if set(results) != set(baseline['go']):
        raise ValueError(f'Go package inventory changed; review baselines: '
                         f'missing={sorted(set(baseline["go"])-set(results))}, '
                         f'new={sorted(set(results)-set(baseline["go"]))}')
    for package, limits in baseline['go'].items():
        if limits['percent'] is None:
            if results[package]['statements']:
                raise ValueError(f'{package}: newly measurable package requires a baseline')
        else:
            check_percent(results[package]['percent'], limits, package)
    if workspace.fingerprint(ROOT) != identity:
        raise ValueError('workspace changed while coverage evidence was being checked')
    print(f'Coverage gate passed: {len(results)} platform Go packages.')


if __name__ == '__main__':
    try:
        check(sys.argv[1])
    except (ValueError, KeyError, OSError) as error:
        sys.exit(f'coverage gate failed: {error}')
