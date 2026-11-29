"""Wire arrays keep list shape; canonical Schema owns exact runtime equality."""
from __future__ import annotations

import copy
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile
from types import ModuleType
from typing import Literal, Required, get_args, get_origin, get_type_hints
import unittest

from jsonschema import Draft202012Validator

from scripts.dreamecho_generate import render_types


ROOT = Path(__file__).resolve().parents[2]
KINDS = ['scene', 'dialogue', 'expression', 'gesture']


def constant_array_schema(values=None, alias='CueKinds'):
    values = copy.deepcopy(KINDS if values is None else values)
    return {
        '$schema': 'https://json-schema.org/draft/2020-12/schema',
        '$ref': '#/$defs/Envelope',
        '$defs': {
            alias: {'type': 'array', 'const': values},
            'Envelope': {
                'type': 'object', 'additionalProperties': False,
                'properties': {
                    'kinds': {'$ref': f'#/$defs/{alias}'},
                    'inline': {'type': 'array', 'const': copy.deepcopy(values)},
                },
                'required': ['kinds', 'inline'],
            },
        },
    }


class ConstantArrayCodegenTests(unittest.TestCase):
    def resolve(self, schema):
        _, source = render_types(schema)
        name = f'dreamecho_constant_array_codegen_{id(self)}'
        module = ModuleType(name)
        sys.modules[name] = module
        self.addCleanup(sys.modules.pop, name, None)
        exec(compile(source, '<generated constant-array module>', 'exec'), module.__dict__)
        return get_type_hints(module.Envelope, globalns=module.__dict__,
                              localns=module.__dict__, include_extras=True)

    def assert_wire_literals(self, annotation, expected):
        self.assertIs(get_origin(annotation), Required)
        wire = get_args(annotation)[0]
        self.assertIs(get_origin(wire), list)
        members = get_args(wire)
        self.assertEqual(len(members), 1)
        self.assertIs(get_origin(members[0]), Literal)
        self.assertEqual(get_args(members[0]), expected)

    def test_python_named_and_inline_constant_arrays_resolve_as_required_wire_lists(self):
        hints = self.resolve(constant_array_schema())
        for field in ('kinds', 'inline'):
            with self.subTest(field=field):
                self.assert_wire_literals(hints[field], ('scene', 'dialogue', 'expression', 'gesture'))

    def test_python_deduplicates_members_without_rejecting_empty_or_escaped_strings(self):
        values = ['dialogue', '', 'dialogue', '岚星', 'quote"\\\n', 'scene', '']
        hints = self.resolve(constant_array_schema(values, alias='LiteralWords'))
        self.assert_wire_literals(hints['kinds'], ('dialogue', '', '岚星', 'quote"\\\n', 'scene'))

    def test_typescript_exact_positions_length_members_and_readonly_are_enforced(self):
        schema = constant_array_schema()
        schema['$defs']['Words'] = {'const': ['', '岚星', 'quote"\\\n', '岚星']}
        schema['$defs']['Ordinary'] = {'type': 'array', 'items': {'type': 'string'}}
        scalars = {'Text': 'fixed', 'Integer': 7, 'Yes': True, 'No': False, 'Nothing': None}
        schema['$defs'].update({name: {'const': value} for name, value in scalars.items()})
        source, _ = render_types(schema)
        words = json.dumps(['', '岚星', 'quote"\\\n', '岚星'], ensure_ascii=False)
        consumer = '''import type {CueKinds, Envelope, Words, Ordinary, Text, Integer, Yes, No, Nothing} from './types';
const frozen = ['scene', 'dialogue', 'expression', 'gesture'] as const;
const admitted: CueKinds = frozen;
const envelope: Envelope = {kinds: frozen, inline: frozen};
// @ts-expect-error exact order is part of the tuple
const wrongOrder: CueKinds = ['dialogue', 'scene', 'expression', 'gesture'];
// @ts-expect-error every position is required
const tooShort: CueKinds = ['scene', 'dialogue', 'expression'];
// @ts-expect-error no trailing position is admitted
const tooLong: CueKinds = ['scene', 'dialogue', 'expression', 'gesture', 'scene'];
// @ts-expect-error the last position is exactly gesture
const wrongValue: CueKinds = ['scene', 'dialogue', 'expression', 'voice'];
// @ts-expect-error a known slot still cannot be assigned
admitted[0] = 'scene';
// @ts-expect-error the array has no mutable push operation
admitted.push('gesture');
const ordinary: Ordinary = ['any', 'length', 'of', 'strings'];
const ordinaryEmpty: Ordinary = [];
const text: Text = 'fixed'; const integer: Integer = 7;
const yes: Yes = true; const no: No = false; const nothing: Nothing = null;
// @ts-expect-error scalar boolean must not turn into an integer constant
const badInteger: Integer = true;
// @ts-expect-error scalar false is preserved
const badFalse: No = true;
'''
        consumer += f'const words: Words = {words} as const;\n'
        node = shutil.which('node')
        self.assertIsNotNone(node, 'installed Node is required for the actual compiler test')
        compiler = ROOT / 'node_modules/typescript/bin/tsc'
        self.assertTrue(compiler.is_file(), 'installed TypeScript compiler is required')
        owned_work = ROOT / 'work/private-playtest'
        owned_work.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(prefix='constant-array-', dir=owned_work) as temp:
            directory = Path(temp)
            (directory / 'types.ts').write_text(source, encoding='utf-8', newline='\n')
            (directory / 'consumer.ts').write_text(consumer, encoding='utf-8', newline='\n')
            result = subprocess.run(
                [node, str(compiler), '--noEmit', '--strict', '--skipLibCheck', '--pretty', 'false',
                 '--target', 'ES2022', '--module', 'ESNext', '--moduleResolution', 'Bundler',
                 str(directory / 'consumer.ts')],
                cwd=directory, capture_output=True, text=True, encoding='utf-8', timeout=30,
                env=dict(os.environ, NO_COLOR='1'),
            )
            self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
            self.assertFalse((directory / 'consumer.js').exists(), 'noEmit must not write JavaScript')

    def test_json_schema_keeps_exact_original_order_and_length(self):
        schema = constant_array_schema()
        original = copy.deepcopy(schema)
        render_types(schema)
        self.assertEqual(schema, original)
        Draft202012Validator.check_schema(schema)
        validator = Draft202012Validator(schema)
        value = {'kinds': list(KINDS), 'inline': list(KINDS)}
        self.assertTrue(validator.is_valid(value))
        for bad in (['dialogue', 'scene', 'expression', 'gesture'], KINDS[:-1], KINDS + ['scene'],
                    ['scene', 'dialogue', 'expression', 'voice'], ['scene', 'dialogue', 'expression', True]):
            with self.subTest(value=bad):
                self.assertFalse(validator.is_valid({**value, 'kinds': bad}))

    def test_unsupported_array_and_structured_constants_fail_closed(self):
        invalid = [[], [[]], [{'kind': 'scene'}], ['scene', []], ['scene', {}], ['scene', ()],
                   [1], [True], [False], [None], ['scene', 1], ['scene', True],
                   {}, {'kind': 'scene'}, (), ('scene', 'dialogue')]
        for value in invalid:
            for nested in (False, True):
                with self.subTest(value=value, nested=nested), self.assertRaises(ValueError):
                    node = {'const': value}
                    if nested:
                        node = {'type': 'object', 'additionalProperties': False,
                                'properties': {'kinds': node}, 'required': ['kinds']}
                    render_types({'$defs': {'Envelope': node}})

    def test_scalar_constants_keep_exact_python_literal_values(self):
        values = {'text': '', 'integer': 7, 'yes': True, 'no': False, 'nothing': None}
        schema = {'$defs': {'Envelope': {'type': 'object', 'additionalProperties': False,
                                         'properties': {name: {'const': value} for name, value in values.items()},
                                         'required': list(values)}}}
        hints = self.resolve(schema)
        for name, expected in values.items():
            with self.subTest(name=name):
                annotation = hints[name]
                self.assertIs(get_origin(annotation), Required)
                literal = get_args(annotation)[0]
                self.assertIs(get_origin(literal), Literal)
                actual = get_args(literal)
                self.assertEqual(actual, (expected,))
                self.assertIs(type(actual[0]), type(expected))

    def test_ordinary_schema_arrays_remain_unconstrained_wire_lists(self):
        schema = {'$defs': {'Words': {'type': 'array', 'items': {'type': 'string'}},
                           'Envelope': {'type': 'object', 'additionalProperties': False,
                                        'properties': {'words': {'$ref': '#/$defs/Words'}},
                                        'required': ['words']}}}
        hints = self.resolve(schema)
        self.assertEqual(hints['words'], Required[list[str]])


if __name__ == '__main__':
    unittest.main()
