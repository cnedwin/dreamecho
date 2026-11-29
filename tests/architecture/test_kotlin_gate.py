"""Real Kotlin PSI / architecture CLI fixtures; no mocked parser or imports."""
from __future__ import annotations

import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
import unittest

REPO = Path(__file__).resolve().parents[2]
GATE = REPO / 'scripts/dreamecho_architecture_check.py'
NATIVE = 'apps/dreamecho-player-native/android/'
PROTOCOL = NATIVE + 'protocol/src/main/kotlin/com/dreamecho/player/'
UI = NATIVE + 'app/src/main/kotlin/com/dreamecho/player/'


class KotlinGateTests(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        shutil.copyfile(REPO / 'architecture-policy.json', self.root / 'architecture-policy.json')

    def write(self, path: str, body: str):
        target = self.root / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(body, 'utf-8')

    def kotlin(self, layer: str, name: str, body: str):
        self.write(PROTOCOL + layer + '/' + name + '.kt', 'package com.dreamecho.player.' + layer + '\n' + body)

    def run_gate(self, env=None):
        target = self.root / 'result.json'
        run = subprocess.run([sys.executable, str(GATE), '--root', str(self.root), '--json', str(target)], env=env, capture_output=True, text=True, timeout=90)
        self.assertTrue(target.exists(), run.stderr)
        return run, json.loads(target.read_text('utf-8'))

    def rejected(self, code: str, env=None):
        run, result = self.run_gate(env)
        self.assertNotEqual(run.returncode, 0, result)
        self.assertIn(code, {v['code'] for v in result['violations']}, result)
        return result

    def test_kotlin_domain_cannot_import_adapter_even_under_alias(self):
        self.kotlin('adapters', 'Network', 'class Network\n')
        self.kotlin('domain', 'Model', 'import com.dreamecho.player.adapters.Network as Innocent\nclass Model(val value: Innocent)\n')
        self.rejected('native_layer_dependency')

    def test_star_fq_typealias_lambda_and_interpolation_are_real_edges(self):
        self.kotlin('adapters', 'Network', 'class Network\n')
        self.kotlin('domain', 'Star', 'import com.dreamecho.player.adapters.*\nclass Star\n')
        self.kotlin('domain', 'Alias', 'typealias Alias = com.dreamecho.player.adapters.Network\n')
        self.kotlin('domain', 'Closed', 'val closed = { com.dreamecho.player.adapters.Network() }\n')
        self.kotlin('domain', 'Interpolated', 'val interpolated = "${com.dreamecho.player.adapters.Network()}"\n')
        result = self.rejected('native_layer_dependency')
        offenders = {Path(item['source']).name for item in result['violations'] if item['code'] == 'native_layer_dependency'}
        self.assertEqual(offenders, {'Star.kt', 'Alias.kt', 'Closed.kt', 'Interpolated.kt'}, result)
        self.assertTrue(all(item['line'] > 0 for item in result['violations'] if item['code'] == 'native_layer_dependency'))

    def test_valid_layers_same_package_and_comment_string_decoys(self):
        self.kotlin('domain', 'Value', 'data class Value(val text: String)\n')
        self.kotlin('domain', 'Other', 'class Other(val value: Value)\n')
        self.kotlin('ports', 'Port', 'import com.dreamecho.player.domain.*\ninterface Port { fun get(): Value }\n')
        self.kotlin('application', 'Logic', 'import com.dreamecho.player.ports.Port as P\nclass Logic(val port: P)\n// java.sql.Connection and com.dreamecho.player.adapters.Hidden\nval text = "import java.net.Socket; ${1+2}"\n')
        self.kotlin('adapters', 'Adapter', 'import com.dreamecho.player.application.Logic\nclass Adapter(val logic: Logic)\n')
        self.write(UI + 'Main.kt', 'package com.dreamecho.player\nimport com.dreamecho.player.adapters.*\nclass Main(val adapter: Adapter)\n')
        run, result = self.run_gate()
        self.assertEqual(run.returncode, 0, result['violations'])
        self.assertEqual(result['kotlin']['fileCount'], 6)
        self.assertTrue(any(e['source'].endswith('/Other.kt') and e['target'].endswith('/Value.kt') for e in result['edges']), result)

    def test_native_network_db_reflection_and_external_star_fail_closed(self):
        self.kotlin('application', 'Network', 'val network = { java.net.URI("https://example.invalid") }\n')
        self.kotlin('adapters', 'Database', 'import java.sql.Connection as Innocent\nclass Database(val db: Innocent)\n')
        self.kotlin('adapters', 'Reflection', 'val reflection = { Class.forName("java.sql.Connection") }\n')
        self.kotlin('domain', 'DefaultIO', 'fun input() = readln()\n')
        self.kotlin('adapters', 'Process', 'val process = ProcessBuilder("unused")\n')
        self.kotlin('application', 'ClassLiteral', 'val type = Any::class.java\n')
        self.kotlin('domain', 'Star', 'import java.util.*\nclass Star\n')
        result = self.rejected('native_forbidden_dependency')
        self.assertIn('native_external_dependency', {v['code'] for v in result['violations']}, result)
        offenders = {Path(v['source']).name for v in result['violations']}
        self.assertTrue({'Network.kt', 'Database.kt', 'Reflection.kt', 'Star.kt', 'DefaultIO.kt', 'Process.kt', 'ClassLiteral.kt'} <= offenders, result)

    def test_bad_syntax_is_rejected_by_real_psi(self):
        self.kotlin('domain', 'Broken', 'class Broken(val x: String\n')
        self.rejected('parse_error')

    def test_unknown_fully_qualified_root_cannot_hide_as_object_receiver(self):
        self.kotlin('application', 'Unknown', 'fun unrelated() { val evil = "local" }\nfun evil() = 1\nval hidden = evil.jdbc.Driver.connect()\n')
        result = self.rejected('native_external_dependency')
        self.assertTrue(any(v['import'].startswith('evil.') for v in result['violations']), result)

    def test_non_inner_nested_class_does_not_capture_outer_instance_receiver(self):
        self.kotlin('application', 'Nested', 'class Outer(val evil: String) { class Nested { fun hidden() = evil.jdbc.Driver.connect() } }\n')
        self.kotlin('application', 'LocalNested', 'fun outer() { val evil = "local"; class Local { class Nested { val hidden = evil.jdbc.Driver.connect() } } }\n')
        result = self.rejected('native_external_dependency')
        self.assertEqual({Path(v['source']).name for v in result['violations']}, {'Nested.kt', 'LocalNested.kt'})

    def test_pure_default_namespace_cannot_hide_unknown_external_root(self):
        self.kotlin('application', 'Pure', 'val hidden = run.jdbc.Driver.connect()\nval another = String.jdbc.Driver.connect()\n')
        result = self.rejected('native_external_dependency')
        self.assertEqual({v['import'] for v in result['violations']}, {'run.jdbc.Driver.connect', 'String.jdbc.Driver.connect'})

    def test_default_filesystem_functions_and_references_are_prohibited(self):
        self.kotlin('application', 'Temp', '@Suppress("DEPRECATION", "DEPRECATION_ERROR")\nval temp = createTempFile()\nval directory = createTempDir()\nval reference = ::createTempFile\n')
        result = self.rejected('native_forbidden_dependency')
        self.assertTrue({'kotlin.io.createTempFile', 'kotlin.io.createTempDir'} <= {v['import'] for v in result['violations']}, result)

    def test_unapproved_default_callable_is_not_silently_ignored(self):
        self.kotlin('application', 'UnknownCall', 'val unknown = newDefaultIOFunction()\nval callback = ::newDefaultIOFunction\n')
        self.rejected('native_unresolved_call')

    def test_alias_helper_closure_cannot_reach_adapter(self):
        self.kotlin('adapters', 'Network', 'class Network\n')
        self.kotlin('application', 'Helper', 'typealias Helper = com.dreamecho.player.adapters.Network\n')
        self.kotlin('application', 'Controller', 'class Controller(val value: Helper)\n')
        result = self.rejected('native_transitive_dependency')
        self.assertTrue(any(v['source'].endswith('Controller.kt') for v in result['violations'] if v['code'] == 'native_transitive_dependency'), result)

    def test_database_hard_deny_survives_an_external_approval(self):
        policy = json.loads((self.root / 'architecture-policy.json').read_text('utf-8'))
        policy['nativeExternalImports']['adapters'].append('java.sql')
        self.write('architecture-policy.json', json.dumps(policy))
        self.kotlin('adapters', 'Database', 'import java.sql.Connection\nclass Database(val connection: Connection)\n')
        self.rejected('native_forbidden_dependency')

    def test_missing_explicit_jdk_is_not_a_skip(self):
        self.kotlin('domain', 'Value', 'class Value\n')
        env = dict(os.environ)
        env.pop('DREAMECHO_KOTLIN_JAVA_HOME', None)
        self.rejected('configuration_error', env)

    def test_wrong_package_and_unknown_internal_reference_are_rejected(self):
        self.write(PROTOCOL + 'domain/Wrong.kt', 'package com.dreamecho.player.adapters\nclass Wrong\n')
        self.kotlin('domain', 'Lost', 'import com.dreamecho.player.domain.DoesNotExist\nclass Lost\n')
        result = self.rejected('native_package_path')
        self.assertIn('unresolved_internal_import', {v['code'] for v in result['violations']}, result)

    def test_unknown_source_and_excluded_directory_cannot_hide_business(self):
        self.write(NATIVE + 'unowned/src/main/kotlin/Hidden.kt', 'class Hidden\n')
        self.rejected('unknown_governed_path')
        self.kotlin('domain', 'Value', 'class Value\n')
        self.write(PROTOCOL + 'domain/generated/Hidden.kt', 'package com.dreamecho.player.domain.generated\nclass Hidden\n')
        self.rejected('native_inventory_exclusion')

    def test_java_or_kotlin_in_unknown_owner_is_not_silently_ignored(self):
        self.write(NATIVE + 'protocol/src/main/java/Hidden.java', 'class Hidden {}\n')
        self.write('services/dreamecho-agent-runtime/src/dreamecho_agent_runtime/execution/Hidden.kt', 'class Hidden\n')
        self.write('scripts/kotlin/Unreviewed.java', 'class Unreviewed {}\n')
        result = self.rejected('unknown_governed_path')
        self.assertEqual(len([v for v in result['violations'] if v['code'] == 'unknown_governed_path']), 3, result)

    def test_test_and_smoke_are_not_business_and_generated_symbol_is_exact(self):
        self.kotlin('domain', 'Value', 'class Value\n')
        self.write(NATIVE + 'protocol/src/test/kotlin/Bad.kt', 'invalid !!!\n')
        self.write(NATIVE + 'protocol/src/smoke/kotlin/Bad.kt', 'invalid !!!\n')
        run, result = self.run_gate()
        self.assertEqual(run.returncode, 0, result['violations'])
        self.assertEqual(result['kotlin']['fileCount'], 1)
        self.kotlin('adapters', 'Fake', 'import com.dreamecho.player.contracts.Unreviewed\nclass Fake\n')
        self.rejected('unresolved_internal_import')

    def test_parser_source_hash_and_pinned_jar_tamper_are_rejected(self):
        launcher = REPO / 'scripts/dreamecho_kotlin_imports.py'
        request = {'schemaVersion': '1', 'sources': [{'path': 'Value.kt', 'sha256': 'sha256:'+'0'*64, 'source': 'class Value\n'}]}
        run = subprocess.run([sys.executable, str(launcher)], input=json.dumps(request), capture_output=True, text=True, timeout=10)
        self.assertNotEqual(run.returncode, 0)
        self.assertEqual(run.stdout, '')
        manifest = json.loads((REPO / 'scripts/kotlin/parser-dependencies.json').read_text('utf-8'))
        cache = self.root / 'tampered-cache'
        for dependency in manifest['dependencies']:
            target = cache.joinpath(*dependency['group'].split('.'), dependency['name'], dependency['version'], dependency['file'])
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(b'tampered parser jar')
        self.kotlin('domain', 'Value', 'class Value\n')
        env = dict(os.environ, DREAMECHO_KOTLIN_CACHE=str(cache))
        self.rejected('configuration_error', env)

    def test_actual_native_inventory_and_reviewed_generated_contract(self):
        policy = json.loads((REPO / 'architecture-policy.json').read_text('utf-8'))
        expected = 0
        for scope in policy['nativeProductionRoots']:
            for path in (REPO / scope['path']).rglob('*.kt'):
                self.write(path.relative_to(REPO).as_posix(), path.read_text('utf-8'))
                expected += 1
        for contract in policy['nativeGeneratedContracts']:
            for name in ('generator', 'input'):
                path = REPO / contract[name]
                target = self.root / contract[name]
                target.parent.mkdir(parents=True, exist_ok=True)
                shutil.copyfile(path, target)
        run, result = self.run_gate()
        self.assertEqual(run.returncode, 0, result['violations'])
        self.assertEqual(result['kotlin']['fileCount'], expected)
        self.assertGreater(expected, 0)
        contract = policy['nativeGeneratedContracts'][0]
        canonical = self.root / contract['input']
        original_api = canonical.read_bytes()
        for invalid in ('/api/dreamecho/v0/quotes', '/internal/dreamecho/v2/quotes'):
            api = json.loads(original_api)
            api['paths'][invalid] = {'post': {}}
            canonical.write_text(json.dumps(api), encoding='utf-8')
            self.rejected('native_generated_integrity')
        canonical.write_bytes(original_api)
        with (self.root / contract['generator']).open('a', encoding='utf-8') as stream:
            stream.write('// unauthorized generator change\n')
        self.rejected('native_generated_integrity')


if __name__ == '__main__':
    unittest.main()
