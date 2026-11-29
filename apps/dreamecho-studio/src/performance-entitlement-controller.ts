import {SessionManager, type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type {AccountEntitlementOriginalReadQueryV1, AccountEntitlementReceiptV1, AccountEntitlementEventV1, GrantAccountEntitlementRequest, RevokeAccountEntitlementRequest, PerformanceAccountIssuerContextV1, PerformancePolicyMetadataV1, SubscriptionOfferV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {ApiError, newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {decodePerformancePolicySnapshot, type PerformancePolicyApi} from '../../../packages/dreamecho-ui/src/performance-policies.ts';
import {decodePerformanceAccountIssuerContext, validateGrantAccountEntitlementRequest, validateRevokeAccountEntitlementRequest, validateAccountEntitlementOriginalQuery, accountEntitlementGrantFingerprint, accountEntitlementRevokeFingerprint, decodeAccountEntitlementWrite, decodeAccountEntitlementOriginal, type PerformanceAccountApi} from '../../../packages/dreamecho-ui/src/performance-accounts.ts';

export type EntitlementMessage = 'idle' | 'edited' | 'invalid' | 'loading' | 'ready' | 'noPolicy' | 'sourceUnavailable' | 'readFailed' | 'saving' | 'verified' | 'reconciling' | 'notLocated' | 'conflict' | 'rejected' | 'exhausted' | 'forbidden' | 'disposed';
type Phase = 'idle' | 'ready' | 'saving' | 'verified' | 'reconciling' | 'rejected' | 'forbidden' | 'disposed';
type GrantDraft = Readonly<{targetPrincipalId: string; subscriptionOfferKey: string; validFrom: string; validUntil: string}>;
type RevokeDraft = Readonly<{targetPrincipalId: string; periodId: string; reason: string}>;
type ManualDraft = Readonly<{operationType: string; targetId: string; idempotencyKey: string; requestFingerprint: string; issuerScopeHash: string}>;
export type PerformanceEntitlementState = Readonly<{
  phase: Phase; message: EntitlementMessage; reading: boolean; contextGeneration: number;
  issuerContext: PerformanceAccountIssuerContextV1 | null; sourcePolicy: PerformancePolicyMetadataV1 | null;
  subscriptions: readonly SubscriptionOfferV1[]; grantDraft: GrantDraft; revokeDraft: RevokeDraft; manualDraft: ManualDraft;
  original: AccountEntitlementOriginalReadQueryV1 | null; receipt: AccountEntitlementReceiptV1 | null; event: AccountEntitlementEventV1 | null;
}>;
type Patch = {-readonly[K in keyof PerformanceEntitlementState]?: PerformanceEntitlementState[K]};
type Api = Pick<PerformancePolicyApi, 'getCurrentPerformancePolicy'> & Pick<PerformanceAccountApi, 'getPerformanceAccountIssuerContext' | 'grantAccountEntitlement' | 'revokeAccountEntitlement' | 'readOriginalAccountEntitlementOperation'>;
type Frame = Readonly<{binding: SessionBinding; edit: number; query: AccountEntitlementOriginalReadQueryV1; request: GrantAccountEntitlementRequest | RevokeAccountEntitlementRequest; ifMatch?: string}>;

function frozen<T>(value: T): T {
  const copy = structuredClone(value);
  function freeze(item: unknown): void { if (item && typeof item === 'object') { Object.freeze(item); Object.values(item).forEach(freeze); } }
  freeze(copy); return copy;
}
function equal(a: unknown, b: unknown): boolean { return canonicalJson(a) === canonicalJson(b); }
function initial(): PerformanceEntitlementState {
  return {phase: 'idle', message: 'idle', reading: false, contextGeneration: 0, issuerContext: null, sourcePolicy: null, subscriptions: [], grantDraft: {targetPrincipalId: '', subscriptionOfferKey: '', validFrom: '', validUntil: ''}, revokeDraft: {targetPrincipalId: '', periodId: '', reason: 'support_request'}, manualDraft: {operationType: 'entitlement.grant', targetId: 'account-entitlement-grants', idempotencyKey: '', requestFingerprint: '', issuerScopeHash: ''}, original: null, receipt: null, event: null};
}

/** An operator's explicit scheduling workbench; receipts never imply payment. */
export class PerformanceEntitlementController {
  #session: SessionManager; #api: Api; #newKey: (kind: 'grant' | 'revoke') => string;
  #binding: SessionBinding | null = null; #release: (() => void) | undefined;
  #listeners = new Set<() => void>(); #read = 0; #edit = 0; #frame: Frame | null = null;
  #highest: PerformancePolicyMetadataV1 | null = null; #needsRefresh = false;
  #state: PerformanceEntitlementState = frozen(initial());
  constructor(session: SessionManager, api: Api, options: Readonly<{newKey?: (kind: 'grant' | 'revoke') => string}> = {}) {
    this.#session = session; this.#api = api; this.#newKey = options.newKey ?? (() => newId('idempotency'));
    try { this.#capture(); } catch { /* Disconnected workbench has no privileged context. */ }
  }
  get state(): PerformanceEntitlementState { return this.#state; }
  subscribe = (listener: () => void) => { this.#listeners.add(listener); return () => { this.#listeners.delete(listener); }; };
  #set(patch: Patch): void { this.#state = frozen({...this.#state, ...patch}); for (const listener of [...this.#listeners]) listener(); }
  #capture(): SessionBinding {
    if (this.#state.phase === 'disposed' || this.#state.phase === 'forbidden') throw Error('Unavailable entitlement workbench');
    const binding = this.#session.capture();
    if (!this.#binding) { this.#binding = binding; this.#release = this.#session.trackDisposal(binding, () => this.dispose()); }
    this.#session.assertCurrent(this.#binding); return binding;
  }
  #current(binding: SessionBinding): boolean { try { this.#session.assertCurrent(binding); return this.#binding === binding && this.#state.phase !== 'disposed' && this.#state.phase !== 'forbidden'; } catch { return false; } }
  get locked(): boolean { return this.#state.reading || ['saving', 'reconciling', 'disposed', 'forbidden'].includes(this.#state.phase); }
  get canGrant(): boolean {
    if (this.locked || this.#needsRefresh || !this.#state.issuerContext || !this.#state.sourcePolicy) return false;
    try { this.#capture(); this.#grantRequest(); return true; } catch { return false; }
  }
  get canRevoke(): boolean {
    if (this.locked || this.#needsRefresh || !this.#state.issuerContext) return false;
    try { this.#capture(); this.#revokeRequest(); return true; } catch { return false; }
  }
  editGrant(field: keyof GrantDraft, value: string): boolean {
    if (['reconciling', 'disposed', 'forbidden'].includes(this.#state.phase) || !Object.hasOwn(this.#state.grantDraft, field) || typeof value !== 'string') return false;
    if (this.#state.grantDraft[field] === value) return true;
    this.#edit++; this.#set({grantDraft: {...this.#state.grantDraft, [field]: value}, message: this.#state.message === 'sourceUnavailable' || this.#state.message === 'noPolicy' ? this.#state.message : 'edited'}); return true;
  }
  editRevoke(field: keyof RevokeDraft, value: string): boolean {
    if (['reconciling', 'disposed', 'forbidden'].includes(this.#state.phase) || !Object.hasOwn(this.#state.revokeDraft, field) || typeof value !== 'string') return false;
    if (this.#state.revokeDraft[field] === value) return true;
    this.#edit++; this.#set({revokeDraft: {...this.#state.revokeDraft, [field]: value}, message: this.#state.message === 'sourceUnavailable' || this.#state.message === 'noPolicy' ? this.#state.message : 'edited'}); return true;
  }
  editManual(field: keyof ManualDraft, value: string): boolean {
    if (this.locked || !Object.hasOwn(this.#state.manualDraft, field) || typeof value !== 'string') return false;
    if (this.#state.manualDraft[field] === value) return true;
    this.#set({manualDraft: {...this.#state.manualDraft, [field]: value}}); return true;
  }
  get canInspectManual(): boolean {
    if (this.locked || !this.#state.issuerContext) return false;
    try { return validateAccountEntitlementOriginalQuery(this.#state.manualDraft).issuerScopeHash === this.#state.issuerContext.issuerScopeHash; } catch { return false; }
  }
  inspectManual(): Promise<boolean> {
    if (!this.canInspectManual) return Promise.resolve(false);
    return this.recover(validateAccountEntitlementOriginalQuery(this.#state.manualDraft));
  }
  #grantRequest(): GrantAccountEntitlementRequest {
    const draft = this.#state.grantDraft;
    if (!this.#state.issuerContext || !this.#state.sourcePolicy || !this.#state.subscriptions.some(subscription => subscription.enabled && subscription.key === draft.subscriptionOfferKey)) throw Error('Unselected subscription');
    return validateGrantAccountEntitlementRequest({...draft, origin: 'operations_grant', issuerScopeHash: this.#state.issuerContext.issuerScopeHash});
  }
  #revokeRequest(): RevokeAccountEntitlementRequest {
    const {targetPrincipalId, periodId, reason} = this.#state.revokeDraft;
    if (!this.#state.issuerContext || !/^de_entitlement_period_[0-9a-hjkmnp-tv-z]{26}$(?![\s\S])/.test(periodId)) throw Error('Invalid period');
    return validateRevokeAccountEntitlementRequest({targetPrincipalId, reason, issuerScopeHash: this.#state.issuerContext.issuerScopeHash});
  }
  async loadSources(): Promise<boolean> {
    if (this.locked) return false;
    let binding: SessionBinding; try { binding = this.#capture(); } catch { return false; }
    const sequence = ++this.#read; this.#set({reading: true, message: 'loading'});
    try {
      if (!this.#current(binding) || sequence !== this.#read) return false;
      const issuer = this.#api.getPerformanceAccountIssuerContext();
      if (!this.#current(binding) || sequence !== this.#read) { void issuer.catch(() => {}); return false; }
      const [contextResult, policyResult] = await Promise.allSettled([issuer, this.#api.getCurrentPerformancePolicy()]);
      if (!this.#current(binding) || sequence !== this.#read) return false;
      for (const result of [contextResult, policyResult]) if (result.status === 'rejected' && this.#identityError(result.reason)) return false;
      if (contextResult.status !== 'fulfilled') throw contextResult.reason;
      const context = decodePerformanceAccountIssuerContext(contextResult.value);
      let metadata: PerformancePolicyMetadataV1 | null = null, subscriptions: readonly SubscriptionOfferV1[] = [];
      let message: EntitlementMessage = 'ready';
      if (policyResult.status === 'fulfilled') {
        const policy = await decodePerformancePolicySnapshot(policyResult.value);
        if (!this.#current(binding) || sequence !== this.#read) return false;
        const highest = this.#highest;
        if (highest && (policy.metadata.policyId !== highest.policyId || policy.metadata.revision < highest.revision || policy.metadata.revision === highest.revision && !equal(policy.metadata, highest))) throw Error('Stale policy source');
        metadata = policy.metadata; subscriptions = policy.definition.subscriptions.filter(subscription => subscription.enabled);
        this.#highest = frozen(metadata);
      } else if (policyResult.reason instanceof ApiError && policyResult.reason.status === 404 && !this.#highest) message = 'noPolicy';
      else if (!(policyResult.reason instanceof ApiError) || policyResult.reason.kind === 'unavailable' || (policyResult.reason.status !== undefined && (policyResult.reason.status === 404 || policyResult.reason.status >= 500))) message = 'sourceUnavailable';
      else throw policyResult.reason;
      this.#needsRefresh = false;
      this.#set({phase: 'ready', issuerContext: context, sourcePolicy: metadata, subscriptions, message});
      return this.#current(binding);
    } catch (error) {
      if (this.#current(binding) && sequence === this.#read && !this.#identityError(error)) this.#set({issuerContext: null, sourcePolicy: null, subscriptions: [], message: 'readFailed'});
      return false;
    } finally { if (this.#current(binding) && sequence === this.#read) this.#set({reading: false}); }
  }
  issueGrant(): Promise<boolean> { return this.#write('grant'); }
  revokeGrant(): Promise<boolean> { return this.#write('revoke'); }
  async #write(kind: 'grant' | 'revoke'): Promise<boolean> {
    if (kind === 'grant' ? !this.canGrant : !this.canRevoke) { if (!this.locked) this.#set({message: 'invalid'}); return false; }
    const binding = this.#capture(), edit = this.#edit;
    const request = frozen(kind === 'grant' ? this.#grantRequest() : this.#revokeRequest());
    const ifMatch = kind === 'grant' ? this.#state.sourcePolicy!.etag : undefined;
    const targetId = kind === 'grant' ? 'account-entitlement-grants' : this.#state.revokeDraft.periodId;
    let query: AccountEntitlementOriginalReadQueryV1 | null = null;
    this.#set({phase: 'saving', message: 'saving'});
    try {
      const fingerprint = kind === 'grant' ? await accountEntitlementGrantFingerprint(ifMatch!, request as GrantAccountEntitlementRequest) : await accountEntitlementRevokeFingerprint(targetId, request as RevokeAccountEntitlementRequest);
      if (!this.#current(binding)) return false;
      if (edit !== this.#edit) { this.#set({phase: 'ready', message: 'edited'}); return false; }
      query = frozen(validateAccountEntitlementOriginalQuery({operationType: kind === 'grant' ? 'entitlement.grant' : 'entitlement.revoke', targetId, idempotencyKey: this.#newKey(kind), requestFingerprint: fingerprint, issuerScopeHash: request.issuerScopeHash}));
      const frame: Frame = {binding, edit, query, request, ...(ifMatch === undefined ? {} : {ifMatch})};
      this.#frame = frame; this.#set({original: query, receipt: null, event: null});
      if (!this.#current(binding) || this.#frame !== frame) return false;
      if (edit !== this.#edit) { this.#frame = null; this.#set({original: null, phase: 'ready', message: 'edited'}); return false; }
      const result = kind === 'grant' ? await this.#api.grantAccountEntitlement(request as GrantAccountEntitlementRequest, query.idempotencyKey, ifMatch!) : await this.#api.revokeAccountEntitlement(targetId, request as RevokeAccountEntitlementRequest, query.idempotencyKey);
      const proof = await decodeAccountEntitlementWrite(result, {...query, request, ...(ifMatch === undefined ? {} : {ifMatch}), issuerPrincipalId: binding.principalId});
      if (!this.#current(binding) || this.#frame !== frame) return false;
      this.#set({phase: 'verified', receipt: proof.receipt, event: proof.event, message: 'verified'}); return this.#current(binding);
    } catch (error) {
      if (!this.#current(binding) || this.#identityError(error)) return false;
      if (error instanceof ApiError && error.kind !== 'invalid_response' && error.kind !== 'unavailable' && error.status !== undefined && error.status >= 400 && error.status < 500) {
        this.#frame = null; this.#needsRefresh = error.status === 409 || error.status === 412;
        this.#set({phase: 'rejected', original: null, message: error.kind === 'exhausted' ? 'exhausted' : this.#needsRefresh ? 'conflict' : 'rejected'});
      } else if (query) this.#set({phase: 'reconciling', message: 'reconciling'});
      else this.#set({phase: 'ready', message: 'invalid'});
      return false;
    }
  }
  async recover(value?: AccountEntitlementOriginalReadQueryV1): Promise<boolean> {
    if (this.#state.reading || ['saving', 'forbidden', 'disposed'].includes(this.#state.phase)) return false;
    let query: AccountEntitlementOriginalReadQueryV1;
    try { query = frozen(validateAccountEntitlementOriginalQuery(value ?? this.#state.original)); } catch { return false; }
    if (!this.#state.issuerContext || query.issuerScopeHash !== this.#state.issuerContext.issuerScopeHash) return false;
    const manual = value !== undefined && !equal(query, this.#state.original);
    if (manual && this.#state.phase === 'reconciling') return false;
    let binding: SessionBinding; try { binding = this.#capture(); } catch { return false; }
    if (manual) this.#frame = null;
    const frame = this.#frame, sequence = ++this.#read;
    this.#set({reading: true, phase: 'reconciling', original: query, ...(manual ? {receipt: null, event: null} : {}), message: 'reconciling'});
    try {
      if (!this.#current(binding) || sequence !== this.#read) return false;
      const result = await decodeAccountEntitlementOriginal(await this.#api.readOriginalAccountEntitlementOperation(query), query, binding.principalId);
      if (!this.#current(binding) || sequence !== this.#read) return false;
      if (result.kind === 'not_located') { this.#set({message: 'notLocated'}); return false; }
      const proof = frame ? await decodeAccountEntitlementWrite(result, {...query, request: frame.request, ...(frame.ifMatch === undefined ? {} : {ifMatch: frame.ifMatch}), issuerPrincipalId: binding.principalId}) : result;
      if (!this.#current(binding) || sequence !== this.#read) return false;
      this.#set({phase: 'verified', receipt: proof.receipt, event: proof.event, message: 'verified'}); return this.#current(binding);
    } catch (error) {
      if (this.#current(binding) && sequence === this.#read && !this.#identityError(error)) this.#set({phase: 'reconciling', message: 'reconciling'});
      return false;
    } finally { if (this.#current(binding) && sequence === this.#read) this.#set({reading: false}); }
  }
  #identityError(error: unknown): boolean {
    if (!(error instanceof ApiError)) return false;
    if (error.status === 401 || error.kind === 'authentication') {
      const binding = this.#binding; this.dispose();
      if (binding) try { this.#session.assertCurrent(binding); this.#session.switchSession(null); } catch { /* Successor credentials remain intact. */ }
      return true;
    }
    if (error.status === 403 || error.kind === 'forbidden') { this.#clear('forbidden'); return true; }
    return false;
  }
  #clear(phase: 'forbidden' | 'disposed'): void {
    this.#read++; this.#edit++; this.#frame = null; this.#highest = null; this.#needsRefresh = false;
    this.#set({...initial(), phase, message: phase, contextGeneration: this.#state.contextGeneration + 1});
  }
  dispose(): void {
    if (this.#state.phase === 'disposed') return;
    this.#release?.(); this.#release = undefined; this.#clear('disposed');
  }
}
