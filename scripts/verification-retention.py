#!/usr/bin/env python3
"""Bound local verification reports while preserving complete API evidence."""
import argparse
import collections
import fcntl
import os
import pathlib
import re
import shutil
import subprocess
import sys

REPO = pathlib.Path(__file__).resolve().parent.parent
ROOT = REPO / '.run' / 'verification'
REPORT_NAME = re.compile(r'(api|react|[\w-]+-(?:unit|integration))-[A-Za-z0-9]{6}')


def latest(reports, count):
    return sorted(reports, key=lambda path: (path.stat().st_mtime_ns, path.name),
                  reverse=True)[:count]


def report_plan(root):
    """Return managed directories eligible for removal, with all retained references protected."""
    root = root.resolve()
    managed = collections.defaultdict(list)
    preserved = set()
    for path in root.iterdir():
        if path.is_symlink() or not path.is_dir():
            continue
        match = REPORT_NAME.fullmatch(path.name)
        if match:
            managed[match.group(1)].append(path)
        else:
            preserved.add(path)

    api = managed.pop('api', [])
    passed = []
    failed = []
    for path in api:
        status = path / 'status.txt'
        # A run interrupted before its EXIT trap is also failure evidence.
        if status.is_file() and status.read_text().strip() == 'passed':
            passed.append(path)
        else:
            failed.append(path)
    preserved.update(latest(passed, 3))
    preserved.update(latest(failed, 1))
    for reports in managed.values():
        preserved.update(latest(reports, 3))

    # API indices contain the exact coverage directories needed to recheck
    # the retained run. Also honor indices in manually collected evidence.
    candidates = set(api).union(*managed.values())
    pending = list(preserved)
    while pending:
        index = pending.pop() / 'coverage-index.txt'
        if not index.is_file():
            continue
        for entry in index.read_text().splitlines():
            if not entry.strip():
                continue
            reference = pathlib.Path(entry)
            if not reference.is_absolute():
                reference = root.parent.parent / reference
            reference = reference.resolve()
            if reference in candidates and reference not in preserved:
                preserved.add(reference)
                pending.append(reference)
    return sorted(candidates - preserved)


def prune(root, dry_run=False):
    root.mkdir(parents=True, exist_ok=True)
    with (root / '.retention.lock').open('a') as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            print('Verification retention deferred while another verification is active.',
                  file=sys.stderr)
            return
        remove = report_plan(root)
        for path in remove:
            if not dry_run:
                shutil.rmtree(path)
        if remove or dry_run:
            action = 'Would remove' if dry_run else 'Removed'
            print(f'{action} {len(remove)} old verification report directories.',
                  file=sys.stderr)


def run(root, command):
    root.mkdir(parents=True, exist_ok=True)
    # Hold a shared lock for the entire producer, including API gate evaluation.
    # Concurrent runs may proceed, but pruning requires the exclusive lock.
    with (root / '.retention.lock').open('a') as lock:
        fcntl.flock(lock, fcntl.LOCK_SH)
        env = os.environ.copy()
        env['VERIFICATION_RETENTION_ROOT'] = str(root.parent.parent)
        result = subprocess.run(command, env=env, pass_fds=(lock.fileno(),))
    try:
        prune(root)
    except OSError as error:
        # Retention must never mask a build/test failure or invalidate its evidence.
        print(f'Verification retention failed: {error}', file=sys.stderr)
    return result.returncode if result.returncode >= 0 else 128 - result.returncode


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest='action', required=True)
    cleanup = sub.add_parser('prune')
    cleanup.add_argument('--dry-run', action='store_true')
    execute = sub.add_parser('run')
    execute.add_argument('command', nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if args.action == 'prune':
        prune(ROOT, args.dry_run)
        return 0
    if not args.command:
        execute.error('a verification command is required')
    return run(ROOT, args.command)


if __name__ == '__main__':
    sys.exit(main())
