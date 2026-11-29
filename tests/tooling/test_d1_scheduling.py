"""Gate scheduling with real local child fixtures; never database acceptance."""
from __future__ import annotations

import contextlib
import importlib.util
import io
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest
import unittest.mock as mock


ROOT = Path(__file__).resolve().parents[2]


class D1SchedulingTests(unittest.TestCase):
    def run_fixture(self, *, prerequisite_fails=False, static_only=False,
                    database_environment=True, storage_fails=False, mutate_source=False,
                    last_prerequisite_fails=False, with_d0=False, runtime_fails=False):
        spec = importlib.util.spec_from_file_location('d1_scheduling_fixture_tool', ROOT / 'scripts/dreamecho_d1_check.py')
        tool = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = tool
        spec.loader.exec_module(tool)
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary).resolve()
            (root / 'scripts').mkdir()
            (root / 'work').mkdir()
            marker = root / 'work/database-child-invocations.jsonl'
            child = root / 'scripts/database_fixture.py'
            child.write_text(
                'import json,pathlib,sys\n'
                'p=pathlib.Path("work/database-child-invocations.jsonl")\n'
                'with p.open("a",encoding="utf-8") as f:f.write(json.dumps({"fixture":sys.argv[1]})+"\\n")\n'
                'print("local subprocess scheduling fixture; no database connection")\n'
                'raise SystemExit(int(sys.argv[2]))\n', encoding='utf-8')
            first_code = 'raise SystemExit(1)' if prerequisite_fails else 'print("fixture passed")'
            if mutate_source:
                first_code = 'from pathlib import Path;Path("scripts/mutated.txt").write_text("changed");' + first_code
            prerequisites = (
                tool.Step('contracts', (sys.executable, '-c', first_code)),
                tool.Step('last-prerequisite', (sys.executable, '-c', 'raise SystemExit(1)' if last_prerequisite_fails else 'print("last fixture passed")')),
            )
            if with_d0:
                planned = tool.command_plan(root, sys.executable)
                prerequisites = tuple(tool.Step(step.name, (sys.executable, '-c',
                                      first_code if step.name == 'contracts' else
                                      'raise SystemExit(1)' if runtime_fails and step.name == 'runtime-behavior' else 'print("fixture passed")'))
                                      for step in planned)
            actual_run_step = tool.run_step
            def run_local_fixture(step, fixture_root, output, environment):
                if step.name in ('postgres-storage', 'postgres-core'):
                    code = 1 if storage_fails and step.name == 'postgres-storage' else 0
                    step = tool.Step(step.name, (sys.executable, str(child), step.name, str(code)))
                return actual_run_step(step, fixture_root, output, environment)
            argv = ['dreamecho_d1_check.py', '--output', str(root / 'work/reports')]
            if static_only:
                argv.append('--static-only')
            if with_d0:
                argv.append('--with-d0')
            from scripts import dreamecho_selfcheck
            environment = dict(os.environ)
            environment.pop('DREAMECHO_TEST_DATABASE_URL', None)
            if database_environment:
                # This cannot connect and is never passed to a database client.
                environment['DREAMECHO_TEST_DATABASE_URL'] = 'scheduling-fixture-not-a-dsn'
            with mock.patch.object(tool, 'ROOT', root), \
                 mock.patch.object(tool, 'command_plan', return_value=prerequisites), \
                 mock.patch.object(tool, 'run_step', side_effect=run_local_fixture), \
                 mock.patch.object(tool, 'acceptance_matrix', return_value={'fixtureOnly': True}), \
                 mock.patch.object(dreamecho_selfcheck, 'acceptance_matrix', return_value={'fixtureOnly': True}), \
                 mock.patch.object(sys, 'argv', argv), \
                 mock.patch.dict(os.environ, environment, clear=True), contextlib.redirect_stdout(io.StringIO()):
                code = tool.main()
            summary = json.loads((root / 'work/reports/summary.json').read_bytes())
            directory = root / summary['reportDirectory']
            self.assertTrue((directory / 'source-before.json').is_file())
            self.assertTrue((directory / 'source-after.json').is_file())
            invocations = [json.loads(line)['fixture'] for line in marker.read_text('utf-8').splitlines()] if marker.exists() else []
            logs = {row['name']: (root / row['log']).read_text('utf-8') for row in summary['steps'] if 'log' in row}
            if with_d0:
                d0 = json.loads((root / 'outputs/dreamecho-d0/verification/summary.json').read_bytes())
                self.assertTrue((root / d0['reportDirectory'] / 'acceptance-59.json').is_file())
                self.d0_steps = {step['name']: step for step in d0['steps']}
                self.d0_status = d0['status']
            return code, summary, invocations, logs

    def test_combined_run_shares_actual_storage_and_command_evidence(self):
        code, summary, invocations, _ = self.run_fixture(with_d0=True)
        self.assertEqual((code, self.d0_status, summary['status']), (0, 'PASS', 'PASS'))
        self.assertEqual(invocations, ['postgres-storage', 'postgres-core'])
        self.assertEqual(list(self.d0_steps), ['toolchain', 'generated-drift', 'contracts', 'tooling-tests',
            'architecture-tests', 'contract-tests', 'architecture', 'typescript', 'python-generated',
            'go-scaffold-compile', 'postgresql'])
        d1 = {step['name']: step for step in summary['steps']}
        for d0, shared in [('tooling-tests', 'd0-tooling-tests'), ('architecture', 'architecture-graph'),
                           ('go-scaffold-compile', 'go-unit'), ('postgresql', 'postgres-storage')]:
            self.assertEqual(self.d0_steps[d0]['log'], d1[shared]['log'])
            self.assertEqual(self.d0_steps[d0]['logSha256'], d1[shared]['logSha256'])

    def test_d1_only_failure_still_runs_storage_for_d0(self):
        code, summary, invocations, _ = self.run_fixture(with_d0=True, runtime_fails=True)
        self.assertEqual((code, self.d0_status, summary['status']), (1, 'PASS', 'FAIL'))
        self.assertEqual(invocations, ['postgres-storage'])
        self.assertEqual(self.d0_steps['postgresql']['status'], 'PASS')
        d1 = {step['name']: step for step in summary['steps']}
        for name in ('postgres-storage', 'postgres-core'):
            self.assertEqual(d1[name]['status'], 'NOT_RUN')
            self.assertEqual(d1[name]['blockingSteps'], ['runtime-behavior'])

    def test_combined_d0_failure_still_attempts_storage_when_available(self):
        code, _, invocations, _ = self.run_fixture(with_d0=True, prerequisite_fails=True)
        self.assertEqual((code, self.d0_status, invocations), (1, 'FAIL', ['postgres-storage']))
        self.assertEqual(self.d0_steps['postgresql']['status'], 'PASS')

    def test_combined_missing_database_does_not_run_storage(self):
        code, _, invocations, _ = self.run_fixture(with_d0=True, database_environment=False)
        self.assertEqual((code, self.d0_status, invocations), (2, 'PARTIAL', []))
        self.assertEqual(self.d0_steps['postgresql']['status'], 'NOT_RUN')

    def test_combined_run_rejects_source_mutation_and_preserves_missing_database(self):
        code, _, invocations, _ = self.run_fixture(with_d0=True, static_only=True)
        self.assertEqual((code, self.d0_status, invocations), (2, 'PARTIAL', []))
        self.assertEqual(self.d0_steps['postgresql']['status'], 'NOT_RUN')
        code, _, _, _ = self.run_fixture(with_d0=True, static_only=True, mutate_source=True)
        self.assertEqual((code, self.d0_status), (1, 'FAIL'))

    def test_failed_prerequisite_keeps_both_database_steps_not_run(self):
        code, summary, invocations, logs = self.run_fixture(prerequisite_fails=True)
        self.assertEqual(code, 1)
        self.assertEqual(summary['status'], 'FAIL')
        self.assertTrue(summary['sourceStable'])
        self.assertEqual(invocations, [], 'Failed prerequisites must not launch either database subprocess')
        self.assertEqual([s['name'] for s in summary['steps']], ['contracts', 'last-prerequisite', 'postgres-storage', 'postgres-core'])
        self.assertEqual(summary['steps'][1]['status'], 'PASS', 'Other non-database evidence still completes')
        self.assertIn('last fixture passed', logs['last-prerequisite'])
        for row in summary['steps'][-2:]:
            self.assertEqual(row['status'], 'NOT_RUN')
            self.assertEqual(row['reasonCode'], 'PREREQUISITE_FAILED')
            self.assertEqual(row['blockingSteps'], ['contracts'])
            self.assertIs(row['executionStarted'], False)
            self.assertNotIn('log', row)
            self.assertNotIn('cleanup', row)

    def test_late_or_multiple_prerequisite_failures_preserve_exact_blockers(self):
        for first, expected in [(False, ['last-prerequisite']), (True, ['contracts', 'last-prerequisite'])]:
            with self.subTest(first=first):
                code, summary, invocations, _ = self.run_fixture(prerequisite_fails=first, last_prerequisite_fails=True)
                self.assertEqual(code, 1)
                self.assertEqual(invocations, [])
                for row in summary['steps'][-2:]:
                    self.assertEqual(row['status'], 'NOT_RUN')
                    self.assertEqual(row['blockingSteps'], expected)

    def test_successful_prerequisites_still_launch_both_database_children(self):
        code, summary, invocations, _ = self.run_fixture()
        self.assertEqual(invocations, ['postgres-storage', 'postgres-core'])
        self.assertEqual(code, 0)
        self.assertEqual(summary['status'], 'PASS')
        self.assertTrue(summary['sourceStable'])

    def test_static_and_missing_database_modes_still_report_not_run(self):
        for options, reason in [({'static_only': True}, 'explicit static-only mode'),
                                ({'database_environment': False}, 'dedicated loopback database environment is missing')]:
            with self.subTest(options=options):
                code, summary, invocations, _ = self.run_fixture(**options)
                self.assertEqual(invocations, [])
                self.assertEqual(code, 2)
                self.assertEqual(summary['status'], 'PARTIAL')
                for row in summary['steps'][-2:]:
                    self.assertEqual(row['status'], 'NOT_RUN')
                    self.assertEqual(row['reason'], reason)

    def test_a_started_database_failure_is_preserved_and_does_not_cancel_the_next_child(self):
        code, summary, invocations, _ = self.run_fixture(storage_fails=True)
        self.assertEqual(invocations, ['postgres-storage', 'postgres-core'])
        self.assertEqual(code, 1)
        self.assertEqual([s['status'] for s in summary['steps'][-2:]], ['FAIL', 'PASS'])

    def test_skipping_database_does_not_hide_source_mutation(self):
        code, summary, invocations, _ = self.run_fixture(prerequisite_fails=True, mutate_source=True)
        self.assertEqual(code, 1)
        self.assertEqual(summary['status'], 'FAIL')
        self.assertEqual(invocations, [])
        self.assertFalse(summary['sourceStable'])
        self.assertNotEqual(summary['sourceBeforeSha256'], summary['sourceAfterSha256'])


if __name__ == '__main__':
    unittest.main()
