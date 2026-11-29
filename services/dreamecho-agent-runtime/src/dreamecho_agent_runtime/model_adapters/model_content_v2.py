"""Content-only supplier format, bound to Core context by Runtime."""
from copy import deepcopy
from jsonschema import Draft202012Validator
from dreamecho_agent_runtime.context import canonical_hash


def output_contract(context):
    persona = 'personaLearning' in context
    properties = {'text': {'type': 'string', 'minLength': 1, 'maxLength': 8192}}
    required = ['text']
    if persona:
        groups = [g['groupId'] for g in context['publicEvidenceGroups'] if g.get('completeness') == 'complete']
        candidate = False if not groups else {
            'type': 'object', 'additionalProperties': False,
            'required': ['text', 'supportingEvidence', 'counterEvidence'],
            'properties': {'text': {'type': 'string', 'minLength': 1, 'maxLength': 512},
                'supportingEvidence': {'description': 'IDs must be sorted lexicographically and must not overlap counterEvidence.', 'type': 'array', 'minItems': 1, 'maxItems': 32, 'uniqueItems': True, 'items': {'enum': groups}},
                'counterEvidence': {'description': 'IDs must be sorted lexicographically and must not overlap supportingEvidence.', 'type': 'array', 'maxItems': 32, 'uniqueItems': True, 'items': {'enum': groups}}}}
        properties['privatePersonaCandidates'] = {'type': 'array', 'maxItems': 1 if groups else 0, 'items': candidate}
        required.append('privatePersonaCandidates')
    return {'version': 'dreamecho.world_text.content_only.v2', 'schema': {'type': 'object', 'additionalProperties': False, 'required': required, 'properties': properties}}


def bind_content(payload, context, manifest):
    Draft202012Validator(output_contract(context)['schema']).validate(payload)
    dialogue = {'kind': 'dialogue', 'speakerCharacterId': context['readScope']['observerCharacterId'],
                'text': payload['text'], 'audience': deepcopy(context['outputAudience']), 'sourceManifest': deepcopy(manifest)}
    candidates = []
    groups = {g['groupId']: g for g in context.get('publicEvidenceGroups', [])}
    for item in payload.get('privatePersonaCandidates', []):
        support, counter = item['supportingEvidence'], item['counterEvidence']
        if support != sorted(set(support)) or counter != sorted(set(counter)) or set(support) & set(counter):
            raise ValueError('invalid evidence set')
        union = {}
        for group_id in support + counter:
            group = groups[group_id]
            if group['completeness'] != 'complete': raise ValueError('incomplete evidence')
            for ref in group['sourceManifest']['sources']:
                old = union.get(ref['sourceId'])
                if old is not None and old != ref: raise ValueError('conflicting source')
                union[ref['sourceId']] = deepcopy(ref)
        body = {'sources': [union[k] for k in sorted(union)], 'governanceRevision': deepcopy(context['governanceRevision'])}
        body['manifestHash'] = canonical_hash(body)
        candidates.append({'kind': 'story_persona_candidate', 'facet': 'current_goal',
            'value': {'kind': 'text', 'text': item['text']}, 'supportingEvidence': deepcopy(support),
            'counterEvidence': deepcopy(counter), 'sourceManifest': body})
    return [dialogue], candidates

