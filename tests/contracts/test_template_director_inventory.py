"""Tests use byte-identical source deltas and the separately frozen V5 patch."""
import copy
import hashlib
import json
from pathlib import Path
import unittest

from tests.contracts.template_director_inventory import DEFINITION_HASHES, SLOTS, _digest, restore_pre_template_director_definitions
from tests.contracts.later_playtest_projection_inventory import restore_pre_world_editor_v5_definitions
from tests.contracts.test_later_playtest_projection_inventory import fixture as world_fixture

FIXTURES = Path(__file__).parent / 'fixtures'
FILES = {
    'template': ('template-schema-additions.json', 'cd11d35016a4e00794a58267eba9458c4ceb7abe97bacc0ca433f306fd2f06fa'),
    'director': ('director-schema-additions.json', 'e40131bc71d324b24f97dbbd94bc5e7745a827b30fddabaab733f337ce799aa8'),
}
LAYERS = {name: json.loads((FIXTURES / filename).read_text(encoding='utf-8')) for name, (filename, _) in FILES.items()}


def layered_fixture():
    result = world_fixture('after')
    for layer in ('template', 'director'):
        result.update(copy.deepcopy(LAYERS[layer]['definitions']))
        for name, additions in LAYERS[layer]['propertyAdditions'].items():
            result[name]['properties'].update(copy.deepcopy(additions))
    return result


class TestTemplateDirectorInverse(unittest.TestCase):
    def test_frozen_sources_match_every_embedded_hash_and_slot(self):
        self.assertEqual({name: len(v) for name, v in DEFINITION_HASHES.items()}, {'template': 6, 'director': 17})
        for name, (filename, expected) in FILES.items():
            self.assertEqual(hashlib.sha256((FIXTURES / filename).read_bytes()).hexdigest(), expected)
            delta = LAYERS[name]
            self.assertEqual(set(delta['definitions']), set(DEFINITION_HASHES[name]))
            for key, value in delta['definitions'].items():
                self.assertEqual(_digest(value), DEFINITION_HASHES[name][key])
            self.assertEqual({(parent, key): value for parent, additions in delta['propertyAdditions'].items() for key, value in additions.items()}, {(parent, key): value for parent, key, value in SLOTS[name]})

    def test_exact_inverse_then_world_v5_inverse(self):
        source = layered_fixture()
        original = copy.deepcopy(source)
        result = restore_pre_template_director_definitions(source)
        self.assertEqual(result, world_fixture('after'))
        self.assertEqual(source, original)
        self.assertIsNot(result['UnknownSentinel'], source['UnknownSentinel'])
        self.assertEqual(restore_pre_template_director_definitions(result), result)
        world = restore_pre_world_editor_v5_definitions(result)
        self.assertEqual(world['UnknownSentinel'], {'keep': ['雪', 1]})

    def test_each_definition_missing_or_edited_is_rejected(self):
        for layer, hashes in DEFINITION_HASHES.items():
            for name in hashes:
                for change in ('missing', 'edited'):
                    with self.subTest(layer=layer, name=name, change=change):
                        source = layered_fixture()
                        if change == 'missing': del source[name]
                        else: source[name]['unexpected'] = True
                        with self.assertRaises(AssertionError): restore_pre_template_director_definitions(source)

    def test_each_property_missing_or_edited_is_rejected(self):
        for layer, slots in SLOTS.items():
            for parent, key, _ in slots:
                for change in ('missing', 'edited'):
                    with self.subTest(layer=layer, parent=parent, change=change):
                        source = layered_fixture()
                        if change == 'missing': del source[parent]['properties'][key]
                        else: source[parent]['properties'][key] = {'$ref': '#/$defs/Other'}
                        with self.assertRaises(AssertionError): restore_pre_template_director_definitions(source)

    def test_missing_parent_and_out_of_order_layer_rejected(self):
        source = layered_fixture(); del source['ContentDefinition']['properties']
        with self.assertRaises(AssertionError): restore_pre_template_director_definitions(source)
        source = layered_fixture()
        for name in DEFINITION_HASHES['template']: del source[name]
        del source['ContentDefinition']['properties']['componentAssembly']
        with self.assertRaises(AssertionError): restore_pre_template_director_definitions(source)

    def test_live_other_layers_never_removed_by_this_inverse(self):
        schema = Path(__file__).resolve().parents[2] / 'contracts/json-schema/dreamecho.schema.json'
        definitions = json.loads(schema.read_text(encoding='utf-8'))['$defs']
        result = restore_pre_template_director_definitions(definitions)
        self.assertEqual(set(definitions) - set(result), set(DEFINITION_HASHES['template']) | set(DEFINITION_HASHES['director']))
        # Either strict V5 inverse works, or it reports an independently changed layer.
        try:
            restore_pre_world_editor_v5_definitions(result)
        except AssertionError as exc:
            self.assertTrue(str(exc), 'strict rejection must identify the unapproved state')

if __name__ == '__main__': unittest.main()
