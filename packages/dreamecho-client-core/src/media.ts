import type { AssetRef, ClientCapabilities, PresentationPlan } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { NetworkPort, SessionBinding, SessionOwner } from './types.ts';

export type MediaReadLease = Readonly<{
  kind: 'ready'; runId: string; planId: string; assetId: string; assetVersion: number;
  contentHash: string; contentType: string; totalBytes: number; maxRangeBytes: number;
  lease: string; expiresAt: string; maxAgeMs: number;
}>;
export interface MediaHandle {
  readonly url: string;
  readonly contentType: string;
  readonly active: boolean;
  readonly expiresAt: number;
  subscribeExpired(callback: () => void): () => void;
  dispose(): void;
}
export type MediaLifecycle = Readonly<{
  now?: () => number; monotonic?: () => number;
  schedule?: (callback: () => void, milliseconds: number) => () => void;
  createObjectURL?: (blob: Blob) => string; revokeObjectURL?: (url: string) => void;
}>;
export const mediaWorkingByteBudget = 64 * 1024 * 1024;
export const mediaMaximumDownloads = 2;
const mediaDownloadPools=new WeakMap<SessionOwner,{active:number}>();
/** All old media and optional portraits share actual in-flight slots; replacing
 * a plan/account cannot hide transfers/decode allocations still completing. */
export function reserveMediaDownload(owner:SessionOwner):()=>void{
 const pool=mediaDownloadPools.get(owner)??{active:0};mediaDownloadPools.set(owner,pool);
 if(pool.active>=mediaMaximumDownloads)throw Error('Media download budget is occupied');pool.active++;let held=true;return()=>{if(held){held=false;pool.active--;}};
}
// Reserve raw bytes, browser Blob copy and hashing copy before allocation.
export const mediaMaximumPlayableAssetBytes = Math.floor(mediaWorkingByteBudget / 3);
const maximumBytes = mediaMaximumPlayableAssetBytes;
// A replaced plan/account cannot temporarily reset the same session owner's
// byte budget while a cancelled transfer/hash still owns its buffer.
const mediaBytePools = new WeakMap<SessionOwner, { reservedBytes: number }>();

/** Reuse the same owner pool for author uploads/previews; account/plan replacement
 * cannot reset allocations still held by an in-flight byte transfer or hash. */
export function reserveMediaWorkingBytes(owner:SessionOwner,bytes:number):()=>void{
 if(!Number.isSafeInteger(bytes)||bytes<1||bytes>mediaWorkingByteBudget)throw Error('Media working memory budget exceeded');
 const pool=mediaBytePools.get(owner)??{reservedBytes:0};mediaBytePools.set(owner,pool);
 if(pool.reservedBytes+bytes>mediaWorkingByteBudget)throw Error('Media working memory budget exceeded');
 pool.reservedBytes+=bytes;let held=true;return()=>{if(held){held=false;pool.reservedBytes-=bytes;}};
}
const maximumLeaseMs = 15_000;
const rangeBytes = 1024 * 1024;
const assetId = /^de_asset_[0-9a-hjkmnp-tv-z]{26}$/;
const digest = /^sha256:[0-9a-f]{64}$/;
const supportedTypes = new Set(['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'audio/mpeg', 'audio/wav', 'audio/ogg', 'audio/flac', 'audio/mp4', 'video/mp4', 'video/webm', 'video/ogg']);
const leaseKeys = ['kind', 'runId', 'planId', 'assetId', 'assetVersion', 'contentHash', 'contentType', 'totalBytes', 'maxRangeBytes', 'lease', 'expiresAt', 'maxAgeMs'];
const stable = (value: unknown): string => JSON.stringify(value, (_key, item: unknown) => item && typeof item === 'object' && !Array.isArray(item) ? Object.fromEntries(Object.entries(item).sort(([a], [b]) => a.localeCompare(b))) : item);
const same = (a: unknown, b: unknown): boolean => stable(a) === stable(b);

export function decodeMediaReadLease(value: unknown, plan: PresentationPlan, ref: AssetRef, maxBytes = maximumBytes): MediaReadLease {
  if (!value || typeof value !== 'object' || Array.isArray(value)) throw Error('Invalid media authorization');
  const v = value as Record<string, unknown>;
  if (Object.keys(v).length !== leaseKeys.length || leaseKeys.some(key => !Object.hasOwn(v, key)) || v.kind !== 'ready' || v.runId !== plan.runId || v.planId !== plan.planId || v.assetId !== ref.assetId || v.assetVersion !== ref.assetVersion || v.contentHash !== ref.contentHash || typeof v.contentType !== 'string' || !supportedTypes.has(v.contentType) || !Number.isSafeInteger(v.totalBytes) || Number(v.totalBytes) < 1 || Number(v.totalBytes) > Math.min(maximumBytes, maxBytes) || !Number.isSafeInteger(v.maxRangeBytes) || Number(v.maxRangeBytes) < 1 || Number(v.maxRangeBytes) > rangeBytes || typeof v.lease !== 'string' || v.lease.length < 64 || v.lease.length > 32768 || !/^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$/.test(v.lease) || typeof v.expiresAt !== 'string' || !Number.isFinite(Date.parse(v.expiresAt)) || !Number.isSafeInteger(v.maxAgeMs) || Number(v.maxAgeMs) <= 0 || Number(v.maxAgeMs) > maximumLeaseMs) throw Error('Invalid media authorization');
  return Object.freeze(structuredClone(v)) as MediaReadLease;
}

async function readBounded(response: Response, limit: number, signal: AbortSignal): Promise<Uint8Array<ArrayBuffer>> {
  const declared = response.headers.get('Content-Length');
  if (declared !== null && (!/^(0|[1-9][0-9]*)$/.test(declared) || Number(declared) > limit)) throw Error('Media response exceeded its byte budget');
  if (!response.body) throw Error('Media response body unavailable');
  const reader = response.body.getReader(); const parts: Uint8Array[] = []; let length = 0;
  try {
    while (true) {
      if (signal.aborted) throw signal.reason;
      const next = await reader.read(); if (next.done) break;
      length += next.value.byteLength; if (length > limit) { next.value.fill(0); throw Error('Media response exceeded its byte budget'); }
      parts.push(next.value);
    }
    const out = new Uint8Array(length); let offset = 0;
    for (const part of parts) { out.set(part, offset); offset += part.byteLength; part.fill(0); }
    return out;
  } catch (error) { for (const part of parts) part.fill(0); throw error; }
  finally { await reader.cancel().catch(() => undefined); reader.releaseLock(); }
}

/** Read-only media transport. No queue, provider task, turn or charge API exists. */
export class AuthorizedMediaClient {
  #session: SessionOwner;
  #binding: SessionBinding;
  #network: NetworkPort;
  #plan: PresentationPlan | null;
  #capabilities: ClientCapabilities;
  #lifecycle: MediaLifecycle;
  #release: (() => void) | undefined;
  #requests = new Set<AbortController>();
  #handles = new Set<MediaHandle>();
  #loads = 0;
  #bytePool: { reservedBytes: number };

  constructor(session: SessionOwner, network: NetworkPort, plan: PresentationPlan, capabilities: ClientCapabilities, lifecycle: MediaLifecycle = {}) {
    const base = new URL(network.baseUrl);
    if (!['http:', 'https:'].includes(base.protocol) || base.username || base.password || !Number.isSafeInteger(capabilities.maxAssetBytes) || capabilities.maxAssetBytes < 1) throw Error('Invalid media transport');
    this.#bytePool = mediaBytePools.get(session) ?? { reservedBytes: 0 }; mediaBytePools.set(session, this.#bytePool);
    this.#session = session; this.#binding = session.capture(); this.#network = { ...network, baseUrl: base.origin }; this.#plan = structuredClone(plan); this.#capabilities = structuredClone(capabilities); this.#lifecycle = lifecycle;
    this.#release = session.trackDisposal(this.#binding, () => this.dispose());
  }
  #now(): number { return (this.#lifecycle.now ?? Date.now)(); }
  #monotonic(): number { return (this.#lifecycle.monotonic ?? (() => performance.now()))(); }
  #schedule(callback: () => void, milliseconds: number): () => void { return this.#lifecycle.schedule?.(callback, milliseconds) ?? (() => { const timer = setTimeout(callback, milliseconds); return () => clearTimeout(timer); })(); }
  #active(): PresentationPlan { this.#session.assertCurrent(this.#binding); if (!this.#plan) throw Error('Media view disposed'); return this.#plan; }
  #ref(ref: AssetRef): void {
    const plan = this.#active();
    if (!assetId.test(ref.assetId) || !Number.isSafeInteger(ref.assetVersion) || ref.assetVersion < 1 || !digest.test(ref.contentHash) || plan.assetManifest.assets.filter(value => same(value, ref)).length !== 1 || !same(ref.audience, plan.audience) || !plan.orderedCues.some(cue => 'asset' in cue && same(cue.asset, ref))) throw Error('Media is absent from the original authorized plan');
  }
  async #request(path: string, options: RequestInit, limit: number): Promise<{ response: Response; bytes: Uint8Array<ArrayBuffer>; started: number }> {
    this.#active(); const started = this.#monotonic(); const controller = new AbortController(); this.#requests.add(controller);
    const cancelTimeout = this.#schedule(() => controller.abort(Error('Media request timed out')), Math.min(this.#network.timeoutMs ?? 12000, 12000));
    const aborted = new Promise<never>((_resolve, reject) => controller.signal.addEventListener('abort', () => reject(controller.signal.reason), { once: true }));
    try {
      const pending = this.#network.fetch(new URL(path, this.#network.baseUrl).href, { ...options, headers: { ...options.headers, Authorization: this.#session.authorization(this.#binding) }, signal: controller.signal, redirect: 'error', credentials: 'omit', cache: 'no-store', referrerPolicy: 'no-referrer' }).then(async response => {
        let bytes: Uint8Array<ArrayBuffer> | undefined;
        try {
          this.#active(); if (!response.ok) throw Error(response.status === 401 || response.status === 403 || response.status === 404 ? 'Media access expired or was revoked' : 'Media unavailable. The committed text remains available.');
          if (!response.headers.get('Cache-Control')?.split(',').some(x => x.trim() === 'no-store')) throw Error('Media response has no bounded cache policy');
          bytes = await readBounded(response, limit, controller.signal); this.#active(); return { response, bytes, started };
        } catch(error) { bytes?.fill(0); void response.body?.cancel().catch(()=>{}); throw error; }
      });
      return await Promise.race([pending, aborted]);
    } finally { cancelTimeout(); this.#requests.delete(controller); }
  }
  async #lease(ref: AssetRef): Promise<{ value: MediaReadLease; until: number; monoUntil: number }> {
    this.#ref(ref); const plan = this.#active();
    const result = await this.#request('/api/dreamecho/v1/media/read-leases', { method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json' }, body: JSON.stringify({ runId: plan.runId, planId: plan.planId, assetId: ref.assetId, assetVersion: ref.assetVersion, clientCapabilities: this.#capabilities }) }, 65536);
    try {
      if (result.response.headers.get('Content-Type')?.split(';')[0] !== 'application/json') throw Error('Invalid media authorization response');
      const value = decodeMediaReadLease(JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(result.bytes)), plan, ref, this.#capabilities.maxAssetBytes);
      const elapsed = this.#monotonic() - result.started;
      const remaining = Math.min(value.maxAgeMs - elapsed, Date.parse(value.expiresAt) - this.#now());
      if (!Number.isFinite(elapsed) || elapsed < 0 || remaining <= 0) throw Error('Media authorization expired during the request');
      return { value, until: this.#now() + remaining, monoUntil: this.#monotonic() + remaining };
    } finally { result.bytes.fill(0); }
  }
  async load(input: AssetRef): Promise<MediaHandle> {
    const ref = structuredClone(input); this.#ref(ref);
    if (this.#loads >= mediaMaximumDownloads || this.#loads + this.#handles.size >= 6) throw Error('Media view download budget is occupied');
    const releaseDownload=reserveMediaDownload(this.#session);
    this.#loads++; return this.#load(ref).finally(() => { this.#loads--;releaseDownload(); });
  }
  async #load(ref: AssetRef): Promise<MediaHandle> {
    let authorization = await this.#lease(ref);
    const totalBytes = authorization.value.totalBytes, reservation = 3 * totalBytes;
    this.#active();
    if (!Number.isSafeInteger(reservation) || reservation > mediaWorkingByteBudget - this.#bytePool.reservedBytes) throw Error('Media view aggregate byte budget is occupied');
    this.#bytePool.reservedBytes += reservation;
    let released = false, transferred = false;
    const releaseBudget = () => { if (!released) { released = true; this.#bytePool.reservedBytes -= reservation; } };
    let buffer: Uint8Array<ArrayBuffer> | undefined;
    try {
      buffer = new Uint8Array(totalBytes);
      for (let start = 0; start < buffer.length;) {
        this.#active();
        if (authorization.monoUntil - this.#monotonic() < 2000) authorization = await this.#lease(ref);
        const end = Math.min(buffer.length - 1, start + authorization.value.maxRangeBytes - 1);
        const result = await this.#request(`/api/dreamecho/v1/media/assets/${encodeURIComponent(ref.assetId)}/versions/${ref.assetVersion}/content`, { method: 'GET', headers: { Accept: authorization.value.contentType, Range: `bytes=${start}-${end}`, 'X-DreamEcho-Media-Lease': authorization.value.lease } }, end - start + 1);
        try {
          const actualType = result.response.headers.get('Content-Type')?.split(';')[0];
          const until = Date.parse(result.response.headers.get('X-DreamEcho-Media-Expires-At') ?? '');
          if (result.response.status !== 206 || result.response.headers.get('Content-Range') !== `bytes ${start}-${end}/${buffer.length}` || result.response.headers.get('ETag') !== `"${ref.contentHash}"` || actualType !== authorization.value.contentType || result.bytes.length !== end - start + 1 || !Number.isFinite(until) || until <= this.#now() || this.#monotonic() >= authorization.monoUntil) throw Error('Media byte range or current authorization changed');
          buffer.set(result.bytes, start); start = end + 1;
          authorization.until = Math.min(authorization.until, until);
          authorization.monoUntil = Math.min(authorization.monoUntil, this.#monotonic() + until - this.#now());
        } finally { result.bytes.fill(0); }
      }
      const actual = new Uint8Array(await crypto.subtle.digest('SHA-256', buffer));
      const contentHash = `sha256:${Array.from(actual, b => b.toString(16).padStart(2, '0')).join('')}`;
      if (contentHash !== ref.contentHash) throw Error('Media content integrity check failed');
      this.#active();
      // Recheck live authorization after the entire byte transfer/hash. Only the
      // same original committed plan can refresh this read lease.
      authorization = await this.#lease(ref);
      const blob = new Blob([buffer.buffer], { type: authorization.value.contentType });
      const create = this.#lifecycle.createObjectURL ?? URL.createObjectURL.bind(URL); const revoke = this.#lifecycle.revokeObjectURL ?? URL.revokeObjectURL.bind(URL);
      const url = create(blob); let active = true; let cancelExpiry: (() => void) | undefined; let cancelRenew: (() => void) | undefined;
      const now = () => this.#now(), monotonic = () => this.#monotonic();
      const listeners = new Set<() => void>();
      const handle: MediaHandle = {
        url, contentType: authorization.value.contentType,
        get active() { if (active && (now() >= authorization.until || monotonic() >= authorization.monoUntil)) handle.dispose(); return active; },
        get expiresAt() { return authorization.until; },
        subscribeExpired: callback => { if (!active) { callback(); return () => undefined; } listeners.add(callback); return () => listeners.delete(callback); },
        dispose: () => { if (!active) return; active = false; cancelExpiry?.(); cancelRenew?.(); revoke(url); releaseBudget(); this.#handles.delete(handle); for (const callback of [...listeners]) { try { callback(); } catch { /* Clear every media element. */ } } listeners.clear(); },
      };
      const arm = (): void => {
        cancelExpiry?.(); cancelRenew?.();
        const remaining = Math.min(authorization.until - this.#now(), authorization.monoUntil - this.#monotonic());
        if (!active || remaining <= 0) { handle.dispose(); return; }
        cancelExpiry = this.#schedule(() => handle.dispose(), remaining);
        cancelRenew = this.#schedule(() => { void this.#lease(ref).then(next => { if (!active) return; if (next.value.contentType !== handle.contentType || next.value.totalBytes !== totalBytes) { handle.dispose(); return; } authorization = next; arm(); }).catch(() => handle.dispose()); }, Math.max(1, remaining - 3000));
      };
      this.#handles.add(handle); transferred = true; arm(); return handle;
    } finally { buffer?.fill(0); if (!transferred) releaseBudget(); }
  }
  dispose(): void {
    if (!this.#plan) return; this.#plan = null;
    for (const request of this.#requests) request.abort(Error('Media view disposed')); this.#requests.clear();
    for (const handle of [...this.#handles]) handle.dispose(); this.#handles.clear(); this.#release?.(); this.#release = undefined;
  }
}
