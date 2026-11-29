import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { SessionManager } from '../../../packages/dreamecho-client-core/src/index.ts';
import { DraftSnapshots } from '../src/draft-snapshots.ts';
import { jsonFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { draftEntityTag } from '../../../packages/dreamecho-ui/src/content-drafts.ts';
const fixture=n=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+n+'.json',import.meta.url),'utf8'));
const setup=api=>{const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});return {session,drafts:new DraftSnapshots(session,api,fixture('ContentDraftPackage').definition,{newKey:()=> 'world_casting_original_key_1'})};};
test('world raw numeric draft blocks actual controller creation without putting NaN into definition',async()=>{
 let writes=0;const {drafts}=setup({createPackage:async()=>{writes++;throw Error('unexpected write');}});const original=structuredClone(drafts.state.definition);
 assert.equal(typeof drafts.setFieldDraftInvalid,'function','world editor needs selection-bound invalid draft admission');
 drafts.setFieldDraftInvalid('relationship-start',true,drafts.selectionVersion);await drafts.save();assert.equal(writes,0);assert.deepEqual(drafts.state.definition,original);assert.equal(drafts.state.invalidFieldDraftCount,1);assert.equal(drafts.state.dirty,true);assert.match(drafts.state.message,/Complete/);
 drafts.setFieldDraftInvalid('relationship-start',false,drafts.selectionVersion);await drafts.save();assert.equal(writes,1);assert.equal(drafts.state.invalidFieldDraftCount,0);
});
test('world raw numeric draft blocks actual controller revision writes',async()=>{
 const head=fixture('ContentDraftHead');let updates=0;const {drafts}=setup({contentDraftHead:async()=>head,updateContentDraft:async()=>{updates++;throw Error('unexpected write');}});await drafts.loadDraftHead(head.metadata.packageId);drafts.useLoadedRevision({discard:drafts.captureDiscardBoundary('revision')});
 assert.equal(typeof drafts.setFieldDraftInvalid,'function','world revision editor needs invalid draft admission');
 drafts.setFieldDraftInvalid('relationship-start',true,drafts.selectionVersion);assert.equal(drafts.state.revision.dirty,true);await drafts.saveRevision();assert.equal(updates,0);assert.equal(drafts.state.invalidFieldDraftCount,1);
 drafts.setFieldDraftInvalid('relationship-start',false,drafts.selectionVersion);assert.equal(drafts.state.revision.dirty,false);
});
test('world invalid drafts clear on explicit selection and cannot be changed by stale controls',()=>{
 const {drafts}=setup({});assert.equal(typeof drafts.setFieldDraftInvalid,'function');const prior=drafts.selectionVersion;drafts.setFieldDraftInvalid('old-control',true,prior);drafts.startNewDefinition(structuredClone(drafts.state.definition));assert.equal(drafts.state.invalidFieldDraftCount,0);assert.notEqual(drafts.selectionVersion,prior);drafts.setFieldDraftInvalid('old-control',true,prior);assert.equal(drafts.state.invalidFieldDraftCount,0);drafts.dispose();drafts.setFieldDraftInvalid('late',true,drafts.selectionVersion);assert.equal(drafts.state.invalidFieldDraftCount,0);
});
test('world raw draft survives a real decoded original ACK and keeps a known commit from being replayed',async()=>{
 let finish,request,writes=0;const pending=new Promise(r=>finish=r);const {drafts}=setup({createPackage:async r=>{request=structuredClone(r);writes++;return pending;}});
 assert.equal(typeof drafts.setFieldDraftInvalid,'function');const saving=drafts.save();while(!request)await new Promise(r=>setImmediate(r));drafts.setFieldDraftInvalid('relationship-start',true,drafts.selectionVersion);
 const metadata={packageId:'de_package_00000000000000000000000000',draftId:'de_draft_00000000000000000000000000',revision:1,contentHash:await jsonFingerprint(request.definition),locale:request.locale};const etag=await draftEntityTag(metadata);const {locale,...identity}=metadata;finish({...identity,etag,status:'draft',definition:request.definition});await saving;
 assert.equal(drafts.state.phase,'saved_available');assert.equal(drafts.state.invalidFieldDraftCount,1);assert.equal(drafts.state.dirty,true);await drafts.save();assert.equal(writes,1);assert.ok(drafts.state.original,'keep the known original reference');
});
