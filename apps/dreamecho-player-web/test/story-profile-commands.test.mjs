import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {decodeStoryCommandReceipt,storyCommandRequest,storyCommandOriginal,StoryCommandFailure,StoryProfileCommandsHttp} from '../../../packages/dreamecho-ui/src/story-profile-commands.ts';
import {StoryProfileCommandsController,pendingStoryProfileCommands} from '../src/story-profile-commands.ts';
const fixture=()=>JSON.parse(readFileSync(new URL('./fixtures/story-profile-commands.json',import.meta.url),'utf8'));
test('explicit story command binds complete submitted statement and original target namespace',async()=>{
 const f=fixture();assert.equal((await decodeStoryCommandReceipt(f.receipt,f.original)).resultKind,'explicit_story_statement');
 for(const mutate of [r=>r.statementSource.contentHash='sha256:'+'a'.repeat(64),r=>r.scope.branchId='de_branch_00000000000000000000000009',r=>r.resultKind='relationship_feedback',r=>r.previousAnnotationRevision++,r=>r.targetBindingHash='sha256:'+'b'.repeat(64)]){const r=structuredClone(f.receipt);mutate(r);await assert.rejects(decodeStoryCommandReceipt(r,f.original));}
 assert.throws(()=>storyCommandRequest(f.query,0,'confirm',''));assert.throws(()=>storyCommandRequest(f.query,0,'relationship_feedback','Pick trust=100'));assert.throws(()=>storyCommandRequest(f.query,0,'correct','x'.repeat(321)));
 const other=structuredClone(f.request);other.target.factRevision++;const changed=await storyCommandOriginal(f.scope,other,f.original.query.idempotencyKey);assert.notEqual(changed.query.targetBindingHash,f.original.query.targetBindingHash);assert.notEqual(changed.query.requestFingerprint,f.original.query.requestFingerprint);
});
test('unknown original survives close and missing old profile without issuing another write',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'fixture'});let writes=0,reads=0;
 const port={preview:async()=>({value:f.ready,monotonicExpiresAt:performance.now()+30000}),submit:async()=>{writes++;throw new StoryCommandFailure('unknown');},original:async()=>{reads++;return {kind:'not_located',resultIsNoncommitProof:false};}};
 let c=new StoryProfileCommandsController(session,port,f.scope,f.query);await c.review('confirm',f.request.statement);assert.equal(c.state.phase,'review');await c.submit();assert.equal(c.state.phase,'unknown');const original=c.state.original;c.dispose();
 assert.equal(pendingStoryProfileCommands(session,f.scope.instanceId,f.scope.branchId,f.query.observerCharacterId).length,1);c=new StoryProfileCommandsController(session,port,f.scope,f.query);assert.equal(c.state.phase,'unknown');assert.equal(c.state.original.query.idempotencyKey,original.query.idempotencyKey);await c.recover();assert.equal(c.state.phase,'unknown');assert.equal(writes,1);assert.equal(reads,1);await c.submit();assert.equal(writes,1);c.dispose();session.switchSession(null);
});
test('target preview never substitutes foreign memory or source for the reviewed record',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'fixture'});const oldNow=Date.now;Date.now=()=>Date.parse(f.ready.lease.issuedAt);
 try{const api=new StoryProfileCommandsHttp(session,{baseUrl:'http://localhost',fetch:async()=>new Response(JSON.stringify({...f.ready,target:{...f.ready.target,memoryId:'de_memory_00000000000000000000000009'}}),{status:200,headers:{'cache-control':'no-store'}})});await assert.rejects(api.preview(f.scope,f.query));}finally{Date.now=oldNow;session.switchSession(null);}
});
test('account replacement removes private pending command recovery data',async()=>{
 const f=fixture(),session=new SessionManager();session.switchSession({...f.binding,accessToken:'fixture'});const c=new StoryProfileCommandsController(session,{preview:async()=>({value:f.ready,monotonicExpiresAt:performance.now()+30000}),submit:async()=>{throw new StoryCommandFailure('unknown');},original:async()=>{throw Error('unused');}},f.scope,f.query);await c.review('correct',f.request.statement);await c.submit();assert.equal(c.state.phase,'unknown');session.switchSession({...f.binding,accessToken:'replaced'});assert.equal(c.state.phase,'disposed');assert.equal(pendingStoryProfileCommands(session,f.scope.instanceId,f.scope.branchId,f.query.observerCharacterId).length,0);
});
test('successful explicit statement uses new request body hash, never copied old inference body',async()=>{
 const f=fixture(),request={...f.request,statement:'A new independent player expression.'},original=await storyCommandOriginal(f.scope,request,'story_independent_statement_new_01'),receipt={...f.receipt,idempotencyKey:original.query.idempotencyKey,requestFingerprint:original.query.requestFingerprint,statementSource:{...f.receipt.statementSource,contentHash:await jsonFingerprint(request)}};assert.equal((await decodeStoryCommandReceipt(receipt,original)).statementSource.contentHash,await jsonFingerprint(request));assert.notEqual(receipt.statementSource.contentHash,f.query.target.primarySource.contentHash);
});
