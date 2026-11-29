"""Run the D1 engineering gate without regenerating contracts or accepting product scenarios.

Default execution requires the explicit dedicated loopback database environment.
--static-only retains NOT_RUN database steps and exits 2 (PARTIAL). Every run has
immutable logs, structured test evidence, source hashes, and the 59-case matrix.
Failed non-database prerequisites retain both database steps as NOT_RUN.
--with-d0 records both reports from one run on the same source snapshot.
"""
from __future__ import annotations

import argparse
from collections import Counter
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import time
import unittest
import uuid
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts import dreamecho_selfcheck as d0
from scripts.dreamecho_paths import plain_path
from scripts.dreamecho_test_result import report_result
from scripts.dreamecho_core_check import CORE_INTEGRATION_TAGS, REQUIRED_CORE_TESTS, run_owned_process
from scripts.dreamecho_core_matrix import MATRIX_TIMEOUT_SECONDS
from scripts.dreamecho_tool_environment import child_environment

NODE_TESTS = (
    'packages/dreamecho-client-core/test/client-core.test.mjs',
    'packages/dreamecho-presentation/test/presentation.test.mjs',
    'packages/dreamecho-ui/test/api.test.mjs',
    'packages/dreamecho-ui/test/fingerprint.test.mjs',
    'apps/dreamecho-player-web/test/player.test.mjs',
    'apps/dreamecho-studio/test/authoring.test.mjs',
)
EXIT_STATUS = {'PASS': 0, 'FAIL': 1, 'PARTIAL': 2}
NON_DATABASE_WORKERS = 3
D0_STEPS = (
    ('toolchain', 'toolchain'),
    ('generated-drift', 'generated-drift'),
    ('contracts', 'contracts'),
    ('tooling-tests', 'd0-tooling-tests'),
    ('architecture-tests', 'architecture-tests'),
    ('contract-tests', 'contract-tests'),
    ('architecture', 'architecture-graph'),
    ('typescript', 'typescript'),
    ('python-generated', 'python-generated'),
    ('go-scaffold-compile', 'go-unit'),
    ('postgresql', 'postgres-storage'),
)


@dataclass(frozen=True)
class Step:
    name: str
    argv: tuple[str, ...]
    evidence: str = 'command'
    timeout: int = 180


def failure(reason: str) -> dict:
    return {'status': 'FAIL', 'reason': reason, 'testsRun': 0, 'cases': []}


def sha256(raw: bytes) -> str:
    return 'sha256:' + hashlib.sha256(raw).hexdigest()


def integer(value: object) -> bool:
    return type(value) is int and value >= 0


def parse_go_json(text: str, code: int) -> dict:
    started: set[tuple[str, str]] = set()
    done: dict[tuple[str, str], str] = {}
    package_end = False
    bad = False
    for line in text.splitlines():
        try:
            row = json.loads(line)
        except (TypeError, ValueError):
            bad = True
            continue
        if not isinstance(row, dict) or not isinstance(row.get('Package'), str):
            bad = True
            continue
        action, test, package = row.get('Action'), row.get('Test'), row['Package']
        if not test:
            if action in ('pass', 'skip', 'fail'):
                package_end = True
                bad |= action == 'fail'
            continue
        key = (package, test)
        if action == 'run':
            if key in started:
                bad = True
            started.add(key)
        elif action in ('pass', 'fail', 'skip'):
            if key not in started or key in done:
                bad = True
            done[key] = {'pass': 'PASS', 'fail': 'FAIL', 'skip': 'PARTIAL'}[action]
    cases = [{'id': package + '::' + test, 'package': package, 'test': test, 'status': status}
             for (package, test), status in sorted(done.items())]
    top = [case for case in cases if '/' not in case['test']]
    status = 'FAIL' if code or bad or not top or not package_end or started != set(done) or \
                      any(case['status'] == 'FAIL' for case in cases) else \
             'PARTIAL' if any(case['status'] == 'PARTIAL' for case in cases) else 'PASS'
    return {'status': status, 'testsRun': len(top), 'subtests': len(cases) - len(top),
            'skipped': sum(case['status'] == 'PARTIAL' for case in cases), 'cases': cases}


def parse_junit(text: str, code: int) -> dict:
    if '<!DOCTYPE' in text.upper() or '<!ENTITY' in text.upper():
        return failure('DTD/entity declarations are not test evidence')
    try:
        document = ET.fromstring(text)
    except (ValueError, ET.ParseError):
        return failure('invalid JUnit document')
    if document.tag not in ('testsuite', 'testsuites'):
        return failure('unexpected JUnit root')
    cases = []
    for node in document.iter('testcase'):
        name = node.get('name')
        if not name:
            return failure('unnamed JUnit testcase')
        if name.replace('\\','/').endswith(('.mjs','.cjs','.js','.ts','.tsx')):
            return failure('implicit file completion does not prove a nonempty Node test suite')
        status = 'FAIL' if node.find('failure') is not None or node.find('error') is not None else \
                 'PARTIAL' if node.find('skipped') is not None else 'PASS'
        cases.append({'id': node.get('file', node.get('classname', '')) + '::' + name,
                      'test': name, 'status': status})
    status = 'FAIL' if code or not cases or len({c['id'] for c in cases}) != len(cases) or \
                      any(c['status'] == 'FAIL' for c in cases) else \
             'PARTIAL' if any(c['status'] == 'PARTIAL' for c in cases) else 'PASS'
    return {'status': status, 'testsRun': len(cases), 'skipped': sum(c['status'] == 'PARTIAL' for c in cases),
            'cases': cases}


def marker(text: str, prefix: str) -> dict | None:
    lines = [line[len(prefix):] for line in text.splitlines() if line.startswith(prefix)]
    if len(lines) != 1:
        return None
    try:
        value = json.loads(lines[0])
        return value if isinstance(value, dict) else None
    except (TypeError, ValueError):
        return None


def parse_unittest_marker(text: str, code: int, *, legacy: bool = False) -> dict:
    report = marker(text, 'DREAMECHO_TEST_RESULT=' if legacy else 'DREAMECHO_D1_SUITE_RESULT=')
    counts = ('testsRun', 'failures', 'errors', 'skipped', 'expectedFailures', 'unexpectedSuccesses')
    if report is None or any(not integer(report.get(name)) for name in counts):
        return failure('missing or invalid unittest summary')
    failed = report['failures'] + report['errors'] + report['unexpectedSuccesses']
    partial = report['skipped'] + report['expectedFailures']
    expected = 'FAIL' if failed or not report['testsRun'] else 'PARTIAL' if partial else 'PASS'
    if report.get('status') != expected or code != EXIT_STATUS[expected]:
        return failure('unittest counts, status and process exit disagree')
    if not legacy:
        cases = report.get('cases')
        if not integer(report.get('discoveredTests')) or report.get('discoveredTests') != report['testsRun'] or not isinstance(cases, list) or \
                any(not isinstance(c,dict) or not isinstance(c.get('id'),str) or not c['id'] for c in cases) or \
                len(cases) != report['testsRun'] or len({c.get('id') for c in cases}) != len(cases) or \
                any(c.get('status') not in ('PASS', 'FAIL', 'PARTIAL') for c in cases):
            return failure('unittest discovery or case completion does not match execution')
        if any(c['status'] == 'FAIL' for c in cases) and expected != 'FAIL' or \
                any(c['status'] == 'PARTIAL' for c in cases) and expected == 'PASS':
            return failure('unittest case evidence disagrees with aggregate result')
    return report


def validate_output(root: Path, output: Path) -> Path:
    checked = plain_path(root, output)
    if not checked.is_relative_to(root / 'outputs/dreamecho-d1/verification/top-level') and \
            not checked.is_relative_to(root / 'work'):
        raise ValueError('D1 reports belong in outputs/dreamecho-d1/verification/top-level or work')
    for path in checked.rglob('*'):
        plain_path(root, path)
    return checked.resolve()


def aggregate_status(steps: list[dict], before: str, after: str) -> str:
    if not steps or before != after or any(s['status'] == 'FAIL' for s in steps):
        return 'FAIL'
    if any(s['status'] not in ('PASS',) for s in steps):
        return 'PARTIAL'
    return 'PASS'


def command_plan(root: Path, python: str) -> tuple[Step, ...]:
    shared = d0.command_plan(root, python)
    return (
        Step('toolchain', shared['toolchain']),
        Step('generated-drift', shared['generated-drift']),
        Step('contracts', shared['contracts']),
        Step('d0-tooling-tests', shared['tooling-tests'], 'unittest-legacy'),
        Step('d1-tooling-tests', (python, 'scripts/dreamecho_d1_check.py', '--run-suite', 'd1-tooling'), 'unittest'),
        Step('architecture-tests', shared['architecture-tests'], 'unittest-legacy'),
        Step('contract-tests', shared['contract-tests'], 'unittest-legacy'),
        Step('architecture-graph', shared['architecture']),
        Step('typescript', shared['typescript']),
        Step('client-behavior', ('node', '--test', '--test-reporter=junit', *NODE_TESTS), 'junit'),
        Step('runtime-behavior', (python, 'scripts/dreamecho_d1_check.py', '--run-suite', 'runtime'), 'unittest'),
        Step('python-generated', (python, '-c', 'import sys,typing;sys.path.insert(0,"packages/dreamecho-sdk-python/src");from dreamecho_sdk.generated import types;items=[v for v in vars(types).values() if typing.is_typeddict(v)];assert items;[typing.get_type_hints(v,include_extras=True) for v in items];print("Generated TypedDict annotations resolved:",len(items))')),
        Step('go-unit', ('go', 'test', '-count=1', '-json', './services/dreamecho-core/...'), 'go'),
        Step('go-integration-compile', ('go', 'test', CORE_INTEGRATION_TAGS, '-run=^$', './services/dreamecho-core/...')),
        Step('go-vet', ('go', 'vet', './services/dreamecho-core/...')),
        Step('player-web-build', ('node', 'node_modules/vite/bin/vite.js', 'build', 'apps/dreamecho-player-web')),
        Step('studio-build', ('node', 'node_modules/vite/bin/vite.js', 'build', 'apps/dreamecho-studio')),
    )


def step_environment(step: Step, environment: dict[str, str]) -> dict[str, str]:
    # Builds and component checks need tool paths, not database/provider/cloud
    # credentials. The two explicit disposable-DB runners get only their DSN.
    runners = {'postgres-core': ('scripts/dreamecho_core_matrix.py', 'scripts/dreamecho_core_check.py'),
               'postgres-storage': ('scripts/dreamecho_db_check.py',)}
    allow_database = step.name in runners and step.argv[:1] == (sys.executable,) and any(
        step.argv[1:] == (runner, '--allow-disposable-database') for runner in runners[step.name])
    return child_environment(environment, allow_database=allow_database)


def run_step(step: Step, root: Path, output: Path, environment: dict[str, str]) -> dict:
    path = output / (step.name + ('.xml' if step.evidence == 'junit' else '.jsonl' if step.evidence == 'go' else '.log'))
    started = time.monotonic()
    owned = None
    # x mode protects previous evidence even if a caller accidentally reuses a run.
    with path.open('xb') as log:
        try:
            if step.name not in ('postgres-storage', 'postgres-core'):
                owned = run_owned_process(list(step.argv), root, step_environment(step, environment), log, step.timeout)
                code = owned.returncode if owned.tree_stopped else 124
            else:
                # Database runners retain their own original process/cleanup
                # protocols and exact entrypoint credential allowlist.
                child = subprocess.run(step.argv, cwd=root, env=step_environment(step, environment), stdout=log,
                                       stderr=subprocess.STDOUT, timeout=step.timeout, check=False)
                code = child.returncode
        except (OSError, subprocess.TimeoutExpired) as exc:
            log.write(('\nStep could not complete: ' + type(exc).__name__ + '\n').encode())
            code = 124
    text = path.read_text('utf-8', errors='replace')
    record = {'name': step.name, 'status': 'PASS' if code == 0 else 'FAIL', 'exitCode': code,
              'durationSeconds': round(time.monotonic() - started, 3), 'log': path.name,
              'logSha256': sha256(path.read_bytes())}
    if owned is not None:
        record['process'] = {'timedOut': owned.timed_out, 'treeStopped': owned.tree_stopped,
                             'errorKind': owned.error_kind}
    result = None
    if step.evidence == 'go':
        result = parse_go_json(text, code)
    elif step.evidence == 'junit':
        result = parse_junit(text, code)
    elif step.evidence in ('unittest', 'unittest-legacy'):
        result = parse_unittest_marker(text, code, legacy=step.evidence == 'unittest-legacy')
    elif step.evidence == 'core':
        result = read_core_evidence(root, text, code)
    if result is not None:
        record['testResult'] = result
        record['status'] = result['status']
    if step.evidence == 'junit':
        record = verify_planned_client_evidence(record)
    return record


def run_non_database_steps(plan: tuple[Step, ...], root: Path, output: Path, environment: dict[str, str]):
    """At most three owned children, yielding every result in immutable plan order."""
    plan = tuple(plan)
    names = [step.name for step in plan]
    if not plan or len(set(names)) != len(names) or any(
            name in ('postgres-storage', 'postgres-core') or not name or
            any(c not in 'abcdefghijklmnopqrstuvwxyz0123456789-' for c in name)
            for name in names):
        raise ValueError('Distinct literal non-database step names required')
    # Resolve one environment snapshot; child_environment makes a new scrubbed
    # copy per subprocess. Workers never change parent env or working directory.
    captured_environment = dict(environment)

    def execute(step):
        try:
            return run_step(step, root, output, captured_environment)
        except Exception as error:
            # A supervision failure cannot drop a planned result or promote a
            # failed/absent execution. Already-running peers still finish.
            return {'name': step.name, 'status': 'FAIL', 'exitCode': 1,
                    'reason': 'non-database step supervision failed: ' + type(error).__name__}

    if plan[0].name == 'toolchain':
        yield execute(plan[0])
        plan = plan[1:]
    with ThreadPoolExecutor(max_workers=NON_DATABASE_WORKERS) as workers:
        futures = [workers.submit(execute, step) for step in plan]
        for future in futures:
            yield future.result()


def read_core_evidence(root: Path, text: str, code: int) -> dict:
    report = marker(text, 'DREAMECHO_CORE_RESULT=')
    if report is not None and report.get('kind') == 'dreamecho.core.matrix.v1':
        from scripts.dreamecho_core_matrix import read_matrix_evidence
        return read_matrix_evidence(root, text, code)
    if report is None or report.get('status') not in EXIT_STATUS or code != EXIT_STATUS[report['status']]:
        return failure('Core database runner lacks a consistent structured result')
    if not integer(report.get('topLevelTests')) or not integer(report.get('subtests')) or \
            not integer(report.get('skipped')) or report.get('exitCode') != (0 if report['status'] in ('PASS', 'PARTIAL') else 1):
        return failure('invalid Core database counts or process exit')
    try:
        directory = plain_path(root, root / report['reportDirectory'])
        if not directory.is_relative_to(root / 'outputs/dreamecho-d1/verification/core'):
            return failure('Core evidence escaped the dedicated report tree')
        raw = (directory / 'go-test.jsonl').read_bytes()
        summary = json.loads((directory / 'summary.json').read_text('utf-8'))
    except (OSError, ValueError, KeyError, TypeError):
        return failure('Core evidence files are missing or noncanonical')
    parsed = parse_go_json(raw.decode('utf-8', errors='replace'), report['exitCode'])
    present = {(c['package'], c['test']) for c in parsed['cases'] if c['status'] == 'PASS'}
    missing = sorted(REQUIRED_CORE_TESTS - present)
    mandatory_counts = {'requiredCases': len(REQUIRED_CORE_TESTS),
                        'passedRequiredCases': len(REQUIRED_CORE_TESTS & present)}
    if summary != report or report.get('logSha256') != sha256(raw) or \
            report['topLevelTests'] != parsed['testsRun'] or report['subtests'] != parsed['subtests'] or \
            report['skipped'] != parsed['skipped'] or report['status'] != parsed['status'] or missing:
        return dict(failure('Core evidence does not bind the actual complete Go execution'),
                    **mandatory_counts,
                    missingRequiredCases=[p + '::' + t for p, t in missing])
    return dict(parsed, **mandatory_counts, databaseVersion=report['databaseVersion'], reportDirectory=report['reportDirectory'],
                evidenceLog=(directory / 'go-test.jsonl').relative_to(root).as_posix(), evidenceLogSha256=sha256(raw))


def source_inventory(root: Path) -> dict:
    excluded = {'.git', 'node_modules', 'work', '__pycache__', 'dist', 'build', '.gradle', '.kotlin', '.idea', '.venv', 'venv'}
    files = []
    for base in ('apps', 'services', 'packages', 'contracts', 'migrations', 'scripts', 'tests', 'docs', '.github', 'evaluation', 'deploy','outputs/DreamEcho-Architecture-20261030'):
        folder = root / base
        if not folder.exists():
            continue
        for current, directories, names in os.walk(folder, followlinks=False):
            directories[:] = [n for n in directories if n not in excluded]
            for directory in directories:
                plain_path(root, Path(current) / directory)
            for name in names:
                path = plain_path(root, Path(current) / name)
                files.append(path)
    files += [plain_path(root,p) for p in root.iterdir() if p.is_file() and p.name not in ('.DS_Store',)]
    entries = []
    for path in sorted(set(files), key=lambda p: p.relative_to(root).as_posix()):
        entries.append({'path': path.relative_to(root).as_posix(), 'sha256': sha256(path.read_bytes()),
                        'byteLength': path.stat().st_size})
    raw = json.dumps(entries, sort_keys=True, separators=(',', ':')).encode('utf-8')
    return {'sha256': sha256(raw), 'files': entries}


class RecordingResult(unittest.TextTestResult):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.case_statuses = {}
        self.starts = []

    def startTest(self, test):
        super().startTest(test)
        self.starts.append(test.id())

    def addSuccess(self, test):
        super().addSuccess(test)
        self.case_statuses[test.id()] = 'PASS'

    def addFailure(self, test, error):
        super().addFailure(test, error)
        self.case_statuses[test.id()] = 'FAIL'

    def addError(self, test, error):
        super().addError(test, error)
        self.case_statuses[test.id()] = 'FAIL'

    def addSkip(self, test, reason):
        super().addSkip(test, reason)
        self.case_statuses[test.id()] = 'PARTIAL'

    def addExpectedFailure(self, test, error):
        super().addExpectedFailure(test, error)
        self.case_statuses[test.id()] = 'PARTIAL'

    def addUnexpectedSuccess(self, test):
        super().addUnexpectedSuccess(test)
        self.case_statuses[test.id()] = 'FAIL'

    def addSubTest(self, test, subtest, error):
        super().addSubTest(test, subtest, error)
        if error is not None:
            self.case_statuses[test.id()] = 'FAIL'


def load_suite(name: str) -> unittest.TestSuite:
    if name == 'runtime':
        sys.path.insert(0, str(ROOT / 'services/dreamecho-agent-runtime/src'))
        directory, pattern = ROOT / 'services/dreamecho-agent-runtime/tests', 'test_*.py'
    else:
        directory, pattern = ROOT / 'tests/tooling', 'test_*.py'
    return unittest.defaultTestLoader.discover(str(directory), pattern=pattern)


def run_suite(name: str) -> int:
    suite = load_suite(name)
    discovered = suite.countTestCases()
    result = unittest.TextTestRunner(verbosity=2, resultclass=RecordingResult).run(suite)
    report = report_result(result)
    report['discoveredTests'] = discovered
    report['cases'] = [{'id': case, 'test': case, 'status': result.case_statuses.get(case, 'FAIL')}
                       for case in result.starts]
    if len(set(result.starts)) != len(result.starts) or len(report['cases']) != discovered:
        report['status'] = 'FAIL'
    print('DREAMECHO_D1_SUITE_RESULT=' + json.dumps(report), flush=True)
    return EXIT_STATUS[report['status']]


def planned_evidence() -> dict[str, list[dict]]:
    def go(module, test):
        return {'component': 'postgres-core', 'package': 'dreamecho.local/core/' + module, 'test': test}
    def runtime(test):
        return {'component': 'runtime-behavior', 'test': test}
    def client(test):
        return {'component': 'client-behavior', 'test': test}
    op = 'internal/operations/adapters/postgres'
    mem = 'internal/memory/adapters/postgres'
    content = 'internal/content/adapters/postgres'
    identity = 'internal/identity/adapters/postgres'
    planned = {
        'A01': [go(op, 'TestTwentyConcurrentSameKeyUsesOneRealTransactionIdentity'), go(op, 'TestNativeEngineTwoActorsOnePaidCommit')],
        'A02': [go(op, 'TestTwentyConcurrentSameKeyUsesOneRealTransactionIdentity')],
        'A03': [go(op, 'TestUnknownDispatchCommitAcknowledgementNeverIssuesPermit'), go(op, 'TestRealHTTPUnknownIsNeverRetriedAndBlocksFurtherDispatch')],
        'A04': [go(op, 'TestStaleFenceAndErasedSourceDenyDispatch')],
        'A05': [go(op, 'TestCancelCommitRaceHasOneAtomicTerminalOutcome')],
        'A06': [go(op, 'TestPaidCommitIsAtomicAndOriginalReceiptWinsAfterRetry'), go(op, 'TestAuthenticatedHTTPCancellationUsesDurableOriginalClaimAndInstalledFence')],
        'A07': [go(op, 'TestTwoDevicesBranchCASAdmitsOnlyOneOriginal'), go(op, 'TestCancelCommitRaceHasOneAtomicTerminalOutcome')],
        'A08': [go(mem, 'TestPublicDirectorAndActorRequireEveryParticipantsAcquisition'), runtime('test_execution.SerialExecutionTests.test_actor_contexts_are_serial_and_private_context_is_never_shared_with_other_actor')],
        'A09': [go('internal/world/domain','TestSayingAnActionDoesNotPerformItOrChangeRelationship'),go('internal/world/domain','TestModelCannotInventPerformedActionsOrRelationshipDelta')],
        'A10': [go(op,'TestNativeEnginePartialActorFailureReleasesHold'), go(op,'TestNativeEngineThreeActorsCommitOnceOrDiscardAllOnThirdFailure/third-failure'), runtime('test_execution.SerialExecutionTests.test_second_actor_failure_discards_first_candidate')],
        'A11': [go(op, 'TestStaleFenceAndErasedSourceDenyDispatch'), go(op, 'TestReceiptDoesNotBypassCurrentSourceErasure'),go(op,'TestAuthenticatedHTTPGrantExpiryRevokesResultAndStream')],
        'A12': [go(op, 'TestNativeEngineTwoActorsOnePaidCommit'), go(mem, 'TestMemorySourcesBlockAncestorsAndScopeBorrowing')],
        'A13': [],
        'A14': [],
        'A15': [go(mem, 'TestAccountPreferenceIndependentOfStoryAndSuppression')],
        'A16': [runtime('test_execution.SerialExecutionTests.test_canonical_but_unauthorized_provider_items_are_rejected_as_whole_batch')],
        'A17': [go(op, 'TestAuthenticatedHTTPProjectsOriginalCommitAndRejectsWrongRecoveryIdentity'),go(op,'TestAuthenticatedSSEUsesOriginalCursorAndClosesOnErasure'), client('real streamed chunks preserve event ordering and opaque cursor across attempts')],
        'A18': [client('account switch aborts network and audio, disposes stream buffers, and invalidates captured session'),
                client('switching during send discards late acceptance and prevents old identity writes with new token'),
                client('late original draft ACK cannot populate a replacement author session'),
                client('draft request 403 preserves private edits and original reference while 401 disposes both'),
                client('unknown draft creation only inspects the frozen original and not-located never admits another write'),
                client('same-hash erasure of another package retires bodies but cannot prove an unknown original committed'),
                client('same-hash erasure during dispatch stays recoverable and a late ACK cannot revive a retired body'),
                client('non-turn unknown operations cannot contact the turn-only generic recovery route'),
                client('unknown CAS cannot be resolved by head or history and blocks both kinds of new write'),
                client('same-hash erased history retires bodies without inventing the unknown CAS receipt'),
                client('pasting the same update read reference retains its locally frozen strong tag and content binding'),
                client('a same-hash erasure during an in-flight CAS keeps late ACKs bodyless and preserves its own terminal receipt'),
                client('switching credentials disposes an in-flight update before a late ACK can adopt a revision'),
                client('an unknown new-package creation also blocks CAS and exhausted revisions never rekey automatically'),
                client('CAS owns admission before a creation reference can be imported'),
                client('creation owns admission before an update reference can be imported'),
                client('a late write ACK cannot clear an active erasure read or admit a different target'),
                client('creation late available'),
                client('creation late erased'),
                client('creation late failure'),
                client('update late available'),
                client('update late erased'),
                client('update late failure'),
                go(op, 'TestContentHTTPUnknownCommitInspectsOriginalReceiptWithoutAnotherSnapshot'),
                go(op, 'TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect')],
        'A19': [],
        'A20': [client('checkpoint restore and replay rebuild local state without audio restart or decision writes')],
        'A21': [],
        'A22': [client('version, capability, expired admission and unapproved fallback each prevent playback')],
        'A23': [client('original public content draft validates without private data or remote assets'),
                client('reference-free starter manifests have real empty payload hashes and cue rehearsal is never in its body'),
                client('draft snapshot save freezes one original and preserves edits made while its ACK is pending'),
                client('erased original proof retires cached bodies and prevents late available GET from resurrecting them'),
                client('original draft metadata from an ACK and the complete located receipt cannot change on later reads'),
                go(content, 'TestPrivateDraftCreateReplayAndOriginalConflict'),
                go(content, 'TestPrivateDraftConcurrentOriginalCreatesOnce'),
                go(content, 'TestPrivateDraftMissingOriginalReceiptCannotCommitPartialSnapshot'),
                go(content, 'TestPrivateDraftSharedBodyErasurePreservesReceiptsAndSuppressesNewKeys'),
                go(content, 'TestPrivateDraftErasureCannotRestoreBodyOrRewriteMetadata'),
                go(content, 'TestPrivateDraftErasureSerializesNewKeyAdmission'),
                go(content, 'TestPrivateDraftConcurrentMissingInspectionsDoNotDeadlockCreation'),
                go(op, 'TestContentHTTPAuthorCreatesReadsAndRecoversExactPrivateSnapshot'),
                go(op, 'TestContentHTTPUnknownCommitInspectsOriginalReceiptWithoutAnotherSnapshot'),
                go(op, 'TestContentHTTPReadErasureRetainsOriginalReceiptAndDeniesNewKeyResurrection'),
                client('CAS freezes package tag key and body once while ACK preserves later local typing'),
                client('412 preserves local edits and frozen baseline until explicit current-head adoption'),
                client('explicitly loading another original snapshot clears the former CAS write target'),
                client('reading an old creation receipt cannot make an independent current revision its erase descendant'),
                client('revision input and preview navigation remain bounded without guessing paired ports'),
                client('history selection'),
                client('original selection'),
                client('original load'),
                client('head load'),
                client('history load'),
                client('new definition'),
                client('new snapshot'),
                client('new revision'),
                client('creation recovery'),
                client('creation late available'),
                client('creation late erased'),
                client('creation late failure'),
                client('update late available'),
                client('update late erased'),
                client('update late failure'),
                go(content, 'TestPrivateDraftRevisionHeadAndHistoryPreserveOriginalCreate'),
                go(content, 'TestPrivateDraftRevisionConcurrentSameKeyIsOneUpdate'),
                go(content, 'TestPrivateDraftRevisionDifferentKeysHaveOneCASWinner'),
                go(content, 'TestPrivateDraftRevisionDirectSQLCannotForgeETag'),
                go(content, 'TestPrivateDraftRevisionWrongQueryTargetHasTypedMismatch'),
                go(content, 'TestPrivateDraftRevisionOrphanForgedPredecessorAndHeadAreRejected'),
                go(content, 'TestPrivateDraftRevisionChangedOriginalInputsConflictBeforeCAS'),
                go(content, 'TestPrivateDraftRevisionHistoricalHashErasureKeepsOtherVersionsAndOriginalMeaning'),
                go(content, 'TestPrivateDraftRevisionEraseRaceCannotAdmitSuppressedSuccessor'),
                go(content, 'TestPrivateDraftRevisionContextExpiryDuringHeadLockLeavesNoChanges'),
                go(content, 'TestPrivateDraftRevisionUpgradePreservesExistingAvailableAndErasedCreation'),
                go(op, 'TestContentRevisionHTTPUpdatesAndPreservesOriginalCreation'),
                go(op, 'TestContentRevisionHTTPReadWrongTargetCannotBorrowOriginalReceipt'),
                go(op, 'TestContentRevisionHTTPDuplicateWriteHeadersAreInvalid'),
                go(op, 'TestContentRevisionHTTPRejectsMissingStaleAndRetargetedWrites'),
                go(op, 'TestContentRevisionHTTPUnknownCommitRecoversOriginalAndErasureCannotResurrect')],
        'A24': [go('platform/postgres', 'TestRealPoolScopeResetsAfterCommitAndRollback'),
                go(identity, 'TestMembershipChecksThroughNonOwnerNonBypassLogin'),
                go(op, 'TestWorkerDeadLetterCannotReadAnotherServiceTerminalReceipt'),
                go(op,'TestDurableSchedulerUsesRealRLSDiscoveryToClaimAuthorizedTail'),
                go(content, 'TestPrivateDraftAccountScopeRLSAndRuntimeDiscoveryHaveNoGrants'),
                go(content, 'TestPrivateDraftSchemaHasProtectedTables'),
                go(op, 'TestContentHTTPAuthorScopeAndCurrentPlayerCannotReadOrWriteDrafts'),
                go(op, 'TestContentHTTPAuthorityExpiryDuringContentLockRollsBackSnapshot'),
                go(op, 'TestContentHTTPMembershipExpiryDuringContentLockRollsBackSnapshot'),
                go(content, 'TestPrivateDraftRevisionSchemaHasProtectedTables'),
                go(content, 'TestPrivateDraftRevisionAccountRLSAndPoolReuse'),
                go(op, 'TestContentRevisionHTTPForeignAuthorAndPlayerCannotUseDraftAuthority'),
                go(op, 'TestContentRevisionHTTPAuthorityExpiryDuringContentLockRollsBackUpdate'),
                go(op, 'TestContentRevisionHTTPMembershipExpiryDuringContentLockRollsBackUpdate'),
                go(identity, 'TestHTTPRoleBoundaryAuthenticatesCurrentIdentityBeforeForbidden'),
                go(identity, 'TestHTTPAuthorOnlySessionCannotAssumePlayerRole'),
                go(identity, 'TestDevelopmentAuthorFixtureIsDistinctAndResumeNeverGrantsOrRenews')],
        'A25': [go(op, 'TestRealHTTPUnknownIsNeverRetriedAndBlocksFurtherDispatch')],
        'A26': [go(mem, 'TestProjectionWatermarkDoesNotAdvanceOnRollback'), go(mem, 'TestAccountPreferenceIndependentOfStoryAndSuppression')],
        'A27': [go(op, 'TestNativeEngineTwoActorsOnePaidCommit'), go(op, 'TestReceiptDoesNotBypassCurrentSourceErasure'),go(op,'TestAuthenticatedSSEUsesOriginalCursorAndClosesOnErasure')],
        'A28': [go(op, 'TestRecoveryCannotReleaseWhileOriginalWriterHoldsControl'), go(op, 'TestUnknownResponseOnlyInspectsOriginalAndDoesNotRelease'), go(op, 'TestWorkerExhaustionClosesOriginalAndRefundsInDeadLetterTransaction')],
        'A29': [go(mem, 'TestPublicDirectorAndActorRequireEveryParticipantsAcquisition')],
        'P01': [go(op, 'TestNativeEngineTwoActorsOnePaidCommit'), client('committed playback is delivered through canonical read and governance revocation cannot replay its body')],
        'P02': [client('skip and autoplay stop at unresolved Core decision without generating a turn')],
        'P03': [client('static fallback plays expression, sound and camera semantics without Live2D')],
        'P04': [client('cue ordering and manifest references are validated before effects'), client('cue editor rejects executable fields, unapproved assets and broken actor references')],
        'P05': [go(op, 'TestTwoDevicesBranchCASAdmitsOnlyOneOriginal'), client('concurrent same choice shares one Core operation; conflicting choice cannot race it')],
        'P06': [],
        'P07': [client('original public content draft validates without private data or remote assets')],
        'P08': [client('account switch disposes playback/audio and late Core response cannot reenable choice'),client('committed display waits for a live read lease and controls clear it before another read')],
        'U01': [go(mem, 'TestAccountPreferenceIndependentOfStoryAndSuppression')],
        'U02': [],
        'U03': [go(mem, 'TestAccountPreferenceIndependentOfStoryAndSuppression')],
        'U04': [go(mem, 'TestMemoryGrantNeverCreatesKnowledgeAndGroupStaysWhole')],
        'U05': [go(mem, 'TestPublicDirectorAndActorRequireEveryParticipantsAcquisition')],
        'U06': [go(mem, 'TestWorkingMemoryPersistsButLongMemoryNeedsCommittedReceipt')],
        'U07': [go(mem, 'TestAccountPreferenceIndependentOfStoryAndSuppression')],
        'U08': [],
        'U09': [runtime('test_execution.SerialExecutionTests.test_canonical_but_unauthorized_provider_items_are_rejected_as_whole_batch')],
        'U10': [],
        'L01': [go('platform/postgres', 'TestRealCommittedTransactionWithLostReplyRemainsUnknown'), go(op, 'TestRecoveryCannotReleaseWhileOriginalWriterHoldsControl'), go(op, 'TestNativeEngineUnknownCommitRetainsOriginalClosedLineageAndSettlement'), go(op, 'TestWorkerLostClaimAcknowledgementMintsNoExecutionCapability')],
        'L02': [go(op, 'TestDispatchConsumesOriginalBudgetOnceAndNeverReopensLogicalStep'), go(op, 'TestOriginalDispatchBudgetIsFourNormalPlusOneSharedExtra'), go(op, 'TestRealGoToPythonRuntimeUsesDurablePermitAndAuthenticHMAC'), go(op, 'TestDispatchRequiresCompleteLineageBeforeConsumingAuthorization'), go(op, 'TestWorkerExpiredUnsentClaimResumesOriginalWithRealActorsAndOneSettlement'), go(op, 'TestWorkerLateSupplierEvidenceSurvivesLeaseAndCallerExpiryWithoutReexecution'), go(op, 'TestWorkerRevocationDuringActualCallPreservesEvidenceAndStopsNextActor')],
        'L03': [go(mem, 'TestMemoryGrantNeverCreatesKnowledgeAndGroupStaysWhole')],
        'L04': [go(mem, 'TestMemoryGrantNeverCreatesKnowledgeAndGroupStaysWhole'), go(mem, 'TestLargeEvidenceCatalogCompilesWithinCanonicalWholeGroupLimits')],
        'L05': [],
        'L06': [],
        'L07': [go(op, 'TestStaleFenceAndErasedSourceDenyDispatch')],
        'L08': [go(op, 'TestReceiptDoesNotBypassCurrentSourceErasure'), go(mem, 'TestPersistentSourceGrantExpiryStalesExecutionManifest'),go(op,'TestAuthenticatedHTTPGrantExpiryRevokesResultAndStream')],
        'L09': [],
        'L10': [client('cue editor rejects executable fields, unapproved assets and broken actor references')],
        'L11': [go(mem, 'TestMemorySourcesBlockAncestorsAndScopeBorrowing'),
                go(mem, 'TestLineageReservationBoundaryGuardsRealPostgres'),
                go(mem, 'TestLineageReservationProtectsCapacityFromDirectSQLAndMaterializesIdempotently'),
                go(mem, 'TestLineageReservationConcurrentSamePlanUsesOneDurableGraph'),
                go(op, 'TestNativeEngineRejectsDeliveryCapacityBeforeAnyProviderCall'),
                go(op, 'TestNativeEngineMaterializesExactlyReservedNodeBoundary')],
        'L12': [],
    }
    for evidence in planned['A23']:
        evidence['scope'] = 'Private immutable snapshot, revision CAS and local reference-free authoring components only; no isolated playtest or publication acceptance.'
    # Address.v1 evidence is account-only. No original full A/P/U/L case is promoted.
    preference_clients = [
        client('account preferences never invent a profile clock before an authenticated current read'),
        client('replacing credentials clears local account preference text and original references'),
        client('setting an account name freezes one original and preserves later typing while its receipt arrives'),
        client('an unknown preference command only reads its original identity despite current value agreement'),
        client('explicit profile correction binds the current fact and a conflict preserves local input'),
        client('source retirement follows full source identity and does not erase a new explicit source with the same name'),
        client('an active preference read excludes other reads original imports and new writes at controller level'),
        client('a saving preference owns asynchronous fingerprint admission before another original can be imported'),
        client('a source invalidation during fingerprinting closes admission before an unsent correction'),
        client('a late setting receipt preserves a separate source read guard and cannot restore its old source'),
        client('a disposed preference read cannot clear the replacement owner read guard or expose old values'),
        client('profile 403 keeps local input while a current 401 disposes all account preference resources'),
        client('a committed preference receipt prevents older current reads and binds its exact resulting fact'),
        client('an exactly retired account source cannot return under a newer governance certificate'),
        client('wrong governance certificate does not retire the real current source'),
        client('wrong content hash does not retire the real current source'),
        client('wrong fact does not retire the real current source'),
        client('a superseding receipt retires the original loaded source even if its current body was already hidden'),
        client('long-lived account command frames retain source metadata and value hashes without old or retired name bodies'),
        client('profile'),
        client('tenant'),
        client('source unavailable'),
        client('read failure'),
        client('derived input is hidden'),
        client('independent input stays'),
        client('a denied copied-source query cannot clear an unrelated current account source'),
        client('server-derived prefill clears'),
        client('local input remains'),
        client('prefill hidden'),
        client('local draft retained'),
        client('explicit address accepts exact Unicode text within the canonical character and byte budget'),
        client('explicit preference sources require an exact typed source revision hash and governance identity'),
        client('current explicit preferences bind the account view complete source closure and real clocks'),
        client('explicit current profile clocks describe one actual persisted setting event rather than fabricated certificates'),
        client('explicit preference receipts and sources reject substituted original identities and hidden body fields'),
        client('account preference API uses exact current set correction original-read and source-read routes'),
        client('preference decoders detach original proof bytes before asynchronous source hashing'),
        client('a bounded account preference counter refusal is known exhaustion without a replacement write'),
        client('the exact canonical preference views receipts and original raw text source are admitted together'),
        client('preference HTTP reads reject invalid UTF8 instead of inventing a replacement-character source'),
        client('explicit account setting and correction fingerprints match the canonical Unicode vectors'),
    ]
    preference_write_error_clients = [
        client('only the exact typed account revision conflict carries stale-view evidence'),
        client('a typed account revision conflict hides stale server bodies while preserving the draft session and metadata witness'),
        client('an old account conflict cannot hide an independently refreshed newer server source'),
        client('an unknown write hides the old revision two'),
        client('a late unknown response keeps a separately refreshed revision three'),
        client('an HTTP profile source 403 hides displayed private bodies without clearing the member session or local draft'),
    ]
    preference_clients.extend(preference_write_error_clients)
    def preference_evidence(scenario, rows, scope):
        planned[scenario].extend(dict(row, scope=scope) for row in rows)
    preference_evidence('U03', preference_clients, 'Explicit account preference/UI components only; no next AI turn, asynchronous learning or full scenario acceptance.')
    preference_evidence('A15', [
        go(mem, 'TestAccountAddressPreferenceCreatesReadsAndPreservesOriginalMetadata'),
        go(mem, 'TestAccountAddressPreferenceProvablyEmptyGovernanceCanInitialize'),
        go(mem, 'TestAccountAddressPreferencePrimitiveMetadataNeverAppearsEmptyOrPollutesReadyHead'),
        go(mem, 'TestAccountAddressPreferenceUpgradePreservesUnprovenMetadataAndProvesOnlyEmpty'),
    ], 'Explicit account address components only; no story persona, private conversation, automatic inference or full acceptance.')
    preference_evidence('A18', [
        go(op, 'TestPreferenceHTTPUnknownCommitRecoversOriginalWithoutRepeatingAccountMutation'),
        go(op, 'TestPreferenceHTTPReadUnknownOutcomeNeverReturnsAssembledPrivateBody'),
        preference_clients[1],
        preference_clients[3],
        preference_clients[6],
        preference_clients[7],
        preference_clients[8],
        preference_clients[9],
        preference_clients[10],
        preference_clients[11],
        preference_clients[12],
        preference_clients[18],
        preference_clients[19],
        preference_clients[20],
        preference_clients[21],
        preference_clients[22],
        preference_clients[23],
        preference_clients[24],
        preference_clients[25],
        preference_clients[26],
        preference_clients[27],
        preference_clients[28],
        preference_clients[29],
        *preference_write_error_clients,
    ], 'Original account command/session components only; current agreement never proves original commit; no full lifecycle acceptance.')
    preference_evidence('A24', [
        go(mem, 'TestAccountAddressPreferenceAccountRLSResidencyAndSourceDoNotLeak'),
        go(mem, 'TestAccountAddressPreferenceProofFunctionsHaveNoCallableOrBroadPrivilege'),
        go(mem, 'TestAccountAddressPreferenceSchemaHasProtectedMetadata'),
        go(mem, 'TestAccountAddressPreferenceDirectSQLCannotOrphanForgeRestoreOrAttachProof'),
        go(mem, 'TestAccountAddressPreferenceCanceledGovernanceReadPreservesDatabaseFailure'),
        go(op, 'TestPreferenceHTTPForeignOwnerAndWrongSourceReferenceNeverDiscloseOrRetireCurrent'),
        go(op, 'TestPreferenceHTTPValidAuthorCannotReadOrEditPlayerProfileAndRetainsAuthorSession'),
        go(op, 'TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress'),
        go(op, 'TestPreferenceHTTPSuppliedEmptyScopesAreInvalidBeforeAccountProjection'),
        go(op, 'TestPreferenceHTTPAuthorityExpiryDuringAccountLockRollsBackAllEvidence'),
        go(op, 'TestPreferenceHTTPMembershipExpiryDuringAccountLockRollsBackAllEvidence'),
        preference_write_error_clients[0],
        preference_write_error_clients[1],
        preference_write_error_clients[5],
    ], 'Current owner/PLAYER/scope/authority components only; no production identity or full privacy acceptance.')
    preference_evidence('U01', [
        go(mem, 'TestAccountAddressPreferenceCreatesReadsAndPreservesOriginalMetadata'),
        go(op, 'TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched'),
        go(op, 'TestPreferenceHTTPStoryAndOtherProfileScopesNeverReturnAccountAddress'),
        go(op, 'TestPreferenceHTTPSuppliedEmptyScopesAreInvalidBeforeAccountProjection'),
    ], 'Explicit account address components only; no story persona, private conversation, automatic inference or full acceptance.')
    preference_evidence('U03', [
        go(mem, 'TestAccountAddressPreferenceCreatesReadsAndPreservesOriginalMetadata'),
        go(mem, 'TestAccountAddressPreferenceTwentySameKeyAndTwoDeviceCAS'),
        go(mem, 'TestAccountAddressPreferenceCorrectionBindsFactKindAndOriginalBeforeCAS'),
        go(op, 'TestPreferenceHTTPExplicitAccountNameCorrectsWithOriginalMetadataOnlyReceipt'),
        go(op, 'TestPreferenceHTTPTwoDevicesCASAndChangedKeyRemainDistinctConflicts'),
        go(op, 'TestPreferenceHTTPInvalidUnicodeIsKnownRejectionWithoutInitializingAccount'),
    ], 'Explicit account preference components only; no next AI turn or full U03 acceptance.')
    preference_evidence('U07', [
        go(mem, 'TestAccountAddressPreferenceCorrectionErasesBothBodiesAndAllowsNewSameTextSource'),
        go(mem, 'TestAccountAddressPreferenceErasedMetadataCannotRestoreEitherBody'),
        go(mem, 'TestAccountAddressPreferenceUncontrolledSuppressionRaceRollsBack'),
        go(mem, 'TestAccountAddressPreferencePrimitiveMetadataNeverAppearsEmptyOrPollutesReadyHead'),
        preference_clients[5],
        preference_clients[8],
        preference_clients[9],
        preference_clients[13],
        preference_clients[14],
        preference_clients[15],
        preference_clients[16],
        preference_clients[17],
        preference_clients[18],
        preference_clients[21],
        preference_clients[22],
        preference_clients[23],
        preference_clients[24],
        preference_clients[25],
        preference_clients[26],
        preference_clients[27],
        preference_clients[28],
        preference_clients[29],
        preference_clients[31],
        preference_clients[34],
        preference_clients[36],
        preference_clients[39],
        *preference_write_error_clients,
    ], 'Account source/fact and UI retirement components only; no full DAG, media/export, backup or device erasure acceptance.')
    preference_evidence('U08', [
        go(mem, 'TestAccountAddressPreferenceAccountRLSResidencyAndSourceDoNotLeak'),
        go(op, 'TestPreferenceHTTPForeignOwnerAndWrongSourceReferenceNeverDiscloseOrRetireCurrent'),
        go(op, 'TestPreferenceHTTPValidAuthorCannotReadOrEditPlayerProfileAndRetainsAuthorSession'),
        preference_clients[31],
        preference_clients[32],
        preference_clients[34],
        preference_clients[38],
    ], 'Own explicit-setting source components only; no third-party conversation access, operational search or complete U08 acceptance.')
    preference_evidence('U09', [
        go(mem, 'TestAccountAddressPreferenceProofFunctionsHaveNoCallableOrBroadPrivilege'),
        go(op, 'TestPreferenceHTTPAccountEditingLeavesWorldWalletAndModelDispatchUntouched'),
    ], 'Explicit account address components only; no story persona, private conversation, automatic inference or full acceptance.')
    forget_clients = [client(name) for name in (
        'forgetting an account name preserves a local draft and a new same-text source remains independent',
        'an unknown forget only reads its original receipt even after an authorized cleared view',
        'a forget receipt requires the exact predecessor and a bodyless cleared result at its own revision',
        'a late original forget receipt cannot clear a separately refreshed new same-name source',
        'forget admission closes before dispatch if its observed source is retired during hashing',
        'forget requires a current active setting and cannot outlive a replacement session during hashing',
        'revision conflict', 'inactive fact', 'member forbidden', 'unknown acknowledgement',
        'a committed forget retires its immutable old source even after its body was already hidden',
        'cleared account preferences retain their persisted profile and effect-based positive clocks',
        'forget receipts are bodyless original proofs and a later setting need not supersede a cleared fact',
        'the forget API sends exactly one value-free command and uses original-command recovery',
        'only a typed forget target refusal carries inactive-fact evidence',
        'forget account preference fingerprint matches the canonical value-free golden vector',
    )]
    forget_history_clients = [client(name) for name in (
        'source and retirement counts', 'source and retirement counts after the old body was hidden',
        'forgotten event count', 'forgotten event count after the old body was hidden',
        'retirements after a cleared head', 'retirements after a cleared head after the old body was hidden',
    )]
    forget_interval_clients = [client(name + suffix) for name in (
        'active_events_without_retirement', 'ending_cleared_without_forget',
        'cleared_repeat_without_source', 'forget_count_regression', 'source_and_deletion_regression',
        'active_to_cleared', 'cleared_to_new_active', 'multi_event_active', 'multi_event_cleared', 'same_snapshot',
    ) for suffix in ('', ' after body hiding')]
    forget_policy_clients = [client(name) for name in (
        'first', 'reasserted', 'withdrawn', 'too_many_forgets_active', 'too_many_forgets_cleared',
        'sources_exceed_events', 'cleared_without_forget', 'wrong_retirement_active', 'maximum_active', 'maximum_cleared',
    )]
    preference_evidence('U03', [*forget_clients, *forget_history_clients, *forget_interval_clients, *forget_policy_clients,
        go(mem, 'TestAccountAddressPreferenceForgetClearsTrueHistoryAndAllowsNewSameText'),
        go(mem, 'TestAccountAddressPreferenceForgetTwentyOriginalsAndTwoDeviceCAS'),
        go(op, 'TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource'),
        go(op, 'TestPreferenceForgetHTTPCASWithCorrectionHasOneCurrentOutcome'),
    ], 'Explicit account withdrawal/current/UI components only; no next AI turn, automatic learning or complete U03 acceptance.')
    preference_evidence('A15', [*forget_policy_clients, *forget_history_clients, *forget_interval_clients,
        go('internal/memory/domain', 'TestPreferenceEventAndSourceClocksAdvanceOnlyTheirRealEffects'),
        go('internal/memory/domain', 'TestPreferenceEffectCountersNeverWrapOrIncrementAnUnaffectedCounter'),
        go('internal/memory/adapters/preference', 'TestExplicitPreferenceForgetCodecMatchesIndependentCanonicalVector'),
        go(mem, 'TestAccountAddressPreferenceForgetUpgradePreservesActiveOriginalAndUnprovenAccounts'),
        go(op, 'TestPreferenceForgetHTTPMissingAddressNeverInitializesFakeProfileOrOriginalProof'),
    ], 'Account E/S/D/F projection/codec/upgrade components only; pure clock tests are not database evidence or full profile acceptance.')
    preference_evidence('A18', [*forget_clients, *forget_history_clients, *forget_interval_clients,
        go(mem, 'TestAccountAddressPreferenceForgetOriginalKindFingerprintAndAlreadyClearedAreDistinct'),
        go(op, 'TestPreferenceForgetHTTPUnknownCommitRecoversOriginalWithoutRepeatingErasure'),
        go(op, 'TestPreferenceForgetHTTPMissingAddressNeverInitializesFakeProfileOrOriginalProof'),
    ], 'Original account withdrawal/session/cache recovery components only; current/cleared agreement is never original commit proof, and no full lifecycle acceptance.')
    preference_evidence('A24', [
        go(mem, 'TestAccountAddressPreferenceForgetRejectsWrongTargetScopeAndUnavailableGovernance'),
        go(mem, 'TestAccountAddressPreferenceForgetPublicSuppressionIdentityCannotBeReused'),
        go(op, 'TestPreferenceForgetHTTPInactiveTargetAndChangedKeyNeverAffectNewState'),
        go(op, 'TestPreferenceForgetHTTPAuthorityExpiryWhileWaitingPreservesCurrentBody'),
        go(op, 'TestPreferenceForgetHTTPMembershipExpiryWhileWaitingPreservesCurrentBody'),
        go('internal/operations/adapters/composition', 'TestDevelopmentStudioEntryIsScriptlessAndKeepsAuthorRootPrivate'),
        go('internal/operations/adapters/composition', 'TestDevelopmentPlayerStudioPairingUsesConfiguredPortAndPrivateMarker'),
        go('internal/operations/adapters/composition', 'TestDevelopmentStudioNavigationRejectsCallerTargetsAndUntrustedHosts'),
        client('only one trusted fixed Studio navigation capability enables a player link'),
    ], 'Account/current authorization and development document Host/Origin components only; host HTTP unit tests do not certify actual browser navigation or production identity.')
    preference_evidence('U01', [go(op, 'TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource')],
        'Explicit account withdrawal has no world/model/wallet effects; no story persona or complete scenario acceptance.')
    preference_evidence('U07', [*forget_clients, *forget_history_clients, *forget_interval_clients,
        go(mem, 'TestAccountAddressPreferenceForgetClearsTrueHistoryAndAllowsNewSameText'),
        go(mem, 'TestAccountAddressPreferenceForgetMissingClosureAndResurrectionRollback'),
        go(mem, 'TestAccountAddressPreferenceForgetSQLCannotForgeClockReceiptOrRetirement'),
        go(mem, 'TestAccountAddressPreferenceForgetPublicSuppressionIdentityCannotBeReused'),
        go(op, 'TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource'),
    ], 'READY ACTIVE account source/fact withdrawal and cache components only; no blocked-account bypass, full DAG, media/export, backup or device erasure acceptance.')
    preference_evidence('U08', [
        go(mem, 'TestAccountAddressPreferenceForgetRejectsWrongTargetScopeAndUnavailableGovernance'),
        go(op, 'TestPreferenceForgetHTTPInactiveTargetAndChangedKeyNeverAffectNewState'),
    ], 'Own account target/source isolation components only; no third-party private conversations, operational access or full U08 acceptance.')
    preference_evidence('U09', [go(op, 'TestPreferenceForgetHTTPKeepsRealProfileAndAllowsNewSameNameSource')],
        'Account metadata receipt/source isolation components only; no Runtime/actor account injection or complete privacy acceptance.')
    # Authoring evidence remains component-only: these do not certify the full
    # narrative, real-provider, publication, native or restore scenarios.
    authoring_scope = 'Character/world authoring components only; no authored-world launch, complete scene gameplay, paid provider, Native or full acceptance certification.'
    for scenario, rows in {
        'A23': [go(content, 'TestCharacterAssetDifferentKeysCASAndArchiveHaveOneWinner'),
                go(op, 'TestCharacterHTTPOriginalKeyIsSharedAndCASHeadersFailClosed'),
                client('world role adoption binds an exact version and removal clears scene slots without mutating the input')],
        'A24': [go(content, 'TestCharacterAssetOwnerRLSIsolatesReadsWritesAndPoolReuse'),
                go(op, 'TestCharacterHTTPForeignOwnerAndPlayerCannotBorrowBodiesOrReceipts')],
        'A22': [go(content, 'TestPrivateDraftCharacterLineageSurvivesArchiveAndDetachmentThenErases')],
        'A12': [go(content, 'TestPrivateDraftCharacterErasurePreservesIndependentSameByteOriginal')],
        'A18': [client('character library session switch clears bodies and late catalog reads cannot repopulate them')],
        'L01': [go(op, 'TestCharacterHTTPUnknownCommitRecoversOriginalWithoutAnotherWrite'),
                go(op, 'TestCharacterHTTPReadCommitUnknownWithholdsPreparedPrivateBody'),
                client('character library unknown create freezes original and recovery never replays the write')],
        'L07': [go(content, 'TestPrivateDraftUnownedCharacterReferenceCannotCommit'),
                go(content, 'TestPrivateDraftCharacterProjectionCannotBeSpoofed')],
        'L11': [go(content, 'TestPrivateDraftCharacterDependencyCannotAttachUnrelatedOwnedBody'),
                go(content, 'TestIndependentReferenceReviewMultipleParentsKeepOneLogicalMarkerAndBothEdges'),
                go(content, 'TestIndependentReferenceReviewFalseSuppressionAndWrongTargetEdgeAreRejected')],
    }.items():
        preference_evidence(scenario, rows, authoring_scope)

    private_playtest_scope = ('Private saved-version, paired Identity, PostgreSQL cleanup and local '
                             'deterministic Runtime components only; no paid-provider costs, production '
                             'identity, backup recovery, media/export erasure or full scenario certification.')
    for scenario, rows in {
        'A01': [go(op, 'TestPrivatePlaytestHTTPTwentySameKeyLaunchesUseOneActualWorld')],
        'A02': [go(op, 'TestPrivatePlaytestHTTPWorldOriginalKeysCannotCrossOperation'),
                go(op, 'TestPrivatePlaytestHTTPConcurrentCrossOperationKeyHasOneWinner')],
        'A03': [go(op, 'TestPrivatePlaytestReconciliationSentAcknowledgementLossNeverMintsPermitOrRepurchases'),
                go(op, 'TestPrivatePlaytestReconciliationUnknownProviderOutcomeSurvivesRevocationAndRetry')],
        'A07': [go(op, 'TestPrivatePlaytestHTTPCanceledAcceptedTurnsStillConsumeSixteenTurnBudget'),
                go(op, 'TestPrivatePlaytestHTTPDatabaseTurnGuardSurvivesLostApplicationCounter')],
        'A11': [go(op, 'TestPrivatePlaytestHTTPRevokedAcceptedOriginalClosesKnownUncommittedHold'),
                go(op, 'TestPrivatePlaytestHTTPRevokeAfterFirstDurableDispatchStopsSecondActor'),
                go(op, 'TestPrivatePlaytestReconciliationPreparedRevocationRequiresExplicitOriginalBarrier')],
        'A12': [go(op, 'TestCleanupActualLeasedDAGDeletesBodyWithoutReadingAndKeepsInput'),
                go(op, 'TestCleanupAfterActualRuntimeCommitPreservesAllProcurementAndSettlement')],
        'A13': [go(op, 'TestCleanupRetirementSurvivesRealAbortOfReservedOriginal')],
        'A18': [go(op, 'TestPrivatePlaytestHTTPSessionExpiryAtAcceptTailRollsBackActualTurnAndHold'),
                go(op, 'TestPrivatePlaytestHTTPSessionExpiryAtDispatchTailNeverMintsPermitOrConsumesBudget')],
        'A22': [go(op, 'TestPrivatePlaytestHTTPActualFixtureTurnUsesBoundVersionAndOneSettlement')],
        'A24': [go(content, 'TestPrivatePlaytestScopesCannotReadAuthorBodiesOrMutateForeignGrant'),
                go(op, 'TestPrivatePlaytestHTTPAllSevenOperationsRejectOppositeActualRole')],
        'A25': [go(op, 'TestPrivatePlaytestHTTPUnknownAuthorityProofNeverBecomesKnownUnavailable')],
        'A27': [go(op, 'TestCleanupReservedDescendantsAndTextProjectionsStayErasedWithoutTouchingTurn')],
        'A28': [go(op, 'TestPrivatePlaytestHTTPActualIssuerSessionDisableAbortsUnpurchasedOriginal')],
        'L01': [go(op, 'TestPrivatePlaytestHTTPReadAcknowledgementUnknownWithholdsPreparedResults'),
                go(op, 'TestPrivatePlaytestHTTPGrantWriteUnknownRecoversExactOperationWithoutAnotherGrant'),
                go(op, 'TestPrivatePlaytestHTTPWorldWriteUnknownRecoversExactOperationWithoutAnotherIngress'),
                go(op, 'TestPrivatePlaytestHTTPRevokeWriteUnknownRetainsRealOriginalAndOneMarker'),
                go(op, 'TestPrivatePlaytestReconciliationCommittedAcknowledgementLossCannotRefundAfterRevocation'),
                go(op, 'TestCleanupCommitUnknownWithholdsResultAndOnlyOriginalReceiptRecovers')],
        'L02': [go(op, 'TestPrivatePlaytestReconciliationSentAcknowledgementLossNeverMintsPermitOrRepurchases'),
                go(op, 'TestPrivatePlaytestReconciliationUnknownProviderOutcomeSurvivesRevocationAndRetry')],
        'L07': [go(content, 'TestPrivatePlaytestWitnessInvalidationAndSourceErasureAreImmediate'),
                go(content, 'TestPrivatePlaytestTailRechecksDatabaseClockAfterGrantLockWait')],
        'L08': [go(op, 'TestPrivatePlaytestReconciliationCommittedAcknowledgementLossCannotRefundAfterRevocation')],
        'L11': [go(content, 'TestPrivatePlaytestCompleteInheritedAncestorBudgetRejectsSixteenthRole'),
                go(op, 'TestCleanupActualLeaseCannotExpandDAGToIndependentInput'),
                go(op, 'TestCleanupReviewOrphanLocatorMustRecheckEntryCommittedDuringGrantWait'),
                go(op, 'TestCleanupReviewCompletedOrphanCannotBeLaunchedLater')],
    }.items():
        uncovered = {
            'A12': 'Only private ingress DAG text cleanup and committed audit metadata stability; no object storage, vector or relationship-inference deletion.',
            'A13': 'Only exact reserved-source retirement after a real abort; no delayed-queue or backup restoration exercise.',
            'A27': 'Cleanup of deliberately constructed real PostgreSQL DAG/record/profile/evidence rows; no unreferenced model disclosure, HTTP history/SSE/next-turn or TTS exercise.',
            'L08': 'Only original committed acknowledgement-loss recovery after revoke without repurchase; no unrelated-memory insertion or continued availability test.',
        }.get(scenario, '')
        preference_evidence(scenario, rows, private_playtest_scope + ' ' + uncovered)

    preset_scope = ('Full character preset authoring, immutable PostgreSQL bodies and local editor components only; '
                    'no old-project importer, private persona Runtime, media execution, production deletion, '
                    'backup recovery or full scenario certification.')
    for scenario, rows in {
        'A18': [client('a V3 original-only recovery preserves later declarations and session replacement rejects retained form callbacks')],
        'A22': [go(content, 'TestCharacterCardV3WorldAdoptionAndPlaytestCompilerExposeOnlyPublicIdentity')],
        'A23': [go(content, 'TestCharacterCardV3SameKeyFingerprintAndTwoDeviceCASPreserveDeclarations'),
                go(content, 'TestCharacterCardV3InvalidNewFieldsCannotLeavePartialDatabaseRows'),
                client('complete preset saves exact false empty and multiple styles while invalid drafts and duplicate style keys block dispatch'),
                client('workspace navigation keeps the same role editor mounted but hidden and inert while invalid drafts remain blocked')],
        'A24': [go(content, 'TestCharacterCardV3OwnerRLSAndErasureCannotRestoreSourceDeclarations')],
        'L01': [go(content, 'TestCharacterCardV3DatabasePreservesEightFieldsHistoryAndOriginalAfterCommitKnowledgeLoss'),
                client('old V1 V2 reads edits and UNKNOWN remain their exact wire format until explicit base preset adoption')],
    }.items():
        preference_evidence(scenario, rows, preset_scope)

    import_scope = ('Local bounded single-character source conversion, explicit new-draft adoption and client fences only; '
                    'no source archive persistence, full legacy story execution, real media/provider operations, '
                    'production import, physical device or full scenario certification.')
    for scenario, rows in {
        'A18': [client('asynchronous import hashing rechecks edits selection cancellation and account ownership'),
                client('adoption completion cannot restore a private report after a synchronous account switch or disposal listener'),
                client('body retirement clears imported source and reports while preserving existing erased-metadata behavior'),
                client('account replacement disposal and forbidden-body changes clear private sources before late file completion')],
        'A23': [client('all five explicit formats create independent V3 local candidates and preserve source identity'),
                client('Wishhh flat retains all eight independent V3 values and exact Unicode style keys'),
                client('all unknown, story and system leaves retain exact raw pointers without extensions dumping'),
                client('independent body and request budgets stay strict even beneath the source preview limit'),
                client('keeps decoded duplicate keys distinct from prototype setters and RFC6901 escapes the reported path'),
                client('rejects ancestor pointer amplification before admitting the next array descendant'),
                client('paste rejects oversized UTF-16 input without retaining or truncating it while exact-limit input remains inspectable')],
        'L01': [client('UNKNOWN saving reading disposal and account replacement cannot adopt an imported draft')],
    }.items():
        preference_evidence(scenario, rows, import_scope)

    performance_scope = ('S1/S2A versioned model-policy configuration, pure decisions, real PostgreSQL catalog/HTTP guards and scoped client components only; '
                         'no purchased subscription, customer quota settlement, provider dispatch/failover, paid-model execution, '
                         'actual half-open lease or full scenario certification.')
    for scenario, rows in {
        'A23': [go(op, 'TestPerformancePolicyCatalogConcurrentCASAndOriginalKeyConflict'),
                go(op, 'TestPerformancePolicyCatalogExactHistoryAndCanonicalIdentities'),
                go(op, 'TestPerformancePolicyCatalogRejectsPartialAndIncorrectIdentity'),
                go(op, 'TestPerformancePolicyHTTPPublishesAndRecoversExactHistoricalOriginal'),
                go(op, 'TestPerformancePolicyHTTPConcurrentCASHasOneWinnerAndRevocationDenies'),
                go(op, 'TestPerformancePolicyHTTPIndependentRawAndCanonicalBudgets'),
                go('internal/operations/domain', 'TestPerformancePolicyRejectsEveryCollectionAndNullableReferenceMismatch'),
                go('internal/operations/domain', 'TestPerformanceRouteKeepsThreeTextAndThreeTTSModelsIndependent'),
                client('performance policy verifies current snapshot hash and exact strong tag'),
                client('performance policy update binds exact predecessor without substituting current head')],
        'A24': [go(op, 'TestPerformancePolicyCatalogCurrentOperatorScopeAndRevocation'),
                go(op, 'TestPerformancePolicyCatalogTenantReadAndOperatorOwnedOriginals'),
                go(op, 'TestPerformancePolicyCatalogImmutableRowsAndRestrictedRoles'),
                go(op, 'TestPerformancePolicyHTTPRequiresOperatorAndCurrentWriterContinuity'),
                go(op, 'TestPerformancePolicyHTTPDeferredExpiryMapsKnownRollbackToUnauthorized'),
                go(op, 'TestPerformancePolicyHTTPSameTenantOperatorsShareCurrentButNotOriginals'),
                go('internal/identity/adapters/postgres', 'TestDevelopmentOperatorResumeRejectsEveryAuthorityMutationWithoutWrites'),
                go('internal/operations/transport/http', 'TestCanonicalRoleDeclarationDrivesAuthenticationForNewOperation'),
                client('performance original read binds its owner while current policy may have another publisher'),
                client('performance policy proof decoding freezes caller bytes before asynchronous hashing')],
        'L01': [go(op, 'TestPerformancePolicyHTTPActualLostCommitReplyRecoversWithoutRepublishing'),
                client('performance policy original absence is one closed read result and never a write proof')],
    }.items():
        preference_evidence(scenario, rows, performance_scope)

    account_scope = ('S2B account/catalog/preference components only; no actual model dispatch, provider cost, '
                     'payment purchase, diamond capture, hard-quota enforcement or full scenario acceptance.')
    for scenario, rows in {
        'A18': [client('player performance unknown outcome only checks the exact original and not-located never unlocks writes'),
                client('player performance predispatch guards stop synchronous account replacement and disposal'),
                client('player performance forbidden clears account bodies and late old-account replies remain hidden'),
                client('player performance edits during fingerprinting cancel dispatch without an original or automatic retry'),
                client('performance account API session replacement and late authorization failures never admit obsolete private data'),
                client('entitlement session replacement clears privileged state and late 401 never erases successor'),
                client('entitlement synchronous original-frame session replacement prevents write dispatch')],
        'A22': [go(op, 'TestCustomerPerformanceHTTPPrivatePolicyChangeLeavesPublicCatalogIdentical'),
                client('player performance saving choices never rewrites a pending story quote or sends a turn')],
        'A23': [go(op, 'TestCustomerPerformanceHTTPConcurrentPreferenceCASHasOneWinner'),
                go(op, 'TestCustomerPerformanceHTTPGrantSwitchRevokeAndHistoricalRecovery'),
                client('player performance conflict keeps local choices until current snapshot adoption is acknowledged'),
                client('entitlement grant freezes exact actor source policy request key and returns immutable event receipt'),
                client('entitlement known conflict clears only attempted original and retains raw fields for explicit review'),
                client('entitlement source reads detach stale metadata and reject a regressed current policy without clearing local drafts')],
        'A24': [go(op, 'TestCustomerPerformanceHTTPDeferredActorExpiryIsKnownRollbackUnauthorized'),
                go('cmd/api', 'TestDevelopmentEntitlementFixturesRequireDedicatedExplicitCurrentFlag'),
                client('performance account request and original scope fields are closed mandatory and literal'),
                client('performance account located receipts bind exact predecessor actor target scope and captured request'),
                client('performance account pure hashes separate tenant and region without changing public catalog identity'),
                client('performance account fixture flag-off preserves historical preferences while unrestricted nonchat stays independent')],
        'L01': [go(op, 'TestCustomerPerformanceHTTPRealLostCommitReplyRecoversWithoutNewPreference'),
                go(op, 'TestCustomerPerformanceHTTPEmptyCatalogReadOnlyAndExactClearRecovery'),
                client('performance account original recovery recomputes requests rather than trusting matching forged query fingerprints'),
                client('performance account virtual zero predecessor cannot invent a nonempty content hash even with a recomputed tag and query')],
    }.items():
        preference_evidence(scenario, rows, account_scope)

    quote_scope = ('S2C D0 durable quote/metadata/authorized usage-read components only; no accepted '
                   'turn from a quote, wallet/quota reservation, provider dispatch, payments, or full scenario certification.')
    for scenario, rows in {
        'A01': [go(op, 'TestPerformanceRetailQuoteHTTPTwentyConcurrentSameKeysCreateOneQuote')],
        'A02': [go(op, 'TestPerformanceRetailQuoteHTTPPlayerResolvesActualWorldAndCannotReuseAuthorFamily')],
        'A18': [client('performance quote session replacement fences late response before any proof is adopted'),
                client('performance quote receipt binds quote identity scope family strong tag and the captured full request')],
        'A22': [go(op, 'TestPerformanceRetailQuoteHTTPAuthorOnlyFreeQuoteNoFundingAndExactHistoricalOriginal'),
                go(op, 'TestPerformanceRetailQuoteHTTPSavedSourcesStayBoundAndErasureDoesNotRestoreBodies'),
                go('internal/operations/application/facade', 'TestPerformanceQuoteApprovalORWitnessUsesEnabledActiveMode')],
        'A24': [go('internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageActualAuthorAndWorldPlayerKeepTrustedContext'),
                go('internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageUnauthorizedReaderCannotReceiveHiddenZero'),
                go('internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageNoRuntimeDiscoveryOrPublicPrivilege'),
                go('internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageRawCommandRoleCannotBeBorrowed'),
                go('internal/commerce/adapters/postgres', 'TestPerformanceQuoteStorageRawSourceLocksBlockRealPeerMutations')],
        'L01': [go(op, 'TestPerformanceRetailQuoteHTTPRealLostCommitReplyIsUnknownWithoutProbeOrResend'),
                go(op, 'TestPerformanceRetailQuoteHTTPMissingUsageBackendFailsClosedButOriginalStillReads'),
                client('performance quote original reconstructs fingerprint instead of trusting a matching forged caller query'),
                client('performance quote not located metadata is closed read only absence rather than retry authority'),
                client('performance quote finite unknown outcome problem is sanitized and never resubmits original write')],
    }.items():
        preference_evidence(scenario, rows, quote_scope)

    for evidence in planned['U03']:
        evidence['scope'] = 'Explicit account preference components only; no next AI turn, asynchronous profile learning or full U03 acceptance.'
    for rows in planned.values():
        for row in rows:
            row['evidenceLevel'] = 'COMPONENT_ONLY'
            row['certifiesFullScenario'] = False
    return planned


def verify_planned_client_evidence(record: dict) -> dict:
    """A passing client suite must locate every planned leaf exactly once."""
    if record.get('name') != 'client-behavior' or record.get('status') != 'PASS':
        return record
    required = {item['test'] for row in planned_evidence().values() for item in row
                if item['component'] == 'client-behavior'}
    actual = Counter(case.get('test') for case in record.get('testResult', {}).get('cases', [])
                     if case.get('status') == 'PASS')
    missing = sorted(name for name in required if actual[name] == 0)
    ambiguous = sorted(name for name in required if actual[name] > 1)
    valid = not missing and not ambiguous
    result = dict(record, clientMapping={
        'status': 'PASS' if valid else 'FAIL', 'plannedUniqueCases': len(required),
        'matchedUniqueCases': sum(actual[name] == 1 for name in required),
        'missingNames': missing, 'ambiguousNames': ambiguous})
    if not valid:
        result.update(status='FAIL', reason='Planned client evidence must match exactly one passing JUnit leaf per name')
    return result


def acceptance_matrix(root: Path, steps: list[dict]) -> dict:
    baseline = root / 'outputs/DreamEcho-Architecture-20261030'
    original = json.loads((baseline / 'verification/acceptance-matrix-round-01.json').read_text('utf-8'))
    expected = {f'A{x:02}' for x in range(1, 30)} | {f'P{x:02}' for x in range(1, 9)} | \
               {f'U{x:02}' for x in range(1, 11)} | {f'L{x:02}' for x in range(1, 13)}
    if len(original['cases']) != 59 or {c['id'] for c in original['cases']} != expected:
        raise ValueError('frozen acceptance inventory is not the exact 59 distinct scenarios')
    plan = planned_evidence()
    if set(plan) != expected:
        raise ValueError('D1 component coverage inventory is incomplete')
    if any(row.get('evidenceLevel') != 'COMPONENT_ONLY' or row.get('certifiesFullScenario') is not False
           for rows in plan.values() for row in rows):
        raise ValueError('D1 component evidence cannot certify full acceptance')
    evidence = []
    for step in steps:
        for case in step.get('testResult', {}).get('cases', []):
            evidence.append(dict(case, component=step['name'], log=step.get('log'), logSha256=step.get('logSha256'),
                                 evidenceLog=step.get('testResult', {}).get('evidenceLog'),
                                 evidenceLogSha256=step.get('testResult', {}).get('evidenceLogSha256')))
    cases = []
    for old in original['cases']:
        raw = plain_path(root, baseline / old['source']).read_bytes()
        if hashlib.sha256(raw).hexdigest() != old['source_sha256']:
            raise ValueError('acceptance scenario source no longer matches its frozen hash')
        attached = []
        for proposed in plan[old['id']]:
            found = [e for e in evidence if e['component'] == proposed['component'] and e.get('test') == proposed['test']
                     and ('package' not in proposed or e.get('package') == proposed['package'])]
            attached.extend(found)
        cases.append({'id': old['id'], 'source': old['source'], 'sourceSha256': old['source_sha256'],
                      'scenario': old['scenario'], 'runtimeStatus': 'NOT_RUN',
                      'coverage': 'PARTIAL_COMPONENT_ONLY' if any(e['status'] == 'PASS' for e in attached) else 'NONE',
                      'plannedEvidence': plan[old['id']], 'executedComponentEvidence': attached,
                      'nextTest': old['next_test']})
    return {'schemaVersion': '1', 'stage': 'D1_COMPONENT_EVIDENCE_NOT_FULL_ACCEPTANCE', 'total': 59,
            'runtimePass': 0, 'runtimeFail': 0, 'runtimeNotRun': 59,
            'rule': 'Exact executed test identities and immutable logs are component evidence only. No A/P/U/L scenario is promoted from a name match, a schema, a mocked database, or a subset of its requirements.',
            'cases': cases}


def write_json(path: Path, value: object, *, exclusive: bool) -> None:
    with path.open('x' if exclusive else 'w', encoding='utf-8', newline='\n') as stream:
        json.dump(value, stream, ensure_ascii=False, indent=2)
        stream.write('\n')


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--static-only', action='store_true')
    parser.add_argument('--output', type=Path, default=ROOT / 'outputs/dreamecho-d1/verification/top-level')
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument('--with-d0', action='store_true')
    mode.add_argument('--run-suite', choices=('runtime', 'd1-tooling'), help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.run_suite:
        return run_suite(args.run_suite)
    d0_plan = d0.command_plan(ROOT, sys.executable)
    if args.with_d0 and tuple(d0_plan) != tuple(name for name, _ in D0_STEPS):
        parser.error('D0 check inventory differs from the shared gate plan')
    try:
        destination = validate_output(ROOT, args.output)
    except ValueError as exc:
        parser.error(str(exc))
    invocation = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%S') + '_' + uuid.uuid4().hex[:10]
    output = validate_output(ROOT, destination / 'runs' / invocation)
    output.mkdir(parents=True, exist_ok=False)
    environment = dict(os.environ, PYTHONUTF8='1', PYTHONDONTWRITEBYTECODE='1',
                       GOCACHE=str(ROOT / 'work/d0-go-cache'), GOMODCACHE=str(ROOT / 'work/d0-go-mod-cache'))
    before = source_inventory(ROOT)
    write_json(output / 'source-before.json', before, exclusive=True)
    steps = []
    for record in run_non_database_steps(command_plan(ROOT, sys.executable), ROOT, output, environment):
        if 'log' in record:
            record['log'] = (output / record['log']).relative_to(ROOT).as_posix()
        steps.append(record)
        print(record['name'] + ': ' + record['status'], flush=True)
    blocking_steps = [record['name'] for record in steps if record['status'] == 'FAIL']
    d0_storage_record = None
    for step in (Step('postgres-storage', d0_plan['postgresql'], 'unittest-legacy'),
                 Step('postgres-core', (sys.executable, 'scripts/dreamecho_core_matrix.py', '--allow-disposable-database'), 'core', MATRIX_TIMEOUT_SECONDS)):
        if (step.name == 'postgres-storage' and args.with_d0 and blocking_steps
                and not args.static_only and environment.get('DREAMECHO_TEST_DATABASE_URL')):
            d0_storage_record = run_step(step, ROOT, output, environment)
            d0_storage_record['log'] = (output / d0_storage_record['log']).relative_to(ROOT).as_posix()
        if blocking_steps:
            record = {'name': step.name, 'status': 'NOT_RUN',
                      'reason': 'non-database prerequisite checks failed',
                      'reasonCode': 'PREREQUISITE_FAILED', 'blockingSteps': blocking_steps,
                      'executionStarted': False}
        elif args.static_only or not environment.get('DREAMECHO_TEST_DATABASE_URL'):
            record = {'name': step.name, 'status': 'NOT_RUN',
                      'reason': 'explicit static-only mode' if args.static_only else 'dedicated loopback database environment is missing'}
        else:
            record = run_step(step, ROOT, output, environment)
            record['log'] = (output / record['log']).relative_to(ROOT).as_posix()
        steps.append(record)
        print(step.name + ': ' + record['status'], flush=True)
    after = source_inventory(ROOT)
    write_json(output / 'source-after.json', after, exclusive=True)
    stable = before['sha256'] == after['sha256']
    manifest = ROOT / 'contracts/build-manifest.json'
    summary = {'schemaVersion': '1', 'stage': 'D1_ENGINEERING_GATE', 'deliveryScope': 'D1_WEB_PORTRAIT', 'nativeExecution': 'NOT_RUN_DEFERRED', 'physicalPhoneExecution': 'NOT_RUN', 'invocationId': invocation,
               'status': aggregate_status(steps, before['sha256'], after['sha256']),
               'reportDirectory': output.relative_to(ROOT).as_posix(),
               'verifiedAt': datetime.now(timezone.utc).isoformat().replace('+00:00', 'Z'),
               'contractBuildId': json.loads(manifest.read_text('utf-8'))['buildId'] if manifest.exists() else None,
               'sourceStable': stable, 'sourceBeforeSha256': before['sha256'], 'sourceAfterSha256': after['sha256'],
               'steps': steps,
               'limits': ['PASS covers these engineering checks, not the 59 full acceptance scenarios.',
                          'Separately provisioned acceptance harnesses compile here and require their explicit invocation for runtime evidence.',
                          'Deterministic local provider fixtures do not prove model quality or paid-provider accounting.',
                          'Native device lifecycle, actual TTS/media purge, primary failover/backup recovery, pgvector recall and tail latency remain separately unverified.',
                          'Source mutation during a run fails the gate; rerun after all writers freeze.']}
    matrix = acceptance_matrix(ROOT, steps)
    write_json(output / 'summary.json', summary, exclusive=True)
    write_json(output / 'acceptance-59.json', matrix, exclusive=True)
    # Latest pointers may change; all evidence under runs/ remains immutable.
    write_json(destination / 'summary.json', summary, exclusive=False)
    write_json(destination / 'acceptance-59.json', matrix, exclusive=False)
    if args.with_d0:
        d0_root = d0.validate_output(ROOT, ROOT / 'outputs/dreamecho-d0/verification')
        d0_run = d0.validate_output(ROOT, d0_root / 'runs' / invocation)
        d0_run.mkdir(parents=True, exist_ok=False)
        by_name = {step['name']: step for step in steps}
        d0_steps = [dict(d0_storage_record if name == 'postgresql' and d0_storage_record is not None
                         else by_name[shared], name=name) for name, shared in D0_STEPS]
        d0_status = aggregate_status(d0_steps, before['sha256'], after['sha256'])
        d0.write_reports(ROOT, d0_root, d0_run, invocation, d0_steps, d0_status,
                         shared_execution={'reportDirectory': summary['reportDirectory'],
                                           'sourceBeforeSha256': before['sha256'],
                                           'sourceAfterSha256': after['sha256']})
    print('DREAMECHO_D1_RESULT=' + json.dumps({'status': summary['status'], 'reportDirectory': summary['reportDirectory'],
                                              'sourceStable': stable}), flush=True)
    return EXIT_STATUS[summary['status']]


if __name__ == '__main__':
    raise SystemExit(main())
