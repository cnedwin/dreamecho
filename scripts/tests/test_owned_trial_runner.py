import importlib.util
import os
from pathlib import Path
import sys
import tempfile
import time
import unittest
import json

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location('owned_trial_runner', ROOT / 'work/full-code-wave/author-v2-db-preflight/run_owned_postgres.py')
RUNNER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(RUNNER)


class OwnedTrialRunnerTests(unittest.TestCase):
    def test_three_ancestor_continuation_preserves_all_originals(self):
        from scripts.dreamecho_real_model_trial import TrialBudget
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            trials = [TrialBudget.initialize(base / name, str(i) * 64, max_calls=12-i) for i, name in enumerate((RUNNER.FIRST_TRIAL_NAME, RUNNER.SECOND_TRIAL_NAME, RUNNER.THIRD_TRIAL_NAME), 1)]
            current = TrialBudget.initialize(base / ('trial-' + 'c' * 32), 'c' * 64, max_calls=9)
            for i, budget in enumerate(trials):
                slot = budget.reserve()
                budget.evidence(slot, 'de_providercall_' + str(i), {'state':'response_received', 'outputState':'none' if i == 1 else 'complete', 'httpStatus':200, 'usage':{'kind':'reported'}})
                if i != 1: budget.complete(slot)
                budget.fail()
            original = [(x.root/'slots'/'01').read_bytes() for x in trials], [(x.root/'evidence'/'01.json').read_bytes() for x in trials]
            self.assertEqual(RUNNER.validate_trial_continuation_v4(current, trials[2].root, base), 9)
            self.assertEqual(original, ([(x.root/'slots'/'01').read_bytes() for x in trials], [(x.root/'evidence'/'01.json').read_bytes() for x in trials]))
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(current, trials[1].root, base)
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(trials[2], trials[2].root, base)
            third_evidence = trials[2].root/'evidence'/'01.json'
            original_evidence = third_evidence.read_bytes()
            value = json.loads(original_evidence)
            value['providerCallId'] = 'de_providercall_1'
            third_evidence.write_text(json.dumps(value))
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(current, trials[2].root, base)
            third_evidence.write_bytes(original_evidence)
            (trials[1].root/'slots'/'01').write_text('complete')
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(current, trials[2].root, base)
            (trials[1].root/'slots'/'01').write_text('reserved')
            (trials[0].root/'stopped').unlink()
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(current, trials[2].root, base)
            trials[0].fail()
            too_many = TrialBudget.initialize(base / ('trial-' + 'd' * 32), 'd' * 64, max_calls=10)
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(too_many, trials[2].root, base)
            (trials[2].root/'evidence'/'01.json').unlink()
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v4(current, trials[2].root, base)
            third_evidence.write_bytes(original_evidence)
            moved = base / 'temporarily_missing'
            trials[1].root.rename(moved)
            with self.assertRaises((ValueError, FileNotFoundError)):
                RUNNER.validate_trial_continuation_v4(current, trials[2].root, base)

    def test_two_ancestor_continuation_is_bounded_and_preserves_unknown(self):
        from scripts.dreamecho_real_model_trial import TrialBudget
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            first = TrialBudget.initialize(base / RUNNER.FIRST_TRIAL_NAME, 'a' * 64)
            second = TrialBudget.initialize(base / RUNNER.SECOND_TRIAL_NAME, 'b' * 64, max_calls=11)
            new = TrialBudget.initialize(base / ('trial-' + 'c' * 32), 'c' * 64, max_calls=10)
            for budget, call, output, complete in ((first, 'de_providercall_first', 'complete', True), (second, 'de_providercall_second', 'none', False)):
                slot = budget.reserve()
                budget.evidence(slot, call, {'state': 'response_received', 'outputState': output, 'httpStatus': 200, 'usage': {'kind': 'reported'}})
                if complete: budget.complete(slot)
                budget.fail()
            old_bytes = (second.root / 'slots' / '01').read_bytes(), (second.root / 'evidence' / '01.json').read_bytes()
            self.assertEqual(RUNNER.validate_trial_continuation_v3(new, second.root, base), 10)
            self.assertEqual(old_bytes, ((second.root / 'slots' / '01').read_bytes(), (second.root / 'evidence' / '01.json').read_bytes()))
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, first.root, base)
            duplicate = json.loads((second.root / 'evidence' / '01.json').read_text())
            duplicate['providerCallId'] = 'de_providercall_first'
            (second.root / 'evidence' / '01.json').write_text(json.dumps(duplicate))
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, second.root, base)
            duplicate['providerCallId'] = 'de_providercall_second'
            (second.root / 'evidence' / '01.json').write_text(json.dumps(duplicate))
            for key, bad in (('state', 'unknown'), ('outputState', 'complete'), ('httpStatus', 500), ('usage', {'kind':'absent'})):
                original = duplicate[key]
                duplicate[key] = bad
                (second.root / 'evidence' / '01.json').write_text(json.dumps(duplicate))
                with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, second.root, base)
                duplicate[key] = original
            (second.root / 'evidence' / '01.json').write_text(json.dumps(duplicate))
            (second.root / 'stopped').unlink()
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, second.root, base)
            second.fail()
            (second.root / 'slots' / '01').write_text('complete')
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, second.root, base)
            (second.root / 'slots' / '01').write_text('reserved')
            (first.root / 'slots' / '02').write_text('complete')
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, second.root, base)
            (first.root / 'slots' / '02').unlink()
            too_many = TrialBudget.initialize(base / ('trial-' + 'd' * 32), 'd' * 64, max_calls=11)
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(too_many, second.root, base)
            (new.root / 'limits.json').unlink()
            (new.root / 'limits.required').unlink()
            with self.assertRaises(ValueError): RUNNER.validate_trial_continuation_v3(new, second.root, base)

    def test_continuation_requires_original_and_eleven_limit(self):
        from scripts.dreamecho_real_model_trial import TrialBudget
        with tempfile.TemporaryDirectory() as tmp:
            base = Path(tmp)
            previous = base / RUNNER.FIRST_TRIAL_NAME
            current = base / ('trial-' + 'b' * 32)
            old = TrialBudget.initialize(previous, 'c' * 64)
            slot = old.reserve()
            old.evidence(slot, 'de_providercall_abc', {'state': 'response_received', 'outputState': 'complete', 'httpStatus': 200, 'usage': {'kind': 'reported', 'inputTokens': 2, 'outputTokens': 1}})
            old.complete(slot)
            old.fail()
            new = TrialBudget.initialize(current, 'd' * 64, max_calls=11)
            self.assertEqual(RUNNER.validate_trial_continuation(new, previous, base), 11)
            with self.assertRaises(ValueError):
                RUNNER.validate_trial_continuation(new, current, base)
            (previous / 'stopped').unlink()
            with self.assertRaises(ValueError):
                RUNNER.validate_trial_continuation(new, previous, base)
            old.fail()
            (previous / 'slots' / '01').write_text('reserved', encoding='ascii')
            with self.assertRaises(ValueError):
                RUNNER.validate_trial_continuation(new, previous, base)
            (previous / 'slots' / '01').write_text('complete', encoding='ascii')
            (previous / 'evidence' / '01.json').write_text(json.dumps({'state':'unknown'}), encoding='ascii')
            with self.assertRaises(ValueError):
                RUNNER.validate_trial_continuation(new, previous, base)
            default = TrialBudget.initialize(base / ('trial-' + 'e' * 32), 'f' * 64)
            with self.assertRaises(ValueError):
                RUNNER.validate_trial_continuation(default, previous, base)
            (current / 'limits.json').unlink()
            (current / 'limits.required').unlink()
            with self.assertRaises(ValueError):
                RUNNER.validate_trial_continuation(new, previous, base)

    def test_real_child_output_is_redacted(self):
        result, output = RUNNER.run_test_process([sys.executable, '-c', "print('password=examplepass'); print('examplepass')"], ROOT, dict(os.environ), 10, 'examplepass')
        self.assertEqual(result.returncode, 0)
        self.assertTrue(result.tree_stopped)
        self.assertNotIn('examplepass', output)
        self.assertIn('[REDACTED_SECRET]', output)

    def test_timeout_and_unstopped_tree_cannot_pass(self):
        result, _ = RUNNER.run_test_process([sys.executable, '-c', 'import time; time.sleep(10)'], ROOT, dict(os.environ), 0.3, 'unused-secret')
        self.assertTrue(result.timed_out)
        self.assertTrue(result.tree_stopped)
        self.assertFalse(RUNNER.test_process_passed(result, True, True, True))

    def test_result_requires_every_gate(self):
        from scripts.dreamecho_core_check import OwnedProcessResult
        self.assertTrue(RUNNER.test_process_passed(OwnedProcessResult(0, False, True), True, True, True))
        for result, ran, passed, stable in [(OwnedProcessResult(0, True, True), True, True, True), (OwnedProcessResult(0, False, False), True, True, True), (OwnedProcessResult(0, False, True, 'error'), True, True, True), (OwnedProcessResult(0, False, True), True, False, True), (OwnedProcessResult(0, False, True), True, True, False)]:
            self.assertFalse(RUNNER.test_process_passed(result, ran, passed, stable))

    def test_owned_descendant_cannot_outlive_normal_exit_or_timeout(self):
        with tempfile.TemporaryDirectory() as tmp:
            for parent_wait, deadline in ((False, 10), (True, 0.8)):
                marker = Path(tmp) / str(parent_wait)
                child = f'import time,pathlib; time.sleep(1.5); pathlib.Path({str(marker)!r}).write_text("escaped")'
                parent = f'import subprocess,sys,time; subprocess.Popen([sys.executable,"-c",{child!r}]); ' + ('time.sleep(5)' if parent_wait else 'time.sleep(0.3)')
                result, _ = RUNNER.run_test_process([sys.executable, '-c', parent], ROOT, dict(os.environ), deadline, 'unused-secret')
                self.assertTrue(result.tree_stopped)
                self.assertEqual(result.timed_out, parent_wait)
                time.sleep(1.7)
                self.assertFalse(marker.exists())


if __name__ == '__main__':
    unittest.main()
