import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync}from 'node:fs';
import {registerHooks}from 'node:module';
import {fileURLToPath}from 'node:url';
import * as ts from 'typescript';
import {createElement}from 'react';
import {renderToStaticMarkup}from 'react-dom/server';
import {authoredChoicePlan}from './private-authored-choice-fixtures.mjs';
import {decodeWorldEntryView,validatePrivatePlanJoin}from '../src/private-playtest.ts';
import {canonicalJson,jsonFingerprint,privatePlaytestGrantEntityTag,privatePlaytestWorldCreateFingerprint}from '../src/fingerprint.ts';
import {PlayerRuntime}from '../../../apps/dreamecho-player-web/src/runtime.ts';
import {previewDreamEchoWorldImport}from '../../../apps/dreamecho-studio/src/world-import-preview.ts';
import {validateDraftDefinition}from '../src/content-drafts.ts';
import {webCapabilities}from '../src/preview.ts';
import {newSnapshotDefinition}from '../../../apps/dreamecho-studio/src/authoring.ts';
import * as choices from '../../../apps/dreamecho-studio/src/world-choices.ts';
const shared=await import('../src/public-choice-consequence.ts').catch(()=>({}));
const editor=await import('../../../apps/dreamecho-studio/src/world-public-consequence.ts').catch(()=>({}));
const freeze=x=>{if(x&&typeof x==='object'){Object.values(x).forEach(freeze);Object.freeze(x);}return x;};
const policy='dreamecho.private_playtest.public_projection.v3';
function declaration(scene,character){return{schemaVersion:'1',decisionPointId:scene.authoredChoices[0].decisionPointId,characterId:character,metric:'trust',initialValue:50,minimum:0,maximum:100,optionEffects:scene.authoredChoices[0].options.map((o,i)=>({optionId:o.optionId,delta:i?-10:5}))};}
async function reseal(f){const e=f.entry,v=e.binding.origin.version;v.compilerPolicy=policy;v.projectionHash=await jsonFingerprint(e.projection);v.castHash=await jsonFingerprint(e.projection.characters);v.capabilityHash=await jsonFingerprint(e.projection.compatibilityRequirements);v.contentVersion=await jsonFingerprint({kind:'dreamecho.private_playtest.content_version.v1',contentOwner:e.binding.origin.contentOwner,worldVersionId:v.worldVersionId,contentRevision:v.contentRevision,compilerPolicy:v.compilerPolicy,projectionHash:v.projectionHash,castHash:v.castHash,capabilityHash:v.capabilityHash});e.binding.contentVersion=v.contentVersion;e.binding.ingress.contentHash=v.projectionHash;e.ingressSource.contentHash=v.projectionHash;e.binding.bindingHash=await jsonFingerprint({kind:'dreamecho.private_playtest.entry_binding.v1',scope:e.binding.scope,principalId:e.binding.principalId,origin:e.binding.origin,contentVersion:e.binding.contentVersion,ingress:e.binding.ingress});e.sourceManifest.sources=[structuredClone(e.ingressSource)];e.sourceManifest.manifestHash=await jsonFingerprint({sources:e.sourceManifest.sources,governanceRevision:e.sourceManifest.governanceRevision});e.lease.entryBindingHash=e.binding.bindingHash;e.lease.sourceManifestHash=e.sourceManifest.manifestHash;f.grant.version=structuredClone(v);f.context.grant=f.grant;Object.assign(f.plan,{contentVersion:v.contentVersion,sourceManifest:e.sourceManifest,governanceRevision:e.sourceManifest.governanceRevision});return f;}
async function fixture(){const f=await authoredChoicePlan(),e=f.entry;e.projection.schemaVersion='3';e.projection.compilerPolicy=policy;e.projection.scene.authoredChoiceConsequences=[declaration(e.projection.scene,e.projection.characters[0].characterId)];e.publicChoiceState={decisionPointId:e.projection.scene.authoredChoices[0].decisionPointId,characterId:e.projection.characters[0].characterId,metric:'trust',value:50,metricRevision:0,resolved:false};return reseal(f);}
function draft(){const d=newSnapshotDefinition();return choices.addWorldAuthoredChoice(d,d.scenes[0].sceneId,'en-US');}
async function ui(){const hook=registerHooks({load(url,ctx,next){if(url.endsWith('.css'))return{format:'module',source:'',shortCircuit:true};if(url.endsWith('.tsx'))return{format:'module',source:ts.transpileModule(readFileSync(fileURLToPath(url),'utf8'),{compilerOptions:{module:ts.ModuleKind.ESNext,target:ts.ScriptTarget.ES2022,jsx:ts.JsxEmit.ReactJSX}}).outputText,shortCircuit:true};return next(url,ctx);}});try{return{...await import('../../../apps/dreamecho-studio/src/world-public-consequence-panel.tsx').catch(()=>({})),...await import('../../../apps/dreamecho-player-web/src/public-choice-state-panel.tsx').catch(()=>({})),...await import('../../../apps/dreamecho-studio/src/i18n.tsx')};}finally{hook.deregister();}}
test('PublicConsequence shared validator preserves exact declarations and rejects foreign missing reordered or private rules',()=>{
 assert.equal(typeof shared.validatePublicChoiceConsequences,'function');const d=draft(),s=d.scenes[0],c=declaration(s,s.characterIds[0]),before=structuredClone(c);assert.deepEqual(shared.validatePublicChoiceConsequences([c],s.authoredChoices,s.characterIds),[c]);assert.deepEqual(c,before);
 for(const mutate of[c=>c.optionEffects.reverse(),c=>c.optionEffects[1].optionId=c.optionEffects[0].optionId,c=>c.characterId='de_character_'+'9'.repeat(26),c=>c.metric='affinity',c=>c.optionEffects[0].delta=11,c=>c.optionEffects[0].delta='5',c=>c.expression='x+1']){const x=structuredClone(c);mutate(x);assert.throws(()=>shared.validatePublicChoiceConsequences([x],s.authoredChoices,s.characterIds));}
});
test('PublicConsequence V3 entry requires the actual bound public meter and never accepts it in an old V2 body',async()=>{
 const f=await fixture();const decoded=await decodeWorldEntryView(f.entry,f.context);assert.equal(decoded.publicChoiceState.value,50);
 for(const mutate of[e=>delete e.publicChoiceState,e=>e.publicChoiceState.characterId=e.projection.characters[1].characterId,e=>e.publicChoiceState.metric='affinity',e=>e.publicChoiceState.value=101,e=>e.publicChoiceState.metricRevision=1,e=>e.publicChoiceState.extra='hidden']){const e=structuredClone(f.entry);mutate(e);await assert.rejects(decodeWorldEntryView(e,f.context));}
 const old=await authoredChoicePlan();old.entry.publicChoiceState=f.entry.publicChoiceState;await assert.rejects(decodeWorldEntryView(old.entry,old.context));
 f.entry.publicChoiceState.value=55;f.entry.publicChoiceState.metricRevision=1;f.entry.publicChoiceState.resolved=true;assert.equal((await decodeWorldEntryView(f.entry,f.context)).publicChoiceState.value,55);
});
test('PublicConsequence V3 keeps the exact existing choice and consumed-plan strict join',async()=>{
 const f=await fixture();await validatePrivatePlanJoin(f.entry,f.plan,f.admission,f.context.now,f.grant);f.plan.decisionPoints=[];f.plan.orderedCues=f.plan.orderedCues.filter(c=>c.type!=='interaction');f.entry.publicChoiceState={...f.entry.publicChoiceState,value:55,metricRevision:1,resolved:true};await validatePrivatePlanJoin(f.entry,f.plan,f.admission,f.context.now,f.grant);
 const wrong=structuredClone(f.plan);wrong.worldRevision--;await assert.rejects(validatePrivatePlanJoin(f.entry,wrong,f.admission,f.context.now,f.grant));
});
test('PublicConsequence editor enables one public target and bounded deltas without changing unrelated source or old option shapes',()=>{
 assert.equal(typeof editor.enableWorldPublicConsequence,'function');const d=freeze(draft()),before=structuredClone(d),s=d.scenes[0];let n=editor.enableWorldPublicConsequence(d,s.sceneId,s.characterIds[0]);n=editor.setWorldPublicConsequenceDelta(n,s.sceneId,s.authoredChoices[0].options[0].optionId,5);assert.equal(n.scenes[0].authoredChoiceConsequences[0].optionEffects[0].delta,5);assert.equal(n.characters,d.characters);assert.equal(n.scenes[0].authoredChoices,d.scenes[0].authoredChoices);assert.deepEqual(d,before);validateDraftDefinition(n);
 for(const delta of[-11,11,0.5,'5',NaN])assert.throws(()=>editor.setWorldPublicConsequenceDelta(n,s.sceneId,s.authoredChoices[0].options[0].optionId,delta));
 const more=choices.addWorldAuthoredChoiceOption(n,s.sceneId,'en-US');assert.equal(more.scenes[0].authoredChoiceConsequences[0].optionEffects.length,3);assert.equal(more.scenes[0].authoredChoiceConsequences[0].optionEffects[2].delta,0);validateDraftDefinition(more);
 const fewer=choices.removeWorldAuthoredChoiceOption(more,s.sceneId,s.authoredChoices[0].options[1].optionId);validateDraftDefinition(fewer);assert.equal(fewer.scenes[0].authoredChoiceConsequences[0].optionEffects[0].delta,5);
 assert.ok(!Object.hasOwn(choices.removeWorldAuthoredChoice(n,s.sceneId).scenes[0],'authoredChoiceConsequences'));
});
test('PublicConsequence player shows one source-derived public result bilingually and clears it at the existing lease boundary',async()=>{
 const {PublicChoiceStatePanel}=await ui();assert.equal(typeof PublicChoiceStatePanel,'function');const f=await fixture();f.entry.publicChoiceState={...f.entry.publicChoiceState,value:55,metricRevision:1,resolved:true};
 for(const locale of['zh-CN','en-US']){const html=renderToStaticMarkup(createElement(PublicChoiceStatePanel,{entry:f.entry,locale,now:f.context.now}));assert.match(html,/50/);assert.match(html,/55/);assert.match(html,/\+5/);assert.ok(html.includes(locale==='zh-CN'?'故事信任':'Story trust'));assert.ok(!html.includes('privateThought'));assert.ok(html.includes('meter'));}
 assert.equal(renderToStaticMarkup(createElement(PublicChoiceStatePanel,{entry:f.entry,locale:'en-US',now:Date.parse(f.entry.lease.expiresAt)})),'');
});
test('PublicConsequence desktop controls are bilingual finite native selections and render without changing the draft',async()=>{
 const {WorldPublicConsequencePanel,StudioI18nProvider}=await ui();assert.equal(typeof WorldPublicConsequencePanel,'function');const d=draft(),s=d.scenes[0],enabled=freeze(editor.enableWorldPublicConsequence(d,s.sceneId,s.characterIds[0])),before=canonicalJson(enabled);let changes=0;
 for(const locale of['en-US','zh-CN']){const html=renderToStaticMarkup(createElement(StudioI18nProvider,{initialLocale:locale},createElement(WorldPublicConsequencePanel,{definition:enabled,disabled:false,onChange:()=>changes++})));assert.ok(html.includes(locale==='en-US'?'Public choice consequence':'公开选择后果'));assert.ok(html.includes('value="-10"'));assert.ok(html.includes('value="10"'));assert.ok(html.includes('value="0"'));assert.ok(html.includes('select'));}
 assert.equal(changes,0);assert.equal(canonicalJson(enabled),before);
});
test('PublicConsequence Web explicitly advertises all supported policies without changing old Runtime intent shapes',()=>{assert.ok(webCapabilities().supportedPrivatePlaytestPolicies.includes(policy));});

test('PublicConsequence world JSON import maps every valid declaration leaf and rejects an out of bounds delta visibly',async()=>{
 const base=draft(),s=base.scenes[0],enabled=editor.setWorldPublicConsequenceDelta(editor.enableWorldPublicConsequence(base,s.sceneId,s.characterIds[0]),s.sceneId,s.authoredChoices[0].options[0].optionId,5);
 const result=await previewDreamEchoWorldImport(JSON.stringify(enabled));assert.equal(result.canAdopt,true);assert.deepEqual(result.candidate,enabled);assert.ok(result.findings.some(f=>f.pointer==='/scenes/0/authoredChoiceConsequences/0/optionEffects/0/delta'&&f.disposition==='mapped'&&f.raw==='5'));
 const invalid=structuredClone(enabled);invalid.scenes[0].authoredChoiceConsequences[0].optionEffects[0].delta=11;const rejected=await previewDreamEchoWorldImport(JSON.stringify(invalid));assert.equal(rejected.canAdopt,false);assert.equal(rejected.candidate,null);assert.ok(rejected.findings.some(f=>f.pointer.endsWith('/optionEffects/0/delta')&&f.raw==='11'));
});
test('PublicConsequence Runtime captures exact V3 quote and turn acknowledgements and preserves an unknown original without repurchase',async()=>{
 const f=await fixture(),e=f.entry,clock=Date.now();f.context.now=clock;f.grant.createdAt=new Date(clock-1000).toISOString();f.grant.expiresAt=new Date(clock+599000).toISOString();e.lease.issuedAt=new Date(clock-1000).toISOString();e.lease.expiresAt=new Date(clock+14000).toISOString();const descriptor={kind:'available',grant:f.grant,grantRevision:1,etag:await privatePlaytestGrantEntityTag(f.grant,1),compatibilityRequirements:e.projection.compatibilityRequirements};let quoteBody,turnBody,quotes=0,writes=0;
 const located=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/PrivatePlaytestWorldLocated.json',import.meta.url),'utf8'));located.entryView=e;located.receipt.entryBinding=structuredClone(e.binding);located.receipt.targetId=f.grant.grantId;located.receipt.instance.instanceId=e.binding.scope.instanceId;located.receipt.instance.rootBranchId=e.binding.scope.branchId;located.receipt.instance.contentVersion=e.binding.contentVersion;
 const runtime=new PlayerRuntime({baseUrl:'http://localhost:5199',fetch:async(input,options)=>{const path=new URL(String(input)).pathname,body=options?.body?JSON.parse(options.body):undefined;
  if(path.endsWith('/private-playtests/'+f.grant.grantId))return Response.json(descriptor);
  if(path.endsWith('/world-instances')){located.receipt.idempotencyKey=options.headers['Idempotency-Key'];located.receipt.requestFingerprint=await privatePlaytestWorldCreateFingerprint(f.grant.grantId,body);return Response.json(located,{status:201});}
  if(path.endsWith('/action-quotes')){quotes++;quoteBody=body;return Response.json({quoteId:'public-rule-quote',principalId:e.binding.principalId,actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()});}
  if(path.endsWith('/turns')){writes++;turnBody=body;throw Error('No acknowledgement observed');}
  throw Error('Unexpected request '+path);
 }},{now:()=>f.context.now,privatePlaytestEnabled:()=>true});
 runtime.connect({principalId:e.binding.principalId,sessionEpoch:e.lease.sessionEpoch,accessToken:'fixture',contentHash:'sha256:'+'a'.repeat(64)});await runtime.selectPrivatePlaytest(f.grant.grantId);await runtime.enterWorld();assert.ok(runtime.state.world,JSON.stringify(runtime.state.privatePlaytest));const c=e.projection.scene.authoredChoices[0];await runtime.quoteIntent({type:'choose',decisionPointId:c.decisionPointId,optionId:c.options[0].optionId});assert.equal(quoteBody.action.privatePlaytestCompilerPolicy,policy);await runtime.confirmQuote();assert.equal(turnBody.privatePlaytestCompilerPolicy,policy);assert.equal(runtime.state.operation.state,'unknown');const original=structuredClone(runtime.state.operation.pendingIdentity);await runtime.confirmQuote();assert.equal(writes,1);assert.equal(quotes,1);assert.deepEqual(runtime.state.operation.pendingIdentity,original);runtime.disconnect();
});
