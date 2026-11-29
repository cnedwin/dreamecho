"""Owned, local-only DreamEcho experimental session launcher (Windows)."""
from __future__ import annotations
import argparse
import json
import os
import re
import subprocess
import sys
import time
import uuid
from pathlib import Path
from urllib.parse import urlsplit

ROOT = Path(__file__).resolve().parents[1]
CONTROL_ROOT = ROOT / 'work' / 'full-code-wave' / 'mobile-main-journey'
RUNNER = ROOT / 'work' / 'full-code-wave' / 'author-v2-db-preflight' / 'run_owned_postgres.py'
RUN_NAME = re.compile(r'experiment-[0-9a-f]{32}\Z')
NONCE = re.compile(r'[0-9a-f]{48}\Z')
KEYS = ('desktopStudio', 'desktopReviewer', 'mobilePlayer')
CANCEL_TEXT = 'cancel-local-experiment-v1'


def child_environment(source, control):
    permitted = {'PATH', 'SYSTEMROOT', 'WINDIR', 'SYSTEMDRIVE', 'TEMP', 'TMP',
                 'USERPROFILE', 'HOME', 'APPDATA', 'LOCALAPPDATA', 'COMSPEC',
                 'PATHEXT', 'LANG', 'LC_ALL', 'LC_CTYPE', 'TZ'}
    env = {k: v for k, v in source.items() if k.upper() in permitted}
    env['DREAMECHO_MAIN_JOURNEY_BROWSER'] = '1'
    env['DREAMECHO_LOCAL_EXPERIMENT_SESSION'] = '1'
    env['DREAMECHO_MAIN_JOURNEY_CONTROL'] = str(control)
    return env


def write_owner(control):
    marker = {'kind': 'dreamecho.local-experiment.v1', 'directory': control.name}
    with (control / 'owner.json').open('x', encoding='utf-8') as f:
        json.dump(marker, f)


def validate_control(root, control):
    root, control = Path(root), Path(control)
    if control.is_symlink() or root.is_symlink() or not RUN_NAME.fullmatch(control.name):
        raise ValueError('invalid control directory')
    if control.resolve().parent != root.resolve() or not control.is_dir():
        raise ValueError('control is outside the experiment directory')
    marker = control / 'owner.json'
    if marker.is_symlink() or json.loads(marker.read_text(encoding='utf-8')) != {'kind':'dreamecho.local-experiment.v1','directory':control.name}:
        raise ValueError('invalid owner marker')
    return control


def validate_manifest(value):
    if not isinstance(value, dict) or set(value) != set(KEYS) | {'nonce'} or not isinstance(value['nonce'],str) or not NONCE.fullmatch(value['nonce']):
        raise ValueError('invalid active manifest')
    ports = set()
    for key in KEYS:
        val = value[key]
        if not isinstance(val, str): raise ValueError('invalid local URL')
        url = urlsplit(val)
        try: port = url.port
        except ValueError: raise ValueError('invalid local URL') from None
        if url.scheme != 'http' or url.hostname != '127.0.0.1' or url.username is not None or url.password is not None or not port or url.path or url.query or url.fragment or val != f'http://127.0.0.1:{port}':
            raise ValueError('invalid local URL')
        ports.add(port)
    if len(ports) != 3: raise ValueError('session ports must be distinct')
    return value


def signal_stop(root, control):
    control = validate_control(root, control)
    active = control / 'active.json'
    if active.is_symlink(): raise ValueError('invalid manifest path')
    manifest = validate_manifest(json.loads(active.read_text(encoding='utf-8')))
    with (control / 'done.signal').open('x', encoding='ascii') as f:
        f.write(manifest['nonce'])




def check_cancel_request(root, control):
    control = validate_control(root, control)
    request = control / 'cancel.request'
    if request.is_symlink():
        raise ValueError('invalid cancellation signal')
    try:
        text = request.read_text(encoding='ascii')
    except FileNotFoundError:
        return
    if text != CANCEL_TEXT:
        raise ValueError('invalid cancellation signal')
    raise RuntimeError('local experiment cancelled; owned cleanup will run')
def cancel_and_join(child, root, control, wait_seconds=180, sleep=time.sleep):
    """Ask only this owned runner to unwind; do not kill processes or clusters."""
    control = validate_control(root, control)
    cancel = control / 'cancel.request'
    try:
        with cancel.open('x', encoding='ascii') as f:
            f.write(CANCEL_TEXT)
    except FileExistsError:
        if cancel.is_symlink() or cancel.read_text(encoding='ascii') != CANCEL_TEXT:
            raise ValueError('foreign cancellation signal')
    deadline = time.monotonic() + wait_seconds
    signaled = False
    while True:
        if child.poll() is not None:
            return
        if not signaled:
            try:
                signal_stop(root, control)
                signaled = True
            except FileExistsError:
                done = control / 'done.signal'
                active = control / 'active.json'
                if done.is_symlink() or active.is_symlink():
                    raise ValueError('foreign completion signal')
                manifest = validate_manifest(json.loads(active.read_text(encoding='utf-8')))
                if done.read_text(encoding='ascii').strip() != manifest['nonce']:
                    raise ValueError('foreign completion signal')
                signaled = True
            except (FileNotFoundError, json.JSONDecodeError):
                pass
            except ValueError:
                # The pre-start signal still makes the runner unwind; never
                # trust an invalid manifest to create its completion signal.
                pass
        if time.monotonic() >= deadline:
            raise TimeoutError('Owned runner still stopping; inspect its retained launcher.log')
        try:
            sleep(.25)
        except KeyboardInterrupt:
            pass
def main():
    parser=argparse.ArgumentParser(description='Run an isolated local synthetic DreamEcho experiment')
    parser.add_argument('--stop', metavar='CONTROL_DIR', help='Signal this owned session directory to stop')
    args=parser.parse_args()
    if args.stop:
        signal_stop(CONTROL_ROOT, Path(args.stop))
        return 0
    if os.name != 'nt': raise RuntimeError('The owned PostgreSQL runner requires Windows')
    CONTROL_ROOT.mkdir(parents=True, exist_ok=True)
    control=CONTROL_ROOT / ('experiment-'+uuid.uuid4().hex)
    control.mkdir(mode=0o700)
    write_owner(control)
    env=child_environment(os.environ, control)
    command=[sys.executable, str(RUNNER), '--test-regexp', '^TestDreamEchoLocalExperimentSession$', '--test-timeout-seconds', '1200']
    flags=getattr(subprocess,'CREATE_NO_WINDOW',0)|getattr(subprocess,'CREATE_NEW_PROCESS_GROUP',0)
    with (control/'launcher.log').open('x',encoding='utf-8') as log:
        child=subprocess.Popen(command, cwd=ROOT, env=env, stdout=log, stderr=subprocess.STDOUT, creationflags=flags)
        deadline=time.monotonic()+1200
        try:
            manifest=None
            while time.monotonic()<deadline:
                if child.poll() is not None:
                    raise RuntimeError(f'owned runner exited before startup (code {child.returncode}); see {control / "launcher.log"}')
                try:
                    manifest=validate_manifest(json.loads((control/'active.json').read_text(encoding='utf-8')))
                    break
                except (FileNotFoundError, json.JSONDecodeError):
                    time.sleep(.25)
            if manifest is None:
                raise TimeoutError('owned runner startup exceeded its bound')
            for key in KEYS: print(manifest[key], flush=True)
            child.wait(timeout=max(1, deadline-time.monotonic()+40))
            if child.returncode != 0: raise RuntimeError(f'owned runner exited with code {child.returncode}; see {control / "launcher.log"}')
        except (KeyboardInterrupt, OSError, ValueError, RuntimeError, subprocess.TimeoutExpired, TimeoutError):
            if child.poll() is None:
                cancel_and_join(child, CONTROL_ROOT, control)
            raise
    return 0

if __name__ == '__main__':
    try: raise SystemExit(main())
    except (OSError, ValueError, RuntimeError, subprocess.TimeoutExpired, TimeoutError, KeyboardInterrupt) as exc:
        print(str(exc),file=sys.stderr)
        raise SystemExit(1)
