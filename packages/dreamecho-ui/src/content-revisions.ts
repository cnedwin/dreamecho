import type { ContentRevisionMetadata, ContentRevisionSnapshot, ContentDraftHead, ContentDraftUpdateReadResult, ContentDraftUpdateReadQuery, UpdateContentDraftRequest } from '../../dreamecho-sdk-typescript/generated/types.ts';
import { canonicalJson, contentDraftUpdateFingerprint, jsonFingerprint } from './fingerprint.ts';
import { draftEntityTag, validateDraftDefinition } from './content-drafts.ts';
const suffix = '[0-9a-hjkmnp-tv-z]{26}';
const hash = /^sha256:[0-9a-f]{64}$/;
const tag = /^"de-draft-[A-Za-z0-9_-]{43}"$/;
const key = /^[A-Za-z0-9_-]{16,128}$/;
const fields = ['packageId', 'draftId', 'revision', 'contentHash', 'etag', 'locale'];
type Json = Record<string, unknown>;
function invalid(): never { throw Error('Invalid private revision proof'); }
function closed(value: unknown, keys: readonly string[]): Json { if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype)
    invalid(); const object = value as Json; if (Object.keys(object).length !== keys.length || keys.some(k => !Object.hasOwn(object, k)))
    invalid(); return object; }
function id(value: unknown, kind: string): value is string { return typeof value === 'string' && new RegExp(`^de_${kind}_${suffix}$`).test(value); }
function time(value: unknown): boolean { return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$/.test(value) && Number.isFinite(Date.parse(value)); }
export function positiveRevision(value: unknown): value is number { return typeof value === 'number' && Number.isSafeInteger(value) && value >= 1; }
export async function decodeRevisionMetadata(value: unknown): Promise<ContentRevisionMetadata> {
    const m = closed(value, fields);
    if (!id(m.packageId, 'package') || !id(m.draftId, 'draft') || !positiveRevision(m.revision) || typeof m.contentHash !== 'string' || !hash.test(m.contentHash) || typeof m.etag !== 'string' || !tag.test(m.etag) || typeof m.locale !== 'string' || m.locale.length > 35 || !/^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$/.test(m.locale))
        invalid();
    if (m.etag !== await draftEntityTag(m as ContentRevisionMetadata))
        invalid();
    return structuredClone(m) as ContentRevisionMetadata;
}
export async function decodeRevisionSnapshot(value: unknown): Promise<ContentRevisionSnapshot> {
    if (!value || typeof value !== 'object')
        invalid();
    if ((value as Json).availability === 'available') {
        const s = closed(value, ['availability', 'metadata', 'definition']);
        const metadata = await decodeRevisionMetadata(s.metadata);
        const definition = validateDraftDefinition(s.definition);
        if (await jsonFingerprint(definition) !== metadata.contentHash)
            invalid();
        return structuredClone({ ...s, metadata }) as ContentRevisionSnapshot;
    }
    const s = closed(value, ['availability', 'erasureScope', 'metadata', 'erasedAt']);
    if (s.availability !== 'erased' || (s.erasureScope !== 'logical_revision' && s.erasureScope !== 'owner_body_hash') || !time(s.erasedAt))
        invalid();
    const metadata = await decodeRevisionMetadata(s.metadata);
    return structuredClone({ ...s, metadata }) as ContentRevisionSnapshot;
}
export async function decodeDraftHead(value: unknown, packageId?: string): Promise<ContentDraftHead> {
    const h = closed(value, ['metadata', 'headOperationId', 'snapshot']);
    const metadata = await decodeRevisionMetadata(h.metadata);
    const snapshot = await decodeRevisionSnapshot(h.snapshot);
    if (!id(h.headOperationId, 'operation') || canonicalJson(metadata) !== canonicalJson(snapshot.metadata) || (packageId && metadata.packageId !== packageId))
        invalid();
    return structuredClone({ ...h, metadata, snapshot }) as ContentDraftHead;
}
export type OriginalUpdate = ContentDraftUpdateReadQuery & Readonly<{
    ifMatch?: string;
    request?: UpdateContentDraftRequest;
}>;
export async function decodeDraftUpdate(value: unknown, original?: OriginalUpdate): Promise<ContentDraftUpdateReadResult> {
    if (!value || typeof value !== 'object')
        invalid();
    if ((value as Json).kind === 'not_located') {
        const n = closed(value, ['kind', 'resultIsNoncommitProof']);
        if (n.resultIsNoncommitProof !== false)
            invalid();
        return { kind: 'not_located', resultIsNoncommitProof: false };
    }
    const result = closed(value, ['kind', 'receipt', 'snapshot']);
    if (result.kind !== 'located')
        invalid();
    const receipt = closed(result.receipt, ['operationId', 'operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'previousMetadata', 'metadata', 'createdAt']);
    const previous = await decodeRevisionMetadata(receipt.previousMetadata);
    const metadata = await decodeRevisionMetadata(receipt.metadata);
    const snapshot = await decodeRevisionSnapshot(result.snapshot);
    if (!id(receipt.operationId, 'operation') || receipt.operationType !== 'package.update' || receipt.targetId !== metadata.packageId || typeof receipt.idempotencyKey !== 'string' || !key.test(receipt.idempotencyKey) || typeof receipt.requestFingerprint !== 'string' || !hash.test(receipt.requestFingerprint) || !time(receipt.createdAt) || previous.packageId !== metadata.packageId || previous.draftId !== metadata.draftId || previous.revision >= Number.MAX_SAFE_INTEGER || metadata.revision !== previous.revision + 1 || canonicalJson(metadata) !== canonicalJson(snapshot.metadata))
        invalid();
    if (original && (receipt.targetId !== original.packageId || receipt.idempotencyKey !== original.idempotencyKey || receipt.requestFingerprint !== original.requestFingerprint || (original.ifMatch && previous.etag !== original.ifMatch)))
        invalid();
    if (snapshot.availability === 'available' && await contentDraftUpdateFingerprint(metadata.packageId, previous.etag, { definition: snapshot.definition, locale: metadata.locale }) !== receipt.requestFingerprint)
        invalid();
    if (original?.request && (metadata.contentHash !== await jsonFingerprint(original.request.definition) || metadata.locale !== original.request.locale || await contentDraftUpdateFingerprint(metadata.packageId, original.ifMatch ?? previous.etag, original.request) !== receipt.requestFingerprint))
        invalid();
    return structuredClone({ ...result, receipt: { ...receipt, previousMetadata: previous, metadata }, snapshot }) as ContentDraftUpdateReadResult;
}
