import './media.test.mjs';
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import * as core from '../src/index.ts';

const identity = (id = 'op-1', key = 'key-1', owner = 'alice', epoch = 1) => ({ operationId: id, operationType: 'turn.create', idempotencyKey: key, ownerPrincipalId: owner, sessionEpoch: epoch, targetId: 'branch-1', payloadHash: 'a'.repeat(64) });
const session = () => { const s = new core.SessionManager(); s.switchSession({ principalId: 'alice', sessionEpoch: 1, accessToken: 'alice-token' }); return s; };
const accepted = { turnId: 'turn-1', runId: 'run-1', status: 'accepted', acceptedWorldRevision: 1, operationId: 'op-1', reservedCredits: '0', eventsPath: '/api/dreamecho/v1/runs/run-1/events' };
const receipt = { receiptId: 'receipt-1', commitKey: 'commit-1', turnId: 'turn-1', runId: 'run-1', inputFingerprint: 'a'.repeat(64), proposalDigest: 'b'.repeat(64), commitAttemptId: 'attempt-1', authorityGeneration: 1, worldRevisionAfter: 2, userSettlementId: 'settle-1', capturedUnits: '1', releasedUnits: '0', heldUnits: '0', resultRefs: ['delivery-1'], eventRefs: ['event-2'], sourceManifestHash: 'c'.repeat(64), committedAt: '2026-10-31T00:00:00Z' };
const committed = { kind: 'committed', receipt, deliveryId: 'delivery-1', presentationPlanId: 'plan-1', bodyAvailability: 'available' };
const abortReceipt = { abortDecisionId: 'abort-1', turnId: 'turn-1', runId: 'run-1', commitKey: 'commit-1', inputFingerprint: 'a'.repeat(64), reason: 'cancelled', releaseOperationId: 'release-1', closedFence: 2, controlVersion: 2, branchReleased: true, capturedUnits: '0', releasedUnits: '1', heldUnits: '0', abortedAt: '2026-10-31T00:00:00Z' };
function event(sequence, attempt = 1, type = 'generation.progress') { return { eventId: `event-${sequence}`, schemaVersion: '1', runId: 'run-1', turnId: 'turn-1', attempt, sequence, occurredAt: '2026-10-31T00:00:00Z', commitStatus: type === 'turn.committed' ? 'committed' : type === 'run.cancelled' ? 'known_rolled_back' : 'not_started', eventType: type, payload: type === 'turn.committed' ? committed : type === 'run.cancelled' ? abortReceipt : { phase: 'generating', completedSteps: 1, totalSteps: 3 } }; }
const batch = (...events) => ({ kind: 'events', runId: 'run-1', events, nextCursor: 'cursor-1', snapshotRequired: false });
function deferred() { let resolve; const promise = new Promise(r => { resolve = r; }); return { promise, resolve }; }

test('an SSE read lease ends after thirty absolute seconds despite heartbeats and a larger connection timeout',async t=>{
  t.mock.timers.enable({apis:['setTimeout']});const s=session();const r=new core.RunEventReducer('run-1','turn-1');let writer,cancelled=false,calls=0,signal;
  const stream=new core.SessionRunStream(s,{baseUrl:'https://core.example',timeoutMs:120_000,fetch:async(_url,init)=>{calls++;signal=init.signal;return new Response(new ReadableStream({start(c){writer=c;},cancel(){cancelled=true;}}),{headers:{'Content-Type':'text/event-stream'}});}},r);
  const ended=stream.connect().then(()=>null,error=>error);await new Promise(resolve=>setImmediate(resolve));
  for(let i=0;i<5;i++){t.mock.timers.tick(5_000);writer.enqueue(new TextEncoder().encode(': heartbeat\n\n'));await new Promise(resolve=>setImmediate(resolve));assert.equal(signal.aborted,false);}
  writer.enqueue(new TextEncoder().encode('data: {"unfinished":"private'));await new Promise(resolve=>setImmediate(resolve));assert.ok(stream.bufferedBytes>0);
  t.mock.timers.tick(4_999);assert.equal(signal.aborted,false);t.mock.timers.tick(1);await new Promise(resolve=>setImmediate(resolve));
  assert.equal(signal.aborted,true);assert.equal(cancelled,true);assert.equal(stream.bufferedBytes,0);assert.equal(r.snapshot.snapshotRequired,true);assert.match((await ended).message,/lease|expired/i);assert.equal(calls,1);stream.dispose();
});

test('slow SSE admission consumes the same absolute read budget and cannot admit after its deadline',async t=>{
  t.mock.timers.enable({apis:['setTimeout']});const gate=deferred();const r=new core.RunEventReducer('run-1','turn-1');let admitted=0,cancelled=false;const stream=new core.SessionRunStream(session(),{baseUrl:'https://core.example',timeoutMs:120_000,fetch:()=>gate.promise},r);
  const ended=stream.connect(undefined,()=>admitted++).then(()=>null,error=>error);t.mock.timers.tick(30_000);
  gate.resolve(new Response(new ReadableStream({cancel(){cancelled=true;}}),{headers:{'Content-Type':'text/event-stream'}}));await new Promise(resolve=>setImmediate(resolve));
  assert.equal(admitted,0);assert.equal(cancelled,true);assert.equal(r.snapshot.snapshotRequired,true);assert.match((await ended).message,/lease|expired/i);stream.dispose();
});

test('a shorter SSE connection timeout remains effective and disposal cancels the old lease callback',async t=>{
  t.mock.timers.enable({apis:['setTimeout']});const r=new core.RunEventReducer('run-1','turn-1');let signal;const stream=new core.SessionRunStream(session(),{baseUrl:'https://core.example',timeoutMs:500,fetch:async(_url,init)=>{signal=init.signal;return await new Promise(()=>{});}},r);
  const ended=stream.connect().then(()=>null,error=>error);t.mock.timers.tick(500);assert.match((await ended).message,/connection.*timed out/i);assert.equal(signal.aborted,true);stream.dispose();t.mock.timers.tick(30_000);assert.equal(stream.bufferedBytes,0);
});

test('a read lease expiry clears private bytes and finishes even when underlying stream cancellation never resolves',async t=>{
  t.mock.timers.enable({apis:['setTimeout']});const r=new core.RunEventReducer('run-1','turn-1');const stream=new core.SessionRunStream(session(),{baseUrl:'https://core.example',fetch:async()=>new Response(new ReadableStream({start(c){c.enqueue(new TextEncoder().encode('data: {"private":'));},cancel(){return new Promise(()=>{});}}),{headers:{'Content-Type':'text/event-stream'}})},r);
  let finished=false;const ended=stream.connect().then(()=>{finished=true;},()=>{finished=true;});await new Promise(resolve=>setImmediate(resolve));assert.ok(stream.bufferedBytes);t.mock.timers.tick(30_000);await new Promise(resolve=>setImmediate(resolve));assert.equal(finished,true);assert.equal(stream.bufferedBytes,0);assert.equal(stream.readLeaseActive,false);assert.equal(r.snapshot.snapshotRequired,true);await ended;stream.dispose();
});

test('account switch aborts network and audio, disposes stream buffers, and invalidates captured session', () => {
  const s = session(); const binding = s.capture(); const network = new AbortController(); let audioStopped = false; let streamClosed = false; const bytes = new Uint8Array([42, 43]);
  s.trackAbort(binding, network); s.trackDisposal(binding, () => { audioStopped = true; }); s.trackDisposal(binding, () => { streamClosed = true; }); s.trackBuffer(binding, bytes);
  s.switchSession({ principalId: 'bob', sessionEpoch: 2, accessToken: 'bob-token' });
  assert.equal(network.signal.aborted, true); assert.equal(audioStopped, true); assert.equal(streamClosed, true); assert.deepEqual([...bytes], [0, 0]); assert.throws(() => s.assertCurrent(binding), /session/i);
});

test('queue freezes original identity and body; accepted send cannot be replayed', async () => {
  const s = session(); let wire; const q = new core.OperationQueue(s, { baseUrl: 'https://core.example', fetch: async (url, init) => { wire = { url, body: init.body, auth: init.headers.Authorization }; return Response.json(accepted); } });
  const id = identity(); const body = { intent: { text: 'hello' } }; q.enqueue({ identity: id, path: '/api/dreamecho/v1/turns', body }); id.idempotencyKey = 'changed'; body.intent.text = 'changed';
  const result = await q.send('op-1'); assert.equal(result.state, 'accepted'); assert.equal(wire.body, '{"intent":{"text":"hello"}}'); assert.equal(wire.auth, 'Bearer alice-token'); assert.equal(result.identity.idempotencyKey, 'key-1');
  await assert.rejects(q.send('op-1'), /read.only|already|state/i);
});

test('unknown outcome survives malformed JSON, missing recovery receipt and timeout without another write', async () => {
  let writes = 0; let reads = 0; const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async (_url, init) => { if (!_url.endsWith('/operation-recovery-queries')) { writes++; return new Response('{bad', { status: 200 }); } reads++; return new Response('missing', { status: 404 }); } });
  q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: { text: 'hello' } }); assert.equal((await q.send('op-1')).state, 'unknown');
  assert.equal((await q.recover('op-1')).state, 'unknown'); await assert.rejects(q.send('op-1'), /read.only|state/i); assert.equal(writes, 1); assert.equal(reads, 1);
});

test('non-turn unknown operations cannot contact the turn-only generic recovery route', async () => {
  for (const operationType of ['world.create', 'run.cancel', 'package.create', 'quote.create']) {
    let writes=0;let reads=0;
    const q=new core.OperationQueue(session(),{baseUrl:'https://core.example',fetch:async url=>{
      if(url.endsWith('/operation-recovery-queries')){reads++;return Response.json({kind:'not_located',resultIsNoncommitProof:false});}
      writes++;throw new Error('original response unknown');
    }});
    q.enqueue({identity:{...identity(),operationType},path:'/api/dreamecho/v1/content-packages',body:{definition:{title:'Original draft'}}});
    await q.send('op-1');const original=q.get('op-1');
    assert.equal(original.state,'unknown');
    assert.deepEqual(await q.recover('op-1'),original);
    assert.equal(q.get('op-1').state,'unknown');
    assert.equal(writes,1);assert.equal(reads,0,`${operationType} requires its own canonical readonly recovery contract`);
  }
});

test('a timed out transport ignoring abort cannot reaccept its late response', async () => {
  const gate = deferred(); const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', timeoutMs: 5, fetch: () => gate.promise });
  q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); assert.equal((await q.send('op-1')).state, 'unknown'); gate.resolve(Response.json(accepted)); await new Promise(r => setImmediate(r)); assert.equal(q.get('op-1').state, 'unknown');
});

test('switching during send discards late acceptance and prevents old identity writes with new token', async () => {
  const s = session(); const gate = deferred(); const q = new core.OperationQueue(s, { baseUrl: 'https://core.example', fetch: () => gate.promise }); q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: { secret: 'alice story' } });
  const pending = q.send('op-1'); s.switchSession({ principalId: 'bob', sessionEpoch: 2, accessToken: 'bob-token' }); gate.resolve(Response.json(accepted)); await pending;
  assert.equal(q.get('op-1').state, 'disposed'); await assert.rejects(q.send('op-1'), /session|disposed/i); await assert.rejects(q.recover('op-1'), /session|disposed/i);
});

test('recovery preserves original query and rejects another identity even with a valid receipt', async () => {
  let recoveryUrl; const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async (url, init) => { if (!url.endsWith('/operation-recovery-queries')) throw new Error('disconnect'); recoveryUrl = JSON.parse(init.body); return Response.json({ kind: 'located', operation: identity('other'), runId: 'run-1', status: 'committed', receipt: committed }); } }); q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
  assert.equal((await q.recover('op-1')).state, 'unknown'); assert.equal(recoveryUrl.originalIdempotencyKey, 'key-1'); assert.equal(recoveryUrl.payloadHash, 'a'.repeat(64));
});

test('valid original recovery seals committed state and missing receipt cannot overwrite it', async () => {
  let response = { kind: 'located', operation: identity(), runId: 'run-1', status: 'committed', receipt: committed };
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async (url, init) => { if (!url.endsWith('/operation-recovery-queries')) throw new Error('disconnect'); return Response.json(response); } }); q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1'); assert.equal((await q.recover('op-1')).state, 'committed'); response = { kind: 'not_located', resultIsNoncommitProof: false }; assert.equal((await q.recover('op-1')).state, 'committed');
});

test('cancellation losing the commit race retains committed receipt and never claims release', async () => {
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async url => Response.json(url.endsWith('/cancel') ? { status: 'already_committed', receipt } : accepted) }); q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
  const outcome = await q.cancel('op-1', { identity: { ...identity('cancel-1', 'cancel-key'), operationType: 'run.cancel', targetId: 'run-1' }, path: '/api/dreamecho/v1/runs/run-1/cancel', body: { reason: 'user_requested' } }); assert.equal(outcome.state, 'committed'); assert.equal(outcome.cancellation.receipt.receiptId, 'receipt-1'); assert.equal(q.get('op-1').state, 'committed');
});

test('queue rejects reused keys, account epoch rebinding, and foreign request paths', () => {
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch }); q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} });
  assert.throws(() => q.enqueue({ identity: identity('op-2'), path: '/api/dreamecho/v1/turns', body: { changed: true } }), /idempotency/i);
  assert.throws(() => q.enqueue({ identity: identity('op-3', 'key-3', 'alice', 2), path: '/api/dreamecho/v1/turns', body: {} }), /session/i);
  assert.throws(() => q.enqueue({ identity: identity('op-4', 'key-4'), path: 'https://evil.example/turns', body: {} }), /path|origin/i);
});

test('run sequence remains monotonic across attempts and identical duplicate is ignored', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(0, 1))); r.apply(batch(event(0, 1), event(1, 2))); assert.equal(r.snapshot.lastSequence, 1); assert.equal(r.snapshot.attempt, 2); assert.equal(r.snapshot.snapshotRequired, false);
});

test('canonical zero-based Run and committed-event fixtures establish sequence zero', () => {
  const run = JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/Run.json', import.meta.url), 'utf8'));
  const committedEvent = JSON.parse(readFileSync(new URL('../../../contracts/examples/accepted/TurnCommittedEvent.json', import.meta.url), 'utf8'));
  const r = new core.RunEventReducer(run.runId, run.turnId);
  assert.equal(r.snapshot.lastSequence, -1);
  assert.equal(r.installSnapshot(run).lastSequence, -1);
  const result = r.apply({ kind: 'events', runId: run.runId, events: [committedEvent], nextCursor: 'opaque-zero-cursor', snapshotRequired: false });
  assert.equal(result.lastSequence, 0); assert.equal(result.result.kind, 'committed'); assert.equal(result.snapshotRequired, false);
});

test('sequence one before a baseline requires a snapshot instead of silently losing sequence zero', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(1)));
  assert.equal(r.snapshot.snapshotRequired, true); assert.equal(r.snapshot.lastSequence, -1); assert.equal(r.snapshot.progress, undefined);
});

test('event gaps and conflicting duplicates require a snapshot without partial batch mutation', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(0))); r.apply(batch(event(1), event(3))); assert.equal(r.snapshot.lastSequence, 0); assert.equal(r.snapshot.snapshotRequired, true);
  const other = new core.RunEventReducer('run-1', 'turn-1'); other.apply(batch(event(0))); assert.throws(() => other.apply(batch({ ...event(0), payload: { phase: 'context', completedSteps: 0, totalSteps: 3 } })), /conflict/i); assert.equal(other.snapshot.snapshotRequired, true);
});

test('old attempt or aborted event cannot overwrite committed turn', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(0, 2), event(1, 2, 'turn.committed'))); r.apply(batch(event(2, 1))); assert.equal(r.snapshot.result.kind, 'committed'); assert.equal(r.snapshot.snapshotRequired, true); assert.equal(r.snapshot.lastSequence, 1);
  assert.throws(() => r.apply(batch(event(2, 2, 'run.cancelled'))), /terminal|conflict/i); assert.equal(r.snapshot.result.receipt.receiptId, 'receipt-1');
});

test('foreign run events and explicit snapshot requirement cannot expose content', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); assert.throws(() => r.apply(batch({ ...event(0), runId: 'run-2' })), /scope|run/i); r.apply({ kind: 'snapshot_required', runId: 'run-1', snapshotRequired: true, reason: 'governance_epoch_changed', snapshotPath: '/api/dreamecho/v1/runs/run-1' }); assert.equal(r.snapshot.snapshotRequired, true);
});

test('governance snapshot replacement clears buffered progress and only moves forward', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(0))); const run = { runId: 'run-1', turnId: 'turn-1', commitKey: 'commit-1', status: 'committed', businessOutcome: 'committed', commitStatus: 'committed', deliveryStatus: 'ready', planRevision: 1, attempt: 2, operation: identity(), worldRevision: 2, createdAt: '2026-10-31T00:00:00Z', updatedAt: '2026-10-31T00:00:00Z', recovery: { mode: 'terminal', deletionEpoch: 1, nextSequence: 2, snapshotRequired: false }, result: committed };
  r.installSnapshot(run); assert.equal(r.snapshot.lastSequence, 1); assert.equal(r.snapshot.result.kind, 'committed'); assert.equal(r.snapshot.progress, undefined); assert.throws(() => r.installSnapshot({ ...run, attempt: 1, recovery: { ...run.recovery, nextSequence: 0 } }), /stale/i);
});

test('unknown outcome blocks a new turn identity for the same branch', async () => {
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async () => { throw new Error('lost'); } }); q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
  assert.throws(() => q.enqueue({ identity: identity('fresh-op', 'fresh-key'), path: '/api/dreamecho/v1/turns', body: {} }), /original|unresolved|recovery/i);
});

test('disposed reducer never admits old session content again', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(0))); r.dispose(); assert.equal(r.snapshot.progress, undefined); assert.throws(() => r.apply(batch(event(1))), /disposed/i);
});

test('real streamed chunks preserve event ordering and opaque cursor across attempts', async () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); const encoder = new TextEncoder(); const data = `: heartbeat\r\n\r\nid: opaque-cursor-1\r\ndata: ${JSON.stringify(event(0))}\r\n\r\nid: opaque-cursor-2\ndata: ${JSON.stringify(event(1, 2))}\n\n`; const bytes = encoder.encode(data);
  const stream = new ReadableStream({ start(controller) { controller.enqueue(bytes.slice(0, 13)); controller.enqueue(bytes.slice(13, 100)); controller.enqueue(bytes.slice(100)); controller.close(); } });
  const reader = new core.SessionRunStream(session(), { baseUrl: 'https://core.example', fetch: async () => new Response(stream, { headers: { 'Content-Type': 'text/event-stream' } }) }, r);
  await reader.connect(); assert.equal(r.snapshot.lastSequence, 1); assert.equal(r.snapshot.attempt, 2); assert.equal(r.snapshot.nextCursor, 'opaque-cursor-2');
});

test('account switch cancels actual SSE reader and discards unfinished private bytes', async () => {
  const s = session(); const r = new core.RunEventReducer('run-1', 'turn-1'); let enqueue; let cancelled = false; const started = deferred();
  const stream = new ReadableStream({ start(controller) { enqueue = value => controller.enqueue(value); }, cancel() { cancelled = true; } });
  const reader = new core.SessionRunStream(s, { baseUrl: 'https://core.example', fetch: async () => { started.resolve(); return new Response(stream, { headers: { 'Content-Type': 'text/event-stream' } }); } }, r);
  const pending = reader.connect(); await started.promise; enqueue(new TextEncoder().encode('id: private-cursor\ndata: {"private":"alice')); await new Promise(resolve => setImmediate(resolve)); assert.ok(reader.bufferedBytes > 0);
  s.switchSession({ principalId: 'bob', sessionEpoch: 2, accessToken: 'bob-token' }); await pending; assert.equal(cancelled, true); assert.equal(reader.bufferedBytes, 0); assert.equal(r.snapshot.progress, undefined); await assert.rejects(reader.connect(), /disposed|session/i);
});

test('invalid SSE JSON requires authorized snapshot without a turn write', async () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); const reader = new core.SessionRunStream(session(), { baseUrl: 'https://core.example', fetch: async () => new Response('id: opaque-cursor\ndata: {bad}\n\n', { headers: { 'Content-Type': 'text/event-stream' } }) }, r);
  await assert.rejects(reader.connect(), /JSON|event|stream/i); assert.equal(r.snapshot.snapshotRequired, true); assert.equal(r.snapshot.lastSequence, -1);
});

test('SSE snapshot control immediately invalidates committed playback authority without changing its receipt',async()=>{
  const r=new core.RunEventReducer('run-1','turn-1');r.apply(batch(event(0),event(1,1,'turn.committed')));
  let cancelled=false;
  const control={kind:'snapshot_required',runId:'run-1',snapshotRequired:true,reason:'governance_epoch_changed',snapshotPath:'/api/dreamecho/v1/runs/run-1'};
  const stream=new ReadableStream({start(controller){controller.enqueue(new TextEncoder().encode(`data: ${JSON.stringify(control)}\n\n`));},cancel(){cancelled=true;}});
  const reader=new core.SessionRunStream(session(),{baseUrl:'https://core.example',fetch:async()=>new Response(stream,{headers:{'Content-Type':'text/event-stream'}})},r);
  await reader.connect();assert.equal(r.snapshot.snapshotRequired,true);assert.deepEqual(r.snapshot.result.receipt,receipt);assert.equal(reader.bufferedBytes,0);assert.equal(cancelled,true);
});

test('SSE controls cannot target another run or carry additional private fields',async()=>{
  for(const control of [{kind:'snapshot_required',runId:'run-2',snapshotRequired:true,reason:'cursor_scope_changed',snapshotPath:'/api/dreamecho/v1/runs/run-2'},{kind:'snapshot_required',runId:'run-1',snapshotRequired:true,reason:'cursor_scope_changed',snapshotPath:'/api/dreamecho/v1/runs/run-1',private:'secret'}]){
    const r=new core.RunEventReducer('run-1','turn-1');const reader=new core.SessionRunStream(session(),{baseUrl:'https://core.example',fetch:async()=>new Response(`data: ${JSON.stringify(control)}\n\n`,{headers:{'Content-Type':'text/event-stream'}})},r);
    await assert.rejects(reader.connect(),/control|snapshot|stream/i);assert.equal(r.snapshot.snapshotRequired,true);
  }
});

test('commit proof from cancellation remains inspectable for complete delivery result', async () => {
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async url => Response.json(url.endsWith('/cancel') ? { status: 'already_committed', receipt } : url.endsWith('/operation-recovery-queries') ? { kind: 'located', operation: identity(), runId: 'run-1', status: 'committed', receipt: committed } : accepted) });
  q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1'); await q.cancel('op-1', { identity: { ...identity('cancel-1', 'cancel-key'), operationType: 'run.cancel', targetId: 'run-1' }, path: '/api/dreamecho/v1/runs/run-1/cancel', body: { reason: 'user_requested' } });
  assert.equal((await q.recover('op-1')).result.presentationPlanId, 'plan-1');
});

const pendingIdentity = { ownerPrincipalId: 'alice', sessionEpoch: 1, originalIdempotencyKey: 'original-key', target: 'branch-1', payloadHash: 'a'.repeat(64), clientMessageId: 'message-1' };
test('preacceptance queue identity obtains server operation ID only from acknowledgment', async () => {
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async () => Response.json({ ...accepted, operationId: 'core-assigned-op' }) });
  const pending = q.enqueue({ identity: pendingIdentity, localOperationId: 'local-reference', path: '/api/dreamecho/v1/turns', body: { clientMessageId: 'message-1' } }); assert.equal(pending.identity, undefined); assert.equal(pending.localOperationId, 'local-reference');
  const acknowledged = await q.send('local-reference'); assert.equal(acknowledged.identity.operationId, 'core-assigned-op'); assert.equal(acknowledged.identity.idempotencyKey, 'original-key'); assert.equal(acknowledged.pendingIdentity.originalIdempotencyKey, 'original-key');
});

test('preack disconnect recovers original key and binds only a matching located server identity', async () => {
  let returnedIdentity = { ...identity('core-assigned-op', 'other-key') }; let query;
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async (url, init) => { if (!url.endsWith('/operation-recovery-queries')) throw new Error('lost ACK'); query = JSON.parse(init.body); return Response.json({ kind: 'located', operation: returnedIdentity, runId: 'run-1', status: 'committed', receipt: committed }); } });
  q.enqueue({ identity: pendingIdentity, localOperationId: 'local-reference', path: '/api/dreamecho/v1/turns', body: {} }); await q.send('local-reference'); assert.equal((await q.recover('local-reference')).identity, undefined); assert.equal(query.originalIdempotencyKey, 'original-key');
  returnedIdentity = { ...returnedIdentity, idempotencyKey: 'original-key' }; const recovered = await q.recover('local-reference'); assert.equal(recovered.state, 'committed'); assert.equal(recovered.identity.operationId, 'core-assigned-op');
});

test('late ACK after unknown outcome cannot bind an operation ID before original inspection', async () => {
  const gate = deferred(); const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', timeoutMs: 5, fetch: () => gate.promise }); q.enqueue({ identity: pendingIdentity, localOperationId: 'local-reference', path: '/api/dreamecho/v1/turns', body: {} }); assert.equal((await q.send('local-reference')).state, 'unknown'); gate.resolve(Response.json({ ...accepted, operationId: 'late-server-op' })); await new Promise(resolve => setImmediate(resolve)); assert.equal(q.get('local-reference').identity, undefined);
});

test('an older pending recovery cannot reopen a terminal operation or relock its branch', async () => {
  for (const terminal of [committed, { kind: 'aborted', receipt: abortReceipt }]) {
    for (const status of ['accepted', 'running', 'reconciling']) {
      const gate = deferred(); let reads = 0;
      const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async url => {
        if (!url.endsWith('/operation-recovery-queries')) return Response.json(accepted);
        if (++reads === 1) return gate.promise;
        return Response.json({ kind: 'located', operation: identity(), runId: 'run-1', status: terminal.kind, receipt: terminal });
      } });
      q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
      const older = q.recover('op-1'); assert.equal((await q.recover('op-1')).state, terminal.kind);
      gate.resolve(Response.json({ kind: 'located', operation: identity(), runId: 'run-1', status, receipt: { kind: 'pending' } }));
      const final = await older; assert.equal(final.state, terminal.kind); assert.deepEqual(final.result, terminal);
      assert.equal(q.enqueue({ identity: identity('op-2', 'key-2'), path: '/api/dreamecho/v1/turns', body: {} }).state, 'queued');
      assert.equal((await q.cancel('op-1', { identity: { ...identity('cancel-1', 'cancel-key'), operationType: 'run.cancel', targetId: 'run-1' }, path: '/api/dreamecho/v1/runs/run-1/cancel', body: {} })).state, terminal.kind);
    }
  }
});

test('an older conflicting terminal recovery cannot replace a bound terminal receipt', async () => {
  for (const terminal of [committed, { kind: 'aborted', receipt: abortReceipt }]) {
    const conflicts = terminal.kind === 'committed'
      ? [{ ...committed, receipt: { ...receipt, receiptId: 'conflicting-receipt' } }, { kind: 'aborted', receipt: abortReceipt }]
      : [{ kind: 'aborted', receipt: { ...abortReceipt, abortDecisionId: 'conflicting-abort' } }, committed];
    for (const conflict of conflicts) {
      const gate = deferred(); let reads = 0;
      const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async url => {
        if (!url.endsWith('/operation-recovery-queries')) return Response.json(accepted);
        if (++reads === 1) return gate.promise;
        return Response.json({ kind: 'located', operation: identity(), runId: 'run-1', status: terminal.kind, receipt: terminal });
      } });
      q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
      const older = q.recover('op-1'); await q.recover('op-1');
      gate.resolve(Response.json({ kind: 'located', operation: identity(), runId: 'run-1', status: conflict.kind, receipt: conflict }));
      const final = await older; assert.equal(final.state, terminal.kind); assert.deepEqual(final.result, terminal);
    }
  }
});

test('cancellation commit proof rejects a conflicting full recovery result', async () => {
  let recovered = { ...committed, receipt: { ...receipt, receiptId: 'conflicting-receipt' } };
  const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async url => Response.json(url.endsWith('/cancel') ? { status: 'already_committed', receipt } : url.endsWith('/operation-recovery-queries') ? { kind: 'located', operation: identity(), runId: 'run-1', status: 'committed', receipt: recovered } : accepted) });
  q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
  await q.cancel('op-1', { identity: { ...identity('cancel-1', 'cancel-key'), operationType: 'run.cancel', targetId: 'run-1' }, path: '/api/dreamecho/v1/runs/run-1/cancel', body: { reason: 'user_requested' } });
  const conflict = await q.recover('op-1'); assert.equal(conflict.state, 'committed'); assert.equal(conflict.result, undefined); assert.equal(conflict.cancellation.receipt.receiptId, 'receipt-1');
  recovered = committed; assert.deepEqual((await q.recover('op-1')).result, committed);
});

test('an older cancellation cannot reopen or contradict a recovered terminal operation', async () => {
  for (const terminal of [committed, { kind: 'aborted', receipt: abortReceipt }]) {
    const staleOutcomes = [{ status: 'reconciling', runId: 'run-1', commitKey: 'commit-1' }, terminal.kind === 'committed' ? { status: 'cancelled', receipt: abortReceipt } : { status: 'already_committed', receipt }];
    for (const stale of staleOutcomes) {
      const gate = deferred();
      const q = new core.OperationQueue(session(), { baseUrl: 'https://core.example', fetch: async url => url.endsWith('/cancel') ? gate.promise : Response.json(url.endsWith('/operation-recovery-queries') ? { kind: 'located', operation: identity(), runId: 'run-1', status: terminal.kind, receipt: terminal } : accepted) });
      q.enqueue({ identity: identity(), path: '/api/dreamecho/v1/turns', body: {} }); await q.send('op-1');
      const older = q.cancel('op-1', { identity: { ...identity('cancel-1', 'cancel-key'), operationType: 'run.cancel', targetId: 'run-1' }, path: '/api/dreamecho/v1/runs/run-1/cancel', body: { reason: 'user_requested' } });
      await q.recover('op-1'); gate.resolve(Response.json(stale));
      const final = await older; assert.equal(final.state, terminal.kind); assert.deepEqual(final.result, terminal); assert.equal(final.cancellation, undefined);
      assert.equal(q.enqueue({ identity: identity('op-2', 'key-2'), path: '/api/dreamecho/v1/turns', body: {} }).state, 'queued');
    }
  }
});

test('governance snapshots can hide a committed body while preserving its immutable proof', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1'); r.apply(batch(event(0), event(1, 1, 'turn.committed')));
  const run = { runId: 'run-1', turnId: 'turn-1', commitKey: 'commit-1', status: 'committed', businessOutcome: 'committed', commitStatus: 'committed', deliveryStatus: 'ready', planRevision: 1, attempt: 1, operation: identity(), worldRevision: 2, createdAt: '2026-10-31T00:00:00Z', updatedAt: '2026-10-31T00:00:00Z', recovery: { mode: 'terminal', deletionEpoch: 1, nextSequence: 2, snapshotRequired: false }, result: { ...committed, bodyAvailability: 'revoked' } };
  r.apply({ kind: 'snapshot_required', runId: 'run-1', snapshotRequired: true, reason: 'governance_epoch_changed', snapshotPath: '/api/dreamecho/v1/runs/run-1' });
  const revoked = r.installSnapshot(run); assert.equal(revoked.result.bodyAvailability, 'revoked'); assert.deepEqual(revoked.result.receipt, receipt); assert.equal(revoked.snapshotRequired, false); assert.equal(revoked.progress, undefined);
  const erased = r.installSnapshot({ ...run, recovery: { ...run.recovery, deletionEpoch: 2 }, result: { ...committed, bodyAvailability: 'erased' } });
  assert.equal(erased.result.bodyAvailability, 'erased'); assert.deepEqual(erased.result.receipt, receipt); assert.equal(erased.snapshotRequired, false);
});

test('a governed snapshot cannot restore hidden bodies or replace committed identities', () => {
  const r = new core.RunEventReducer('run-1', 'turn-1');
  const run = { runId: 'run-1', turnId: 'turn-1', commitKey: 'commit-1', status: 'committed', businessOutcome: 'committed', commitStatus: 'committed', deliveryStatus: 'ready', planRevision: 1, attempt: 1, operation: identity(), worldRevision: 2, createdAt: '2026-10-31T00:00:00Z', updatedAt: '2026-10-31T00:00:00Z', recovery: { mode: 'terminal', deletionEpoch: 1, nextSequence: 2, snapshotRequired: false }, result: { ...committed, bodyAvailability: 'revoked' } };
  r.installSnapshot(run);
  for (const deletionEpoch of [0, 1, 2]) {
    assert.throws(() => r.installSnapshot({ ...run, recovery: { ...run.recovery, deletionEpoch }, result: committed }), /stale|conflict/i);
    assert.equal(r.snapshot.result.bodyAvailability, 'revoked');
  }
  for (const result of [{ ...run.result, receipt: { ...receipt, capturedUnits: '2' } }, { ...run.result, deliveryId: 'other-delivery' }, { ...run.result, presentationPlanId: 'other-plan' }]) {
    assert.throws(() => r.installSnapshot({ ...run, recovery: { ...run.recovery, deletionEpoch: 2 }, result }), /conflict/i);
    assert.deepEqual(r.snapshot.result, run.result);
  }
  r.installSnapshot({ ...run, recovery: { ...run.recovery, deletionEpoch: 2 }, result: { ...committed, bodyAvailability: 'erased' } });
  assert.throws(() => r.installSnapshot({ ...run, recovery: { ...run.recovery, deletionEpoch: 3 } }), /conflict/i);
  assert.equal(r.snapshot.result.bodyAvailability, 'erased');
});


