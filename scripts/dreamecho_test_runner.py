"""Execute an exact D0 suite, preserving skipped/empty-suite evidence."""
import argparse
import json
from pathlib import Path
import sys
import unittest

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_test_result import report_result


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--suite', required=True, choices=('tooling', 'architecture', 'contracts'))
    args = parser.parse_args()
    if args.suite == 'tooling':
        suite = unittest.defaultTestLoader.loadTestsFromNames(['tests.test_d0_tooling', 'tests.test_contract_gate', 'tests.test_selfcheck'])
    else:
        suite = unittest.defaultTestLoader.discover(str(ROOT / 'tests' / args.suite), pattern='test_*.py')
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    report = report_result(result)
    print('DREAMECHO_TEST_RESULT=' + json.dumps(report), flush=True)
    return {'PASS': 0, 'FAIL': 1, 'PARTIAL': 2}[report['status']]


if __name__ == '__main__':
    raise SystemExit(main())
