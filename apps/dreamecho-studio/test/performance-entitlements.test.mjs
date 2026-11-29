import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../../packages/dreamecho-client-core/src/index.ts';
import {ApiError} from '../../../packages/dreamecho-ui/src/api.ts';
import {PerformanceEntitlementController} from '../src/performance-entitlement-controller.ts';
import {entitlementCatalog} from '../src/performance-entitlement-i18n.ts';
import {translate} from '../src/i18n-core.ts';
const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const issuer=fixture('AccountEntitlementReceiptV1').issuerPrincipalId;
const grant=()=>fixture('GrantAccountEntitlementRequest'),revoke=()=>fixture('RevokeAccountEntitlementRequest');
function setup(overrides={}){
 const session=new SessionManager();session.switchSession({principalId:issuer,sessionEpoch:1,accessToken:'opaque'});const calls=[];
 const api={getPerformanceAccountIssuerContext:async()=>fixture('PerformanceAccountIssuerContextV1'),getCurrentPerformancePolicy:async()=>fixture('PerformancePolicySnapshotV1'),grantAccountEntitlement:async(...args)=>{calls.push(['grant',...args]);return fixture('AccountEntitlementWriteResultV1');},revokeAccountEntitlement:async(...args)=>{calls.push(['revoke',...args]);return fixture('AccountEntitlementWriteResultV1Revocation');},readOriginalAccountEntitlementOperation:async query=>{calls.push(['read',query]);return fixture(query.operationType==='entitlement.grant'?'AccountEntitlementWriteResultV1':'AccountEntitlementWriteResultV1Revocation');},...overrides};
 const controller=new PerformanceEntitlementController(session,api,{newKey:kind=>fixture(kind==='grant'?'AccountEntitlementReceiptV1':'AccountEntitlementReceiptV1Revocation').idempotencyKey});return {controller,session,api,calls};
}
function fillGrant(controller){const value=grant();for(const field of ['targetPrincipalId','subscriptionOfferKey','validFrom','validUntil'])controller.editGrant(field,value[field]);}
function fillRevoke(controller){const value=revoke();controller.editRevoke('targetPrincipalId',value.targetPrincipalId);controller.editRevoke('periodId',fixture('EntitlementPeriodId'));controller.editRevoke('reason',value.reason);}

test('entitlement workbench requires current issuer context and explicit published subscription before any grant',async()=>{
 const {controller,calls}=setup();fillGrant(controller);assert.equal(controller.canGrant,false);assert.equal(await controller.issueGrant(),false);assert.equal(calls.length,0);assert.equal(await controller.loadSources(),true);assert.equal(controller.canGrant,true);assert.equal(controller.state.sourcePolicy.etag,fixture('PerformancePolicyMetadataV1').etag);assert.equal(Object.hasOwn(controller.state,'models'),false);
});
test('entitlement grant freezes exact actor source policy request key and returns immutable event receipt',async()=>{
 const {controller,calls}=setup();await controller.loadSources();fillGrant(controller);assert.equal(await controller.issueGrant(),true);assert.deepEqual(calls[0],['grant',grant(),fixture('AccountEntitlementReceiptV1').idempotencyKey,fixture('PerformancePolicyMetadataV1').etag]);assert.deepEqual(controller.state.receipt,fixture('AccountEntitlementReceiptV1'));assert.equal(controller.state.event.kind,'grant');assert.equal(controller.state.phase,'verified');
});
test('entitlement revocation uses finite reason explicit target and period with no new policy requirement',async()=>{
 const {controller,calls}=setup({getCurrentPerformancePolicy:async()=>{throw new ApiError('rejected','absent',404);}});await controller.loadSources();fillRevoke(controller);assert.equal(controller.state.sourcePolicy,null);assert.equal(controller.canRevoke,true);assert.equal(await controller.revokeGrant(),true);assert.deepEqual(calls[0],['revoke',fixture('EntitlementPeriodId'),revoke(),fixture('AccountEntitlementReceiptV1Revocation').idempotencyKey]);
});
test('entitlement raw invalid dates and IDs survive source reads and never coerce or auto-select a plan',async()=>{
 const {controller,calls}=setup();controller.editGrant('targetPrincipalId',' bad id ');controller.editGrant('validUntil','2026-02-30T00:00:00Z');await controller.loadSources();assert.equal(controller.state.grantDraft.subscriptionOfferKey,'');assert.equal(controller.state.grantDraft.targetPrincipalId,' bad id ');assert.equal(controller.state.grantDraft.validUntil,'2026-02-30T00:00:00Z');assert.equal(controller.canGrant,false);assert.equal(await controller.issueGrant(),false);assert.equal(calls.length,0);
});
test('entitlement unknown write freezes its original and not-located never permits a replacement',async()=>{
 const {controller,calls}=setup({grantAccountEntitlement:async()=>{calls.push(['sent']);throw new ApiError('unavailable','unknown',503);},readOriginalAccountEntitlementOperation:async query=>{calls.push(['read',query]);return {kind:'not_located'};}});await controller.loadSources();fillGrant(controller);await controller.issueGrant();const original=controller.state.original;assert.equal(controller.state.phase,'reconciling');assert.equal(controller.canGrant,false);assert.equal(controller.editGrant('targetPrincipalId','changed'),false);assert.equal(await controller.issueGrant(),false);assert.equal(await controller.recover(),false);assert.equal(controller.state.message,'notLocated');assert.deepEqual(controller.state.original,original);assert.equal(calls.filter(row=>row[0]==='sent').length,1);
});
test('entitlement recovery validates exact original proof without installing an old source policy as current',async()=>{
 let failed=true;const {controller}=setup({grantAccountEntitlement:async()=>{if(failed)throw new ApiError('unavailable','unknown',503);return fixture('AccountEntitlementWriteResultV1');}});await controller.loadSources();fillGrant(controller);await controller.issueGrant();const source=controller.state.sourcePolicy;assert.equal(await controller.recover(),true);assert.equal(controller.state.phase,'verified');assert.deepEqual(controller.state.sourcePolicy,source);assert.deepEqual(controller.state.receipt,fixture('AccountEntitlementReceiptV1'));
});
test('entitlement synchronous loading listener replacement fences both API reads before dispatch',async()=>{
 let reads=0;const {controller,session}=setup({getPerformanceAccountIssuerContext:async()=>{reads++;return fixture('PerformanceAccountIssuerContextV1');},getCurrentPerformancePolicy:async()=>{reads++;return fixture('PerformancePolicySnapshotV1');}});controller.subscribe(()=>{if(controller.state.reading)session.switchSession({principalId:issuer,sessionEpoch:1,accessToken:'replacement'});});assert.equal(await controller.loadSources(),false);assert.equal(reads,0);assert.equal(controller.state.phase,'disposed');
});
test('entitlement synchronous original listener disposal prevents read dispatch',async()=>{
 let reads=0;const {controller}=setup({readOriginalAccountEntitlementOperation:async()=>{reads++;return {kind:'not_located'};}});await controller.loadSources();controller.subscribe(()=>{if(controller.state.reading)controller.dispose();});assert.equal(await controller.recover(fixture('AccountEntitlementOriginalReadQueryV1')),false);assert.equal(reads,0);
});
test('entitlement synchronous original-frame session replacement prevents write dispatch',async()=>{
 const {controller,session,calls}=setup();await controller.loadSources();fillGrant(controller);controller.subscribe(()=>{if(controller.state.original)session.switchSession({principalId:issuer,sessionEpoch:1,accessToken:'next'});});assert.equal(await controller.issueGrant(),false);assert.equal(calls.length,0);assert.equal(controller.state.receipt,null);
});
test('entitlement edits during hashing cancel an unsent draft and a late acknowledged event preserves newer fields',async()=>{
 const {controller,calls}=setup();await controller.loadSources();fillGrant(controller);controller.subscribe(()=>{if(controller.state.phase==='saving'&&!controller.state.original)controller.editGrant('validUntil','2026-12-31T00:00:00Z');});assert.equal(await controller.issueGrant(),false);assert.equal(calls.length,0);
 let finish;const next=setup({grantAccountEntitlement:async()=>new Promise(resolve=>{finish=resolve;})});await next.controller.loadSources();fillGrant(next.controller);const pending=next.controller.issueGrant();while(!finish)await new Promise(resolve=>setImmediate(resolve));next.controller.editGrant('validUntil','2026-12-31T00:00:00Z');finish(fixture('AccountEntitlementWriteResultV1'));assert.equal(await pending,true);assert.equal(next.controller.state.grantDraft.validUntil,'2026-12-31T00:00:00Z');assert.equal(next.controller.state.receipt.operationId,fixture('AccountEntitlementReceiptV1').operationId);
});
test('entitlement manual original query validates before state mutation and remains bound to current issuer scope',async()=>{
 const {controller}=setup();await controller.loadSources();const before=controller.state;assert.equal(await controller.recover({...fixture('AccountEntitlementOriginalReadQueryV1'),issuerScopeHash:'sha256:'+'f'.repeat(64)}),false);assert.equal(controller.state,before);assert.equal(await controller.recover({...fixture('AccountEntitlementOriginalReadQueryV1'),extra:true}),false);assert.equal(controller.state,before);
 const query=fixture('AccountEntitlementOriginalReadQueryV1');const pending=controller.recover(query);query.requestFingerprint='mutated';assert.equal(await pending,true);assert.equal(controller.state.original.requestFingerprint,fixture('AccountEntitlementOriginalReadQueryV1').requestFingerprint);
});
test('entitlement known conflict clears only attempted original and retains raw fields for explicit review',async()=>{
 const {controller}=setup({grantAccountEntitlement:async()=>{throw new ApiError('conflict','changed',412);}});await controller.loadSources();fillGrant(controller);assert.equal(await controller.issueGrant(),false);assert.equal(controller.state.phase,'rejected');assert.equal(controller.state.message,'conflict');assert.equal(controller.state.original,null);assert.equal(controller.state.grantDraft.targetPrincipalId,grant().targetPrincipalId);
});
test('entitlement forbidden clears source context receipts originals and all privileged raw fields',async()=>{
 const {controller}=setup({grantAccountEntitlement:async()=>{throw new ApiError('forbidden','no',403);}});await controller.loadSources();fillGrant(controller);fillRevoke(controller);controller.editManual('idempotencyKey','private_original_key');controller.editManual('requestFingerprint','private_original_fingerprint');await controller.issueGrant();assert.equal(controller.state.phase,'forbidden');for(const field of ['issuerContext','sourcePolicy','receipt','event','original'])assert.equal(controller.state[field],null);assert.equal(controller.state.grantDraft.targetPrincipalId,'');assert.equal(controller.state.revokeDraft.periodId,'');assert.equal(controller.state.manualDraft.idempotencyKey,'');assert.equal(controller.state.manualDraft.requestFingerprint,'');assert.equal(controller.canGrant,false);
});
test('entitlement session replacement clears privileged state and late 401 never erases successor',async()=>{
 let finish;const {controller,session}=setup({grantAccountEntitlement:async()=>new Promise((_resolve,reject)=>{finish=reject;})});await controller.loadSources();fillGrant(controller);const pending=controller.issueGrant();while(!finish)await new Promise(resolve=>setImmediate(resolve));session.switchSession({principalId:issuer,sessionEpoch:1,accessToken:'replacement'});const successor=session.capture();finish(new ApiError('authentication','old',401));assert.equal(await pending,false);assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.grantDraft.targetPrincipalId,'');assert.equal(session.capture(),successor);
});
test('entitlement all copy and finite status resources are explicit bilingual with matching placeholders',()=>{
 for(const [key,entry] of Object.entries(entitlementCatalog)){const params=Object.fromEntries([...entry.en.matchAll(/\{([A-Za-z][A-Za-z0-9_]*)\}/g)].map(match=>[match[1],'literal']));assert.equal(translate(entitlementCatalog,'en-US',key,params),entry.en.replace(/\{[A-Za-z][A-Za-z0-9_]*\}/g,'literal'));assert.equal(typeof translate(entitlementCatalog,'zh-CN',key,params),'string');assert.ok(entry.zh);assert.notEqual(entry.en,entry.zh);}
 for(const key of ['message.reconciling','message.notLocated'])assert.match(entitlementCatalog[key].zh,/原|回滚|提交/);
});

test('entitlement controller owns exact copied-reference drafts and locale rerenders cannot discard invalid raw fields',async()=>{
 const {controller}=setup();await controller.loadSources();const query=fixture('AccountEntitlementOriginalReadQueryV1');for(const [field,value] of Object.entries(query))controller.editManual(field,value);assert.equal(controller.canInspectManual,true);controller.editGrant('validUntil',' invalid literal 🌌 ');const raw=controller.state.grantDraft.validUntil;for(const locale of ['zh-CN','en-US'])translate(entitlementCatalog,locale,'manual');assert.equal(controller.state.grantDraft.validUntil,raw);assert.equal(await controller.inspectManual(),true);assert.deepEqual(controller.state.original,query);controller.dispose();assert.equal(controller.state.manualDraft.idempotencyKey,'');assert.equal(controller.state.grantDraft.validUntil,'');
});

test('entitlement source reads detach stale metadata and reject a regressed current policy without clearing local drafts',async()=>{
 let source=fixture('PerformancePolicySnapshotV1');const {controller}=setup({getCurrentPerformancePolicy:async()=>source});await controller.loadSources();controller.editGrant('targetPrincipalId',' keep raw ');const original=structuredClone(controller.state.sourcePolicy);source.metadata.publishedBy='mutated caller data';assert.deepEqual(controller.state.sourcePolicy,original);assert.equal(await controller.loadSources(),false);assert.equal(controller.state.sourcePolicy,null);assert.equal(controller.state.issuerContext,null);assert.equal(controller.state.grantDraft.targetPrincipalId,' keep raw ');assert.equal(controller.state.message,'readFailed');
});

test('entitlement verified issuer survives a policy503 so revocation remains independent of source policy availability',async()=>{
 const {controller}=setup({getCurrentPerformancePolicy:async()=>{throw new ApiError('unavailable','source unavailable',503);}});
 assert.equal(await controller.loadSources(),true);fillRevoke(controller);fillGrant(controller);
 assert.deepEqual(controller.state.issuerContext,fixture('PerformanceAccountIssuerContextV1'));
 assert.equal(controller.state.sourcePolicy,null);assert.equal(controller.state.message,'sourceUnavailable');assert.equal(controller.canGrant,false);assert.equal(controller.canRevoke,true);
 assert.equal(await controller.revokeGrant(),true);
});
