import tempfile
import unittest
import os
import subprocess
import sys
import json
from types import SimpleNamespace
from pathlib import Path
from scripts.dreamecho_real_model_trial import TrialBudget, install_response_capture, make_provider_config

OWNER = 'a' * 64


class TrialBudgetTests(unittest.TestCase):
    def test_explicit_response_contract_configurations(self):
        repo = Path(__file__).resolve().parents[2]
        sys.path.insert(0, str(repo / 'services/dreamecho-agent-runtime/src'))
        identity = 'http-text:' + 'a' * 64
        for contract in ('legacy_v1', 'content_only_v2'):
            config = make_provider_config(identity, 2048, contract)
            self.assertEqual(config.response_contract, contract)
        self.assertEqual(make_provider_config(identity, 2048).response_contract, 'legacy_v1')
        with self.assertRaises(ValueError):
            make_provider_config(identity, 2048, 'unsupported')

    def test_invalid_cli_contract_does_not_start_or_reserve(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER)
            repo = Path(__file__).resolve().parents[2]
            run = subprocess.run([sys.executable, str(repo / 'scripts/dreamecho_real_model_trial.py'), 'serve', '--control', str(root), '--owner', OWNER, '--provider-identity', 'http-text:' + 'a' * 64, '--response-contract', 'invalid'], cwd=repo, capture_output=True, timeout=10)
            self.assertNotEqual(run.returncode, 0)
            self.assertEqual(list((root / 'slots').iterdir()), [])

    def test_capture_model_content_before_strict_failure_without_envelope_or_reasoning(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            budget = TrialBudget.initialize(root, OWNER)
            active = [budget.reserve()]
            class FakeProvider:
                def _response_value(self, raw):
                    raise ValueError('strict validation failed')
                def _call(self, request, raw):
                    return self._response_value(raw)
            provider = FakeProvider()
            install_response_capture(provider, budget, active)
            request = SimpleNamespace(provider_call_id='de_providercall_abc', runtime_request_hash='sha256:'+'a'*64)
            envelope = {'model':'deepseek-flash','choices':[{'finish_reason':'stop','message':{'content':'{"items":[]}', 'reasoning_content':'SECRET_REASONING'}}], 'usage':{'prompt_tokens':11,'completion_tokens':5,'total_tokens':16}, 'secret':'SECRET_KEY'}
            with self.assertRaises(ValueError):
                provider._call(request, json.dumps(envelope).encode())
            raw = (root / 'evidence' / '01.content.json').read_text(encoding='utf-8')
            record = json.loads(raw)
            self.assertEqual(record['content'], '{"items":[]}')
            self.assertEqual(record['providerCallId'], request.provider_call_id)
            self.assertEqual(record['runtimeRequestHash'], request.runtime_request_hash)
            self.assertEqual(record['responseContract'], 'legacy_v1')
            self.assertNotIn('SECRET_REASONING', raw)
            self.assertNotIn('SECRET_KEY', raw)

    def test_oversize_content_cannot_create_evidence(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            budget = TrialBudget.initialize(root, OWNER)
            active = [budget.reserve()]
            class FakeProvider:
                def _response_value(self, raw):
                    return raw
                def _call(self, request, raw):
                    return self._response_value(raw)
            provider = FakeProvider()
            install_response_capture(provider, budget, active)
            request = SimpleNamespace(provider_call_id='de_providercall_abc', runtime_request_hash='sha256:'+'a'*64)
            raw = json.dumps({'choices':[{'message':{'content':'a'*65536}}]}).encode()
            with self.assertRaises(ValueError):
                provider._call(request, raw)
            self.assertFalse((root / 'evidence' / '01.content.json').exists())

    def test_new_limit_is_durable_across_processes(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER, max_calls=2)
            repo = Path(__file__).resolve().parents[2]
            for _ in range(2):
                code = 'from scripts.dreamecho_real_model_trial import TrialBudget; import sys; b=TrialBudget(sys.argv[1],sys.argv[2]); s=b.reserve(); b.complete(s)'
                subprocess.run([sys.executable, '-c', code, str(root), OWNER], cwd=repo, check=True)
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()
            self.assertEqual(len(list((root / 'slots').iterdir())), 2)

    def test_limits_corruption_fails_closed(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER, max_calls=2)
            original = (root / 'limits.json').read_bytes()
            (root / 'limits.json').write_text('{"maxCalls":12}', encoding='ascii')
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()
            self.assertEqual(list((root / 'slots').iterdir()), [])
            self.assertTrue((root / 'stopped').exists())
            (root / 'limits.json').write_bytes(original)
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()

    def test_legacy_missing_limits_unchanged(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER)
            (root / 'limits.json').unlink()
            (root / 'limits.required').unlink()
            budget = TrialBudget(root, OWNER)
            slot = budget.reserve()
            budget.complete(slot)
            self.assertFalse((root / 'limits.json').exists())

    def test_reject_invalid_limit(self):
        with tempfile.TemporaryDirectory() as tmp:
            for val in (0, 13, True, '11'):
                with self.assertRaises(ValueError):
                    TrialBudget.initialize(Path(tmp) / str(val), OWNER, max_calls=val)

    def test_runtime_starts_without_resolving_credentials(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER)
            repo = Path(__file__).resolve().parents[2]
            env = dict(os.environ)
            env['PYTHONPATH'] = os.pathsep.join((str(repo), str(repo / 'services/dreamecho-agent-runtime/src')))
            for contract in ('legacy_v1', 'content_only_v2'):
                process = subprocess.Popen([sys.executable, str(repo / 'scripts/dreamecho_real_model_trial.py'), 'serve', '--control', str(root), '--owner', OWNER, '--provider-identity', 'http-text:' + 'a' * 64, '--response-contract', contract], stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=env)
                try:
                    line = process.stdout.readline().strip()
                    self.assertTrue(line.isdigit(), 'runtime did not start')
                    self.assertEqual(list((root / 'slots').iterdir()), [])
                finally:
                    process.terminate()
                    process.communicate(timeout=10)

    def test_reservations_are_permanent_and_bounded(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER)
            for _ in range(12):
                budget = TrialBudget(root, OWNER)
                slot = budget.reserve()
                budget.complete(slot)
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()
            self.assertEqual(len(list((root / 'slots').iterdir())), 12)

    def test_unfinished_or_failed_call_stops_future_calls(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER)
            budget = TrialBudget(root, OWNER)
            slot = budget.reserve()
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()
            budget.fail(slot)
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()

    def test_never_reinitialize_or_accept_unknown_files(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            TrialBudget.initialize(root, OWNER)
            with self.assertRaises((FileExistsError, ValueError)):
                TrialBudget.initialize(root, OWNER)
            with self.assertRaises(ValueError):
                TrialBudget(root, 'b' * 64).reserve()
            (root / 'unexpected').touch()
            with self.assertRaises(ValueError):
                TrialBudget(root, OWNER).reserve()

    def test_metadata_only_allowlisted_fields(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp) / 'trial'
            budget = TrialBudget.initialize(root, OWNER)
            slot = budget.reserve()
            budget.evidence(slot, 'de_providercall_abc', {'state': 'response_received', 'usage': {'kind': 'reported', 'inputTokens': 50, 'outputTokens': 20}, 'secret': 'never write'})
            text = (root / 'evidence' / (slot + '.json')).read_text(encoding='utf-8')
            self.assertIn('inputTokens', text)
            self.assertNotIn('never write', text)


if __name__ == '__main__':
    unittest.main()
