"""Plan or run explicitly scoped, local checks for a committed PR diff."""
import argparse
import json
import os
from pathlib import Path
import re
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_paths import plain_path
from scripts.dreamecho_tool_environment import child_environment
from scripts.dreamecho_selfcheck import command_plan as d0_commands


OPERATIONS_POSTGRES = './services/dreamecho-core/internal/operations/adapters/postgres'
PLATFORM_POSTGRES = './services/dreamecho-core/platform/postgres'
OPERATIONS_SHARED_REGRESSIONS = {
    'store.go': (
        'TestTwentyConcurrentSameKeyUsesOneRealTransactionIdentity',
        'TestDispatchConsumesOriginalBudgetOnceAndNeverReopensLogicalStep',
        'TestUnknownResponseOnlyInspectsOriginalAndDoesNotRelease',
    ),
    'testdata/author_capability_procurement_cases.sql': ('TestAuthorCapabilityDatabaseFoundation',),
}


def requires_manual_integration(source: str) -> bool:
    return bool(re.search(r'^//go:build [^\n]*!\s*dreamecho_engineering\b', source, re.MULTILINE))


def operations_database_tests(paths: set[str]) -> str:
    directory = ROOT / OPERATIONS_POSTGRES
    names = set()
    for path in sorted(paths):
        source = Path(path)
        relative = source.relative_to(OPERATIONS_POSTGRES).as_posix()
        selected = set(OPERATIONS_SHARED_REGRESSIONS.get(relative, ()))
        if source.name.endswith('_test.go'):
            files = (ROOT / source,)
        elif source.suffix == '.go':
            files = sorted(directory.glob(source.stem + '*_integration_test.go'))
        else:
            files = ()
        for test in files:
            if not test.is_file():
                continue
            body = test.read_text(encoding='utf-8')
            if not requires_manual_integration(body):
                selected.update(re.findall(r'^func (Test[A-Za-z0-9_]+)\(', body, re.MULTILINE))
        if not selected:
            raise ValueError(f'No scoped PostgreSQL regression mapped for {path}. Map a related integration test.')
        names.update(selected)
    return '^(' + '|'.join(sorted(names)) + ')$'


def make_plan(paths) -> dict:
    flags = dict.fromkeys(('node', 'go', 'java', 'python_deps', 'postgres'), False)
    steps = []
    apps, packages, go_dirs, integration_compile = set(), set(), set(), set()
    pg_paths: dict[str, set[str]] = {}
    runtime = contracts = sql = python_sdk = architecture = drift = False
    paths = set(paths)
    tooling, android_tasks = set(), set()
    for path in sorted(paths):
        parts = path.split('/')
        if path.startswith(('docs/', 'work/')) or path.endswith('.md'):
            continue
        drift |= path.startswith(('scripts/', 'migrations/', 'outputs/DreamEcho-Architecture-20261030/')) or path in {
            'contracts/build-manifest.json', 'requirements-d0.lock', 'architecture-policy.json', 'pnpm-lock.yaml', 'toolchain.json'
        }
        if path.startswith('apps/dreamecho-player-web/'):
            apps.add('dreamecho-player-web')
        elif path.startswith('apps/dreamecho-studio/'):
            apps.add('dreamecho-studio')
        elif path.startswith('packages/dreamecho-sdk-python/'):
            python_sdk = drift = True
        elif path.startswith('packages/dreamecho-'):
            packages.add(parts[1])
            apps.update(('dreamecho-player-web', 'dreamecho-studio'))
        elif path.startswith('apps/dreamecho-player-native/android/'):
            if parts[3] == 'protocol':
                android_tasks.add(':protocol:test')
            elif parts[3] == 'ui-compile' or parts[3:7] == ['app', 'src', 'main', 'kotlin']:
                android_tasks.add(':ui-compile:compileKotlin')
            elif parts[3] == 'app':
                android_tasks.add(':app:assembleDebug')
            else:
                android_tasks.update((':protocol:test', ':ui-compile:compileKotlin'))
        elif path in ('go.work', 'go.work.sum'):
            go_dirs.add('./services/dreamecho-core/...')
        elif path in ('.editorconfig', '.gitignore', '.gitattributes'):
            continue
        elif path.startswith('services/dreamecho-core/'):
            owner = parts[:parts.index('testdata')] if 'testdata' in parts else parts[:-1]
            package = './' + '/'.join(owner)
            source = ROOT / path
            test_file = path.endswith('_test.go')
            body = source.read_text(encoding='utf-8') if test_file and source.is_file() else ''
            manual = requires_manual_integration(body)
            unit_only = (test_file and not path.endswith('_integration_test.go')
                         and not re.search(r'^//go:build [^\n]*\bintegration\b', body, re.MULTILINE))
            deleted_integration = path.endswith('_integration_test.go') and not source.is_file()
            if manual or deleted_integration or '/testdata/browser-controls/' in path:
                integration_compile.add(package)
            else:
                go_dirs.add(package + '/...')
                if not unit_only and (package == PLATFORM_POSTGRES or package.endswith('/adapters/postgres')):
                    pg_paths.setdefault(package, set()).add(path)
        elif path.startswith('services/dreamecho-agent-runtime/'):
            runtime = True
        elif path.startswith('tests/architecture/') or path in ('architecture-policy.json', 'scripts/dreamecho_architecture_check.py'):
            architecture = True
        elif path.startswith('tests/contracts/'):
            contracts = True
        elif path == 'contracts/build-manifest.json' or path.startswith('outputs/DreamEcho-Architecture-20261030/'):
            continue
        elif path.startswith('contracts/') or path in ('scripts/dreamecho_contracts.py', 'scripts/dreamecho_generate.py'):
            contracts = True
        elif path.startswith('migrations/') or path == 'scripts/dreamecho_db_check.py':
            sql = True
        elif path in ('package.json', 'pnpm-lock.yaml', 'pnpm-workspace.yaml', 'tsconfig.json'):
            apps.update(('dreamecho-player-web', 'dreamecho-studio'))
            packages.update(p.name for p in (ROOT / 'packages').glob('dreamecho-*'))
        elif path in ('requirements-d0.txt', 'requirements-d0.lock', 'toolchain.json'):
            flags['python_deps'] = True
            tooling.add('tests/test_selfcheck.py')
        elif path == 'scripts/dreamecho_selfcheck.py':
            tooling.add('tests/test_selfcheck.py')
            flags['python_deps'] = True
        elif path == 'scripts/dreamecho_deepseek_credential.py':
            tooling.add('tests/tooling/test_deepseek_credential.py')
        elif path.startswith('tests/tooling/test_') and path.endswith('.py'):
            tooling.add(path)
            if path == 'tests/tooling/test_core_matrix.py':
                flags['go'] = True
        elif path in ('scripts/dreamecho_pr_check.py', 'scripts/dreamecho_tool_environment.py') or path.startswith('.github/workflows/'):
            tooling.add('tests/tooling/test_pr_check.py')
            if path.startswith('.github/workflows/'):
                tooling.add('tests/tooling/test_d1_scheduling.py')
        elif path == 'scripts/dreamecho_core_check.py':
            tooling.add('tests/tooling/test_core_runner_timeout.py')
            flags['python_deps'] = True
        elif path == 'scripts/dreamecho_d1_check.py':
            tooling.update(('tests/tooling/test_d1_generation.py', 'tests/tooling/test_d1_scheduling.py', 'tests/tooling/test_d1_verification.py'))
            flags['python_deps'] = True
        elif path.startswith('tests/test_') and path.endswith('.py'):
            tooling.add(path)
        else:
            raise ValueError('No scoped check mapping for: ' + path)
    for name in sorted(apps):
        tests = sorted(str(p.relative_to(ROOT)) for p in (ROOT / 'apps' / name / 'test').glob('*.test.mjs'))
        if not tests:
            raise ValueError('No tests found for ' + name)
        steps.append(['node', '--test', *tests])
        if any(path in paths for path in (
            'package.json', 'pnpm-lock.yaml', 'pnpm-workspace.yaml',
            f'apps/{name}/package.json', f'apps/{name}/vite.config.ts',
        )):
            steps.append(['pnpm', '--filter', '@dreamecho/' + name.removeprefix('dreamecho-'), 'build'])
    for name in sorted(packages):
        tests = sorted(str(p.relative_to(ROOT)) for p in (ROOT / 'packages' / name / 'test').glob('*.test.mjs'))
        if tests:
            steps.append(['node', '--test', *tests])
    if apps or packages:
        steps.append(['pnpm', 'typecheck'])
    flags['node'] = bool(apps or packages or architecture)
    if android_tasks:
        flags['java'] = True
        android_options = []
        if ':app:assembleDebug' in android_tasks:
            android_options.append('-PdreamechoAndroid=true')
            android_tasks.discard(':ui-compile:compileKotlin')
        steps.append(['apps/dreamecho-player-native/android/gradlew', '-p',
                      'apps/dreamecho-player-native/android', *android_options, *sorted(android_tasks)])
    if architecture:
        flags.update(java=True, python_deps=True)
        steps.extend([[sys.executable, 'scripts/dreamecho_architecture_check.py'], [sys.executable, 'scripts/dreamecho_test_runner.py', '--suite', 'architecture']])
    for directory in sorted(go_dirs):
        steps.append(['go', 'test', directory])
    for package in sorted(integration_compile):
        steps.append(['go', 'test', '-tags=integration', '-run=^$', package])
    flags['go'] |= bool(go_dirs or integration_compile)
    if pg_paths:
        for package, changed in sorted(pg_paths.items()):
            step = [sys.executable, 'scripts/dreamecho_core_check.py', '--allow-disposable-database', '--package', package]
            if package == OPERATIONS_POSTGRES:
                step += ['--test-pattern', operations_database_tests(changed)]
            steps.append(step)
        flags.update(postgres=True, python_deps=True)
    if sql:
        steps.append([sys.executable, 'scripts/dreamecho_db_check.py', '--allow-disposable-database'])
        flags.update(postgres=True, python_deps=True)
    if runtime:
        steps.append([sys.executable, 'scripts/dreamecho_d1_check.py', '--run-suite', 'runtime'])
        flags['python_deps'] = True
    if python_sdk:
        steps.append(list(d0_commands(ROOT, sys.executable)['python-generated']))
    if contracts:
        steps.extend([[sys.executable, 'scripts/dreamecho_contracts.py'], [sys.executable, 'scripts/dreamecho_test_runner.py', '--suite', 'contracts']])
    if contracts or drift:
        steps.insert(0, [sys.executable, 'scripts/dreamecho_generate.py'])
        flags['python_deps'] = True
    flags['python_deps'] |= bool(tooling)
    for path in sorted(tooling):
        if (ROOT / path).is_file():
            steps.append([sys.executable, '-m', 'unittest', path.removesuffix('.py').replace('/', '.')])
        elif path.startswith('tests/tooling/'):
            step = [sys.executable, '-m', 'unittest', 'discover', '-s', 'tests/tooling', '-p', 'test_*.py']
            if step not in steps:
                steps.append(step)
        else:
            raise ValueError('Deleted test has no focused replacement: ' + path)
    return {**flags, 'steps': steps}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--base', required=True)
    parser.add_argument('--worktree', action='store_true', help='Include uncommitted and untracked files')
    mode = parser.add_mutually_exclusive_group(required=True)
    mode.add_argument('--plan', action='store_true')
    mode.add_argument('--run', action='store_true')
    args = parser.parse_args()
    try:
        base = subprocess.check_output(['git', 'rev-parse', '--verify', '--end-of-options', args.base + '^{commit}'], cwd=ROOT, text=True).strip()
        target = [] if args.worktree else ['HEAD']
        diff = subprocess.check_output(['git', 'diff', '--no-renames', '--name-only', '-z', base, *target, '--'], cwd=ROOT)
        if args.worktree:
            diff += subprocess.check_output(['git', 'ls-files', '--others', '--exclude-standard', '-z'], cwd=ROOT)
        paths = [os.fsdecode(p) for p in diff.split(b'\0') if p]
        plan = make_plan(paths)
        if args.run and plan['steps']:
            plain_path(ROOT, ROOT / 'work').mkdir(exist_ok=True)
    except (ValueError, OSError, subprocess.CalledProcessError) as exc:
        print(str(exc), file=sys.stderr)
        return 2
    if args.plan:
        print(json.dumps(plan))
        return 0
    for step in plan['steps']:
        print('Running ' + ' '.join(step), flush=True)
        database = 'scripts/dreamecho_db_check.py' in step or 'scripts/dreamecho_core_check.py' in step
        environment = child_environment(os.environ, allow_database=database)
        if step[0].endswith('/gradlew'):
            for key in ('JAVA_HOME', 'ANDROID_HOME', 'ANDROID_SDK_ROOT'):
                if key in os.environ:
                    environment[key] = os.environ[key]
        result = subprocess.run(step, cwd=ROOT, env=environment)
        if result.returncode:
            return result.returncode
    return 0

if __name__ == '__main__':
    raise SystemExit(main())
