#!/usr/bin/env python3
"""Small negative checks for the verification infrastructure itself."""
import importlib.util
import json
import pathlib
import tempfile
import unittest
import subprocess

ROOT = pathlib.Path(__file__).resolve().parent


def load(name):
    spec = importlib.util.spec_from_file_location(name, ROOT / f'{name}.py')
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


gate = load('coverage-gate')
report = load('coverage-report')
workspace = load('coverage_workspace')


class CoveragePolicyTest(unittest.TestCase):
    def test_uncovered_regression_fails_even_above_floor(self):
        with self.assertRaisesRegex(ValueError, 'regression allowance'):
            gate.check_percent(81, {'floor': 75, 'percent': 83}, 'authorization')

    def test_explicit_floor_fails(self):
        with self.assertRaises(ValueError):
            gate.check_percent(74, {'floor': 75, 'percent': 74}, 'handler')

    def test_small_measurement_variation_passes(self):
        gate.check_percent(82.5, {'floor': 80, 'percent': 83}, 'handler')

    def test_profile_counts_statements_not_blocks(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            (directory / 'packages.json').write_text('{"ImportPath":"example/handler"}')
            (directory / 'coverage.out').write_text('mode: atomic\nexample/handler/a.go:1.1,2.1 9 1\nexample/handler/a.go:3.1,4.1 1 0\n')
            (directory / 'tests.jsonl').write_text('{"Action":"pass","Test":"TestHandler"}\n')
            (directory / 'toolchain.txt').write_text('fixture')
            (directory / 'revision.txt').write_text('fixture')
            report.report(path, 'integration', 0)
            self.assertEqual(json.loads((directory / 'summary.json').read_text())['packages']['example/handler']['percent'], 90)
            with (directory / 'coverage.out').open('a') as profile:
                profile.write('example/handler/a.go:1.1,2.1 9 1\n')
            report.report(path, 'integration', 0)
            self.assertEqual(json.loads((directory / 'summary.json').read_text())['packages']['example/handler']['statements'], 10)
            with (directory / 'coverage.out').open('a') as profile:
                profile.write('example/handler/a.go:1.1,2.1 8 1\n')
            with self.assertRaisesRegex(ValueError, 'incompatible'):
                report.report(path, 'integration', 0)

    def test_required_gate_rejects_skipped_suite(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            (directory / 'revision.txt').write_text(subprocess.check_output(
                ['git', '-C', str(ROOT), 'rev-parse', 'HEAD'], text=True))
            (directory / 'workspace.json').write_text(json.dumps(workspace.fingerprint()))
            (directory / 'runner.json').write_text('{"exit_code":0}')
            (directory / 'summary.json').write_text(json.dumps({
                'status': 'passed', 'tests': {'pass': 2, 'fail': 0, 'skip': 1}}))
            (directory / 'index').write_text(str(directory))
            (directory / 'baseline').write_text('{"go": {}, "react": {}}')
            with self.assertRaisesRegex(ValueError, 'skipped required'):
                gate.check(directory / 'index', directory / 'baseline')

    def test_required_gate_rejects_missing_package(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            (directory / 'index').write_text('')
            (directory / 'baseline').write_text('{"go": {"new/authorization": {}}, "react": {}}')
            with self.assertRaisesRegex(ValueError, 'inventory changed'):
                gate.check(directory / 'index', directory / 'baseline')

    def test_gate_recomputes_profile_instead_of_trusting_passing_summary(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            (directory / 'revision.txt').write_text(subprocess.check_output(
                ['git', '-C', str(ROOT), 'rev-parse', 'HEAD'], text=True))
            (directory / 'workspace.json').write_text(json.dumps(workspace.fingerprint()))
            (directory / 'runner.json').write_text('{"exit_code":0}')
            (directory / 'packages.json').write_text('{"ImportPath":"example/handler"}')
            (directory / 'summary.json').write_text(json.dumps({
                'status': 'passed', 'tests': {'pass': 1, 'fail': 0, 'skip': 0},
                'packages': {'example/handler': {'covered': 9, 'statements': 9, 'percent': 100}}}))
            (directory / 'index').write_text(str(directory))
            (directory / 'baseline').write_text('{"go": {}, "react": {}}')
            cases = [
                ('header-only', '', 'empty coverage profile'),
                ('malformed', 'broken record\n', 'malformed coverage record'),
                ('counter-corrupted', 'example/handler/a.go:1.1,2.1 9 0\n', 'summary does not match'),
                ('denominator-corrupted', 'example/handler/a.go:1.1,2.1 10 1\n', 'summary does not match'),
                ('negative-counter', 'example/handler/a.go:1.1,2.1 9 -1\n', 'invalid coverage record'),
            ]
            for name, records, error in cases:
                with self.subTest(name=name):
                    (directory / 'coverage.out').write_text('mode: atomic\n' + records)
                    with self.assertRaisesRegex(ValueError, error):
                        gate.check(directory / 'index', directory / 'baseline')

    def test_workspace_detects_tracked_and_untracked_content(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            subprocess.run(['git', 'init', '-q', path], check=True)
            tracked = directory / 'source.go'
            tracked.write_text('initial')
            subprocess.run(['git', '-C', path, 'add', 'source.go'], check=True)
            original = workspace.fingerprint(directory)
            tracked.write_text('modified')
            self.assertNotEqual(original, workspace.fingerprint(directory))
            untracked = directory / 'new.go'
            untracked.write_text('first')
            before = workspace.fingerprint(directory)
            untracked.write_text('second')
            self.assertNotEqual(before, workspace.fingerprint(directory))
            snapshot = directory / '.run' / 'workspace.json'
            snapshot.parent.mkdir()
            snapshot.write_text(json.dumps(before))
            with self.assertRaisesRegex(ValueError, 'stale workspace content'):
                workspace.check(snapshot, directory)

    def test_workspace_ignores_reports_and_dependencies(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            subprocess.run(['git', 'init', '-q', path], check=True)
            (directory / 'source.ts').write_text('source')
            before = workspace.fingerprint(directory)
            for folder in ('.run/verification', 'node_modules/example'):
                output = directory / folder / 'generated'
                output.parent.mkdir(parents=True)
                output.write_text('changes every run')
            self.assertEqual(before, workspace.fingerprint(directory))

    def test_workspace_includes_tracked_and_new_vendor_inputs(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            subprocess.run(['git', 'init', '-q', path], check=True)
            vendored = directory / 'vendor' / 'example' / 'source.go'
            vendored.parent.mkdir(parents=True)
            vendored.write_text('pinned dependency')
            subprocess.run(['git', '-C', path, 'add', 'vendor/example/source.go'], check=True)
            original = workspace.fingerprint(directory)
            vendored.write_text('changed vendored implementation')
            self.assertNotEqual(original, workspace.fingerprint(directory))
            added = vendored.with_name('problem.go')
            added.write_text('new vendored helper')
            before = workspace.fingerprint(directory)
            added.write_text('modified new helper; same untracked path')
            self.assertNotEqual(before, workspace.fingerprint(directory))

    def test_gate_rejects_same_head_with_stale_uncommitted_content(self):
        with tempfile.TemporaryDirectory() as path:
            directory = pathlib.Path(path)
            (directory / 'revision.txt').write_text(subprocess.check_output(
                ['git', '-C', str(ROOT), 'rev-parse', 'HEAD'], text=True))
            identity = workspace.fingerprint()
            identity['sha256'] = 'stale-untracked-file-content'
            (directory / 'workspace.json').write_text(json.dumps(identity))
            (directory / 'index').write_text(str(directory))
            (directory / 'baseline').write_text('{"go": {}, "react": {}}')
            with self.assertRaisesRegex(ValueError, 'stale workspace content'):
                gate.check(directory / 'index', directory / 'baseline')


if __name__ == '__main__':
    unittest.main()
