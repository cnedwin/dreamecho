"""Explicitly prepare the SHA-pinned PSI parser cache; never called by the gate.

Only published artifacts from Maven Central are fetched. A gate invocation is
offline and must fail if this separate installation step has not completed.
"""
from __future__ import annotations

import argparse
import hashlib
import json
from pathlib import Path
import urllib.request
import uuid

BASE = Path(__file__).resolve().parent / 'kotlin'
REPOSITORY = 'https://repo.maven.apache.org/maven2/'


def install(cache: Path, verify_only: bool = False) -> int:
    manifest = json.loads((BASE / 'parser-dependencies.json').read_text('utf-8'))
    if manifest['schemaVersion'] != '1' or manifest['parserVersion'] != 'kotlin-2.4.10-psi':
        raise ValueError('Unexpected parser manifest')
    count = 0
    for item in manifest['dependencies']:
        group, name, version, filename = (item[key] for key in ('group', 'name', 'version', 'file'))
        if any(not value or '/' in value or '\\' in value or value in {'.', '..'} for value in (group, name, version, filename)):
            raise ValueError('Invalid parser coordinate')
        relative = Path(*group.split('.'), name, version, filename)
        target = cache / relative
        if target.resolve() != target.absolute():
            raise ValueError('Parser installation path traverses a link')
        if target.is_file():
            if hashlib.sha256(target.read_bytes()).hexdigest() != item['sha256']:
                raise ValueError('Existing parser artifact differs from its locked hash')
        elif verify_only:
            raise ValueError('Pinned parser artifact is missing')
        else:
            url = REPOSITORY + relative.as_posix()
            with urllib.request.urlopen(url, timeout=60) as response:
                if not response.geturl().startswith(REPOSITORY):
                    raise ValueError('Unexpected artifact repository redirect')
                raw = response.read(128 * 1024 * 1024 + 1)
            if len(raw) > 128 * 1024 * 1024 or hashlib.sha256(raw).hexdigest() != item['sha256']:
                raise ValueError('Downloaded parser artifact differs from its locked hash')
            target.parent.mkdir(parents=True, exist_ok=True)
            temporary = target.with_name(filename + '.' + uuid.uuid4().hex + '.part')
            try:
                temporary.write_bytes(raw)
                temporary.replace(target)
            finally:
                temporary.unlink(missing_ok=True)
        count += 1
    if count != 8:
        raise ValueError('Unexpected parser artifact inventory')
    return count


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--cache', required=True, type=Path, help='Explicit Maven-layout artifact directory')
    parser.add_argument('--verify-only', action='store_true')
    args = parser.parse_args()
    try:
        count = install(args.cache.resolve(), args.verify_only)
    except (OSError, ValueError, KeyError, TypeError):
        parser.exit(1, 'Pinned Kotlin parser cache installation/verification failed\n')
    print(f'Pinned Kotlin parser cache verified: {count} artifacts')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
