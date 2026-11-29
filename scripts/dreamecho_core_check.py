"""Run Core Go integration tests against an isolated real PostgreSQL database."""
from __future__ import annotations

import argparse
from dataclasses import dataclass
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_db_check import apply_migrations, prepare_plan
from scripts.dreamecho_paths import plain_path

CORE_PROCESS_TIMEOUT_SECONDS = 420
CORE_GO_PACKAGE_TIMEOUT_SECONDS = 390
CORE_FIXTURE_RECEIPT_LIMIT = 256
CORE_CLEANUP_TIMEOUT_SECONDS = 25


@dataclass(frozen=True)
class OwnedProcessResult:
    returncode: int
    timed_out: bool
    tree_stopped: bool
    error_kind: str | None = None


class _WindowsJob:
    """A private kill-on-close job; the child waits until assignment succeeds."""

    def __init__(self):
        import ctypes
        from ctypes import wintypes
        self.ctypes = ctypes
        self.kernel = ctypes.WinDLL('kernel32', use_last_error=True)
        self.kernel.CreateJobObjectW.argtypes = [ctypes.c_void_p, wintypes.LPCWSTR]
        self.kernel.CreateJobObjectW.restype = wintypes.HANDLE
        self.kernel.SetInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD]
        self.kernel.AssignProcessToJobObject.argtypes = [wintypes.HANDLE, wintypes.HANDLE]
        self.kernel.TerminateJobObject.argtypes = [wintypes.HANDLE, wintypes.UINT]
        self.kernel.QueryInformationJobObject.argtypes = [wintypes.HANDLE, ctypes.c_int, ctypes.c_void_p, wintypes.DWORD, ctypes.c_void_p]
        self.kernel.CloseHandle.argtypes = [wintypes.HANDLE]

        class Limits(ctypes.Structure):
            _fields_ = [('process_time', ctypes.c_longlong), ('job_time', ctypes.c_longlong),
                        ('flags', wintypes.DWORD), ('minimum_working_set', ctypes.c_size_t),
                        ('maximum_working_set', ctypes.c_size_t), ('active_limit', wintypes.DWORD),
                        ('affinity', ctypes.c_size_t), ('priority', wintypes.DWORD), ('scheduling', wintypes.DWORD)]

        class IO(ctypes.Structure):
            _fields_ = [(name, ctypes.c_ulonglong) for name in ('read_operations', 'write_operations', 'other_operations', 'read_bytes', 'write_bytes', 'other_bytes')]

        class Extended(ctypes.Structure):
            _fields_ = [('basic', Limits), ('io', IO), ('process_memory', ctypes.c_size_t),
                        ('job_memory', ctypes.c_size_t), ('peak_process_memory', ctypes.c_size_t), ('peak_job_memory', ctypes.c_size_t)]

        self.handle = self.kernel.CreateJobObjectW(None, None)
        if not self.handle:
            raise ctypes.WinError(ctypes.get_last_error())
        limits = Extended()
        limits.basic.flags = 0x2000  # JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
        if not self.kernel.SetInformationJobObject(self.handle, 9, ctypes.byref(limits), ctypes.sizeof(limits)):
            self.close()
            raise ctypes.WinError(ctypes.get_last_error())

    def assign(self, process):
        if not self.kernel.AssignProcessToJobObject(self.handle, int(process._handle)):
            raise self.ctypes.WinError(self.ctypes.get_last_error())

    def stop(self) -> bool:
        ctypes = self.ctypes
        from ctypes import wintypes

        class Accounting(ctypes.Structure):
            _fields_ = [(name, ctypes.c_longlong) for name in ('user_time', 'kernel_time', 'period_user_time', 'period_kernel_time')] + \
                       [(name, wintypes.DWORD) for name in ('faults', 'total_processes', 'active_processes', 'terminated_processes')]

        if not self.kernel.TerminateJobObject(self.handle, 124):
            return False
        deadline = time.monotonic() + 5
        while time.monotonic() < deadline:
            accounting = Accounting()
            if not self.kernel.QueryInformationJobObject(self.handle, 1, ctypes.byref(accounting), ctypes.sizeof(accounting), None):
                return False
            if accounting.active_processes == 0:
                return True
            time.sleep(.02)
        return False

    def close(self):
        if self.handle:
            self.kernel.CloseHandle(self.handle)
            self.handle = None


def run_owned_process(argv: list[str], cwd: Path, environment: dict[str, str], log, timeout: float) -> OwnedProcessResult:
    """Stop only this launched tree, including test binaries and Runtime fixtures."""
    process = None
    job = None
    timed_out = False
    stopped = True
    error_kind = None
    code = 1
    released = False
    try:
        if os.name == 'nt':
            job = _WindowsJob()
        command = [sys.executable, str(Path(__file__).resolve()), '--owned-test-child', json.dumps(argv)]
        options = {'creationflags': subprocess.CREATE_NO_WINDOW | subprocess.CREATE_NEW_PROCESS_GROUP} if os.name == 'nt' else {'start_new_session': True}
        process = subprocess.Popen(command, cwd=cwd, env=environment, stdin=subprocess.PIPE,
                                   stdout=log, stderr=subprocess.STDOUT, **options)
        # This handshake removes the spawn-before-job-assignment race. The
        # helper cannot launch Go or any grandchild until its private job exists.
        if job is not None:
            job.assign(process)
        process.stdin.write(b'1')
        process.stdin.close()
        released = True
        try:
            code = process.wait(timeout=timeout)
        except subprocess.TimeoutExpired:
            timed_out, code, error_kind = True, 124, 'timeout'
    except OSError as exc:
        error_kind = type(exc).__name__
    finally:
        if process is not None:
            if not released:
                # Assignment failed before the handshake. This exact helper
                # owns no descendants and may be stopped by its Popen handle.
                if process.stdin is not None and not process.stdin.closed:
                    process.stdin.close()
                if process.poll() is None:
                    process.kill()
            if job is not None:
                stopped = job.stop()
            else:
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
                except OSError:
                    stopped = False
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                stopped = False
            if process.stdin is not None and not process.stdin.closed:
                process.stdin.close()
        if job is not None:
            job.close()
    if not stopped:
        code, error_kind = 124, 'owned_process_tree_not_stopped'
    return OwnedProcessResult(code, timed_out, stopped, error_kind)


def owned_process_child() -> int:
    if sys.stdin.buffer.read(1) != b'1':
        return 125
    command = json.loads(sys.argv[2])
    if not isinstance(command, list) or not command or not all(isinstance(v, str) for v in command):
        return 125
    return subprocess.run(command, check=False).returncode


def _plain_cleanup_path(path: Path) -> Path:
    path = plain_path(ROOT, path)
    current = path
    while True:
        info = current.lstat()
        if current.is_symlink() or current.is_junction() or getattr(info, 'st_file_attributes', 0) & 0x400:
            raise ValueError('fixture receipt path contains a reparse point')
        if current.parent == current:
            return path
        current = current.parent


def _cleanup_result(issue: str | None = None) -> dict:
    return {'cleanupUncertain': issue is not None, 'droppedChildren': 0, 'alreadyAbsentChildren': 0,
            'parentDropped': False, 'issues': [issue] if issue else []}


class _CleanupDeadline(Exception):
    pass


def cleanup_owned_databases(dsn: str, parent_name: str, parent_oid: int, owner_oid: int,
                            registry: Path, nonce: str, budget_seconds: float = CORE_CLEANUP_TIMEOUT_SECONDS) -> dict:
    import psycopg
    deadline = time.monotonic() + budget_seconds
    try:
        _plain_cleanup_path(registry)
        remaining = deadline - time.monotonic()
        # libpq rounds very short connect deadlines up to two seconds.
        if remaining < 2:
            raise _CleanupDeadline()
        timeout = min(5, int(remaining))
        initial_ms = min(5000, int(remaining * 1000))
        with psycopg.connect(dsn, autocommit=True, connect_timeout=timeout,
                             options=f'-c statement_timeout={initial_ms} -c lock_timeout={initial_ms}') as admin:
            return cleanup_fixture_databases(admin, parent_name, parent_oid, owner_oid, registry, nonce, deadline=deadline)
    except _CleanupDeadline:
        return _cleanup_result('fixture_cleanup_time_budget_exceeded')
    except (OSError, ValueError):
        return _cleanup_result('invalid_fixture_registry')
    except Exception as exc:
        return _cleanup_result('cleanup_' + type(exc).__name__)


def cleanup_fixture_databases(admin, parent_name: str, parent_oid: int, owner_oid: int,
                             registry: Path, nonce: str, *, deadline: float | None = None) -> dict:
    """Only complete per-run receipts can authorize an exact child database drop."""
    from psycopg import sql
    result = _cleanup_result()
    def issue(reason):
        result['cleanupUncertain'] = True
        result['issues'].append(reason)
    deadline = deadline if deadline is not None else time.monotonic() + CORE_CLEANUP_TIMEOUT_SECONDS
    def check_budget():
        if time.monotonic() >= deadline:
            raise _CleanupDeadline()
    def execute(query, params=()):
        # Each SET is already bounded by the previous/startup five-second
        # statement limit. Reserve that full interval before the next query.
        remaining = deadline - time.monotonic()
        if remaining <= 5:
            raise _CleanupDeadline()
        milliseconds = max(1, min(5000, int((remaining - 5) * 1000)))
        admin.execute("SELECT set_config('statement_timeout',%s,false),set_config('lock_timeout',%s,false)", (str(milliseconds), str(milliseconds)))
        check_budget()
        value = admin.execute(query, params)
        check_budget()
        return value
    try:
        registry = _plain_cleanup_path(registry)
        if not registry.is_dir():
            raise ValueError()
    except (OSError, ValueError):
        issue('invalid_fixture_registry')
        return result
    try:
        parent = execute('SELECT oid,datdba FROM pg_database WHERE datname=%s', (parent_name,)).fetchone()
    except _CleanupDeadline:
        issue('fixture_cleanup_time_budget_exceeded')
        return result
    except Exception as exc:
        issue('cleanup_' + type(exc).__name__)
        return result
    if parent != (parent_oid, owner_oid):
        issue('parent_identity_changed')
        return result
    paths = []
    try:
        with os.scandir(_plain_cleanup_path(registry)) as entries:
            for entry in entries:
                check_budget()
                paths.append(Path(entry.path))
                if len(paths) > CORE_FIXTURE_RECEIPT_LIMIT * 2:
                    issue('fixture_receipt_budget_exceeded')
                    return result
    except _CleanupDeadline:
        issue('fixture_cleanup_time_budget_exceeded')
        return result
    except (OSError, ValueError):
        issue('invalid_fixture_registry')
        return result
    receipts = {}
    for path in paths:
        try:
            check_budget()
            path = _plain_cleanup_path(path)
            before = path.lstat()
            if not path.is_file() or before.st_size > 4096:
                raise ValueError()
            with _plain_cleanup_path(path).open('rb') as stream:
                opened = os.fstat(stream.fileno())
                raw = stream.read(4097)
            _plain_cleanup_path(path)
            if len(raw) > 4096 or (before.st_dev, before.st_ino) != (opened.st_dev, opened.st_ino):
                raise ValueError()
            value = json.loads(raw)
            complete = path.name.endswith('.complete.json')
            suffix = '.complete.json' if complete else '.pending.json'
            keys = {'kind', 'name', 'parentName', 'parentOID', 'nonce'} | ({'actualOID'} if complete else set())
            if not path.name.endswith(suffix) or not isinstance(value, dict) or set(value) != keys or \
                    value['kind'] != ('dreamecho.core-test.fixture.v1' if complete else 'dreamecho.core-test.fixture-intent.v1') or \
                    value['parentName'] != parent_name or type(value['parentOID']) is not int or value['parentOID'] != parent_oid or \
                    value['nonce'] != nonce or not re.fullmatch(r'[a-z][a-z0-9_]{1,62}', value['name']) or \
                    path.name != value['name'] + suffix or value['name'] == parent_name or \
                    (complete and (type(value['actualOID']) is not int or value['actualOID'] <= 0)):
                raise ValueError()
            receipts.setdefault(value['name'], {})['complete' if complete else 'pending'] = value
        except _CleanupDeadline:
            issue('fixture_cleanup_time_budget_exceeded')
            return result
        except (OSError, ValueError, KeyError, TypeError):
            issue('invalid_fixture_receipt')
    if len(receipts) > CORE_FIXTURE_RECEIPT_LIMIT:
        issue('fixture_database_budget_exceeded')
        return result
    for name, pair in receipts.items():
        try:
            actual = execute('SELECT oid,datdba FROM pg_database WHERE datname=%s', (name,)).fetchone()
        except _CleanupDeadline:
            issue('fixture_cleanup_time_budget_exceeded')
            return result
        except Exception as exc:
            issue('cleanup_' + type(exc).__name__)
            return result
        if actual is None:
            result['alreadyAbsentChildren'] += 1
            continue
        complete, pending = pair.get('complete'), pair.get('pending')
        if complete is None or pending is None:
            issue('fixture_ownership_incomplete')
            continue
        if actual != (complete['actualOID'], owner_oid):
            issue('fixture_identity_changed')
            continue
        try:
            execute(sql.SQL('DROP DATABASE {} WITH (FORCE)').format(sql.Identifier(name)))
        except _CleanupDeadline:
            issue('fixture_cleanup_time_budget_exceeded')
            return result
        except Exception as exc:
            issue('cleanup_' + type(exc).__name__)
            return result
        result['droppedChildren'] += 1
    # The owned parent has its independent creation identity. Unproven pending
    # children are retained and reported, never swept by prefix or name guessing.
    try:
        execute(sql.SQL('DROP DATABASE {} WITH (FORCE)').format(sql.Identifier(parent_name)))
    except _CleanupDeadline:
        issue('fixture_cleanup_time_budget_exceeded')
        return result
    except Exception as exc:
        issue('cleanup_' + type(exc).__name__)
        return result
    result['parentDropped'] = True
    return result

# Full D1 gate inventory; targeted real-PG component runs retain their actual suite scope.
REQUIRED_CORE_TESTS = {
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformancePolicyKnownRollbackRechecksIdentityWithoutStorageClassification'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformancePolicyCatalogVerifiesRecoveredFingerprintFromExactBody'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformancePolicyCatalogDecodeKeepsRawValidationAndClosedRequiredFields'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPPublishesAndRecoversExactHistoricalOriginal'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPActualLostCommitReplyRecoversWithoutRepublishing'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPConcurrentCASHasOneWinnerAndRevocationDenies'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPRequiresOperatorAndCurrentWriterContinuity'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPDeferredExpiryMapsKnownRollbackToUnauthorized'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPIndependentRawAndCanonicalBudgets'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyHTTPSameTenantOperatorsShareCurrentButNotOriginals'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformancePolicyTransportSeparatesMalformedAndClosedSchema'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformancePolicyTransportRejectsRawRequestBudgetBeforeApplication'),
    ('dreamecho.local/core/internal/identity/application/facade', 'TestDevelopmentOperatorFacadeIsExplicitAndRoleSpecific'),
    ('dreamecho.local/core/internal/identity/adapters/development', 'TestOperatorFixtureTokenHasOnlyOperatorRoleAndCannotExtendOriginalExpiry'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestDevelopmentOperatorResumeRejectsEveryAuthorityMutationWithoutWrites'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestDevelopmentOperatorResumeUsesDatabaseClock'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestDevelopmentOperatorFixtureIsDistinctAndResumeNeverGrantsOrRenews'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestDevelopmentOperationsHostIsSeparateAndOriginBound'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestDevelopmentOperationsHostRejectsPlayerOrAmbiguousBootstrap'),
    ('dreamecho.local/core/cmd/api', 'TestDevelopmentOperatorConfigurationRequiresCompleteThirdLoopback'),
    ('dreamecho.local/core/cmd/api', 'TestDevelopmentTripleAccountBindingIsVersionedAndPreservesLegacy'),
    ('dreamecho.local/core/cmd/api', 'TestDevelopmentThirdListenerFailureClosesAllEarlierListeners'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyCanonicalByteLengthMatchesJCSOracle'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyCanonicalBodyBudgetExactBoundaries'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogExactHistoryAndCanonicalIdentities'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogRejectsPartialAndIncorrectIdentity'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogRequiresCompleteUpdatePredecessor'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogConcurrentCASAndOriginalKeyConflict'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogCurrentOperatorScopeAndRevocation'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogTenantReadAndOperatorOwnedOriginals'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogImmutableRowsAndRestrictedRoles'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformancePolicyCatalogBodyBudgetAndRawHashRejectWhole'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceQuotaSeparatesHardCapsAndFreeAllowances'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceQuotaWindowsUseActualUTCDayAndCalendarMonth'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceRouteKeepsThreeTextAndThreeTTSModelsIndependent'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceRouteFailsClosedForUnknownDisabledAndLockedModes'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceRouteBackupPreservesLogicalPriceAndDeadlineBudget'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceFallbackNeverReplaysSentUnknownOrPartialOutput'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceFallbackEvidenceMustBelongToOriginalRoute'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceCircuitThresholdWindowAndHalfOpenArePureDecisions'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceRouteDoesNotExposeInternalOffersAndChecksAllScopes'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceRouteRequiresEveryApplicableModeAndOfferQuotaWithoutAliasing'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformanceRouteDeadlineCannotBeExtendedOnRetryOrSkipBackoff'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyCanonicalAcceptedExamplesMatchSemanticDomain'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyRejectsNoncanonicalDefinitions'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyCopiesEveryCallerOwnedValue'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyPreservesLiteralUnicodeZeroAndClosedShape'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyInactiveAndZeroCatalogIsExplicitNotAnImplicitQuickChat'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyRejectsEveryCollectionAndNullableReferenceMismatch'),
    ('dreamecho.local/core/internal/operations/domain', 'TestPerformancePolicyRejectsCanonicalBodyBudgetRatherThanPartialCatalog'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestCanonicalRoleDeclarationIsRequiredAndFinite'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestCanonicalRoleDeclarationDrivesAuthenticationForNewOperation'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestCharacterCardV3RetainsEightSourceDeclarationsAndOriginalIdentity'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestCharacterCardV3RejectsMixedMissingDuplicateAndInvalidSourceValuesWhole'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestCharacterCardV3RawInt32AndUnicodeAdmissionPrecedeCanonicalization'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestCharacterCardV3WholeDefinitionBudgetRejectsWithoutDroppingVariants'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV3DatabasePreservesEightFieldsHistoryAndOriginalAfterCommitKnowledgeLoss'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV3SameKeyFingerprintAndTwoDeviceCASPreserveDeclarations'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV3OwnerRLSAndErasureCannotRestoreSourceDeclarations'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV3WorldAdoptionAndPlaytestCompilerExposeOnlyPublicIdentity'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV3InvalidNewFieldsCannotLeavePartialDatabaseRows'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterWorldCastingDatabaseRoundtripAndCompilerPrivacy'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV2InvalidAuthorSemanticsCannotLeaveAnyRows'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV2OwnerRLSAndSuppressionCannotRestorePrivateBody'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV2OriginalRecoveryAfterRealCommitKnowledgeLoss'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV2TwentySameKeyAndTwoDeviceCAS'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV2DirectoryAndWorldAdoptionKeepPrivateFieldsOut'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterCardV2DatabasePreservesAllFieldsAndV1History'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPlaytestProtocolCanonicalizationControlChangesAndPastMetadata'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPlaytestProtocolCreateAndRevokeMatchIndependentFingerprints'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPlaytestProtocolGoldenRevisionMetadataUsesRealETag'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPlaytestProtocolRejectsFalseCandidateVersionOrWitnessMath'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPlaytestProtocolRejectsMalformedBodiesAndMissingStrongTag'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPlaytestProtocolSealsVersionViewerAndGrantFromRealInputMath'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionByteBudgetRejectsWholeBody'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionEquivalentNumericZerosKeepIdentity'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionIsCanonicalPublicAndDeterministic'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionMalformedInputAndMissingValidatorFailClosed'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionNeverTreatsDeclaredAssetReferenceAsAuthority'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionRejectsEveryUnsupportedDependencyWhole'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionRejectsKnowledgeInsteadOfDroppingIt'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionRequiresBoundedSupportedTopology'),
    ('dreamecho.local/core/internal/content/domain', 'TestPlaytestProtocolDomainLimitsAndExpiryRemainMetadataOnly'),
    ('dreamecho.local/core/internal/content/domain', 'TestPlaytestProtocolDomainWitnessCountersHaveIndependentSafeRanges'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestAnotherLegalCoreWriterRefreshesOwnWitness'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestClusterIdentityChangeAdvancesRealWitness'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestConcurrentSessionAndMembershipWritesLockBeforeTuples'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestConfiguredViewerReadsWitnessButCannotReadIssuerRawParents'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestExistingIdentityReadersLockPairBeforeParentRows'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestInitializationRejectsForgedSubjectScopeConfigurationAndService'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestPairPreservesNullAuthorityMetadataAfterDeletion'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestPairReadRejectsForeignScopeAndPreservesStorageFailure'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestPairedMembershipAndAuthorityCannotMoveToAnotherScope'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestParticipantInitializationAndResumeUseOriginalRealPair'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestResumeNeverCreatesMissingWitnessOrRepairsChangedConfiguration'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestSameVersionMembershipRegrantCannotReuseOldWitness'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestVerifyRejectsExpiryAfterRealPairLockWait'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestPlaytestVerifyRejectsExpiryAfterRealWitnessForShareWait'),
    ('dreamecho.local/core/internal/identity/domain', 'TestPlaytestWitnessMetadataAllowsZeroEpochAndMaximumSafeCounters'),
    ('dreamecho.local/core/internal/identity/domain', 'TestPlaytestWitnessMetadataRejectsForgedBindingsCountersAndDigests'),
    ('dreamecho.local/core/platform/wire', 'TestCanonicalPrivatePlaytestGoldens'),
    ('dreamecho.local/core/platform/wire', 'TestCanonicalPrivatePlaytestJCSFingerprints'),
    ('dreamecho.local/core/platform/wire', 'TestCanonicalPrivatePlaytestPureHashInputs'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetDirectoryRejectsCursorExpiringDuringOwnerLockWait'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogRejectsCursorExpiringDuringOwnerLockWait'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogFreezesMembershipWhileReturningCurrentHeadMetadata'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogCurrentErasureHidesTitlesBeforeContinuation'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogRejectsBorrowedCursorsAndForeignOwnerPoolContext'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogDirectSQLCannotForgeOrAdvanceCreationOrdinal'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogListsCurrentHeadsUsingRealCreationOrdinals'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogLogicalErasureKeepsIndependentSameByteOriginal'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestDraftCatalogUpgradePreservesOriginalMetadataAndRejectsClockFieldOrdering'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetRevisionMetadataTimesMatchTheirExactDatabaseCommands'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftCharacterDependencyCannotAttachUnrelatedOwnedBody'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftCharacterErasurePreservesIndependentSameByteOriginal'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestIndependentReferenceReviewMultipleParentsKeepOneLogicalMarkerAndBothEdges'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestIndependentReferenceReviewFalseSuppressionAndWrongTargetEdgeAreRejected'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentCatalogHTTPListsOnlyCurrentPrivateWorldSummaries'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentCatalogHTTPFrozenCreationSetUsesCurrentHeadAndCurrentErasure'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentCatalogHTTPOwnerRoleAndQueryScopeAreIndependent'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentCatalogHTTPReadUnknownCommitDoesNotReleasePreparedTitles'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentCatalogHTTPDerivedErasureDoesNotHideIndependentSameByteWorld'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetDirectoryFreezesRevisionFiltersAndExcludesNewWrites'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetDirectorySearchIsLiteralAllTagsAndCursorBound'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetOriginalReadAfterRealCommitKnowledgeLossIsBodylessProof'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetCreateUpdateArchiveAndOriginalRecovery'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetTwentySameKeyCreatesOneIdentity'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetDifferentKeysCASAndArchiveHaveOneWinner'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetSameKeyAcrossOperationsCannotBorrowOriginal'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetDirectSQLCannotOmitUpdatePredecessor'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetArchivePreservesBodiesAndPrivacyErasureCannotRevive'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetOwnerRLSIsolatesReadsWritesAndPoolReuse'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestCharacterAssetDirectSQLCannotCommitOrphanBodyRevisionOrForgedTag'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftUnownedCharacterReferenceCannotCommit'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftCharacterLineageSurvivesArchiveAndDetachmentThenErases'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftCharacterProjectionCannotBeSpoofed'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPUpdatesArchivesAndKeepsHistoricalOriginals'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPOriginalKeyIsSharedAndCASHeadersFailClosed'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPForeignOwnerAndPlayerCannotBorrowBodiesOrReceipts'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPUnknownCommitRecoversOriginalWithoutAnotherWrite'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPReadCommitUnknownWithholdsPreparedPrivateBody'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPErasureKeepsReceiptAndSuppressesSameOwnerHash'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPListHasFrozenWatermarkAndOpaqueBoundCursor'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCharacterHTTPCreatesAndReadsAnExactOriginalCharacterAsset'),
    ('dreamecho.local/core/internal/operations/adapters/candidate', 'TestPresentationHintAdmissionAddsNoWorldAction'),
    ('dreamecho.local/core/internal/operations/adapters/candidate', 'TestPresentationHintRejectsResealedActorOrWireSubstitution'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestStaticStageHTTPRejectsIncapableReaderBeforeWorldOrPurchase'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEnginePublicStageDirectionsCommitWithOriginalReceipt'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineStageInvalidHintsNeverPrepareOrCharge'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineStageCandidatePersistenceUnknownNeverPreparesRefundsOrRecompiles'),
    ('dreamecho.local/core/internal/operations/adapters/candidate', 'TestPresentationHintRejectsPublicShapeBeforePreparation'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftAccountScopeRLSAndRuntimeDiscoveryHaveNoGrants'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftConcurrentMissingInspectionsDoNotDeadlockCreation'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftConcurrentOriginalCreatesOnce'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftCreateReplayAndOriginalConflict'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftErasureCannotRestoreBodyOrRewriteMetadata'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftErasureSerializesNewKeyAdmission'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftMissingOriginalReceiptCannotCommitPartialSnapshot'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionAccountRLSAndPoolReuse'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionChangedOriginalInputsConflictBeforeCAS'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionConcurrentSameKeyIsOneUpdate'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionContextExpiryDuringHeadLockLeavesNoChanges'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionDifferentKeysHaveOneCASWinner'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionDirectSQLCannotForgeETag'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionEraseRaceCannotAdmitSuppressedSuccessor'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionHeadAndHistoryPreserveOriginalCreate'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionHistoricalHashErasureKeepsOtherVersionsAndOriginalMeaning'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionOrphanForgedPredecessorAndHeadAreRejected'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionSchemaHasProtectedTables'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionUpgradePreservesExistingAvailableAndErasedCreation'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftRevisionWrongQueryTargetHasTypedMismatch'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftSchemaHasProtectedTables'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivateDraftSharedBodyErasurePreservesReceiptsAndSuppressesNewKeys'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestDevelopmentAuthorFixtureIsDistinctAndResumeNeverGrantsOrRenews'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestDevelopmentResumeVerifiesExactExistingAccountWithoutRepair'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestHTTPAuthorOnlySessionCannotAssumePlayerRole'),
    ('dreamecho.local/core/internal/identity/adapters/postgres', 'TestHTTPRoleBoundaryAuthenticatesCurrentIdentityBeforeForbidden'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceAccountRLSResidencyAndSourceDoNotLeak'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceCanceledGovernanceReadPreservesDatabaseFailure'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceCorrectionBindsFactKindAndOriginalBeforeCAS'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceCorrectionErasesBothBodiesAndAllowsNewSameTextSource'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceCreatesReadsAndPreservesOriginalMetadata'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceDirectSQLCannotOrphanForgeRestoreOrAttachProof'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceErasedMetadataCannotRestoreEitherBody'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferencePrimitiveMetadataNeverAppearsEmptyOrPollutesReadyHead'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceProofFunctionsHaveNoCallableOrBroadPrivilege'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceProvablyEmptyGovernanceCanInitialize'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceSchemaHasProtectedMetadata'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceTwentySameKeyAndTwoDeviceCAS'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceUncontrolledSuppressionRaceRollsBack'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceUpgradePreservesUnprovenMetadataAndProvesOnlyEmpty'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthenticatedHTTPGrantExpiryRevokesResultAndStream'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthenticatedSSEUsesOriginalCursorAndClosesOnErasure'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentHTTPAuthorCreatesReadsAndRecoversExactPrivateSnapshot'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentHTTPAuthorScopeAndCurrentPlayerCannotReadOrWriteDrafts'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentHTTPAuthorityExpiryDuringContentLockRollsBackSnapshot'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentHTTPMembershipExpiryDuringContentLockRollsBackSnapshot'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentHTTPReadErasureRetainsOriginalReceiptAndDeniesNewKeyResurrection'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentHTTPUnknownCommitInspectsOriginalReceiptWithoutAnotherSnapshot'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPAuthorityExpiryDuringContentLockRollsBackUpdate'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPDuplicateWriteHeadersAreInvalid'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPForeignAuthorAndPlayerCannotUseDraftAuthority'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPMembershipExpiryDuringContentLockRollsBackUpdate'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPReadWrongTargetCannotBorrowOriginalReceipt'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPRejectsMissingStaleAndRetargetedWrites'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestContentRevisionHTTPUpdatesAndPreservesOriginalCreation'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestDispatchRequiresCompleteLineageBeforeConsumingAuthorization'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestDurableSchedulerUsesRealRLSDiscoveryToClaimAuthorizedTail'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineMaterializesExactlyReservedNodeBoundary'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEnginePartialActorFailureReleasesHold'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineRejectsDeliveryCapacityBeforeAnyProviderCall'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineThreeActorsCommitOnceOrDiscardAllOnThirdFailure'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineThreeActorsCommitOnceOrDiscardAllOnThirdFailure/third-failure'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestNativeEngineTwoActorsOnePaidCommit'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPAuthorityExpiryDuringAccountLockRollsBackAllEvidence'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPExplicitAccountNameCorrectsWithOriginalMetadataOnlyReceipt'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPForeignOwnerAndWrongSourceReferenceNeverDiscloseOrRetireCurrent'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPInvalidUnicodeIsKnownRejectionWithoutInitializingAccount'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPMembershipExpiryDuringAccountLockRollsBackAllEvidence'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPReadUnknownOutcomeNeverReturnsAssembledPrivateBody'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPSuppliedEmptyScopesAreInvalidBeforeAccountProjection'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPTwoDevicesCASAndChangedKeyRemainDistinctConflicts'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPUnknownCommitRecoversOriginalWithoutRepeatingAccountMutation'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceHTTPValidAuthorCannotReadOrEditPlayerProfileAndRetainsAuthorSession'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestRealGoToPythonRuntimeUsesDurablePermitAndAuthenticHMAC'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerClaimRechecksMembershipAfterBranchLockWait'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDeadLetterCannotReadAnotherServiceTerminalReceipt'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryCancellationDoesNotSkipCommittedPosition'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryFairSweepReachesAuthorizedTail'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryFrozenSweepWrapsWithContinuousAdmissions'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryRoleAllowsOrdinaryNestedGroups'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryRoleRejectsReachablePrivilegedGroups'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryTotalOrderRetainsRepeatedJobIDs'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerDiscoveryUnknownCommitReturnsNoPageAndDoesNotAdvance'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerExhaustionClosesOriginalAndRefundsInDeadLetterTransaction'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerExpiredUnsentClaimResumesOriginalWithRealActorsAndOneSettlement'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerLateSupplierEvidenceSurvivesLeaseAndCallerExpiryWithoutReexecution'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerLostClaimAcknowledgementMintsNoExecutionCapability'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerRevocationDuringActualCallPreservesEvidenceAndStopsNextActor'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerServiceDisableAndReenableCannotReviveOriginalLease'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestWorkerStaleDiscoveryCandidateCannotInterruptLiveSentExecution'),
    ('dreamecho.local/core/platform/postgres', 'TestRealCommittedTransactionWithLostReplyRemainsUnknown'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetClearsTrueHistoryAndAllowsNewSameText'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetTwentyOriginalsAndTwoDeviceCAS'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetRejectsWrongTargetScopeAndUnavailableGovernance'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetOriginalKindFingerprintAndAlreadyClearedAreDistinct'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetMissingClosureAndResurrectionRollback'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetSQLCannotForgeClockReceiptOrRetirement'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetPublicSuppressionIdentityCannotBeReused'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestAccountAddressPreferenceForgetUpgradePreservesActiveOriginalAndUnprovenAccounts'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPUnknownCommitRecoversOriginalWithoutRepeatingErasure'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPCASWithCorrectionHasOneCurrentOutcome'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPInactiveTargetAndChangedKeyNeverAffectNewState'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPMissingAddressNeverInitializesFakeProfileOrOriginalProof'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPAuthorityExpiryWhileWaitingPreservesCurrentBody'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPreferenceForgetHTTPMembershipExpiryWhileWaitingPreservesCurrentBody'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestDevelopmentStudioEntryIsScriptlessAndKeepsAuthorRootPrivate'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestDevelopmentPlayerStudioPairingUsesConfiguredPortAndPrivateMarker'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestDevelopmentStudioNavigationRejectsCallerTargetsAndUntrustedHosts'),
    # Private playtest persistence, actual HTTP/Runtime boundaries, and recovery.
    ('dreamecho.local/core/cmd/api', 'TestDevelopmentPrivatePlaytestRequiresExplicitCompleteStudioPair'),
    ('dreamecho.local/core/internal/content/adapters/definition', 'TestPrivatePlaytestProjectionKeepsFiniteRejectionReason'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestCharacterHashBucketAndLogicalSameByteIsolation'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestCompleteInheritedAncestorBudgetRejectsSixteenthRole'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestConcurrentOriginalAndQuotaRemainBounded'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestDeferredClosureRejectsGrantWithoutReceipt'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestGrantOriginalRevocationAndOpaqueProjection'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestProtectedTables'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestScopesCannotReadAuthorBodiesOrMutateForeignGrant'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestTailRechecksDatabaseClockAfterGrantLockWait'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestWitnessInvalidationAndSourceErasureAreImmediate'),
    ('dreamecho.local/core/internal/content/adapters/postgres', 'TestPrivatePlaytestWorldOwnerHashBucketCoversIndependentPackagesAndRetainsRevokeQuota'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestPlaytestIngressLegacySourceReadabilityStillWorks'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestPlaytestIngressMissingOriginDeniesBodyAndCommit'),
    ('dreamecho.local/core/internal/memory/adapters/postgres', 'TestPlaytestIngressWrongBodyHashRejectedBeforeCommit'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestPrivatePlaytestNavigationIsDisabledByDefault'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestPrivatePlaytestNavigationIsExplicitLocatorOnly'),
    ('dreamecho.local/core/internal/operations/adapters/composition', 'TestPrivatePlaytestNavigationRejectsCrossOriginPrivateStepAndAmbiguousLocators'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupActualLeaseCannotExpandDAGToIndependentInput'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupActualLeasedDAGDeletesBodyWithoutReadingAndKeepsInput'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupAfterActualRuntimeCommitPreservesAllProcurementAndSettlement'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupCommitUnknownWithholdsResultAndOnlyOriginalReceiptRecovers'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupForgedForeignAndExpiredLeaseCannotDelete'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupKnownActiveAnchorCannotManufactureTerminalOrReleaseQuota'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupOrphanGrantStillNeedsRealReceiptAndClearedProjection'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupProtectedTables'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupRealIssuerInvalidationNeedsNoActiveSubjectAndNullsAuthorProjection'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupReservedDescendantsAndTextProjectionsStayErasedWithoutTouchingTurn'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupRetirementSurvivesRealAbortOfReservedOriginal'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupReviewCompletedOrphanCannotBeLaunchedLater'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCleanupReviewOrphanLocatorMustRecheckEntryCommittedDuringGrantWait'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPActualFixtureTurnUsesBoundVersionAndOneSettlement'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPActualIssuerSessionDisableAbortsUnpurchasedOriginal'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPAllSevenOperationsRejectOppositeActualRole'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPBothLeasesRespectActualIssuerAuthorizationDeadline'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPCanceledAcceptedTurnsStillConsumeSixteenTurnBudget'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPConcurrentCrossOperationKeyHasOneWinner'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPDatabaseTurnGuardSurvivesLostApplicationCounter'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPDisabledBridgeDeniesExistingBodyAndDispatchButPreservesOriginals'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPDisabledBridgeKeepsSevenEndpointsOffAndStarterWorking'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPDisabledBridgeRejectsNewAcceptWithoutCreatingTurnOrHold'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPGrantWriteUnknownRecoversExactOperationWithoutAnotherGrant'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPReadAcknowledgementUnknownWithholdsPreparedResults'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPRealPairSevenOperationsAndOriginals'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPRevokeAfterFirstDurableDispatchStopsSecondActor'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPRevokedAcceptedOriginalClosesKnownUncommittedHold'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPRevokeWriteUnknownRetainsRealOriginalAndOneMarker'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPSecondKeyConsumed'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPSessionExpiryAtAcceptTailRollsBackActualTurnAndHold'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPSessionExpiryAtDispatchTailNeverMintsPermitOrConsumesBudget'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPTwentySameKeyLaunchesUseOneActualWorld'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPUnknownAuthorityProofNeverBecomesKnownUnavailable'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPWorldOriginalKeysCannotCrossOperation'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestHTTPWorldWriteUnknownRecoversExactOperationWithoutAnotherIngress'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestReconciliationCommittedAcknowledgementLossCannotRefundAfterRevocation'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestReconciliationPreparedRevocationRequiresExplicitOriginalBarrier'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestReconciliationSentAcknowledgementLossNeverMintsPermitOrRepurchases'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPrivatePlaytestReconciliationUnknownProviderOutcomeSurvivesRevocationAndRetry'),
    ('dreamecho.local/core/internal/operations/adapters/presentation', 'TestPresentationUsesPersistedEntryVersionInsteadOfFixtureDefault'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlaytestLeaseDeadlineIncludesBothParticipantsKnownAuthorityExpiry'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlaytestPairDistinguishesActualIdentityDenialFromUnknownMetadata'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlaytestPairRejectsMismatchedOrExpiredMetadataBeforeGrant'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlaytestPairRequiresIndependentAuthorityForBothActualPrincipals'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPrivatePlaytestTransportBoundsRawRequestBeforeApplication'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPrivatePlaytestTransportBoundsResponseBeforeDisclosure'),
    ('dreamecho.local/core/internal/world/adapters/postgres', 'TestPlaytestEntryRealGrantIngressContextAndRevoke'),
    ('dreamecho.local/core/internal/world/adapters/postgres', 'TestPlaytestEntrySecondKeyCannotAdoptOneGrantTwice'),
    ('dreamecho.local/core/internal/world/adapters/postgres', 'TestPlaytestEntryStorageIsForcedAndRuntimeHasNoPrivileges'),
    ('dreamecho.local/core/internal/world/adapters/postgres', 'TestPlaytestEntryTwentyOriginalLaunchesCreateOneActualIngress'),
    ('dreamecho.local/core/internal/world/adapters/postgres', 'TestPlaytestStarterBindingComesFromExactOriginalReceipt'),
    ('dreamecho.local/core/internal/world/application/facade', 'TestPlaytestEntryBindingMatchesCanonicalGolden'),
    ('dreamecho.local/core/internal/world/application/facade', 'TestPlaytestLaunchFingerprintMatchesCanonicalGolden'),
    # S2B exact catalog/account/domain/HTTP/current-origin requirements.
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPScheduledGrantPreservesExactTransitionInstant'),
    ('dreamecho.local/core/cmd/api', 'TestDevelopmentEntitlementFixturesRequireDedicatedExplicitCurrentFlag'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountCodecRejectsLossyRawInputsAndBindsLiteralTimes'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountCurrentRowsValidateRawDefinitionBeforeTypedDefaults'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountFreshPreferencesRejectEachIndependentCASAndExpiredAdmission'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountGrantReplayPrecedesCurrentFixtureFlagAndExpiry'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountGrantRetainsExactSourceAndRejectsSourceTagMismatch'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountOriginalGrantRecomputesSourcePolicyTag'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountOriginalPreferenceBindsCurrentMetadataToActualOwner'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountOriginalPreferenceRecomputesPreviousMetadataTag'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountOriginalRejectsClosedShapeExtrasBeforeTypedBinding'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountOriginalVirtualPredecessorMustBeExactEmptyDefinition'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountPreferenceCounterNeverWrapsAtSafeIntegerLimit'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountPreferenceWritePinsCanonicalReceiptAndBothCASInputs'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountReadUsesVirtualZeroAndStoreClockWithoutMutation'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountRejectsClaimedScopeBeforeOriginalLookup'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountRevokeExpiredPeriodPreservesGrantAndReplaysExactResult'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountRowReadRejectsMissingRetainedPeriodClosure'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceAccountWriteRejectsTypedResultDifferentFromCanonicalResponse'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceAccountActorAllowsZeroEpochButRequiresCurrentAuthorization'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceAccountBenefitsValidateDetachedQuotaOrderAndExplicitZero'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceAccountCloneDetachesNullableZeroAndLiteralPreferences'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceAccountGrantWindowsUseExplicitAuthoritativeClock'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceAccountHistoricalPreferenceShapeKeepsLiteralStaleSelections'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceAccountReductionUsesHalfOpenPeriodsAndCurrentOriginGate'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPConcurrentPreferenceCASHasOneWinner'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPDeferredActorExpiryIsKnownRollbackUnauthorized'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPEmptyCatalogReadOnlyAndExactClearRecovery'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPGrantSwitchRevokeAndHistoricalRecovery'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPPrivatePolicyChangeLeavesPublicCatalogIdentical'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCustomerPerformanceHTTPRealLostCommitReplyRecoversWithoutNewPreference'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformanceExplicitStaleOfferNeverFallsThroughToDefault'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformancePreferenceShapeRejectsReorderAndDuplicateSlots'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformanceProjectionHidesDisabledAndInternalOffersAndNullsDefaults'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformanceProjectionOmitsPrivateConfigurationAndKeepsThreeModes'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformanceProjectionPrivateChangesDoNotChangePublicBytes'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformanceResolutionProducesThirteenSlotsWithoutImplicitQuickChat'),
    ('dreamecho.local/core/internal/operations/domain', 'TestCustomerPerformanceThreeModeDefaultsAndOriginGatesRemainIndependent'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceAccountTransportRejectsMalformedClosedSchemaAndRawBudgets'),
    # S2B actual non-owner PostgreSQL closure, scope, capacity and time.
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageCapacityAndExpiredReferencePruning'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageCurrentRoleAndSamePrincipalRealmBinding'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageDeferredActorAndWriterChangesRejectWhole'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageDeferredFixtureOriginSwitchRejectsNewSelection'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageDeferredPeriodExpiryRollsBackPreference'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageFourTablesAndExactScopeHash'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageGrantOriginalRevokeAndHistoricalLookup'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageNoRuntimeDiscoveryOrPublicPrivilege'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageNonOwnerReadAndEmptyClearDoNotSeedRights'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageRawNullRevocationReasonRejectedAtInsert'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageRawPartialAndSourceProofRejectWhole'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageScheduledGrantPreservesNineDigitTimestamp'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceAccountStorageTimestampNanosecondsRemainDistinct'),
    # S2C D0 quote-only components; none certifies full product acceptance.
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageActualAuthorAndWorldPlayerKeepTrustedContext'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageActualAuthorQuoteIsImmutableAndNoFunding'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageActualFreeAndExhaustedPaidKeepCandidate'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageCanonicalHelpersMatchWireOracle'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageDeferredActorAndWriterChangesRollbackBothRows'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageDisabledHistoricalModeCannotSatisfyOfferOR'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageInstalledForcedRLSReadFoundation'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageLiveCapacityIncludes64AndSerializesLastSlot'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageNoRuntimeDiscoveryOrPublicPrivilege'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageOriginalRecoveryNeedsOnlyCurrentOwnerAndImmutableRows'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageQuotaReaderBoundedSafeAndNoCounterWriter'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageQuotaReaderInstalledAbsentZeroAndMissingBackendFails'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageQuotaReadFailureNeverReturnsVirtualZero'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageRawClosureAndCalendarProjection'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageRawCommandRoleCannotBeBorrowed'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageRawFreeBasisVersionCannotBeDiscardedOrInvented'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageUnauthorizedReaderCannotReceiveHiddenZero'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteCodecRejectsLossyRawAndWrongRole'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteFreeBasisAddsItsActualSupportingPeriod'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteFundingRejectsForeignVirtualRows'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteIssuePersistsOnlyMetadataNoFundingOrQuotaWrites'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteMissingUsageBackendFailsClosed'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteOriginalRejectsCoherentWrongCalendarProof'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteOriginalWinsBeforeUnavailableReadersAndExpiry'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuotePaidExhaustedCandidateRetainsBasisProof'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuotePrivateBudgetRejectsWholeWithoutTruncation'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteRechecksPostOwnerClockAndPreservesDeadline'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteRejectsTypedAppendTamper'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceQuoteRejectsTypedUnicodeRepairBeforeHash'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaBoundedKeysAndAllSourceVariants'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaCompiledSourceClosure'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaHardAndStableSharedCounter'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaReferencedRulesAndDetachedPlan'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaRejectsMalformedCalendarAndUsageConservation'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaRequiresCompleteUsageProof'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaRetailZeroAndNullWindows'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaUTCAndNanosecondEligibility'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuotaWholeCandidateBeforeCapacity'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuoteActorIntentBoundaries'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceQuoteTaskPurposeCapabilityMatrix'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformanceRetailQuoteHTTPAuthorOnlyFreeQuoteNoFundingAndExactHistoricalOriginal'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformanceRetailQuoteHTTPMissingUsageBackendFailsClosedButOriginalStillReads'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformanceRetailQuoteHTTPPlayerResolvesActualWorldAndCannotReuseAuthorFamily'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformanceRetailQuoteHTTPRealLostCommitReplyIsUnknownWithoutProbeOrResend'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformanceRetailQuoteHTTPSavedSourcesStayBoundAndErasureDoesNotRestoreBodies'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestPerformanceRetailQuoteHTTPTwentyConcurrentSameKeysCreateOneQuote'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalDoesNotPromoteInternalOffers'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalORWitnessUsesEnabledActiveMode'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalPinsLatestSupportingPeriodWithASCTie'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalRejectsEachStaleWitness'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalRejectsImplicitTierInheritance'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalRejectsIncoherentPrivatePublicProjection'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteApprovalUsesExactRetailUnitsAndDetachedInputs'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPerformanceQuoteReadProbeUnknownUsesStableOutcomeCode'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceQuoteTransportBoundsActualResponseAndOmitsUndeclaredETag'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceQuoteTransportRejectsMalformedShapesAndExactRawBudgets'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceQuoteTransportUsesActualRoleBeforeAnyBusinessLookup'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageRawSourceLocksBlockRealPeerMutations'),
}


# S2C D1: declarations are inventory only. PASS requires the real Go test event
# and the real PostgreSQL run below; source/name matching never proves behavior.
REQUIRED_CORE_TESTS |= {
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageActualCancellationAndOriginalRemainExact'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageActualPaidFreeZeroPositiveCommitExactlyOnce'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageActualPaidNegativeReleaseIgnoresExpiredUser'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageActualPreparationSurvivesUserRevocationAndRecoversExactMetadata'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageActualZeroAdmissionOwnsRealSourcesAndNoWallet'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageAdmissionTailActorAndWriterRejectWhole'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageCancellationWaitsBeforeControlReadAndNeverReleasesPrepared'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageDeletionAncestryNeverGrantsWorkerBodyRead'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageFrozenMaxTagsBusinessGuard'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageInputCanPrepareInUOWButCannotCommitWithoutAdmission'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageLegacyIdentityBackfillPreservesAllMoneyRows'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageNoRuntimeDiscoveryOrPublicPrivileges'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageOpenCapacity64KeepsExpiredAndOriginalProofs'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStoragePaidReviewUsesExactAcceptedQuotaWindows'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStoragePreparationRejectsInventedManifest'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStoragePreparedErasedSourceRequiresProofThenReleasesOriginalHolds'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageRawCoreAndSuperuserSetRoleCannotMutateQuota'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageRawCoreCannotReleasePartialOrMutateFrozenLeaves'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageRealCommitAckLossNeverReprocuresAdmission'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageRealTerminalCommitAckLossRecoversBodylessOriginal'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageSourceReadAndGovernanceNeverSeed'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageSourceRequiresActualAuthorOrAssignedWorker'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageTwelveConcreteForcedRLSTables'),
    ('dreamecho.local/core/internal/commerce/adapters/postgres', 'TestPerformanceOperationStorageTwoKeysCannotProcureSameQuoteTwice'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationAcceptanceOriginalWinsBeforeFreshFunding'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationActualPreparePersistsMetadataBeforeTerminal'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCancellationPrereadRetainsExclusiveIntent'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCancellationRequiresKnownExclusionAndOriginalFirst'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCanonicalEqualityPreservesNullZeroAndFalse'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCodecClosedOriginalAndCancellation'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCodecHashesTypedInputBeforeOriginal'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCurrentAndWalletSeparateImmutableAndMutableProof'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationCurrentCannotChangeAdmittedCommitIdentity'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationKnownAbortRejectsUnknownAndPreservesOriginalWindows'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationManifestUsesDirectDependencyInsteadOfClosure'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationPaidAbsentAndPostLockExpiryAreKnownRejections'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationPreparedErasureCanCloseOnlyThroughWorkerKnownNegative'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationPreparedResultTamperCannotCapture'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationPublicCancellationCannotReleasePreparedOrUnknown'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationScratchRequiresUnavailableSourceBeforeFunding'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationTagResultCannotExceedAcceptedMaximumBeforeCapture'),
    ('dreamecho.local/core/internal/commerce/application/facade', 'TestPerformanceOperationTerminalOriginalRejectsChangedResultWithoutRegeneration'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceControlPreparedRequiresCompleteDurableResult'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingCloneDoesNotRepairMalformedRequiredArray'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingCommitAbortAreExclusiveAndIdempotent'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingExactMoneyAndAllOriginalQuotaWindows'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingFreePaidRetailZeroKeepDifferentAllocations'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingRejectsMissingAllocationArray'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingRejectsPartialSetOverflowAndCallerMutation'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingRejectsZeroAuthorityCounters'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceFundingUnknownCannotReleaseOrExpire'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceOperationActorSeparatesUserExpiryAndAssignedWorker'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceOperationFamiliesPreserveFixedCanonicalNamespaces'),
    ('dreamecho.local/core/internal/commerce/domain', 'TestPerformanceTerminalActorRejectsUnassignedZeroOrForeignWriter'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourceClosureRejectsDisconnectedOrMissingNodesWithoutTruncation'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourceClosureRequiresCompleteBoundedGraphAndCurrentCertificate'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourceFirstWriteUsesVirtualZeroGovernanceWithoutSeeding'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourcePreparePinsCanonicalActualBytesAndCopies'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourcePrepareRejectsCrossOwnerAndWrongPurpose'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourcePrepareRejectsLossyJSONAndWholeBudget'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourcePrepareRequiresCompleteActualInputLineage'),
    ('dreamecho.local/core/internal/content/application/facade', 'TestGenerationSourceRecordAncestorErasureNeverExposesRetainedBytes'),
    ('dreamecho.local/core/internal/content/domain', 'TestGenerationSourceActorSeparatesAuthorAndActualWorker'),
    ('dreamecho.local/core/internal/content/domain', 'TestGenerationSourceAuthorExpiryMustBeExactTrustedUTC'),
    ('dreamecho.local/core/internal/content/domain', 'TestGenerationSourceDependencyUnionAndWholeBudget'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthorGenerationHTTPMissingOriginalsRemainReadOnlyAbsence'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthorGenerationHTTPUnconfiguredExecutorRejectsBeforeAnyHoldOrSource'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthorGenerationHTTPWalletReadUsesActualSingleWalletAndNeverCreatesIt'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthorGenerationReadinessHTTPRealLostCommitReplyStopsBeforeAnyProbe'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestAuthorGenerationReadinessHTTPTruthfulUnavailableAndNoReadSideWrites'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationErasedResultCannotResurrectFromFinancialOriginal'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationReadinessAggregatesStrictPrerequisitePrecedence'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationReadinessOnlyIncludesCurrentlyEligiblePublicOffers'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationReadinessVersionExcludesClockButBodyProofIncludesIt'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationRecoveryProbeUnknownNeverBecomesKnownNegative'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationResultRejectsCoherentPayloadBeyondReviewedMaxTags'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationResultRequiresPositiveReceiptAndExactGovernedBody'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceGenerationTransportActualAuthorRolePrecedesBodyLookup'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceGenerationTransportEnforcesExactRequestBudgets'),
    ('dreamecho.local/core/internal/operations/transport/http', 'TestPerformanceGenerationTransportEnforcesMetadataAndResultEnvelopeBudgets'),
}

# D1E AUTHOR durable local execution: declarations only; the gate requires actual
# unskipped Go pass events for every case in the same source-stable run.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/cmd/api", "TestAuthorSyntheticConfigurationRequiresExplicitCompleteIndependentServices"),
    ("dreamecho.local/core/cmd/api", "TestAuthorSyntheticDisabledCompositionOpensNoServicePool"),
    ("dreamecho.local/core/cmd/api", "TestAuthorSyntheticInitializationRequiresSeparateExactCommand"),
    ("dreamecho.local/core/cmd/api", "TestAuthorSyntheticLauncherPolicyPassesActualDomainAndConfiguration"),
    ("dreamecho.local/core/internal/content/adapters/postgres", "TestAuthorEditorProjectionActualMissingBaselineNeverReturnsBody"),
    ("dreamecho.local/core/internal/content/adapters/postgres", "TestAuthorEditorProjectionActualSavedCharacterExcludesEveryPrivateV3Field"),
    ("dreamecho.local/core/internal/content/adapters/postgres", "TestAuthorEditorProjectionActualWorldOnlyProjectsTitleSynopsis"),
    ("dreamecho.local/core/internal/content/application/facade", "TestAuthorEditorProjectionPreservesExactAllowedFieldsAndCopies"),
    ("dreamecho.local/core/internal/content/application/facade", "TestAuthorEditorProjectionPropagatesErasureWithoutBody"),
    ("dreamecho.local/core/internal/content/application/facade", "TestAuthorEditorProjectionRejectsUnrelatedBaselineAndExtraFields"),
    ("dreamecho.local/core/internal/content/application/facade", "TestAuthorEditorProjectionRejectsUnsupportedPurposeBeforeStorage"),
    ("dreamecho.local/core/internal/content/application/facade", "TestAuthorEditorProjectionWorkerRequiresExactOwnInputAndPositiveGovernance"),
    ("dreamecho.local/core/internal/content/application/facade", "TestAuthorEditorProjectionWorldIncludesActualResolvedDraft"),
    ("dreamecho.local/core/internal/operations/adapters/composition", "TestAuthorSchedulerProcessContextAndPendingDedupOutliveRequest"),
    ("dreamecho.local/core/internal/operations/adapters/composition", "TestAuthorSchedulerRejectsClaimForDifferentOwnerLocator"),
    ("dreamecho.local/core/internal/operations/adapters/composition", "TestAuthorSchedulerRejectsWorldScopedDiscoveryAndUnsafeClaim"),
    ("dreamecho.local/core/internal/operations/adapters/composition", "TestAuthorSchedulerUnknownClaimNeverExecutesEvenWithReturnedCapability"),
    ("dreamecho.local/core/internal/operations/adapters/composition", "TestDevelopmentStudioSyntheticMarkerIsExplicitAndPresentationOnly"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualCancellationClosesTaskAndOneOriginalWithoutSessionImpersonation"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualConcurrentClaimsAndCancellationRespectOneOperationBarrier"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualConcurrentLocalExecutionAndCancellationHaveOneTerminal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualHTTPAdmissionUsesDedicatedLoginAndDurableDiscovery"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualLocalPositiveClosesResultMoneyQuotaAndJobExactlyOnce"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualLostClaimCommitReplyMintsNoCapabilityAndOnlyReadOnlyInspection"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualPositiveAfterUserRevocationHasNoFrontendSessionGate"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualPositiveCommitReplyLossRetainsOneCaptureAndExplicitOriginal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualSameAuthorityRestartAdvancesOnlyTaskClaim"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualWorkerProjectionUsesExactAdmittedBaselineAndCurrentClaim"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionActualWorldSynopsisAndCharacterTagsUseTheirOwnSavedProjection"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionDiscoveryRejectsReachableCorePrivilege"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionFourConcreteTablesAreForcedRLSAndNoBodyDiscovery"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionInactiveHistoricalServiceStillDiscoversAndClosesWithoutNewCapability"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionLocalAuthorizationCannotCommitWithoutAtomicResultFundsAndDone"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionRegistryHistoryAndPrivateReadRemainExact"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestAuthorExecutionRegistryRequiresActualIndependentLoginsAndExplicitDevelopment"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionClaimUnknownNeverReturnsCapabilityOrAutomaticallyRetries"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionExecuteRejectsForgedCapabilityBeforeAnyTransaction"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionExpiredClaimRequiresActualExclusionAndDoesNotRegrant"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionInspectionRejectsForeignRegionBeforeOpeningTransaction"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionKnownClaimHasOneShotUnforgeableCapability"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionParametersRespectEveryFrozenPrimaryAndBackup"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionPreflightChecksActualVerifierBeforeAnyFunding"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionPreflightRejectsCompleteOverBudgetContextBeforeAnyWrite"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionPreflightRejectsUnsupportedOutputBeforeAnyWrite"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionPreflightRequiresCurrentServiceAndSameAuthority"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionReadinessRejectsRegistryConfigAndCrossCapabilityOffer"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorExecutionUnknownExecutionIsOneShotAndDoesNotProbeOrExposeTerminal"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationContentWitnessRequiresAvailableFullSourceEvidence"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationCoordinatorBindsExactReviewedQuoteBeforeContent"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationCoordinatorRequiresAllInstalledDependencies"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationEditorProjectionRejectsScratchAndUnsupportedWorldTags"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationInstalledReadinessRejectsForeignDuplicateOrOversizedFacts"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationReadinessRequiresInstalledCurrentOfferFacts"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationWriteUOWNilRetainsDefaultUnavailableComposition"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorGenerationWritesSelectServiceUOWAndUnknownNeverProbes"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorSyntheticContextKeepsCompletePureDataAndNoAuthority"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorSyntheticContextRejectsHiddenOrCrossKindBaselineReferences"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorSyntheticContextRejectsOmittedDirectReferenceBeforeFunding"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorSyntheticHandlerIsExplicitLocalBoundedAndReturnsValidEmptyTags"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorSyntheticHandlerUsesPublicBaselineAndRejectsControlWordsAsTags"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionContextBudgetUsesCompleteCanonicalBytes"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionLeaseCannotComputeAfterExpiryRevocationOrUnknownEvidence"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionMetadataRejectsMalformedOwnerAndRegion"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionOwnerLocatorCannotBorrowWorldScope"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionPureComputeRejectsMalformedTaskIdentityAndCounters"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionRegistrationRejectsMissingWriterContinuityAndMalformedConfiguration"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionRegistrationRequiresActualDistinctServiceIdentities"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorExecutionTaskDecisionSeparatesLeaseExpiryFromNegativeAuthority"),
}


# R22 independent storage regressions require actual PostgreSQL execution.
# A declaration is insufficient: the full gate requires one run and one pass.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingIndependentConcurrentPhysicalAliasesHaveOneWinner"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingIndependentRegistryRejectsNullTypedAuthorityFields"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingRegistryJSONKindsCannotAliasTypedColumns"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingSevenTablesAreForcedRLSWithoutRuntimeOrDiscoveryGrants"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingRegistryPhysicalIdentityCannotResetThroughAliasesOrRevision"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingRegistryValidatesClosedHashesAndActualSafeExecutionLogin"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingRegistryReadIsAssignedOwnerOnlyAndDoesNotInventHealthyState"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingMetadataJCSIsBoundedAndDuplicateSensitive"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingPrivateDeadlineFormattingPreservesNanoseconds"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingPhysicalCapacityIsSharedAcrossActualAuthorsAndCapabilities"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingActualAttemptOriginalConsumesOnceWithoutCustomerFundingMutation"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingSameOwnerDifferentActualCoreLoginCannotReadAnyAttemptOriginal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingUnknownEvidenceNeverFreesCapacityOrCreatesFailureSample"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingExactOriginalRemainsReadableAfterRegistryRevocation"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingActualRequestRejectsCoherentButWrongTypedMetadataBeforeConsume"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingVerifiedFailureIsCountedOnceAndOrdinarySuccessRetainsSamples"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingConcurrentProbeUnknownCannotExpireIntoASecondProbe"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingPartialAttemptCannotCommitWithoutConsumptionClosure"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingDelayedFailureKeepsFirstDBClockAndOldGenerationCannotCloseIncident"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingActualCommitAcknowledgementLossRetainsOneReadOnlyOriginal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingMalformedFixtureProofCannotResolveUnknownCapacity"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingRepeatedKnownTerminalKeepsFirstEligibleCallClock"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPerformanceRoutingWrongEvidenceIdentityCannotEnterPermanentHealthProof"),
    ("dreamecho.local/core/internal/commerce/adapters/postgres", "TestPerformanceStorageDestructiveFixtureOwnsDatabaseAndPreservesParentRelations"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecAdmissionFingerprintExcludesOnlyTheCommandKey"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecAdmissionKeepsDetachedCanonicalBytesAndExactUnicodeTimes"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecAdmissionValidatesActualRawClosedContract"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecAdmissionVerifiesDeclaredPriorEnvelopesWithoutGrantingTrust"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecDeclaredReceiptAndOriginalHashesBindTheCompleteBody"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecIngressRawLimitsRejectWholeInputBeforeNormalization"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecScannerDepthAndValueLimitsPrecedeActualShapeValidation"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecTypedNilActualValidatorFailsClosedWithoutPanic"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecUnknownEvidenceAndOriginalAbsenceStayClosedMetadata"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecWithoutActualValidatorFailsClosed"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesCandidateCASAndWholePhysicalCapacity"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesCounterIncrementsRejectMaxSafeWithoutClamping"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesDelayedEligibleFailureCanOpenAlreadyElapsedCooldown"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesDuplicateCallCannotMoveItsFirstEligibleClock"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesExecutedTerminalResolvesOnlyTheProbeProposalNeverFallback"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesFallbackBindsExactAttemptReceiptAndExclusionFence"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesFirstDecisionIsDetachedAndDoesNotInventHashesOrMoney"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesFrozenBindingsRejectAliasesNamespaceAndConfigurationSplice"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesHealthBindsReceiptAndDoesNotHashOrOverflow"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesHealthDraftCountsDistinctCallsAtEqualTimes"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesHealthKeepsTenSamplesOutsideNarrowWindow"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesOldGenerationAndOrdinarySuccessDoNotResetIncident"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesOnlyExactProbeSuccessClosesAndUnknownNeverExpires"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesOriginalPoolsNeverResetAndExtraStaysUnavailable"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesPersistedBackoffDeadlineAndTwoAttemptBound"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesRejectsIncoherentProbeAndIncidentMetadata"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesSameCallEvidenceCannotRefreshClockOrCooldown"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesUnsafeFallbackEvidenceNeverBecomesAuthorization"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingRulesValidateEntireFrozenSetBeforeSelecting"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingStoreBoundaryHasExactlyNineCallerUOWMethods"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesAllFortyPublishedShapesAndVariants"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesAllPublishedRejectionsFailClosed"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesCanonicalMetadataRoundTrips"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesCloneNestedMetadataAndRequiredNulls"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesConstructedValuesCannotEmitInvalidUnion"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesEnumsRejectJoinedMembers"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesRejectClosedUnionAndRawBypass"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingTypesReusedS1LabelBounds"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceCommitAcknowledgementLossWithholdsBodiesAndStartsNoSuccessor"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceConcurrentSameCommandHasOneOriginal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceConstructorUsesActualAssignedSessionAndStoredOriginal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceEvidenceAndEventReplayPreserveActualClocksAndProjection"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceHistoricalOriginalSurvivesAuthorityAndRegistryRevocation"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServicePhysicalCapacityIsSharedAcrossAuthorsAndCapabilities"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceReadAcknowledgementLossWithholdsPreparedBodies"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceRejectsInvalidThirdCandidateBeforePrimarySelection"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceUnknownProbeRemainsConsumedPastTTL"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreRoutingServiceZeroAndPaidAcceptedSnapshotsRemainUnchanged"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingCodecSnapshotsCallerInputBeforeValidation"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingFixtureEvidenceUsesOnlyActualSQLReceiptAndFiniteScenarios"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingFixtureFactoryIsClosedAndServiceHasNoSenderOrToken"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingFixtureRejectsCoherentlyRehashedForeignReceipt"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingFixtureUnknownCommitNeverReturnsReceiptOrHealthOrProbes"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceDecodePrecedesUOWAndOriginalIgnoresCurrentWriter"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceFreshAdmissionBindsStoredInputsAndOnlyAppendsOnce"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceNilAndTypedNilDependenciesFailClosed"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceOriginalReplayStillBindsCompleteCapturedRequest"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServicePostLockOriginalBypassesFreshTaskAndConfiguration"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceReadOriginalAndCurrentHaveNoFreshDependencies"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceReadUnknownAndMalformedCurrentStayBodyless"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceReaderUsesOnlyActualScopeAndTarget"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceRejectsActualSQLBodyMismatchBeforeAcknowledgement"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceRejectsBudgetHashSpliceAndHidesRollbackDiagnostics"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceStoredConfigurationContextAndDirectManifestCannotBeSpliced"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceUnknownFreshCommitWithholdsAuditAndBodyWithoutFollowup"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestRoutingServiceUnknownOriginalWithholdsBodyAndNeverProbes"),
    ("dreamecho.local/core/internal/operations/domain", "TestRoutingStorePrivateCommandsContainOnlySemanticInputs"),
}


# Authored choice components require actual execution, not declaration/listing.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/commerce/application/facade", "TestAuthoredChoiceQuoteFingerprintsPreserveExplicitPolicyAndLegacyBytes"),
    ("dreamecho.local/core/internal/commerce/application/facade", "TestAuthoredChoiceQuotePolicyRejectsNullUnknownAndUnrelatedFields"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentAuthoredChoiceMalformedScalarAndLifecycleAreNotFiltered"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentAuthoredChoiceSaveDoesNotImposePrivateCompilerTopology"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentAuthoredChoiceSavePreservesOptionalBytesAndAuthorOrder"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentAuthoredChoiceSaveRejectsSemanticIDsAndBlankLabelsWhole"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestPrivateAuthoredChoiceOmittedAndEmptyStayExactV1"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestPrivateAuthoredChoiceProjectionKeepsExistingWholeByteBudget"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestPrivateAuthoredChoiceProjectionMatchesIndependentContractGolden"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestPrivateAuthoredChoiceProjectionPreservesOptionsAndChangesIdentity"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestPrivateAuthoredChoiceProjectionRequiresExactSupportedCapabilities"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestPrivateAuthoredChoiceSealRejectsCoherentSemanticForgery"),
    ("dreamecho.local/core/internal/content/domain", "TestAuthoredChoiceTemplateValidatesClosedSemanticBounds"),
    ("dreamecho.local/core/internal/content/domain", "TestAuthoredChoiceTemplatesRejectPackageWideSlotReuse"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateAuthoredChoiceHTTPCapabilityAndChoicePreflightBeforeMoney"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateAuthoredChoiceHTTPDirectChooseBeforeIntroUsesExistingTxB"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateAuthoredChoiceHTTPIntroChooseAndRefreshKeepOneConsumption"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateAuthoredChoiceHTTPPeerOriginalAfterActualNegativeAndBarrier"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateAuthoredChoiceHTTPUnknownLaunchRecoversOneBoundBootstrap"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPrivateAuthoredChoiceActualTCPPositiveCommitReplyLossRecoversOneConsumption"),
    ("dreamecho.local/core/internal/operations/adapters/presentation", "TestAuthoredChoicePresentationBindsCoreStateAndPreservesPublicAuthorOrder"),
    ("dreamecho.local/core/internal/operations/adapters/presentation", "TestAuthoredChoicePresentationConsumedPointStaysAbsentWithV2Compatibility"),
    ("dreamecho.local/core/internal/operations/adapters/presentation", "TestAuthoredChoicePresentationRejectsUnprovenOrIncoherentDisplayInputs"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceAdmissionBindsSavedSourceAndPreservesAuthorOptionOrder"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceAdmissionRejectsSourceSceneRosterAndRuntimeSetMismatch"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceAdmissionRequiresSealedManifestMembershipWithoutAppending"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceArtifactGuardRejectsForgedOrRevivedRuntimeChoices"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceCapabilitySupportIsExplicitAndDefaultsOnlyToV1"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceCapturedRequestAcceptsOnlyExplicitKnownPolicyAcknowledgements"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceFreshAcceptRejectsPolicyBeforePriceAndRetainsOriginalFirst"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceFreshResolvedIntentIsConflictBeforeAnySourceOrPrice"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoicePolicyAcknowledgementBindsActualEntryWithoutGrantingRights"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoicePresentationUsesCapturedEntryProofBeforeLaterBarriers"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceQuoteRechecksPeerOriginalBeforeFreshPolicyAndPricing"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceTurnAcknowledgementRemainsInExactQuotedAction"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthoredChoiceV1AcceptRetainsLegacyWorldAdmissionBehavior"),
    ("dreamecho.local/core/internal/world/adapters/postgres", "TestCorePrivateAuthoredChoiceSQLBindingHasClosedScopedAuthority"),
    ("dreamecho.local/core/internal/world/adapters/postgres", "TestCorePrivateAuthoredChoiceSQLCannotAddLateFactsOrConsumeWithoutCommit"),
    ("dreamecho.local/core/internal/world/adapters/postgres", "TestCorePrivateAuthoredChoiceSQLCommitClosesExactBootstrap"),
    ("dreamecho.local/core/internal/world/adapters/postgres", "TestCorePrivateAuthoredChoiceSQLRawProjectionMustMatchSavedAuthorSource"),
    ("dreamecho.local/core/internal/world/adapters/postgres", "TestCorePrivateAuthoredChoiceWorldInitializesOnceAndReadsWithoutRebuilding"),
}


CORE_INTEGRATION_TAGS = '-tags=integration'
CORE_ENGINEERING_TAGS = '-tags=integration,dreamecho_engineering'


def main(*, integration_tags: str = CORE_INTEGRATION_TAGS) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--allow-disposable-database', action='store_true')
    parser.add_argument('--package', action='append', default=[], help='Exact Core PostgreSQL package')
    parser.add_argument('--test-pattern', help='Anchored exact test-name alternation for a scoped package')
    args = parser.parse_args()
    if args.test_pattern and (len(args.package) != 1 or not re.fullmatch(r'\^\(Test[A-Za-z0-9_]+(?:\|Test[A-Za-z0-9_]+)*\)\$', args.test_pattern)):
        parser.error('--test-pattern requires one package and anchored exact test names')
    for package in args.package:
        path = Path(package)
        adapter = package.startswith('./services/dreamecho-core/internal/') and package.endswith('/adapters/postgres')
        platform = package == './services/dreamecho-core/platform/postgres'
        if (not (adapter or platform) or '..' in path.parts or not (ROOT / path).is_dir()):
            parser.error('Package must be an existing Core PostgreSQL adapter or platform directory')
    if not args.allow_disposable_database:
        parser.error('Explicit --allow-disposable-database is required')
    import psycopg
    from psycopg import sql
    from psycopg.conninfo import conninfo_to_dict, make_conninfo
    dsn = os.environ.get('DREAMECHO_TEST_DATABASE_URL', '')
    options = conninfo_to_dict(dsn)
    if options.get('host') not in ('localhost', '127.0.0.1', '::1') or 'service' in options:
        parser.error('Use an explicit dedicated loopback PostgreSQL admin connection')
    if options.get('hostaddr', options['host']) not in ('localhost', '127.0.0.1', '::1'):
        parser.error('Non-loopback hostaddr is refused')
    dbname = 'dreamecho_d1_core_' + uuid.uuid4().hex
    output = plain_path(ROOT, ROOT / 'outputs/dreamecho-d1/verification/core' /
                        (datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%S') + '_' + uuid.uuid4().hex[:8]))
    output.mkdir(parents=True, exist_ok=False)
    registry = plain_path(ROOT, ROOT / 'work/core-fixture-receipts' / dbname)
    registry.mkdir(parents=True, exist_ok=False)
    nonce = uuid.uuid4().hex + uuid.uuid4().hex
    created = False
    parent_oid = owner_oid = 0
    tree_stopped = True
    report = None
    try:
        with psycopg.connect(dsn, autocommit=True) as admin:
            server_version = admin.info.server_version
            if server_version < 170000:
                raise RuntimeError('PostgreSQL 17+ required')
            admin.execute(sql.SQL('CREATE DATABASE {}').format(sql.Identifier(dbname)))
            created = True
            parent_oid, owner_oid = admin.execute('SELECT oid,datdba FROM pg_database WHERE datname=%s', (dbname,)).fetchone()
        scratch = make_conninfo(dsn, dbname=dbname, sslmode='disable')
        with psycopg.connect(scratch) as db:
            plan = prepare_plan(db, ROOT)
            apply_migrations(db, ROOT, plan)
            db.commit()
        env = dict(os.environ)
        env['DREAMECHO_CORE_TEST_DATABASE_URL'] = scratch
        env['DREAMECHO_RUNTIME_TEST_PYTHON'] = sys.executable
        # Pin the AUTHOR test supplier to this exact checked source tree.
        env['DREAMECHO_AUTHOR_PROVIDER_TEST_ROOT'] = str(ROOT)
        env['GOCACHE'] = str(ROOT / 'work/d0-go-cache')
        env['GOMODCACHE'] = str(ROOT / 'work/d0-go-mod-cache')
        env['DREAMECHO_CORE_FIXTURE_RECEIPTS'] = str(registry)
        env['DREAMECHO_CORE_FIXTURE_NONCE'] = nonce
        env['DREAMECHO_CORE_FIXTURE_PARENT_URL'] = scratch
        env['DREAMECHO_CORE_FIXTURE_PARENT_OID'] = str(parent_oid)
        started = time.monotonic()
        with (output / 'go-test.jsonl').open('wb') as log:
            child = run_owned_process(['go', 'test', '-count=1', CORE_ENGINEERING_TAGS if args.package else integration_tags,
                                       '-timeout=' + str(CORE_GO_PACKAGE_TIMEOUT_SECONDS) + 's',
                                       *(['-run', args.test_pattern] if args.test_pattern else []),
                                       '-json', *(args.package or ['./services/dreamecho-core/...'])], ROOT, env, log, CORE_PROCESS_TIMEOUT_SECONDS)
        tree_stopped = child.tree_stopped
        records = []
        for line in (output / 'go-test.jsonl').read_text('utf-8', errors='replace').splitlines():
            try:
                records.append(json.loads(line))
            except json.JSONDecodeError:
                pass
        top = [r for r in records if r.get('Test') and '/' not in r['Test'] and r.get('Action') in ('pass', 'fail', 'skip')]
        sub = [r for r in records if '/' in r.get('Test', '') and r.get('Action') in ('pass', 'fail', 'skip')]
        skips = [r for r in records if r.get('Action') == 'skip' and r.get('Test')]
        began = {(r.get('Package'), r['Test']) for r in records if r.get('Action') == 'run' and r.get('Test')}
        finished = {(r.get('Package'), r['Test']) for r in records if r.get('Action') in ('pass', 'fail', 'skip') and r.get('Test')}
        status = 'FAIL' if child.returncode or not tree_stopped or not top else 'PARTIAL' if skips else 'PASS'
        report = {'status': status, 'databaseVersion': server_version,
                  'topLevelTests': len(top), 'subtests': len(sub), 'skipped': len(skips),
                  'exitCode': 1 if status == 'FAIL' else 0, 'childExitCode': child.returncode,
                  'timedOut': child.timed_out, 'processTreeStopped': tree_stopped,
                  'failureKind': child.error_kind, 'durationSeconds': round(time.monotonic() - started, 3),
                  'executionComplete': bool(began) and not child.timed_out and began == finished and tree_stopped,
                  'incompleteTests': [package + '::' + test for package, test in sorted(began - finished)],
                  'processTimeoutSeconds': CORE_PROCESS_TIMEOUT_SECONDS,
                  'goPackageTimeoutSeconds': CORE_GO_PACKAGE_TIMEOUT_SECONDS,
                  'failedTests': [r.get('Test', r.get('Package')) for r in records if r.get('Action') == 'fail'],
                  'logSha256': 'sha256:' + hashlib.sha256((output / 'go-test.jsonl').read_bytes()).hexdigest(),
                  'reportDirectory': output.relative_to(ROOT).as_posix(),
                  'limits': ['Transport and unit evidence is not full world/AI/client acceptance.']}
        if args.package:
            report['selectedPackages'] = args.package
            report['testPattern'] = args.test_pattern
            report['integrationTags'] = CORE_ENGINEERING_TAGS
            expected = set(args.test_pattern[2:-2].split('|')) if args.test_pattern else set()
            observed = {row['Test'] for row in top}
            if not report['executionComplete'] or expected - observed:
                report.update(status='FAIL', exitCode=1, failureKind='scoped_execution_incomplete',
                              missingSelectedTests=sorted(expected - observed))
    finally:
        if created:
            cleanup = {'cleanupUncertain': True, 'issues': ['owned_process_tree_not_stopped']}
            if tree_stopped:
                try:
                    cleanup = cleanup_owned_databases(dsn, dbname, parent_oid, owner_oid, registry, nonce)
                except Exception as exc:
                    cleanup = {'cleanupUncertain': True, 'issues': ['cleanup_' + type(exc).__name__]}
            if report is not None:
                report['cleanup'] = cleanup
                if cleanup['cleanupUncertain']:
                    report['status'], report['exitCode'] = 'FAIL', 1
            print('Owned Core database cleanup uncertain.' if cleanup['cleanupUncertain'] else
                  'Cleaned only this run\'s proven disposable Core databases.', flush=True)
    (output / 'summary.json').write_text(json.dumps(report, indent=2) + '\n', encoding='utf-8')
    print('DREAMECHO_CORE_RESULT=' + json.dumps(report), flush=True)
    return {'PASS': 0, 'FAIL': 1, 'PARTIAL': 2}[report['status']]




# Configured TEXT transport and bound observation cases: actual execution required.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreTextRouteObservedOfficialHTTPEnvelopeBindsUsageWithoutPricing"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreTextRouteObservedUnknownNeverInventsReceiptOrUsableOutput"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreTextRouteUnknownOriginalBarrierRefundsCustomerWithoutErasingSupplierUncertainty"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreTextRouteWorkerLocalHTTPCommitsOnce"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreTextRouteWorkerUnknownHTTPPreservesOriginalHoldAndBlocksSuccessor"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestRuntimeTextObservationD0KeepsAbsentReceiptDistinctFromZero"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestRuntimeTextObservationD0ReportsOnlyActualTypedUsage"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestRuntimeTextObservationNegotiationIsExplicitInRuntimeOpenAPI"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestTextResultConsumerBindsEveryObservationToActualDispatch"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestTextResultConsumerKeepsReportedUsageSeparateFromPriceAndChecksArithmetic"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestTextResultProtocolRequiresDefinitionInventoryBeforeAnyPermitOrIO"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestTextRouteFactoryBindsSelectedModelToSignedDispatch"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestTextRouteFactoryRejectsCallerRouteBudgetAttemptAndElapsedDeadline"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestTextRouteFactoryRejectsUnsupportedOrSubstitutedAuthority"),
}



# Public choice consequence cases require actual execution.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentPublicConsequenceCompilesExplicitV3AndPreservesOldLanes"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentPublicConsequenceRejectsForeignOrIncompleteSemanticBindingsWhole"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentPublicConsequenceSealRevalidatesCoherentForgedProjection"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivatePublicChoiceConsequenceClosesSourceRuleEffectAndOriginal"),
    ("dreamecho.local/core/internal/world/domain", "TestPublicChoiceRulesKeepNeutralExplicitAndRejectModelDeltaAuthority"),
    ("dreamecho.local/core/internal/world/domain", "TestPublicChoiceRulesRejectUnboundOrUnsafeDeclarationsWhole"),
    ("dreamecho.local/core/internal/world/domain", "TestPublicChoiceRulesUseExistingKernelOnceWithoutMutation"),
}


# AUTHOR one-shot Runtime tests require actual execution, not declarations.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeRegistrationConsumptionAndUnknownFence"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeActualUnknownCannotResendOrBecomeLocal"),
    ("dreamecho.local/core/internal/operations/adapters/runtimebridge", "TestAuthorRuntimeClientUsesIndependentPathAndClosedTransport"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeSealBindsExactTaskContextAndIndependentProtocol"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeProtocolRejectsChangedBindingCandidateAndUnavailableValidator"),
}


# Two-public-scene rules and original recovery require actual execution.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentTwoPublicScenesCompileV4FromExplicitEntryWithoutReorderingAuthority"),
    ("dreamecho.local/core/internal/content/adapters/definition", "TestContentTwoPublicScenesRejectForeignOrIncompleteTransitionBeforeSave"),
    ("dreamecho.local/core/internal/world/domain", "TestPublicSceneTransitionCommitsOneDeterministicChangeAndNextSayUsesNewScene"),
    ("dreamecho.local/core/internal/world/domain", "TestPublicSceneTransitionRejectsUnboundCandidatesWhole"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateTwoScenesChoiceCommitsThenContinuesInActualNextScene"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePrivateTwoScenesCapabilitiesAckAndConsumedChoiceFailBeforeAnotherReservation"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestPrivateTwoScenesActualTCPCommitReplyLossRecoversTheSingleTransition"),
    ("dreamecho.local/core/internal/world/adapters/postgres", "TestPrivateTwoScenesLegacyPoliciesRejectSourceTransitionsWithoutV4"),
}


# Source-bound explicit adoption and original recovery require actual execution.
REQUIRED_CORE_TESTS |= {
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionClosureRetainsSavedRevisionResultParent"),
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionDefinitionPreservesEveryOtherField"),
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionDefinitionRejectsWrongOrUnclosedCandidate"),
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionDecoderBindsExactEditorWithoutChangingInput"),
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionRawNumberCannotRoundIntoValidTargetRevision"),
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionOriginalNeedsNoFreshSourceTargetOrExecution"),
    ("dreamecho.local/core/internal/content/application/facade", "TestGenerationAdoptionOriginalRecomputesMetadataFingerprint"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestGenerationAdoptionActualTCPUnknownRecoversMetadataWithoutAnotherWrite"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestGenerationAdoptionActualResultSavesOneFieldAndDurableLineage"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestGenerationAdoptionActualTagsAndWorldSynopsisPreserveOtherFields"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestGenerationAdoptionActualReceiptMustMatchOwnerAfterStageCleared"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestGenerationAdoptionActualCancellationPrefixCannotDeadlock"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestGenerationAdoptionActualLogicalErasurePreservesIndependentSameHash"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePlayerRetailStorageRawClosureAndRLS"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePlayerRetailTxAAcceptsOneActualQuote"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePlayerRetailConcurrentOriginalAndFinalQuotaHaveOneHold"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePlayerRetailActualTxACommitReplyLossKeepsFundingUntilKnownNegative"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestPlayerRetailCapturedTurnPriceAcceptanceRemainsClosed"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCorePlayerRetailHistoricalQuotaWindowCannotChargeAfterCurrentFreeReopens"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeCompletionCommitsGovernedResultAndOriginalMoneyOnce"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeCompletionUnknownKeepsOriginalReservation"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeCompletionRawResultRequiresSameTransactionTerminal"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeCompletionActualCommitReplyLossWithholdsTerminalAndRecoversReadonly"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeCompletionTypedNilDependenciesFailClosed"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeCompletionTransportUnknownNeverOpensPostSendUnitOfWork"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeCompletionForeignOrConsumedPermitNeverSends"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeCompletionOriginalUnknownWithholdsMetadataWithoutProbe"),
    ("dreamecho.local/core/internal/operations/application/facade", "TestAuthorRuntimeCompletionRejectsUntrustedCandidateBeforeAnyWriteUnitOfWork"),
    ("dreamecho.local/core/internal/operations/domain", "TestAuthorRuntimeCompletionStageRejectsIncompleteLeaseMetadata"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeCompletionSourceErasureWhileActualHTTPInFlight"),
    ("dreamecho.local/core/internal/operations/adapters/postgres", "TestCoreAuthorRuntimeCompletionClaimRenewalAndCancellationWhileActualHTTPInFlight"),
}

if __name__ == '__main__':
    if len(sys.argv) == 3 and sys.argv[1] == '--owned-test-child':
        raise SystemExit(owned_process_child())
    raise SystemExit(main())


# Additive46 business closure and the frozen private PLAYER budget component.
REQUIRED_CORE_TESTS |= {
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessCancellationClosesUserButKeepsSupplierWhileHTTPInFlight'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessClosureActualCommitReplyLossRecoversOnlyReadonly'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessDeadlineAndAbsenceCannotRefundEarlyOrSend'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessOriginalDeadlineClosesExpiredClaimWithoutActiveUserOrService'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessPositiveAndNegativeShareActualExclusiveGovernancePrefix'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessRawProofCannotRefundOrInventSupplierFinality'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessSourceErasureClosesWithoutBodyOrFreshClaim'),
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCoreAuthorRuntimeBusinessZeroPriceClosureCreatesNoWalletLedgerOrRebuy'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationExecutionBudgetCannotBeSuppliedByClient'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorGenerationExecutionBudgetPreservesDefaultAndBounds'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorRuntimeBusinessClosureCanonicalProofRejectsHashSplicingAndCounterAliases'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorRuntimeBusinessClosureOriginalRebindsActualNegativeEvidence'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorRuntimeBusinessClosureTypedNilAndMissingDependenciesDeny'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorRuntimeBusinessClosureUnknownCauseAndMissingLocatorOpenNoUOW'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestAuthorRuntimeBusinessClosureUnknownCommitNeverProbesAgain'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlayerTextBudgetCodecRejectsRawAndCrossFieldMutants'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlayerTextBudgetDomainDecodeRejectsCanonicalScalarMutants'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlayerTextBudgetFreezesActorPlanAndCheckedParentTotals'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlayerTextBudgetMatchesIndependentPythonGolden'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlayerTextBudgetRejectsActorExpansionAndUnsafeSupplierSum'),
    ('dreamecho.local/core/internal/operations/application/facade', 'TestPlayerTextDispatchBindingRequiresBudgetActorAndOriginalDeadline'),
}


# Permanent real TCP regression for the one-shot test-only COMMIT proxy.
REQUIRED_CORE_TESTS |= {
    ('dreamecho.local/core/internal/operations/adapters/postgres', 'TestCommitReplyFaultProxyOwnsOneConnectionWithoutStrandingCancel'),
}
