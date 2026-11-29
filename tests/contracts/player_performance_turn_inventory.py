"""PLAYER wire inverse after the explicitly verified private execution deltas."""
import copy
from tests.contracts.execution_closure_inventory import restore_pre_execution_closure_definitions

PLAYER_TURN_DEFS = frozenset({
    'PerformancePlayerTurnInputV1',
    'PerformancePlayerTurnQuoteAcceptanceV1',
})
LEGACY_PRICE = {'oneOf': [
    {'$ref': '#/$defs/QuoteAcceptance'},
    {'$ref': '#/$defs/SpendingAcceptance'},
    {'$ref': '#/$defs/FreeAcceptance'},
]}
PLAYER_PRICE = {'oneOf': LEGACY_PRICE['oneOf'] + [
    {'$ref': '#/$defs/PerformancePlayerTurnQuoteAcceptanceV1'},
]}


def restore_pre_player_turn_definitions(definitions):
    """Compose registered execution inverses, then reverse this PLAYER delta.

    This is a historical test inverse, not an input decoder or authorization.
    Unregistered siblings, old-branch edits, reordered or duplicated branches,
    and partial new inventories cannot disappear behind the inverse.
    """
    result = restore_pre_execution_closure_definitions(definitions)
    present = PLAYER_TURN_DEFS & result.keys()
    if present:
        if present != PLAYER_TURN_DEFS or result['PriceAcceptance'] != PLAYER_PRICE:
            raise AssertionError('unapproved PLAYER turn inventory or price union')
        for name in PLAYER_TURN_DEFS:
            del result[name]
        result['PriceAcceptance'] = copy.deepcopy(LEGACY_PRICE)
    elif result['PriceAcceptance'] != LEGACY_PRICE:
        raise AssertionError('unregistered PLAYER turn price branch')
    return result

_EXACT_STAGE_HASHES = {'PerformancePlayerTurnInputV1': 'bf8cd8acc69c0cdd49e2fa5cd2aa4e82062accaabe299679c67cd471963a9db1', 'PerformancePlayerTurnQuoteAcceptanceV1': '37bfcdec5f0aa8f2da8aa4ce7d110a6df24af365d345291a31d70cc9e16f97cc'}

def restore_pre_player_turn_exact_stage(definitions):
    """Invert only bodies from the independently recorded historical stage.

    Caller must first reverse all later changes; this guard does not prove
    full chronology or authorize deletion of unregistered definitions.
    """
    import hashlib
    import rfc8785
    for name, expected in _EXACT_STAGE_HASHES.items():
        if name not in definitions or hashlib.sha256(rfc8785.dumps(definitions[name])).hexdigest() != expected:
            raise AssertionError("historical stage body mismatch: " + name)
    return restore_pre_player_turn_definitions(definitions)
