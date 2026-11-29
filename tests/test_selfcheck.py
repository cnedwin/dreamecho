import importlib.util
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]


class SelfcheckTests(unittest.TestCase):
    def tool(self):
        path = ROOT / 'scripts/dreamecho_selfcheck.py'
        self.assertTrue(path.exists(), 'selfcheck is not implemented')
        spec = importlib.util.spec_from_file_location('dreamecho_selfcheck', path)
        module = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(module)
        return module

    def test_real_child_failure_is_recorded_and_log_bound(self):
        with tempfile.TemporaryDirectory() as tmp:
            step = self.tool().run_step('negative', [sys.executable, '-c', 'print("deliberate negative");raise SystemExit(7)'],
                                        ROOT, Path(tmp), dict(os.environ))
            self.assertEqual(step['exitCode'], 7)
            self.assertEqual(step['status'], 'FAIL')
            self.assertTrue(step['logSha256'].startswith('sha256:'))
            self.assertIn('deliberate negative', (Path(tmp) / 'negative.log').read_text())

    def test_all_59_groups_remain_distinct_from_component_evidence(self):
        matrix = self.tool().acceptance_matrix(ROOT)
        self.assertEqual(len(matrix['cases']), 59)
        self.assertEqual(len({c['id'] for c in matrix['cases']}), 59)
        self.assertTrue(all(c['runtimeStatus'] == 'NOT_RUN' for c in matrix['cases']))
        self.assertTrue(any(c['d0Evidence'] for c in matrix['cases']))

    def test_frozen_and_escaping_report_paths_rejected(self):
        tool = self.tool()
        for path in (ROOT / 'outputs/DreamEcho-Architecture-20261030/verification', ROOT / 'docs', ROOT.parent):
            with self.subTest(path=path), self.assertRaises(ValueError):
                tool.validate_output(ROOT, path)
        self.assertEqual(tool.validate_output(ROOT, ROOT / 'outputs/dreamecho-d0/verification'),
                         (ROOT / 'outputs/dreamecho-d0/verification').resolve())

    def test_skipped_required_suite_is_partial_and_empty_suite_fails(self):
        path = ROOT / 'scripts/dreamecho_test_result.py'
        self.assertTrue(path.exists(), 'structured test-result reporter is missing')
        spec = importlib.util.spec_from_file_location('dreamecho_test_result', path)
        reporter = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(reporter)
        result = unittest.TestResult()
        self.assertEqual(reporter.report_result(result)['status'], 'FAIL')
        def skipped():
            raise unittest.SkipTest('required filesystem capability unavailable')
        unittest.TestSuite([unittest.FunctionTestCase(skipped)]).run(result)
        report = reporter.report_result(result)
        self.assertEqual(report['status'], 'PARTIAL')
        self.assertEqual(report['skipped'], 1)
        self.assertEqual(report['testsRun'], 1)


if __name__ == '__main__':
    unittest.main()
