"""Exact character-card versioning and casting wire checks; no runtime authorization claims."""
import ast, copy, hashlib, json, unittest
from pathlib import Path
import rfc8785
from jsonschema import Draft202012Validator, FormatChecker
from scripts.dreamecho_generate import render_types
R=Path(__file__).resolve().parents[2]
def fixture(n):return json.loads((R/'contracts/examples/accepted'/f'{n}.json').read_bytes())
def digest(v):return 'sha256:'+hashlib.sha256(rfc8785.dumps(v)).hexdigest()
class CharacterCardV2Contracts(unittest.TestCase):
 def setUp(self):self.s=json.loads((R/'contracts/json-schema/dreamecho.schema.json').read_bytes())
 def v(self,n):
  self.assertTrue(n in self.s['$defs'],'missing '+n)
  return Draft202012Validator({'$ref':'#/$defs/'+n,'$defs':self.s['$defs']},format_checker=FormatChecker())
 def test_v1_remains_exact_untagged_and_full_v2_requires_explicit_discriminator(self):
  v=self.v('CharacterAssetDefinition');old=fixture('CharacterAssetDefinition');full=fixture('CharacterAssetDefinitionV2')
  self.assertTrue(v.is_valid(old));self.assertTrue(v.is_valid(full));self.assertTrue(v.is_valid(fixture('CharacterAssetDefinitionV2Minimal')))
  self.assertEqual(digest(old),'sha256:e722392d577e3e50f0940bb10f0c7f865b33905ff3dbfdfd383edcf2b34abde0')
  self.assertEqual(set(self.s['$defs']['CharacterAssetDefinitionV1']['properties']),{'displayName','publicDescription','tags','extensions'})
  for x in ({**old,'schemaVersion':'1'},{**old,'schemaVersion':'2'},{**full,'schemaVersion':'1'},{**full,'systemPrompt':'injected'}):self.assertFalse(v.is_valid(x))
  for key in full:
   x=copy.deepcopy(full);del x[key];self.assertFalse(v.is_valid(x),key)
 def test_all_v2_groups_have_closed_shapes_and_no_author_owned_runtime_receipts(self):
  full=fixture('CharacterAssetDefinitionV2');v=self.v('CharacterAssetDefinition')
  for group in ('profile','portrayal','knowledge','media','creation','distribution'):
   x=copy.deepcopy(full);x[group]['unexpected']='injected';self.assertFalse(v.is_valid(x),group)
   for key in full[group]:
    x=copy.deepcopy(full);del x[group][key];self.assertFalse(v.is_valid(x),group+'.'+key)
  for key,value in [('requestId','forged'),('inputDigest','sha256:'+'0'*64),('simulated',False),('playbackGrant',{}),('moderationResult','approved')]:
   x=copy.deepcopy(full);x['creation']['auditions'][0][key]=value;self.assertFalse(v.is_valid(x),key)
  for key in ('profile','portrayal','knowledge','media','creation','distribution'):
   summary=fixture('CharacterAssetSummary');summary[key]=full[key];self.assertFalse(self.v('CharacterAssetSummary').is_valid(summary),key)
 def test_typed_decimal_nullable_voice_and_finite_materials(self):
  full=fixture('CharacterAssetDefinitionV2');v=self.v('CharacterAssetDefinition')
  for value in (None,0.5,1.125,2):
   x=copy.deepcopy(full);x['media']['voice']['speed']=value;self.assertTrue(v.is_valid(x))
  for value in (0.49,2.01,'1',True):
   x=copy.deepcopy(full);x['media']['voice']['speed']=value;self.assertFalse(v.is_valid(x))
  for value in (-1.11,1.11,'0'):
   x=copy.deepcopy(full);x['media']['voice']['dynamicSpeed']['emotionOffsets']['daily']=value;self.assertFalse(v.is_valid(x))
  for value in ('file:///local/private','http://example.invalid/a','javascript:alert(1)'):
   x=copy.deepcopy(full);x['media']['materials'][0]['locator']={'kind':'https_url','url':value};self.assertFalse(v.is_valid(x))
  x=copy.deepcopy(full);x['media']['materials'][0]['locator']={'kind':'asset','assetId':'de_asset_'+'0'*26};self.assertFalse(v.is_valid(x))
 def test_v2_full_body_hash_and_original_command_golden_are_independent_jcs(self):
  value=fixture('CharacterAssetDefinitionV2');proof=fixture('CharacterAssetWriteResultV2')
  self.assertTrue(self.v('CharacterAssetWriteResult').is_valid(proof))
  self.assertEqual(digest(value),'sha256:2833f4db760be6ce6284fbe01ba6278cba5bde61969aac880caaa2ddba46472b')
  self.assertEqual(proof['receipt']['metadata']['contentHash'],digest(value))
  self.assertEqual(digest({'kind':'dreamecho.content.character_asset.create.v1','request':{'definition':value}}),'sha256:1520a1a0a7fa09b0c6f711a77da6642e0a75f15847657d2a487d42fa9a9a14f1')
  changed=copy.deepcopy(value);changed['portrayal']['boundaries']='Changed private limits.';self.assertNotEqual(digest(changed),digest(value))
  policy=self.s['$defs']['CharacterAssetDefinitionV2']['x-dreamecho-policy']
  self.assertEqual({**fixture('CharacterAssetDefinition'),**policy['explicitEditorUpgrade']['newGroupPreset']},fixture('CharacterAssetDefinitionV2Minimal'))
 def test_casting_optional_preserves_old_content_character_and_is_closed_author_data(self):
  old=fixture('D1DevelopmentStory')['characters'][0];before=rfc8785.dumps(old);casting=fixture('CharacterCastingV1')
  self.assertTrue(self.v('ContentCharacter').is_valid(old));self.assertEqual(rfc8785.dumps(old),before)
  self.assertTrue(self.v('ContentCharacter').is_valid({**old,'casting':casting}))
  self.assertNotIn('casting',self.s['$defs']['ContentCharacter']['required'])
  for patch in ({'schemaVersion':'2'},{'displayColor':'red'},{'initialRelationship':{'favorability':0.5,'summary':''}},{'present':True},{'sourceManifest':{}}):self.assertFalse(self.v('CharacterCastingV1').is_valid({**casting,**patch}))
  for key in casting:
   x=copy.deepcopy(casting);del x[key];self.assertFalse(self.v('CharacterCastingV1').is_valid(x),key)
 def test_codegen_closed_unions_and_all_character_budget_metadata_match_existing_limits(self):
  self.v('CharacterAssetDefinitionV2');ts,py=render_types(self.s);ast.parse(py)
  self.assertIn('export type CharacterAssetDefinitionV2',ts)
  api=json.loads((R/'contracts/openapi/public.openapi.json').read_bytes())
  ops={x['operationId']:x for p in api['paths'].values() for x in p.values() if isinstance(x,dict) and 'operationId'in x}
  for name in ('createCharacterAsset','updateCharacterAsset','archiveCharacterAsset'):
   budget=ops[name]['x-dreamecho-content-budgets']
   self.assertEqual(budget['requestBodyBytes'],131072,name);self.assertEqual(budget['canonicalDefinitionBytes'],122880,name);self.assertEqual(budget['canonicalResponseBytes'],1048576,name)
   self.assertNotIn('requestBytes',budget)
 def test_new_pattern_string_fields_reject_trailing_control_characters(self):
  full=fixture('CharacterAssetDefinitionV2');v=self.v('CharacterAssetDefinition')
  for mutate in (lambda x:x['portrayal']['openings'][0].update(key='arrival\n'),lambda x:x['portrayal']['expressionPreferences']['languagePolicy'].update(languageTag='en-US\n'),lambda x:x['media']['materials'][0]['locator'].update(url='https://example.invalid/a\n')):
   x=copy.deepcopy(full);mutate(x);self.assertFalse(v.is_valid(x))
  self.assertFalse(self.v('CharacterCastingV1').is_valid({**fixture('CharacterCastingV1'),'displayColor':'#123ABC\n'}))
 def test_required_narrative_text_rejects_whitespace_but_optional_text_is_not_trimmed(self):
  full=fixture('CharacterAssetDefinitionV2');v=self.v('CharacterAssetDefinition')
  for mutate in (lambda x:x['portrayal']['openings'][0].update(message=' \t\n'),lambda x:x['portrayal']['dialogueExamples'][0].update(userText=' \t\n'),lambda x:x['portrayal']['dialogueExamples'][0].update(characterText=' \t\n'),lambda x:x['knowledge']['entries'][0].update(keyword=' \u0085'),lambda x:x['knowledge']['entries'][0].update(content=' \t\n'),lambda x:x['portrayal']['expressionPreferences'].update(tone={'kind':'custom','text':' \t\n'})):
   x=copy.deepcopy(full);mutate(x);self.assertFalse(v.is_valid(x))
  x=copy.deepcopy(full);x['portrayal']['backgroundStory']=' \t\n';x['profile']['occupation']=' ';self.assertTrue(v.is_valid(x))
 def test_material_url_raw_authority_and_unicode_rules_match_cross_language_goldens(self):
  v=self.v('CharacterMaterialLocatorV2')
  for url in ('https://@example.invalid/a','https://:@example.invalid/a','https://example.invalid/\u0080','https://example.invalid/\u0085','https://example.invalid/\u009f','https://example.invalid/a\\b'):
   self.assertFalse(v.is_valid({'kind':'https_url','url':url}),repr(url))
  for url in ('https://example.invalid/a#contact@example.invalid','https://example.invalid/\ufeff','https://example.invalid:0/a','https://example.invalid:/a'):
   self.assertTrue(v.is_valid({'kind':'https_url','url':url}),repr(url))
