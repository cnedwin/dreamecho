import importlib.util
import json
import tempfile
import unittest
from pathlib import Path

path = Path(__file__).resolve().parents[1] / 'dreamecho_experiment.py'
spec = importlib.util.spec_from_file_location('dreamecho_experiment', path)
m = importlib.util.module_from_spec(spec)
spec.loader.exec_module(m)

class LauncherTests(unittest.TestCase):
    def test_environment_strips_credentials_and_selects_opt_in(self):
        env = m.child_environment({'PATH':'P','SystemRoot':'R','OPENAI_API_KEY':'secret','DATABASE_URL':'external','PGHOST':'other','AWS_SECRET_ACCESS_KEY':'secret','DREAMECHO_OTHER':'bad'}, Path('control'))
        self.assertEqual(env['PATH'], 'P')
        self.assertEqual(env['DREAMECHO_MAIN_JOURNEY_BROWSER'], '1')
        self.assertEqual(env['DREAMECHO_LOCAL_EXPERIMENT_SESSION'], '1')
        self.assertNotIn('OPENAI_API_KEY', env)
        self.assertNotIn('DATABASE_URL', env)
        self.assertNotIn('PGHOST', env)
        self.assertNotIn('AWS_SECRET_ACCESS_KEY', env)
        self.assertNotIn('DREAMECHO_OTHER', env)
    def test_stop_requires_owned_exact_manifest_and_never_overwrites(self):
        with tempfile.TemporaryDirectory() as tmp:
            root=Path(tmp); run=root/('experiment-'+'a'*32);run.mkdir()
            m.write_owner(run)
            active={'nonce':'b'*48,'desktopStudio':'http://127.0.0.1:1234','desktopReviewer':'http://127.0.0.1:1235','mobilePlayer':'http://127.0.0.1:1236'}
            (run/'active.json').write_text(json.dumps(active), encoding='utf-8')
            m.signal_stop(root,run)
            self.assertEqual((run/'done.signal').read_text(),active['nonce'])
            with self.assertRaises(FileExistsError):m.signal_stop(root,run)
            with self.assertRaises(ValueError):m.signal_stop(root,root)
    def test_manifest_rejects_foreign_urls_and_missing_nonce(self):
        with self.assertRaises(ValueError):m.validate_manifest({'nonce':'b'*48,'desktopStudio':'http://evil:1','desktopReviewer':'http://127.0.0.1:2','mobilePlayer':'http://127.0.0.1:3'})
        with self.assertRaises(ValueError):m.validate_manifest({})

if __name__ == '__main__':unittest.main()

class StartupCancellationTests(unittest.TestCase):
    def setUp(self):
        self.temp=tempfile.TemporaryDirectory(); self.addCleanup(self.temp.cleanup)
        self.root=Path(self.temp.name); self.control=self.root/('experiment-'+'c'*32);self.control.mkdir();m.write_owner(self.control)
    def test_cancel_before_active_and_wait_for_owned_child(self):
        class Child:
            def __init__(self): self.n=0
            def poll(self):
                self.n+=1
                return 0 if self.n>2 else None
        child=Child();m.cancel_and_join(child,self.root,self.control,wait_seconds=1,sleep=lambda _:None)
        self.assertEqual((self.control/'cancel.request').read_text(),m.CANCEL_TEXT)
        self.assertGreaterEqual(child.n,3)
    def test_cancel_race_after_active_sends_exact_nonce(self):
        active={'nonce':'d'*48,'desktopStudio':'http://127.0.0.1:1011','desktopReviewer':'http://127.0.0.1:1012','mobilePlayer':'http://127.0.0.1:1013'}
        (self.control/'active.json').write_text(json.dumps(active))
        class Child:
            def __init__(self):self.n=0
            def poll(self):self.n+=1;return 0 if self.n>1 else None
        m.cancel_and_join(Child(),self.root,self.control,wait_seconds=1,sleep=lambda _:None)
        self.assertEqual((self.control/'done.signal').read_text(),active['nonce'])
    def test_timeout_reports_owned_child_still_running(self):
        class Child:
            def poll(self):return None
        with self.assertRaises(TimeoutError):m.cancel_and_join(Child(),self.root,self.control,wait_seconds=0,sleep=lambda _:None)
    def test_invalid_owner_does_not_signal(self):
        (self.control/'owner.json').write_text('{}')
        class Child:
            def poll(self):return None
        with self.assertRaises(ValueError):m.cancel_and_join(Child(),self.root,self.control,wait_seconds=0,sleep=lambda _:None)
        self.assertFalse((self.control/'cancel.request').exists())
    def test_runner_cooperative_check_is_exact(self):
        m.check_cancel_request(self.root,self.control)
        (self.control/'cancel.request').write_text('foreign')
        with self.assertRaises(ValueError):m.check_cancel_request(self.root,self.control)
        (self.control/'cancel.request').write_text(m.CANCEL_TEXT)
        with self.assertRaisesRegex(RuntimeError,'owned cleanup'):m.check_cancel_request(self.root,self.control)
    def test_runner_waits_for_owned_postmaster_before_cancel_check(self):
        source=(m.ROOT/'work/full-code-wave/author-v2-db-preflight/run_owned_postgres.py').read_text(encoding='utf-8')
        start=source.index('while time.monotonic() < deadline and proc.poll() is None:')
        end=source.index("connargs = dict(",start)
        readiness=source[start:end]
        self.assertIn('if owned_pid() and listener_owned():\n                check_manual_cancel()',readiness)
        self.assertLess(readiness.index('if owned_pid() and listener_owned():'),readiness.index('check_manual_cancel()'))
