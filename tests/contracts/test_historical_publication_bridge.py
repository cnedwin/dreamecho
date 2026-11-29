"""Check exact publication lineage in addition to the historical inverse assertions."""

from copy import deepcopy
import json
from pathlib import Path
import unittest

from tests.contracts.historical_stages import SOURCES, stage_document, verify_publication_document


ROOT = Path(__file__).resolve().parents[2]


class HistoricalPublicationBridge(unittest.TestCase):
    def test_all_current_contract_documents_match_reviewed_transition(self):
        for kind, path in SOURCES.items():
            with self.subTest(kind=kind):
                verify_publication_document(kind, json.loads((ROOT / path).read_bytes()))

    def test_unregistered_definition_route_and_example_edits_fail_closed(self):
        cases = (
            ('schema', '$defs', 'Counter'),
            ('public', 'paths', next(iter(stage_document('856', 'public')['paths']))),
            ('examples', 'cases', 0),
        )
        for kind, field, key in cases:
            current = json.loads((ROOT / SOURCES[kind]).read_bytes())
            changed = deepcopy(current)
            changed[field][key]['unapprovedMutation'] = True
            with self.subTest(kind=kind), self.assertRaisesRegex(AssertionError, 'unregistered live'):
                verify_publication_document(kind, changed)


if __name__ == '__main__':
    unittest.main()
