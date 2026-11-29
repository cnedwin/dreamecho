"""Exact inverse of the four internal PLAYER budget definitions; not authority."""
import copy
import hashlib
import rfc8785

PLAYER_TEXT_BUDGET_DEFS=frozenset(['PlayerTextActorCallPlanV1', 'PlayerTextTurnBudgetBodyV1', 'PlayerTextTurnBudgetV1', 'PlayerTextDispatchBindingV1'])
APPROVED_HASH='sha256:31da3dc26352c478a793abe993224ac4bb9676d2a93c4d4b3e6df816a3ea3ef4'

def restore_pre_player_text_budget_definitions(definitions):
    result=copy.deepcopy(definitions)
    present=PLAYER_TEXT_BUDGET_DEFS & result.keys()
    if present:
        if present!=PLAYER_TEXT_BUDGET_DEFS:
            raise AssertionError('partial PLAYER text budget inventory')
        current={name:result[name] for name in PLAYER_TEXT_BUDGET_DEFS}
        digest='sha256:'+hashlib.sha256(rfc8785.dumps(current)).hexdigest()
        if digest!=APPROVED_HASH:
            raise AssertionError('unapproved PLAYER text budget definition edit')
        for name in PLAYER_TEXT_BUDGET_DEFS:del result[name]
    return result
