// Client lifecycle only. This test does not stand in for database/RLS acceptance.
import test from 'node:test';
import assert from 'node:assert/strict';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {MemoryReviewController} from '../src/memory-review.ts';

const id=kind=>`de_${kind}_${'0'.repeat(26)}`;
test('a stalled next page cannot retain expired memory or repopulate it after expiry',async()=>{
 const session=new SessionManager();session.switchSession({principalId:id('principal'),sessionEpoch:1,accessToken:'controlled-local-lease-test'});
 const revision={scopeRevision:1,sourceEpoch:1,deletionEpoch:0,suppressionEpoch:0,purposeControlRevision:0,permissionRevision:0};
 const issued='2026-11-02T00:00:00.000Z';
 const row={memoryId:id('memory'),layer:'l1_working',currentIntent:'Private story intent'};
 const page={schemaVersion:'2',records:[row],governanceRevision:revision,nextCursor:'next',issuedAt:issued,expiresAt:'2026-11-02T00:00:00.250Z'};
 let calls=0,resolveNext;
 const controller=new MemoryReviewController(session,{listMemoryRecords:()=>++calls===1?Promise.resolve(page):new Promise(resolve=>{resolveNext=resolve;})});
 controller.bind({instanceId:id('instance'),branchId:id('branch'),observerCharacterId:id('character')});
 await controller.read();assert.equal(controller.state.records.length,1);
 const next=controller.read(true);
 await new Promise((resolve,reject)=>{
  const timer=setTimeout(()=>{release();reject(Error('old page lease did not expire while next page was stalled'));},1500);
  const release=controller.subscribe(()=>{if(controller.state.phase==='idle'&&controller.state.records.length===0){clearTimeout(timer);release();resolve();}});
 });
 resolveNext({...page,nextCursor:undefined});await next;
 assert.equal(controller.state.records.length,0);assert.equal(controller.state.phase,'idle');
 controller.dispose();session.switchSession(null);
});
