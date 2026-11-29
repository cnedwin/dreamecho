import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {SessionManager} from '../../dreamecho-client-core/src/index.ts';
import {FetchDreamEchoApi} from '../src/api.ts';
import {jsonFingerprint,privatePlaytestGrantCreateFingerprint,privatePlaytestGrantRevokeFingerprint,privatePlaytestWorldCreateFingerprint,privatePlaytestGrantEntityTag} from '../src/fingerprint.ts';
import {makePreview} from '../src/preview.ts';

export const playtestFixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
const wire=await import('../src/private-playtest.ts').catch(()=>({}));
const clock=Date.parse('2026-10-31T00:00:01Z');
export const entryContext=()=>({principalId:playtestFixture('PrivatePlaytestEntryAvailable').binding.principalId,sessionEpoch:0,instanceId:playtestFixture('PrivatePlaytestEntryAvailable').binding.scope.instanceId,now:clock});

test('private entry decoding verifies the real ingress and rejects a changed roster or binding',async()=>{
  assert.equal(typeof wire.decodeWorldEntryView,'function');
  const entry=playtestFixture('PrivatePlaytestEntryAvailable');
  assert.deepEqual(await wire.decodeWorldEntryView(entry,entryContext()),entry);
  for(const mutate of [v=>v.projection.characters[0].displayName='Stolen identity',v=>v.binding.ingress.sourceId=v.binding.scope.instanceId,v=>v.sourceManifest.sources=[],v=>v.lease.sessionEpoch=1,v=>v.lease.expiresAt='2026-10-31T00:00:16Z',v=>v.outputAudience.participantCharacterIds.reverse(),v=>v.worldRevision=-1,v=>v.projection.characters[0].casting={},v=>v.watermark.governanceRevision.permissionRevision++]){
    const bad=structuredClone(entry);mutate(bad);await assert.rejects(()=>wire.decodeWorldEntryView(bad,entryContext()));
  }
});

test('entry decoding detaches its bytes before hashing and binds the requested original world',async()=>{
  assert.equal(typeof wire.decodeWorldEntryView,'function');const entry=playtestFixture('PrivatePlaytestEntryAvailable');const expected=structuredClone(entry);
  const pending=wire.decodeWorldEntryView(entry,entryContext());entry.projection.title='Late local mutation';assert.deepEqual(await pending,expected);
  await assert.rejects(()=>wire.decodeWorldEntryView(expected,{...entryContext(),instanceId:'de_instance_'+'9'.repeat(26)}));
  await assert.rejects(()=>wire.decodeWorldEntryView(expected,{...entryContext(),now:clock+15000}));
});

test('grant receipt decoding preserves an unavailable original and never borrows a different key',async()=>{
  assert.equal(typeof wire.decodePrivateGrantOriginal,'function');const value=playtestFixture('PrivatePlaytestGrantWrite');const receipt=value.receipt;
  const original={operationType:receipt.operationType,targetId:receipt.targetId,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};
  value.availability={availability:'unavailable'};assert.deepEqual(await wire.decodePrivateGrantOriginal(value,original),value);
  await assert.rejects(()=>wire.decodePrivateGrantOriginal(value,{...original,idempotencyKey:'different_original_01'}));
  assert.deepEqual(await wire.decodePrivateGrantOriginal({kind:'not_located',resultIsNoncommitProof:false},original),{kind:'not_located',resultIsNoncommitProof:false});
  await assert.rejects(()=>wire.decodePrivateGrantOriginal({kind:'not_located',resultIsNoncommitProof:true},original));
});

test('private JSON transport rejects duplicate keys invalid UTF8 and oversized bodies',async()=>{
  assert.equal(typeof wire.parsePrivateJson,'function');
  assert.deepEqual(wire.parsePrivateJson(new TextEncoder().encode('{"a":1,"nested":{"a":2}}')),{a:1,nested:{a:2}});
  for(const text of ['{"kind":"unavailable","kind":"available"}','{"a":1,"\\u0061":2}','{"a":{"x":1,"x":2}}','{"a":"\\ud800"}'])assert.throws(()=>wire.parsePrivateJson(new TextEncoder().encode(text)));
  assert.throws(()=>wire.parsePrivateJson(new Uint8Array([0xff,0xfe])));
  assert.throws(()=>wire.parsePrivateJson(new TextEncoder().encode('{"x":"'+'x'.repeat(1048576)+'"}')));
});

test('all seven private API methods use their canonical paths and strict proof adapters',async()=>{
  const session=new SessionManager();const entry=playtestFixture('PrivatePlaytestEntryAvailable');session.switchSession({principalId:entry.binding.principalId,sessionEpoch:0,accessToken:'test'});let observed;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5199',fetch:async(url,options)=>{observed={url,options};return Response.json({kind:'not_located',resultIsNoncommitProof:false});}});
  for(const name of ['createPrivatePlaytestGrant','revokePrivatePlaytestGrant','readPrivatePlaytestGrantOriginal','getPrivatePlaytest','createPrivatePlaytestWorld','readPrivatePlaytestWorldOriginal','getWorldEntryView'])assert.equal(typeof api[name],'function',name);
  const query=playtestFixture('PrivatePlaytestWorldOriginalReadQuery');await api.readPrivatePlaytestWorldOriginal(query);
  assert.equal(new URL(observed.url).pathname,'/api/dreamecho/v1/private-playtest-world-creation-read-queries');assert.equal(observed.options.headers['Idempotency-Key'],undefined);assert.deepEqual(JSON.parse(observed.options.body),query);
});

test('private HTTP rejects duplicate response keys and validates semantic problem details',async()=>{
  const session=new SessionManager();session.switchSession({principalId:entryContext().principalId,sessionEpoch:0,accessToken:'test'});let response;
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:5199',fetch:async()=>response});assert.equal(typeof api.getPrivatePlaytest,'function');const id=playtestFixture('PrivatePlaytestGrantMetadata').grantId;
  response=new Response('{"kind":"unavailable","grantId":"'+id+'","kind":"unavailable"}',{headers:{'Content-Type':'application/json'}});await assert.rejects(()=>api.getPrivatePlaytest(id),e=>e.kind==='invalid_response');
  const problem={type:'urn:dreamecho:problem:private-playtest-limit',title:'Conflict',status:409,errorCode:'DREAMECHO_PRIVATE_PLAYTEST_LIMIT',requestId:'de_request_'+'1'.repeat(26),retryable:false,details:{reason:'private_playtest_limit',limit:'accepted_turns',maximum:16}};
  response=Response.json(problem,{status:409});await assert.rejects(()=>api.getPrivatePlaytest(id),e=>e.playtestCode===problem.errorCode&&e.playtestDetails.maximum===16);
  problem.details.maximum=17;response=Response.json(problem,{status:409});await assert.rejects(()=>api.getPrivatePlaytest(id),e=>e.kind==='invalid_response');
});

test('private original references reject wrong operation families and request-only extra fields',async()=>{
  assert.equal(typeof wire.validatePrivateGrantQuery,'function');const q=playtestFixture('PrivatePlaytestGrantCreationReadQuery');assert.deepEqual(wire.validatePrivateGrantQuery(q),q);
  for(const mutate of [v=>v.operationType='turn.create',v=>v.targetId='de_instance_'+'1'.repeat(26),v=>v.idempotencyKey='short',v=>v.accessToken='secret']){const bad=structuredClone(q);mutate(bad);assert.throws(()=>wire.validatePrivateGrantQuery(bad));}
});

test('only unique exact host markers enable a private playtest or choose its locator',()=>{
  assert.equal(typeof wire.readPrivatePlaytestEnabled,'function');assert.equal(wire.readPrivatePlaytestEnabled(['1']),true);for(const markers of [[],['true'],['1','1'],[1]])assert.equal(wire.readPrivatePlaytestEnabled(markers),false);
  const id=playtestFixture('PrivatePlaytestGrantMetadata').grantId;assert.equal(wire.readPrivatePlaytestLocator([id]),id);for(const markers of [[],[id,id],['http://example.com'],['?grantId='+id]])assert.equal(wire.readPrivatePlaytestLocator(markers),undefined);
});

test('private plan joins before-turn audience to current entry while retaining the original full manifest',async()=>{
  const e=playtestFixture('PrivatePlaytestEntryAvailable');e.outputAudience.audienceRevision=e.worldRevision;const {plan,admission}=makePreview();plan.contentVersion=e.binding.contentVersion;plan.worldRevision=e.worldRevision;plan.audience={...e.outputAudience,audienceRevision:3};plan.locale=e.binding.origin.version.contentRevision.locale;plan.compatibilityRequirements=e.projection.compatibilityRequirements;plan.sourceManifest=e.sourceManifest;plan.governanceRevision=e.sourceManifest.governanceRevision;plan.decisionPoints=[];plan.orderedCues=[{cueId:'de_cue_'+'1'.repeat(26),sequence:0,startOffsetMs:0,durationMs:1,type:'dialogue',speakerCharacterId:e.projection.characters[0].characterId,approvedText:'Welcome',observationId:'de_observation_'+'1'.repeat(26),audience:plan.audience}];admission.expiresAt='2026-10-31T00:00:14Z';
  await wire.validatePrivatePlanJoin(e,plan,admission,clock);
  for(const mutate of [p=>p.audience.audienceRevision=4,p=>p.audience.scope.instanceId='de_instance_'+'1'.repeat(26),p=>p.orderedCues[0].audience=e.outputAudience,p=>p.sourceManifest.sources=[]]){const bad=structuredClone(plan);mutate(bad);await assert.rejects(()=>wire.validatePrivatePlanJoin(e,bad,admission,clock));}
  const contributed=structuredClone(plan);contributed.sourceManifest.sources.push({...contributed.sourceManifest.sources[0],sourceId:'de_source_'+'0'.repeat(24)+'16'});contributed.sourceManifest.manifestHash=await jsonFingerprint({sources:contributed.sourceManifest.sources,governanceRevision:contributed.sourceManifest.governanceRevision});await wire.validatePrivatePlanJoin(e,contributed,admission,clock);
  const future=structuredClone(plan);future.sourceManifest.governanceRevision.permissionRevision++;future.governanceRevision=future.sourceManifest.governanceRevision;future.sourceManifest.manifestHash=await jsonFingerprint({sources:future.sourceManifest.sources,governanceRevision:future.sourceManifest.governanceRevision});await assert.rejects(()=>wire.validatePrivatePlanJoin(e,future,admission,clock));
});

test('private write fingerprints and grant tags match the shared canonical mathematical goldens',async()=>{
  const corpus=JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/PrivatePlaytestContractGoldenCorpus.json',import.meta.url),'utf8'));const inputs=corpus.hashInputs;
  for(const [name,fn] of [['PrivatePlaytestGrantCreateFingerprintInput',v=>privatePlaytestGrantCreateFingerprint(v.targetId,v.request)],['PrivatePlaytestGrantRevokeFingerprintInput',v=>privatePlaytestGrantRevokeFingerprint(v.targetId,v.ifMatch,v.request)],['PrivatePlaytestWorldCreateFingerprintInput',v=>privatePlaytestWorldCreateFingerprint(v.targetId,v.request)]])assert.equal(await fn(inputs[name].value),inputs[name].expectedDigest);
  const grant=inputs.PrivatePlaytestGrantEtagInput.value.grant;assert.equal(await privatePlaytestGrantEntityTag(grant,1),corpus.digests.grantEntityTag1);assert.equal(await privatePlaytestGrantEntityTag(grant,2),corpus.digests.grantEntityTag2);
});

async function actualClockEntry(){const e=playtestFixture('PrivatePlaytestEntryAvailable');const global={scopeRevision:0,sourceEpoch:0,deletionEpoch:0,suppressionEpoch:0,purposeControlRevision:0,permissionRevision:17};e.ingressSource.governanceRevision={...global,scopeRevision:1,sourceEpoch:1};e.sourceManifest={sources:[structuredClone(e.ingressSource)],governanceRevision:global};e.sourceManifest.manifestHash=await jsonFingerprint(e.sourceManifest);e.watermark.governanceRevision=structuredClone(global);e.readScope.governanceRevision=structuredClone(global);e.lease.sourceManifestHash=e.sourceManifest.manifestHash;return e;}
test('actual zero global and one source-local ingress clocks decode without conflating their domains',async()=>{
 const e=await actualClockEntry();assert.deepEqual(await wire.decodeWorldEntryView(e,entryContext()),e);
 for(const mutate of [m=>m.sources[0].governanceRevision.sourceEpoch=-1,m=>m.sources[0].governanceRevision.scopeRevision=Number.MAX_SAFE_INTEGER+1,m=>delete m.sources[0].governanceRevision.permissionRevision]){const bad=structuredClone(e.sourceManifest);mutate(bad);bad.manifestHash=await jsonFingerprint({sources:bad.sources,governanceRevision:bad.governanceRevision});await assert.rejects(()=>wire.validatePrivateManifest(bad));}
 const changed=structuredClone(e.sourceManifest);changed.sources[0].governanceRevision.sourceEpoch++;await assert.rejects(()=>wire.validatePrivateManifest(changed));const duplicate=structuredClone(e.sourceManifest);duplicate.sources.push(structuredClone(duplicate.sources[0]));duplicate.manifestHash=await jsonFingerprint({sources:duplicate.sources,governanceRevision:duplicate.governanceRevision});await assert.rejects(()=>wire.validatePrivateManifest(duplicate));
});
test('private plan compares global clocks to global and the same ingress local clocks to its fresh local certificate',async()=>{
 const e=await actualClockEntry();e.outputAudience.audienceRevision=e.worldRevision;const {plan,admission}=makePreview();Object.assign(plan,{contentVersion:e.binding.contentVersion,worldRevision:e.worldRevision,audience:{...e.outputAudience,audienceRevision:e.worldRevision-1},locale:e.binding.origin.version.contentRevision.locale,compatibilityRequirements:e.projection.compatibilityRequirements,sourceManifest:structuredClone(e.sourceManifest),governanceRevision:structuredClone(e.sourceManifest.governanceRevision),decisionPoints:[],orderedCues:[{cueId:'de_cue_'+'1'.repeat(26),sequence:0,startOffsetMs:0,durationMs:1,type:'dialogue',speakerCharacterId:e.projection.characters[0].characterId,approvedText:'Welcome',observationId:'de_observation_'+'1'.repeat(26),audience:{...e.outputAudience,audienceRevision:e.worldRevision-1}}]});admission.expiresAt='2026-10-31T00:00:14Z';await wire.validatePrivatePlanJoin(e,plan,admission,clock);
 for(const key of Object.keys(e.sourceManifest.governanceRevision))for(const domain of ['global','source']){const bad=structuredClone(plan);if(domain==='global'){bad.sourceManifest.governanceRevision[key]++;bad.governanceRevision=bad.sourceManifest.governanceRevision;}else bad.sourceManifest.sources[0].governanceRevision[key]++;bad.sourceManifest.manifestHash=await jsonFingerprint({sources:bad.sourceManifest.sources,governanceRevision:bad.sourceManifest.governanceRevision});await assert.rejects(()=>wire.validatePrivatePlanJoin(e,bad,admission,clock),`${domain}.${key} must not outrun its matching fresh clock domain`);}
});
