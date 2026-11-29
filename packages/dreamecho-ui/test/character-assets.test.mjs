import test from 'node:test';
import './character-assets-v3.test.mjs';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { SessionManager } from '../../dreamecho-client-core/src/index.ts';
import { FetchDreamEchoApi } from '../src/api.ts';
const fixture=name=>JSON.parse(readFileSync(new URL(`../../../contracts/examples/accepted/${name}.json`,import.meta.url),'utf8'));
const clone=structuredClone;
const original=result=>({operationType:result.receipt.operationType,targetId:result.receipt.targetId,idempotencyKey:result.receipt.idempotencyKey,requestFingerprint:result.receipt.requestFingerprint});
test('character library fingerprints and strong tags use the independent canonical golden bytes',async()=>{
 const f=await import('../src/fingerprint.ts');const request=fixture('CreateCharacterAssetRequest');const metadata=fixture('CharacterAssetMetadata');
 assert.equal(await f.characterAssetCreateFingerprint(request),'sha256:9eb64e208204e3ac721e0cccf846926af5105a5c0abf50a289e7ae3fbdfd1eed');
 assert.equal(await f.characterAssetEntityTag(metadata),'"de-character-0t071zM329IQVeFsTKF0dDubJnixAqbrFAAmk_UCr0o"');
 assert.equal(await f.characterAssetUpdateFingerprint(metadata.characterAssetId,metadata.etag,request),fixture('CharacterAssetUpdateReceipt').requestFingerprint);
 assert.equal(await f.characterAssetArchiveFingerprint(metadata.characterAssetId,metadata.etag,fixture('ArchiveCharacterAssetRequest')),fixture('CharacterAssetArchiveReceipt').requestFingerprint);
});
test('character definitions are finite scalar-safe metadata with exact tuple and tag uniqueness',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts');const body=fixture('CharacterAssetDefinition');assert.deepEqual(validate(body),body);
 for(const mutate of [v=>{v.displayName='';},v=>{v.publicDescription='';},v=>{v.displayName='\ud800';},v=>{v.tags=['a','a'];},v=>{v.extensions.push(clone(v.extensions[0]));},v=>{v.extensions[0].value={kind:'json',json:{}};},v=>{v.extensions[0].value={kind:'integer',integer:0.5};},v=>{v.extensions[0].namespace='unscoped';},v=>{v.prompt='hidden';},v=>{v.publicDescription='A\u0000B';}]){const bad=clone(body);mutate(bad);assert.throws(()=>validate(bad));}
 assert.equal(validate({...body,publicDescription:'Line 1\n\tLine 2'}).publicDescription,'Line 1\n\tLine 2');
 assert.equal(validate({...body,publicDescription:' '}).publicDescription,' ');assert.throws(()=>validate({...body,publicDescription:'A\rB'}));
});
test('character proof decoders freeze the original byte values before asynchronous hashing',async()=>{
 const d=await import('../src/character-assets.ts');const result=fixture('CharacterAssetWriteResult'),before=clone(result);const pending=d.decodeCharacterAssetWrite(result,original(result));result.snapshot.definition.displayName='Mutated after hash started';result.receipt.idempotencyKey='changed_after_hash_0001';assert.deepEqual(await pending,before);
});
test('character revision timestamps belong to the exact revision and receipt rather than asset birth',async()=>{
 const d=await import('../src/character-assets.ts');const receipt=fixture('CharacterAssetUpdateReceipt');receipt.metadata.createdAt='2026-10-31T04:01:00Z';receipt.createdAt=receipt.metadata.createdAt;const proof={kind:'located',receipt,snapshot:{...fixture('CharacterAssetAvailable'),metadata:receipt.metadata}};assert.deepEqual(await d.decodeCharacterAssetWrite(proof,original(proof)),proof);const mismatch=clone(proof);mismatch.receipt.createdAt='2026-10-31T04:02:00Z';await assert.rejects(()=>d.decodeCharacterAssetWrite(mismatch,original(proof)));const backwards=clone(proof);backwards.receipt.previousMetadata.createdAt='2026-10-31T04:03:00Z';assert.deepEqual(await d.decodeCharacterAssetWrite(backwards,original(proof)),backwards);
});
test('character write proofs bind exact original operation body predecessor and immutable metadata',async()=>{
 const d=await import('../src/character-assets.ts');const result=fixture('CharacterAssetWriteResult'),request=fixture('CreateCharacterAssetRequest');const frame={...original(result),request};assert.deepEqual(await d.decodeCharacterAssetWrite(result,frame),result);
 for(const mutate of [v=>{v.receipt.targetId='another-target';},v=>{v.receipt.idempotencyKey='another_original_key_01';},v=>{v.receipt.requestFingerprint='sha256:'+'a'.repeat(64);},v=>{v.receipt.previousMetadata=clone(v.receipt.metadata);},v=>{v.receipt.metadata.revision=2;},v=>{v.snapshot.definition.displayName='Substituted';},v=>{v.receipt.definition=request.definition;},v=>{v.receipt.createdAt='2026-10-30T00:00:00Z';}]){const bad=clone(result);mutate(bad);await assert.rejects(()=>d.decodeCharacterAssetWrite(bad,frame));}
 const updateReceipt=fixture('CharacterAssetUpdateReceipt');const update={kind:'located',receipt:updateReceipt,snapshot:{...result.snapshot,metadata:updateReceipt.metadata}};assert.deepEqual(await d.decodeCharacterAssetWrite(update,{...original(update),ifMatch:updateReceipt.previousMetadata.etag,request}),update);await assert.rejects(()=>d.decodeCharacterAssetWrite(update,{...original(update),ifMatch:'"de-character-'+'A'.repeat(43)+'"',request}));
});
test('character archival preserves readable body and only typed erased snapshots establish unavailability',async()=>{
 const d=await import('../src/character-assets.ts');const create=fixture('CharacterAssetWriteResult'),receipt=fixture('CharacterAssetArchiveReceipt');const archive={kind:'located',receipt,snapshot:{...create.snapshot,metadata:receipt.metadata}};assert.deepEqual(await d.decodeCharacterAssetWrite(archive,{...original(archive),ifMatch:receipt.previousMetadata.etag,request:fixture('ArchiveCharacterAssetRequest')}),archive);
 const erased=fixture('CharacterAssetCommittedErased');assert.deepEqual(await d.decodeCharacterAssetWrite(erased,original(erased)),erased);erased.snapshot.erasedAt='2026-10-30T00:00:00Z';assert.deepEqual(await d.decodeCharacterAssetWrite(erased,original(erased)),erased);erased.snapshot.definition=create.snapshot.definition;await assert.rejects(()=>d.decodeCharacterAssetWrite(erased,original(erased)));
 assert.deepEqual(await d.decodeCharacterAssetOriginal({kind:'not_located',resultIsNoncommitProof:false},original(create)),{kind:'not_located',resultIsNoncommitProof:false});await assert.rejects(()=>d.decodeCharacterAssetOriginal({kind:'not_located',resultIsNoncommitProof:true},original(create)));
});
test('character heads and bounded list summaries cannot substitute identities or return extension bodies',async()=>{
 const d=await import('../src/character-assets.ts');const head=fixture('CharacterAssetHead');assert.deepEqual(await d.decodeCharacterAssetHead(head,head.metadata.characterAssetId),head);await assert.rejects(()=>d.decodeCharacterAssetHead(head,'de_characterasset_'+'2'.repeat(26)));
 const page={items:[fixture('CharacterAssetSummary')],watermark:1,nextCursor:null},query=fixture('CharacterAssetListQuery');assert.deepEqual(await d.decodeCharacterAssetList(page,query),page);const duplicate=clone(page);duplicate.items.push(clone(page.items[0]));await assert.rejects(()=>d.decodeCharacterAssetList(duplicate,query));const leak=clone(page);leak.items[0].extensions=[];await assert.rejects(()=>d.decodeCharacterAssetList(leak,query));
});
test('character API sends one immutable command and readonly queries without new write identities',async()=>{
 const create=fixture('CharacterAssetWriteResult'),query=original(create),calls=[];const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});let finish;
 const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async(url,init)=>{calls.push({url,init});if(calls.length===1)await new Promise(resolve=>{finish=resolve;});return Response.json(create,{status:calls.length===1?201:200,headers:{ETag:create.receipt.metadata.etag}});}});
 const request=fixture('CreateCharacterAssetRequest');const pending=api.createCharacterAsset(request,query.idempotencyKey);request.definition.displayName='Changed after dispatch';finish();assert.deepEqual(await pending,create);assert.deepEqual(await api.readCharacterAssetOriginal(query),create);assert.equal(JSON.parse(calls[0].init.body).definition.displayName,'Mira');assert.equal(calls[1].init.headers['Idempotency-Key'],undefined);assert.equal(calls[1].init.method,'POST');assert.match(calls[1].url,/\/character-asset-original-read-queries$/);
});
test('character catalog exhaustion has its own finite known rejection without invalidating a session',async()=>{
 const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});const binding=session.capture();let maximum=Number.MAX_SAFE_INTEGER;const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json({errorCode:'DREAMECHO_CHARACTER_CATALOG_EXHAUSTED',details:{reason:'catalog_exhausted',maximum}},{status:409})});await assert.rejects(api.createCharacterAsset(fixture('CreateCharacterAssetRequest'),'character_catalog_limit_01'),e=>e.kind==='exhausted'&&e.status===409);assert.equal(session.capture(),binding);maximum=1;await assert.rejects(api.createCharacterAsset(fixture('CreateCharacterAssetRequest'),'character_catalog_limit_02'),e=>e.kind==='conflict');
});
test('all seven character API routes preserve explicit tags and never attach write keys to reads',async()=>{
 const first=fixture('CharacterAssetWriteResult'),id=first.receipt.metadata.characterAssetId,tag=first.receipt.metadata.etag,request=fixture('CreateCharacterAssetRequest'),archive=fixture('ArchiveCharacterAssetRequest'),updateReceipt=fixture('CharacterAssetUpdateReceipt'),archiveReceipt=fixture('CharacterAssetArchiveReceipt');const proof=r=>({kind:'located',receipt:r,snapshot:{...first.snapshot,metadata:r.metadata}});const update=proof(updateReceipt),archived=proof(archiveReceipt),page={items:[fixture('CharacterAssetSummary')],watermark:1,nextCursor:null};const calls=[];const session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});
 const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async(url,init)=>{calls.push({url,init});const index=calls.length-1;const values=[first,fixture('CharacterAssetHead'),update,archived,first.snapshot,first,page];const value=values[index],etag=value.receipt?.metadata.etag??value.metadata?.etag;return Response.json(value,{status:index===0?201:200,headers:etag?{ETag:etag}:{}});}});
 assert.deepEqual(await api.createCharacterAsset(request,first.receipt.idempotencyKey),first);assert.deepEqual(await api.getCharacterAssetHead(id),fixture('CharacterAssetHead'));assert.deepEqual(await api.updateCharacterAsset(id,request,updateReceipt.idempotencyKey,tag),update);assert.deepEqual(await api.archiveCharacterAsset(id,archive,archiveReceipt.idempotencyKey,tag),archived);assert.deepEqual(await api.readCharacterAssetRevision({characterAssetId:id,revision:1}),first.snapshot);assert.deepEqual(await api.readCharacterAssetOriginal(original(first)),first);assert.deepEqual(await api.listCharacterAssets(fixture('CharacterAssetListQuery')),page);
 assert.deepEqual(calls.map(c=>[new URL(c.url).pathname,c.init.method]),[['/api/dreamecho/v1/character-assets','POST'],[`/api/dreamecho/v1/character-assets/${id}`,'GET'],[`/api/dreamecho/v1/character-assets/${id}`,'PUT'],[`/api/dreamecho/v1/character-assets/${id}/archives`,'POST'],['/api/dreamecho/v1/character-asset-revision-read-queries','POST'],['/api/dreamecho/v1/character-asset-original-read-queries','POST'],['/api/dreamecho/v1/character-asset-list-queries','POST']]);
 for(const i of [1,4,5,6]){assert.equal(calls[i].init.headers['Idempotency-Key'],undefined);assert.equal(calls[i].init.headers['If-Match'],undefined);}for(const i of [2,3])assert.equal(calls[i].init.headers['If-Match'],tag);
});
test('a character 410 is admitted only as the exact original committed-erased proof with its strong tag',async()=>{
 const erased=fixture('CharacterAssetCommittedErased'),request=fixture('CreateCharacterAssetRequest'),session=new SessionManager();session.switchSession({principalId:'author',sessionEpoch:1,accessToken:'token'});let value=erased,etag=erased.receipt.metadata.etag;const api=new FetchDreamEchoApi(session,{baseUrl:'http://127.0.0.1:8081',fetch:async()=>Response.json(value,{status:410,headers:{ETag:etag}})});assert.deepEqual(await api.createCharacterAsset(request,erased.receipt.idempotencyKey),erased);value=fixture('CharacterAssetWriteResult');await assert.rejects(api.createCharacterAsset(request,erased.receipt.idempotencyKey),e=>e.kind==='invalid_response');value=erased;etag='"mismatch"';await assert.rejects(api.createCharacterAsset(request,erased.receipt.idempotencyKey),e=>e.kind==='invalid_response');
});

test('explicit full character cards preserve legacy bytes and exact private V2 material declarations',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts');const {jsonFingerprint}=await import('../src/fingerprint.ts');
 const legacy=fixture('CharacterAssetDefinition'),before=clone(legacy),full=fixture('CharacterAssetDefinitionV2');assert.deepEqual(validate(legacy),before);assert.deepEqual(validate(full),full);assert.deepEqual(validate(fixture('CharacterAssetDefinitionV2Minimal')),fixture('CharacterAssetDefinitionV2Minimal'));
 assert.equal(await jsonFingerprint(validate(legacy)),'sha256:e722392d577e3e50f0940bb10f0c7f865b33905ff3dbfdfd383edcf2b34abde0');assert.equal(await jsonFingerprint(validate(full)),'sha256:2833f4db760be6ce6284fbe01ba6278cba5bde61969aac880caaa2ddba46472b');assert.equal(legacy.schemaVersion,undefined);
 for(const key of Object.keys(full)){const bad=clone(full);delete bad[key];assert.throws(()=>validate(bad),key);}assert.throws(()=>validate({...legacy,schemaVersion:'1'}));assert.throws(()=>validate({...legacy,schemaVersion:'2'}));
 const result=validate(full);result.portrayal.openingBackground='Detached';assert.deepEqual(full,fixture('CharacterAssetDefinitionV2'));
});

test('full character cards reject forged execution proofs references Unicode and impossible voice settings',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts');const full=fixture('CharacterAssetDefinitionV2');
 const badCases=[v=>{v.media.voice.speed=Infinity;},v=>{v.media.voice.speed=NaN;},v=>{v.media.voice.speed=0.49;},v=>{v.media.voice.dynamicSpeed.minimum=1.2;v.media.voice.dynamicSpeed.maximum=1;},v=>{v.media.voice.dynamicSpeed.emotionOffsets.daily=1.11;},v=>{v.media.voice.dynamicSpeed.emotionOffsets.fake=0;},v=>{v.media.voice.dynamicSpeed.enabled=false;v.media.voice.dynamicSpeed.minimum=2;},v=>{v.portrayal.backgroundStory='\ud800';},v=>{v.portrayal.boundaries='A\rB';},v=>{v.profile.age=0.5;},v=>{v.profile.age=true;},v=>{v.media.portraitMaterialKey='voice';},v=>{v.media.motionMaterialKey='missing';},v=>{v.media.materials.push(clone(v.media.materials[0]));},v=>{v.portrayal.openings.push(clone(v.portrayal.openings[0]));},v=>{v.portrayal.defaultOpeningKey=null;},v=>{v.media.voice.defaultSampleKey='unknown';},v=>{v.media.voice.samples[0].openingKey='missing';},v=>{v.creation.image.referenceMaterialKeys=['voice'];},v=>{v.creation.motion.candidateMaterialKeys=['portrait'];},v=>{v.creation.voiceClone.candidates[0].sampleMaterialKey='portrait';},v=>{v.creation.auditions[0].candidateMaterialKey='portrait';},v=>{v.creation.auditions[0].requestId='forged';},v=>{v.creation.auditions[0].simulated=false;},v=>{v.distribution.allowedActions=['publish'];},v=>{v.media.materials[0].locator={kind:'asset',assetId:'de_asset_'+'1'.repeat(26)};},v=>{v.media.materials[0].locator.url='https://user:secret@example.invalid/a';},v=>{v.media.materials[0].locator.url='https:///missing-host';},v=>{v.media.materials[0].locator.url='https://example.invalid/a\n';}];
 for(const mutate of badCases){const bad=clone(full);mutate(bad);assert.throws(()=>validate(bad),String(mutate));}
 for(const speed of [null,0.5,1.125,2]){const value=clone(full);value.media.voice.speed=speed;assert.equal(validate(value).media.voice.speed,speed);}
 const empty=fixture('CharacterAssetDefinitionV2Minimal');empty.creation.image.prompt='x'.repeat(20000);empty.creation.motion.prompt='x'.repeat(20000);empty.media.voice.ttsStyle='x'.repeat(20000);empty.portrayal.backgroundStory='x'.repeat(20000);empty.creation.auditions=[{key:'a',scenario:'custom',openingKey:null,binding:null,text:'x'.repeat(20000),language:'',style:'x'.repeat(20000),speed:null,candidateMaterialKey:null}];empty.portrayal.characterNotes='x'.repeat(4000);assert.throws(()=>validate(empty));
});

test('V2 write proof hashing binds private fields and never expands public summaries',async()=>{
 const d=await import('../src/character-assets.ts'),proof=fixture('CharacterAssetWriteResultV2'),frame={...original(proof),request:fixture('CreateCharacterAssetRequestV2')};assert.deepEqual(await d.decodeCharacterAssetWrite(proof,frame),proof);
 const changed=clone(proof);changed.snapshot.definition.portrayal.boundaries='Substituted private limits';await assert.rejects(()=>d.decodeCharacterAssetWrite(changed,frame));
 const pending=d.decodeCharacterAssetWrite(proof,frame);proof.snapshot.definition.knowledge.entries[0].content='Mutation during hashing';assert.deepEqual(await pending,fixture('CharacterAssetWriteResultV2'));
 const page={items:[fixture('CharacterAssetSummary')],watermark:1,nextCursor:null};for(const field of ['profile','portrayal','knowledge','media','creation','distribution']){const leak=clone(page);leak.items[0][field]=fixture('CharacterAssetDefinitionV2')[field];await assert.rejects(()=>d.decodeCharacterAssetList(leak));}
});

test('every populated V2 field is required and rejects unknown sibling properties without decoder defaults',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts'),full=fixture('CharacterAssetDefinitionV2');
 const objects=[];function visit(value,path=[]){if(Array.isArray(value)){value.forEach((v,i)=>visit(v,[...path,i]));}else if(value&&typeof value==='object'){objects.push({path,keys:Object.keys(value)});for(const [k,v]of Object.entries(value))visit(v,[...path,k]);}}visit(full);
 const get=(root,path)=>path.reduce((v,k)=>v[k],root);
 for(const {path,keys}of objects){for(const k of keys){const bad=clone(full);delete get(bad,path)[k];assert.throws(()=>validate(bad),`${path.join('.')}.${k}`);}const bad=clone(full);get(bad,path).unexpected='injected';assert.throws(()=>validate(bad),`${path.join('.')}.unexpected`);}
});

test('author material URLs reject empty userinfo and exact Unicode whitespace without fetching or normalizing',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts');const full=fixture('CharacterAssetDefinitionV2');
 for(const url of ['https://@example.invalid/a','https://:@example.invalid/a','https://example.invalid/\u0085','https://example.invalid/\u0080','https://example.invalid/\u009f','https://example.invalid/\u3000','https://example.invalid:99999/a','https://example.invalid/a\\b']){const value=clone(full);value.media.materials[0].locator.url=url;assert.throws(()=>validate(value),url);}
 for(const url of ['https://example.invalid/a#contact@example.invalid','https://example.invalid/\ufeff','https://example.invalid:0/a','https://example.invalid:/a']){const value=clone(full);value.media.materials[0].locator.url=url;assert.equal(validate(value).media.materials[0].locator.url,url);}
});

test('required V2 narrative and custom preference text reject whitespace while optional declarations remain literal',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts'),full=fixture('CharacterAssetDefinitionV2');
 const edits=[v=>{v.portrayal.openings[0].message=' \t\n';},v=>{v.portrayal.dialogueExamples[0].userText=' \t\n';},v=>{v.portrayal.dialogueExamples[0].characterText=' \t\n';},v=>{v.knowledge.entries[0].keyword=' \u0085';},v=>{v.knowledge.entries[0].content=' \t\n';},...['tone','verbosity','helpStyle'].map(k=>v=>{v.portrayal.expressionPreferences[k]={kind:'custom',text:' \t\n'};})];
 for(const edit of edits){const value=clone(full);edit(value);assert.throws(()=>validate(value),String(edit));}
 const optional=clone(full);optional.portrayal.backgroundStory=' \t\n';optional.portrayal.boundaries=' \t\n';optional.profile.occupation=' ';assert.deepEqual(validate(optional),optional);
});

test('author material URL storage uses one bounded ASCII host subset without IDNA or IPv4 alias normalization',async()=>{
 const {validateCharacterAssetDefinition:validate}=await import('../src/character-assets.ts'),full=fixture('CharacterAssetDefinitionV2');
 const dns253=[63,63,63,61].map(n=>'a'.repeat(n)).join('.');
 for(const url of ['https://münich.example/a','https://u＠example.com/a','https://xn--mnich-kva.example/a','https://XN--test.example/a','https://bad_label.example/a','https://-bad.example/a','https://bad-.example/a','https://example..invalid/a','https://127.1/a','https://0177.0.0.1/a','https://0x7f.0.0.1/a','https://1.2.3.4./a','https://example.123/a','https://example.0x/a','https://%65xample.invalid/a','https://example.invalid/a%zz','https://example.invalid/a?x=%A','https://example.invalid/a#%','https://[fe80::1%25zone]/a',`https://${'a'.repeat(64)}.invalid/a`,`https://${dns253}./a`]){const value=clone(full);value.media.materials[0].locator.url=url;assert.throws(()=>validate(value),url);}
 for(const url of ['https://LOCAL/a','https://example.invalid./a','https://127.0.0.1:0/a','https://[::1]:65535/a','https://[2001:db8::1]/a','https://example.invalid/路径?q=%20#contact@example.invalid',`https://${dns253}/a`]){const value=clone(full);value.media.materials[0].locator.url=url;assert.equal(validate(value).media.materials[0].locator.url,url);}
});

test('logical character erasure is exact and legacy owner-hash erasure remains closed',async()=>{
 const {decodeCharacterAssetSnapshot:decode}=await import('../src/character-assets.ts');const a=fixture('CharacterAssetAvailable');const legacy={availability:'erased',metadata:a.metadata,erasedAt:'2026-11-01T00:00:00Z'};
 assert.deepEqual(await decode(legacy),legacy);
 for(const scope of ['logical_revision','owner_body_hash']){const body={...legacy,erasureScope:scope};assert.deepEqual(await decode(body),body);}
 for(const scope of [null,'unexpected',false,0,[],{}])await assert.rejects(decode({...legacy,erasureScope:scope}));
 for(const key of ['availability','metadata','erasedAt']){const body={...legacy,erasureScope:'logical_revision'};delete body[key];await assert.rejects(decode(body));}
});
