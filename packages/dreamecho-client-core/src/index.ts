import type { AbortDecisionReceipt, CancellationResult, CommitReceipt, OperationIdentity, OperationRecoveryQuery, OperationRecoveryResult, Run, RunResult, StreamEvent, StreamReadResult, TurnAcceptedResponse } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { LocalPendingIdentity, NetworkPort, RunClientSnapshot, SessionBinding, SessionCredentials } from './types.ts';
export type { LocalPendingIdentity, NetworkPort, RunClientSnapshot, SessionBinding, SessionCredentials, SessionOwner, RunStreamReducer } from './types.ts';

/** Owns account-scoped resources. Switch before rendering a new account. */
export class SessionManager {
  #credentials: SessionCredentials | null = null;
  #binding: SessionBinding | null = null;
  #disposals = new Set<() => void>();
  switchSession(credentials: SessionCredentials | null): void {
    if (credentials && (!credentials.principalId || !credentials.accessToken || !counter(credentials.sessionEpoch))) throw new Error('Invalid session credentials');
    this.#credentials = null; this.#binding = null;
    const disposals = [...this.#disposals]; this.#disposals.clear();
    // A broken platform handle must not retain another account's resources.
    for (const dispose of disposals) { try { dispose(); } catch { /* Dispose all handles. */ } }
    if (credentials) {
      this.#credentials = Object.freeze({ ...credentials });
      this.#binding = Object.freeze({ principalId: credentials.principalId, sessionEpoch: credentials.sessionEpoch });
    }
  }
  capture(): SessionBinding { if (!this.#binding) throw new Error('No active session'); return this.#binding; }
  assertCurrent(binding: SessionBinding): void { if (binding !== this.#binding || !this.#credentials) throw new Error('Session changed or disposed'); }
  authorization(binding: SessionBinding): string { this.assertCurrent(binding); return `Bearer ${this.#credentials!.accessToken}`; }
  trackDisposal(binding: SessionBinding, dispose: () => void): () => void { this.assertCurrent(binding); this.#disposals.add(dispose); return () => { this.#disposals.delete(dispose); }; }
  trackAbort(binding: SessionBinding, controller: AbortController): () => void { return this.trackDisposal(binding, () => controller.abort(new Error('Session changed'))); }
  trackBuffer(binding: SessionBinding, buffer: Uint8Array): () => void { return this.trackDisposal(binding, () => buffer.fill(0)); }
}

export type OperationState = 'queued' | 'sending' | 'unknown' | 'accepted' | 'committed' | 'aborted' | 'disposed';
export type QueuedOperation = Readonly<{ localOperationId: string; pendingIdentity: LocalPendingIdentity; identity?: OperationIdentity; state: OperationState; runId?: string; turnId?: string; result?: RunResult; cancellation?: CancellationResult }>;
export type OperationInput = Readonly<{ identity: OperationIdentity | LocalPendingIdentity; localOperationId?: string; path: string; body: unknown }>;
type OriginalBinding = Omit<OperationIdentity, 'operationId'>;
type Entry = { localOperationId: string; pendingIdentity: LocalPendingIdentity; original: OriginalBinding; identity?: OperationIdentity; binding: SessionBinding; path: string; body: string; state: OperationState; runId?: string; turnId?: string; result?: RunResult; cancellation?: CancellationResult };

/** At most one original write. Uncertainty admits original-identity inspection only. */
export class OperationQueue {
  #session: SessionManager;
  #port: NetworkPort;
  #entries = new Map<string, Entry>();
  #keys = new Set<string>();
  #localSequence = 0;
  constructor(session: SessionManager, port: NetworkPort) {
    const base = new URL(port.baseUrl);
    if (!['http:', 'https:'].includes(base.protocol) || base.username || base.password) throw new Error('Invalid Core base URL');
    if (port.timeoutMs !== undefined && (!Number.isFinite(port.timeoutMs) || port.timeoutMs <= 0)) throw new Error('Invalid timeout');
    this.#session = session; this.#port = { ...port, baseUrl: base.origin };
  }
  enqueue(input: OperationInput): QueuedOperation {
    const binding = this.#session.capture();
    if (binding.principalId !== input.identity.ownerPrincipalId || binding.sessionEpoch !== input.identity.sessionEpoch) throw new Error('Operation session binding mismatch');
    const acknowledged = 'operationId' in input.identity;
    if (acknowledged ? !validIdentity(input.identity) : !validPendingIdentity(input.identity)) throw new Error('Invalid operation identity');
    const original: OriginalBinding = acknowledged ? originalFields(input.identity) : { operationType: input.identity.operationType ?? 'turn.create', idempotencyKey: input.identity.originalIdempotencyKey, ownerPrincipalId: input.identity.ownerPrincipalId, sessionEpoch: input.identity.sessionEpoch, targetId: input.identity.target, payloadHash: input.identity.payloadHash };
    const localOperationId = input.localOperationId ?? (acknowledged ? input.identity.operationId : `local:${++this.#localSequence}`);
    const pendingIdentity: LocalPendingIdentity = { ownerPrincipalId: original.ownerPrincipalId, sessionEpoch: original.sessionEpoch, originalIdempotencyKey: original.idempotencyKey, target: original.targetId, payloadHash: original.payloadHash, operationType: original.operationType, ...(!acknowledged && input.identity.clientMessageId ? { clientMessageId: input.identity.clientMessageId } : {}) };
    this.#path(input.path);
    const key = `${binding.principalId}\u0000${original.operationType}\u0000${original.idempotencyKey}`;
    if (!localOperationId || this.#entries.has(localOperationId) || this.#keys.has(key)) throw new Error('Operation or idempotency key already bound');
    if (original.operationType === 'turn.create' && [...this.#entries.values()].some(entry => entry.binding === binding && entry.original.operationType === 'turn.create' && entry.original.targetId === original.targetId && !['committed', 'aborted', 'disposed'].includes(entry.state))) throw new Error('Unresolved original turn requires recovery before a new turn');
    const body = JSON.stringify(input.body); if (body === undefined) throw new Error('Operation requires a JSON body');
    const entry: Entry = { localOperationId, pendingIdentity: frozen(pendingIdentity), original: frozen(original), ...(acknowledged ? { identity: frozen(input.identity) } : {}), binding, path: input.path, body, state: 'queued' };
    this.#session.trackDisposal(binding, () => { entry.body = ''; entry.state = 'disposed'; delete entry.result; delete entry.cancellation; delete entry.runId; delete entry.turnId; });
    this.#entries.set(localOperationId, entry); this.#keys.add(key); return this.#view(entry);
  }
  get(operationId: string): QueuedOperation { return this.#view(this.#entry(operationId)); }
  async send(operationId: string): Promise<QueuedOperation> {
    const entry = this.#entry(operationId); this.#session.assertCurrent(entry.binding);
    if (entry.state !== 'queued') throw new Error('Operation state permits read-only recovery; write already attempted');
    entry.state = 'sending';
    try {
      const value = await this.#request(entry, entry.path, entry.body, true); this.#session.assertCurrent(entry.binding);
      if (entry.original.operationType === 'run.cancel') {
        const result = decodeCancellation(value); if (!result) throw new Error('Invalid cancellation response'); this.#applyCancellation(entry, result);
      } else {
        const response = decodeAccepted(value); if (!response) throw new Error('Invalid turn acceptance');
        this.#path(response.eventsPath); this.#bindIdentity(entry, { ...entry.original, operationId: response.operationId });
        entry.state = 'accepted'; entry.runId = response.runId; entry.turnId = response.turnId;
      }
    } catch { if (this.#entry(operationId).state !== 'disposed') entry.state = 'unknown'; }
    return this.#view(entry);
  }
  async recover(operationId: string, path = '/api/dreamecho/v1/operation-recovery-queries'): Promise<QueuedOperation> {
    const entry = this.#entry(operationId); this.#session.assertCurrent(entry.binding);
    // The generic endpoint proves turn receipts only. Other original operations
    // remain unresolved until their own canonical inspection adapter is used.
    if (entry.original.operationType !== 'turn.create') return this.#view(entry);
    if ((entry.state === 'committed' && entry.result) || entry.state === 'aborted') return this.#view(entry);
    if (entry.state === 'queued' || entry.state === 'sending') throw new Error('Recovery requires a completed original write attempt');
    const query: OperationRecoveryQuery = { kind: 'idempotency_key', originalIdempotencyKey: entry.original.idempotencyKey, operationType: entry.original.operationType, targetId: entry.original.targetId, payloadHash: entry.original.payloadHash };
    try {
      // The canonical POST performs inspection only; it carries no new write identity.
      const value = await this.#request(entry, path, JSON.stringify(query), false); this.#session.assertCurrent(entry.binding);
      const result = decodeRecovery(value); if (!result || result.kind === 'not_located') return this.#view(entry);
      if (!same(originalFields(result.operation), entry.original) || (entry.identity && !same(result.operation, entry.identity))) throw new Error('Recovered identity mismatch');
      if (entry.runId && result.runId !== entry.runId) throw new Error('Recovered run mismatch');
      const currentState = this.#entry(operationId).state;
      if (currentState === 'committed' || currentState === 'aborted') {
        // An inspection started before terminal proof can arrive after it.
        if (result.receipt.kind === 'pending') return this.#view(entry);
        const provenReceipt = entry.result && entry.result.kind !== 'pending' ? entry.result.receipt : entry.cancellation && entry.cancellation.status !== 'reconciling' ? entry.cancellation.receipt : undefined;
        if (result.receipt.kind !== currentState || (provenReceipt && !same(provenReceipt, result.receipt.receipt))) throw new Error('Conflicting original terminal proof');
        if (entry.result) return this.#view(entry);
      }
      if (result.receipt.kind !== 'pending') {
        const receipt = result.receipt.receipt;
        if ((result.runId && receipt.runId !== result.runId) || (entry.runId && receipt.runId !== entry.runId) || (entry.turnId && receipt.turnId !== entry.turnId) || (entry.original.operationType === 'turn.create' && receipt.inputFingerprint !== entry.original.payloadHash)) throw new Error('Recovered receipt binding mismatch');
        this.#bindIdentity(entry, result.operation);
        entry.runId = receipt.runId; entry.turnId = receipt.turnId; entry.result = frozen(result.receipt); entry.state = result.receipt.kind;
      } else { this.#bindIdentity(entry, result.operation); entry.state = result.status === 'reconciling' ? 'unknown' : 'accepted'; if (result.runId) entry.runId = result.runId; }
    } catch { /* Absence and errors prove no noncommit. */ }
    return this.#view(entry);
  }
  async cancel(originalOperationId: string, input: OperationInput): Promise<QueuedOperation> {
    const original = this.#entry(originalOperationId); this.#session.assertCurrent(original.binding);
    if (original.state === 'unknown') throw new Error('Unknown outcome permits read-only recovery only');
    if (original.state === 'committed' || original.state === 'aborted') return this.#view(original);
    const cancellationTarget = 'operationId' in input.identity ? input.identity.targetId : input.identity.target;
    if (original.state !== 'accepted' || !original.runId || input.identity.operationType !== 'run.cancel' || cancellationTarget !== original.runId) throw new Error('Cancellation requires an accepted original run');
    const queued = this.enqueue(input); const outcome = await this.send(queued.localOperationId); this.#session.assertCurrent(original.binding);
    const currentState = this.#entry(originalOperationId).state;
    if (currentState === 'committed' || currentState === 'aborted') return this.#view(original);
    const cancellation = outcome.cancellation;
    if (cancellation && cancellation.status !== 'reconciling') {
      if (cancellation.receipt.runId === original.runId && cancellation.receipt.turnId === original.turnId && cancellation.receipt.inputFingerprint === original.original.payloadHash) {
        original.cancellation = cancellation; original.state = cancellation.status === 'already_committed' ? 'committed' : 'aborted';
        if (cancellation.status === 'cancelled') original.result = { kind: 'aborted', receipt: cancellation.receipt };
      } else original.state = 'unknown';
    } else if (outcome.state === 'unknown') original.state = 'unknown';
    return this.#view(original);
  }
  #applyCancellation(entry: Entry, outcome: CancellationResult): void {
    if (outcome.status === 'reconciling') { if (outcome.runId !== entry.original.targetId) throw new Error('Cancellation run mismatch'); entry.state = 'unknown'; entry.runId = outcome.runId; entry.cancellation = frozen(outcome); return; }
    if (outcome.receipt.runId !== entry.original.targetId) throw new Error('Cancellation run mismatch');
    entry.runId = outcome.receipt.runId; entry.turnId = outcome.receipt.turnId; entry.cancellation = frozen(outcome);
    if (outcome.status === 'cancelled') { entry.state = 'aborted'; entry.result = { kind: 'aborted', receipt: frozen(outcome.receipt) }; }
    else entry.state = 'committed'; // Receipt proves commitment, not availability of a delivery body.
  }
  #entry(id: string): Entry { const entry = this.#entries.get(id); if (!entry) throw new Error('Unknown operation'); return entry; }
  #bindIdentity(entry: Entry, identity: OperationIdentity): void {
    if (!validIdentity(identity) || !same(originalFields(identity), entry.original) || (entry.identity && !same(entry.identity, identity)) || [...this.#entries.values()].some(other => other !== entry && other.identity?.operationId === identity.operationId)) throw new Error('Server operation identity conflict');
    entry.identity = frozen(identity);
  }
  #view(entry: Entry): QueuedOperation { return frozen({ localOperationId: entry.localOperationId, pendingIdentity: entry.pendingIdentity, ...(entry.identity ? { identity: entry.identity } : {}), state: entry.state, ...(entry.runId ? { runId: entry.runId } : {}), ...(entry.turnId ? { turnId: entry.turnId } : {}), ...(entry.result ? { result: entry.result } : {}), ...(entry.cancellation ? { cancellation: entry.cancellation } : {}) }); }
  #path(path: string): string {
    if (!path.startsWith('/') || path.startsWith('//') || path.includes('\\') || new URL(path, this.#port.baseUrl).origin !== this.#port.baseUrl) throw new Error('Core request path must have the configured origin');
    return new URL(path, this.#port.baseUrl).href;
  }
  async #request(entry: Entry, path: string, body: string, write: boolean): Promise<unknown> {
    const url = this.#path(path); const authorization = this.#session.authorization(entry.binding); const controller = new AbortController();
    const release = this.#session.trackAbort(entry.binding, controller);
    const aborted = new Promise<never>((_resolve, reject) => { controller.signal.addEventListener('abort', () => reject(controller.signal.reason), { once: true }); });
    const timer = setTimeout(() => controller.abort(new Error('Core request timed out')), this.#port.timeoutMs ?? 30_000);
    const headers: Record<string, string> = { Authorization: authorization, 'Content-Type': 'application/json', Accept: 'application/json' };
    if (write) headers['Idempotency-Key'] = entry.original.idempotencyKey;
    try {
      const response = await Promise.race([this.#port.fetch(url, { method: 'POST', headers, body, signal: controller.signal, redirect: 'error', credentials: 'omit' }).then(async response => { if (!response.ok) throw new Error(`Core response ${response.status}`); return await response.json() as unknown; }), aborted]);
      this.#session.assertCurrent(entry.binding); return response;
    } finally { clearTimeout(timer); release(); }
  }
}

/** Ordered once per run, never once per attempt. Batches apply atomically. */
export class RunEventReducer {
  #state: RunClientSnapshot;
  #seen = new Map<number, StreamEvent>();
  #deletionEpoch = 0;
  #disposed = false;
  constructor(runId: string, turnId: string) { if (!runId || !turnId) throw new Error('Run scope required'); this.#state = { runId, turnId, lastSequence: -1, attempt: 0, snapshotRequired: false, result: { kind: 'pending' } }; }
  get snapshot(): RunClientSnapshot { return frozen(this.#state); }
  apply(read: StreamReadResult): RunClientSnapshot {
    if (this.#disposed) throw new Error('Run reducer disposed');
    if (read.runId !== this.#state.runId) throw new Error('Stream run scope mismatch');
    if (read.kind === 'snapshot_required') { this.#requireSnapshot(); return this.snapshot; }
    const next = { ...this.#state }; const seen = new Map(this.#seen);
    for (const event of read.events) {
      if (event.runId !== next.runId || event.turnId !== next.turnId || event.schemaVersion !== '1' || !counter(event.sequence) || !counter(event.attempt)) throw new Error('Invalid event run scope or version');
      const previous = seen.get(event.sequence);
      if (previous) { if (!same(previous, event)) { this.#requireSnapshot(); throw new Error('Conflicting duplicate event'); } continue; }
      if (next.result.kind !== 'pending' && (event.eventType === 'run.cancelled' || event.eventType === 'run.failed' || event.eventType === 'turn.committed')) {
        const proposed = event.eventType === 'turn.committed' ? event.payload : { kind: 'aborted', receipt: event.payload };
        if (!same(next.result, proposed)) { this.#requireSnapshot(); throw new Error('Conflicting terminal event'); }
      }
      if (event.sequence !== next.lastSequence + 1 || event.attempt < next.attempt || this.#state.snapshotRequired) { this.#requireSnapshot(); return this.snapshot; }
      if (event.eventType === 'turn.committed') {
        if (!validResult(event.payload) || event.payload.receipt.runId !== event.runId || event.payload.receipt.turnId !== event.turnId) throw new Error('Invalid committed receipt');
        next.result = frozen(event.payload); delete next.progress;
      } else if (event.eventType === 'run.cancelled' || event.eventType === 'run.failed') {
        if (!validAbortReceipt(event.payload) || event.payload.runId !== event.runId || event.payload.turnId !== event.turnId) throw new Error('Invalid abort receipt');
        next.result = { kind: 'aborted', receipt: frozen(event.payload) }; delete next.progress;
      } else if (event.eventType === 'generation.progress' && next.result.kind === 'pending') next.progress = frozen(event.payload);
      seen.set(event.sequence, frozen(event)); next.lastSequence = event.sequence; next.attempt = event.attempt;
    }
    next.nextCursor = read.nextCursor; this.#state = next; this.#seen = seen; return this.snapshot;
  }
  installSnapshot(run: Run): RunClientSnapshot {
    if (this.#disposed) throw new Error('Run reducer disposed');
    if (run.runId !== this.#state.runId || run.turnId !== this.#state.turnId) throw new Error('Snapshot run scope mismatch');
    if (!counter(run.recovery.nextSequence) || run.recovery.nextSequence - 1 < this.#state.lastSequence || run.attempt < this.#state.attempt || run.recovery.deletionEpoch < this.#deletionEpoch) throw new Error('Stale snapshot');
    if (!validResult(run.result)) throw new Error('Invalid snapshot result');
    const previous = this.#state.result;
    if (previous.kind !== 'pending' && !same(previous, run.result)) {
      const visibility = ['available', 'revoked', 'erased'];
      // Governance can hide a committed body without changing its business proof.
      if (previous.kind !== 'committed' || run.result.kind !== 'committed' || !same(previous.receipt, run.result.receipt) || previous.deliveryId !== run.result.deliveryId || previous.presentationPlanId !== run.result.presentationPlanId || visibility.indexOf(run.result.bodyAvailability) < visibility.indexOf(previous.bodyAvailability)) throw new Error('Conflicting terminal snapshot');
    }
    if (run.result.kind !== 'pending' && (run.result.receipt.runId !== run.runId || run.result.receipt.turnId !== run.turnId)) throw new Error('Snapshot receipt scope mismatch');
    this.#state = { runId: run.runId, turnId: run.turnId, lastSequence: run.recovery.nextSequence - 1, attempt: run.attempt, snapshotRequired: run.recovery.snapshotRequired, result: frozen(run.result), ...(run.recovery.cursor ? { nextCursor: run.recovery.cursor } : {}) };
    this.#deletionEpoch = run.recovery.deletionEpoch; this.#seen.clear(); return this.snapshot;
  }
  requestSnapshot(): void { if (this.#disposed) throw new Error('Run reducer disposed'); this.#requireSnapshot(); }
  dispose(): void { this.#disposed = true; this.#seen.clear(); this.#state = { runId: this.#state.runId, turnId: this.#state.turnId, lastSequence: this.#state.lastSequence, attempt: this.#state.attempt, snapshotRequired: true, result: { kind: 'pending' } }; }
  #requireSnapshot(): void { this.#state = { ...this.#state, snapshotRequired: true }; }
}

function record(value: unknown): value is Record<string, unknown> { return typeof value === 'object' && value !== null && !Array.isArray(value); }
function counter(value: unknown): value is number { return typeof value === 'number' && Number.isSafeInteger(value) && value >= 0; }
function strings(value: Record<string, unknown>, keys: string[]): boolean { return keys.every(key => typeof value[key] === 'string' && value[key].length > 0); }
function validIdentity(value: unknown): value is OperationIdentity { return record(value) && strings(value, ['operationId', 'operationType', 'idempotencyKey', 'ownerPrincipalId', 'targetId', 'payloadHash']) && counter(value.sessionEpoch); }
function validPendingIdentity(value: unknown): value is LocalPendingIdentity { return record(value) && strings(value, ['originalIdempotencyKey', 'ownerPrincipalId', 'target', 'payloadHash']) && counter(value.sessionEpoch); }
function originalFields(identity: OperationIdentity): OriginalBinding { return { operationType: identity.operationType, idempotencyKey: identity.idempotencyKey, ownerPrincipalId: identity.ownerPrincipalId, sessionEpoch: identity.sessionEpoch, targetId: identity.targetId, payloadHash: identity.payloadHash }; }
function validCommitReceipt(value: unknown): value is CommitReceipt { return record(value) && strings(value, ['receiptId', 'commitKey', 'turnId', 'runId', 'inputFingerprint', 'proposalDigest', 'commitAttemptId', 'userSettlementId', 'sourceManifestHash', 'committedAt']) && counter(value.authorityGeneration) && counter(value.worldRevisionAfter) && units(value.capturedUnits) && units(value.releasedUnits) && value.heldUnits === '0' && stringArray(value.resultRefs) && stringArray(value.eventRefs); }
function validAbortReceipt(value: unknown): value is AbortDecisionReceipt { return record(value) && strings(value, ['abortDecisionId', 'turnId', 'runId', 'commitKey', 'inputFingerprint', 'reason', 'releaseOperationId', 'abortedAt']) && counter(value.closedFence) && counter(value.controlVersion) && value.branchReleased === true && value.capturedUnits === '0' && units(value.releasedUnits) && value.heldUnits === '0'; }
function validResult(value: unknown): value is RunResult { return record(value) && (value.kind === 'pending' || (value.kind === 'committed' && validCommitReceipt(value.receipt) && strings(value, ['deliveryId', 'presentationPlanId']) && ['available', 'revoked', 'erased'].includes(String(value.bodyAvailability))) || (value.kind === 'aborted' && validAbortReceipt(value.receipt))); }
function decodeAccepted(value: unknown): TurnAcceptedResponse | null { return record(value) && value.status === 'accepted' && strings(value, ['turnId', 'runId', 'operationId', 'eventsPath']) && counter(value.acceptedWorldRevision) && units(value.reservedCredits) ? value as TurnAcceptedResponse : null; }
function decodeRecovery(value: unknown): OperationRecoveryResult | null {
  if (!record(value)) return null;
  if (value.kind === 'not_located' && value.resultIsNoncommitProof === false) return value as OperationRecoveryResult;
  if (value.kind !== 'located' || !validIdentity(value.operation) || !validResult(value.receipt)) return null;
  const status = value.receipt.kind === 'pending' ? ['accepted', 'running', 'reconciling'].includes(String(value.status)) : value.status === value.receipt.kind;
  return status ? value as OperationRecoveryResult : null;
}
function decodeCancellation(value: unknown): CancellationResult | null {
  if (!record(value)) return null;
  if (value.status === 'reconciling' && strings(value, ['runId', 'commitKey'])) return value as CancellationResult;
  if (value.status === 'already_committed' && validCommitReceipt(value.receipt)) return value as CancellationResult;
  if (value.status === 'cancelled' && validAbortReceipt(value.receipt)) return value as CancellationResult;
  return null;
}
function units(value: unknown): boolean { return typeof value === 'string' && /^(0|[1-9][0-9]*)$/.test(value); }
function stringArray(value: unknown): boolean { return Array.isArray(value) && value.every(item => typeof item === 'string' && item.length > 0); }
function same(left: unknown, right: unknown): boolean {
  if (Object.is(left, right)) return true;
  if (Array.isArray(left) && Array.isArray(right)) return left.length === right.length && left.every((value, index) => same(value, right[index]));
  if (!record(left) || !record(right)) return false;
  const keys = Object.keys(left).sort(); const other = Object.keys(right).sort(); return keys.length === other.length && keys.every((key, index) => key === other[index] && same(left[key], right[key]));
}
function frozen<T>(value: T): T { const copy = structuredClone(value); const freeze = (item: unknown): void => { if (item && typeof item === 'object') { Object.values(item).forEach(freeze); Object.freeze(item); } }; freeze(copy); return copy; }

export { SessionRunStream } from './stream.ts';
