"""Offline DreamEcho D0 schema, reference, examples and OpenAPI validation."""
from __future__ import annotations

import argparse
import json
import re
from pathlib import Path
import sys
from urllib.parse import unquote, urldefrag, urlsplit

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT))
from scripts.dreamecho_paths import plain_path


def check_versioned_namespace(uri: str) -> None:
    if re.fullmatch(r'/(?:api|internal)/dreamecho/v[1-9][0-9]*/[^/?#\s][^?#\s]*', uri) is None:
        raise ValueError('operation outside versioned namespace: ' + uri)


def check_public_role(uri: str, operation: dict) -> None:
    if uri.startswith('/api/dreamecho/') and operation.get('x-dreamecho-required-role') not in ('PLAYER', 'AUTHOR', 'OPERATOR'):
        raise ValueError('public operation requires one explicit supported current role: ' + uri)


def check_security(uri: str, requirements: list[dict], *, method: str | None = None,
                   operation: dict | None = None) -> None:
    # AUTHOR has its own signed body. A World run capability would invent a
    # World identity for an editor task. Only this exact protocol may differ.
    if uri == '/internal/dreamecho/v1/author-text-executions':
        op = operation or {}
        body = op.get('requestBody', {})
        policy = op.get('x-dreamecho-policy', {})
        expected_schema = {'$ref': '#/components/schemas/AuthorRuntimeTextExecutionRequestV1'}
        if (method != 'post' or op.get('operationId') != 'dreamechoExecuteAuthorTextRuntime'
                or body.get('required') is not True
                or body.get('content', {}).get('application/json', {}).get('schema') != expected_schema
                or op.get('parameters', []) != []
                or policy.get('authorization') != 'Independent HMAC AUTHOR grant in the closed body; not a World runCapability/header or browser session.'
                or any(policy.get(key) is not False for key in
                       ('defaultCLIEnabled', 'D0ProductionReadiness', 'publicRoute'))):
            raise ValueError('AUTHOR Runtime requires exact independent signed-body authorization: ' + uri)
        required = {'serviceBearer', 'mutualTLS'}
    elif uri == '/internal/dreamecho/v2/author-capability-executions':
        op = operation or {}
        policy = op.get('x-dreamecho-policy', {})
        body = op.get('requestBody', {})
        if (method != 'post' or op.get('operationId') != 'executeAuthorCapabilityV2'
                or op.get('x-dreamecho-required-role') != 'CORE_SERVICE'
                or body.get('required') is not True
                or body.get('content', {}).get('application/json', {}).get('schema') !=
                   {'$ref': '#/components/schemas/AuthorCapabilityTextExecutionRequestV2'}
                or op.get('parameters') != [{'name': 'X-DreamEcho-Runtime-Result', 'in': 'header',
                    'required': True, 'schema': {'type': 'string', 'const': 'author-capability-v2'}}]
                or policy.get('authorization') != 'Independent HMAC AUTHOR V2 grant in the closed body; exact original dispatch and supplier binding, never a World runCapability or browser session.'
                or any(policy.get(key) is not False for key in
                       ('defaultEnabled', 'D0ProductionReadiness', 'publicRoute'))):
            raise ValueError('AUTHOR V2 requires exact independent signed-body authorization: ' + uri)
        required = {'serviceBearer', 'mutualTLS'}
    elif uri == '/internal/dreamecho/v2/image-video-executions':
        op = operation or {}
        policy = op.get('x-dreamecho-policy', {})
        body = op.get('requestBody', {})
        if (method != 'post' or op.get('operationId') != 'executeImageVideoV2'
                or op.get('x-dreamecho-required-role') != 'CORE_SERVICE'
                or body.get('required') is not True
                or body.get('content', {}).get('application/json', {}).get('schema') !=
                   {'$ref': '#/components/schemas/ImageVideoRuntimeRequestV2'}
                or op.get('parameters') != [{'name': 'X-DreamEcho-Runtime-Result', 'in': 'header',
                    'required': True, 'schema': {'type': 'string', 'const': 'image-video-v2'}}]
                or policy.get('authorization') != 'Independent HMAC visual V2 grant in the closed body; exact original once-consumed dispatch, action and supplier binding, never a World runCapability or browser session.'
                or any(policy.get(key) is not False for key in
                       ('defaultEnabled', 'D0ProductionReadiness', 'publicRoute'))):
            raise ValueError('Visual V2 requires exact independent signed-body authorization: ' + uri)
        required = {'serviceBearer', 'mutualTLS'}
    elif uri == '/internal/dreamecho/v1/player-tts-executions':
        op = operation or {}
        policy = op.get('x-dreamecho-policy', {})
        body = op.get('requestBody', {})
        if (method != 'post' or op.get('operationId') != 'executePlayerTTS'
                or body.get('required') is not True
                or body.get('content', {}).get('application/json', {}).get('schema') !=
                   {'$ref': '#/components/schemas/PlayerMediaRuntimeRequestV1'}
                or op.get('parameters') != [{'name': 'X-DreamEcho-Runtime-Result', 'in': 'header',
                    'required': True, 'schema': {'const': 'player-tts-v1'}}]
                or policy.get('authorization') != 'Independent HMAC PLAYER media grant in the closed body; original World run identifies a source, never a reusable procurement capability.'
                or any(policy.get(key) is not False for key in
                       ('defaultCLIEnabled', 'D0ProductionReadiness', 'publicRoute'))):
            raise ValueError('PLAYER media Runtime requires exact independent signed-body authorization: ' + uri)
        required = {'serviceBearer', 'mutualTLS'}
    else:
        required = {'serviceBearer', 'mutualTLS', 'runCapability'} if uri.startswith('/internal/dreamecho/') else {'principalBearer'}
    if not requirements or any(not requirement or set(requirement) != required or any(scopes for scopes in requirement.values())
                               for requirement in requirements):
        raise ValueError('anonymous or weakened authentication alternative: ' + uri)


def read_json(path: Path) -> dict | list | str | int | float | bool | None:
    def unique_pairs(pairs):
        result = {}
        for key, value in pairs:
            if key in result:
                raise ValueError(f'duplicate JSON key {key!r} in {path.name}')
            result[key] = value
        return result
    return json.loads(path.read_text('utf-8'), object_pairs_hook=unique_pairs,
                      parse_constant=lambda value: (_ for _ in ()).throw(ValueError('nonfinite JSON ' + value)))


def check_references(root: Path, paths: list[Path]) -> int:
    boundary = (root / 'contracts').resolve()
    for path in paths:
        plain_path(root, path)
    documents = {p.resolve(): read_json(p) for p in paths}
    identities = {d['$id']: p for p, d in documents.items() if isinstance(d, dict) and '$id' in d}
    if len(identities) != sum(isinstance(d, dict) and '$id' in d for d in documents.values()):
        raise ValueError('duplicate schema identity')
    count = 0
    for path, doc in list(documents.items()):
        stack = [doc]
        while stack:
            value = stack.pop()
            if isinstance(value, dict):
                if '$ref' in value:
                    ref, fragment = urldefrag(value['$ref'])
                    if ref in identities:
                        target = identities[ref]
                    elif urlsplit(ref).scheme:
                        raise ValueError('network/unregistered reference forbidden: ' + ref)
                    else:
                        target = (path.parent / unquote(ref)).resolve() if ref else path
                    if not target.is_relative_to(boundary):
                        raise ValueError('reference escapes contracts: ' + str(target))
                    if target not in documents:
                        raise ValueError('reference file not in canonical inventory: ' + str(target))
                    selected = documents[target]
                    try:
                        if fragment:
                            if not fragment.startswith('/'):
                                raise ValueError('only JSON pointer fragments are accepted')
                            for part in unquote(fragment)[1:].split('/'):
                                key = part.replace('~1', '/').replace('~0', '~')
                                selected = selected[int(key)] if isinstance(selected, list) else selected[key]
                    except (KeyError, TypeError, IndexError, ValueError) as exc:
                        raise ValueError(f'broken JSON pointer {value["$ref"]} in {path.name}') from exc
                    count += 1
                stack.extend(value.values())
            elif isinstance(value, list):
                stack.extend(value)
    return count


def validate(root: Path) -> dict:
    from jsonschema import Draft202012Validator, FormatChecker
    from openapi_spec_validator import validate as validate_openapi

    schema_path = root / 'contracts/json-schema/dreamecho.schema.json'
    schema = read_json(schema_path)
    Draft202012Validator.check_schema(schema)
    if schema.get('$schema') != 'https://json-schema.org/draft/2020-12/schema':
        raise ValueError('canonical schema dialect must be Draft 2020-12')
    paths = sorted((root / 'contracts').rglob('*.json'))
    refs = check_references(root, paths)
    for name, definition in schema['$defs'].items():
        Draft202012Validator.check_schema(definition)
    index = read_json(root / 'contracts/examples/index.json')
    names = set()
    accepted = rejected = 0
    for case in index['cases']:
        if case['name'] in names:
            raise ValueError('duplicate example identity')
        names.add(case['name'])
        if not case['schema'].startswith('#/$defs/'):
            raise ValueError('example schema must address canonical definition')
        selected = {'$ref': case['schema'], '$defs': schema['$defs']}
        path = (root / 'contracts/examples' / case['file']).resolve()
        if not path.is_relative_to((root / 'contracts/examples').resolve()):
            raise ValueError('example path escape')
        instance = read_json(path)
        errors = list(Draft202012Validator(selected, format_checker=FormatChecker()).iter_errors(instance))
        if (not errors) != case['valid']:
            detail = str(errors[0].message)[:500] if errors else 'invalid example was accepted'
            raise ValueError(case['name'] + ': ' + detail)
        accepted += bool(case['valid'])
        rejected += not bool(case['valid'])
    operations = set()
    operation_count = 0
    for path in sorted((root / 'contracts/generated').glob('*.openapi.json')):
        document = read_json(path)
        if document['openapi'] != '3.1.1':
            raise ValueError('unexpected OpenAPI dialect')
        validate_openapi(document)
        for uri, item in document['paths'].items():
            for method, operation in item.items():
                if method not in {'get', 'post', 'put', 'patch', 'delete', 'head', 'options'}:
                    continue
                operation_count += 1
                identity = operation['operationId']
                if identity in operations:
                    raise ValueError('duplicate OpenAPI operationId: ' + identity)
                operations.add(identity)
                check_security(uri, operation.get('security', document.get('security', [])),
                               method=method, operation=operation)
                check_public_role(uri, operation)
                check_versioned_namespace(uri)
    if operation_count == 0 or not accepted or not rejected:
        raise ValueError('contract verification inventory is empty')
    manifest = root / 'contracts/build-manifest.json'
    if manifest.exists():
        Draft202012Validator({'$ref': '#/$defs/ContractBuildManifest', '$defs': schema['$defs']},
                             format_checker=FormatChecker()).validate(read_json(manifest))
    return {'status': 'PASS', 'definitions': len(schema['$defs']), 'references': refs,
            'positiveExamples': accepted, 'negativeExamples': rejected, 'operations': operation_count}


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.parse_args()
    try:
        print(json.dumps(validate(ROOT), ensure_ascii=False))
        return 0
    except Exception as exc:
        # No request bodies or private instance data are printed by the tooling.
        print('Contract validation FAIL: ' + str(exc), file=sys.stderr)
        return 1


if __name__ == '__main__':
    raise SystemExit(main())
