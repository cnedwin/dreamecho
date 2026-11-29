import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {canonicalJson,jsonFingerprint} from '../src/fingerprint.ts';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi,ApiError} from '../src/api.ts';
import {
  validatePerformancePreferenceDefinition,validateReplacePerformancePreferencesRequest,
  validateGrantAccountEntitlementRequest,validateRevokeAccountEntitlementRequest,
  validatePerformancePreferenceOriginalQuery,validateAccountEntitlementOriginalQuery,
  decodeCustomerPerformanceCatalog,decodeCustomerPerformanceAccountState,
  decodePerformancePreferenceWrite,decodePerformancePreferenceOriginal,
  decodeAccountEntitlementWrite,decodeAccountEntitlementOriginal,
  decodePerformanceAccountIssuerContext,performancePreferenceFingerprint,
  accountEntitlementGrantFingerprint,accountEntitlementRevokeFingerprint,
  performancePreferenceEntityTag,performanceAccountScopeHash,
  parsePerformanceAccountJson,readPerformanceAccountJson,
} from '../src/performance-accounts.ts';

const fixture=name=>JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/'+name+'.json',import.meta.url),'utf8'));
const owner=fixture('PerformancePreferenceMetadataV1').principalId;
const ownerScope=fixture('PerformancePreferenceMetadataV1').ownerScopeHash;
const issuer=fixture('AccountEntitlementReceiptV1').issuerPrincipalId;
const issuerScope=fixture('AccountEntitlementReceiptV1').issuerScopeHash;
const preferenceProof=()=>({...fixture('PerformancePreferenceOriginalReadQueryV1'),principalId:owner,request:fixture('ReplacePerformancePreferencesRequest'),ifMatch:fixture('PerformancePreferenceMetadataV1Empty').etag});
const grantProof=()=>({...fixture('AccountEntitlementOriginalReadQueryV1'),issuerPrincipalId:issuer,request:fixture('GrantAccountEntitlementRequest'),ifMatch:fixture('PerformancePolicyMetadataV1').etag});
const revokeProof=()=>({...fixture('AccountEntitlementOriginalReadQueryV1Revocation'),issuerPrincipalId:issuer,request:fixture('RevokeAccountEntitlementRequest')});

test('performance account canonical goldens bind all hashes and preserve detached Unicode money zero false null',async()=>{
  const catalog=fixture('CustomerPerformanceCatalogV1'),state=fixture('CustomerPerformanceAccountStateV1');
  assert.deepEqual(await decodeCustomerPerformanceCatalog(catalog),catalog);
  assert.deepEqual(await decodeCustomerPerformanceAccountState(state,{principalId:owner,ownerScopeHash:ownerScope}),state);
  assert.deepEqual(await decodePerformancePreferenceWrite(fixture('PerformancePreferenceWriteResultV1'),preferenceProof()),fixture('PerformancePreferenceWriteResultV1'));
  assert.deepEqual(await decodeAccountEntitlementWrite(fixture('AccountEntitlementWriteResultV1'),grantProof()),fixture('AccountEntitlementWriteResultV1'));
  assert.deepEqual(await decodeAccountEntitlementWrite(fixture('AccountEntitlementWriteResultV1Revocation'),revokeProof()),fixture('AccountEntitlementWriteResultV1Revocation'));
  assert.deepEqual(decodePerformanceAccountIssuerContext(fixture('PerformanceAccountIssuerContextV1')),fixture('PerformanceAccountIssuerContextV1'));
  const result=await decodeCustomerPerformanceCatalog(catalog);result.definition.offers[0].label.en='changed';assert.notEqual(result.definition.offers[0].label.en,catalog.definition.offers[0].label.en);
});

test('performance account source admission rejects duplicate keys malformed scalars numbers and prospective budgets',()=>{
  for(const raw of ['{"x":1,"\\u0078":2}','\ufeff{}','{"x":"\\ud800"}','{"x":9007199254740991.1}','{"x":1.00000000000000001}','{"x":1e10000}','{"x":1e-10000}','{"x":9007199254740992}'])assert.throws(()=>parsePerformanceAccountJson(raw),raw);
  for(const raw of ['{"x":0}','{"x":1.0}','{"x":1e3}','{"x":9007199254740991}','{"x":"🌌 é"}'])assert.deepEqual(parsePerformanceAccountJson(raw),JSON.parse(raw));
  assert.throws(()=>parsePerformanceAccountJson('['.repeat(25)+'0'+']'.repeat(25)));
  assert.throws(()=>parsePerformanceAccountJson('{"x":"'+'a'.repeat(4096)+'"}',4096));
  const boundary='{"x":"'+'a'.repeat(4088)+'"}';assert.equal(new TextEncoder().encode(boundary).length,4096);assert.deepEqual(parsePerformanceAccountJson(boundary,4096),JSON.parse(boundary));
});

test('performance account definitions reject duplicate out-of-order slots and preserve explicit empty clears',()=>{
  const source=fixture('PerformancePreferenceDefinitionV1');assert.deepEqual(validatePerformancePreferenceDefinition(source),source);
  assert.deepEqual(validatePerformancePreferenceDefinition(fixture('PerformancePreferenceDefinitionV1Empty')),fixture('PerformancePreferenceDefinitionV1Empty'));
  for(const mutate of [v=>v.schemaVersion=1,v=>v.secret=true,v=>delete v.selectedModeKey,v=>v.offerSelections.reverse(),v=>v.offerSelections[1]=v.offerSelections[0],v=>v.offerSelections[0].modeKey=null,v=>v.offerSelections[6].modeKey='quick_chat',v=>v.offerSelections[0].offerKey+='\n',v=>v.offerSelections[0].hidden='secret']){const value=structuredClone(source);mutate(value);assert.throws(()=>validatePerformancePreferenceDefinition(value));}
});

test('performance account request and original scope fields are closed mandatory and literal',()=>{
  for(const [name,validate] of [['ReplacePerformancePreferencesRequest',validateReplacePerformancePreferencesRequest],['GrantAccountEntitlementRequest',validateGrantAccountEntitlementRequest],['RevokeAccountEntitlementRequest',validateRevokeAccountEntitlementRequest],['PerformancePreferenceOriginalReadQueryV1',validatePerformancePreferenceOriginalQuery],['AccountEntitlementOriginalReadQueryV1',validateAccountEntitlementOriginalQuery],['AccountEntitlementOriginalReadQueryV1Revocation',validateAccountEntitlementOriginalQuery]]){
    const source=fixture(name);assert.deepEqual(validate(source),source);
    for(const field of Object.keys(source)){const value=structuredClone(source);delete value[field];assert.throws(()=>validate(value));}
    assert.throws(()=>validate({...source,issuerEnabled:true}));
    const field=Object.hasOwn(source,'ownerScopeHash')?'ownerScopeHash':'issuerScopeHash';assert.throws(()=>validate({...source,[field]:source[field]+'\n'}));
  }
  assert.throws(()=>validateGrantAccountEntitlementRequest({...fixture('GrantAccountEntitlementRequest'),origin:'verified_payment'}));
  assert.throws(()=>validateGrantAccountEntitlementRequest({...fixture('GrantAccountEntitlementRequest'),validUntil:'2026-10-30T00:00:00Z'}));
});

test('performance account catalog rejects private fields broken references disabled defaults and nonexact prices',async()=>{
  const source=fixture('CustomerPerformanceCatalogV1');
  for(const change of [v=>v.definition.providerModelKey='private',v=>v.definition.offers[0].routeKey='private',v=>v.definition.offers[0].fixedDiamondUnits='1\n',v=>v.definition.offers[0].fixedDiamondUnits=0,v=>v.definition.offers[0].capability='director_text',v=>v.definition.offers.push(v.definition.offers[0]),v=>v.definition.modes.reverse(),v=>v.definition.modes[0].defaultTtsOfferKey=v.definition.modes[0].defaultTextOfferKey,v=>v.definition.modes[0].enabled=false,v=>v.definition.modes[0].textOfferKeys=['missing'],v=>v.definition.subscriptions[0].quotaPolicyKeys=[],v=>v.definition.availability.execution='available',v=>v.etag='W/'+v.etag]){const value=structuredClone(source);change(value);await assert.rejects(()=>decodeCustomerPerformanceCatalog(value));}
});

test('performance account original recovery recomputes requests rather than trusting matching forged query fingerprints',async()=>{
  for(const [name,decode,proof] of [['PerformancePreferenceWriteResultV1',decodePerformancePreferenceOriginal,fixture('PerformancePreferenceOriginalReadQueryV1')],['AccountEntitlementWriteResultV1',decodeAccountEntitlementOriginal,fixture('AccountEntitlementOriginalReadQueryV1')],['AccountEntitlementWriteResultV1Revocation',decodeAccountEntitlementOriginal,fixture('AccountEntitlementOriginalReadQueryV1Revocation')]]){
    const value=fixture(name);assert.deepEqual(await decode(value,proof),value);
    value.receipt.requestFingerprint='sha256:'+'0'.repeat(64);await assert.rejects(()=>decode(value,{...proof,requestFingerprint:value.receipt.requestFingerprint}));
    assert.deepEqual(await decode({kind:'not_located'},proof),{kind:'not_located'});
    await assert.rejects(()=>decode({kind:'not_located',authorizesRetry:true},proof));
  }
});

test('performance account located receipts bind exact predecessor actor target scope and captured request',async()=>{
  for(const [name,decode,proof,mutations] of [
    ['PerformancePreferenceWriteResultV1',decodePerformancePreferenceWrite,preferenceProof(),[v=>v.receipt.previousMetadata.revision++,v=>v.receipt.ownerScopeHash='sha256:'+'e'.repeat(64),v=>v.receipt.metadata.principalId=issuer,v=>v.receipt.acceptedCatalogTag='"dreamecho-capability-catalog-'+'1'.repeat(64)+'"',v=>v.snapshot.definition.offerSelections.reverse()]],
    ['AccountEntitlementWriteResultV1',decodeAccountEntitlementWrite,grantProof(),[v=>v.event.benefits.quotaPolicies=[],v=>v.event.issuerScopeHash=ownerScope,v=>v.receipt.issuerPrincipalId=owner,v=>v.receipt.targetPrincipalId=issuer,v=>v.event.benefitsHash='sha256:'+'0'.repeat(64),v=>v.receipt.previousEntitlementRevision++]]]){
    for(const mutate of mutations){const value=fixture(name);mutate(value);await assert.rejects(()=>decode(value,proof));}
  }
  await assert.rejects(()=>decodePerformancePreferenceWrite(fixture('PerformancePreferenceWriteResultV1'),{...preferenceProof(),ownerScopeHash:'sha256:'+'0'.repeat(64)}));
  await assert.rejects(()=>decodeAccountEntitlementWrite(fixture('AccountEntitlementWriteResultV1'),{...grantProof(),ifMatch:fixture('CustomerPerformanceCatalogV1').etag}));
});

test('performance account pure hashes separate tenant and region without changing public catalog identity',async()=>{
  const scopes=await Promise.all([['a','region-a'],['b','region-a'],['a','region-b']].map(([tenant,region])=>performanceAccountScopeHash({tenantId:'de_tenant_'+tenant.repeat(26),principalId:owner,region})));
  assert.equal(scopes[0],ownerScope);assert.equal(new Set(scopes).size,3);
  const metadata=fixture('PerformancePreferenceMetadataV1Empty');const tags=await Promise.all(scopes.map(ownerScopeHash=>performancePreferenceEntityTag({...metadata,ownerScopeHash})));assert.equal(new Set(tags).size,3);
  const pref=fixture('ReplacePerformancePreferencesRequest');assert.equal(await performancePreferenceFingerprint(metadata.etag,pref),fixture('PerformancePreferenceReceiptV1').requestFingerprint);
  assert.equal(await accountEntitlementGrantFingerprint(fixture('PerformancePolicyMetadataV1').etag,fixture('GrantAccountEntitlementRequest')),fixture('AccountEntitlementReceiptV1').requestFingerprint);
  const revoked=fixture('AccountEntitlementWriteResultV1Revocation');assert.equal(await accountEntitlementRevokeFingerprint(revoked.event.periodId,fixture('RevokeAccountEntitlementRequest')),revoked.receipt.requestFingerprint);
});

test('performance account read verifies coherent periods unions independent resolutions and rejects silent fallback',async()=>{
  const source=fixture('CustomerPerformanceAccountStateV1');
  for(const mutate of [v=>v.body.principalId=issuer,v=>v.body.ownerScopeHash=issuerScope,v=>v.body.activeModeKeys.reverse(),v=>v.body.grantedModeKeys=['quick_chat'],v=>v.body.periods[0].benefitsAvailable=false,v=>v.body.periods[0].state='scheduled',v=>v.body.nextTransitionAt=null,v=>v.body.offerResolutions.reverse(),v=>v.body.offerResolutions[0].effectiveOfferKey=v.body.offerResolutions[1].effectiveOfferKey,v=>v.body.offerResolutions[0].reason='not_entitled',v=>v.body.modes[0].eligible=false,v=>v.body.periods[0].issuerPrincipalId=issuer]){const value=structuredClone(source);mutate(value);value.contentHash=await jsonFingerprint(value.body);await assert.rejects(()=>decodeCustomerPerformanceAccountState(value,{principalId:owner,ownerScopeHash:ownerScope}));}
});

test('performance account decoding snapshots input and proof before any asynchronous hash completes',async()=>{
  const source=fixture('CustomerPerformanceAccountStateV1'),expected=structuredClone(source),pending=decodeCustomerPerformanceAccountState(source,{principalId:owner,ownerScopeHash:ownerScope});source.body.preferences.definition.selectedModeKey='soul_mate';source.body.periods=[];assert.deepEqual(await pending,expected);
  const value=fixture('AccountEntitlementWriteResultV1'),original=structuredClone(value),proof=grantProof(),writing=decodeAccountEntitlementWrite(value,proof);value.event.validUntil='invalid';proof.issuerScopeHash='mutated';proof.request.origin='verified_payment';assert.deepEqual(await writing,original);
});

test('performance account empty rights and missing defaults report literal not-selected slots without implicit Quick Chat',async()=>{
  const source=fixture('CustomerPerformanceAccountStateV1'),body=source.body;
  body.preferences={metadata:fixture('PerformancePreferenceMetadataV1Empty'),definition:fixture('PerformancePreferenceDefinitionV1Empty')};
  body.periods=[];body.nextTransitionAt=null;body.entitlementRevision=0;body.grantedModeKeys=[];body.activeModeKeys=[];
  body.modes=body.modes.map(row=>({...row,eligible:false,reason:'not_entitled'}));
  body.offerResolutions=body.offerResolutions.map((row,index)=>({...row,preferredOfferKey:null,effectiveOfferKey:null,source:index<6?'policy_default':'none',selectionState:index<6?'unavailable':'not_selected',reason:index<6?'not_entitled':'not_selected'}));
  source.contentHash=await jsonFingerprint(body);assert.deepEqual(await decodeCustomerPerformanceAccountState(source),source);
  body.catalog.definition.modes[0].defaultTextOfferKey=null;
  body.catalog.contentHash=await jsonFingerprint(body.catalog.definition);body.catalog.etag='"dreamecho-capability-catalog-'+body.catalog.contentHash.slice(7)+'"';
  Object.assign(body.offerResolutions[0],{source:'none',selectionState:'not_selected',reason:'not_entitled'});
  source.contentHash=await jsonFingerprint(body);assert.deepEqual(await decodeCustomerPerformanceAccountState(source),source);
  body.catalog.definition=fixture('CustomerPerformanceCatalogDefinitionV1NotConfigured');body.catalog.contentHash=await jsonFingerprint(body.catalog.definition);body.catalog.etag='"dreamecho-capability-catalog-'+body.catalog.contentHash.slice(7)+'"';
  body.modes=body.modes.map(row=>({...row,reason:'catalog_not_configured'}));
  body.offerResolutions=body.offerResolutions.map((row,index)=>({...row,source:'none',selectionState:'not_selected',reason:index<6?'catalog_not_configured':'not_selected'}));
  source.contentHash=await jsonFingerprint(body);assert.deepEqual(await decodeCustomerPerformanceAccountState(source),source);
});

test('performance account fixture flag-off preserves historical preferences while unrestricted nonchat stays independent',async()=>{
  const source=fixture('CustomerPerformanceAccountStateV1'),body=source.body;
  body.periods[0].origin='development_fixture';body.periods[0].benefitsAvailable=false;
  body.grantedModeKeys=[];body.activeModeKeys=[];body.modes=body.modes.map(row=>({...row,eligible:false,reason:'origin_unavailable'}));
  body.offerResolutions=body.offerResolutions.map((row,index)=>index<6?{...row,effectiveOfferKey:null,selectionState:'unavailable',reason:'origin_unavailable'}:row);
  source.contentHash=await jsonFingerprint(body);assert.deepEqual(await decodeCustomerPerformanceAccountState(source),source);
  assert.equal(body.preferences.definition.selectedModeKey,'deep_story');assert.equal(body.offerResolutions[6].selectionState,'eligible');
  body.offerResolutions[0].source='policy_default';source.contentHash=await jsonFingerprint(body);await assert.rejects(()=>decodeCustomerPerformanceAccountState(source));
});

test('performance account exact fixed-string serializer matches the twelve PostgreSQL JCS escape oracle vectors',async()=>{
  const vectors=[
    ['ordinary','376019ea567d5cef6e347d220607fdb25296af10cc8d63332b8ecd20b85a158a'],
    ['<>&','fe1273ef6baad11afc2f756b834b4bd59da3a495ebe0d9b9b1dd35a19ad155bd'],
    ['quote"backslash\\','3d2d9906907cf712500ed05b7dce69733c71641874cc208751359e83d7f7e305'],
    ['literal\\u2028','73a4857ca35cbd1f9223df56767667d263342f9344d5df28899ea56311b41693'],
    ['actual\u2028line\u2029end','d0aa955a4697cfaa3b55e9c55c1b8ac5445bae3950e697b50f072507a5ec2891'],
    ['汉字 🌌','100d920dd5d548f2ea18ff34a4d3b60a3d4197d080ebd573540c9557fd9027b7'],
    ['é','9a01e7f020712723f80c71122ec99809f374c97ca8efc4764e9af009214f6acd'],
    ['é','66f3c47cfe7c4bf8ea7c03050596c08f1cca564b7f2d2837b4850ce353c6a25c'],
    ['/solidus/','e72c7355c0e448c5977f4b692bc8c51bfa105ca0d957cff2ceb4191a0deb1d96'],
    ['\b\f\n\r\t\x01\x1f','f8a2babe8c15d3c4fccfb954ebdf98422d3ebe0078bb8223d75f4ad1b1a3c1b6'],
    ['DEL\x7f','84ecd599f641551f021e379a71535afeaace0e04b03f2ea69ffc9240a9bb65e0'],
    ['zero\u200bwidth','38115dc9f6cb199f5f34035b005055aaa49340024f143d941694451dab2014a6'],
  ];
  for(const [value,hash] of vectors)assert.equal(await performanceAccountScopeHash({tenantId:value+'tenant',principalId:value+'principal',region:value+'region'}),'sha256:'+hash,JSON.stringify(value));
});

test('performance account virtual zero predecessor cannot invent a nonempty content hash even with a recomputed tag and query',async()=>{
  const value=fixture('PerformancePreferenceWriteResultV1');
  value.receipt.previousMetadata.contentHash='sha256:'+'e'.repeat(64);
  value.receipt.previousMetadata.etag=await performancePreferenceEntityTag(value.receipt.previousMetadata);
  value.receipt.requestFingerprint=await performancePreferenceFingerprint(value.receipt.previousMetadata.etag,fixture('ReplacePerformancePreferencesRequest'));
  const query={...fixture('PerformancePreferenceOriginalReadQueryV1'),requestFingerprint:value.receipt.requestFingerprint};
  await assert.rejects(()=>decodePerformancePreferenceOriginal(value,query));
});

test('performance account transition compares exact nanosecond instants while preserving different fractional source spellings',async()=>{
  const source=fixture('CustomerPerformanceAccountStateV1');
  source.body.periods[0].validUntil='2026-11-30T00:00:00.123Z';
  source.body.nextTransitionAt='2026-11-30T00:00:00.123000Z';
  source.contentHash=await jsonFingerprint(source.body);
  assert.deepEqual(await decodeCustomerPerformanceAccountState(source),source);
  source.body.nextTransitionAt='2026-11-30T00:00:00.123000001Z';source.contentHash=await jsonFingerprint(source.body);
  await assert.rejects(()=>decodeCustomerPerformanceAccountState(source));
});

test('performance account bounded reader cancels oversize invalid UTF8 duplicate and stalled obsolete reads',async()=>{
  for(const response of [new Response('{"a":0,"\\u0061":1}'),new Response(new Uint8Array([123,34,120,34,58,34,0xff,34,125])),new Response('\ufeff{}'),new Response(' '.repeat(65537))])await assert.rejects(()=>readPerformanceAccountJson(response,new AbortController().signal,()=>{},65536));
  let cancelled=false;const signal=new AbortController();const stream=new ReadableStream({start(controller){controller.enqueue(new TextEncoder().encode('{"x":'));},cancel(){cancelled=true;}});const reading=readPerformanceAccountJson(new Response(stream),signal.signal,()=>{},65536);signal.abort();await assert.rejects(reading);assert.equal(cancelled,true);
});

function apiFor(principal,response){const session=new SessionManager();session.switchSession({principalId:principal,sessionEpoch:1,accessToken:'opaque'});const calls=[];const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{calls.push({url,init});return response(url,init,calls.length);}});return {api,session,calls};}
test('performance account API uses exact eight routes methods preconditions tags and body-free reads',async()=>{
  const responses=[fixture('CustomerPerformanceCatalogV1'),fixture('CustomerPerformanceAccountStateV1'),fixture('PerformancePreferenceWriteResultV1'),fixture('PerformancePreferenceWriteResultV1')];
  const player=apiFor(owner,(_url,_init,n)=>Response.json(responses[n-1],{headers:n===1?{ETag:responses[0].etag}:n===3?{ETag:responses[2].receipt.metadata.etag}:{}}));
  await player.api.getCustomerPerformanceCatalog();await player.api.getCustomerPerformanceAccountState();const proof=preferenceProof();await player.api.replacePerformancePreferences(proof.request,proof.idempotencyKey,proof.ifMatch);await player.api.readOriginalPerformancePreferenceOperation(fixture('PerformancePreferenceOriginalReadQueryV1'));
  assert.deepEqual(player.calls.map(c=>[new URL(c.url).pathname,c.init.method]),[['/api/dreamecho/v1/performance-capability-catalog','GET'],['/api/dreamecho/v1/performance-account','GET'],['/api/dreamecho/v1/performance-preferences','PUT'],['/api/dreamecho/v1/performance-preference-original-read-queries','POST']]);
  const grant=grantProof(),revoke=revokeProof(),period=fixture('EntitlementPeriodId');const bodies=[fixture('PerformanceAccountIssuerContextV1'),fixture('AccountEntitlementWriteResultV1'),fixture('AccountEntitlementWriteResultV1Revocation'),fixture('AccountEntitlementWriteResultV1')];
  const operator=apiFor(issuer,(_url,_init,n)=>Response.json(bodies[n-1],{status:n===2?201:200,headers:n===2||n===3?{ETag:bodies[n-1].receipt.metadata.etag}:{}}));
  await operator.api.getPerformanceAccountIssuerContext();await operator.api.grantAccountEntitlement(grant.request,grant.idempotencyKey,grant.ifMatch);await operator.api.revokeAccountEntitlement(period,revoke.request,revoke.idempotencyKey);await operator.api.readOriginalAccountEntitlementOperation(fixture('AccountEntitlementOriginalReadQueryV1'));
  assert.deepEqual(operator.calls.map(c=>[new URL(c.url).pathname,c.init.method]),[['/api/dreamecho/v1/performance-account-issuer-context','GET'],['/api/dreamecho/v1/account-entitlement-grants','POST'],['/api/dreamecho/v1/account-entitlement-grants/'+period+'/revocations','POST'],['/api/dreamecho/v1/account-entitlement-original-read-queries','POST']]);
  for(const [calls,writes] of [[player.calls,[2]],[operator.calls,[1,2]]])for(const [i,call] of calls.entries()){assert.equal(call.init.headers['Idempotency-Key']!==undefined,writes.includes(i));assert.equal(call.init.redirect,'error');assert.equal(call.init.credentials,'omit');if(call.init.method==='GET')assert.equal(call.init.body,undefined);}
  assert.equal(player.calls[2].init.headers['If-Match'],proof.ifMatch);assert.equal(operator.calls[1].init.headers['If-Match'],grant.ifMatch);assert.equal(operator.calls[2].init.headers['If-Match'],undefined);
});

test('performance account API session replacement and late authorization failures never admit obsolete private data',async()=>{
  let finish;const current=apiFor(owner,()=>new Promise(resolve=>{finish=resolve;}));const pending=current.api.getCustomerPerformanceAccountState();current.session.switchSession({principalId:owner,sessionEpoch:1,accessToken:'replacement'});const replacement=current.session.capture();finish(Response.json(fixture('CustomerPerformanceAccountStateV1')));await assert.rejects(pending);assert.equal(current.session.capture(),replacement);
  let late;const old=apiFor(issuer,()=>new Promise(resolve=>{late=resolve;}));const request=old.api.getPerformanceAccountIssuerContext();old.session.switchSession({principalId:issuer,sessionEpoch:1,accessToken:'successor'});const successor=old.session.capture();late(Response.json({},{status:401}));await assert.rejects(request);assert.equal(old.session.capture(),successor);
});

test('performance account API validates original request before fetch and keeps unknown outcomes read-only',async()=>{
  const {api,calls}=apiFor(owner,()=>Response.json({...fixture('ProblemDetails'),status:503,errorCode:'DREAMECHO_OPERATION_UNKNOWN_OUTCOME'},{status:503}));
  const source=fixture('ReplacePerformancePreferencesRequest');source.entitlementRevision=false;await assert.rejects(async()=>api.replacePerformancePreferences(source,'valid_original_key_01',fixture('PerformancePreferenceTagV1')));assert.equal(calls.length,0);
  await assert.rejects(()=>api.replacePerformancePreferences(fixture('ReplacePerformancePreferencesRequest'),'valid_original_key_01',fixture('PerformancePreferenceMetadataV1Empty').etag),error=>error instanceof ApiError&&error.kind==='unavailable');assert.equal(calls.length,1);
});

test('performance account API rejects wrong success tag status media and nonclosed problems without retry',async()=>{
  const catalog=fixture('CustomerPerformanceCatalogV1');
  for(const respond of [()=>Response.json(catalog),()=>Response.json(catalog,{status:201,headers:{ETag:catalog.etag}}),()=>new Response(canonicalJson(catalog),{headers:{'Content-Type':'text/plain',ETag:catalog.etag}}),()=>Response.json({...fixture('ProblemDetails'),status:409,errorCode:'DREAMECHO_ENTITLEMENT_REVISION_CONFLICT',details:{private:'leak'}},{status:409}),()=>Response.json({...fixture('ProblemDetails'),status:409,errorCode:'DREAMECHO_OPERATION_UNKNOWN_OUTCOME'},{status:409})]){
    const {api,calls}=apiFor(owner,respond);await assert.rejects(()=>api.getCustomerPerformanceCatalog(),error=>error instanceof ApiError&&error.kind==='invalid_response');assert.equal(calls.length,1);
  }
});

test('performance account API freezes outgoing request before network wait and binds current issuer proof',async()=>{
  let finish,wire;const {api}=apiFor(issuer,(_url,init)=>{wire=JSON.parse(init.body);return new Promise(resolve=>{finish=resolve;});});
  const proof=grantProof(),expected=structuredClone(proof.request);const pending=api.grantAccountEntitlement(proof.request,proof.idempotencyKey,proof.ifMatch);
  proof.request.validUntil='2027-01-01T00:00:00Z';proof.request.issuerScopeHash=ownerScope;
  const result=fixture('AccountEntitlementWriteResultV1');finish(Response.json(result,{status:201,headers:{ETag:result.receipt.metadata.etag}}));
  assert.deepEqual(await pending,result);assert.deepEqual(wire,expected);
  const wrong=apiFor(owner,()=>Response.json(result,{status:201,headers:{ETag:result.receipt.metadata.etag}}));
  const original=grantProof();await assert.rejects(()=>wrong.api.grantAccountEntitlement(original.request,original.idempotencyKey,original.ifMatch),error=>error.kind==='invalid_response');
});

test('performance account reader zeroes received private byte buffers after success and cancellation',async()=>{
  const bytes=new TextEncoder().encode('{"owner":"private"}');
  const stream=new ReadableStream({start(controller){controller.enqueue(bytes);controller.close();}});
  assert.deepEqual(await readPerformanceAccountJson(new Response(stream),new AbortController().signal,()=>{}),{owner:'private'});assert.ok(bytes.every(byte=>byte===0));
  const partial=new TextEncoder().encode('{"owner":"');const abort=new AbortController();let received;
  const pending=readPerformanceAccountJson(new Response(new ReadableStream({start(controller){controller.enqueue(partial);received=controller;}})),abort.signal,()=>{});
  await new Promise(resolve=>setImmediate(resolve));abort.abort();await assert.rejects(pending);assert.ok(partial.every(byte=>byte===0));
});
