import type {WorldSourceArchiveInputV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { SessionManager, type SessionBinding } from '../../../packages/dreamecho-client-core/src/index.ts';
import type { ContentDefinition, ContentDraftMetadata, ContentDraftSnapshot, ContentDraftErasedSnapshot, ContentDraftCreationReceipt, ContentPackage, ContentPackageCreationErased, ContentPackageCreationReadQuery, ContentPackageCreationReadResult, CreateContentPackageRequest } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { ApiError, newId, userError } from '../../../packages/dreamecho-ui/src/api.ts';
import { canonicalJson, contentPackageRequestFingerprint, jsonFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import { decodeDraftCreation, decodeDraftPackage, decodeDraftSnapshot, snapshotMetadata, validateDraftDefinition } from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import type { ContentDraftHead, ContentRevisionMetadata, ContentRevisionSnapshot, ContentDraftUpdateReceipt, ContentDraftUpdateLocated, ContentDraftUpdateErased, ContentDraftUpdateReadQuery, ContentDraftUpdateReadResult, ContentDraftRevisionReadQuery, UpdateContentDraftRequest } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import { decodeDraftHead, decodeDraftUpdate, decodeRevisionSnapshot, positiveRevision } from '../../../packages/dreamecho-ui/src/content-revisions.ts';
import { contentDraftUpdateFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
type Phase = 'local' | 'saving' | 'unknown' | 'saved_available' | 'saved_erased' | 'suppressed' | 'disposed';
type ContentErasureWitness=Pick<Extract<ContentRevisionSnapshot,{availability:'erased'}>,'metadata'|'erasureScope'>;
function logicalKey(metadata:ContentRevisionMetadata):string{return `${metadata.packageId}:${metadata.revision}:${metadata.contentHash}`;}
export type DraftRevisionReadOutcome=Readonly<{kind:'loaded';snapshot:ContentRevisionSnapshot}|{kind:'blocked'|'stale'}|{kind:'unavailable';error:unknown}>;
type Original = Readonly<{
    idempotencyKey: string;
    requestFingerprint: string;
}>;
interface SnapshotApi {
    createPackage(request: CreateContentPackageRequest, key: string): Promise<ContentPackage | ContentPackageCreationErased>;
    contentPackage(id: string): Promise<ContentDraftSnapshot>;
    readContentPackageCreation(query: ContentPackageCreationReadQuery): Promise<ContentPackageCreationReadResult>;
    contentDraftHead(packageId: string): Promise<ContentDraftHead>;
    updateContentDraft(packageId: string, request: UpdateContentDraftRequest, key: string, ifMatch: string): Promise<ContentDraftUpdateLocated | ContentDraftUpdateErased>;
    readContentDraftRevision(query: ContentDraftRevisionReadQuery): Promise<ContentRevisionSnapshot>;
    readContentDraftUpdate(query: ContentDraftUpdateReadQuery): Promise<ContentDraftUpdateReadResult>;
}
type UpdateReference = ContentDraftUpdateReadQuery & Readonly<{
    ifMatch?: string;
}>;
type WriteFrame = Readonly<{
    admission: number;
    selection: number;
    contentHash: string;
    locale: string;
}>;
type UpdateWriteFrame = WriteFrame & Readonly<{
    request: UpdateContentDraftRequest;
    previous: ContentRevisionMetadata;
}>;
export type DraftRevisionState = Readonly<{
    phase: 'idle' | 'ready' | 'saving' | 'unknown' | 'conflict' | 'saved' | 'erased' | 'suppressed' | 'exhausted' | 'disposed';
    head: ContentDraftHead | null;
    baseline: ContentRevisionMetadata | null;
    snapshot: ContentRevisionSnapshot | null;
    loaded: ContentRevisionSnapshot | null;
    original: UpdateReference | null;
    receipt: ContentDraftUpdateReceipt | null;
    reading: boolean;
    dirty: boolean;
}>;
function emptyRevision(): DraftRevisionState { return { phase: 'idle', head: null, baseline: null, snapshot: null, loaded: null, original: null, receipt: null, reading: false, dirty: false }; }
export type DraftSnapshotState = Readonly<{
    phase: Phase;
    definition: ContentDefinition | null;
    dirty: boolean;
    editGeneration: number;
    original: Original | null;
    receipt: ContentDraftCreationReceipt | null;
    snapshot: ContentDraftSnapshot | null;
    loaded: ContentDraftSnapshot | null;
    reading: boolean;
    erasureGeneration: number;
    invalidFieldDraftCount: number;
    message: string;
    revision: DraftRevisionState;
}>;
function frozen<T>(value: T): T {
    const clone = structuredClone(value);
    const freeze = (item: unknown): void => {
        if (item && typeof item === 'object') {
            Object.freeze(item);
            for (const value of Object.values(item))
                freeze(value);
        }
    };
    freeze(clone);
    return clone;
}
/** A definition snapshot is never a turn, publication or saved cue rehearsal.
 * Every attempted write has one frozen original; uncertainty permits reads only. */
export class DraftSnapshots {
    #session: SessionManager;
    #api: SnapshotApi;
    #newKey: () => string;
    #locale: string;
    #binding: SessionBinding | null = null;
    #listeners = new Set<() => void>();
    #state: DraftSnapshotState;
    #baseline = '';
    #request: CreateContentPackageRequest | null = null;
    #attachedWorldSource:WorldSourceArchiveInputV1|null=null;
    #originalHash: string | null = null;
    #originalMetadata: ContentDraftMetadata | null = null;
    #origins = new Set<string>();
    #retired = new Set<string>();
    #logicalOrigins = new Set<string>();
    #logicalRetired = new Set<string>();
    #suppressed = new Set<string>();
    #loadSequence = 0;
    #revisionBaseline = '';
    #revisionRequest: UpdateContentDraftRequest | null = null;
    #revisionPrevious: ContentRevisionMetadata | null = null;
    #revisionHash: string | null = null;
    #revisionLocale: string | null = null;
    #revisionReadSequence = 0;
    #editorSelection = 0;
    #originalEditorSelection = -1;
    #revisionEditorSelection = -1;
    #inspectionPhase:DraftRevisionState['phase']|null=null;
    #writeAdmission = 0;
    #invalidFieldDrafts = new Set<string>();
    #discardBoundaries = new WeakMap<object,{action:'original'|'revision';binding:SessionBinding;selection:number;edit:number;read:number;revisionRead:number;erasure:number;target:string}>();
    constructor(session: SessionManager, api: SnapshotApi, definition: ContentDefinition, options: Readonly<{
        newKey?: () => string;
        locale?: string;
    }> = {}) {
        this.#session = session;
        this.#api = api;
        this.#newKey = options.newKey ?? (() => newId('idempotency'));
        this.#locale = options.locale ?? 'en-US';
        this.#state = frozen({ phase: 'local', definition, dirty: true, editGeneration: 0, original: null, receipt: null, snapshot: null, loaded: null, reading: false, erasureGeneration: 0, invalidFieldDraftCount: 0, message: 'Local content definition. Cue edits are not included in saved snapshots.', revision: emptyRevision() });
    }
    /** An explicit import attaches one immutable original to its first save.
     * This never replays a pending write or changes an existing saved baseline. */
    localWorldSource(archiveId:string,hash:string):WorldSourceArchiveInputV1|null{
        if(this.#state.phase==='disposed'||!this.#attachedWorldSource||this.#attachedWorldSource.archiveId!==archiveId||this.#attachedWorldSource.payloadSha256!==hash)return null;this.#capture();return frozen(this.#attachedWorldSource);
    }
    attachWorldSource(input:WorldSourceArchiveInputV1):void {
        const source=this.#state.definition?.worldAuthoring?.source;
        if(!source||source.archiveId!==input.archiveId||source.sourceSha256!==input.payloadSha256||source.sourceUtf8Bytes!==new TextEncoder().encode(input.payloadJson).length||this.#state.original||this.#state.revision.baseline||['saving','unknown','disposed'].includes(this.#state.phase))throw Error('Attach the original only to its new local imported world.');
        this.#capture();this.#attachedWorldSource=frozen(input);
    }
    get state(): DraftSnapshotState { return this.#state; }
    /** The working source language is independent of the interface language. */
    get sourceLocale(): string { return this.#state.revision.baseline?.locale ?? this.#locale; }
    get selectionVersion(): number { return this.#editorSelection; }
    captureDiscardBoundary(action:'original'|'revision'):object {
        const binding=this.#capture(),target=action==='original'?this.#state.loaded:this.#state.revision.loaded;
        const token=Object.freeze({});
        this.#discardBoundaries.set(token,{action,binding,selection:this.#editorSelection,edit:this.#state.editGeneration,read:this.#loadSequence,revisionRead:this.#revisionReadSequence,erasure:this.#state.erasureGeneration,target:canonicalJson(target)});
        return token;
    }
    #mayReplace(action:'original'|'revision',token?:object):boolean {
        if(!token)return !(this.#state.revision.baseline?this.#state.revision.dirty:this.#state.dirty)&&this.#invalidFieldDrafts.size===0;
        const frame=this.#discardBoundaries.get(token);this.#discardBoundaries.delete(token);
        const target=action==='original'?this.#state.loaded:this.#state.revision.loaded;
        return !!frame&&frame.action===action&&frame.selection===this.#editorSelection&&frame.edit===this.#state.editGeneration&&frame.read===this.#loadSequence&&frame.revisionRead===this.#revisionReadSequence&&frame.erasure===this.#state.erasureGeneration&&frame.target===canonicalJson(target)&&this.#current(frame.binding);
    }
    setFieldDraftInvalid(id: string, invalid: boolean, selection: number): void {
        if (this.#state.phase === 'disposed' || !this.#state.definition || selection !== this.#editorSelection || this.#invalidFieldDrafts.has(id) === invalid) return;
        if (invalid) this.#invalidFieldDrafts.add(id); else this.#invalidFieldDrafts.delete(id);
        this.#update({editGeneration: this.#state.editGeneration + 1});
    }
    #reading(): boolean { return this.#state.reading || this.#state.revision.reading; }
    #ownsWrite(frame: Pick<WriteFrame, 'admission' | 'selection'>, original: Original | UpdateReference): boolean {
        const current = 'packageId' in original ? this.#state.revision.original : this.#state.original;
        return frame.admission === this.#writeAdmission && frame.selection === this.#editorSelection && current !== null && canonicalJson(current) === canonicalJson(original);
    }
    subscribe = (listener: () => void) => { this.#listeners.add(listener); return () => { this.#listeners.delete(listener); }; };
    #update(patch: Partial<DraftSnapshotState>): void {
        const next = { ...this.#state, ...patch };
        if (next.definition === null) {this.#invalidFieldDrafts.clear();this.#attachedWorldSource=null;}
        next.invalidFieldDraftCount = this.#invalidFieldDrafts.size;
        next.dirty = next.definition !== null && (this.#invalidFieldDrafts.size > 0 || canonicalJson(next.definition) !== this.#baseline);
        next.revision = Object.freeze({ ...next.revision, dirty: next.definition !== null && next.revision.baseline !== null && (this.#invalidFieldDrafts.size > 0 || canonicalJson(next.definition) !== this.#revisionBaseline) });
        this.#state = Object.freeze(next);
        for (const listener of this.#listeners)
            listener();
    }
    #capture(): SessionBinding {
        if (this.#state.phase === 'disposed')
            throw Error('Draft session disposed');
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
    edit(definition: ContentDefinition): void {
        if (this.#state.phase === 'disposed')
            return;
        if(this.#attachedWorldSource&&(definition.worldAuthoring?.source?.archiveId!==this.#attachedWorldSource.archiveId||definition.worldAuthoring.source.sourceSha256!==this.#attachedWorldSource.payloadSha256))this.#attachedWorldSource=null;
        this.#update({ definition: frozen(definition), editGeneration: this.#state.editGeneration + 1 });
    }
    /** Local selected-field patch; it never promotes a receipt or replaces the saved baseline. */
    applyGeneratedSynopsis(value:unknown,expected:Readonly<{selection:number;edit:number;bodyEpoch:number;retirement:number;value:unknown;baseline:unknown}>,signal?:AbortSignal):boolean{
        const state=this.#state,definition=state.definition;
        if(signal?.aborted||!definition||this.#reading()||['saving','unknown','disposed','saved_erased','suppressed'].includes(state.phase)||['saving','unknown','disposed','erased','suppressed'].includes(state.revision.phase)||state.invalidFieldDraftCount>0)return false;
        if(expected.selection!==this.#editorSelection||expected.edit!==state.editGeneration||expected.bodyEpoch!==state.erasureGeneration||expected.retirement!==0||canonicalJson(expected.value)!==canonicalJson(definition.synopsis)||canonicalJson(expected.baseline)!==canonicalJson(state.revision.baseline))return false;
        try{
            const binding=this.#capture(),candidate=validateDraftDefinition({...definition,synopsis:structuredClone(value)});
            if(signal?.aborted||!this.#current(binding)||this.#state.editGeneration!==expected.edit||this.#editorSelection!==expected.selection||this.#state.erasureGeneration!==expected.bodyEpoch||this.#reading())return false;
            this.edit(candidate);return true;
        }catch{return false;}
    }
    startNewDefinition(definition: ContentDefinition): void {
        if (this.#state.phase === 'disposed' || this.#reading() || this.#state.phase === 'saving' || this.#state.revision.phase === 'saving')
            return;
        this.#invalidFieldDrafts.clear();
        this.#editorSelection++;
        this.#origins.clear();
        this.#logicalOrigins.clear();
        this.edit(definition);
    }
    /** Explicit current-world workflow: reuse only this selection's known creation, never a latest read. */
    promoteKnownCreationBaseline(): boolean {
        const s=this.#state,r=s.revision,snapshot=s.snapshot;
        if(this.#reading()||s.phase!=='saved_available'||r.phase!=='idle'||r.baseline||!s.definition||!s.original||snapshot?.availability!=='available'||this.#originalEditorSelection!==this.#editorSelection||this.#retirement(snapshotMetadata(snapshot)))return false;
        const metadata=snapshotMetadata(snapshot);
        if(!this.#originalMetadata||canonicalJson(metadata)!==canonicalJson(this.#originalMetadata)||this.#originalHash!==metadata.contentHash)return false;
        this.#revisionBaseline=canonicalJson(snapshot.package.definition);
        this.#revisionEditorSelection=this.#editorSelection;
        this.#revision({phase:'ready',baseline:frozen(metadata),snapshot:frozen({availability:'available',metadata,definition:snapshot.package.definition}),head:null,loaded:null,original:null,receipt:null},'The known creation revision is the working baseline. Later local edits remain unsaved; no latest-head read or extra write was performed.');
        return true;
    }
    dispose(): void {
        if (this.#state.phase === 'disposed')
            return;
        this.#request = null;
        this.#attachedWorldSource=null;
        this.#originalHash = null;
        this.#originalMetadata = null;
        this.#baseline = '';
        this.#origins.clear();
        this.#retired.clear();
        this.#logicalOrigins.clear();
        this.#logicalRetired.clear();
        this.#suppressed.clear();
        this.#loadSequence++;
        this.#revisionRequest = null;
        this.#revisionHash = null;
        this.#revisionLocale = null;
        this.#revisionPrevious = null;
        this.#inspectionPhase=null;
        this.#revisionBaseline = '';
        this.#revisionReadSequence++;
        this.#writeAdmission++;
        this.#update({ phase: 'disposed', definition: null, original: null, receipt: null, snapshot: null, loaded: null, reading: false, message: 'Session changed. Private draft bodies and original request references were cleared.', revision: { ...emptyRevision(), phase: 'disposed' } });
    }
    #retire(snapshot: ContentDraftErasedSnapshot, receipt: ContentDraftCreationReceipt | null = null): void {
        if(snapshot.erasureScope==='logical_revision'){this.#retireLogicalCreation(snapshot,receipt);return;}
        const hash = snapshot.metadata.contentHash;
        const first = !this.#retired.has(hash);
        this.#retired.add(hash);
        // Content equality retires bodies, but only the original key/fingerprint
        // receipt proves that this particular attempted creation committed.
        const closesOriginal = !!(receipt && this.#state.original && receipt.idempotencyKey === this.#state.original.idempotencyKey && receipt.requestFingerprint === this.#state.original.requestFingerprint);
        const unresolved = ['unknown', 'saving'].includes(this.#state.phase) && !closesOriginal;
        const affected = this.#origins.has(hash) || (this.#originalHash === hash && this.#originalEditorSelection === this.#editorSelection);
        const currentMetadata = this.#state.snapshot ? snapshotMetadata(this.#state.snapshot) : null;
        const samePackage = currentMetadata?.packageId === snapshot.metadata.packageId;
        if (this.#originalHash === hash) {
            this.#request = null;
        }
        if (affected || currentMetadata?.contentHash === hash) {
            this.#baseline = '';
        }
        if (affected) {
            this.#origins.clear();
            this.#logicalOrigins.clear();
        }
        const canInstall = closesOriginal || (!unresolved && (samePackage || (!currentMetadata && !this.#state.original)));
        const currentSnapshot = currentMetadata?.contentHash === hash ? null : this.#state.snapshot;
        const loaded = canInstall ? null : frozen(snapshot);
        const phase = unresolved ? 'unknown' : canInstall ? 'saved_erased' : currentMetadata?.contentHash === hash && this.#state.original ? 'unknown' : this.#state.phase;
        this.#update({ phase, snapshot: canInstall ? frozen(snapshot) : currentSnapshot, receipt: receipt ? frozen(receipt) : this.#state.receipt, loaded, definition: affected ? null : this.#state.definition, erasureGeneration: this.#state.erasureGeneration + (first ? 1 : 0), message: unresolved ? 'An erased content hash was observed. Its bodies were retired; the original save still requires its own key and receipt before another write.' : canInstall ? 'Original draft was committed and erased. Only its immutable metadata remains; the write must not be retried.' : 'Loaded an erased original snapshot. A different current definition and its original outcome remain unchanged.' });
        this.#retireRevisionBodies(snapshot);
    }
    #available(snapshot: Extract<ContentDraftSnapshot, {
        availability: 'available';
    }>, replace: boolean): boolean {
        const hash = snapshot.package.contentHash;
        const retired=this.#retirement(snapshotMetadata(snapshot));
        if (retired){this.#retireRevisionBodies(retired);
            return false;
        }
        this.#baseline = canonicalJson(snapshot.package.definition);
        if (replace) {
            this.#invalidFieldDrafts.clear();
            this.#editorSelection++;
            this.#origins.clear();
            this.#logicalOrigins.clear();
            this.#revisionBaseline = '';
            this.#revisionRequest = null;
            this.#revisionPrevious = null;
            this.#revisionHash = null;
            this.#revisionLocale = null;
            this.#revisionEditorSelection = -1;
            this.#inspectionPhase=null;
        }
        if (replace || this.#originalEditorSelection === this.#editorSelection){
            this.#origins.add(hash);
            this.#rememberLogicalOrigin(snapshotMetadata(snapshot));
        }
        this.#update({ snapshot: frozen(snapshot), loaded: null, ...(replace ? { definition: frozen(snapshot.package.definition), editGeneration: this.#state.editGeneration + 1, revision: emptyRevision() } : {}) });
        return true;
    }
    async save(): Promise<void> {
        if (this.#invalidFieldDrafts.size > 0) { this.#update({message: 'Complete the invalid field draft before saving the world.'}); return; }
        if (this.#reading() || ['saving', 'unknown', 'disposed'].includes(this.#state.phase) || ['saving', 'unknown'].includes(this.#state.revision.phase) || !this.#state.definition || !this.#state.dirty)
            return;
        let binding: SessionBinding;
        let request: CreateContentPackageRequest;
        try {
            binding = this.#capture();
            request = frozen({ definition: validateDraftDefinition(this.#state.definition), locale: this.#locale,...(this.#attachedWorldSource?{worldSourceArchive:this.#attachedWorldSource}:{}) });
        }
        catch (error) {
            this.#update({ message: userError(error) });
            return;
        }
        const key = this.#newKey();
        if (!/^[A-Za-z0-9_-]{16,128}$/.test(key))
            throw Error('Invalid original snapshot key');
        const admission = ++this.#writeAdmission;
        const selection = this.#editorSelection;
        this.#request = request;
        this.#originalEditorSelection = this.#editorSelection;
        this.#originalHash = null;
        this.#originalMetadata = null;
        this.#update({ phase: 'saving', original: null, receipt: null, message: 'Saving one new content definition snapshot. Local cues are not included.' });
        let sent = false;
        let attempted: Original | null = null;
        try {
            const [requestFingerprint, contentHash] = await Promise.all([contentPackageRequestFingerprint(request), jsonFingerprint(request.definition)]);
            if (!this.#current(binding))
                return;
            this.#originalHash = contentHash;
            if (this.#suppressed.has(contentHash)) {
                this.#request = null;
                this.#update({ phase: 'suppressed', message: 'This unchanged content is suppressed. No new write was sent.' });
                return;
            }
            if (this.#retired.has(contentHash)) {
                this.#request = null;
                this.#baseline = '';
                this.#origins.clear();
                this.#logicalOrigins.clear();
                this.#update({ phase: 'suppressed', definition: null, original: null, receipt: null, message: 'No write was sent. This content hash was already erased; no original commitment has been invented for this local attempt.' });
                return;
            }
            // Revalidate the admitted write after asynchronous hashing. Typing
            // may continue; its account, selection and frozen request may not change.
            if (admission !== this.#writeAdmission || selection !== this.#editorSelection || this.#request !== request || this.state.phase !== 'saving' || ['saving', 'unknown'].includes(this.state.revision.phase)) {
                if (admission === this.#writeAdmission && this.#state.phase === 'saving')
                    this.#update({ phase: 'local', message: 'The original write admission changed. No new snapshot was sent.' });
                return;
            }
            const original = frozen({ idempotencyKey: key, requestFingerprint });
            attempted = original;
            this.#update({ original });
            sent = true;
            const result = await this.#api.createPackage(request, key);
            if (!this.#current(binding))
                return;
            if ('kind' in result) {
                await this.#acceptCreation(result, original, binding, { admission, selection, contentHash, locale: request.locale });
                return;
            }
            const value = await decodeDraftPackage(result, request.locale);
            if (!this.#current(binding))
                return;
            if (canonicalJson(value.definition) !== canonicalJson(request.definition))
                throw Error('Original draft body mismatch');
            if (!this.#ownsWrite({ admission, selection }, original))
                return;
            const snapshot = { availability: 'available' as const, package: value, locale: request.locale };
            const metadata = snapshotMetadata(snapshot as Extract<ContentDraftSnapshot, {
                availability: 'available';
            }>);
            if (this.#originalMetadata && canonicalJson(this.#originalMetadata) !== canonicalJson(metadata))
                throw Error('Original ACK metadata conflicts with the located receipt');
            this.#originalMetadata = frozen(metadata);
            if (this.#available(snapshot as Extract<ContentDraftSnapshot, {
                availability: 'available';
            }>, false))
                this.#update({ phase: 'saved_available', message: 'Core saved the original draft revision 1. Later local definition edits remain unsaved; cue edits are not included.' });
            else if (!(this.#state.phase === 'saved_erased' && this.#state.receipt?.idempotencyKey === original.idempotencyKey && this.#state.receipt.requestFingerprint === original.requestFingerprint))
                this.#update({ phase: 'unknown', message: 'The original creation was acknowledged, but its body was retired. Inspect the original key for its current immutable receipt; no body was restored.' });
        }
        catch (error) {
            if (!this.#current(binding))
                return;
            if (admission !== this.#writeAdmission || selection !== this.#editorSelection || (attempted && !this.#ownsWrite({ admission, selection }, attempted)))
                return;
            if (this.#state.receipt && this.#state.receipt.idempotencyKey === key && this.#state.receipt.requestFingerprint === this.#state.original?.requestFingerprint) {
                this.#update({ message: 'The immutable original receipt is already known. A conflicting late acknowledgment was discarded.' });
                return;
            }
            if (error instanceof ApiError && error.kind === 'suppressed') {
                if (this.#originalHash)
                    this.#suppressed.add(this.#originalHash);
                this.#request = null;
                this.#update({ phase: 'suppressed', message: 'Core refused this erased content under a new key. No former receipt was returned; it cannot be saved again unchanged.' });
                return;
            }
            this.#update({ phase: sent ? 'unknown' : 'local', message: sent ? `${userError(error)} The original save is unresolved. Inspect its original key; do not send another write.` : userError(error) });
        }
    }
    async #acceptCreation(raw: unknown, original: Original, binding: SessionBinding, write?: WriteFrame): Promise<void> {
        const result = await decodeDraftCreation(raw, original);
        if (!this.#current(binding))
            return;
        if (result.kind === 'located' && write && (result.receipt.metadata.contentHash !== write.contentHash || result.receipt.metadata.locale !== write.locale))
            throw Error('Original request metadata mismatch');
        if (write && !this.#ownsWrite(write, original)) {
            if (result.kind === 'located' && result.snapshot.availability === 'erased')
                this.#retireRevisionBodies(result.snapshot);
            return;
        }
        if (result.kind === 'not_located') {
            this.#update({ message: 'Original save is not yet located. This is not proof it failed; another write remains disabled.' });
            return;
        }
        if (this.#originalHash && (result.receipt.metadata.contentHash !== this.#originalHash || result.receipt.metadata.locale !== this.#locale))
            throw Error('Original request metadata mismatch');
        if (this.#originalMetadata && canonicalJson(this.#originalMetadata) !== canonicalJson(result.receipt.metadata))
            throw Error('Original draft identity changed');
        if (this.#state.receipt && canonicalJson(this.#state.receipt) !== canonicalJson(result.receipt))
            throw Error('Conflicting original commitment');
        this.#originalMetadata = frozen(result.receipt.metadata);
        if (result.snapshot.availability === 'erased') {
            this.#retire(result.snapshot, result.receipt);
            return;
        }
        if (this.#request && (canonicalJson(this.#request.definition) !== canonicalJson(result.snapshot.package.definition)||this.#request.locale!==result.snapshot.locale))
            throw Error('Recovered draft differs from original request');
        if (this.#available(result.snapshot, false))
            this.#update({ phase: 'saved_available', receipt: frozen(result.receipt), message: 'Original save located: immutable draft revision 1. Later local definition edits and all cue edits remain unsaved.' });
    }
    async recover(reference?: Original): Promise<void> {
        if (this.#state.phase === 'saving' || this.#state.revision.phase === 'saving' || this.#state.phase === 'disposed' || this.#reading())
            return;
        const original = reference ?? this.#state.original;
        if (!original)
            return;
        if (!/^[A-Za-z0-9_-]{16,128}$/.test(original.idempotencyKey) || !/^sha256:[a-f0-9]{64}$/.test(original.requestFingerprint)) {
            this.#update({ message: 'Use the exact original idempotency key and request fingerprint.' });
            return;
        }
        let binding: SessionBinding;
        try {
            binding = this.#capture();
        }
        catch {
            return;
        }
        if (reference && this.#state.original && canonicalJson(reference) !== canonicalJson(this.#state.original) && this.#state.phase === 'unknown')
            return;
        if (reference && (!this.#state.original || canonicalJson(reference) !== canonicalJson(this.#state.original))) {
            this.#request = null;
            this.#originalHash = null;
            this.#originalMetadata = null;
            this.#originalEditorSelection = -1;
            this.#update({ original: frozen(reference), receipt: null, phase: 'unknown' });
        }
        this.#update({ reading: true });
        try {
            const result = await this.#api.readContentPackageCreation(original);
            if (this.#current(binding))
                await this.#acceptCreation(result, original, binding);
        }
        catch (error) {
            if (this.#current(binding))
                this.#update({ message: `${userError(error)} Original save remains inspectable; no write was replayed.` });
        }
        finally {
            if (this.#current(binding))
                this.#update({ reading: false });
        }
    }
    async load(packageId: string): Promise<void> {
        if (this.#state.phase === 'disposed' || this.#reading() || !/^de_package_[0-9a-hjkmnp-tv-z]{26}$/.test(packageId))
            return;
        let binding: SessionBinding;
        try {
            binding = this.#capture();
        }
        catch {
            return;
        }
        const sequence = ++this.#loadSequence;
        this.#update({ reading: true });
        try {
            const snapshot = await decodeDraftSnapshot(await this.#api.contentPackage(packageId));
            if (!this.#current(binding))
                return;
            if (snapshotMetadata(snapshot).packageId !== packageId)
                throw Error('Loaded another package');
            if (snapshot.availability === 'erased') {
                this.#retire(snapshot);
                return;
            }
            if (sequence !== this.#loadSequence || this.#retirement(snapshotMetadata(snapshot)))
                return;
            this.#update({ loaded: frozen(snapshot), message: 'Loaded original revision 1 for inspection. Your local edits were not replaced.' });
        }
        catch (error) {
            if (this.#current(binding))
                this.#update({ message: userError(error) });
        }
        finally {
            if (this.#current(binding) && sequence === this.#loadSequence)
                this.#update({ reading: false });
        }
    }
    useLoaded(options:Readonly<{discard?:object}>={}): void {
        const snapshot = this.#state.loaded;
        if (!snapshot || this.#reading() || snapshot.availability !== 'available' || ['unknown', 'saving', 'disposed'].includes(this.#state.phase) || ['unknown', 'saving'].includes(this.#state.revision.phase) || !this.#mayReplace('original',options.discard))
            return;
        if (this.#available(snapshot, true))
            this.#update({ phase: 'saved_available', receipt: null, message: 'Using loaded original revision 1. Local cue edits remain unsaved.' });
    }
    #revision(patch: Partial<DraftRevisionState>, message?: string): void {
        this.#update({ revision: Object.freeze({ ...this.#state.revision, ...patch }), ...(message ? { message } : {}) });
    }
    #rememberLogicalOrigin(metadata:ContentRevisionMetadata):void {
        this.#logicalOrigins.clear();this.#logicalOrigins.add(logicalKey(metadata));
    }
    #retirement(metadata:ContentRevisionMetadata):ContentErasureWitness|null {
        if(this.#retired.has(metadata.contentHash))return{erasureScope:'owner_body_hash',metadata};
        return this.#logicalRetired.has(logicalKey(metadata))?{erasureScope:'logical_revision',metadata}:null;
    }
    #sameLogical(a:ContentRevisionMetadata|null|undefined,b:ContentRevisionMetadata):boolean{return !!a&&logicalKey(a)===logicalKey(b);}
    #logicalCandidate(metadata:ContentRevisionMetadata):boolean {
        const previous=this.#revisionPrevious;
        return !!previous&&previous.packageId===metadata.packageId&&previous.revision<Number.MAX_SAFE_INTEGER&&previous.revision+1===metadata.revision&&this.#revisionHash===metadata.contentHash;
    }
    #logicalEditorAffected(metadata:ContentRevisionMetadata):boolean {
        return this.#logicalOrigins.has(logicalKey(metadata))||(['saving','unknown'].includes(this.#state.phase)&&this.#sameLogical(this.#originalMetadata,metadata)&&this.#originalEditorSelection===this.#editorSelection)||(this.#logicalCandidate(metadata)&&this.#revisionEditorSelection===this.#editorSelection);
    }
    #retireLogicalCreation(snapshot:ContentDraftErasedSnapshot,receipt:ContentDraftCreationReceipt|null):void {
        const currentMetadata=this.#state.snapshot?snapshotMetadata(this.#state.snapshot):null;
        const closesOriginal=!!(receipt&&this.#state.original&&receipt.idempotencyKey===this.#state.original.idempotencyKey&&receipt.requestFingerprint===this.#state.original.requestFingerprint);
        const unresolved=['unknown','saving'].includes(this.#state.phase)&&!closesOriginal;
        const sameVersion=this.#sameLogical(currentMetadata,snapshot.metadata);
        const canInstall=closesOriginal||(!unresolved&&(sameVersion||(!currentMetadata&&!this.#state.original)));
        this.#retireRevisionBodies(snapshot);
        this.#update({phase:unresolved?'unknown':canInstall?'saved_erased':sameVersion&&this.#state.original?'unknown':this.#state.phase,snapshot:canInstall?frozen(snapshot):this.#state.snapshot,receipt:receipt?frozen(receipt):this.#state.receipt,loaded:canInstall?null:frozen(snapshot),message:unresolved?'This exact revision was erased. A different unresolved save still requires its own original receipt.':canInstall?'The original revision was committed and erased. Only its immutable metadata remains.':'An erased revision was read. Independent worlds and their original outcomes remain unchanged.'});
    }
    #retireLogicalBodies(erasure:ContentErasureWitness):void {
        const metadata=erasure.metadata,key=logicalKey(metadata),first=!this.#logicalRetired.has(key),r=this.#state.revision;
        const affected=this.#logicalEditorAffected(metadata),candidate=this.#logicalCandidate(metadata);
        this.#logicalRetired.add(key);
        if(this.#sameLogical(this.#originalMetadata,metadata))this.#request=null;
        if(candidate)this.#revisionRequest=null;
        if(affected){this.#baseline='';this.#revisionBaseline='';this.#origins.clear();this.#logicalOrigins.clear();}
        if(this.#sameLogical(r.baseline,metadata))this.#revisionBaseline='';
        const original=this.#state.snapshot;
        if(original?.availability==='available'&&this.#sameLogical(snapshotMetadata(original),metadata))this.#baseline='';
        const maskOriginal=(snapshot:ContentDraftSnapshot|null):ContentDraftSnapshot|null=>snapshot?.availability==='available'&&this.#sameLogical(snapshotMetadata(snapshot),metadata)?null:snapshot;
        const maskRevision=(snapshot:ContentRevisionSnapshot|null):ContentRevisionSnapshot|null=>snapshot?.availability==='available'&&this.#sameLogical(snapshot.metadata,metadata)?null:snapshot;
        const phase=candidate&&r.original&&['saving','unknown','saved'].includes(r.phase)?'unknown':r.phase;
        this.#update({definition:affected?null:this.#state.definition,snapshot:maskOriginal(this.#state.snapshot),loaded:maskOriginal(this.#state.loaded),revision:{...r,phase,head:this.#sameLogical(r.head?.metadata,metadata)?null:r.head,snapshot:maskRevision(r.snapshot),loaded:maskRevision(r.loaded)},erasureGeneration:this.#state.erasureGeneration+(first?1:0)});
    }
    #retireRevisionBodies(erasure:ContentErasureWitness): void {
        if(erasure.erasureScope==='logical_revision'){this.#retireLogicalBodies(erasure);return;}
        const hash=erasure.metadata.contentHash;
        const first = !this.#retired.has(hash);
        this.#retired.add(hash);
        const r = this.#state.revision;
        const affected = this.#origins.has(hash) || (this.#revisionHash === hash && this.#revisionEditorSelection === this.#editorSelection) || (this.#originalHash === hash && this.#originalEditorSelection === this.#editorSelection);
        if (this.#revisionHash === hash)
            this.#revisionRequest = null;
        if (this.#originalHash === hash)
            this.#request = null;
        if (affected) {
            this.#baseline = '';
            this.#revisionBaseline = '';
            this.#origins.clear();
            this.#logicalOrigins.clear();
        }
        if (r.baseline?.contentHash === hash)
            this.#revisionBaseline = '';
        if (this.#state.snapshot?.availability === 'available' && this.#state.snapshot.package.contentHash === hash)
            this.#baseline = '';
        const head = r.head?.metadata.contentHash === hash ? null : r.head;
        const snapshot = r.snapshot?.availability === 'available' && r.snapshot.metadata.contentHash === hash ? null : r.snapshot;
        const loaded = r.loaded?.availability === 'available' && r.loaded.metadata.contentHash === hash ? null : r.loaded;
        const phase = this.#revisionHash === hash && r.original && ['saving', 'unknown', 'saved'].includes(r.phase) ? 'unknown' : r.phase;
        const originalSnapshot = this.#state.snapshot?.availability === 'available' && this.#state.snapshot.package.contentHash === hash ? null : this.#state.snapshot;
        const originalLoaded = this.#state.loaded?.availability === 'available' && this.#state.loaded.package.contentHash === hash ? null : this.#state.loaded;
        this.#update({ definition: affected ? null : this.#state.definition, snapshot: originalSnapshot, loaded: originalLoaded, revision: { ...r, phase, head, snapshot, loaded }, erasureGeneration: this.#state.erasureGeneration + (first ? 1 : 0) });
    }
    async loadDraftHead(packageId: string): Promise<DraftRevisionReadOutcome> { return this.#readRevision(packageId); }
    async loadRevision(packageId: string, revision: number): Promise<void> {
        if (!positiveRevision(revision))
            return;
        await this.#readRevision(packageId, revision);
    }
    async #readRevision(packageId: string, revision?: number): Promise<DraftRevisionReadOutcome> {
        if (this.#state.phase === 'disposed' || this.#reading() || !/^de_package_[0-9a-hjkmnp-tv-z]{26}$/.test(packageId))
            return {kind:'blocked'};
        let binding: SessionBinding;
        try {
            binding = this.#capture();
        }
        catch {
            return {kind:'blocked'};
        }
        const sequence = ++this.#revisionReadSequence;
        this.#revision({ reading: true });
        try {
            const head = revision === undefined ? await decodeDraftHead(await this.#api.contentDraftHead(packageId), packageId) : null;
            const snapshot = head?.snapshot ?? await decodeRevisionSnapshot(await this.#api.readContentDraftRevision({ packageId, revision: revision! }));
            if (!this.#current(binding))
                return {kind:'stale'};
            if (snapshot.metadata.packageId !== packageId || (revision !== undefined && snapshot.metadata.revision !== revision))
                throw Error('Historical draft identity mismatch');
            if (snapshot.availability === 'erased')
                this.#retireRevisionBodies(snapshot);
            if (sequence !== this.#revisionReadSequence)
                return {kind:'stale'};
            if (snapshot.availability === 'available' && this.#retirement(snapshot.metadata)) {
                this.#revision({}, 'This body was retired. No late read was installed.');
                return {kind:'stale'};
            }
            const prior = this.#state.revision.head;
            if (head && prior?.metadata.packageId === packageId && head.metadata.revision < prior.metadata.revision)
                return {kind:'stale'};
            if (head && prior?.metadata.packageId === packageId && head.metadata.revision === prior.metadata.revision && (canonicalJson(head.metadata) !== canonicalJson(prior.metadata) || head.headOperationId !== prior.headOperationId))
                throw Error('Immutable head revision identity changed');
            this.#revision({ loaded: frozen(snapshot), ...(head ? { head: frozen(head) } : {}) }, `${revision === undefined ? 'Current draft head' : 'Historical revision'} ${snapshot.metadata.revision} loaded for inspection. Local edits and unresolved originals were not replaced.`);
            return {kind:'loaded',snapshot:frozen(snapshot)};
        }
        catch (error) {
            if (this.#current(binding))
                this.#revision({}, userError(error));
            return this.#current(binding)?{kind:'unavailable',error}:{kind:'stale'};
        }
        finally {
            if (this.#current(binding) && sequence === this.#revisionReadSequence)
                this.#revision({ reading: false });
        }
    }
    useLoadedRevision(options:Readonly<{discard?:object}>={}): void {
        const r = this.#state.revision;
        const snapshot = r.loaded;
        if (!snapshot || this.#reading() || ['saving', 'unknown', 'disposed'].includes(r.phase) || ['saving', 'unknown', 'disposed'].includes(this.#state.phase) || !this.#mayReplace('revision',options.discard))
            return;
        if (snapshot.availability === 'available' && this.#retirement(snapshot.metadata))
            return;
        this.#revisionRequest = null;
        this.#revisionPrevious = null;
        this.#revisionHash = null;
        this.#revisionLocale = null;
        this.#inspectionPhase=null;
        this.#revisionBaseline = snapshot.availability === 'available' ? canonicalJson(snapshot.definition) : '';
        this.#invalidFieldDrafts.clear();
        this.#editorSelection++;
        this.#origins.clear();
        this.#logicalOrigins.clear();
        if (snapshot.availability === 'available'){
            this.#origins.add(snapshot.metadata.contentHash);
            this.#rememberLogicalOrigin(snapshot.metadata);
        }
        this.#update({ definition: snapshot.availability === 'available' ? frozen(snapshot.definition) : null, editGeneration: this.#state.editGeneration + 1, revision: { ...r, phase: snapshot.availability === 'available' ? 'ready' : 'erased', baseline: frozen(snapshot.metadata), snapshot: frozen(snapshot), loaded: null, original: null, receipt: null }, message: `Using revision ${snapshot.metadata.revision} as the exact baseline. Saving a new version will require its original strong tag.` });
    }
    async saveRevision(): Promise<void> {
        if (this.#invalidFieldDrafts.size > 0) { this.#update({message: 'Complete the invalid field draft before saving a world revision.'}); return; }
        const r = this.#state.revision;
        if (this.#reading() || !r.baseline || !this.#state.definition || ['saving', 'unknown', 'conflict', 'exhausted', 'disposed'].includes(r.phase) || ['saving', 'unknown', 'disposed'].includes(this.#state.phase))
            return;
        let binding: SessionBinding;
        let request: UpdateContentDraftRequest;
        try {
            binding = this.#capture();
            request = frozen({ definition: validateDraftDefinition(this.#state.definition), locale: r.baseline.locale });
        }
        catch (error) {
            this.#revision({}, userError(error));
            return;
        }
        const previous = frozen(r.baseline);
        const key = this.#newKey();
        if (!/^[A-Za-z0-9_-]{16,128}$/.test(key)) {
            this.#revision({}, 'A valid original key could not be created. No update was sent.');
            return;
        }
        const admission = ++this.#writeAdmission;
        const selection = this.#editorSelection;
        this.#inspectionPhase=null;
        this.#revisionRequest = request;
        this.#revisionPrevious = previous;
        this.#revisionHash = null;
        this.#revisionLocale = request.locale;
        this.#revisionEditorSelection = this.#editorSelection;
        this.#revision({ phase: 'saving', original: null, receipt: null }, 'Saving one new version against the frozen package and strong tag. Local cue edits are not included.');
        let sent = false;
        let attempted: UpdateReference | null = null;
        try {
            const [requestFingerprint, hash] = await Promise.all([contentDraftUpdateFingerprint(previous.packageId, previous.etag, request), jsonFingerprint(request.definition)]);
            if (!this.#current(binding))
                return;
            this.#revisionHash = hash;
            if (this.#retired.has(hash) || this.#suppressed.has(hash)) {
                this.#revisionRequest = null;
                this.#revision({ phase: 'suppressed', original: null }, 'This content hash was retired or suppressed. No update was sent.');
                return;
            }
            if (admission !== this.#writeAdmission || selection !== this.#editorSelection || this.#revisionRequest !== request || this.#revisionPrevious !== previous || this.#state.revision.phase !== 'saving' || canonicalJson(this.#state.revision.baseline) !== canonicalJson(previous) || ['saving', 'unknown'].includes(this.#state.phase)) {
                if (admission === this.#writeAdmission && this.#state.revision.phase === 'saving')
                    this.#revision({ phase: 'ready' }, 'The original write admission changed. No new revision was sent.');
                return;
            }
            const original = frozen({ packageId: previous.packageId, idempotencyKey: key, requestFingerprint, ifMatch: previous.etag });
            attempted = original;
            this.#revision({ original });
            sent = true;
            const raw = await this.#api.updateContentDraft(previous.packageId, request, key, previous.etag);
            if (this.#current(binding))
                await this.#acceptUpdate(raw, original, binding, { admission, selection, contentHash: hash, locale: request.locale, request, previous });
        }
        catch (error) {
            if (!this.#current(binding))
                return;
            if (admission !== this.#writeAdmission || selection !== this.#editorSelection || (attempted && !this.#ownsWrite({ admission, selection }, attempted)))
                return;
            const current = this.#state.revision;
            if (current.receipt && current.original?.idempotencyKey === key) {
                this.#revision({}, 'The immutable original update receipt is already known. A conflicting late reply was discarded.');
                return;
            }
            if (error instanceof ApiError && error.kind === 'conflict' && error.status === 412) {
                this.#revisionRequest = null;
                this.#revision({ phase: 'conflict' }, 'Save conflict: the original strong tag is stale. Local edits and the baseline were preserved. Load and explicitly use a current revision before another update.');
                return;
            }
            if (error instanceof ApiError && error.kind === 'exhausted') {
                this.#revisionRequest = null;
                this.#revision({ phase: 'exhausted' }, 'This package reached its revision limit. No update committed; existing versions remain readable.');
                return;
            }
            if (error instanceof ApiError && error.kind === 'suppressed') {
                if (this.#revisionHash)
                    this.#suppressed.add(this.#revisionHash);
                this.#revisionRequest = null;
                this.#revision({ phase: 'suppressed' }, 'This content is suppressed. No former update receipt was returned and unchanged content cannot be retried under a new key.');
                return;
            }
            this.#revision({ phase: sent ? 'unknown' : 'ready' }, `${userError(error)} ${sent ? 'Inspect the original update only; no replacement write is allowed.' : ''}`);
        }
    }
    async #acceptUpdate(raw: unknown, original: UpdateReference, binding: SessionBinding, write?: UpdateWriteFrame): Promise<void> {
        const request = write?.request ?? this.#revisionRequest;
        const result = await decodeDraftUpdate(raw, { ...original, ...(request ? { request } : {}) });
        if (!this.#current(binding))
            return;
        if (result.kind === 'located' && write && (canonicalJson(result.receipt.previousMetadata) !== canonicalJson(write.previous) || result.receipt.metadata.contentHash !== write.contentHash || result.receipt.metadata.locale !== write.locale))
            throw Error('Original update content changed');
        if (write && !this.#ownsWrite(write, original)) {
            if (result.kind === 'located' && result.snapshot.availability === 'erased')
                this.#retireRevisionBodies(result.snapshot);
            return;
        }
        if (result.kind === 'not_located') {
            this.#revision({}, 'Original update is not yet located. This is not proof of rollback and does not permit a new write.');
            return;
        }
        const r = this.#state.revision;
        if (this.#revisionPrevious && canonicalJson(this.#revisionPrevious) !== canonicalJson(result.receipt.previousMetadata))
            throw Error('Original update predecessor changed');
        if (this.#revisionHash && (result.receipt.metadata.contentHash !== this.#revisionHash || result.receipt.metadata.locale !== this.#revisionLocale))
            throw Error('Original update content changed');
        if (r.receipt && canonicalJson(r.receipt) !== canonicalJson(result.receipt))
            throw Error('Original update receipt changed');
        if (r.head?.metadata.packageId === result.receipt.targetId && r.head.metadata.revision === result.receipt.metadata.revision && (r.head.headOperationId !== result.receipt.operationId || canonicalJson(r.head.metadata) !== canonicalJson(result.receipt.metadata)))
            throw Error('Observed head disagrees with original update');
        // Reading a copied original is evidence about that operation. It does
        // not authorize selecting its package over the current working world.
        const localSelection=this.#revisionEditorSelection===this.#editorSelection&&this.#revisionPrevious!==null;
        if(!localSelection){
            const retired=result.snapshot.availability==='available'?this.#retirement(result.snapshot.metadata):result.snapshot;
            if(retired)this.#retireRevisionBodies(retired);
            const snapshot=result.snapshot.availability==='available'&&retired?null:frozen(result.snapshot);
            const current=this.#state.revision;
            let phase:DraftRevisionState['phase']=current.baseline?(this.#inspectionPhase??(current.phase==='unknown'?'ready':current.phase)):(result.snapshot.availability==='erased'?'erased':'saved');
            if(current.baseline?.packageId===result.receipt.metadata.packageId&&current.baseline.revision<result.receipt.metadata.revision)phase='conflict';
            this.#revision({phase,receipt:frozen(result.receipt),snapshot,loaded:snapshot},'The copied original receipt is known. Its result is an inspection candidate; your working package, local edits and explicit-refresh requirements were preserved. Use the loaded revision explicitly to change the save target.');
            return;
        }
        if (result.snapshot.availability === 'erased') {
            this.#retireRevisionBodies(result.snapshot);
            this.#revisionBaseline = '';
            this.#revision({ phase: 'erased', baseline: frozen(result.receipt.metadata), snapshot: frozen(result.snapshot), receipt: frozen(result.receipt) }, 'Original update committed and was erased. Only its immutable receipt and revision metadata remain.');
            return;
        }
        const retired=this.#retirement(result.snapshot.metadata);
        if (retired) {
            this.#retireRevisionBodies(retired);
            this.#revision({ phase: r.receipt && r.phase === 'erased' ? 'erased' : 'unknown' }, 'A retired body was not restored. Inspect the original update for its current body availability.');
            return;
        }
        this.#revisionBaseline = canonicalJson(result.snapshot.definition);
        if (this.#revisionEditorSelection === this.#editorSelection){
            this.#origins.add(result.snapshot.metadata.contentHash);
            this.#rememberLogicalOrigin(result.snapshot.metadata);
        }
        const head = r.head && r.head.metadata.packageId === result.receipt.targetId && r.head.metadata.revision > result.receipt.metadata.revision ? r.head : { metadata: result.receipt.metadata, headOperationId: result.receipt.operationId, snapshot: result.snapshot };
        this.#revision({ phase: 'saved', baseline: frozen(result.receipt.metadata), snapshot: frozen(result.snapshot), receipt: frozen(result.receipt), head: frozen(head) }, `Original update committed revision ${result.receipt.metadata.revision}. Later local edits were retained; local cues remain unsaved.`);
    }
    async recoverUpdate(reference?: UpdateReference): Promise<void> {
        const r = this.#state.revision;
        if (r.phase === 'saving' || this.#state.phase === 'saving' || r.phase === 'disposed' || this.#reading() || this.#state.phase === 'disposed')
            return;
        let original = reference ?? r.original;
        if (!original || !/^de_package_[0-9a-hjkmnp-tv-z]{26}$/.test(original.packageId) || !/^[A-Za-z0-9_-]{16,128}$/.test(original.idempotencyKey) || !/^sha256:[0-9a-f]{64}$/.test(original.requestFingerprint) || (original.ifMatch !== undefined && !/^"de-draft-[A-Za-z0-9_-]{43}"$/.test(original.ifMatch)))
            return;
        const sameReference = !!r.original && r.original.packageId === original.packageId && r.original.idempotencyKey === original.idempotencyKey && r.original.requestFingerprint === original.requestFingerprint;
        if (sameReference) {
            if (reference?.ifMatch && r.original?.ifMatch && reference.ifMatch !== r.original.ifMatch)
                return;
            original = r.original!;
        }
        if (reference && r.original && r.phase === 'unknown' && !sameReference)
            return;
        let binding: SessionBinding;
        try {
            binding = this.#capture();
        }
        catch {
            return;
        }
        if (reference && !sameReference) {
            this.#inspectionPhase=this.#state.revision.phase;
            this.#revisionRequest = null;
            this.#revisionPrevious = null;
            this.#revisionHash = null;
            this.#revisionLocale = null;
            this.#revisionEditorSelection = -1;
            this.#revision({ original: frozen(reference), receipt: null, phase: 'unknown' });
        }
        this.#revision({ reading: true });
        try {
            const result = await this.#api.readContentDraftUpdate({ packageId: original.packageId, idempotencyKey: original.idempotencyKey, requestFingerprint: original.requestFingerprint });
            if (this.#current(binding))
                await this.#acceptUpdate(result, original, binding);
        }
        catch (error) {
            if (this.#current(binding))
                this.#revision({}, `${userError(error)} The original update was not replayed.`);
        }
        finally {
            if (this.#current(binding))
                this.#revision({ reading: false });
        }
    }
}
