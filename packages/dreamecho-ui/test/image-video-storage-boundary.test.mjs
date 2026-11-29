import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {ImageVideoOriginalJournal} from '../src/image-video-original-journal.ts';
import {ImageVideoExecutionClient} from '../src/image-video-execution.ts';
import {jsonFingerprint} from '../src/fingerprint.ts';
const hash='sha256:'+'a'.repeat(64), id=k=>`de_${k}_${'1'.repeat(26)}`;
const context={apiBaseUrl:'https://example.test',role:'PLAYER',principalId:'player',ownerScopeHash:hash};
const descriptor={key:id('idempotency'),fingerprint:hash,source:{kind:'world_committed',world:{sourceRunId:id('run'),planId:id('plan'),deliveryHash:hash,dialogueCueId:id('cue'),speakerCharacterId:id('character')}}};
function storage(){const values=new Map();return {values,denyRead:false,denyWrite:false,denyRemove:false,denyReadAfterWrite:false,getItem(k){if(this.denyRead)throw Error('read denied');return values.get(k)??null},setItem(k,v){if(this.denyWrite)throw Error('write denied');values.set(k,v);if(this.denyReadAfterWrite)this.denyRead=true},removeItem(k){if(this.denyRemove)throw Error('remove denied');values.delete(k)}};}
function session(){const s=new SessionManager();s.switchSession({principalId:'player',sessionEpoch:1,accessToken:'synthetic'});return s;}
function network(reply,paths){return {baseUrl:context.apiBaseUrl,fetch:async(url,init)=>{paths.push([new URL(url).pathname,JSON.parse(init.body)]);return new Response(JSON.stringify(reply()),{headers:{'Content-Type':'application/json','Cache-Control':'no-store'}})}};}
const receipt={kind:'located',receipt:{schemaVersion:'2',operationId:id('perfop'),taskId:id('job'),idempotencyKey:descriptor.key,requestFingerprint:descriptor.fingerprint,admissionContentHash:hash,planHash:hash,source:descriptor.source,state:'committed',acceptedAt:'2026-01-01T00:00:00Z'}};
async function quoteFixture(){
 const file=n=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+n+'.json',import.meta.url),'utf8'));
 const write=file('PerformanceRetailQuoteWriteResultV1Paid'), request=file('ImageVideoPlayerFreshQuoteRequestV2'), task=file('CreatePerformanceRetailQuoteRequest-story_image-mode').task;
 const q=write.quote,t=q.terms,m=q.metadata,r=write.receipt;t.ownerScopeHash=hash;t.task=task;t.task.selection.modeKey=null;t.entitlement.requiredModeKeys=[];t.entitlement.supportingPeriods=[];t.entitlement.validUntil=null;t.entitlement.supportHash=await jsonFingerprint([]);
 const end=m.expiresAt;const circuitPolicy={key:'media',capability:'story_image',primaryModelKey:'model',backupModelKeys:[],knownFailureMaxAttempts:1,failureThreshold:1,failureWindowSeconds:60,cooldownSeconds:60,halfOpenLeaseSeconds:10,retryBackoffMs:0,operationDeadlineMs:1000};
 const pool={currency:'USD',minorExponent:2,upperBoundMinor:1,maxUnknownLiabilityMinor:1,normalCallLimit:1,extraCallLimit:0,explicitBackupConsent:false,noAdditionalUserCharge:true,readOnlyPollCallLimit:0,readOnlyPollUpperBoundMinor:0};
 const models=[{logicalModelKey:'model',providerIdentity:'synthetic',providerProfileKey:'profile',providerModelKey:'synthetic',deploymentId:id('deployment'),deploymentRevision:1,configurationHash:hash,physicalBindingHash:hash,upperBoundMinor:1,supplierCurrency:'USD',minorExponent:2,outputRightsEvidenceHash:hash,validUntil:end}];
 t.schemaVersion='2';t.procurement={kind:'capability_execution',schemaVersion:'2',ownerScopeHash:hash,inputHash:task.inputHash,capability:'story_image',requiredRole:'PLAYER',policyHash:hash,circuitPolicy,pool,models,knownFailureMaxAttempts:1,retryBackoffMs:0,deadlineAt:end,validUntil:end};
 t.price.priceVersion=await jsonFingerprint({kind:'dreamecho.commerce.performance.retail_price.v1',creditUnit:'dreamecho_credit',displayUnit:'diamond',creditUnitsPerDisplayUnit:'1',selection:task.selection,quantity:1,retailBaseUnits:t.price.retailBaseUnits});
 m.contentHash=await jsonFingerprint(t);m.etag='"dreamecho-performance-quote-'+(await jsonFingerprint({quoteId:m.quoteId,contentHash:m.contentHash,issuedAt:m.issuedAt,expiresAt:m.expiresAt})).slice(7)+'"';r.ownerScopeHash=hash;r.quoteContentHash=m.contentHash;r.requestFingerprint=await jsonFingerprint({kind:'dreamecho.commerce.performance_quote.create.v1',request:{ownerScopeHash:hash,catalogTag:t.catalogTag,preferenceTag:t.preferenceTag,entitlementRevision:t.entitlement.entitlementRevision,task}});
 const {kind,...terms}=t.procurement;const plan={...terms,quoteId:m.quoteId,quoteContentHash:m.contentHash,userChargeUnits:t.price.chargeUnits};return {request,reply:{schemaVersion:'2',quote:write,procurementPlan:plan,planHash:await jsonFingerprint(plan),expiresAt:end}};
}

test('read denial with an existing original blocks the client and restoration retains it',async()=>{
 const s=storage(),j=new ImageVideoOriginalJournal(s,context),paths=[];j.saveIfEmpty(descriptor);s.denyRead=true;
 assert.throws(()=>new ImageVideoExecutionClient(session(),network(()=>receipt,paths),'PLAYER',hash,j),/read denied/);
 assert.deepEqual(paths,[]);s.denyRead=false;
 const c=new ImageVideoExecutionClient(session(),network(()=>receipt,paths),'PLAYER',hash,j);
 assert.equal(c.pending,true);assert.deepEqual(await c.inspect(),receipt);assert.deepEqual(j.load(),descriptor);
 assert.deepEqual(paths.map(([path])=>path),['/api/dreamecho/v2/image-video/player/originals']);
});

test('write exception and post-write read denial prevent operation creation and preserve recovery',async()=>{
 const previous=Date.now;Date.now=()=>Date.parse('2026-10-31T12:00:10Z');
 try{const fixture=await quoteFixture();for(const mode of ['write','readback']){
  const s=storage(),j=new ImageVideoOriginalJournal(s,context),paths=[];
  const c=new ImageVideoExecutionClient(session(),network(()=>fixture.reply,paths),'PLAYER',hash,j);await c.quote(fixture.request);
  if(mode==='write')s.denyWrite=true;else s.denyReadAfterWrite=true;
  await assert.rejects(c.confirm(),/denied/);assert.equal(paths.filter(([p])=>p.endsWith('/operations')).length,0);
  s.denyRead=false;s.denyWrite=false;s.denyReadAfterWrite=false;
  const saved=j.load();if(mode==='write')assert.equal(saved,null);else{
   assert.ok(saved);await assert.rejects(c.quote(fixture.request),/original/i);assert.equal(c.pending,true);
   const recoveryPaths=[],restored=new ImageVideoExecutionClient(session(),network(()=>({kind:'not_located'}),recoveryPaths),'PLAYER',hash,j);
   assert.deepEqual(await restored.inspect(),{kind:'not_located'});assert.deepEqual(recoveryPaths[0][1],{schemaVersion:'2',idempotencyKey:saved.key,requestFingerprint:saved.fingerprint});assert.deepEqual(j.load(),saved);
  }
 }}finally{Date.now=previous;}
});

test('remove denial preserves the terminal pending original until storage recovers',async()=>{
 const s=storage(),j=new ImageVideoOriginalJournal(s,context),paths=[];j.saveIfEmpty(descriptor);
 const c=new ImageVideoExecutionClient(session(),network(()=>receipt,paths),'PLAYER',hash,j);await c.inspect();
 s.denyRemove=true;assert.throws(()=>c.closeOriginal(),/remove denied/);assert.equal(c.pending,true);assert.deepEqual(j.load(),descriptor);
 s.denyRemove=false;c.closeOriginal();assert.equal(c.pending,false);assert.equal(j.load(),null);
});

test('an already open client cannot quote while a newly present original is unreadable',async()=>{
 const s=storage(),j=new ImageVideoOriginalJournal(s,context),paths=[];
 const c=new ImageVideoExecutionClient(session(),network(()=>({kind:'not_located'}),paths),'PLAYER',hash,j);
 j.saveIfEmpty(descriptor);s.denyRead=true;await assert.rejects(c.quote({}),/read denied/);assert.deepEqual(paths,[]);
 s.denyRead=false;await assert.rejects(c.quote({}),/original/i);assert.equal(c.pending,true);assert.deepEqual(await c.inspect(),{kind:'not_located'});assert.deepEqual(j.load(),descriptor);
});

test('removal readback denial retains pending memory and prevents a new quote',async()=>{
 const s=storage(),j=new ImageVideoOriginalJournal(s,context),paths=[];j.saveIfEmpty(descriptor);
 const c=new ImageVideoExecutionClient(session(),network(()=>receipt,paths),'PLAYER',hash,j);await c.inspect();
 const remove=s.removeItem.bind(s);s.removeItem=k=>{remove(k);s.denyRead=true};
 assert.throws(()=>c.closeOriginal(),/read denied/);assert.equal(c.pending,true);
 s.denyRead=false;await assert.rejects(c.quote({}),/journal changed/i);assert.equal(c.pending,true);
 assert.equal(paths.filter(([path])=>path.endsWith('/operations')||path.endsWith('/quotes')).length,0);
});

test('late non-abortable original response is rejected after a real account switch',async()=>{
 const s=storage(),j=new ImageVideoOriginalJournal(s,context);j.saveIfEmpty(descriptor);
 const before=[...s.values.entries()];let deliver,started;const sent=new Promise(resolve=>{started=resolve});let reads=0;
 const manager=session();const c=new ImageVideoExecutionClient(manager,{baseUrl:context.apiBaseUrl,fetch:async()=>{
  started();await new Promise(resolve=>{deliver=resolve});
  const response=new Response(JSON.stringify(receipt),{headers:{'Content-Type':'application/json','Cache-Control':'no-store'}});
  const originalReader=response.body.getReader.bind(response.body);response.body.getReader=(...args)=>{reads++;return originalReader(...args)};
  return response;
 }},'PLAYER',hash,j);
 const inspection=c.inspect();await sent;manager.switchSession({principalId:'other',sessionEpoch:2,accessToken:'other-synthetic'});deliver();
 await assert.rejects(inspection);assert.equal(reads,0);assert.deepEqual([...s.values.entries()],before);assert.deepEqual(j.load(),descriptor);
 const otherJournal=new ImageVideoOriginalJournal(s,{...context,principalId:'other'});assert.equal(otherJournal.load(),null);
});
