import type { SnapshotRequired, StreamEvent } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { NetworkPort, RunStreamReducer, SessionBinding, SessionOwner } from './types.ts';

/** Explicit SSE connection with bounded private frame storage and no write/reconnect loop. */
export class SessionRunStream {
  #session: SessionOwner;
  #binding: SessionBinding;
  #port: NetworkPort;
  #reducer: RunStreamReducer;
  #buffer = new Uint8Array(0);
  #disposed = false;
  #connecting = false;
  #controller: AbortController | undefined;
  #reader: ReadableStreamDefaultReader<Uint8Array> | undefined;
  #leaseExpiresAt = 0;
  #leaseTimer: ReturnType<typeof setTimeout> | undefined;
  #release: () => void;

  constructor(session: SessionOwner, port: NetworkPort, reducer: RunStreamReducer) {
    const base = new URL(port.baseUrl);
    if (!['https:', 'http:'].includes(base.protocol) || base.username || base.password) throw new Error('Invalid Core origin');
    this.#session = session; this.#binding = session.capture(); this.#port = { ...port, baseUrl: base.origin }; this.#reducer = reducer;
    this.#release = session.trackDisposal(this.#binding, () => this.dispose());
  }
  get bufferedBytes(): number { return this.#buffer.byteLength; }
  get readLeaseActive(): boolean {
    if (this.#connecting && Date.now() >= this.#leaseExpiresAt) this.#expireLease();
    return this.#connecting && !this.#disposed && !this.#controller?.signal.aborted;
  }
  #expireLease(): void {
    if (!this.#connecting || this.#controller?.signal.aborted) return;
    this.#controller?.abort(new Error('Stream read lease expired'));
    if (!this.#disposed) this.#reducer.requestSnapshot();
  }

  async connect(cursor?: string, onAdmitted?: () => void): Promise<void> {
    if (this.#disposed) throw new Error('Stream disposed');
    this.#session.assertCurrent(this.#binding);
    if (this.#connecting) throw new Error('Stream already connected');
    if (cursor && /[\r\n\0]/.test(cursor)) throw new Error('Invalid stream cursor');
    this.#connecting = true; const controller = new AbortController(); this.#controller = controller;
    this.#leaseExpiresAt = Date.now() + 30_000;
    this.#leaseTimer = setTimeout(() => { if (this.#controller === controller) this.#expireLease(); }, 30_000);
    this.#leaseTimer.unref?.();
    const aborted = new Promise<never>((_resolve, reject) => { controller.signal.addEventListener('abort', () => reject(controller.signal.reason), { once: true }); });
    let timer: ReturnType<typeof setTimeout> | undefined;
    try {
      const state = this.#reducer.snapshot;
      if (state.snapshotRequired) throw new Error('Authorized snapshot required before reconnect');
      const headers: Record<string, string> = { Authorization: this.#session.authorization(this.#binding), Accept: 'text/event-stream' };
      const originalCursor = cursor ?? state.nextCursor; if (originalCursor) headers['Last-Event-ID'] = originalCursor;
      timer = setTimeout(() => controller.abort(new Error('Stream connection timed out')), this.#port.timeoutMs ?? 30_000);
      const response = await Promise.race([this.#port.fetch(`${this.#port.baseUrl}/api/dreamecho/v1/runs/${encodeURIComponent(state.runId)}/events`, { method: 'GET', headers, signal: controller.signal, redirect: 'error', credentials: 'omit' }).then(response => {
        if (controller.signal.aborted) { void response.body?.cancel().catch(() => {}); throw controller.signal.reason; }
        return response;
      }), aborted]);
      clearTimeout(timer); this.#session.assertCurrent(this.#binding);
      if (!this.readLeaseActive) { void response.body?.cancel().catch(() => {}); throw controller.signal.reason; }
      if (response.status === 409) {
        const value: unknown = await Promise.race([response.json(), aborted]);
        const control=snapshotControl(value,state.runId);if(!control)throw new Error('Invalid stream snapshot control');
        this.#reducer.apply(control); return;
      }
      if (!response.ok || !response.headers.get('content-type')?.startsWith('text/event-stream') || !response.body) throw new Error('Invalid event stream response');
      this.#reader = response.body.getReader();
      onAdmitted?.();
      for (;;) {
        const chunk = await Promise.race([this.#reader.read(), aborted]); this.#session.assertCurrent(this.#binding);
        if (!this.readLeaseActive) throw controller.signal.reason;
        if (chunk.done) { if (this.#buffer.length) throw new Error('Truncated event stream'); break; }
        const combined = new Uint8Array(this.#buffer.length + chunk.value.length); combined.set(this.#buffer); combined.set(chunk.value, this.#buffer.length); this.#buffer.fill(0); this.#buffer = combined;
        this.#drain();
        if (this.#reducer.snapshot.snapshotRequired) break;
      }
    } catch (error) {
      if (!this.#disposed) { this.#reducer.requestSnapshot(); throw error; }
    } finally {
      clearTimeout(timer); clearTimeout(this.#leaseTimer); this.#leaseTimer = undefined;
      const reader = this.#reader; this.#reader = undefined; this.#controller = undefined; this.#connecting = false; this.#leaseExpiresAt = 0;
      this.#buffer.fill(0); this.#buffer = new Uint8Array(0);
      if (reader) { void reader.cancel().catch(() => {}); reader.releaseLock(); }
    }
  }

  dispose(): void {
    if (this.#disposed) return;
    this.#disposed = true; this.#controller?.abort(new Error('Session stream disposed')); void this.#reader?.cancel().catch(() => {});
    clearTimeout(this.#leaseTimer); this.#leaseTimer = undefined;
    this.#buffer.fill(0); this.#buffer = new Uint8Array(0); this.#reducer.dispose(); this.#release();
  }

  #drain(): void {
    for (;;) {
      const end = frameEnd(this.#buffer);
      if (end < 0) { if (this.#buffer.length > 65_536) throw new Error('Stream frame exceeds byte limit'); return; }
      if (end > 65_536) throw new Error('Stream frame exceeds byte limit');
      const text = new TextDecoder('utf-8', { fatal: true }).decode(this.#buffer.subarray(0, end)); const remaining = this.#buffer.slice(end); this.#buffer.fill(0); this.#buffer = remaining;
      const data: string[] = []; let cursor: string | undefined;
      for (const line of text.split(/\r\n|\r|\n/)) {
        if (line.startsWith('data:')) data.push(line.slice(5).replace(/^ /, ''));
        if (line.startsWith('id:')) cursor = line.slice(3).replace(/^ /, '');
      }
      if (!data.length) continue;
      const value: unknown = JSON.parse(data.join('\n'));
      if(value&&typeof value==='object'&&'kind'in value&&value.kind==='snapshot_required'){
        const control=snapshotControl(value,this.#reducer.snapshot.runId);if(!control)throw new Error('Invalid stream snapshot control');
        this.#buffer.fill(0);this.#buffer=new Uint8Array(0);this.#reducer.apply(control);return;
      }
      if (!cursor || /[\r\n\0]/.test(cursor)) throw new Error('Event stream requires opaque cursor');
      if (!value || typeof value !== 'object' || !('eventType' in value) || !['generation.progress', 'turn.committed', 'run.failed', 'run.cancelled', 'media.ready'].includes(String(value.eventType))) throw new Error('Invalid stream event');
      const state = this.#reducer.snapshot;
      this.#reducer.apply({ kind: 'events', runId: state.runId, events: [value as StreamEvent], nextCursor: cursor, snapshotRequired: false });
      if (this.#reducer.snapshot.snapshotRequired) return;
    }
  }
}

function snapshotControl(value:unknown,runId:string):SnapshotRequired|null{
  if(!value||typeof value!=='object'||Array.isArray(value))return null;
  const control=value as Record<string,unknown>;
  if(Object.keys(control).sort().join(',')!=='kind,reason,runId,snapshotPath,snapshotRequired'||control.kind!=='snapshot_required'||control.runId!==runId||control.snapshotRequired!==true||control.snapshotPath!==`/api/dreamecho/v1/runs/${runId}`||!['retention_window_exceeded','governance_epoch_changed','cursor_expired','cursor_scope_changed'].includes(String(control.reason)))return null;
  return control as SnapshotRequired;
}

function frameEnd(bytes: Uint8Array): number {
  for (let i = 0; i < bytes.length - 1; i++) {
    if ((bytes[i] === 10 && bytes[i + 1] === 10) || (bytes[i] === 13 && bytes[i + 1] === 13)) return i + 2;
    if (bytes[i] === 13 && bytes[i + 1] === 10 && bytes[i + 2] === 13 && bytes[i + 3] === 10) return i + 4;
  }
  return -1;
}
