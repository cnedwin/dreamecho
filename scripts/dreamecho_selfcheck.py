"""One-command D0 verification. Default requires real disposable PostgreSQL.

This command compares generation; it never regenerates sources to hide drift.
--static-only emits PARTIAL and does not certify full D0 verification.
"""
from __future__ import annotations

import argparse
from datetime import datetime, timezone
import hashlib
import importlib.metadata
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import sys
import time
import uuid

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))


def validate_output(root: Path, output: Path) -> Path:
    from scripts.dreamecho_paths import plain_path
    checked = plain_path(root, output)
    if not checked.is_relative_to(root / 'outputs/dreamecho-d0') and not checked.is_relative_to(root / 'work'):
        raise ValueError('report output must be inside outputs/dreamecho-d0/ or work/; frozen design is read-only')
    for existing in checked.rglob('*'):
        plain_path(root, existing)
    return checked.resolve()


def run_step(name: str, argv: list[str], root: Path, output: Path, env: dict) -> dict:
    output.mkdir(parents=True, exist_ok=True)
    path = output / (name + '.log')
    started = time.monotonic()
    try:
        with path.open('wb') as log:
            child = subprocess.run(argv, cwd=root, env=env, stdout=log, stderr=subprocess.STDOUT,
                                   timeout=180, check=False)
        code = child.returncode
    except (OSError, subprocess.TimeoutExpired) as exc:
        # Do not serialize env or connection strings into reports.
        with path.open('ab') as log:
            log.write(('\nStep could not complete: ' + type(exc).__name__ + '\n').encode())
        code = 124
    record = {'name': name, 'status': 'PASS' if code == 0 else 'FAIL', 'exitCode': code,
            'durationSeconds': round(time.monotonic() - started, 3), 'log': path.name,
            'logSha256': 'sha256:' + hashlib.sha256(path.read_bytes()).hexdigest()}
    markers = [line.split('=', 1)[1] for line in path.read_text('utf-8', errors='replace').splitlines()
               if line.startswith('DREAMECHO_TEST_RESULT=')]
    if markers:
        report = json.loads(markers[-1])
        record['testResult'] = report
        expected = {'PASS': 0, 'FAIL': 1, 'PARTIAL': 2}.get(report['status'])
        record['status'] = report['status'] if expected == code else 'FAIL'
    return record


def acceptance_matrix(root: Path) -> dict:
    original = json.loads((root / 'outputs/DreamEcho-Architecture-20261030/verification/acceptance-matrix-round-01.json').read_text('utf-8'))
    coverage = {
        'schema': {'A02', 'A08', 'A11', 'A15', 'A16', 'A17', 'A18', 'A20', 'A22', 'A23', 'A26', 'A27', 'A29',
                   'P01', 'P02', 'P03', 'P04', 'P05', 'P06', 'P07', 'P08',
                   'U01', 'U02', 'U03', 'U04', 'U05', 'U06', 'U07', 'U08', 'U09', 'U10',
                   'L01', 'L02', 'L03', 'L04', 'L05', 'L06', 'L07', 'L08', 'L09', 'L10', 'L11', 'L12'},
        'storage': {'A01', 'A02', 'A04', 'A05', 'A06', 'A07', 'A11', 'A12', 'A13', 'A15', 'A19',
                    'A24', 'A27', 'A28', 'A29', 'U01', 'U02', 'U05', 'U06', 'U07', 'L01', 'L02', 'L03', 'L11', 'L12'},
        'tooling': {'A16', 'A22', 'A23', 'P01', 'P08', 'L09', 'L10'},
    }
    cases = []
    for old in original['cases']:
        evidence = [kind for kind, ids in coverage.items() if old['id'] in ids]
        cases.append({'id': old['id'], 'scenario': old['scenario'], 'source': old['source'],
                      'runtimeStatus': 'NOT_RUN', 'd0Evidence': evidence,
                      'd0Coverage': 'PARTIAL_COMPONENT_ONLY' if evidence else 'NONE',
                      'nextTest': old['next_test']})
    return {'schemaVersion': '1', 'total': 59, 'runtimePass': 0, 'runtimeFail': 0, 'runtimeNotRun': 59,
            'rule': 'd0Evidence denotes contract/storage primitives, not a passed A/P/U/L end-to-end scenario; consult the selfcheck step logs for actual execution.',
            'cases': cases}


def toolchain_check(root: Path) -> dict:
    expected = json.loads((root / 'toolchain.json').read_text('utf-8'))
    actual = {'python': platform.python_version(),
              'node': subprocess.check_output(['node', '--version'], text=True).strip().removeprefix('v'),
              'go': subprocess.check_output(['go', 'version'], text=True).split()[2].removeprefix('go'),
              'typescript': subprocess.check_output(['node', 'node_modules/typescript/bin/tsc', '--version'], text=True).strip().split()[-1]}
    for key, version in actual.items():
        if version != expected[key]:
            raise ValueError(f'{key} version mismatch: expected {expected[key]}, found {version}')
    for name, version in re.findall(r'^([A-Za-z0-9_.-]+)==([^\s\\]+)', (root / 'requirements-d0.lock').read_text('utf-8'), re.M):
        if importlib.metadata.version(name) != version:
            raise ValueError('locked Python dependency mismatch: ' + name)
    return actual


def write_reports(root: Path, report_root: Path, output: Path, invocation_id: str,
                  steps: list[dict], status: str, *, shared_execution: dict | None = None) -> None:
    manifest = root / 'contracts/build-manifest.json'
    summary = {'schemaVersion': '1', 'stage': 'D0_ENGINEERING_BASELINE', 'status': status,
               'invocationId': invocation_id,
               'reportDirectory': output.relative_to(root).as_posix(),
               'verifiedAt': datetime.now(timezone.utc).isoformat().replace('+00:00', 'Z'),
               'contractBuildId': json.loads(manifest.read_text('utf-8'))['buildId'] if manifest.exists() else None,
               'steps': steps,
               'limits': ['No D1 application, model, client or HA acceptance is implied.',
                          'The Go step runs the untagged Core suite.',
                          'No pgvector recall/tail-latency or real primary failover has been exercised.']}
    if shared_execution is not None:
        summary['sharedExecution'] = shared_execution
    matrix = acceptance_matrix(root)
    for base, mode in ((output, 'x'), (report_root, 'w')):
        for name, value in (('summary.json', summary), ('acceptance-59.json', matrix)):
            with (base / name).open(mode, encoding='utf-8', newline='\n') as stream:
                json.dump(value, stream, ensure_ascii=False, indent=2)
                stream.write('\n')
    print('D0 selfcheck: ' + status + '; detailed logs: ' + str(output), flush=True)


def command_plan(root: Path, python: str) -> dict[str, tuple[str, ...]]:
    return {
        'toolchain': (python, 'scripts/dreamecho_selfcheck.py', '--toolchain-only'),
        'generated-drift': (python, 'scripts/dreamecho_generate.py'),
        'contracts': (python, 'scripts/dreamecho_contracts.py'),
        'tooling-tests': (python, 'scripts/dreamecho_test_runner.py', '--suite', 'tooling'),
        'architecture-tests': (python, 'scripts/dreamecho_test_runner.py', '--suite', 'architecture'),
        'contract-tests': (python, 'scripts/dreamecho_test_runner.py', '--suite', 'contracts'),
        'architecture': (python, 'scripts/dreamecho_architecture_check.py', '--root', str(root)),
        'typescript': ('node', 'node_modules/typescript/bin/tsc', '--noEmit'),
        'python-generated': (python, '-c', 'import sys,typing;sys.path.insert(0,"packages/dreamecho-sdk-python/src");from dreamecho_sdk.generated import types;items=[v for v in vars(types).values() if typing.is_typeddict(v)];[typing.get_type_hints(v,include_extras=True) for v in items];print("Generated Python TypedDict annotations resolved:",len(items))'),
        'go-scaffold-compile': ('go', 'test', './services/dreamecho-core/...'),
        'postgresql': (python, 'scripts/dreamecho_db_check.py', '--allow-disposable-database'),
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--static-only', action='store_true')
    parser.add_argument('--output', type=Path, default=ROOT / 'outputs/dreamecho-d0/verification')
    parser.add_argument('--toolchain-only', action='store_true', help=argparse.SUPPRESS)
    args = parser.parse_args()
    if args.toolchain_only:
        print(json.dumps(toolchain_check(ROOT)))
        return 0
    try:
        report_root = validate_output(ROOT, args.output)
    except ValueError as exc:
        parser.error(str(exc))
    # Every invocation retains its own failed/skipped/passed logs. Never overwrite
    # the evidence of a previous failed attempt with a later successful retry.
    invocation_id = datetime.now(timezone.utc).strftime('%Y%m%dT%H%M%S') + '_' + uuid.uuid4().hex[:10]
    output = validate_output(ROOT, report_root / 'runs' / invocation_id)
    output.mkdir(parents=True, exist_ok=False)
    env = dict(os.environ)
    env['PYTHONUTF8'] = '1'
    env['PYTHONDONTWRITEBYTECODE'] = '1'
    env['GOCACHE'] = str(ROOT / 'work/d0-go-cache')
    env['GOMODCACHE'] = str(ROOT / 'work/d0-go-mod-cache')
    commands = command_plan(ROOT, sys.executable)
    storage = commands.pop('postgresql')
    steps = []
    for name, argv in commands.items():
        step = run_step(name, list(argv), ROOT, output, env)
        steps.append(step)
        print(name + ': ' + step['status'], flush=True)
    if not args.static_only and env.get('DREAMECHO_TEST_DATABASE_URL'):
        step = run_step('postgresql', list(storage), ROOT, output, env)
        steps.append(step)
        print('postgresql: ' + step['status'], flush=True)
    else:
        steps.append({'name': 'postgresql', 'status': 'NOT_RUN',
                      'reason': 'explicit static-only mode' if args.static_only else 'dedicated loopback PostgreSQL DSN missing'})
    failed = any(s['status'] == 'FAIL' for s in steps)
    partial = any(s['status'] in ('NOT_RUN', 'PARTIAL') for s in steps)
    status = 'FAIL' if failed else 'PARTIAL' if partial else 'PASS'
    for step in steps:
        if 'log' in step:
            step['log'] = (output / step['log']).relative_to(ROOT).as_posix()
    write_reports(ROOT, report_root, output, invocation_id, steps, status)
    return 1 if failed else 2 if partial else 0


if __name__ == '__main__':
    raise SystemExit(main())
