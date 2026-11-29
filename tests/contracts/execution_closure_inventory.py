"""Compose only the two registered private execution contract inverses.

Both owners verify their complete, exact definition inventory before removal.
Unknown siblings and edits to the prior 843 definitions remain visible.
This is a historical test projection, never an execution/input decoder.
"""
from tests.contracts.author_business_closure_inventory import (
    AUTHOR_BUSINESS_CLOSURE_NAMES,
    restore_pre_author_business_closure_definitions,
)
from tests.contracts.player_text_budget_inventory import (
    restore_pre_player_text_budget_definitions,
)
from tests.contracts.character_profile_v4_inventory import restore_pre_character_profile_v4_definitions,restore_pre_character_profile_v4_examples
from tests.contracts.content_transfer_inventory import restore_pre_content_transfer_definitions

BUSINESS_CLOSURE_EXAMPLES = tuple(
    {'name': 'valid_AuthorRuntimeBusinessExclusionV1' + cause,
     'schema': '#/$defs/AuthorRuntimeBusinessExclusionV1',
     'file': 'accepted/AuthorRuntimeBusinessExclusionV1' + cause + '.json',
     'valid': True}
    for cause in ('User', 'Source', 'Deadline')
)


def restore_pre_execution_closure_definitions(definitions):
    result = restore_pre_character_profile_v4_definitions(restore_pre_content_transfer_definitions(definitions))
    if AUTHOR_BUSINESS_CLOSURE_NAMES & result.keys():
        result = restore_pre_author_business_closure_definitions(result)
    return restore_pre_player_text_budget_definitions(result)


def restore_pre_execution_closure_examples(cases):
    """Remove only all three exact registered index records, retaining order."""
    cases = restore_pre_character_profile_v4_examples(cases)
    names = {case['name'] for case in BUSINESS_CLOSURE_EXAMPLES}
    selected = [case for case in cases if case.get('name') in names]
    if selected and (len(selected) != 3 or
                     any(selected.count(case) != 1 for case in BUSINESS_CLOSURE_EXAMPLES)):
        raise AssertionError('partial, duplicate or edited AUTHOR business examples')
    return [case for case in cases if case.get('name') not in names]
