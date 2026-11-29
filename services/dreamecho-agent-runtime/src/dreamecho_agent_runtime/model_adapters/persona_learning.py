"""Independent gate for Core-authorized public evidence to private persona proposals.

This validates a protocol only; it does not authenticate Core or authorize persistence.
"""
from datetime import datetime
from dreamecho_agent_runtime.context import BoundaryViolation, canonical_hash, context_hash

POLICY_VERSION = 'dreamecho.persona_learning.public_evidence_private_output.v1'


def _require(value):
    if not value:
        raise BoundaryViolation('private_persona_invalid')


def _sources(manifest, governance):
    _require(manifest['governanceRevision'] == governance)
    _require(manifest['manifestHash'] == canonical_hash({k: v for k, v in manifest.items() if k != 'manifestHash'}))
    refs = manifest['sources']
    sources = {ref['sourceId']: ref for ref in refs}
    _require(len(sources) == len(refs) and [ref['sourceId'] for ref in refs] == sorted(sources))
    return sources


def _time(value):
    return datetime.fromisoformat(value.replace('Z', '+00:00'))


def validate_private_result(validator, context, result):
    """Raise BoundaryViolation on any invalid or incompletely bound result."""
    try:
        validator.validate('PersonaLearningPublicActorContextV1', context)
        directive = context['personaLearning']
        validator.validate('RuntimePersonaLearningDirectiveV1', directive)
        validator.validate('RuntimePrivatePersonaResultV1', result)
        read, public, world = context['readScope'], context['outputAudience'], context['worldPerception']
        receipt, gov = context['contextReceipt'], context['governanceRevision']
        observer, subject = directive['observerCharacterId'], directive['subjectId']
        audience = directive['outputAudience']
        _require(context['role'] == 'actor' and context['projectionKind'] == 'public')
        _require(read['kind'] == 'character' and read['purpose'] == 'character_response')
        _require(read['observerCharacterId'] == observer and read['governanceRevision'] == gov)
        _require(public['scope'] == read['scope'] and public['sceneId'] == read['sceneId'] and observer in public['participantCharacterIds'])
        _require(world['scope'] == read['scope'] and world['sceneId'] == read['sceneId'] and world['observerCharacterId'] == observer and world['governanceRevision'] == gov)
        _require(audience['kind'] == 'private_character' and audience['scope'] == read['scope'] and audience['principalId'] == subject and audience['observerCharacterId'] == observer and audience['audienceRevision'] == world['worldRevision'])
        _require(directive['policyVersion'] == POLICY_VERSION and directive['governanceRevision'] == gov and directive['allowedFacets'] == ['current_goal'] and type(directive['maxCandidates']) is int and directive['maxCandidates'] == 1)
        _require(receipt['contextId'] == context['contextId'] and receipt['governanceRevision'] == gov and receipt['contextHash'] == context_hash(context))
        _require(receipt['sourceManifest'] == context['sourceManifest'] and receipt['watermark'] == context['watermark'] and receipt['watermark']['governanceRevision'] == gov)
        authorized = _sources(context['sourceManifest'], gov)
        bindings = {'schemaVersion':'1', 'policyVersion':POLICY_VERSION, 'contextId':context['contextId'],
                    'contextHash':receipt['contextHash'], 'turnId':context['turnId'], 'runId':context['runId'],
                    'observerCharacterId':observer, 'subjectId':subject, 'outputAudience':audience, 'governanceRevision':gov}
        _require(all(result[k] == v for k,v in bindings.items()))
        groups = context['publicEvidenceGroups']
        group_map = {group['groupId']:group for group in groups}
        _require(len(groups) == len(group_map))
        selections = receipt['selections']
        selection_map = {s['groupId']:s for s in selections}
        _require(len(selections) == len(selection_map))
        _require({s['groupId'] for s in selections if s['disposition'] == 'selected'} == set(group_map))
        for candidate in result['candidates']:
            supporting, counter = candidate['supportingEvidence'], candidate['counterEvidence']
            _require(supporting == sorted(set(supporting)) and counter == sorted(set(counter)) and not set(supporting).intersection(counter))
            union = {}
            for group_id in supporting + counter:
                _require(group_id in group_map)
                group, selection = group_map[group_id], selection_map[group_id]
                scope, watermark = group['scope'], group['watermark']
                _require(selection['disposition'] == 'selected' and selection['reason'] in ('required', 'relevant'))
                _require(group['subjectId'] == subject and group['completeness'] == 'complete' and group['governanceRevision'] == gov and watermark['governanceRevision'] == gov)
                _require(scope['kind'] == 'public_scene' and scope['scope'] == read['scope'] and scope['sceneId'] == read['sceneId'] and scope['purpose'] == read['purpose'] and scope['governanceRevision'] == gov and observer in scope['observerCharacterIds'])
                at = _time(receipt['watermark']['cutoffAt']); period = group['validPeriod']
                _require(_time(period['startsAt']) <= at and ('endsAt' not in period or at < _time(period['endsAt'])))
                sources = _sources(group['sourceManifest'], gov)
                _require(all(authorized.get(k) == v for k,v in sources.items()))
                selected = {ref['sourceId']:ref for ref in selection['sourceRefs']}
                _require(len(selected) == len(selection['sourceRefs']) and selected == sources)
                components = []
                for value in group['components'].values():
                    for component in value if isinstance(value, list) else [value]:
                        if isinstance(component, dict) and 'source' in component: components.append(component['source'])
                component_map = {}
                for ref in components:
                    _require(ref['sourceId'] not in component_map or component_map[ref['sourceId']] == ref)
                    component_map[ref['sourceId']] = ref
                _require(component_map == sources)
                for key, ref in sources.items():
                    _require(key not in union or union[key] == ref)
                    union[key] = ref
            _require(_sources(candidate['sourceManifest'], gov) == union)
    except BoundaryViolation:
        raise
    except (KeyError, TypeError, ValueError, OverflowError):
        raise BoundaryViolation('private_persona_invalid') from None

