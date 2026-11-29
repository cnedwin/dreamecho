import test from 'node:test';
import assert from 'node:assert/strict';
import * as presentation from '../src/index.ts';
import { SessionManager } from '../../dreamecho-client-core/src/index.ts';
import { readFileSync } from 'node:fs';
import { webCapabilities } from '../../dreamecho-ui/src/preview.ts';

const hash = 'a'.repeat(64);
const actor = 'de_character_00000000000000000000000001';
const governance = { audienceRevision: 1, deletionEpoch: 0, permissionRevision: 1, sourceGrantRevision: 1 };
const sourceManifest = { manifestHash: hash, sources: [], governanceRevision: governance };
const scope = { tenantId: 'tenant-1', instanceId: 'instance-1', branchId: 'branch-1' };
const audience = { kind: 'public_scene', scope, sceneId: 'scene-1', participantCharacterIds: [actor], audienceRevision: 1 };
const asset = { assetId: 'asset-1', assetVersion: 1, objectVersionId: 'object-1', contentHash: hash, governanceRevision: governance, licenseVersion: hash, audience, sourceManifest };
const capabilities = { protocolVersion: '1', clientKind: 'web', appVersion: '0.1.0', presentationSchemaVersions: ['1'], renderers: ['static_2d'], audio: 'playback', inputModes: ['text', 'choice'], maxAssetBytes: 1000000, reducedMotion: false, locale: 'en-US', supportedCueKinds: ['scene', 'background', 'dialogue', 'expression', 'gesture', 'voice', 'sound', 'transition', 'camera', 'interaction', 'checkpoint'], supportedDecisionSemantics: ['core_validated_idempotent_v1'], supportedFallbackSemanticIdentities: [hash] };
const admission = { admissionId: 'admit-1', protocolVersion: '1', presentationSchemaVersion: '1', clientKind: 'web', status: 'admitted_with_fallback', selectedRenderer: 'static_2d', fallbacks: ['static_avatars'], capabilitiesHash: hash, expiresAt: '2026-11-01T00:00:00Z', requirementsHash: hash, admittedMinReaderProtocol: '1', decisionSemantics: 'core_validated_idempotent_v1', selectedCueKinds: capabilities.supportedCueKinds, approvedFallbackSemanticIdentity: hash };
const cue = (sequence, type, rest = {}, time = sequence * 100) => ({ cueId: `cue-${sequence}`, sequence, startOffsetMs: time, durationMs: 100, type, ...rest });
function plan(cues = [cue(1, 'scene', { sceneId: 'scene-1' }), cue(2, 'dialogue', { speakerCharacterId: actor, approvedText: 'Hello.', observationId: 'obs-1', audience })]) {
  return { planId: 'plan-1', schemaVersion: '1', runId: 'run-1', turnId: 'turn-1', worldRevision: 2, contentVersion: hash, audience, locale: 'en-US', assetManifestVersion: hash, assetManifest: { manifestVersion: hash, assets: [asset], governanceRevision: governance }, orderedCues: cues, decisionPoints: [], checkpoints: [], sourceManifest, governanceRevision: governance, compatibilityRequirements: { minReaderProtocol: '1', presentationSchemaVersion: '1', requiredCueKinds: [...new Set(cues.map(c => c.type))], decisionSemantics: 'core_validated_idempotent_v1', approvedFallbackSemanticIdentity: hash } };
}
const now = () => Date.parse('2026-10-31T00:00:00Z');
const controller = (p = plan(), caps = capabilities, a = admission, options = {}) => new presentation.PresentationController(p, caps, a, { now, ...options });
function decisionPlan() {
  const p = plan([cue(1, 'scene', { sceneId: 'scene-1' }), cue(2, 'interaction', { interactionId: 'choice-1', allowedIntentTypes: ['choose'], submitToCore: true }), cue(3, 'dialogue', { speakerCharacterId: actor, approvedText: 'After choice', observationId: 'obs-2', audience })]);
  p.decisionPoints = [{ decisionPointId: 'choice-1', expectedWorldRevision: 2, state: 'available', validUntil: '2026-10-31T01:00:00Z', options: [{ optionId: 'yes', label: 'Yes', intent: { type: 'choose', decisionPointId: 'choice-1', optionId: 'yes' } }], submissionRule: 'core_validated_idempotent' }]; return p;
}
const submission = { identity: { operationId: 'choice-op', operationType: 'turn.create', idempotencyKey: 'choice-key', ownerPrincipalId: 'alice', sessionEpoch: 1, targetId: 'branch-1', payloadHash: hash }, request: { clientMessageId: 'msg-1', expectedWorldRevision: 2, priceAcceptance: { kind: 'server_free_rule', ruleVersion: hash }, intent: { type: 'choose', decisionPointId: 'choice-1', optionId: 'yes' }, locale: 'en-US' } };
const accepted = { turnId: 'turn-2', runId: 'run-2', status: 'accepted', acceptedWorldRevision: 2, operationId: 'choice-op', reservedCredits: '0', eventsPath: '/api/dreamecho/v1/runs/run-2/events' };

test('ordered local playback advances scene and dialogue exactly once at cue offsets', () => {
  const p = controller(); assert.equal(p.advance(99).sceneId, undefined); assert.equal(p.advance(1).sceneId, 'scene-1'); assert.equal(p.advance(99).dialogue, undefined); assert.equal(p.advance(1).dialogue.approvedText, 'Hello.'); assert.equal(p.snapshot.appliedCueIds.length, 2); assert.equal(p.advance(500).appliedCueIds.length, 2);
});

test('static fallback plays expression, sound and camera semantics without Live2D', () => {
  const p = controller(plan([cue(1, 'scene', { sceneId: 'scene-1' }), cue(2, 'expression', { characterId: actor, expression: 'smile', intensity: 70 }), cue(3, 'sound', { asset, channel: 'effect', volumePercent: 50, loop: false }), cue(4, 'camera', { shot: 'close', targetCharacterId: actor, motion: 'zoom_in', fallback: 'static' })]), { ...capabilities, reducedMotion: true });
  const state = p.advance(500); assert.equal(state.renderer, 'static_2d'); assert.equal(state.expressions[actor].expression, 'smile'); assert.equal(state.sounds.effect.asset.assetId, 'asset-1'); assert.equal(state.camera.motion, 'static'); assert.equal(state.camera.shot, 'close');
});

test('finite stage admission rejects malformed direction values and unadmitted actors',async t=>{
  const valid={characterId:actor,expression:'smile',intensity:40};
  for(const [name,change] of [['fractional intensity',{intensity:0.7}],['negative intensity',{intensity:-1}],['oversized intensity',{intensity:101}],['string intensity',{intensity:'40'}],['missing intensity',{intensity:undefined}],['unknown expression',{expression:'laugh'}],['script expression',{expression:'url(https://invalid.example)'}],['off roster actor',{characterId:'de_character_'+'2'.repeat(26)}],['untyped actor',{characterId:'char-1'}],['missing actor',{characterId:undefined}]])await t.test(name,()=>assert.throws(()=>controller(plan([cue(0,'scene',{sceneId:'scene-1'},0),cue(1,'expression',{...valid,...change},0)])),/stage|expression|intensity|actor|roster/i));
  for(const gesture of ['dance','<script>',null])await t.test('unknown gesture '+String(gesture),()=>assert.throws(()=>controller(plan([cue(1,'gesture',{characterId:actor,gesture,intensity:40},0)])),/stage|gesture/i));
  for(const roster of [[],[actor,actor],Array.from({length:33},(_,i)=>'de_character_'+String(i).padStart(26,'0'))])await t.test('invalid roster '+roster.length,()=>{const p=plan([cue(1,'expression',valid,0)]);p.audience={...audience,participantCharacterIds:roster};assert.throws(()=>controller(p),/roster|actor|stage/i);});
});

test('stage state is sticky and a repeated scene clears both channels without rewriting dialogue',()=>{
  const original=cue(3,'dialogue',{speakerCharacterId:actor,approvedText:'Keep this approved line.',observationId:'obs-1',audience},0);const p=controller(plan([cue(0,'scene',{sceneId:'scene-1'},0),cue(1,'expression',{characterId:actor,expression:'angry',intensity:67},0),cue(2,'gesture',{characterId:actor,gesture:'point',intensity:40},0),original,cue(4,'scene',{sceneId:'scene-1'},1000),cue(5,'expression',{characterId:actor,expression:'sad',intensity:33},1000)]));const first=p.advance(0);assert.equal(first.expressions[actor].expression,'angry');assert.equal(first.gestures[actor].gesture,'point');const held=p.advance(999);assert.equal(held.expressions[actor].expression,'angry','durationMs is not a state TTL');const reset=p.advance(1);assert.equal(reset.expressions[actor].expression,'sad');assert.deepEqual(reset.gestures,{});assert.deepEqual(reset.dialogue,original);assert.equal(reset.appliedCueIds.length,6);p.advance(0);assert.equal(p.snapshot.appliedCueIds.length,6);
});

test('same-offset stage cues fold with the dialogue page and checkpoint restore stops at its exact prefix',()=>{
  const original=cue(3,'dialogue',{speakerCharacterId:actor,approvedText:'The approved words stay intact.',observationId:'obs-1',audience},0);const p=plan([cue(0,'scene',{sceneId:'scene-1'},0),cue(1,'expression',{characterId:actor,expression:'smile',intensity:40},0),cue(2,'gesture',{characterId:actor,gesture:'nod',intensity:40},0),original,cue(4,'checkpoint',{checkpointId:'checkpoint-1',committedEventId:'event-1',worldRevision:2,presentationSequence:4},0),cue(5,'gesture',{characterId:actor,gesture:'none',intensity:100},0),cue(6,'expression',{characterId:actor,expression:'angry',intensity:100},0)]);p.checkpoints=[{checkpointId:'checkpoint-1',scope,committedEventId:'event-1',worldRevision:2,presentationSequence:4,sourceManifest,governanceRevision:governance}];const player=controller(p);assert.equal(player.advance(0).expressions[actor].expression,'angry');const restored=player.restoreCheckpoint('checkpoint-1');assert.equal(restored.expressions[actor].expression,'smile');assert.equal(restored.gestures[actor].gesture,'nod');assert.deepEqual(restored.dialogue,original);assert.equal(restored.appliedCueIds.length,5);player.replay();assert.deepEqual(player.snapshot.expressions,{});assert.deepEqual(player.snapshot.gestures,{});
});

test('finite static buckets normalize explicit channel resets and reject invalid numeric inputs',async()=>{
  const {staticCharacterStage}=await import('../src/stage.ts');for(const [intensity,bucket] of [[0,'neutral'],[1,'subtle'],[33,'subtle'],[34,'normal'],[66,'normal'],[67,'strong'],[100,'strong']]){const state=staticCharacterStage({expression:'smile',intensity},{gesture:'wave',intensity});assert.equal(state.expression,intensity===0?'neutral':'smile');assert.equal(state.expressionBucket,bucket);assert.equal(state.gesture,intensity===0?'none':'wave');assert.equal(state.gestureBucket,bucket);}const reset=staticCharacterStage({expression:'neutral',intensity:100},{gesture:'none',intensity:100});assert.equal(reset.expressionBucket,'neutral');assert.equal(reset.gestureBucket,'neutral');assert.equal(reset.gestureLabel,null);for(const intensity of [-1,0.7,101,NaN,Infinity,'40'])assert.throws(()=>staticCharacterStage({expression:'smile',intensity}));
});

test('a copied cue discriminator cannot bypass its static channel validation',async()=>{
  const {staticCharacterStage}=await import('../src/stage.ts');assert.throws(()=>staticCharacterStage({type:'gesture',gesture:'wave',expression:'unapproved',intensity:40}),/stage|expression/i);assert.throws(()=>staticCharacterStage(undefined,{type:'expression',expression:'smile',gesture:'unapproved',intensity:40}),/stage|gesture/i);
});

test('shared canonical static-stage prefixes agree in ordinary and reduced-motion playback',async t=>{
  const corpus=JSON.parse(readFileSync(new URL('../../../contracts/examples/policies/StaticStageGoldenCorpus.json',import.meta.url),'utf8'));assert.equal(corpus.cases.length,8);
  for(const row of corpus.cases)for(const reducedMotion of [false,true])await t.test(row.name+(reducedMotion?' reduced motion':''),()=>{
    for(const sample of row.samples){const prefix=structuredClone(row.plan);prefix.orderedCues=prefix.orderedCues.filter(c=>c.sequence<=sample.throughSequence);const caps=webCapabilities(reducedMotion);const a={...admission,selectedCueKinds:caps.supportedCueKinds,approvedFallbackSemanticIdentity:prefix.compatibilityRequirements.approvedFallbackSemanticIdentity,expiresAt:'2027-01-01T00:00:00Z'};const state=controller(prefix,caps,a).skip();const expressions=Object.keys(state.expressions).sort().map(characterId=>{const stage=presentation.staticCharacterStage(state.expressions[characterId]);return{characterId,expression:stage.expression,intensity:stage.expressionIntensity,bucket:stage.expressionBucket};});const gestures=Object.keys(state.gestures).sort().map(characterId=>{const stage=presentation.staticCharacterStage(undefined,state.gestures[characterId]);return{characterId,gesture:stage.gesture,intensity:stage.gestureIntensity,bucket:stage.gestureBucket};});assert.deepEqual(expressions,sample.expressions,row.name+' expression prefix '+sample.throughSequence);assert.deepEqual(gestures,sample.gestures,row.name+' gesture prefix '+sample.throughSequence);assert.deepEqual(state.dialogue??null,sample.dialogue,row.name+' unchanged dialogue prefix '+sample.throughSequence);}
  });
});

test('every presentation read and control rejects an expired authorization and disposes its handles',async t=>{
  for(const operation of ['snapshot','advance','skip','replay','checkpoint','audio','decision'])await t.test(operation,async()=>{let clock=now();let stopped=0;const a={...admission,expiresAt:new Date(clock+10).toISOString()};const player=controller(plan([cue(0,'scene',{sceneId:'scene-1'},0),cue(1,'expression',{characterId:actor,expression:'smile',intensity:40},0),cue(2,'dialogue',{speakerCharacterId:actor,approvedText:'Private approved text',observationId:'obs-1',audience},0)]),capabilities,a,{now:()=>clock});player.registerAudioHandle(()=>{stopped++;});player.advance(0);clock+=10;if(operation==='decision')await assert.rejects(player.submitDecision('missing','missing',submission,async()=>accepted),/expired|disposed/i);else assert.throws(()=>{if(operation==='snapshot')return player.snapshot;if(operation==='advance')return player.advance(0);if(operation==='skip')return player.skip();if(operation==='replay')return player.replay();if(operation==='checkpoint')return player.restoreCheckpoint('missing');return player.registerAudioHandle(()=>{});},/expired|disposed/i);assert.equal(stopped,1);assert.throws(()=>player.snapshot,/disposed/i);});
});

test('version, capability, expired admission and unapproved fallback each prevent playback', () => {
  assert.throws(() => controller({ ...plan(), schemaVersion: '2' }), /version/i);
  assert.throws(() => controller(plan(), { ...capabilities, supportedCueKinds: ['scene'] }), /cue|capability/i);
  assert.throws(() => controller(plan(), capabilities, { ...admission, expiresAt: '2026-10-30T00:00:00Z' }), /expired/i);
  assert.throws(() => controller(plan(), capabilities, { ...admission, approvedFallbackSemanticIdentity: 'b'.repeat(64) }), /fallback/i);
  assert.throws(() => controller(plan(), capabilities, { ...admission, selectedRenderer: 'live2d' }), /renderer/i);
});

test('cue ordering and manifest references are validated before effects', () => {
  assert.throws(() => controller(plan([cue(2, 'scene', { sceneId: 'scene-1' }), cue(1, 'scene', { sceneId: 'scene-2' })])), /order|sequence/i);
  assert.throws(() => controller(plan([cue(1, 'sound', { asset: { ...asset, contentHash: 'b'.repeat(64) }, channel: 'effect', volumePercent: 50, loop: false })])), /asset|manifest/i);
  assert.throws(() => controller(plan([cue(1, 'scene', { sceneId: 'scene-1', script: 'fetch("https://evil.example")' })])), /field|script/i);
});

test('skip and autoplay stop at unresolved Core decision without generating a turn', () => {
  const p = controller(decisionPlan()); let state = p.skip(); assert.equal(state.blockedDecisionPointId, 'choice-1'); assert.equal(state.dialogue, undefined); state = p.autoplay(5000); assert.equal(state.blockedDecisionPointId, 'choice-1'); assert.equal(state.appliedCueIds.length, 2);
});

test('decision requires current revision, valid age, matching allowed option and idempotent Core submission', async () => {
  const p = controller(decisionPlan()); p.skip(); let called = 0;
  await assert.rejects(p.submitDecision('choice-1', 'yes', { ...submission, request: { ...submission.request, expectedWorldRevision: 3 } }, async () => { called++; return accepted; }), /revision/i);
  await assert.rejects(p.submitDecision('choice-1', 'wrong', submission, async () => { called++; return accepted; }), /option/i);
  assert.equal(called, 0);
  const result = await p.submitDecision('choice-1', 'yes', submission, async input => { called++; assert.equal(input.request.intent.type, 'choose'); assert.equal(input.identity.idempotencyKey, 'choice-key'); return accepted; });
  assert.equal(result.operationId, 'choice-op'); assert.equal(p.snapshot.blockedDecisionPointId, undefined); assert.equal(called, 1); assert.equal(p.advance(100).dialogue.approvedText, 'After choice');
  p.replay(); p.skip(); assert.equal(p.snapshot.blockedDecisionPointId, undefined); assert.equal(called, 1);
});

test('expired and consumed decision points cannot contact Core', async () => {
  for (const changed of [{ validUntil: '2026-10-30T00:00:00Z' }, { state: 'consumed' }]) {
    const p = decisionPlan(); p.decisionPoints[0] = { ...p.decisionPoints[0], ...changed }; const player = controller(p); player.skip(); let called = false;
    await assert.rejects(player.submitDecision('choice-1', 'yes', submission, async () => { called = true; return accepted; }), /expired|consumed|available/i); assert.equal(called, false);
  }
});

test('uncertain decision cannot be resubmitted with another key or replayed by skip', async () => {
  const p = controller(decisionPlan()); p.skip(); let called = 0;
  await assert.rejects(p.submitDecision('choice-1', 'yes', submission, async () => { called++; throw new Error('lost response'); }), /lost response/);
  await assert.rejects(p.submitDecision('choice-1', 'yes', { ...submission, identity: { ...submission.identity, operationId: 'new-op', idempotencyKey: 'new-key' } }, async () => { called++; return accepted; }), /original|unknown|bound/i);
  p.replay(); assert.equal(p.skip().blockedDecisionPointId, 'choice-1'); assert.equal(called, 1);
});

test('concurrent same choice shares one Core operation; conflicting choice cannot race it', async () => {
  const p = controller(decisionPlan()); p.skip(); let finish; let called = 0; const waiting = new Promise(resolve => { finish = resolve; });
  const first = p.submitDecision('choice-1', 'yes', submission, async () => { called++; return waiting; }); const second = p.submitDecision('choice-1', 'yes', submission, async () => { called++; return accepted; });
  await assert.rejects(p.submitDecision('choice-1', 'no', submission, async () => accepted), /option|bound/i); finish(accepted); assert.equal((await first).runId, 'run-2'); assert.equal((await second).runId, 'run-2'); assert.equal(called, 1);
});

test('checkpoint restore and replay rebuild local state without audio restart or decision writes', () => {
  const p = plan([cue(1, 'scene', { sceneId: 'scene-1' }), cue(2, 'sound', { asset, channel: 'music', volumePercent: 70, loop: true }), cue(3, 'checkpoint', { checkpointId: 'checkpoint-1', committedEventId: 'event-1', worldRevision: 2, presentationSequence: 3 }), cue(4, 'scene', { sceneId: 'scene-2' })]);
  p.checkpoints = [{ checkpointId: 'checkpoint-1', scope, committedEventId: 'event-1', worldRevision: 2, presentationSequence: 3, sourceManifest, governanceRevision: governance }]; const player = controller(p); player.skip(); assert.equal(player.snapshot.sceneId, 'scene-2'); const restored = player.restoreCheckpoint('checkpoint-1'); assert.equal(restored.sceneId, 'scene-1'); assert.deepEqual(restored.sounds, {}); assert.equal(restored.appliedCueIds.length, 3); assert.equal(player.replay().appliedCueIds.length, 0);
});

test('account switch disposes playback/audio and late Core response cannot reenable choice', async () => {
  const s = new SessionManager(); s.switchSession({ principalId: 'alice', sessionEpoch: 1, accessToken: 'a' }); const p = controller(decisionPlan(), capabilities, admission, { session: s }); let stopped = false; p.registerAudioHandle(() => { stopped = true; }); p.skip(); let finish;
  const pending = p.submitDecision('choice-1', 'yes', submission, async (_input, signal) => new Promise(resolve => { finish = () => { assert.equal(signal.aborted, true); resolve(accepted); }; }));
  await Promise.resolve(); s.switchSession({ principalId: 'bob', sessionEpoch: 2, accessToken: 'b' }); finish(); await assert.rejects(pending, /disposed|session/i); assert.equal(stopped, true); assert.throws(() => p.snapshot, /disposed/i);
});

test('account switch before deferred decision dispatch prevents any Core invocation', async () => {
  const s = new SessionManager(); s.switchSession({ principalId: 'alice', sessionEpoch: 1, accessToken: 'a' }); const p = controller(decisionPlan(), capabilities, admission, { session: s }); p.skip(); let called = false;
  const pending = p.submitDecision('choice-1', 'yes', submission, async () => { called = true; return accepted; }); s.switchSession(null); await assert.rejects(pending, /disposed|session/i); assert.equal(called, false);
});

test('disposing a decision rejects promptly even when transport ignores abort', async () => {
  const p = controller(decisionPlan()); p.skip(); const pending = p.submitDecision('choice-1', 'yes', submission, async () => new Promise(() => {})); await Promise.resolve(); p.dispose();
  const actual = await Promise.race([pending.then(() => 'accepted', error => error.message), new Promise(resolve => setTimeout(() => resolve('hung'), 20))]); assert.match(actual, /disposed/);
});

test('decision port accepts a local pending identity and binds Core acknowledged operation', async () => {
  const p = controller(decisionPlan()); p.skip(); const input = { ...submission, identity: { ownerPrincipalId: 'alice', sessionEpoch: 1, originalIdempotencyKey: 'choice-key', target: 'branch-1', payloadHash: hash } };
  const result = await p.submitDecision('choice-1', 'yes', input, async wire => { assert.equal(wire.identity.operationId, undefined); return { ...accepted, operationId: 'core-assigned-choice' }; }); assert.equal(result.operationId, 'core-assigned-choice'); assert.equal(p.snapshot.blockedDecisionPointId, undefined);
});
