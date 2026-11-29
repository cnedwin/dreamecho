import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';
const base=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CharacterAssetDefinitionV4.json',import.meta.url),'utf8'));
const entries=n=>Array.from({length:n},(_,i)=>({key:'k'+i,keyword:'词'+i,content:'原文'+i}));
test('V5 admits 200 knowledge entries while V4 retains 64 and the total byte limit remains',()=>{
 const v5={...structuredClone(base),schemaVersion:'5',knowledge:{entries:entries(200)}};assert.deepEqual(validateCharacterAssetDefinition(v5),v5);
 assert.throws(()=>validateCharacterAssetDefinition({...v5,knowledge:{entries:entries(201)}}));assert.throws(()=>validateCharacterAssetDefinition({...v5,schemaVersion:'4'}));
 const huge=structuredClone(v5);huge.knowledge.entries.forEach(e=>e.content='界'.repeat(300));assert.throws(()=>validateCharacterAssetDefinition(huge));
});

test('Wishhh 200-entry import is explicitly V5 and preserves the source while older versions reject it',async()=>{
 const {previewDreamEchoCharacterImport}=await import('../src/character-import-preview.ts');const source=JSON.stringify({basic:{name:'Mira',publicIntro:'Guide'},lorebook:Array.from({length:200},(_,i)=>({keyword:'k'+i,content:'内容'+i}))});
 const p=await previewDreamEchoCharacterImport(source,'wishhh_rolecontent','5');assert.equal(p.canAdopt,true,JSON.stringify(p.findings.filter(x=>x.disposition==='error')));assert.equal(p.candidate.knowledge.entries.length,200);assert.equal(p.sourceText,source);assert.equal(p.candidate.knowledge.entries[199].content,'内容199');assert.equal((await previewDreamEchoCharacterImport(source,'wishhh_rolecontent','4')).canAdopt,false);
});

test('explicit V5 upgrade preserves V4 fields and editor state without changing prior snapshot',async()=>{
 const {applyCharacterKnowledgeV5}=await import('../src/character-preset.ts');const {characterCardFieldsFor,editCharacterCardField}=await import('../src/character-card-editor.ts');const before=structuredClone(base),v5=applyCharacterKnowledgeV5(before);assert.equal(v5.schemaVersion,'5');assert.deepEqual({...v5,schemaVersion:'4'},before);assert.equal(characterCardFieldsFor(v5).knowledge.fields.entries.maximum,200);const edited=editCharacterCardField(v5,['displayName'],'Changed');assert.deepEqual(edited.extensions,before.extensions);assert.deepEqual(before,base);
});

test('V5 200-entry JTGO export refuses over-limit payload without dropping source body',async()=>{
 const {exportJTGOCharacterContent}=await import('../src/character-jtgo-export.ts');const card={...structuredClone(base),schemaVersion:'5',knowledge:{entries:entries(200)}};const result=await exportJTGOCharacterContent(card,'create_content');assert.equal(result.nativeContentJSON,null);assert.ok(result.report.diagnostics.some(x=>x.path==='/lorebook'&&x.code==='TARGET_DRAFT_LIMIT'&&x.blocking));assert.deepEqual(JSON.parse(result.report.definitionJSON),card);assert.equal(card.knowledge.entries.length,200);
});
