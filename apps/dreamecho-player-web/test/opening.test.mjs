import test from 'node:test';
import assert from 'node:assert/strict';
import {openingFixture} from './opening-fixture.mjs';
import {InitialOpeningPlayback} from '../../../packages/dreamecho-presentation/src/opening.ts';
import {InitialOpeningHttp,decodeInitialOpeningResult} from '../../../packages/dreamecho-ui/src/opening.ts';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {InitialOpeningController} from '../src/opener.ts';
const tick=()=>new Promise(resolve=>setImmediate(resolve));

test('opening read preserves authored narration action dialogue and real INITIAL references after current world progressed',async()=>{
 const f=await openingFixture(),result=await decodeInitialOpeningResult(f.result,f.target,f.binding,f.caps,f.now);assert.equal(result.currentWorldRevision,7);assert.equal(result.plan.initialWorldRevision,0);
 const controller=new InitialOpeningPlayback(result.plan,f.caps,result.admission,f.now+15000,()=>f.now);
 assert.equal(controller.advance(0).text.approvedText,'The saved door is open.');const action=controller.advance(3000);assert.equal(action.text.type,'action');assert.equal(Object.values(action.gestures)[0].gesture,'wave');const dialogue=controller.advance(3000);assert.equal(dialogue.text.approvedText,'Welcome to the saved scene.');assert.equal(dialogue.text.observationId,result.plan.certificate.witnesses[0].observationId);
 for(const forbidden of ['turnId','runId','committedEventId','decisionPoints','wallet','reward'])assert.equal(Object.hasOwn(result.plan,forbidden),false);
 controller.replay();controller.skip();assert.equal(result.currentWorldRevision,7);
});

test('opening rejects text smuggling missing initial purpose source pointer changes and actor substitution',async()=>{
 const f=await openingFixture();for(const mutate of [
 r=>{r.plan.orderedCues[1].approvedText='Unapproved draft body';},
 r=>{r.plan.orderedCues[1].speechDirection='private';},
 r=>{r.plan.certificate.witnesses.pop();},
 r=>{r.plan.certificate.witnesses[0].acquisitionKind='OBSERVED';},
 r=>{r.plan.sourceBindings[0].sourcePointer='/worldStory/background';},
 r=>{r.plan.orderedCues.at(-1).speakerCharacterId='de_character_00000000000000000000000099';},
 r=>{r.plan.certificate.initialScope.branchId='de_branch_00000000000000000000000099';},
 r=>{r.plan.assetManifest.assets.push({uri:'https://private.invalid'});},
 r=>{r.plan.orderedCues.push({...r.plan.orderedCues[0],type:'interaction'});}
 ]){const result=structuredClone(f.result);mutate(result);await assert.rejects(decodeInitialOpeningResult(result,f.target,f.binding,f.caps,f.now));}
});

test('opening refresh preserves cursor and expiry clears body while a later read is stalled',async()=>{
 const f=await openingFixture();let now=f.now,blocked=false,resolveRead;const session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});const timers=[];let reads=0;
 const reader={read:async()=>{reads++;if(blocked)return new Promise(resolve=>{resolveRead=resolve;});return {result:f.result,expiresAt:f.now+15000};}};
 const opening=new InitialOpeningController(session,reader,{now:()=>now,scheduleExpiry:fn=>{timers.push(fn);return()=>{};}});opening.bind(f.target,f.caps);await tick();opening.advance();assert.equal(opening.state.playback.text.type,'action');await opening.refresh();assert.equal(opening.state.playback.text.type,'action');assert.equal(reads,2);
 blocked=true;const pending=opening.refresh();await tick();now=f.now+15000;for(const fn of timers)fn();assert.equal(opening.state.plan,null);assert.equal(opening.state.entry,null);assert.equal(opening.state.playback,null);assert.equal(opening.state.phase,'expired');resolveRead({result:f.result,expiresAt:f.now+15000});await pending;assert.equal(opening.state.plan,null);opening.dispose();
});

test('opening account replacement suppresses old asynchronous deliveries',async()=>{
 const f=await openingFixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});let resolveRead;const opening=new InitialOpeningController(session,{read:()=>new Promise(resolve=>{resolveRead=resolve;})},{now:()=>f.now});opening.bind(f.target,f.caps);session.switchSession({...f.binding,accessToken:'new'});resolveRead({result:f.result,expiresAt:f.now+15000});await tick();assert.equal(opening.state.phase,'disposed');assert.equal(opening.state.plan,null);
});

test('opening rebind starts its new read while the old entry request remains pending',async()=>{
 const f=await openingFixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});const pending=[];const opening=new InitialOpeningController(session,{read:target=>new Promise(resolve=>pending.push({target,resolve}))},{now:()=>f.now,scheduleExpiry:()=>()=>{}});opening.bind(f.target,f.caps);const next=structuredClone(f.target);next.branchId='de_branch_00000000000000000000000099';opening.bind(next,f.caps);assert.equal(pending.length,2);const result=structuredClone(f.result);result.currentBranchId=next.branchId;pending[1].resolve({result,expiresAt:f.now+15000});await tick();assert.equal(opening.state.phase,'ready');opening.advance();assert.equal(opening.state.playback.text.type,'action');pending[0].resolve({result:f.result,expiresAt:f.now+15000});await tick();assert.equal(opening.state.playback.text.type,'action');opening.dispose();
});

test('opening transport uses read-only endpoint and consumes network delay from display lease',async()=>{
 const f=await openingFixture();let monotonic=0,calls=0;const session=new SessionManager();session.switchSession({...f.binding,accessToken:'test'});const http=new InitialOpeningHttp(session,{baseUrl:'http://localhost',fetch:async(input,options)=>{calls++;assert.equal(options.method,'POST');assert.match(String(input),/\/opening-read-queries$/);assert.equal(Object.hasOwn(options.headers,'Idempotency-Key'),false);assert.equal(JSON.parse(options.body).openingProtocol,'dreamecho.initial_opening.v1');monotonic=15001;return new Response(JSON.stringify(f.result),{status:200,headers:{'cache-control':'no-store'}});}},{now:()=>f.now,monotonic:()=>monotonic});const read=await http.read(f.target,f.caps);assert.equal(read.result.kind,'unavailable');assert.equal(read.expiresAt,0);assert.equal(calls,1);
});
