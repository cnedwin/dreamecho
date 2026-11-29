"""Exact historical fixture copied from the frozen V5 patch (not the live schema)."""
import copy
import hashlib
import json
import pathlib
import unittest

from tests.contracts.later_playtest_projection_inventory import (
    DEFINITION_HASHES, SLOTS, _digest, _parent, restore_pre_world_editor_v5_definitions,
)

# Exact byte copy of the frozen historical source, independent of work/ at runtime.
FIXTURE_PATH = pathlib.Path(__file__).parent / 'fixtures/world-authoring-contract-patch-v3.json'
FIXTURE_SHA256 = '316909afa5d8b3445e4ab28d4cb720ae9acfe1abff9fb046e12fcbbeb4e355a1'
FROZEN = json.loads(FIXTURE_PATH.read_bytes())

def fixture(which):
    d = copy.deepcopy(FROZEN['newDefinitions'])
    d['GenerationAdoptionRequestV1'] = {'oneOf': [{}, {}, {'properties': {}}]}
    d['ClientCapabilities'] = {'properties': {'supportedPrivatePlaytestPolicies': {}}}
    for slot in SLOTS:
        path=slot['path']
        if len(path)==1:
            d[path[0]]=copy.deepcopy(slot[which])
        else:
            parent, key = _parent(d,path)
            parent[key]=copy.deepcopy(slot[which])
    d['UnknownSentinel']={'keep': ['雪', 1]}
    return d

class TestWorldEditorV5Inverse(unittest.TestCase):
    def test_fixture_hash_definition_hashes_and_exact_slots(self):
        self.assertEqual(hashlib.sha256(FIXTURE_PATH.read_bytes()).hexdigest(), FIXTURE_SHA256)
        self.assertEqual(len(DEFINITION_HASHES),30)
        self.assertEqual(set(DEFINITION_HASHES),set(FROZEN['newDefinitions']))
        for name, value in FROZEN['newDefinitions'].items():
            self.assertEqual(_digest(value),DEFINITION_HASHES[name])
        expected=[{'path':s['pointer'].split('/')[2:], 'before':s['before'], 'after':s['after']} for s in FROZEN['exactSlotPatches']]
        expected.append({'path':['ClientCapabilities','properties','supportedPrivatePlaytestPolicies','maxItems'],'before':4,'after':5})
        self.assertEqual(SLOTS,expected)

    def test_exact_inverse_clone_sentinel_and_idempotence(self):
        current=fixture('after'); original=copy.deepcopy(current)
        expected=fixture('before')
        for name in DEFINITION_HASHES: del expected[name]
        result=restore_pre_world_editor_v5_definitions(current)
        self.assertEqual(result,expected)
        self.assertEqual(current,original)
        self.assertIsNot(result,current)
        self.assertIsNot(result['UnknownSentinel'],current['UnknownSentinel'])
        self.assertEqual(restore_pre_world_editor_v5_definitions(result),result)

    def test_every_missing_or_changed_definition_rejected(self):
        for name in DEFINITION_HASHES:
            with self.subTest(name=name):
                broken=fixture('after'); del broken[name]
                with self.assertRaises(AssertionError): restore_pre_world_editor_v5_definitions(broken)
                broken=fixture('after'); broken[name]['unexpected']=True
                with self.assertRaises(AssertionError): restore_pre_world_editor_v5_definitions(broken)

    def test_every_missing_or_changed_slot_rejected(self):
        for slot in SLOTS:
            with self.subTest(path=slot['path']):
                broken=fixture('after'); parent,key=_parent(broken,slot['path']); del parent[key]
                with self.assertRaises(AssertionError): restore_pre_world_editor_v5_definitions(broken)
                broken=fixture('after'); parent,key=_parent(broken,slot['path']); parent[key]=copy.deepcopy(slot['before'])
                with self.assertRaises(AssertionError): restore_pre_world_editor_v5_definitions(broken)

    def test_live_schema_with_later_layers_is_rejected(self):
        schema=pathlib.Path(__file__).resolve().parents[2]/'contracts/json-schema/dreamecho.schema.json'
        current=json.loads(schema.read_text(encoding='utf-8'))['$defs']
        with self.assertRaises(AssertionError): restore_pre_world_editor_v5_definitions(current)

if __name__ == '__main__': unittest.main()
