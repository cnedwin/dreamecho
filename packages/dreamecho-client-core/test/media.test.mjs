import test from 'node:test';
import assert from 'node:assert/strict';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { SessionManager } from '../src/index.ts';
import { AuthorizedMediaClient } from '../src/media.ts';
import { mediaWebCapabilities } from '../../dreamecho-ui/src/media-capabilities.ts';

const fixture = JSON.parse(await readFile(new URL('../../../contracts/examples/accepted/PresentationPlan.json', import.meta.url), 'utf8'));
const bytes = new TextEncoder().encode('authorized media transport unit fixture');
const contentHash = `sha256:${createHash('sha256').update(bytes).digest('hex')}`;
function setup(options = {}) {
  let now = Date.parse('2026-11-02T00:00:00.000Z'), mono = 0, revoked = 0, created = 0;
  const plan = structuredClone(fixture), ref = { assetId: 'de_asset_00000000000000000000000001', assetVersion: 1, objectVersionId: `media_${'a'.repeat(64)}`, contentHash, governanceRevision: plan.governanceRevision, licenseVersion: `sha256:${'b'.repeat(64)}`, audience: plan.audience, sourceManifest: plan.sourceManifest };
  plan.assetManifest.assets = [ref]; plan.orderedCues.push({ cueId: 'de_cue_00000000000000000000000001', sequence: 1, startOffsetMs: 0, durationMs: 0, type: 'sound', asset: ref, channel: 'music', volumePercent: 50, loop: false });
  const session = new SessionManager(); session.switchSession({ principalId: 'de_principal_00000000000000000000000001', sessionEpoch: 1, accessToken: 'private-test-token' });
  const calls = [], timers = new Map(); let timerId = 0;
  const network = { baseUrl: 'https://core.invalid', fetch: async (url, request) => {
    calls.push([url, request]);
    assert.equal(request.credentials, 'omit'); assert.equal(request.redirect, 'error'); assert.equal(request.cache, 'no-store');
    assert.equal(request.headers.Authorization, 'Bearer private-test-token');
    if (url.endsWith('/read-leases')) {
      if (options.slowLease) mono += 15000;
      return new Response(JSON.stringify({ kind: 'ready', runId: plan.runId, planId: plan.planId, assetId: ref.assetId, assetVersion: 1, contentHash, contentType: 'audio/mpeg', totalBytes: options.totalBytes ?? bytes.length, maxRangeBytes: 1048576, lease: `${'a'.repeat(100)}.${'b'.repeat(43)}`, expiresAt: new Date(now + 15000).toISOString(), maxAgeMs: 15000 }), { headers: { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' } });
    }
    if (options.waitRange) await options.waitRange;
    return new Response(options.corrupt ? new Uint8Array(bytes.length) : bytes, { status: 206, headers: { 'Content-Type': 'audio/mpeg', 'Content-Length': String(bytes.length), 'Content-Range': `bytes 0-${bytes.length - 1}/${bytes.length}`, ETag: `"${contentHash}"`, 'X-DreamEcho-Media-Expires-At': new Date(now + 15000).toISOString(), 'Cache-Control': 'no-store' } });
  } };
  const client = new AuthorizedMediaClient(session, network, plan, mediaWebCapabilities(true), { now: () => now, monotonic: () => mono, schedule: (callback, delay) => { const id = ++timerId; timers.set(id, { callback, delay }); return () => timers.delete(id); }, createObjectURL: () => { created++; return 'blob:controlled-fixture'; }, revokeObjectURL: () => { revoked++; } });
  return { client, session, ref, calls, timers, advance: milliseconds => { now += milliseconds; mono += milliseconds; }, get revoked() { return revoked; }, get created() { return created; } };
}
test('actual range bytes are integrity checked; media reads never invoke a turn or charge API', async () => {
  const s = setup(); const handle = await s.client.load(s.ref);
  assert.equal(handle.url, 'blob:controlled-fixture'); assert.equal(handle.active, true); assert.equal(s.created, 1);
  assert.equal(s.calls.length, 3); assert.ok(s.calls.every(([url]) => new URL(url).pathname.startsWith('/api/dreamecho/v1/media/')));
  assert.equal(s.calls[1][1].headers.Range, `bytes=0-${bytes.length - 1}`);
  s.session.switchSession(null); assert.equal(handle.active, false); assert.equal(s.revoked, 1); assert.equal(s.timers.size, 0);
});
test('a corrupted immutable object never becomes a playable blob', async () => { const s = setup({ corrupt: true }); await assert.rejects(s.client.load(s.ref), /integrity/); assert.equal(s.created, 0); s.client.dispose(); });
test('lease age includes the whole network request', async () => { const s = setup({ slowLease: true }); await assert.rejects(s.client.load(s.ref), /expired during/); assert.equal(s.calls.length, 1); s.client.dispose(); });
test('session switch aborts a delayed range and discards its later body', async () => {
  let resume; const waiting = new Promise(resolve => { resume = resolve; }); const s = setup({ waitRange: waiting });
  const pending = s.client.load(s.ref); while (s.calls.length < 2) await new Promise(resolve => setImmediate(resolve));
  s.session.switchSession(null); await assert.rejects(pending); resume(); await new Promise(resolve => setImmediate(resolve)); assert.equal(s.created, 0);
});
test('an expired lease synchronously retires an existing decoded handle', async () => { const s = setup(); const handle = await s.client.load(s.ref); let cleared = 0; handle.subscribeExpired(() => cleared++); s.advance(15000); assert.equal(handle.active, false); assert.equal(cleared, 1); assert.equal(s.revoked, 1); s.client.dispose(); });


test('a third concurrent download rejects as a promise without crashing its caller',{timeout:3000},async()=>{
 let resume;const waiting=new Promise(resolve=>{resume=resolve;});const s=setup({waitRange:waiting});
 const first=s.client.load(s.ref),second=s.client.load(s.ref);let third;assert.doesNotThrow(()=>{third=s.client.load(s.ref);});await assert.rejects(third,/download budget/);
 s.session.switchSession(null);await Promise.all([assert.rejects(first),assert.rejects(second)]);resume();await new Promise(resolve=>setImmediate(resolve));assert.equal(s.created,0);
});

test('aggregate raw/hash/blob reservations reject before a second large allocation and release on failure',{timeout:3000},async()=>{
 let resume;const waiting=new Promise(resolve=>{resume=resolve;});const s=setup({waitRange:waiting,totalBytes:12*1024*1024});
 const first=s.client.load(s.ref);while(s.calls.length<2)await new Promise(resolve=>setImmediate(resolve));
 await assert.rejects(s.client.load(s.ref),/aggregate byte budget/);resume();await assert.rejects(first,/range or current/);
 // The intentionally short transport body cannot play, but the reservation was
 // released: a fresh original read reaches range validation again.
 await assert.rejects(s.client.load(s.ref),/range or current/);assert.equal(s.created,0);s.client.dispose();
});
