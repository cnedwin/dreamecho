import {validateDirectorConfiguration} from './director-definition.ts';
import {validateGameplayAssemblyShape,validateGameplayAssemblyConfiguration} from './template-registry.ts';
import {validateContentWorldGameplay} from './content-world-gameplay.ts';
import {validateWorldAuthoringGraph} from './world-scene-graph.ts';
import {validateContentWorldAuthoring} from './content-world-authoring.ts';
import { validateCharacterCasting } from './content-casting.ts';
import {validateContentAuthoredChoices}from './content-choices.ts';
import {validatePublicChoiceConsequences}from './public-choice-consequence.ts';
import {validatePublicSceneGraph}from './public-scene-transition.ts';
import type { ContentDefinition, ContentDraftMetadata, ContentDraftSnapshot, ContentPackage, ContentPackageCreationReadResult } from '../../dreamecho-sdk-typescript/generated/types.ts';
import { canonicalJson, jsonFingerprint } from './fingerprint.ts';
type RecordJSON = Record<string, unknown>;
const hash = /^sha256:[a-f0-9]{64}$/;
const locale = /^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$/;
const key = /^[A-Za-z0-9_-]{16,128}$/;
const governanceFields = ['scopeRevision', 'sourceEpoch', 'deletionEpoch', 'suppressionEpoch', 'purposeControlRevision', 'permissionRevision'];
const metadataFields = ['packageId', 'draftId', 'revision', 'contentHash', 'etag', 'locale'];
const cueKinds = ['scene', 'background', 'dialogue', 'expression', 'gesture', 'voice', 'sound', 'transition', 'camera', 'interaction', 'checkpoint'];
const emptySourceHash = 'sha256:871716d8c8b68f01a05193a4350e58c72d284036dc35b2d707e40213e7235a72';
const emptyAssetHash = 'sha256:a7a31fa654e2c36d49fd8830ed7f7e15f2a4c41c9b99a0e8236124635dbd455f';
export function emptyDraftManifests(): Pick<ContentDefinition, 'sourceManifest' | 'assetManifest'> {
    const governanceRevision = { scopeRevision: 0, sourceEpoch: 0, deletionEpoch: 0, suppressionEpoch: 0, purposeControlRevision: 0, permissionRevision: 0 };
    return { sourceManifest: { manifestHash: emptySourceHash, sources: [], governanceRevision: { ...governanceRevision } }, assetManifest: { manifestVersion: emptyAssetHash, assets: [], governanceRevision: { ...governanceRevision } } };
}
function invalid(): never { throw new Error('Invalid private draft proof'); }
function closed(value: unknown, fields: readonly string[]): RecordJSON {
    if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype)
        invalid();
    const object = value as RecordJSON;
    if (Object.keys(object).length !== fields.length || fields.some(field => !Object.hasOwn(object, field)))
        invalid();
    return object;
}
function text(value: unknown, max: number): value is string { return typeof value === 'string' && value.length > 0 && value.length <= max * 2 && [...value].length <= max; }
function typed(value: unknown, kind: string): value is string { return typeof value === 'string' && new RegExp(`^de_${kind}_[0-9a-hjkmnp-tv-z]{26}$`).test(value); }
function timestamp(value: unknown): boolean { return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$/.test(value) && Number.isFinite(Date.parse(value)); }
function array(value: unknown, max: number): unknown[] {
    if (!Array.isArray(value) || value.length > max)
        invalid();
    return value;
}
function emptyManifest(value: unknown, kind: 'source' | 'asset'): void {
    const manifest = closed(value, [kind === 'source' ? 'manifestHash' : 'manifestVersion', kind === 'source' ? 'sources' : 'assets', 'governanceRevision']);
    const expected = kind === 'source' ? emptySourceHash : emptyAssetHash;
    if (manifest[kind === 'source' ? 'manifestHash' : 'manifestVersion'] !== expected || array(manifest[kind === 'source' ? 'sources' : 'assets'], 0).length !== 0)
        invalid();
    const governance = closed(manifest.governanceRevision, governanceFields);
    if (governanceFields.some(field => governance[field] !== 0))
        invalid();
}
/** The private draft reader admits text-only content and exact owned character references.
 * Core's canonical Schema and current authorization remain authoritative. */
export function validateDraftDefinition(value: unknown): ContentDefinition {
    const fields = ['schemaVersion', 'title', 'synopsis', 'characters', 'scenes', 'assetManifest', 'sourceManifest', 'compatibilityRequirements'];
    if (value && typeof value === 'object' && Object.hasOwn(value, 'characterReferences'))
        fields.push('characterReferences');
    if(value&&typeof value==='object'&&Object.hasOwn(value,'entrySceneId'))fields.push('entrySceneId');
    if(value&&typeof value==='object'&&Object.hasOwn(value,'worldAuthoring'))fields.push('worldAuthoring');
    if(value&&typeof value==='object'&&Object.hasOwn(value,'componentAssembly'))fields.push('componentAssembly');
    if(value&&typeof value==='object'&&Object.hasOwn(value,'directorConfiguration'))fields.push('directorConfiguration');
    const d = closed(value, fields);
    if(Object.hasOwn(d,'componentAssembly'))validateGameplayAssemblyShape(d.componentAssembly);
    if (d.schemaVersion !== '1' || !text(d.title, 256) || !text(d.synopsis, 8192))
        invalid();
    const ids = new Set<string>();
    for (const value of array(d.characters, 64)) {
        const characterFields = ['characterId', 'displayName', 'publicDescription', 'initialKnowledgeSources'];
        if (value && typeof value === 'object' && Object.hasOwn(value, 'casting')) characterFields.push('casting');
        const c = closed(value, characterFields);
        if (Object.hasOwn(c, 'casting')) validateCharacterCasting(c.casting);
        if (!typed(c.characterId, 'character') || ids.has(c.characterId) || !text(c.displayName, 128) || !text(c.publicDescription, 4096) || array(c.initialKnowledgeSources, 0).length)
            invalid();
        ids.add(c.characterId);
    }
    if (Object.hasOwn(d, 'characterReferences')) {
        const referencedSlots = new Set<string>();
        for (const value of array(d.characterReferences, 64)) {
            const reference = closed(value, ['characterId', 'characterAssetId', 'revision', 'contentHash']);
            if (!typed(reference.characterId, 'character') || !ids.has(reference.characterId) || referencedSlots.has(reference.characterId) || !typed(reference.characterAssetId, 'characterasset') || typeof reference.revision !== 'number' || !Number.isSafeInteger(reference.revision) || reference.revision < 1 || typeof reference.contentHash !== 'string' || !hash.test(reference.contentHash))
                invalid();
            referencedSlots.add(reference.characterId);
        }
    }
    const sceneIds = new Set<string>(),decisionIds=new Set<string>(),optionIds=new Set<string>();
    for (const value of array(d.scenes, 128)) {
        const fields=['sceneId', 'title', 'characterIds', 'decisionPoints'];
        if(value&&typeof value==='object'&&Object.hasOwn(value,'authoredChoices'))fields.push('authoredChoices');
        if(value&&typeof value==='object'&&Object.hasOwn(value,'authoredChoiceConsequences'))fields.push('authoredChoiceConsequences');
        if(value&&typeof value==='object'&&Object.hasOwn(value,'authoredSceneTransitions'))fields.push('authoredSceneTransitions');
        const s = closed(value, fields);
        if (!typed(s.sceneId, 'scene') || sceneIds.has(s.sceneId) || !text(s.title, 256) || array(s.decisionPoints, 0).length)
            invalid();
        sceneIds.add(s.sceneId);
        if(Object.hasOwn(s,'authoredSceneTransitions')&&(!Array.isArray(s.authoredSceneTransitions)||s.authoredSceneTransitions.length>1))invalid();
        const cast = array(s.characterIds, 32);
        if (new Set(cast).size !== cast.length || cast.some(id => typeof id !== 'string' || !ids.has(id)))
            invalid();
        if(Object.hasOwn(s,'authoredChoiceConsequences'))validatePublicChoiceConsequences(s.authoredChoiceConsequences,s.authoredChoices,cast);
        if(Object.hasOwn(s,'authoredChoices'))for(const choice of validateContentAuthoredChoices(s.authoredChoices)){
            if(decisionIds.has(choice.decisionPointId))invalid();decisionIds.add(choice.decisionPointId);
            for(const option of choice.options){if(optionIds.has(option.optionId))invalid();optionIds.add(option.optionId);}
        }
    }
    if(Object.hasOwn(d,'worldAuthoring')){const authoring=validateContentWorldAuthoring(d.worldAuthoring,ids,sceneIds);if(authoring.gameplay)validateContentWorldGameplay(authoring.gameplay,d as ContentDefinition);}
    if(Object.hasOwn(d,'directorConfiguration')){if(!Object.hasOwn(d,'worldAuthoring'))invalid();validateDirectorConfiguration(d.directorConfiguration,sceneIds);}
    if(Object.hasOwn(d,'worldAuthoring'))validateWorldAuthoringGraph(d as ContentDefinition);else validatePublicSceneGraph(d as ContentDefinition);
    emptyManifest(d.sourceManifest, 'source');
    emptyManifest(d.assetManifest, 'asset');
    const c = closed(d.compatibilityRequirements, ['minReaderProtocol', 'presentationSchemaVersion', 'requiredCueKinds', 'decisionSemantics', 'approvedFallbackSemanticIdentity']);
    const kinds = array(c.requiredCueKinds, 11);
    if (c.minReaderProtocol !== '1' || c.presentationSchemaVersion !== '1' || c.decisionSemantics !== 'core_validated_idempotent_v1' || typeof c.approvedFallbackSemanticIdentity !== 'string' || !hash.test(c.approvedFallbackSemanticIdentity) || !kinds.length || new Set(kinds).size !== kinds.length || kinds.some(kind => typeof kind !== 'string' || !cueKinds.includes(kind)))
        invalid();
    if (new TextEncoder().encode(canonicalJson(d)).byteLength > 983040)
        invalid();
    return value as ContentDefinition;
}
export async function draftEntityTag(metadata: Readonly<{packageId:string;draftId:string;revision:number;contentHash:string;locale:string}>): Promise<string> {
    const {packageId,draftId,revision,contentHash,locale}=metadata;
    const digest = await jsonFingerprint({ kind: 'dreamecho.content.draft_etag.v1',packageId,draftId,revision,contentHash,locale });
    const bytes = digest.slice(7).match(/../g)!.map(value => Number.parseInt(value, 16));
    return `"de-draft-${btoa(String.fromCharCode(...bytes)).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '')}"`;
}
async function metadata(value: unknown): Promise<ContentDraftMetadata> {
    const m = closed(value, metadataFields);
    if (!typed(m.packageId, 'package') || !typed(m.draftId, 'draft') || m.revision !== 1 || typeof m.contentHash !== 'string' || !hash.test(m.contentHash) || typeof m.locale !== 'string' || m.locale.length > 35 || !locale.test(m.locale) || typeof m.etag !== 'string')
        invalid();
    const { etag, ...original } = m as ContentDraftMetadata;
    if (etag !== await draftEntityTag(original))
        invalid();
    return m as ContentDraftMetadata;
}
export function snapshotMetadata(snapshot: ContentDraftSnapshot): ContentDraftMetadata {
    if (snapshot.availability === 'erased')
        return snapshot.metadata;
    const { packageId, draftId, revision, contentHash, etag } = snapshot.package;
    return { packageId, draftId, revision, contentHash, etag, locale: snapshot.locale };
}
export async function decodeDraftPackage(value: unknown, originalLocale: string): Promise<ContentPackage> {
    const p = closed(value, ['packageId', 'draftId', 'revision', 'contentHash', 'definition', 'etag', 'status']);
    if (p.status !== 'draft')
        invalid();
    const m = await metadata({ packageId: p.packageId, draftId: p.draftId, revision: p.revision, contentHash: p.contentHash, etag: p.etag, locale: originalLocale });
    const definition = validateDraftDefinition(p.definition);
    await validateGameplayAssemblyConfiguration(definition);
    if (await jsonFingerprint(definition) !== m.contentHash)
        invalid();
    return structuredClone(p) as ContentPackage;
}
export async function decodeDraftSnapshot(value: unknown): Promise<ContentDraftSnapshot> {
    if (!value || typeof value !== 'object')
        invalid();
    if ((value as RecordJSON).availability === 'available') {
        const s = closed(value, ['availability', 'package', 'locale']);
        if (typeof s.locale !== 'string' || !locale.test(s.locale))
            invalid();
        return { availability: 'available', package: await decodeDraftPackage(s.package, s.locale), locale: s.locale } as ContentDraftSnapshot;
    }
    const s = closed(value, ['availability', 'erasureScope', 'metadata', 'erasedAt']);
    if (s.availability !== 'erased' || (s.erasureScope !== 'logical_revision' && s.erasureScope !== 'owner_body_hash') || !timestamp(s.erasedAt))
        invalid();
    await metadata(s.metadata);
    return structuredClone(s) as ContentDraftSnapshot;
}
export async function decodeDraftCreation(value: unknown, original?: Readonly<{
    idempotencyKey: string;
    requestFingerprint: string;
}>): Promise<ContentPackageCreationReadResult> {
    if (!value || typeof value !== 'object')
        invalid();
    if ((value as RecordJSON).kind === 'not_located') {
        const absent = closed(value, ['kind', 'resultIsNoncommitProof']);
        if (absent.resultIsNoncommitProof !== false)
            invalid();
        return { kind: 'not_located', resultIsNoncommitProof: false };
    }
    const result = closed(value, ['kind', 'receipt', 'snapshot']);
    if (result.kind !== 'located')
        invalid();
    const receipt = closed(result.receipt, ['operationId', 'operationType', 'targetId', 'idempotencyKey', 'requestFingerprint', 'metadata', 'createdAt']);
    if (!typed(receipt.operationId, 'operation') || receipt.operationType !== 'package.create' || receipt.targetId !== 'content-packages' || typeof receipt.idempotencyKey !== 'string' || !key.test(receipt.idempotencyKey) || typeof receipt.requestFingerprint !== 'string' || !hash.test(receipt.requestFingerprint) || !timestamp(receipt.createdAt))
        invalid();
    const originalMetadata = await metadata(receipt.metadata);
    const snapshot = await decodeDraftSnapshot(result.snapshot);
    if (canonicalJson(originalMetadata) !== canonicalJson(snapshotMetadata(snapshot)) || (original && (receipt.idempotencyKey !== original.idempotencyKey || receipt.requestFingerprint !== original.requestFingerprint)))
        invalid();
    if (snapshot.availability === 'available' && await jsonFingerprint({ kind: 'dreamecho.content.package.create.v1', request: { definition: snapshot.package.definition, locale: snapshot.locale } }) !== receipt.requestFingerprint)
        invalid();
    return structuredClone({ ...result, snapshot }) as ContentPackageCreationReadResult;
}
