import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {validateDraftDefinition} from '../src/content-drafts.ts';
import {canonicalJson,jsonFingerprint,privatePlaytestGrantEntityTag} from '../src/fingerprint.ts';
import {makePreview,webCapabilities} from '../src/preview.ts';
import * as wire from '../src/private-playtest.ts';
import {authoredChoiceEntry,authoredChoicePlan}from './private-authored-choice-fixtures.mjs';
const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
const corpus=()=>JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/PrivateAuthoredChoiceGoldenCorpus.json',import.meta.url),'utf8'));
const v1='dreamecho.private_playtest.public_projection.v1',v2='dreamecho.private_playtest.public_projection.v2',clock=Date.parse('2026-10-31T00:00:01Z');
test('PrivateChoice draft reader preserves exact authored labels and omitted versus explicit empty fields',async()=>{
 const d=corpus().authorCreateRequest.definition,before=canonicalJson(d);assert.deepEqual(validateDraftDefinition(d),d);assert.equal(canonicalJson(d),before);assert.equal(await jsonFingerprint(d),corpus().sourceContentHash);
 for(const explicit of[false,true]){const old=structuredClone(d);if(explicit)old.scenes[0].authoredChoices=[];else delete old.scenes[0].authoredChoices;const text=canonicalJson(old),result=validateDraftDefinition(old);assert.equal(Object.hasOwn(result.scenes[0],'authoredChoices'),explicit);assert.equal(canonicalJson(result),text);}
 const more=structuredClone(d);more.scenes.push({...structuredClone(more.scenes[0]),sceneId:'de_scene_'+'9'.repeat(26),authoredChoices:[]});assert.deepEqual(validateDraftDefinition(more),more,'saving topology remains separate from private playtest admission');
});
test('PrivateChoice draft reader rejects lifecycle intent blank Unicode and duplicate identities without dropping fields',()=>{
 const d=corpus().authorCreateRequest.definition;
 for(const mutate of[v=>v.scenes[0].authoredChoices[0].state='available',v=>v.scenes[0].authoredChoices[0].options[0].intent={type:'choose'},v=>v.scenes[0].authoredChoices[0].options[0].label=' \n',v=>v.scenes[0].authoredChoices[0].options[0].label='\ud800',v=>v.scenes[0].authoredChoices[0].options[0].label='x'.repeat(513),v=>v.scenes[0].authoredChoices[0].options.pop(),v=>v.scenes[0].authoredChoices[0].options[1].optionId=v.scenes[0].authoredChoices[0].options[0].optionId,v=>v.scenes.push({...structuredClone(v.scenes[0]),sceneId:'de_scene_'+'9'.repeat(26)}),v=>v.scenes[0].decisionPoints.push({state:'available'})]){const bad=structuredClone(d);mutate(bad);const before=structuredClone(bad);assert.throws(()=>validateDraftDefinition(bad));assert.deepEqual(bad,before);}
});
test('PrivateChoice capabilities explicitly advertise all supported policies and reject empty duplicate unknown or wrong-kind policy claims',()=>{
 const caps=webCapabilities(),body={locale:caps.locale,clientCapabilities:caps},path='/private-playtests/de_playtestgrant_'+'1'.repeat(26)+'/world-instances';assert.deepEqual(caps.supportedPrivatePlaytestPolicies,[v1,v2,'dreamecho.private_playtest.public_projection.v3','dreamecho.private_playtest.public_projection.v4','dreamecho.private_playtest.public_projection.v5']);assert.doesNotThrow(()=>wire.validatePrivateRequest(path,body,'choice_original_key_01'));
 const legacy=structuredClone(body);delete legacy.clientCapabilities.supportedPrivatePlaytestPolicies;assert.doesNotThrow(()=>wire.validatePrivateRequest(path,legacy,'choice_original_key_01'));
 for(const policies of[[],[v1,v1],['unknown'],v2,null]){const bad=structuredClone(body);bad.clientCapabilities.supportedPrivatePlaytestPolicies=policies;assert.throws(()=>wire.validatePrivateRequest(path,bad,'choice_original_key_01'));}
});
test('PrivateChoice V2 entry and descriptor require exact policy projection template hashes and preserve author option order',async()=>{
 const{entry,grant,context}=await authoredChoiceEntry();assert.deepEqual(await wire.decodeWorldEntryView(entry,context),entry);const descriptor={kind:'available',grant,grantRevision:1,etag:await privatePlaytestGrantEntityTag(grant,1),compatibilityRequirements:entry.projection.compatibilityRequirements};assert.deepEqual(await wire.decodePrivateDescriptor(descriptor,grant.grantId),descriptor);
 for(const mutate of[e=>e.projection.scene.authoredChoices[0].options.reverse(),e=>e.projection.compilerPolicy=v1,e=>e.projection.scene.authoredChoices[0].options[0].label='changed',e=>e.projection.scene.authoredChoices[0].state='available',e=>e.binding.origin.version.compilerPolicy=v1]){const bad=structuredClone(entry);mutate(bad);await assert.rejects(()=>wire.decodeWorldEntryView(bad,context));}
});
test('PrivateChoice runtime join binds exact labels order current revision fixed grant deadline and one interaction cue',async()=>{
 const{entry,grant,plan,admission}=await authoredChoicePlan();await wire.validatePrivatePlanJoin(entry,plan,admission,clock,grant);await assert.rejects(()=>wire.validatePrivatePlanJoin(entry,plan,admission,clock));
 for(const mutate of[p=>p.decisionPoints[0].options.reverse(),p=>p.decisionPoints[0].options[0].label='unapproved',p=>p.decisionPoints[0].options[0].intent.optionId=p.decisionPoints[0].options[1].optionId,p=>p.decisionPoints[0].state='consumed',p=>p.decisionPoints[0].expectedWorldRevision++,p=>p.decisionPoints[0].validUntil=entry.lease.expiresAt,p=>p.decisionPoints[0].validUntil=grant.expiresAt.replace('Z','.000000001Z'),p=>p.orderedCues.pop(),p=>p.orderedCues[1].allowedIntentTypes=['say'],p=>p.orderedCues[1].interactionId='de_decisionpoint_'+'9'.repeat(26),p=>p.decisionPoints.push(structuredClone(p.decisionPoints[0]))]){const bad=structuredClone(plan);mutate(bad);await assert.rejects(()=>wire.validatePrivatePlanJoin(entry,bad,admission,clock,grant));}
 const sameInstant=structuredClone(plan);sameInstant.decisionPoints[0].validUntil=grant.expiresAt.replace(/(?:\.\d+)?Z$/,'.000000000Z');await wire.validatePrivatePlanJoin(entry,sameInstant,admission,clock,grant);
 const consumed=structuredClone(plan);consumed.decisionPoints=[];consumed.orderedCues.pop();await wire.validatePrivatePlanJoin(entry,consumed,admission,clock,grant);await assert.rejects(()=>wire.validatePrivatePlanJoin(entry,consumed,admission,clock));
 const wrong=structuredClone(grant);wrong.grantId='de_playtestgrant_'+'9'.repeat(26);await assert.rejects(()=>wire.validatePrivatePlanJoin(entry,plan,admission,clock,wrong));
});
