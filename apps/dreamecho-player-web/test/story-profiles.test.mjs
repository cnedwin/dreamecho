import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {decodeStoryProfiles,storyProfilesLeaseMs} from '../../../packages/dreamecho-ui/src/story-profiles.ts';
import {StoryProfilesHttp} from '../../../packages/dreamecho-ui/src/story-profiles-http.ts';
import {StoryProfilesController} from '../src/story-profiles.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
const fixture=()=>JSON.parse(readFileSync(new URL('./fixtures/story-profiles.json',import.meta.url),'utf8'));

test('story profile reader preserves independent views and original inherited evidence',async()=>{
 const f=fixture(),r=await decodeStoryProfiles(f.result,f.target,f.binding);assert.equal(r.kind,'ready');assert.equal(r.snapshot.playerPersona.facts.length,1);assert.equal(r.snapshot.characterPerspective.facts.length,1);assert.equal(r.snapshot.characterPerspective.facts[0].evidenceStatus,'inferred');assert.equal(r.snapshot.evidence[1].memory.scope.branchId,r.snapshot.evidence[1].originScope.branchId);assert.notEqual(r.snapshot.evidence[1].memory.scope.branchId,f.target.branchId);assert.equal(r.snapshot.watermark.profileRevision,7);assert.equal(r.snapshot.sourceManifest.sources.length,3);
});
test('story profile reader rejects role mixing account facts incomplete closures and invented provenance',async()=>{
 const f=fixture();for(const mutate of [r=>{r.observerCharacterId='de_character_00000000000000000000000002';},r=>{r.snapshot.evidence[0].memory.fact.subjectKind='real_user';},r=>{r.snapshot.evidence[1].memory.observerCharacterId='de_character_00000000000000000000000002';},r=>{r.snapshot.evidence[1].inheritedVia[0].fromBranchId=f.target.branchId;},r=>{r.snapshot.characterPerspective.facts=[];},r=>{r.snapshot.sourceManifest.sources.pop();},r=>{r.snapshot.completeness='partial';},r=>{r.snapshot.worldRevision++;},r=>{r.snapshot.turnId='de_turn_00000000000000000000000001';}]){const value=structuredClone(f.result);mutate(value);await assert.rejects(decodeStoryProfiles(value,f.target,f.binding));}
 assert.throws(()=>storyProfilesLeaseMs({issuedAt:'2026-11-03T00:00:00.000000000Z',expiresAt:'2026-11-03T00:00:30.000000001Z'}));
});
test('story profile refresh clears old contents and monotonic expiry prevents late response revival',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'fixture'});let now=Date.parse(f.now),mono=0,blocked=false,complete;
 const c=new StoryProfilesController(session,{read:async()=>blocked?new Promise(resolve=>{complete=resolve;}):{result:f.result,expiresAt:now+30000,monotonicExpiresAt:30000}},{now:()=>now,monotonic:()=>mono,scheduleExpiry:()=>()=>{}});
 c.bind(f.target);await c.refresh();assert.equal(c.state.phase,'ready');blocked=true;const pending=c.refresh();assert.equal(c.state.value,null);now-=86400000;mono=30000;complete({result:f.result,expiresAt:Date.parse(f.now)+30000,monotonicExpiresAt:30000});await pending;assert.equal(c.state.value,null);assert.equal(c.state.phase,'expired');c.dispose();
});
test('story profile observer/branch/account switches discard the previous delivery',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'fixture'});let complete;
 const c=new StoryProfilesController(session,{read:()=>new Promise(resolve=>{complete=resolve;})},{now:()=>Date.parse(f.now),monotonic:()=>0});
 c.bind(f.target);const pending=c.refresh();c.bind({...f.target,observerCharacterId:'de_character_00000000000000000000000002'});complete({result:f.result,expiresAt:Date.parse(f.now)+30000,monotonicExpiresAt:30000});await pending;assert.equal(c.state.value,null);assert.equal(c.state.target.observerCharacterId,'de_character_00000000000000000000000002');session.switchSession({...f.binding,accessToken:'replacement'});assert.equal(c.state.phase,'disposed');
});
test('story profile transport counts network time and never mints a write identity',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'fixture'});let mono=0;
 const api=new StoryProfilesHttp(session,{baseUrl:'http://localhost',fetch:async(input,options)=>{assert.match(String(input),/\/story-profile-queries$/);assert.equal(options.method,'POST');assert.equal(Object.hasOwn(options.headers,'Idempotency-Key'),false);assert.deepEqual(Object.keys(JSON.parse(options.body)).sort(),['observerCharacterId','protocol']);mono=30001;return new Response(JSON.stringify(f.result),{status:200,headers:{'cache-control':'no-store'}});}},{now:()=>Date.parse(f.now),monotonic:()=>mono});
 const read=await api.read(f.target);assert.equal(read.result.kind,'unavailable');assert.equal(read.expiresAt,0);
});
test('story profiles accept the real choice boolean and bounded text value contracts',async()=>{
 const f=fixture();for(const value of [{kind:'choice',value:'balanced'},{kind:'choice',value:'exploration'},{kind:'boolean',value:false},{kind:'text',text:'x'.repeat(512)}]){const r=structuredClone(f.result);r.snapshot.evidence[0].memory.fact.value=value;r.snapshot.playerPersona.facts[0].value=value;r.snapshotHash=await jsonFingerprint(r.snapshot);assert.equal((await decodeStoryProfiles(r,f.target,f.binding)).kind,'ready');}
});
test('story profiles reject the previous integer branch unknown choices and oversized text',async()=>{
 const f=fixture();for(const value of [{kind:'integer',value:1},{kind:'choice',value:'invented_option'},{kind:'choice',value:'balanced',script:'remote'},{kind:'boolean',value:'false'},{kind:'text',text:''},{kind:'text',text:'x'.repeat(513)}]){const r=structuredClone(f.result);r.snapshot.evidence[0].memory.fact.value=value;r.snapshot.playerPersona.facts[0].value=value;r.snapshotHash=await jsonFingerprint(r.snapshot);await assert.rejects(decodeStoryProfiles(r,f.target,f.binding));}
});
