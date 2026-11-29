import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync}from 'node:fs';
import {registerHooks}from 'node:module';
import {fileURLToPath}from 'node:url';
import * as ts from 'typescript';
import {createElement}from 'react';
import {renderToStaticMarkup}from 'react-dom/server';
import {authoredChoicePlan}from './private-authored-choice-fixtures.mjs';
import {decodeWorldEntryView,validatePrivatePlanJoin,decodePrivateDescriptor}from '../src/private-playtest.ts';
import {canonicalJson,jsonFingerprint,privatePlaytestGrantEntityTag}from '../src/fingerprint.ts';
import {validateDraftDefinition}from '../src/content-drafts.ts';
import {PlayerRuntime}from '../../../apps/dreamecho-player-web/src/runtime.ts';
import {privatePlaytestWorldCreateFingerprint}from '../src/fingerprint.ts';
import {webCapabilities}from '../src/preview.ts';
import {previewDreamEchoWorldImport}from '../../../apps/dreamecho-studio/src/world-import-preview.ts';
import {newSnapshotDefinition}from '../../../apps/dreamecho-studio/src/authoring.ts';
import * as choices from '../../../apps/dreamecho-studio/src/world-choices.ts';
import * as worlds from '../../../apps/dreamecho-studio/src/world-authoring.ts';
import {enableWorldPublicConsequence}from '../../../apps/dreamecho-studio/src/world-public-consequence.ts';
const shared=await import('../src/public-scene-transition.ts').catch(()=>({}));
const editor=await import('../../../apps/dreamecho-studio/src/world-scene-transition.ts').catch(()=>({}));
const policy='dreamecho.private_playtest.public_projection.v4',nextId='de_scene_'+'9'.repeat(26);
const freeze=x=>{if(x&&typeof x==='object'){Object.values(x).forEach(freeze);Object.freeze(x);}return x;};
async function fixture(stage='intro'){
 const f=await authoredChoicePlan(),e=f.entry,p=e.projection,s=p.scene,ids=p.characters.map(c=>c.characterId),v=e.binding.origin.version;
 p.schemaVersion='4';p.compilerPolicy=policy;p.nextScene={kind:'conditional_preview',sceneId:nextId,title:'The public garden'};
 s.authoredChoiceConsequences=[{schemaVersion:'1',decisionPointId:s.authoredChoices[0].decisionPointId,characterId:ids[0],metric:'trust',initialValue:50,minimum:0,maximum:100,optionEffects:s.authoredChoices[0].options.map((o,i)=>({optionId:o.optionId,delta:i?-10:5}))}];
 s.authoredSceneTransitions=[{schemaVersion:'1',decisionPointId:s.authoredChoices[0].decisionPointId,optionTargets:s.authoredChoices[0].options.map(o=>({optionId:o.optionId,targetSceneId:nextId}))}];
 e.publicChoiceState={decisionPointId:s.authoredChoices[0].decisionPointId,characterId:ids[0],metric:'trust',value:50,metricRevision:0,resolved:false};
 if(stage!=='intro'){e.worldRevision=stage==='choice'?2:3;e.publicChoiceState={...e.publicChoiceState,value:55,metricRevision:1,resolved:true};f.plan.decisionPoints=[];f.plan.orderedCues=f.plan.orderedCues.filter(c=>c.type!=='interaction');}
 const current=stage==='intro'?s.sceneId:nextId,presented=stage==='say'?nextId:s.sceneId;
 e.publicSceneState={sceneId:current,title:current===nextId?p.nextScene.title:s.title,presentationSceneId:presented,worldRevision:e.worldRevision};
 e.readScope.sceneId=current;e.outputAudience.sceneId=presented;e.outputAudience.audienceRevision=e.worldRevision;
 v.compilerPolicy=policy;v.projectionHash=await jsonFingerprint(p);v.castHash=await jsonFingerprint(p.characters);v.capabilityHash=await jsonFingerprint(p.compatibilityRequirements);
 v.contentVersion=await jsonFingerprint({kind:'dreamecho.private_playtest.content_version.v1',contentOwner:e.binding.origin.contentOwner,worldVersionId:v.worldVersionId,contentRevision:v.contentRevision,compilerPolicy:v.compilerPolicy,projectionHash:v.projectionHash,castHash:v.castHash,capabilityHash:v.capabilityHash});
 e.binding.contentVersion=v.contentVersion;e.binding.ingress.contentHash=v.projectionHash;e.ingressSource.contentHash=v.projectionHash;
 e.binding.bindingHash=await jsonFingerprint({kind:'dreamecho.private_playtest.entry_binding.v1',scope:e.binding.scope,principalId:e.binding.principalId,origin:e.binding.origin,contentVersion:e.binding.contentVersion,ingress:e.binding.ingress});
 e.sourceManifest.sources=[structuredClone(e.ingressSource)];e.sourceManifest.manifestHash=await jsonFingerprint({sources:e.sourceManifest.sources,governanceRevision:e.sourceManifest.governanceRevision});e.lease.entryBindingHash=e.binding.bindingHash;e.lease.sourceManifestHash=e.sourceManifest.manifestHash;
 f.grant.version=structuredClone(v);f.grant.limits.maxScenes=2;f.context.grant=f.grant;
 Object.assign(f.plan,{contentVersion:v.contentVersion,worldRevision:e.worldRevision,audience:{...e.outputAudience,audienceRevision:e.worldRevision-1},sourceManifest:structuredClone(e.sourceManifest),governanceRevision:e.sourceManifest.governanceRevision});
 f.plan.orderedCues=[{cueId:'de_cue_'+'3'.repeat(26),sequence:0,startOffsetMs:0,durationMs:1,type:'scene',sceneId:presented},...f.plan.orderedCues.map(c=>({...c,sequence:c.sequence+1,...(c.type==='dialogue'?{audience:structuredClone(f.plan.audience)}:{})}))];return f;
}
function draft(){let d=newSnapshotDefinition();d=choices.addWorldAuthoredChoice(d,d.scenes[0].sceneId,'en-US');return enableWorldPublicConsequence(d,d.scenes[0].sceneId,d.characters[0].characterId);}
async function ui(){const hook=registerHooks({load(url,ctx,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,ctx);}});try{return{...await import('../../../apps/dreamecho-studio/src/world-scene-transition-panel.tsx').catch(()=>({})),...await import('../../../apps/dreamecho-player-web/src/public-scene-state-panel.tsx').catch(()=>({})),...await import('../../../apps/dreamecho-player-web/src/private-scene-heading.tsx').catch(()=>({})),...await import('../../../apps/dreamecho-studio/src/i18n.tsx')};}finally{hook.deregister();}}
test('TwoPublicScenes V4 decoder binds actual current scene while keeping historical presentation in its original scene',async()=>{
 for(const stage of['intro','choice','say']){const f=await fixture(stage),decoded=await decodeWorldEntryView(f.entry,f.context);assert.equal(decoded.publicSceneState.sceneId,stage==='intro'?f.entry.projection.scene.sceneId:nextId);await validatePrivatePlanJoin(decoded,f.plan,f.admission,f.context.now,f.grant);}
});
test('TwoPublicScenes V4 rejects forged scene titles revisions scope presentation and grant limits without loosening old V2',async()=>{
 const f=await fixture('choice');for(const mutate of[e=>delete e.publicSceneState,e=>e.publicSceneState.sceneId=e.projection.scene.sceneId,e=>e.publicSceneState.title='invented',e=>e.publicSceneState.worldRevision--,e=>e.publicSceneState.presentationSceneId='de_scene_'+'8'.repeat(26),e=>e.publicSceneState.extra='x',e=>e.readScope.sceneId=e.projection.scene.sceneId,e=>e.outputAudience.sceneId=nextId]){const e=structuredClone(f.entry);mutate(e);await assert.rejects(decodeWorldEntryView(e,f.context));}
 const old=await authoredChoicePlan();old.entry.publicSceneState=f.entry.publicSceneState;await assert.rejects(decodeWorldEntryView(old.entry,old.context));
 const bad=structuredClone(f.plan);bad.orderedCues[0].sceneId=nextId;await assert.rejects(validatePrivatePlanJoin(f.entry,bad,f.admission,f.context.now,f.grant));
 const descriptor={kind:'available',grant:f.grant,grantRevision:1,etag:await privatePlaytestGrantEntityTag(f.grant,1),compatibilityRequirements:f.entry.projection.compatibilityRequirements};await decodePrivateDescriptor(descriptor,f.grant.grantId);descriptor.grant.limits.maxScenes=1;await assert.rejects(decodePrivateDescriptor(descriptor,f.grant.grantId));
});
test('TwoPublicScenes editor creates a complete explicit public graph and preserves identities through option edits and reordering',()=>{
 assert.equal(typeof editor.enableWorldSceneTransition,'function');const d=freeze(draft()),before=canonicalJson(d),id=d.scenes[0].sceneId;let n=editor.enableWorldSceneTransition(d,id,'en-US');validateDraftDefinition(n);assert.equal(n.scenes.length,2);assert.equal(n.entrySceneId,id);assert.equal(n.characters,d.characters);assert.equal(canonicalJson(d),before);
 const other=n.scenes.find(s=>s.sceneId!==id);assert.deepEqual(other.characterIds,n.scenes[0].characterIds);const more=choices.addWorldAuthoredChoiceOption(n,id);validateDraftDefinition(more);assert.equal(more.scenes.find(s=>s.sceneId===id).authoredSceneTransitions[0].optionTargets.length,3);
 const fewer=choices.removeWorldAuthoredChoiceOption(more,id,more.scenes[0].authoredChoices[0].options[2].optionId);validateDraftDefinition(fewer);
 const moved=worlds.moveWorldScene(n,id,'down');validateDraftDefinition(moved);assert.equal(moved.entrySceneId,id);assert.deepEqual(moved.scenes[1].authoredChoices,n.scenes[0].authoredChoices);assert.throws(()=>worlds.removeWorldScene(moved,other.sceneId));assert.throws(()=>worlds.removeWorldScene(moved,id));
 const disabled=editor.removeWorldSceneTransition(n);assert.ok(!Object.hasOwn(disabled,'entrySceneId'));assert.ok(!Object.hasOwn(disabled.scenes[0],'authoredSceneTransitions'));assert.equal(disabled.scenes.length,2);
});
test('TwoPublicScenes strict whole-graph validator and import reject hidden third scenes foreign targets and partial ordered mappings',async()=>{
 assert.equal(typeof shared.validatePublicSceneGraph,'function');const d=draft(),n=editor.enableWorldSceneTransition(d,d.scenes[0].sceneId,'en-US');validateDraftDefinition(n);
 for(const mutate of[d=>d.scenes.push({...structuredClone(d.scenes[1]),sceneId:'de_scene_'+'8'.repeat(26)}),d=>d.scenes[0].authoredSceneTransitions[0].optionTargets.reverse(),d=>d.scenes[0].authoredSceneTransitions[0].optionTargets[0].targetSceneId=d.entrySceneId,d=>d.scenes[1].characterIds.pop(),d=>delete d.entrySceneId,d=>d.scenes[0].authoredSceneTransitions[0].extra=true]){const x=structuredClone(n);mutate(x);assert.throws(()=>validateDraftDefinition(x));const rejected=await previewDreamEchoWorldImport(JSON.stringify(x));assert.equal(rejected.canAdopt,false);}
 const good=await previewDreamEchoWorldImport(JSON.stringify(n));assert.equal(good.canAdopt,true);assert.deepEqual(good.candidate,n);assert.ok(good.findings.some(f=>f.pointer.endsWith('/optionTargets/0/targetSceneId')&&f.disposition==='mapped'));
});
test('TwoPublicScenes player current-scene label is bilingual lease-bound and never relabels a historical scene cue',async()=>{
 const {PublicSceneStatePanel}=await ui();assert.equal(typeof PublicSceneStatePanel,'function');const f=await fixture('choice');for(const locale of['zh-CN','en-US']){const html=renderToStaticMarkup(createElement(PublicSceneStatePanel,{entry:f.entry,locale,now:f.context.now}));assert.ok(html.includes('The public garden'));assert.ok(html.includes(locale==='zh-CN'?'当前场景':'Current scene'));}
 assert.equal(renderToStaticMarkup(createElement(PublicSceneStatePanel,{entry:f.entry,locale:'en-US',now:Date.parse(f.entry.lease.expiresAt)})),'');assert.equal(f.plan.orderedCues[0].sceneId,f.entry.projection.scene.sceneId);
});
test('TwoPublicScenes desktop controls disclose exact targets bilingually without mutating source or presenting model text as rule authority',async()=>{
 const {WorldSceneTransitionPanel,StudioI18nProvider}=await ui();assert.equal(typeof WorldSceneTransitionPanel,'function');const d=draft(),n=freeze(editor.enableWorldSceneTransition(d,d.scenes[0].sceneId,'en-US')),before=canonicalJson(n);let writes=0;
 for(const locale of['zh-CN','en-US']){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale},createElement(WorldSceneTransitionPanel,{definition:n,disabled:false,onChange:()=>writes++})));assert.ok(html.includes(locale==='zh-CN'?'公开场景转移':'Public scene transition'));for(const o of n.scenes[0].authoredChoices[0].options)assert.ok(html.includes(o.label));assert.ok(html.includes(n.scenes[1].title));}
 assert.equal(writes,0);assert.equal(canonicalJson(n),before);
});
test('TwoPublicScenes Web explicitly advertises V4 without inferring it from old interaction support',()=>{assert.ok(webCapabilities().supportedPrivatePlaytestPolicies.includes(policy));});

test('TwoPublicScenes Runtime keeps V4 acknowledgements in the reviewed quote and one unknown original without repurchase',async()=>{
 const f=await fixture(),e=f.entry,clock=Date.now();f.context.now=clock;f.grant.createdAt=new Date(clock-1000).toISOString();f.grant.expiresAt=new Date(clock+599000).toISOString();e.lease.issuedAt=new Date(clock-1000).toISOString();e.lease.expiresAt=new Date(clock+14000).toISOString();
 const descriptor={kind:'available',grant:f.grant,grantRevision:1,etag:await privatePlaytestGrantEntityTag(f.grant,1),compatibilityRequirements:e.projection.compatibilityRequirements};let quotes=0,writes=0,quoteBody,turnBody;
 const located=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/PrivatePlaytestWorldLocated.json',import.meta.url),'utf8'));located.entryView=e;located.receipt.entryBinding=structuredClone(e.binding);located.receipt.targetId=f.grant.grantId;located.receipt.instance.instanceId=e.binding.scope.instanceId;located.receipt.instance.rootBranchId=e.binding.scope.branchId;located.receipt.instance.contentVersion=e.binding.contentVersion;
 const runtime=new PlayerRuntime({baseUrl:'http://localhost:5199',fetch:async(input,options)=>{const path=new URL(String(input)).pathname,body=options?.body?JSON.parse(options.body):undefined;
  if(path.endsWith('/private-playtests/'+f.grant.grantId))return Response.json(descriptor);
  if(path.endsWith('/world-instances')){located.receipt.idempotencyKey=options.headers['Idempotency-Key'];located.receipt.requestFingerprint=await privatePlaytestWorldCreateFingerprint(f.grant.grantId,body);return Response.json(located,{status:201});}
  if(path.endsWith('/action-quotes')){quotes++;quoteBody=body;return Response.json({quoteId:'two-public-scene-quote',principalId:e.binding.principalId,actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(clock+60000).toISOString()});}
  if(path.endsWith('/turns')){writes++;turnBody=body;throw Error('No acknowledgement observed');}throw Error('Unexpected request');
 }},{now:()=>clock,privatePlaytestEnabled:()=>true});
 runtime.connect({principalId:e.binding.principalId,sessionEpoch:e.lease.sessionEpoch,accessToken:'fixture',contentHash:'sha256:'+'a'.repeat(64)});await runtime.selectPrivatePlaytest(f.grant.grantId);await runtime.enterWorld();assert.ok(runtime.state.world);
 const c=e.projection.scene.authoredChoices[0];await runtime.quoteIntent({type:'choose',decisionPointId:c.decisionPointId,optionId:c.options[0].optionId});await runtime.confirmQuote();assert.equal(quoteBody.action.privatePlaytestCompilerPolicy,policy);assert.equal(turnBody.privatePlaytestCompilerPolicy,policy);assert.equal(runtime.state.operation.state,'unknown');const original=structuredClone(runtime.state.operation.pendingIdentity);await runtime.confirmQuote();assert.equal(writes,1);assert.equal(quotes,1);assert.deepEqual(runtime.state.operation.pendingIdentity,original);runtime.disconnect();
});

test('TwoPublicScenes heading follows the admitted historical presentation rather than the current scene',async t=>{
 const {PrivateSceneHeading}=await ui();assert.equal(typeof PrivateSceneHeading,'function');
 for(const stage of ['intro','choice','say'])await t.test(stage,async()=>{
  const f=await fixture(stage);const admitted=await decodeWorldEntryView(f.entry,f.context);
  const html=renderToStaticMarkup(createElement(PrivateSceneHeading,{entry:admitted,emptyTitle:'Unavailable'}));
  const expected=stage==='say'?admitted.projection.nextScene.title:admitted.projection.scene.title;
  const other=stage==='say'?admitted.projection.scene.title:admitted.projection.nextScene.title;
  assert.ok(html.includes(expected));assert.ok(!html.includes(other));
 });
 await t.test('read lease ended clears private scene title',()=>{
  const html=renderToStaticMarkup(createElement(PrivateSceneHeading,{entry:null,emptyTitle:'Unavailable'}));
  assert.equal(html,'<h1>Unavailable</h1>');
 });
});
