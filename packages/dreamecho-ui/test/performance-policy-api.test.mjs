import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi,readStudioDevelopmentBootstrap} from '../src/api.ts';
import {jsonFingerprint,performancePolicyCreateFingerprint,performancePolicyEntityTag} from '../src/fingerprint.ts';
const principal='de_principal_00000000000000000000000001';
const definition=()=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/PerformancePolicyDefinitionV1Minimal.json',import.meta.url),'utf8'));
async function responseValue(){const request={definition:definition()},m={policyId:'de_policy_00000000000000000000000001',revision:1,contentHash:await jsonFingerprint(request.definition),etag:'',publishedBy:principal,publishedAt:'2026-10-31T12:00:00Z'};m.etag=await performancePolicyEntityTag(m);const query={operationType:'performance_policy.create',targetId:'performance-policies',idempotencyKey:'dreamecho_policy_key_01',requestFingerprint:await performancePolicyCreateFingerprint(request)};return {request,query,value:{kind:'located',receipt:{operationId:'de_operation_00000000000000000000000001',...query,previousMetadata:null,metadata:m},snapshot:{metadata:m,definition:request.definition}}};}
function connect(fetch,timeoutMs=1000){const session=new SessionManager();session.switchSession({principalId:principal,sessionEpoch:1,accessToken:'test_authority'});return {session,api:new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8080',fetch,timeoutMs})};}
test('performance API sends canonical exact original request and verifies ETag',async()=>{
  const {request,query,value}=await responseValue();let call;const {api}=connect(async(url,options)=>{call={url,options};return new Response(JSON.stringify(value),{status:201,headers:{'Content-Type':'application/json','ETag':value.receipt.metadata.etag}});});assert.deepEqual(await api.createPerformancePolicy(request,query.idempotencyKey),value);assert.equal(call.url,'http://127.0.0.1:8080/api/dreamecho/v1/performance-policies');assert.equal(call.options.headers['Idempotency-Key'],query.idempotencyKey);assert.equal(call.options.redirect,'error');assert.equal(call.options.credentials,'omit');assert.deepEqual(JSON.parse(call.options.body),request);
});
test('performance API rejects duplicate JSON keys and wrong current response tags',async()=>{
  const {value}=await responseValue();for(const [raw,etag] of [[JSON.stringify(value.snapshot).replace('"metadata":','"metadata":{},"metadata":'),value.snapshot.metadata.etag],[JSON.stringify(value.snapshot),'"wrong"']]){const {api}=connect(async()=>new Response(raw,{headers:{'Content-Type':'application/json','ETag':etag}}));await assert.rejects(()=>api.getCurrentPerformancePolicy(),e=>e.kind==='invalid_response');}
});
test('performance API bounds streamed bytes including error responses and cancels excess',async()=>{
  for(const status of [200,503]){let cancelled=false,count=0;const stream=new ReadableStream({pull(c){count++;c.enqueue(new Uint8Array(600000).fill(32));},cancel(){cancelled=true;}});const {api}=connect(async()=>new Response(stream,{status,headers:{'Content-Type':status===200?'application/json':'application/problem+json'}}));await assert.rejects(()=>api.getCurrentPerformancePolicy());assert.equal(cancelled,true);assert.ok(count<8);}
});
test('performance API aborts pending response reads and stale session decode',async()=>{
  let cancelled=false;const stream=new ReadableStream({cancel(){cancelled=true;}}),{api}=connect(async()=>new Response(stream,{headers:{'Content-Type':'application/json'}}),20);await assert.rejects(()=>api.getCurrentPerformancePolicy());assert.equal(cancelled,true);
  const {value}=await responseValue();let finish;const pair=connect(()=>new Promise(resolve=>finish=resolve));const pending=pair.api.getCurrentPerformancePolicy();pair.session.switchSession({principalId:'de_principal_00000000000000000000000002',sessionEpoch:1,accessToken:'next'});finish(new Response(JSON.stringify(value.snapshot),{headers:{'Content-Type':'application/json','ETag':value.snapshot.metadata.etag}}));await assert.rejects(()=>pending);
});
test('performance API exposes current404 without inventing a policy and original read remains exact',async()=>{
  const {query}=await responseValue(),{api}=connect(async()=>new Response('{"errorCode":"DREAMECHO_RESOURCE_NOT_FOUND"}',{status:404,headers:{'Content-Type':'application/problem+json'}}));await assert.rejects(()=>api.getCurrentPerformancePolicy(),e=>e.kind==='rejected'&&e.status===404);
  let call;const other=connect(async(url,options)=>{call={url,options};return new Response('{"kind":"not_located"}',{headers:{'Content-Type':'application/json'}});});assert.deepEqual(await other.api.readOriginalPerformancePolicyOperation(query),{kind:'not_located'});assert.equal(call.options.headers['Idempotency-Key'],undefined);assert.equal(call.url.endsWith('/performance-policy-original-read-queries'),true);assert.deepEqual(JSON.parse(call.options.body),query);
});
test('operations bootstrap is closed and does not accept credentials from another kind',()=>{
  const base={kind:'operations',principalId:principal,sessionEpoch:1,accessToken:'de_local_'+'x'.repeat(40)};assert.deepEqual(readStudioDevelopmentBootstrap(base),base);for(const delta of [{kind:'admin'},{roles:['OPERATOR']},{contentHash:'sha256:'+'0'.repeat(64)}])assert.equal(readStudioDevelopmentBootstrap({...base,...delta}),null);
});
test('performance original read binds its owner while current policy may have another publisher',async()=>{
  const {query,value}=await responseValue();value.receipt.metadata.publishedBy='de_principal_00000000000000000000000002';value.snapshot.metadata.publishedBy=value.receipt.metadata.publishedBy;
  const one=connect(async()=>new Response(JSON.stringify(value),{headers:{'Content-Type':'application/json'}}));await assert.rejects(()=>one.api.readOriginalPerformancePolicyOperation(query),e=>e.kind==='invalid_response');
  const current=connect(async()=>new Response(JSON.stringify(value.snapshot),{headers:{'Content-Type':'application/json','ETag':value.snapshot.metadata.etag}}));assert.deepEqual(await current.api.getCurrentPerformancePolicy(),value.snapshot);
});
test('operations bootstrap requires four exact own fields on a plain object',()=>{
  const base={kind:'operations',principalId:principal,sessionEpoch:1,accessToken:'de_local_'+'x'.repeat(40)};
  const inherited=Object.assign(Object.create({kind:'operations'}),{principalId:base.principalId,sessionEpoch:1,accessToken:base.accessToken,extra:'unknown'});assert.equal(readStudioDevelopmentBootstrap(inherited),null);
});
test('performance API rejects excess without waiting for an uncooperative cancellation promise',async()=>{
  for(const declared of [false,true]){
    let cancelled=false;const stream=new ReadableStream({start(c){if(!declared)c.enqueue(new Uint8Array(1048577));},cancel(){cancelled=true;return new Promise(()=>{});}});
    const {api}=connect(async()=>new Response(stream,{headers:{'Content-Type':'application/json',...(declared?{'Content-Length':'1048577'}:{})}}),20);
    const outcome=await Promise.race([api.getCurrentPerformancePolicy().then(()=> 'accepted',()=> 'rejected'),new Promise(resolve=>setTimeout(()=>resolve('still_pending'),100))]);assert.equal(outcome,'rejected');assert.equal(cancelled,true);
  }
});
