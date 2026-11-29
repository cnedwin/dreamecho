import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync}from'node:fs';
import{generationAdoptionFingerprint,decodeGenerationAdoption,validateGenerationAdoptionRequest}from'../src/generation-adoption.ts';
import{FetchDreamEchoApi,ApiError}from'../src/api.ts';
import{SessionManager}from'../../dreamecho-client-core/src/index.ts';
import{jsonFingerprint,characterAssetEntityTag}from'../src/fingerprint.ts';
const corpus=JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/GenerationAdoptionGoldenCorpus.json',import.meta.url)));
test('generation adoption fingerprint binds every reviewed field without mutation',async()=>{
 for(const[name,request]of Object.entries(corpus.requests)){const before=structuredClone(request);assert.equal(await generationAdoptionFingerprint(request),corpus.fingerprints[name]);assert.deepEqual(request,before);}
 const wrong=structuredClone(corpus.requests.characterText);wrong.target.packageId='de_package_'+'0'.repeat(26);assert.throws(()=>validateGenerationAdoptionRequest(wrong));
});
test('generation adoption SDK binds reviewed result and session before any save request',async()=>{
 const reviewed=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/PerformanceAuthorResultBodyV1.json',import.meta.url))),request=structuredClone(corpus.requests.characterText),session=new SessionManager();session.switchSession({principalId:'de_principal_'+'0'.repeat(26),sessionEpoch:1,accessToken:'local-author-test'});let sends=0,original;
 const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:9',timeoutMs:1000,fetch:async(_url,options)=>{sends++;const body=JSON.parse(options.body);if(body.definition){const metadata={...body.target,revision:body.target.revision+1,contentHash:await jsonFingerprint({...body.definition,publicDescription:reviewed.payload.text})};metadata.etag=await characterAssetEntityTag({...metadata,status:'active'});original={kind:'located',receipt:{...corpus.receipt,idempotencyKey:options.headers['Idempotency-Key'],requestFingerprint:await generationAdoptionFingerprint(body),metadata}};}return new Response(JSON.stringify(original),{status:body.definition?201:200,headers:{'Content-Type':'application/json','Cache-Control':'no-store'}});}});
 const write=await api.adoptGeneratedContent(request,'r30_sdk_adoption_0001',reviewed);assert.equal(sends,1);assert.equal(write.receipt.metadata.revision,2);
 const query={ownerScopeHash:write.receipt.ownerScopeHash,idempotencyKey:write.receipt.idempotencyKey,requestFingerprint:write.receipt.requestFingerprint};assert.deepEqual(await api.readOriginalGeneratedContentAdoption(query),write);assert.equal(sends,2);
 const wrong=structuredClone(reviewed);wrong.payload.text='Changed reviewed body';await assert.rejects(()=>api.adoptGeneratedContent(request,'r30_sdk_adoption_0002',wrong));assert.equal(sends,2);
 const pending=api.adoptGeneratedContent(request,'r30_sdk_adoption_0003',reviewed);session.switchSession({principalId:'de_principal_'+'0'.repeat(26),sessionEpoch:2,accessToken:'replacement'});await assert.rejects(()=>pending);assert.equal(sends,2);
});
test('generation adoption original rejects wrong owner key metadata and body resurrection',async()=>{
 const receipt=corpus.receipt,query={ownerScopeHash:receipt.ownerScopeHash,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};
 assert.equal((await decodeGenerationAdoption({kind:'located',receipt},query)).kind,'located');
 for(const change of [r=>r.receipt.ownerScopeHash='sha256:'+'f'.repeat(64),r=>r.receipt.metadata.revision=1,r=>r.receipt.metadata.etag='"de-character-'+ 'z'.repeat(43)+'"',r=>r.receipt.definition={}]){
  const r=structuredClone({kind:'located',receipt});change(r);await assert.rejects(()=>decodeGenerationAdoption(r,query));
 }
 assert.deepEqual(await decodeGenerationAdoption({kind:'not_located',resultIsNoncommitProof:false},query),{kind:'not_located',resultIsNoncommitProof:false});
 await assert.rejects(()=>decodeGenerationAdoption({kind:'not_located',resultIsNoncommitProof:true},query));
});
test('generation adoption metadata original recomputes complete request fingerprint',async t=>{
 const receipt=corpus.receipt,query={ownerScopeHash:receipt.ownerScopeHash,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};
 for(const[name,change]of[['definition hash',r=>r.definitionHash='sha256:'+'f'.repeat(64)],['field',r=>r.field='tags'],['source result',r=>r.source.resultId='de_perfresult_'+'2'.repeat(26)]]){
  await t.test(name,async()=>{const r=structuredClone(receipt);change(r);await assert.rejects(()=>decodeGenerationAdoption({kind:'located',receipt:r},query),'mutated immutable metadata adopted under old fingerprint');});
 }
});
