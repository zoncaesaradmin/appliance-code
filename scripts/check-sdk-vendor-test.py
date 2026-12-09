import importlib.util
from pathlib import Path
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('sdk_vendor', Path(__file__).with_name('check-sdk-vendor.py'))
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)


class VendorGuardTest(unittest.TestCase):
    def test_drift_missing_and_stale_sources(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            source = root / 'sdk/golang/example'
            vendor = root / 'services/consumer/vendor'
            copied = vendor / 'appliance-code/sdk/golang/example'
            source.mkdir(parents=True)
            copied.mkdir(parents=True)
            (vendor / 'modules.txt').write_text('appliance-code/sdk/golang/example\n')
            (source / 'example.go').write_text('package example\n')
            (source / 'example_test.go').write_text('package example\n')
            self.assertTrue(guard.check(root)[0])
            (copied / 'example.go').write_bytes((source / 'example.go').read_bytes())
            self.assertEqual(guard.check(root), ([], 1))
            (copied / 'example.go').write_text('package wrong\n')
            self.assertTrue(guard.check(root)[0])
            (copied / 'example.go').write_bytes((source / 'example.go').read_bytes())
            (copied / 'deleted.go').write_text('package example\n')
            self.assertTrue(guard.check(root)[0])

    def test_empty_inventory_fails(self):
        with tempfile.TemporaryDirectory() as directory:
            self.assertTrue(guard.check(Path(directory))[0])


if __name__ == '__main__':
    unittest.main()
