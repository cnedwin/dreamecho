import type { AssetRef, ClientCapabilities, CompatibilityAdmission, CreateTurnRequest, DecisionPoint, OperationIdentity, PresentationCue, PresentationPlan, TurnAcceptedResponse } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { SessionManager } from '../../dreamecho-client-core/src/index.ts';
import type { LocalPendingIdentity, SessionBinding } from '../../dreamecho-client-core/src/types.ts';
import { staticStageRoster, validateStaticDirection } from './stage.ts';
export * from './stage.ts';

type CueOf<T extends PresentationCue['type']> = Extract<PresentationCue, { type: T }>;
export type DecisionSubmission = Readonly<{ identity: OperationIdentity | LocalPendingIdentity; request: CreateTurnRequest }>;
export type CoreDecisionPort = (submission: DecisionSubmission, signal: AbortSignal) => Promise<TurnAcceptedResponse>;
export type PlaybackOptions = Readonly<{ now?: () => number; session?: SessionManager; currentWorldRevision?: () => number }>;
export type PlaybackSnapshot = Readonly<{
  renderer: 'static_2d' | 'live2d' | 'lightweight_2d'; elapsedMs: number; appliedCueIds: ReadonlyArray<string>; ended: boolean;
  sceneId?: string; background?: CueOf<'background'>; dialogue?: CueOf<'dialogue'>;
  expressions: Readonly<Record<string, CueOf<'expression'>>>; gestures: Readonly<Record<string, CueOf<'gesture'>>>;
  sounds: Readonly<Partial<Record<'music' | 'effect' | 'ambient', CueOf<'sound'>>>>;
  voice?: CueOf<'voice'>; camera?: CueOf<'camera'>; transition?: CueOf<'transition'>; checkpointId?: string; blockedDecisionPointId?: string;
}>;
type MutableSnapshot = { -readonly [K in keyof PlaybackSnapshot]: PlaybackSnapshot[K] };
type DecisionAttempt = { submission: DecisionSubmission; status: 'pending' | 'unknown' | 'accepted'; promise: Promise<TurnAcceptedResponse> };

/** Deterministic local cue projection. Only explicit submitDecision can invoke Core. */
export class PresentationController {
  #plan: PresentationPlan | null;
  #capabilities: ClientCapabilities;
  #admission: Extract<CompatibilityAdmission, { status: 'admitted' | 'admitted_with_fallback' }>;
  #options: PlaybackOptions;
  #binding: SessionBinding | undefined;
  #releaseSession: (() => void) | undefined;
  #state: MutableSnapshot;
  #index = 0;
  #decisions = new Map<string, DecisionAttempt>();
  #pending = new Set<AbortController>();
  #audio = new Set<() => void>();

  constructor(plan: PresentationPlan, capabilities: ClientCapabilities, admission: CompatibilityAdmission, options: PlaybackOptions = {}) {
    validatePlan(plan, capabilities, admission, (options.now ?? Date.now)());
    if (admission.status === 'upgrade_required') throw new Error('Compatibility upgrade required');
    this.#plan = immutable(plan); this.#capabilities = immutable(capabilities); this.#admission = immutable(admission); this.#options = options;
    this.#state = this.#empty();
    if (options.session) { this.#binding = options.session.capture(); this.#releaseSession = options.session.trackDisposal(this.#binding, () => this.dispose()); }
  }

  get snapshot(): PlaybackSnapshot { this.#active(); return immutable(this.#state); }

  advance(deltaMs: number): PlaybackSnapshot {
    if (!Number.isFinite(deltaMs) || deltaMs < 0) throw new Error('Playback time must be finite and nonnegative');
    return this.#play(this.#state.elapsedMs + deltaMs, false);
  }
  autoplay(deltaMs: number): PlaybackSnapshot { return this.advance(deltaMs); }
  skip(): PlaybackSnapshot { this.#active(); this.#stopAudio(); return this.#play(Number.POSITIVE_INFINITY, true); }

  replay(): PlaybackSnapshot {
    this.#active(); this.#stopAudio(); this.#state = this.#empty(); this.#index = 0;
    return this.snapshot;
  }

  restoreCheckpoint(checkpointId: string): PlaybackSnapshot {
    const plan = this.#active(); const checkpoint = plan.checkpoints.find(value => value.checkpointId === checkpointId);
    if (!checkpoint || checkpoint.worldRevision !== plan.worldRevision) throw new Error('Unknown or stale checkpoint');
    const index = plan.orderedCues.findIndex(c => c.type === 'checkpoint' && c.checkpointId === checkpointId && c.committedEventId === checkpoint.committedEventId && c.sequence === checkpoint.presentationSequence);
    if (index < 0) throw new Error('Checkpoint cue mismatch');
    this.replay();
    this.#play(plan.orderedCues[index]!.startOffsetMs, true, index + 1);
    return this.snapshot;
  }

  registerAudioHandle(stop: () => void): () => void {
    this.#active(); this.#audio.add(stop); return () => { this.#audio.delete(stop); };
  }

  async submitDecision(decisionPointId: string, optionId: string, submission: DecisionSubmission, core: CoreDecisionPort): Promise<TurnAcceptedResponse> {
    const plan = this.#active(); const decision = plan.decisionPoints.find(d => d.decisionPointId === decisionPointId);
    if (!decision) throw new Error('Unknown decision');
    const option = decision.options.find(o => o.optionId === optionId);
    if (!option || option.intent.type !== 'choose' || option.intent.decisionPointId !== decisionPointId || option.intent.optionId !== optionId) throw new Error('Invalid decision option');
    const existing = this.#decisions.get(decisionPointId);
    if (existing) {
      if (JSON.stringify(existing.submission) !== JSON.stringify(submission)) throw new Error('Decision bound to original operation; unknown outcome requires recovery');
      return existing.promise;
    }
    if (this.#state.blockedDecisionPointId !== decisionPointId) throw new Error('Decision is not currently available');
    const now = (this.#options.now ?? Date.now)();
    if (decision.state !== 'available') throw new Error(`Decision ${decision.state}; not available`);
    if (!Number.isFinite(Date.parse(decision.validUntil)) || now >= Date.parse(decision.validUntil)) throw new Error('Decision expired');
    if (decision.expectedWorldRevision !== plan.worldRevision || submission.request.expectedWorldRevision !== decision.expectedWorldRevision || (this.#options.currentWorldRevision && this.#options.currentWorldRevision() !== decision.expectedWorldRevision)) throw new Error('Stale decision world revision');
    const acknowledged = 'operationId' in submission.identity;
    const idempotencyKey = acknowledged ? submission.identity.idempotencyKey : submission.identity.originalIdempotencyKey;
    if (decision.submissionRule !== 'core_validated_idempotent' || (submission.identity.operationType ?? 'turn.create') !== 'turn.create' || (acknowledged && !submission.identity.operationId) || !idempotencyKey || !submission.identity.payloadHash) throw new Error('Core decision requires an idempotent operation identity');
    const intent = submission.request.intent;
    if (intent.type !== 'choose' || intent.decisionPointId !== decisionPointId || intent.optionId !== optionId) throw new Error('Decision intent option mismatch');
    const interaction = plan.orderedCues.find(c => c.type === 'interaction' && c.interactionId === decisionPointId);
    if (!interaction || interaction.type !== 'interaction' || !interaction.allowedIntentTypes.includes('choose') || !interaction.submitToCore) throw new Error('Decision option not allowed by interaction');
    if (this.#binding && (submission.identity.ownerPrincipalId !== this.#binding.principalId || submission.identity.sessionEpoch !== this.#binding.sessionEpoch)) throw new Error('Decision session mismatch');
    const controller = new AbortController(); this.#pending.add(controller);
    const original = immutable(submission);
    // Set the original attempt before invoking a potentially synchronous port.
    let invoke!: () => void;
    const ready = new Promise<void>(resolve => { invoke = resolve; });
    const attempt: DecisionAttempt = { submission: original, status: 'pending', promise: ready.then(async () => {
      try {
        this.#active();
        if (controller.signal.aborted) throw new Error('Presentation disposed');
        const aborted = new Promise<never>((_resolve, reject) => { controller.signal.addEventListener('abort', () => reject(controller.signal.reason), { once: true }); });
        const result = await Promise.race([core(original, controller.signal), aborted]); this.#active();
        if (controller.signal.aborted) throw new Error('Presentation disposed');
        if (!result || result.status !== 'accepted' || !result.operationId || ('operationId' in original.identity && result.operationId !== original.identity.operationId) || result.acceptedWorldRevision !== decision.expectedWorldRevision || !result.runId || !result.turnId) throw new Error('Unknown Core decision outcome');
        attempt.status = 'accepted'; delete this.#state.blockedDecisionPointId; return immutable(result);
      } catch (error) { attempt.status = 'unknown'; throw error; }
      finally { this.#pending.delete(controller); }
    }) };
    this.#decisions.set(decisionPointId, attempt); invoke(); return attempt.promise;
  }

  dispose(): void {
    if (!this.#plan) return;
    this.#plan = null;
    for (const controller of this.#pending) controller.abort(new Error('Presentation disposed'));
    this.#pending.clear(); this.#decisions.clear(); this.#stopAudio(); this.#state = this.#empty();
    this.#releaseSession?.(); this.#releaseSession = undefined;
  }

  #active(): PresentationPlan {
    if (!this.#plan) throw new Error('Presentation disposed');
    if ((this.#options.now ?? Date.now)() >= Date.parse(this.#admission.expiresAt)) {
      this.dispose(); throw new Error('Presentation authorization expired');
    }
    if (this.#binding) this.#options.session!.assertCurrent(this.#binding);
    return this.#plan;
  }
  #empty(): MutableSnapshot { return { renderer: this.#admission.selectedRenderer, elapsedMs: 0, appliedCueIds: [], expressions: {}, gestures: {}, sounds: {}, ended: false }; }
  #stopAudio(): void { const handles = [...this.#audio]; this.#audio.clear(); for (const stop of handles) { try { stop(); } catch { /* Stop every handle. */ } } }
  #play(target: number, silent: boolean, limit = Number.POSITIVE_INFINITY): PlaybackSnapshot {
    const plan = this.#active();
    if (this.#state.blockedDecisionPointId) return this.snapshot;
    while (this.#index < plan.orderedCues.length && this.#index < limit) {
      const cue = plan.orderedCues[this.#index]!;
      if (cue.startOffsetMs > target) break;
      this.#state.elapsedMs = cue.startOffsetMs; this.#state.appliedCueIds = [...this.#state.appliedCueIds, cue.cueId]; this.#index++;
      this.#apply(cue, silent);
      if (this.#state.blockedDecisionPointId) return this.snapshot;
    }
    const last = plan.orderedCues.at(-1)!;
    this.#state.elapsedMs = Math.min(target, Math.max(last.startOffsetMs + last.durationMs, this.#state.elapsedMs));
    this.#state.ended = this.#index === plan.orderedCues.length; return this.snapshot;
  }
  #apply(cue: PresentationCue, silent: boolean): void {
    switch (cue.type) {
      case 'scene': this.#state.sceneId = cue.sceneId; this.#state.expressions = {}; this.#state.gestures = {}; break;
      case 'background': this.#state.background = cue; break;
      case 'dialogue': this.#state.dialogue = cue; break;
      case 'expression': this.#state.expressions = { ...this.#state.expressions, [cue.characterId]: cue }; break;
      case 'gesture': this.#state.gestures = { ...this.#state.gestures, [cue.characterId]: cue }; break;
      case 'sound': if (!silent && this.#capabilities.audio !== 'none' && !this.#admission.fallbacks.includes('text_only')) this.#state.sounds = { ...this.#state.sounds, [cue.channel]: cue }; break;
      case 'voice': if (!silent && cue.availability === 'ready' && this.#capabilities.audio !== 'none' && !this.#admission.fallbacks.includes('text_only')) this.#state.voice = cue; break;
      case 'camera': this.#state.camera = this.#capabilities.reducedMotion || this.#admission.fallbacks.includes('no_camera_motion') ? { ...cue, motion: 'static' } : cue; break;
      case 'transition': this.#state.transition = this.#capabilities.reducedMotion || this.#admission.fallbacks.includes('reduced_effects') ? { ...cue, transition: 'cut' } : cue; break;
      case 'checkpoint': this.#state.checkpointId = cue.checkpointId; break;
      case 'interaction': if (this.#decisions.get(cue.interactionId)?.status !== 'accepted') this.#state.blockedDecisionPointId = cue.interactionId; break;
    }
  }
}

const cueFields: Record<PresentationCue['type'], ReadonlyArray<string>> = {
  scene: ['sceneId'], background: ['asset', 'fit'], dialogue: ['speakerCharacterId', 'approvedText', 'observationId', 'audience'],
  expression: ['characterId', 'expression', 'intensity'], gesture: ['characterId', 'gesture', 'intensity'],
  voice: ['characterId', 'asset', 'segmentStartMs', 'segmentEndMs', 'subtitleCueId', 'availability', 'fallback'],
  sound: ['asset', 'channel', 'volumePercent', 'loop'], transition: ['transition', 'fallback'], camera: ['shot', 'targetCharacterId', 'motion', 'fallback'],
  interaction: ['interactionId', 'allowedIntentTypes', 'submitToCore'], checkpoint: ['checkpointId', 'committedEventId', 'worldRevision', 'presentationSequence'],
};
function validatePlan(plan: PresentationPlan, capabilities: ClientCapabilities, admission: CompatibilityAdmission, now: number): void {
  const requirements = plan.compatibilityRequirements;
  if (plan.schemaVersion !== '1' || capabilities.protocolVersion !== '1' || requirements.minReaderProtocol !== '1' || !capabilities.presentationSchemaVersions.includes(plan.schemaVersion) || requirements.presentationSchemaVersion !== plan.schemaVersion) throw new Error('Unsupported presentation version');
  if (admission.status === 'upgrade_required') throw new Error('Compatibility upgrade required');
  if (!Number.isFinite(now) || !Number.isFinite(Date.parse(admission.expiresAt)) || now >= Date.parse(admission.expiresAt)) throw new Error('Compatibility admission expired');
  if (admission.protocolVersion !== capabilities.protocolVersion || admission.presentationSchemaVersion !== plan.schemaVersion || admission.clientKind !== capabilities.clientKind || admission.admittedMinReaderProtocol !== requirements.minReaderProtocol) throw new Error('Admission version mismatch');
  if (!capabilities.renderers.includes(admission.selectedRenderer)) throw new Error('Unsupported renderer');
  if (requirements.decisionSemantics !== 'core_validated_idempotent_v1' || admission.decisionSemantics !== requirements.decisionSemantics || !capabilities.supportedDecisionSemantics.includes(requirements.decisionSemantics)) throw new Error('Unsupported decision semantics');
  if (admission.approvedFallbackSemanticIdentity !== requirements.approvedFallbackSemanticIdentity || !capabilities.supportedFallbackSemanticIdentities.includes(admission.approvedFallbackSemanticIdentity)) throw new Error('Unapproved fallback identity');
  if (plan.assetManifestVersion !== plan.assetManifest.manifestVersion) throw new Error('Asset manifest version mismatch');
  if (!plan.orderedCues.length || plan.orderedCues.length > 512) throw new Error('Presentation cue count invalid');
  const roster = new Set(staticStageRoster(plan.audience));
  let sequence = -1; let offset = -1; const ids = new Set<string>(); const decisions = new Map<string, DecisionPoint>();
  for (const decision of plan.decisionPoints) {
    if (decisions.has(decision.decisionPointId)) throw new Error('Duplicate decision');
    decisions.set(decision.decisionPointId, decision);
  }
  for (const kind of requirements.requiredCueKinds) if (!capabilities.supportedCueKinds.includes(kind) || !admission.selectedCueKinds.includes(kind)) throw new Error('Required cue capability missing');
  for (const cue of plan.orderedCues) {
    if (!cueFields[cue.type]) throw new Error('Unsupported cue type');
    const allowed = ['cueId', 'sequence', 'startOffsetMs', 'durationMs', 'type', ...cueFields[cue.type]];
    if (Object.keys(cue).some(key => !allowed.includes(key))) throw new Error('Unsupported cue field or script');
    if (!Number.isSafeInteger(cue.sequence) || cue.sequence <= sequence || !Number.isInteger(cue.startOffsetMs) || cue.startOffsetMs < offset || cue.startOffsetMs < 0 || cue.startOffsetMs > 86400000 || !Number.isInteger(cue.durationMs) || cue.durationMs < 0 || cue.durationMs > 86400000 || !cue.cueId || ids.has(cue.cueId)) throw new Error('Invalid cue sequence order or time');
    if (cue.type === 'expression' || cue.type === 'gesture') {
      validateStaticDirection(cue);
      if (!roster.has(cue.characterId)) throw new Error('Stage actor is absent from the admitted public roster');
    }
    if (!requirements.requiredCueKinds.includes(cue.type) || !capabilities.supportedCueKinds.includes(cue.type) || !admission.selectedCueKinds.includes(cue.type)) throw new Error('Cue capability not admitted');
    if ('asset' in cue && !plan.assetManifest.assets.some(asset => sameAsset(asset, cue.asset))) throw new Error('Cue asset is absent from approved manifest');
    if (cue.type === 'interaction' && (!decisions.has(cue.interactionId) || cue.submitToCore !== true)) throw new Error('Missing Core decision');
    sequence = cue.sequence; offset = cue.startOffsetMs; ids.add(cue.cueId);
  }
}
function sameAsset(left: AssetRef, right: AssetRef): boolean { return JSON.stringify(left) === JSON.stringify(right); }
function immutable<T>(value: T): T { const copy = structuredClone(value); const freeze = (item: unknown): void => { if (item && typeof item === 'object') { Object.values(item).forEach(freeze); Object.freeze(item); } }; freeze(copy); return copy; }
