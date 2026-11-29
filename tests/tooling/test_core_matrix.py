"""Matrix tool behavior only; constructed events never certify PostgreSQL acceptance."""
from __future__ import annotations

import importlib.util
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
PACKAGE = 'dreamecho.local/core/tool-fixture'


def go_rows(*values):
    """Constructed evidence for parser tests, never a PostgreSQL execution log."""
    return b''.join(json.dumps(value, ensure_ascii=False).encode('utf-8') + b'\n' for value in values)


def go_event(action, name=None, package=PACKAGE):
    value = {'Action': action, 'Package': package}
    if name is not None:
        value['Test'] = name
    return value


def completed_events(names, package=PACKAGE):
    rows = []
    for name in names:
        rows.extend((go_event('run', name, package), go_event('pass', name, package)))
    return rows + [go_event('pass', package=package)]


def compiled_inventory_rows(inventory):
    """Constructed go -list output; declarations still provide no execution evidence."""
    rows = [{'Action': 'output', 'Package': package, 'Output': test + '\n'}
            for package, test in sorted(inventory)]
    rows.extend(go_event('pass', package=package) for package in sorted({package for package, _ in inventory}))
    return go_rows(*rows)


def child_fixture(root, name='constructed-child', names=('TestA',)):
    """An explicitly synthetic standard child report, with no database connection."""
    directory = root / 'outputs/dreamecho-d1/verification/core' / name
    directory.mkdir(parents=True)
    raw = go_rows(*completed_events(names))
    report = {'status': 'PASS', 'exitCode': 0, 'childExitCode': 0,
              'databaseVersion': 170011, 'topLevelTests': len(names), 'subtests': 0, 'skipped': 0,
              'timedOut': False, 'processTreeStopped': True, 'failureKind': None,
              'durationSeconds': 0.01, 'executionComplete': True, 'incompleteTests': [],
              'processTimeoutSeconds': 420, 'goPackageTimeoutSeconds': 390, 'failedTests': [],
              'logSha256': 'sha256:' + hashlib.sha256(raw).hexdigest(),
              'reportDirectory': directory.relative_to(root).as_posix(),
              'cleanup': {'cleanupUncertain': False, 'parentDropped': True, 'issues': []},
              'limits': ['Constructed tool fixture, never PostgreSQL acceptance.']}
    (directory / 'go-test.jsonl').write_bytes(raw)
    return directory, report


def save_child(directory, report):
    (directory / 'summary.json').write_text(json.dumps(report) + '\n', encoding='utf-8')
    return 'DREAMECHO_CORE_RESULT=' + json.dumps(report)


def matrix_fixture(root, tool):
    """Construct all child artifacts explicitly; these fixtures do not touch PostgreSQL."""
    directory = root / 'outputs/dreamecho-d1/verification/core/constructed-matrix'
    directory.mkdir(parents=True)
    inventory = {(PACKAGE, name) for name in ('TestCoreA', 'TestApproved', 'TestAlpha', 'TestBeta', 'TestCorn',
                                              'TestDelta', 'TestImage', 'TestForkProfile', 'TestForkScope',
                                              'TestFork', 'TestPrivate', 'TestPrivatePersona', 'TestPublic', 'TestZ')}
    parts = tool.partition_inventory(inventory)
    inventory_path = directory / 'inventory.json'
    inventory_raw = json.dumps(sorted(inventory)).encode('utf-8') + b'\n'
    inventory_path.write_bytes(inventory_raw)
    compiled_path = directory / 'compiled-inventory.jsonl'
    compiled_raw = compiled_inventory_rows(inventory)
    compiled_path.write_bytes(compiled_raw)
    children, merged = [], b''
    for index, name in enumerate(tool.SHARD_NAMES):
        child_directory, report = child_fixture(root, 'constructed-' + name,
                                                tuple(test for _, test in sorted(parts[name])))
        marker = save_child(child_directory, report)
        stdout_path = directory / (name + '.log')
        stdout_raw = (marker + '\n').encode('utf-8')
        stdout_path.write_bytes(stdout_raw)
        database = 'dreamecho_d1_core_' + format(index + 1, 'x') * 32
        registry = 'work/core-fixture-receipts/' + database
        (root / registry).mkdir(parents=True)
        ownership = {'databaseName': database, 'databaseOID': 71 + index, 'ownerOID': 23,
                     'fixtureRegistry': registry, 'nonce': format(index + 1, 'x') * 64, 'phase': 'go_running',
                     'reportDirectory': report['reportDirectory']}
        ownership_path = root / 'work/core-matrix-control/constructed' / (name + '.json')
        ownership_path.parent.mkdir(parents=True, exist_ok=True)
        ownership_raw = json.dumps(ownership).encode('utf-8') + b'\n'
        ownership_path.write_bytes(ownership_raw)
        children.append({'name': name, 'pattern': tool.SHARD_PATTERNS[index],
                         'reportDirectory': report['reportDirectory'],
                         'reportSha256': 'sha256:' + hashlib.sha256((child_directory / 'summary.json').read_bytes()).hexdigest(),
                         'stdoutLog': stdout_path.relative_to(root).as_posix(),
                         'stdoutSha256': 'sha256:' + hashlib.sha256(stdout_raw).hexdigest(),
                         'ownership': ownership,
                         'ownershipFile': ownership_path.relative_to(root).as_posix(),
                         'ownershipSha256': 'sha256:' + hashlib.sha256(ownership_raw).hexdigest(),
                         'runnerProcess': {'exitCode': 0, 'timedOut': False, 'processTreeStopped': True,
                                           'failureKind': None, 'timeoutSeconds': tool.SHARD_WRAPPER_TIMEOUT_SECONDS}})
        merged += (child_directory / 'go-test.jsonl').read_bytes()
    (directory / 'go-test.jsonl').write_bytes(merged)
    report = {'kind': 'dreamecho.core.matrix.v1', 'status': 'PASS', 'exitCode': 0,
              'reportDirectory': directory.relative_to(root).as_posix(),
              'inventoryFile': inventory_path.relative_to(root).as_posix(),
              'inventorySha256': 'sha256:' + hashlib.sha256(inventory_raw).hexdigest(),
              'compiledInventoryLog': compiled_path.relative_to(root).as_posix(),
              'compiledInventoryLogSha256': 'sha256:' + hashlib.sha256(compiled_raw).hexdigest(),
              'children': children, 'logSha256': 'sha256:' + hashlib.sha256(merged).hexdigest(),
              'topLevelTests': len(inventory), 'subtests': 0, 'skipped': 0, 'databaseVersion': 170011,
              'requiredCases': len(inventory), 'passedRequiredCases': len(inventory),
              'cleanup': {'cleanupUncertain': False, 'parentDropped': True, 'droppedChildren': 0,
                          'alreadyAbsentChildren': 0, 'issues': []},
              'limits': ['Constructed tool fixture, never PostgreSQL acceptance.']}
    return directory, report, inventory


def change_matrix_child(root, report, change):
    """Keep constructed file hashes coherent so the child-state check is exercised."""
    item = report['children'][1]
    directory = root / item['reportDirectory']
    child_report = json.loads((directory / 'summary.json').read_text('utf-8'))
    child_report.update(change)
    stdout_raw = (save_child(directory, child_report) + '\n').encode('utf-8')
    (root / item['stdoutLog']).write_bytes(stdout_raw)
    item['stdoutSha256'] = 'sha256:' + hashlib.sha256(stdout_raw).hexdigest()
    item['reportSha256'] = 'sha256:' + hashlib.sha256((directory / 'summary.json').read_bytes()).hexdigest()


def failed_child_cleanup_fixture(root, tool):
    """A failed constructed Go case with independent ownership and certain cleanup."""
    _, matrix_report, _ = matrix_fixture(root, tool)
    item = matrix_report['children'][-1]
    directory = root / item['reportDirectory']
    raw = go_rows(go_event('run', 'TestZ'), go_event('fail', 'TestZ'), go_event('fail'))
    (directory / 'go-test.jsonl').write_bytes(raw)
    report = json.loads((directory / 'summary.json').read_text('utf-8'))
    report.update(status='FAIL', exitCode=1, childExitCode=1,
                  failedTests=['TestZ', PACKAGE], logSha256='sha256:' + hashlib.sha256(raw).hexdigest())
    stdout_raw = (save_child(directory, report) + '\n').encode('utf-8')
    stdout_path = root / item['stdoutLog']
    stdout_path.write_bytes(stdout_raw)
    result = {'process': tool.core.OwnedProcessResult(1, False, True, None),
              'child': tool.read_child_evidence(root, stdout_raw.decode('utf-8'), 1),
              'ownership': item['ownership'], 'ownershipPath': root / item['ownershipFile'],
              'stdoutPath': stdout_path, 'stdoutRaw': stdout_raw}
    return result, directory, report


class CoreMatrixTests(unittest.TestCase):
    def tool(self):
        path = ROOT / 'scripts/dreamecho_core_matrix.py'
        self.assertTrue(path.is_file(), 'Core matrix runner is missing')
        spec = importlib.util.spec_from_file_location('dreamecho_core_matrix_tests', path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = module
        spec.loader.exec_module(module)
        return module

    def test_short_patterns_partition_go_top_level_name_boundaries_exactly_once(self):
        tool = self.tool()
        patterns = tool.SHARD_PATTERNS
        self.assertEqual(len(patterns), 14)
        self.assertTrue(all(isinstance(pattern, str) and len(pattern) <= 128 for pattern in patterns))
        names = ('Test', 'TestA', 'TestC', 'TestCo', 'TestCor', 'TestCore', 'TestCoreA',
                 'TestCoreRouting', 'TestCorn', 'TestCork', 'TestAp', 'TestApa', 'TestAx', 'TestM', 'TestN', 'TestO', 'TestP', 'TestPr', 'TestPri', 'TestPrx',
                 'TestH', 'TestI', 'TestJ', 'TestPriv', 'TestPriva', 'TestPrivat', 'TestPrivate',
                 'TestPrivateP', 'TestPrivatePx', 'TestPrivatePe', 'TestPrivatePersona', 'TestPrivatePlaytest',
                 'TestZ', 'Test0', 'Test_', 'TestÉ', 'Test测试',
                 'Example', 'ExampleCore', 'ExampleCor', 'ExampleA', 'ExampleZ', 'Example_test', 'Example测试',
                 'Fuzz', 'FuzzCore', 'FuzzCo', 'FuzzA', 'FuzzZ', 'Fuzz_', 'Fuzz测试')
        for name in names:
            with self.subTest(name=name):
                owners = [index for index, pattern in enumerate(patterns) if re.search(pattern, name)]
                self.assertEqual(len(owners), 1, 'compiled top-level name must belong to exactly one shard')

    def test_scheduler_bounds_concurrency_and_all_waves(self):
        tool = self.tool()
        self.assertEqual(tool.MAX_CONCURRENT_SHARDS, 2)
        self.assertEqual(tool.ISOLATED_SHARDS, ('private_persona', 'b', 'f_profile', 'f_scope'))
        self.assertEqual(tool.SCHEDULER_WAVES, 9)
        self.assertGreaterEqual(tool.MATRIX_TIMEOUT_SECONDS, tool.DISCOVERY_TIMEOUT_SECONDS +
                                tool.SCHEDULER_WAVES * (tool.SHARD_WRAPPER_TIMEOUT_SECONDS +
                                                        tool.FALLBACK_CLEANUP_TIMEOUT_SECONDS))

    def test_scheduler_runs_sensitive_shards_sequentially_after_other_children_finish(self):
        tool = self.tool()
        from threading import Lock
        lock = Lock()
        active = set()
        completed = set()

        def run(index, output, control, environment):
            with lock:
                if tool.SHARD_NAMES[index] in tool.ISOLATED_SHARDS:
                    self.assertFalse(active)
                    offset = tool.ISOLATED_SHARDS.index(tool.SHARD_NAMES[index])
                    self.assertEqual(len(completed), len(tool.SHARD_NAMES) - len(tool.ISOLATED_SHARDS) + offset)
                active.add(index)
                self.assertLessEqual(len(active), tool.MAX_CONCURRENT_SHARDS)
            with lock:
                active.remove(index)
                completed.add(index)
            return {'index': index, 'process': tool.core.OwnedProcessResult(0, False, True, None)}

        with patch.object(tool, '_run_shard', side_effect=run):
            results = tool._run_children(Path('.'), Path('.'), {})
        self.assertEqual([result['index'] for result in results], list(range(len(tool.SHARD_NAMES))))
        self.assertEqual(len(completed), len(tool.SHARD_NAMES))

    def test_scheduler_does_not_launch_isolated_after_uncertain_process_tree(self):
        tool = self.tool()
        launched = []
        def run(index, output, control, environment):
            launched.append(tool.SHARD_NAMES[index])
            return {'process': tool.core.OwnedProcessResult(1, True, False, 'timeout')}
        with patch.object(tool, '_run_shard', side_effect=run):
            results = tool._run_children(Path('.'), Path('.'), {})
        self.assertEqual(len(results), len(tool.SHARD_NAMES) - len(tool.ISOLATED_SHARDS))
        self.assertTrue(set(launched).isdisjoint(tool.ISOLATED_SHARDS))

    def test_actual_go_compiled_names_are_executed_once_across_re2_patterns(self):
        """Real pure Go fixture; this does not execute or impersonate a database."""
        tool = self.tool()
        from scripts import dreamecho_d1_check as d1
        names = {'Test', 'TestA', 'TestC', 'TestCo', 'TestCor', 'TestCore', 'TestCoreRouting',
                 'TestCorn', 'TestBeta', 'TestFork', 'TestForkProfile', 'TestForkScope', 'TestAp', 'TestApa', 'TestAx', 'TestN', 'TestO', 'TestP', 'TestPr', 'TestPri', 'TestPrx', 'Test_', 'Test测试', 'TestÉ',
                 'TestH', 'TestImage', 'TestJ', 'TestPriv', 'TestPriva', 'TestPrivat', 'TestPrivate',
                 'TestPrivateP', 'TestPrivatePx', 'TestPrivatePersona', 'TestPrivatePlaytest',
                 'Example', 'ExampleCore', 'Example_test', 'Fuzz', 'FuzzCore', 'Fuzz_', 'Fuzz测试'}
        code = ['package fixture', 'import "testing"', 'func Core() {}']
        for name in sorted(names):
            if name.startswith('Test'):
                code.append(f'func {name}(t *testing.T) {{}}')
            elif name.startswith('Fuzz'):
                code.append(f'func {name}(f *testing.F) {{ f.Add("seed"); f.Fuzz(func(t *testing.T, s string) {{}}) }}')
            else:
                code.append(f'func {name}() {{\n // Output:\n}}')
        environment = d1.step_environment(d1.Step('matrix-tool-fixture', ()), dict(os.environ))
        environment.update(GOWORK='off', GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off',
                           GOCACHE=str(ROOT / 'work/d0-go-cache'),
                           GOMODCACHE=str(ROOT / 'work/d0-go-mod-cache'))
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            fixture = Path(temporary)
            (fixture / 'go.mod').write_text('module ' + PACKAGE + '\n\ngo 1.23\n', encoding='utf-8')
            (fixture / 'fixture_test.go').write_text('\n'.join(code) + '\n', encoding='utf-8')
            listed = subprocess.run(['go', 'test', '-list=.', '.'], cwd=fixture, env=environment,
                                    capture_output=True, timeout=30, check=False)
            self.assertEqual(listed.returncode, 0, listed.stderr.decode('utf-8', errors='replace'))
            compiled = {line for line in listed.stdout.decode('utf-8').splitlines()
                        if line.startswith(('Test', 'Example', 'Fuzz'))}
            self.assertEqual(compiled, names)
            started = []
            merged = b''
            for pattern in tool.SHARD_PATTERNS:
                child = subprocess.run(['go', 'test', '-count=1', '-json', '-run=' + pattern, '.'],
                                       cwd=fixture, env=environment, capture_output=True, timeout=30, check=False)
                self.assertEqual(child.returncode, 0, child.stderr.decode('utf-8', errors='replace'))
                merged += child.stdout
                events = [json.loads(line) for line in child.stdout.decode('utf-8').splitlines()]
                shard_started = [row['Test'] for row in events if row.get('Action') == 'run' and '/' not in row.get('Test', '/')]
                self.assertTrue(shard_started, f'RE2 shard selected no compiled names: {pattern}')
                started.extend(shard_started)
            self.assertCountEqual(started, compiled, 'real Go execution must partition the entire compiled list')
            expected = {(PACKAGE, name) for name in compiled}
            parsed = tool.analyze_go_events(merged, expected, expected)
            self.assertEqual(parsed['status'], 'PASS', parsed)
            self.assertEqual(parsed['testsRun'], len(compiled))

    def test_d1_passes_only_the_explicit_database_setting_to_the_exact_matrix_entrypoint(self):
        from scripts import dreamecho_d1_check as d1
        argv = (sys.executable, 'scripts/dreamecho_core_matrix.py', '--allow-disposable-database')
        environment = {'PATH': 'synthetic-tool-path',
                       'DREAMECHO_TEST_DATABASE_URL': 'synthetic-dedicated-loopback-setting',
                       'PGPASSWORD': 'synthetic-secret', 'OPENAI_API_KEY': 'synthetic-secret',
                       'DREAMECHO_CORE_TEST_DATABASE_URL': 'synthetic-secret'}
        admitted = d1.step_environment(d1.Step('postgres-core', argv), environment)
        self.assertEqual(admitted['DREAMECHO_TEST_DATABASE_URL'], environment['DREAMECHO_TEST_DATABASE_URL'])
        self.assertNotIn('synthetic-secret', json.dumps(admitted))
        for step in (d1.Step('unrelated', argv),
                     d1.Step('postgres-core', argv + ('--other',)),
                     d1.Step('postgres-core', ('different-python',) + argv[1:])):
            with self.subTest(step=step):
                self.assertNotIn('DREAMECHO_TEST_DATABASE_URL', d1.step_environment(step, environment))

    def test_compiled_inventory_partition_is_disjoint_complete_and_retains_package_identity(self):
        tool = self.tool()
        records = {(package, name) for package in (PACKAGE, PACKAGE + '/other')
                   for name in ('Test', 'TestCore', 'TestCor', 'TestA', 'TestZ', 'Test_', 'Test测试', 'Example', 'ExampleCore', 'Example_case', 'Fuzz', 'Fuzz测试')}
        parts = tool.partition_inventory(sorted(records))
        self.assertEqual(set(parts), set(tool.SHARD_NAMES))
        groups = list(parts.values())
        self.assertEqual(set().union(*groups), records)
        self.assertTrue(all(not first & second for i, first in enumerate(groups) for second in groups[i + 1:]))
        for package, name in records:
            owners = [key for key, pattern in zip(tool.SHARD_NAMES, tool.SHARD_PATTERNS) if re.search(pattern, name)]
            self.assertEqual(len(owners), 1)
            self.assertIn((package, name), parts[owners[0]])

    def test_compiled_inventory_rejects_duplicates_subtests_and_non_test_rows(self):
        tool = self.tool()
        for records in ([(PACKAGE, 'TestA'), (PACKAGE, 'TestA')],
                        [(PACKAGE, 'TestA/child')], [(PACKAGE, 'BenchmarkA')],
                        [('', 'TestA')], [(PACKAGE, '')]):
            with self.subTest(records=records):
                with self.assertRaises((ValueError, TypeError)):
                    tool.partition_inventory(records)

    def test_constructed_complete_events_bind_each_required_and_expected_identity(self):
        tool = self.tool()
        names = ('TestA', 'TestZ')
        required = {(PACKAGE, name) for name in names}
        result = tool.analyze_go_events(go_rows(*completed_events(names)), required, required)
        self.assertEqual(result['status'], 'PASS')
        self.assertEqual(result['testsRun'], len(required))
        self.assertEqual({(case['package'], case['test']) for case in result['cases']}, required)
        self.assertTrue(all(case['status'] == 'PASS' for case in result['cases']))

    def test_declarations_package_completion_or_unrun_passes_do_not_prove_execution(self):
        tool = self.tool()
        required = {(PACKAGE, 'TestA')}
        candidates = (b'TestA\n', go_rows(go_event('pass')),
                      go_rows(go_event('output', 'TestA'), go_event('pass')),
                      go_rows(go_event('pass', 'TestA'), go_event('pass')),
                      go_rows(go_event('run', 'TestA'), go_event('pass')))
        for raw in candidates:
            with self.subTest(raw=raw):
                self.assertEqual(tool.analyze_go_events(raw, required, required)['status'], 'FAIL')

    def test_missing_required_or_nonmandatory_compiled_case_fails_closed(self):
        tool = self.tool()
        required = {(PACKAGE, 'TestA')}
        expected = required | {(PACKAGE, 'TestOptional')}
        for raw in (go_rows(*completed_events(('TestOptional',))),
                    go_rows(*completed_events(('TestA',)))):
            with self.subTest(raw=raw):
                self.assertEqual(tool.analyze_go_events(raw, required, expected)['status'], 'FAIL')

    def test_required_subtest_needs_its_own_actual_run_and_pass_under_a_compiled_parent(self):
        tool = self.tool()
        required = {(PACKAGE, 'TestA/mandatory_boundary')}
        expected = {(PACKAGE, 'TestA')}
        raw = go_rows(go_event('run', 'TestA'), go_event('run', 'TestA/mandatory_boundary'),
                      go_event('pass', 'TestA/mandatory_boundary'), go_event('pass', 'TestA'), go_event('pass'))
        result = tool.analyze_go_events(raw, required, expected)
        self.assertEqual(result['status'], 'PASS')
        self.assertEqual(result['testsRun'], 1)
        self.assertEqual(result['subtests'], 1)
        parent_only = go_rows(*completed_events(('TestA',)))
        self.assertEqual(tool.analyze_go_events(parent_only, required, expected)['status'], 'FAIL')

    def test_duplicate_run_pass_and_cross_child_identity_cannot_be_collapsed(self):
        tool = self.tool()
        required = {(PACKAGE, 'TestA')}
        baseline = completed_events(('TestA',))
        for rows in (baseline[:1] + baseline,
                     baseline[:-1] + [go_event('pass', 'TestA')] + baseline[-1:],
                     baseline + baseline):
            with self.subTest(rows=rows):
                self.assertEqual(tool.analyze_go_events(go_rows(*rows), required, required)['status'], 'FAIL')

    def test_skipped_failed_malformed_or_interrupted_events_never_pass(self):
        tool = self.tool()
        required = {(PACKAGE, 'TestA')}
        candidates = [go_rows(go_event('run', 'TestA'), go_event(action, 'TestA'), go_event('pass'))
                      for action in ('skip', 'fail')]
        candidates += [go_rows(go_event('run', 'TestA'), go_event('pass', 'TestA')),
                       go_rows(*completed_events(('TestA',)), go_event('fail')),
                       go_rows(*completed_events(('TestA',)), go_event('run', 'TestA/interrupted')),
                       go_rows(*completed_events(('TestA',))) + b'{"Action":',
                       go_rows(*completed_events(('TestA',))) + b'\xff\n',
                       go_rows(*completed_events(('TestA',)), {'Action': 'pass', 'Package': []})]
        for raw in candidates:
            with self.subTest(raw=raw):
                self.assertEqual(tool.analyze_go_events(raw, required, required)['status'], 'FAIL')

    def test_a_skipped_subtest_or_unexpected_top_level_case_fails_closed(self):
        tool = self.tool()
        required = {(PACKAGE, 'TestA')}
        baseline = completed_events(('TestA',))
        skipped_subtest = [go_event('run', 'TestA/child'), go_event('skip', 'TestA/child')]
        unexpected = completed_events(('TestUnexpected',))
        for rows in (baseline[:-1] + skipped_subtest + baseline[-1:], baseline + unexpected):
            with self.subTest(rows=rows):
                self.assertEqual(tool.analyze_go_events(go_rows(*rows), required, required)['status'], 'FAIL')

    def test_child_evidence_requires_the_same_actual_log_summary_and_marker(self):
        tool = self.tool()
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            root = Path(temporary)
            directory, report = child_fixture(root)
            marker = save_child(directory, report)
            self.assertEqual(tool.read_child_evidence(root, marker, 0)['status'], 'PASS')
            self.assertEqual(tool.read_child_evidence(root, marker, 1)['status'], 'FAIL')
            self.assertEqual(tool.read_child_evidence(root, marker + '\n' + marker, 0)['status'], 'FAIL')
            (directory / 'go-test.jsonl').write_bytes(b'changed after summary was written')
            self.assertEqual(tool.read_child_evidence(root, marker, 0)['status'], 'FAIL')

    def test_timeout_incomplete_tree_or_uncertain_owned_cleanup_rejects_even_passing_events(self):
        tool = self.tool()
        changes = ({'timedOut': True}, {'childExitCode': 124}, {'processTreeStopped': False},
                   {'executionComplete': False}, {'incompleteTests': [PACKAGE + '::TestA']},
                   {'processTimeoutSeconds': 421}, {'goPackageTimeoutSeconds': 391},
                   {'cleanup': {'cleanupUncertain': True, 'parentDropped': True, 'issues': ['unknown_owner']}},
                   {'cleanup': {'cleanupUncertain': False, 'parentDropped': False, 'issues': []}},
                   {'cleanup': {'cleanupUncertain': False, 'parentDropped': True, 'issues': ['unverified_fixture']}})
        for change in changes:
            with self.subTest(change=change), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report = child_fixture(root)
                report.update(change)
                self.assertEqual(tool.read_child_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_missing_or_contradictory_child_files_do_not_become_complete_evidence(self):
        tool = self.tool()
        for mode in ('missing_summary', 'missing_log', 'summary_mismatch', 'duplicate_pass_with_matching_hash'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report = child_fixture(root)
                marker = save_child(directory, report)
                if mode == 'missing_summary':
                    (directory / 'summary.json').unlink()
                elif mode == 'missing_log':
                    (directory / 'go-test.jsonl').unlink()
                elif mode == 'summary_mismatch':
                    save_child(directory, dict(report, durationSeconds=99))
                else:
                    raw = go_rows(*completed_events(('TestA',)), go_event('pass', 'TestA'))
                    (directory / 'go-test.jsonl').write_bytes(raw)
                    report['logSha256'] = 'sha256:' + hashlib.sha256(raw).hexdigest()
                    marker = save_child(directory, report)
                self.assertEqual(tool.read_child_evidence(root, marker, 0)['status'], 'FAIL')

    def test_child_report_paths_cannot_escape_the_owned_evidence_tree(self):
        tool = self.tool()
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            root = Path(temporary)
            directory, report = child_fixture(root)
            for path in ('../outside', 'work/constructed-child', str(root.parent),
                         'outputs/dreamecho-d1/verification/core/../constructed-child'):
                with self.subTest(path=path):
                    changed = dict(report, reportDirectory=path)
                    self.assertEqual(tool.read_child_evidence(root, save_child(directory, changed), 0)['status'], 'FAIL')

    def test_child_log_summary_and_stdout_reads_enforce_bounded_sizes(self):
        tool = self.tool()
        for constant in ('MAX_GO_LOG_BYTES', 'MAX_SUMMARY_BYTES', 'MAX_STDOUT_BYTES'):
            with self.subTest(constant=constant), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report = child_fixture(root)
                marker = save_child(directory, report)
                with patch.object(tool, constant, 8):
                    self.assertEqual(tool.read_child_evidence(root, marker, 0)['status'], 'FAIL')

    def test_actual_reparse_ancestors_are_rejected_for_reports_and_sources(self):
        tool = self.tool()
        from scripts import dreamecho_d1_check as d1
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            folder = Path(temporary)
            root, outside = folder / 'workspace', folder / 'outside'
            root.mkdir()
            directory, report = child_fixture(outside)
            marker = save_child(directory, report)
            report_link = root / 'outputs/dreamecho-d1/verification/core'
            report_link.parent.mkdir(parents=True)
            source_link = root / 'scripts'
            source_target = outside / 'sources'
            source_target.mkdir()
            (source_target / 'outside.py').write_text('outside = True\n', encoding='utf-8')
            links = ((report_link, directory.parent), (source_link, source_target))
            created = []
            try:
                for link, target in links:
                    if os.name == 'nt':
                        subprocess.run(['cmd.exe', '/c', 'mklink', '/J', str(link), str(target)],
                                       creationflags=subprocess.CREATE_NO_WINDOW, capture_output=True, check=True)
                        self.assertTrue(link.is_junction())
                    else:
                        link.symlink_to(target, target_is_directory=True)
                    created.append(link)
                self.assertEqual(tool.read_child_evidence(root, marker, 0)['status'], 'FAIL')
                with self.assertRaises(ValueError):
                    d1.source_inventory(root)
            finally:
                for link in reversed(created):
                    if os.name == 'nt':
                        os.rmdir(link)  # Remove only this verified test junction, never the target.
                    else:
                        link.unlink()

    def test_constructed_matrix_revalidates_all_children_and_complete_actual_execution(self):
        tool = self.tool()
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            root = Path(temporary)
            directory, report, required = matrix_fixture(root, tool)
            with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                result = tool.read_matrix_evidence(root, save_child(directory, report), 0)
            self.assertEqual(result['status'], 'PASS', result)
            self.assertEqual(result['independentDatabases'], len(tool.SHARD_NAMES))
            self.assertEqual(result['requiredCases'], len(required))
            self.assertEqual(result['passedRequiredCases'], len(required))

    def test_matrix_requires_every_child_and_rejects_a_failure_in_every_partition(self):
        tool = self.tool()
        for index in range(len(tool.SHARD_NAMES)):
            for failure in ('missing', 'process_failure', 'shared_database'):
                with self.subTest(index=index, failure=failure), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                    root = Path(temporary)
                    directory, report, required = matrix_fixture(root, tool)
                    if failure == 'missing':
                        report['children'].pop(index)
                    elif failure == 'process_failure':
                        report['children'][index]['runnerProcess']['exitCode'] = 1
                    else:
                        item = report['children'][index]
                        other = report['children'][(index + 1) % len(tool.SHARD_NAMES)]['ownership']
                        item['ownership'].update(databaseName=other['databaseName'], databaseOID=other['databaseOID'],
                                                 fixtureRegistry=other['fixtureRegistry'])
                        raw = json.dumps(item['ownership']).encode('utf-8')
                        (root / item['ownershipFile']).write_bytes(raw)
                        item['ownershipSha256'] = 'sha256:' + hashlib.sha256(raw).hexdigest()
                    with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                        self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_matrix_rejects_one_failed_timed_out_incomplete_or_uncertain_child(self):
        tool = self.tool()
        changes = ({'status': 'FAIL', 'exitCode': 1, 'childExitCode': 7},
                   {'timedOut': True}, {'executionComplete': False},
                   {'cleanup': {'cleanupUncertain': True, 'parentDropped': False, 'issues': ['unknown_owner']}})
        for change in changes:
            with self.subTest(change=change), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report, required = matrix_fixture(root, tool)
                change_matrix_child(root, report, change)
                with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                    self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_matrix_ownership_receipts_require_distinct_exact_owned_database_identities(self):
        tool = self.tool()
        for mode in ('same_database', 'same_oid', 'wrong_registry', 'invalid_name', 'missing_nonce'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report, required = matrix_fixture(root, tool)
                first, second = (item['ownership'] for item in report['children'][:2])
                if mode == 'same_database':
                    second.update(databaseName=first['databaseName'], fixtureRegistry=first['fixtureRegistry'])
                elif mode == 'same_oid':
                    second['databaseOID'] = first['databaseOID']
                elif mode == 'wrong_registry':
                    second['fixtureRegistry'] = first['fixtureRegistry']
                elif mode == 'invalid_name':
                    second['databaseName'] = 'unowned_business_database'
                else:
                    del second['nonce']
                ownership_path = root / report['children'][1]['ownershipFile']
                ownership_raw = json.dumps(second).encode('utf-8')
                ownership_path.write_bytes(ownership_raw)
                report['children'][1]['ownershipSha256'] = 'sha256:' + hashlib.sha256(ownership_raw).hexdigest()
                with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                    self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_matrix_actual_ownership_files_must_match_hash_phase_and_owned_control_path(self):
        tool = self.tool()
        for mode in ('manifest_replaced', 'wrong_control_parent', 'wrong_phase'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report, required = matrix_fixture(root, tool)
                item = report['children'][1]
                ownership_path = root / item['ownershipFile']
                if mode == 'manifest_replaced':
                    ownership_path.write_bytes(b'{}')
                elif mode == 'wrong_control_parent':
                    changed = root / 'work/core-matrix-control/different-run' / ownership_path.name
                    changed.parent.mkdir(parents=True)
                    changed.write_bytes(ownership_path.read_bytes())
                    item['ownershipFile'] = changed.relative_to(root).as_posix()
                else:
                    item['ownership']['phase'] = 'before_go'
                    raw = json.dumps(item['ownership']).encode('utf-8')
                    ownership_path.write_bytes(raw)
                    item['ownershipSha256'] = 'sha256:' + hashlib.sha256(raw).hexdigest()
                with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                    self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_matrix_outer_owned_child_process_must_finish_successfully_and_stop_its_tree(self):
        tool = self.tool()
        for change in ({'exitCode': 7}, {'timedOut': True}, {'processTreeStopped': False},
                       {'failureKind': 'timeout'}, {'timeoutSeconds': 441}):
            with self.subTest(change=change), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report, required = matrix_fixture(root, tool)
                report['children'][1]['runnerProcess'].update(change)
                with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                    self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_matrix_compiled_only_cases_and_missing_compiled_identities_never_pass(self):
        tool = self.tool()
        for mode in ('declared_but_unrun', 'executed_but_undeclared'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report, required = matrix_fixture(root, tool)
                inventory_path = root / report['inventoryFile']
                inventory = json.loads(inventory_path.read_bytes())
                if mode == 'declared_but_unrun':
                    inventory.append([PACKAGE, 'TestOptional'])
                else:
                    inventory.pop()
                raw = json.dumps(inventory).encode('utf-8')
                inventory_path.write_bytes(raw)
                report['inventorySha256'] = 'sha256:' + hashlib.sha256(raw).hexdigest()
                compiled_raw = compiled_inventory_rows(inventory)
                (root / report['compiledInventoryLog']).write_bytes(compiled_raw)
                report['compiledInventoryLogSha256'] = 'sha256:' + hashlib.sha256(compiled_raw).hexdigest()
                with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required):
                    self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_matrix_rejects_replaced_merged_log_and_escaping_child_stdout(self):
        tool = self.tool()
        for mode in ('merged_replaced', 'escaping_child_stdout', 'oversized_inventory'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                directory, report, required = matrix_fixture(root, tool)
                if mode == 'merged_replaced':
                    raw = go_rows(*completed_events(('TestA', 'TestZ')))
                    (directory / 'go-test.jsonl').write_bytes(raw)
                    report['logSha256'] = 'sha256:' + hashlib.sha256(raw).hexdigest()
                elif mode == 'escaping_child_stdout':
                    report['children'][1]['stdoutLog'] = '../outside.log'
                with patch.object(tool.core, 'REQUIRED_CORE_TESTS', required), \
                        patch.object(tool, 'MAX_INVENTORY_BYTES', 8 if mode == 'oversized_inventory' else tool.MAX_INVENTORY_BYTES):
                    self.assertEqual(tool.read_matrix_evidence(root, save_child(directory, report), 0)['status'], 'FAIL')

    def test_failed_test_with_bound_certain_cleanup_reuses_proof_and_remains_failed(self):
        tool = self.tool()
        read_cleanup = getattr(tool, 'read_child_cleanup_evidence', None)
        self.assertTrue(callable(read_cleanup), 'independent cleanup proof reader is missing')
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            root = Path(temporary)
            result, _, report = failed_child_cleanup_fixture(root, tool)
            proof = read_cleanup(root, result['stdoutRaw'].decode('utf-8'), 1,
                                 result['ownershipPath'], result['ownership'])
            self.assertEqual(proof['status'], 'PASS', proof)
            self.assertEqual(proof['testStatus'], 'FAIL')
            self.assertEqual(proof['cleanup'], report['cleanup'])
            self.assertEqual(proof['ownership'], result['ownership'])
            self.assertEqual(result['child']['status'], 'FAIL')
            # Invalid libpq syntax guarantees an erroneous fallback cannot connect.
            # There is no database mock: valid proof must return before using this value.
            with patch.object(tool, 'ROOT', root):
                reused = tool._fallback_cleanup(result, 'tool-fixture-without-connection-fields')
            self.assertEqual(reused, report['cleanup'])
            self.assertEqual(result['child']['status'], 'FAIL', 'cleanup success cannot promote test acceptance')

    def test_failed_cleanup_proof_rejects_missing_or_changed_evidence(self):
        tool = self.tool()
        read_cleanup = getattr(tool, 'read_child_cleanup_evidence', None)
        self.assertTrue(callable(read_cleanup), 'independent cleanup proof reader is missing')
        for mode in ('missing_summary', 'missing_log', 'missing_marker', 'missing_ownership',
                     'changed_log', 'changed_summary', 'changed_ownership'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                result, directory, report = failed_child_cleanup_fixture(root, tool)
                text = result['stdoutRaw'].decode('utf-8')
                if mode == 'missing_summary':
                    (directory / 'summary.json').unlink()
                elif mode == 'missing_log':
                    (directory / 'go-test.jsonl').unlink()
                elif mode == 'missing_marker':
                    text = 'constructed child failed without a structured result\n'
                elif mode == 'missing_ownership':
                    result['ownershipPath'].unlink()
                elif mode == 'changed_log':
                    changed_raw = go_rows({'Action': 'output', 'Package': PACKAGE, 'Output': 'changed valid diagnostic\n'},
                                          go_event('run', 'TestZ'), go_event('fail', 'TestZ'), go_event('fail'))
                    (directory / 'go-test.jsonl').write_bytes(changed_raw)
                elif mode == 'changed_summary':
                    save_child(directory, dict(report, databaseVersion=170012))
                else:
                    changed = dict(result['ownership'], ownerOID=99)
                    result['ownershipPath'].write_text(json.dumps(changed), encoding='utf-8')
                proof = read_cleanup(root, text, 1, result['ownershipPath'], result['ownership'])
                self.assertEqual(proof['status'], 'FAIL')

    def test_failed_cleanup_proof_rejects_uncertain_cleanup_and_owner_report_mismatch(self):
        tool = self.tool()
        read_cleanup = getattr(tool, 'read_child_cleanup_evidence', None)
        self.assertTrue(callable(read_cleanup), 'independent cleanup proof reader is missing')
        for mode in ('uncertain', 'not_dropped', 'cleanup_issues', 'wrong_owner_report',
                     'wrong_phase', 'owner_memory_mismatch', 'escaping_owner_path'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                result, directory, report = failed_child_cleanup_fixture(root, tool)
                if mode == 'uncertain':
                    report['cleanup']['cleanupUncertain'] = True
                elif mode == 'not_dropped':
                    report['cleanup']['parentDropped'] = False
                elif mode == 'cleanup_issues':
                    report['cleanup']['issues'] = ['unverified_fixture']
                elif mode == 'wrong_owner_report':
                    result['ownership']['reportDirectory'] = 'outputs/dreamecho-d1/verification/core/unrelated'
                elif mode == 'wrong_phase':
                    result['ownership']['phase'] = 'before_go'
                elif mode == 'owner_memory_mismatch':
                    result['ownership'] = dict(result['ownership'], ownerOID=99)
                else:
                    result['ownershipPath'] = root.parent / 'outside-owner.json'
                if mode in ('wrong_owner_report', 'wrong_phase'):
                    result['ownershipPath'].write_text(json.dumps(result['ownership']), encoding='utf-8')
                text = save_child(directory, report)
                proof = read_cleanup(root, text, 1, result['ownershipPath'], result['ownership'])
                self.assertEqual(proof['status'], 'FAIL')

    def test_failed_cleanup_proof_rejects_forged_execution_counts_duplicates_and_timeouts(self):
        tool = self.tool()
        read_cleanup = getattr(tool, 'read_child_cleanup_evidence', None)
        self.assertTrue(callable(read_cleanup), 'independent cleanup proof reader is missing')
        for mode in ('forged_pass', 'wrong_count', 'duplicate_terminal', 'skipped', 'timed_out', 'incomplete'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
                root = Path(temporary)
                result, directory, report = failed_child_cleanup_fixture(root, tool)
                if mode == 'forged_pass':
                    report.update(status='PASS', exitCode=0, childExitCode=0, failedTests=[])
                elif mode == 'wrong_count':
                    report['topLevelTests'] = 2
                elif mode == 'timed_out':
                    report.update(timedOut=True, executionComplete=False)
                elif mode == 'incomplete':
                    report.update(executionComplete=False, incompleteTests=[PACKAGE + '::TestZ'])
                else:
                    if mode == 'duplicate_terminal':
                        raw = go_rows(go_event('run', 'TestZ'), go_event('fail', 'TestZ'),
                                      go_event('fail', 'TestZ'), go_event('fail'))
                        report.update(topLevelTests=2, failedTests=['TestZ', 'TestZ', PACKAGE])
                    else:
                        raw = go_rows(go_event('run', 'TestZ'), go_event('skip', 'TestZ'), go_event('pass'))
                        report['skipped'] = 1
                    (directory / 'go-test.jsonl').write_bytes(raw)
                    report['logSha256'] = 'sha256:' + hashlib.sha256(raw).hexdigest()
                proof = read_cleanup(root, save_child(directory, report), 1,
                                     result['ownershipPath'], result['ownership'])
                self.assertEqual(proof['status'], 'FAIL')


if __name__ == '__main__':
    unittest.main()
