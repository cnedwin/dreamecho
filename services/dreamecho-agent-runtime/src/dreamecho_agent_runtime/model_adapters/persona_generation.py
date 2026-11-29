"""Construct authority bindings from the admitted context, never model output."""
from copy import deepcopy
from .persona_learning import POLICY_VERSION, validate_private_result

def build_private_result(validator, context, candidates):
    directive = context['personaLearning']
    result = {'schemaVersion': '1', 'policyVersion': POLICY_VERSION,
        'contextId': context['contextId'], 'contextHash': context['contextReceipt']['contextHash'],
        'turnId': context['turnId'], 'runId': context['runId'],
        'observerCharacterId': directive['observerCharacterId'], 'subjectId': directive['subjectId'],
        'outputAudience': deepcopy(directive['outputAudience']),
        'governanceRevision': deepcopy(context['governanceRevision']), 'candidates': deepcopy(candidates)}
    validate_private_result(validator, context, result)
    return result
