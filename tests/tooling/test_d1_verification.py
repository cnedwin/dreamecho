"""Verifier behavior only; synthetic report fixtures are not product acceptance."""
from __future__ import annotations

import hashlib
import importlib.util
import json
import os
from pathlib import Path
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]


class D1VerificationTests(unittest.TestCase):
    def tool(self):
        path = ROOT / 'scripts/dreamecho_d1_check.py'
        self.assertTrue(path.is_file(), 'D1 verification entrypoint is missing')
        spec = importlib.util.spec_from_file_location('dreamecho_d1_check_tests', path)
        module = importlib.util.module_from_spec(spec)
        sys.modules[spec.name] = module
        spec.loader.exec_module(module)
        return module

    def test_empty_interrupted_or_contradictory_go_suite_cannot_pass(self):
        tool = self.tool()
        def rows(*values):
            return '\n'.join(json.dumps(v) for v in values)
        run = {'Action': 'run', 'Package': 'dreamecho.local/core/p', 'Test': 'TestExample'}
        passed = dict(run, Action='pass')
        done = {'Action': 'pass', 'Package': run['Package']}
        valid = rows(run, passed, done)
        self.assertEqual(tool.parse_go_json(valid, 0)['status'], 'PASS')
        for text, code in [('', 0), (rows(run), 0), (rows(passed, done), 0),
                           (rows(run, passed, dict(passed, Action='fail'), done), 0),
                           (valid, 1), (rows(run, passed, dict(done, Action='fail')), 0)]:
            with self.subTest(text=text, code=code):
                self.assertEqual(tool.parse_go_json(text, code)['status'], 'FAIL')
        skipped = rows(run, dict(passed, Action='skip'), done)
        self.assertEqual(tool.parse_go_json(skipped, 0)['status'], 'PARTIAL')

    def test_junit_uses_testcase_results_and_refuses_empty_or_malformed_evidence(self):
        tool = self.tool()
        self.assertEqual(tool.parse_junit('<testsuites><testcase name="a"/></testsuites>', 0)['status'], 'PASS')
        skipped = '<testsuites><testcase name="a"><skipped/></testcase></testsuites>'
        self.assertEqual(tool.parse_junit(skipped, 0)['status'], 'PARTIAL')
        for text, code in [('<testsuites/>', 0), ('not XML', 0),
                           ('<testsuites><testcase name="work/empty.test.mjs"/></testsuites>',0),
                           ('<testsuites><testcase name="a"><failure/></testcase></testsuites>', 0),
                           ('<testsuites><testcase name="a"/></testsuites>', 7)]:
            with self.subTest(text=text, code=code):
                self.assertEqual(tool.parse_junit(text, code)['status'], 'FAIL')

    def test_unittest_summary_requires_exact_counts_and_exit_status(self):
        tool = self.tool()
        report = {'status': 'PASS', 'testsRun': 2, 'discoveredTests': 2, 'failures': 0,
                  'errors': 0, 'skipped': 0, 'expectedFailures': 0, 'unexpectedSuccesses': 0,
                  'cases': [{'id': 'test.a', 'status': 'PASS'}, {'id': 'test.b', 'status': 'PASS'}]}
        def marker(value):
            return 'DREAMECHO_D1_SUITE_RESULT=' + json.dumps(value)
        self.assertEqual(tool.parse_unittest_marker(marker(report), 0)['status'], 'PASS')
        for changed, code in [(dict(report, testsRun=0), 0), (dict(report, testsRun=1), 0),
                              (dict(report, skipped=1), 0), (report, 1),
                              (dict(report, cases=[]), 0),(dict(report,cases=[None,None]),0),
                              (dict(report,discoveredTests=True),0)]:
            with self.subTest(changed=changed, code=code):
                self.assertEqual(tool.parse_unittest_marker(marker(changed), code)['status'], 'FAIL')
        self.assertEqual(tool.parse_unittest_marker(marker(report) + '\n' + marker(report), 0)['status'], 'FAIL')

    def test_real_child_failure_is_saved_with_hash_and_logs_are_immutable(self):
        tool = self.tool()
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp)
            step = tool.Step('negative', (sys.executable, '-c', 'print("deliberate negative");raise SystemExit(7)'))
            result = tool.run_step(step, ROOT, output, dict(os.environ))
            self.assertEqual(result['status'], 'FAIL')
            self.assertEqual(result['exitCode'], 7)
            data = (output / result['log']).read_bytes()
            self.assertEqual(result['logSha256'], 'sha256:' + hashlib.sha256(data).hexdigest())
            self.assertIn(b'deliberate negative', data)
            with self.assertRaises(FileExistsError):
                tool.run_step(step, ROOT, output, dict(os.environ))

    def test_non_database_children_never_inherit_database_or_provider_credentials(self):
        tool = self.tool()
        environment = dict(os.environ, DREAMECHO_TEST_DATABASE_URL='private-admin', PGPASSWORD='private-db',
                           OPENAI_API_KEY='private-provider', AWS_SECRET_ACCESS_KEY='private-cloud')
        with tempfile.TemporaryDirectory() as temp:
            output = Path(temp)
            code = 'import os,json;print(json.dumps(sorted(k for k in os.environ if k in {"DREAMECHO_TEST_DATABASE_URL","PGPASSWORD","OPENAI_API_KEY","AWS_SECRET_ACCESS_KEY"})))'
            result = tool.run_step(tool.Step('client-behavior', (sys.executable, '-c', code)), ROOT, output, environment)
            self.assertEqual(result['status'], 'PASS')
            self.assertEqual(json.loads((output / result['log']).read_text('utf-8')), [])

    def test_only_exact_database_runners_receive_the_explicit_test_connection(self):
        tool = self.tool()
        environment = {'PATH': os.environ['PATH'], 'DREAMECHO_TEST_DATABASE_URL': 'private-admin', 'OPENAI_API_KEY': 'private-provider'}
        for name, script in [('postgres-core', 'scripts/dreamecho_core_check.py'), ('postgres-storage', 'scripts/dreamecho_db_check.py')]:
            planned = tool.Step(name, (sys.executable, script, '--allow-disposable-database'))
            clean = tool.step_environment(planned, environment)
            self.assertEqual(clean['DREAMECHO_TEST_DATABASE_URL'], 'private-admin')
            self.assertNotIn('OPENAI_API_KEY', clean)
            forged = tool.Step(name, (sys.executable, '-c', 'pass'))
            self.assertNotIn('DREAMECHO_TEST_DATABASE_URL', tool.step_environment(forged, environment))

    def test_static_missing_required_evidence_or_source_mutation_never_pass(self):
        tool = self.tool()
        self.assertEqual(tool.aggregate_status([{'status': 'PASS'}], 'a', 'a'), 'PASS')
        self.assertEqual(tool.aggregate_status([{'status': 'PASS'}, {'status': 'NOT_RUN'}], 'a', 'a'), 'PARTIAL')
        self.assertEqual(tool.aggregate_status([{'status': 'PARTIAL'}], 'a', 'a'), 'PARTIAL')
        self.assertEqual(tool.aggregate_status([{'status': 'PASS'}], 'a', 'b'), 'FAIL')
        self.assertEqual(tool.aggregate_status([], 'a', 'a'), 'FAIL')

    def test_native_source_changes_are_bound_but_local_compiler_caches_are_excluded(self):
        tool = self.tool()
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp).resolve()
            app = root / 'apps/dreamecho-player-native/android'
            source = app / 'protocol/src/main/kotlin/Player.kt'
            source.parent.mkdir(parents=True)
            source.write_text('package com.dreamecho.player\n', 'utf-8')
            before = tool.source_inventory(root)
            for cache in ('.gradle', '.kotlin', 'build'):
                path = app / cache / 'local-state.bin'
                path.parent.mkdir(parents=True)
                path.write_bytes(b'local build state')
            self.assertEqual(before, tool.source_inventory(root))
            source.write_text('package com.dreamecho.player\nclass Player\n', 'utf-8')
            self.assertNotEqual(before['sha256'], tool.source_inventory(root)['sha256'])

    def test_frozen_escaping_or_wrong_stage_report_paths_are_rejected(self):
        tool = self.tool()
        for path in [ROOT.parent, ROOT / 'docs', ROOT / 'outputs/DreamEcho-Architecture-20261030',
                     ROOT / 'outputs/dreamecho-d0/verification']:
            with self.subTest(path=path), self.assertRaises(ValueError):
                tool.validate_output(ROOT, path)
        self.assertEqual(tool.validate_output(ROOT, ROOT / 'outputs/dreamecho-d1/verification/top-level'),
                         (ROOT / 'outputs/dreamecho-d1/verification/top-level').resolve())

    def test_all_59_full_scenarios_remain_open_despite_passed_components(self):
        tool = self.tool()
        matrix = tool.acceptance_matrix(ROOT, [])
        expected = {f'A{x:02}' for x in range(1, 30)} | {f'P{x:02}' for x in range(1, 9)} | \
                   {f'U{x:02}' for x in range(1, 11)} | {f'L{x:02}' for x in range(1, 13)}
        self.assertEqual({c['id'] for c in matrix['cases']}, expected)
        self.assertEqual(matrix['runtimePass'], 0)
        self.assertTrue(all(c['runtimeStatus'] == 'NOT_RUN' for c in matrix['cases']))
        self.assertTrue(all(c['nextTest'] and c['sourceSha256'] for c in matrix['cases']))
        self.assertTrue(any(c['plannedEvidence'] for c in matrix['cases']))

    def test_private_snapshot_author_and_unknown_commit_cases_are_mandatory(self):
        tool = self.tool()
        names = {
            'internal/content/adapters/postgres': {
                'TestPrivateDraftCreateReplayAndOriginalConflict',
                'TestPrivateDraftConcurrentOriginalCreatesOnce',
                'TestPrivateDraftSharedBodyErasurePreservesReceiptsAndSuppressesNewKeys',
                'TestPrivateDraftErasureCannotRestoreBodyOrRewriteMetadata',
                'TestPrivateDraftMissingOriginalReceiptCannotCommitPartialSnapshot',
                'TestPrivateDraftAccountScopeRLSAndRuntimeDiscoveryHaveNoGrants',
                'TestPrivateDraftErasureSerializesNewKeyAdmission',
                'TestPrivateDraftConcurrentMissingInspectionsDoNotDeadlockCreation',
                'TestPrivateDraftSchemaHasProtectedTables',
            },
            'internal/operations/adapters/postgres': {
                'TestContentHTTPAuthorCreatesReadsAndRecoversExactPrivateSnapshot',
                'TestContentHTTPUnknownCommitInspectsOriginalReceiptWithoutAnotherSnapshot',
                'TestContentHTTPReadErasureRetainsOriginalReceiptAndDeniesNewKeyResurrection',
                'TestContentHTTPAuthorScopeAndCurrentPlayerCannotReadOrWriteDrafts',
                'TestContentHTTPAuthorityExpiryDuringContentLockRollsBackSnapshot',
                'TestContentHTTPMembershipExpiryDuringContentLockRollsBackSnapshot',
            },
            'internal/identity/adapters/postgres': {
                'TestDevelopmentAuthorFixtureIsDistinctAndResumeNeverGrantsOrRenews',
                'TestHTTPRoleBoundaryAuthenticatesCurrentIdentityBeforeForbidden',
                'TestHTTPAuthorOnlySessionCannotAssumePlayerRole',
            },
        }
        expected = {('dreamecho.local/core/' + module, name) for module, tests in names.items() for name in tests}
        self.assertFalse(expected - tool.REQUIRED_CORE_TESTS)

    def test_core_mandatory_counts_follow_the_inventory_and_missing_new_case_fails(self):
        # Synthetic Go reports exercise verifier behavior only, never product evidence.
        tool = self.tool()
        omitted_cases = [
            ('dreamecho.local/core/internal/operations/adapters/postgres',
             'TestContentHTTPUnknownCommitInspectsOriginalReceiptWithoutAnotherSnapshot'),
            ('dreamecho.local/core/internal/content/adapters/postgres',
             'TestPrivateDraftRevisionUpgradePreservesExistingAvailableAndErasedCreation'),
            ('dreamecho.local/core/internal/operations/adapters/postgres',
             'TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect'),
            ('dreamecho.local/core/internal/memory/adapters/postgres',
             'TestAccountAddressPreferenceUpgradePreservesUnprovenMetadataAndProvesOnlyEmpty'),
            ('dreamecho.local/core/internal/operations/adapters/postgres',
             'TestPreferenceHTTPUnknownCommitRecoversOriginalWithoutRepeatingAccountMutation'),
            ('dreamecho.local/core/internal/memory/adapters/postgres',
             'TestAccountAddressPreferenceForgetSQLCannotForgeClockReceiptOrRetirement'),
            ('dreamecho.local/core/internal/operations/adapters/postgres',
             'TestPreferenceForgetHTTPUnknownCommitRecoversOriginalWithoutRepeatingErasure'),
            ('dreamecho.local/core/internal/operations/adapters/composition',
             'TestDevelopmentStudioEntryIsScriptlessAndKeepsAuthorRootPrivate'),
        ]
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary).resolve()
            for index, missing in enumerate([None, *omitted_cases]):
                directory = root / 'outputs/dreamecho-d1/verification/core' / str(index)
                directory.mkdir(parents=True)
                present = tool.REQUIRED_CORE_TESTS - ({missing} if missing else set())
                rows = []
                for package, test in sorted(present):
                    rows.extend([{'Action': action, 'Package': package, 'Test': test} for action in ('run', 'pass')])
                rows.extend({'Action': 'pass', 'Package': package} for package in sorted({p for p, _ in present}))
                raw = ('\n'.join(json.dumps(row) for row in rows) + '\n').encode()
                parsed = tool.parse_go_json(raw.decode(), 0)
                report = {'status': 'PASS', 'databaseVersion': 170011, 'topLevelTests': parsed['testsRun'],
                          'subtests': parsed['subtests'], 'skipped': 0, 'exitCode': 0,
                          'logSha256': tool.sha256(raw), 'reportDirectory': directory.relative_to(root).as_posix()}
                (directory / 'go-test.jsonl').write_bytes(raw)
                (directory / 'summary.json').write_text(json.dumps(report), encoding='utf-8')
                result = tool.read_core_evidence(root, 'DREAMECHO_CORE_RESULT=' + json.dumps(report), 0)
                self.assertEqual(result['requiredCases'], len(tool.REQUIRED_CORE_TESTS))
                self.assertEqual(result['passedRequiredCases'], len(present))
                self.assertEqual(result['status'], 'PASS' if missing is None else 'FAIL')
                if missing:
                    self.assertIn('::'.join(missing), result['missingRequiredCases'])

    def test_explicit_account_preference_uses_one_inventory_with_all_real_pg_boundaries(self):
        tool = self.tool()
        from scripts import dreamecho_core_check as core
        expected = {
            'internal/memory/adapters/postgres': {
                'TestAccountAddressPreferenceCreatesReadsAndPreservesOriginalMetadata',
                'TestAccountAddressPreferenceTwentySameKeyAndTwoDeviceCAS',
                'TestAccountAddressPreferenceCorrectionErasesBothBodiesAndAllowsNewSameTextSource',
                'TestAccountAddressPreferenceProvablyEmptyGovernanceCanInitialize',
                'TestAccountAddressPreferencePrimitiveMetadataNeverAppearsEmptyOrPollutesReadyHead',
                'TestAccountAddressPreferenceCorrectionBindsFactKindAndOriginalBeforeCAS',
                'TestAccountAddressPreferenceAccountRLSResidencyAndSourceDoNotLeak',
                'TestAccountAddressPreferenceUncontrolledSuppressionRaceRollsBack',
                'TestAccountAddressPreferenceDirectSQLCannotOrphanForgeRestoreOrAttachProof',
                'TestAccountAddressPreferenceCanceledGovernanceReadPreservesDatabaseFailure',
                'TestAccountAddressPreferenceProofFunctionsHaveNoCallableOrBroadPrivilege',
                'TestAccountAddressPreferenceErasedMetadataCannotRestoreEitherBody',
                'TestAccountAddressPreferenceSchemaHasProtectedMetadata',
                'TestAccountAddressPreferenceUpgradePreservesUnprovenMetadataAndProvesOnlyEmpty',
            },
            'internal/operations/adapters/postgres': {
                'TestPreferenceHTTPUnknownCommitRecoversOriginalWithoutRepeatingAccountMutation',
                'TestPreferenceHTTPReadUnknownOutcomeNeverReturnsAssembledPrivateBody',
                'TestPreferenceHTTPTwoDevicesCASAndChangedKeyRemainDistinctConflicts',
                'TestPreferenceHTTPForeignOwnerAndWrongSourceReferenceNeverDiscloseOrRetireCurrent',
                'TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched',
                'TestPreferenceHTTPInvalidUnicodeIsKnownRejectionWithoutInitializingAccount',
                'TestPreferenceHTTPValidAuthorCannotReadOrEditPlayerProfileAndRetainsAuthorSession',
                'TestPreferenceHTTPExplicitAccountNameCorrectsWithOriginalMetadataOnlyReceipt',
                'TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress',
                'TestPreferenceHTTPSuppliedEmptyScopesAreInvalidBeforeAccountProjection',
                'TestPreferenceHTTPAuthorityExpiryDuringAccountLockRollsBackAllEvidence',
                'TestPreferenceHTTPMembershipExpiryDuringAccountLockRollsBackAllEvidence',
            },
        }
        cases = {('dreamecho.local/core/' + module, name) for module, names in expected.items() for name in names}
        self.assertEqual(sum(map(len, expected.values())), 26)
        self.assertFalse(cases - tool.REQUIRED_CORE_TESTS)
        self.assertIs(tool.REQUIRED_CORE_TESTS, core.REQUIRED_CORE_TESTS)

    def test_forget_and_studio_entry_require_every_named_core_component(self):
        tool = self.tool()
        groups = {
            'internal/memory/adapters/postgres': {
                'TestAccountAddressPreferenceForgetClearsTrueHistoryAndAllowsNewSameText',
                'TestAccountAddressPreferenceForgetTwentyOriginalsAndTwoDeviceCAS',
                'TestAccountAddressPreferenceForgetRejectsWrongTargetScopeAndUnavailableGovernance',
                'TestAccountAddressPreferenceForgetOriginalKindFingerprintAndAlreadyClearedAreDistinct',
                'TestAccountAddressPreferenceForgetMissingClosureAndResurrectionRollback',
                'TestAccountAddressPreferenceForgetSQLCannotForgeClockReceiptOrRetirement',
                'TestAccountAddressPreferenceForgetPublicSuppressionIdentityCannotBeReused',
                'TestAccountAddressPreferenceForgetUpgradePreservesActiveOriginalAndUnprovenAccounts',
            },
            'internal/operations/adapters/postgres': {
                'TestPreferenceForgetHTTPUnknownCommitRecoversOriginalWithoutRepeatingErasure',
                'TestPreferenceForgetHTTPCASWithCorrectionHasOneCurrentOutcome',
                'TestPreferenceForgetHTTPInactiveTargetAndChangedKeyNeverAffectNewState',
                'TestPreferenceForgetHTTPMissingAddressNeverInitializesFakeProfileOrOriginalProof',
                'TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource',
                'TestPreferenceForgetHTTPAuthorityExpiryWhileWaitingPreservesCurrentBody',
                'TestPreferenceForgetHTTPMembershipExpiryWhileWaitingPreservesCurrentBody',
            },
            'internal/operations/adapters/composition': {
                'TestDevelopmentStudioEntryIsScriptlessAndKeepsAuthorRootPrivate',
                'TestDevelopmentPlayerStudioPairingUsesConfiguredPortAndPrivateMarker',
                'TestDevelopmentStudioNavigationRejectsCallerTargetsAndUntrustedHosts',
            },
        }
        expected = {('dreamecho.local/core/' + package, name) for package, names in groups.items() for name in names}
        self.assertEqual(len(expected), 18)
        self.assertFalse(expected - tool.REQUIRED_CORE_TESTS)

    def test_explicit_preference_junit_leaf_inventory_matches_planned_component_evidence(self):
        # Actual reporter shape is a fixture for joining evidence, not acceptance.
        tool = self.tool()
        parsed = tool.parse_junit((ROOT / 'tests/tooling/fixtures/preference-client-leaves.xml').read_text('utf-8'), 0)
        self.assertEqual(parsed['status'], 'PASS')
        self.assertEqual(parsed['testsRun'], 47)
        names = {case['test'] for case in parsed['cases']}
        planned = {e['test'] for row in tool.planned_evidence().values() for e in row if e['component'] == 'client-behavior'}
        self.assertFalse(names - planned)
        self.assertFalse('account profile and tenant identity stay fixed across newer preference revisions' in planned)
        self.assertFalse('bodyless preference witnesses reject changed facts at the same revision after body hiding' in planned)

    def test_preference_write_error_privacy_leaves_are_exact_required_components(self):
        # Exact leaf names from the real final reporter; this only tests evidence wiring.
        tool = self.tool()
        names = {
            'only the exact typed account revision conflict carries stale-view evidence',
            'a typed account revision conflict hides stale server bodies while preserving the draft session and metadata witness',
            'an old account conflict cannot hide an independently refreshed newer server source',
            'an unknown write hides the old revision two',
            'a late unknown response keeps a separately refreshed revision three',
            'an HTTP profile source 403 hides displayed private bodies without clearing the member session or local draft',
        }
        plan = tool.planned_evidence()
        for scenario in ('A18', 'U03', 'U07'):
            planned = {row['test'] for row in plan[scenario] if row['component'] == 'client-behavior'}
            with self.subTest(scenario=scenario):
                self.assertFalse(names - planned)
        fixture = tool.parse_junit((ROOT / 'tests/tooling/fixtures/preference-client-leaves.xml').read_text('utf-8'), 0)
        actual = [row['test'] for row in fixture['cases']]
        self.assertTrue(all(actual.count(name) == 1 for name in names))
        self.assertNotIn('an unknown account write hides only its captured server body and preserves original-only recovery',
                         {row['test'] for rows in plan.values() for row in rows if row['component'] == 'client-behavior'})

    def test_forget_leaf_names_and_full_scenario_boundaries_cannot_be_lost(self):
        # Captured JUnit ancestry is a verifier fixture, never product acceptance.
        tool = self.tool()
        parsed = tool.parse_junit((ROOT / 'tests/tooling/fixtures/forget-client-leaves.xml').read_text('utf-8'), 0)
        self.assertEqual(parsed['status'], 'PASS')
        self.assertEqual(parsed['testsRun'], 53)
        names = [row['test'] for row in parsed['cases']]
        self.assertEqual(len(names), len(set(names)))
        plan = tool.planned_evidence()
        planned = {row['test'] for rows in plan.values() for row in rows if row['component'] == 'client-behavior'}
        self.assertFalse(set(names) - planned)
        for parent in ('forget failures hide only the corresponding server body without retiring sources or replacing the original',
                       'account snapshot intervals follow the shared v2 event policy with bodyless witnesses'):
            self.assertNotIn(parent, planned)
        for scenario, expected in {
            'A18': {'an unknown forget only reads its original receipt even after an authorized cleared view',
                    'TestPreferenceForgetHTTPUnknownCommitRecoversOriginalWithoutRepeatingErasure'},
            'A24': {'TestDevelopmentStudioEntryIsScriptlessAndKeepsAuthorRootPrivate',
                    'TestPreferenceForgetHTTPMembershipExpiryWhileWaitingPreservesCurrentBody'},
            'U07': {'TestAccountAddressPreferenceForgetSQLCannotForgeClockReceiptOrRetirement',
                    'a committed forget retires its immutable old source even after its body was already hidden'},
        }.items():
            self.assertFalse(expected - {row['test'] for row in plan[scenario]})
        matrix = tool.acceptance_matrix(ROOT, [])
        self.assertTrue(all(case['runtimeStatus'] == 'NOT_RUN' for case in matrix['cases']))

    def test_explicit_preferences_are_partial_account_components_and_never_full_profile_acceptance(self):
        tool = self.tool()
        plan = tool.planned_evidence()
        expected = {
            'A18': {'TestPreferenceHTTPUnknownCommitRecoversOriginalWithoutRepeatingAccountMutation',
                    'TestPreferenceHTTPReadUnknownOutcomeNeverReturnsAssembledPrivateBody',
                    'an unknown preference command only reads its original identity despite current value agreement'},
            'A24': {'TestAccountAddressPreferenceProofFunctionsHaveNoCallableOrBroadPrivilege',
                    'TestPreferenceHTTPAuthorityExpiryDuringAccountLockRollsBackAllEvidence',
                    'TestPreferenceHTTPMembershipExpiryDuringAccountLockRollsBackAllEvidence',
                    'TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress',
                    'TestPreferenceHTTPSuppliedEmptyScopesAreInvalidBeforeAccountProjection'},
            'U01': {'TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched'},
            'U03': {'TestAccountAddressPreferenceCorrectionBindsFactKindAndOriginalBeforeCAS',
                    'TestPreferenceHTTPExplicitAccountNameCorrectsWithOriginalMetadataOnlyReceipt',
                    'setting an account name freezes one original and preserves later typing while its receipt arrives'},
            'U07': {'TestAccountAddressPreferenceCorrectionErasesBothBodiesAndAllowsNewSameTextSource',
                    'TestAccountAddressPreferenceErasedMetadataCannotRestoreEitherBody',
                    'long-lived account command frames retain source metadata and value hashes without old or retired name bodies'},
            'U08': {'TestPreferenceHTTPForeignOwnerAndWrongSourceReferenceNeverDiscloseOrRetireCurrent',
                    'explicit preference sources require an exact typed source revision hash and governance identity'},
            'U09': {'TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched'},
        }
        steps = {}
        seen = set()
        for scenario, names in expected.items():
            self.assertTrue(names <= {e['test'] for e in plan[scenario]})
            for entry in plan[scenario]:
                key = (entry['component'], entry.get('package'), entry['test'])
                if key in seen:
                    continue
                seen.add(key)
                record = steps.setdefault(entry['component'], {'name': entry['component'], 'status': 'PASS', 'testResult': {'cases': []}})
                record['testResult']['cases'].append(dict(entry, status='PASS'))
        matrix = tool.acceptance_matrix(ROOT, list(steps.values()))
        self.assertEqual(matrix['total'], 59)
        self.assertEqual(matrix['runtimePass'], 0)
        self.assertEqual(matrix['runtimeNotRun'], 59)
        self.assertTrue(all(case['runtimeStatus'] == 'NOT_RUN' for case in matrix['cases']))
        for case in matrix['cases']:
            if case['id'] in expected:
                self.assertEqual(case['coverage'], 'PARTIAL_COMPONENT_ONLY')
        self.assertTrue(all('next AI turn' in e.get('scope', '') for e in plan['U03']))

    def test_cas_store_and_http_boundaries_are_all_mandatory(self):
        tool = self.tool()
        names = {
            'internal/content/adapters/postgres': {
                'TestPrivateDraftRevisionSchemaHasProtectedTables',
                'TestPrivateDraftRevisionHeadAndHistoryPreserveOriginalCreate',
                'TestPrivateDraftRevisionConcurrentSameKeyIsOneUpdate',
                'TestPrivateDraftRevisionDifferentKeysHaveOneCASWinner',
                'TestPrivateDraftRevisionDirectSQLCannotForgeETag',
                'TestPrivateDraftRevisionWrongQueryTargetHasTypedMismatch',
                'TestPrivateDraftRevisionOrphanForgedPredecessorAndHeadAreRejected',
                'TestPrivateDraftRevisionChangedOriginalInputsConflictBeforeCAS',
                'TestPrivateDraftRevisionHistoricalHashErasureKeepsOtherVersionsAndOriginalMeaning',
                'TestPrivateDraftRevisionAccountRLSAndPoolReuse',
                'TestPrivateDraftRevisionEraseRaceCannotAdmitSuppressedSuccessor',
                'TestPrivateDraftRevisionContextExpiryDuringHeadLockLeavesNoChanges',
                'TestPrivateDraftRevisionUpgradePreservesExistingAvailableAndErasedCreation',
            },
            'internal/operations/adapters/postgres': {
                'TestContentRevisionHTTPUpdatesAndPreservesOriginalCreation',
                'TestContentRevisionHTTPReadWrongTargetCannotBorrowOriginalReceipt',
                'TestContentRevisionHTTPDuplicateWriteHeadersAreInvalid',
                'TestContentRevisionHTTPRejectsMissingStaleAndRetargetedWrites',
                'TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect',
                'TestContentRevisionHTTPForeignAuthorAndPlayerCannotUseDraftAuthority',
                'TestContentRevisionHTTPAuthorityExpiryDuringContentLockRollsBackUpdate',
                'TestContentRevisionHTTPMembershipExpiryDuringContentLockRollsBackUpdate',
            },
        }
        expected = {('dreamecho.local/core/' + module, name) for module, tests in names.items() for name in tests}
        self.assertEqual(sum(map(len, names.values())), 21)
        self.assertFalse(expected - tool.REQUIRED_CORE_TESTS)

    def test_cas_unknown_and_current_author_evidence_never_complete_a_full_scenario(self):
        tool = self.tool()
        plan = tool.planned_evidence()
        expected = {
            'A18': {'TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect',
                    'unknown CAS cannot be resolved by head or history and blocks both kinds of new write',
                    'pasting the same update read reference retains its locally frozen strong tag and content binding',
                    'a same-hash erasure during an in-flight CAS keeps late ACKs bodyless and preserves its own terminal receipt',
                    'switching credentials disposes an in-flight update before a late ACK can adopt a revision',
                    'an unknown new-package creation also blocks CAS and exhausted revisions never rekey automatically',
                    'CAS owns admission before a creation reference can be imported',
                    'creation owns admission before an update reference can be imported',
                    'a late write ACK cannot clear an active erasure read or admit a different target',
                    'creation late available', 'creation late erased', 'creation late failure',
                    'update late available', 'update late erased', 'update late failure'},
            'A23': {'TestPrivateDraftRevisionConcurrentSameKeyIsOneUpdate',
                    'TestPrivateDraftRevisionDifferentKeysHaveOneCASWinner',
                    'TestPrivateDraftRevisionDirectSQLCannotForgeETag',
                    'TestPrivateDraftRevisionUpgradePreservesExistingAvailableAndErasedCreation',
                    'TestContentRevisionHTTPDuplicateWriteHeadersAreInvalid',
                    'TestContentRevisionHTTPUpdatesAndPreservesOriginalCreation',
                    'revision input and preview navigation remain bounded without guessing paired ports',
                    'history selection', 'original selection', 'original load', 'head load',
                    'history load', 'new definition', 'new snapshot', 'new revision', 'creation recovery'},
            'A24': {'TestPrivateDraftRevisionAccountRLSAndPoolReuse',
                    'TestContentRevisionHTTPForeignAuthorAndPlayerCannotUseDraftAuthority',
                    'TestContentRevisionHTTPAuthorityExpiryDuringContentLockRollsBackUpdate',
                    'TestContentRevisionHTTPMembershipExpiryDuringContentLockRollsBackUpdate'},
        }
        steps = {}
        for scenario, required in expected.items():
            self.assertTrue(required <= {item['test'] for item in plan[scenario]})
            for item in plan[scenario]:
                step = steps.setdefault(item['component'], {'name': item['component'], 'status': 'PASS', 'testResult': {'cases': []}})
                step['testResult']['cases'].append(dict(item, status='PASS'))
        matrix = tool.acceptance_matrix(ROOT, list(steps.values()))
        self.assertEqual(matrix['runtimePass'], 0)
        self.assertEqual(matrix['runtimeNotRun'], 59)
        self.assertTrue(all(case['runtimeStatus'] == 'NOT_RUN' for case in matrix['cases']))
        self.assertTrue(all(case['coverage'] == 'PARTIAL_COMPONENT_ONLY'
                            for case in matrix['cases'] if case['id'] in expected))
        self.assertTrue(all(item['evidenceLevel'] == 'COMPONENT_ONLY' and item['certifiesFullScenario'] is False
                            for item in plan['A23']))

    def test_nested_junit_evidence_maps_all_cas_leaves_without_promoting_parent_suites(self):
        # This is the shape emitted by Node's JUnit reporter, not product evidence.
        tool = self.tool()
        raw = (ROOT / 'tests/tooling/fixtures/cas-client-leaves.xml').read_text('utf-8')
        parsed = tool.parse_junit(raw, 0)
        self.assertEqual(parsed['status'], 'PASS')
        self.assertEqual(parsed['testsRun'], 17)
        names = {case['test'] for case in parsed['cases']}
        parents = {
            'original update recovery excludes every target adoption and new write until its read completes',
            'an admitted write excludes importing another kind of original during its asynchronous fingerprint',
            'a superseded write response cannot mutate the next admitted original',
        }
        plan = tool.planned_evidence()
        planned = {e['test'] for row in plan.values() for e in row if e['component'] == 'client-behavior'}
        self.assertTrue(names <= planned)
        self.assertFalse(parents & planned)
        self.assertFalse(parents & names)

    def test_passed_client_step_requires_each_planned_leaf_exactly_once(self):
        # Synthetic reports test fail-closed evidence joining, not client behavior.
        tool = self.tool()
        plan = tool.planned_evidence()
        required = {e['test'] for row in plan.values() for e in row if e['component'] == 'client-behavior'}
        raw = (ROOT / 'tests/tooling/fixtures/cas-client-leaves.xml').read_text('utf-8')
        nested = tool.parse_junit(raw, 0)['cases']
        with tempfile.TemporaryDirectory() as temp:
            path = str(ROOT / 'tests/tooling/fixtures/cas-client-leaves.xml')
            emit = f'from pathlib import Path;print(Path({path!r}).read_text(encoding="utf-8"))'
            incomplete = tool.run_step(tool.Step('client-behavior', (sys.executable, '-c', emit), 'junit'),
                                       ROOT, Path(temp), dict(os.environ))
            self.assertEqual(incomplete['status'], 'FAIL',
                             'Passing JUnit with omitted planned leaves must fail the actual runner')
        nested_names = {case['test'] for case in nested}
        cases = nested + [{'id': 'other.mjs::' + name, 'test': name, 'status': 'PASS'}
                          for name in sorted(required - nested_names)]
        def checked(values, status='PASS', name='client-behavior'):
            return tool.verify_planned_client_evidence({'name': name, 'status': status,
                'testResult': {'status': status, 'cases': values}})
        complete = checked(cases)
        self.assertEqual(complete['status'], 'PASS')
        self.assertEqual(complete['clientMapping']['plannedUniqueCases'], len(required))
        self.assertEqual(complete['clientMapping']['matchedUniqueCases'], len(required))
        for leaf in nested_names:
            with self.subTest(missing=leaf):
                result = checked([case for case in cases if case['test'] != leaf])
                self.assertEqual(result['status'], 'FAIL')
                self.assertEqual(result['clientMapping']['missingNames'], [leaf])
                self.assertEqual(tool.aggregate_status([result], 'stable', 'stable'), 'FAIL')
        leaf = next(iter(nested_names))
        duplicate = checked(cases + [{'id': 'another-file.mjs::' + leaf, 'test': leaf, 'status': 'PASS'}])
        self.assertEqual(duplicate['status'], 'FAIL')
        self.assertEqual(duplicate['clientMapping']['ambiguousNames'], [leaf])
        self.assertEqual(checked([], 'NOT_RUN')['status'], 'NOT_RUN')
        self.assertEqual(checked([], name='other-component')['status'], 'PASS')
        absent = tool.acceptance_matrix(ROOT, [])
        self.assertEqual(absent['runtimePass'], 0)
        self.assertEqual(absent['runtimeNotRun'], 59)

    def test_studio_snapshot_evidence_stays_partial_and_preserves_all_full_scenarios(self):
        tool = self.tool()
        plan = tool.planned_evidence()
        expected = {
            'A18': {'late original draft ACK cannot populate a replacement author session',
                    'unknown draft creation only inspects the frozen original and not-located never admits another write'},
            'A23': {'TestContentHTTPAuthorCreatesReadsAndRecoversExactPrivateSnapshot',
                    'TestContentHTTPReadErasureRetainsOriginalReceiptAndDeniesNewKeyResurrection'},
            'A24': {'TestPrivateDraftAccountScopeRLSAndRuntimeDiscoveryHaveNoGrants',
                    'TestContentHTTPAuthorScopeAndCurrentPlayerCannotReadOrWriteDrafts',
                    'TestHTTPRoleBoundaryAuthenticatesCurrentIdentityBeforeForbidden'},
        }
        steps = {}
        for scenario, required in expected.items():
            self.assertTrue(required <= {item['test'] for item in plan[scenario]})
            for item in plan[scenario]:
                step = steps.setdefault(item['component'], {'name': item['component'], 'status': 'PASS', 'testResult': {'cases': []}})
                step['testResult']['cases'].append(dict(item, status='PASS'))
        matrix = tool.acceptance_matrix(ROOT, list(steps.values()))
        self.assertEqual(matrix['runtimePass'], 0)
        self.assertEqual(matrix['runtimeNotRun'], matrix['total'])
        self.assertTrue(all(case['runtimeStatus'] == 'NOT_RUN' for case in matrix['cases']))
        for case in matrix['cases']:
            if case['id'] in expected:
                self.assertEqual(case['coverage'], 'PARTIAL_COMPONENT_ONLY')
        self.assertTrue(all(item['evidenceLevel'] == 'COMPONENT_ONLY' and item['certifiesFullScenario'] is False
                            for item in plan['A23']))

    def test_component_classification_is_structured_and_full_certification_is_rejected(self):
        # Scope prose is presentation only. Neither translated wording nor a
        # claimed full-result flag can promote a component into acceptance.
        tool = self.tool()
        plan = tool.planned_evidence()
        for rows in plan.values():
            for row in rows:
                row['scope'] = '组件验证；完整产品场景未执行'
        original = tool.planned_evidence
        try:
            tool.planned_evidence = lambda: plan
            matrix = tool.acceptance_matrix(ROOT, [])
            self.assertEqual(matrix['runtimeNotRun'], 59)
            self.assertEqual(matrix['runtimePass'], 0)
            first = next(row for rows in plan.values() for row in rows)
            first['certifiesFullScenario'] = True
            with self.assertRaises(ValueError):
                tool.acceptance_matrix(ROOT, [])
        finally:
            tool.planned_evidence = original

    def test_client_commands_are_explicit_and_runtime_has_its_own_suite(self):
        tool = self.tool()
        plan = tool.command_plan(ROOT, sys.executable)
        node = next(s for s in plan if s.name == 'client-behavior')
        self.assertIn('--test-reporter=junit', node.argv)
        self.assertEqual(len([p for p in node.argv if p.endswith('.test.mjs')]), 6)
        self.assertNotIn('work', ' '.join(node.argv))
        self.assertTrue(any(s.name == 'runtime-behavior' for s in plan))
        self.assertTrue(any(s.name == 'go-vet' for s in plan))
        integration_compile = next(s for s in plan if s.name == 'go-integration-compile')
        self.assertEqual(integration_compile.argv,
                         ('go', 'test', '-tags=integration', '-run=^$', './services/dreamecho-core/...'))
        self.assertTrue(any(s.name == 'player-web-build' for s in plan))
        self.assertTrue(any(s.name == 'studio-build' for s in plan))

    def test_tooling_discovery_includes_development_launcher(self):
        tool = self.tool()
        def cases(suite):
            for item in suite:
                if isinstance(item, unittest.TestSuite):
                    yield from cases(item)
                else:
                    yield item.id()
        ids = list(cases(tool.load_suite('d1-tooling')))
        self.assertTrue(any(value.endswith('DevelopmentLauncherTests.test_children_never_inherit_admin_or_external_provider_credentials') for value in ids))
        self.assertEqual(len(ids), len(set(ids)))


if __name__ == '__main__':
    unittest.main()
