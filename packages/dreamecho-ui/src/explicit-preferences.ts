import { canonicalJson, jsonFingerprint, explicitPreferenceSettingFingerprint, profileCorrectionFingerprint, explicitPreferenceForgetFingerprint } from './fingerprint.ts';
import type { SourceRef, CurrentProfiles, ExplicitPreferenceCommandReceipt, ExplicitPreferenceCommandReadQuery, ExplicitPreferenceCommandReadResult, ExplicitPreferenceSettingRequest, ProfileCorrectionRequest, ExplicitPreferenceForgetRequest, ExplicitPreferenceSourceReadQuery, ExplicitPreferenceSourceReadResult } from '../../dreamecho-sdk-typescript/generated/types.ts';
type JSONRecord = Record<string, unknown>;
const governanceFields = ['scopeRevision', 'sourceEpoch', 'deletionEpoch', 'suppressionEpoch', 'purposeControlRevision', 'permissionRevision'];
function invalid(): never { throw Error('Invalid account preference proof.'); }
function closed(value: unknown, fields: readonly string[]): JSONRecord {
    if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype)
        invalid();
    const record = value as JSONRecord;
    if (Object.keys(record).length !== fields.length || fields.some(field => !Object.hasOwn(record, field)))
        invalid();
    return record;
}
function counter(value: unknown): value is number { return Number.isSafeInteger(value) && Number(value) >= 0; }
function governance(value: unknown): void {
    const revision = closed(value, governanceFields);
    if (governanceFields.some(field => !counter(revision[field])))
        invalid();
}
function same(left: unknown, right: unknown): boolean { return canonicalJson(left) === canonicalJson(right); }
function typed(value: unknown, kind: string): value is string { return typeof value === 'string' && new RegExp(`^de_${kind}_[0-9a-hjkmnp-tv-z]{26}$`).test(value); }
function timestamp(value: unknown): value is string {
    if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$/.test(value))
        return false;
    const date = new Date(value);
    return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 19) === value.slice(0, 19);
}
function watermark(value: unknown, revision: number, currentGovernance: unknown): void {
    const mark = closed(value, ['sourceSequence', 'profileRevision', 'governanceRevision', 'cutoffAt']);
    if (!counter(mark.sourceSequence) || mark.profileRevision !== revision || !same(mark.governanceRevision, currentGovernance) || !timestamp(mark.cutoffAt))
        invalid();
}
export async function explicitAddressSourceHash(value: string): Promise<string> {
    validateExplicitAddress(value);
    const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value));
    return `sha256:${Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('')}`;
}
export function validateExplicitPreferenceSourceRef(value: unknown): SourceRef {
    const source = closed(value, ['sourceId', 'sourceRevision', 'contentHash', 'governanceRevision']);
    if (typeof source.sourceId !== 'string' || !/^de_source_[0-9a-hjkmnp-tv-z]{26}$/.test(source.sourceId) || !counter(source.sourceRevision) || source.sourceRevision === 0 || typeof source.contentHash !== 'string' || !/^sha256:[a-f0-9]{64}$/.test(source.contentHash))
        invalid();
    governance(source.governanceRevision);
    return value as SourceRef;
}
/** An explicit account setting remains exact text; it is never an inferred identity. */
export function validateExplicitAddress(value: unknown): string {
    if (typeof value !== 'string' || [...value].length < 1 || [...value].length > 80 || new TextEncoder().encode(value).byteLength > 320 || /[\u0000-\u001f\u007f]/u.test(value) || /^[\u0009-\u000d\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]+$/u.test(value))
        throw Error('Use a name between 1 and 80 characters.');
    canonicalJson(value); // Reject unpaired UTF-16 surrogates before hashing or sending.
    return value;
}
/** This decoder admits only the implemented explicit account-address view. */
export async function decodeCurrentExplicitPreferences(value: unknown, principalId: string): Promise<CurrentProfiles> {
    value = structuredClone(value);
    const current = closed(value, ['availability', 'views', 'profileRevision', 'watermark', 'governanceRevision']);
    if (!counter(current.profileRevision) || !Array.isArray(current.views))
        invalid();
    governance(current.governanceRevision);
    watermark(current.watermark, current.profileRevision, current.governanceRevision);
    if (current.availability === 'not_initialized') {
        const mark = current.watermark as JSONRecord;
        if (current.profileRevision !== 0 || current.views.length !== 0 || mark.sourceSequence !== 0 || governanceFields.some(field => (current.governanceRevision as JSONRecord)[field] !== 0))
            invalid();
        return value as CurrentProfiles;
    }
    if (!['available', 'cleared'].includes(String(current.availability)) || current.profileRevision === 0 || current.views.length !== 1)
        invalid();
    const clock = current.governanceRevision as JSONRecord;
    const sequence = (current.watermark as JSONRecord).sourceSequence as number;
    const cleared = current.availability === 'cleared';
    const forgotten = current.profileRevision - sequence;
    if (sequence < 1 || forgotten < (cleared ? 1 : 0) || forgotten > sequence - (cleared ? 0 : 1) || clock.scopeRevision !== current.profileRevision || clock.sourceEpoch !== current.profileRevision || clock.deletionEpoch !== sequence - (cleared ? 0 : 1) || clock.suppressionEpoch !== sequence - (cleared ? 0 : 1) || clock.purposeControlRevision !== 0 || clock.permissionRevision !== 0)
        invalid();
    const view = closed(current.views[0], ['kind', 'profileId', 'tenantId', 'principalId', 'profileRevision', 'facts', 'sourceManifest', 'watermark', 'governanceRevision']);
    if (view.kind !== 'user_preference' || !typed(view.profileId, 'profile') || !typed(view.tenantId, 'tenant') || view.principalId !== principalId || !typed(principalId, 'principal') || view.profileRevision !== current.profileRevision || !same(view.watermark, current.watermark) || !same(view.governanceRevision, current.governanceRevision) || !Array.isArray(view.facts) || view.facts.length !== (cleared ? 0 : 1))
        invalid();
    if (cleared) {
        const manifest = closed(view.sourceManifest, ['manifestHash', 'sources', 'governanceRevision']);
        if (!same(manifest.sources, []) || !same(manifest.governanceRevision, current.governanceRevision) || manifest.manifestHash !== await jsonFingerprint({ sources: [], governanceRevision: current.governanceRevision }))
            invalid();
        return value as CurrentProfiles;
    }
    const fact = closed(view.facts[0], ['factId', 'subjectKind', 'subjectId', 'scope', 'facet', 'value', 'evidenceStatus', 'sourceRefs', 'sourceRevision', 'validPeriod', 'recordedAt', 'purpose', 'visibility', 'supportingEvidence', 'counterEvidence', 'revision', 'deletionEpoch', 'lifecycle', 'governanceRevision']);
    const address = closed(fact.value, ['kind', 'text']);
    if (address.kind !== 'text')
        invalid();
    const name = validateExplicitAddress(address.text);
    if (!typed(fact.factId, 'fact') || fact.subjectKind !== 'real_user' || fact.subjectId !== principalId || fact.facet !== 'address' || fact.evidenceStatus !== 'explicit' || fact.sourceRevision !== 1 || fact.revision !== 1 || fact.purpose !== 'profile_personalization' || fact.lifecycle !== 'active' || !timestamp(fact.recordedAt) || !Array.isArray(fact.sourceRefs) || fact.sourceRefs.length !== 1 || !Array.isArray(fact.supportingEvidence) || fact.supportingEvidence.length !== 0 || !Array.isArray(fact.counterEvidence) || fact.counterEvidence.length !== 0 || !same(fact.governanceRevision, current.governanceRevision) || fact.deletionEpoch !== (current.governanceRevision as JSONRecord).deletionEpoch)
        invalid();
    const source = validateExplicitPreferenceSourceRef(fact.sourceRefs[0]);
    if (source.sourceRevision !== 1 || !same(source.governanceRevision, current.governanceRevision) || source.contentHash !== await explicitAddressSourceHash(name))
        invalid();
    const read = closed(fact.scope, ['kind', 'tenantId', 'principalId', 'purpose', 'permissions', 'governanceRevision']);
    if (read.kind !== 'principal' || read.tenantId !== view.tenantId || read.principalId !== principalId || read.purpose !== 'profile_personalization' || !same(read.permissions, ['metadata.read', 'private_body.read']) || !same(read.governanceRevision, current.governanceRevision))
        invalid();
    const audience = closed(fact.visibility, ['kind', 'tenantId', 'principalId', 'audienceRevision']);
    if (audience.kind !== 'principal_only' || audience.tenantId !== view.tenantId || audience.principalId !== principalId || audience.audienceRevision !== current.profileRevision || (current.watermark as JSONRecord).cutoffAt !== fact.recordedAt)
        invalid();
    if (!fact.validPeriod || typeof fact.validPeriod !== 'object' || Array.isArray(fact.validPeriod))
        invalid();
    const period = fact.validPeriod as JSONRecord;
    if (!same(Object.keys(period).sort(), Object.hasOwn(period, 'endsAt') ? ['endsAt', 'startsAt'] : ['startsAt']) || !timestamp(period.startsAt) || Date.parse(period.startsAt) !== Date.parse(fact.recordedAt as string) || (Object.hasOwn(period, 'endsAt') && (!timestamp(period.endsAt) || Date.parse(period.endsAt) <= Date.parse(period.startsAt))))
        invalid();
    const manifest = closed(view.sourceManifest, ['manifestHash', 'sources', 'governanceRevision']);
    if (!same(manifest.sources, [source]) || !same(manifest.governanceRevision, current.governanceRevision) || manifest.manifestHash !== await jsonFingerprint({ sources: [source], governanceRevision: current.governanceRevision }))
        invalid();
    return value as CurrentProfiles;
}
export function validateExplicitPreferenceCommandQuery(value: unknown): ExplicitPreferenceCommandReadQuery {
    const query = closed(value, ['operationType', 'idempotencyKey', 'requestFingerprint']);
    if (!['profile.preference.set', 'profile.correct', 'profile.preference.forget'].includes(String(query.operationType)) || typeof query.idempotencyKey !== 'string' || !/^[A-Za-z0-9_-]{16,128}$/.test(query.idempotencyKey) || typeof query.requestFingerprint !== 'string' || !/^sha256:[a-f0-9]{64}$/.test(query.requestFingerprint))
        invalid();
    return value as ExplicitPreferenceCommandReadQuery;
}
export async function decodeExplicitPreferenceReceipt(value: unknown, original: ExplicitPreferenceCommandReadQuery, request?: ExplicitPreferenceSettingRequest | ProfileCorrectionRequest | ExplicitPreferenceForgetRequest): Promise<ExplicitPreferenceCommandReceipt> {
    value = structuredClone(value);
    original = structuredClone(original);
    request = request ? structuredClone(request) : undefined;
    validateExplicitPreferenceCommandQuery(original);
    const forgetting = original.operationType === 'profile.preference.forget';
    const receipt = closed(value, ['operationId', 'operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'previousProfileRevision', 'profileRevision', ...(forgetting ? ['erasedFactId', 'erasedSourceId', 'erasedSourceRevision', 'suppressionId'] : ['factId', 'sourceId', 'sourceRevision', 'supersededFactIds', 'suppressionIds']), 'createdAt']);
    if (!typed(receipt.operationId, 'operation') || receipt.operationType !== original.operationType || receipt.targetId !== 'current-user-preferences' || receipt.idempotencyKey !== original.idempotencyKey || receipt.requestFingerprint !== original.requestFingerprint || !counter(receipt.previousProfileRevision) || !counter(receipt.profileRevision) || receipt.profileRevision !== receipt.previousProfileRevision + 1 || !timestamp(receipt.createdAt))
        invalid();
    if (forgetting) {
        if (receipt.previousProfileRevision === 0 || !typed(receipt.erasedFactId, 'fact') || !typed(receipt.erasedSourceId, 'source') || receipt.erasedSourceRevision !== 1 || !typed(receipt.suppressionId, 'suppression'))
            invalid();
    }
    else if (!typed(receipt.factId, 'fact') || !typed(receipt.sourceId, 'source') || receipt.sourceRevision !== 1 || !Array.isArray(receipt.supersededFactIds) || !Array.isArray(receipt.suppressionIds) || receipt.supersededFactIds.length !== receipt.suppressionIds.length || receipt.supersededFactIds.length > 1 || (receipt.previousProfileRevision === 0 && receipt.supersededFactIds.length !== 0) || receipt.supersededFactIds.some(id => !typed(id, 'fact') || id === receipt.factId) || receipt.suppressionIds.some(id => !typed(id, 'suppression')) || (receipt.operationType === 'profile.correct' && (receipt.previousProfileRevision === 0 || receipt.supersededFactIds.length !== 1))) {
        invalid();
    }
    if (request) {
        const correction = 'replacementValue' in request;
        const forget = !correction && !('value' in request);
        const fingerprint = 'replacementValue' in request ? await profileCorrectionFingerprint(request) : 'value' in request ? await explicitPreferenceSettingFingerprint(request) : await explicitPreferenceForgetFingerprint(request);
        if (receipt.previousProfileRevision !== request.expectedProfileRevision || fingerprint !== receipt.requestFingerprint || receipt.operationType !== (correction ? 'profile.correct' : forget ? 'profile.preference.forget' : 'profile.preference.set') || ('replacementValue' in request && (receipt.supersededFactIds as string[])[0] !== request.factId) || (!('replacementValue' in request) && 'factId' in request && receipt.erasedFactId !== request.factId))
            invalid();
    }
    return value as ExplicitPreferenceCommandReceipt;
}
export async function decodeExplicitPreferenceCommand(value: unknown, original: ExplicitPreferenceCommandReadQuery): Promise<ExplicitPreferenceCommandReadResult> {
    value = structuredClone(value);
    original = structuredClone(original);
    validateExplicitPreferenceCommandQuery(original);
    if (!value || typeof value !== 'object' || Array.isArray(value))
        invalid();
    const kind = (value as JSONRecord).kind;
    if (kind === 'not_located') {
        const result = closed(value, ['kind', 'resultIsNoncommitProof']);
        if (result.resultIsNoncommitProof !== false)
            invalid();
    }
    else {
        const result = closed(value, ['kind', 'receipt']);
        if (kind !== 'located')
            invalid();
        await decodeExplicitPreferenceReceipt(result.receipt, original);
    }
    return value as ExplicitPreferenceCommandReadResult;
}
export async function decodeExplicitPreferenceSource(value: unknown, query: ExplicitPreferenceSourceReadQuery): Promise<ExplicitPreferenceSourceReadResult> {
    value = structuredClone(value);
    query = structuredClone(query);
    const request = closed(query, ['factId', 'source']);
    if (!typed(request.factId, 'fact'))
        invalid();
    const ref = validateExplicitPreferenceSourceRef(request.source);
    if (!value || typeof value !== 'object' || Array.isArray(value))
        invalid();
    if ((value as JSONRecord).kind === 'unavailable') {
        const unavailable = closed(value, ['kind', 'reason', 'factId', 'sourceId']);
        if (unavailable.reason !== 'not_available' || unavailable.factId !== query.factId || unavailable.sourceId !== ref.sourceId)
            invalid();
        return value as ExplicitPreferenceSourceReadResult;
    }
    const available = closed(value, ['kind', 'factId', 'source', 'sourceKind', 'recordedAt', 'facet', 'value']);
    const address = closed(available.value, ['kind', 'text']);
    if (available.kind !== 'available' || available.factId !== query.factId || !same(available.source, ref) || available.sourceKind !== 'explicit_setting' || !timestamp(available.recordedAt) || available.facet !== 'address' || address.kind !== 'text' || await explicitAddressSourceHash(validateExplicitAddress(address.text)) !== ref.contentHash)
        invalid();
    return value as ExplicitPreferenceSourceReadResult;
}
