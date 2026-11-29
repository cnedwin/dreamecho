import test from 'node:test';
import assert from 'node:assert/strict';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {reserveMediaWorkingBytes} from '../../../packages/dreamecho-client-core/src/media.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {AuthoringAssetV2Client} from '../src/authoring-asset-v2.ts';

const z='0'.repeat(26),h='sha256:'+'a'.repeat(64),base='http://127.0.0.1:8081',prefix='/api/dreamecho/v1/authoring-assets/v2/';
const session=()=>{const s=new SessionManager();s.switchSession({principalId:'de_principal_'+z,sessionEpoch:1,accessToken:'synthetic-author'});return s;};
const json=v=>new Response(JSON.stringify(v),{status:200,headers:{'Content-Type':'application/json','Cache-Control':'no-store','X-DreamEcho-Request-Id':'de_request_'+z}});
const metadata={title:'Actual local fixture',tags:['portrait'],sourceDeclarationUrl:'https://example.invalid/never-fetch-this',rights:{basis:'original_work',issuer:'Synthetic author',evidence:'Synthetic work statement',validUntil:'2030-01-01T00:00:00.000Z'}};

test('lost upload acknowledgement is recovered read-only without fetching its declaration URL',async()=>{
 const calls=[],s=session();let receipt;
 const c=new AuthoringAssetV2Client(s,{baseUrl:base,fetch:async(url,init)=>{calls.push({url:String(url),init});assert.ok(String(url).startsWith(base+prefix));if(String(url).endsWith('/uploads')){assert.ok(init.body instanceof FormData);const request=JSON.parse(init.body.get('metadata'));assert.ok(init.body.get('media') instanceof File);receipt={schemaVersion:'2',commandId:request.commandId,idempotencyKey:init.headers['Idempotency-Key'],requestFingerprint:await jsonFingerprint({kind:'dreamecho.asset.authoring.upload.v2',request}),asset:{schemaVersion:'2',kind:'author_upload',assetId:request.assetId,assetVersion:1,originId:'de_assetorigin_'+z,originHash:h,contentHash:request.contentHash,contentType:request.contentType,totalBytes:request.totalBytes,licenseVersion:h,reviewState:'unreviewed',metadata:{...request.metadata,rights:{...request.metadata.rights,validUntil:'2030-01-01T00:00:00Z'}},createdAt:'2026-11-03T00:00:00Z'},createdAt:'2026-11-03T00:00:00Z'};throw Error('Synthetic lost COMMIT acknowledgement');}assert.equal(String(url),base+prefix+'uploads/original');return json(receipt);}});
 try{const f=new File([new Uint8Array([137,80,78,71])],'local.png',{type:'image/png'}),original=await c.prepare(f,metadata);await assert.rejects(c.upload(original,f));const r=await c.inspect(original);assert.equal(r.asset.assetId,original.request.assetId);assert.equal(calls.length,2);assert.equal(calls[1].init.method,'POST');assert.equal(JSON.parse(calls[1].init.body).requestFingerprint,original.requestFingerprint);assert.ok(!calls.some(x=>x.url===metadata.sourceDeclarationUrl));}finally{c.dispose();s.switchSession(null);}
});

test('mutation recovery uses the exact natural key and fingerprint and never writes again',async()=>{
 const calls=[],s=session(),request={bindingId:'de_assetbinding_'+z,grantId:'de_playtestgrant_'+z,expiresAt:'2030-01-01T00:00:00.000Z'},originalKey=request.bindingId+':'+request.grantId;
 const c=new AuthoringAssetV2Client(s,{baseUrl:base,fetch:async(url,init)=>{calls.push(String(url));assert.equal(String(url),base+prefix+'mutations/original');const q=JSON.parse(init.body);assert.deepEqual(q,{mutationKind:'share',originalKey,requestFingerprint:await jsonFingerprint({kind:'dreamecho.asset.authoring.mutation.v2',mutationKind:'share',originalKey,request})});return json({kind:'located',...q,createdAt:'2026-11-03T00:00:00Z',receipt:{kind:'recorded'}});}});
 try{assert.equal(await c.inspectMutation('share',originalKey,request),true);assert.equal(calls.length,1);}finally{c.dispose();}
});

test('account switch rejects a delayed private catalog and aborts its original request',async()=>{
 let release,signal;const s=session(),c=new AuthoringAssetV2Client(s,{baseUrl:base,fetch:async(_url,init)=>{signal=init.signal;return await new Promise(resolve=>{release=resolve;});}});
 const pending=c.list({search:'',limit:16});s.switchSession({principalId:'de_principal_'+'1'.repeat(26),sessionEpoch:1,accessToken:'different-author'});release(json({schemaVersion:'2',items:[]}));await assert.rejects(pending);assert.equal(signal.aborted,true);c.dispose();
});

test('upload preparation uses the existing shared session media working-byte budget',async()=>{
 const s=session(),release=reserveMediaWorkingBytes(s,67108864),c=new AuthoringAssetV2Client(s,{baseUrl:base,fetch:async()=>{throw Error('No network allowed while computing a local hash');}});
 try{await assert.rejects(c.prepare(new File([new Uint8Array([1])],'local.png',{type:'image/png'}),metadata));}finally{release();c.dispose();}
});
