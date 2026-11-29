"""Only exact authenticated public catalog metadata may name the other scene."""
from copy import deepcopy
import json,unittest
from dreamecho_agent_runtime import context as boundary
from runtime_fixtures import ROOT,NOW,CHARACTER,OTHER_CHARACTER,ExplicitTestVerifier,fixture,seal
POLICY='dreamecho.private_playtest.public_projection.v4'

def scene_context(current='entry'):
 context,grants,dispatch=fixture()
 p=json.loads((ROOT/'contracts/examples/accepted/PublicPlaytestProjectionV3.json').read_text())
 entry=context['readScope']['sceneId'];next_id='de_scene_'+'1'*26
 p['schemaVersion']='4';p['compilerPolicy']=POLICY;p['scene']['sceneId']=entry
 p['characters'][0]['characterId']=CHARACTER;p['characters'][1]['characterId']=OTHER_CHARACTER
 p['scene']['authoredChoiceConsequences'][0]['characterId']=CHARACTER
 choice=p['scene']['authoredChoices'][0]
 p['scene']['authoredSceneTransitions']=[{'schemaVersion':'1','decisionPointId':choice['decisionPointId'],'optionTargets':[{'optionId':o['optionId'],'targetSceneId':next_id}for o in choice['options']]}]
 p['nextScene']={'kind':'conditional_preview','sceneId':next_id,'title':'Public garden catalog metadata; not an arrival event.'}
 active=entry if current=='entry' else next_id
 def replace_existing_scene(v):
  if isinstance(v,dict):
   for k,x in v.items():
    if k=='sceneId':v[k]=active
    else:replace_existing_scene(x)
  elif isinstance(v,list):
   for x in v:replace_existing_scene(x)
 replace_existing_scene(context)
 context['outputAudience']['participantCharacterIds']=[CHARACTER,OTHER_CHARACTER]
 context['worldPerception']['visibleCharacterIds']=[CHARACTER,OTHER_CHARACTER]
 wrapper=json.loads((ROOT/'contracts/examples/accepted/PlaytestContextProjection.json').read_text())
 wrapper['origin']['contentOwner']['tenantId']=context['readScope']['scope']['tenantId']
 v=wrapper['origin']['version'];v.update(compilerPolicy=POLICY,projectionHash=boundary.canonical_hash(p),castHash=boundary.canonical_hash(p['characters']),capabilityHash=boundary.canonical_hash(p['compatibilityRequirements']))
 wrapper['projection']=p
 source={'sourceId':'de_source_'+'3'*26,'sourceRevision':1,'contentHash':boundary.canonical_hash(p),'governanceRevision':deepcopy(context['governanceRevision'])}
 wrapper['ingressSource']=deepcopy(source);context['contentProjection']=wrapper
 manifest={'sources':[source],'governanceRevision':deepcopy(context['governanceRevision'])};manifest['manifestHash']=boundary.canonical_hash(manifest)
 context['sourceManifest']=deepcopy(manifest);context['contextReceipt']['sourceManifest']=deepcopy(manifest)
 dispatch['readScope']=deepcopy(context['readScope']);dispatch['outputAudience']=deepcopy(context['outputAudience']);dispatch['sourceManifest']=deepcopy(manifest)
 for g in grants:g['sourceVersion']=manifest['manifestHash']
 seal(context,dispatch);return context,grants,dispatch

class TwoSceneContextTests(unittest.TestCase):
 @classmethod
 def setUpClass(cls):cls.validator=boundary.CanonicalValidator(ROOT/'contracts/json-schema/dreamecho.schema.json')
 def validate(self,c,g,d):boundary.validate_context(self.validator,c,g,d,now=NOW,verifier=ExplicitTestVerifier())
 def test_exact_public_catalog_reaches_runtime_in_both_actual_scenes_without_mutation(self):
  for current in ('entry','next'):
   with self.subTest(current=current):
    c,g,d=scene_context(current);before=deepcopy(c);self.validator.validate('ContextPack',c)
    self.validate(c,g,d);self.assertEqual(c,before)
    self.assertEqual(c['worldPerception']['sceneId'],c['readScope']['sceneId'])
    self.assertNotEqual(c['contentProjection']['projection']['scene']['sceneId'],c['contentProjection']['projection']['nextScene']['sceneId'])
 def test_v4_does_not_relax_other_scene_paths_actor_or_source_bindings(self):
  changes=(
   ('wrong_world_scene',lambda c:c['worldPerception'].__setitem__('sceneId','de_scene_'+'1'*26)),
   ('fake_policy',lambda c:c['contentProjection']['projection'].__setitem__('compilerPolicy','dreamecho.private_playtest.public_projection.v3')),
   ('third_scene',lambda c:c['contentProjection']['projection'].__setitem__('thirdScene',{'sceneId':'de_scene_'+'2'*26,'title':'hidden'})),
   ('foreign_actor',lambda c:c['contentProjection']['projection']['characters'][1].__setitem__('characterId','de_character_'+'2'*26)),
   ('changed_source',lambda c:c['contentProjection']['ingressSource'].__setitem__('contentHash','sha256:'+'f'*64)),
   ('changed_origin',lambda c:c['contentProjection']['origin']['version'].__setitem__('projectionHash','sha256:'+'f'*64)),
   ('wrong_current',lambda c:c['readScope'].__setitem__('sceneId','de_scene_'+'2'*26)),
  )
  for name,change in changes:
   with self.subTest(name=name):
    c,g,d=scene_context();change(c);d['readScope']=deepcopy(c['readScope']);seal(c,d)
    with self.assertRaises(boundary.BoundaryViolation):self.validate(c,g,d)
 def test_legacy_and_non_catalog_scene_metadata_keep_global_equality(self):
  c,g,d=fixture();c['worldPerception']['sceneId']='de_scene_'+'1'*26;seal(c,d)
  with self.assertRaises(boundary.BoundaryViolation):self.validate(c,g,d)
  c,g,d=scene_context();g[0]['proof']='not-a-core-proof'
  with self.assertRaises(boundary.BoundaryViolation):self.validate(c,g,d)

 def test_coherently_rehashed_public_catalog_cannot_import_a_foreign_actor(self):
  c,g,d=scene_context();p=c['contentProjection']['projection']
  p['characters'][1]['characterId']='de_character_'+'2'*26
  source=c['contentProjection']['ingressSource'];source['contentHash']=boundary.canonical_hash(p)
  v=c['contentProjection']['origin']['version'];v['projectionHash']=source['contentHash'];v['castHash']=boundary.canonical_hash(p['characters'])
  manifest=c['sourceManifest'];manifest['sources']=[deepcopy(source)]
  manifest['manifestHash']=boundary.canonical_hash({'sources':manifest['sources'],'governanceRevision':manifest['governanceRevision']})
  c['contextReceipt']['sourceManifest']=deepcopy(manifest);d['sourceManifest']=deepcopy(manifest)
  for grant in g:grant['sourceVersion']=manifest['manifestHash']
  seal(c,d);self.validator.validate('ContextPack',c)
  with self.assertRaises(boundary.BoundaryViolation)as failure:self.validate(c,g,d)
  self.assertEqual(str(failure.exception),'public_scene_catalog_roster')
