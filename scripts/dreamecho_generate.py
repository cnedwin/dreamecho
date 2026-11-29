"""Deterministic DreamEcho D0 wire type/bundle and manifest builder.

Types preserve wire shape. JSON Schema remains the runtime validation authority:
static types do not prove regex, length, uniqueness or relational authorization.
Only the explicitly supported structural vocabulary is accepted; no Any fallback.
"""
from __future__ import annotations

import argparse
import copy
import hashlib
import importlib.metadata
import json
import keyword
import os
from pathlib import Path
import platform
import re
import sys
import rfc8785

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_paths import plain_path
from scripts.dreamecho_migration_inventory import canonical_migrations

GENERATOR_VERSION = 'dreamecho-d0-1'
MANAGED_DIRS = ('contracts/generated', 'packages/dreamecho-sdk-typescript/generated',
                'packages/dreamecho-sdk-python/src/dreamecho_sdk/generated',
                'services/dreamecho-core/platform/wire/generated')


def json_bytes(value: object) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2, sort_keys=True) + '\n').encode('utf-8')


def digest(raw: bytes) -> str:
    return 'sha256:' + hashlib.sha256(raw).hexdigest()


def digest_json(value: object) -> str:
    return digest(json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(',', ':')).encode())


def file_entry(root: Path, path: Path) -> dict:
    plain_path(root, path)
    raw = path.read_bytes()
    return {'path': path.relative_to(root).as_posix(), 'sha256': digest(raw), 'byteLength': len(raw)}


def migration_plan(root: Path, target: str) -> dict:
    files = canonical_migrations(root)
    entries = [file_entry(root, p) for p in files]
    identity = {'targetDatabaseIdentity': target, 'orderedMigrations': entries}
    return {'planId': digest_json(identity), **identity}


def render_types(schema: dict) -> tuple[str, str]:
    defs = schema['$defs']
    for name in defs:
        if not re.fullmatch(r'[A-Z][A-Za-z0-9]*', name) or keyword.iskeyword(name):
            raise ValueError(f'unsupported definition name {name!r}')

    def literal(value: object, lang: str) -> str:
        if lang == 'ts':
            return json.dumps(value, ensure_ascii=False)
        if value is None:
            return 'None'
        return repr(value)

    def shape(s: dict, lang: str, at: str) -> str:
        forbidden = {'patternProperties', 'anyOf', 'allOf', 'not', 'prefixItems',
                     'dependentSchemas', 'unevaluatedProperties', '$dynamicRef'} & s.keys()
        if 'not' in s:
            predicate = s['not']
            # A pure string rejection regex changes allowed values, not wire
            # structure. JSON Schema/codecs still enforce it at runtime. No
            # structural negation, union/ref shadowing or unknown predicate is
            # admitted through this deliberately narrow exception.
            if (s.get('type') == 'string' and isinstance(predicate, dict)
                    and set(predicate) == {'pattern'} and isinstance(predicate['pattern'], str)
                    and not {'$ref', 'oneOf', 'enum', 'const', 'properties', 'items',
                             'additionalProperties', 'required'} & s.keys()):
                forbidden.discard('not')
        if forbidden:
            raise ValueError(f'unsupported structural vocabulary at {at}: {sorted(forbidden)}')
        if '$ref' in s:
            ref = s['$ref']
            if not ref.startswith('#/$defs/') or ref[8:] not in defs:
                raise ValueError(f'unsupported reference {ref} at {at}')
            return ref[8:]
        if 'const' in s:
            constant = s['const']
            if isinstance(constant, list):
                if not constant or any(not isinstance(item, str) for item in constant):
                    raise ValueError(f'unsupported array constant at {at}: expected a nonempty string array')
                if lang == 'ts':
                    return 'readonly [' + ', '.join(literal(item, lang) for item in constant) + ']'
                # JSON decoders produce lists. Literal restricts member values;
                # exact length and ordering remain canonical Schema assertions.
                members = dict.fromkeys(constant)
                return 'list[Literal[' + ', '.join(literal(item, lang) for item in members) + ']]'
            if constant is not None and not isinstance(constant, (str, int, float, bool)):
                raise ValueError(f'unsupported structured constant at {at}')
            value = literal(constant, lang)
            return value if lang == 'ts' else f'Literal[{value}]'
        if 'enum' in s:
            values = [literal(v, lang) for v in s['enum']]
            return ' | '.join(values) if lang == 'ts' else 'Literal[' + ', '.join(values) + ']'
        if 'oneOf' in s:
            variants = [shape(v, lang, f'{at}.oneOf') for v in s['oneOf']]
            # TypeAlias names may themselves be forward-reference strings.
            # typing.Union resolves these recursively; PEP604's runtime `|`
            # instead tries TypedDictMeta | str for a nested alias.
            return ' | '.join(variants) if lang == 'ts' else 'Union[' + ', '.join(variants) + ']'
        kind = s.get('type')
        if isinstance(kind, list):
            variants = [shape({**s, 'type': k}, lang, at) for k in kind]
            return ' | '.join(variants) if lang == 'ts' else 'Union[' + ', '.join(variants) + ']'
        primitives = {'string': ('string', 'str'), 'integer': ('number', 'int'),
                      'number': ('number', 'float'), 'boolean': ('boolean', 'bool'),
                      'null': ('null', 'None')}
        if kind in primitives:
            return primitives[kind][0 if lang == 'ts' else 1]
        if kind == 'array':
            item = shape(s['items'], lang, at + '.items')
            return f'ReadonlyArray<{item}>' if lang == 'ts' else f'list[{item}]'
        if kind == 'object':
            if s.get('additionalProperties') is not False:
                raise ValueError(f'unsupported open object at {at}')
            props = s.get('properties', {})
            required = set(s.get('required', []))
            if not required.issubset(props):
                raise ValueError(f'required field is undefined at {at}')
            if lang == 'ts':
                fields = [f'  readonly {json.dumps(k)}{"" if k in required else "?"}: {shape(v, lang, at + "." + k)};'
                          for k, v in props.items()]
                # Identifier fields are emitted without quotes for readable SDKs.
                fields = [re.sub(r'"([A-Za-z_][A-Za-z0-9_]*)"([?:])', r'\1\2', f) for f in fields]
                return '{\n' + '\n'.join(fields) + '\n}'
            fields = []
            for k, v in props.items():
                value = shape(v, lang, at + '.' + k)
                qualifier = 'Required' if k in required else 'NotRequired'
                fields.append(f'{k!r}: {qualifier}[{value!r}]')
            # Functional TypedDict supports JSON field spellings verbatim.
            return 'TypedDict(' + repr(at.replace('.', '_')) + ', {' + ', '.join(fields) + '})'
        raise ValueError(f'unsupported schema at {at}: no explicit structural type')

    ts = ['// Generated by ' + GENERATOR_VERSION + '; edit contracts/json-schema, not this file.', '']
    py = ['"""Generated DreamEcho wire types. Validate JSON against canonical schemas at runtime."""',
          'from __future__ import annotations',
          'from typing import Literal, NotRequired, Required, TypeAlias, TypedDict, Union', '']
    for name, s in sorted(defs.items()):
        ts.append(f'export type {name} = {shape(s, "ts", name)};\n')
        expr = shape(s, 'py', name)
        if s.get('type') == 'object':
            py.append(f'{name} = {expr}\n')
        else:
            py.append(f'{name}: TypeAlias = {expr!r}\n')
    return '\n'.join(ts), '\n'.join(py)


def bundle_openapi(document: dict, schema: dict) -> dict:
    result = copy.deepcopy(document)
    result.setdefault('components', {})['schemas'] = copy.deepcopy(schema['$defs'])

    def rewrite(value: object) -> None:
        if isinstance(value, dict):
            if '$ref' in value:
                ref = value['$ref']
                prefix = '#/$defs/'
                if ref.startswith(prefix):
                    value['$ref'] = '#/components/schemas/' + ref[len(prefix):]
                elif 'dreamecho.schema.json#/$defs/' in ref:
                    value['$ref'] = '#/components/schemas/' + ref.split('#/$defs/', 1)[1]
                elif not ref.startswith('#/'):
                    raise ValueError(f'unsupported noncanonical OpenAPI reference: {ref}')
            for child in value.values():
                rewrite(child)
        elif isinstance(value, list):
            for child in value:
                rewrite(child)

    rewrite(result)
    return result


def check_or_write(root: Path, outputs: dict[str, bytes], *, write: bool) -> None:
    for name in outputs:
        path = plain_path(root, root / name)
        if not any(path.is_relative_to(root / managed) for managed in MANAGED_DIRS):
            raise ValueError('output is outside managed generated directories: ' + name)
    for folder in MANAGED_DIRS:
        base = plain_path(root, root / folder)
        for path in base.rglob('*'):
            plain_path(root, path)
    expected = set(outputs)
    actual = {p.relative_to(root).as_posix() for folder in MANAGED_DIRS
              for p in (root / folder).rglob('*') if p.is_file() and not (
                  p.parent == root / MANAGED_DIRS[2] / '__pycache__' and
                  re.fullmatch(r'types\.cpython-[0-9]{2,3}(?:\.opt-[12])?\.pyc', p.name))}
    extra = actual - expected
    if extra:
        raise ValueError('extra generated files: ' + ', '.join(sorted(extra)))
    for name, raw in outputs.items():
        path = root / name
        if write:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(raw)
        elif not path.is_file() or path.read_bytes() != raw:
            raise ValueError('generated file missing or changed: ' + name)


def build(root: Path, *, write: bool) -> dict:
    plain_path(root, root / 'contracts/build-manifest.json')
    # Validate the frozen inventory BEFORE any generated file is written.
    frozen_path = plain_path(root, root / 'docs/architecture/frozen-design-manifest.json')
    frozen = json.loads(frozen_path.read_text('utf-8'))
    if not frozen['files']:
        raise ValueError('frozen design inventory is empty')
    baseline = plain_path(root, root / 'outputs/DreamEcho-Architecture-20261030')
    actual_frozen = {p.relative_to(root).as_posix() for p in baseline.rglob('*') if p.is_file()}
    if actual_frozen != {e['path'] for e in frozen['files']}:
        raise ValueError('frozen design inventory changed')
    for entry in frozen['files']:
        if file_entry(root, root / entry['path']) != entry:
            raise ValueError('frozen design changed: ' + entry['path'])
    # Check the whole source inventory before reading or writing artifacts.
    for folder in ('contracts/json-schema', 'contracts/openapi', 'contracts/events', 'contracts/examples', 'migrations', 'scripts'):
        for path in plain_path(root, root / folder).rglob('*'):
            plain_path(root, path)
    schema = json.loads((root / 'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'))
    ts, py = render_types(schema)
    policy = json.loads((root / 'contracts/examples/accepted/Static2DSemanticsPolicy.json').read_text('utf-8'))
    semantic_identity = digest(rfc8785.dumps(policy))
    ts += '\nexport const dreamEchoStatic2DSemanticIdentity = ' + json.dumps(semantic_identity) + ' as const;\n'
    py += '\nDREAMECHO_STATIC_2D_SEMANTIC_IDENTITY = ' + repr(semantic_identity) + '\n'
    outputs = {'packages/dreamecho-sdk-typescript/generated/types.ts': (ts + '\n').encode(),
               'packages/dreamecho-sdk-python/src/dreamecho_sdk/generated/types.py': (py + '\n').encode(),
               'services/dreamecho-core/platform/wire/generated/presentation.go':
                   ('// Code generated by ' + GENERATOR_VERSION + '; DO NOT EDIT.\npackage generated\n\nconst Static2DSemanticIdentity = ' + json.dumps(semantic_identity) + '\n').encode()}
    for path in sorted((root / 'contracts/openapi').glob('*.json')):
        outputs['contracts/generated/' + path.name] = json_bytes(bundle_openapi(json.loads(path.read_text('utf-8')), schema))
    check_or_write(root, outputs, write=write)
    inputs = sorted({p for folder in ('contracts/json-schema', 'contracts/openapi', 'contracts/events', 'contracts/examples')
                     for p in (root / folder).rglob('*.json')} |
                    {p for p in (root / 'migrations').glob('*.sql')} |
                    {p for p in (root / 'scripts').glob('*.py')} |
                    {root / 'requirements-d0.lock', root / 'architecture-policy.json', root / 'pnpm-lock.yaml',
                     root / 'toolchain.json'}, key=lambda p: p.relative_to(root).as_posix())
    manifest = {
        'schemaVersion': '1',
        'compatibility': {'publicApiVersion': '1', 'internalApiVersion': '1',
                          'presentationSchemaVersions': ['1'], 'clientProtocolVersions': ['1'],
                          'jsonSchemaDialect': '2020-12',
                          'databaseMigrationCount': len(canonical_migrations(root))},
        'generatedAt': os.environ.get('DREAMECHO_BUILD_TIMESTAMP', '2026-10-31T00:00:00Z'),
        'tooling': {'python': platform.python_version(), 'jsonschema': importlib.metadata.version('jsonschema'),
                    'referencing': importlib.metadata.version('referencing'), 'generatorVersion': GENERATOR_VERSION,
                    'openapiSpecValidator': importlib.metadata.version('openapi-spec-validator'),
                    'psycopg': importlib.metadata.version('psycopg')},
        'inputs': [file_entry(root, p) for p in inputs],
        'generatedFiles': [{'path': name, 'sha256': digest(raw), 'byteLength': len(raw)} for name, raw in sorted(outputs.items())],
        'migrationPlan': migration_plan(root, 'dreamecho-disposable-d0'),
        'frozenDesignFiles': frozen['files'],
    }
    manifest = {'buildId': digest_json(manifest), **manifest}
    raw = json_bytes(manifest)
    path = plain_path(root, root / 'contracts/build-manifest.json')
    if write:
        path.write_bytes(raw)
    elif not path.is_file() or path.read_bytes() != raw:
        raise ValueError('ContractBuildManifest drift; regenerate after reviewing source changes')
    return manifest


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--write', action='store_true', help='Generate reviewed outputs; default compares without mutation')
    args = parser.parse_args()
    try:
        manifest = build(ROOT, write=args.write)
        print(json.dumps({'status': 'PASS', 'mode': 'write' if args.write else 'check',
                          'buildId': manifest['buildId'], 'generatedFiles': len(manifest['generatedFiles'])}))
        return 0
    except (ValueError, KeyError, OSError) as exc:
        print('FAIL: ' + str(exc))
        return 1


if __name__ == '__main__':
    raise SystemExit(main())
