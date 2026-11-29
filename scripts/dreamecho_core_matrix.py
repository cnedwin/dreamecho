#!/usr/bin/env python3
"""Run the complete Core inventory in independently owned disposable databases.

Compilation discovers the partition only. PASS requires actual run/pass events for
every discovered case, all mandatory cases, and certain cleanup of all databases.
The existing Core runner retains its 420s process and 390s package limits.
"""
from __future__ import annotations

import argparse
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import re
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts import dreamecho_core_check as core
from scripts.dreamecho_tool_environment import child_environment

# Fixed RE2-compatible, disjoint partitions keep the heavy PostgreSQL names
# separate. Prefix complements cover short names and non-ASCII suffixes too.
# Image and PrivatePersona fixtures need their own package budget.
SHARD_NAMES = ('core', 'ap', 'a_other', 'b', 'c_other', 'd_o', 'i', 'f_profile',
               'f_scope', 'f_other', 'private_persona', 'pri', 'p_other', 'remaining')
SHARD_PATTERNS = (r'^(Test|Example|Fuzz)Core.*',
                  r'^(Test|Example|Fuzz)Ap.*',
                  r'^(Test|Example|Fuzz)A($|[^p].*)',
                  r'^(Test|Example|Fuzz)B.*',
                  r'^(Test|Example|Fuzz)C($|[^o].*|o($|[^r].*|r($|[^e].*)))',
                  r'^(Test|Example|Fuzz)[DEG-HJ-O].*',
                  r'^(Test|Example|Fuzz)I.*',
                  r'^(Test|Example|Fuzz)ForkP.*',
                  r'^(Test|Example|Fuzz)ForkS.*',
                  r'^(Test|Example|Fuzz)F($|[^o].*|o($|[^r].*|r($|[^k].*|k($|[^PS].*))))',
                  r'^(Test|Example|Fuzz)PrivatePe.*',
                  r'^(Test|Example|Fuzz)Pri($|[^v].*|v($|[^a].*)|va($|[^t].*)|vat($|[^e].*)|'
                  r'vate($|[^P].*)|vateP($|[^e].*))',
                  r'^(Test|Example|Fuzz)P($|[^r].*|r($|[^i].*))',
                  r'^(Test|Example|Fuzz)($|[^A-P].*)')
MAX_CONCURRENT_SHARDS = 2
MAX_GO_LOG_BYTES = 134217728
MAX_SUMMARY_BYTES = 1048576
MAX_STDOUT_BYTES = 4194304
MAX_INVENTORY_BYTES = 8388608
DISCOVERY_TIMEOUT_SECONDS = 20
# Discovery plus every scheduler wave, bounded fallback-cleanup waves, and
# a final evidence/termination margin. Inner Go limits remain 420/390 seconds.
SHARD_WRAPPER_TIMEOUT_SECONDS = 425
FALLBACK_CLEANUP_TIMEOUT_SECONDS = 15
# Database creation and drops affect the shared checkpointer. Keep the
# transaction-sensitive fixture families away from concurrent shard lifecycle.
ISOLATED_SHARDS = ('private_persona', 'b', 'f_profile', 'f_scope')
SCHEDULER_WAVES = ((len(SHARD_NAMES) - len(ISOLATED_SHARDS) + MAX_CONCURRENT_SHARDS - 1) // MAX_CONCURRENT_SHARDS) + len(ISOLATED_SHARDS)
MATRIX_TIMEOUT_SECONDS = (DISCOVERY_TIMEOUT_SECONDS + SCHEDULER_WAVES *
                          (SHARD_WRAPPER_TIMEOUT_SECONDS + FALLBACK_CLEANUP_TIMEOUT_SECONDS) + 15)
MATRIX_KIND = 'dreamecho.core.matrix.v1'
MARKER = 'DREAMECHO_CORE_RESULT='
EVIDENCE_TREE = Path('outputs/dreamecho-d1/verification/core')


def _hash(raw: bytes) -> str:
    return 'sha256:' + hashlib.sha256(raw).hexdigest()


def _fail(reason: str, **extra) -> dict:
    return dict(status='FAIL', testsRun=0, subtests=0, skipped=0, cases=[], reason=reason, **extra)


def _integer(value) -> bool:
    return type(value) is int and value >= 0


def _path(root: Path, relative: str, tree: Path) -> Path:
    if not isinstance(relative, str) or not relative or '\\' in relative:
        raise ValueError('invalid evidence path')
    candidate = Path(relative)
    if candidate.is_absolute() or any(part in ('.', '..') for part in relative.split('/')):
        raise ValueError('noncanonical evidence path')
    result = core.plain_path(root, root / candidate)
    if not result.is_relative_to(root / tree) or result == root / tree:
        raise ValueError('evidence escaped dedicated tree')
    return result


def _read(path: Path, limit: int) -> bytes:
    # Check before allocation; the additional byte also detects growth races.
    if not path.is_file() or path.stat().st_size > limit:
        raise ValueError('missing or oversized evidence')
    with path.open('rb') as stream:
        raw = stream.read(limit + 1)
    if len(raw) > limit:
        raise ValueError('evidence grew beyond budget')
    return raw


def _marker(text: str) -> dict:
    if not isinstance(text, str) or len(text.encode('utf-8')) > MAX_STDOUT_BYTES:
        raise ValueError('oversized child output')
    values = [line[len(MARKER):] for line in text.splitlines() if line.startswith(MARKER)]
    if len(values) != 1:
        raise ValueError('missing or duplicate result marker')
    value = json.loads(values[0])
    if not isinstance(value, dict):
        raise ValueError('invalid result marker')
    return value


def partition_inventory(records) -> dict[str, set[tuple[str, str]]]:
    result = {name: set() for name in SHARD_NAMES}
    seen = set()
    for record in records:
        if not isinstance(record, (tuple, list)) or len(record) != 2:
            raise ValueError('invalid compiled identity')
        package, test = record
        if not isinstance(package, str) or not package or not isinstance(test, str) or \
                not test or '/' in test or not re.fullmatch(r'(Test|Example|Fuzz)\w*', test):
            raise ValueError('invalid compiled top-level identity')
        key = (package, test)
        matches = [name for name, pattern in zip(SHARD_NAMES, SHARD_PATTERNS) if re.search(pattern, test)]
        if key in seen or len(matches) != 1:
            raise ValueError('duplicate or nonpartitioned compiled identity')
        seen.add(key)
        result[matches[0]].add(key)
    if not seen:
        raise ValueError('compiled inventory is empty')
    return result


def analyze_go_events(raw: bytes, required: set[tuple[str, str]],
                      expected: set[tuple[str, str]] | None = None) -> dict:
    """Validate actual events; a compiled declaration or package PASS is insufficient."""
    return _analyze_go_events(raw, required, expected, allow_test_failures=False)


def _analyze_go_events(raw: bytes, required: set[tuple[str, str]],
                       expected: set[tuple[str, str]] | None, *, allow_test_failures: bool) -> dict:
    if not isinstance(raw, bytes) or len(raw) > 2 * MAX_GO_LOG_BYTES:
        return _fail('Go event log exceeds the bounded reader')
    started, done, package_pass, package_skip, package_fail = set(), {}, set(), set(), set()
    failed_tests = []
    bad = False
    try:
        for line in raw.decode('utf-8', errors='strict').splitlines():
            row = json.loads(line)
            if not isinstance(row, dict) or not isinstance(row.get('Package'), str) or not row['Package']:
                raise ValueError('invalid Go event')
            package, test, action = row['Package'], row.get('Test'), row.get('Action')
            if not isinstance(action, str):
                raise ValueError('invalid Go action')
            if action == 'fail':
                failed_tests.append(test or package)
            if test is None or test == '':
                if action == 'pass':
                    package_pass.add(package)
                elif action == 'skip':
                    # go test emits package-level skip for packages with no test
                    # files. An actual skipped Test/Example/Fuzz still fails.
                    package_skip.add(package)
                elif action == 'fail':
                    package_fail.add(package)
                    bad |= not allow_test_failures
                continue
            if not isinstance(test, str):
                raise ValueError('invalid Go test identity')
            key = (package, test)
            if action == 'run':
                if key in started:
                    bad = True
                started.add(key)
            elif action in ('pass', 'fail', 'skip'):
                if key not in started or key in done:
                    bad = True
                if action == 'skip':
                    bad = True
                done[key] = 'PASS' if action == 'pass' else 'FAIL'
        cases = [{'id': p + '::' + t, 'package': p, 'test': t, 'status': status}
                 for (p, t), status in sorted(done.items())]
        actual = {key for key in done if '/' not in key[1]}
        present = {key for key, value in done.items() if value == 'PASS'}
        missing = required - present
        failed_packages = {package for (package, _), value in done.items() if value == 'FAIL'}
        if bad or not actual or started != set(done) or missing or \
                (not allow_test_failures and bool(failed_packages)) or \
                (allow_test_failures and package_fail != failed_packages) or \
                bool(package_pass & package_fail) or \
                any(package not in package_pass | package_fail or package in package_skip for package, _ in started) or \
                (expected is not None and actual != expected):
            return _fail('Actual Go execution is incomplete, duplicated, skipped, or outside its compiled partition',
                         missingRequiredCases=[p + '::' + t for p, t in sorted(missing)])
        return {'status': 'FAIL' if failed_packages else 'PASS', 'testsRun': len(actual),
                'subtests': len(cases) - len(actual), 'skipped': 0, 'cases': cases,
                'failedTests': failed_tests}
    except (ValueError, TypeError, UnicodeError):
        return _fail('Malformed actual Go JSON events')


def read_child_evidence(root: Path, text: str, code: int) -> dict:
    return _read_child_evidence(root, text, code, allow_failed=False)


def _read_child_evidence(root: Path, text: str, code: int, *, allow_failed: bool) -> dict:
    try:
        report = _marker(text)
        expected_status = {0: 'PASS', 1: 'FAIL'}.get(code) if type(code) is int else None
        if expected_status is None or (not allow_failed and code != 0) or report.get('status') != expected_status or \
                type(report.get('exitCode')) is not int or report['exitCode'] != code or \
                type(report.get('childExitCode')) is not int or report['childExitCode'] != code or \
                report.get('failureKind') is not None or report.get('timedOut') is not False or \
                report.get('processTreeStopped') is not True or report.get('executionComplete') is not True or \
                report.get('incompleteTests') != [] or not isinstance(report.get('failedTests'), list) or \
                report.get('processTimeoutSeconds') != core.CORE_PROCESS_TIMEOUT_SECONDS or \
                report.get('goPackageTimeoutSeconds') != core.CORE_GO_PACKAGE_TIMEOUT_SECONDS:
            raise ValueError('incomplete or timed-out child')
        cleanup = report.get('cleanup')
        if not isinstance(cleanup, dict) or cleanup.get('cleanupUncertain') is not False or \
                cleanup.get('parentDropped') is not True or cleanup.get('issues') != [] or \
                any(not _integer(cleanup.get(key, 0)) for key in ('droppedChildren', 'alreadyAbsentChildren')):
            raise ValueError('owned cleanup is not certain')
        directory = _path(root, report['reportDirectory'], EVIDENCE_TREE)
        raw = _read(core.plain_path(root, directory / 'go-test.jsonl'), MAX_GO_LOG_BYTES)
        summary_raw = _read(core.plain_path(root, directory / 'summary.json'), MAX_SUMMARY_BYTES)
        if json.loads(summary_raw) != report or report.get('logSha256') != _hash(raw):
            raise ValueError('child summary does not bind actual log')
        parsed = _analyze_go_events(raw, set(), None, allow_test_failures=allow_failed)
        if parsed['status'] != expected_status or not parsed.get('cases') or \
                parsed.get('failedTests') != report['failedTests'] or any(not _integer(report.get(key)) for key in
                                          ('topLevelTests', 'subtests', 'skipped', 'databaseVersion')) or \
                report['topLevelTests'] != parsed['testsRun'] or report['subtests'] != parsed['subtests'] or \
                report['skipped'] != 0 or report['databaseVersion'] < 170000:
            raise ValueError('child counts contradict actual execution')
        return dict(parsed, report=report, raw=raw, summarySha256=_hash(summary_raw), executionVerified=True)
    except (OSError, ValueError, TypeError, KeyError, UnicodeError):
        return _fail('Child execution, bounded evidence, or owned cleanup could not be verified')


def _ownership(value: dict, root: Path) -> dict:
    if not isinstance(value, dict) or not re.fullmatch(r'dreamecho_d1_core_[0-9a-f]{32}', value.get('databaseName', '')) or \
            not _integer(value.get('databaseOID')) or not value['databaseOID'] or \
            not _integer(value.get('ownerOID')) or not value['ownerOID'] or \
            not re.fullmatch(r'[0-9a-f]{64}', value.get('nonce', '')):
        raise ValueError('invalid actual ownership receipt')
    registry = _path(root, value['fixtureRegistry'], Path('work/core-fixture-receipts'))
    if registry.name != value['databaseName']:
        raise ValueError('ownership registry mismatch')
    return value


def _read_ownership(root: Path, path: Path, expected: dict, report_directory: str) -> dict:
    path = core.plain_path(root, path)
    if not path.is_relative_to(root / 'work/core-matrix-control') or path.suffix != '.json':
        raise ValueError('ownership receipt escaped its dedicated tree')
    observed = json.loads(_read(path, MAX_SUMMARY_BYTES))
    owner = _ownership(observed, root)
    if owner != expected or owner.get('phase') != 'go_running' or owner.get('reportDirectory') != report_directory:
        raise ValueError('actual database ownership is not bound to this child report')
    return owner


def read_child_cleanup_evidence(root: Path, text: str, code: int,
                                ownership_path: Path, ownership: dict) -> dict:
    """Verify cleanup only; a failed test remains unusable as matrix success."""
    evidence = _read_child_evidence(root, text, code, allow_failed=True)
    try:
        if evidence.get('executionVerified') is not True:
            raise ValueError('child execution proof was not completely verified')
        owner = _read_ownership(root, ownership_path, ownership, evidence['report']['reportDirectory'])
        return {'status': 'PASS', 'testStatus': evidence['status'], 'cleanup': evidence['report']['cleanup'],
                'ownership': owner}
    except (OSError, ValueError, TypeError, KeyError, UnicodeError):
        return _fail('Actual child cleanup and ownership proof could not be completely verified')


def read_matrix_evidence(root: Path, text: str, code: int) -> dict:
    try:
        report = _marker(text)
        if type(code) is not int or code != 0 or report.get('status') != 'PASS' or report.get('kind') != MATRIX_KIND:
            raise ValueError('matrix did not pass')
        directory = _path(root, report['reportDirectory'], EVIDENCE_TREE)
        if json.loads(_read(core.plain_path(root, directory / 'summary.json'), MAX_SUMMARY_BYTES)) != report:
            raise ValueError('matrix marker differs from immutable summary')
        inventory_path = _path(root, report['inventoryFile'], EVIDENCE_TREE)
        inventory_raw = _read(inventory_path, MAX_INVENTORY_BYTES)
        inventory = json.loads(inventory_raw)
        if inventory_path.parent != directory or report.get('inventorySha256') != _hash(inventory_raw) or \
                not isinstance(inventory, list):
            raise ValueError('compiled inventory proof mismatch')
        parts = partition_inventory(inventory)
        if any(not parts[name] for name in SHARD_NAMES):
            raise ValueError('compiled inventory has an empty shard')
        compiled_path = _path(root, report['compiledInventoryLog'], EVIDENCE_TREE)
        compiled_raw = _read(compiled_path, MAX_GO_LOG_BYTES)
        if compiled_path.parent != directory or report.get('compiledInventoryLogSha256') != _hash(compiled_raw) or \
                _parse_compiled_inventory(compiled_raw) != set().union(*parts.values()):
            raise ValueError('inventory is not the complete actual compiled declaration log')
        if not isinstance(report.get('children'), list) or len(report['children']) != len(SHARD_NAMES):
            raise ValueError('matrix needs every fixed independent child')
        merged, databases, oids, versions, cleanup, control_parent = b'', set(), set(), set(), [], None
        for index, item in enumerate(report['children']):
            if item.get('name') != SHARD_NAMES[index] or item.get('pattern') != SHARD_PATTERNS[index]:
                raise ValueError('wrong fixed shard')
            if item.get('runnerProcess') != {'exitCode': 0, 'timedOut': False, 'processTreeStopped': True,
                                             'failureKind': None, 'timeoutSeconds': SHARD_WRAPPER_TIMEOUT_SECONDS}:
                raise ValueError('outer owned shard process was not certainly completed')
            stdout_path = _path(root, item['stdoutLog'], EVIDENCE_TREE)
            if stdout_path.parent != directory:
                raise ValueError('child stdout escaped this matrix')
            stdout_raw = _read(stdout_path, MAX_STDOUT_BYTES)
            child = read_child_evidence(root, stdout_raw.decode('utf-8'), 0)
            if child['status'] != 'PASS' or item.get('reportDirectory') != child['report']['reportDirectory'] or \
                    item.get('reportSha256') != child['summarySha256'] or item.get('stdoutSha256') != _hash(stdout_raw) or \
                    analyze_go_events(child['raw'], set(), parts[item['name']])['status'] != 'PASS':
                raise ValueError('child proof or partition mismatch')
            owner = _ownership(item['ownership'], root)
            owner_path = _path(root, item['ownershipFile'], Path('work/core-matrix-control'))
            owner_raw = _read(owner_path, MAX_SUMMARY_BYTES)
            if owner_path.name != item['name'] + '.json' or \
                    (control_parent is not None and control_parent != owner_path.parent) or \
                    item.get('ownershipSha256') != _hash(owner_raw):
                raise ValueError('actual child database observation is not bound')
            _read_ownership(root, owner_path, owner, child['report']['reportDirectory'])
            control_parent = owner_path.parent
            if owner['databaseName'] in databases or owner['databaseOID'] in oids:
                raise ValueError('children shared a business database')
            databases.add(owner['databaseName'])
            oids.add(owner['databaseOID'])
            versions.add(child['report']['databaseVersion'])
            cleanup.append(child['report']['cleanup'])
            merged += child['raw']
        raw = _read(core.plain_path(root, directory / 'go-test.jsonl'), len(SHARD_NAMES) * MAX_GO_LOG_BYTES)
        required = core.REQUIRED_CORE_TESTS
        parsed = analyze_go_events(raw, required, set().union(*parts.values()))
        if raw != merged or report.get('logSha256') != _hash(raw) or parsed['status'] != 'PASS' or \
                len(versions) != 1 or report.get('databaseVersion') not in versions or \
                report.get('topLevelTests') != parsed['testsRun'] or report.get('subtests') != parsed['subtests'] or \
                report.get('skipped') != 0 or report.get('exitCode') != 0 or \
                report.get('requiredCases') != len(required) or report.get('passedRequiredCases') != len(required) or \
                report.get('cleanup') != _combined_cleanup(cleanup):
            raise ValueError('merged actual execution does not bind complete inventory and mandatory cases')
        return dict(parsed, requiredCases=len(required), passedRequiredCases=len(required),
                    databaseVersion=report['databaseVersion'], reportDirectory=report['reportDirectory'],
                    evidenceLog=(directory / 'go-test.jsonl').relative_to(root).as_posix(),
                    evidenceLogSha256=_hash(raw), independentDatabases=len(SHARD_NAMES))
    except (OSError, ValueError, KeyError, TypeError, UnicodeError):
        return _fail('Matrix execution, complete partition, or independent cleanup proof is invalid')


def _combined_cleanup(values: list[dict]) -> dict:
    return {'cleanupUncertain': any(v.get('cleanupUncertain') is not False for v in values),
            'parentDropped': bool(values) and all(v.get('parentDropped') is True for v in values),
            'droppedChildren': sum(v.get('droppedChildren', 0) for v in values),
            'alreadyAbsentChildren': sum(v.get('alreadyAbsentChildren', 0) for v in values),
            'issues': [issue for value in values for issue in value.get('issues', [])]}


def _write_json(path: Path, value: dict | list, *, atomic: bool = False) -> None:
    raw = (json.dumps(value, ensure_ascii=True, indent=2) + '\n').encode('utf-8')
    if atomic:
        temporary = path.with_suffix('.tmp')
        with temporary.open('xb') as stream:
            stream.write(raw)
        os.replace(temporary, path)
    else:
        with path.open('xb') as stream:
            stream.write(raw)


def _child(index: int, ownership_path: Path) -> int:
    """Add ownership observations around the unchanged, independently cleaning runner."""
    original_prepare, original_run = core.prepare_plan, core.run_owned_process
    receipt = {}

    def prepare(db, root):
        name, oid, owner = db.execute('SELECT d.datname,d.oid,d.datdba FROM pg_database d WHERE d.datname=current_database()').fetchone()
        receipt.update(databaseName=name, databaseOID=oid, ownerOID=owner,
                       fixtureRegistry='work/core-fixture-receipts/' + name,
                       nonce=None, phase='before_go')
        _write_json(ownership_path, receipt, atomic=True)
        return original_prepare(db, root)

    def run(argv, cwd, environment, log, timeout):
        receipt.update(nonce=environment['DREAMECHO_CORE_FIXTURE_NONCE'], phase='go_running',
                       reportDirectory=Path(log.name).parent.relative_to(ROOT).as_posix())
        if Path(environment['DREAMECHO_CORE_FIXTURE_RECEIPTS']) != ROOT / receipt['fixtureRegistry']:
            raise ValueError('actual fixture registry mismatch')
        _write_json(ownership_path, receipt, atomic=True)
        return original_run(argv, cwd, environment, log, timeout)

    core.prepare_plan, core.run_owned_process = prepare, run
    os.environ['GOFLAGS'] = '-run=' + SHARD_PATTERNS[index]
    sys.argv = [str(Path(core.__file__)), '--allow-disposable-database']
    try:
        return core.main(integration_tags=core.CORE_ENGINEERING_TAGS)
    finally:
        core.prepare_plan, core.run_owned_process = original_prepare, original_run


def _environment() -> dict[str, str]:
    # The matrix never forwards provider/cloud secrets or a preselected business DB.
    result = child_environment(dict(os.environ), allow_database=True)
    result.update(GOCACHE=str(ROOT / 'work/d0-go-cache'), GOMODCACHE=str(ROOT / 'work/d0-go-mod-cache'),
                  GOTOOLCHAIN='local', GOPROXY='off', GOSUMDB='off')
    return result


def _parse_compiled_inventory(raw: bytes) -> set[tuple[str, str]]:
    result = []
    completed = set()
    for line in raw.decode('utf-8').splitlines():
        row = json.loads(line)
        if not isinstance(row, dict) or not isinstance(row.get('Package'), str) or row.get('Action') in ('run', 'fail'):
            raise ValueError('discovery ran tests or did not compile successfully')
        if row.get('Action') == 'pass':
            completed.add(row['Package'])
        if row.get('Action') == 'output':
            value = row.get('Output', '').removesuffix('\n').removesuffix('\r')
            if re.fullmatch(r'(Test|Example|Fuzz)\w*', value):
                result.append((row['Package'], value))
    parts = partition_inventory(result)
    if any(package not in completed for package, _ in result):
        raise ValueError('compiled package did not finish listing successfully')
    return set().union(*parts.values())


def _compiled_inventory(output: Path, environment: dict) -> set[tuple[str, str]]:
    path = output / 'compiled-inventory.jsonl'
    discovery_env = dict(environment)
    discovery_env.pop('DREAMECHO_TEST_DATABASE_URL', None)
    with path.open('xb') as log:
        process = core.run_owned_process(['go', 'test', core.CORE_ENGINEERING_TAGS, '-list=^(Test|Example|Fuzz)',
                                          '-json', './services/dreamecho-core/...'], ROOT,
                                         discovery_env, log, DISCOVERY_TIMEOUT_SECONDS)
    if process.returncode or process.timed_out or not process.tree_stopped or process.error_kind is not None:
        raise ValueError('compiled inventory discovery did not finish safely')
    return _parse_compiled_inventory(_read(core.plain_path(ROOT, path), MAX_GO_LOG_BYTES))


def _run_children(output: Path, control: Path, environment: dict) -> list[dict]:
    """Run sensitive shards sequentially after every other owned child has stopped."""
    isolated = [SHARD_NAMES.index(name) for name in ISOLATED_SHARDS]
    indices = [index for index in range(len(SHARD_NAMES)) if index not in isolated]
    results = [None] * len(SHARD_NAMES)
    with ThreadPoolExecutor(max_workers=MAX_CONCURRENT_SHARDS) as pool:
        futures = {index: pool.submit(_run_shard, index, output, control, environment) for index in indices}
        for index, future in futures.items():
            results[index] = future.result()
    if all(results[index]['process'].tree_stopped for index in indices):
        for index in isolated:
            results[index] = _run_shard(index, output, control, environment)
            if not results[index]['process'].tree_stopped:
                break
    # Preserve ownership receipts for cleanup even if isolation was unproven.
    return [result for result in results if result is not None]


def _run_shard(index: int, output: Path, control: Path, environment: dict) -> dict:
    stdout_path = output / (SHARD_NAMES[index] + '.log')
    ownership_path = control / (SHARD_NAMES[index] + '.json')
    process = core.OwnedProcessResult(1, False, False, 'matrix_child_unproven')
    try:
        with stdout_path.open('xb') as log:
            process = core.run_owned_process([sys.executable, str(Path(__file__)), '--matrix-child', str(index),
                                              '--ownership-file', str(ownership_path), '--allow-disposable-database'],
                                             ROOT, environment, log, SHARD_WRAPPER_TIMEOUT_SECONDS)
    except Exception:
        # An unproven child can never contribute PASS or authorize a guessed drop.
        pass
    raw, child, owner = b'', _fail('Missing or malformed owned child evidence'), None
    try:
        raw = _read(stdout_path, MAX_STDOUT_BYTES)
        child = read_child_evidence(ROOT, raw.decode('utf-8'), process.returncode)
        if process.timed_out or not process.tree_stopped or process.error_kind is not None:
            child = _fail('Outer owned child process did not complete certainly')
    except (OSError, ValueError, UnicodeError):
        pass
    try:
        if ownership_path.is_file():
            owner = json.loads(_read(core.plain_path(ROOT, ownership_path), MAX_SUMMARY_BYTES))
    except (OSError, ValueError, UnicodeError):
        pass
    return {'process': process, 'child': child, 'ownership': owner, 'ownershipPath': ownership_path,
            'stdoutPath': stdout_path, 'stdoutRaw': raw}


def _fallback_cleanup(result: dict, dsn: str) -> dict:
    process, owner = result['process'], result.get('ownership')
    if not process.timed_out and process.tree_stopped and process.error_kind is None:
        try:
            proof = read_child_cleanup_evidence(ROOT, result['stdoutRaw'].decode('utf-8'), process.returncode,
                                                 result['ownershipPath'], owner)
            if proof['status'] == 'PASS':
                return proof['cleanup']
        except (KeyError, UnicodeError):
            pass
    try:
        if not process.tree_stopped or not isinstance(owner, dict):
            raise ValueError('owned process or actual database identity unproven')
        if owner.get('phase') == 'before_go' and owner.get('nonce') is None:
            # The shim writes the real nonce before any Go child can launch.
            registry = _path(ROOT, owner['fixtureRegistry'], Path('work/core-fixture-receipts'))
            if list(registry.iterdir()):
                raise ValueError('unexpected child receipts before Go authorization')
            owner = dict(owner, nonce='0' * 64)
        owner = _ownership(owner, ROOT)
        return core.cleanup_owned_databases(dsn, owner['databaseName'], owner['databaseOID'], owner['ownerOID'],
                                            ROOT / owner['fixtureRegistry'], owner['nonce'],
                                            budget_seconds=FALLBACK_CLEANUP_TIMEOUT_SECONDS)
    except Exception as exc:
        return {'cleanupUncertain': True, 'parentDropped': False, 'issues': ['matrix_cleanup_' + type(exc).__name__]}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--allow-disposable-database', action='store_true')
    parser.add_argument('--matrix-child', type=int, choices=range(len(SHARD_NAMES)), help=argparse.SUPPRESS)
    parser.add_argument('--ownership-file', help=argparse.SUPPRESS)
    args = parser.parse_args()
    if not args.allow_disposable_database:
        parser.error('Explicit --allow-disposable-database is required')
    if args.matrix_child is not None:
        if not args.ownership_file:
            parser.error('Private child ownership path is required')
        ownership = core.plain_path(ROOT, Path(args.ownership_file))
        if not ownership.is_relative_to(ROOT / 'work/core-matrix-control') or ownership.exists():
            parser.error('Private child requires a fresh owned control path')
        return _child(args.matrix_child, ownership)
    if args.ownership_file:
        parser.error('Ownership file is private to a matrix child')
    started = time.monotonic()
    run_id = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%S') + '_' + uuid.uuid4().hex[:8]
    output = core.plain_path(ROOT, ROOT / EVIDENCE_TREE / ('matrix_' + run_id))
    output.mkdir(parents=True, exist_ok=False)
    control = core.plain_path(ROOT, ROOT / 'work/core-matrix-control' / run_id)
    control.mkdir(parents=True, exist_ok=False)
    report = {'kind': MATRIX_KIND, 'status': 'FAIL', 'exitCode': 1, 'topLevelTests': 0,
              'subtests': 0, 'skipped': 0, 'reportDirectory': output.relative_to(ROOT).as_posix(),
              'limits': ['Compiled names establish coverage only; actual child run/pass events establish execution.',
                         'Component checks do not establish complete product/browser/provider acceptance.']}
    results = []
    try:
        environment = _environment()
        inventory = _compiled_inventory(output, environment)
        parts = partition_inventory(sorted(inventory))
        required_top = {(package, test.split('/', 1)[0]) for package, test in core.REQUIRED_CORE_TESTS}
        if not required_top <= inventory or any(not parts[name] for name in SHARD_NAMES):
            raise ValueError('compiled inventory lacks mandatory cases or a nonempty partition')
        inventory_path = output / 'inventory.json'
        _write_json(inventory_path, sorted(inventory))
        report.update(inventoryFile=inventory_path.relative_to(ROOT).as_posix(),
                      inventorySha256=_hash(_read(inventory_path, MAX_INVENTORY_BYTES)),
                      compiledInventoryLog=(output / 'compiled-inventory.jsonl').relative_to(ROOT).as_posix(),
                      compiledInventoryLogSha256=_hash(_read(output / 'compiled-inventory.jsonl', MAX_GO_LOG_BYTES)))
        results = _run_children(output, control, environment)
        with ThreadPoolExecutor(max_workers=MAX_CONCURRENT_SHARDS) as pool:
            cleanups = list(pool.map(lambda value: _fallback_cleanup(value, environment['DREAMECHO_TEST_DATABASE_URL']), results))
        report['cleanup'] = _combined_cleanup(cleanups)
        if len(results) != len(SHARD_NAMES) or any(result['child']['status'] != 'PASS' for result in results):
            raise ValueError('one or more independent children failed')
        merged, children = b'', []
        for index, result in enumerate(results):
            owner = _ownership(result['ownership'], ROOT)
            child = result['child']
            if analyze_go_events(child['raw'], set(), parts[SHARD_NAMES[index]])['status'] != 'PASS':
                raise ValueError('actual child execution escaped its compiled partition')
            merged += child['raw']
            children.append({'name': SHARD_NAMES[index], 'pattern': SHARD_PATTERNS[index],
                             'reportDirectory': child['report']['reportDirectory'],
                             'reportSha256': child['summarySha256'],
                             'stdoutLog': result['stdoutPath'].relative_to(ROOT).as_posix(),
                             'stdoutSha256': _hash(result['stdoutRaw']), 'ownership': owner,
                             'runnerProcess': {'exitCode': result['process'].returncode,
                                               'timedOut': result['process'].timed_out,
                                               'processTreeStopped': result['process'].tree_stopped,
                                               'failureKind': result['process'].error_kind,
                                               'timeoutSeconds': SHARD_WRAPPER_TIMEOUT_SECONDS},
                             'ownershipFile': result['ownershipPath'].relative_to(ROOT).as_posix(),
                             'ownershipSha256': _hash(_read(core.plain_path(ROOT, result['ownershipPath']), MAX_SUMMARY_BYTES))})
        with (output / 'go-test.jsonl').open('xb') as stream:
            stream.write(merged)
        parsed = analyze_go_events(merged, core.REQUIRED_CORE_TESTS, inventory)
        report.update(children=children, logSha256=_hash(merged), topLevelTests=parsed['testsRun'],
                      subtests=parsed['subtests'], requiredCases=len(core.REQUIRED_CORE_TESTS),
                      passedRequiredCases=len(core.REQUIRED_CORE_TESTS),
                      databaseVersion=results[0]['child']['report']['databaseVersion'])
        if parsed['status'] != 'PASS':
            raise ValueError('merged actual execution failed strict completeness checks')
        report.update(status='PASS', exitCode=0)
    except Exception as exc:
        report.update(status='FAIL', exitCode=1, failureKind=type(exc).__name__)
    report['durationSeconds'] = round(time.monotonic() - started, 3)
    _write_json(output / 'summary.json', report)
    text = MARKER + json.dumps(report)
    if report['status'] == 'PASS' and read_matrix_evidence(ROOT, text, 0)['status'] != 'PASS':
        report.update(status='FAIL', exitCode=1, failureKind='MatrixEvidenceMismatch')
        # The initial summary was not accepted as success; retain it as evidence.
        (output / 'summary.json').rename(output / 'rejected-summary.json')
        _write_json(output / 'summary.json', report)
        text = MARKER + json.dumps(report)
    print(text, flush=True)
    return report['exitCode']


if __name__ == '__main__':
    raise SystemExit(main())
