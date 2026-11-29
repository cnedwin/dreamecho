"""Exact source fixtures; no live-difference-derived deletion authority."""
import copy
import hashlib
import json
from pathlib import Path
import unittest

from tests.contracts.retail_display_inventory import (
    AFTER_EVIDENCE_HASH, BEFORE_EVIDENCE, DEFINITION_HASHES, _digest,
    restore_pre_retail_display_definitions,
)

FIXTURES = Path(__file__).parent / 'fixtures'
DELTA_FILE = FIXTURES / 'retail-display-lease-increment.json'
RECEIPT_FILE = FIXTURES / 'retail-display-applied-root.json'
DELTA_SHA = '7a8d7880ab92ff08a5e4a2502678d7637a0eb2bb9a09e1117bc9a431d40d98fb'
RECEIPT_SHA = 'f860f103d313fa5c6f2aa423af2c428704879471b25a01eb1fee7fc488691791'
DELTA = json.loads(DELTA_FILE.read_text(encoding='utf-8'))
RECEIPT = json.loads(RECEIPT_FILE.read_text(encoding='utf-8'))


def layered_fixture():
    definitions = copy.deepcopy(DELTA['definitions'])
    definitions['RetailEvidenceV1'] = copy.deepcopy(DELTA['definitionReplacements'][0]['replacement'])
    definitions['UnknownSentinel'] = {'keep': ['雪', 1]}
    return definitions


class TestRetailDisplayInverse(unittest.TestCase):
    def test_frozen_sources_and_receipt(self):
        self.assertEqual(hashlib.sha256(DELTA_FILE.read_bytes()).hexdigest(), DELTA_SHA)
        self.assertEqual(hashlib.sha256(RECEIPT_FILE.read_bytes()).hexdigest(), RECEIPT_SHA)
        sources = [entry for entry in RECEIPT['deltas'] if entry['path'] == 'work/full-code-wave/retail-purchases/canonical-display-lease-increment.json']
        self.assertEqual(len(sources), 1)
        self.assertEqual(sources[0]['sha256'], DELTA_SHA)
        self.assertEqual(DELTA['status'], 'NOT_APPLIED')  # Source creation state, before receipt.
        self.assertEqual(len(DEFINITION_HASHES), 3)
        self.assertEqual(set(DEFINITION_HASHES), set(DELTA['definitions']))
        for name, value in DELTA['definitions'].items():
            self.assertEqual(_digest(value), DEFINITION_HASHES[name])
        self.assertEqual(len(DELTA['definitionReplacements']), 1)
        replacement = DELTA['definitionReplacements'][0]
        self.assertEqual(replacement['name'], 'RetailEvidenceV1')
        self.assertEqual(replacement['expected'], BEFORE_EVIDENCE)
        self.assertEqual(_digest(replacement['replacement']), AFTER_EVIDENCE_HASH)

    def test_exact_inverse_preserves_unknown_and_input(self):
        source = layered_fixture()
        before = copy.deepcopy(source)
        result = restore_pre_retail_display_definitions(source)
        self.assertEqual(source, before)
        self.assertEqual(result, {'RetailEvidenceV1': BEFORE_EVIDENCE, 'UnknownSentinel': {'keep': ['雪', 1]}})
        self.assertIsNot(result['UnknownSentinel'], source['UnknownSentinel'])
        self.assertEqual(restore_pre_retail_display_definitions(result), result)

    def test_missing_and_changed_definitions(self):
        for name in DEFINITION_HASHES:
            for change in ('missing', 'edited'):
                with self.subTest(name=name, change=change):
                    source = layered_fixture()
                    if change == 'missing': del source[name]
                    else: source[name]['unexpected'] = True
                    with self.assertRaises(AssertionError): restore_pre_retail_display_definitions(source)
        source = layered_fixture()
        for name in DEFINITION_HASHES: del source[name]
        with self.assertRaises(AssertionError): restore_pre_retail_display_definitions(source)

    def test_missing_and_changed_old_slot(self):
        for change in ('missing', 'edited', 'premature_before'):
            with self.subTest(change=change):
                source = layered_fixture()
                if change == 'missing': del source['RetailEvidenceV1']
                elif change == 'edited': source['RetailEvidenceV1']['unexpected'] = True
                else: source['RetailEvidenceV1'] = copy.deepcopy(BEFORE_EVIDENCE)
                with self.assertRaises(AssertionError): restore_pre_retail_display_definitions(source)
        source = {'RetailEvidenceV1': {'unexpected': True}}
        with self.assertRaises(AssertionError): restore_pre_retail_display_definitions(source)

    def test_current_live_layer_is_exact_when_present(self):
        schema = Path(__file__).resolve().parents[2] / 'contracts/json-schema/dreamecho.schema.json'
        current = json.loads(schema.read_text(encoding='utf-8'))['$defs']
        before = copy.deepcopy(current)
        result = restore_pre_retail_display_definitions(current)
        self.assertEqual(current, before)
        self.assertEqual(set(current) - set(result), set(DEFINITION_HASHES))
        self.assertEqual(result['RetailEvidenceV1'], BEFORE_EVIDENCE)
        for name in set(result) - {'RetailEvidenceV1'}:
            self.assertEqual(result[name], current[name])

if __name__ == '__main__': unittest.main()
