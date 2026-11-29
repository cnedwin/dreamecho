"""Strict inverse of the isolated V5 knowledge-capacity layer only.

This test projection does not admit data or erase any later contract inventory.
Every removed definition and appended slot is checked before any removal.
"""
from copy import deepcopy
import hashlib
import rfc8785

KNOWLEDGE_V5_DIGESTS = {
    'CharacterKnowledgeV5': 'ca018bb163f549908528e66a7ec201e89d8a9292279717bfc65c8ce10356f367',
    'CharacterAssetDefinitionV5': '21e02e0a9a516db4567e6a224c7de927ac1790160fbf739d989436a88a3e34a1',
}
V5_ADOPTION_DIGEST = '65e738c64d2f3095bb01d3058ebf837c361e49565d50510c62a834b4b57a3f51'
KNOWLEDGE_V5_EXAMPLES = (
    {'name': 'valid_CharacterAssetDefinitionV5Knowledge200', 'schema': '#/$defs/CharacterAssetDefinitionV5', 'file': 'accepted/CharacterAssetDefinitionV5Knowledge200.json', 'valid': True},
    {'name': 'invalid_CharacterAssetDefinitionV5Knowledge201', 'schema': '#/$defs/CharacterAssetDefinitionV5', 'file': 'rejected/CharacterAssetDefinitionV5Knowledge201.json', 'valid': False},
)


def _digest(value):
    return hashlib.sha256(rfc8785.dumps(value)).hexdigest()


def restore_pre_character_knowledge_v5_definitions(definitions):
    result = deepcopy(definitions)
    present = set(KNOWLEDGE_V5_DIGESTS) & result.keys()
    try:
        union = result.get('CharacterAssetDefinition', {}).get('oneOf', [])
        branches = result.get('GenerationAdoptionRequestV1', {}).get('oneOf', [{}])[0].get('properties', {}).get('definition', {}).get('oneOf', [])
    except (KeyError, IndexError, TypeError, AttributeError) as error:
        raise AssertionError('malformed character knowledge V5 inverse slots') from error
    version_ref = {'$ref': '#/$defs/CharacterAssetDefinitionV5'}
    has_v5_branch = any(b.get('properties', {}).get('schemaVersion') == {'const': '5'} for b in branches)
    if not present:
        if version_ref in union or has_v5_branch:
            raise AssertionError('orphan character knowledge V5 union/adoption slot')
        return result
    if present != set(KNOWLEDGE_V5_DIGESTS):
        raise AssertionError('partial character knowledge V5 inventory')
    for name, digest in KNOWLEDGE_V5_DIGESTS.items():
        if _digest(result[name]) != digest:
            raise AssertionError('edited character knowledge V5 definition: ' + name)
    expected_union = [{'$ref': '#/$defs/CharacterAssetDefinitionV' + str(n)} for n in (1, 2, 3, 4, 5)]
    if union != expected_union:
        raise AssertionError('edited character knowledge V5 union')
    if len(branches) != 5 or _digest(branches[-1]) != V5_ADOPTION_DIGEST:
        raise AssertionError('edited character knowledge V5 adoption branch')
    union.pop()
    branches.pop()
    for name in KNOWLEDGE_V5_DIGESTS:
        del result[name]
    return result


def restore_pre_character_knowledge_v5_examples(cases):
    names = {case['name'] for case in KNOWLEDGE_V5_EXAMPLES}
    selected = [case for case in cases if case.get('name') in names]
    if selected and (len(selected) != len(KNOWLEDGE_V5_EXAMPLES) or
                     any(selected.count(case) != 1 for case in KNOWLEDGE_V5_EXAMPLES)):
        raise AssertionError('partial, duplicate or edited character knowledge V5 examples')
    return deepcopy([case for case in cases if case.get('name') not in names])
