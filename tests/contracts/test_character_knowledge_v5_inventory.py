from copy import deepcopy
import json
from pathlib import Path
import unittest

from tests.contracts.character_knowledge_v5_inventory import (
    KNOWLEDGE_V5_DIGESTS, KNOWLEDGE_V5_EXAMPLES,
    restore_pre_character_knowledge_v5_definitions as inverse,
    restore_pre_character_knowledge_v5_examples as inverse_examples,
)
from tests.contracts.character_profile_v4_inventory import restore_pre_character_profile_v4_definitions

ROOT = Path(__file__).resolve().parents[2]


class CharacterKnowledgeV5Inventory(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.defs = json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']
        cls.examples = json.loads((ROOT/'contracts/examples/index.json').read_bytes())['cases']

    def test_exact_two_definitions_and_only_two_appended_slots_are_removed(self):
        source = deepcopy(self.defs)
        before = inverse(source)
        self.assertEqual(set(source) - set(before), set(KNOWLEDGE_V5_DIGESTS))
        self.assertEqual(set(before) - set(source), set())
        changed = {name for name in before if before[name] != source[name]}
        self.assertEqual(changed, {'CharacterAssetDefinition', 'GenerationAdoptionRequestV1'})
        self.assertEqual(before['CharacterAssetDefinition']['oneOf'], source['CharacterAssetDefinition']['oneOf'][:-1])
        self.assertEqual(before['GenerationAdoptionRequestV1']['oneOf'][0]['properties']['definition']['oneOf'], source['GenerationAdoptionRequestV1']['oneOf'][0]['properties']['definition']['oneOf'][:-1])
        self.assertEqual(inverse(before), before)
        self.assertEqual(inverse({'UnregisteredOnly': {'const': 'keep'}}), {'UnregisteredOnly': {'const': 'keep'}})
        self.assertEqual(source, self.defs)

    def test_removed_inventory_and_slots_refuse_partial_edited_and_reordered_mutants(self):
        mutants = [
            lambda d: d.pop('CharacterKnowledgeV5'),
            lambda d: d['CharacterKnowledgeV5']['properties']['entries'].__setitem__('maxItems', 201),
            lambda d: d['CharacterAssetDefinitionV5']['properties'].__setitem__('unexpected', {'type': 'string'}),
            lambda d: d['CharacterAssetDefinition']['oneOf'].reverse(),
            lambda d: d['CharacterAssetDefinition']['oneOf'].pop(),
            lambda d: d['GenerationAdoptionRequestV1']['oneOf'][0]['properties']['definition']['oneOf'][-1].__setitem__('unexpected', True),
            lambda d: d['GenerationAdoptionRequestV1']['oneOf'][0]['properties']['definition']['oneOf'].pop(),
        ]
        for mutate in mutants:
            changed = deepcopy(self.defs)
            mutate(changed)
            saved = deepcopy(changed)
            with self.assertRaises(AssertionError):
                inverse(changed)
            self.assertEqual(changed, saved)
        orphan = deepcopy(self.defs)
        for name in KNOWLEDGE_V5_DIGESTS:
            del orphan[name]
        with self.assertRaises(AssertionError):
            inverse(orphan)

    def test_unknown_siblings_prior_mutations_and_runtime_references_are_not_hidden(self):
        changed = deepcopy(self.defs)
        changed['UnregisteredV5Sentinel'] = {'const': 'retained'}
        changed['CharacterKnowledgeV2']['properties']['entries']['maxItems'] = 63
        restored = inverse(changed)
        self.assertEqual(restored['UnregisteredV5Sentinel'], changed['UnregisteredV5Sentinel'])
        self.assertEqual(restored['CharacterKnowledgeV2'], changed['CharacterKnowledgeV2'])
        self.assertEqual(restored['CharacterBehaviorConfigurationV1'], changed['CharacterBehaviorConfigurationV1'])
        self.assertEqual(restored['SupportedPublicPlaytestProjection'], changed['SupportedPublicPlaytestProjection'])
        changed = deepcopy(self.defs)
        changed['CharacterProfileV4']['properties']['age']['unexpected'] = True
        with self.assertRaises(AssertionError):
            restore_pre_character_profile_v4_definitions(changed)

    def test_examples_require_the_complete_exact_registered_pair_and_keep_unknown_cases(self):
        sentinel = {'name': 'unregistered_V5_sentinel', 'valid': False}
        old = inverse_examples(self.examples + [sentinel])
        self.assertEqual(old[-1], sentinel)
        self.assertEqual(len(old), len(self.examples) - len(KNOWLEDGE_V5_EXAMPLES) + 1)
        self.assertEqual(inverse_examples(old), old)
        for mutant in ('missing', 'duplicate', 'edited'):
            changed = deepcopy(self.examples)
            at = next(i for i, case in enumerate(changed) if case['name'] == KNOWLEDGE_V5_EXAMPLES[0]['name'])
            if mutant == 'missing':
                changed.pop(at)
            elif mutant == 'duplicate':
                changed.append(deepcopy(changed[at]))
            else:
                changed[at]['valid'] = False
            with self.assertRaises(AssertionError):
                inverse_examples(changed)


if __name__ == '__main__':
    unittest.main()
