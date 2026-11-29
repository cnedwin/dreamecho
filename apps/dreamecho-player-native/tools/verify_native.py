"""Bind actual native JVM/Views/wire verification to unchanged inputs and raw evidence.

Synthetic parser tests do not certify a native build. APK/device remain NOT_RUN.
"""
from __future__ import annotations

import argparse
from datetime import datetime, timezone
from decimal import Decimal, InvalidOperation
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import sys
import uuid
import xml.etree.ElementTree as ET

ROOT = Path(__file__).resolve().parents[3]
APP = ROOT / 'apps/dreamecho-player-native'
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_paths import plain_path
MAX_FILE_BYTES = 64 * 1024 * 1024
EXCLUDED_SOURCE_DIRS = {'build', '.gradle', '.kotlin', '__pycache__'}
COUNTERS = ('tests', 'failures', 'errors', 'skipped')
REQUIRED_WIRE_DEFINITIONS = {'ClientCapabilities', 'CreateWorldInstanceRequest', 'CreateActionQuoteRequest', 'CreateTurnRequest',
                             'ExplicitPreferenceSettingRequest', 'ProfileCorrectionRequest', 'ExplicitPreferenceSourceReadQuery', 'ExplicitPreferenceForgetRequest'}
BUILD_ENVIRONMENT_KEYS = {'PATH', 'SYSTEMROOT', 'SYSTEMDRIVE', 'WINDIR', 'TEMP', 'TMP', 'USERPROFILE',
                          'APPDATA', 'LOCALAPPDATA', 'PROGRAMDATA', 'COMSPEC', 'PATHEXT',
                          'PROCESSOR_ARCHITECTURE', 'NUMBER_OF_PROCESSORS', 'LANG', 'LC_ALL', 'TZ'}


class EvidenceError(ValueError):
    def __init__(self, code: str):
        super().__init__(code)
        self.code = code


def digest_bytes(raw: bytes) -> str:
    return 'sha256:' + hashlib.sha256(raw).hexdigest()


def build_environment(source: dict[str, str], java_home: Path, gradle_cache: Path, kotlin_cache: Path) -> dict[str, str]:
    # Offline compilation never needs caller DB, model, cloud, proxy or process
    # injection credentials. Tool/cache locations come only from explicit args.
    environment = {name: value for name, value in source.items() if name.upper() in BUILD_ENVIRONMENT_KEYS}
    environment.update(JAVA_HOME=str(java_home.resolve()), GRADLE_USER_HOME=str(gradle_cache.resolve()),
                       DREAMECHO_KOTLIN_JAVA_HOME=str(java_home.resolve()),
                       DREAMECHO_KOTLIN_CACHE=str(kotlin_cache.resolve()),
                       GOCACHE=str(ROOT / 'work/d0-go-cache'), GOMODCACHE=str(ROOT / 'work/d0-go-mod-cache'),
                       PYTHONUTF8='1', PYTHONUNBUFFERED='1')
    return environment


def read_stable_bytes(path: Path, max_bytes: int = MAX_FILE_BYTES) -> bytes:
    """One bounded read rejects links, replacements and ordinary concurrent writes."""
    plain_path(Path(path.absolute().anchor), path)
    if path.is_symlink() or path.is_junction() or path.resolve() != path.absolute():
        raise EvidenceError('EVIDENCE_LINK')
    with path.open('rb') as stream:
        before = os.fstat(stream.fileno())
        if not stat.S_ISREG(before.st_mode) or before.st_size > max_bytes:
            raise EvidenceError('EVIDENCE_SIZE')
        raw = stream.read(max_bytes + 1)
        after = os.fstat(stream.fileno())
    current = path.stat()
    identity = lambda value: (value.st_dev, value.st_ino, value.st_size, value.st_mtime_ns, value.st_ctime_ns)
    # Windows fstat's legacy ctime and pathname stat's creation-time ctime
    # differ after an in-place write. Compare ctime only between open-handle
    # observations; inode/size/mtime bind the final pathname to that handle.
    pathname_identity = lambda value: (value.st_dev, value.st_ino, value.st_size, value.st_mtime_ns)
    if len(raw) > max_bytes or len(raw) != before.st_size or identity(before) != identity(after) or pathname_identity(after) != pathname_identity(current):
        raise EvidenceError('EVIDENCE_CHANGED_DURING_READ')
    return raw


def write_exclusive_bytes(destination: Path, raw: bytes) -> dict:
    plain_path(Path(destination.absolute().anchor), destination)
    destination.parent.mkdir(parents=True, exist_ok=True)
    if destination.parent.resolve() != destination.parent.absolute():
        raise EvidenceError('EVIDENCE_LINK')
    try:
        with destination.open('xb') as stream:
            stream.write(raw)
            stream.flush()
            os.fsync(stream.fileno())
    except FileExistsError as error:
        raise EvidenceError('EVIDENCE_ALREADY_EXISTS') from error
    return {'sha256': digest_bytes(raw), 'sizeBytes': len(raw)}


def capture_file(source: Path, destination: Path) -> tuple[bytes, dict]:
    raw = read_stable_bytes(source)
    return raw, write_exclusive_bytes(destination, raw)


def junit_paths(directory: Path, run_root: Path) -> list[Path]:
    plain_path(run_root, directory)
    if not directory.exists():
        return []
    result = []
    for parent, directories, files in os.walk(directory, followlinks=False):
        current = Path(parent)
        for name in directories:
            plain_path(run_root, current / name)
        for name in files:
            path = current / name
            plain_path(run_root, path)
            if path.suffix == '.xml':
                result.append(path)
    if len(result) > 4096:
        raise EvidenceError('JUNIT_INVENTORY_SIZE')
    return sorted(result)


def json_bytes(value) -> bytes:
    return (json.dumps(value, ensure_ascii=False, sort_keys=True, indent=2) + '\n').encode('utf-8')


def unique_object(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise EvidenceError('JSON_DUPLICATE_KEY')
        result[key] = value
    return result


def parse_json(raw: bytes):
    def invalid_constant(value):
        raise EvidenceError('JSON_NONFINITE')
    return json.loads(raw.decode('utf-8-sig'), object_pairs_hook=unique_object, parse_constant=invalid_constant)


def snapshot_paths(bases: list[Path], root: Path, excluded: set[str]) -> list[dict]:
    files = set()
    for base in bases:
        plain_path(root, base)
        if not base.exists():
            raise EvidenceError('SOURCE_INPUT_MISSING')
        if base.is_file():
            files.add(base)
            continue
        if base.is_symlink() or base.is_junction() or base.resolve() != base.absolute():
            raise EvidenceError('SOURCE_INPUT_LINK')
        for parent, directories, names in os.walk(base, followlinks=False):
            current = Path(parent)
            for name in list(directories):
                path = current / name
                if name in excluded:
                    directories.remove(name)
                elif path.is_symlink() or path.is_junction() or path.resolve() != path.absolute():
                    raise EvidenceError('SOURCE_INPUT_LINK')
            files.update(current / name for name in names)
    return [{'path': path.relative_to(root).as_posix(), 'sha256': digest_bytes(read_stable_bytes(path))}
            for path in sorted(files)]


def snapshot_native_sources(app: Path, root: Path) -> list[dict]:
    return snapshot_paths([app], root, EXCLUDED_SOURCE_DIRS)


def snapshot_verification_inputs(root: Path) -> list[dict]:
    # Bind architecture's governed inputs and the canonical fixtures read by JVM tests.
    policy = parse_json(read_stable_bytes(root / 'architecture-policy.json'))
    configured = ['architecture-policy.json', 'package.json', 'pnpm-lock.yaml', 'tsconfig.json',
                  'toolchain.json', 'requirements-d0.txt', 'requirements-d0.lock', 'contracts',
                  'tests/tooling/test_native_verification_evidence.py']
    configured += [name for name in policy['governedRoots'] if (root / name).exists()]
    configured += policy.get('generatedCoreContractRoots', [])
    return snapshot_paths([root / name for name in configured], root,
                          set(policy['excludedDirectories']) | EXCLUDED_SOURCE_DIRS)


def assert_inventory_unchanged(before: list[dict], after: list[dict]) -> None:
    if not before or not after or before != after:
        raise EvidenceError('SOURCE_INPUT_DRIFT')


def issue(code: str, artifact: str = '') -> dict:
    return {'code': code, 'artifact': artifact}


def identity_text(value) -> bool:
    return isinstance(value, str) and 0 < len(value) <= 2048 and bool(value.strip()) and not any(ord(letter) < 32 for letter in value)


def junit_suite(raw: bytes, artifact: str) -> dict:
    if len(raw) > 8 * 1024 * 1024:
        raise EvidenceError('JUNIT_SIZE')
    text = raw.decode('utf-8-sig')
    if re.search(r'<!\s*(DOCTYPE|ENTITY)', text, re.IGNORECASE):
        raise EvidenceError('JUNIT_DTD')
    suite = ET.fromstring(text)
    if suite.tag != 'testsuite' or not identity_text(suite.get('name')):
        raise EvidenceError('JUNIT_SUITE_IDENTITY')
    if any(suite.get(key) is not None for key in ('status', 'result', 'disabled', 'incomplete', 'interrupted')):
        raise EvidenceError('JUNIT_INCOMPLETE')
    declared = {}
    for counter in COUNTERS:
        value = suite.get(counter, '')
        if not re.fullmatch(r'0|[1-9][0-9]{0,6}', value):
            raise EvidenceError('JUNIT_COUNTER')
        declared[counter] = int(value)
    if declared['tests'] == 0:
        raise EvidenceError('JUNIT_EMPTY_SUITE')
    parsed = dict.fromkeys(COUNTERS, 0)
    cases = []
    raw_hash = digest_bytes(raw)
    for child in suite:
        if child.tag in {'properties', 'system-out', 'system-err'}:
            continue
        if child.tag != 'testcase' or not identity_text(child.get('classname')) or not identity_text(child.get('name')):
            raise EvidenceError('JUNIT_CASE_IDENTITY')
        if any(child.get(key) is not None for key in ('status', 'result', 'disabled', 'incomplete', 'interrupted')):
            raise EvidenceError('JUNIT_CASE_STATUS')
        if child.get('time') is not None:
            try:
                duration = Decimal(child.get('time'))
                if not duration.is_finite() or duration < 0:
                    raise EvidenceError('JUNIT_CASE_TIME')
            except InvalidOperation as error:
                raise EvidenceError('JUNIT_CASE_TIME') from error
        outcomes = [node.tag for node in child if node.tag in {'failure', 'error', 'skipped'}]
        if len(outcomes) > 1 or any(node.tag not in {'failure', 'error', 'skipped', 'system-out', 'system-err'} for node in child):
            raise EvidenceError('JUNIT_CASE_STATUS')
        outcome = outcomes[0] if outcomes else 'passed'
        status = {'failure': 'failed', 'error': 'error', 'skipped': 'skipped', 'passed': 'passed'}[outcome]
        parsed['tests'] += 1
        if outcome != 'passed':
            parsed[{'failure': 'failures', 'error': 'errors', 'skipped': 'skipped'}[outcome]] += 1
        cases.append({'suite': suite.get('name'),
                      'identity': {'classname': child.get('classname'), 'name': child.get('name')},
                      'status': status, 'evidencePath': artifact, 'evidenceSha256': raw_hash})
    issues = [issue('JUNIT_COUNT_MISMATCH', artifact)] if parsed != declared else []
    return {'name': suite.get('name'), 'counts': parsed, 'declaredCounts': declared, 'cases': cases, 'issues': issues,
            'evidencePath': artifact, 'evidenceSha256': raw_hash}


def analyze_junit_reports(records: list[tuple[str, bytes]]) -> dict:
    """Validate report metadata; this alone never certifies a native component."""
    result = {'status': 'FAIL', 'counts': dict.fromkeys(COUNTERS, 0), 'suites': [], 'cases': [], 'issues': []}
    seen_suites, seen_cases, seen_artifacts = set(), set(), set()
    if not records:
        result['issues'].append(issue('JUNIT_EMPTY_INVENTORY'))
    for artifact, raw in records:
        if artifact in seen_artifacts:
            result['issues'].append(issue('JUNIT_DUPLICATE_ARTIFACT', artifact))
        seen_artifacts.add(artifact)
        try:
            suite = junit_suite(raw, artifact)
        except (ValueError, UnicodeError, ET.ParseError) as error:
            result['issues'].append(issue(getattr(error, 'code', 'JUNIT_MALFORMED'), artifact))
            continue
        if suite['name'] in seen_suites:
            result['issues'].append(issue('JUNIT_DUPLICATE_SUITE', artifact))
        seen_suites.add(suite['name'])
        result['issues'].extend(suite['issues'])
        result['suites'].append({key: value for key, value in suite.items() if key != 'cases'})
        for name in COUNTERS:
            result['counts'][name] += suite['counts'][name]
        for case in suite['cases']:
            identity = (case['identity']['classname'], case['identity']['name'])
            if identity in seen_cases:
                result['issues'].append(issue('JUNIT_DUPLICATE_CASE', artifact))
            seen_cases.add(identity)
            result['cases'].append(case)
    if any(result['counts'][counter] for counter in ('failures', 'errors', 'skipped')):
        result['issues'].append(issue('JUNIT_NONPASSING_CASES'))
    result['status'] = 'FAIL' if result['issues'] else 'PASS'
    return result


def analyze_wire_cases(raw: bytes, schema_raw: bytes, artifact: str) -> dict:
    import rfc8785
    from jsonschema import Draft202012Validator, FormatChecker
    from jsonschema.exceptions import SchemaError, ValidationError
    result = {'status': 'FAIL', 'cases': [], 'issues': []}
    try:
        schema, values = parse_json(schema_raw), parse_json(raw)
        if not isinstance(schema, dict) or not isinstance(schema.get('$defs'), dict):
            raise EvidenceError('WIRE_SCHEMA_INVALID')
        Draft202012Validator.check_schema(schema)
        if not isinstance(values, list) or not 1 <= len(values) <= 32:
            raise EvidenceError('WIRE_EMPTY_OR_INVALID_INVENTORY')
        seen = set()
        for value in values:
            if (not isinstance(value, dict) or set(value) != {'definition', 'document', 'canonicalHash'}
                    or not isinstance(value['definition'], str) or not re.fullmatch(r'[A-Z][A-Za-z0-9]*', value['definition'])
                    or value['definition'] not in schema['$defs'] or not isinstance(value['canonicalHash'], str)
                    or not re.fullmatch(r'sha256:[0-9a-f]{64}', value['canonicalHash'])):
                raise EvidenceError('WIRE_CASE_IDENTITY')
            definition = value['definition']
            case = {'definition': definition, 'canonicalHash': value['canonicalHash'], 'status': 'passed',
                    'evidencePath': artifact, 'evidenceSha256': digest_bytes(raw)}
            if definition in seen:
                result['issues'].append(issue('WIRE_DUPLICATE_CASE', artifact))
                case['status'] = 'failed'
            seen.add(definition)
            try:
                Draft202012Validator({'$ref': '#/$defs/' + definition, '$defs': schema['$defs']},
                                     format_checker=FormatChecker()).validate(value['document'])
            except ValidationError:
                result['issues'].append(issue('WIRE_SCHEMA_MISMATCH', artifact))
                case['status'] = 'failed'
            try:
                if value['canonicalHash'] != digest_bytes(rfc8785.dumps(value['document'])):
                    raise EvidenceError('WIRE_CANONICAL_HASH')
            except (ValueError, TypeError) as error:
                result['issues'].append(issue(getattr(error, 'code', 'WIRE_CANONICAL_HASH'), artifact))
                case['status'] = 'failed'
            result['cases'].append(case)
        if seen != REQUIRED_WIRE_DEFINITIONS:
            result['issues'].append(issue('WIRE_INCOMPLETE_INVENTORY', artifact))
    except (ValueError, TypeError, KeyError, UnicodeError, SchemaError) as error:
        result['issues'].append(issue(getattr(error, 'code', 'WIRE_MALFORMED'), artifact))
    result['status'] = 'FAIL' if result['issues'] else 'PASS'
    return result


GRADLE_EVIDENCE_INIT = b'''// Generated by DreamEcho native verification; no application source edits.
gradle.projectsEvaluated {
    def staging = new File(System.getProperty("dreamecho.nativeEvidenceStaging"))
    def protocol = gradle.rootProject.project(":protocol")
    protocol.tasks.named("test").configure {
        reports.junitXml.required.set(true)
        reports.junitXml.outputLocation.set(new File(staging, "junit"))
    }
    protocol.tasks.named("exportContractFixtures").configure {
        setArgs([new File(staging, "contract-fixtures.json").absolutePath])
    }
}
'''


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--java-home', type=Path, required=True)
    parser.add_argument('--gradle', type=Path, required=True)
    parser.add_argument('--gradle-cache', type=Path, required=True)
    parser.add_argument('--kotlin-cache', type=Path)
    args = parser.parse_args()
    java, gradle = args.java_home.resolve(), args.gradle.resolve()
    if not (java / 'bin' / ('java.exe' if os.name == 'nt' else 'java')).is_file() or not gradle.is_file():
        parser.error('Explicit installed Java and Gradle paths are required')
    run_id = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%S') + '_' + uuid.uuid4().hex
    output = ROOT / 'work/d1-native-verification' / run_id
    plain_path(ROOT, output)
    output.mkdir(parents=True, exist_ok=False)
    staging = output / 'staging'
    staging.mkdir(exist_ok=False)
    env = build_environment(dict(os.environ), java, args.gradle_cache, args.kotlin_cache or args.gradle_cache)
    summary = {'schemaVersion': '2', 'runId': run_id, 'componentStatus': 'FAIL',
               'androidApk': 'NOT_RUN', 'androidDevice': 'NOT_RUN', 'kotlinArchitectureParser': 'NOT_RUN',
               'exitCode': 1, **dict.fromkeys(COUNTERS, 0), 'wireCases': 0,
               'sourceInventoryMatch': False, 'verificationInputInventoryMatch': False}
    manifest = {'schemaVersion': '1', 'runId': run_id, 'status': 'FAIL', 'artifacts': [], 'junit': {}, 'wire': {}, 'issues': [],
                'limits': ['Actual JVM tests, Android API compilation, wire validation and static architecture only; APK/device/runtime authorization are not certified.']}
    before, inputs_before = [], []
    schema_raw = None

    def record_bytes(relative: str, raw: bytes, kind: str) -> bytes:
        plain_path(output, output / relative)
        entry = write_exclusive_bytes(output / relative, raw)
        manifest['artifacts'].append({'path': relative, 'kind': kind, **entry})
        return raw

    def record_file(source: Path, relative: str, kind: str) -> bytes:
        plain_path(ROOT, source)
        plain_path(output, output / relative)
        raw, entry = capture_file(source, output / relative)
        manifest['artifacts'].append({'path': relative, 'kind': kind, **entry})
        return raw

    def failed(error: Exception, fallback: str):
        code = 'NATIVE_PROCESS_TIMEOUT' if isinstance(error, subprocess.TimeoutExpired) else getattr(error, 'code', fallback)
        manifest['issues'].append(issue(code))
        summary['failureClass'] = type(error).__name__

    try:
        before = snapshot_native_sources(APP, ROOT)
        record_bytes('native-source-before.json', json_bytes(before), 'source-inventory')
        inputs_before = snapshot_verification_inputs(ROOT)
        record_bytes('verification-inputs-before.json', json_bytes(inputs_before), 'input-inventory')
        schema_raw = record_file(ROOT / 'contracts/json-schema/dreamecho.schema.json', 'contracts/dreamecho.schema.json', 'json-schema')
        record_bytes('native-evidence.init.gradle', GRADLE_EVIDENCE_INIT, 'build-evidence-configuration')
        report = staging / 'architecture.json'
        with (staging / 'architecture.log').open('xb') as stream:
            architecture = subprocess.run([sys.executable, str(ROOT / 'scripts/dreamecho_architecture_check.py'), '--root', str(ROOT), '--json', str(report)], env=env, stdout=stream, stderr=subprocess.STDOUT, timeout=120, check=False)
        graph_raw = record_file(report, 'architecture.json', 'architecture-report')
        graph = parse_json(graph_raw)
        if architecture.returncode or graph['status'] != 'PASS' or graph['kotlin']['fileCount'] == 0:
            raise EvidenceError('NATIVE_ARCHITECTURE_FAILED')
        summary['kotlinArchitectureParser'] = 'PASS'
        summary['kotlinSourceCount'] = graph['kotlin']['fileCount']
        summary['architectureReportSha256'] = digest_bytes(graph_raw)
        with (staging / 'gradle.log').open('xb') as stream:
            run = subprocess.run([str(gradle), '-p', str(APP / 'android'), '-Ddreamecho.nativeEvidenceStaging=' + str(staging), '--init-script', str(output / 'native-evidence.init.gradle'), ':protocol:test', ':ui-compile:compileKotlin', ':protocol:exportContractFixtures', '--offline', '--rerun-tasks', '--console=plain'], env=env, stdout=stream, stderr=subprocess.STDOUT, timeout=180, check=False)
        summary['exitCode'] = run.returncode
        if run.returncode:
            manifest['issues'].append(issue('NATIVE_BUILD_FAILED'))
    except Exception as error:
        failed(error, 'NATIVE_EXECUTION_FAILED')
    finally:
        # Fixed copied bytes are the only reports parsed/hashed. Shared build/
        # reports are never admitted, including after failed/interrupted builds.
        junit_records = []
        try:
            for path in junit_paths(staging / 'junit', output):
                relative = 'junit/' + path.relative_to(staging / 'junit').as_posix()
                try:
                    junit_records.append((relative, record_file(path, relative, 'junit')))
                except Exception as error:
                    failed(error, 'JUNIT_CAPTURE_FAILED')
            manifest['junit'] = analyze_junit_reports(junit_records)
            summary.update(manifest['junit']['counts'])
            manifest['issues'].extend(manifest['junit']['issues'])
        except Exception as error:
            failed(error, 'JUNIT_CAPTURE_FAILED')
        try:
            raw = record_file(staging / 'contract-fixtures.json', 'contract-fixtures.json', 'wire-fixtures')
            if schema_raw is None:
                raise EvidenceError('WIRE_SCHEMA_MISSING')
            manifest['wire'] = analyze_wire_cases(raw, schema_raw, 'contract-fixtures.json')
            summary['wireCases'] = len(manifest['wire']['cases'])
            manifest['issues'].extend(manifest['wire']['issues'])
        except Exception as error:
            failed(error, 'WIRE_CAPTURE_FAILED')
        for name, kind in [('gradle.log', 'build-log'), ('architecture.log', 'architecture-log')]:
            if (staging / name).is_file():
                try:
                    raw = record_file(staging / name, name, kind)
                    if name == 'gradle.log':
                        summary['logSha256'] = digest_bytes(raw)
                except Exception as error:
                    failed(error, 'LOG_CAPTURE_FAILED')
        for label, collect, initial, summary_key, before_key, after_key in [
            ('native-source', lambda: snapshot_native_sources(APP, ROOT), before, 'sourceInventoryMatch', 'sourceFilesBefore', 'sourceFiles'),
            ('verification-inputs', lambda: snapshot_verification_inputs(ROOT), inputs_before, 'verificationInputInventoryMatch', 'verificationInputsBefore', 'verificationInputsAfter'),
        ]:
            summary[before_key] = initial
            try:
                current = collect()
                summary[after_key] = current
                record_bytes(label + '-after.json', json_bytes(current), 'source-inventory' if label == 'native-source' else 'input-inventory')
                assert_inventory_unchanged(initial, current)
                summary[summary_key] = True
            except Exception as error:
                failed(error, 'SOURCE_INPUT_CAPTURE_FAILED')
        if not manifest['issues'] and summary['exitCode'] == 0 and all(summary[key] for key in ('sourceInventoryMatch', 'verificationInputInventoryMatch')):
            summary['componentStatus'] = manifest['status'] = 'PASS'
        else:
            summary['exitCode'] = summary['exitCode'] or 1
        manifest['artifacts'].sort(key=lambda artifact: artifact['path'])
        manifest_raw = json_bytes(manifest)
        write_exclusive_bytes(output / 'evidence-manifest.json', manifest_raw)
        summary['evidenceManifestPath'] = 'evidence-manifest.json'
        summary['evidenceManifestSha256'] = digest_bytes(manifest_raw)
        summary['failureCodes'] = sorted({entry['code'] for entry in manifest['issues']})
        write_exclusive_bytes(output / 'summary.json', json_bytes(summary))
    public_keys = {'schemaVersion', 'runId', 'componentStatus', 'androidApk', 'androidDevice', 'kotlinArchitectureParser', 'exitCode', *COUNTERS, 'wireCases', 'kotlinSourceCount', 'sourceInventoryMatch', 'verificationInputInventoryMatch', 'evidenceManifestSha256', 'failureCodes'}
    print('DREAMECHO_NATIVE_COMPONENT_RESULT=' + json.dumps({key: value for key, value in summary.items() if key in public_keys}))
    print('Evidence: ' + output.relative_to(ROOT).as_posix())
    return 0 if summary['componentStatus'] == 'PASS' else 1


if __name__ == '__main__':
    raise SystemExit(main())
