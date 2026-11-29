import test from 'node:test';
import assert from 'node:assert/strict';
import {validateQuoteProcurement} from '../src/quote-procurement.ts';

const hash = 'sha256:'+'a'.repeat(64);
const id = kind => 'de_'+kind+'_'+'1'.repeat(26);
const parent = {owner:hash,input:hash,capability:'chat_text',role:'PLAYER',issued:'2026-11-03T00:00:00Z',expires:'2026-11-03T00:01:00Z'};
function cast() {
  return {kind:'world_actor_cast',schemaVersion:'1',releaseHash:hash,supplierCurrency:'USD',supplierPoolMinor:7,normalCallLimit:1,extraCallLimit:0,extraSupplierPoolMinor:0,explicitPublicOnlyConsent:true,
    actors:[{actorCharacterId:id('character'),mode:'public_only',privateReadConsentHash:'',privatePlanningConsentHash:'',stages:[{stage:'public_realizer',dispatchId:id('dispatch'),providerCallId:id('providercall'),modelKey:'public_text',routeHash:hash,authorizationId:id('actorstageauth'),outputRightsHash:hash,supplierUpperBoundMinor:7,maxOutputTokens:512}]}]};
}
test('quote procurement preserves explicit cast stage count and supplier ceiling',()=>{
  assert.doesNotThrow(()=>validateQuoteProcurement(cast(),parent));
  for (const change of [c=>c.normalCallLimit=2,c=>c.supplierPoolMinor=6,c=>c.explicitPublicOnlyConsent=false,c=>c.actors[0].privateReadConsentHash=hash,c=>c.actors[0].stages[0].supplierUpperBoundMinor=8,c=>c.kind='unknown',c=>c.unreviewedField=true]) {
    const c=cast();change(c);assert.throws(()=>validateQuoteProcurement(c,parent));
  }
});
test('quote procurement rejects duplicate physical calls and wrong account role',()=>{
  const c=cast();c.actors.push({...structuredClone(c.actors[0]),actorCharacterId:'de_character_'+'2'.repeat(26)});c.normalCallLimit=2;c.supplierPoolMinor=14;
  assert.throws(()=>validateQuoteProcurement(c,parent));
  assert.throws(()=>validateQuoteProcurement(cast(),{...parent,role:'AUTHOR'}));
});
