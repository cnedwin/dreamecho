import './runtime-metrics.test.mjs';
import './usage-analytics.test.mjs';
import './finance-report.test.mjs';
import './template-registry.test.mjs';
import './generation-adoption-panel.test.mjs';
import './interaction-evidence-lease.test.mjs';
import test from 'node:test';
import './world-import-preview.test.mjs';
import './world-scenes.test.mjs';
import './world-choices.test.mjs';
import './world-import-session.test.mjs';
import './world-import-findings.test.mjs';
import './performance-generation.test.mjs';
import './panels-i18n.test.mjs';
import './private-playtest.test.mjs';
import assert from 'node:assert/strict';
import { validateDraft, validateCueDraft } from '../src/authoring.ts';
import { previewDefinition, actorIds, makePreview } from '../../../packages/dreamecho-ui/src/preview.ts';
import { existsSync } from 'node:fs';
import { readFileSync } from 'node:fs';
import { SessionManager } from '../../../packages/dreamecho-client-core/src/index.ts';
import { jsonFingerprint, contentPackageRequestFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { contentDraftUpdateFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { draftEntityTag } from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import { ApiError } from '../../../packages/dreamecho-ui/src/api.ts';

const draftFixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
function deferred(){let resolve;const promise=new Promise(r=>{resolve=r;});return{resolve,promise};}
async function draftPackage(definition,index=0){const metadata={packageId:`de_package_${String(index).padStart(26,'0')}`,draftId:`de_draft_${String(index).padStart(26,'0')}`,revision:1,contentHash:await jsonFingerprint(definition),locale:'en-US'};return{...metadata,definition:structuredClone(definition),status:'draft',etag:await draftEntityTag(metadata)};}
async function proof(request,key,index=0,erased=false){const value=await draftPackage(request.definition,index);delete value.locale;const metadata={packageId:value.packageId,draftId:value.draftId,revision:1,contentHash:value.contentHash,etag:value.etag,locale:request.locale};return{kind:'located',receipt:{operationId:`de_operation_${String(index).padStart(26,'0')}`,operationType:'package.create',targetId:'content-packages',idempotencyKey:key,requestFingerprint:await contentPackageRequestFingerprint(request),metadata,createdAt:'2026-10-31T01:00:00.000000Z'},snapshot:erased?{availability:'erased',erasureScope:'owner_body_hash',metadata,erasedAt:'2026-10-31T02:00:00.000000Z'}:{availability:'available',package:value,locale:request.locale}};}
async function snapshotController(api){const {DraftSnapshots}=await import('../src/draft-snapshots.ts');const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});let next=0;const controller=new DraftSnapshots(session,api,draftFixture('ContentDraftPackage').definition,{newKey:()=>`original_snapshot_key_${++next}`});return{controller,session};}

async function currentHead(definition=draftFixture('ContentDraftPackage').definition,revision=1,index=0){const metadata={packageId:`de_package_${String(index).padStart(26,'0')}`,draftId:`de_draft_${String(index).padStart(26,'0')}`,revision,contentHash:await jsonFingerprint(definition),locale:'en-US'};metadata.etag=await draftEntityTag(metadata);return{metadata,headOperationId:`de_operation_${String(revision).padStart(26,'0')}`,snapshot:{availability:'available',metadata,definition:structuredClone(definition)}};}
async function updateProof(request,key,previous,erased=false){const head=await currentHead(request.definition,previous.revision+1,Number(previous.packageId.slice(-1)));head.metadata.locale=request.locale;head.metadata.etag=await draftEntityTag(head.metadata);head.snapshot.metadata={...head.metadata};return{kind:'located',receipt:{operationId:head.headOperationId,operationType:'package.update',targetId:previous.packageId,idempotencyKey:key,requestFingerprint:await contentDraftUpdateFingerprint(previous.packageId,previous.etag,request),previousMetadata:previous,metadata:head.metadata,createdAt:'2026-10-31T03:00:00.000000Z'},snapshot:erased?{availability:'erased',erasureScope:'owner_body_hash',metadata:head.metadata,erasedAt:'2026-10-31T04:00:00.000000Z'}:head.snapshot};}

test('original update recovery excludes every target adoption and new write until its read completes',async t=>{
  for(const attempt of ['history selection','original selection','original load','head load','history load','new definition','new snapshot','new revision','creation recovery'])await t.test(attempt,async()=>{
    const head=await currentHead();const other=await currentHead({...head.snapshot.definition,title:'Independent package B'},1,4);const gate=deferred();let answer,writes=0,creates=0,packageReads=0,headReads=0,historyReads=0,creationReads=0;
    const value=await draftPackage(other.snapshot.definition,4);delete value.locale;
    const {controller}=await snapshotController({contentDraftHead:async()=>{headReads++;return head;},readContentDraftRevision:async()=>{historyReads++;return other.snapshot;},contentPackage:async()=>{packageReads++;return{availability:'available',package:value,locale:'en-US'};},updateContentDraft:async(_p,r,k)=>{writes++;answer=await updateProof(r,k,head.metadata);return answer;},createPackage:async()=>{creates++;throw Error('unexpected creation');},readContentDraftUpdate:async()=>{await gate.promise;return answer;},readContentPackageCreation:async()=>{creationReads++;return{kind:'not_located',resultIsNoncommitProof:false};}});
    await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'A revision two'});await controller.saveRevision();
    await controller.loadRevision(other.metadata.packageId,1);
    if(attempt==='original selection'){
      const loading=controller.load(other.metadata.packageId);controller.edit({...controller.state.definition,title:'A local edit while reading B'});await loading;
    }
    const before=structuredClone(controller.state);const counts={packageReads,headReads,historyReads};const recovering=controller.recoverUpdate();assert.equal(controller.state.revision.reading,true);
    switch(attempt){
      case 'history selection':controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});break;
      case 'original selection':controller.useLoaded();break;
      case 'original load':await controller.load(other.metadata.packageId);break;
      case 'head load':await controller.loadDraftHead(other.metadata.packageId);break;
      case 'history load':await controller.loadRevision(other.metadata.packageId,1);break;
      case 'new definition':controller.startNewDefinition(other.snapshot.definition);break;
      case 'new snapshot':await controller.save();break;
      case 'new revision':await controller.saveRevision();break;
      case 'creation recovery':await controller.recover({idempotencyKey:'unrelated_creation_reference',requestFingerprint:'sha256:'+'b'.repeat(64)});break;
    }
    assert.equal(controller.state.revision.reading,true,'another entry must not clear the active read gate');assert.deepEqual(controller.state.definition,before.definition);assert.deepEqual(controller.state.revision.baseline,before.revision.baseline);assert.deepEqual(controller.state.revision.original,before.revision.original);assert.deepEqual({packageReads,headReads,historyReads},counts);assert.equal(writes,1);assert.equal(creates,0);assert.equal(creationReads,0);
    gate.resolve();await recovering;assert.equal(controller.state.revision.reading,false);assert.equal(controller.state.revision.baseline.packageId,head.metadata.packageId);assert.deepEqual(controller.state.definition,before.definition);
    if(attempt==='history selection'){controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});assert.equal(controller.state.revision.baseline.packageId,other.metadata.packageId);assert.equal(controller.state.definition.title,'Independent package B');}
  });
});

test('an admitted write excludes importing another kind of original during its asynchronous fingerprint',async t=>{
  await t.test('CAS owns admission before a creation reference can be imported',async()=>{
    const head=await currentHead();let writes=0,reads=0;const {controller}=await snapshotController({contentDraftHead:async()=>head,readContentPackageCreation:async()=>{reads++;return{kind:'not_located',resultIsNoncommitProof:false};},updateContentDraft:async()=>{writes++;assert.notEqual(controller.state.phase,'unknown');throw Error('unknown original update');}});
    await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'My update'});const saving=controller.saveRevision();await controller.recover({idempotencyKey:'imported_original_creation_key',requestFingerprint:'sha256:'+'a'.repeat(64)});await saving;assert.equal(reads,0);assert.equal(writes,1);assert.equal(controller.state.phase,'local');assert.equal(controller.state.revision.phase,'unknown');
  });
  await t.test('creation owns admission before an update reference can be imported',async()=>{
    let writes=0,reads=0;const {controller}=await snapshotController({readContentDraftUpdate:async()=>{reads++;return{kind:'not_located',resultIsNoncommitProof:false};},createPackage:async()=>{writes++;assert.notEqual(controller.state.revision.phase,'unknown');throw Error('unknown original creation');}});
    const saving=controller.save();await controller.recoverUpdate({packageId:'de_package_'+'0'.repeat(26),idempotencyKey:'imported_original_update_key',requestFingerprint:'sha256:'+'b'.repeat(64)});await saving;assert.equal(reads,0);assert.equal(writes,1);assert.equal(controller.state.revision.phase,'idle');assert.equal(controller.state.phase,'unknown');
  });
});

test('a late write ACK cannot clear an active erasure read or admit a different target',async()=>{
  const head=await currentHead();const changed={...head.snapshot.definition,title:'Submitted A content'};const other=await currentHead({...changed,title:'Different B'},1,4);const retired=await currentHead(changed,7,7);const writeGate=deferred(),readGate=deferred();let request,writes=0,reads=0;
  const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_p,r,k)=>{request=r;writes++;await writeGate.promise;return updateProof(r,k,head.metadata);},readContentDraftRevision:async q=>{reads++;if(q.packageId===other.metadata.packageId)return other.snapshot;await readGate.promise;return{availability:'erased',erasureScope:'owner_body_hash',metadata:retired.metadata,erasedAt:'2026-10-31T04:00:00.000000Z'};}});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit(changed);await controller.loadRevision(other.metadata.packageId,1);const writing=controller.saveRevision();while(!request)await new Promise(resolve=>setImmediate(resolve));const reading=controller.loadRevision(retired.metadata.packageId,7);assert.equal(controller.state.revision.reading,true);writeGate.resolve();await writing;
  assert.equal(controller.state.revision.reading,true);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});await controller.loadRevision(other.metadata.packageId,1);await controller.saveRevision();assert.equal(controller.state.revision.baseline.packageId,head.metadata.packageId);assert.equal(reads,2);assert.equal(writes,1);
  readGate.resolve();await reading;assert.equal(controller.state.definition,null);assert.equal(controller.state.revision.phase,'unknown');assert.equal(controller.state.revision.reading,false);assert.equal(controller.state.revision.loaded.availability,'erased');assert.equal(writes,1);
});

test('a superseded write response cannot mutate the next admitted original',async t=>{
  for(const kind of ['creation','update'])for(const reply of ['available','erased','failure'])await t.test(`${kind} late ${reply}`,async()=>{
    const firstGate=deferred(),secondGate=deferred();const initial=await currentHead();const changed={...initial.snapshot.definition,title:'First saved body'};const retired=await currentHead(changed,7,7);let writes=0,firstRequest,firstKey,secondRequest,firstReceipt;
    const api={contentDraftHead:async()=>initial,readContentDraftRevision:async()=>({availability:'erased',erasureScope:'owner_body_hash',metadata:retired.metadata,erasedAt:'2026-10-31T04:00:00.000000Z'}),contentPackage:async()=>({availability:'erased',erasureScope:'owner_body_hash',metadata:{...retired.metadata,revision:1,etag:await draftEntityTag({...retired.metadata,revision:1})},erasedAt:'2026-10-31T04:00:00.000000Z'}),readContentDraftUpdate:async()=>firstReceipt,readContentPackageCreation:async()=>firstReceipt};
    const invoke=async(request,key,previous)=>{
      writes++;const number=writes;if(number===1){firstRequest=request;firstKey=key;firstReceipt=kind==='update'?await updateProof(request,key,previous,true):await proof(request,key,0,true);await firstGate.promise;if(reply==='failure')throw Error('Delayed transport failure');if(reply==='erased')return firstReceipt;if(kind==='update')return updateProof(request,key,previous);const value=await draftPackage(request.definition,0);delete value.locale;return value;}
      secondRequest=request;await secondGate.promise;if(kind==='update')return updateProof(request,key,previous);const value=await draftPackage(request.definition,4);delete value.locale;return value;
    };
    api.createPackage=(r,k)=>invoke(r,k);api.updateContentDraft=(_p,r,k)=>invoke(r,k,writes===0?initial.metadata:firstReceipt.receipt.metadata);
    const {controller}=await snapshotController(api);if(kind==='update'){await controller.loadDraftHead(initial.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});}controller.edit(changed);const first=kind==='update'?controller.saveRevision():controller.save();while(!firstReceipt)await new Promise(resolve=>setImmediate(resolve));
    if(kind==='update'){await controller.loadRevision(retired.metadata.packageId,7);await controller.recoverUpdate();assert.equal(controller.state.revision.phase,'erased');}else{await controller.load(retired.metadata.packageId);await controller.recover();assert.equal(controller.state.phase,'saved_erased');}
    controller.edit({...changed,title:'Second distinct body'});const second=kind==='update'?controller.saveRevision():controller.save();while(!secondRequest)await new Promise(resolve=>setImmediate(resolve));const original=structuredClone(kind==='update'?controller.state.revision.original:controller.state.original);assert.notEqual(original.idempotencyKey,firstKey);firstGate.resolve();await first;
    assert.equal(kind==='update'?controller.state.revision.phase:controller.state.phase,'saving','old response must not poison the newer write');assert.deepEqual(kind==='update'?controller.state.revision.original:controller.state.original,original);assert.equal(controller.state.definition.title,'Second distinct body');secondGate.resolve();await second;assert.equal(kind==='update'?controller.state.revision.phase:controller.state.phase,kind==='update'?'saved':'saved_available');assert.equal(writes,2);assert.equal(firstRequest.definition.title,'First saved body');
  });
});

test('CAS freezes package tag key and body once while ACK preserves later local typing',async()=>{
  const head=await currentHead();const gate=deferred();let writes=0,body,tag,key,target;
  const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(p,r,k,t)=>{writes++;target=p;body=r;key=k;tag=t;await gate.promise;return updateProof(r,k,head.metadata);}});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'My submitted revision'});const saving=controller.saveRevision();const duplicate=controller.saveRevision();controller.edit({...controller.state.definition,title:'Later unsaved text'});gate.resolve();await Promise.all([saving,duplicate]);
  assert.equal(writes,1);assert.equal(target,head.metadata.packageId);assert.equal(tag,head.metadata.etag);assert.ok(key);assert.equal(body.definition.title,'My submitted revision');assert.equal(controller.state.definition.title,'Later unsaved text');assert.equal(controller.state.revision.baseline.revision,2);assert.equal(controller.state.revision.dirty,true);assert.equal(controller.state.revision.phase,'saved');
});

test('412 preserves local edits and frozen baseline until explicit current-head adoption',async()=>{
  const first=await currentHead();let head=first,writes=0;const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async()=>{writes++;throw new ApiError('conflict','Stale draft tag',412);}});
  await controller.loadDraftHead(first.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'Keep my conflicting text'});await controller.saveRevision();assert.equal(controller.state.revision.phase,'conflict');assert.equal(controller.state.definition.title,'Keep my conflicting text');assert.equal(controller.state.revision.baseline.etag,first.metadata.etag);await controller.saveRevision();assert.equal(writes,1);
  head=await currentHead({...first.snapshot.definition,title:'Other editor committed'},3);await controller.loadDraftHead(head.metadata.packageId);assert.equal(controller.state.definition.title,'Keep my conflicting text');assert.equal(controller.state.revision.baseline.revision,1);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});assert.equal(controller.state.definition.title,'Other editor committed');assert.equal(controller.state.revision.baseline.revision,3);
});

test('unknown CAS cannot be resolved by head or history and blocks both kinds of new write',async()=>{
  const head=await currentHead();let writes=0,creates=0,request,key;let located=false;const next=await currentHead({...head.snapshot.definition,title:'Mine'},2);
  const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_p,r,k)=>{writes++;request=r;key=k;throw Error('COMMIT response unknown');},createPackage:async()=>{creates++;throw Error('must not create');},readContentDraftRevision:async()=>next.snapshot,readContentDraftUpdate:async q=>{assert.equal(q.requestFingerprint,await contentDraftUpdateFingerprint(head.metadata.packageId,head.metadata.etag,request));return located?updateProof(request,key,head.metadata):{kind:'not_located',resultIsNoncommitProof:false};}});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'Mine'});await controller.saveRevision();await controller.loadDraftHead(head.metadata.packageId);await controller.loadRevision(head.metadata.packageId,2);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});await controller.recoverUpdate();await controller.saveRevision();await controller.save();assert.equal(controller.state.revision.phase,'unknown');assert.equal(writes,1);assert.equal(creates,0);
  controller.edit({...controller.state.definition,title:'Later text'});located=true;await controller.recoverUpdate();assert.equal(controller.state.revision.phase,'saved');assert.equal(controller.state.definition.title,'Later text');assert.equal(controller.state.revision.dirty,true);
});

test('same-hash erased history retires bodies without inventing the unknown CAS receipt',async()=>{
  const head=await currentHead();let request,key,writes=0;const changed={...head.snapshot.definition,title:'Changed'};const other=await currentHead(changed,7,4);const erased={availability:'erased',erasureScope:'owner_body_hash',metadata:other.metadata,erasedAt:'2026-10-31T04:00:00.000000Z'};
  const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_p,r,k)=>{request=r;key=k;writes++;throw Error('unknown');},readContentDraftRevision:async()=>erased,readContentDraftUpdate:async()=>updateProof(request,key,head.metadata,true)});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit(changed);await controller.saveRevision();await controller.loadRevision(other.metadata.packageId,7);assert.equal(controller.state.revision.phase,'unknown');assert.equal(controller.state.revision.receipt,null);assert.equal(controller.state.definition,null);controller.edit({...changed,title:'Different'});await controller.saveRevision();assert.equal(writes,1);
  await controller.recoverUpdate();assert.equal(controller.state.revision.phase,'erased');assert.equal(controller.state.revision.receipt.metadata.packageId,head.metadata.packageId);
});

test('explicitly loading another original snapshot clears the former CAS write target',async()=>{
  const head=await currentHead();const value=await draftPackage({...head.snapshot.definition,title:'Different package'},4);delete value.locale;
  const {controller}=await snapshotController({contentDraftHead:async()=>head,contentPackage:async()=>({availability:'available',package:value,locale:'en-US'})});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});await controller.load(value.packageId);controller.useLoaded({discard:controller.captureDiscardBoundary('original')});assert.equal(controller.state.definition.title,'Different package');assert.equal(controller.state.revision.baseline,null);
});

test('reading an old creation receipt cannot make an independent current revision its erase descendant',async()=>{
  let created,key;const second=await currentHead({...draftFixture('ContentDraftPackage').definition,title:'Independent revision'},3,6);
  const initial=await currentHead();const erased={availability:'erased',erasureScope:'owner_body_hash',metadata:initial.metadata,erasedAt:'2026-10-31T04:00:00.000000Z'};
  const {controller}=await snapshotController({createPackage:async(r,k)=>{created=r;key=k;const value=await draftPackage(r.definition,0);delete value.locale;return value;},readContentPackageCreation:async()=>proof(created,key),readContentDraftRevision:async q=>q.packageId===second.metadata.packageId?second.snapshot:erased});
  await controller.save();await controller.loadRevision(second.metadata.packageId,3);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});await controller.recover();await controller.loadRevision(initial.metadata.packageId,1);assert.equal(controller.state.definition.title,'Independent revision');
});

test('pasting the same update read reference retains its locally frozen strong tag and content binding',async()=>{
  const head=await currentHead();let request,key,reads=0;const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_p,r,k)=>{request=r;key=k;throw Error('unknown');},readContentDraftUpdate:async()=>{reads++;return updateProof(request,key,head.metadata,true);}});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'Mine'});await controller.saveRevision();const {ifMatch,...wireRef}=controller.state.revision.original;await controller.recoverUpdate(wireRef);assert.equal(reads,1);assert.equal(controller.state.revision.phase,'erased');assert.equal(controller.state.definition,null);assert.equal(controller.state.revision.original.ifMatch,ifMatch);
});

test('a same-hash erasure during an in-flight CAS keeps late ACKs bodyless and preserves its own terminal receipt',async()=>{
  const head=await currentHead();const gate=deferred();let request,key;const changed={...head.snapshot.definition,title:'My update'};const other=await currentHead(changed,5,4);const erased={availability:'erased',erasureScope:'owner_body_hash',metadata:other.metadata,erasedAt:'2026-10-31T04:00:00.000000Z'};
  const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_p,r,k)=>{request=r;key=k;await gate.promise;return updateProof(r,k,head.metadata);},readContentDraftRevision:async()=>erased,readContentDraftUpdate:async()=>updateProof(request,key,head.metadata,true)});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit(changed);const saving=controller.saveRevision();while(!request)await new Promise(resolve=>setImmediate(resolve));await controller.loadRevision(other.metadata.packageId,5);assert.equal(controller.state.revision.phase,'unknown');assert.equal(controller.state.definition,null);await controller.recoverUpdate();const receipt=structuredClone(controller.state.revision.receipt);assert.equal(controller.state.revision.phase,'erased');gate.resolve();await saving;assert.equal(controller.state.revision.phase,'erased');assert.deepEqual(controller.state.revision.receipt,receipt);assert.equal(controller.state.revision.snapshot.availability,'erased');assert.equal(controller.state.definition,null);
});

test('switching credentials disposes an in-flight update before a late ACK can adopt a revision',async()=>{
  const head=await currentHead();const gate=deferred();let request;const {controller,session}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_p,r,k)=>{request=r;await gate.promise;return updateProof(r,k,head.metadata);}});
  await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'Old author'});const saving=controller.saveRevision();while(!request)await new Promise(resolve=>setImmediate(resolve));session.switchSession({principalId:'replacement',sessionEpoch:2,accessToken:'new'});gate.resolve();await saving;assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.revision.phase,'disposed');assert.equal(controller.state.revision.original,null);assert.equal(controller.state.revision.receipt,null);assert.equal(controller.state.definition,null);
});

test('revision input and preview navigation remain bounded without guessing paired ports',async()=>{
  const {parseRevisionInput}=await import('../src/authoring.ts');for(const value of ['', '0','-1','01','1.2','1e3',' 2','9007199254740992'])assert.equal(parseRevisionInput(value),null);assert.equal(parseRevisionInput('1'),1);assert.equal(parseRevisionInput(String(Number.MAX_SAFE_INTEGER)),Number.MAX_SAFE_INTEGER);
  const {playerPreviewHref}=await import('../src/studio-navigation.ts');assert.equal(playerPreviewHref(false),undefined);assert.equal(playerPreviewHref(true),'/_dreamecho/development/open-player-preview');
});

test('an unknown new-package creation also blocks CAS and exhausted revisions never rekey automatically',async()=>{
  const head=await currentHead();let updates=0;const first=await snapshotController({contentDraftHead:async()=>head,createPackage:async()=>{throw Error('unknown creation');},updateContentDraft:async()=>{updates++;throw Error('must not update');}});
  await first.controller.loadDraftHead(head.metadata.packageId);first.controller.useLoadedRevision({discard:first.controller.captureDiscardBoundary('revision')});first.controller.edit({...first.controller.state.definition,title:'New copied package'});await first.controller.save();await first.controller.saveRevision();assert.equal(updates,0);assert.equal(first.controller.state.phase,'unknown');
  const max=await currentHead(head.snapshot.definition,Number.MAX_SAFE_INTEGER);let calls=0;const second=await snapshotController({contentDraftHead:async()=>max,updateContentDraft:async()=>{calls++;throw new ApiError('exhausted','Revision exhausted',409);}});await second.controller.loadDraftHead(max.metadata.packageId);second.controller.useLoadedRevision({discard:second.controller.captureDiscardBoundary('revision')});second.controller.edit({...second.controller.state.definition,title:'Local text retained'});await second.controller.saveRevision();await second.controller.saveRevision();assert.equal(calls,1);assert.equal(second.controller.state.revision.phase,'exhausted');assert.equal(second.controller.state.revision.receipt,null);assert.equal(second.controller.state.definition.title,'Local text retained');
});

test('draft snapshot save freezes one original and preserves edits made while its ACK is pending',async()=>{
  const gate=deferred();let writes=0;const requests=[];const keys=[];
  const {controller}=await snapshotController({createPackage:async(request,key)=>{writes++;requests.push(structuredClone(request));keys.push(key);if(writes===1)await gate.promise;const value=await draftPackage(request.definition,writes);delete value.locale;return value;}});
  const saving=controller.save();const duplicate=controller.save();controller.edit({...controller.state.definition,title:'Later local edit'});gate.resolve();await Promise.all([saving,duplicate]);
  assert.equal(writes,1);assert.equal(requests[0].definition.title,'sample');assert.equal(controller.state.definition.title,'Later local edit');assert.equal(controller.state.dirty,true);assert.equal(controller.state.phase,'saved_available');
  await controller.save();assert.equal(writes,2);assert.notEqual(keys[0],keys[1]);assert.equal(requests[1].definition.title,'Later local edit');assert.equal(controller.state.dirty,false);
});

test('unknown draft creation only inspects the frozen original and not-located never admits another write',async()=>{
  let writes=0,reads=0,original,originalKey;let located=false;
  const {controller}=await snapshotController({createPackage:async(request,key)=>{writes++;original=request;originalKey=key;throw Error('COMMIT reply lost');},readContentPackageCreation:async query=>{reads++;assert.equal(query.idempotencyKey,originalKey);assert.equal(query.requestFingerprint,await contentPackageRequestFingerprint(original));return located?proof(original,originalKey):{kind:'not_located',resultIsNoncommitProof:false};}});
  await controller.save();assert.equal(controller.state.phase,'unknown');await controller.recover();await controller.save();assert.equal(writes,1);assert.equal(reads,1);assert.equal(controller.state.phase,'unknown');
  controller.edit({...controller.state.definition,title:'Unsaved after unknown'});located=true;await controller.recover();assert.equal(controller.state.phase,'saved_available');assert.equal(controller.state.definition.title,'Unsaved after unknown');assert.equal(controller.state.dirty,true);assert.equal(writes,1);
});

test('erased original proof retires cached bodies and prevents late available GET from resurrecting them',async()=>{
  const gate=deferred();const initial=draftFixture('ContentDraftPackage').definition;
  let writes=0;
  const {controller,session}=await snapshotController({createPackage:async(request,key)=>{writes++;return proof(request,key,0,true);},contentPackage:async()=>gate.promise});
  const saving=controller.save();
  const load=controller.load('de_package_'+String(0).padStart(26,'0'));
  await saving;assert.equal(controller.state.phase,'saved_erased');assert.equal(controller.state.definition,null);assert.equal(controller.state.snapshot.availability,'erased');
  const value=await draftPackage(initial,0);delete value.locale;gate.resolve({availability:'available',package:value,locale:'en-US'});await load;
  assert.equal(controller.state.definition,null);assert.equal(controller.state.snapshot.availability,'erased');assert.equal(controller.state.loaded,null);await controller.save();assert.equal(writes,1);
  session.switchSession({principalId:'other',sessionEpoch:2,accessToken:'replacement'});assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.original,null);assert.equal(controller.state.snapshot,null);
});

test('loading an original definition never overwrites a newer local edit without explicit use',async()=>{
  const gate=deferred();const {controller}=await snapshotController({contentPackage:async()=>gate.promise});
  const loading=controller.load('de_package_'+String(0).padStart(26,'0'));controller.edit({...controller.state.definition,title:'Keep my typing'});gate.resolve(draftFixture('ContentDraftAvailableSnapshot'));await loading;
  assert.equal(controller.state.definition.title,'Keep my typing');assert.equal(controller.state.loaded.availability,'available');controller.useLoaded({discard:controller.captureDiscardBoundary('original')});assert.equal(controller.state.definition.title,'sample');assert.equal(controller.state.dirty,false);
});

test('an unrelated erased GET cannot close an unknown original save or permit another write',async()=>{
  let writes=0;const other={definition:{...draftFixture('ContentDraftPackage').definition,title:'Another snapshot'},locale:'en-US'};
  const erased=(await proof(other,'other_original_key',4,true)).snapshot;
  const {controller}=await snapshotController({createPackage:async()=>{writes++;throw Error('unknown original');},contentPackage:async()=>erased});
  await controller.save();await controller.load(erased.metadata.packageId);assert.equal(controller.state.phase,'unknown');await controller.save();assert.equal(writes,1);assert.equal(controller.state.definition.title,'sample');
});

test('same-reference inspection retains original hash binding and erasure purges its unsaved body',async()=>{
  let request,key;const {controller}=await snapshotController({createPackage:async(r,k)=>{request=r;key=k;throw Error('lost ACK');},readContentPackageCreation:async()=>proof(request,key,0,true)});
  await controller.save();await controller.recover({...controller.state.original});assert.equal(controller.state.phase,'saved_erased');assert.equal(controller.state.definition,null);
});

test('suppressed new content has no old receipt and another key cannot resend the unchanged body',async()=>{
  let writes=0;const {controller}=await snapshotController({createPackage:async()=>{writes++;throw new ApiError('suppressed','Content suppressed',422);}});
  await controller.save();assert.equal(controller.state.phase,'suppressed');assert.equal(controller.state.receipt,null);await controller.save();assert.equal(writes,1);
});

test('draft request 403 preserves private edits and original reference while 401 disposes both',async()=>{
  let status=403;const studio=await studioSession({baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json({},{status})});studio.connect({principalId:'author',sessionEpoch:1,accessToken:'author-token'});
  const controller=studio.drafts;controller.edit({...controller.state.definition,title:'Private author text'});await controller.save();
  assert.equal(controller.state.phase,'unknown');assert.equal(controller.state.definition.title,'Private author text');assert.ok(controller.state.original);assert.equal(studio.state.connected,true);
  status=401;await controller.recover();assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.definition,null);assert.equal(controller.state.original,null);assert.equal(studio.state.connected,false);assert.notEqual(studio.drafts,controller);
});

test('late original draft ACK cannot populate a replacement author session',async()=>{
  const gate=deferred();let body;
  const studio=await studioSession({baseUrl:'http://127.0.0.1:8081',fetch:async(_url,init)=>{body=JSON.parse(init.body);await gate.promise;const value=await draftPackage(body.definition);delete value.locale;return Response.json(value,{status:201});}});
  studio.connect({principalId:'author-one',sessionEpoch:1,accessToken:'old'});const previous=studio.drafts;previous.edit({...previous.state.definition,title:'Private old author'});const saving=previous.save();
  while(!body)await new Promise(resolve=>setImmediate(resolve));studio.connect({principalId:'author-two',sessionEpoch:2,accessToken:'replacement'});gate.resolve();await saving;
  assert.equal(previous.state.phase,'disposed');assert.equal(previous.state.definition,null);assert.equal(previous.state.original,null);assert.notEqual(studio.drafts.state.definition.title,'Private old author');assert.equal(studio.drafts.state.snapshot,null);
});

test('reference-free starter manifests have real empty payload hashes and cue rehearsal is never in its body',async()=>{
  const {newSnapshotDefinition}=await import('../src/authoring.ts');const definition=newSnapshotDefinition();
  assert.equal(definition.sourceManifest.manifestHash,await jsonFingerprint({sources:[],governanceRevision:definition.sourceManifest.governanceRevision}));
  assert.equal(definition.assetManifest.manifestVersion,await jsonFingerprint({assets:[],governanceRevision:definition.assetManifest.governanceRevision}));
  assert.equal(Object.hasOwn(definition,'orderedCues'),false);assert.equal(Object.hasOwn(definition,'cues'),false);assert.equal(definition.scenes[0].decisionPoints.length,0);
});

test('erasing an independently loaded former snapshot cannot discard a different loaded definition',async()=>{
  const first={definition:{...draftFixture('ContentDraftPackage').definition,title:'First independent draft'},locale:'en-US'};
  const second={definition:{...first.definition,title:'Second independent draft'},locale:'en-US'};
  const firstProof=await proof(first,'first_original_key',5);const secondProof=await proof(second,'second_original_key',6);let eraseFirst=false;
  const {controller}=await snapshotController({contentPackage:async id=>id===secondProof.receipt.metadata.packageId?secondProof.snapshot:eraseFirst?(await proof(first,'first_original_key',5,true)).snapshot:firstProof.snapshot});
  await controller.load(firstProof.receipt.metadata.packageId);controller.useLoaded({discard:controller.captureDiscardBoundary('original')});await controller.load(secondProof.receipt.metadata.packageId);controller.useLoaded({discard:controller.captureDiscardBoundary('original')});eraseFirst=true;await controller.load(firstProof.receipt.metadata.packageId);
  assert.equal(controller.state.definition.title,'Second independent draft');assert.equal(controller.state.snapshot.package.packageId,secondProof.receipt.metadata.packageId);assert.equal(controller.state.loaded.availability,'erased');
});

test('same-hash erasure of another package retires bodies but cannot prove an unknown original committed',async()=>{
  const request={definition:draftFixture('ContentDraftPackage').definition,locale:'en-US'};const erased=(await proof(request,'other_original_key',4,true)).snapshot;let writes=0;
  const {controller}=await snapshotController({createPackage:async()=>{writes++;throw Error('original outcome unknown');},contentPackage:async()=>erased});
  await controller.save();const original=controller.state.original;await controller.load(erased.metadata.packageId);
  assert.equal(controller.state.phase,'unknown');assert.equal(controller.state.receipt,null);assert.equal(controller.state.definition,null);assert.deepEqual(controller.state.original,original);assert.equal(controller.state.snapshot,null);
  controller.edit({...request.definition,title:'Another local definition'});await controller.save();assert.equal(writes,1);
});

test('same-hash erasure during dispatch stays recoverable and a late ACK cannot revive a retired body',async()=>{
  const gate=deferred();let request,key,writes=0;const initial=draftFixture('ContentDraftPackage').definition;const erased=(await proof({definition:initial,locale:'en-US'},'other_original_key',4,true)).snapshot;
  const {controller}=await snapshotController({createPackage:async(r,k)=>{writes++;request=r;key=k;await gate.promise;const value=await draftPackage(r.definition,0);delete value.locale;return value;},contentPackage:async()=>erased,readContentPackageCreation:async()=>proof(request,key,0,true)});
  const saving=controller.save();while(!request)await new Promise(resolve=>setImmediate(resolve));await controller.load(erased.metadata.packageId);assert.equal(controller.state.phase,'unknown');assert.equal(controller.state.definition,null);
  gate.resolve();await saving;assert.equal(controller.state.phase,'unknown');assert.equal(controller.state.definition,null);assert.equal(controller.state.snapshot,null);
  await controller.recover();assert.equal(controller.state.phase,'saved_erased');assert.equal(controller.state.receipt.metadata.packageId,'de_package_'+String(0).padStart(26,'0'));assert.equal(controller.state.definition,null);assert.equal(writes,1);
});

test('pre-dispatch retired content reaches suppression without an uninspectable saving state',async()=>{
  const initial=draftFixture('ContentDraftPackage').definition;const erased=(await proof({definition:initial,locale:'en-US'},'other_original_key',4,true)).snapshot;let writes=0;
  const {controller}=await snapshotController({createPackage:async()=>{writes++;throw Error('must not dispatch');},contentPackage:async()=>erased});
  await controller.load(erased.metadata.packageId);controller.edit(initial);await controller.save();assert.equal(writes,0);assert.equal(controller.state.phase,'suppressed');assert.equal(controller.state.original,null);assert.equal(controller.state.receipt,null);
});

test('original draft metadata from an ACK and the complete located receipt cannot change on later reads',async()=>{
  let request,key,reply;const {controller}=await snapshotController({createPackage:async(r,k)=>{request=r;key=k;const value=await draftPackage(r.definition,0);delete value.locale;return value;},readContentPackageCreation:async()=>reply});
  await controller.save();reply=await proof(request,key,1);reply.receipt.operationId='de_operation_'+String(0).padStart(26,'0');await controller.recover();assert.equal(controller.state.snapshot.package.packageId,'de_package_'+String(0).padStart(26,'0'));assert.equal(controller.state.receipt,null);
  reply=await proof(request,key,0);await controller.recover();const receipt=structuredClone(controller.state.receipt);reply=structuredClone(reply);reply.receipt.createdAt='2026-10-31T01:00:01.000000Z';await controller.recover();assert.deepEqual(controller.state.receipt,receipt);
});

test('a located erased original stays terminal when a later conflicting ACK finally arrives',async()=>{
  const gate=deferred();let request,key;const {controller}=await snapshotController({createPackage:async(r,k)=>{request=r;key=k;await gate.promise;const value=await draftPackage(r.definition,1);delete value.locale;return value;},contentPackage:async()=> (await proof(request,'other_original_key',4,true)).snapshot,readContentPackageCreation:async()=>proof(request,key,0,true)});
  const saving=controller.save();while(!request)await new Promise(resolve=>setImmediate(resolve));await controller.load('de_package_'+String(4).padStart(26,'0'));await controller.recover();const receipt=structuredClone(controller.state.receipt);assert.equal(controller.state.phase,'saved_erased');gate.resolve();await saving;assert.equal(controller.state.phase,'saved_erased');assert.deepEqual(controller.state.receipt,receipt);assert.equal(controller.state.definition,null);
});
test('original public content draft validates without private data or remote assets',()=>{
  assert.deepEqual(validateDraft(previewDefinition),[]);
});
test('scene references and duplicate identities fail before a draft can be submitted',()=>{
  const definition=structuredClone(previewDefinition);
  definition.scenes[0].characterIds=['unknown'];
  definition.characters.push({...definition.characters[0]});
  const issues=validateDraft(definition);
  assert.ok(issues.some(issue=>issue.code==='missing_character'));
  assert.ok(issues.some(issue=>issue.code==='duplicate_character'));
});
test('cue editor rejects executable fields, unapproved assets and broken actor references',()=>{
  const {plan}=makePreview();
  assert.deepEqual(validateCueDraft(plan.orderedCues,previewDefinition),[]);
  const bad=[{...plan.orderedCues[1],speakerCharacterId:'private-unknown',script:'alert(1)'}];
  const issues=validateCueDraft(bad,previewDefinition);
  assert.ok(issues.some(issue=>issue.code==='unsupported_field'));
  assert.ok(issues.some(issue=>issue.code==='missing_character'));
  assert.ok(validateCueDraft([{cueId:'bad',sequence:0,startOffsetMs:0,durationMs:0,type:'background',asset:{url:'https://untrusted.invalid'},fit:'cover'}],previewDefinition).length>0);
});

async function studioSession(network){
  const url=new URL('../src/session.ts',import.meta.url);assert.equal(existsSync(url),true,'Studio session lifecycle must own render generation and network invalidation');const {StudioSession}=await import(url);return new StudioSession(network);
}
test('Studio 401 invalidates credentials and changes the render key that clears drafts, proofs and account inputs',async()=>{
  const studio=await studioSession({baseUrl:'http://localhost:5174',fetch:async()=>Response.json({},{status:401})});studio.connect({principalId:'a',sessionEpoch:1,accessToken:'token'});const generation=studio.state.generation;let changes=0;const release=studio.subscribe(()=>{changes++;});
  await assert.rejects(studio.api.wallet());assert.equal(studio.state.connected,false);assert.equal(studio.state.generation,generation+1);assert.match(studio.state.message,/session.*expired/i);assert.throws(()=>studio.session.capture());assert.equal(changes,1);release();
});
test('Studio 403 preserves owner resources and old-session 401 cannot clear replacement owner',async()=>{
  let finish;let status=403;const studio=await studioSession({baseUrl:'http://localhost:5174',fetch:async()=>status===403?Response.json({},{status:403}):await new Promise(resolve=>{finish=resolve;})});const credentials={principalId:'a',sessionEpoch:1,accessToken:'old'};studio.connect(credentials);const generation=studio.state.generation;
  await assert.rejects(studio.api.wallet());assert.equal(studio.state.connected,true);assert.equal(studio.state.generation,generation);
  status=401;const pending=studio.api.wallet();studio.connect({...credentials,accessToken:'replacement'});const replacement=studio.session.capture();const next=studio.state.generation;finish(Response.json({},{status:401}));await assert.rejects(pending);assert.equal(studio.session.capture(),replacement);assert.equal(studio.state.generation,next);assert.equal(studio.state.connected,true);studio.disconnect();
});


test('character library unknown create freezes original and recovery never replays the write',async()=>{
 const {CharacterLibrary}=await import('../src/character-library.ts');const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});
 let writes=0,reads=0;let query;const controller=new CharacterLibrary(session,{createCharacterAsset:async()=>{writes++;throw new ApiError('unavailable','lost response',503);},readCharacterAssetOriginal:async q=>{reads++;query=q;return{kind:'not_located',resultIsNoncommitProof:false};}},{newKey:()=> 'character_create_key_0001'});
 controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));await controller.save();assert.equal(controller.state.phase,'unknown');const original=controller.state.original;assert.ok(original?.requestFingerprint);await controller.save();controller.newCharacter();assert.deepEqual(controller.state.original,original);await controller.recover();assert.equal(controller.state.phase,'unknown');assert.equal(writes,1);assert.equal(reads,1);assert.deepEqual(query,original);
});

test('character library session switch clears bodies and late catalog reads cannot repopulate them',async()=>{
 const {CharacterLibrary}=await import('../src/character-library.ts');const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});const wait=deferred();const controller=new CharacterLibrary(session,{listCharacterAssets:async()=>{await wait.promise;return draftFixture('CharacterAssetList');}});controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));const reading=controller.search();await Promise.resolve();session.switchSession({principalId:'other',sessionEpoch:2,accessToken:'other-token'});wait.resolve();await reading;assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.definition,null);assert.equal(controller.state.page,null);assert.equal(controller.state.original,null);
});

async function librarySnapshot(definition=draftFixture('CharacterAssetDefinition'),options={}){
 const {characterAssetEntityTag}=await import('../../../packages/dreamecho-ui/src/fingerprint.ts');const revision=options.revision??1;const metadata={characterAssetId:options.id??'de_characterasset_11111111111111111111111111',revision,contentHash:await jsonFingerprint(definition),status:options.status??'active',createdAt:options.createdAt??`2026-10-31T04:${String(revision-1).padStart(2,'0')}:00Z`};metadata.etag=await characterAssetEntityTag(metadata);return options.erased?{availability:'erased',metadata,erasedAt:'2026-10-31T05:00:00Z'}:{availability:'available',metadata,definition:structuredClone(definition)};
}
async function libraryProof(kind,definition,key,previous=null,options={}){
 const fp=await import('../../../packages/dreamecho-ui/src/fingerprint.ts');const snapshot=await librarySnapshot(definition,{...options,id:previous?.characterAssetId??options.id,revision:previous?previous.revision+1:1,status:kind==='character.archive'?'archived':'active'});const requestFingerprint=kind==='character.create'?await fp.characterAssetCreateFingerprint({definition}):kind==='character.update'?await fp.characterAssetUpdateFingerprint(previous.characterAssetId,previous.etag,{definition}):await fp.characterAssetArchiveFingerprint(previous.characterAssetId,previous.etag,{reason:'owner_requested'});return{kind:'located',receipt:{operationId:'de_operation_'+String(snapshot.metadata.revision).padStart(26,'0'),operationType:kind,targetId:previous?.characterAssetId??'character-assets',idempotencyKey:key,requestFingerprint,previousMetadata:previous,metadata:snapshot.metadata,createdAt:snapshot.metadata.createdAt},snapshot};
}
async function libraryController(api={}){
 const {CharacterLibrary}=await import('../src/character-library.ts');const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});let keys=0;return{session,controller:new CharacterLibrary(session,api,{newKey:()=>`character_operation_key_${String(++keys).padStart(4,'0')}`})};
}
test('character library create owns double-click admission and a late receipt preserves newer local edits',async()=>{
 const gate=deferred();let writes=0,body,key;const {controller}=await libraryController({createCharacterAsset:async(request,k)=>{writes++;body=request;key=k;await gate.promise;return libraryProof('character.create',request.definition,k);}});controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));const saving=controller.save();await controller.save();while(!body)await new Promise(resolve=>setImmediate(resolve));assert.equal(writes,1);controller.edit({...body.definition,displayName:'Later local name'});gate.resolve();await saving;assert.equal(controller.state.phase,'saved');assert.equal(controller.state.definition.displayName,'Later local name');assert.equal(controller.state.snapshot.definition.displayName,'Mira');assert.equal(controller.state.original.idempotencyKey,key);assert.equal(controller.state.dirty,true);assert.equal(controller.pick(),null);assert.equal(Object.isFrozen(controller.state.definition.tags),true);
});
test('character library a CAS conflict requires explicit loaded-baseline adoption and preserves local text',async()=>{
 const first=await librarySnapshot(),second=await librarySnapshot({...first.definition,displayName:'Other device'},{revision:2});let head=first,writes=0;const {controller}=await libraryController({getCharacterAssetHead:async()=>({metadata:head.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:head}),updateCharacterAsset:async()=>{writes++;throw new ApiError('conflict','stale tag',412);}});await controller.open(first.metadata.characterAssetId);controller.edit({...first.definition,displayName:'My local edit'});await controller.save();assert.equal(controller.state.phase,'conflict');await controller.save();assert.equal(writes,1);head=second;await controller.open(first.metadata.characterAssetId);assert.equal(controller.state.definition.displayName,'My local edit');assert.equal(controller.state.baseline.revision,1);assert.equal(controller.state.loaded.metadata.revision,2);controller.useLoaded({discard:controller.captureDiscardBoundary('loaded')});assert.equal(controller.state.definition.displayName,'Other device');assert.equal(controller.state.baseline.revision,2);
});
test('character library latest search response wins without overwriting an independent editor',async()=>{
 const gate=deferred();const snap=await librarySnapshot();const item={metadata:snap.metadata,displayName:snap.definition.displayName,publicDescription:snap.definition.publicDescription,tags:snap.definition.tags};const {controller}=await libraryController({listCharacterAssets:async q=>q.search==='slow'?(await gate.promise,{items:[item],watermark:1,nextCursor:null}):{items:[],watermark:2,nextCursor:null}});controller.newCharacter();controller.edit(snap.definition);const first=controller.search({search:'slow'});await controller.search({search:'fast'});gate.resolve();await first;assert.equal(controller.state.query.search,'fast');assert.equal(controller.state.page.watermark,2);assert.equal(controller.state.page.items.length,0);assert.equal(controller.state.definition.displayName,'Mira');assert.equal(controller.state.searching,false);
});
test('character library an invalid acknowledged body stays unknown and cannot start another operation',async()=>{
 let writes=0;const {controller}=await libraryController({createCharacterAsset:async(request,key)=>{writes++;return libraryProof('character.create',{...request.definition,displayName:'Unrequested actor'},key);}});controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));await controller.save();assert.equal(controller.state.phase,'unknown');await controller.save();controller.newCharacter();assert.equal(writes,1);assert.equal(controller.state.original.operationType,'character.create');assert.equal(controller.state.receipt,null);
});

test('character library archive retains readable bodies and never retires an active same-body asset',async()=>{
 const first=await librarySnapshot();const other=await librarySnapshot(first.definition,{id:'de_characterasset_22222222222222222222222222'});let writes=0;const {controller}=await libraryController({getCharacterAssetHead:async id=>{const snapshot=id===first.metadata.characterAssetId?first:other;return{metadata:snapshot.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot};},archiveCharacterAsset:async(_id,_request,key,tag)=>{writes++;assert.equal(tag,first.metadata.etag);return libraryProof('character.archive',first.definition,key,first.metadata);}});await controller.open(first.metadata.characterAssetId);await controller.archive();assert.equal(writes,1);assert.equal(controller.state.baseline.revision,2);assert.equal(controller.state.baseline.status,'archived');assert.equal(controller.state.definition.displayName,'Mira');assert.equal(controller.state.snapshot.availability,'available');assert.equal(controller.pick(),null);await controller.open(other.metadata.characterAssetId);assert.equal(controller.pick().metadata.characterAssetId,other.metadata.characterAssetId);
});

test('character library known archived heads cannot be reactivated by selecting an old active revision',async()=>{
 const first=await librarySnapshot(),archived=await librarySnapshot(first.definition,{revision:2,status:'archived'});let writes=0;const {controller}=await libraryController({getCharacterAssetHead:async()=>({metadata:archived.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:archived}),readCharacterAssetRevision:async()=>first,updateCharacterAsset:async()=>{writes++;throw Error('must not send');}});await controller.open(first.metadata.characterAssetId);await controller.loadRevision(first.metadata.characterAssetId,1);controller.useLoaded({discard:controller.captureDiscardBoundary('loaded')});assert.equal(controller.state.definition.displayName,'Mira');assert.equal(controller.pick(),null);controller.edit({...first.definition,displayName:'Reactivated old version'});await controller.save();assert.equal(writes,0);assert.notEqual(controller.state.phase,'unknown');
});

test('character library original recovery preserves later edits and never substitutes the latest head',async()=>{
 let request,key,writes=0;const {controller}=await libraryController({createCharacterAsset:async(r,k)=>{writes++;request=r;key=k;throw Error('lost ACK');},readCharacterAssetOriginal:async()=>libraryProof('character.create',request.definition,key),getCharacterAssetHead:async()=>{throw Error('recovery must not read latest');}});controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));await controller.save();controller.edit({...request.definition,displayName:'Independent later text'});await controller.recover();assert.equal(controller.state.phase,'saved');assert.equal(controller.state.definition.displayName,'Independent later text');assert.equal(controller.state.snapshot.definition.displayName,'Mira');assert.equal(controller.state.dirty,true);assert.equal(writes,1);
});

test('character library a read flight prevents changing targets or starting another write while typing stays local',async()=>{
 const first=await librarySnapshot();const gate=deferred();let writes=0;const {controller}=await libraryController({getCharacterAssetHead:async()=>{await gate.promise;return{metadata:first.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:first};},createCharacterAsset:async()=>{writes++;throw Error('must not send');}});controller.newCharacter();controller.edit(first.definition);const reading=controller.open(first.metadata.characterAssetId);controller.newCharacter();controller.edit({...first.definition,displayName:'Typing during a read'});await controller.save();gate.resolve();await reading;assert.equal(writes,0);assert.equal(controller.state.definition.displayName,'Typing during a read');assert.equal(controller.state.baseline,null);assert.equal(controller.state.loaded.metadata.characterAssetId,first.metadata.characterAssetId);controller.useLoaded({discard:controller.captureDiscardBoundary('loaded')});assert.equal(controller.state.definition.displayName,'Mira');
});

test('character library a source erasure removes cached same-body pages without reviving from a late available read',async()=>{
 const first=await librarySnapshot(),erased=await librarySnapshot(first.definition,{erased:true});let reply=first;const {controller}=await libraryController({getCharacterAssetHead:async()=>({metadata:reply.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:reply}),listCharacterAssets:async()=>({items:[{metadata:first.metadata,displayName:first.definition.displayName,publicDescription:first.definition.publicDescription,tags:first.definition.tags}],watermark:1,nextCursor:null})});await controller.open(first.metadata.characterAssetId);await controller.search();reply=erased;await controller.open(first.metadata.characterAssetId);assert.equal(controller.state.definition,null);assert.equal(controller.state.page.items.length,0);reply=first;await controller.open(first.metadata.characterAssetId);assert.equal(controller.state.definition,null);assert.equal(controller.pick(),null);
});

test('character library wrong-role denial preserves a draft while identity expiry disposes it',async()=>{
 for(const status of [403,401]){const {controller,session}=await libraryController({createCharacterAsset:async()=>{throw new ApiError(status===401?'authentication':'forbidden','denied',status);}});controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));await controller.save();if(status===401){assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.definition,null);assert.throws(()=>session.capture());}else{assert.equal(controller.state.phase,'rejected');assert.equal(controller.state.definition.displayName,'Mira');assert.equal(session.capture().principalId,'author');}}
});

test('character library a committed erased proof clears an exact later copy without discarding different local edits',async()=>{
 for(const same of [true,false]){const gate=deferred();let sent,key;const definition=draftFixture('CharacterAssetDefinition');const {controller}=await libraryController({createCharacterAsset:async(request,k)=>{sent=request;key=k;await gate.promise;return libraryProof('character.create',request.definition,k,null,{erased:true});}});controller.newCharacter();controller.edit(definition);const saving=controller.save();while(!sent)await new Promise(resolve=>setImmediate(resolve));controller.edit(same?structuredClone(definition):{...definition,displayName:'Independent new definition'});gate.resolve();await saving;assert.equal(controller.state.phase,'erased');assert.equal(controller.state.original.idempotencyKey,key);assert.equal(controller.state.receipt.operationType,'character.create');if(same)assert.equal(controller.state.definition,null);else assert.equal(controller.state.definition.displayName,'Independent new definition');}
});

test('character library a wrong erased original cannot retire another cached body before its request binding is checked',async()=>{
 const first=draftFixture('CharacterAssetDefinition'),other={...first,displayName:'Other cached private character'},snapshot=await librarySnapshot(other,{id:'de_characterasset_22222222222222222222222222'});let request,key;const {controller}=await libraryController({listCharacterAssets:async()=>({items:[{metadata:snapshot.metadata,displayName:other.displayName,publicDescription:other.publicDescription,tags:other.tags}],watermark:1,nextCursor:null}),createCharacterAsset:async(r,k)=>{request=r;key=k;throw Error('unknown');},readCharacterAssetOriginal:async()=>{const wrong=await libraryProof('character.create',other,key,null,{erased:true});wrong.receipt.requestFingerprint=controller.state.original.requestFingerprint;return wrong;}});await controller.search();controller.newCharacter();controller.edit(first);await controller.save();await controller.recover();assert.equal(controller.state.phase,'unknown');assert.equal(controller.state.page.items.length,1);assert.equal(controller.state.page.items[0].displayName,'Other cached private character');assert.equal(controller.state.receipt,null);assert.equal(request.definition.displayName,'Mira');
});

test('character library an original query fixes the whole receipt identity including its server operation ID',async()=>{
 let reply,request,key;const {controller}=await libraryController({createCharacterAsset:async(r,k)=>{request=r;key=k;reply=await libraryProof('character.create',r.definition,k);return reply;},readCharacterAssetOriginal:async()=>reply});controller.newCharacter();controller.edit(draftFixture('CharacterAssetDefinition'));await controller.save();const known=structuredClone(controller.state.receipt),metadata=structuredClone(controller.state.baseline);controller.edit({...request.definition,displayName:'Later independent local body'});reply=structuredClone(reply);reply.receipt.operationId='de_operation_22222222222222222222222222';await controller.recover();assert.deepEqual(controller.state.receipt,known);assert.deepEqual(controller.state.baseline,metadata);assert.equal(controller.state.definition.displayName,'Later independent local body');assert.equal(controller.state.phase,'saved');assert.equal(controller.state.original.idempotencyKey,key);
});

test('character library a conflicting old query receipt cannot erase a newer saved character body',async()=>{
 let firstReply,reply;const definition=draftFixture('CharacterAssetDefinition');const {controller}=await libraryController({createCharacterAsset:async(r,k)=>{firstReply=await libraryProof('character.create',r.definition,k);return firstReply;},updateCharacterAsset:async(_id,r,k)=>libraryProof('character.update',r.definition,k,firstReply.receipt.metadata),readCharacterAssetOriginal:async()=>reply});controller.newCharacter();controller.edit(definition);await controller.save();const original=structuredClone(controller.state.original);controller.edit({...definition,displayName:'Newer saved body'});await controller.save();const baseline=structuredClone(controller.state.baseline);reply=structuredClone(firstReply);reply.receipt.operationId='de_operation_33333333333333333333333333';reply.snapshot=await librarySnapshot(controller.state.definition,{erased:true});reply.receipt.metadata=reply.snapshot.metadata;await controller.recover(original);assert.deepEqual(controller.state.baseline,baseline);assert.equal(controller.state.definition.displayName,'Newer saved body');assert.equal(controller.state.snapshot.availability,'available');assert.equal(controller.state.snapshot.definition.displayName,'Newer saved body');
});


test('world role adoption binds an exact version and removal clears scene slots without mutating the input',async()=>{
 const {adoptLibraryCharacter,removeWorldCharacter}=await import('../src/world-authoring.ts');const original=structuredClone(previewDefinition);const asset=draftFixture('CharacterAssetAvailable');const next=adoptLibraryCharacter(original,asset,'de_character_22222222222222222222222222');assert.equal(next.characters.length,original.characters.length+1);assert.equal(original.characterReferences,undefined);const reference=next.characterReferences[0];assert.equal(reference.characterAssetId,asset.metadata.characterAssetId);assert.equal(reference.revision,asset.metadata.revision);assert.equal(reference.contentHash,asset.metadata.contentHash);assert.equal(next.characters.at(-1).displayName,asset.definition.displayName);const withScene={...next,scenes:next.scenes.map(s=>({...s,characterIds:[...s.characterIds,reference.characterId]}))};const removed=removeWorldCharacter(withScene,reference.characterId);assert.ok(!removed.characters.some(c=>c.characterId===reference.characterId));assert.ok(removed.scenes.every(s=>!s.characterIds.includes(reference.characterId)));assert.equal(removed.characterReferences,undefined);assert.equal(withScene.characters.length,next.characters.length);
});

test('world role adoption refuses archived or erased roles and requires explicit replacement of existing slots',async()=>{
 const {adoptLibraryCharacter}=await import('../src/world-authoring.ts');const asset=draftFixture('CharacterAssetAvailable');for(const snapshot of [{...asset,metadata:{...asset.metadata,status:'archived'}},draftFixture('CharacterAssetErased')])assert.throws(()=>adoptLibraryCharacter(previewDefinition,snapshot,'de_character_22222222222222222222222222'));
 assert.throws(()=>adoptLibraryCharacter(previewDefinition,asset,previewDefinition.characters[0].characterId));
});

async function worldSaveSession(api){const {StudioSession}=await import('../src/session.ts');const studio=new StudioSession({baseUrl:'http://127.0.0.1:8081',fetch:async()=>{throw Error('Unexpected transport in the application component fixture');}});studio.connect({principalId:'author',sessionEpoch:1,accessToken:'author-token'});Object.assign(studio.api,api);return studio;}
test('saving the current world creates one package then updates its exact working revision',async()=>{
 let creates=0,updates=0,first;const studio=await worldSaveSession({createPackage:async request=>{creates++;const value=await draftPackage(request.definition,4);delete value.locale;first={...value,locale:request.locale};return value;},updateContentDraft:async(id,request,key,tag)=>{updates++;assert.equal(id,first.packageId);assert.equal(tag,first.etag);const previous={packageId:first.packageId,draftId:first.draftId,revision:1,contentHash:first.contentHash,etag:first.etag,locale:first.locale};return updateProof(request,key,previous);}});await studio.saveWorld();const id=studio.drafts.state.snapshot.package.packageId;studio.drafts.edit({...studio.drafts.state.definition,title:'The same world, revision two'});await studio.saveWorld();assert.equal(creates,1);assert.equal(updates,1);assert.equal(studio.drafts.state.revision.baseline.packageId,id);assert.equal(studio.drafts.state.revision.baseline.revision,2);assert.equal(studio.drafts.state.snapshot.package.revision,1);studio.disconnect();
});
test('promoting a known world creation retains local edits made while its acknowledgement was pending',async()=>{
 const gate=deferred();let original;const studio=await worldSaveSession({createPackage:async request=>{original=request;await gate.promise;const value=await draftPackage(request.definition,4);delete value.locale;return value;}});const saving=studio.saveWorld();while(!original)await new Promise(resolve=>setImmediate(resolve));studio.drafts.edit({...studio.drafts.state.definition,title:'Typed after sending revision one'});gate.resolve();await saving;assert.equal(studio.drafts.state.definition.title,'Typed after sending revision one');assert.equal(studio.drafts.state.revision.baseline.revision,1);assert.equal(studio.drafts.state.revision.snapshot.definition.title,original.definition.title);assert.equal(studio.drafts.state.revision.dirty,true);studio.disconnect();
});
test('an unknown current-world creation cannot be promoted or create another package',async()=>{
 let creates=0;const studio=await worldSaveSession({createPackage:async()=>{creates++;throw new ApiError('unavailable','lost acknowledgement',503);}});await studio.saveWorld();const original=structuredClone(studio.drafts.state.original);await studio.saveWorld();assert.equal(creates,1);assert.equal(studio.drafts.state.phase,'unknown');assert.equal(studio.drafts.promoteKnownCreationBaseline(),false);assert.equal(studio.drafts.state.revision.baseline,null);assert.deepEqual(studio.drafts.state.original,original);studio.disconnect();
});
test('a known creation from another editor selection never becomes the current-world baseline',async()=>{
 const studio=await worldSaveSession({createPackage:async request=>{const value=await draftPackage(request.definition,4);delete value.locale;return value;}});await studio.drafts.save();studio.drafts.startNewDefinition({...studio.drafts.state.definition,title:'Explicitly separate local definition'});assert.equal(studio.drafts.promoteKnownCreationBaseline(),false);assert.equal(studio.drafts.state.revision.baseline,null);assert.equal(studio.drafts.state.definition.title,'Explicitly separate local definition');studio.disconnect();
});
test('a replacement author session cannot inherit the old world creation baseline',async()=>{
 const gate=deferred();let sent;const studio=await worldSaveSession({createPackage:async request=>{sent=request;await gate.promise;const value=await draftPackage(request.definition,4);delete value.locale;return value;}});const old=studio.drafts,saving=studio.saveWorld();while(!sent)await new Promise(resolve=>setImmediate(resolve));studio.connect({principalId:'replacement',sessionEpoch:2,accessToken:'replacement-token'});gate.resolve();await saving;assert.equal(old.state.phase,'disposed');assert.equal(studio.drafts.state.revision.baseline,null);assert.equal(studio.drafts.state.snapshot,null);studio.disconnect();
});
test('new world requires explicit local discard and never bypasses unresolved operations',async()=>{
 const studio=await worldSaveSession({createPackage:async()=>{throw Error('unknown original');}});const first=studio.drafts;first.edit({...first.state.definition,title:'Private unsaved text'});assert.equal(studio.newWorld(),false);assert.equal(studio.drafts,first);assert.equal(first.state.definition.title,'Private unsaved text');assert.equal(studio.newWorld({discardUnsaved:true}),true);assert.equal(first.state.phase,'disposed');assert.notEqual(studio.drafts.state.definition.title,'Private unsaved text');studio.drafts.edit(draftFixture('ContentDraftPackage').definition);await studio.saveWorld();const unresolved=studio.drafts;assert.equal(unresolved.state.phase,'unknown');assert.equal(studio.newWorld({discardUnsaved:true}),false);assert.equal(studio.drafts,unresolved);assert.ok(unresolved.state.original);studio.disconnect();
});

test('an adopted exact library role survives current-world creation and a later same-package update',async()=>{
 const {adoptLibraryCharacter}=await import('../src/world-authoring.ts');const asset=draftFixture('CharacterAssetAvailable');let creates=0,updates=0,first,updateBody;const studio=await worldSaveSession({createPackage:async request=>{creates++;const value=await draftPackage(request.definition,4);delete value.locale;first={...value,locale:request.locale};return value;},updateContentDraft:async(id,request,key,tag)=>{updates++;updateBody=request;assert.equal(id,first.packageId);assert.equal(tag,first.etag);return updateProof(request,key,{packageId:first.packageId,draftId:first.draftId,revision:1,contentHash:first.contentHash,etag:first.etag,locale:first.locale});}});
 studio.drafts.edit(adoptLibraryCharacter(studio.drafts.state.definition,asset,'de_character_33333333333333333333333333'));await studio.saveWorld();assert.equal(creates,1);assert.equal(studio.drafts.state.revision.baseline.revision,1);const reference=structuredClone(studio.drafts.state.definition.characterReferences[0]);studio.drafts.edit({...studio.drafts.state.definition,title:'The same world with a revised synopsis'});await studio.saveWorld();assert.equal(creates,1);assert.equal(updates,1);assert.deepEqual(updateBody.definition.characterReferences,[reference]);assert.equal(studio.drafts.state.revision.baseline.packageId,first.packageId);assert.equal(studio.drafts.state.revision.baseline.revision,2);assert.notEqual(reference.characterId,reference.characterAssetId);studio.disconnect();
});

test('discard permission cannot replace a world during an acknowledged-write or active read flight',async()=>{
 for(const channel of ['write','read']){const gate=deferred();let entered=false;const head=await currentHead();const studio=await worldSaveSession(channel==='write'?{createPackage:async request=>{entered=true;await gate.promise;const value=await draftPackage(request.definition,4);delete value.locale;return value;}}:{contentDraftHead:async()=>{entered=true;await gate.promise;return head;}});const previous=studio.drafts;const pending=channel==='write'?studio.saveWorld():previous.loadDraftHead(head.metadata.packageId);while(!entered)await new Promise(resolve=>setImmediate(resolve));assert.equal(studio.newWorld({discardUnsaved:true}),false);assert.equal(studio.drafts,previous);gate.resolve();await pending;assert.notEqual(previous.state.phase,'disposed');studio.disconnect();}
});

test('an erased original creation never supplies a working world baseline',async()=>{
 const studio=await worldSaveSession({createPackage:async(request,key)=>proof(request,key,4,true)});await studio.saveWorld();assert.equal(studio.drafts.state.phase,'saved_erased');assert.equal(studio.drafts.state.definition,null);assert.equal(studio.drafts.promoteKnownCreationBaseline(),false);assert.equal(studio.drafts.state.revision.baseline,null);studio.disconnect();
});

async function worldDirectory(api,options={}){const {ContentCatalogController}=await import('../src/content-catalog-controller.ts');const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});return{controller:new ContentCatalogController(session,api,options),session};}
async function worldSummary(index=0,revision=1,title=`Private world ${index}`){const head=await currentHead({...draftFixture('ContentDraftPackage').definition,title},revision,index);return{metadata:head.metadata,title,updatedAt:'2026-10-31T04:00:00.000000Z'};}

test('world directory replaces the current bounded page and follows only its opaque read cursor',async()=>{
 const first=await worldSummary(1),second=await worldSummary(2),queries=[];const cursor='c'.repeat(32);const {controller}=await worldDirectory({listContentPackages:async query=>{queries.push(structuredClone(query));return query.cursor?{items:[second],watermark:8,nextCursor:null}:{items:[first],watermark:8,nextCursor:cursor};}});assert.equal(controller.state.page,null);await controller.refresh(1);assert.equal(controller.state.page.items[0].title,'Private world 1');assert.ok(Object.isFrozen(controller.state.page.items[0]));await controller.nextPage();assert.deepEqual(queries,[{limit:1,cursor:null},{limit:1,cursor}]);assert.deepEqual(controller.state.page.items.map(item=>item.metadata.packageId),[second.metadata.packageId]);assert.equal(controller.state.page.watermark,8);assert.equal(controller.state.page.nextCursor,null);await controller.nextPage();assert.equal(queries.length,2);
});

test('world directory latest read owns its result and old finally cannot end the newer loading state',async()=>{
 const old=deferred(),latest=deferred(),first=await worldSummary(1),second=await worldSummary(2);let calls=0;const {controller}=await worldDirectory({listContentPackages:async()=>++calls===1?old.promise:latest.promise});const a=controller.refresh(),b=controller.refresh();old.resolve({items:[first],watermark:3,nextCursor:null});await a;assert.equal(controller.state.phase,'loading');assert.equal(controller.state.page,null);latest.resolve({items:[second],watermark:4,nextCursor:null});await b;assert.equal(controller.state.phase,'ready');assert.equal(controller.state.page.items[0].title,'Private world 2');
});

test('world directory account replacement clears private titles and rejects a late page',async()=>{
 const summary=await worldSummary(),gate=deferred();let delayed=false;const {controller,session}=await worldDirectory({listContentPackages:async()=>delayed?gate.promise:{items:[summary],watermark:1,nextCursor:null}});await controller.refresh();delayed=true;const loading=controller.refresh();session.switchSession({principalId:'replacement',sessionEpoch:2,accessToken:'replacement-token'});assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.page,null);assert.equal(controller.state.query,null);gate.resolve({items:[summary],watermark:1,nextCursor:null});await loading;assert.equal(controller.state.page,null);assert.equal(controller.state.phase,'disposed');
});

test('world directory selection rechecks unresolved-operation guards without using a page as a receipt',async()=>{
 const item=await worldSummary();let blocked=true,opens=0;const {controller}=await worldDirectory({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null})},{canOpen:()=>!blocked});await controller.refresh();await controller.open(item.metadata.packageId,async()=>{opens++;});assert.equal(opens,0);blocked=false;await controller.open(item.metadata.packageId,async id=>{opens++;assert.equal(id,item.metadata.packageId);});await controller.open('de_package_99999999999999999999999999',async()=>{opens++;});assert.equal(opens,1);assert.equal(controller.state.page.items.length,1);assert.equal(controller.state.phase,'ready');
});

test('world directory a verified exact erasure filters that version while independent same-byte worlds remain',async()=>{
 const first=await worldSummary(1),sameBytes=await worldSummary(2,1,first.title);assert.equal(first.metadata.contentHash,sameBytes.metadata.contentHash);const newer=await worldSummary(1,2,'A later independently available revision');let page={items:[first,sameBytes],watermark:2,nextCursor:null};const {controller}=await worldDirectory({listContentPackages:async()=>page});await controller.refresh();await controller.retire({availability:'erased',erasureScope:'logical_revision',metadata:first.metadata,erasedAt:'2026-10-31T05:00:00.000000Z'});assert.deepEqual(controller.state.page.items.map(item=>item.metadata.packageId),[sameBytes.metadata.packageId]);await controller.refresh();assert.deepEqual(controller.state.page.items.map(item=>item.metadata.packageId),[sameBytes.metadata.packageId]);page={items:[newer,sameBytes],watermark:2,nextCursor:null};await controller.refresh();assert.equal(controller.state.page.items.length,2);assert.equal(controller.state.page.items[0].metadata.revision,2);
});

test('world directory absence and resource denial do not invent erasure or clear an independent editor',async()=>{
 const item=await worldSummary();let reply={items:[item],watermark:1,nextCursor:null},failure=null;const {controller,session}=await worldDirectory({listContentPackages:async()=>{if(failure)throw failure;return reply;}});await controller.refresh();reply={items:[],watermark:1,nextCursor:null};await controller.refresh();assert.equal(controller.state.phase,'ready');assert.deepEqual(controller.state.page.items,[]);failure=new ApiError('forbidden','denied',403);await controller.refresh();assert.equal(controller.state.page,null);assert.equal(controller.state.phase,'unavailable');assert.equal(session.capture().principalId,'author');failure=null;reply={items:[item],watermark:1,nextCursor:null};await controller.refresh();assert.equal(controller.state.page.items[0].title,item.title);failure=new ApiError('authentication','expired',401);await controller.refresh();assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.page,null);assert.throws(()=>session.capture());
});

test('world directory rejects oversized pages and invalid limits without pretending the account is empty',async()=>{
 const first=await worldSummary(1),second=await worldSummary(2);let calls=0;const {controller}=await worldDirectory({listContentPackages:async()=>{calls++;return{items:[first,second],watermark:2,nextCursor:null};}});await controller.refresh(33);assert.equal(calls,0);await controller.refresh(1);assert.equal(calls,1);assert.equal(controller.state.phase,'unavailable');assert.equal(controller.state.page,null);
});

test('world directory a selection flight blocks duplicate opens and cannot revive titles after account disposal',async()=>{
 const item=await worldSummary(),gate=deferred();let opens=0,reads=0;const {controller,session}=await worldDirectory({listContentPackages:async()=>{reads++;return{items:[item],watermark:1,nextCursor:null};}});await controller.refresh();const opening=controller.open(item.metadata.packageId,async()=>{opens++;await gate.promise;});await controller.open(item.metadata.packageId,()=>{opens++;});await controller.refresh();assert.equal(opens,1);assert.equal(reads,1);assert.equal(controller.state.opening,true);session.switchSession(null);gate.resolve();assert.equal(await opening,false);assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.opening,false);assert.equal(controller.state.page,null);
});

test('world directory a selected-world denial hides cached summaries without manufacturing permanent erasure',async()=>{
 for(const status of [403,401]){const item=await worldSummary();const {controller,session}=await worldDirectory({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null})});await controller.refresh();await controller.open(item.metadata.packageId,async()=>{throw new ApiError(status===401?'authentication':'forbidden','denied',status);});assert.equal(controller.state.page,null);if(status===401){assert.equal(controller.state.phase,'disposed');assert.throws(()=>session.capture());}else{assert.equal(controller.state.phase,'unavailable');assert.equal(session.capture().principalId,'author');await controller.refresh();assert.equal(controller.state.page.items[0].title,item.title);}}
});

test('world directory a late failed request cannot hide a newer successful page or terminate its session',async()=>{
 const gate=deferred(),item=await worldSummary();let calls=0;const {controller,session}=await worldDirectory({listContentPackages:async()=>{if(++calls===1){await gate.promise;throw new ApiError('authentication','old response',401);}return{items:[item],watermark:1,nextCursor:null};}});const old=controller.refresh();await controller.refresh();gate.resolve();await old;assert.equal(controller.state.phase,'ready');assert.equal(controller.state.page.items[0].title,item.title);assert.equal(session.capture().principalId,'author');
});

test('world directory erasure observed during a read wins over late summaries while malformed proof changes nothing',async()=>{
 const item=await worldSummary(),gate=deferred();let delayed=false;const {controller}=await worldDirectory({listContentPackages:async()=>delayed?gate.promise:{items:[item],watermark:1,nextCursor:null}});await controller.refresh();const invalid={availability:'erased',erasureScope:'logical_revision',metadata:{...item.metadata,etag:'"invalid"'},erasedAt:'2026-10-31T05:00:00.000000Z'};assert.equal(await controller.retire(invalid),false);assert.equal(controller.state.page.items.length,1);delayed=true;const reading=controller.refresh();assert.equal(await controller.retire({availability:'erased',erasureScope:'logical_revision',metadata:item.metadata,erasedAt:'2026-10-31T05:00:00.000000Z'}),true);gate.resolve({items:[item],watermark:1,nextCursor:null});await reading;assert.deepEqual(controller.state.page.items,[]);
});

test('world directory same-revision metadata is immutable even when an otherwise valid erasure claims different bytes',async()=>{
 const item=await worldSummary(1),other=await worldSummary(1,1,'Contradictory same revision body');const {controller}=await worldDirectory({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null})});await controller.refresh();assert.equal(await controller.retire({availability:'erased',erasureScope:'logical_revision',metadata:other.metadata,erasedAt:'2026-10-31T05:00:00.000000Z'}),false);assert.equal(controller.state.page.items[0].title,item.title);
});

test('world directory rejecting a new query invalidates its older pending response',async()=>{
 const gate=deferred(),item=await worldSummary();const {controller}=await worldDirectory({listContentPackages:async()=>gate.promise});const reading=controller.refresh();await controller.refresh(0);gate.resolve({items:[item],watermark:1,nextCursor:null});await reading;assert.equal(controller.state.phase,'unavailable');assert.equal(controller.state.page,null);assert.equal(controller.state.query,null);
});

test('world directory the next cursor stays bound to its original creation watermark',async()=>{
 const first=await worldSummary(1),second=await worldSummary(2);const {controller}=await worldDirectory({listContentPackages:async query=>query.cursor?{items:[second],watermark:6,nextCursor:null}:{items:[first],watermark:5,nextCursor:'c'.repeat(32)}});await controller.refresh();await controller.nextPage();assert.equal(controller.state.phase,'unavailable');assert.equal(controller.state.page,null);
});

test('world directory a fresh page cannot roll back an already observed current world revision',async()=>{
 const first=await worldSummary(1,1),second=await worldSummary(1,2,'Second version');let reply=second;const {controller}=await worldDirectory({listContentPackages:async()=>({items:[reply],watermark:2,nextCursor:null})});await controller.refresh();reply=first;await controller.refresh();assert.equal(controller.state.phase,'unavailable');assert.equal(controller.state.page,null);
});

test('world directory the same immutable revision cannot change its title or update timestamp',async()=>{
 for(const field of ['title','updatedAt']){const item=await worldSummary(1);let reply=item;const {controller}=await worldDirectory({listContentPackages:async()=>({items:[reply],watermark:1,nextCursor:null})});await controller.refresh();reply={...item,[field]:field==='title'?'Contradictory private title':'2026-10-31T06:00:00.000000Z'};await controller.refresh();assert.equal(controller.state.phase,'unavailable');assert.equal(controller.state.page,null);}
});

test('world directory keeps a creation frontier after empty pages without ordering revisions by wall clock',async()=>{
 const first=await worldSummary(1,1),second=await worldSummary(1,2,'Later revision with a rolled back database clock');second.updatedAt='2026-10-30T01:00:00.000000Z';let page={items:[first],watermark:5,nextCursor:null};const {controller}=await worldDirectory({listContentPackages:async()=>page});await controller.refresh();page={items:[second],watermark:5,nextCursor:null};await controller.refresh();assert.equal(controller.state.phase,'ready');assert.equal(controller.state.page.items[0].metadata.revision,2);page={items:[],watermark:4,nextCursor:null};await controller.refresh();assert.equal(controller.state.phase,'unavailable');assert.equal(controller.state.page,null);
});

test('world directory a current summary never resolves an actual unknown creation or unlocks target selection',async()=>{
 const {ContentCatalogController}=await import('../src/content-catalog-controller.ts');let writes=0,opens=0;const {controller:drafts,session}=await snapshotController({createPackage:async()=>{writes++;throw new ApiError('unavailable','lost commit response',503);}});await drafts.save();const original=structuredClone(drafts.state.original),item=await worldSummary(1);const directory=new ContentCatalogController(session,{listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null})},{canOpen:()=>!['saving','unknown'].includes(drafts.state.phase)});await directory.refresh();await directory.open(item.metadata.packageId,()=>{opens++;});assert.equal(drafts.state.phase,'unknown');assert.deepEqual(drafts.state.original,original);assert.equal(drafts.state.receipt,null);assert.equal(opens,0);assert.equal(writes,1);session.switchSession(null);
});

test('a listed world is freshly read then explicitly adopted before saving the same package revision',async()=>{
 const head=await currentHead({...draftFixture('ContentDraftPackage').definition,title:'Saved world from the directory'},2,4);let heads=0,updates=0,creates=0;const studio=await worldSaveSession({listContentPackages:async()=>({items:[{metadata:head.metadata,title:head.snapshot.definition.title,updatedAt:'2026-10-31T04:00:00.000000Z'}],watermark:5,nextCursor:null}),contentDraftHead:async id=>{heads++;assert.equal(id,head.metadata.packageId);return head;},updateContentDraft:async(id,request,key,tag)=>{updates++;assert.equal(id,head.metadata.packageId);assert.equal(tag,head.metadata.etag);return updateProof(request,key,head.metadata);},createPackage:async()=>{creates++;throw Error('Directory selection must not create another package');}});
 studio.drafts.edit({...studio.drafts.state.definition,title:'Independent local draft to keep'});await studio.directory.refresh();await studio.directory.open(head.metadata.packageId,async id=>{await studio.openWorld(id);});assert.equal(heads,1);assert.equal(studio.drafts.state.definition.title,'Independent local draft to keep');assert.equal(studio.drafts.state.revision.baseline,null);assert.equal(studio.drafts.state.revision.loaded.metadata.revision,2);studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});assert.equal(studio.drafts.state.definition.title,'Saved world from the directory');studio.drafts.edit({...studio.drafts.state.definition,title:'Revision three of the selected world'});await studio.saveWorld();assert.equal(updates,1);assert.equal(creates,0);assert.equal(studio.drafts.state.revision.baseline.revision,3);assert.equal(studio.drafts.state.revision.baseline.packageId,head.metadata.packageId);studio.disconnect();
});

test('a world directory selection cannot bypass an unknown original save or replace its target',async()=>{
 const item=await worldSummary(4);let heads=0,writes=0;const studio=await worldSaveSession({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null}),contentDraftHead:async()=>{heads++;return currentHead();},createPackage:async()=>{writes++;throw new ApiError('unavailable','unknown original',503);}});await studio.saveWorld();const original=structuredClone(studio.drafts.state.original),definition=studio.drafts.state.definition;await studio.directory.refresh();await studio.directory.open(item.metadata.packageId,async id=>{await studio.openWorld(id);});await studio.openWorld(item.metadata.packageId);assert.equal(heads,0);assert.equal(writes,1);assert.equal(studio.drafts.state.phase,'unknown');assert.deepEqual(studio.drafts.state.original,original);assert.deepEqual(studio.drafts.state.definition,definition);assert.equal(studio.drafts.state.revision.baseline,null);studio.disconnect();
});

test('a selected-world forbidden response reaches the directory while unsaved local text remains',async()=>{
 const item=await worldSummary(4);const studio=await worldSaveSession({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null}),contentDraftHead:async()=>{throw new ApiError('forbidden','world access revoked',403);}});studio.drafts.edit({...studio.drafts.state.definition,title:'Keep this independent draft'});await studio.directory.refresh();await studio.directory.open(item.metadata.packageId,async id=>{await studio.openWorld(id);});assert.equal(studio.directory.state.page,null);assert.equal(studio.directory.state.phase,'unavailable');assert.equal(studio.drafts.state.definition.title,'Keep this independent draft');assert.equal(studio.session.capture().principalId,'author');assert.equal(studio.drafts.state.revision.loaded,null);studio.disconnect();
});

test('a selected erased head filters only its exact directory revision and does not prove another save',async()=>{
 const first=await worldSummary(1),independent=await worldSummary(2,1,first.title);const studio=await worldSaveSession({listContentPackages:async()=>({items:[first,independent],watermark:2,nextCursor:null}),contentDraftHead:async()=>({metadata:first.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:{availability:'erased',erasureScope:'logical_revision',metadata:first.metadata,erasedAt:'2026-10-31T05:00:00.000000Z'}})});studio.drafts.edit({...studio.drafts.state.definition,title:'Independent unsaved draft'});await studio.directory.refresh();await studio.directory.open(first.metadata.packageId,async id=>{await studio.openWorld(id);});assert.deepEqual(studio.directory.state.page.items.map(item=>item.metadata.packageId),[independent.metadata.packageId]);assert.equal(studio.drafts.state.definition.title,'Independent unsaved draft');assert.equal(studio.drafts.state.original,null);assert.equal(studio.drafts.state.revision.loaded.availability,'erased');studio.disconnect();
});

test('replacing an author account during a directory head read cannot stage an old world in the new session',async()=>{
 const head=await currentHead(undefined,2,4),item={metadata:head.metadata,title:head.snapshot.definition.title,updatedAt:'2026-10-31T04:00:00.000000Z'},gate=deferred();let entered=false;const studio=await worldSaveSession({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null}),contentDraftHead:async()=>{entered=true;await gate.promise;return head;}});await studio.directory.refresh();const directory=studio.directory,old=studio.drafts;const opening=directory.open(item.metadata.packageId,async id=>{await studio.openWorld(id);});while(!entered)await new Promise(resolve=>setImmediate(resolve));studio.connect({principalId:'replacement',sessionEpoch:2,accessToken:'replacement-token'});gate.resolve();await opening;assert.equal(old.state.phase,'disposed');assert.equal(directory.state.phase,'disposed');assert.equal(directory.state.page,null);assert.notEqual(studio.directory,directory);assert.equal(studio.directory.state.page,null);assert.equal(studio.drafts.state.revision.loaded,null);assert.equal(studio.drafts.state.revision.baseline,null);studio.disconnect();
});

function contentErasure(metadata,erasureScope='logical_revision'){return{availability:'erased',erasureScope,metadata,erasedAt:'2026-10-31T06:00:00.000000Z'};}

test('logical revision erasure preserves an independently selected same-byte world and its future authorized reads',async()=>{
 const definition=draftFixture('ContentDraftPackage').definition,a=await currentHead(definition,1,1),b=await currentHead(definition,1,2);const {controller}=await snapshotController({contentDraftHead:async()=>b,readContentDraftRevision:async()=>contentErasure(a.metadata)});await controller.loadDraftHead(b.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});await controller.loadRevision(a.metadata.packageId,1);assert.equal(controller.state.definition.title,definition.title);assert.equal(controller.state.revision.snapshot.availability,'available');assert.equal(controller.state.revision.snapshot.metadata.packageId,b.metadata.packageId);assert.equal(controller.state.revision.baseline.packageId,b.metadata.packageId);await controller.loadDraftHead(b.metadata.packageId);assert.equal(controller.state.revision.loaded.availability,'available');assert.equal(controller.state.revision.loaded.metadata.packageId,b.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});assert.equal(controller.state.definition.title,definition.title);
});

test('logical revision erasure does not retire another revision of the same package with equal bytes',async()=>{
 const first=await currentHead(undefined,1,1),latest=await currentHead(first.snapshot.definition,2,1);const {controller}=await snapshotController({contentDraftHead:async()=>latest,readContentDraftRevision:async()=>contentErasure(first.metadata)});await controller.loadDraftHead(latest.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});await controller.loadRevision(first.metadata.packageId,1);assert.equal(controller.state.definition.title,latest.snapshot.definition.title);assert.equal(controller.state.revision.snapshot.metadata.revision,2);assert.equal(controller.state.revision.snapshot.availability,'available');
});

test('logical erasure without its own receipt cannot identify or settle an unknown same-byte creation',async()=>{
 let request,key;const definition=draftFixture('ContentDraftPackage').definition,a=await draftPackage(definition,1);const metadata={packageId:a.packageId,draftId:a.draftId,revision:1,contentHash:a.contentHash,etag:a.etag,locale:'en-US'};const {controller}=await snapshotController({createPackage:async(r,k)=>{request=r;key=k;throw new ApiError('unavailable','unknown creation B',503);},contentPackage:async()=>contentErasure(metadata),readContentPackageCreation:async()=>proof(request,key,2)});await controller.save();const original=structuredClone(controller.state.original);await controller.load(a.packageId);assert.equal(controller.state.phase,'unknown');assert.deepEqual(controller.state.original,original);assert.equal(controller.state.receipt,null);assert.equal(controller.state.definition.title,definition.title);await controller.recover();assert.equal(controller.state.phase,'saved_available');assert.equal(controller.state.snapshot.availability,'available');assert.equal(controller.state.snapshot.package.packageId,'de_package_'+'2'.padStart(26,'0'));
});

test('an exact logical creation receipt retires its own body while equal bytes in another package remain usable',async()=>{
 let request,key;const b=await draftPackage(draftFixture('ContentDraftPackage').definition,2);delete b.locale;const {controller}=await snapshotController({createPackage:async(r,k)=>{request=r;key=k;throw Error('unknown own original');},readContentPackageCreation:async()=>{const result=await proof(request,key,1,true);result.snapshot.erasureScope='logical_revision';return result;},contentPackage:async()=>({availability:'available',package:b,locale:'en-US'})});await controller.save();await controller.recover();assert.equal(controller.state.phase,'saved_erased');assert.equal(controller.state.definition,null);assert.equal(controller.state.receipt.idempotencyKey,key);await controller.load(b.packageId);controller.useLoaded({discard:controller.captureDiscardBoundary('original')});assert.equal(controller.state.definition.title,b.definition.title);assert.equal(controller.state.snapshot.package.packageId,b.packageId);
});

test('logical erasure masks a late available copy of that exact revision without suppressing a new package write',async()=>{
 const a=await currentHead(undefined,1,1);let erased=true,creates=0;const {controller}=await snapshotController({contentDraftHead:async()=>erased?{...a,snapshot:contentErasure(a.metadata)}:a,createPackage:async request=>{creates++;const value=await draftPackage(request.definition,2);delete value.locale;return value;}});await controller.loadDraftHead(a.metadata.packageId);erased=false;await controller.loadDraftHead(a.metadata.packageId);assert.notEqual(controller.state.revision.loaded.availability,'available');controller.startNewDefinition(a.snapshot.definition);await controller.save();assert.equal(creates,1);assert.equal(controller.state.snapshot.package.packageId,'de_package_'+'2'.padStart(26,'0'));
});

test('world directory owner body hash erasure clears equal-byte summaries while logical revision erasure stays local',async()=>{
 const a=await worldSummary(1),b=await worldSummary(2,1,a.title);const {controller}=await worldDirectory({listContentPackages:async()=>({items:[a,b],watermark:2,nextCursor:null})});await controller.refresh();await controller.retire(contentErasure(a.metadata));assert.deepEqual(controller.state.page.items.map(item=>item.metadata.packageId),[b.metadata.packageId]);await controller.retire(contentErasure(a.metadata,'owner_body_hash'));assert.deepEqual(controller.state.page.items,[]);await controller.refresh();assert.deepEqual(controller.state.page.items,[]);
});

test('missing or unknown content erasure scope cannot retire cached world bodies or directory titles',async()=>{
 const head=await currentHead();let response=head;const {controller}=await snapshotController({contentDraftHead:async()=>response});await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});for(const scope of [undefined,'unexpected']){const erased=contentErasure(head.metadata);if(scope===undefined)delete erased.erasureScope;else erased.erasureScope=scope;response={...head,snapshot:erased};await controller.loadDraftHead(head.metadata.packageId);assert.equal(controller.state.definition.title,head.snapshot.definition.title);assert.equal(controller.state.revision.snapshot.availability,'available');const item={metadata:head.metadata,title:head.snapshot.definition.title,updatedAt:'2026-10-31T04:00:00.000000Z'};const {controller:directory}=await worldDirectory({listContentPackages:async()=>({items:[item],watermark:1,nextCursor:null})});await directory.refresh();assert.equal(await directory.retire(erased),false);assert.equal(directory.state.page.items.length,1);}
});

test('an old logical creation erasure does not clear a later committed same-byte revision in its own editor',async()=>{
 let created;const {controller}=await snapshotController({createPackage:async request=>{created=await draftPackage(request.definition,1);delete created.locale;return created;},updateContentDraft:async(_id,request,key)=>updateProof(request,key,{packageId:created.packageId,draftId:created.draftId,revision:1,contentHash:created.contentHash,etag:created.etag,locale:'en-US'}),contentPackage:async()=>contentErasure({packageId:created.packageId,draftId:created.draftId,revision:1,contentHash:created.contentHash,etag:created.etag,locale:'en-US'})});await controller.save();assert.equal(controller.promoteKnownCreationBaseline(),true);await controller.saveRevision();assert.equal(controller.state.revision.baseline.revision,2);await controller.load(created.packageId);assert.equal(controller.state.definition.title,created.definition.title);assert.equal(controller.state.revision.snapshot.availability,'available');assert.equal(controller.state.revision.snapshot.metadata.revision,2);
});

test('logical erasure of an independent same-byte revision cannot clear an unknown update request or create its receipt',async()=>{
 const initial=await currentHead(undefined,1,2),definition={...initial.snapshot.definition,title:'Unknown update body'},other=await currentHead(definition,2,1);let request,key;const {controller}=await snapshotController({contentDraftHead:async()=>initial,updateContentDraft:async(_id,r,k)=>{request=r;key=k;throw Error('unknown update in independent package');},readContentDraftRevision:async()=>contentErasure(other.metadata),readContentDraftUpdate:async()=>updateProof(request,key,initial.metadata)});await controller.loadDraftHead(initial.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit(definition);await controller.saveRevision();const original=structuredClone(controller.state.revision.original);await controller.loadRevision(other.metadata.packageId,2);assert.equal(controller.state.revision.phase,'unknown');assert.deepEqual(controller.state.revision.original,original);assert.equal(controller.state.revision.receipt,null);assert.equal(controller.state.definition.title,definition.title);await controller.recoverUpdate();assert.equal(controller.state.revision.phase,'saved');assert.equal(controller.state.revision.snapshot.availability,'available');assert.equal(controller.state.revision.baseline.packageId,initial.metadata.packageId);
});

test('a logical-to-owner-hash erasure upgrade propagates through the Studio directory watcher',{timeout:3000},async()=>{
 const a=await worldSummary(1),b=await worldSummary(2,1,a.title);let scope='logical_revision';
 const studio=await worldSaveSession({listContentPackages:async()=>({items:[a,b],watermark:2,nextCursor:null}),readContentDraftRevision:async()=>contentErasure(a.metadata,scope)});
 // Draft reads and the directory independently verify the erasure metadata.
 // Await the actual directory event, not an arbitrary number of event turns.
 const directoryItems=ids=>new Promise(resolve=>{let release=()=>{};const inspect=()=>{const actual=studio.directory.state.page?.items.map(item=>item.metadata.packageId);if(JSON.stringify(actual)===JSON.stringify(ids)){release();resolve();}};release=studio.directory.subscribe(inspect);inspect();});
 try{
  await studio.directory.refresh();
  const logicalRetired=directoryItems([b.metadata.packageId]);
  await studio.drafts.loadRevision(a.metadata.packageId,1);await logicalRetired;
  assert.equal(studio.directory.state.page.items.length,1);
  assert.deepEqual(studio.directory.state.page.items.map(item=>item.metadata.packageId),[b.metadata.packageId]);
  scope='owner_body_hash';const ownerRetired=directoryItems([]);
  await studio.drafts.loadRevision(a.metadata.packageId,1);await ownerRetired;
  assert.deepEqual(studio.directory.state.page.items,[]);
 }finally{studio.disconnect();}
});

function copiedUpdateQuery(result){return{packageId:result.receipt.targetId,idempotencyKey:result.receipt.idempotencyKey,requestFingerprint:result.receipt.requestFingerprint};}

test('inspecting a copied original update keeps the selected world target until an explicit baseline choice',async()=>{
 const original=draftFixture('ContentDraftUpdateLocated'),head=await currentHead({...draftFixture('ContentDraftPackage').definition,title:'Selected independent world B'},1,2);let target=null;const studio=await worldSaveSession({contentDraftHead:async()=>head,readContentDraftUpdate:async()=>original,updateContentDraft:async(id,request,key)=>{target=id;return updateProof(request,key,head.metadata);}});await studio.drafts.loadDraftHead(head.metadata.packageId);studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});const before=structuredClone(studio.drafts.state.revision.baseline),selected=structuredClone(studio.drafts.state.definition);await studio.drafts.recoverUpdate(copiedUpdateQuery(original));assert.deepEqual(studio.drafts.state.revision.baseline,before);assert.deepEqual(studio.drafts.state.definition,selected);assert.equal(studio.drafts.state.revision.dirty,false);assert.equal(studio.drafts.state.revision.head.metadata.packageId,head.metadata.packageId);assert.equal(studio.drafts.state.revision.receipt.operationId,original.receipt.operationId);assert.equal(studio.drafts.state.revision.loaded.metadata.packageId,original.receipt.targetId);studio.drafts.edit({...selected,title:'Edit B after reading A receipt'});await studio.saveWorld();assert.equal(target,head.metadata.packageId);studio.disconnect();
});

test('a copied update result changes the save target only after explicitly using its loaded revision',async()=>{
 const original=draftFixture('ContentDraftUpdateLocated'),head=await currentHead(undefined,1,2);let target=null;const studio=await worldSaveSession({contentDraftHead:async()=>head,readContentDraftUpdate:async()=>original,updateContentDraft:async(id,request,key,tag)=>{target=id;assert.equal(tag,original.receipt.metadata.etag);return updateProof(request,key,original.receipt.metadata);}});await studio.drafts.loadDraftHead(head.metadata.packageId);studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});await studio.drafts.recoverUpdate(copiedUpdateQuery(original));studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});assert.equal(studio.drafts.state.revision.baseline.packageId,original.receipt.targetId);assert.equal(studio.drafts.state.definition.title,original.snapshot.definition.title);studio.drafts.edit({...studio.drafts.state.definition,title:'Explicitly edited A'});await studio.saveWorld();assert.equal(target,original.receipt.targetId);studio.disconnect();
});

test('an unavailable copied update read preserves its selected world and an unknown read never unlocks a new write',async()=>{
 for(const denied of [true,false]){const original=draftFixture('ContentDraftUpdateLocated'),head=await currentHead(undefined,1,2);let writes=0;const studio=await worldSaveSession({contentDraftHead:async()=>head,readContentDraftUpdate:async()=>{if(denied)throw new ApiError('forbidden','receipt unavailable',403);return{kind:'not_located',resultIsNoncommitProof:false};},updateContentDraft:async()=>{writes++;throw Error('must not dispatch');}});await studio.drafts.loadDraftHead(head.metadata.packageId);studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});studio.drafts.edit({...studio.drafts.state.definition,title:'Local B edit to retain'});const before=structuredClone(studio.drafts.state.revision.baseline);await studio.drafts.recoverUpdate(copiedUpdateQuery(original));assert.deepEqual(studio.drafts.state.revision.baseline,before);assert.equal(studio.drafts.state.definition.title,'Local B edit to retain');assert.equal(studio.drafts.state.revision.phase,'unknown');await studio.saveWorld();assert.equal(writes,0);studio.disconnect();}
});

test('a late copied update reply cannot select a package after the author session was replaced',async()=>{
 const original=draftFixture('ContentDraftUpdateLocated'),head=await currentHead(undefined,1,2),gate=deferred();let entered=false;const studio=await worldSaveSession({contentDraftHead:async()=>head,readContentDraftUpdate:async()=>{entered=true;await gate.promise;return original;}});await studio.drafts.loadDraftHead(head.metadata.packageId);studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});const old=studio.drafts,reading=old.recoverUpdate(copiedUpdateQuery(original));while(!entered)await new Promise(resolve=>setImmediate(resolve));studio.connect({principalId:'replacement',sessionEpoch:2,accessToken:'replacement-token'});gate.resolve();await reading;assert.equal(old.state.phase,'disposed');assert.equal(old.state.revision.baseline,null);assert.equal(studio.drafts.state.revision.baseline,null);assert.equal(studio.drafts.state.revision.loaded,null);assert.equal(studio.drafts.state.revision.receipt,null);studio.disconnect();
});

test('a copied update receipt cannot remove the selected world explicit-refresh requirement after a CAS conflict',async()=>{
 const original=draftFixture('ContentDraftUpdateLocated'),head=await currentHead(undefined,1,2);let writes=0;const studio=await worldSaveSession({contentDraftHead:async()=>head,readContentDraftUpdate:async()=>original,updateContentDraft:async()=>{writes++;throw new ApiError('conflict','stale tag',412);}});await studio.drafts.loadDraftHead(head.metadata.packageId);studio.drafts.useLoadedRevision({discard:studio.drafts.captureDiscardBoundary('revision')});studio.drafts.edit({...studio.drafts.state.definition,title:'Conflict draft in B'});await studio.saveWorld();assert.equal(studio.drafts.state.revision.phase,'conflict');await studio.drafts.recoverUpdate(copiedUpdateQuery(original));assert.equal(studio.drafts.state.revision.phase,'conflict');assert.equal(studio.drafts.state.revision.baseline.packageId,head.metadata.packageId);assert.equal(studio.drafts.state.definition.title,'Conflict draft in B');await studio.saveWorld();assert.equal(writes,1);studio.disconnect();
});

test('a located local update after an editor selection change resolves the original without replacing the later definition',async()=>{
 const head=await currentHead(undefined,1,2);let request,key,writes=0;const {controller}=await snapshotController({contentDraftHead:async()=>head,updateContentDraft:async(_id,r,k)=>{writes++;request=r;key=k;throw Error('lost update acknowledgement');},readContentDraftUpdate:async()=>updateProof(request,key,head.metadata)});await controller.loadDraftHead(head.metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'Original submitted revision'});await controller.saveRevision();assert.equal(controller.state.revision.phase,'unknown');controller.startNewDefinition({...controller.state.definition,title:'Explicitly selected later local definition'});await controller.recoverUpdate();assert.equal(controller.state.revision.receipt.idempotencyKey,key);assert.equal(controller.state.revision.phase,'conflict');assert.equal(controller.state.revision.baseline.revision,1);assert.equal(controller.state.definition.title,'Explicitly selected later local definition');assert.equal(controller.state.revision.loaded.metadata.revision,2);await controller.saveRevision();assert.equal(writes,1);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});assert.equal(controller.state.revision.baseline.revision,2);assert.equal(controller.state.definition.title,'Original submitted revision');
});

test('a copied later revision of the selected package proves its old tag stale without advancing the working baseline',async()=>{
 const original=draftFixture('ContentDraftUpdateLocated'),definition=draftFixture('ContentDraftPackage').definition,metadata=original.receipt.previousMetadata;const {controller}=await snapshotController({contentDraftHead:async()=>({metadata,headOperationId:'de_operation_33333333333333333333333333',snapshot:{availability:'available',metadata,definition}}),readContentDraftUpdate:async()=>original});await controller.loadDraftHead(metadata.packageId);controller.useLoadedRevision({discard:controller.captureDiscardBoundary('revision')});controller.edit({...controller.state.definition,title:'Local edit on revision one'});await controller.recoverUpdate(copiedUpdateQuery(original));assert.equal(controller.state.revision.phase,'conflict');assert.deepEqual(controller.state.revision.baseline,metadata);assert.equal(controller.state.definition.title,'Local edit on revision one');assert.equal(controller.state.revision.head.metadata.revision,1);assert.equal(controller.state.revision.loaded.metadata.revision,2);
});

import './character-card.test.mjs';

import './world-casting.test.mjs';

import './world-casting-drafts.test.mjs';

import './character-i18n.test.mjs';

import './i18n.test.mjs';

import './status-i18n.test.mjs';

import './main-i18n.test.mjs';

import './world-locale-defaults.test.mjs';

import './character-import-json.test.mjs';

import './character-import-preview.test.mjs';

import './character-import.test.mjs';
import './performance-policy.test.mjs';
import './performance-entitlements.test.mjs';
import './performance-policy-i18n.test.mjs';
import './character-completion.test.mjs';
import './content-transfer.test.mjs';

test('logical character erasure retires only the exact revision and preserves an independent same-byte library item',async()=>{
 const definition=draftFixture('CharacterAssetDefinition'),a=await librarySnapshot(definition,{id:'de_characterasset_11111111111111111111111111'}),b=await librarySnapshot(definition,{id:'de_characterasset_22222222222222222222222222'});
 let erased=true,erasureScope='logical_revision';const {controller}=await libraryController({getCharacterAssetHead:async()=>({metadata:b.metadata,headOperationId:'de_operation_22222222222222222222222222',snapshot:b}),readCharacterAssetRevision:async()=>erased?{availability:'erased',erasureScope,metadata:a.metadata,erasedAt:'2026-11-01T00:00:00Z'}:a,listCharacterAssets:async()=>({items:[a,b].map(s=>({metadata:s.metadata,displayName:definition.displayName,publicDescription:definition.publicDescription,tags:definition.tags})),watermark:2,nextCursor:null})});
 await controller.search();await controller.open(b.metadata.characterAssetId);await controller.loadRevision(a.metadata.characterAssetId,1);
 assert.equal(controller.state.definition.displayName,definition.displayName);assert.equal(controller.state.baseline.characterAssetId,b.metadata.characterAssetId);assert.deepEqual(controller.state.page.items.map(i=>i.metadata.characterAssetId),[b.metadata.characterAssetId]);
 await controller.search();assert.deepEqual(controller.state.page.items.map(i=>i.metadata.characterAssetId),[b.metadata.characterAssetId]);
 erased=false;await controller.loadRevision(a.metadata.characterAssetId,1);assert.notEqual(controller.state.loaded?.availability,'available');assert.equal(controller.state.definition.displayName,definition.displayName);
 erased=true;erasureScope='owner_body_hash';await controller.loadRevision(a.metadata.characterAssetId,1);assert.equal(controller.state.definition,null);assert.deepEqual(controller.state.page.items,[]);
 controller.dispose();
});

test('an unknown character erasure scope rejects the response and clears only the unverified saved view',async()=>{
 const definition=draftFixture('CharacterAssetDefinition'),a=await librarySnapshot(definition,{id:'de_characterasset_11111111111111111111111111'}),b=await librarySnapshot(definition,{id:'de_characterasset_22222222222222222222222222'});
 let id=a.metadata.characterAssetId;const {controller}=await libraryController({getCharacterAssetHead:async()=>{const s=id===a.metadata.characterAssetId?a:b;return{metadata:s.metadata,headOperationId:'de_operation_11111111111111111111111111',snapshot:s};},readCharacterAssetRevision:async()=>({availability:'erased',erasureScope:'unknown',metadata:a.metadata,erasedAt:'2026-11-01T00:00:00Z'})});
 await controller.open(a.metadata.characterAssetId);await controller.loadRevision(a.metadata.characterAssetId,1);
 assert.equal(controller.state.loaded,null);assert.equal(controller.state.snapshot,null);assert.equal(controller.state.definition,null);
 id=b.metadata.characterAssetId;await controller.open(id);assert.equal(controller.state.definition.displayName,definition.displayName);assert.equal(controller.state.baseline.characterAssetId,id);controller.dispose();
});


import './image-video-source-readiness.test.mjs';

import './saved-visual-preview.test.mjs';
