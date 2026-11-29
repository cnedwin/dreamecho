"""Resolve generated Python annotations, including nested and forward aliases."""
from __future__ import annotations

import json
from pathlib import Path
import sys
from types import ModuleType
from typing import Required, Union, get_type_hints, is_typeddict
import unittest

from scripts.dreamecho_generate import render_types

ROOT = Path(__file__).resolve().parents[2]


class PythonWireGenerationTests(unittest.TestCase):
    def resolve(self, schema):
        _, source = render_types(schema)
        name = 'dreamecho_generated_annotation_test'
        module = ModuleType(name)
        sys.modules[name] = module
        self.addCleanup(sys.modules.pop, name, None)
        exec(compile(source, name, 'exec'), module.__dict__)
        hints = {name: get_type_hints(value, include_extras=True)
                 for name, value in vars(module).items() if is_typeddict(value)}
        self.assertTrue(hints)
        return module, hints

    def test_nested_union_aliases_resolve_to_actual_object_types(self):
        schema = {'$defs': {
            'AEvent': {'type': 'object', 'additionalProperties': False,
                       'properties': {'kind': {'const': 'event'}}, 'required': ['kind']},
            'BActor': {'type': 'object', 'additionalProperties': False,
                       'properties': {'kind': {'const': 'actor'}}, 'required': ['kind']},
            'CActorChoice': {'oneOf': [{'$ref': '#/$defs/AEvent'}, {'$ref': '#/$defs/BActor'}]},
            'DContextChoice': {'oneOf': [{'$ref': '#/$defs/AEvent'}, {'$ref': '#/$defs/CActorChoice'}]},
            'EEnvelope': {'type': 'object', 'additionalProperties': False,
                          'properties': {'context': {'$ref': '#/$defs/DContextChoice'},
                                         'nullable': {'type': ['string', 'null']},
                                         'contexts': {'type': 'array', 'items': {'$ref': '#/$defs/DContextChoice'}}},
                          'required': ['context', 'nullable', 'contexts']},
        }}
        module, hints = self.resolve(schema)
        choice = Union[module.AEvent, module.BActor]
        self.assertEqual(hints['EEnvelope']['context'], Required[choice])
        self.assertEqual(hints['EEnvelope']['contexts'], Required[list[choice]])
        self.assertEqual(hints['EEnvelope']['nullable'], Required[Union[str, None]])

    def test_all_canonical_typeddicts_have_resolvable_annotations(self):
        schema = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_text('utf-8'))
        _, hints = self.resolve(schema)
        self.assertIn('RuntimeActorStep', hints)
        self.assertIn('CoreTurnCandidate', hints)


if __name__ == '__main__':
    unittest.main()
