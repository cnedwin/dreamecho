import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {registerHooks} from 'node:module';
import {fileURLToPath} from 'node:url';
import * as ts from 'typescript';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {newSnapshotDefinition,validateDraft}from '../src/authoring.ts';
import {previewDreamEchoWorldImport}from '../src/world-import-preview.ts';
import {removeWorldScene}from '../src/world-authoring.ts';

const world=await import('../src/world-choices.ts').catch(()=>({}));
const freeze=value=>{if(value&&typeof value==='object'){Object.freeze(value);for(const child of Object.values(value))freeze(child);}return value;};
const fixture=()=>{const d=newSnapshotDefinition();d.scenes=[{...d.scenes[0],decisionPoints:[],characterIds:d.characters.map(c=>c.characterId)}];d.compatibilityRequirements.requiredCueKinds=d.compatibilityRequirements.requiredCueKinds.filter(kind=>kind!=='interaction');return d;};
const choiceFixture=()=>world.addWorldAuthoredChoice(fixture(),fixture().scenes[0].sceneId,'en-US');
const point=d=>d.scenes[0].authoredChoices[0];
async function ui(){const hook=registerHooks({load(url,context,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx')&&url.includes('/dreamecho-studio/src/'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,context);}});try{return{...await import('../src/world-choices-panel.tsx').catch(()=>({})),...await import('../src/world-scenes-panel.tsx'),...await import('../src/world-choices-i18n.ts').catch(()=>({})),...await import('../src/i18n.tsx')};}finally{hook.deregister();}}

test('AuthoredChoice editor creates two stable typed options and changes only the scene plus its declared cue requirement',()=>{
 assert.equal(typeof world.addWorldAuthoredChoice,'function');const d=freeze(fixture()),before=structuredClone(d),next=world.addWorldAuthoredChoice(d,d.scenes[0].sceneId,'en-US'),p=point(next);
 assert.deepEqual(Object.keys(p).sort(),['decisionPointId','options','schemaVersion']);assert.equal(p.schemaVersion,'1');assert.match(p.decisionPointId,/^de_decisionpoint_[0-9a-hjkmnp-tv-z]{26}$/);assert.equal(p.options.length,2);assert.equal(new Set(p.options.map(o=>o.optionId)).size,2);
 for(const o of p.options){assert.match(o.optionId,/^de_option_[0-9a-hjkmnp-tv-z]{26}$/);assert.deepEqual(Object.keys(o).sort(),['label','optionId']);assert.ok(o.label.trim());}
 for(const key of Object.keys(d).filter(k=>!['scenes','compatibilityRequirements'].includes(k)))assert.equal(next[key],d[key],key);for(const key of Object.keys(d.scenes[0]))assert.equal(next.scenes[0][key],d.scenes[0][key],key);assert.deepEqual(d,before);assert.ok(!Object.hasOwn(d.scenes[0],'authoredChoices'));
});

test('AuthoredChoice label edits preserve exact Unicode and invalid local text with finite validation instead of normalizing',()=>{
 assert.equal(typeof world.setWorldAuthoredChoiceLabel,'function');assert.equal(typeof world.worldAuthoredChoiceIssues,'function');const d=freeze(choiceFixture()),p=point(d),id=p.options[0].optionId,text='e\u0301 雨夜 🌧️ <script>原文</script>';
 const next=world.setWorldAuthoredChoiceLabel(d,d.scenes[0].sceneId,id,text);assert.equal(point(next).options[0].label,text);assert.equal(point(next).decisionPointId,p.decisionPointId);assert.equal(point(next).options[0].optionId,id);assert.equal(point(next).options[1],p.options[1]);assert.equal(point(d).options[0].label,'Option 1');assert.deepEqual(world.worldAuthoredChoiceIssues(next),[]);
 for(const [raw,code]of[['  \n','label_required'],['x'.repeat(513),'label_length'],['\ud800','label_unicode']]){const edited=world.setWorldAuthoredChoiceLabel(d,d.scenes[0].sceneId,id,raw);assert.equal(point(edited).options[0].label,raw);assert.ok(world.worldAuthoredChoiceIssues(edited).some(i=>i.code===code));}
 const exact=world.setWorldAuthoredChoiceLabel(d,d.scenes[0].sceneId,id,'🌧'.repeat(512));assert.deepEqual(world.worldAuthoredChoiceIssues(exact),[]);
});

test('AuthoredChoice option add and remove enforce two to four without renaming remaining IDs or touching other fields',()=>{
 assert.equal(typeof world.addWorldAuthoredChoiceOption,'function');assert.equal(typeof world.removeWorldAuthoredChoiceOption,'function');let d=freeze(choiceFixture()),original=point(d).options.map(o=>o.optionId);
 assert.throws(()=>world.removeWorldAuthoredChoiceOption(d,d.scenes[0].sceneId,original[0]));
 const three=world.addWorldAuthoredChoiceOption(d,d.scenes[0].sceneId,'en-US'),four=world.addWorldAuthoredChoiceOption(three,d.scenes[0].sceneId,'en-US');assert.deepEqual(point(four).options.slice(0,2).map(o=>o.optionId),original);assert.equal(new Set(point(four).options.map(o=>o.optionId)).size,4);assert.throws(()=>world.addWorldAuthoredChoiceOption(four,d.scenes[0].sceneId,'en-US'));
 const next=world.removeWorldAuthoredChoiceOption(four,d.scenes[0].sceneId,point(four).options[1].optionId);assert.deepEqual(point(next).options,[point(four).options[0],point(four).options[2],point(four).options[3]]);assert.equal(point(next).decisionPointId,point(d).decisionPointId);assert.equal(next.characters,d.characters);assert.equal(next.sourceManifest,d.sourceManifest);
});

test('AuthoredChoice removal is explicit and preserves omitted versus empty fields elsewhere',()=>{
 assert.equal(typeof world.removeWorldAuthoredChoice,'function');const d=freeze(choiceFixture()),before=structuredClone(d),next=world.removeWorldAuthoredChoice(d,d.scenes[0].sceneId);assert.ok(!Object.hasOwn(next.scenes[0],'authoredChoices'));for(const key of Object.keys(d).filter(k=>!['scenes','compatibilityRequirements'].includes(k)))assert.equal(next[key],d[key],key);assert.deepEqual(d,before);
 const old=fixture();assert.equal(world.removeWorldAuthoredChoice(old,old.scenes[0].sceneId),old);const empty={...old,scenes:[{...old.scenes[0],authoredChoices:[]}]};assert.equal(world.removeWorldAuthoredChoice(empty,empty.scenes[0].sceneId),empty);
});

test('AuthoredChoice explicit addition and removal update interaction requirements only when needed across all scenes',()=>{
 const d=freeze(fixture()),kinds=d.compatibilityRequirements.requiredCueKinds,added=world.addWorldAuthoredChoice(d,d.scenes[0].sceneId,'en-US');assert.deepEqual(added.compatibilityRequirements.requiredCueKinds,[...kinds,'interaction']);for(const k of Object.keys(d.compatibilityRequirements).filter(k=>k!=='requiredCueKinds'))assert.equal(added.compatibilityRequirements[k],d.compatibilityRequirements[k]);
 const removed=world.removeWorldAuthoredChoice(added,added.scenes[0].sceneId);assert.deepEqual(removed.compatibilityRequirements.requiredCueKinds,kinds);const edited=world.setWorldAuthoredChoiceLabel(added,added.scenes[0].sceneId,point(added).options[0].optionId,'Label');assert.equal(edited.compatibilityRequirements,added.compatibilityRequirements);
 const other=structuredClone(added.scenes[0]);other.sceneId='de_scene_'+'8'.repeat(26);other.authoredChoices[0].decisionPointId='de_decisionpoint_'+'8'.repeat(26);other.authoredChoices[0].options.forEach((o,i)=>o.optionId='de_option_'+String(i+7).repeat(26));const multiple={...added,scenes:[other,added.scenes[0]]};assert.equal(world.removeWorldAuthoredChoice(multiple,added.scenes[0].sceneId).compatibilityRequirements,multiple.compatibilityRequirements);
 const runtimeOther={...added,scenes:[added.scenes[0],{...other,authoredChoices:[],decisionPoints:[{decisionPointId:'de_decisionpoint_'+'9'.repeat(26)}]}]};assert.equal(world.removeWorldAuthoredChoice(runtimeOther,added.scenes[0].sceneId).compatibilityRequirements,runtimeOther.compatibilityRequirements);assert.deepEqual(d.compatibilityRequirements.requiredCueKinds,kinds);
});

test('AuthoredChoice transforms reject duplicate unknown and unsupported identities and preserve source data',()=>{
 assert.equal(typeof world.addWorldAuthoredChoice,'function');const base=fixture();for(const d of[{...base,scenes:[base.scenes[0],base.scenes[0]]},{...base,characters:[base.characters[0]]},{...base,scenes:[{...base.scenes[0],characterIds:[]}]},{...base,scenes:[{...base.scenes[0],sceneId:base.scenes[0].sceneId+'\n'}]}]){const before=structuredClone(d);assert.throws(()=>world.addWorldAuthoredChoice(d,d.scenes[0].sceneId));assert.deepEqual(d,before);}
 const d=choiceFixture(),before=structuredClone(d);assert.throws(()=>world.addWorldAuthoredChoice(d,d.scenes[0].sceneId));assert.throws(()=>world.setWorldAuthoredChoiceLabel(d,'de_scene_99999999999999999999999999',point(d).options[0].optionId,'Other'));assert.throws(()=>world.setWorldAuthoredChoiceLabel(d,d.scenes[0].sceneId,'de_option_99999999999999999999999999','Other'));const duplicate=structuredClone(d);point(duplicate).options[1].optionId=point(duplicate).options[0].optionId;assert.throws(()=>world.addWorldAuthoredChoiceOption(duplicate,duplicate.scenes[0].sceneId));assert.deepEqual(d,before);
});

test('AuthoredChoice availability is a side effect free local editor gate and never allocates identities',()=>{
 assert.equal(typeof world.canAddWorldAuthoredChoice,'function');const d=freeze(fixture()),before=structuredClone(d);for(let i=0;i<3;i++)assert.equal(world.canAddWorldAuthoredChoice(d,d.scenes[0].sceneId),true);assert.deepEqual(d,before);assert.equal(world.canAddWorldAuthoredChoice(d,'bad'),false);
 const existing=choiceFixture();assert.equal(world.canAddWorldAuthoredChoice(existing,existing.scenes[0].sceneId),false);const empty={...d,scenes:[{...d.scenes[0],authoredChoices:[]}]};assert.equal(world.canAddWorldAuthoredChoice(empty,empty.scenes[0].sceneId),true);assert.deepEqual(empty.scenes[0].authoredChoices,[]);
});

test('AuthoredChoice deletion confirmation refuses replaced disabled or superseded editor contexts',async()=>{
 const m=await ui();assert.equal(typeof m.resolveWorldChoiceRemoval,'function');const d=choiceFixture(),context={definition:d,disabled:false},request={context,sceneId:d.scenes[0].sceneId};assert.ok(!Object.hasOwn(m.resolveWorldChoiceRemoval(request,context).scenes[0],'authoredChoices'));
 for(const next of[{definition:structuredClone(d),disabled:false},{definition:d,disabled:true},{definition:d,disabled:false}])assert.equal(m.resolveWorldChoiceRemoval(request,next),null);assert.equal(m.resolveWorldChoiceRemoval(null,context),null);
});

test('AuthoredChoice desktop panel renders bilingual plain labels native controls limits and readonly IDs without mutating drafts',async()=>{
 const m=await ui();assert.equal(typeof m.WorldChoicesPanel,'function');const base=choiceFixture(),d=world.setWorldAuthoredChoiceLabel(base,base.scenes[0].sceneId,point(base).options[0].optionId,'<script>PUBLIC</script>');let changes=0;
 for(const locale of['en-US','zh-CN']){const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:locale},createElement(m.WorldChoicesPanel,{definition:d,disabled:false,onChange:()=>changes++})));assert.ok(html.includes('&lt;script&gt;PUBLIC&lt;/script&gt;'));assert.ok(!html.includes('<script>'));assert.ok(html.includes(point(d).decisionPointId));assert.ok(html.includes(point(d).options[0].optionId));assert.ok(html.includes(locale==='en-US'?'Add option':'添加选项'));assert.ok(html.includes(locale==='en-US'?'Remove choice':'移除选项组'));assert.ok(html.includes('textarea'));assert.ok(!html.includes('maxLength='));}
 const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:'en-US'},createElement(m.WorldChoicesPanel,{definition:d,disabled:true,onChange:()=>assert.fail('readonly rendered a change')})));assert.ok(html.includes('fieldset disabled=""'));assert.equal(changes,0);
});

test('AuthoredChoice scene summary counts authored groups once alongside legacy decisions in both desktop languages without changing the draft',async()=>{
 const m=await ui(),base=fixture(),authored=world.addWorldAuthoredChoiceOption(world.addWorldAuthoredChoiceOption(choiceFixture(),base.scenes[0].sceneId,'en-US'),base.scenes[0].sceneId,'en-US');
 const{authoredChoicePlan}=await import('../../../packages/dreamecho-ui/test/private-authored-choice-fixtures.mjs'),decisions=(await authoredChoicePlan()).plan.decisionPoints;
 const variants=[[base,0],[{...base,scenes:[{...base.scenes[0],authoredChoices:[]}]},0],[authored,1],[{...base,scenes:[{...base.scenes[0],decisionPoints:decisions}]},1],[{...authored,scenes:[{...authored.scenes[0],decisionPoints:decisions}]},2]];
 for(const[d,count]of variants){const before=structuredClone(d);freeze(d);for(const locale of['en-US','zh-CN']){
  const html=renderToStaticMarkup(createElement(m.StudioI18nProvider,{initialLocale:locale},createElement(m.WorldScenesPanel,{definition:d,disabled:false,onChange:()=>assert.fail('summary render changed the draft')})));
  const facts=html.match(/<div class="world-scene-facts">(.*?)<\/div>/s);assert.ok(facts,'rendered scene facts');
  assert.ok(facts[1].includes(`${locale==='en-US'?'Decision points':'互动节点'}: ${count}</span>`),`${locale}: expected ${count} interaction groups; got ${facts[1]}`);
 }assert.deepEqual(d,before);}
 assert.equal(point(authored).options.length,4,'four options still represent one authored group');
});

test('AuthoredChoice local save validation rejects incomplete labels and duplicate option IDs before any save',()=>{
 const d=choiceFixture(),blank=world.setWorldAuthoredChoiceLabel(d,d.scenes[0].sceneId,point(d).options[0].optionId,' ');assert.ok(validateDraft(blank).some(issue=>issue.code==='authored_choice'));
 const duplicate=structuredClone(d);point(duplicate).options[1].optionId=point(duplicate).options[0].optionId;assert.ok(validateDraft(duplicate).some(issue=>issue.code==='authored_choice'));assert.ok(!validateDraft(d).some(issue=>issue.code==='authored_choice'));
});

test('AuthoredChoice world JSON import retains every exact source label and diagnoses too few options at their source leaves',async()=>{
 const d=choiceFixture(),source=JSON.stringify(d),preview=await previewDreamEchoWorldImport(source);assert.equal(preview.canAdopt,true);assert.deepEqual(preview.candidate,d);const label='/scenes/0/authoredChoices/0/options/0/label';assert.ok(preview.findings.some(f=>f.pointer===label&&f.disposition==='mapped'&&f.raw===JSON.stringify(point(d).options[0].label)));
 const invalid=structuredClone(d);point(invalid).options.pop();const result=await previewDreamEchoWorldImport(JSON.stringify(invalid));assert.equal(result.canAdopt,false);assert.equal(result.candidate,null);assert.ok(result.findings.some(f=>f.pointer.startsWith('/scenes/0/authoredChoices/0/options/')&&f.code==='TARGET_CONSTRAINT'));
 for(const empty of[false,true]){const old=fixture();if(empty)old.scenes[0].authoredChoices=[];const p=await previewDreamEchoWorldImport(JSON.stringify(old));assert.equal(p.canAdopt,true);assert.equal(Object.hasOwn(p.candidate.scenes[0],'authoredChoices'),empty);}
});

test('AuthoredChoice deleting its scene clears only an unused interaction requirement and never downgrades other scene or unknown features',()=>{
 const d=choiceFixture(),other={...d.scenes[0],sceneId:'de_scene_'+'8'.repeat(26),authoredChoices:[]},two={...d,scenes:[d.scenes[0],other]},removed=removeWorldScene(two,d.scenes[0].sceneId);assert.ok(!removed.compatibilityRequirements.requiredCueKinds.includes('interaction'));assert.deepEqual(removed.compatibilityRequirements.requiredCueKinds,two.compatibilityRequirements.requiredCueKinds.filter(k=>k!=='interaction'));assert.equal(removed.scenes[0],other);assert.equal(removed.characters,two.characters);
 const unknown={...two,unknownInteraction:{kind:'future'}};assert.equal(removeWorldScene(unknown,d.scenes[0].sceneId).compatibilityRequirements,unknown.compatibilityRequirements);
 const another=structuredClone(d.scenes[0]);another.sceneId=other.sceneId;another.authoredChoices[0].decisionPointId='de_decisionpoint_'+'8'.repeat(26);another.authoredChoices[0].options.forEach((o,i)=>o.optionId='de_option_'+String(i+7).repeat(26));const remains={...d,scenes:[d.scenes[0],another]};assert.equal(removeWorldScene(remains,d.scenes[0].sceneId).compatibilityRequirements,remains.compatibilityRequirements);
 const noChoices={...two,scenes:[{...two.scenes[0],authoredChoices:[]},other]};assert.equal(removeWorldScene(noChoices,d.scenes[0].sceneId).compatibilityRequirements,noChoices.compatibilityRequirements);
});
