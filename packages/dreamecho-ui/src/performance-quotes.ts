import type {
  CreatePerformanceRetailQuoteRequest, PerformanceRetailQuoteV1,
  PerformanceRetailQuoteWriteResultV1, PerformanceRetailQuoteOriginalReadQueryV1,
  PerformanceRetailQuoteOriginalReadResultV1, CustomerPerformanceAccountStateV1,
} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {canonicalJson, jsonFingerprint} from './fingerprint.ts';
import {validateQuoteProcurement} from './quote-procurement.ts';
import {customerPerformanceModes, parsePerformanceAccountJson} from './performance-accounts.ts';
import {decodePrivateProblem} from './private-playtest.ts';

export type PerformanceQuoteRole = 'PLAYER' | 'AUTHOR';
export interface PerformanceQuoteApi {
  createPerformanceRetailQuote(request: CreatePerformanceRetailQuoteRequest, key: string): Promise<PerformanceRetailQuoteWriteResultV1>;
  readOriginalPerformanceRetailQuote(query: PerformanceRetailQuoteOriginalReadQueryV1): Promise<PerformanceRetailQuoteOriginalReadResultV1>;
  createAuthoringPerformanceRetailQuote(request: CreatePerformanceRetailQuoteRequest, key: string): Promise<PerformanceRetailQuoteWriteResultV1>;
  readOriginalAuthoringPerformanceRetailQuote(query: PerformanceRetailQuoteOriginalReadQueryV1): Promise<PerformanceRetailQuoteOriginalReadResultV1>;
  getAuthoringPerformanceAccountState(): Promise<CustomerPerformanceAccountStateV1>;
}

type Obj = Record<string, unknown>;
const encoder = new TextEncoder();
const queryFields = ['operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'ownerScopeHash'] as const;
function invalid(): never { throw new Error('Invalid DreamEcho performance quote proof'); }
function closed(value: unknown, fields: readonly string[]): Obj {
  if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype) invalid();
  const body = value as Obj;
  if (Object.keys(body).length !== fields.length || fields.some(field => !Object.hasOwn(body, field))) invalid();
  return body;
}

/** Snapshot before asynchronous hashes; bound traversal and text before JCS allocation. */
function snapshot<T>(value: T, limit = 65536): T {
  let nodes = 0, minimumBytes = 0;
  const ancestors = new Set<object>();
  const measure = (text: string) => {
    if (text.length > limit) invalid();
    minimumBytes += encoder.encode(text).length + 2;
    if (minimumBytes > limit) invalid();
  };
  function visit(item: unknown, depth: number): void {
    if (++nodes > 100000 || depth > 24) invalid();
    if (typeof item === 'string') { measure(item); return; }
    if (typeof item === 'number') { if (!Number.isSafeInteger(item)) invalid(); minimumBytes++; return; }
    if (item === null || typeof item === 'boolean') { minimumBytes++; return; }
    if (!item || typeof item !== 'object' || ancestors.has(item)) invalid();
    ancestors.add(item);
    try {
      const descriptors = Object.getOwnPropertyDescriptors(item);
      if (Object.getOwnPropertySymbols(item).length || Object.values(descriptors).some(property => property.get || property.set)) invalid();
      if (Array.isArray(item)) {
        if (Object.getPrototypeOf(item) !== Array.prototype || item.length > 100000 || Object.keys(item).length !== item.length || Object.getOwnPropertyNames(item).length !== item.length + 1) invalid();
        for (let index = 0; index < item.length; index++) {
          if (!Object.hasOwn(item, index)) invalid();
          visit(item[index], depth + 1);
        }
      } else {
        const keys = Object.keys(item);
        if (Object.getPrototypeOf(item) !== Object.prototype || keys.length > 100000 || Object.getOwnPropertyNames(item).length !== keys.length) invalid();
        for (const key of keys) { measure(key); visit((item as Obj)[key], depth + 1); }
      }
    } finally { ancestors.delete(item); }
  }
  visit(value, 0);
  const raw = canonicalJson(value);
  if (encoder.encode(raw).length > limit) invalid();
  return JSON.parse(raw) as T;
}

function uint(value: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= min && value <= max;
}
function text(value: unknown, min: number, max: number, nonblank = false): value is string {
  if (typeof value !== 'string' || /[\u0000-\u001f\u007f]/.test(value)) return false;
  const points = [...value];
  return points.length >= min && points.length <= max && !points.some(point => point.codePointAt(0)! >= 0xd800 && point.codePointAt(0)! <= 0xdfff) && (!nonblank || !/^\p{White_Space}*$/u.test(value));
}
function hash(value: unknown): value is string { return typeof value === 'string' && value.length === 71 && /^sha256:[0-9a-f]{64}$/.test(value); }
function typedId(value: unknown, kind: string): value is string {
  const prefix = 'de_' + kind + '_';
  return typeof value === 'string' && value.length === prefix.length + 26 && new RegExp('^' + prefix + '[0-9a-hjkmnp-tv-z]{26}$').test(value);
}
function key(value: unknown): value is string { return text(value, 1, 64) && /^[a-z][a-z0-9_]*$/.test(value); }
function locale(value: unknown): value is string { return text(value, 2, 35) && /^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$/.test(value); }
function tag(value: unknown, prefix: string): value is string { return typeof value === 'string' && value.length === prefix.length + 67 && value.startsWith('"' + prefix + '-') && /^[0-9a-f]{64}"$(?![\s\S])/.test(value.slice(prefix.length + 2)); }
function units(value: unknown): value is string { return typeof value === 'string' && /^(0|[1-9][0-9]{0,17})$(?![\s\S])/.test(value); }
function idem(value: unknown): value is string { return typeof value === 'string' && /^[A-Za-z0-9_-]{16,128}$(?![\s\S])/.test(value); }
function array(value: unknown, min: number, max: number): unknown[] { if (!Array.isArray(value) || value.length < min || value.length > max) invalid(); return value; }
function modes(value: unknown, min: number, max: number): string[] {
  const result = array(value, min, max);
  if (!result.every(item => typeof item === 'string' && customerPerformanceModes.includes(item as typeof customerPerformanceModes[number])) || new Set(result).size !== result.length) invalid();
  return result as string[];
}
function same(a: unknown, b: unknown): boolean { return canonicalJson(a) === canonicalJson(b); }
function role(value: unknown): PerformanceQuoteRole { if (value !== 'PLAYER' && value !== 'AUTHOR') invalid(); return value; }
function roleOf(operation: unknown): PerformanceQuoteRole {
  if (operation === 'performance_quote.create') return 'PLAYER';
  if (operation === 'authoring_performance_quote.create') return 'AUTHOR';
  return invalid();
}
function family(requiredRole: PerformanceQuoteRole): {operationType: string; targetId: string; kind: string} {
  return requiredRole === 'PLAYER'
    ? {operationType: 'performance_quote.create', targetId: 'performance-quotes', kind: 'dreamecho.commerce.performance_quote.create.v1'}
    : {operationType: 'authoring_performance_quote.create', targetId: 'authoring-performance-quotes', kind: 'dreamecho.commerce.authoring_performance_quote.create.v1'};
}

function timestamp(value: unknown): value is string {
  if (typeof value !== 'string' || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$(?![\s\S])/.test(value)) return false;
  const year = Number(value.slice(0, 4)), month = Number(value.slice(5, 7)), day = Number(value.slice(8, 10));
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  const days = [31, leap ? 29 : 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  return month >= 1 && month <= 12 && day >= 1 && day <= days[month - 1]! && Number(value.slice(11, 13)) <= 23 && Number(value.slice(14, 16)) <= 59 && Number(value.slice(17, 19)) <= 59;
}
function ns(value: string): bigint {
  return BigInt(Date.parse(value.slice(0, 19) + 'Z')) * 1000000n + BigInt((value.slice(19, -1).slice(1) || '').padEnd(9, '0'));
}
function compareTime(a: string, b: string): number { const left = ns(a), right = ns(b); return left < right ? -1 : left > right ? 1 : 0; }

function sourceRef(value: unknown): void {
  const body = closed(value, ['sourceId', 'sourceRevision', 'contentHash', 'governanceRevision']);
  if (!typedId(body.sourceId, 'source') || !uint(body.sourceRevision, 1) || !hash(body.contentHash)) invalid();
  const governance = closed(body.governanceRevision, ['scopeRevision', 'sourceEpoch', 'deletionEpoch', 'suppressionEpoch', 'purposeControlRevision', 'permissionRevision']);
  if (!Object.values(governance).every(value => uint(value))) invalid();
}
function editor(value: unknown): void {
  if (!value || typeof value !== 'object') invalid();
  const kind = (value as Obj).kind;
  const common = ['kind', 'contentHash', 'editorDraftKey', 'editGeneration'];
  const body = closed(value, kind === 'character_asset' ? [...common, 'characterAssetId', 'revision'] : kind === 'world_draft' ? [...common, 'packageId', 'revision'] : kind === 'scratch' ? common : invalid());
  if (!hash(body.contentHash) || !text(body.editorDraftKey, 16, 128) || !/^[A-Za-z0-9_-]+$/.test(body.editorDraftKey) || !uint(body.editGeneration)) invalid();
  if (kind !== 'scratch' && !uint(body.revision, 1)) invalid();
  if ((kind === 'character_asset' && !typedId(body.characterAssetId, 'characterasset')) || (kind === 'world_draft' && !typedId(body.packageId, 'package'))) invalid();
}
function parameters(value: unknown, capability: string): void {
  if (capability === 'chat_text' || capability === 'ugc_text') {
    const body = closed(value, ['kind', 'maxOutputTokens']);
    if (body.kind !== 'text' || !uint(body.maxOutputTokens, 1, 32768)) invalid();
  } else if (capability === 'ugc_tags') {
    const body = closed(value, ['kind', 'maxTags', 'maxTagCharacters', 'maxOutputTokens']);
    if (body.kind !== 'tags' || !uint(body.maxTags, 1, 16) || body.maxTagCharacters !== 40 || !uint(body.maxOutputTokens, 1, 4096)) invalid();
  } else if (capability === 'chat_tts') {
    const body = closed(value, ['kind', 'voiceGrantId', 'maxDurationMs', 'mimeType']);
    if (body.kind !== 'speech' || !typedId(body.voiceGrantId, 'voicegrant') || !uint(body.maxDurationMs, 1, 120000) || !['audio/mpeg', 'audio/wav'].includes(String(body.mimeType))) invalid();
  } else if (capability === 'story_image' || capability === 'ugc_image') {
    const body = closed(value, ['kind', 'width', 'height']);
    if (body.kind !== 'image' || !uint(body.width, 256, 2048) || !uint(body.height, 256, 2048) || body.width % 64 || body.height % 64) invalid();
  } else if (capability === 'story_video' || capability === 'ugc_video') {
    const body = closed(value, ['kind', 'width', 'height', 'durationMs', 'framesPerSecond', 'mimeType']);
    if (body.kind !== 'video' || !uint(body.width, 256, 1920) || !uint(body.height, 256, 1920) || body.width % 16 || body.height % 16 || !uint(body.durationMs, 1000, 10000) || (body.framesPerSecond !== 24 && body.framesPerSecond !== 30) || !['video/mp4', 'video/webm'].includes(String(body.mimeType))) invalid();
  } else if (capability === 'voice_clone') {
    const body = closed(value, ['kind', 'consentGrantId', 'sampleAssetIds', 'maxSampleDurationMs']);
    const samples = array(body.sampleAssetIds, 1, 4);
    if (body.kind !== 'voice_clone' || !typedId(body.consentGrantId, 'voicegrant') || !uint(body.maxSampleDurationMs, 1, 120000) || !samples.every(value => typedId(value, 'asset')) || new Set(samples).size !== samples.length) invalid();
  } else invalid();
}
function task(value: unknown, requiredRole: PerformanceQuoteRole): void {
  const body = closed(value, ['purpose', 'selection', 'quantity', 'inputHash', 'inputCanonicalBytes', 'parameters']);
  if (body.quantity !== 1 || !hash(body.inputHash) || !uint(body.inputCanonicalBytes, 1, 262144) || encoder.encode(canonicalJson(body)).length > 8192) invalid();
  const selection = closed(body.selection, ['capability', 'modeKey', 'offerKey']);
  if (!key(selection.offerKey) || typeof selection.capability !== 'string') invalid();
  const chat = selection.capability === 'chat_text' || selection.capability === 'chat_tts';
  const visual = selection.capability === 'story_image' || selection.capability === 'story_video';
  const validMode = customerPerformanceModes.includes(selection.modeKey as typeof customerPerformanceModes[number]);
  if (chat ? !validMode : visual ? selection.modeKey !== null && !validMode : selection.modeKey !== null) invalid();
  parameters(body.parameters, selection.capability);
  if (requiredRole === 'AUTHOR') {
    if (!['ugc_text', 'ugc_tags', 'ugc_image', 'ugc_video', 'voice_clone'].includes(selection.capability)) invalid();
    const purpose = closed(body.purpose, ['kind', 'editor', 'locale']);
    if (purpose.kind !== 'account_generation' || !locale(purpose.locale)) invalid();
    editor(purpose.editor);
  } else if (selection.capability === 'chat_text') {
    const purpose = closed(body.purpose, ['kind', 'branchId', 'expectedWorldRevision', 'locale']);
    if (purpose.kind !== 'world_turn' || !typedId(purpose.branchId, 'branch') || !uint(purpose.expectedWorldRevision) || !locale(purpose.locale)) invalid();
  } else {
    if (!['chat_tts', 'story_image', 'story_video'].includes(selection.capability)) invalid();
    const purpose = closed(body.purpose, ['kind', 'branchId', 'sourceRunId', 'source', 'approvedCueId', 'locale']);
    if (purpose.kind !== 'world_derivative' || !typedId(purpose.branchId, 'branch') || !typedId(purpose.sourceRunId, 'run') || !locale(purpose.locale) || (purpose.approvedCueId !== null && !typedId(purpose.approvedCueId, 'cue')) || (selection.capability === 'chat_tts' && purpose.approvedCueId === null)) invalid();
    sourceRef(purpose.source);
  }
}

export function validatePerformanceRetailQuoteRequest(value: unknown, requiredRole: PerformanceQuoteRole = 'PLAYER'): CreatePerformanceRetailQuoteRequest {
  const body = closed(snapshot(value, 16384), ['ownerScopeHash', 'catalogTag', 'preferenceTag', 'entitlementRevision', 'task']);
  if (!hash(body.ownerScopeHash) || !tag(body.catalogTag, 'dreamecho-capability-catalog') || !tag(body.preferenceTag, 'dreamecho-performance-preferences') || !uint(body.entitlementRevision)) invalid();
  task(body.task, role(requiredRole));
  return body as unknown as CreatePerformanceRetailQuoteRequest;
}
export function validatePerformanceRetailQuoteOriginalQuery(value: unknown, requiredRole?: PerformanceQuoteRole): PerformanceRetailQuoteOriginalReadQueryV1 {
  const body = closed(snapshot(value, 4096), queryFields);
  const actualRole = roleOf(body.operationType), expected = family(actualRole);
  if ((requiredRole !== undefined && role(requiredRole) !== actualRole) || body.targetId !== expected.targetId || !idem(body.idempotencyKey) || !hash(body.requestFingerprint) || !hash(body.ownerScopeHash)) invalid();
  return body as unknown as PerformanceRetailQuoteOriginalReadQueryV1;
}
export function performanceRetailQuoteCreateFingerprint(request: CreatePerformanceRetailQuoteRequest): Promise<string> {
  return jsonFingerprint({kind: family('PLAYER').kind, request: validatePerformanceRetailQuoteRequest(request, 'PLAYER')});
}
export function authoringPerformanceRetailQuoteCreateFingerprint(request: CreatePerformanceRetailQuoteRequest): Promise<string> {
  return jsonFingerprint({kind: family('AUTHOR').kind, request: validatePerformanceRetailQuoteRequest(request, 'AUTHOR')});
}

type QuoteBinding = Readonly<{ownerScopeHash?: string; role?: PerformanceQuoteRole}>;
export async function decodePerformanceRetailQuote(value: unknown, binding: QuoteBinding = {}): Promise<PerformanceRetailQuoteV1> {
  const source = snapshot(value), expected = snapshot(binding, 4096);
  const expectedFields = ['ownerScopeHash', 'role'].filter(field => Object.hasOwn(expected, field));
  closed(expected, expectedFields);
  if ((expected.ownerScopeHash !== undefined && !hash(expected.ownerScopeHash)) || (expected.role !== undefined && !['PLAYER', 'AUTHOR'].includes(expected.role))) invalid();
  const quote = closed(source, ['metadata', 'terms', 'reservesFunds', 'reservesQuota', 'authorizesExecution']);
  if (quote.reservesFunds !== false || quote.reservesQuota !== false || quote.authorizesExecution !== false) invalid();
  const metadata = closed(quote.metadata, ['quoteId', 'issuedAt', 'expiresAt', 'contentHash', 'etag']);
  if (!typedId(metadata.quoteId, 'perfquote') || !timestamp(metadata.issuedAt) || !timestamp(metadata.expiresAt) || !hash(metadata.contentHash) || !tag(metadata.etag, 'dreamecho-performance-quote')) invalid();
  if (compareTime(metadata.issuedAt, metadata.expiresAt) >= 0 || ns(metadata.expiresAt) - ns(metadata.issuedAt) > 120000000000n) invalid();
  const withProcurement = !!quote.terms && typeof quote.terms === 'object' && Object.hasOwn(quote.terms, 'procurement');
  const terms = closed(quote.terms, ['ownerScopeHash', 'catalogTag', 'preferenceTag', 'task', 'entitlement', 'price', 'quota', ...(withProcurement ? ['schemaVersion', 'procurement'] : [])]);
  if (withProcurement && terms.schemaVersion !== '2') invalid();
  if (!hash(terms.ownerScopeHash) || (expected.ownerScopeHash !== undefined && expected.ownerScopeHash !== terms.ownerScopeHash) || !tag(terms.catalogTag, 'dreamecho-capability-catalog') || !tag(terms.preferenceTag, 'dreamecho-performance-preferences')) invalid();
  const requiredRole = expected.role ?? (((terms.task as Obj)?.purpose as Obj)?.kind === 'account_generation' ? 'AUTHOR' : 'PLAYER');
  task(terms.task, requiredRole);
  if (withProcurement) validateQuoteProcurement(terms.procurement, {owner: terms.ownerScopeHash as string, input: ((terms.task as Obj).inputHash as string), capability: (((terms.task as Obj).selection as Obj).capability as string), role: requiredRole, issued: metadata.issuedAt, expires: metadata.expiresAt});
  const price = closed(terms.price, ['creditUnit', 'displayUnit', 'creditUnitsPerDisplayUnit', 'retailBaseUnits', 'chargeUnits', 'chargeKind', 'priceVersion']);
  if (price.creditUnit !== 'dreamecho_credit' || price.displayUnit !== 'diamond' || price.creditUnitsPerDisplayUnit !== '1' || !units(price.retailBaseUnits) || !units(price.chargeUnits) || !hash(price.priceVersion)) invalid();
  const quota = closed(terms.quota, ['evaluatedAt', 'windows', 'freeBasisVersion', 'quotaVersion']);
  if (!timestamp(quota.evaluatedAt) || compareTime(quota.evaluatedAt, metadata.issuedAt) !== 0 || (quota.freeBasisVersion !== null && !hash(quota.freeBasisVersion)) || !hash(quota.quotaVersion)) invalid();
  const windows = array(quota.windows, 2, 2), freeRemaining: Array<number | null> = [];
  const dayStart = metadata.issuedAt.slice(0, 10) + 'T00:00:00Z';
  const dayEnd = new Date(Date.parse(dayStart) + 86400000).toISOString().slice(0, 19) + 'Z';
  const monthStart = metadata.issuedAt.slice(0, 7) + '-01T00:00:00Z';
  const nextMonth = Number(metadata.issuedAt.slice(5, 7)) === 12 ? String(Number(metadata.issuedAt.slice(0, 4)) + 1).padStart(4, '0') + '-01' : metadata.issuedAt.slice(0, 4) + '-' + String(Number(metadata.issuedAt.slice(5, 7)) + 1).padStart(2, '0');
  const monthEnd = nextMonth + '-01T00:00:00Z';
  for (const [index, item] of windows.entries()) {
    const window = closed(item, ['kind', 'startsAt', 'endsAt', 'hardRemaining', 'freeRemaining']);
    if (window.kind !== (index === 0 ? 'day' : 'month') || !timestamp(window.startsAt) || !timestamp(window.endsAt) || compareTime(window.startsAt, index === 0 ? dayStart : monthStart) !== 0 || compareTime(window.endsAt, index === 0 ? dayEnd : monthEnd) !== 0 || compareTime(metadata.expiresAt, window.endsAt) > 0) invalid();
    if ((window.hardRemaining !== null && !uint(window.hardRemaining, 1)) || (window.freeRemaining !== null && !uint(window.freeRemaining))) invalid();
    freeRemaining.push(window.freeRemaining as number | null);
  }
  if (price.retailBaseUnits === '0') {
    if (price.chargeKind !== 'retail_zero' || price.chargeUnits !== '0' || quota.freeBasisVersion !== null || freeRemaining.some(value => value !== null)) invalid();
  } else if (price.chargeKind === 'free_allowance') {
    if (price.chargeUnits !== '0' || quota.freeBasisVersion === null || freeRemaining.every(value => value === null) || freeRemaining.some(value => value === 0)) invalid();
  } else if (price.chargeKind === 'diamonds') {
    if (price.chargeUnits !== price.retailBaseUnits || (quota.freeBasisVersion === null ? freeRemaining.some(value => value !== null) : !freeRemaining.some(value => value === 0))) invalid();
  } else invalid();
  const entitlement = closed(terms.entitlement, ['entitlementRevision', 'requiredModeKeys', 'supportingPeriods', 'supportHash', 'validUntil']);
  if (!uint(entitlement.entitlementRevision) || !hash(entitlement.supportHash) || (entitlement.validUntil !== null && !timestamp(entitlement.validUntil))) invalid();
  const requiredModes = modes(entitlement.requiredModeKeys, 0, 2), selection = (terms.task as Obj).selection as Obj;
  if (selection.modeKey !== null && !requiredModes.includes(selection.modeKey as string)) invalid();
  const periods = array(entitlement.supportingPeriods, 0, 3), seen = new Set<string>(), supported = new Set<string>();
  if (periods.length > requiredModes.length + (quota.freeBasisVersion === null ? 0 : 1)) invalid();
  for (const item of periods) {
    const period = closed(item, ['periodId', 'subscriptionOfferKey', 'label', 'origin', 'validFrom', 'validUntil', 'state', 'grantedModeKeys', 'benefitsAvailable']);
    if (!typedId(period.periodId, 'entitlement_period') || seen.has(period.periodId) || !key(period.subscriptionOfferKey) || !['operations_grant', 'development_fixture', 'verified_payment'].includes(String(period.origin)) || period.state !== 'active' || period.benefitsAvailable !== true || !timestamp(period.validFrom) || !timestamp(period.validUntil) || compareTime(period.validFrom, metadata.issuedAt) > 0 || compareTime(metadata.issuedAt, period.validUntil) >= 0) invalid();
    seen.add(period.periodId);
    const label = closed(period.label, ['en', 'zh']);
    if (!text(label.en, 1, 120, true) || !text(label.zh, 1, 120, true)) invalid();
    for (const mode of modes(period.grantedModeKeys, 1, 3)) supported.add(mode);
    if (entitlement.validUntil === null || compareTime(entitlement.validUntil as string, period.validUntil) > 0) invalid();
  }
  if (requiredModes.some(mode => !supported.has(mode)) || (entitlement.validUntil !== null && compareTime(metadata.expiresAt, entitlement.validUntil as string) > 0)) invalid();
  if (entitlement.supportHash !== await jsonFingerprint(periods) || price.priceVersion !== await jsonFingerprint({kind: 'dreamecho.commerce.performance.retail_price.v1', creditUnit: 'dreamecho_credit', displayUnit: 'diamond', creditUnitsPerDisplayUnit: '1', selection, quantity: 1, retailBaseUnits: price.retailBaseUnits}) || quota.quotaVersion !== await jsonFingerprint({evaluatedAt: quota.evaluatedAt, windows, freeBasisVersion: quota.freeBasisVersion}) || metadata.contentHash !== await jsonFingerprint(terms)) invalid();
  if (metadata.etag !== '"dreamecho-performance-quote-' + (await jsonFingerprint({quoteId: metadata.quoteId, contentHash: metadata.contentHash, issuedAt: metadata.issuedAt, expiresAt: metadata.expiresAt})).slice(7) + '"') invalid();
  return source as PerformanceRetailQuoteV1;
}

export type PerformanceQuoteOriginalProof = PerformanceRetailQuoteOriginalReadQueryV1 & Readonly<{request?: CreatePerformanceRetailQuoteRequest}>;
export async function decodePerformanceRetailQuoteWrite(value: unknown, proof?: PerformanceQuoteOriginalProof): Promise<PerformanceRetailQuoteWriteResultV1> {
  const source = snapshot(value), expected = proof === undefined ? undefined : snapshot(proof, 32768);
  const wrapper = closed(source, ['kind', 'receipt', 'quote']);
  if (wrapper.kind !== 'located') invalid();
  const receipt = closed(wrapper.receipt, [...queryFields, 'operationId', 'quoteId', 'quoteContentHash']);
  const requiredRole = roleOf(receipt.operationType);
  const query = validatePerformanceRetailQuoteOriginalQuery(Object.fromEntries(queryFields.map(key => [key, receipt[key]])), requiredRole);
  if (!typedId(receipt.operationId, 'operation') || !typedId(receipt.quoteId, 'perfquote') || !hash(receipt.quoteContentHash)) invalid();
  let captured: CreatePerformanceRetailQuoteRequest | undefined;
  if (expected !== undefined) {
    closed(expected, [...queryFields, ...(Object.hasOwn(expected, 'request') ? ['request'] : [])]);
    const expectedQuery = validatePerformanceRetailQuoteOriginalQuery(Object.fromEntries(queryFields.map(key => [key, (expected as unknown as Obj)[key]])), requiredRole);
    if (!same(query, expectedQuery)) invalid();
    if (Object.hasOwn(expected, 'request')) captured = validatePerformanceRetailQuoteRequest(expected.request, requiredRole);
  }
  const quote = await decodePerformanceRetailQuote(wrapper.quote, {ownerScopeHash: query.ownerScopeHash, role: requiredRole});
  if (receipt.quoteId !== quote.metadata.quoteId || receipt.quoteContentHash !== quote.metadata.contentHash) invalid();
  const terms = quote.terms;
  const reconstructed = validatePerformanceRetailQuoteRequest({ownerScopeHash: terms.ownerScopeHash, catalogTag: terms.catalogTag, preferenceTag: terms.preferenceTag, entitlementRevision: terms.entitlement.entitlementRevision, task: terms.task}, requiredRole);
  if ((captured !== undefined && !same(captured, reconstructed)) || receipt.requestFingerprint !== await jsonFingerprint({kind: family(requiredRole).kind, request: reconstructed})) invalid();
  return {kind: 'located', receipt: receipt as PerformanceRetailQuoteWriteResultV1['receipt'], quote};
}
export async function decodePerformanceRetailQuoteOriginal(value: unknown, query: PerformanceRetailQuoteOriginalReadQueryV1, requiredRole?: PerformanceQuoteRole): Promise<PerformanceRetailQuoteOriginalReadResultV1> {
  const expected = validatePerformanceRetailQuoteOriginalQuery(query, requiredRole), source = snapshot(value);
  if (source && typeof source === 'object' && (source as Obj).kind === 'not_located') { closed(source, ['kind']); return {kind: 'not_located'}; }
  return decodePerformanceRetailQuoteWrite(source, expected);
}

export function parsePerformanceQuoteJson(raw: string, limit = 65536): unknown {
  if (typeof raw !== 'string' || !uint(limit, 1, 1048576)) invalid();
  return parsePerformanceAccountJson(raw, limit);
}
export async function readPerformanceQuoteJson(response: Response, signal: AbortSignal, assertCurrent: () => void, limit = 65536): Promise<unknown> {
  if (!uint(limit, 1, 1048576)) { void response.body?.cancel().catch(() => {}); invalid(); }
  const declared = response.headers.get('Content-Length');
  if (declared !== null && /^[0-9]+$/.test(declared) && (declared.replace(/^0+/, '').length > 16 || Number(declared) > limit)) { void response.body?.cancel().catch(() => {}); invalid(); }
  if (!response.body) invalid();
  const reader = response.body.getReader(), chunks: Uint8Array[] = [];
  let bytes = 0, all: Uint8Array | undefined;
  const cancel = () => { void reader.cancel().catch(() => {}); };
  signal.addEventListener('abort', cancel, {once: true});
  try {
    while (true) {
      assertCurrent(); if (signal.aborted) invalid();
      const next = await reader.read();
      if (!next.done) chunks.push(next.value);
      assertCurrent(); if (signal.aborted) invalid();
      if (next.done) break;
      bytes += next.value.byteLength;
      if (bytes > limit) { cancel(); invalid(); }
    }
    all = new Uint8Array(bytes);
    let offset = 0;
    for (const chunk of chunks) { all.set(chunk, offset); offset += chunk.length; }
    return parsePerformanceQuoteJson(new TextDecoder('utf-8', {fatal: true, ignoreBOM: true}).decode(all), limit);
  } finally {
    for (const chunk of chunks) chunk.fill(0);
    all?.fill(0); signal.removeEventListener('abort', cancel); cancel(); reader.releaseLock();
  }
}
export function validatePerformanceQuoteTransport(key: string | undefined, creating: boolean): void { if (creating ? !idem(key) : key !== undefined) invalid(); }
const errorStatuses: Readonly<Record<string, number>> = {
  DREAMECHO_REQUEST_INVALID: 400, DREAMECHO_RESOURCE_NOT_FOUND: 404,
  DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT: 409, DREAMECHO_OPERATION_PRECONDITION_REQUIRED: 428,
  DREAMECHO_PERFORMANCE_QUOTE_INVALID: 422, DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED: 409,
  DREAMECHO_PERFORMANCE_QUOTA_EXHAUSTED: 409, DREAMECHO_PERFORMANCE_QUOTA_CONFIGURATION_UNSUPPORTED: 409,
  DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED: 503, DREAMECHO_PERFORMANCE_SELECTION_UNAVAILABLE: 409,
  DREAMECHO_PERFORMANCE_CATALOG_NOT_CONFIGURED: 409,
  DREAMECHO_WORLD_REVISION_CONFLICT: 409,
  DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE: 409, DREAMECHO_PRIVATE_PLAYTEST_LIMIT: 409,
  DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT: 422,
  DREAMECHO_OPERATION_UNKNOWN_OUTCOME: 503, DREAMECHO_SERVICE_UNAVAILABLE: 503,
  DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN: 503,
};
export function decodePerformanceQuoteProblem(value: unknown, status: number): string {
  const body = closed(snapshot(value), ['type', 'title', 'status', 'errorCode', 'requestId', 'retryable', 'details']);
  if (!text(body.type, 1, 128) || !/^urn:dreamecho:problem:[a-z0-9-]+$/.test(body.type) || !text(body.title, 1, 128) || body.status !== status || typeof body.errorCode !== 'string' || errorStatuses[body.errorCode] !== status || !typedId(body.requestId, 'request') || body.retryable !== false) invalid();
  if (['DREAMECHO_PRIVATE_PLAYTEST_UNAVAILABLE', 'DREAMECHO_PRIVATE_PLAYTEST_LIMIT', 'DREAMECHO_PRIVATE_PLAYTEST_UNSUPPORTED_CONTENT'].includes(body.errorCode)) {
    return decodePrivateProblem(body, status, false).code;
  }
  closed(body.details, []);
  return body.errorCode;
}
