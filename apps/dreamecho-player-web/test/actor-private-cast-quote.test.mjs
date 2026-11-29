import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {decodeActorPrivateCastQuoteReview,actorPrivateCastQuoteCurrent} from '../src/actor-private-cast-quote.ts';

// NOT_RUN. Uses the real shared decoder plus original Commerce wire golden.
// Requires Root to install both closed V2 validators. No fake DB or provider.
const id=(kind,n)=>`de_${kind}_${String(n).padStart(26,'0')}`,hash='sha256:'+'a'.repeat(64);
async function fixture(change=()=>{}){
 const quote=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/PerformanceRetailQuoteV1Paid.json',import.meta.url),'utf8'));
 const procurement={kind:'world_actor_cast',schemaVersion:'1',releaseHash:hash,supplierCurrency:'USD',supplierPoolMinor:40,normalCallLimit:4,extraCallLimit:0,extraSupplierPoolMinor:0,explicitPublicOnlyConsent:false,actors:[1,2].map(n=>({actorCharacterId:id('character',n),mode:'private_then_public',privateReadConsentHash:hash,privatePlanningConsentHash:hash,stages:['private_planner','public_realizer'].map((stage,j)=>({stage,dispatchId:id('dispatch',2*n+j),providerCallId:id('providercall',2*n+j),modelKey:j===0?'private_model':'public_model',routeHash:hash,authorizationId:id('actorstageauth',2*n+j),outputRightsHash:hash,supplierUpperBoundMinor:10,maxOutputTokens:256}))}))};
 change(procurement);quote.terms.schemaVersion='2';quote.terms.procurement=procurement;quote.metadata.contentHash=await jsonFingerprint(quote.terms);quote.metadata.etag='"dreamecho-performance-quote-'+(await jsonFingerprint({quoteId:quote.metadata.quoteId,contentHash:quote.metadata.contentHash,issuedAt:quote.metadata.issuedAt,expiresAt:quote.metadata.expiresAt})).slice(7)+'"';
 const {kind,...child}=procurement,plan={...child,quoteId:quote.metadata.quoteId,quoteHash:quote.metadata.contentHash,scopeHash:quote.terms.ownerScopeHash,inputHash:quote.terms.task.inputHash,userChargeUnits:quote.terms.price.chargeUnits,expiresAt:quote.metadata.expiresAt};
 const frozen={kind,planHash:await jsonFingerprint(plan),plan},binding={instanceId:id('instance',1),branchId:quote.terms.task.purpose.branchId,ownerScopeHash:quote.terms.ownerScopeHash,inputHash:quote.terms.task.inputHash,expectedWorldRevision:quote.terms.task.purpose.expectedWorldRevision,characterIds:procurement.actors.map(a=>a.actorCharacterId)};
 return {quote,frozen,binding};
}
const decode=f=>decodeActorPrivateCastQuoteReview(JSON.stringify(f.quote),JSON.stringify(f.frozen),f.binding);
test('complete parent and frozen child keep every actor/model and one total acceptance',async()=>{
 const f=await fixture(),view=await decode(f);assert.equal(view.actors.length,2);assert.equal(view.normalCallLimit,4);assert.equal(view.chargeUnits,f.quote.terms.price.chargeUnits);assert.deepEqual(view.actors[0].stages.map(s=>s.modelKey),['private_model','public_model']);assert.equal(view.acceptance.actorPrivateCastPlanHash,f.frozen.planHash);assert.equal(view.acceptance.priceAcceptance.taskHash,await jsonFingerprint(f.quote.terms.task));assert.ok(Object.isFrozen(view)&&Object.isFrozen(view.actors)&&Object.isFrozen(view.actors[0].stages[0]));
 f.quote.terms.procurement.actors[0].stages[0].modelKey='changed_after_review';assert.equal(view.actors[0].stages[0].modelKey,'private_model');assert.equal(actorPrivateCastQuoteCurrent(view,Date.parse(view.expiresAt)-1),true);assert.equal(actorPrivateCastQuoteCurrent(view,Date.parse(view.expiresAt)),false);
});
test('a newly hashed sidecar cannot omit a private call from the actual parent',async()=>{
 const f=await fixture();f.frozen.plan.actors[0].stages.shift();f.frozen.planHash=await jsonFingerprint(f.frozen.plan);await assert.rejects(decode(f));
});
test('valid JSON and fresh hashes cannot disguise repeated authority or insufficient normal pool',async()=>{
 for(const change of[p=>{p.actors[1].stages[0].authorizationId=p.actors[0].stages[0].authorizationId;},p=>{p.normalCallLimit=3;p.extraCallLimit=1;p.extraSupplierPoolMinor=10;},p=>{p.supplierPoolMinor=39;},p=>{p.actors[0].privatePlanningConsentHash='';},p=>{p.actors[0].stages[0].privateThought='must never enter quote';}])await assert.rejects(decode(await fixture(change)));
});
test('review is bound to current exact input, World and complete cast',async()=>{
 for(const change of[b=>{b.branchId=id('branch',99);},b=>{b.inputHash='sha256:'+'b'.repeat(64);},b=>{b.expectedWorldRevision++;},b=>{b.characterIds.pop();}]){const f=await fixture();change(f.binding);await assert.rejects(decode(f));}
});
test('duplicate JSON keys never become a second interpretation of one accepted plan',async()=>{
 const f=await fixture(),raw=JSON.stringify(f.frozen).replace('"kind":"world_actor_cast"','"kind":"world_actor_cast","kind":"world_actor_cast"');await assert.rejects(decodeActorPrivateCastQuoteReview(JSON.stringify(f.quote),raw,f.binding));
});
