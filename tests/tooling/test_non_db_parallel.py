"""Real local process scheduling fixtures; never PostgreSQL acceptance."""
from __future__ import annotations
import contextlib
from concurrent.futures import ThreadPoolExecutor
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock
from scripts import dreamecho_d1_check as d1

ROOT=Path(__file__).resolve().parents[2]

class NonDatabaseParallelTests(unittest.TestCase):
    def runner(self):
        self.assertTrue(callable(getattr(d1,'run_non_database_steps',None)), 'Missing bounded non-DB scheduler')
        return d1.run_non_database_steps

    def test_three_real_slots_overlap_but_keep_all_plan_indices_and_independent_logs(self):
        run=self.runner()
        with tempfile.TemporaryDirectory() as temporary:
            folder=Path(temporary);logs=folder/'logs';logs.mkdir();events=folder/'events';events.mkdir()
            worker=folder/'worker.py'
            worker.write_text('import json,pathlib,sys,time\np=pathlib.Path(sys.argv[1]);i=int(sys.argv[2]);start=time.monotonic_ns();(p/(str(i)+".started")).write_text(str(start))\n'
                'until=time.monotonic()+8\nwhile not (p/"release").exists():\n if time.monotonic()>until:raise SystemExit(9)\n time.sleep(.01)\n'
                'time.sleep([.22,.02,.10,.04,.02,.01][i]);end=time.monotonic_ns();(p/(str(i)+".ended")).write_text(str(end));print("worker="+str(i))\n',encoding='utf-8')
            plan=tuple(d1.Step('slot-'+str(i),(sys.executable,str(worker),str(events),str(i)),timeout=12)for i in range(6))
            with ThreadPoolExecutor(max_workers=1) as caller:
                future=caller.submit(lambda:list(run(plan,ROOT,logs,dict(os.environ))))
                deadline=time.monotonic()+8
                while len(list(events.glob('*.started')))<3 and time.monotonic()<deadline:time.sleep(.01)
                try:
                    self.assertEqual(sorted(p.stem for p in events.glob('*.started')),['0','1','2'])
                    time.sleep(.05)
                    self.assertEqual(len(list(events.glob('*.started'))),3,'A fourth step escaped the three-slot bound')
                finally:(events/'release').touch()
                result=future.result(timeout=15)
            self.assertEqual([r['name']for r in result],[s.name for s in plan]);self.assertTrue(all(r['status']=='PASS'for r in result))
            timeline=[]
            for i,row in enumerate(result):
                start=int((events/(str(i)+'.started')).read_text());end=int((events/(str(i)+'.ended')).read_text())
                timeline.extend([(start,1),(end,-1)])
                self.assertEqual((logs/row['log']).read_text().strip(),'worker='+str(i))
                self.assertIs(row['process']['treeStopped'],True)
            active=maximum=0
            for _,delta in sorted(timeline):active+=delta;maximum=max(maximum,active)
            self.assertEqual(maximum,3);self.assertEqual(active,0)
            self.assertLess(int((events/'1.ended').read_text()),int((events/'0.ended').read_text()),'Fixture must actually finish out of plan order')

    def test_actual_timeout_stops_owned_grandchild_preserves_peer_and_unrelated_process(self):
        run=self.runner()
        with tempfile.TemporaryDirectory() as temporary:
            folder=Path(temporary);heartbeat=folder/'heartbeat';ready=folder/'ready'
            grandchild='import pathlib,time;pathlib.Path('+repr(str(ready))+').touch();p=pathlib.Path('+repr(str(heartbeat))+')\nwhile True:p.write_text(str(time.monotonic()));time.sleep(.02)'
            parent='import subprocess,sys,time;subprocess.Popen([sys.executable,"-c",'+repr(grandchild)+']);time.sleep(30)'
            unrelated=subprocess.Popen([sys.executable,'-c','import time;time.sleep(30)'])
            try:
                result=list(run((d1.Step('times-out',(sys.executable,'-c',parent),timeout=2),d1.Step('peer',(sys.executable,'-c','print("peer completed")'))),ROOT,folder,dict(os.environ)))
                self.assertTrue(ready.exists(),'The real owned grandchild must have run')
                self.assertEqual([r['status']for r in result],['FAIL','PASS']);failed=result[0]
                self.assertEqual(failed['exitCode'],124);self.assertIs(failed['process']['timedOut'],True);self.assertIs(failed['process']['treeStopped'],True)
                before=heartbeat.read_bytes();time.sleep(.15);self.assertEqual(heartbeat.read_bytes(),before)
                self.assertIsNone(unrelated.poll(),'Unrelated processes must survive another step timeout')
            finally:unrelated.terminate();unrelated.wait(timeout=5)

    def test_serial_toolchain_precedes_three_slots_and_environment_remains_scrubbed(self):
        run=self.runner()
        with tempfile.TemporaryDirectory() as temporary:
            folder=Path(temporary);marker=folder/'preflight'
            first=d1.Step('toolchain',(sys.executable,'-c','from pathlib import Path;Path('+repr(str(marker))+').touch();print("ready")'))
            code='import json,os;from pathlib import Path;assert Path('+repr(str(marker))+').exists();print(json.dumps([k for k in os.environ if k in {"DREAMECHO_TEST_DATABASE_URL","PGPASSWORD","OPENAI_API_KEY"}]))'
            environment=dict(os.environ,DREAMECHO_TEST_DATABASE_URL='not-a-connection',PGPASSWORD='synthetic',OPENAI_API_KEY='synthetic')
            rows=list(run((first,*(d1.Step('check-'+str(i),(sys.executable,'-c',code))for i in range(4))),ROOT,folder,environment))
            self.assertEqual(len(rows),5);self.assertTrue(all(r['status']=='PASS'for r in rows))
            for row in rows[1:]:self.assertEqual(json.loads((folder/row['log']).read_text()),[])

    def test_plan_rejects_duplicates_or_database_names_before_launch(self):
        run=self.runner()
        with tempfile.TemporaryDirectory() as temporary:
            folder=Path(temporary);step=d1.Step('same',(sys.executable,'-c','raise SystemExit(99)'))
            for plan in ((step,step),(d1.Step('postgres-core',step.argv),),(d1.Step('../escape',step.argv),)):
                with self.subTest(plan=[s.name for s in plan]),self.assertRaises(ValueError):list(run(plan,ROOT,folder,dict(os.environ)))
            self.assertEqual(list(folder.iterdir()),[])

    def test_timeout_precondition_records_all_checks_and_never_starts_database_children(self):
        self.runner()
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary);(root/'work').mkdir();(root/'scripts').mkdir();started=[]
            plan=(d1.Step('early',(sys.executable,'-c','print("complete")')),d1.Step('late-timeout',(sys.executable,'-c','import time;time.sleep(30)'),timeout=1))
            actual=d1.run_step
            def observed(step,*args):
                if step.name.startswith('postgres-'):
                    started.append(step.name);raise AssertionError('No database runner may start')
                return actual(step,*args)
            with mock.patch.object(d1,'ROOT',root),mock.patch.object(d1,'command_plan',return_value=plan),mock.patch.object(d1,'run_step',side_effect=observed),mock.patch.object(d1,'acceptance_matrix',return_value={'fixtureOnly':True}),mock.patch.dict(os.environ,{'DREAMECHO_TEST_DATABASE_URL':'not-a-real-dsn'}),mock.patch.object(sys,'argv',['gate','--output',str(root/'work/reports')]),contextlib.redirect_stdout(io.StringIO()):
                code=d1.main()
            summary=json.loads((root/'work/reports/summary.json').read_bytes())
            self.assertEqual(code,1);self.assertEqual(started,[]);self.assertTrue(summary['sourceStable'])
            self.assertEqual([r['name']for r in summary['steps']],['early','late-timeout','postgres-storage','postgres-core'])
            self.assertEqual([r['status']for r in summary['steps']],['PASS','FAIL','NOT_RUN','NOT_RUN'])
            for row in summary['steps'][-2:]:self.assertEqual(row['blockingSteps'],['late-timeout']);self.assertIs(row['executionStarted'],False)

if __name__=='__main__':unittest.main()
