import copy
import hashlib
import json
from pathlib import Path
import unittest

from tests.contracts.world_source_archive_inventory import DEFINITION_HASHES, restore_pre_world_source_archive_definitions

ROOT = Path(__file__).resolve().parents[2]
SOURCE = Path(__file__).parent / 'fixtures' / 'world-authoring-contract-patch-v3.json'
SOURCE_HASH = '316909afa5d8b3445e4ab28d4cb720ae9acfe1abff9fb046e12fcbbeb4e355a1'


class WorldSourceArchiveInverseTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        raw = SOURCE.read_bytes()
        assert hashlib.sha256(raw).hexdigest() == SOURCE_HASH
        cls.source = json.loads(raw)
        cls.slot = next(x for x in cls.source['exactSlotPatches'] if x['pointer'] == '/$defs/CreateContentPackageRequest')

    def shape(self):
        result = {n: copy.deepcopy(self.source['newDefinitions'][n]) for n in DEFINITION_HASHES}
        result['CreateContentPackageRequest'] = copy.deepcopy(self.slot['after'])
        result['Unrelated'] = {'unknown': ['preserve', {'x': 1}]}
        return result

    def test_exact_source_and_independent_before_after(self):
        after = self.shape()
        original = copy.deepcopy(after)
        before = restore_pre_world_source_archive_definitions(after)
        expected = {'CreateContentPackageRequest': self.slot['before'], 'Unrelated': after['Unrelated']}
        self.assertEqual(before, expected)
        self.assertEqual(after, original)
        before['Unrelated']['unknown'].append(2)
        self.assertEqual(after, original)
        self.assertEqual(restore_pre_world_source_archive_definitions(expected), expected)

    def test_partial_tampered_and_unknown_reference_rejected(self):
        for case in ('missing', 'tamper', 'slot_missing', 'slot_tamper', 'reference', 'required'):
            with self.subTest(case=case):
                data = self.shape()
                if case == 'missing': del data['WorldSourceArchiveInputV1']
                if case == 'tamper': data['WorldSourceArchiveInputV1']['unknown'] = True
                if case == 'slot_missing': del data['CreateContentPackageRequest']['properties']['worldSourceArchive']
                if case == 'slot_tamper': data['CreateContentPackageRequest']['properties']['worldSourceArchive']['extra'] = True
                if case == 'required': data['CreateContentPackageRequest']['required'].append('worldSourceArchive')
                if case == 'reference': data['Unrelated']['new'] = {'$ref': '#/$defs/WorldSourceArchiveInputV1'}
                with self.assertRaises(AssertionError): restore_pre_world_source_archive_definitions(data)

    def test_live_projection(self):
        definitions = json.loads((ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']
        before = restore_pre_world_source_archive_definitions(definitions)
        self.assertEqual(len(definitions) - len(before), len(DEFINITION_HASHES))
        self.assertNotIn('worldSourceArchive', before['CreateContentPackageRequest']['properties'])


if __name__ == '__main__':
    unittest.main()
