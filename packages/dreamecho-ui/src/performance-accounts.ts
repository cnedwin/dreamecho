import type {
  CustomerPerformanceCatalogDefinitionV1, CustomerPerformanceCatalogV1,
  CustomerPerformanceAccountStateV1, PerformancePreferenceDefinitionV1,
  PerformancePreferenceMetadataV1, PerformancePreferenceSnapshotV1,
  ReplacePerformancePreferencesRequest, PerformancePreferenceWriteResultV1,
  PerformancePreferenceOriginalReadQueryV1, PerformancePreferenceOriginalReadResultV1,
  GrantAccountEntitlementRequest, RevokeAccountEntitlementRequest,
  AccountEntitlementWriteResultV1, AccountEntitlementOriginalReadQueryV1,
  AccountEntitlementOriginalReadResultV1, PerformanceAccountIssuerContextV1,
} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {canonicalJson, jsonFingerprint, performancePolicyEntityTag} from './fingerprint.ts';
import {parsePerformancePolicyJson} from './performance-policy-json.ts';

export const customerPerformanceCapabilities = [
  'chat_text', 'chat_tts', 'story_image', 'story_video', 'ugc_text', 'ugc_tags',
  'ugc_image', 'ugc_video', 'voice_clone',
] as const;
export const customerPerformanceModes = ['quick_chat', 'deep_story', 'soul_mate'] as const;
export const performanceAccountSlots: ReadonlyArray<readonly [string, string | null]> = Object.freeze([
  ...customerPerformanceModes.flatMap(mode => [['chat_text', mode], ['chat_tts', mode]] as const),
  ...customerPerformanceCapabilities.slice(2).map(capability => [capability, null] as const),
].map(slot => Object.freeze(slot)));

export interface PerformanceAccountApi {
  getCustomerPerformanceCatalog(): Promise<CustomerPerformanceCatalogV1>;
  getCustomerPerformanceAccountState(): Promise<CustomerPerformanceAccountStateV1>;
  replacePerformancePreferences(request: ReplacePerformancePreferencesRequest, key: string, ifMatch: string): Promise<PerformancePreferenceWriteResultV1>;
  readOriginalPerformancePreferenceOperation(query: PerformancePreferenceOriginalReadQueryV1): Promise<PerformancePreferenceOriginalReadResultV1>;
  grantAccountEntitlement(request: GrantAccountEntitlementRequest, key: string, ifMatch: string): Promise<AccountEntitlementWriteResultV1>;
  revokeAccountEntitlement(periodId: string, request: RevokeAccountEntitlementRequest, key: string): Promise<AccountEntitlementWriteResultV1>;
  readOriginalAccountEntitlementOperation(query: AccountEntitlementOriginalReadQueryV1): Promise<AccountEntitlementOriginalReadResultV1>;
  getPerformanceAccountIssuerContext(): Promise<PerformanceAccountIssuerContextV1>;
}

type Obj = Record<string, unknown>;
const encoder = new TextEncoder();
function invalid(): never { throw new Error('Invalid DreamEcho performance account proof'); }
function closed(value: unknown, fields: readonly string[]): Obj {
  if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype) invalid();
  const object = value as Obj;
  if (Object.keys(object).length !== fields.length || fields.some(field => !Object.hasOwn(object, field))) invalid();
  return object;
}

/** Bound object traversal before canonicalization, including direct codec callers. */
function detached<T>(value: T, limit = 1048576): T {
  let nodes = 0;
  const ancestors = new Set<object>();
  function visit(item: unknown, depth: number): void {
    if (++nodes > 100000 || depth > 24) invalid();
    if (item === null || typeof item !== 'object') return;
    if (ancestors.has(item)) invalid();
    ancestors.add(item);
    try {
      const descriptors = Object.getOwnPropertyDescriptors(item);
      if (Object.getOwnPropertySymbols(item).length || Object.values(descriptors).some(descriptor => descriptor.get || descriptor.set)) invalid();
      if (Array.isArray(item)) {
        if (Object.keys(item).length !== item.length) invalid();
        for (let i = 0; i < item.length; i++) {
          if (!Object.hasOwn(item, i)) invalid();
          visit(item[i], depth + 1);
        }
      } else {
        if (Object.getPrototypeOf(item) !== Object.prototype) invalid();
        for (const name of Object.keys(item)) visit((item as Obj)[name], depth + 1);
      }
    } finally { ancestors.delete(item); }
  }
  visit(value, 0);
  const raw = canonicalJson(value);
  if (encoder.encode(raw).length > limit) invalid();
  return JSON.parse(raw) as T;
}
function text(value: unknown, min: number, max: number, nonblank = false): value is string {
  if (typeof value !== 'string' || /[\u0000-\u001f\u007f]/.test(value)) return false;
  const size = [...value].length;
  return size >= min && size <= max && (!nonblank || !/^[\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]*$/.test(value));
}
function key(value: unknown): value is string { return text(value, 1, 64) && /^[a-z][a-z0-9_]*$/.test(value); }
function uint(value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): value is number { return typeof value === 'number' && Number.isSafeInteger(value) && value >= min && value <= max; }
function choice(value: unknown, choices: readonly string[]): value is string { return typeof value === 'string' && choices.includes(value); }
function typedId(value: unknown, kind: string): value is string {
  const prefix = 'de_' + kind + '_';
  return typeof value === 'string' && value.length === prefix.length + 26 && new RegExp('^' + prefix + '[0-9a-hjkmnp-tv-z]{26}$').test(value);
}
function hash(value: unknown): value is string { return typeof value === 'string' && value.length === 71 && /^sha256:[0-9a-f]{64}$/.test(value); }
function units(value: unknown): value is string { return typeof value === 'string' && /^(0|[1-9][0-9]{0,17})$(?![\s\S])/.test(value); }
function tag(value: unknown, prefix: string): value is string { return typeof value === 'string' && value.length === prefix.length + 67 && value.startsWith('"' + prefix + '-') && /^[0-9a-f]{64}"$(?![\s\S])/.test(value.slice(prefix.length + 2)); }
function idempotencyKey(value: unknown): value is string { return typeof value === 'string' && /^[A-Za-z0-9_-]{16,128}$(?![\s\S])/.test(value); }
function label(value: unknown): void { const body = closed(value, ['en', 'zh']); if (!text(body.en, 1, 120, true) || !text(body.zh, 1, 120, true)) invalid(); }
function array(value: unknown, max: number, min = 0): unknown[] { if (!Array.isArray(value) || value.length < min || value.length > max) invalid(); return value; }
function keyList(value: unknown, max: number, predicate: (value: unknown) => boolean = key, min = 0): string[] {
  const rows = array(value, max, min);
  if (!rows.every(predicate) || new Set(rows).size !== rows.length) invalid();
  return rows as string[];
}
function modeList(value: unknown, min = 0): string[] { return keyList(value, 3, item => choice(item, customerPerformanceModes), min); }
function same(a: unknown, b: unknown): boolean { return canonicalJson(a) === canonicalJson(b); }
function timestamp(value: unknown): value is string {
  if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$(?![\s\S])/.test(value)) return false;
  const year = Number(value.slice(0, 4)), month = Number(value.slice(5, 7)), day = Number(value.slice(8, 10));
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1]! && Number(value.slice(11, 13)) <= 23 && Number(value.slice(14, 16)) <= 59 && Number(value.slice(17, 19)) <= 59;
}
function timeKey(value: string): string { return value.slice(0, 19) + (value.slice(19, -1).slice(1) || '').padEnd(9, '0'); }
function compareTime(a: string, b: string): number { const left = timeKey(a), right = timeKey(b); return left < right ? -1 : left > right ? 1 : 0; }
function price(value: unknown): void {
  const body = closed(value, ['currency', 'minorUnits', 'billingInterval']);
  if (!text(body.currency, 3, 3) || !/^[A-Z]{3}$/.test(body.currency) || !units(body.minorUnits) || body.billingInterval !== 'month') invalid();
}
function availability(value: unknown): void { const body = closed(value, ['execution', 'payments', 'quotaEnforcement']); if (Object.values(body).some(value => value !== 'not_configured')) invalid(); }
function catalogRows(value: unknown, max: number, fields: readonly string[]): Obj[] {
  const seen = new Set<string>();
  return array(value, max).map(value => { const row = closed(value, fields); if (!key(row.key) || seen.has(row.key)) invalid(); seen.add(row.key); return row; });
}

function catalogDefinition(value: unknown): CustomerPerformanceCatalogDefinitionV1 {
  if (!value || typeof value !== 'object') invalid();
  if ((value as Obj).kind === 'not_configured') {
    const body = closed(value, ['kind', 'schemaVersion', 'availability']);
    if (body.schemaVersion !== '1') invalid();
    availability(body.availability);
    return body as unknown as CustomerPerformanceCatalogDefinitionV1;
  }
  const body = closed(value, ['kind', 'schemaVersion', 'modes', 'offers', 'subscriptions', 'availability']);
  if (body.kind !== 'configured' || body.schemaVersion !== '1') invalid();
  availability(body.availability);
  const offers = catalogRows(body.offers, 128, ['key', 'capability', 'label', 'fixedDiamondUnits', 'requiredModeKeys']);
  for (const offer of offers) {
    label(offer.label);
    if (!choice(offer.capability, customerPerformanceCapabilities) || !units(offer.fixedDiamondUnits)) invalid();
    modeList(offer.requiredModeKeys);
  }
  const offerMap = new Map(offers.map(offer => [offer.key, offer]));
  const modes = catalogRows(body.modes, 3, ['key', 'label', 'enabled', 'defaultTextOfferKey', 'defaultTtsOfferKey', 'textOfferKeys', 'ttsOfferKeys']);
  if (modes.length !== 3) invalid();
  for (const [index, mode] of modes.entries()) {
    if (mode.key !== customerPerformanceModes[index] || typeof mode.enabled !== 'boolean') invalid();
    label(mode.label);
    for (const [listField, defaultField, capability] of [['textOfferKeys', 'defaultTextOfferKey', 'chat_text'], ['ttsOfferKeys', 'defaultTtsOfferKey', 'chat_tts']] as const) {
      const list = keyList(mode[listField], 16);
      for (const key of list) if (offerMap.get(key)?.capability !== capability) invalid();
      const defaultKey = mode[defaultField];
      if (defaultKey !== null) {
        if (!key(defaultKey) || !mode.enabled || !list.includes(defaultKey)) invalid();
        const offer = offerMap.get(defaultKey)!;
        const required = offer.requiredModeKeys as string[];
        if (required.length && !required.includes(mode.key as string)) invalid();
      }
    }
  }
  for (const subscription of catalogRows(body.subscriptions, 32, ['key', 'label', 'grantedModeKeys', 'price'])) {
    label(subscription.label); modeList(subscription.grantedModeKeys, 1); price(subscription.price);
  }
  return body as unknown as CustomerPerformanceCatalogDefinitionV1;
}
export async function decodeCustomerPerformanceCatalog(value: unknown): Promise<CustomerPerformanceCatalogV1> {
  const body = closed(detached(value), ['definition', 'contentHash', 'etag']);
  const definition = catalogDefinition(body.definition);
  const contentHash = await jsonFingerprint(definition);
  if (body.contentHash !== contentHash || body.etag !== '"dreamecho-capability-catalog-' + contentHash.slice(7) + '"') invalid();
  return detached({definition, contentHash, etag: body.etag}) as CustomerPerformanceCatalogV1;
}

function slotIndex(capability: unknown, modeKey: unknown): number { return performanceAccountSlots.findIndex(([cap, mode]) => cap === capability && mode === modeKey); }
export function validatePerformancePreferenceDefinition(value: unknown): PerformancePreferenceDefinitionV1 {
  const body = closed(detached(value, 8192), ['schemaVersion', 'selectedModeKey', 'offerSelections']);
  if (body.schemaVersion !== '1' || (body.selectedModeKey !== null && !choice(body.selectedModeKey, customerPerformanceModes))) invalid();
  let previous = -1;
  for (const value of array(body.offerSelections, 13)) {
    const row = closed(value, ['capability', 'modeKey', 'offerKey']);
    const index = slotIndex(row.capability, row.modeKey);
    if (index <= previous || !key(row.offerKey)) invalid();
    previous = index;
  }
  return body as unknown as PerformancePreferenceDefinitionV1;
}
export function validateReplacePerformancePreferencesRequest(value: unknown): ReplacePerformancePreferencesRequest {
  const body = closed(detached(value, 16384), ['catalogTag', 'entitlementRevision', 'definition', 'ownerScopeHash']);
  if (!tag(body.catalogTag, 'dreamecho-capability-catalog') || !uint(body.entitlementRevision) || !hash(body.ownerScopeHash)) invalid();
  body.definition = validatePerformancePreferenceDefinition(body.definition);
  return body as unknown as ReplacePerformancePreferencesRequest;
}
export function validateGrantAccountEntitlementRequest(value: unknown): GrantAccountEntitlementRequest {
  const body = closed(detached(value, 4096), ['targetPrincipalId', 'subscriptionOfferKey', 'validFrom', 'validUntil', 'origin', 'issuerScopeHash']);
  if (!typedId(body.targetPrincipalId, 'principal') || !key(body.subscriptionOfferKey) || !timestamp(body.validFrom) || !timestamp(body.validUntil) || compareTime(body.validFrom, body.validUntil) >= 0 || !choice(body.origin, ['operations_grant', 'development_fixture']) || !hash(body.issuerScopeHash)) invalid();
  return body as unknown as GrantAccountEntitlementRequest;
}
export function validateRevokeAccountEntitlementRequest(value: unknown): RevokeAccountEntitlementRequest {
  const body = closed(detached(value, 4096), ['targetPrincipalId', 'reason', 'issuerScopeHash']);
  if (!typedId(body.targetPrincipalId, 'principal') || !choice(body.reason, ['support_request', 'fraud', 'operator_correction', 'development_reset']) || !hash(body.issuerScopeHash)) invalid();
  return body as unknown as RevokeAccountEntitlementRequest;
}
export function validatePerformancePreferenceOriginalQuery(value: unknown): PerformancePreferenceOriginalReadQueryV1 {
  const body = closed(detached(value, 4096), ['operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'ownerScopeHash']);
  if (body.operationType !== 'performance_preferences.replace' || body.targetId !== 'performance-preferences' || !idempotencyKey(body.idempotencyKey) || !hash(body.requestFingerprint) || !hash(body.ownerScopeHash)) invalid();
  return body as unknown as PerformancePreferenceOriginalReadQueryV1;
}
export function validateAccountEntitlementOriginalQuery(value: unknown): AccountEntitlementOriginalReadQueryV1 {
  const body = closed(detached(value, 4096), ['operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'issuerScopeHash']);
  if (!choice(body.operationType, ['entitlement.grant', 'entitlement.revoke']) || !idempotencyKey(body.idempotencyKey) || !hash(body.requestFingerprint) || !hash(body.issuerScopeHash)) invalid();
  if (body.operationType === 'entitlement.grant' ? body.targetId !== 'account-entitlement-grants' : !typedId(body.targetId, 'entitlement_period')) invalid();
  return body as unknown as AccountEntitlementOriginalReadQueryV1;
}

export function performanceAccountScopeHash(scope: Readonly<{tenantId: string; principalId: string; region: string}>): Promise<string> {
  const body = closed(detached(scope, 4096), ['tenantId', 'principalId', 'region']);
  // Pure fixed-string serializer, including the cross-language escape oracle.
  // Trusted subject admission and current role remain server responsibilities.
  if (Object.values(body).some(value => typeof value !== 'string')) invalid();
  return jsonFingerprint(body);
}
export function performancePreferenceFingerprint(ifMatch: string, request: ReplacePerformancePreferencesRequest): Promise<string> {
  if (!tag(ifMatch, 'dreamecho-performance-preferences')) invalid();
  return jsonFingerprint({ifMatch, kind: 'dreamecho.commerce.performance_preferences.replace.v1', request: validateReplacePerformancePreferencesRequest(request)});
}
export function accountEntitlementGrantFingerprint(ifMatch: string, request: GrantAccountEntitlementRequest): Promise<string> {
  if (!tag(ifMatch, 'dreamecho-performance-policy')) invalid();
  return jsonFingerprint({ifMatch, kind: 'dreamecho.commerce.entitlement.grant.v1', request: validateGrantAccountEntitlementRequest(request)});
}
export function accountEntitlementRevokeFingerprint(periodId: string, request: RevokeAccountEntitlementRequest): Promise<string> {
  if (!typedId(periodId, 'entitlement_period')) invalid();
  return jsonFingerprint({kind: 'dreamecho.commerce.entitlement.revoke.v1', periodId, request: validateRevokeAccountEntitlementRequest(request)});
}
export async function performancePreferenceEntityTag(metadata: Pick<PerformancePreferenceMetadataV1, 'contentHash' | 'ownerScopeHash' | 'principalId' | 'revision'>): Promise<string> {
  const source = detached(metadata);
  const {contentHash, ownerScopeHash, principalId, revision} = source;
  if (!hash(contentHash) || !hash(ownerScopeHash) || !typedId(principalId, 'principal') || !uint(revision)) invalid();
  return '"dreamecho-performance-preferences-' + (await jsonFingerprint({contentHash, ownerScopeHash, principalId, revision})).slice(7) + '"';
}
async function preferenceMetadata(value: unknown): Promise<PerformancePreferenceMetadataV1> {
  const body = closed(value, ['principalId', 'revision', 'contentHash', 'etag', 'updatedAt', 'ownerScopeHash']);
  if (!typedId(body.principalId, 'principal') || !uint(body.revision) || !hash(body.contentHash) || !hash(body.ownerScopeHash) || (body.revision === 0 ? body.updatedAt !== null : !timestamp(body.updatedAt))) invalid();
  const result = body as unknown as PerformancePreferenceMetadataV1;
  if (body.revision === 0 && body.contentHash !== await jsonFingerprint({schemaVersion: '1', selectedModeKey: null, offerSelections: []})) invalid();
  if (body.etag !== await performancePreferenceEntityTag(result)) invalid();
  return result;
}
async function preferenceSnapshot(value: unknown): Promise<PerformancePreferenceSnapshotV1> {
  const body = closed(value, ['metadata', 'definition']);
  const definition = validatePerformancePreferenceDefinition(body.definition), metadata = await preferenceMetadata(body.metadata);
  if (metadata.contentHash !== await jsonFingerprint(definition)) invalid();
  if (metadata.revision === 0 && !same(definition, {schemaVersion: '1', selectedModeKey: null, offerSelections: []})) invalid();
  return {metadata, definition};
}
export type PerformancePreferenceOriginalProof = PerformancePreferenceOriginalReadQueryV1 & Readonly<{principalId?: string; request?: ReplacePerformancePreferencesRequest; ifMatch?: string}>;
export async function decodePerformancePreferenceWrite(value: unknown, proof?: PerformancePreferenceOriginalProof): Promise<PerformancePreferenceWriteResultV1> {
  const source = detached(value), expected = proof === undefined ? undefined : detached(proof);
  const body = closed(source, ['kind', 'receipt', 'snapshot']);
  if (body.kind !== 'located') invalid();
  const receipt = closed(body.receipt, ['operationId', 'operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'previousMetadata', 'metadata', 'acceptedCatalogTag', 'acceptedEntitlementRevision', 'ownerScopeHash']);
  const query = validatePerformancePreferenceOriginalQuery(Object.fromEntries(['operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'ownerScopeHash'].map(key => [key, receipt[key]])));
  if (!typedId(receipt.operationId, 'operation') || !tag(receipt.acceptedCatalogTag, 'dreamecho-capability-catalog') || !uint(receipt.acceptedEntitlementRevision)) invalid();
  const previous = await preferenceMetadata(receipt.previousMetadata), metadata = await preferenceMetadata(receipt.metadata), snapshot = await preferenceSnapshot(body.snapshot);
  if (previous.revision === Number.MAX_SAFE_INTEGER || metadata.revision !== previous.revision + 1 || previous.principalId !== metadata.principalId || previous.ownerScopeHash !== query.ownerScopeHash || metadata.ownerScopeHash !== query.ownerScopeHash || !same(snapshot.metadata, metadata)) invalid();
  const request = validateReplacePerformancePreferencesRequest({catalogTag: receipt.acceptedCatalogTag, entitlementRevision: receipt.acceptedEntitlementRevision, definition: snapshot.definition, ownerScopeHash: query.ownerScopeHash});
  if (query.requestFingerprint !== await performancePreferenceFingerprint(previous.etag, request)) invalid();
  if (expected) {
    for (const field of Object.keys(query) as (keyof PerformancePreferenceOriginalReadQueryV1)[]) if (query[field] !== expected[field]) invalid();
    if (expected.principalId !== undefined && expected.principalId !== metadata.principalId) invalid();
    if (expected.ifMatch !== undefined && expected.ifMatch !== previous.etag) invalid();
    if (expected.request !== undefined && (!same(validateReplacePerformancePreferencesRequest(expected.request), request) || expected.ifMatch === undefined)) invalid();
  }
  return detached({kind: 'located', receipt: {...receipt, previousMetadata: previous, metadata}, snapshot}) as PerformancePreferenceWriteResultV1;
}
export async function decodePerformancePreferenceOriginal(value: unknown, query: PerformancePreferenceOriginalReadQueryV1, principalId?: string): Promise<PerformancePreferenceOriginalReadResultV1> {
  const original = validatePerformancePreferenceOriginalQuery(query), source = detached(value, 65536);
  if (source && typeof source === 'object' && (source as Obj).kind === 'not_located') { closed(source, ['kind']); return {kind: 'not_located'}; }
  return decodePerformancePreferenceWrite(source, {...original, ...(principalId === undefined ? {} : {principalId})});
}

function privateBenefits(value: unknown): Obj {
  const body = closed(value, ['schemaVersion', 'sourcePolicy', 'subscription', 'quotaPolicies']);
  if (body.schemaVersion !== '1') invalid();
  const source = closed(body.sourcePolicy, ['policyId', 'revision', 'contentHash']);
  if (!typedId(source.policyId, 'policy') || !uint(source.revision, 1) || !hash(source.contentHash)) invalid();
  const subscription = closed(body.subscription, ['key', 'label', 'enabled', 'grantedModeKeys', 'quotaPolicyKeys', 'price']);
  if (!key(subscription.key) || subscription.enabled !== true) invalid();
  label(subscription.label); modeList(subscription.grantedModeKeys, 1); price(subscription.price);
  const quotaKeys = keyList(subscription.quotaPolicyKeys, 32);
  const quotas = catalogRows(body.quotaPolicies, 32, ['key', 'capability', 'scope', 'modeKey', 'offerKey', 'dailyHardLimit', 'monthlyHardLimit', 'dailyFreeLimit', 'monthlyFreeLimit']);
  if (!same(quotaKeys, quotas.map(quota => quota.key))) invalid();
  const allCapabilities = [...customerPerformanceCapabilities, 'director_text', 'memory_extract', 'memory_consolidate', 'embedding', 'moderation'];
  for (const quota of quotas) {
    if (!choice(quota.capability, allCapabilities)) invalid();
    for (const field of ['dailyHardLimit', 'monthlyHardLimit', 'dailyFreeLimit', 'monthlyFreeLimit']) if (quota[field] !== null && !uint(quota[field], 0, 1000000000)) invalid();
    if (quota.scope === 'account_capability') { if (quota.modeKey !== null || quota.offerKey !== null) invalid(); }
    else if (quota.scope === 'account_mode') { if (!choice(quota.modeKey, customerPerformanceModes) || quota.offerKey !== null) invalid(); }
    else if (quota.scope === 'account_offer') { if (quota.modeKey !== null || !key(quota.offerKey)) invalid(); }
    else invalid();
  }
  return detached(body, 32768);
}
export type AccountEntitlementOriginalProof = AccountEntitlementOriginalReadQueryV1 & Readonly<{issuerPrincipalId?: string; ownerScopeHash?: string; request?: GrantAccountEntitlementRequest | RevokeAccountEntitlementRequest; ifMatch?: string}>;
export async function decodeAccountEntitlementWrite(value: unknown, proof?: AccountEntitlementOriginalProof): Promise<AccountEntitlementWriteResultV1> {
  const source = detached(value), expected = proof === undefined ? undefined : detached(proof);
  const body = closed(source, ['kind', 'receipt', 'event']);
  if (body.kind !== 'located') invalid();
  const receipt = closed(body.receipt, ['operationId', 'operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'issuerPrincipalId', 'targetPrincipalId', 'previousEntitlementRevision', 'metadata', 'issuerScopeHash', 'ownerScopeHash']);
  const query = validateAccountEntitlementOriginalQuery(Object.fromEntries(['operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'issuerScopeHash'].map(key => [key, receipt[key]])));
  if (!typedId(receipt.operationId, 'operation') || !typedId(receipt.issuerPrincipalId, 'principal') || !typedId(receipt.targetPrincipalId, 'principal') || !uint(receipt.previousEntitlementRevision) || receipt.previousEntitlementRevision === Number.MAX_SAFE_INTEGER || !hash(receipt.ownerScopeHash)) invalid();
  const metadata = closed(receipt.metadata, ['operationId', 'entitlementRevision', 'eventHash', 'etag']);
  if (metadata.operationId !== receipt.operationId || !uint(metadata.entitlementRevision, 1) || metadata.entitlementRevision !== receipt.previousEntitlementRevision + 1 || !hash(metadata.eventHash)) invalid();
  const grant = query.operationType === 'entitlement.grant';
  const event = closed(body.event, grant
    ? ['kind', 'periodId', 'targetPrincipalId', 'origin', 'validFrom', 'validUntil', 'benefits', 'benefitsHash', 'issuerPrincipalId', 'recordedAt', 'issuerScopeHash', 'ownerScopeHash']
    : ['kind', 'periodId', 'targetPrincipalId', 'effectiveAt', 'reason', 'issuerPrincipalId', 'recordedAt', 'issuerScopeHash', 'ownerScopeHash']);
  if (event.kind !== (grant ? 'grant' : 'revoke') || !typedId(event.periodId, 'entitlement_period') || event.targetPrincipalId !== receipt.targetPrincipalId || event.issuerPrincipalId !== receipt.issuerPrincipalId || event.issuerScopeHash !== query.issuerScopeHash || event.ownerScopeHash !== receipt.ownerScopeHash || !timestamp(event.recordedAt)) invalid();
  let reconstructed: GrantAccountEntitlementRequest | RevokeAccountEntitlementRequest;
  let sourceTag: string | undefined;
  if (grant) {
    const benefits = privateBenefits(event.benefits);
    if (event.benefitsHash !== await jsonFingerprint(benefits)) invalid();
    event.benefits = benefits;
    const subscription = benefits.subscription as Obj;
    reconstructed = validateGrantAccountEntitlementRequest({targetPrincipalId: event.targetPrincipalId, subscriptionOfferKey: subscription.key, validFrom: event.validFrom, validUntil: event.validUntil, origin: event.origin, issuerScopeHash: event.issuerScopeHash});
    sourceTag = await performancePolicyEntityTag(benefits.sourcePolicy as Parameters<typeof performancePolicyEntityTag>[0]);
    if (query.requestFingerprint !== await accountEntitlementGrantFingerprint(sourceTag, reconstructed)) invalid();
  } else {
    if (query.targetId !== event.periodId || !timestamp(event.effectiveAt) || event.effectiveAt !== event.recordedAt) invalid();
    reconstructed = validateRevokeAccountEntitlementRequest({targetPrincipalId: event.targetPrincipalId, reason: event.reason, issuerScopeHash: event.issuerScopeHash});
    if (query.requestFingerprint !== await accountEntitlementRevokeFingerprint(event.periodId, reconstructed)) invalid();
  }
  detached(event, 65536);
  if (metadata.eventHash !== await jsonFingerprint(event)) invalid();
  const entityTag = '"dreamecho-entitlement-event-' + (await jsonFingerprint({entitlementRevision: metadata.entitlementRevision, eventHash: metadata.eventHash, operationId: metadata.operationId})).slice(7) + '"';
  if (metadata.etag !== entityTag) invalid();
  if (expected) {
    for (const field of Object.keys(query) as (keyof AccountEntitlementOriginalReadQueryV1)[]) if (query[field] !== expected[field]) invalid();
    if (expected.issuerPrincipalId !== undefined && expected.issuerPrincipalId !== receipt.issuerPrincipalId) invalid();
    if (expected.ownerScopeHash !== undefined && expected.ownerScopeHash !== receipt.ownerScopeHash) invalid();
    if (expected.ifMatch !== undefined && expected.ifMatch !== sourceTag) invalid();
    if (expected.request !== undefined) {
      const request = grant ? validateGrantAccountEntitlementRequest(expected.request) : validateRevokeAccountEntitlementRequest(expected.request);
      if (!same(request, reconstructed) || (grant && expected.ifMatch === undefined)) invalid();
    }
  }
  return detached(source) as AccountEntitlementWriteResultV1;
}
export async function decodeAccountEntitlementOriginal(value: unknown, query: AccountEntitlementOriginalReadQueryV1, issuerPrincipalId?: string): Promise<AccountEntitlementOriginalReadResultV1> {
  const original = validateAccountEntitlementOriginalQuery(query), source = detached(value, 65536);
  if (source && typeof source === 'object' && (source as Obj).kind === 'not_located') { closed(source, ['kind']); return {kind: 'not_located'}; }
  return decodeAccountEntitlementWrite(source, {...original, ...(issuerPrincipalId === undefined ? {} : {issuerPrincipalId})});
}
export function decodePerformanceAccountIssuerContext(value: unknown): PerformanceAccountIssuerContextV1 {
  const body = closed(detached(value, 4096), ['issuerScopeHash']);
  if (!hash(body.issuerScopeHash)) invalid();
  return body as unknown as PerformanceAccountIssuerContextV1;
}

type AccountBinding = Readonly<{principalId?: string; ownerScopeHash?: string}>;
/** Verify the coherent public projection without promoting it to execution authority. */
export async function decodeCustomerPerformanceAccountState(value: unknown, binding: AccountBinding = {}): Promise<CustomerPerformanceAccountStateV1> {
  const source = detached(value), expected = detached(binding, 4096);
  const wrapper = closed(source, ['contentHash', 'body']);
  const body = closed(wrapper.body, ['schemaVersion', 'principalId', 'evaluatedAt', 'nextTransitionAt', 'entitlementRevision', 'catalog', 'periods', 'grantedModeKeys', 'activeModeKeys', 'preferences', 'modes', 'offerResolutions', 'ownerScopeHash']);
  if (body.schemaVersion !== '1' || !typedId(body.principalId, 'principal') || !timestamp(body.evaluatedAt) || (body.nextTransitionAt !== null && !timestamp(body.nextTransitionAt)) || !uint(body.entitlementRevision) || !hash(body.ownerScopeHash)) invalid();
  if ((expected.principalId !== undefined && expected.principalId !== body.principalId) || (expected.ownerScopeHash !== undefined && expected.ownerScopeHash !== body.ownerScopeHash)) invalid();
  const catalog = await decodeCustomerPerformanceCatalog(body.catalog), preferences = await preferenceSnapshot(body.preferences);
  if (preferences.metadata.principalId !== body.principalId || preferences.metadata.ownerScopeHash !== body.ownerScopeHash) invalid();
  const granted = new Set<string>(), unavailableOrigins = new Set<string>(), periods = array(body.periods, 128), seen = new Set<string>();
  let previous: Obj | undefined, next: string | null = null;
  for (const value of periods) {
    const period = closed(value, ['periodId', 'subscriptionOfferKey', 'label', 'origin', 'validFrom', 'validUntil', 'state', 'grantedModeKeys', 'benefitsAvailable']);
    if (!typedId(period.periodId, 'entitlement_period') || seen.has(period.periodId) || !key(period.subscriptionOfferKey) || !choice(period.origin, ['operations_grant', 'development_fixture', 'verified_payment']) || !timestamp(period.validFrom) || !timestamp(period.validUntil) || compareTime(period.validFrom, period.validUntil) >= 0 || compareTime(period.validUntil, body.evaluatedAt) <= 0 || typeof period.benefitsAvailable !== 'boolean') invalid();
    seen.add(period.periodId); label(period.label);
    if (previous && (compareTime(previous.validFrom as string, period.validFrom) > 0 || (compareTime(previous.validFrom as string, period.validFrom) === 0 && (previous.periodId as string) >= period.periodId))) invalid();
    previous = period;
    const scheduled = compareTime(period.validFrom, body.evaluatedAt) > 0;
    if (period.state !== (scheduled ? 'scheduled' : 'active') || (scheduled && period.benefitsAvailable) || (!scheduled && period.origin === 'operations_grant' && !period.benefitsAvailable)) invalid();
    for (const mode of modeList(period.grantedModeKeys, 1)) {
      if (period.benefitsAvailable) granted.add(mode);
      else if (!scheduled && period.origin === 'development_fixture') unavailableOrigins.add(mode);
    }
    for (const boundary of [period.validFrom, period.validUntil]) if (compareTime(boundary, body.evaluatedAt) > 0 && (next === null || compareTime(boundary, next) < 0)) next = boundary;
  }
  if ((body.nextTransitionAt === null) !== (next === null) || (next !== null && compareTime(body.nextTransitionAt as string, next) !== 0) || !same(body.grantedModeKeys, customerPerformanceModes.filter(mode => granted.has(mode)))) invalid();
  const configured = catalog.definition.kind === 'configured';
  const modes = configured ? catalog.definition.modes : [];
  const modeMap = new Map<string, (typeof modes)[number]>(modes.map(mode => [mode.key, mode]));
  const active = customerPerformanceModes.filter(mode => granted.has(mode) && modeMap.get(mode)?.enabled);
  if (!same(body.activeModeKeys, active)) invalid();
  const modeReason = (mode: string): string | null => !configured ? 'catalog_not_configured' : !modeMap.get(mode as typeof customerPerformanceModes[number])?.enabled ? 'mode_disabled' : granted.has(mode) ? null : unavailableOrigins.has(mode) ? 'origin_unavailable' : 'not_entitled';
  const expectedModes = customerPerformanceModes.map(key => ({key, eligible: modeReason(key) === null, reason: modeReason(key)}));
  if (!same(body.modes, expectedModes)) invalid();
  const offers = new Map((configured ? catalog.definition.offers : []).map(offer => [offer.key, offer]));
  const explicit = new Map(preferences.definition.offerSelections.map(row => [slotIndex(row.capability, row.modeKey), row.offerKey]));
  const rows = array(body.offerResolutions, 13, 13);
  for (const [index, [capability, mode]] of performanceAccountSlots.entries()) {
    const row = closed(rows[index], ['capability', 'modeKey', 'preferredOfferKey', 'effectiveOfferKey', 'source', 'selectionState', 'reason']);
    const preferred = explicit.get(index) ?? null;
    let effective: string | null = null, reason: string | null = 'not_selected';
    let source: string = preferred !== null ? 'explicit' : 'none';
    let state: string = 'not_selected', candidate = preferred;
    if (candidate === null && mode !== null) {
      const modeRow = modeMap.get(mode);
      candidate = (capability === 'chat_text' ? modeRow?.defaultTextOfferKey : modeRow?.defaultTtsOfferKey) ?? null;
      if (candidate !== null) source = 'policy_default';
      else reason = modeReason(mode) ?? 'no_configured_default';
    }
    if (candidate !== null) {
      state = 'unavailable';
      if (!configured) reason = 'catalog_not_configured';
      else if (mode !== null && modeReason(mode) !== null) reason = modeReason(mode);
      else {
        const offer = offers.get(candidate);
        if (!offer || offer.capability !== capability) reason = 'offer_unavailable';
        else if (mode !== null && !(capability === 'chat_text' ? modeMap.get(mode)!.textOfferKeys : modeMap.get(mode)!.ttsOfferKeys).includes(candidate)) reason = 'offer_not_in_mode';
        else if (offer.requiredModeKeys.length && !offer.requiredModeKeys.some(required => active.includes(required))) reason = offer.requiredModeKeys.some(required => unavailableOrigins.has(required)) ? 'origin_unavailable' : 'not_entitled';
        else { effective = candidate; reason = null; state = 'eligible'; }
      }
    }
    const expectedRow = {capability, modeKey: mode, preferredOfferKey: preferred, effectiveOfferKey: effective, source, selectionState: state, reason};
    if (!same(row, expectedRow)) invalid();
  }
  if (wrapper.contentHash !== await jsonFingerprint(body)) invalid();
  return detached(source) as CustomerPerformanceAccountStateV1;
}

/** All numeric fields in S2B are exact safe integers; do not admit rounded tokens. */
function exactIntegerToken(token: string): boolean {
  const match = /^(-?)(\d+)(?:\.(\d+))?(?:[eE]([+-]?\d+))?$/.exec(token);
  if (!match) return false;
  let digits = (match[2]! + (match[3] ?? '')).replace(/^0+/, '');
  if (!digits) return true;
  const exponentText = match[4] ?? '0';
  if (exponentText.replace(/^[+-]?0*/, '').length > 6) return false;
  let exponent = Number(exponentText) - (match[3]?.length ?? 0);
  const trimmed = digits.replace(/0+$/, '');
  exponent += digits.length - trimmed.length;
  digits = trimmed;
  if (exponent < 0 || digits.length + exponent > 16) return false;
  const integer = BigInt(digits + '0'.repeat(exponent));
  return integer <= BigInt(Number.MAX_SAFE_INTEGER);
}
export function parsePerformanceAccountJson(raw: string, limit = 1048576): unknown {
  if (encoder.encode(raw).length > limit) invalid();
  const parsed = parsePerformancePolicyJson(raw);
  let quoted = false;
  for (let at = 0; at < raw.length; at++) {
    const character = raw[at]!;
    if (quoted) { if (character === '\\') at++; else if (character === '"') quoted = false; continue; }
    if (character === '"') { quoted = true; continue; }
    if (character === '-' || /[0-9]/.test(character)) {
      const token = /^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/.exec(raw.slice(at))?.[0];
      if (!token || !exactIntegerToken(token)) invalid();
      at += token.length - 1;
    }
  }
  return parsed;
}
export async function readPerformanceAccountJson(response: Response, signal: AbortSignal, assertCurrent: () => void, limit = 1048576): Promise<unknown> {
  const declared = response.headers.get('Content-Length');
  if (declared !== null && /^[0-9]+$/.test(declared)) {
    const significant = declared.replace(/^0+/, '');
    if (significant.length > 16 || Number(significant || '0') > limit) { void response.body?.cancel().catch(() => {}); invalid(); }
  }
  if (!response.body) invalid();
  const reader = response.body.getReader(), chunks: Uint8Array[] = [];
  let bytes = 0, all: Uint8Array | undefined;
  const cancel = () => { void reader.cancel().catch(() => {}); };
  signal.addEventListener('abort', cancel, {once: true});
  try {
    while (true) {
      assertCurrent(); if (signal.aborted) invalid();
      const next = await reader.read();
      assertCurrent(); if (signal.aborted) invalid();
      if (next.done) break;
      bytes += next.value.byteLength;
      if (bytes > limit) { cancel(); invalid(); }
      chunks.push(next.value);
    }
    all = new Uint8Array(bytes);
    let offset = 0;
    for (const chunk of chunks) { all.set(chunk, offset); offset += chunk.length; }
    return parsePerformanceAccountJson(new TextDecoder('utf-8', {fatal: true, ignoreBOM: true}).decode(all), limit);
  } finally {
    for (const chunk of chunks) chunk.fill(0);
    all?.fill(0);
    signal.removeEventListener('abort', cancel); cancel(); reader.releaseLock();
  }
}

export function validatePerformanceAccountTransport(key: string | undefined, ifMatch: string | undefined, kind: 'preference' | 'grant' | 'revoke' | 'read', periodId?: string): void {
  if ((kind === 'read' ? key !== undefined : !idempotencyKey(key)) || (kind === 'preference' ? !tag(ifMatch, 'dreamecho-performance-preferences') : kind === 'grant' ? !tag(ifMatch, 'dreamecho-performance-policy') : ifMatch !== undefined)) invalid();
  if (kind === 'revoke' && !typedId(periodId, 'entitlement_period')) invalid();
}

const errorStatuses: Readonly<Record<string, number>> = {
  DREAMECHO_REQUEST_INVALID: 400, DREAMECHO_RESOURCE_NOT_FOUND: 404,
  DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT: 409, DREAMECHO_OPERATION_PRECONDITION_REQUIRED: 428,
  DREAMECHO_PERFORMANCE_ACCOUNT_INVALID: 422, DREAMECHO_PERFORMANCE_PREFERENCE_ETAG_CONFLICT: 412,
  DREAMECHO_PERFORMANCE_CATALOG_ETAG_CONFLICT: 412, DREAMECHO_PERFORMANCE_POLICY_ETAG_CONFLICT: 412,
  DREAMECHO_ENTITLEMENT_REVISION_CONFLICT: 409, DREAMECHO_PERFORMANCE_SELECTION_UNAVAILABLE: 409,
  DREAMECHO_ENTITLEMENT_CAPACITY_EXHAUSTED: 409, DREAMECHO_ENTITLEMENT_ALREADY_REVOKED: 409,
  DREAMECHO_PERFORMANCE_ACCOUNT_REVISION_EXHAUSTED: 409, DREAMECHO_PERFORMANCE_CATALOG_NOT_CONFIGURED: 409,
  DREAMECHO_OPERATION_UNKNOWN_OUTCOME: 503, DREAMECHO_SERVICE_UNAVAILABLE: 503,
  DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN: 503,
};
export function decodePerformanceAccountProblem(value: unknown, status: number): string {
  const body = closed(detached(value, 65536), ['type', 'title', 'status', 'errorCode', 'requestId', 'retryable', 'details']);
  if (!text(body.type, 1, 128) || !/^urn:dreamecho:problem:[a-z0-9-]+$/.test(body.type) || !text(body.title, 1, 128) || body.status !== status || typeof body.errorCode !== 'string' || errorStatuses[body.errorCode] !== status || !typedId(body.requestId, 'request') || body.retryable !== false) invalid();
  closed(body.details, []);
  return body.errorCode;
}
