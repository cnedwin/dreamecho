import './public-scene-transition.test.mjs';
import './generation-adoption.test.mjs';
import './performance-generations.test.mjs';
import './public-choice-consequence.test.mjs';
import test from 'node:test';
import './character-assets.test.mjs';
import './private-playtest.test.mjs';
import './private-authored-choice.test.mjs';
import './content-catalog.test.mjs';
import './content-references.test.mjs';
import './content-erasure-scope.test.mjs';
import './performance-policies.test.mjs';
import './performance-policy-api.test.mjs';
import './performance-accounts.test.mjs';
import './performance-quotes.test.mjs';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { SessionManager } from '../../dreamecho-client-core/src/index.ts';
import { FetchDreamEchoApi, ApiError, readDevelopmentBootstrap, readStudioDevelopmentBootstrap, sessionNetwork } from '../src/api.ts';
import { draftEntityTag } from '../src/content-drafts.ts';
import { jsonFingerprint } from '../src/fingerprint.ts';

const draftFixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
import { preferenceOwner, preferenceProfiles, preferenceReceipt, preferenceCleared, preferenceForgetReceipt } from './preference-fixtures.mjs';

test('explicit address accepts exact Unicode text within the canonical character and byte budget',async()=>{
  const {validateExplicitAddress}=await import('../src/explicit-preferences.ts');
  for(const text of ['River','  River  ','<b>River</b>','🌙'.repeat(80),'e\u0301'.repeat(40),'\ufeff'])assert.equal(validateExplicitAddress(text),text);
  for(const text of ['', 'a'.repeat(81),'🌙'.repeat(81),'\ud800','\udc00','A\nB','A\u0000B','A\u007fB','\u0085','\u00a0\u3000','   ',null,1])assert.throws(()=>validateExplicitAddress(text));
});

test('explicit preference sources require an exact typed source revision hash and governance identity',async()=>{
  const {validateExplicitPreferenceSourceRef}=await import('../src/explicit-preferences.ts');const ref=(await preferenceProfiles()).views[0].facts[0].sourceRefs[0];assert.deepEqual(validateExplicitPreferenceSourceRef(ref),ref);
  for(const mutate of [v=>{v.sourceRevision=0;},v=>{v.sourceRevision='1';},v=>{v.sourceId='de_character_'+'0'.repeat(26);},v=>{v.contentHash='sha256:bad';},v=>{v.private_body='secret';},v=>{v.governanceRevision.permissionRevision=Number.MAX_SAFE_INTEGER+1;},v=>{delete v.governanceRevision.deletionEpoch;}]){const bad=structuredClone(ref);mutate(bad);assert.throws(()=>validateExplicitPreferenceSourceRef(bad));}
});

test('current explicit preferences bind the account view complete source closure and real clocks',async()=>{
  const {decodeCurrentExplicitPreferences}=await import('../src/explicit-preferences.ts');const value=await preferenceProfiles();assert.deepEqual(await decodeCurrentExplicitPreferences(value,preferenceOwner),value);
  const empty={...draftFixture('CurrentProfiles'),availability:'not_initialized'};assert.deepEqual(await decodeCurrentExplicitPreferences(empty,preferenceOwner),empty);
  for(const mutate of [v=>{v.views[0].principalId='de_principal_'+'4'.repeat(26);},v=>{v.views[0].facts[0].visibility.kind='public_scene';},v=>{v.views[0].facts[0].sourceRefs[0].sourceRevision=2;},v=>{v.views[0].sourceManifest.manifestHash='sha256:'+'a'.repeat(64);},v=>{v.views[0].facts[0].value.text='Forged body';},v=>{v.views[0].facts[0].evidenceStatus='inferred';},v=>{v.watermark.profileRevision=0;},v=>{v.views[0].facts[0].scope.permissions.push('generation.use');},v=>{v.views[0].facts[0].supportingEvidence=['de_evidencegroup_'+'0'.repeat(26)];}]){const bad=structuredClone(value);mutate(bad);await assert.rejects(()=>decodeCurrentExplicitPreferences(bad,preferenceOwner));}
  const falseEmpty=structuredClone(empty);falseEmpty.governanceRevision.sourceEpoch=1;await assert.rejects(()=>decodeCurrentExplicitPreferences(falseEmpty,preferenceOwner));
});

test('cleared account preferences retain their persisted profile and effect-based positive clocks',async()=>{
  const {decodeCurrentExplicitPreferences}=await import('../src/explicit-preferences.ts');const cleared=draftFixture('ClearedCurrentProfiles');assert.deepEqual(await decodeCurrentExplicitPreferences(cleared,preferenceOwner),cleared);const active=await preferenceProfiles('A new explicit source',4,3,{sourceSequence:3});assert.deepEqual(await decodeCurrentExplicitPreferences(active,preferenceOwner),active);
  for(const mutate of [v=>{v.availability='not_initialized';},v=>{v.views=[];},v=>{v.profileRevision=0;},v=>{v.views[0].facts=[{value:{text:'Old private name'}}];},v=>{v.views[0].sourceManifest.sources=[{sourceId:'de_source_'+'1'.repeat(26)}];},v=>{v.watermark.sourceSequence=0;},v=>{v.governanceRevision.deletionEpoch=1;},v=>{v.views[0].sourceManifest.manifestHash='sha256:'+'a'.repeat(64);}]){const bad=structuredClone(cleared);mutate(bad);await assert.rejects(()=>decodeCurrentExplicitPreferences(bad,preferenceOwner));}
});

test('the exact shared v2 preference event policy admits feasible safe-counter snapshots only',async t=>{
  const {decodeCurrentExplicitPreferences}=await import('../src/explicit-preferences.ts');const policy=JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/ExplicitPreferenceEventPolicy.json',import.meta.url),'utf8'));
  for(const row of policy.snapshots)await t.test(row.name,async()=>{const value=row.availability==='cleared'?await preferenceCleared(row.E,row.S):await preferenceProfiles('Policy name',row.E,1,{sourceSequence:row.S});value.governanceRevision.deletionEpoch=row.D;value.governanceRevision.suppressionEpoch=row.D;if(value.availability==='available')value.views[0].facts[0].deletionEpoch=row.D;value.views[0].sourceManifest.manifestHash=await jsonFingerprint({sources:value.views[0].sourceManifest.sources,governanceRevision:value.governanceRevision});if(row.valid)assert.deepEqual(await decodeCurrentExplicitPreferences(value,preferenceOwner),value);else await assert.rejects(()=>decodeCurrentExplicitPreferences(value,preferenceOwner));});
});

test('forget receipts are bodyless original proofs and a later setting need not supersede a cleared fact',async()=>{
  const {decodeExplicitPreferenceReceipt,decodeExplicitPreferenceCommand}=await import('../src/explicit-preferences.ts');const request=draftFixture('ExplicitPreferenceForgetRequest'),receipt=draftFixture('ExplicitPreferenceForgetReceipt');const original={operationType:receipt.operationType,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};assert.deepEqual(await decodeExplicitPreferenceReceipt(receipt,original,request),receipt);assert.deepEqual(await decodeExplicitPreferenceCommand({kind:'located',receipt},original),{kind:'located',receipt});
  for(const mutate of [v=>{v.value={kind:'text',text:'Private'};},v=>{v.factId=v.erasedFactId;},v=>{v.erasedSourceRevision=2;},v=>{v.erasedFactId='de_fact_'+'4'.repeat(26);},v=>{v.operationType='profile.correct';},v=>{v.requestFingerprint='sha256:'+'a'.repeat(64);},v=>{v.previousProfileRevision=0;}]){const bad=structuredClone(receipt);mutate(bad);await assert.rejects(()=>decodeExplicitPreferenceReceipt(bad,original,request));}
  const setting={facet:'address',value:{kind:'text',text:'A genuinely new setting'},expectedProfileRevision:3};const next=await preferenceReceipt(setting,'new_after_forget_key_01',3,{supersededFactId:null});assert.deepEqual(await decodeExplicitPreferenceReceipt(next,{operationType:next.operationType,idempotencyKey:next.idempotencyKey,requestFingerprint:next.requestFingerprint},setting),next);
});

test('the forget API sends exactly one value-free command and uses original-command recovery',async()=>{
  const request=draftFixture('ExplicitPreferenceForgetRequest'),receipt=draftFixture('ExplicitPreferenceForgetReceipt');const original={operationType:receipt.operationType,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};const calls=[];const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{calls.push({url,init});return Response.json(calls.length===1?receipt:{kind:'located',receipt},{status:calls.length===1?201:200});}});assert.deepEqual(await api.forgetExplicitPreference(request,receipt.idempotencyKey),receipt);assert.deepEqual(await api.readExplicitPreferenceCommand(original),{kind:'located',receipt});assert.deepEqual(calls.map(c=>new URL(c.url).pathname),['/api/dreamecho/v1/explicit-preference-erasures','/api/dreamecho/v1/explicit-preference-command-read-queries']);assert.deepEqual(JSON.parse(calls[0].init.body),request);assert.equal(calls[0].init.headers['Idempotency-Key'],receipt.idempotencyKey);assert.equal(calls[1].init.headers['Idempotency-Key'],undefined);
});

test('only a typed forget target refusal carries inactive-fact evidence',async()=>{
  const request=draftFixture('ExplicitPreferenceForgetRequest');const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const binding=session.capture();
  for(const [details,expected] of [[{reason:'fact_not_active'},'DREAMECHO_PROFILE_FACT_NOT_ACTIVE'],[{reason:'wrong_reference'},undefined]]){const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async()=>Response.json({errorCode:'DREAMECHO_PROFILE_FACT_NOT_ACTIVE',details},{status:409})});await assert.rejects(api.forgetExplicitPreference(request,'original_forget_key_01'),error=>error instanceof ApiError&&error.kind==='conflict'&&error.status===409&&error.errorCode===expected);assert.equal(session.capture(),binding);}
});

test('explicit current profile clocks describe one actual persisted setting event rather than fabricated certificates',async()=>{
  const {decodeCurrentExplicitPreferences}=await import('../src/explicit-preferences.ts');
  for(const mutate of [v=>{v.watermark.sourceSequence=0;},v=>{v.governanceRevision.scopeRevision=0;},v=>{v.governanceRevision.deletionEpoch=0;v.views[0].facts[0].deletionEpoch=0;},v=>{v.watermark.cutoffAt='2026-10-31T02:00:00.000000Z';},v=>{v.views[0].facts[0].visibility.audienceRevision=0;}]){const value=await preferenceProfiles('River',2,2);mutate(value);value.views[0].sourceManifest.manifestHash=await jsonFingerprint({sources:value.views[0].sourceManifest.sources,governanceRevision:value.governanceRevision});await assert.rejects(()=>decodeCurrentExplicitPreferences(value,preferenceOwner));}
});

test('explicit preference receipts and sources reject substituted original identities and hidden body fields',async()=>{
  const {decodeExplicitPreferenceCommand,decodeExplicitPreferenceReceipt,decodeExplicitPreferenceSource}=await import('../src/explicit-preferences.ts');const request={facet:'address',value:{kind:'text',text:'River'},expectedProfileRevision:0};const receipt=await preferenceReceipt(request,'original_preference_key_01');const query={operationType:receipt.operationType,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};assert.deepEqual(await decodeExplicitPreferenceReceipt(receipt,query,request),receipt);assert.deepEqual(await decodeExplicitPreferenceCommand({kind:'located',receipt},query),{kind:'located',receipt});
  for(const mutate of [v=>{v.address='private name';},v=>{v.requestFingerprint='sha256:'+'a'.repeat(64);},v=>{v.operationType='profile.correct';},v=>{v.profileRevision=0;},v=>{v.sourceRevision=2;},v=>{v.supersededFactIds=['de_fact_'+'4'.repeat(26)];}]){const bad=structuredClone(receipt);mutate(bad);await assert.rejects(()=>decodeExplicitPreferenceReceipt(bad,query,request));}
  await assert.rejects(()=>decodeExplicitPreferenceCommand({kind:'not_located',resultIsNoncommitProof:true},query));
  const current=await preferenceProfiles();const fact=current.views[0].facts[0];const sourceQuery={factId:fact.factId,source:fact.sourceRefs[0]};const source={kind:'available',...sourceQuery,sourceKind:'explicit_setting',recordedAt:fact.recordedAt,facet:'address',value:fact.value};assert.deepEqual(await decodeExplicitPreferenceSource(source,sourceQuery),source);
  for(const mutate of [v=>{v.source.sourceId='de_source_'+'4'.repeat(26);},v=>{v.value.text='Substituted body';},v=>{v.private_body='hidden';},v=>{v.factId='de_fact_'+'4'.repeat(26);}]){const bad=structuredClone(source);mutate(bad);await assert.rejects(()=>decodeExplicitPreferenceSource(bad,sourceQuery));}
});

test('account preference API uses exact current set correction original-read and source-read routes',async()=>{
  const current=await preferenceProfiles();const fact=current.views[0].facts[0];const request={facet:'address',value:{kind:'text',text:'River'},expectedProfileRevision:0};const correction={factId:fact.factId,expectedProfileRevision:1,replacementValue:{kind:'text',text:'🌙 River'},reason:'outdated'};const first=await preferenceReceipt(request,'original_preference_key_01');const second=await preferenceReceipt(correction,'original_preference_key_02',2);const query={operationType:second.operationType,idempotencyKey:second.idempotencyKey,requestFingerprint:second.requestFingerprint};const sourceQuery={factId:fact.factId,source:fact.sourceRefs[0]};const source={kind:'available',...sourceQuery,sourceKind:'explicit_setting',recordedAt:fact.recordedAt,facet:'address',value:fact.value};const calls=[];const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});
  const replies=[current,first,second,{kind:'located',receipt:second},source];const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{calls.push({url,init});return Response.json(replies.shift(),{status:calls.length===2||calls.length===3?201:200});}});
  assert.deepEqual(await api.currentExplicitPreferences(),current);assert.deepEqual(await api.setExplicitPreference(request,first.idempotencyKey),first);assert.deepEqual(await api.correctExplicitPreference(correction,second.idempotencyKey),second);assert.deepEqual(await api.readExplicitPreferenceCommand(query),{kind:'located',receipt:second});assert.deepEqual(await api.readExplicitPreferenceSource(sourceQuery),source);
  assert.deepEqual(calls.map(x=>new URL(x.url).pathname+new URL(x.url).search),['/api/dreamecho/v1/profiles/current?view=user_preference','/api/dreamecho/v1/explicit-preference-settings','/api/dreamecho/v1/profile-corrections','/api/dreamecho/v1/explicit-preference-command-read-queries','/api/dreamecho/v1/explicit-preference-source-read-queries']);assert.deepEqual(calls.map(x=>x.init.method),['GET','POST','POST','POST','POST']);assert.equal(calls[1].init.headers['Idempotency-Key'],first.idempotencyKey);assert.equal(calls[2].init.headers['Idempotency-Key'],second.idempotencyKey);for(const index of [0,3,4])assert.equal(calls[index].init.headers['Idempotency-Key'],undefined);
});

test('preference decoders detach original proof bytes before asynchronous source hashing',async()=>{
  const {decodeCurrentExplicitPreferences,decodeExplicitPreferenceSource}=await import('../src/explicit-preferences.ts');const value=await preferenceProfiles();const pending=decodeCurrentExplicitPreferences(value,preferenceOwner);value.views[0].facts[0].value.text='Forged after validation';const current=await pending;assert.equal(current.views[0].facts[0].value.text,'River');
  const fact=current.views[0].facts[0];const query={factId:fact.factId,source:fact.sourceRefs[0]};const source={kind:'available',...query,sourceKind:'explicit_setting',recordedAt:fact.recordedAt,facet:'address',value:{...fact.value}};const reading=decodeExplicitPreferenceSource(source,query);source.value.text='Changed while hashing';assert.equal((await reading).value.text,'River');
});

test('a bounded account preference counter refusal is known exhaustion without a replacement write',async()=>{
  const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async()=>Response.json({errorCode:'DREAMECHO_PROFILE_COUNTER_EXHAUSTED',details:{reason:'counter_exhausted',counter:'profileRevision',maximum:Number.MAX_SAFE_INTEGER}},{status:409})});
  await assert.rejects(api.setExplicitPreference({facet:'address',value:{kind:'text',text:'River'},expectedProfileRevision:Number.MAX_SAFE_INTEGER},'original_preference_key_01'),error=>error instanceof ApiError&&error.kind==='exhausted'&&error.status===409);
});

test('only the exact typed account revision conflict carries stale-view evidence',async()=>{
  const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const binding=session.capture();
  const request={factId:(await preferenceProfiles()).views[0].facts[0].factId,expectedProfileRevision:1,replacementValue:{kind:'text',text:'New name'},reason:'outdated'};
  for(const [problem,expected] of [[{errorCode:'DREAMECHO_PROFILE_REVISION_CONFLICT',details:{reason:'profile_revision_conflict'}},'DREAMECHO_PROFILE_REVISION_CONFLICT'],[{errorCode:'DREAMECHO_PROFILE_REVISION_CONFLICT',details:{reason:'idempotency_conflict'}},undefined],[{errorCode:'DREAMECHO_IDEMPOTENCY_CONFLICT',details:{reason:'profile_revision_conflict'}},undefined]]){
    const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async()=>Response.json(problem,{status:409})});
    await assert.rejects(api.correctExplicitPreference(request,'original_preference_key_01'),error=>error instanceof ApiError&&error.kind==='conflict'&&error.status===409&&error.errorCode===expected);
    assert.equal(session.capture(),binding);
  }
});

test('the exact canonical preference views receipts and original raw text source are admitted together',async()=>{
  const {decodeCurrentExplicitPreferences,decodeExplicitPreferenceReceipt,decodeExplicitPreferenceSource,explicitAddressSourceHash}=await import('../src/explicit-preferences.ts');const current=draftFixture('AvailableCurrentProfiles');assert.deepEqual(await decodeCurrentExplicitPreferences(current,preferenceOwner),current);assert.deepEqual(await decodeCurrentExplicitPreferences(draftFixture('UninitializedCurrentProfiles'),preferenceOwner),draftFixture('UninitializedCurrentProfiles'));
  for(const prefix of ['ExplicitPreferenceSetting','ProfileCorrection']){const request=draftFixture(prefix==='ExplicitPreferenceSetting'?'ExplicitPreferenceSettingRequest':'ProfileCorrectionRequest');const receipt=draftFixture(prefix+'Receipt');const query={operationType:receipt.operationType,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};assert.deepEqual(await decodeExplicitPreferenceReceipt(receipt,query,request),receipt);}
  const source=draftFixture('ExplicitPreferenceSourceAvailable');assert.deepEqual(await decodeExplicitPreferenceSource(source,draftFixture('ExplicitPreferenceSourceReadQuery')),source);assert.equal(await explicitAddressSourceHash(source.value.text),source.source.contentHash);assert.notEqual(await jsonFingerprint(source.value.text),source.source.contentHash);
});

test('preference HTTP reads reject invalid UTF8 instead of inventing a replacement-character source',async()=>{
  const current=await preferenceProfiles('\ufffd');const valid=new TextEncoder().encode(JSON.stringify(current));const bytes=[];for(let i=0;i<valid.length;i++){if(valid[i]===0xef&&valid[i+1]===0xbf&&valid[i+2]===0xbd){bytes.push(0x80);i+=2;}else bytes.push(valid[i]);}const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async()=>new Response(new Uint8Array(bytes),{headers:{'Content-Type':'application/json'}})});await assert.rejects(api.currentExplicitPreferences(),error=>error instanceof ApiError&&error.kind==='invalid_response');
});

async function revisionProof({revision=2,key='original_update_key_01',erased=false}={}){
  const source=draftFixture('ContentDraftPackage');const definition={...source.definition,title:`Revision ${revision}`};
  const metadata={packageId:source.packageId,draftId:source.draftId,revision,contentHash:await jsonFingerprint(definition),locale:'en-US'};metadata.etag=await draftEntityTag(metadata);
  const previousDefinition=revision===2?source.definition:{...source.definition,title:`Revision ${revision-1}`};const previousMetadata={...metadata,revision:revision-1,contentHash:await jsonFingerprint(previousDefinition)};previousMetadata.etag=await draftEntityTag(previousMetadata);
  const request={definition,locale:'en-US'};const requestFingerprint=await jsonFingerprint({kind:'dreamecho.content.package.update.v1',packageId:metadata.packageId,ifMatch:previousMetadata.etag,request});
  return{kind:'located',receipt:{operationId:'de_operation_'+String(revision).padStart(26,'0'),operationType:'package.update',targetId:metadata.packageId,idempotencyKey:key,requestFingerprint,previousMetadata,metadata,createdAt:'2026-10-31T02:00:00.000000Z'},snapshot:erased?{availability:'erased',erasureScope:'owner_body_hash',metadata,erasedAt:'2026-10-31T03:00:00.000000Z'}:{availability:'available',metadata,definition}};
}

test('draft CAS sends one exact tag and uses dedicated current, history and original-update routes',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const located=await revisionProof();let captured;
  const head={metadata:located.receipt.metadata,headOperationId:located.receipt.operationId,snapshot:located.snapshot};
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async(url,options)=>{captured={url,options};return Response.json(options.method==='PUT'||url.endsWith('/content-draft-update-read-queries')?located:url.endsWith('/draft')?head:located.snapshot,{headers:{ETag:located.receipt.metadata.etag}});}});
  assert.deepEqual(await api.contentDraftHead(head.metadata.packageId),head);assert.equal(captured.options.method,'GET');
  const request={definition:located.snapshot.definition,locale:located.receipt.metadata.locale};
  assert.deepEqual(await api.updateContentDraft(head.metadata.packageId,request,located.receipt.idempotencyKey,located.receipt.previousMetadata.etag),located);
  assert.equal(captured.options.method,'PUT');assert.equal(captured.options.headers['If-Match'],located.receipt.previousMetadata.etag);assert.equal(captured.options.headers['Idempotency-Key'],located.receipt.idempotencyKey);assert.deepEqual(JSON.parse(captured.options.body),request);
  assert.deepEqual(await api.readContentDraftRevision({packageId:head.metadata.packageId,revision:2}),located.snapshot);assert.equal(captured.url,'http://127.0.0.1:8081/api/dreamecho/v1/content-draft-revision-read-queries');assert.equal(captured.options.headers['Idempotency-Key'],undefined);
  assert.deepEqual(await api.readContentDraftUpdate({packageId:head.metadata.packageId,idempotencyKey:located.receipt.idempotencyKey,requestFingerprint:located.receipt.requestFingerprint}),located);assert.equal(captured.url,'http://127.0.0.1:8081/api/dreamecho/v1/content-draft-update-read-queries');assert.equal(captured.options.headers['If-Match'],undefined);
});

test('original update 410 is committed-erased proof while stale tags remain a 412 conflict',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const available=await revisionProof();const erased=await revisionProof({erased:true});let status=410;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(status===410?erased:{errorCode:'DREAMECHO_CONTENT_ETAG_CONFLICT',details:{reason:'etag_conflict'}},{status,headers:{ETag:erased.receipt.metadata.etag}})});
  const request={definition:available.snapshot.definition,locale:available.receipt.metadata.locale};
  assert.deepEqual(await api.updateContentDraft(available.receipt.targetId,request,available.receipt.idempotencyKey,available.receipt.previousMetadata.etag),erased);
  status=412;await assert.rejects(api.updateContentDraft(available.receipt.targetId,request,available.receipt.idempotencyKey,available.receipt.previousMetadata.etag),error=>error instanceof ApiError&&error.kind==='conflict'&&error.status===412);
});

test('draft revision exhaustion is a bounded known rejection rather than a replacement update',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const original=await revisionProof();
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json({errorCode:'DREAMECHO_CONTENT_REVISION_EXHAUSTED',details:{reason:'revision_exhausted',maxRevision:Number.MAX_SAFE_INTEGER}},{status:409})});
  await assert.rejects(api.updateContentDraft(original.receipt.targetId,{definition:original.snapshot.definition,locale:'en-US'},original.receipt.idempotencyKey,original.receipt.previousMetadata.etag),error=>error instanceof ApiError&&error.kind==='exhausted'&&error.status===409);
});

test('CAS readers reject mismatched headers history predecessor and erased proof shapes',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const original=await revisionProof();let body={metadata:original.receipt.metadata,headOperationId:original.receipt.operationId,snapshot:original.snapshot},header='"de-draft-'+ 'a'.repeat(43)+'"',status=200;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(body,{status,headers:{ETag:header}})});const query={packageId:original.receipt.targetId,idempotencyKey:original.receipt.idempotencyKey,requestFingerprint:original.receipt.requestFingerprint};
  await assert.rejects(api.contentDraftHead(query.packageId),error=>error.kind==='invalid_response');
  body=original.snapshot;await assert.rejects(api.readContentDraftRevision({packageId:query.packageId,revision:1}),error=>error.kind==='invalid_response');
  body=structuredClone(original);body.receipt.previousMetadata={...body.receipt.metadata};await assert.rejects(api.readContentDraftUpdate(query),error=>error.kind==='invalid_response');
  body=structuredClone(original);body.receipt.definition={private:'leak'};await assert.rejects(api.readContentDraftUpdate(query),error=>error.kind==='invalid_response');
  body=original;header=original.receipt.metadata.etag;status=410;await assert.rejects(api.updateContentDraft(query.packageId,{definition:original.snapshot.definition,locale:'en-US'},query.idempotencyKey,original.receipt.previousMetadata.etag),error=>error.kind==='invalid_response');
});

test('the update API freezes caller input before awaiting its original response',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const located=await revisionProof();let finish,wire;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async(_url,options)=>{wire=JSON.parse(options.body);await new Promise(resolve=>{finish=resolve;});return Response.json(located,{headers:{ETag:located.receipt.metadata.etag}});}});
  const request={definition:structuredClone(located.snapshot.definition),locale:'en-US'};const pending=api.updateContentDraft(located.receipt.targetId,request,located.receipt.idempotencyKey,located.receipt.previousMetadata.etag);request.definition.title='Changed after send';finish();assert.deepEqual(await pending,located);assert.notEqual(wire.definition.title,request.definition.title);
});

test('draft creation decodes committed-erased 410 as an immutable original proof',async()=>{
  const s=new SessionManager();s.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});
  const erased=draftFixture('ContentPackageCreationErased');
  const api=new FetchDreamEchoApi(s,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(erased,{status:410})});
  const available=draftFixture('ContentDraftAvailableSnapshot');
  const result=await api.createPackage({definition:available.package.definition,locale:available.locale},erased.receipt.idempotencyKey);
  assert.deepEqual(result,erased);assert.equal(result.snapshot.availability,'erased');assert.equal(s.capture().principalId,'author');
});

test('draft readonly reads use their own canonical routes without new write identities',async()=>{
  const s=new SessionManager();s.switchSession({principalId:'author',sessionEpoch:1,accessToken:'author-token'});
  let captured;const located=draftFixture('ContentPackageCreationLocated');
  const api=new FetchDreamEchoApi(s,{baseUrl:'http://127.0.0.1:8081',fetch:async(url,options)=>{captured={url,options};return Response.json(url.endsWith('/content-package-creation-read-queries')?located:located.snapshot);}});
  const snapshot=await api.contentPackage(located.receipt.metadata.packageId);
  assert.equal(snapshot.availability,'available');assert.equal(captured.options.method,'GET');
  assert.equal(captured.url,`http://127.0.0.1:8081/api/dreamecho/v1/content-packages/${located.receipt.metadata.packageId}`);
  const query={idempotencyKey:located.receipt.idempotencyKey,requestFingerprint:located.receipt.requestFingerprint};
  assert.deepEqual(await api.readContentPackageCreation(query),located);
  assert.equal(captured.url,'http://127.0.0.1:8081/api/dreamecho/v1/content-package-creation-read-queries');assert.deepEqual(JSON.parse(captured.options.body),query);
  assert.equal(captured.options.method,'POST');assert.equal(captured.options.headers['Idempotency-Key'],undefined);
});

test('Studio bootstrap cannot accidentally install a PLAYER host session',()=>{
  const author={kind:'authoring',principalId:'de_principal_'+'0'.repeat(26),sessionEpoch:1,accessToken:'de_local_'+'a'.repeat(64)};
  assert.deepEqual(readStudioDevelopmentBootstrap(author),author);
  assert.equal(readStudioDevelopmentBootstrap({...author,kind:'player'}),null);
  assert.equal(readStudioDevelopmentBootstrap({principalId:author.principalId,sessionEpoch:1,accessToken:author.accessToken,contentHash:'sha256:'+'a'.repeat(64)}),null);
});

test('erased commitment metadata must bind the actual original request content and locale',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});
  const erased=draftFixture('ContentPackageCreationErased');const request={definition:draftFixture('ContentDraftPackage').definition,locale:'en-US'};
  erased.receipt.metadata.contentHash='sha256:'+'b'.repeat(64);const {etag,...fields}=erased.receipt.metadata;erased.receipt.metadata.etag=await draftEntityTag(fields);erased.snapshot.metadata={...erased.receipt.metadata};
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(erased,{status:410})});
  await assert.rejects(api.createPackage(request,erased.receipt.idempotencyKey),error=>error instanceof ApiError&&error.kind==='invalid_response');
});

test('draft decoder rejects body leaks, forged absence and available data masquerading as 410',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});
  let body=draftFixture('ContentPackageCreationErased');body.receipt.definition={private:'leak'};let status=410;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(body,{status})});
  const original=draftFixture('ContentPackageCreationLocated');const query={idempotencyKey:original.receipt.idempotencyKey,requestFingerprint:original.receipt.requestFingerprint};const request={definition:original.snapshot.package.definition,locale:original.snapshot.locale};
  await assert.rejects(api.createPackage(request,query.idempotencyKey),error=>error.kind==='invalid_response');
  body=original;await assert.rejects(api.createPackage(request,query.idempotencyKey),error=>error.kind==='invalid_response');
  status=200;body={kind:'not_located',resultIsNoncommitProof:true};await assert.rejects(api.readContentPackageCreation(query),error=>error.kind==='invalid_response');
  body=draftFixture('ContentPackageCreationLocated');body.receipt.idempotencyKey='another_original_key';await assert.rejects(api.readContentPackageCreation(query),error=>error.kind==='invalid_response');
});

test('absent bootstrap never invents an authenticated user', () => {
  assert.equal(readDevelopmentBootstrap(undefined), null);
  assert.equal(readDevelopmentBootstrap({principalId:'x',sessionEpoch:0,accessToken:'',contentHash:'x'}), null);
});

test('canonical create-world body never includes host credentials or principal', async () => {
  const session = new SessionManager();
  session.switchSession({principalId:'host-owner', sessionEpoch:3, accessToken:'secret'});
  let captured;
  const api = new FetchDreamEchoApi(session, {baseUrl:'http://localhost:5173', fetch:async (url, options) => {
    captured = {url, options};
    return Response.json({instance:{instanceId:'world', rootBranchId:'branch',revision:0,contentVersion:'hash',createdAt:'2026-10-31T00:00:00Z'},compatibility:{status:'upgrade_required'}});
  }});
  await api.createWorld({publishedContentVersion:'hash', locale:'en-US', clientCapabilities:{protocolVersion:'1'}}, 'original-key');
  assert.equal(captured.url, 'http://localhost:5173/api/dreamecho/v1/world-instances');
  assert.equal(captured.options.headers.Authorization, 'Bearer secret');
  assert.equal(captured.options.headers['Idempotency-Key'], 'original-key');
  assert.equal(captured.options.redirect, 'error');
  assert.ok(!captured.options.body.includes('host-owner'));
  assert.ok(!captured.options.body.includes('secret'));
});

test('account switch aborts in-flight reads and cannot expose a late private response', async () => {
  const session = new SessionManager();
  session.switchSession({principalId:'old',sessionEpoch:1,accessToken:'old-token'});
  let finish;
  const api = new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5173',fetch:async () => new Promise(resolve => {finish=resolve;})});
  const read = api.wallet();
  session.switchSession({principalId:'new',sessionEpoch:2,accessToken:'new-token'});
  finish(Response.json({postedBalance:'99'}));
  await assert.rejects(read);
});

test('authorization failures are distinguished from unavailable Core', async () => {
  const session = new SessionManager(); session.switchSession({principalId:'p',sessionEpoch:1,accessToken:'t'});
  const api = new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5173',fetch:async () => Response.json({code:'forbidden'},{status:403})});
  await assert.rejects(api.wallet(), error => error instanceof ApiError && error.kind === 'forbidden');
});

test('original quote inspection uses the canonical read-only route without a write key', async () => {
  const session=new SessionManager();session.switchSession({principalId:'a',sessionEpoch:1,accessToken:'token'});
  let captured;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5173',fetch:async(url,options)=>{captured={url,options};return Response.json({kind:'not_located',resultIsNoncommitProof:false});}});
  assert.equal(typeof api.readActionQuote,'function');
  const query={branchId:'branch',idempotencyKey:'original',requestFingerprint:`sha256:${'a'.repeat(64)}`};
  const result=await api.readActionQuote(query);
  assert.equal(captured.url,'http://localhost:5173/api/dreamecho/v1/action-quote-read-queries');
  assert.deepEqual(JSON.parse(captured.options.body),query);
  assert.equal(captured.options.method,'POST');assert.equal(captured.options.headers['Idempotency-Key'],undefined);
  assert.equal(result.resultIsNoncommitProof,false);
});

test('a current-session 401 erases credentials and disposes owner resources before rejecting',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'owner',sessionEpoch:1,accessToken:'private-token'});
  const binding=session.capture();const body=new TextEncoder().encode('private body');session.trackBuffer(binding,body);let disposed=false;session.trackDisposal(binding,()=>{disposed=true;});
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5173',fetch:async()=>Response.json({message:'private server error'},{status:401})});
  await assert.rejects(api.wallet(),error=>error instanceof ApiError&&error.kind==='authentication');
  assert.throws(()=>session.capture());assert.throws(()=>session.authorization(binding));assert.equal(disposed,true);assert.ok(body.every(value=>value===0));
});

test('workspace 403 keeps the current credentials and account resources',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'owner',sessionEpoch:1,accessToken:'token'});const binding=session.capture();let disposed=false;session.trackDisposal(binding,()=>{disposed=true;});
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5173',fetch:async()=>Response.json({},{status:403})});
  await assert.rejects(api.wallet(),error=>error instanceof ApiError&&error.kind==='forbidden');assert.equal(session.capture(),binding);assert.equal(disposed,false);
});

test('a late 401 from the same principal and epoch cannot erase replacement session credentials',async()=>{
  const session=new SessionManager();const credentials={principalId:'owner',sessionEpoch:1,accessToken:'old-token'};session.switchSession(credentials);let finish;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5173',fetch:async()=>new Promise(resolve=>{finish=resolve;})});const pending=api.wallet();
  session.switchSession({...credentials,accessToken:'new-token'});const replacement=session.capture();finish(Response.json({},{status:401}));await assert.rejects(pending);
  assert.equal(session.capture(),replacement);assert.equal(session.authorization(replacement),'Bearer new-token');
});

test('401 cleanup cannot erase a successor installed synchronously by its expiration callback',async()=>{
  const session=new SessionManager();session.switchSession({principalId:'old',sessionEpoch:1,accessToken:'old-token'});const original=session.capture();
  const network=sessionNetwork(session,{baseUrl:'http://localhost:5173',fetch:async()=>Response.json({},{status:401})},binding=>{assert.equal(binding,original);session.switchSession({principalId:'new',sessionEpoch:2,accessToken:'new-token'});});
  await assert.rejects(network.fetch('http://localhost:5173/api/dreamecho/v1/wallets/current'));assert.equal(session.capture().principalId,'new');assert.equal(session.authorization(session.capture()),'Bearer new-token');
});

import './content-casting.test.mjs';

import './quote-procurement.test.mjs';
