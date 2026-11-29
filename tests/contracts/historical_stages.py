"""Load exact historical contract inputs and verify the recorded publication transition."""

from functools import lru_cache
import hashlib
import json
from pathlib import Path

import rfc8785


FIXTURES = Path(__file__).parent / 'fixtures' / 'historical'
SOURCES = {
    'schema': 'contracts/json-schema/dreamecho.schema.json',
    'examples': 'contracts/examples/index.json',
    'public': 'contracts/openapi/public.openapi.json',
    'internal': 'contracts/openapi/internal.openapi.json',
    'runtime': 'contracts/openapi/runtime.openapi.json',
}


def digest(value):
    return hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def contract_inventory():
    return json.loads((FIXTURES / 'stages.json').read_bytes())


@lru_cache(maxsize=None)
def _stage_bytes(stage, kind):
    identity = contract_inventory()['stages'][stage][kind]
    raw = (FIXTURES / identity['file']).read_bytes()
    if hashlib.sha256(raw).hexdigest() != identity['sha256']:
        raise AssertionError(f'historical {stage}/{kind} bytes changed')
    return raw


def stage_document(stage, kind):
    return json.loads(_stage_bytes(stage, kind))


def parts(kind, document):
    """Keep metadata and independently identify full definitions, cases or path items."""
    field = '$defs' if kind == 'schema' else 'cases' if kind == 'examples' else 'paths'
    metadata = {name: body for name, body in document.items() if name != field}
    rows = document[field]
    if kind == 'examples':
        metadata['caseOrder'] = [case['name'] for case in rows]
        rows = {case['name']: case for case in rows}
        if len(rows) != len(metadata['caseOrder']):
            raise AssertionError('duplicate example name in reviewed inventory')
    return metadata, rows


def publication_delta(kind, earlier, current):
    previous_meta, previous = parts(kind, earlier)
    current_meta, current_rows = parts(kind, current)
    changes = {}
    for name in previous.keys() | current_rows.keys():
        old = digest(previous[name]) if name in previous else None
        new = digest(current_rows[name]) if name in current_rows else None
        if old != new:
            changes[name] = [old, new]
    return {'metadata': [digest(previous_meta), digest(current_meta)], 'changes': changes}


def verify_publication_document(kind, current):
    identity = contract_inventory()['publication'][kind]
    expected = json.loads((FIXTURES / 'publication-delta.json').read_bytes())[kind]
    if digest(expected) != identity['deltaSha256']:
        raise AssertionError(f'recorded publication delta for {kind} changed')
    earlier = stage_document('856', kind)
    if publication_delta(kind, earlier, current) != expected:
        raise AssertionError(f'unregistered live {kind} change since the 856 stage')
    if digest(current) != identity['documentSha256']:
        raise AssertionError(f'live {kind} document differs from the reviewed publication')
