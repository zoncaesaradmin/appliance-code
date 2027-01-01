#!/usr/bin/env python3
"""Run a command with the pinned, temporary API contract toolchain."""
import argparse
import fcntl
import os
from pathlib import Path
import shutil
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
SCOPE = 'ZON_API_TOOLCHAIN_ROOT'


def run(command):
    if os.environ.get(SCOPE) == str(ROOT):
        return subprocess.run(command, cwd=ROOT).returncode

    tooling = ROOT / 'scripts' / 'api-contract'
    modules = tooling / 'node_modules'
    lock_path = ROOT / '.run' / 'api-contract-tools.lock'
    lock_path.parent.mkdir(parents=True, exist_ok=True)
    with lock_path.open('a') as lock:
        # npm ci replaces node_modules. Serialize installations and cleanup in
        # this checkout, including nested checks in a full API verification.
        fcntl.flock(lock, fcntl.LOCK_EX)
        env = os.environ.copy()
        env[SCOPE] = str(ROOT)
        try:
            subprocess.run([sys.executable, 'scripts/developer-sources.py', 'verify'],
                           cwd=ROOT, check=True, pass_fds=(lock.fileno(),))
            subprocess.run(['npm', 'ci', '--prefix', str(tooling), '--no-audit', '--no-fund'],
                           cwd=ROOT, check=True, pass_fds=(lock.fileno(),))
            return subprocess.run(command, cwd=ROOT, env=env,
                                  pass_fds=(lock.fileno(),)).returncode
        finally:
            if modules.is_dir() and not modules.is_symlink():
                shutil.rmtree(modules)
                print('Removed temporary API contract node_modules.', file=sys.stderr)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('command', nargs=argparse.REMAINDER)
    args = parser.parse_args()
    if not args.command:
        parser.error('a command is required')
    try:
        code = run(args.command)
    except subprocess.CalledProcessError as error:
        code = error.returncode
    return code if code >= 0 else 128 - code


if __name__ == '__main__':
    sys.exit(main())
