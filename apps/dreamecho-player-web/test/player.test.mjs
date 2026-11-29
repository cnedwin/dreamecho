import '../../../packages/dreamecho-ui/test/image-video-cross-device-recovery.test.mjs';
import '../../../packages/dreamecho-ui/test/player-visual-mode-quotes.test.mjs';
import '../../../packages/dreamecho-ui/test/image-video-original-journal.test.mjs';
import '../../../packages/dreamecho-ui/test/image-video-storage-boundary.test.mjs';
import './director-guidance.test.mjs';
import './opening.test.mjs';
import './approved-story-prefill.test.mjs';
import '../../../packages/dreamecho-ui/test/approved-story-link.test.mjs';
import './image-video-workspace-initialization.test.mjs';
import './memory-controls.test.mjs';
import './memory-review-lease.test.mjs';
import {observePlayerViewport,containPlayerDialog,canSubmitStoryText} from '../src/mobile.ts';
import test from 'node:test';
import './private-playtest-panel.test.mjs';
import './private-choice.test.mjs';
import './lease-recovery.test.mjs';
import './retail-turn.test.mjs';
import assert from 'node:assert/strict';
import { PlayerRuntime } from '../src/runtime.ts';
import { makePreview } from '../../../packages/dreamecho-ui/src/preview.ts';
import { jsonFingerprint, turnFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { readFileSync } from 'node:fs';
import { presentSpeaker } from '../src/speaker.ts';
import { SessionManager } from '../../../packages/dreamecho-client-core/src/index.ts';
import { preferenceOwner, preferenceProfiles, preferenceReceipt, preferenceCleared, preferenceForgetReceipt } from '../../../packages/dreamecho-ui/test/preference-fixtures.mjs';
import { ApiError } from '../../../packages/dreamecho-ui/src/api.ts';

function preferenceGate(){let resolve;const promise=new Promise(r=>{resolve=r;});return{promise,resolve};}

test('only one trusted fixed Studio navigation capability enables a player link',async()=>{
  const {readStudioEntryHref}=await import('../src/navigation.ts');const path='/_dreamecho/development/open-studio';assert.equal(readStudioEntryHref([path]),path);
  for(const values of [[],[path,path],[''],['http://127.0.0.1:8081'],['http://127.0.0.1:5174'],[path+'?next=/'],['/_dreamecho/development/studio-entry'],[path+'#token'],[' '+path]])assert.equal(readStudioEntryHref(values),undefined);
});

test('the public preview uses the generated static semantics seal separately from its fixture content hash',async()=>{
  const {dreamEchoStatic2DSemanticIdentity}=await import('../../../packages/dreamecho-sdk-typescript/generated/types.ts');const {webCapabilities,previewHash}=await import('../../../packages/dreamecho-ui/src/preview.ts');const {plan,admission}=makePreview();assert.equal(plan.contentVersion,previewHash);assert.equal(plan.compatibilityRequirements.approvedFallbackSemanticIdentity,dreamEchoStatic2DSemanticIdentity);assert.equal(admission.approvedFallbackSemanticIdentity,dreamEchoStatic2DSemanticIdentity);assert.equal(webCapabilities().supportedFallbackSemanticIdentities.includes(previewHash),false);
});

test('static faces are finite distinct presets with neutral defaults and no arbitrary geometry input',async()=>{
  const {staticFace}=await import('../../../packages/dreamecho-ui/src/face.ts');const neutral=staticFace();assert.equal(neutral.expression,'neutral');assert.equal(neutral.bucket,'neutral');const faces=new Set([JSON.stringify(neutral)]);for(const expression of ['smile','sad','surprised','concerned','angry'])for(const bucket of ['subtle','normal','strong']){const face=staticFace(expression,bucket);assert.equal(face.expression,expression);assert.equal(face.bucket,bucket);assert.ok(face.leftBrow&&face.rightBrow);assert.ok(face.mouth.kind==='path'||face.mouth.kind==='oval');faces.add(JSON.stringify(face));assert.equal(Object.isFrozen(face),true);}assert.equal(faces.size,16);assert.deepEqual(staticFace('smile','neutral'),neutral);assert.deepEqual(staticFace('neutral','strong'),neutral);for(const expression of ['laugh','__proto__','<svg>'])assert.throws(()=>staticFace(expression,'normal'));assert.throws(()=>staticFace('smile','url(https://invalid.example)'));
});

test('public static stage rows keep exact art identities and an authorized unknown actor neutral',async()=>{
  const {presentStaticStage}=await import('../src/stage.ts');const {PresentationController}=await import('../../../packages/dreamecho-presentation/src/index.ts');const {webCapabilities,actorIds}=await import('../../../packages/dreamecho-ui/src/preview.ts');const {plan,admission}=structuredClone(makePreview());const third='de_character_'+'3'.repeat(26);plan.audience.participantCharacterIds.push(third);plan.orderedCues=plan.orderedCues.filter(c=>c.type!=='interaction');plan.orderedCues.push({cueId:'de_cue_'+'7'.repeat(26),sequence:7,startOffsetMs:6000,durationMs:0,type:'expression',characterId:third,expression:'angry',intensity:100},{cueId:'de_cue_'+'8'.repeat(26),sequence:8,startOffsetMs:6000,durationMs:0,type:'gesture',characterId:third,gesture:'wave',intensity:67});plan.compatibilityRequirements.requiredCueKinds=['scene','dialogue','expression','gesture'];admission.selectedCueKinds=plan.compatibilityRequirements.requiredCueKinds;const controller=new PresentationController(plan,webCapabilities(),admission);const snapshot=controller.advance(6000);const before=JSON.stringify(snapshot);const rows=presentStaticStage(snapshot,plan.audience);assert.deepEqual(rows.map(r=>[r.characterId,r.identity.art]),[[actorIds.mira,'mira'],[actorIds.elias,'elias'],[third,null]]);assert.equal(rows[0].stage.expression,'smile');assert.equal(rows[1].stage.expression,'neutral');assert.equal(rows[2].identity.name,'Character 3');assert.equal(rows[2].stage.expression,'angry');assert.equal(rows[2].gestureCaption,'Latest stage direction: Character 3 — Wave');assert.equal(snapshot.dialogue.approvedText,plan.orderedCues.find(c=>c.sequence===4).approvedText);assert.equal(JSON.stringify(snapshot),before);assert.deepEqual(presentStaticStage(null,plan.audience),[]);assert.equal(Object.isFrozen(rows),true);
});

test('stage rows cannot cross an admitted roster or substitute another actor under a copied map key',async()=>{
  const {presentStaticStage}=await import('../src/stage.ts');const {plan}=makePreview();const actor=plan.audience.participantCharacterIds[0];const snapshot={expressions:{[actor]:{type:'expression',characterId:'de_character_'+'4'.repeat(26),expression:'smile',intensity:40}},gestures:{}};assert.throws(()=>presentStaticStage(snapshot,plan.audience),/actor|roster|stage/i);snapshot.expressions={['de_character_'+'4'.repeat(26)]:{type:'expression',characterId:'de_character_'+'4'.repeat(26),expression:'smile',intensity:40}};assert.throws(()=>presentStaticStage(snapshot,plan.audience),/actor|roster|stage/i);
});

test('static stage playback replay and account disposal never create a quote or Core write',async()=>{
  const {presentStaticStage}=await import('../src/stage.ts');let calls=0;const runtime=new PlayerRuntime({baseUrl:'http://localhost:8080',fetch:async()=>{calls++;throw Error('Local stage playback must not call Core');}});runtime.advance();assert.equal(presentStaticStage(runtime.state.playback,runtime.state.plan.audience)[0].stage.expression,'smile');const approved=runtime.state.playback.dialogue.approvedText;runtime.autoplay(100);assert.equal(runtime.state.playback.dialogue.approvedText,approved);runtime.skip();assert.ok(runtime.state.playback.blockedDecisionPointId);assert.equal(calls,0);runtime.replay();assert.equal(presentStaticStage(runtime.state.playback,runtime.state.plan.audience)[0].stage.expression,'neutral');runtime.advance();runtime.disconnect();assert.equal(runtime.state.plan,null);assert.equal(runtime.state.playback,null);assert.deepEqual(presentStaticStage(runtime.state.playback,runtime.state.plan?.audience),[]);assert.equal(runtime.state.quote,null);assert.equal(calls,0);
});
function emptyPreferences(){const governanceRevision={scopeRevision:0,sourceEpoch:0,deletionEpoch:0,suppressionEpoch:0,purposeControlRevision:0,permissionRevision:0};return{availability:'not_initialized',views:[],profileRevision:0,watermark:{sourceSequence:0,profileRevision:0,governanceRevision,cutoffAt:'2026-10-31T00:00:00.000000Z'},governanceRevision};}
async function preferenceController(api){const {ExplicitPreferences}=await import('../src/preferences.ts');const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'player-token'});let next=0;return{session,controller:new ExplicitPreferences(session,api,{newKey:()=>`original_preference_key_${++next}`})};}
async function inspectPreferenceFrame(controller){
  const {Session}=await import('node:inspector/promises');const inspector=new Session();inspector.connect();globalThis.__dreamechoPreferenceFrameProbe=controller;
  try{const evaluated=await inspector.post('Runtime.evaluate',{expression:'globalThis.__dreamechoPreferenceFrameProbe'});const properties=await inspector.post('Runtime.getProperties',{objectId:evaluated.result.objectId,ownProperties:true});const frame=properties.privateProperties.find(item=>item.name==='#frame')?.value;if(!frame?.objectId)return null;const snapshot=await inspector.post('Runtime.callFunctionOn',{objectId:frame.objectId,functionDeclaration:'function(){return {hasRequest:Object.hasOwn(this,"request"),witness:JSON.parse(this.currentIdentity),valueHash:this.valueHash,expectedRevision:this.expectedRevision};}',returnByValue:true});return snapshot.result.value;}finally{delete globalThis.__dreamechoPreferenceFrameProbe;inspector.disconnect();}
}

test('account preferences never invent a profile clock before an authenticated current read',async()=>{
  const {ExplicitPreferences}=await import('../src/preferences.ts');const session=new SessionManager();let calls=0;
  const preferences=new ExplicitPreferences(session,{currentExplicitPreferences:async()=>{calls++;throw Error('offline');}});
  assert.equal(preferences.state.current,null);assert.equal(preferences.state.profileRevision,null);assert.equal(preferences.state.input,'');
  await preferences.refresh();await preferences.save();assert.equal(calls,0);assert.equal(preferences.state.current,null);assert.equal(preferences.state.profileRevision,null);
  session.switchSession({principalId:'owner',sessionEpoch:1,accessToken:'token'});await preferences.refresh();assert.equal(calls,1);assert.equal(preferences.state.current,null);assert.equal(preferences.state.profileRevision,null);assert.equal(preferences.state.reading,false);
});

test('replacing credentials clears local account preference text and original references',async()=>{
  const {ExplicitPreferences}=await import('../src/preferences.ts');const session=new SessionManager();session.switchSession({principalId:'owner',sessionEpoch:1,accessToken:'old'});
  const preferences=new ExplicitPreferences(session,{currentExplicitPreferences:async()=>{throw Error('offline');}});preferences.editAddress('Private chosen name');assert.equal(preferences.state.input,'Private chosen name');
  session.switchSession({principalId:'owner',sessionEpoch:1,accessToken:'replacement'});assert.equal(preferences.state.phase,'disposed');assert.equal(preferences.state.input,'');assert.equal(preferences.state.original,null);assert.equal(preferences.state.current,null);assert.equal(preferences.state.source,null);
});

test('setting an account name freezes one original and preserves later typing while its receipt arrives',async()=>{
  let current=emptyPreferences(),writes=0,submitted,key;const gate=preferenceGate();const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,setExplicitPreference:async(r,k)=>{writes++;submitted=structuredClone(r);key=k;await gate.promise;current=await preferenceProfiles(r.value.text);return preferenceReceipt(r,k);}});
  await controller.refresh();controller.editAddress('River');const saving=controller.save();const duplicate=controller.save();controller.editAddress('Later local name');gate.resolve();await Promise.all([saving,duplicate]);assert.equal(writes,1);assert.equal(submitted.value.text,'River');assert.equal(submitted.expectedProfileRevision,0);assert.ok(key);assert.equal(controller.state.phase,'saved');assert.equal(controller.state.input,'Later local name');assert.equal(controller.state.current.views[0].facts[0].value.text,'River');assert.equal(controller.state.dirty,true);
});

test('an unknown preference command only reads its original identity despite current value agreement',async()=>{
  let current=emptyPreferences(),request,key,writes=0,reads=0,located=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,setExplicitPreference:async(r,k)=>{request=r;key=k;writes++;current=await preferenceProfiles(r.value.text);throw Error('COMMIT response lost');},readExplicitPreferenceCommand:async q=>{reads++;assert.equal(q.operationType,'profile.preference.set');assert.equal(q.idempotencyKey,key);return located?{kind:'located',receipt:await preferenceReceipt(request,key)}:{kind:'not_located',resultIsNoncommitProof:false};}});
  await controller.refresh();controller.editAddress('River');await controller.save();assert.equal(controller.state.phase,'unknown');await controller.refresh();assert.equal(controller.state.phase,'unknown');await controller.recover();controller.editAddress('New name');await controller.save();assert.equal(writes,1);assert.equal(reads,1);assert.equal(controller.state.phase,'unknown');located=true;await controller.recover();assert.equal(controller.state.phase,'saved');assert.equal(controller.state.input,'New name');assert.equal(writes,1);
});

test('forgetting an account name preserves a local draft and a new same-text source remains independent',async()=>{
  let current=await preferenceProfiles('River',1,1),forgetWrites=0,setWrites=0,original,forgotten;const first=current.views[0].facts[0];const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,forgetExplicitPreference:async(request,key)=>{forgetWrites++;assert.deepEqual(request,{factId:first.factId,expectedProfileRevision:1,reason:'user_requested'});forgotten=await preferenceForgetReceipt(request,key,1);current=await preferenceCleared();return forgotten;},setExplicitPreference:async(request,key)=>{setWrites++;assert.equal(request.expectedProfileRevision,2);current=await preferenceProfiles(request.value.text,3,2,{sourceSequence:2});return preferenceReceipt(request,key,2,{supersededFactId:null});},readExplicitPreferenceSource:async query=>({kind:'unavailable',reason:'not_available',factId:query.factId,sourceId:query.source.sourceId}),readExplicitPreferenceCommand:async query=>{assert.deepEqual(query,original);return{kind:'located',receipt:forgotten};}});
  await controller.refresh();controller.editAddress('Independent local draft');assert.equal(controller.canForget,true);await controller.forget();original=structuredClone(controller.state.original);assert.equal(forgetWrites,1);assert.equal(controller.state.phase,'saved');assert.equal(controller.state.current.availability,'cleared');assert.equal(controller.state.current.views[0].profileId,current.views[0].profileId);assert.equal(controller.state.profileRevision,2);assert.equal(controller.state.input,'Independent local draft');assert.equal(controller.currentAddress,null);assert.equal(controller.canForget,false);assert.equal(controller.canSave,true);assert.equal((await inspectPreferenceFrame(controller)).valueHash,null);
  controller.editAddress('River');await controller.save();assert.equal(setWrites,1);assert.equal(controller.currentAddress,'River');const nextSource=controller.state.current.views[0].facts[0].sourceRefs[0];assert.notEqual(nextSource.sourceId,first.sourceRefs[0].sourceId);assert.equal(nextSource.contentHash,first.sourceRefs[0].contentHash);await controller.recover(original);assert.equal(controller.currentAddress,'River','an old forget receipt cannot erase a new source');await controller.inspectSource({factId:first.factId,source:first.sourceRefs[0]});assert.equal(controller.currentAddress,'River');assert.equal(controller.state.current.views[0].facts[0].sourceRefs[0].sourceId,nextSource.sourceId);assert.equal(forgetWrites,1);assert.equal(setWrites,1);
});

test('an unknown forget only reads its original receipt even after an authorized cleared view',async()=>{
  let current=await preferenceProfiles(),writes=0,reads=0,located=false,receipt;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,forgetExplicitPreference:async(request,key)=>{writes++;receipt=await preferenceForgetReceipt(request,key);current=await preferenceCleared();throw Error('Forget COMMIT acknowledgement lost');},readExplicitPreferenceCommand:async query=>{reads++;assert.equal(query.operationType,'profile.preference.forget');assert.equal(query.idempotencyKey,receipt.idempotencyKey);assert.equal(query.requestFingerprint,receipt.requestFingerprint);return located?{kind:'located',receipt}:{kind:'not_located',resultIsNoncommitProof:false};}});
  await controller.refresh();controller.editAddress('Later independent draft');await controller.forget();const original=structuredClone(controller.state.original);assert.equal(controller.state.phase,'unknown');assert.equal(controller.state.current,null);await controller.refresh();assert.equal(controller.state.current.availability,'cleared');assert.equal(controller.state.phase,'unknown');await controller.recover();await controller.forget();await controller.save();assert.equal(writes,1);assert.equal(reads,1);assert.deepEqual(controller.state.original,original);assert.equal(controller.state.input,'Later independent draft');located=true;await controller.recover();assert.equal(controller.state.phase,'saved');assert.equal(controller.state.current.availability,'cleared');assert.equal(controller.state.input,'Later independent draft');assert.equal(writes,1);
});

test('a forget receipt requires the exact predecessor and a bodyless cleared result at its own revision',async()=>{
  let current=await preferenceProfiles(),wrongSource=true;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,forgetExplicitPreference:async(request,key)=>{const receipt=await preferenceForgetReceipt(request,key);if(wrongSource)receipt.erasedSourceId='de_source_'+'4'.repeat(26);return receipt;},readExplicitPreferenceCommand:async query=>{const request={factId:current.views[0].facts[0].factId,expectedProfileRevision:1,reason:'user_requested'};return{kind:'located',receipt:await preferenceForgetReceipt(request,query.idempotencyKey)};}});
  await controller.refresh();await controller.forget();assert.equal(controller.state.phase,'unknown','an unrelated source receipt cannot settle this forget');assert.equal(controller.state.receipt,null);wrongSource=false;await controller.recover();assert.equal(controller.state.phase,'saved');assert.equal(controller.state.current,null,'the old revision cannot remain current after a known forget');current=await preferenceProfiles('Forged available result',2,2);await controller.refresh();assert.equal(controller.state.current,null,'the forget revision is cleared, never a newly created fact');current=await preferenceCleared();await controller.refresh();assert.equal(controller.state.current.availability,'cleared');const changed=structuredClone(current);changed.watermark.cutoffAt='2026-10-31T02:00:00.000000Z';changed.views[0].watermark=structuredClone(changed.watermark);current=changed;await controller.refresh();assert.equal(controller.state.current,null,'a cleared revision keeps its immutable event timestamp');
});

test('a late original forget receipt cannot clear a separately refreshed new same-name source',async()=>{
  const first=await preferenceProfiles();let current=first,request,writes=0;const gate=preferenceGate();const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,forgetExplicitPreference:async(r,key)=>{request=r;writes++;await gate.promise;return preferenceForgetReceipt(r,key);}});await controller.refresh();controller.editAddress('Independent draft');const forgetting=controller.forget();while(!request)await new Promise(resolve=>setImmediate(resolve));current=await preferenceProfiles('River',3,2,{sourceSequence:2});await controller.refresh();gate.resolve();await forgetting;assert.equal(controller.state.phase,'saved');assert.equal(controller.currentAddress,'River');assert.equal(controller.state.current.views[0].facts[0].sourceRefs[0].sourceId,current.views[0].facts[0].sourceRefs[0].sourceId);assert.equal(controller.state.input,'Independent draft');assert.equal(writes,1);
});

test('forget admission closes before dispatch if its observed source is retired during hashing',async()=>{
  const current=await preferenceProfiles();let writes=0;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,forgetExplicitPreference:async()=>{writes++;},readExplicitPreferenceSource:async query=>({kind:'unavailable',reason:'not_available',factId:query.factId,sourceId:query.source.sourceId})});await controller.refresh();controller.editAddress('Independent input');const forgetting=controller.forget();await controller.inspectSource();await forgetting;assert.equal(writes,0);assert.equal(controller.state.phase,'conflict');assert.equal(controller.state.original,null);assert.equal(controller.state.input,'Independent input');
});

test('forget requires a current active setting and cannot outlive a replacement session during hashing',async()=>{
  let current=emptyPreferences(),writes=0;const {controller,session}=await preferenceController({currentExplicitPreferences:async()=>current,forgetExplicitPreference:async()=>{writes++;}});assert.equal(controller.canForget,false);await controller.forget();await controller.refresh();await controller.forget();current=await preferenceCleared();await controller.refresh();assert.equal(controller.canForget,false);await controller.forget();current=await preferenceProfiles('Active after clear',3,2,{sourceSequence:2});await controller.refresh();assert.equal(controller.canForget,true);const forgetting=controller.forget();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'replacement'});await forgetting;assert.equal(writes,0);assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.original,null);assert.equal(controller.state.current,null);
});

test('forget failures hide only the corresponding server body without retiring sources or replacing the original',async t=>{
  for(const row of [{name:'revision conflict',status:409,code:'DREAMECHO_PROFILE_REVISION_CONFLICT',reason:'profile_revision_conflict',phase:'conflict'},{name:'inactive fact',status:409,code:'DREAMECHO_PROFILE_FACT_NOT_ACTIVE',reason:'fact_not_active',phase:'conflict'},{name:'member forbidden',status:403,code:'DREAMECHO_FORBIDDEN',reason:'forbidden',phase:'local'},{name:'unknown acknowledgement',status:503,code:'DREAMECHO_RECONCILING',reason:'unknown',phase:'unknown'}])await t.test(row.name,async()=>{
    const current=await preferenceProfiles();let status=200,writes=0;const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const binding=session.capture();const {FetchDreamEchoApi}=await import('../../../packages/dreamecho-ui/src/api.ts');const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async url=>{if(url.endsWith('/profiles/current?view=user_preference'))return Response.json(current);assert.ok(url.endsWith('/explicit-preference-erasures'));writes++;return Response.json({errorCode:row.code,details:{reason:row.reason}},{status});}});const {ExplicitPreferences}=await import('../src/preferences.ts');const controller=new ExplicitPreferences(session,api);await controller.refresh();controller.editAddress('Unsaved independent input');status=row.status;await controller.forget();const original=structuredClone(controller.state.original);assert.equal(controller.state.phase,row.phase);assert.equal(controller.currentAddress,null);assert.equal(controller.state.source,null);assert.equal(controller.state.input,'Unsaved independent input');assert.equal(session.capture(),binding);await controller.forget();assert.equal(writes,1);await controller.refresh();assert.equal(controller.currentAddress,'River','a failed write is not a source tombstone');assert.deepEqual(controller.state.original,original);if(row.phase==='unknown'){assert.equal(controller.state.phase,'unknown');await controller.save();assert.equal(writes,1);}assert.equal(controller.state.input,'Unsaved independent input');
  });
});

test('a committed forget retires its immutable old source even after its body was already hidden',async()=>{
  const first=await preferenceProfiles();let current=first,receipt,fail=false;const gate=preferenceGate();const {controller}=await preferenceController({currentExplicitPreferences:async()=>{if(fail)throw Error('Read unavailable');return current;},forgetExplicitPreference:async(request,key)=>{receipt=await preferenceForgetReceipt(request,key);await gate.promise;return receipt;}});await controller.refresh();controller.editAddress('Independent input');const forgetting=controller.forget();while(!receipt)await new Promise(resolve=>setImmediate(resolve));fail=true;await controller.refresh();assert.equal(controller.state.current,null);gate.resolve();await forgetting;assert.equal(controller.state.phase,'saved');fail=false;current=await preferenceProfiles('River',3,1,{sourceSequence:2});await controller.refresh();assert.equal(controller.state.current,null,'a new certificate cannot restore the forgotten source ID');current=await preferenceProfiles('River',3,2,{sourceSequence:2});await controller.refresh();assert.equal(controller.currentAddress,'River');assert.equal(controller.state.input,'Independent input');
});

test('bodyless account witnesses reject backwards event effects across newer preference revisions',async t=>{
  for(const row of [{name:'source and retirement counts',start:()=>preferenceProfiles('Established',7,6,{sourceSequence:6}),bad:()=>preferenceProfiles('Contradictory',8,5,{sourceSequence:5}),good:()=>preferenceProfiles('Legitimate successor',8,7,{sourceSequence:7})},{name:'forgotten event count',start:()=>preferenceProfiles('Established',7,6,{sourceSequence:6}),bad:()=>preferenceProfiles('Contradictory',8,8,{sourceSequence:8}),good:()=>preferenceProfiles('Legitimate successor',8,7,{sourceSequence:7})},{name:'retirements after a cleared head',start:()=>preferenceCleared(5,4),bad:()=>preferenceProfiles('Contradictory',6,4,{sourceSequence:4}),good:()=>preferenceProfiles('Legitimate successor',6,5,{sourceSequence:5})}])for(const hidden of [false,true])await t.test(`${row.name}${hidden?' after the old body was hidden':''}`,async()=>{
    let current=await row.start(),failed=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{if(failed)throw Error('Temporarily unavailable');return current;}});await controller.refresh();if(hidden){failed=true;await controller.refresh();assert.equal(controller.state.current,null);failed=false;}current=await row.bad();await controller.refresh();assert.equal(controller.state.current,null,'a newer total revision cannot erase witnessed source, retirement or forget history');assert.equal(controller.canSave,false);current=await row.good();await controller.refresh();assert.equal(controller.currentAddress,'Legitimate successor');
  });
});

test('account snapshot intervals follow the shared v2 event policy with bodyless witnesses',async t=>{
  const policy=JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/ExplicitPreferenceEventPolicy.json',import.meta.url),'utf8'));assert.ok(Array.isArray(policy.intervals)&&policy.intervals.length>0);
  async function snapshot(row){const value=row.availability==='cleared'?await preferenceCleared(row.E,row.S):await preferenceProfiles('Shared policy name',row.E,row.S,{sourceSequence:row.S});value.governanceRevision.deletionEpoch=row.D;value.governanceRevision.suppressionEpoch=row.D;if(value.availability==='available')value.views[0].facts[0].deletionEpoch=row.D;value.views[0].sourceManifest.manifestHash=await jsonFingerprint({sources:value.views[0].sourceManifest.sources,governanceRevision:value.governanceRevision});return value;}
  for(const row of policy.intervals)for(const hidden of [false,true])await t.test(row.name+(hidden?' after body hiding':''),async()=>{let current=await snapshot(row.previous),failed=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{if(failed)throw Error('Read unavailable');return current;}});await controller.refresh();assert.deepEqual(controller.state.current,current);if(hidden){failed=true;await controller.refresh();assert.equal(controller.state.current,null);failed=false;}current=await snapshot(row.next);await controller.refresh();if(row.valid)assert.deepEqual(controller.state.current,current);else assert.equal(controller.state.current,null,'the interval must follow real set/correct/forget effects');});
});

test('explicit profile correction binds the current fact and a conflict preserves local input',async()=>{
  let current=await preferenceProfiles(),writes=0,submitted;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,correctExplicitPreference:async r=>{writes++;submitted=r;throw new ApiError('conflict','Version changed',409);}});
  await controller.refresh();const first=current.views[0].facts[0];controller.editAddress('New chosen name');await controller.save('inaccurate');assert.equal(writes,1);assert.deepEqual(submitted,{factId:first.factId,expectedProfileRevision:1,replacementValue:{kind:'text',text:'New chosen name'},reason:'inaccurate'});assert.equal(controller.state.phase,'conflict');assert.equal(controller.state.input,'New chosen name');await controller.save();assert.equal(writes,1);current=await preferenceProfiles('Other device',2,2);await controller.refresh();assert.equal(controller.state.input,'New chosen name');assert.equal(controller.state.profileRevision,2);
});

test('a typed account revision conflict hides stale server bodies while preserving the draft session and metadata witness',async()=>{
  const {FetchDreamEchoApi}=await import('../../../packages/dreamecho-ui/src/api.ts');let current=await preferenceProfiles('Second device old name',2,2),writes=0;const write=preferenceGate();const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'player-token'});const binding=session.capture();
  const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{if(url.endsWith('/profiles/current?view=user_preference'))return Response.json(current);if(url.endsWith('/explicit-preference-source-read-queries')){const query=JSON.parse(init.body);const fact=current.views[0].facts[0];return Response.json({kind:'available',...query,sourceKind:'explicit_setting',recordedAt:fact.recordedAt,facet:'address',value:fact.value});}assert.ok(url.endsWith('/profile-corrections'));writes++;await write.promise;return Response.json({errorCode:'DREAMECHO_PROFILE_REVISION_CONFLICT',details:{reason:'profile_revision_conflict'}},{status:409});}});
  const {ExplicitPreferences}=await import('../src/preferences.ts');const controller=new ExplicitPreferences(session,api);await controller.refresh();await controller.inspectSource();controller.editAddress('Second device draft');const saving=controller.save();while(writes===0)await new Promise(resolve=>setImmediate(resolve));const original=structuredClone(controller.state.original);controller.editAddress('Later independent draft');write.resolve();await saving;
  assert.equal(controller.state.phase,'conflict');assert.equal(controller.currentAddress,null);assert.equal(controller.state.current,null);assert.equal(controller.state.source,null);assert.equal(controller.state.profileRevision,null);assert.equal(controller.state.needsRefresh,true);assert.equal(controller.state.input,'Later independent draft');assert.equal(session.capture(),binding);assert.deepEqual(controller.state.original,original);assert.equal(controller.state.receipt,null);await controller.save();assert.equal(writes,1);
  current=await preferenceProfiles('Forged same revision',2,3);await controller.refresh();assert.equal(controller.state.current,null,'hiding the conflicted body must preserve its immutable metadata witness');current=await preferenceProfiles('Second device old name',2,2);await controller.refresh();assert.equal(controller.currentAddress,'Second device old name','a conflict is not permanent source erasure proof');current=await preferenceProfiles('Other device corrected name',3,3);await controller.refresh();assert.equal(controller.currentAddress,'Other device corrected name');assert.equal(controller.state.input,'Later independent draft');assert.equal(writes,1);
});

test('an old account conflict cannot hide an independently refreshed newer server source',async()=>{
  const {FetchDreamEchoApi}=await import('../../../packages/dreamecho-ui/src/api.ts');let current=await preferenceProfiles('Old name',1,1),writes=0;const write=preferenceGate();const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'player-token'});const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async url=>{if(url.endsWith('/profiles/current?view=user_preference'))return Response.json(current);writes++;await write.promise;return Response.json({errorCode:'DREAMECHO_PROFILE_REVISION_CONFLICT',details:{reason:'profile_revision_conflict'}},{status:409});}});const {ExplicitPreferences}=await import('../src/preferences.ts');const controller=new ExplicitPreferences(session,api);await controller.refresh();controller.editAddress('Independent draft');const saving=controller.save();while(writes===0)await new Promise(resolve=>setImmediate(resolve));current=await preferenceProfiles('Fresh newer name',2,2);await controller.refresh();write.resolve();await saving;assert.equal(controller.currentAddress,'Fresh newer name');assert.equal(controller.state.profileRevision,2);assert.equal(controller.state.input,'Independent draft');assert.equal(controller.state.needsRefresh,false);assert.equal(controller.state.phase,'conflict');
});

test('an unknown account write hides only its captured server body and preserves original-only recovery',async t=>{
  for(const newerRead of [false,true])await t.test(newerRead?'a late unknown response keeps a separately refreshed revision three':'an unknown write hides the old revision two',async()=>{
    let current=await preferenceProfiles('Old server name',2,2),writes=0,recoveries=0;const write=preferenceGate();const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'player-token'});const binding=session.capture();const {FetchDreamEchoApi}=await import('../../../packages/dreamecho-ui/src/api.ts');let original;const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{if(url.endsWith('/profiles/current?view=user_preference'))return Response.json(current);if(url.endsWith('/explicit-preference-command-read-queries')){recoveries++;assert.deepEqual(JSON.parse(init.body),original);return Response.json({kind:'not_located',resultIsNoncommitProof:false});}assert.ok(url.endsWith('/profile-corrections'));writes++;await write.promise;throw Error('Write response lost after sending');}});const {ExplicitPreferences}=await import('../src/preferences.ts');const controller=new ExplicitPreferences(session,api);await controller.refresh();controller.editAddress('Later independent draft');const saving=controller.save();while(writes===0)await new Promise(resolve=>setImmediate(resolve));original=structuredClone(controller.state.original);if(newerRead){current=await preferenceProfiles('New authorized server name',3,3);await controller.refresh();}write.resolve();await saving;
    assert.equal(controller.state.phase,'unknown');assert.equal(controller.currentAddress,newerRead?'New authorized server name':null);assert.equal(controller.state.needsRefresh,!newerRead);assert.equal(controller.state.source,null);assert.equal(controller.state.input,'Later independent draft');assert.equal(session.capture(),binding);assert.deepEqual(controller.state.original,original);assert.equal(controller.state.receipt,null);current=await preferenceProfiles('New authorized server name',3,3);await controller.refresh();assert.equal(controller.currentAddress,'New authorized server name');assert.equal(controller.state.phase,'unknown','a newer current view is not an original commit receipt');await controller.recover();await controller.save();assert.equal(controller.state.phase,'unknown');assert.deepEqual(controller.state.original,original);assert.equal(controller.state.input,'Later independent draft');assert.equal(writes,1);assert.equal(recoveries,1);
  });
});

test('source retirement follows full source identity and does not erase a new explicit source with the same name',async()=>{
  let current=await preferenceProfiles('River',1,1);const first=current.views[0].facts[0];let sourceQuery;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,readExplicitPreferenceSource:async q=>{sourceQuery=q;return{kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId};}});
  await controller.refresh();await controller.inspectSource();assert.equal(controller.state.current,null);assert.deepEqual(sourceQuery,{factId:first.factId,source:first.sourceRefs[0]});current=await preferenceProfiles('River',2,2);await controller.refresh();await controller.inspectSource({factId:first.factId,source:first.sourceRefs[0]});assert.equal(controller.state.current.views[0].facts[0].value.text,'River');assert.equal(controller.state.current.views[0].facts[0].sourceRefs[0].sourceId,current.views[0].facts[0].sourceRefs[0].sourceId);
});

test('an active preference read excludes other reads original imports and new writes at controller level',async()=>{
  const first=await preferenceProfiles();const gate=preferenceGate();let reads=0,writes=0,sourceReads=0,recoveries=0;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{reads++;if(reads>1)await gate.promise;return first;},setExplicitPreference:async()=>{writes++;},correctExplicitPreference:async()=>{writes++;},readExplicitPreferenceSource:async()=>{sourceReads++;},readExplicitPreferenceCommand:async()=>{recoveries++;}});
  await controller.refresh();controller.editAddress('Local name');const reading=controller.refresh();await controller.refresh();await controller.save();await controller.inspectSource();await controller.recover({operationType:'profile.preference.set',idempotencyKey:'imported_original_key_01',requestFingerprint:'sha256:'+'a'.repeat(64)});assert.equal(controller.state.reading,true);assert.equal(reads,2);assert.equal(writes,0);assert.equal(sourceReads,0);assert.equal(recoveries,0);assert.equal(controller.state.original,null);controller.editAddress('Typing remains local');gate.resolve();await reading;assert.equal(controller.state.input,'Typing remains local');assert.equal(controller.state.reading,false);
});

test('a saving preference owns asynchronous fingerprint admission before another original can be imported',async()=>{
  let writes=0,reads=0;const {controller}=await preferenceController({currentExplicitPreferences:async()=>emptyPreferences(),setExplicitPreference:async()=>{writes++;throw Error('unknown');},readExplicitPreferenceCommand:async()=>{reads++;return{kind:'not_located',resultIsNoncommitProof:false};}});
  await controller.refresh();controller.editAddress('River');const saving=controller.save();await controller.recover({operationType:'profile.correct',idempotencyKey:'unrelated_original_key_01',requestFingerprint:'sha256:'+'b'.repeat(64)});await saving;assert.equal(writes,1);assert.equal(reads,0);assert.equal(controller.state.original.operationType,'profile.preference.set');assert.equal(controller.state.phase,'unknown');
});

test('a source invalidation during fingerprinting closes admission before an unsent correction',async()=>{
  const first=await preferenceProfiles();let writes=0;const {controller}=await preferenceController({currentExplicitPreferences:async()=>first,correctExplicitPreference:async()=>{writes++;throw Error('must not send');},readExplicitPreferenceSource:async q=>({kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId})});
  await controller.refresh();controller.editAddress('New name');const saving=controller.save();await controller.inspectSource();await saving;assert.equal(writes,0);assert.equal(controller.state.current,null);assert.equal(controller.state.phase,'conflict');assert.equal(controller.state.original,null);assert.equal(controller.state.input,'New name');
});

test('a late setting receipt preserves a separate source read guard and cannot restore its old source',async()=>{
  let current=await preferenceProfiles();const writeGate=preferenceGate(),readGate=preferenceGate();let request,writes=0,reads=0;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{reads++;return current;},correctExplicitPreference:async(r,k)=>{request=r;writes++;await writeGate.promise;current=await preferenceProfiles(r.replacementValue.text,2,2);return preferenceReceipt(r,k,2);},readExplicitPreferenceSource:async q=>{await readGate.promise;return{kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId};}});
  await controller.refresh();controller.editAddress('Changed name');const writing=controller.save();while(!request)await new Promise(resolve=>setImmediate(resolve));const reading=controller.inspectSource();writeGate.resolve();await writing;assert.equal(controller.state.reading,true);assert.equal(controller.state.phase,'saved');assert.equal(reads,1);await controller.save();assert.equal(writes,1);readGate.resolve();await reading;assert.equal(controller.state.reading,false);assert.equal(controller.state.current,null);assert.equal(controller.state.receipt.profileRevision,2);await controller.refresh();assert.equal(controller.state.current.views[0].facts[0].value.text,'Changed name');assert.equal(writes,1);
});

test('a disposed preference read cannot clear the replacement owner read guard or expose old values',async()=>{
  const oldGate=preferenceGate(),newGate=preferenceGate();const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'old'});const {ExplicitPreferences}=await import('../src/preferences.ts');const old=new ExplicitPreferences(session,{currentExplicitPreferences:async()=>{await oldGate.promise;return preferenceProfiles('Old private name');}});const oldReading=old.refresh();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'replacement'});const replacement=new ExplicitPreferences(session,{currentExplicitPreferences:async()=>{await newGate.promise;return preferenceProfiles('Replacement name');}});const newReading=replacement.refresh();oldGate.resolve();await oldReading;assert.equal(old.state.phase,'disposed');assert.equal(old.state.current,null);assert.equal(replacement.state.reading,true);assert.equal(replacement.state.current,null);newGate.resolve();await newReading;assert.equal(replacement.state.current.views[0].facts[0].value.text,'Replacement name');assert.equal(replacement.state.reading,false);
});

test('profile 403 keeps local input while a current 401 disposes all account preference resources',async()=>{
  const current=await preferenceProfiles();let status=200;const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'token'});const binding=session.capture();const {FetchDreamEchoApi}=await import('../../../packages/dreamecho-ui/src/api.ts');const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async()=>Response.json(status===200?current:{},{status})});const {ExplicitPreferences}=await import('../src/preferences.ts');const controller=new ExplicitPreferences(session,api);await controller.refresh();controller.editAddress('Private local edit');status=403;await controller.save();assert.equal(controller.state.input,'Private local edit');assert.equal(controller.state.current,null);assert.equal(controller.currentAddress,null);assert.equal(controller.state.source,null);assert.equal(controller.state.profileRevision,null);assert.equal(controller.state.needsRefresh,true);assert.equal(controller.state.phase,'local');assert.equal(session.capture(),binding);status=200;await controller.refresh();assert.equal(controller.currentAddress,'River','write denial is not permanent source retirement');assert.equal(controller.state.input,'Private local edit');status=401;await controller.refresh();assert.equal(controller.state.phase,'disposed');assert.equal(controller.state.input,'');assert.equal(controller.state.current,null);assert.equal(controller.state.original,null);assert.throws(()=>session.capture());
});

test('a committed preference receipt prevents older current reads and binds its exact resulting fact',async()=>{
  let current=await preferenceProfiles();const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,correctExplicitPreference:async(r,k)=>preferenceReceipt(r,k,2)});
  await controller.refresh();controller.editAddress('My committed name');await controller.save();assert.equal(controller.state.phase,'saved');assert.equal(controller.state.receipt.profileRevision,2);assert.equal(controller.state.current,null,'revision one cannot be current after a known revision two receipt');assert.equal(controller.state.profileRevision,null);assert.equal(controller.canSave,false);
  current=await preferenceProfiles('Substituted body',2,2);await controller.refresh();assert.equal(controller.state.current,null,'a matching receipt revision must carry its original submitted value');current=await preferenceProfiles('My committed name',2,3);await controller.refresh();assert.equal(controller.state.current,null,'the receipt fixes fact and source identity');current=await preferenceProfiles('My committed name',2,2);await controller.refresh();assert.equal(controller.state.current.views[0].facts[0].value.text,'My committed name');assert.equal(controller.state.needsRefresh,false);
});

test('an exactly retired account source cannot return under a newer governance certificate',async()=>{
  let current=await preferenceProfiles('Same name',1,1);const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,readExplicitPreferenceSource:async q=>({kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId})});await controller.refresh();await controller.inspectSource();assert.equal(controller.state.current,null);current=await preferenceProfiles('Same name',2,1);await controller.refresh();assert.equal(controller.state.current,null,'immutable source one stays retired even if its governance certificate is changed');current=await preferenceProfiles('Same name',3,2);await controller.refresh();assert.equal(controller.state.current.views[0].facts[0].sourceRefs[0].sourceId,current.views[0].facts[0].sourceRefs[0].sourceId);assert.equal(controller.currentAddress,'Same name');
});

test('an arbitrary wrong source reference cannot permanently retire the real current source',async t=>{
  for(const [name,mutate] of [['wrong governance certificate',q=>{q.source.governanceRevision.permissionRevision++;}],['wrong content hash',q=>{q.source.contentHash='sha256:'+'a'.repeat(64);}],['wrong fact',q=>{q.factId='de_fact_'+'4'.repeat(26);}]])await t.test(`${name} does not retire the real current source`,async()=>{
    const current=await preferenceProfiles();const fact=current.views[0].facts[0];const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,readExplicitPreferenceSource:async q=>({kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId})});await controller.refresh();const wrong=structuredClone({factId:fact.factId,source:fact.sourceRefs[0]});mutate(wrong);await controller.inspectSource(wrong);assert.equal(controller.currentAddress,'River');await controller.refresh();assert.equal(controller.currentAddress,'River');
  });
});

test('a superseding receipt retires the original loaded source even if its current body was already hidden',async()=>{
  const first=await preferenceProfiles('Original',1,1);let current=first,reads=0,request;const gate=preferenceGate();const {controller}=await preferenceController({currentExplicitPreferences:async()=>{reads++;if(reads===2)throw Error('Current read unavailable');return current;},correctExplicitPreference:async(r,k)=>{request=r;await gate.promise;return preferenceReceipt(r,k,2);}});await controller.refresh();controller.editAddress('Replacement');const saving=controller.save();while(!request)await new Promise(resolve=>setImmediate(resolve));await controller.refresh();assert.equal(controller.state.current,null);gate.resolve();await saving;assert.equal(controller.state.receipt.profileRevision,2);current=await preferenceProfiles('Original',3,1);await controller.refresh();assert.equal(controller.state.current,null,'the receipt superseded the captured source even without a displayed current body');current=await preferenceProfiles('Original',4,4);await controller.refresh();assert.equal(controller.currentAddress,'Original');
});

test('long-lived account command frames retain source metadata and value hashes without old or retired name bodies',async()=>{
  let current=await preferenceProfiles('Previous private name',1,1),receipt;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,correctExplicitPreference:async(r,k)=>{receipt=await preferenceReceipt(r,k,2);current=await preferenceProfiles(r.replacementValue.text,2,2);return receipt;},readExplicitPreferenceSource:async q=>({kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId}),readExplicitPreferenceCommand:async()=>({kind:'located',receipt})});await controller.refresh();const previousSource=current.views[0].facts[0].sourceRefs[0];controller.editAddress('Submitted private name');await controller.save();const committedHash=current.views[0].facts[0].sourceRefs[0].contentHash;await controller.inspectSource();assert.equal(controller.state.current,null);assert.equal(controller.state.input,'');const frame=await inspectPreferenceFrame(controller);assert.equal(frame.hasRequest,false,'the long-lived local frame must not retain its submitted request body');assert.deepEqual(Object.keys(frame.witness.fact).sort(),['factId','recordedAt','revision','sourceRefs']);assert.equal(frame.witness.fact.sourceRefs[0].contentHash,previousSource.contentHash);assert.equal(frame.valueHash,committedHash);assert.equal(frame.expectedRevision,1);await controller.recover();assert.equal(controller.state.receipt.profileRevision,2);assert.equal(controller.state.current,null);
});

test('account profile and tenant identity stay fixed across newer preference revisions',async t=>{
  for(const field of ['profile','tenant'])await t.test(field,async()=>{let current=await preferenceProfiles();const {controller}=await preferenceController({currentExplicitPreferences:async()=>current});await controller.refresh();current=await preferenceProfiles('New revision',2,2);if(field==='profile')current.views[0].profileId='de_profile_'+'4'.repeat(26);else{const tenant='de_tenant_'+'4'.repeat(26);current.views[0].tenantId=tenant;current.views[0].facts[0].scope.tenantId=tenant;current.views[0].facts[0].visibility.tenantId=tenant;}await controller.refresh();assert.equal(controller.state.current,null,'a newer clock cannot change the established account profile identity');});
});

test('bodyless preference witnesses reject changed facts at the same revision after body hiding',async t=>{
  for(const hiding of ['source unavailable','read failure'])await t.test(hiding,async()=>{const first=await preferenceProfiles('Original',1,1);let current=first,fail=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{if(fail)throw Error('Temporary read failure');return current;},readExplicitPreferenceSource:async q=>({kind:'unavailable',reason:'not_available',factId:q.factId,sourceId:q.source.sourceId})});await controller.refresh();if(hiding==='source unavailable')await controller.inspectSource();else{fail=true;await controller.refresh();fail=false;}assert.equal(controller.state.current,null);current=await preferenceProfiles('Forged replacement',1,2);await controller.refresh();assert.equal(controller.state.current,null,'hiding a body must not discard the immutable revision identity');current=hiding==='read failure'?first:await preferenceProfiles('Legitimate next',2,2);await controller.refresh();assert.equal(controller.currentAddress,hiding==='read failure'?'Original':'Legitimate next');});
});

test('source read denial hides only its server-origin account body and preserves independent local edits',async t=>{
  for(const edit of [false,true])await t.test(edit?'independent input stays':'derived input is hidden',async()=>{const current=await preferenceProfiles();const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,readExplicitPreferenceSource:async()=>{throw new ApiError('forbidden','Source denied',403);}});await controller.refresh();if(edit)controller.editAddress('Independent local input');await controller.inspectSource();assert.equal(controller.state.current,null);assert.equal(controller.state.profileRevision,null);assert.equal(controller.state.needsRefresh,true);assert.equal(controller.state.input,edit?'Independent local input':'');await controller.refresh();assert.equal(controller.currentAddress,'River','a denied read did not prove permanent source retirement');});
});

test('an HTTP profile source 403 hides displayed private bodies without clearing the member session or local draft',async()=>{
  const current=await preferenceProfiles(),fact=current.views[0].facts[0];let denied=false,reads=0;const session=new SessionManager();session.switchSession({principalId:preferenceOwner,sessionEpoch:1,accessToken:'player-token'});const binding=session.capture();const {FetchDreamEchoApi}=await import('../../../packages/dreamecho-ui/src/api.ts');const api=new FetchDreamEchoApi(session,{baseUrl:'http://localhost:8080',fetch:async(url,init)=>{if(url.endsWith('/profiles/current?view=user_preference'))return Response.json(current);assert.ok(url.endsWith('/explicit-preference-source-read-queries'));reads++;if(denied)return Response.json({errorCode:'DREAMECHO_FORBIDDEN',details:{}},{status:403});const query=JSON.parse(init.body);return Response.json({kind:'available',...query,sourceKind:'explicit_setting',recordedAt:fact.recordedAt,facet:'address',value:fact.value});}});const {ExplicitPreferences}=await import('../src/preferences.ts');const controller=new ExplicitPreferences(session,api);await controller.refresh();await controller.inspectSource();assert.equal(controller.state.source.kind,'available');controller.editAddress('Independent second-device draft');denied=true;await controller.inspectSource();assert.equal(controller.state.current,null);assert.equal(controller.currentAddress,null);assert.equal(controller.state.source,null);assert.equal(controller.state.needsRefresh,true);assert.equal(controller.state.input,'Independent second-device draft');assert.equal(session.capture(),binding);denied=false;await controller.refresh();await controller.inspectSource();assert.equal(controller.currentAddress,'River');assert.equal(controller.state.source.kind,'available');assert.equal(controller.state.input,'Independent second-device draft');assert.equal(reads,3);
});

test('a denied copied-source query cannot clear an unrelated current account source',async()=>{
  const current=await preferenceProfiles();const fact=current.views[0].facts[0];let denied=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>current,readExplicitPreferenceSource:async q=>{if(denied)throw new ApiError('forbidden','Old source denied',403);return{kind:'available',factId:q.factId,source:q.source,sourceKind:'explicit_setting',recordedAt:fact.recordedAt,facet:'address',value:fact.value};}});await controller.refresh();await controller.inspectSource();const displayed=structuredClone(controller.state.source);denied=true;await controller.inspectSource({factId:'de_fact_'+'4'.repeat(26),source:{...fact.sourceRefs[0],sourceId:'de_source_'+'4'.repeat(26)}});assert.equal(controller.currentAddress,'River');assert.deepEqual(controller.state.source,displayed);
});

test('a recovered superseding receipt clears only input derived from its retired old source',async t=>{
  for(const edit of [false,true])await t.test(edit?'local input remains':'server-derived prefill clears',async()=>{const current=await preferenceProfiles();const request={factId:current.views[0].facts[0].factId,expectedProfileRevision:1,replacementValue:{kind:'text',text:'New committed name'},reason:'outdated'};const receipt=await preferenceReceipt(request,'recovered_original_key_01',2);let located=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{if(located)throw Error('Current view unavailable');return current;},readExplicitPreferenceCommand:async()=>{located=true;return{kind:'located',receipt};}});await controller.refresh();if(edit)controller.editAddress('Independent new edit');await controller.recover({operationType:receipt.operationType,idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint});assert.equal(controller.state.phase,'saved');assert.equal(controller.state.current,null);assert.equal(controller.state.input,edit?'Independent new edit':'');});
});

test('failed current reads hide server-derived name input without erasing a local draft or retiring its source',async t=>{
  for(const edit of [false,true])await t.test(edit?'local draft retained':'prefill hidden',async()=>{const current=await preferenceProfiles();let fail=false;const {controller}=await preferenceController({currentExplicitPreferences:async()=>{if(fail)throw new ApiError('forbidden','Current account view denied',403);return current;}});await controller.refresh();if(edit)controller.editAddress('Unsaved local choice');fail=true;await controller.refresh();assert.equal(controller.state.current,null);assert.equal(controller.state.input,edit?'Unsaved local choice':'');fail=false;await controller.refresh();assert.equal(controller.currentAddress,'River');assert.equal(controller.state.input,edit?'Unsaved local choice':'River');});
});

test('speaker presentation recognizes the two exact public fixture identities',()=>{
  const {plan}=makePreview();
  const [mira,elias]=plan.audience.participantCharacterIds;
  assert.deepEqual(presentSpeaker(mira,plan.audience),{name:'Mira',label:'MIRA',initial:'M',subtitle:'THE ARCHIVIST',art:'mira'});
  assert.deepEqual(presentSpeaker(elias,plan.audience),{name:'Elias',label:'ELIAS',initial:'E',subtitle:'THE LIGHTKEEPER',art:'elias'});
  assert.equal(presentSpeaker(undefined,plan.audience),null);
});

test('third and lookalike speakers keep stable public roster labels without borrowing fixture art',()=>{
  const {plan}=makePreview();const third=`de_character_${'0'.repeat(25)}3`;
  const lookalikeOne=`de_character_${'1'.repeat(26)}`;const lookalikeTwo=`de_character_${'2'.repeat(26)}`;
  const audience={...plan.audience,participantCharacterIds:[...plan.audience.participantCharacterIds,third,lookalikeOne,lookalikeTwo]};
  const before=structuredClone(audience);
  for(const [id,position] of [[lookalikeTwo,5],[third,3],[lookalikeOne,4],[third,3]]){
    assert.deepEqual(presentSpeaker(id,audience),{name:`Character ${position}`,label:`Character ${position}`,initial:'◇',subtitle:'STORY CHARACTER',art:null});
  }
  assert.deepEqual(audience,before);
});

test('speaker fallback uses only the current authorized public roster',()=>{
  const {plan}=makePreview();const third=`de_character_${'0'.repeat(25)}3`;const neutral={name:'Character',label:'CHARACTER',initial:'◇',subtitle:'STORY CHARACTER',art:null};
  assert.deepEqual(presentSpeaker(third,plan.audience),neutral);
  assert.deepEqual(presentSpeaker(third,undefined),neutral);
  const otherRoster={...plan.audience,participantCharacterIds:[third]};
  assert.deepEqual(presentSpeaker(plan.audience.participantCharacterIds[0],otherRoster),neutral);
});

test('public preview playback has no network or world mutation authority', () => {
  let requests=0;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async()=>{requests++;throw Error('unexpected request');}});
  runtime.advance();runtime.skip();runtime.replay();
  assert.equal(runtime.state.mode,'preview');
  assert.equal(requests,0);
  assert.ok(runtime.state.playback.dialogue.approvedText.includes('came back'));
  runtime.disconnect();
  assert.equal(runtime.state.plan,null);
});

test('a session replacement clears displayed dialogue before the next owner connects', () => {
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async()=>{throw Error('offline');}});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'a',contentHash:`sha256:${'a'.repeat(64)}`});
  assert.equal(runtime.state.mode,'connected');
  assert.equal(runtime.state.plan,null);
  assert.equal(runtime.state.playback,null);
  runtime.disconnect();
  assert.equal(runtime.state.operation,null);
});

test('failed session creation cannot be retried as a new world write', async () => {
  let writes=0;let reads=0;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async input=>{if(String(input).endsWith('/world-instances'))writes++;else if(String(input).endsWith('/world-creation-read-queries'))reads++;throw Error('timeout');}});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'a',contentHash:`sha256:${'a'.repeat(64)}`});
  await runtime.enterWorld(); await runtime.enterWorld();
  assert.equal(writes,1);
  assert.equal(reads,1);
  assert.equal(runtime.state.world,null);
  assert.ok(runtime.state.message.includes('original'));
});

test('unknown world creation recovers only the original receipt without another write',async()=>{
  const {admission}=makePreview();let writes=0;let queries=0;let key;let queryBody;
  const contentHash=`sha256:${'b'.repeat(64)}`;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    if(String(input).endsWith('/world-instances')){writes++;key=options.headers['Idempotency-Key'];throw Error('ack lost');}
    assert.ok(String(input).endsWith('/world-creation-read-queries'));assert.equal(options.headers['Idempotency-Key'],undefined);queries++;
    queryBody=JSON.parse(options.body);assert.equal(queryBody.idempotencyKey,key);
    if(queries===1)return Response.json({kind:'not_located',resultIsNoncommitProof:false});
    return Response.json({kind:'located',...queryBody,result:{instance:{instanceId:`de_instance_${'1'.repeat(26)}`,rootBranchId:`de_branch_${'1'.repeat(26)}`,contentVersion:contentHash,revision:0,createdAt:new Date().toISOString()},compatibility:admission}});
  }});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash});
  await runtime.enterWorld();await runtime.enterWorld();assert.equal(runtime.state.world,null);await runtime.enterWorld();
  assert.equal(writes,1);assert.equal(queries,2);assert.ok(runtime.state.world.instanceId.startsWith('de_instance_'));runtime.disconnect();
});

test('world receipt from a different original identity or old session cannot be displayed',async()=>{
  let resolve;let writes=0;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    if(String(input).endsWith('/world-instances')){writes++;throw Error('ack lost');}
    return await new Promise(done=>{resolve=done;});
  }});
  const bootstrap={principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'b'.repeat(64)}`};runtime.connect(bootstrap);await runtime.enterWorld();
  const pending=runtime.enterWorld();await new Promise(done=>setImmediate(done));runtime.connect({...bootstrap,principalId:'b',accessToken:'second'});
  resolve(Response.json({kind:'located',idempotencyKey:'another-key',requestFingerprint:`sha256:${'c'.repeat(64)}`,result:{instance:{instanceId:`de_instance_${'1'.repeat(26)}`,rootBranchId:`de_branch_${'1'.repeat(26)}`,contentVersion:bootstrap.contentHash,revision:0}}}));await pending;
  assert.equal(runtime.state.world,null);assert.equal(writes,1);runtime.disconnect();
});

test('a quote for another principal or altered action cannot be confirmed', async()=>{
  const {admission}=makePreview();
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async input=>String(input).endsWith('/world-instances')?Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission}):Response.json({quoteId:'q',principalId:'someone-else',actionFingerprint:`sha256:${'a'.repeat(64)}`,creditUnits:'0',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()})});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'a'.repeat(64)}`});
  await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'hello'});
  assert.equal(runtime.state.quote,null);
  assert.match(runtime.state.message,/quote.*binding/i);
});

test('unknown quote retries inspect the exact original request and not-located never authorizes a new quote',async()=>{
  const {admission}=makePreview();let writes=0,reads=0,turns=0,key,original,query;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    const path=new URL(String(input)).pathname;
    if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    if(path.endsWith('/action-quotes')){writes++;key=options.headers['Idempotency-Key'];original=JSON.parse(options.body);throw Error('quote acknowledgment lost');}
    if(path.endsWith('/turns')){turns++;throw Error('no turn expected');}
    assert.ok(path.endsWith('/action-quote-read-queries'));reads++;query=JSON.parse(options.body);assert.equal(options.headers['Idempotency-Key'],undefined);
    assert.deepEqual(query,{branchId:'branch',idempotencyKey:key,requestFingerprint:await jsonFingerprint({fingerprintVersion:'1',operationType:'quote.create',targetId:'branch',body:original})});
    if(reads===1)return Response.json({kind:'not_located',resultIsNoncommitProof:false});
    return Response.json({kind:'located',...query,result:{quoteId:'original-quote',principalId:'a',actionFingerprint:await jsonFingerprint(original.action),creditUnits:'2',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()}});
  }});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'a'.repeat(64)}`});await runtime.enterWorld();
  const intent={type:'say',text:'original text'};await runtime.quoteIntent(intent);intent.text='caller mutation';
  await runtime.quoteIntent({type:'say',text:'different action'});assert.equal(writes,1);assert.equal(reads,1);assert.equal(runtime.state.quote,null);assert.match(runtime.state.message,/original.*unresolved/i);
  assert.equal(runtime.hasUnresolvedQuote,true);assert.equal(runtime.quotedLine,null);
  await runtime.quoteIntent({type:'say',text:'third action'});assert.equal(writes,1);assert.equal(reads,2);assert.equal(turns,0);assert.equal(runtime.state.quote.quoteId,'original-quote');assert.equal(original.action.intent.text,'original text');
  assert.equal(runtime.hasUnresolvedQuote,false);assert.equal(runtime.quotedLine,'original text');
  runtime.dismissQuote();await runtime.quoteIntent({type:'say',text:'explicitly new action'});assert.equal(writes,2);runtime.disconnect();
});

test('foreign quote recovery identities and invalid recovered action bindings remain unresolved',async()=>{
  for(const mode of ['key','fingerprint','branch','principal','action','expired']){
    const {admission}=makePreview();let writes=0,reads=0,original;
    const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
      const path=new URL(String(input)).pathname;
      if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
      if(path.endsWith('/action-quotes')){writes++;original=JSON.parse(options.body);throw Error('lost');}
      reads++;const query=JSON.parse(options.body);const result={quoteId:'original-quote',principalId:'a',actionFingerprint:await jsonFingerprint(original.action),creditUnits:'1',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()};
      const response={kind:'located',...query,result};
      if(mode==='key')response.idempotencyKey='foreign';if(mode==='fingerprint')response.requestFingerprint=`sha256:${'b'.repeat(64)}`;if(mode==='branch')response.branchId='foreign';if(mode==='principal')result.principalId='foreign';if(mode==='action')result.actionFingerprint=`sha256:${'b'.repeat(64)}`;if(mode==='expired')result.expiresAt=new Date(0).toISOString();
      return Response.json(response);
    }});
    runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'a'.repeat(64)}`});await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'original'});await runtime.quoteIntent({type:'say',text:'new'});await runtime.quoteIntent({type:'say',text:'new again'});
    assert.equal(writes,1,mode);assert.equal(reads,2,mode);assert.equal(runtime.state.quote,null,mode);assert.match(runtime.state.message,/original.*unresolved/i,mode);runtime.disconnect();
  }
});

test('old-session quote recovery cannot display a result or block the new owner',async()=>{
  const {admission}=makePreview();let writes=0,finish,query,original;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    const path=new URL(String(input)).pathname;
    if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    if(path.endsWith('/action-quotes')){writes++;original=JSON.parse(options.body);throw Error('lost');}
    query=JSON.parse(options.body);return await new Promise(resolve=>{finish=resolve;});
  }});
  const bootstrap={principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'a'.repeat(64)}`};runtime.connect(bootstrap);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'private original'});
  const pending=runtime.quoteIntent({type:'say',text:'retry'});await new Promise(resolve=>setImmediate(resolve));assert.equal(typeof finish,'function');
  runtime.connect({...bootstrap,principalId:'b',sessionEpoch:2,accessToken:'new-token'});
  finish(Response.json({kind:'located',...query,result:{quoteId:'old-private-quote',principalId:'a',actionFingerprint:await jsonFingerprint(original.action),creditUnits:'99',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()}}));await pending;
  assert.equal(runtime.state.quote,null);assert.equal(runtime.state.busy,false);assert.match(runtime.state.message,/session connected/i);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'new owner'});assert.equal(writes,2);runtime.disconnect();
});

test('in-flight quote clicks keep one detached original write and an old-session acknowledgment is discarded',async()=>{
  const {admission}=makePreview();let writes=0,finish,original,started;const written=new Promise(resolve=>{started=resolve;});
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    if(String(input).endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    assert.ok(String(input).endsWith('/action-quotes'));writes++;original=JSON.parse(options.body);return await new Promise(resolve=>{finish=resolve;started();});
  }});
  const bootstrap={principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'a'.repeat(64)}`};runtime.connect(bootstrap);await runtime.enterWorld();
  const intent={type:'say',text:'private original'};const pending=runtime.quoteIntent(intent);intent.text='mutated during fingerprint';await written;
  await runtime.quoteIntent({type:'say',text:'double click'});runtime.dismissQuote();assert.equal(runtime.state.busy,true);assert.equal(writes,1);assert.equal(original.action.intent.text,'private original');
  runtime.connect(bootstrap);finish(Response.json({quoteId:'old-quote',principalId:'a',actionFingerprint:await jsonFingerprint(original.action),creditUnits:'77',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()}));await pending;
  assert.equal(runtime.state.quote,null);assert.equal(runtime.state.busy,false);assert.match(runtime.state.message,/session connected/i);assert.equal(writes,1);runtime.disconnect();
});

test('only an explicit dismissal permits a new quote after an unresolved original request',async()=>{
  const {admission}=makePreview();let writes=0,reads=0;const keys=[];
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    if(String(input).endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    if(String(input).endsWith('/action-quotes')){writes++;keys.push(options.headers['Idempotency-Key']);throw Error('lost');}
    assert.ok(String(input).endsWith('/action-quote-read-queries'));reads++;return Response.json({kind:'not_located',resultIsNoncommitProof:false});
  }});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:`sha256:${'a'.repeat(64)}`});await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'original'});await runtime.quoteIntent({type:'say',text:'retry'});assert.equal(writes,1);assert.equal(reads,1);
  runtime.dismissQuote();await runtime.quoteIntent({type:'say',text:'explicit new action'});assert.equal(writes,2);assert.equal(reads,1);assert.notEqual(keys[0],keys[1]);runtime.disconnect();
});

function sessionFailurePlayer(options={}){
  const {plan,admission}=makePreview();const base=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/Run.json',import.meta.url)));let turns=0;
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,init)=>{
    const path=new URL(String(input)).pathname;const body=init?.body?JSON.parse(init.body):null;
    if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    if(path.endsWith('/action-quotes'))return Response.json({quoteId:'quote',principalId:'a',actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()});
    if(path.endsWith('/wallets/current'))return options.wallet?await options.wallet():Response.json({},{status:401});
    if(path.endsWith('/turns')){turns++;if(options.turn)return await options.turn();return Response.json({status:'accepted',operationId:'operation',runId:plan.runId,turnId:plan.turnId,acceptedWorldRevision:0,reservedCredits:'0',eventsPath:`/api/dreamecho/v1/runs/${plan.runId}/events`});}
    if(path.endsWith('/events'))return options.stream?await options.stream():Response.json({},{status:401});
    if(path.includes('/runs/'))return Response.json({...base,runId:plan.runId,turnId:plan.turnId,result:{kind:'pending'}});
    throw Error('unexpected failure fixture route');
  }});
  const bootstrap={principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:plan.contentVersion};return {runtime,bootstrap,turns:()=>turns};
}

// Runtime/transport component evidence only; this is not a database integration fixture.
function presentationLeasePlayer(options={}){
  const {plan,admission}=structuredClone(makePreview());const base=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/Run.json',import.meta.url)));const receipt=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CommitReceipt.json',import.meta.url)));let identity,writes=0,quotes=0,presentations=0;const clock=options.now??Date.now;
  const result=()=>({kind:'committed',receipt:{...receipt,runId:plan.runId,turnId:plan.turnId,inputFingerprint:identity.payloadHash},deliveryId:'delivery',presentationPlanId:plan.planId,bodyAvailability:'available'});
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:8080',fetch:async(input,init)=>{const path=new URL(String(input)).pathname;const body=init?.body?JSON.parse(init.body):null;if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});if(path.endsWith('/action-quotes')){quotes++;return Response.json({quoteId:'quote',principalId:'a',actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()});}if(path.endsWith('/turns')){writes++;identity={operationId:'lease-operation',operationType:'turn.create',ownerPrincipalId:'a',sessionEpoch:1,targetId:'branch',payloadHash:await turnFingerprint('branch',body),idempotencyKey:init.headers['Idempotency-Key']};return Response.json({status:'accepted',operationId:identity.operationId,runId:plan.runId,turnId:plan.turnId,acceptedWorldRevision:0,reservedCredits:'0',eventsPath:'/api/dreamecho/v1/runs/'+plan.runId+'/events'});}if(path.endsWith('/operation-recovery-queries'))return Response.json({kind:'located',operation:identity,status:'committed',runId:plan.runId,receipt:result()});if(path.endsWith('/presentation-read-queries')){presentations++;return Response.json({kind:'ready',plan,admission:{...admission,expiresAt:new Date(clock()+(options.leaseMs??20)).toISOString()}});}if(path.endsWith('/events'))return new Response(new ReadableStream(),{headers:{'Content-Type':'text/event-stream'}});if(path.includes('/runs/'))return Response.json({...base,runId:plan.runId,turnId:plan.turnId,status:'committed',businessOutcome:'committed',commitStatus:'committed',operation:identity,result:result(),recovery:{...base.recovery,mode:'terminal'}});throw Error('Unexpected lease component route');}},options);
  const bootstrap={principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:plan.contentVersion};const ready=async(token='token')=>{runtime.connect({...bootstrap,accessToken:token});await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'One explicit story action'});await runtime.confirmQuote();runtime.advance();assert.ok(runtime.state.playback.expressions[plan.audience.participantCharacterIds[0]]);};return{runtime,plan,admission,receipt,ready,counts:()=>({writes,quotes,presentations})};
}

test('an independent authorization deadline clears cached stage and dialogue with no SSE event or user action',async()=>{
  const fixture=presentationLeasePlayer({leaseMs:200});const {runtime}=fixture;await fixture.ready();const counts=fixture.counts();let timeout;const hidden=new Promise((resolve,reject)=>{timeout=setTimeout(()=>reject(Error('The independent authorization deadline did not clear the cached delivery')),1500);runtime.subscribe(()=>{if(runtime.state.plan===null)resolve();});});try{await hidden;assert.equal(runtime.state.playback,null);assert.equal(runtime.state.run.result.receipt.receiptId,fixture.receipt.receiptId);assert.equal(runtime.state.runSnapshot.snapshotRequired,true);assert.deepEqual(fixture.counts(),counts);assert.equal(runtime.session.capture().principalId,'a');}finally{clearTimeout(timeout);runtime.disconnect();}
});

test('an expired runtime snapshot is hidden even if the platform has not delivered its timer callback',async()=>{
  let clock=Date.now();const scheduled=[];const fixture=presentationLeasePlayer({now:()=>clock,scheduleExpiry:(callback,delay)=>{const item={callback,delay,cancelled:false};scheduled.push(item);return()=>{item.cancelled=true;};}});const {runtime}=fixture;await fixture.ready();const counts=fixture.counts();clock+=21;assert.equal(runtime.state.plan,null);assert.equal(runtime.state.playback,null);assert.equal(runtime.state.run.result.receipt.receiptId,fixture.receipt.receiptId);assert.deepEqual(fixture.counts(),counts);await Promise.resolve();runtime.disconnect();
});

test('an early authorization callback rearms the same lease until its exact deadline',async()=>{
  let clock=Date.now();const scheduled=[];const fixture=presentationLeasePlayer({now:()=>clock,scheduleExpiry:(callback,delay)=>{const item={callback,delay,cancelled:false};scheduled.push(item);return()=>{item.cancelled=true;};}});const {runtime}=fixture;
  try{await fixture.ready();const first=scheduled.at(-1);first.callback();const rearmed=scheduled.at(-1);assert.notEqual(rearmed,first);assert.ok(runtime.state.plan);clock+=21;rearmed.callback();assert.equal(runtime.state.playback,null);assert.equal(fixture.counts().writes,1);}finally{runtime.disconnect();}
});

test('a delayed stream timer cannot keep a cached presentation after thirty seconds of silent transport',async t=>{
  const fixture=presentationLeasePlayer({leaseMs:60_000});const {runtime}=fixture;try{await fixture.ready();const counts=fixture.counts();t.mock.timers.enable({apis:['Date'],now:Date.now()});t.mock.timers.tick(30_001);assert.equal(runtime.state.plan,null);assert.equal(runtime.state.playback,null);assert.equal(runtime.state.runSnapshot.snapshotRequired,true);assert.equal(runtime.state.run.result.receipt.receiptId,fixture.receipt.receiptId);assert.deepEqual(fixture.counts(),counts);}finally{runtime.disconnect();}
});

test('a cancelled old authorization callback cannot clear a replacement plan or the same-owner replacement session',async()=>{
  let clock=Date.now();const scheduled=[];const fixture=presentationLeasePlayer({now:()=>clock,scheduleExpiry:(callback,delay)=>{const item={callback,delay,cancelled:false};scheduled.push(item);return()=>{item.cancelled=true;};}});const {runtime}=fixture;await fixture.ready();const old=scheduled.at(-1);assert.ok(old);runtime.installPresentation(fixture.plan,{...fixture.admission,expiresAt:new Date(clock+1000).toISOString()});const next=scheduled.at(-1);assert.notEqual(next,old);assert.equal(old.cancelled,true);clock+=21;old.callback();assert.ok(runtime.state.playback);assert.ok(runtime.state.plan);await fixture.ready('replacement-token');const latest=scheduled.at(-1);const binding=runtime.session.capture();old.callback();next.callback();assert.equal(runtime.session.capture(),binding);assert.ok(runtime.state.playback);clock+=21;latest.callback();assert.equal(runtime.state.playback,null);assert.equal(runtime.state.run.result.receipt.receiptId,fixture.receipt.receiptId);assert.equal(fixture.counts().writes,2);runtime.disconnect();
});
function assertSessionErased(runtime,generation){
  assert.equal(runtime.state.mode,'disconnected');assert.equal(runtime.state.sessionGeneration,generation+1);assert.equal(runtime.state.busy,false);
  for(const name of ['world','run','runSnapshot','operation','quote','plan','playback'])assert.equal(runtime.state[name],null,name);
  assert.throws(()=>runtime.session.capture());assert.match(runtime.state.message,/session.*expired/i);assert.doesNotMatch(runtime.state.message,/refund|failed/i);
}
test('Player API 401 clears displayed owner state, quote, credentials and the input render generation',async()=>{
  const {runtime,bootstrap}=sessionFailurePlayer();runtime.connect(bootstrap);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'private pending line'});assert.ok(runtime.state.quote);const generation=runtime.state.sessionGeneration;
  await assert.rejects(runtime.api.wallet());assertSessionErased(runtime,generation);await runtime.enterWorld();assert.equal(runtime.state.world,null);
});
test('Player workspace 403 preserves the session and pending quote',async()=>{
  const {runtime,bootstrap}=sessionFailurePlayer({wallet:async()=>Response.json({},{status:403})});runtime.connect(bootstrap);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'private pending line'});const generation=runtime.state.sessionGeneration;
  await assert.rejects(runtime.api.wallet());assert.equal(runtime.state.sessionGeneration,generation);assert.equal(runtime.state.mode,'connected');assert.ok(runtime.state.quote);assert.equal(runtime.session.capture().principalId,'a');runtime.disconnect();
});
test('Player queue POST 401 disposes local operation references without inventing a business outcome',async()=>{
  const {runtime,bootstrap,turns}=sessionFailurePlayer({turn:async()=>Response.json({},{status:401})});runtime.connect(bootstrap);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'private original turn'});const generation=runtime.state.sessionGeneration;
  await runtime.confirmQuote();assert.equal(turns(),1);assertSessionErased(runtime,generation);
});
test('Player SSE admission 401 clears all owner display and queue references',async()=>{
  const {runtime,bootstrap,turns}=sessionFailurePlayer();runtime.connect(bootstrap);await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'private original turn'});const generation=runtime.state.sessionGeneration;
  await runtime.confirmQuote();assert.equal(turns(),1);assertSessionErased(runtime,generation);
});
test('old-session 401 from API, queue or SSE never clears the replacement owner',async()=>{
  for(const channel of ['api','turn','stream']){
    let finish,started;const entered=new Promise(resolve=>{started=resolve;});const delayed=async()=>await new Promise(resolve=>{finish=resolve;started();});
    const fixture=sessionFailurePlayer(channel==='api'?{wallet:delayed}:channel==='turn'?{turn:delayed}:{stream:delayed});const {runtime,bootstrap}=fixture;runtime.connect(bootstrap);await runtime.enterWorld();
    let pending;if(channel==='api')pending=runtime.api.wallet().catch(()=>{});else{await runtime.quoteIntent({type:'say',text:'old owner'});pending=runtime.confirmQuote();}
    await entered;runtime.connect({...bootstrap,principalId:'new-owner',sessionEpoch:2,accessToken:'new-token'});await runtime.enterWorld();const replacement=runtime.session.capture();const generation=runtime.state.sessionGeneration;
    finish(Response.json({},{status:401}));await pending;await new Promise(resolve=>setImmediate(resolve));assert.equal(runtime.session.capture(),replacement,channel);assert.equal(runtime.state.sessionGeneration,generation,channel);assert.equal(runtime.state.mode,'connected',channel);assert.ok(runtime.state.world,channel);runtime.disconnect();
  }
});

test('committed playback is delivered through canonical read and governance revocation cannot replay its body',async()=>{
  const {plan,admission}=makePreview();
  const base=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/Run.json',import.meta.url)));
  const receipt=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CommitReceipt.json',import.meta.url)));
  let identity;let bodyAvailability='available';let writes=0;let presentations=0;
  const result=()=>({kind:'committed',receipt:{...receipt,runId:plan.runId,turnId:plan.turnId,inputFingerprint:identity.payloadHash},deliveryId:'delivery',presentationPlanId:plan.planId,bodyAvailability});
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    const path=new URL(String(input)).pathname;const body=options?.body?JSON.parse(options.body):null;
    if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    if(path.endsWith('/action-quotes'))return Response.json({quoteId:'quote',principalId:'a',actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()});
    if(path.endsWith('/turns')){writes++;identity={operationId:'operation',operationType:'turn.create',ownerPrincipalId:'a',sessionEpoch:1,targetId:'branch',payloadHash:await turnFingerprint('branch',body),idempotencyKey:options.headers['Idempotency-Key']};return Response.json({status:'accepted',operationId:'operation',runId:plan.runId,turnId:plan.turnId,acceptedWorldRevision:0,reservedCredits:'0',eventsPath:`/api/dreamecho/v1/runs/${plan.runId}/events`});}
    if(path.endsWith('/operation-recovery-queries'))return Response.json({kind:'located',operation:identity,status:'committed',runId:plan.runId,receipt:result()});
    if(path.endsWith('/presentation-read-queries')){presentations++;return Response.json({kind:'ready',plan,admission});}
    if(path.endsWith('/events'))return new Response(new ReadableStream(),{headers:{'Content-Type':'text/event-stream'}});
    if(path.includes('/runs/'))return Response.json({...base,runId:plan.runId,turnId:plan.turnId,status:'committed',businessOutcome:'committed',commitStatus:'committed',operation:identity,result:result(),recovery:{...base.recovery,mode:'terminal'}});
    throw new Error(`unexpected route ${path}`);
  }});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:plan.contentVersion});
  await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'hello'});await runtime.confirmQuote();
  assert.equal(runtime.state.operation.state,'committed');
  assert.ok(runtime.state.playback.dialogue.approvedText.includes('came back'));
  runtime.skip();runtime.replay();assert.equal(writes,1);assert.equal(presentations,1);
  bodyAvailability='revoked';await runtime.refreshRun();
  assert.equal(runtime.state.playback,null);assert.equal(runtime.state.plan,null);
  runtime.replay();assert.equal(runtime.state.playback,null);assert.equal(writes,1);assert.equal(presentations,1);
  assert.equal(runtime.state.run.result.receipt.receiptId,receipt.receiptId);
  runtime.disconnect();
});

test('committed display waits for a live read lease and controls clear it before another read',async()=>{
  const {plan,admission}=makePreview();const base=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/Run.json',import.meta.url)));const receipt=JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/CommitReceipt.json',import.meta.url)));
  let identity,releaseAdmission,controller;let writes=0,streams=0;const admissionGate=new Promise(resolve=>{releaseAdmission=resolve;});
  const result=()=>({kind:'committed',receipt:{...receipt,runId:plan.runId,turnId:plan.turnId,inputFingerprint:identity.payloadHash},deliveryId:'delivery',presentationPlanId:plan.planId,bodyAvailability:'available'});
  const runtime=new PlayerRuntime({baseUrl:'http://localhost:5173',fetch:async(input,options)=>{
    const path=new URL(String(input)).pathname;const body=options?.body?JSON.parse(options.body):null;
    if(path.endsWith('/world-instances'))return Response.json({instance:{instanceId:'world',rootBranchId:'branch',revision:0},compatibility:admission});
    if(path.endsWith('/action-quotes'))return Response.json({quoteId:'quote',principalId:'a',actionFingerprint:await jsonFingerprint(body.action),creditUnits:'0',reservesFunds:false,expiresAt:new Date(Date.now()+60000).toISOString()});
    if(path.endsWith('/turns')){writes++;identity={operationId:'operation',operationType:'turn.create',ownerPrincipalId:'a',sessionEpoch:1,targetId:'branch',payloadHash:await turnFingerprint('branch',body),idempotencyKey:options.headers['Idempotency-Key']};return Response.json({status:'accepted',operationId:'operation',runId:plan.runId,turnId:plan.turnId,acceptedWorldRevision:0,reservedCredits:'0',eventsPath:`/api/dreamecho/v1/runs/${plan.runId}/events`});}
    if(path.endsWith('/operation-recovery-queries'))return Response.json({kind:'located',operation:identity,status:'committed',runId:plan.runId,receipt:result()});
    if(path.endsWith('/presentation-read-queries'))return Response.json({kind:'ready',plan,admission});
    if(path.endsWith('/events')){streams++;if(streams===1)await admissionGate;return new Response(new ReadableStream({start(value){controller=value;}}),{headers:{'Content-Type':'text/event-stream'}});}
    if(path.includes('/runs/'))return Response.json({...base,runId:plan.runId,turnId:plan.turnId,status:'committed',businessOutcome:'committed',commitStatus:'committed',operation:identity,result:result(),recovery:{...base.recovery,mode:'terminal'}});
    throw new Error('unexpected fixture route');
  }});
  runtime.connect({principalId:'a',sessionEpoch:1,accessToken:'token',contentHash:plan.contentVersion});await runtime.enterWorld();await runtime.quoteIntent({type:'say',text:'hello'});const pending=runtime.confirmQuote();await new Promise(resolve=>setImmediate(resolve));assert.equal(runtime.state.plan,null);
  releaseAdmission();await pending;assert.ok(runtime.state.plan);assert.equal(streams,1);
  controller.enqueue(new TextEncoder().encode(`data: ${JSON.stringify({kind:'snapshot_required',runId:plan.runId,snapshotRequired:true,reason:'cursor_expired',snapshotPath:`/api/dreamecho/v1/runs/${plan.runId}`})}\n\n`));await new Promise(resolve=>setImmediate(resolve));
  assert.equal(runtime.state.plan,null);assert.equal(runtime.state.playback,null);assert.equal(runtime.state.run.result.receipt.receiptId,receipt.receiptId);assert.equal(streams,1);assert.equal(writes,1);runtime.replay();assert.equal(runtime.state.plan,null);
  await runtime.refreshRun();assert.ok(runtime.state.plan);assert.equal(streams,2);assert.equal(writes,1);
  controller.error(new Error('network closed'));await new Promise(resolve=>setImmediate(resolve));assert.equal(runtime.state.plan,null);assert.equal(runtime.state.playback,null);assert.equal(writes,1);runtime.disconnect();
});

// Browser lifecycle ports only. These tests do not certify browser layout or an OS keyboard.
class Element extends EventTarget{
  style={values:new Map(),overflow:'',setProperty(name,value){this.values.set(name,value);},getPropertyValue(name){return this.values.get(name)??'';},removeProperty(name){this.values.delete(name);}};
  attributes=new Map();children=[];isConnected=true;inert=false;tabIndex=0;tagName='BUTTON';isContentEditable=false;scrolls=0;
  constructor(doc){super();this.ownerDocument=doc;}
  getAttribute(name){return this.attributes.get(name)??null;}
  setAttribute(name,value){this.attributes.set(name,value);}
  removeAttribute(name){this.attributes.delete(name);}
  hasAttribute(name){return this.attributes.has(name);}
  getClientRects(){return this.hidden?[]:[{}];}
  closest(){return this.shell??null;}
  querySelectorAll(){return this.controls??[];}
  contains(element){return element===this||(this.controls??[]).includes(element);}
  focus(options){this.ownerDocument.activeElement=this;this.focusOptions=options;}
  scrollIntoView(options){this.scrolls++;this.scrollOptions=options;}
}
function environment(){const doc=new EventTarget();doc.body=new Element(doc);doc.documentElement=new Element(doc);doc.activeElement=new Element(doc);const win=new EventTarget();win.innerHeight=844;win.visualViewport=new EventTarget();Object.assign(win.visualViewport,{height:844,offsetTop:0,scale:1});const frames=[];win.requestAnimationFrame=callback=>{frames.push({callback,cancelled:false});return frames.length;};win.cancelAnimationFrame=id=>{frames[id-1].cancelled=true;};return{doc,win,frames,flush:()=>{for(const frame of frames.splice(0))frame.callback();}};}
function key(doc,key,shiftKey=false){const event=new Event('keydown',{cancelable:true});Object.assign(event,{key,shiftKey});doc.dispatchEvent(event);return event;}

test('mobile viewport tracks the visible keyboard area and only scrolls the still-focused editor',()=>{
  const {doc,win,flush}=environment();const input=new Element(doc);input.tagName='INPUT';doc.activeElement=input;const stop=observePlayerViewport(win,doc,doc.documentElement);
  Object.assign(win.visualViewport,{height:390,offsetTop:120});win.visualViewport.dispatchEvent(new Event('resize'));flush();
  assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-height'),'390px');assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-top'),'120px');assert.equal(doc.documentElement.getAttribute('data-dreamecho-keyboard'),'open');assert.equal(input.scrolls,1);assert.equal(input.scrollOptions.block,'nearest');
  win.visualViewport.dispatchEvent(new Event('scroll'));doc.activeElement=new Element(doc);flush();assert.equal(input.scrolls,1);stop();
});

test('keyboard dismissal pinch zoom and invalid viewport values cannot leave a stuck narrow keyboard layout',()=>{
  const {doc,win,flush}=environment();const input=new Element(doc);input.tagName='TEXTAREA';doc.activeElement=input;const stop=observePlayerViewport(win,doc,doc.documentElement);
  Object.assign(win.visualViewport,{height:300,offsetTop:0});win.visualViewport.dispatchEvent(new Event('resize'));flush();assert.equal(doc.documentElement.getAttribute('data-dreamecho-keyboard'),'open');
  Object.assign(win.visualViewport,{height:844});win.visualViewport.dispatchEvent(new Event('resize'));flush();assert.equal(doc.documentElement.getAttribute('data-dreamecho-keyboard'),'closed');
  Object.assign(win.visualViewport,{height:300,scale:2});win.visualViewport.dispatchEvent(new Event('resize'));flush();assert.equal(doc.documentElement.getAttribute('data-dreamecho-keyboard'),'closed');assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-height'),'844px');
  Object.assign(win.visualViewport,{height:NaN,offsetTop:Infinity,scale:1});win.visualViewport.dispatchEvent(new Event('resize'));flush();assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-height'),'844px');assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-top'),'0px');stop();
});

test('a browser that resizes both layout and visual viewports still exposes its keyboard state',()=>{
  const {doc,win,flush}=environment();const stop=observePlayerViewport(win,doc,doc.documentElement);const input=new Element(doc);input.tagName='INPUT';doc.activeElement=input;win.innerHeight=390;win.visualViewport.height=390;win.dispatchEvent(new Event('resize'));flush();assert.equal(doc.documentElement.getAttribute('data-dreamecho-keyboard'),'open');assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-height'),'390px');stop();
});

test('disposing a viewport owner removes callbacks restores its styles and cannot scroll the replacement session',()=>{
  const {doc,win,frames}=environment();doc.documentElement.style.setProperty('--dreamecho-viewport-height','600px');doc.documentElement.setAttribute('data-dreamecho-keyboard','original');const input=new Element(doc);input.tagName='INPUT';doc.activeElement=input;const stop=observePlayerViewport(win,doc,doc.documentElement);win.visualViewport.height=300;win.visualViewport.dispatchEvent(new Event('resize'));const late=frames.at(-1).callback;stop();late();win.visualViewport.height=200;win.visualViewport.dispatchEvent(new Event('resize'));
  assert.equal(input.scrolls,0);assert.equal(doc.documentElement.style.getPropertyValue('--dreamecho-viewport-height'),'600px');assert.equal(doc.documentElement.getAttribute('data-dreamecho-keyboard'),'original');
});

test('story form admission rejects composing Enter and blank text without changing the local draft',()=>{
  const text='  独立の草稿  ';for(const [composing,event] of [[true,{}],[false,{isComposing:true}],[false,{keyCode:229}]])assert.equal(canSubmitStoryText(text,composing,event),false);
  assert.equal(canSubmitStoryText(text,false,{isComposing:false,keyCode:13}),true);assert.equal(canSubmitStoryText(' \n ',false),false);assert.equal(text,'  独立の草稿  ');
});

test('dialog focus stays within visible controls and returns to its original trigger without scrolling',()=>{
  const {doc}=environment();const trigger=doc.activeElement;const shell=new Element(doc);const header=new Element(doc),main=new Element(doc),footer=new Element(doc),backdrop=new Element(doc);footer.inert=true;shell.children=[header,main,footer,backdrop];const dialog=new Element(doc);dialog.shell=shell;backdrop.contains=element=>element===dialog;const first=new Element(doc),disabled=new Element(doc),last=new Element(doc);disabled.setAttribute('disabled','');dialog.controls=[first,disabled,last];let closed=0;const stop=containPlayerDialog(dialog,doc,()=>closed++,trigger);
  assert.equal(doc.activeElement,first);assert.equal(header.inert,true);assert.equal(main.inert,true);assert.equal(backdrop.inert,false);doc.activeElement=last;assert.equal(key(doc,'Tab').defaultPrevented,true);assert.equal(doc.activeElement,first);key(doc,'Tab',true);assert.equal(doc.activeElement,last);
  doc.activeElement=trigger;doc.dispatchEvent(new Event('focusin'));assert.equal(doc.activeElement,first);assert.equal(key(doc,'Escape').defaultPrevented,true);assert.equal(closed,1);stop();assert.equal(doc.activeElement,trigger);assert.equal(trigger.focusOptions.preventScroll,true);assert.equal(header.inert,false);assert.equal(main.inert,false);assert.equal(footer.inert,true);assert.equal(doc.body.style.overflow,'');key(doc,'Escape');assert.equal(closed,1);
});

test('empty dialogs retain keyboard focus and disposal never restores a detached account trigger',()=>{
  const {doc}=environment();const trigger=doc.activeElement;const dialog=new Element(doc);dialog.controls=[];const stop=containPlayerDialog(dialog,doc,()=>{},trigger);assert.equal(doc.activeElement,dialog);assert.equal(key(doc,'Tab').defaultPrevented,true);assert.equal(doc.activeElement,dialog);trigger.isConnected=false;stop();assert.equal(doc.activeElement,dialog);assert.equal(dialog.hasAttribute('tabindex'),false);
});

test('dialog Escape used by a composing input cannot close the account editor',()=>{
  const {doc}=environment();const dialog=new Element(doc);dialog.controls=[new Element(doc)];let closed=0;const stop=containPlayerDialog(dialog,doc,()=>closed++);const event=new Event('keydown',{cancelable:true});Object.assign(event,{key:'Escape',isComposing:true,keyCode:229});doc.dispatchEvent(event);assert.equal(closed,0);assert.equal(event.defaultPrevented,false);key(doc,'Escape');assert.equal(closed,1);stop();
});
import './private-playtest.test.mjs';

import './performance-account.test.mjs';
