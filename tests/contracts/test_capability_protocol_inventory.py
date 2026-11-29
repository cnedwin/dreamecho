"""Exact later-layer inverse: unit provenance checks, not execution acceptance."""
from copy import deepcopy
import json
from pathlib import Path
import unittest

from tests.contracts.capability_protocol_inventory import (
    CAPABILITY_PROTOCOL_LAYERS,
    restore_pre_capability_protocol_definitions,
)

ROOT = Path(__file__).resolve().parents[2]


class CapabilityProtocolInventoryTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.definitions = json.loads(
            (ROOT / 'contracts/json-schema/dreamecho.schema.json').read_bytes())['$defs']

    def test_exact_nineteen_registered_additions_only_are_removed(self):
        original = deepcopy(self.definitions)
        restored = restore_pre_capability_protocol_definitions(self.definitions)
        removed = set().union(*(set(layer) for layer in CAPABILITY_PROTOCOL_LAYERS))
        self.assertEqual(len(removed), 19)
        self.assertEqual(set(self.definitions) - set(restored), removed)
        self.assertEqual(restored, {k: v for k, v in original.items() if k not in removed})
        self.assertEqual(self.definitions, original)
        self.assertEqual(restore_pre_capability_protocol_definitions(restored), restored)

    def test_every_partial_or_edited_layer_rejects_without_mutation(self):
        for layer in CAPABILITY_PROTOCOL_LAYERS:
            for name in layer:
                for mutation in ('missing', 'edited'):
                    changed = deepcopy(self.definitions)
                    if mutation == 'missing':
                        del changed[name]
                    else:
                        changed[name]['x-unapproved'] = True
                    original = deepcopy(changed)
                    with self.subTest(name=name, mutation=mutation), self.assertRaises(AssertionError):
                        restore_pre_capability_protocol_definitions(changed)
                    self.assertEqual(changed, original)

    def test_unknown_and_prior_mutations_remain_visible_and_detached(self):
        changed = deepcopy(self.definitions)
        changed['UnregisteredCapabilitySentinel'] = {'const': 'keep'}
        changed['CreateTurnRequest']['x-unapproved'] = {'keep': True}
        restored = restore_pre_capability_protocol_definitions(changed)
        self.assertEqual(restored['UnregisteredCapabilitySentinel'], {'const': 'keep'})
        self.assertEqual(restored['CreateTurnRequest'], changed['CreateTurnRequest'])
        restored['CreateTurnRequest']['x-unapproved']['keep'] = False
        self.assertTrue(changed['CreateTurnRequest']['x-unapproved']['keep'])

    def test_historical_layer_order_rejects_audit_without_earlier_author_layer(self):
        audit, author = CAPABILITY_PROTOCOL_LAYERS
        author_only = {k: v for k, v in self.definitions.items() if k not in audit}
        restored = restore_pre_capability_protocol_definitions(author_only)
        self.assertEqual(set(author_only) - set(restored), set(author))
        audit_only = {k: v for k, v in self.definitions.items() if k not in author}
        with self.assertRaises(AssertionError):
            restore_pre_capability_protocol_definitions(audit_only)


if __name__ == '__main__':
    unittest.main()
