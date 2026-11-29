import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {validatePerformancePolicyDefinition,decodePerformancePolicySnapshot,decodePerformancePolicyWrite,decodePerformancePolicyOriginal} from '../src/performance-policies.ts';
import {jsonFingerprint,performancePolicyCreateFingerprint,performancePolicyUpdateFingerprint,performancePolicyEntityTag} from '../src/fingerprint.ts';
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const principal='de_principal_00000000000000000000000001',policyId='de_policy_00000000000000000000000001';
const definition=()=>fixture('PerformancePolicyDefinitionV1');
async function snapshot(d=definition(),revision=1){const m={policyId,revision,contentHash:await jsonFingerprint(d),etag:'',publishedBy:principal,publishedAt:'2026-10-31T12:00:00.000000Z'};m.etag=await performancePolicyEntityTag(m);return {metadata:m,definition:d};}
async function created(){const s=await snapshot(),request={definition:s.definition};const proof={operationType:'performance_policy.create',targetId:'performance-policies',idempotencyKey:'dreamecho_test_key_01',requestFingerprint:await performancePolicyCreateFingerprint(request),request,publishedBy:principal};return {proof,value:{kind:'located',receipt:{operationId:'de_operation_00000000000000000000000001',...Object.fromEntries(Object.entries(proof).filter(([k])=>k!=='request'&&k!=='publishedBy')),previousMetadata:null,metadata:s.metadata},snapshot:s}};}

test('performance policy accepts both canonical catalogs and detaches every value',()=>{
  for(const name of ['PerformancePolicyDefinitionV1','PerformancePolicyDefinitionV1Minimal'])assert.deepEqual(validatePerformancePolicyDefinition(fixture(name)),fixture(name));
  const source=definition(),out=validatePerformancePolicyDefinition(source);out.models[0].label.en='changed';assert.notEqual(source.models[0].label.en,out.models[0].label.en);
});
test('performance policy rejects closed shape, type, reference, currency and mode corruption',async t=>{
  const cases=[d=>d.schemaVersion=1,d=>d.secret='forbidden',d=>delete d.models[0].enabled,d=>d.models[0].enabled=0,d=>d.models[0].providerCostUpperBound='1\n',d=>d.models[0].key+='\n',d=>d.models[0].label.en='　 ',d=>d.models[0].label.zh='\ud800',d=>d.models[0].maxOutputTokens=0.5,d=>d.models.push(d.models[0]),d=>d.routes[0].primaryModelKey='missing',d=>d.routes[0].backupModelKeys=[d.routes[0].primaryModelKey],d=>d.routes[0].knownFailureMaxAttempts=3,d=>d.routes[0].failureThreshold=false,d=>d.offers[0].routeKey=d.routes.find(r=>r.capability!==d.offers[0].capability).key,d=>d.offers[0].fixedDiamondUnits=0,d=>d.offers[0].quotaPolicyKeys=['missing'],d=>d.modes[0].defaultTextOfferKey=null,d=>d.modes[0].defaultTextOfferKey=d.modes[0].defaultTtsOfferKey,d=>d.modes[1]=d.modes[0],d=>d.quotaPolicies[0].dailyHardLimit=false,d=>d.quotaPolicies[0].scope='account_mode',d=>d.quotaPolicies[0].monthlyFreeLimit=1000000001,d=>d.subscriptions[0].grantedModeKeys=[],d=>d.subscriptions[0].price.billingInterval='year',d=>d.quotaCalendar.timezone='Asia/Tokyo'];
  for(const [i,change] of cases.entries())await t.test('mutation '+i,()=>{const d=definition();change(d);assert.throws(()=>validatePerformancePolicyDefinition(d));});
});
test('performance policy preserves zero, nullable limits and literal Unicode',()=>{
  const d=definition();d.models[0].providerModelKey=' 原文 é 🌌 <>&\u2028\\u2028 ';d.models[0].providerCostUpperBound='0';d.offers[0].fixedDiamondUnits='0';Object.assign(d.quotaPolicies[0],{dailyHardLimit:null,monthlyHardLimit:0,dailyFreeLimit:0,monthlyFreeLimit:null});assert.deepEqual(validatePerformancePolicyDefinition(d),d);
});
test('performance policy verifies current snapshot hash and exact strong tag',async()=>{
  const s=await snapshot();assert.deepEqual(await decodePerformancePolicySnapshot(s),s);
  for(const edit of [v=>v.definition.models[0].label.zh='改变',v=>v.metadata.etag='W/'+v.metadata.etag,v=>v.metadata.revision++,v=>v.metadata.publishedBy='caller',v=>v.metadata.publishedAt='2026-02-30T00:00:00Z',v=>v.metadata.extra=true]){const bad=structuredClone(s);edit(bad);await assert.rejects(()=>decodePerformancePolicySnapshot(bad));}
});
test('performance policy create proof binds original owner key request and revision',async()=>{
  const {proof,value}=await created();assert.deepEqual(await decodePerformancePolicyWrite(value,proof),value);
  for(const edit of [v=>v.receipt.idempotencyKey='different_original_key',v=>v.receipt.targetId=policyId,v=>v.receipt.previousMetadata=v.receipt.metadata,v=>v.snapshot.definition.models[0].enabled=false,v=>v.receipt.metadata.publishedBy='de_principal_00000000000000000000000002',v=>v.receipt.createdAt='unexpected']){const bad=structuredClone(value);edit(bad);await assert.rejects(()=>decodePerformancePolicyWrite(bad,proof));}
});
test('performance policy update binds exact predecessor without substituting current head',async()=>{
  const previous=await snapshot(),d=definition();d.models[0].label.zh='修改';const current=await snapshot(d,2),request={definition:d},proof={operationType:'performance_policy.update',targetId:policyId,idempotencyKey:'dreamecho_update_key_01',requestFingerprint:await performancePolicyUpdateFingerprint(policyId,previous.metadata.etag,request),request,ifMatch:previous.metadata.etag,publishedBy:principal};
  const value={kind:'located',receipt:{operationId:'de_operation_00000000000000000000000002',...Object.fromEntries(Object.entries(proof).filter(([k])=>!['request','ifMatch','publishedBy'].includes(k))),previousMetadata:previous.metadata,metadata:current.metadata},snapshot:current};assert.deepEqual(await decodePerformancePolicyWrite(value,proof),value);await assert.rejects(()=>decodePerformancePolicyWrite(value,{...proof,ifMatch:'"wrong-original-tag"'}));
});
test('performance policy original absence is one closed read result and never a write proof',async()=>{
  const {proof,value}=await created();const query=Object.fromEntries(Object.entries(proof).filter(([k])=>k!=='request'&&k!=='publishedBy'));assert.deepEqual(await decodePerformancePolicyOriginal({kind:'not_located'},query),{kind:'not_located'});await assert.rejects(()=>decodePerformancePolicyOriginal({kind:'not_located',resultIsNoncommitProof:true},query));assert.deepEqual(await decodePerformancePolicyOriginal(value,query),value);await assert.rejects(()=>decodePerformancePolicyOriginal(value,{...query,requestFingerprint:'sha256:'+'0'.repeat(64)}));
});
test('performance policy proof decoding freezes caller bytes before asynchronous hashing',async()=>{
  const source=await snapshot(),expected=structuredClone(source),pending=decodePerformancePolicySnapshot(source);source.metadata.publishedBy='mutated after admission';source.metadata.publishedAt='invalid';source.definition.models[0].label.en='mutated';assert.deepEqual(await pending,expected);
  const {value,proof}=await created(),original=structuredClone(value),writing=decodePerformancePolicyWrite(value,proof);value.receipt.operationId='mutated';value.receipt.idempotencyKey='mutated';proof.request.definition.models[0].label.en='mutated';proof.idempotencyKey='mutated';assert.deepEqual(await writing,original);
});
test('performance original recovery recomputes fingerprints without a retained request frame',async()=>{
  const {value}=await created(),zero='sha256:'+'0'.repeat(64);value.receipt.requestFingerprint=zero;
  const createQuery={operationType:'performance_policy.create',targetId:'performance-policies',idempotencyKey:value.receipt.idempotencyKey,requestFingerprint:zero};
  await assert.rejects(()=>decodePerformancePolicyOriginal(value,createQuery,principal));await assert.rejects(()=>decodePerformancePolicyWrite(value));
  const before=await snapshot(),after=await snapshot(definition(),2),key='dreamecho_update_key_02';
  const query={operationType:'performance_policy.update',targetId:policyId,idempotencyKey:key,requestFingerprint:await performancePolicyUpdateFingerprint(policyId,before.metadata.etag,{definition:after.definition})};
  const update={kind:'located',receipt:{operationId:'de_operation_00000000000000000000000003',...query,previousMetadata:before.metadata,metadata:after.metadata},snapshot:after};
  assert.deepEqual(await decodePerformancePolicyOriginal(update,query,principal),update);
  const invalid=structuredClone(update);invalid.receipt.requestFingerprint=zero;await assert.rejects(()=>decodePerformancePolicyOriginal(invalid,{...query,requestFingerprint:zero},principal));
});
