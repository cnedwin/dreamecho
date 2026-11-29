import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {decodeDirectorGuidance,defaultDirectorConfiguration,withDirectorConfiguration} from '../../../packages/dreamecho-ui/src/director-method.ts';
import {DirectorGuidanceHttp} from '../../../packages/dreamecho-ui/src/director-method-http.ts';
import {DirectorGuidanceController} from '../src/director-guidance.ts';
import {newSnapshotDefinition} from '../../dreamecho-studio/src/authoring.ts';
const fixture=()=>JSON.parse(readFileSync(new URL('./fixtures/director-guidance.json',import.meta.url),'utf8'));
const tick=()=>new Promise(resolve=>setImmediate(resolve));

test('public Director guidance verifies current public source skill schemas and zero-call budget',async()=>{
 const f=fixture(),r=await decodeDirectorGuidance(f.result,f.target,f.binding,f.capabilities,Date.parse(f.now));assert.equal(r.kind,'ready');assert.equal(r.plan.publicInput.budget.providerCalls,0);assert.equal(r.plan.skillDefinition.budgetOwner,'parent_turn');assert.equal(r.plan.publicInput.readScope.kind,'public_scene');assert.equal(r.plan.proposal.candidates[1].kind,'configured_prompt');
 const d=newSnapshotDefinition();const configured=withDirectorConfiguration(d,defaultDirectorConfiguration());assert.equal(configured.directorConfiguration.method.mode,'deterministic_local');assert.equal(configured.worldAuthoring.source,null);assert.equal(d.directorConfiguration,undefined);
});
test('Director rejects private actor content invented grants unknown catalog IDs and foreign current revision',async()=>{
 const f=fixture();for(const mutate of [r=>{r.plan.publicInput.characters[0].hiddenMotives='PRIVATE';},r=>{r.plan.publicInput.privateMemories=[];},r=>{r.plan.proposal.candidates[0].characterId='de_character_00000000000000000000000099';},r=>{r.plan.proposal.candidates[1].promptId='de_record_00000000000000000000000099';},r=>{r.plan.publicInput.budget.providerCalls=1;},r=>{r.plan.proposal.candidates=[{kind:'grant_item',itemId:'de_item_00000000000000000000000001'}];},r=>{r.worldRevision++;},r=>{r.plan.skillDefinition.allowedActions.push('wallet.write');}]){const r=structuredClone(f.result);mutate(r);await assert.rejects(decodeDirectorGuidance(r,f.target,f.binding,f.capabilities,Date.parse(f.now)));}
});
test('Director expires while a read hangs even if the wall clock moves backwards',async()=>{
 const f=fixture(),base=Date.parse(f.now);let now=base,mono=0,blocked=false,complete;const session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});const timers=[];const c=new DirectorGuidanceController(session,{read:async()=>blocked?new Promise(resolve=>{complete=resolve;}):{result:f.result,expiresAt:base+15000,monotonicExpiresAt:15000}},{now:()=>now,monotonic:()=>mono,scheduleExpiry:fn=>{timers.push(fn);return()=>{};}});c.bind(f.target,f.capabilities);await tick();assert.equal(c.state.phase,'ready');blocked=true;const pending=c.refresh();now=base-86400000;mono=15000;for(const fn of timers)fn();assert.equal(c.state.value,null);assert.equal(c.state.phase,'expired');complete({result:f.result,expiresAt:base+15000,monotonicExpiresAt:15000});await pending;assert.equal(c.state.value,null);c.dispose();
});
test('Director source rebind and account replacement discard old deliveries',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});let complete;const c=new DirectorGuidanceController(session,{read:()=>new Promise(resolve=>{complete=resolve;})},{now:()=>Date.parse(f.now),monotonic:()=>0});c.bind(f.target,f.capabilities);session.switchSession({...f.binding,accessToken:'replacement'});complete({result:f.result,expiresAt:Date.parse(f.now)+15000,monotonicExpiresAt:15000});await tick();assert.equal(c.state.phase,'disposed');assert.equal(c.state.value,null);
});
test('Director read-only transport counts network time against its own source lease',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});let mono=0;const api=new DirectorGuidanceHttp(session,{baseUrl:'http://localhost',fetch:async(input,options)=>{assert.match(String(input),/\/director-guidance-queries$/);assert.equal(options.method,'POST');assert.equal(Object.hasOwn(options.headers,'Idempotency-Key'),false);mono=15001;return new Response(JSON.stringify(f.result),{status:200,headers:{'cache-control':'no-store'}});}},{now:()=>Date.parse(f.now),monotonic:()=>mono});const read=await api.read(f.target,f.capabilities);assert.equal(read.result.kind,'unavailable');assert.equal(read.expiresAt,0);
});
