"""Synthetic fixtures test evidence parsing only, never certify a native build."""
from __future__ import annotations

import hashlib
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import rfc8785

ROOT = Path(__file__).resolve().parents[2]
TOOL_PATH = ROOT / 'apps/dreamecho-player-native/tools/verify_native.py'
SPEC = importlib.util.spec_from_file_location('dreamecho_native_verification_evidence', TOOL_PATH)
TOOL = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(TOOL)
DEFINITIONS = ('ClientCapabilities', 'CreateWorldInstanceRequest', 'CreateActionQuoteRequest', 'CreateTurnRequest',
               'ExplicitPreferenceSettingRequest', 'ProfileCorrectionRequest', 'ExplicitPreferenceSourceReadQuery', 'ExplicitPreferenceForgetRequest')


def suite(cases='<testcase name="one" classname="dreamecho.Example" time="0.1"/>', *, name='dreamecho.Example', tests=1, failures=0, errors=0, skipped=0, extra=''):
    return (f'<testsuite name="{name}" tests="{tests}" failures="{failures}" errors="{errors}" skipped="{skipped}" time="0.1" {extra}>{cases}</testsuite>').encode()


def wire_fixture():
    schema = {'$schema': 'https://json-schema.org/draft/2020-12/schema', '$defs': {name: {'type': 'object', 'properties': {'value': {'type': 'integer'}}, 'required': ['value'], 'additionalProperties': False} for name in DEFINITIONS}}
    cases = [{'definition': name, 'document': {'value': index}, 'canonicalHash': 'sha256:' + hashlib.sha256(rfc8785.dumps({'value': index})).hexdigest()} for index, name in enumerate(DEFINITIONS)]
    return cases, json.dumps(schema).encode()


class NativeVerificationEvidenceTests(unittest.TestCase):
    def feature(self, name):
        function = getattr(TOOL, name, None)
        self.assertTrue(callable(function), f'native evidence feature is missing: {name}')
        return function

    def junit(self, *records):
        return self.feature('analyze_junit_reports')(list(records))

    def issues(self, result):
        return {issue['code'] for issue in result['issues']}

    def test_build_environment_drops_credentials_and_process_injection_variables(self):
        environment = self.feature('build_environment')
        source = {'Path': 'safe-tool-path', 'SYSTEMROOT': 'safe-windows', 'TEMP': 'safe-temp', 'LANG': 'safe-locale'}
        forbidden = ('DREAMECHO_TEST_DATABASE_URL', 'DREAMECHO_CORE_TEST_DATABASE_URL', 'PGPASSWORD', 'PGSERVICE',
                     'OPENAI_API_KEY', 'ANTHROPIC_API_KEY', 'AWS_SECRET_ACCESS_KEY', 'AZURE_CLIENT_SECRET',
                     'JAVA_TOOL_OPTIONS', 'JDK_JAVA_OPTIONS', '_JAVA_OPTIONS', 'CLASSPATH', 'NODE_OPTIONS',
                     'GRADLE_OPTS', 'PYTHONPATH', 'HTTP_PROXY', 'HTTPS_PROXY')
        source.update({name: 'synthetic-private-value' for name in forbidden})
        source['JAVA_HOME'] = 'untrusted-previous-jdk'
        source['DREAMECHO_KOTLIN_CACHE'] = 'untrusted-previous-cache'
        java, gradle, kotlin = Path('safe/jdk'), Path('safe/gradle-cache'), Path('safe/parser-cache')
        actual = environment(source, java, gradle, kotlin)
        self.assertEqual(actual['Path'], source['Path'])
        self.assertEqual(actual['LANG'], source['LANG'])
        self.assertTrue(all(name not in actual for name in forbidden))
        self.assertNotIn('synthetic-private-value', json.dumps(actual))
        self.assertEqual(actual['JAVA_HOME'], str(java.resolve()))
        self.assertEqual(actual['GRADLE_USER_HOME'], str(gradle.resolve()))
        self.assertEqual(actual['DREAMECHO_KOTLIN_CACHE'], str(kotlin.resolve()))

    def test_junit_records_each_case_identity_state_and_raw_hash(self):
        raw = suite()
        result = self.junit(('junit/TEST-example.xml', raw))
        self.assertEqual(result['status'], 'PASS')
        self.assertEqual(result['counts'], {'tests': 1, 'failures': 0, 'errors': 0, 'skipped': 0})
        case = result['cases'][0]
        self.assertEqual(case['identity'], {'classname': 'dreamecho.Example', 'name': 'one'})
        self.assertEqual(case['status'], 'passed')
        self.assertEqual(case['evidencePath'], 'junit/TEST-example.xml')
        self.assertEqual(case['evidenceSha256'], 'sha256:' + hashlib.sha256(raw).hexdigest())

    def test_junit_empty_inventory_and_empty_suite_are_rejected(self):
        for records in ([], [('empty.xml', suite('', tests=0))]):
            with self.subTest(records=bool(records)):
                result = self.feature('analyze_junit_reports')(records)
                self.assertEqual(result['status'], 'FAIL')
                self.assertTrue(self.issues(result))

    def test_junit_all_reported_counts_must_match_actual_cases(self):
        examples = [suite(tests=2), suite(failures=1), suite(errors=1), suite(skipped=1), suite(tests='1.0')]
        for raw in examples:
            with self.subTest(raw=raw):
                result = self.junit(('bad.xml', raw))
                self.assertEqual(result['status'], 'FAIL')
                self.assertTrue(self.issues(result))

    def test_count_mismatch_preserves_the_actual_case_and_raw_file_binding(self):
        raw = suite(tests=2)
        result = self.junit(('interrupted.xml', raw))
        self.assertEqual(result['status'], 'FAIL')
        self.assertIn('JUNIT_COUNT_MISMATCH', self.issues(result))
        self.assertEqual(len(result['cases']), 1)
        self.assertEqual(result['cases'][0]['identity']['name'], 'one')
        self.assertEqual(result['cases'][0]['evidenceSha256'], 'sha256:' + hashlib.sha256(raw).hexdigest())

    def test_junit_failed_error_and_skipped_cases_keep_states_but_fail_admission(self):
        for tag, counter, expected in [('failure', 'failures', 'failed'), ('error', 'errors', 'error'), ('skipped', 'skipped', 'skipped')]:
            with self.subTest(tag=tag):
                raw = suite(f'<testcase name="one" classname="dreamecho.Example"><{tag}>private diagnostic</{tag}></testcase>', **{counter: 1})
                result = self.junit(('bad.xml', raw))
                self.assertEqual(result['status'], 'FAIL')
                self.assertEqual(result['cases'][0]['status'], expected)
                self.assertNotIn('private diagnostic', json.dumps(result))

    def test_duplicate_test_identity_is_rejected_within_and_across_reports(self):
        case = '<testcase name="one" classname="dreamecho.Example"/>'
        examples = [[('same.xml', suite(case + case, tests=2))], [('a.xml', suite()), ('b.xml', suite(name='different.suite'))]]
        for records in examples:
            with self.subTest(records=len(records)):
                result = self.feature('analyze_junit_reports')(records)
                self.assertEqual(result['status'], 'FAIL')
                self.assertIn('JUNIT_DUPLICATE_CASE', self.issues(result))

    def test_duplicate_suite_is_rejected_even_when_case_names_differ(self):
        other = suite('<testcase name="two" classname="dreamecho.Other"/>')
        result = self.junit(('a.xml', suite()), ('b.xml', other))
        self.assertEqual(result['status'], 'FAIL')
        self.assertIn('JUNIT_DUPLICATE_SUITE', self.issues(result))

    def test_interrupted_or_ambiguous_case_status_is_rejected(self):
        for status in ('interrupted', 'notrun', 'running', 'cancelled'):
            with self.subTest(status=status):
                result = self.junit(('bad.xml', suite(f'<testcase name="one" classname="dreamecho.Example" status="{status}"/>')))
                self.assertEqual(result['status'], 'FAIL')
        result = self.junit(('bad.xml', suite(extra='status="interrupted"')))
        self.assertEqual(result['status'], 'FAIL')

    def test_truncated_xml_dtd_and_missing_identity_are_rejected(self):
        for raw in (suite()[:-5], b'<!DOCTYPE testsuite [<!ENTITY secret "private">]>' + suite(), suite('<testcase name="one"/>'), suite('<testcase classname="dreamecho.Example"/>')):
            with self.subTest(raw=raw):
                self.assertEqual(self.junit(('bad.xml', raw))['status'], 'FAIL')

    def test_capture_parses_and_hashes_the_same_bytes_when_source_is_replaced(self):
        capture = self.feature('capture_file')
        reader = self.feature('read_stable_bytes')
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            source, destination = root / 'source.xml', root / 'proof' / 'copied.xml'
            original = suite()
            source.write_bytes(original)
            def replaced_after_read(path, *args, **kwargs):
                raw = reader(path, *args, **kwargs)
                source.write_bytes(b'new writer replaced the source')
                return raw
            with patch.object(TOOL, 'read_stable_bytes', side_effect=replaced_after_read) as calls:
                raw, metadata = capture(source, destination)
            self.assertEqual(calls.call_count, 1)
            self.assertEqual(raw, original)
            self.assertEqual(destination.read_bytes(), original)
            self.assertEqual(metadata['sha256'], 'sha256:' + hashlib.sha256(original).hexdigest())
            self.assertEqual(self.junit(('copied.xml', raw))['status'], 'PASS')

    def test_capture_is_exclusive_and_preserves_existing_proof(self):
        capture = self.feature('capture_file')
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            source, target = root / 'source', root / 'proof'
            source.write_bytes(b'original')
            capture(source, target)
            source.write_bytes(b'changed')
            with self.assertRaises(ValueError):
                capture(source, target)
            self.assertEqual(target.read_bytes(), b'original')

    def test_missing_or_escaping_input_is_rejected_before_any_capture(self):
        snapshot = self.feature('snapshot_paths')
        capture = self.feature('capture_file')
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            with self.assertRaises(ValueError):
                snapshot([root.parent], root, set())
            with self.assertRaises(ValueError):
                snapshot([root / 'missing'], root, set())
            with self.assertRaises(OSError):
                capture(root / 'missing', root / 'proof')
            self.assertFalse((root / 'proof').exists())

    def test_junit_inventory_keeps_nested_raw_xml_and_requires_plain_paths(self):
        inventory = self.feature('junit_paths')
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            self.assertEqual(inventory(root / 'missing', root), [])
            reports = root / 'staging/junit'
            nested = reports / 'nested'
            nested.mkdir(parents=True)
            first, second = reports / 'TEST-one.xml', nested / 'TEST-two.xml'
            first.write_bytes(suite())
            second.write_bytes(suite(name='other'))
            (reports / 'binary.bin').write_bytes(b'not XML')
            self.assertEqual(inventory(reports, root), sorted([first, second]))
            with self.assertRaises(ValueError):
                inventory(root.parent, root)

    def test_source_inventory_detects_modify_add_delete_and_excludes_only_build_outputs(self):
        snapshot = self.feature('snapshot_native_sources')
        unchanged = self.feature('assert_inventory_unchanged')
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            app = root / 'apps/native'
            app.mkdir(parents=True)
            source = app / 'Value.kt'
            source.write_text('class Value', 'utf-8')
            initial = snapshot(app, root)
            (app / 'build').mkdir()
            (app / 'build/temporary').write_bytes(b'ignored generated output')
            unchanged(initial, snapshot(app, root))
            for action in ('modify', 'add', 'delete'):
                with self.subTest(action=action):
                    source.write_text('class Value', 'utf-8')
                    extra = app / 'Other.kt'
                    extra.unlink(missing_ok=True)
                    before = snapshot(app, root)
                    if action == 'modify':
                        source.write_text('class Changed', 'utf-8')
                    elif action == 'add':
                        extra.write_text('class Other', 'utf-8')
                    else:
                        source.unlink()
                    with self.assertRaises(ValueError):
                        unchanged(before, snapshot(app, root))

    def test_wire_validation_uses_real_schema_and_standard_jcs(self):
        cases, schema = wire_fixture()
        result = self.feature('analyze_wire_cases')(json.dumps(cases).encode(), schema, 'contract-fixtures.json')
        self.assertEqual(result['status'], 'PASS')
        self.assertEqual({case['definition'] for case in result['cases']}, set(DEFINITIONS))
        self.assertTrue(all(case['status'] == 'passed' for case in result['cases']))

    def test_wire_schema_mismatch_and_canonical_hash_mismatch_are_rejected(self):
        for mode in ('schema', 'hash'):
            with self.subTest(mode=mode):
                cases, schema = wire_fixture()
                if mode == 'schema':
                    cases[0]['document'] = {'value': 'not an integer'}
                else:
                    cases[0]['canonicalHash'] = 'sha256:' + '0' * 64
                result = self.feature('analyze_wire_cases')(json.dumps(cases).encode(), schema, 'contract-fixtures.json')
                self.assertEqual(result['status'], 'FAIL')
                self.assertEqual(result['cases'][0]['status'], 'failed')

    def test_wire_empty_duplicate_and_incomplete_case_inventory_are_rejected(self):
        cases, schema = wire_fixture()
        for values in ([], cases[:3], cases[:4], cases[:6], cases[:7], cases + [cases[0]]):
            with self.subTest(count=len(values)):
                result = self.feature('analyze_wire_cases')(json.dumps(values).encode(), schema, 'contract-fixtures.json')
                self.assertEqual(result['status'], 'FAIL')

    def test_wire_duplicate_json_keys_and_truncation_are_rejected(self):
        cases, schema = wire_fixture()
        for raw in (b'[{"definition":"ClientCapabilities","definition":"CreateTurnRequest"}]', json.dumps(cases).encode()[:-1]):
            with self.subTest(raw=raw):
                result = self.feature('analyze_wire_cases')(raw, schema, 'contract-fixtures.json')
                self.assertEqual(result['status'], 'FAIL')

    def test_invalid_schema_is_a_structured_failure_without_document_body(self):
        cases, _ = wire_fixture()
        for schema in (b'true', b'[]', b'{"$defs":{},"$defs":{}}'):
            with self.subTest(schema=schema):
                result = self.feature('analyze_wire_cases')(json.dumps(cases).encode(), schema, 'contract-fixtures.json')
                self.assertEqual(result['status'], 'FAIL')
                self.assertTrue(result['issues'])
                self.assertNotIn('"document"', json.dumps(result))


if __name__ == '__main__':
    unittest.main()
