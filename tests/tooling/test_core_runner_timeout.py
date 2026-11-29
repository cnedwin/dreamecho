"""Runner lifecycle tests; process and synthetic evidence are not product acceptance."""
from __future__ import annotations

from contextlib import redirect_stdout
import io
import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import threading
import time
import unittest
from unittest.mock import patch

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT))
from scripts import dreamecho_core_check as core


class CoreRunnerTimeoutTests(unittest.TestCase):
    def test_actual_replaced_registry_ancestor_junction_is_rejected_before_sql(self):
        class NoSQL:
            calls = 0
            def execute(self, *args):
                self.calls += 1
                raise AssertionError('unsafe registry reached database cleanup')
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            folder = Path(temporary)
            workspace, outside = folder / 'workspace', folder / 'outside'
            workspace.mkdir()
            (outside / 'receipts').mkdir(parents=True)
            link = workspace / 'replaced-ancestor'
            if os.name == 'nt':
                subprocess.run(['cmd.exe', '/c', 'mklink', '/J', str(link), str(outside)],
                               creationflags=subprocess.CREATE_NO_WINDOW, capture_output=True, check=True)
                self.assertTrue(link.is_junction())
            else:
                link.symlink_to(outside, target_is_directory=True)
            try:
                catalog = NoSQL()
                with patch.object(core, 'ROOT', workspace):
                    result = core.cleanup_fixture_databases(catalog, 'parent', 71, 23, link / 'receipts', 'a' * 64)
                self.assertTrue(result['cleanupUncertain'])
                self.assertEqual(result['issues'], ['invalid_fixture_registry'])
                self.assertEqual(catalog.calls, 0)
            finally:
                if os.name == 'nt':
                    os.rmdir(link)  # Remove only this verified junction, never its target.
                else:
                    link.unlink()

    def test_actual_stalled_loopback_connect_is_bounded_inside_cleanup_budget(self):
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            registry = Path(temporary)
            listener = socket.socket()
            listener.bind(('127.0.0.1', 0))
            listener.listen(1)
            listener.settimeout(.1)
            stop, accepted = threading.Event(), threading.Event()
            def stall():
                connection = None
                try:
                    while not stop.is_set():
                        try:
                            connection, _ = listener.accept()
                            accepted.set()
                            stop.wait(5)
                            return
                        except socket.timeout:
                            continue
                finally:
                    if connection is not None:
                        connection.close()
            thread = threading.Thread(target=stall)
            thread.start()
            try:
                started = time.monotonic()
                result = core.cleanup_owned_databases(f'host=127.0.0.1 port={listener.getsockname()[1]} dbname=postgres user=timeout_probe', 'parent', 71, 23, registry, 'a' * 64, budget_seconds=2.4)
                elapsed = time.monotonic() - started
                self.assertTrue(accepted.is_set(), 'real TCP startup wait was not exercised')
                self.assertLess(elapsed, 4)
                self.assertTrue(result['cleanupUncertain'])
                self.assertFalse(result['parentDropped'])
            finally:
                stop.set()
                thread.join(timeout=2)
                listener.close()

    def test_deadline_expiring_during_set_prevents_parent_drop(self):
        class Cursor:
            def fetchone(self):
                return (71, 23)
        now = [0.0]
        class Catalog:
            sets = 0
            drops = 0
            def execute(self, query, params=()):
                if isinstance(query, str) and query.startswith('SELECT set_config'):
                    self.sets += 1
                    if self.sets == 2:
                        now[0] = 11.0
                elif not isinstance(query, str):
                    self.drops += 1
                return Cursor()
        with tempfile.TemporaryDirectory(dir=ROOT / 'work') as temporary:
            catalog = Catalog()
            with patch.object(core.time, 'monotonic', side_effect=lambda: now[0]):
                result = core.cleanup_fixture_databases(catalog, 'parent', 71, 23, Path(temporary), 'a' * 64, deadline=10)
            self.assertEqual(catalog.sets, 2)
            self.assertEqual(catalog.drops, 0)
            self.assertTrue(result['cleanupUncertain'])
            self.assertFalse(result['parentDropped'])
            self.assertIn('fixture_cleanup_time_budget_exceeded', result['issues'])

    def test_cleanup_requires_complete_matching_receipts_and_never_sweeps_prefix(self):
        class Cursor:
            def __init__(self, row=None):
                self.row = row
            def fetchone(self):
                return self.row
        class Catalog:
            def __init__(self, child):
                self.databases = {'dreamecho_parent': (71, 23), 'same_prefix_child': child, 'same_prefix_foreign': (73, 23)}
                self.dropped = []
            def execute(self, query, params=()):
                if isinstance(query, str):
                    if query.startswith('SET ') or query.startswith('SELECT set_config'):
                        return Cursor()
                    return Cursor(self.databases.get(params[0]))
                rendered = query.as_string()
                names = [name for name in self.databases if rendered == 'DROP DATABASE "' + name + '" WITH (FORCE)']
                if len(names) != 1:
                    raise AssertionError('database drop was not an exact catalog identity: ' + rendered)
                name = names[0]
                self.dropped.append(name)
                del self.databases[name]
                return Cursor()
        nonce = 'a' * 64
        for mode in ('complete', 'pending_only', 'missing_intent', 'wrong_oid', 'wrong_owner', 'wrong_nonce', 'boolean_oid'):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as temporary:
                registry = Path(temporary)
                pending = dict(kind='dreamecho.core-test.fixture-intent.v1', name='same_prefix_child', parentName='dreamecho_parent', parentOID=71, nonce=nonce)
                complete = dict(pending, kind='dreamecho.core-test.fixture.v1', actualOID=72)
                if mode == 'wrong_oid':
                    complete['actualOID'] = 74
                if mode == 'wrong_nonce':
                    complete['nonce'] = 'b' * 64
                if mode == 'boolean_oid':
                    complete['actualOID'] = True
                if mode != 'missing_intent':
                    (registry / 'same_prefix_child.pending.json').write_text(json.dumps(pending), encoding='utf-8')
                if mode != 'pending_only':
                    (registry / 'same_prefix_child.complete.json').write_text(json.dumps(complete), encoding='utf-8')
                catalog = Catalog((72, 24 if mode == 'wrong_owner' else 23))
                with patch.object(core, 'ROOT', registry.parent):
                    result = core.cleanup_fixture_databases(catalog, 'dreamecho_parent', 71, 23, registry, nonce)
                self.assertEqual(result['cleanupUncertain'], mode != 'complete')
                self.assertEqual('same_prefix_child' in catalog.dropped, mode == 'complete')
                self.assertIn('same_prefix_foreign', catalog.databases)
                self.assertTrue(result['parentDropped'])

    def test_windows_assignment_failure_never_releases_the_child_command(self):
        if os.name != 'nt':
            return  # POSIX creates its private session atomically at Popen.
        with tempfile.TemporaryDirectory() as temporary:
            folder = Path(temporary)
            marker = folder / 'must-not-start'
            command = f'from pathlib import Path;Path({str(marker)!r}).write_text("escaped")'
            with (folder / 'process.log').open('wb') as log, patch.object(core._WindowsJob, 'assign', side_effect=OSError('deliberate assignment failure')):
                result = core.run_owned_process([sys.executable, '-c', command], ROOT, dict(os.environ), log, 1)
            self.assertEqual(result.returncode, 1)
            self.assertTrue(result.tree_stopped)
            self.assertFalse(marker.exists())

    def test_actual_timeout_stops_owned_grandchild_and_preserves_unrelated_process(self):
        with tempfile.TemporaryDirectory() as temporary:
            folder = Path(temporary)
            heartbeat = folder / 'owned-heartbeat'
            ready = folder / 'owned-pid'
            grandchild = ('import os,pathlib,time;'
                          f'pathlib.Path({str(ready)!r}).write_text(str(os.getpid()));'
                          f'p=pathlib.Path({str(heartbeat)!r});'
                          '\nwhile True:\n p.write_text(str(time.monotonic())); time.sleep(.02)')
            command = ('import subprocess,sys,time;'
                       f'subprocess.Popen([sys.executable,"-c",{grandchild!r}]);time.sleep(30)')
            unrelated = subprocess.Popen([sys.executable, '-c', 'import time;time.sleep(30)'])
            try:
                with (folder / 'process.log').open('wb') as log:
                    result = core.run_owned_process([sys.executable, '-c', command], ROOT, dict(os.environ), log, 1.5)
                self.assertTrue(ready.is_file(), 'real grandchild must have run before timeout')
                self.assertEqual(result.returncode, 124)
                self.assertTrue(result.timed_out)
                self.assertTrue(result.tree_stopped)
                self.assertEqual(result.error_kind, 'timeout')
                before = heartbeat.read_bytes()
                time.sleep(.15)
                self.assertEqual(heartbeat.read_bytes(), before, 'owned grandchild kept writing after runner timeout')
                self.assertIsNone(unrelated.poll(), 'an unrelated same-executable process was terminated')
            finally:
                unrelated.terminate()
                unrelated.wait(timeout=5)

    def test_success_also_closes_a_lingering_owned_grandchild(self):
        with tempfile.TemporaryDirectory() as temporary:
            folder = Path(temporary)
            marker = folder / 'late-write'
            child = f'import pathlib,time;time.sleep(.8);pathlib.Path({str(marker)!r}).write_text("orphan")'
            command = f'import subprocess,sys;subprocess.Popen([sys.executable,"-c",{child!r}])'
            with (folder / 'process.log').open('wb') as log:
                result = core.run_owned_process([sys.executable, '-c', command], ROOT, dict(os.environ), log, 5)
            self.assertEqual(result.returncode, 0)
            self.assertFalse(result.timed_out)
            self.assertTrue(result.tree_stopped)
            time.sleep(.9)
            self.assertFalse(marker.exists(), 'successful wrapper left its owned grandchild alive')

    def test_timeout_has_structured_failure_and_retains_partial_execution_hash(self):
        import psycopg
        class Cursor:
            def fetchone(self):
                return (71, 23)
        class Connection:
            class Info:
                server_version = 170011
            info = Info()
            def __enter__(self):
                return self
            def __exit__(self, *args):
                pass
            def execute(self, *args):
                return Cursor()
            def commit(self):
                pass
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary).resolve()
            raw = b'{"Action":"run","Package":"p","Test":"TestDone"}\n{"Action":"pass","Package":"p","Test":"TestDone"}\n{"Action":"run","Package":"p","Test":"TestInterrupted"}\n'
            stopped = []
            def timeout(argv, cwd, env, log, seconds):
                self.assertEqual(seconds, 420)
                self.assertIn('-timeout=390s', argv)
                self.assertTrue(Path(env['DREAMECHO_CORE_FIXTURE_RECEIPTS']).is_dir())
                log.write(raw)
                stopped.append(True)
                return core.OwnedProcessResult(124, True, True, 'timeout')
            def cleanup(*args, **kwargs):
                self.assertEqual(stopped, [True], 'database cleanup ran before owned process termination')
                return {'cleanupUncertain': False, 'parentDropped': True}
            with patch.object(core, 'ROOT', root), patch.object(sys, 'argv', ['runner', '--allow-disposable-database']), \
                    patch.dict(os.environ, {'DREAMECHO_TEST_DATABASE_URL': 'host=127.0.0.1 dbname=postgres'}), \
                    patch.object(psycopg, 'connect', return_value=Connection()), patch.object(core, 'prepare_plan'), \
                    patch.object(core, 'apply_migrations'), patch.object(core, 'run_owned_process', side_effect=timeout), \
                    patch.object(core, 'cleanup_fixture_databases', side_effect=cleanup), redirect_stdout(io.StringIO()) as output:
                self.assertEqual(core.main(), 1)
            reports = list(root.glob('outputs/dreamecho-d1/verification/core/*/summary.json'))
            self.assertEqual(len(reports), 1)
            report = json.loads(reports[0].read_text('utf-8'))
            self.assertEqual(report['status'], 'FAIL')
            self.assertEqual(report['exitCode'], 1)
            self.assertEqual(report['childExitCode'], 124)
            self.assertTrue(report['timedOut'])
            self.assertTrue(report['processTreeStopped'])
            self.assertEqual(report['topLevelTests'], 1)
            self.assertFalse(report['executionComplete'])
            self.assertEqual(report['incompleteTests'], ['p::TestInterrupted'])
            self.assertEqual(report['logSha256'], 'sha256:' + core.hashlib.sha256(raw).hexdigest())
            self.assertIn('DREAMECHO_CORE_RESULT=', output.getvalue())
            self.assertNotIn('Traceback', output.getvalue())


if __name__ == '__main__':
    unittest.main()
