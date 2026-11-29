"""Isolated private persona protocol, using local public context fixtures."""
from copy import deepcopy
import json
import unittest

from dreamecho_agent_runtime.context import BoundaryViolation, CanonicalValidator, canonical_hash
from runtime_fixtures import ROOT, fixture, add_evidence, seal

POLICY = 'dreamecho.persona_learning.public_evidence_private_output.v1'

def manifest(m):
    m['manifestHash'] = canonical_hash({k: v for k, v in m.items() if k != 'manifestHash'})

def sample():
    c, _, dispatch = fixture()
    c['readScope']['purpose'] = 'character_response'
    g = add_evidence(c, dispatch)
    qualifier = deepcopy(g['components']['conditions'][0]); qualifier['source']['sourceId'] = 'de_source_' + '1'*26
    g['components']['conditions'].append(qualifier)
    g['sourceManifest']['sources'].append(deepcopy(qualifier['source']))
    c['sourceManifest']['sources'].append(deepcopy(qualifier['source']))
    for m in (g['sourceManifest'], c['sourceManifest']): manifest(m)
    c['contextReceipt']['sourceManifest'] = deepcopy(c['sourceManifest'])
    c['contextReceipt']['selections'][0]['sourceRefs'] = deepcopy(g['sourceManifest']['sources'])
    subject = g['subjectId']; observer = c['readScope']['observerCharacterId']
    audience = {'kind':'private_character', 'scope':deepcopy(c['readScope']['scope']), 'principalId':subject,
                'observerCharacterId':observer, 'audienceRevision':c['worldPerception']['worldRevision']}
    c['personaLearning'] = {'schemaVersion':'1', 'policyVersion':POLICY, 'observerCharacterId':observer,
        'subjectId':subject, 'outputAudience':audience, 'governanceRevision':deepcopy(c['governanceRevision']),
        'allowedFacets':['current_goal'], 'maxCandidates':1}
    seal(c)
    result = {'schemaVersion':'1', 'policyVersion':POLICY, 'contextId':c['contextId'],
        'contextHash':c['contextReceipt']['contextHash'], 'turnId':c['turnId'], 'runId':c['runId'],
        'observerCharacterId':observer, 'subjectId':subject, 'outputAudience':deepcopy(audience),
        'governanceRevision':deepcopy(c['governanceRevision']), 'candidates':[{'kind':'story_persona_candidate',
        'facet':'current_goal', 'value':{'kind':'text','text':'Reach the gate.'},
        'supportingEvidence':[g['groupId']], 'counterEvidence':[], 'sourceManifest':deepcopy(g['sourceManifest'])}]}
    return c, result

class PersonaLearningTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls): cls.validator = CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
    def validate(self, c, r):
        from dreamecho_agent_runtime.model_adapters.persona_learning import validate_private_result
        return validate_private_result(self.validator, c, r)
    def test_valid_and_empty_result(self):
        c, r = sample(); self.assertIsNone(self.validate(c,r))
        r['candidates'] = []; self.assertIsNone(self.validate(c,r))
    def test_result_binding_and_closed_shapes(self):
        c,r=sample()
        for field in ('contextId','contextHash','turnId','runId','subjectId','observerCharacterId','policyVersion'):
            bad=deepcopy(r); bad[field]='invalid'
            with self.subTest(field=field), self.assertRaises(BoundaryViolation): self.validate(c,bad)
        for target in ('result','candidate','directive'):
            x,y=deepcopy(c),deepcopy(r)
            {'result':y,'candidate':y['candidates'][0],'directive':x['personaLearning']}[target]['profileId']='forbidden'
            with self.subTest(target=target), self.assertRaises(BoundaryViolation): self.validate(x,y)
    def test_scope_directive_and_context_integrity(self):
        c,r=sample()
        changes=[lambda x:x.pop('personaLearning'), lambda x:x.update(role='director'),
                 lambda x:x.update(projectionKind='private'), lambda x:x['readScope'].update(purpose='story_generation'),
                 lambda x:x['outputAudience'].update(sceneId='de_scene_'+'1'*26),
                 lambda x:x['personaLearning']['outputAudience'].update(principalId='de_principal_'+'1'*26),
                 lambda x:x['contextReceipt'].update(contextHash='sha256:'+'0'*64)]
        for i,change in enumerate(changes):
            x=deepcopy(c); change(x); y=deepcopy(r)
            if i != len(changes)-1:
                seal(x); y['contextHash'] = x['contextReceipt']['contextHash']
            with self.subTest(i=i), self.assertRaises(BoundaryViolation): self.validate(x,y)
    def test_shared_canonical_fixtures(self):
        examples = ROOT/'contracts/examples/accepted'
        c, r = (json.loads((examples/(name+'.json')).read_text(encoding='utf8')) for name in
                ('PersonaLearningPublicActorContextV1', 'RuntimePrivatePersonaResultV1'))
        self.assertIsNone(self.validate(c, r))

    def test_manifest_order_and_source_local_governance(self):
        c,r=sample()
        # The second source keeps its own certificate even when it differs from
        # the scope admission fence; all copies must still match exactly.
        source_id = c['publicEvidenceGroups'][0]['components']['conditions'][1]['source']['sourceId']
        def adjust(value):
            if isinstance(value, dict):
                if value.get('sourceId') == source_id:
                    value['governanceRevision']['sourceEpoch'] = 1
                else:
                    for child in value.values(): adjust(child)
            elif isinstance(value, list):
                for child in value: adjust(child)
        adjust(c); adjust(r)
        for m in (c['publicEvidenceGroups'][0]['sourceManifest'], c['sourceManifest'], r['candidates'][0]['sourceManifest']): manifest(m)
        c['contextReceipt']['sourceManifest'] = deepcopy(c['sourceManifest']); seal(c)
        r['contextHash'] = c['contextReceipt']['contextHash']
        self.assertIsNone(self.validate(c,r))
        r['candidates'][0]['sourceManifest']['sources'].reverse()
        manifest(r['candidates'][0]['sourceManifest'])
        with self.assertRaises(BoundaryViolation): self.validate(c,r)

    def test_candidate_rejects_authority_and_wrong_source(self):
        c,r=sample()
        changes=[lambda v:v.update(kind='profile_candidate'), lambda v:v.update(facet='preference'),
                 lambda v:v.update(value={'kind':'text','text':''}),
                 lambda v:v.update(supportingEvidence=['de_evidencegroup_'+'1'*26]),
                 lambda v:v['sourceManifest']['sources'][0].update(sourceRevision=999),
                 lambda v:v.update(confidence=1), lambda v:v.update(supportingEvidence=[])]
        for i,change in enumerate(changes):
            y=deepcopy(r); change(y['candidates'][0])
            with self.subTest(i=i), self.assertRaises(BoundaryViolation): self.validate(c,y)

    def test_public_proposal_and_legacy_context_do_not_accept_private_protocol(self):
        c,r=sample()
        with self.assertRaises(BoundaryViolation): self.validator.validate('PublicActorContextPack', c)
        with self.assertRaises(BoundaryViolation): self.validator.validate('ProposalItem', r['candidates'][0])
        proposal = json.loads((ROOT/'contracts/examples/accepted/AgentProposal.json').read_text(encoding='utf8'))
        self.validator.validate('AgentProposal', proposal)
        proposal['items'].append(deepcopy(r['candidates'][0]))
        with self.assertRaises(BoundaryViolation): self.validator.validate('AgentProposal', proposal)
        with self.assertRaises(BoundaryViolation): self.validator.validate('AgentProposal', r)

    def test_evidence_closure_and_expiry(self):
        c,r=sample(); group=c['publicEvidenceGroups'][0]; candidate=r['candidates'][0]
        variants=[]
        x,y=deepcopy(c),deepcopy(r); y['candidates'][0]['sourceManifest']['sources'].pop(); variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); y['candidates'][0]['sourceManifest']['manifestHash']='sha256:'+'0'*64; variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); x['contextReceipt']['selections'][0]['sourceRefs'].pop(); variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); x['publicEvidenceGroups'][0]['sourceManifest']['manifestHash']='sha256:'+'0'*64; variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); x['publicEvidenceGroups'][0]['scope']['sceneId']='de_scene_'+'1'*26; variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); x['publicEvidenceGroups'][0]['subjectId']='de_principal_'+'1'*26; variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); x['publicEvidenceGroups'][0]['validPeriod']['endsAt']='2026-10-30T00:00:00Z'; variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); y['candidates'][0]['supportingEvidence']*=2; variants.append((x,y))
        x,y=deepcopy(c),deepcopy(r); y['candidates'][0]['counterEvidence']=deepcopy(y['candidates'][0]['supportingEvidence']); variants.append((x,y))
        for i,(x,y) in enumerate(variants):
            seal(x); y['contextHash'] = x['contextReceipt']['contextHash']
            with self.subTest(i=i), self.assertRaises(BoundaryViolation): self.validate(x,y)

if __name__ == '__main__': unittest.main()
