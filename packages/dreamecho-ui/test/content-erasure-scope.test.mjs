import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {decodeDraftSnapshot} from '../src/content-drafts.ts';
import {decodeRevisionSnapshot} from '../src/content-revisions.ts';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi} from '../src/api.ts';
const fixture=n=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${n}.json`,import.meta.url),'utf8'));
test('both Content erased readers require an explicit finite scope and preserve its exact extent',async()=>{
 for(const [name,decode] of [['ContentDraftErasedSnapshot',decodeDraftSnapshot],['ContentRevisionErased',decodeRevisionSnapshot]]){
  const base=fixture(name);for(const scope of ['logical_revision','owner_body_hash']){const value={...base,erasureScope:scope};assert.deepEqual(await decode(value),value);}
  const missing=structuredClone(base);delete missing.erasureScope;await assert.rejects(()=>decode(missing));for(const scope of ['',null,'all','unknown',[]])await assert.rejects(()=>decode({...base,erasureScope:scope}));
 }
});
test('Content original-read HTTP proofs keep logical/global scope without inferring a wider retirement',async()=>{
 const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});let value,status=200;const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(value,{status})});
 for(const scope of ['logical_revision','owner_body_hash']){
  value=fixture('ContentPackageCreationErased');value.snapshot.erasureScope=scope;const query={idempotencyKey:value.receipt.idempotencyKey,requestFingerprint:value.receipt.requestFingerprint};assert.deepEqual(await api.readContentPackageCreation(query),value);const good=value;value=structuredClone(good);delete value.snapshot.erasureScope;await assert.rejects(api.readContentPackageCreation(query),e=>e.kind==='invalid_response');value=good;
  value=fixture('ContentDraftUpdateErased');value.snapshot.erasureScope=scope;const update={packageId:value.receipt.targetId,idempotencyKey:value.receipt.idempotencyKey,requestFingerprint:value.receipt.requestFingerprint};assert.deepEqual(await api.readContentDraftUpdate(update),value);value.snapshot.erasureScope='unspecified';await assert.rejects(api.readContentDraftUpdate(update),e=>e.kind==='invalid_response');
 }
});
