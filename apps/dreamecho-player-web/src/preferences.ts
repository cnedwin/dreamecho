import { SessionManager, type SessionBinding } from '../../../packages/dreamecho-client-core/src/index.ts';
import { ApiError, newId, userError, type DreamEchoApi } from '../../../packages/dreamecho-ui/src/api.ts';
import { canonicalJson, explicitPreferenceSettingFingerprint, profileCorrectionFingerprint, explicitPreferenceForgetFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { decodeCurrentExplicitPreferences, decodeExplicitPreferenceReceipt, decodeExplicitPreferenceCommand, decodeExplicitPreferenceSource, explicitAddressSourceHash, validateExplicitAddress, validateExplicitPreferenceCommandQuery } from '../../../packages/dreamecho-ui/src/explicit-preferences.ts';
import type { CurrentProfiles, ExplicitAddressFact, ExplicitPreferenceCommandReadQuery, ExplicitPreferenceCommandReceipt, ExplicitPreferenceSourceReadQuery, ExplicitPreferenceSourceReadResult, ExplicitPreferenceSettingRequest, ProfileCorrectionRequest, ExplicitPreferenceForgetRequest } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
type PreferenceApi = Pick<DreamEchoApi, 'currentExplicitPreferences' | 'setExplicitPreference' | 'correctExplicitPreference' | 'forgetExplicitPreference' | 'readExplicitPreferenceCommand' | 'readExplicitPreferenceSource'>;
type CommandRequest = ExplicitPreferenceSettingRequest | ProfileCorrectionRequest | ExplicitPreferenceForgetRequest;
type WriteFrame = {
    epoch: number;
    binding: SessionBinding;
    expectedRevision: number;
    previousSource: ExplicitPreferenceSourceReadQuery | null;
    valueHash: string | null;
    currentIdentity: string;
    query: ExplicitPreferenceCommandReadQuery | null;
};
type CurrentWitness = Readonly<{
    identity: string;
    revision: number;
    sourceSequence: number;
    forgetCount: number;
    governanceRevision: CurrentProfiles['governanceRevision'];
    tenantId: string | null;
    profileId: string | null;
}>;
type ReadFlight = Readonly<{
    binding: SessionBinding;
    sequence: number;
}>;
export type ExplicitPreferencesState = Readonly<{
    phase: 'local' | 'saving' | 'unknown' | 'saved' | 'conflict' | 'exhausted' | 'disposed';
    current: CurrentProfiles | null;
    profileRevision: number | null;
    input: string;
    dirty: boolean;
    editGeneration: number;
    reading: boolean;
    needsRefresh: boolean;
    original: ExplicitPreferenceCommandReadQuery | null;
    receipt: ExplicitPreferenceCommandReceipt | null;
    source: ExplicitPreferenceSourceReadResult | null;
    message: string;
}>;
function freeze<T>(value: T): T {
    const clone = structuredClone(value);
    function visit(item: unknown): void {
        if (item && typeof item === 'object') {
            Object.freeze(item);
            for (const value of Object.values(item))
                visit(value);
        }
    }
    visit(clone);
    return clone;
}
function factOf(current: CurrentProfiles | null): ExplicitAddressFact | null { return current?.availability === 'available' ? current.views[0]?.facts[0] ?? null : null; }
function queryOf(fact: ExplicitAddressFact | null): ExplicitPreferenceSourceReadQuery | null { const source = fact?.sourceRefs[0]; return fact && source ? { factId: fact.factId, source } : null; }
function sourceIdentity(query: ExplicitPreferenceSourceReadQuery): string { return canonicalJson(query); }
function immutableSourceIdentity(query: ExplicitPreferenceSourceReadQuery): string { return canonicalJson({ sourceId: query.source.sourceId, sourceRevision: query.source.sourceRevision }); }
function currentIdentity(current: CurrentProfiles | null): string {
    if (!current)
        return 'unavailable';
    const fact = factOf(current);
    // The source hash binds the text. An identity witness never retains its body.
    return canonicalJson({ availability: current.availability, profileRevision: current.profileRevision, sourceSequence: current.watermark.sourceSequence, governanceRevision: current.governanceRevision, cutoffAt: current.availability === 'not_initialized' ? null : current.watermark.cutoffAt, fact: fact ? { factId: fact.factId, sourceRefs: fact.sourceRefs, recordedAt: fact.recordedAt, revision: fact.revision } : null, profileId: current.availability !== 'not_initialized' ? current.views[0]?.profileId ?? null : null, tenantId: current.availability !== 'not_initialized' ? current.views[0]?.tenantId ?? null : null });
}
/** One account, one frozen original command; current values never prove its outcome. */
export class ExplicitPreferences {
    #session: SessionManager;
    #api: PreferenceApi;
    #newKey: () => string;
    #binding: SessionBinding | null = null;
    #listeners = new Set<() => void>();
    #state: ExplicitPreferencesState = Object.freeze({ phase: 'local', current: null, profileRevision: null, input: '', dirty: false, editGeneration: 0, reading: false, needsRefresh: true, original: null, receipt: null, source: null, message: 'Refresh to read your account preferences from Core.' });
    #frame: WriteFrame | null = null;
    #epoch = 0;
    #readSequence = 0;
    #read: ReadFlight | null = null;
    #highestRevision = 0;
    #witness: CurrentWitness | null = null;
    #retiredSources = new Set<string>();
    #retiredSourceVersions = new Set<string>();
    #inputSource: string | null = null;
    constructor(session: SessionManager, api: PreferenceApi, options: Readonly<{
        newKey?: () => string;
    }> = {}) { this.#session = session; this.#api = api; this.#newKey = options.newKey ?? (() => newId('idempotency')); }
    get state(): ExplicitPreferencesState { return this.#state; }
    get currentAddress(): string | null { return factOf(this.#state.current)?.value.text ?? null; }
    get canSave(): boolean { return !!this.#state.current && this.#state.dirty && !this.#state.reading && !this.#state.needsRefresh && !['saving', 'unknown', 'conflict', 'exhausted', 'disposed'].includes(this.#state.phase); }
    get canForget(): boolean { return !!factOf(this.#state.current) && !this.#state.reading && !this.#state.needsRefresh && !['saving', 'unknown', 'conflict', 'exhausted', 'disposed'].includes(this.#state.phase); }
    subscribe = (listener: () => void) => { this.#listeners.add(listener); return () => { this.#listeners.delete(listener); }; };
    #update(patch: Partial<ExplicitPreferencesState>): void {
        const next = { ...this.#state, ...patch };
        next.dirty = next.input !== (factOf(next.current)?.value.text ?? '');
        this.#state = Object.freeze(next);
        for (const listener of this.#listeners)
            listener();
    }
    #capture(): SessionBinding {
        if (this.#state.phase === 'disposed')
            throw Error('Account preference session was cleared.');
        const binding = this.#session.capture();
        if (!this.#binding) {
            this.#binding = binding;
            this.#session.trackDisposal(binding, () => this.dispose());
        }
        this.#session.assertCurrent(this.#binding);
        return binding;
    }
    #current(binding: SessionBinding): boolean {
        try {
            this.#session.assertCurrent(binding);
            return this.#state.phase !== 'disposed';
        }
        catch {
            return false;
        }
    }
    #owns(frame: WriteFrame): boolean { return this.#current(frame.binding) && this.#frame === frame && frame.epoch === this.#epoch && (!frame.query || canonicalJson(frame.query) === canonicalJson(this.#state.original)); }
    #beginRead(): ReadFlight | null {
        if (this.#read || this.#state.phase === 'disposed')
            return null;
        let binding: SessionBinding;
        try {
            binding = this.#capture();
        }
        catch {
            this.#update({ message: 'Connect a player session to read your account preferences.' });
            return null;
        }
        const flight = Object.freeze({ binding, sequence: ++this.#readSequence });
        this.#read = flight;
        this.#update({ reading: true });
        return flight;
    }
    #finishRead(flight: ReadFlight): void {
        if (this.#current(flight.binding) && this.#read === flight) {
            this.#read = null;
            this.#update({ reading: false });
        }
    }
    editAddress(value: string): void {
        try {
            this.#capture();
        }
        catch {
            return;
        }
        this.#inputSource = null;
        this.#update({ input: value, editGeneration: this.#state.editGeneration + 1 });
    }
    dispose(): void {
        if (this.#state.phase === 'disposed')
            return;
        this.#epoch++;
        this.#frame = null;
        this.#read = null;
        this.#readSequence++;
        this.#retiredSources.clear();
        this.#retiredSourceVersions.clear();
        this.#inputSource = null;
        this.#highestRevision = 0;
        this.#witness = null;
        this.#update({ phase: 'disposed', current: null, profileRevision: null, input: '', original: null, receipt: null, source: null, reading: false, needsRefresh: true, message: 'Session changed. Account preferences, local text, sources and original references were cleared.' });
    }
    async refresh(): Promise<void> {
        const flight = this.#beginRead();
        if (!flight)
            return;
        const generation = this.#state.editGeneration;
        const wasDirty = this.#state.dirty;
        try {
            const current = await decodeCurrentExplicitPreferences(await this.#api.currentExplicitPreferences(), flight.binding.principalId);
            if (!this.#current(flight.binding) || this.#read !== flight)
                return;
            if (current.profileRevision < this.#highestRevision)
                throw Error('An older preference revision was not installed.');
            const identity = currentIdentity(current);
            const profile = current.availability !== 'not_initialized' ? current.views[0] : null;
            const sourceSequence = current.watermark.sourceSequence;
            const forgetCount = current.profileRevision - sourceSequence;
            if (this.#witness && (sourceSequence < this.#witness.sourceSequence || forgetCount < this.#witness.forgetCount || Object.entries(this.#witness.governanceRevision).some(([field, revision]) => (current.governanceRevision as Record<string, number>)[field]! < revision)))
                throw Error('The account preference history cannot move backwards.');
            if (this.#witness && (forgetCount - this.#witness.forgetCount > current.governanceRevision.deletionEpoch - this.#witness.governanceRevision.deletionEpoch || (current.profileRevision > this.#witness.revision && current.availability === 'cleared' && forgetCount === this.#witness.forgetCount)))
                throw Error('The account preference interval cannot invent a forget event.');
            if (this.#witness && current.profileRevision === this.#witness.revision && identity !== this.#witness.identity)
                throw Error('The immutable preference revision changed identity.');
            if (this.#witness?.profileId && (profile?.profileId !== this.#witness.profileId || profile?.tenantId !== this.#witness.tenantId))
                throw Error('The established account profile identity changed.');
            const fact = factOf(current);
            const query = queryOf(fact);
            if (query && (this.#retiredSources.has(sourceIdentity(query)) || this.#retiredSourceVersions.has(immutableSourceIdentity(query))))
                throw Error('A retired preference source was not restored.');
            const receipt = this.#state.receipt;
            if (receipt && current.profileRevision === receipt.profileRevision) {
                if (receipt.operationType === 'profile.preference.forget') {
                    if (current.availability !== 'cleared' || current.watermark.cutoffAt !== receipt.createdAt)
                        throw Error('The forgotten preference revision must remain bodyless.');
                }
                else {
                    if (!fact || fact.factId !== receipt.factId || fact.sourceRefs[0]?.sourceId !== receipt.sourceId || fact.sourceRefs[0]?.sourceRevision !== receipt.sourceRevision || fact.recordedAt !== receipt.createdAt)
                        throw Error('The current preference differs from its known original receipt.');
                    const expectedHash = this.#frame?.query && canonicalJson(this.#frame.query) === canonicalJson(this.#state.original) ? this.#frame.valueHash : null;
                    if (expectedHash && fact.sourceRefs[0]?.contentHash !== expectedHash)
                        throw Error('The current preference differs from the original submitted name.');
                }
            }
            this.#highestRevision = Math.max(this.#highestRevision, current.profileRevision);
            this.#witness = Object.freeze({ identity, revision: current.profileRevision, sourceSequence, forgetCount, governanceRevision: freeze(current.governanceRevision), tenantId: profile?.tenantId ?? null, profileId: profile?.profileId ?? null });
            const replaceInput = generation === this.#state.editGeneration && !wasDirty && !['saving', 'unknown'].includes(this.#state.phase);
            const input = replaceInput ? fact?.value.text ?? '' : this.#state.input;
            this.#inputSource = query && input === fact?.value.text ? sourceIdentity(query) : null;
            const needsRefresh = !!this.#state.receipt && current.profileRevision < this.#state.receipt.profileRevision;
            this.#update({ current: freeze(current), profileRevision: current.profileRevision, input, source: null, needsRefresh, ...(this.#state.phase === 'conflict' ? { phase: 'local' as const } : {}), message: this.#state.phase === 'unknown' ? 'Current preferences were read. The original command remains unresolved; inspect its own reference.' : current.availability === 'not_initialized' ? 'You have not set a preferred name. Nothing was inferred.' : current.availability === 'cleared' ? 'Your account name was forgotten. You can choose a new setting; your profile history was not reset.' : 'Your current account name was read from Core. Characters do not automatically learn this setting.' });
        }
        catch (error) {
            if (this.#current(flight.binding) && this.#read === flight) {
                const clearInput = this.#inputSource !== null;
                if (clearInput)
                    this.#inputSource = null;
                this.#update({ current: null, profileRevision: null, source: null, needsRefresh: true, ...(clearInput ? { input: '' } : {}), message: userError(error) });
            }
        }
        finally {
            this.#finishRead(flight);
        }
    }
    async save(reason: 'inaccurate' | 'outdated' = 'outdated'): Promise<void> {
        if (!this.canSave)
            return;
        let binding: SessionBinding;
        let request: CommandRequest | null = null;
        try {
            binding = this.#capture();
            const text = validateExplicitAddress(this.#state.input);
            const fact = factOf(this.#state.current);
            if (!['inaccurate', 'outdated'].includes(reason))
                throw Error('Choose the reason for the correction.');
            request = freeze(fact ? { factId: fact.factId, expectedProfileRevision: this.#state.profileRevision!, replacementValue: { kind: 'text' as const, text }, reason } : { facet: 'address' as const, value: { kind: 'text' as const, text }, expectedProfileRevision: this.#state.profileRevision! });
        }
        catch (error) {
            this.#update({ message: userError(error) });
            return;
        }
        const pending = this.#submit(request, binding);
        request = null;
        await pending;
    }
    async forget(): Promise<void> {
        if (!this.canForget)
            return;
        let binding: SessionBinding;
        let request: ExplicitPreferenceForgetRequest;
        try {
            binding = this.#capture();
            const fact = factOf(this.#state.current);
            if (!fact || this.#state.profileRevision === null)
                return;
            request = freeze({ factId: fact.factId, expectedProfileRevision: this.#state.profileRevision, reason: 'user_requested' as const });
        }
        catch (error) {
            this.#update({ message: userError(error) });
            return;
        }
        await this.#submit(request, binding);
    }
    async #submit(request: CommandRequest | null, binding: SessionBinding): Promise<void> {
        if (!request)
            return;
        const key = this.#newKey();
        if (!/^[A-Za-z0-9_-]{16,128}$/.test(key)) {
            this.#update({ message: 'An original command key could not be created. No setting was sent.' });
            return;
        }
        const previousSource = queryOf(factOf(this.#state.current));
        const frame: WriteFrame = { epoch: ++this.#epoch, binding, expectedRevision: request.expectedProfileRevision, previousSource: previousSource ? freeze(previousSource) : null, valueHash: null, currentIdentity: currentIdentity(this.#state.current), query: null };
        this.#frame = frame;
        this.#update({ phase: 'saving', original: null, receipt: null, source: null, message: 'Submitting one explicit account preference command. Your later typing remains local.' });
        let sent = false;
        let accepted = false;
        try {
            const correction = 'replacementValue' in request;
            const forgetting = !correction && !('value' in request);
            const [requestFingerprint, valueHash] = await Promise.all(['replacementValue' in request ? profileCorrectionFingerprint(request) : 'value' in request ? explicitPreferenceSettingFingerprint(request) : explicitPreferenceForgetFingerprint(request), 'replacementValue' in request ? explicitAddressSourceHash(request.replacementValue.text) : 'value' in request ? explicitAddressSourceHash(request.value.text) : Promise.resolve(null)]);
            frame.valueHash = valueHash;
            if (!this.#owns(frame))
                return;
            if (this.#state.phase !== 'saving' || frame.currentIdentity !== currentIdentity(this.#state.current)) {
                this.#update({ phase: 'conflict', message: 'The current account preference changed before sending. Refresh and review it; no new command was sent.' });
                return;
            }
            const original = freeze({ operationType: correction ? 'profile.correct' as const : forgetting ? 'profile.preference.forget' as const : 'profile.preference.set' as const, idempotencyKey: key, requestFingerprint });
            frame.query = original;
            this.#update({ original });
            sent = true;
            const pending = 'replacementValue' in request ? this.#api.correctExplicitPreference(request, key) : 'value' in request ? this.#api.setExplicitPreference(request, key) : this.#api.forgetExplicitPreference(request, key);
            request = null; // Only the in-flight transport owns its temporary body now.
            const raw = await pending;
            const receipt = await decodeExplicitPreferenceReceipt(raw, original);
            if (!this.#owns(frame))
                return;
            this.#acceptReceipt(receipt, original);
            accepted = true;
        }
        catch (error) {
            if (!this.#owns(frame))
                return;
            if (this.#state.receipt)
                return;
            const known = error instanceof ApiError && ['forbidden', 'conflict', 'rejected', 'exhausted'].includes(error.kind);
            const unknown = sent && !known;
            const revisionConflict = error instanceof ApiError && error.status === 409 && (error.errorCode === 'DREAMECHO_PROFILE_REVISION_CONFLICT' || error.errorCode === 'DREAMECHO_PROFILE_FACT_NOT_ACTIVE');
            const staleCurrent = ((unknown || revisionConflict) && frame.currentIdentity === currentIdentity(this.#state.current)) || (error instanceof ApiError && error.kind === 'forbidden' && error.status === 403);
            const clearInput = staleCurrent && this.#inputSource !== null;
            if (clearInput)
                this.#inputSource = null;
            // An uncertain write may already have superseded its old body. These
            // failures hide bodies without proving erasure or settling the command.
            this.#update({ phase: error instanceof ApiError && error.kind === 'exhausted' ? 'exhausted' : error instanceof ApiError && error.kind === 'conflict' ? 'conflict' : unknown ? 'unknown' : 'local', ...(staleCurrent ? { current: null, profileRevision: null, source: null, needsRefresh: true } : {}), ...(clearInput ? { input: '' } : {}), message: unknown ? 'The original setting outcome is unknown. Inspect its original reference; another write is disabled.' : userError(error) });
        }
        finally {
            request = null;
        }
        if (accepted && this.#owns(frame))
            await this.refresh();
    }
    #acceptReceipt(receipt: ExplicitPreferenceCommandReceipt, original: ExplicitPreferenceCommandReadQuery): void {
        if (!this.#state.original || canonicalJson(this.#state.original) !== canonicalJson(original))
            throw Error('Original account command identity changed.');
        if (this.#state.receipt && canonicalJson(this.#state.receipt) !== canonicalJson(receipt))
            throw Error('Original account command receipt changed.');
        const frame = this.#frame?.query && canonicalJson(this.#frame.query) === canonicalJson(original) ? this.#frame : null;
        if (frame && receipt.previousProfileRevision !== frame.expectedRevision)
            throw Error('The original account command effects changed.');
        if (receipt.operationType === 'profile.preference.forget') {
            if (frame && (!frame.previousSource || frame.previousSource.factId !== receipt.erasedFactId || frame.previousSource.source.sourceId !== receipt.erasedSourceId || frame.previousSource.source.sourceRevision !== receipt.erasedSourceRevision))
                throw Error('The original forget command erased a different source.');
            this.#retiredSourceVersions.add(canonicalJson({ sourceId: receipt.erasedSourceId, sourceRevision: receipt.erasedSourceRevision }));
        }
        else if (frame && (canonicalJson(receipt.supersededFactIds) !== canonicalJson(frame.previousSource ? [frame.previousSource.factId] : []) || (frame.previousSource && receipt.sourceId === frame.previousSource.source.sourceId))) {
            throw Error('The original account command effects changed.');
        }
        this.#highestRevision = Math.max(this.#highestRevision, receipt.profileRevision);
        const prior = factOf(this.#state.current);
        const priorQuery = queryOf(prior);
        let clearInput = false;
        for (const query of [priorQuery, frame?.previousSource ?? null]) {
            if (query && (receipt.operationType === 'profile.preference.forget' ? receipt.erasedFactId === query.factId && receipt.erasedSourceId === query.source.sourceId && receipt.erasedSourceRevision === query.source.sourceRevision : receipt.supersededFactIds.includes(query.factId))) {
                this.#retiredSources.add(sourceIdentity(query));
                this.#retiredSourceVersions.add(immutableSourceIdentity(query));
                clearInput ||= this.#inputSource === sourceIdentity(query);
            }
        }
        if (clearInput)
            this.#inputSource = null;
        const erasedCurrent = receipt.operationType === 'profile.preference.forget' && priorQuery?.factId === receipt.erasedFactId && priorQuery.source.sourceId === receipt.erasedSourceId && priorQuery.source.sourceRevision === receipt.erasedSourceRevision;
        const staleCurrent = !!this.#state.current && (this.#state.current.profileRevision < receipt.profileRevision || erasedCurrent);
        this.#update({ phase: 'saved', receipt: freeze(receipt), ...(staleCurrent ? { current: null, profileRevision: null, source: null } : {}), ...(clearInput ? { input: '' } : {}), needsRefresh: !this.#state.current || staleCurrent, message: 'The original account preference command committed. Its receipt contains no private name; current preferences are read separately.' });
    }
    async recover(reference?: ExplicitPreferenceCommandReadQuery): Promise<void> {
        if (this.#state.phase === 'saving' || this.#state.phase === 'disposed' || this.#state.reading)
            return;
        let original: ExplicitPreferenceCommandReadQuery;
        try {
            original = freeze(validateExplicitPreferenceCommandQuery(reference ?? this.#state.original));
        }
        catch {
            this.#update({ message: 'Use the exact original command type, key and fingerprint.' });
            return;
        }
        const same = !!this.#state.original && canonicalJson(this.#state.original) === canonicalJson(original);
        if (this.#state.phase === 'unknown' && this.#state.original && !same)
            return;
        const flight = this.#beginRead();
        if (!flight)
            return;
        if (!same) {
            this.#epoch++;
            this.#frame = null;
            this.#update({ phase: 'unknown', original, receipt: null });
        }
        let accepted = false;
        try {
            const result = await decodeExplicitPreferenceCommand(await this.#api.readExplicitPreferenceCommand(original), original);
            if (!this.#current(flight.binding) || this.#read !== flight)
                return;
            if (result.kind === 'not_located') {
                this.#update({ message: 'The original command is not yet located. This does not prove rollback and does not permit another write.' });
                return;
            }
            const receipt = await decodeExplicitPreferenceReceipt(result.receipt, original);
            if (!this.#current(flight.binding) || this.#read !== flight)
                return;
            this.#acceptReceipt(receipt, original);
            accepted = true;
        }
        catch (error) {
            if (this.#current(flight.binding) && this.#read === flight)
                this.#update({ message: userError(error) });
        }
        finally {
            this.#finishRead(flight);
        }
        if (accepted && this.#current(flight.binding))
            await this.refresh();
    }
    async inspectSource(reference?: ExplicitPreferenceSourceReadQuery): Promise<void> {
        const fact = factOf(this.#state.current);
        const currentQuery = queryOf(fact);
        const query = reference ? freeze(reference) : currentQuery ? freeze(currentQuery) : null;
        if (!query)
            return;
        const flight = this.#beginRead();
        if (!flight)
            return;
        try {
            const source = await decodeExplicitPreferenceSource(await this.#api.readExplicitPreferenceSource(query), query);
            if (!this.#current(flight.binding) || this.#read !== flight)
                return;
            const identity = sourceIdentity(query);
            const current = factOf(this.#state.current);
            const actualQuery = queryOf(current);
            const matchesCurrent = actualQuery !== null && sourceIdentity(actualQuery) === identity;
            if (source.kind === 'unavailable') {
                this.#retiredSources.add(identity);
                if (matchesCurrent)
                    this.#retiredSourceVersions.add(immutableSourceIdentity(query));
                const clearInput = this.#inputSource === identity;
                if (clearInput)
                    this.#inputSource = null;
                this.#update({ source: freeze(source), ...(matchesCurrent ? { current: null, profileRevision: null, needsRefresh: true } : {}), ...(clearInput ? { input: '' } : {}), message: 'This original preference source is no longer available. Its body was retired; a different explicit source remains independent.' });
                return;
            }
            if (!matchesCurrent || this.#retiredSources.has(identity) || this.#retiredSourceVersions.has(immutableSourceIdentity(query)))
                return;
            if (source.recordedAt !== current!.recordedAt || source.value.text !== current!.value.text)
                throw Error('The source differs from its immutable account fact.');
            this.#update({ source: freeze(source), message: 'This is the exact name you explicitly provided in account settings. It was not inferred from a story or private conversation.' });
        }
        catch (error) {
            if (this.#current(flight.binding) && this.#read === flight) {
                const identity = sourceIdentity(query);
                const actualQuery = queryOf(factOf(this.#state.current));
                const matchesCurrent = actualQuery !== null && sourceIdentity(actualQuery) === identity;
                const displayed = this.#state.source?.kind === 'available' ? { factId: this.#state.source.factId, source: this.#state.source.source } : null;
                const matchesDisplayed = displayed !== null && sourceIdentity(displayed) === identity;
                const clearInput = this.#inputSource === identity;
                if (clearInput)
                    this.#inputSource = null;
                // A failed read is not erasure proof. Keep both metadata witnesses
                // and every unrelated source independent of this exact query.
                this.#update({ ...(matchesCurrent ? { current: null, profileRevision: null, needsRefresh: true } : {}), ...(matchesCurrent || matchesDisplayed ? { source: null } : {}), ...(clearInput ? { input: '' } : {}), message: userError(error) });
            }
        }
        finally {
            this.#finishRead(flight);
        }
    }
}
