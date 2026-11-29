from tests.contracts.historical_stages import stage_document
"""Choice contract behavior only; no gameplay, authorization or database claim."""
from tests.contracts.player_performance_turn_inventory import restore_pre_player_turn_definitions
from tests.contracts.logical_character_erasure_inventory import restore_pre_logical_character_erasure_definitions
from tests.contracts.generation_adoption_inventory import GENERATION_ADOPTION_DEFS, without_generation_adoption_definitions, without_generation_adoption_public_operations
import copy
import hashlib
import json
from pathlib import Path
import unittest

import rfc8785
from jsonschema import Draft202012Validator
from scripts.dreamecho_generate import render_types

ROOT=Path(__file__).resolve().parents[2]
DEFS={'ContentChoiceOptionV1','ContentChoiceTemplateV1','PrivatePlaytestCompilerPolicyV2','SupportedPrivatePlaytestCompilerPolicy','PublicPlaytestSceneV2','PrivatePlaytestCompatibilityRequirementsV2','PublicPlaytestProjectionV2','SupportedPublicPlaytestProjection'}
OLD='dreamecho.private_playtest.public_projection.v1'
NEW='dreamecho.private_playtest.public_projection.v2'
PRE_CHOICE_DEFINITIONS_SHA256='350663cbe181b1d79eaf9f924d7324f6e3806cf0647281f2fb7039e398dc12f2'


def option(n=0,label='原样 é e\u0301 🌌'):
    return {'optionId':'de_option_'+str(n)*26,'label':label}


def template():
    return {'schemaVersion':'1','decisionPointId':'de_decisionpoint_'+'0'*26,'options':[option(),option(1)]}


class PrivateAuthoredChoiceContracts(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.schema=json.loads((ROOT/'contracts/json-schema/dreamecho.schema.json').read_bytes())
        cls.defs=cls.schema['$defs']

    def validator(self,name):
        self.assertTrue(name in self.defs,'missing authored-choice definition: '+name)
        return Draft202012Validator({'$ref':'#/$defs/'+name,'$defs':self.defs})

    def fixture(self,name):
        return json.loads((ROOT/'contracts/examples/accepted'/f'{name}.json').read_bytes())

    def test_closed_template_labels_and_option_boundaries(self):
        v=self.validator('ContentChoiceTemplateV1')
        self.assertTrue(v.is_valid(template()))
        for size in (2,4):
            x=template();x['options']=[option(i,'🌌'*512)for i in range(size)]
            self.assertTrue(v.is_valid(x))
        bad=[]
        for size in (0,1,5):
            x=template();x['options']=[option(i)for i in range(size)];bad.append(x)
        for field in ('prompt','intent','state','expectedWorldRevision','validUntil','effect','nextSceneId','cost','readScope'):
            bad.append({**template(),field:'forbidden'})
        for value in (None,False,0,[],{},''):
            x=template();x['options'][0]['label']=value;bad.append(x)
        x=template();x['options'][0]['label']='🌌'*513;bad.append(x)
        x=template();x['schemaVersion']=1;bad.append(x)
        for x in bad:self.assertFalse(v.is_valid(x),x)
        # ID-key uniqueness and all-whitespace rejection are Core semantic rules,
        # not false claims about JSON Schema comparing sibling object IDs.
        x=template();x['options'][1]['optionId']=x['options'][0]['optionId']
        self.assertTrue(v.is_valid(x))

    def test_optional_content_field_preserves_absent_empty_and_rejects_lifecycle(self):
        scene={'sceneId':'de_scene_'+'0'*26,'title':'scene','characterIds':[],'decisionPoints':[]}
        v=self.validator('ContentScene')
        self.assertTrue(v.is_valid(scene))
        self.assertTrue(v.is_valid({**scene,'authoredChoices':[]}))
        self.assertTrue(v.is_valid({**scene,'authoredChoices':[template()]}))
        self.assertFalse(v.is_valid({**scene,'authoredChoices':None}))
        self.assertFalse(v.is_valid({**scene,'authoredChoices':[template(),template()]}))
        self.assertNotEqual(rfc8785.dumps(scene),rfc8785.dumps({**scene,'authoredChoices':[]}))

    def test_private_policy_support_is_explicit_optional_unique_and_closed(self):
        cap=self.fixture('ClientCapabilities');v=self.validator('ClientCapabilities')
        self.assertTrue(v.is_valid(cap))
        for policies in ([OLD],[NEW],[OLD,NEW]):
            self.assertTrue(v.is_valid({**cap,'supportedPrivatePlaytestPolicies':policies}))
        for policies in ([],[OLD,OLD],[NEW,NEW],[OLD,NEW,OLD],['unknown'],None):
            self.assertFalse(v.is_valid({**cap,'supportedPrivatePlaytestPolicies':policies}))

    def test_quote_action_and_turn_acknowledgement_are_captured_at_exact_slots(self):
        quote=self.fixture('CreateActionQuoteRequest');turn=self.fixture('CreateTurnRequest')
        for policy in (OLD,NEW):
            x=copy.deepcopy(quote);x['action']['privatePlaytestCompilerPolicy']=policy
            self.assertTrue(self.validator('CreateActionQuoteRequest').is_valid(x))
            self.assertTrue(self.validator('CreateTurnRequest').is_valid({**turn,'privatePlaytestCompilerPolicy':policy}))
            self.assertNotEqual(hashlib.sha256(rfc8785.dumps(quote['action'])).digest(),hashlib.sha256(rfc8785.dumps(x['action'])).digest())
        self.assertFalse(self.validator('CreateActionQuoteRequest').is_valid({**quote,'privatePlaytestCompilerPolicy':NEW}))
        for policy in (None,'unknown',2):
            x=copy.deepcopy(quote);x['action']['privatePlaytestCompilerPolicy']=policy
            self.assertFalse(self.validator('CreateActionQuoteRequest').is_valid(x))
            self.assertFalse(self.validator('CreateTurnRequest').is_valid({**turn,'privatePlaytestCompilerPolicy':policy}))

    def test_projection_v2_is_disjoint_exactly_two_actors_and_ordered_cues(self):
        old=self.fixture('PublicPlaytestProjection')
        x=copy.deepcopy(old);x['schemaVersion']='2';x['compilerPolicy']=NEW;x['scene']['authoredChoices']=[template()]
        x['compatibilityRequirements']['requiredCueKinds']=['scene','dialogue','expression','gesture','interaction']
        self.assertTrue(self.validator('PublicPlaytestProjectionV2').is_valid(x))
        self.assertTrue(self.validator('SupportedPublicPlaytestProjection').is_valid(old))
        self.assertTrue(self.validator('SupportedPublicPlaytestProjection').is_valid(x))
        self.assertFalse(self.validator('PublicPlaytestProjection').is_valid(x))
        for mutate in (lambda v:v.update(schemaVersion='1'),lambda v:v.update(compilerPolicy=OLD),lambda v:v['scene'].update(authoredChoices=[]),lambda v:v.update(characters=v['characters'][:1]),lambda v:v['compatibilityRequirements'].update(requiredCueKinds=['scene','dialogue','interaction','expression','gesture'])):
            y=copy.deepcopy(x);mutate(y)
            self.assertFalse(self.validator('PublicPlaytestProjectionV2').is_valid(y))

    def test_descriptor_supports_both_closed_compatibility_policies(self):
        v=self.validator('PrivatePlaytestDescriptorAvailable')
        old=self.fixture('PrivatePlaytestDescriptorAvailable')
        self.assertTrue(v.is_valid(old))
        current=copy.deepcopy(old)
        current['grant']['version']['compilerPolicy']=NEW
        current['compatibilityRequirements']=self.fixture('PrivatePlaytestCompatibilityRequirementsV2')
        self.assertTrue(v.is_valid(current))
        self.assertTrue(self.validator('PrivatePlaytestDescriptor').is_valid(current))
        for requirements in (None,{}, {**current['compatibilityRequirements'],'extra':False},
                             {**current['compatibilityRequirements'],'minReaderProtocol':1},
                             {**current['compatibilityRequirements'],'requiredCueKinds':['scene','dialogue','interaction']},
                             {**current['compatibilityRequirements'],'requiredCueKinds':['scene','dialogue','expression','interaction','gesture']}):
            invalid=copy.deepcopy(current);invalid['compatibilityRequirements']=requirements
            self.assertFalse(v.is_valid(invalid),requirements)
        invalid=copy.deepcopy(current);invalid['grant']['version']['compilerPolicy']='unknown'
        self.assertFalse(v.is_valid(invalid))
        # The closed wire union does not compare nested policy and requirements.
        # Actual Core/SDK semantic validation must reject mismatched pairs.
        mismatch=copy.deepcopy(current);mismatch['compatibilityRequirements']=old['compatibilityRequirements']
        self.assertTrue(v.is_valid(mismatch))

    def test_only_approved_old_leaf_changes_and_new_definitions(self):
        self.assert_historical_definitions(stage_document('856', 'schema')['$defs'])

    def assert_historical_definitions(self, definitions):
        historical_defs = restore_pre_player_turn_definitions(definitions)
        from tests.contracts.private_authored_choice_inventory import restore_pre_choice_definitions
        from tests.contracts.private_public_consequence_inventory import restore_pre_consequence_definitions
        from tests.contracts.runtime_text_inventory import without_runtime_text_definitions
        from tests.contracts.author_runtime_inventory import without_author_runtime_definitions
        from tests.contracts.private_scene_transition_inventory import restore_pre_scene_transition_definitions
        baseline=restore_pre_consequence_definitions(without_author_runtime_definitions(without_runtime_text_definitions(restore_pre_scene_transition_definitions(without_generation_adoption_definitions(restore_pre_logical_character_erasure_definitions(historical_defs))))))
        before=restore_pre_choice_definitions(baseline)
        self.assertEqual(len(before),788)
        self.assertEqual(hashlib.sha256(rfc8785.dumps(before)).hexdigest(),PRE_CHOICE_DEFINITIONS_SHA256)
        self.assertEqual(set(baseline)-set(before),DEFS)
        for name in ('PrivatePlaytestCompilerPolicy','PublicPlaytestProjection','PublicPlaytestScene','PrivatePlaytestCompatibilityRequirements','DecisionPoint','DecisionOption','PlayerIntent','InteractionCue','PresentationPlan'):
            self.assertEqual(historical_defs[name],before[name])

    def test_published_choice_examples_use_actual_schema_and_generator(self):
        self.assertTrue(DEFS<=self.defs.keys())
        index=json.loads((ROOT/'contracts/examples/index.json').read_bytes())
        rows=[r for r in index['cases']if r['schema'].split('/')[-1]in DEFS]
        self.assertGreaterEqual(sum(r['valid']for r in rows),8)
        self.assertGreaterEqual(sum(not r['valid']for r in rows),20)
        for row in rows:
            self.assertEqual(self.validator(row['schema'].split('/')[-1]).is_valid(json.loads((ROOT/'contracts/examples'/row['file']).read_bytes())),row['valid'],row['name'])
        ts,py=render_types(self.schema);compile(py,'generated-choice-types.py','exec')
        self.assertTrue(ts)
