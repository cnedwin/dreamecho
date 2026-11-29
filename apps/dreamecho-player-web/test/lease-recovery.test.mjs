import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {Session as InspectorSession} from 'node:inspector';
import {PlayerRuntime} from '../src/runtime.ts';
import {authoredChoicePlan} from '../../../packages/dreamecho-ui/test/private-authored-choice-fixtures.mjs';
import {jsonFingerprint,privatePlaytestGrantEntityTag,privatePlaytestWorldCreateFingerprint,turnFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';

const fixture=n=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${n}.json`,import.meta.url),'utf8'));
const tick=()=>new Promise(resolve=>setImmediate(resolve));
async function setup({expiry='admission'}={}){
 let clock=Date.now(),writes=0,quotes=0,launches=0,presentations=0,identity,armed;
 const originalDateNow=Date.now;Date.now=()=>clock;
 const timers=[],streams=[],trace=[],hooks=new Set();
 const{entry,grant,plan,admission}=await authoredChoicePlan();
 grant.createdAt=new Date(clock-1000).toISOString();grant.expiresAt=new Date(clock+599000).toISOString();
 entry.worldRevision=3;entry.outputAudience.audienceRevision=3;
 const lease=()=>{entry.lease.issuedAt=new Date(clock-1000).toISOString();entry.lease.expiresAt=new Date(clock+14000).toISOString();};lease();
 const descriptor={kind:'available',grant,grantRevision:1,etag:await privatePlaytestGrantEntityTag(grant,1),compatibilityRequirements:entry.projection.compatibilityRequirements};
 const located=fixture('PrivatePlaytestWorldLocated');located.entryView=entry;located.receipt.entryBinding=entry.binding;located.receipt.instance.contentVersion=entry.binding.contentVersion;
 plan.worldRevision=4;plan.audience={...entry.outputAudience,audienceRevision:3};plan.decisionPoints[0].expectedWorldRevision=4;plan.decisionPoints[0].validUntil=grant.expiresAt;
 admission.selectedCueKinds=[...plan.compatibilityRequirements.requiredCueKinds];
 const base=fixture('Run'),receipt=fixture('CommitReceipt');let visible='available';
 const recovery={...base.recovery,nextSequence:10,deletionEpoch:5,mode:'terminal'};
 const result=()=>({kind:'committed',receipt:{...receipt,runId:plan.runId,turnId:plan.turnId,inputFingerprint:identity.payloadHash},deliveryId:'delivery',presentationPlanId:plan.planId,bodyAvailability:visible});
 let mutateRun=x=>x;
 const runtime=new PlayerRuntime({baseUrl:'http://localhost:5199',fetch:async(input,options)=>{
  const path=new URL(String(input)).pathname,body=options?.body?JSON.parse(options.body):null;
  const route=path.endsWith('/events')?'events':path.endsWith('/entry-view')?'entry':path.endsWith('/action-quotes')?'quote':path.endsWith('/turns')?'turn':path.endsWith('/world-instances')?'launch':path.endsWith('/operation-recovery-queries')?'original':path.endsWith('/presentation-read-queries')?'presentation':path.includes('/runs/')?'run':'descriptor';trace.push(route);
  if(route==='descriptor')return Response.json(descriptor);
  if(route==='launch'){launches++;located.receipt.idempotencyKey=options.headers['Idempotency-Key'];located.receipt.requestFingerprint=await privatePlaytestWorldCreateFingerprint(grant.grantId,body);return Response.json(located,{status:201});}
  if(route==='entry'){lease();return Response.json(entry);}
  if(route==='quote'){quotes++;return Response.json({quoteId:'lease-recovery-quote',principalId:entry.binding.principalId,actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(clock+60000).toISOString()});}
  if(route==='turn'){writes++;entry.worldRevision=4;entry.outputAudience.audienceRevision=4;identity={operationId:'operation',operationType:'turn.create',ownerPrincipalId:entry.binding.principalId,sessionEpoch:0,targetId:entry.binding.scope.branchId,payloadHash:await turnFingerprint(entry.binding.scope.branchId,body),idempotencyKey:options.headers['Idempotency-Key']};return Response.json({status:'accepted',operationId:identity.operationId,runId:plan.runId,turnId:plan.turnId,acceptedWorldRevision:3,reservedCredits:'0',eventsPath:`/api/dreamecho/v1/runs/${plan.runId}/events`});}
  if(route==='original')return Response.json({kind:'located',operation:identity,status:'committed',runId:plan.runId,receipt:result()});
  if(route==='presentation'){presentations++;admission.expiresAt=new Date(clock+(expiry==='admission'?5000:20000)).toISOString();admission.capabilitiesHash=await jsonFingerprint(body.clientCapabilities);admission.requirementsHash=await jsonFingerprint(plan.compatibilityRequirements);if(armed)armed();return Response.json({kind:'ready',plan,admission});}
  if(route==='events'){let controller;const body=new ReadableStream({start(c){controller=c;}});streams.push(controller);return new Response(body,{headers:{'Content-Type':'text/event-stream'}});}
  if(route==='run')return Response.json(mutateRun({...base,runId:plan.runId,turnId:plan.turnId,worldRevision:4,attempt:2,status:'committed',businessOutcome:'committed',commitStatus:'committed',operation:identity,result:result(),recovery:{...recovery}}));
  throw Error('Unexpected controlled route');
 }},{now:()=>clock,privatePlaytestEnabled:()=>true,scheduleExpiry:(fn,delay)=>{const item={fn,delay,cancelled:false};timers.push(item);return()=>{item.cancelled=true;};}});
 const track=runtime.session.trackDisposal.bind(runtime.session);runtime.session.trackDisposal=(binding,callback)=>{const wrapped=()=>{hooks.delete(wrapped);callback();};hooks.add(wrapped);const release=track(binding,wrapped);return()=>{hooks.delete(wrapped);release();};};
 const bootstrap={principalId:entry.binding.principalId,sessionEpoch:0,accessToken:'controlled-session',contentHash:'sha256:'+'a'.repeat(64)};
 const begin=async(assertPlan=true)=>{runtime.connect(bootstrap);await runtime.selectPrivatePlaytest(grant.grantId);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'One controlled story request'});await runtime.confirmQuote();if(assertPlan)assert.ok(runtime.state.plan,runtime.state.message);};
 const expire=()=>{clock+=expiry==='admission'?6000:15000;for(const item of [...timers])if(!item.cancelled)item.fn();assert.equal(runtime.state.plan,null);assert.equal(runtime.state.privatePlaytest.entry,null);};
 return {runtime,plan,entry,trace,streams,hooks,bootstrap,recovery,begin,expire,counts:()=>({writes,quotes,launches,presentations}),setRun:fn=>{mutateRun=fn;},setVisibility:v=>{visible=v;},arm:fn=>{armed=fn;},close:()=>{runtime.disconnect();Date.now=originalDateNow;}};
}

test('PlayerLease recovery reauthorizes the same committed V2 run after either expiry order without another write',async t=>{
 for(const expiry of ['admission','entry'])await t.test(expiry,async()=>{const f=await setup({expiry});try{await f.begin();const original=structuredClone(f.runtime.state.operation),before=f.counts();f.expire();await f.runtime.refreshRun();assert.ok(f.runtime.state.plan,f.runtime.state.message);assert.equal(f.runtime.state.plan.runId,original.runId);assert.deepEqual(f.runtime.state.operation.result,original.result);assert.deepEqual({...f.counts(),presentations:before.presentations},before);assert.ok(f.runtime.state.displayExpiresAt>Date.now());}finally{f.close();}});
});

test('PlayerLease recovery preserves sequence attempt deletion and terminal identity instead of accepting a clean reader',async t=>{
 for(const[name,change,expected]of[
  ['sequence',r=>{r.recovery.nextSequence=9;},/Stale snapshot/],['attempt',r=>{r.attempt=1;},/Stale snapshot/],['deletion',r=>{r.recovery.deletionEpoch=4;},/Stale snapshot/],
  ['receipt',r=>{r.result.receipt={...r.result.receipt,receiptId:'de_receipt_'+'9'.repeat(26)};},/Conflicting terminal snapshot/],
  ['plan',r=>{r.result.presentationPlanId='de_plan_'+'9'.repeat(26);},/Conflicting terminal snapshot/],
 ])await t.test(name,async()=>{const f=await setup();try{await f.begin();const before=f.counts();f.expire();f.setRun(r=>{change(r);return r;});await f.runtime.refreshRun();assert.equal(f.runtime.state.plan,null);assert.match(f.runtime.state.message,expected);assert.deepEqual(f.counts(),before);}finally{f.close();}});
});

test('PlayerLease recovery does not revive erased terminal visibility or remount a rejected fresh snapshot',async()=>{
 const f=await setup();try{await f.begin();f.setVisibility('erased');await f.runtime.refreshRun();assert.equal(f.runtime.state.plan,null);f.setVisibility('available');await f.runtime.refreshRun();assert.equal(f.runtime.state.plan,null);assert.match(f.runtime.state.message,/Conflicting terminal snapshot/);assert.equal(f.counts().writes,1);}finally{f.close();}
});

test('PlayerLease repeated expiry recovery closes old streams and keeps one bounded owner disposal',async()=>{
 const f=await setup();try{await f.begin();const initialHooks=f.hooks.size;for(let i=0;i<8;i++){f.expire();await f.runtime.refreshRun();await tick();assert.ok(f.runtime.state.plan,f.runtime.state.message);assert.ok(f.hooks.size<=initialHooks,`retained disposal hooks ${f.hooks.size}>${initialHooks}`);}assert.equal(f.counts().writes,1);assert.equal(f.counts().quotes,1);assert.equal(f.counts().launches,1);f.runtime.disconnect();assert.equal(f.hooks.size,0);}finally{f.close();}
});

test('PlayerLease closed transport frames and late finish cannot invalidate a freshly recovered plan',async()=>{
 const f=await setup();try{await f.begin();const old=f.streams[0];f.expire();const lateFrame=new TextEncoder().encode(`id: expired-cursor\ndata: ${JSON.stringify({schemaVersion:'1',eventType:'generation.progress',runId:f.plan.runId,turnId:f.plan.turnId,sequence:999,attempt:99,payload:{phase:'generating',completedSteps:0,totalSteps:1}})}\n\n`);try{old.enqueue(lateFrame);}catch(error){assert.ok(error instanceof TypeError,'native cancelled reader refuses late input');}await f.runtime.refreshRun();const after=structuredClone(f.runtime.state.runSnapshot);await tick();assert.ok(f.runtime.state.plan,f.runtime.state.message);assert.deepEqual(f.runtime.state.runSnapshot,after);assert.equal(after.lastSequence,9);assert.equal(f.counts().writes,1);}finally{f.close();}
});

test('PlayerLease same-run fresh read retains the current transport view and accepts its later ordered frame',async()=>{
 const f=await setup();try{await f.begin();await f.runtime.refreshRun();const sequence=f.recovery.nextSequence++;f.streams.at(-1).enqueue(new TextEncoder().encode(`id: controlled-cursor\ndata: ${JSON.stringify({schemaVersion:'1',eventType:'generation.progress',runId:f.plan.runId,turnId:f.plan.turnId,sequence,attempt:2,payload:{phase:'validating',completedSteps:1,totalSteps:1}})}\n\n`));await tick();assert.ok(f.runtime.state.plan,f.runtime.state.message);assert.equal(f.runtime.state.runSnapshot.lastSequence,sequence);assert.equal(f.counts().writes,1);}finally{f.close();}
});

test('PlayerLease owner invalidation clears governed resources safely in either disposal callback order',async t=>{
 for(const reverse of [false,true])await t.test(reverse?'reverse':'registered',async()=>{const f=await setup();try{await f.begin();const callbacks=[...f.hooks];if(reverse)callbacks.reverse();for(const callback of callbacks)assert.doesNotThrow(callback);assert.doesNotThrow(()=>f.runtime.session.switchSession(null));assert.equal(f.runtime.state.plan,null);assert.equal(f.runtime.state.runSnapshot,null);assert.equal(f.hooks.size,0);assert.doesNotThrow(()=>f.runtime.disconnect());}finally{f.close();}});
});

async function bodyPresence(runtime){
 const inspector=new InspectorSession();inspector.connect();globalThis.__playerLeaseProbe=runtime;
 const post=(method,params)=>new Promise((resolve,reject)=>inspector.post(method,params,(error,result)=>error?reject(error):resolve(result)));
 try{const remote=await post('Runtime.evaluate',{expression:'globalThis.__playerLeaseProbe'});const props=await post('Runtime.getProperties',{objectId:remote.result.objectId,ownProperties:true});const state=props.privateProperties.find(x=>x.name==='#state').value;const result=await post('Runtime.callFunctionOn',{objectId:state.objectId,functionDeclaration:'function(){return {hasPlan:!!this.plan,hasDisplayEntry:!!this.displayEntry,hasWorld:!!this.world};}',returnByValue:true});return result.result.value;}finally{delete globalThis.__playerLeaseProbe;inspector.disconnect();}
}
test('PlayerLease mount emission cannot store an old body after synchronous same-principal session replacement',async()=>{
 const f=await setup();try{let armed=false;f.arm(()=>{armed=true;});const stop=f.runtime.subscribe(()=>{if(armed){armed=false;f.runtime.connect({...f.bootstrap,accessToken:'replacement-session'});}});await f.begin(false);stop();assert.deepEqual(await bodyPresence(f.runtime),{hasPlan:false,hasDisplayEntry:false,hasWorld:false});assert.equal(f.counts().writes,1);}finally{f.close();}
});
