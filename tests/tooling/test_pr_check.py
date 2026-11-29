import importlib.util
import pathlib
import tempfile
import unittest
from unittest.mock import patch

ROOT = pathlib.Path(__file__).resolve().parents[2]
spec = importlib.util.spec_from_file_location('pr_check', ROOT / 'scripts/dreamecho_pr_check.py')
module = importlib.util.module_from_spec(spec)
spec.loader.exec_module(module)

class PRCheckTest(unittest.TestCase):
    def test_run_prepares_work_directory_in_clean_checkout(self):
        step = [module.sys.executable, '-c', 'from pathlib import Path; assert Path("work").is_dir()']
        with tempfile.TemporaryDirectory() as folder:
            root = pathlib.Path(folder).resolve()
            with patch.object(module, 'ROOT', root), \
                 patch.object(module.subprocess, 'check_output', side_effect=['base', b'example.py\0']), \
                 patch.object(module, 'make_plan', return_value={'steps': [step]}), \
                 patch.object(module.sys, 'argv', ['pr-check', '--base', 'HEAD', '--run']):
                self.assertEqual(module.main(), 0)

    def test_docs_only_is_empty(self):
        plan = module.make_plan(['docs/guide.md'])
        self.assertEqual(plan['steps'], [])
        self.assertFalse(any(plan[k] for k in ('node', 'go', 'java', 'python_deps', 'postgres')))

    def test_player_runs_all_player_tests_only(self):
        plan = module.make_plan(['apps/dreamecho-player-web/src/main.js'])
        self.assertTrue(plan['node'])
        self.assertTrue(any('player.test.mjs' in str(s) for s in plan['steps']))
        self.assertFalse(any('dreamecho-studio' in str(s) for s in plan['steps']))

    def test_shared_library_includes_consumers(self):
        plan = module.make_plan(['packages/dreamecho-ui/src/api.js'])
        self.assertTrue(any('dreamecho-player-web' in str(s) for s in plan['steps']))
        self.assertTrue(any('dreamecho-studio' in str(s) for s in plan['steps']))

    def test_core_postgres_selects_owned_database_check(self):
        plan = module.make_plan(['services/dreamecho-core/internal/world/adapters/postgres/repo.go'])
        self.assertTrue(plan['postgres'])
        self.assertTrue(any('--package' in s for s in plan['steps']))
        self.assertFalse(any('dreamecho_d1_check.py' in s for s in plan['steps']))

    def test_contracts_use_supported_generator_arguments(self):
        plan = module.make_plan(['contracts/schema.json'])
        generator = next(s for s in plan['steps'] if 'scripts/dreamecho_generate.py' in s)
        self.assertNotIn('--check', generator)

    def test_node_typechecks_once_and_only_changed_shared_package(self):
        plan = module.make_plan(['packages/dreamecho-ui/src/api.js'])
        self.assertEqual(sum(s[:2] == ['pnpm', 'typecheck'] for s in plan['steps']), 1)
        self.assertFalse(any('packages/dreamecho-client-core/test/' in str(s) for s in plan['steps']))

    def test_android_and_gate_changes_are_scoped(self):
        protocol = module.make_plan(['apps/dreamecho-player-native/android/protocol/src/X.kt'])
        self.assertTrue(protocol['java'])
        self.assertEqual(protocol['steps'][0][-1], ':protocol:test')
        ui = module.make_plan(['apps/dreamecho-player-native/android/app/src/main/kotlin/X.kt'])
        self.assertEqual(ui['steps'][0][-1], ':ui-compile:compileKotlin')
        self.assertTrue(module.make_plan(['scripts/dreamecho_selfcheck.py'])['steps'])

    def test_android_packaging_builds_the_app_module(self):
        for path in ('app/build.gradle.kts', 'app/src/main/AndroidManifest.xml'):
            with self.subTest(path=path):
                plan = module.make_plan(['apps/dreamecho-player-native/android/' + path])
                self.assertTrue(plan['java'])
                self.assertIn('-PdreamechoAndroid=true', plan['steps'][0])
                self.assertEqual(plan['steps'][0][-1], ':app:assembleDebug')

    def test_python_sdk_uses_python_checks_only(self):
        plan = module.make_plan(['packages/dreamecho-sdk-python/src/dreamecho_sdk/__init__.py'])
        self.assertTrue(plan['python_deps'])
        self.assertFalse(plan['node'])
        self.assertTrue(any('dreamecho_sdk.generated' in step[-1] for step in plan['steps']))

    def test_operations_store_executes_related_postgres_regressions(self):
        plan = module.make_plan(['services/dreamecho-core/internal/operations/adapters/postgres/store.go'])
        step = next(s for s in plan['steps'] if '--package' in s)
        for name in ('TestTwentyConcurrentSameKeyUsesOneRealTransactionIdentity',
                     'TestDispatchConsumesOriginalBudgetOnceAndNeverReopensLogicalStep',
                     'TestUnknownResponseOnlyInspectsOriginalAndDoesNotRelease'):
            self.assertIn(name, step[-1])
        self.assertNotIn('TestAuthorCapabilityCoreMayLockHealthButCannotRewriteIt', step[-1])

    def test_unmapped_operations_file_cannot_pass_under_another_files_tests(self):
        prefix = 'services/dreamecho-core/internal/operations/adapters/postgres/'
        with self.assertRaisesRegex(ValueError, 'unmapped.go'):
            module.make_plan([prefix + 'unmapped.go', prefix + 'store.go'])

    def test_platform_postgres_runs_its_real_database_package(self):
        package = './services/dreamecho-core/platform/postgres'
        plan = module.make_plan([package.removeprefix('./') + '/manager.go'])
        self.assertTrue(plan['postgres'])
        self.assertIn([module.sys.executable, 'scripts/dreamecho_core_check.py',
                       '--allow-disposable-database', '--package', package], plan['steps'])

    def test_manual_integration_change_compiles_without_database(self):
        package = './services/dreamecho-core/internal/operations/adapters/postgres'
        plan = module.make_plan([package.removeprefix('./') + '/approved_release_real_flow_integration_test.go'])
        self.assertFalse(plan['postgres'])
        self.assertTrue(plan['go'])
        self.assertEqual(plan['steps'], [['go', 'test', '-tags=integration', '-run=^$', package]])

    def test_go_testdata_routes_to_its_owning_package(self):
        plan = module.make_plan(['services/dreamecho-core/cmd/api/testdata/author-synthetic-policy-request.json'])
        self.assertIn(['go', 'test', './services/dreamecho-core/cmd/api/...'], plan['steps'])
        self.assertFalse(any('/testdata/' in step[-1] for step in plan['steps']))

    def test_operations_integration_file_selects_its_named_cases(self):
        prefix = 'services/dreamecho-core/internal/operations/adapters/postgres/'
        plan = module.make_plan([prefix + 'generation_adoption_logical_erasure_integration_test.go'])
        db = next(s for s in plan['steps'] if '--package' in s)
        self.assertIn('TestGenerationAdoptionActualLogicalErasurePreservesIndependentSameHash', db[-1])
        self.assertNotIn('TestAuthorCapabilityCoreMayLockHealthButCannotRewriteIt', db[-1])

    def test_operations_unit_tests_do_not_require_database_mapping(self):
        prefix = 'services/dreamecho-core/internal/operations/adapters/postgres'
        plan = module.make_plan([prefix + '/bi_async_test.go'])
        self.assertFalse(plan['postgres'])
        self.assertEqual(plan['steps'], [['go', 'test', './' + prefix + '/...']])

    def test_operations_sql_fixture_selects_the_test_that_loads_it(self):
        prefix = 'services/dreamecho-core/internal/operations/adapters/postgres'
        plan = module.make_plan([prefix + '/testdata/author_capability_procurement_cases.sql'])
        db = next(s for s in plan['steps'] if '--package' in s)
        self.assertEqual(db[-1], '^(TestAuthorCapabilityDatabaseFoundation)$')

    def test_manifest_refresh_does_not_expand_a_tooling_pr_to_contract_suite(self):
        plan = module.make_plan(['scripts/dreamecho_d1_check.py', 'contracts/build-manifest.json'])
        self.assertEqual(sum('scripts/dreamecho_generate.py' in step for step in plan['steps']), 1)
        self.assertFalse(any('scripts/dreamecho_contracts.py' in step for step in plan['steps']))
        self.assertFalse(plan['postgres'])

    def test_build_and_architecture_request_their_toolchains(self):
        studio = module.make_plan(['apps/dreamecho-studio/vite.config.ts'])
        self.assertIn(['pnpm', '--filter', '@dreamecho/studio', 'build'], studio['steps'])
        architecture = module.make_plan(['architecture-policy.json'])
        self.assertTrue(all(architecture[key] for key in ('node', 'java', 'python_deps')))

    def test_deleted_tooling_test_runs_remaining_directory(self):
        plan = module.make_plan(['tests/tooling/test_missing_deleted.py'])
        self.assertTrue(any('discover' in s and 'tests/tooling' in s for s in plan['steps']))

    def test_credential_change_runs_only_mocked_credential_tests(self):
        plan = module.make_plan(['scripts/dreamecho_deepseek_credential.py'])
        self.assertTrue(any('tests.tooling.test_deepseek_credential' in s for s in plan['steps']))
        self.assertFalse(plan['postgres'])

    def test_unknown_fails_closed(self):
        with self.assertRaises(ValueError):
            module.make_plan(['mystery/source.xyz'])

if __name__ == '__main__': unittest.main()
