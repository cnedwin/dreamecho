import {ApiError} from './api-error.ts';
export {ApiError} from './api-error.ts';
import {requestAuthorCapabilityQuote} from './author-capability-quotes.ts';
import type {AuthorCapabilityQuoteRequestV2} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {MemoryRecordPageV2} from '../../dreamecho-sdk-typescript/generated/types.ts';
import { SessionManager, type NetworkPort, type SessionCredentials } from '../../dreamecho-client-core/src/index.ts';
import type{GenerationAdoptionRequestV1,GenerationAdoptionOriginalQueryV1,GenerationAdoptionLocatedV1,GenerationAdoptionOriginalResultV1,PerformanceAuthorResultBodyV1}from '../../dreamecho-sdk-typescript/generated/types.ts';
import{validateGenerationAdoptionRequest,validateGenerationAdoptionQuery,validateGenerationAdoptionReview,generationAdoptionFingerprint,decodeGenerationAdoption,decodeGenerationAdoptionProblem,type GenerationAdoptionApi}from './generation-adoption.ts';
import { sessionNetwork, SessionExpiredError } from './session-network.ts';
import { decodeDraftCreation, decodeDraftPackage, decodeDraftSnapshot } from './content-drafts.ts';
import { contentPackageRequestFingerprint, jsonFingerprint, canonicalJson } from './fingerprint.ts';
import { contentDraftUpdateFingerprint } from './fingerprint.ts';
import { decodeDraftHead,decodeDraftUpdate,decodeRevisionSnapshot } from './content-revisions.ts';
import {decodeCharacterAssetHead,decodeCharacterAssetSnapshot,decodeCharacterAssetWrite,decodeCharacterAssetOriginal,decodeCharacterAssetList} from './character-assets.ts';
import {decodeContentPackageList} from './content-catalog.ts';
import {validatePerformancePolicyDefinition,validatePerformancePolicyOriginalQuery,decodePerformancePolicySnapshot,decodePerformancePolicyWrite,decodePerformancePolicyOriginal,type PerformancePolicyApi} from './performance-policies.ts';
import {readPerformancePolicyJson} from './performance-policy-json.ts';
import {performancePolicyCreateFingerprint,performancePolicyUpdateFingerprint} from './fingerprint.ts';
import {memoryRecordsQuery,decodeMemoryRecordPage,decodeMemoryLearningSettings,decodeMemoryLearningReceipt,decodeMemoryLearningOriginal,type MemoryRecordQuery,type MemoryWorldScope,type LearningOriginal} from './memory-review.ts';
import type {MemoryLearningSettings,MemoryLearningSettingsReceipt,MemoryLearningSettingsOriginalResult} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {decodePlayerGameplayState,type PlayerGameplayState} from './player-gameplay.ts';
import type {CreatePerformancePolicyRequest,UpdatePerformancePolicyRequest,PerformancePolicyOriginalReadQueryV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {ReplacePerformancePreferencesRequest,PerformancePreferenceOriginalReadQueryV1,GrantAccountEntitlementRequest,RevokeAccountEntitlementRequest,AccountEntitlementOriginalReadQueryV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validateReplacePerformancePreferencesRequest,validateGrantAccountEntitlementRequest,validateRevokeAccountEntitlementRequest,validatePerformancePreferenceOriginalQuery,validateAccountEntitlementOriginalQuery,decodeCustomerPerformanceCatalog,decodeCustomerPerformanceAccountState,decodePerformancePreferenceWrite,decodePerformancePreferenceOriginal,decodeAccountEntitlementWrite,decodeAccountEntitlementOriginal,decodePerformanceAccountIssuerContext,performancePreferenceFingerprint,accountEntitlementGrantFingerprint,accountEntitlementRevokeFingerprint,readPerformanceAccountJson,validatePerformanceAccountTransport,decodePerformanceAccountProblem,type PerformanceAccountApi} from './performance-accounts.ts';
import type {CreatePerformanceRetailQuoteRequest,PerformanceRetailQuoteOriginalReadQueryV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validatePerformanceRetailQuoteRequest,validatePerformanceRetailQuoteOriginalQuery,performanceRetailQuoteCreateFingerprint,authoringPerformanceRetailQuoteCreateFingerprint,decodePerformanceRetailQuoteWrite,decodePerformanceRetailQuoteOriginal,readPerformanceQuoteJson,validatePerformanceQuoteTransport,decodePerformanceQuoteProblem,type PerformanceQuoteApi} from './performance-quotes.ts';
import type {CreateAuthoringPerformanceOperationRequestV1,PerformanceRetailQuoteV1,PerformanceAdmissionOriginalReadQueryV1,PerformanceTerminalOriginalReadQueryV1,RequestAuthoringPerformanceCancellationV1,PerformanceCancellationOriginalReadQueryV1,PerformanceAuthorResultBodyReadQueryV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {validateAuthoringPerformanceOperationRequest,capturePerformanceGenerationQuote,capturePerformanceGenerationProof,authoringPerformanceOperationFingerprint,validatePerformanceAdmissionOriginalQuery,decodePerformanceAdmissionWrite,decodePerformanceAdmissionOriginal,validatePerformanceTerminalOriginalQuery,decodePerformanceTerminalOriginal,decodePerformanceOperationState,validatePerformanceCancellationRequest,performanceCancellationFingerprint,validatePerformanceCancellationOriginalQuery,decodePerformanceCancellationWrite,decodePerformanceCancellationOriginal,validatePerformanceAuthorResultQuery,decodePerformanceAuthorResultBody,decodePerformanceAuthorWallet,decodePerformanceGenerationReadiness,validatePerformanceGenerationBoundProof,readPerformanceGenerationJson,validatePerformanceGenerationTransport,decodePerformanceGenerationProblem,type PerformanceGenerationApi,type PerformanceGenerationOperationProof} from './performance-generations.ts';
import {frozenPlaytest,readPrivateJson,decodePrivateProblem,decodePrivateDescriptor,decodePrivateGrantOriginal,decodePrivateWorldOriginal,decodeWorldEntryView,validatePrivateRequest} from './private-playtest.ts';
import {privatePlaytestGrantCreateFingerprint,privatePlaytestGrantRevokeFingerprint,privatePlaytestWorldCreateFingerprint} from './fingerprint.ts';
import type {CreatePrivatePlaytestGrantRequest,RevokePrivatePlaytestGrantRequest,PrivatePlaytestGrantOriginalReadQuery,PrivatePlaytestGrantOriginalReadResult,PrivatePlaytestGrantWrite,PrivatePlaytestDescriptor,CreatePrivatePlaytestWorldRequest,PrivatePlaytestWorldLocated,PrivatePlaytestWorldOriginalReadQuery,PrivatePlaytestWorldOriginalReadResult,WorldEntryView,PrivatePlaytestGrantMetadata} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {ContentPackageListQuery,ContentPackageList} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {characterAssetCreateFingerprint,characterAssetUpdateFingerprint,characterAssetArchiveFingerprint} from './fingerprint.ts';
import type {CreateCharacterAssetRequest,UpdateCharacterAssetRequest,ArchiveCharacterAssetRequest,CharacterAssetWriteResult,CharacterAssetHead,CharacterAssetSnapshot,CharacterAssetRevisionReadQuery,CharacterAssetOriginalReadQuery,CharacterAssetOriginalReadResult,CharacterAssetListQuery,CharacterAssetList} from '../../dreamecho-sdk-typescript/generated/types.ts';
import { decodeCurrentExplicitPreferences, decodeExplicitPreferenceReceipt, decodeExplicitPreferenceCommand, decodeExplicitPreferenceSource } from './explicit-preferences.ts';
import { explicitPreferenceSettingFingerprint, profileCorrectionFingerprint, explicitPreferenceForgetFingerprint } from './fingerprint.ts';
import type { ExplicitPreferenceSettingRequest, ExplicitPreferenceSettingReceipt, ProfileCorrectionRequest, ProfileCorrectionReceipt, ExplicitPreferenceForgetRequest, ExplicitPreferenceForgetReceipt, ExplicitPreferenceCommandReadQuery, ExplicitPreferenceCommandReadResult, ExplicitPreferenceSourceReadQuery, ExplicitPreferenceSourceReadResult } from '../../dreamecho-sdk-typescript/generated/types.ts';
export { sessionNetwork } from './session-network.ts';
import type { ActionQuote, ActionQuoteReadQuery, ActionQuoteReadResult, ContentPackage, ContentDraftSnapshot, ContentPackageCreationReadQuery, ContentPackageCreationReadResult, ContentPackageCreationErased, CreateActionQuoteRequest, CreateContentPackageRequest, CreateWorldInstanceRequest, CreateWorldInstanceResponse, CurrentProfiles, MemoryRecordPage, PresentationReadQuery, PresentationReadResult, Publication, PublicationRequest, Run, Wallet, WorldInstance,WorldCreationReadQuery,WorldCreationReadResult } from '../../dreamecho-sdk-typescript/generated/types.ts';
import type { ContentDraftHead,ContentDraftUpdateLocated,ContentDraftUpdateErased,ContentDraftUpdateReadQuery,ContentDraftUpdateReadResult,ContentRevisionSnapshot,ContentDraftRevisionReadQuery,UpdateContentDraftRequest } from '../../dreamecho-sdk-typescript/generated/types.ts';

/** A trusted development host installs this in memory. It is never read from a URL or storage. */
export type DevelopmentBootstrap = SessionCredentials & Readonly<{ contentHash: string }>;
export function readDevelopmentBootstrap(value: unknown): DevelopmentBootstrap | null {
  if (!value || typeof value !== 'object') return null;
  const data = value as Record<string, unknown>;
  if (typeof data.principalId !== 'string' || !data.principalId || typeof data.accessToken !== 'string' || !data.accessToken || !Number.isSafeInteger(data.sessionEpoch) || Number(data.sessionEpoch) < 0 || typeof data.contentHash !== 'string' || !/^sha256:[a-f0-9]{64}$/.test(data.contentHash)) return null;
  return Object.freeze({principalId:data.principalId,sessionEpoch:Number(data.sessionEpoch),accessToken:data.accessToken,contentHash:data.contentHash});
}

export type StudioDevelopmentBootstrap=SessionCredentials&Readonly<{kind:'authoring'|'operations'}>;
export function readStudioDevelopmentBootstrap(value:unknown):StudioDevelopmentBootstrap|null{
  if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype||!['kind','principalId','sessionEpoch','accessToken'].every(k=>Object.hasOwn(value,k)))return null;
  const data=value as Record<string,unknown>;
  if(Object.keys(data).length!==4||(data.kind!=='authoring'&&data.kind!=='operations')||typeof data.principalId!=='string'||!/^de_principal_[0-9a-hjkmnp-tv-z]{26}$/.test(data.principalId)||!Number.isSafeInteger(data.sessionEpoch)||Number(data.sessionEpoch)<0||typeof data.accessToken!=='string'||!data.accessToken.startsWith('de_local_')||data.accessToken.length<40||data.accessToken.length>8192)return null;
  return Object.freeze({kind:data.kind,principalId:data.principalId,sessionEpoch:Number(data.sessionEpoch),accessToken:data.accessToken});
}

export interface DreamEchoApi {
  createPrivatePlaytestGrant(packageId:string,request:CreatePrivatePlaytestGrantRequest,key:string):Promise<PrivatePlaytestGrantWrite>;
  revokePrivatePlaytestGrant(grantId:string,request:RevokePrivatePlaytestGrantRequest,key:string,ifMatch:string):Promise<PrivatePlaytestGrantWrite>;
  readPrivatePlaytestGrantOriginal(query:PrivatePlaytestGrantOriginalReadQuery):Promise<PrivatePlaytestGrantOriginalReadResult>;
  getPrivatePlaytest(grantId:string):Promise<PrivatePlaytestDescriptor>;
  createPrivatePlaytestWorld(grantId:string,request:CreatePrivatePlaytestWorldRequest,key:string,grant?:PrivatePlaytestGrantMetadata):Promise<PrivatePlaytestWorldLocated>;
  readPrivatePlaytestWorldOriginal(query:PrivatePlaytestWorldOriginalReadQuery,grant?:PrivatePlaytestGrantMetadata):Promise<PrivatePlaytestWorldOriginalReadResult>;
  getWorldEntryView(instanceId:string,grant?:PrivatePlaytestGrantMetadata,branchId?:string):Promise<WorldEntryView>;
  createWorld(request: CreateWorldInstanceRequest, originalKey: string): Promise<CreateWorldInstanceResponse>;
  readWorldCreation(request: WorldCreationReadQuery): Promise<WorldCreationReadResult>;
  world(instanceId: string): Promise<WorldInstance>;
  quote(request: CreateActionQuoteRequest, originalKey: string): Promise<ActionQuote>;
  readActionQuote(request: ActionQuoteReadQuery): Promise<ActionQuoteReadResult>;
  run(runId: string): Promise<Run>;
  presentation(request: PresentationReadQuery): Promise<PresentationReadResult>;
  wallet(): Promise<Wallet>;
  memories(): Promise<MemoryRecordPage>;
  profiles(): Promise<CurrentProfiles>;
  currentExplicitPreferences(): Promise<CurrentProfiles>;
  setExplicitPreference(request: ExplicitPreferenceSettingRequest, originalKey: string): Promise<ExplicitPreferenceSettingReceipt>;
  correctExplicitPreference(request: ProfileCorrectionRequest, originalKey: string): Promise<ProfileCorrectionReceipt>;
  forgetExplicitPreference(request: ExplicitPreferenceForgetRequest, originalKey: string): Promise<ExplicitPreferenceForgetReceipt>;
  readExplicitPreferenceCommand(query: ExplicitPreferenceCommandReadQuery): Promise<ExplicitPreferenceCommandReadResult>;
  readExplicitPreferenceSource(query: ExplicitPreferenceSourceReadQuery): Promise<ExplicitPreferenceSourceReadResult>;
  createPackage(request: CreateContentPackageRequest, originalKey: string): Promise<ContentPackage|ContentPackageCreationErased>;
  contentPackage(packageId:string):Promise<ContentDraftSnapshot>;
  readContentPackageCreation(query:ContentPackageCreationReadQuery):Promise<ContentPackageCreationReadResult>;
  contentDraftHead(packageId:string):Promise<ContentDraftHead>;
  updateContentDraft(packageId:string,request:UpdateContentDraftRequest,originalKey:string,originalIfMatch:string):Promise<ContentDraftUpdateLocated|ContentDraftUpdateErased>;
  readContentDraftRevision(query:ContentDraftRevisionReadQuery):Promise<ContentRevisionSnapshot>;
  readContentDraftUpdate(query:ContentDraftUpdateReadQuery):Promise<ContentDraftUpdateReadResult>;
  publish(packageId: string, request: PublicationRequest, originalKey: string, etag: string): Promise<Publication>;
  createCharacterAsset(request:CreateCharacterAssetRequest,originalKey:string):Promise<CharacterAssetWriteResult>;
  getCharacterAssetHead(characterAssetId:string):Promise<CharacterAssetHead>;
  updateCharacterAsset(characterAssetId:string,request:UpdateCharacterAssetRequest,originalKey:string,originalIfMatch:string):Promise<CharacterAssetWriteResult>;
  archiveCharacterAsset(characterAssetId:string,request:ArchiveCharacterAssetRequest,originalKey:string,originalIfMatch:string):Promise<CharacterAssetWriteResult>;
  readCharacterAssetRevision(query:CharacterAssetRevisionReadQuery):Promise<CharacterAssetSnapshot>;
  readCharacterAssetOriginal(query:CharacterAssetOriginalReadQuery):Promise<CharacterAssetOriginalReadResult>;
  listCharacterAssets(query:CharacterAssetListQuery):Promise<CharacterAssetList>;
  listContentPackages(query:ContentPackageListQuery):Promise<ContentPackageList>;
}

/** Canonical routes only. Fetches are scoped to the same configured Core origin. */
export class FetchDreamEchoApi implements DreamEchoApi,PerformancePolicyApi,PerformanceAccountApi,PerformanceQuoteApi,PerformanceGenerationApi,GenerationAdoptionApi {
  readonly network: NetworkPort;
  readonly session: SessionManager;
  constructor(session: SessionManager, network: NetworkPort) {
    const url = new URL(network.baseUrl);
    if (!['http:','https:'].includes(url.protocol) || url.username || url.password) throw new Error('Invalid Core origin');
    this.session=session; this.network=sessionNetwork(session,{...network,baseUrl:url.origin});
  }
  createPrivatePlaytestGrant=(id:string,request:CreatePrivatePlaytestGrantRequest,key:string)=>{const body=frozenPlaytest(request);return this.#privateRequest<PrivatePlaytestGrantWrite>(`/content-packages/${encodeURIComponent(id)}/private-playtest-grants`,'POST',body,key,undefined,async(value,status)=>{if(status!==201)throw Error('Original grant receipt required');const result=await decodePrivateGrantOriginal(value,{operationType:'playtest.grant.create',targetId:id,idempotencyKey:key,requestFingerprint:await privatePlaytestGrantCreateFingerprint(id,body),request:body});if(result.kind!=='located')throw Error('Original grant missing');return result;});};
  revokePrivatePlaytestGrant=(id:string,request:RevokePrivatePlaytestGrantRequest,key:string,ifMatch:string)=>{const body=frozenPlaytest(request);return this.#privateRequest<PrivatePlaytestGrantWrite>(`/private-playtest-grants/${encodeURIComponent(id)}/revocations`,'POST',body,key,ifMatch,async(value,status)=>{if(status!==200)throw Error('Original revocation receipt required');const result=await decodePrivateGrantOriginal(value,{operationType:'playtest.grant.revoke',targetId:id,idempotencyKey:key,requestFingerprint:await privatePlaytestGrantRevokeFingerprint(id,ifMatch,body),request:body,ifMatch});if(result.kind!=='located')throw Error('Original revocation missing');return result;});};
  readPrivatePlaytestGrantOriginal=(query:PrivatePlaytestGrantOriginalReadQuery)=>{const original=frozenPlaytest(query);return this.#privateRequest<PrivatePlaytestGrantOriginalReadResult>('/private-playtest-grant-original-read-queries','POST',original,undefined,undefined,(value,status)=>{if(status!==200)throw Error('Original query status');return decodePrivateGrantOriginal(value,original);});};
  getPrivatePlaytest=(id:string)=>this.#privateRequest<PrivatePlaytestDescriptor>(`/private-playtests/${encodeURIComponent(id)}`,'GET',undefined,undefined,undefined,(value,status)=>{if(status!==200)throw Error('Descriptor status');return decodePrivateDescriptor(value,id);});
  createPrivatePlaytestWorld=(id:string,request:CreatePrivatePlaytestWorldRequest,key:string,grant?:PrivatePlaytestGrantMetadata)=>{const body=frozenPlaytest(request),expected=grant?frozenPlaytest(grant):undefined,binding=this.session.capture();return this.#privateRequest<PrivatePlaytestWorldLocated>(`/private-playtests/${encodeURIComponent(id)}/world-instances`,'POST',body,key,undefined,async(value,status)=>{if(status!==201)throw Error('Original opening receipt required');const result=await decodePrivateWorldOriginal(value,{operationType:'playtest.world.create',targetId:id,idempotencyKey:key,requestFingerprint:await privatePlaytestWorldCreateFingerprint(id,body)},{...binding,...(expected?{grant:expected}:{})});if(result.kind!=='located')throw Error('Original opening missing');return result;});};
  readPrivatePlaytestWorldOriginal=(query:PrivatePlaytestWorldOriginalReadQuery,grant?:PrivatePlaytestGrantMetadata)=>{const original=frozenPlaytest(query),expected=grant?frozenPlaytest(grant):undefined,binding=this.session.capture();return this.#privateRequest<PrivatePlaytestWorldOriginalReadResult>('/private-playtest-world-creation-read-queries','POST',original,undefined,undefined,(value,status)=>{if(status!==200)throw Error('Original query status');return decodePrivateWorldOriginal(value,original,{...binding,...(expected?{grant:expected}:{})});});};
  getWorldEntryView=(id:string,grant?:PrivatePlaytestGrantMetadata,branchId?:string)=>{const binding=this.session.capture(),expected=grant?frozenPlaytest(grant):undefined;if(branchId&&!/^de_branch_[0-9a-hjkmnp-tv-z]{26}$/.test(branchId))throw Error('Invalid child branch');return this.#privateRequest<WorldEntryView>(`/world-instances/${encodeURIComponent(id)}/entry-view${branchId?`?branchId=${encodeURIComponent(branchId)}`:''}`,'GET',undefined,undefined,undefined,async(value,status)=>{if(status!==200)throw Error('Entry status');const entry=await decodeWorldEntryView(value,{...binding,instanceId:id,...(expected?{grant:expected}:{})});if(entry.kind==='available'&&branchId&&entry.binding.scope.branchId!==branchId)throw Error('Child entry mismatch');return entry;});};
  async #privateRequest<T>(path:string,method:string,body:unknown,key:string|undefined,etag:string|undefined,decode:(value:unknown,status:number)=>Promise<T>):Promise<T>{
    try{validatePrivateRequest(path,body,key,etag);}catch{throw new ApiError('rejected','Invalid private playtest request.');}
    const serialized=body===undefined?undefined:canonicalJson(body);if(serialized!==undefined&&new TextEncoder().encode(serialized).byteLength>16384)throw new ApiError('rejected','This playtest request is too large.');
    const binding=this.session.capture(),abort=new AbortController(),release=this.session.trackAbort(binding,abort);const timer=setTimeout(()=>abort.abort(),this.network.timeoutMs??15000);const headers:Record<string,string>={Authorization:this.session.authorization(binding),Accept:'application/json'};if(serialized!==undefined)headers['Content-Type']='application/json';if(key)headers['Idempotency-Key']=key;if(etag)headers['If-Match']=etag;
    try{const response=await this.network.fetch(`${this.network.baseUrl}/api/dreamecho/v1${path}`,{method,headers,...(serialized===undefined?{}:{body:serialized}),signal:abort.signal,redirect:'error',credentials:'omit'});this.session.assertCurrent(binding);let value:unknown;try{if(!response.headers.get('Content-Type')?.includes(response.ok?'application/json':'application/problem+json')&&!response.headers.get('Content-Type')?.includes('application/json'))throw Error('Response media');value=await readPrivateJson(response);}catch{throw new ApiError('invalid_response','Core returned an invalid playtest response.');}this.session.assertCurrent(binding);
      if(!response.ok){let proof;try{proof=decodePrivateProblem(value,response.status,!!key);}catch{throw new ApiError('invalid_response','Core returned an invalid playtest problem.');}const kind=response.status===403?'forbidden':response.status===401?'authentication':response.status>=500?'unavailable':response.status===409||response.status===412?'conflict':'rejected';const error=new ApiError(kind,'Core could not complete this playtest request. Inspect the original operation when its outcome is uncertain.',response.status);error.playtestCode=proof.code;error.playtestDetails=proof.details;throw error;}
      try{const result=await decode(value,response.status);this.session.assertCurrent(binding);return result;}catch{throw new ApiError('invalid_response','Core returned an invalid playtest proof.');}
    }catch(error){if(error instanceof SessionExpiredError)throw new ApiError('authentication',error.message,401);if(error instanceof ApiError)throw error;throw new ApiError('unavailable','Core is unavailable or the session changed. Inspect the original playtest operation.');}finally{clearTimeout(timer);release();}
  }
  createWorld = (request: CreateWorldInstanceRequest, key: string) => this.#request<CreateWorldInstanceResponse>('/world-instances', 'POST', request, key);
  readWorldCreation = (request:WorldCreationReadQuery) => this.#request<WorldCreationReadResult>('/world-creation-read-queries','POST',request);
  world = (id: string) => this.#request<WorldInstance>(`/world-instances/${encodeURIComponent(id)}`);
  quote = (request: CreateActionQuoteRequest, key: string) => this.#request<ActionQuote>('/action-quotes','POST',request,key);
  readActionQuote = (request: ActionQuoteReadQuery) => this.#request<ActionQuoteReadResult>('/action-quote-read-queries','POST',request);
  run = (id: string) => this.#request<Run>(`/runs/${encodeURIComponent(id)}`);
  presentation = (request: PresentationReadQuery) => this.#request<PresentationReadResult>('/presentation-read-queries','POST',request);
  getPlayerGameplayState=(branchId:string)=>this.#request<PlayerGameplayState>(`/timeline-branches/${encodeURIComponent(branchId)}/gameplay`,'GET',undefined,undefined,undefined,async value=>decodePlayerGameplayState(value,branchId),false,true);
  wallet = () => this.#request<Wallet>('/wallets/current');
  listMemoryRecords=(query:MemoryRecordQuery)=>{const q=memoryRecordsQuery(query),binding=this.session.capture(),params=new URLSearchParams({instanceId:q.instanceId,branchId:q.branchId,observerCharacterId:q.observerCharacterId,limit:String(q.limit??20)});if(q.cursor)params.set('cursor',q.cursor);return this.#request<MemoryRecordPageV2>(`/memory-records?${params}`,'GET',undefined,undefined,undefined,(value,status)=>{if(status!==200)throw Error('Current memory page required');return decodeMemoryRecordPage(value,q,binding.principalId);},false,true);};
  getMemoryLearningSettings=(scope:MemoryWorldScope)=>this.#request<MemoryLearningSettings>(`/timeline-branches/${encodeURIComponent(scope.branchId)}/memory-learning-settings?${new URLSearchParams({instanceId:scope.instanceId})}`,'GET',undefined,undefined,undefined,async(value,status)=>{if(status!==200)throw Error('Current learning setting required');return decodeMemoryLearningSettings(value,scope);},false,true);
  setMemoryLearningSettings=(original:LearningOriginal)=>this.#request<MemoryLearningSettingsReceipt>(`/timeline-branches/${encodeURIComponent(original.scope.branchId)}/memory-learning-settings`,'POST',original.request,original.query.idempotencyKey,undefined,async(value,status)=>{if(status!==201)throw Error('Original setting receipt required');return decodeMemoryLearningReceipt(value,original);},false,true);
  readOriginalMemoryLearningSettings=(original:LearningOriginal)=>this.#request<MemoryLearningSettingsOriginalResult>(`/timeline-branches/${encodeURIComponent(original.scope.branchId)}/memory-learning-settings/original`,'POST',original.query,undefined,undefined,async(value,status)=>{if(status!==200)throw Error('Original learning setting query required');return decodeMemoryLearningOriginal(value,original);},false,true);
  memories = () => this.#request<MemoryRecordPage>('/memory-records');
  profiles = () => this.#request<CurrentProfiles>('/profiles/current');
  currentExplicitPreferences = () => {const binding=this.session.capture();return this.#request<CurrentProfiles>('/profiles/current?view=user_preference','GET',undefined,undefined,undefined,value=>decodeCurrentExplicitPreferences(value,binding.principalId),false,true);};
  setExplicitPreference = (request:ExplicitPreferenceSettingRequest,key:string) => {const body=structuredClone(request);return this.#request<ExplicitPreferenceSettingReceipt>('/explicit-preference-settings','POST',body,key,undefined,async(value,status)=>{if(status!==201)throw Error('Original preference receipt required');return await decodeExplicitPreferenceReceipt(value,{operationType:'profile.preference.set',idempotencyKey:key,requestFingerprint:await explicitPreferenceSettingFingerprint(body)},body) as ExplicitPreferenceSettingReceipt;},false,true);};
  correctExplicitPreference = (request:ProfileCorrectionRequest,key:string) => {const body=structuredClone(request);return this.#request<ProfileCorrectionReceipt>('/profile-corrections','POST',body,key,undefined,async(value,status)=>{if(status!==201)throw Error('Original correction receipt required');return await decodeExplicitPreferenceReceipt(value,{operationType:'profile.correct',idempotencyKey:key,requestFingerprint:await profileCorrectionFingerprint(body)},body) as ProfileCorrectionReceipt;},false,true);};
  forgetExplicitPreference = (request:ExplicitPreferenceForgetRequest,key:string) => {const body=structuredClone(request);return this.#request<ExplicitPreferenceForgetReceipt>('/explicit-preference-erasures','POST',body,key,undefined,async(value,status)=>{if(status!==201)throw Error('Original forget receipt required');return await decodeExplicitPreferenceReceipt(value,{operationType:'profile.preference.forget',idempotencyKey:key,requestFingerprint:await explicitPreferenceForgetFingerprint(body)},body) as ExplicitPreferenceForgetReceipt;},false,true);};
  readExplicitPreferenceCommand = (query:ExplicitPreferenceCommandReadQuery) => {const original=structuredClone(query);return this.#request<ExplicitPreferenceCommandReadResult>('/explicit-preference-command-read-queries','POST',original,undefined,undefined,value=>decodeExplicitPreferenceCommand(value,original),false,true);};
  readExplicitPreferenceSource = (query:ExplicitPreferenceSourceReadQuery) => {const original=structuredClone(query);return this.#request<ExplicitPreferenceSourceReadResult>('/explicit-preference-source-read-queries','POST',original,undefined,undefined,value=>decodeExplicitPreferenceSource(value,original),false,true);};
  createPackage = (request: CreateContentPackageRequest, key: string) => this.#request<ContentPackage|ContentPackageCreationErased>('/content-packages','POST',request,key,undefined,async(value,status)=>{
    if(status===410){const result=await decodeDraftCreation(value,{idempotencyKey:key,requestFingerprint:await contentPackageRequestFingerprint(request)});if(result.kind!=='located'||result.snapshot.availability!=='erased'||result.receipt.metadata.locale!==request.locale||result.receipt.metadata.contentHash!==await jsonFingerprint(request.definition))throw new Error('Erased original commitment proof required');return result as ContentPackageCreationErased;}
    if(status!==201)throw new Error('Original draft creation response required');const result=await decodeDraftPackage(value,request.locale);if(result.contentHash!==await jsonFingerprint(request.definition))throw new Error('Original draft content mismatch');return result;
  },true);
  contentPackage = (id:string) => this.#request<ContentDraftSnapshot>(`/content-packages/${encodeURIComponent(id)}`,'GET',undefined,undefined,undefined,async value=>{const snapshot=await decodeDraftSnapshot(value);const packageId=snapshot.availability==='available'?snapshot.package.packageId:snapshot.metadata.packageId;if(packageId!==id)throw new Error('Original package mismatch');return snapshot;});
  readContentPackageCreation = (query:ContentPackageCreationReadQuery) => this.#request<ContentPackageCreationReadResult>('/content-package-creation-read-queries','POST',query,undefined,undefined,value=>decodeDraftCreation(value,query));
  contentDraftHead = (id:string) => this.#request<ContentDraftHead>(`/content-packages/${encodeURIComponent(id)}/draft`,'GET',undefined,undefined,undefined,async(value,_status,headers)=>{const head=await decodeDraftHead(value,id);if(headers.get('ETag')!==head.metadata.etag)throw Error('Current draft tag mismatch');return head;});
  updateContentDraft = (id:string,request:UpdateContentDraftRequest,key:string,ifMatch:string) => {
    const body=structuredClone(request);
    return this.#request<ContentDraftUpdateLocated|ContentDraftUpdateErased>(`/content-packages/${encodeURIComponent(id)}/draft`,'PUT',body,key,ifMatch,async(value,status,headers)=>{
      const result=await decodeDraftUpdate(value,{packageId:id,idempotencyKey:key,requestFingerprint:await contentDraftUpdateFingerprint(id,ifMatch,body),ifMatch,request:body});
      if(result.kind!=='located'||(status!==200&&status!==410)||(status===410&&result.snapshot.availability!=='erased')||headers.get('ETag')!==result.receipt.metadata.etag)throw Error('Original update response mismatch');return result as ContentDraftUpdateLocated|ContentDraftUpdateErased;
    },true);
  };
  readContentDraftRevision = (query:ContentDraftRevisionReadQuery) => {const original=structuredClone(query);return this.#request<ContentRevisionSnapshot>('/content-draft-revision-read-queries','POST',original,undefined,undefined,async value=>{const snapshot=await decodeRevisionSnapshot(value);if(snapshot.metadata.packageId!==original.packageId||snapshot.metadata.revision!==original.revision)throw Error('Historical revision mismatch');return snapshot;});};
  readContentDraftUpdate = (query:ContentDraftUpdateReadQuery) => {const original=structuredClone(query);return this.#request<ContentDraftUpdateReadResult>('/content-draft-update-read-queries','POST',original,undefined,undefined,value=>decodeDraftUpdate(value,original));};
  publish = (id: string, request: PublicationRequest, key: string, etag: string) => this.#request<Publication>(`/content-packages/${encodeURIComponent(id)}/publications`,'POST',request,key,etag);
  createCharacterAsset = (request:CreateCharacterAssetRequest,key:string) => {const body=structuredClone(request);return this.#request<CharacterAssetWriteResult>('/character-assets','POST',body,key,undefined,async(value,status,headers)=>{const proof=await decodeCharacterAssetWrite(value,{operationType:'character.create',targetId:'character-assets',idempotencyKey:key,requestFingerprint:await characterAssetCreateFingerprint(body),request:body});if((status!==201&&status!==410)||(status===410)!==(proof.snapshot.availability==='erased')||headers.get('ETag')!==proof.receipt.metadata.etag)throw Error('Original character creation proof required');return proof;},true,true);};
  getCharacterAssetHead = (id:string) => this.#request<CharacterAssetHead>(`/character-assets/${encodeURIComponent(id)}`,'GET',undefined,undefined,undefined,async(value,status,headers)=>{const head=await decodeCharacterAssetHead(value,id);if(status!==200||headers.get('ETag')!==head.metadata.etag)throw Error('Character head tag mismatch');return head;},false,true);
  updateCharacterAsset = (id:string,request:UpdateCharacterAssetRequest,key:string,ifMatch:string) => {const body=structuredClone(request);return this.#request<CharacterAssetWriteResult>(`/character-assets/${encodeURIComponent(id)}`,'PUT',body,key,ifMatch,async(value,status,headers)=>{const proof=await decodeCharacterAssetWrite(value,{operationType:'character.update',targetId:id,idempotencyKey:key,requestFingerprint:await characterAssetUpdateFingerprint(id,ifMatch,body),ifMatch,request:body});if((status!==200&&status!==410)||(status===410)!==(proof.snapshot.availability==='erased')||headers.get('ETag')!==proof.receipt.metadata.etag)throw Error('Original character update proof required');return proof;},true,true);};
  archiveCharacterAsset = (id:string,request:ArchiveCharacterAssetRequest,key:string,ifMatch:string) => {const body=structuredClone(request);return this.#request<CharacterAssetWriteResult>(`/character-assets/${encodeURIComponent(id)}/archives`,'POST',body,key,ifMatch,async(value,status,headers)=>{const proof=await decodeCharacterAssetWrite(value,{operationType:'character.archive',targetId:id,idempotencyKey:key,requestFingerprint:await characterAssetArchiveFingerprint(id,ifMatch,body),ifMatch,request:body});if((status!==200&&status!==410)||(status===410)!==(proof.snapshot.availability==='erased')||headers.get('ETag')!==proof.receipt.metadata.etag)throw Error('Original character archive proof required');return proof;},true,true);};
  readCharacterAssetRevision = (query:CharacterAssetRevisionReadQuery) => {const original=structuredClone(query);return this.#request<CharacterAssetSnapshot>('/character-asset-revision-read-queries','POST',original,undefined,undefined,async(value,status)=>{const snapshot=await decodeCharacterAssetSnapshot(value);if(status!==200||snapshot.metadata.characterAssetId!==original.characterAssetId||snapshot.metadata.revision!==original.revision)throw Error('Original character revision mismatch');return snapshot;},false,true);};
  readCharacterAssetOriginal = (query:CharacterAssetOriginalReadQuery) => {const original=structuredClone(query);return this.#request<CharacterAssetOriginalReadResult>('/character-asset-original-read-queries','POST',original,undefined,undefined,async(value,status)=>{const result=await decodeCharacterAssetOriginal(value,original);if(status!==200)throw Error('Original character receipt mismatch');return result;},false,true);};
  listCharacterAssets = (query:CharacterAssetListQuery) => {const original=structuredClone(query);return this.#request<CharacterAssetList>('/character-asset-list-queries','POST',original,undefined,undefined,async(value,status)=>{if(status!==200)throw Error('Character page status mismatch');return decodeCharacterAssetList(value,original);},false,true);};
  listContentPackages = (query:ContentPackageListQuery) => {const original=structuredClone(query);return this.#request<ContentPackageList>('/content-package-list-queries','POST',original,undefined,undefined,async(value,status)=>{if(status!==200)throw Error('World directory status mismatch');return decodeContentPackageList(value,original);},false,true);};

  adoptGeneratedContent=async(request:GenerationAdoptionRequestV1,key:string,reviewed:PerformanceAuthorResultBodyV1):Promise<GenerationAdoptionLocatedV1>=>{
    const binding=this.session.capture(),body=validateGenerationAdoptionRequest(request),candidate=structuredClone(reviewed);
    await validateGenerationAdoptionReview(body,candidate);this.session.assertCurrent(binding);
    const query=validateGenerationAdoptionQuery({ownerScopeHash:body.ownerScopeHash,idempotencyKey:key,requestFingerprint:await generationAdoptionFingerprint(body)});
    this.session.assertCurrent(binding);
    const result=await this.#adoptionRequest('/generated-content-adoptions',body,key,binding,query,{request:body,reviewed:candidate});
    if(result.kind!=='located')throw new ApiError('invalid_response','The saved adoption original is missing.');return result;
  };
  readOriginalGeneratedContentAdoption=(query:GenerationAdoptionOriginalQueryV1):Promise<GenerationAdoptionOriginalResultV1>=>{
    const binding=this.session.capture(),original=validateGenerationAdoptionQuery(query);return this.#adoptionRequest('/generated-content-adoption-original-queries',original,undefined,binding,original);
  };
  async #adoptionRequest(path:string,body:unknown,key:string|undefined,binding:ReturnType<SessionManager['capture']>,query:GenerationAdoptionOriginalQueryV1,expected?:Readonly<{request:GenerationAdoptionRequestV1;reviewed:PerformanceAuthorResultBodyV1}>):Promise<GenerationAdoptionOriginalResultV1>{
    this.session.assertCurrent(binding);const abort=new AbortController(),release=this.session.trackAbort(binding,abort),timer=setTimeout(()=>abort.abort(),this.network.timeoutMs??15000);
    try{
      const raw=canonicalJson(body);if(new TextEncoder().encode(raw).length>(key?1048576:4096))throw new ApiError('rejected','The adoption request exceeds its limit.',400);
      const headers:Record<string,string>={Authorization:this.session.authorization(binding),'Content-Type':'application/json',Accept:'application/json'};if(key)headers['Idempotency-Key']=key;
      this.session.assertCurrent(binding);const response=await this.network.fetch(this.network.baseUrl+'/api/dreamecho/v1'+path,{method:'POST',headers,body:raw,signal:abort.signal,redirect:'error',credentials:'omit'});this.session.assertCurrent(binding);
      if(!response.headers.get('Content-Type')?.includes('application/json')||response.headers.get('Cache-Control')!=='no-store'){void response.body?.cancel().catch(()=>{});throw new ApiError('invalid_response','Invalid adoption transport.');}
      const value=await readPerformanceGenerationJson(response,abort.signal,()=>this.session.assertCurrent(binding),16384);this.session.assertCurrent(binding);
      if(!response.ok){try{decodeGenerationAdoptionProblem(value,response.status);}catch{throw new ApiError('invalid_response','Invalid adoption problem.',response.status);}throw new ApiError(response.status===401?'authentication':response.status===403?'forbidden':response.status===409||response.status===412?'conflict':response.status>=500?'unavailable':'rejected','The adoption outcome could not be confirmed. Inspect its original before another write.',response.status);}
      if(response.status!==200&&response.status!==201||response.headers.get('ETag')!==null)throw new ApiError('invalid_response','Invalid adoption response.');
      const proof=await decodeGenerationAdoption(value,query,expected);this.session.assertCurrent(binding);return proof;
    }catch(error){try{this.session.assertCurrent(binding);}catch{throw new ApiError('authentication','The adoption session ended.',401);}if(error instanceof ApiError)throw error;throw new ApiError('unavailable','The adoption outcome is unresolved. Inspect its original.');}
    finally{clearTimeout(timer);release();}
  }

  #policyBody(value:CreatePerformancePolicyRequest|UpdatePerformancePolicyRequest):CreatePerformancePolicyRequest {
    if(!value||typeof value!=='object'||Array.isArray(value)||Object.keys(value).length!==1||!Object.hasOwn(value,'definition'))throw new ApiError('rejected','Invalid policy request.',422);
    return {definition:validatePerformancePolicyDefinition(value.definition)};
  }
  createPerformancePolicy=(request:CreatePerformancePolicyRequest,key:string)=>{
    const body=this.#policyBody(request),publishedBy=this.session.capture().principalId;
    return this.#policyRequest('/performance-policies','POST',body,key,undefined,async(value,status,headers)=>{
      if(status!==201)throw Error('Original creation status required');
      const proof=await decodePerformancePolicyWrite(value,{operationType:'performance_policy.create',targetId:'performance-policies',idempotencyKey:key,requestFingerprint:await performancePolicyCreateFingerprint(body),request:body,publishedBy});
      if(headers.get('ETag')!==proof.receipt.metadata.etag)throw Error('Original policy tag required');return proof;
    });
  };
  updatePerformancePolicy=(policyId:string,request:UpdatePerformancePolicyRequest,key:string,ifMatch:string)=>{
    const body=this.#policyBody(request),publishedBy=this.session.capture().principalId;
    if(!/^de_policy_[0-9a-hjkmnp-tv-z]{26}$(?![\s\S])/.test(policyId)||!/^"dreamecho-performance-policy-[0-9a-f]{64}"$(?![\s\S])/.test(ifMatch))throw new ApiError('rejected','Invalid original policy identity.',422);
    return this.#policyRequest('/performance-policies/'+encodeURIComponent(policyId),'PUT',body,key,ifMatch,async(value,status,headers)=>{
      if(status!==200)throw Error('Original update status required');
      const proof=await decodePerformancePolicyWrite(value,{operationType:'performance_policy.update',targetId:policyId,idempotencyKey:key,requestFingerprint:await performancePolicyUpdateFingerprint(policyId,ifMatch,body),request:body,ifMatch,publishedBy});
      if(headers.get('ETag')!==proof.receipt.metadata.etag)throw Error('Original policy tag required');return proof;
    });
  };
  getCurrentPerformancePolicy=()=>this.#policyRequest('/performance-policies/current','GET',undefined,undefined,undefined,async(value,status,headers)=>{
    if(status!==200)throw Error('Current policy status required');const snapshot=await decodePerformancePolicySnapshot(value);if(headers.get('ETag')!==snapshot.metadata.etag)throw Error('Current policy tag required');return snapshot;
  });
  readOriginalPerformancePolicyOperation=(query:PerformancePolicyOriginalReadQueryV1)=>{
    const original=validatePerformancePolicyOriginalQuery(query),publishedBy=this.session.capture().principalId;
    return this.#policyRequest('/performance-policy-original-read-queries','POST',original,undefined,undefined,async(value,status)=>{if(status!==200)throw Error('Original policy read status required');return decodePerformancePolicyOriginal(value,original,publishedBy);});
  };
  async #policyRequest<T>(path:string,method:string,body:unknown,key:string|undefined,etag:string|undefined,decode:(value:unknown,status:number,headers:Headers)=>Promise<T>):Promise<T>{
    const binding=this.session.capture(),abort=new AbortController(),release=this.session.trackAbort(binding,abort);
    const timer=setTimeout(()=>abort.abort(),this.network.timeoutMs??15000);
    try{
      const raw=body===undefined?undefined:canonicalJson(body);
      if(raw!==undefined&&new TextEncoder().encode(raw).length>270336)throw new ApiError('rejected','Policy request exceeds its size limit.',422);
      if(key!==undefined&&(!/^[A-Za-z0-9_-]{16,128}$(?![\s\S])/.test(key)))throw new ApiError('rejected','Invalid original policy key.',422);
      const headers:Record<string,string>={Authorization:this.session.authorization(binding),Accept:'application/json'};if(raw!==undefined)headers['Content-Type']='application/json';if(key!==undefined)headers['Idempotency-Key']=key;if(etag!==undefined)headers['If-Match']=etag;
      const response=await this.network.fetch(this.network.baseUrl+'/api/dreamecho/v1'+path,{method,headers,...(raw===undefined?{}:{body:raw}),signal:abort.signal,redirect:'error',credentials:'omit'});
      this.session.assertCurrent(binding);
      if(response.status===401||response.status===403){void response.body?.cancel().catch(()=>{});throw new ApiError(response.status===401?'authentication':'forbidden','Current operations authority is required.',response.status);}
      let value:unknown;try{value=await readPerformancePolicyJson(response,abort.signal,()=>this.session.assertCurrent(binding));}catch{throw new ApiError('invalid_response','Core policy response could not be verified.',response.status);}
      this.session.assertCurrent(binding);
      if(!response.ok){const code=value&&typeof value==='object'?(value as Record<string,unknown>).errorCode:undefined;
        const kind=response.status===409&&code==='DREAMECHO_PERFORMANCE_POLICY_REVISION_EXHAUSTED'?'exhausted':response.status===409||response.status===412?'conflict':response.status>=500?'unavailable':'rejected';
        throw new ApiError(kind,'Core could not complete the policy request.',response.status);
      }
      if(response.headers.get('Content-Type')?.split(';')[0]?.trim().toLowerCase()!=='application/json')throw new ApiError('invalid_response','Core returned an unsupported policy response.');
      let result:T;try{result=await decode(value,response.status,response.headers);}catch{throw new ApiError('invalid_response','Core returned an invalid policy proof.',response.status);}
      this.session.assertCurrent(binding);return result;
    }catch(error){if(error instanceof SessionExpiredError)throw new ApiError('authentication',error.message,401);if(error instanceof ApiError)throw error;throw new ApiError('unavailable','The policy outcome could not be confirmed. Inspect the original operation.');}
    finally{clearTimeout(timer);release();}
  }

  #generationInput<T>(value:unknown,validate:(value:unknown)=>T):T{
    try{return validate(value);}catch{throw new ApiError('rejected','Invalid author generation request.',422);}
  }
  createAuthoringPerformanceOperation=(request:CreateAuthoringPerformanceOperationRequestV1,key:string,quote:PerformanceRetailQuoteV1)=>{
    const body=this.#generationInput(request,validateAuthoringPerformanceOperationRequest),reviewed=this.#generationInput(quote,capturePerformanceGenerationQuote);
    return this.#generationRequest('/authoring-performance-operations','POST',body,key,262144,()=>authoringPerformanceOperationFingerprint(body,reviewed),async(value,status,_principal,fingerprint)=>{
      if(status!==202)throw Error('Generation status required.');
      return decodePerformanceAdmissionWrite(value,{operationType:'authoring_performance_operation.create',targetId:'authoring-performance-operations',ownerScopeHash:body.ownerScopeHash,idempotencyKey:key,requestFingerprint:fingerprint,request:body,quote:reviewed});
    });
  };
  readOriginalAuthoringPerformanceOperation=(query:PerformanceAdmissionOriginalReadQueryV1)=>{
    const original=this.#generationInput(query,validatePerformanceAdmissionOriginalQuery);
    return this.#generationRequest('/authoring-performance-operation-original-read-queries','POST',original,undefined,262144,async()=>undefined,async(value,status)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceAdmissionOriginal(value,original);});
  };
  getAuthoringPerformanceOperationState=(operationId:string,proof:PerformanceGenerationOperationProof)=>{
    const captured=this.#generationInput(proof,capturePerformanceGenerationProof);
    return this.#generationRequest('/authoring-performance-operations/'+encodeURIComponent(operationId),'GET',undefined,undefined,262144,()=>validatePerformanceGenerationBoundProof(captured,{operationId}),async(value,status,_principal,checked)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceOperationState(value,operationId,checked);});
  };
  readOriginalAuthoringPerformanceTerminal=(query:PerformanceTerminalOriginalReadQueryV1,proof:PerformanceGenerationOperationProof)=>{
    const original=this.#generationInput(query,validatePerformanceTerminalOriginalQuery),captured=this.#generationInput(proof,capturePerformanceGenerationProof);
    return this.#generationRequest('/authoring-performance-operation-terminal-read-queries','POST',original,undefined,262144,()=>validatePerformanceGenerationBoundProof(captured,original),async(value,status,_principal,checked)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceTerminalOriginal(value,original,checked);});
  };
  requestAuthoringPerformanceCancellation=(operationId:string,request:RequestAuthoringPerformanceCancellationV1,key:string,proof:PerformanceGenerationOperationProof)=>{
    const body=this.#generationInput(request,validatePerformanceCancellationRequest),captured=this.#generationInput(proof,capturePerformanceGenerationProof);
    return this.#generationRequest('/authoring-performance-operations/'+encodeURIComponent(operationId)+'/cancellation-requests','POST',body,key,262144,async()=>({proof:await validatePerformanceGenerationBoundProof(captured,{operationId,ownerScopeHash:body.ownerScopeHash,admissionContentHash:body.admissionContentHash}),fingerprint:await performanceCancellationFingerprint(operationId,body)}),async(value,status,_principal,checked)=>{
      if(status!==200)throw Error('Generation status required.');
      return decodePerformanceCancellationWrite(value,{operationType:'authoring_performance_operation.cancel',targetId:operationId,ownerScopeHash:body.ownerScopeHash,idempotencyKey:key,requestFingerprint:checked.fingerprint},checked.proof,body);
    });
  };
  readOriginalAuthoringPerformanceCancellation=(query:PerformanceCancellationOriginalReadQueryV1,proof:PerformanceGenerationOperationProof)=>{
    const original=this.#generationInput(query,validatePerformanceCancellationOriginalQuery),captured=this.#generationInput(proof,capturePerformanceGenerationProof);
    return this.#generationRequest('/authoring-performance-cancellation-original-read-queries','POST',original,undefined,262144,()=>validatePerformanceGenerationBoundProof(captured,{operationId:original.targetId,ownerScopeHash:original.ownerScopeHash}),async(value,status,_principal,checked)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceCancellationOriginal(value,original,checked);});
  };
  readAuthoringPerformanceResultBody=(query:PerformanceAuthorResultBodyReadQueryV1,proof:PerformanceGenerationOperationProof)=>{
    const original=this.#generationInput(query,validatePerformanceAuthorResultQuery),captured=this.#generationInput(proof,capturePerformanceGenerationProof);
    return this.#generationRequest('/authoring-performance-result-body-read-queries','POST',original,undefined,1052672,async()=>{
      const checked=await validatePerformanceGenerationBoundProof(captured,{operationId:original.operationId,ownerScopeHash:original.ownerScopeHash,admissionContentHash:original.admissionContentHash});
      if(!checked.terminal||checked.terminal.body.kind!=='committed'||checked.terminal.metadata.contentHash!==original.terminalContentHash||checked.terminal.body.result.resultId!==original.resultId||checked.terminal.body.result.contentHash!==original.resultContentHash)throw Error('Generation proof required.');
      return checked;
    },async(value,status,_principal,checked)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceAuthorResultBody(value,original,checked);});
  };
  getAuthoringPerformanceWallet=()=>this.#generationRequest('/authoring-performance-wallet','GET',undefined,undefined,4096,async()=>undefined,async(value,status)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceAuthorWallet(value);});
  getAuthoringPerformanceGenerationReadiness=()=>this.#generationRequest('/authoring-performance-generation-readiness','GET',undefined,undefined,262144,async()=>undefined,async(value,status,principalId)=>{if(status!==200)throw Error('Generation status required.');return decodePerformanceGenerationReadiness(value,{principalId});});
  async #generationRequest<T,P>(path:string,method:string,body:unknown,key:string|undefined,responseLimit:number,prepare:()=>Promise<P>,decode:(value:unknown,status:number,principalId:string,prepared:P)=>Promise<T>):Promise<T>{
    let raw:string|undefined;
    try{validatePerformanceGenerationTransport(key,path==='/authoring-performance-operations'||path.endsWith('/cancellation-requests'));raw=body===undefined?undefined:canonicalJson(body);if(raw!==undefined&&new TextEncoder().encode(raw).length>(path==='/authoring-performance-operations'?270336:4096))throw Error('Request budget');}
    catch{throw new ApiError('rejected','Invalid author generation request.',422);}
    let binding;try{binding=this.session.capture();}catch{throw new ApiError('authentication','Current author generation authority is required.',401);}
    const abort=new AbortController(),release=this.session.trackAbort(binding,abort),timer=setTimeout(()=>abort.abort(),this.network.timeoutMs??15000);
    try{
      let prepared:P;try{prepared=await prepare();}catch{this.session.assertCurrent(binding);throw new ApiError('rejected','Invalid author generation request.',422);}
      this.session.assertCurrent(binding);if(abort.signal.aborted)throw Error('Generation preflight expired');
      const headers:Record<string,string>={Authorization:this.session.authorization(binding),Accept:'application/json'};
      if(raw!==undefined)headers['Content-Type']='application/json';if(key!==undefined)headers['Idempotency-Key']=key;
      this.session.assertCurrent(binding);
      const response=await this.network.fetch(this.network.baseUrl+'/api/dreamecho/v1'+path,{method,headers,...(raw===undefined?{}:{body:raw}),signal:abort.signal,redirect:'error',credentials:'omit'});
      this.session.assertCurrent(binding);
      if(response.status===401||response.status===403){void response.body?.cancel().catch(()=>{});throw new ApiError(response.status===401?'authentication':'forbidden','Current author generation authority is required.',response.status);}
      const media=response.headers.get('Content-Type')?.split(';')[0]?.trim().toLowerCase();
      if(response.headers.has('ETag')||!response.headers.get('Cache-Control')?.split(',').some(value=>value.trim().toLowerCase()==='no-store')||(response.ok?media!=='application/json':media!=='application/json'&&media!=='application/problem+json')){void response.body?.cancel().catch(()=>{});throw new ApiError('invalid_response','Core returned unsupported generation framing.',response.status);}
      let value:unknown;try{value=await readPerformanceGenerationJson(response,abort.signal,()=>this.session.assertCurrent(binding),response.ok?responseLimit:262144);}catch{this.session.assertCurrent(binding);throw new ApiError('invalid_response','Core generation response could not be verified.',response.status);}
      this.session.assertCurrent(binding);
      if(!response.ok){
        let code:string;try{code=decodePerformanceGenerationProblem(value,response.status);}catch{throw new ApiError('invalid_response','Core returned an invalid generation problem.',response.status);}
        const error=new ApiError(response.status===409?'conflict':response.status===410?'suppressed':response.status>=500?'unavailable':'rejected','Core could not complete the generation request. Inspect its original operation before any retry.',response.status);error.performanceGenerationCode=code;throw error;
      }
      let result:T;try{result=await decode(value,response.status,binding.principalId,prepared);}catch{this.session.assertCurrent(binding);throw new ApiError('invalid_response','Core returned an invalid generation proof.',response.status);}
      this.session.assertCurrent(binding);return result;
    }catch(error){
      try{this.session.assertCurrent(binding);}catch{throw new ApiError('authentication','The generation session changed or was disposed.',401);}
      if(error instanceof SessionExpiredError)throw new ApiError('authentication',error.message,401);if(error instanceof ApiError)throw error;
      throw new ApiError('unavailable','The generation outcome could not be confirmed. Inspect its original operation.');
    }finally{clearTimeout(timer);release();}
  }

  #quoteInput<T>(value:unknown,validate:(value:unknown)=>T):T{
    try{return validate(value);}catch{throw new ApiError('rejected','Invalid performance quote request.',422);}
  }
  createPerformanceRetailQuote=(request:CreatePerformanceRetailQuoteRequest,key:string)=>{
    const body=this.#quoteInput(request,value=>validatePerformanceRetailQuoteRequest(value,'PLAYER'));
    return this.#quoteRequest('/performance-quotes','POST',body,key,true,65536,async(value,status)=>{
      if(status!==201)throw Error('Quote creation status required');
      return decodePerformanceRetailQuoteWrite(value,{operationType:'performance_quote.create',targetId:'performance-quotes',idempotencyKey:key,requestFingerprint:await performanceRetailQuoteCreateFingerprint(body),ownerScopeHash:body.ownerScopeHash,request:body});
    });
  };
  createAuthorCapabilityQuote=(request:AuthorCapabilityQuoteRequestV2,key:string)=>requestAuthorCapabilityQuote(this.session,this.network,request,key);
  createAuthoringPerformanceRetailQuote=(request:CreatePerformanceRetailQuoteRequest,key:string)=>{
    const body=this.#quoteInput(request,value=>validatePerformanceRetailQuoteRequest(value,'AUTHOR'));
    return this.#quoteRequest('/authoring-performance-quotes','POST',body,key,true,65536,async(value,status)=>{
      if(status!==201)throw Error('Author quote creation status required');
      return decodePerformanceRetailQuoteWrite(value,{operationType:'authoring_performance_quote.create',targetId:'authoring-performance-quotes',idempotencyKey:key,requestFingerprint:await authoringPerformanceRetailQuoteCreateFingerprint(body),ownerScopeHash:body.ownerScopeHash,request:body});
    });
  };
  readOriginalPerformanceRetailQuote=(query:PerformanceRetailQuoteOriginalReadQueryV1)=>{
    const original=this.#quoteInput(query,value=>validatePerformanceRetailQuoteOriginalQuery(value,'PLAYER'));
    return this.#quoteRequest('/performance-quote-original-read-queries','POST',original,undefined,false,65536,async(value,status)=>{
      if(status!==200)throw Error('Original quote status required');return decodePerformanceRetailQuoteOriginal(value,original,'PLAYER');
    });
  };
  readOriginalAuthoringPerformanceRetailQuote=(query:PerformanceRetailQuoteOriginalReadQueryV1)=>{
    const original=this.#quoteInput(query,value=>validatePerformanceRetailQuoteOriginalQuery(value,'AUTHOR'));
    return this.#quoteRequest('/authoring-performance-quote-original-read-queries','POST',original,undefined,false,65536,async(value,status)=>{
      if(status!==200)throw Error('Original author quote status required');return decodePerformanceRetailQuoteOriginal(value,original,'AUTHOR');
    });
  };
  getAuthoringPerformanceAccountState=()=>this.#quoteRequest('/authoring-performance-account','GET',undefined,undefined,false,1048576,async(value,status,principalId)=>{
    if(status!==200)throw Error('Author account status required');return decodeCustomerPerformanceAccountState(value,{principalId});
  });
  async #quoteRequest<T>(path:string,method:string,body:unknown,key:string|undefined,creating:boolean,responseLimit:number,decode:(value:unknown,status:number,principalId:string)=>Promise<T>):Promise<T>{
    let raw:string|undefined;
    try{
      validatePerformanceQuoteTransport(key,creating);
      raw=body===undefined?undefined:canonicalJson(body);
      if(raw!==undefined&&new TextEncoder().encode(raw).length>(creating?16384:4096))throw Error('Request budget');
    }catch{throw new ApiError('rejected','Invalid performance quote request.',422);}
    let binding;
    try{binding=this.session.capture();}catch{throw new ApiError('authentication','Current quote authority is required.',401);}
    const abort=new AbortController(),release=this.session.trackAbort(binding,abort);
    const timer=setTimeout(()=>abort.abort(),this.network.timeoutMs??15000);
    try{
      const headers:Record<string,string>={Authorization:this.session.authorization(binding),Accept:'application/json'};
      if(raw!==undefined)headers['Content-Type']='application/json';if(key!==undefined)headers['Idempotency-Key']=key;
      this.session.assertCurrent(binding);
      const response=await this.network.fetch(this.network.baseUrl+'/api/dreamecho/v1'+path,{method,headers,...(raw===undefined?{}:{body:raw}),signal:abort.signal,redirect:'error',credentials:'omit'});
      this.session.assertCurrent(binding);
      if(response.status===401||response.status===403){void response.body?.cancel().catch(()=>{});throw new ApiError(response.status===401?'authentication':'forbidden','Current quote authority is required.',response.status);}
      const mediaType=response.headers.get('Content-Type')?.split(';')[0]?.trim().toLowerCase();
      if(!response.headers.get('Cache-Control')?.split(',').some(value=>value.trim().toLowerCase()==='no-store')||(response.ok?mediaType!=='application/json':mediaType!=='application/json'&&mediaType!=='application/problem+json')){
        void response.body?.cancel().catch(()=>{});throw new ApiError('invalid_response','Core returned unsupported quote framing.',response.status);
      }
      let value:unknown;
      try{value=await readPerformanceQuoteJson(response,abort.signal,()=>this.session.assertCurrent(binding),responseLimit);}catch{this.session.assertCurrent(binding);throw new ApiError('invalid_response','Core quote response could not be verified.',response.status);}
      this.session.assertCurrent(binding);
      if(!response.ok){
        let code:string;try{code=decodePerformanceQuoteProblem(value,response.status);}catch{throw new ApiError('invalid_response','Core returned an invalid quote problem.',response.status);}
        const error=new ApiError(response.status===409||response.status===412?'conflict':response.status>=500?'unavailable':'rejected','Core could not complete the quote request. Preserve the original operation if its outcome is uncertain.',response.status);
        error.performanceQuoteCode=code;throw error;
      }
      let result:T;try{result=await decode(value,response.status,binding.principalId);}catch{throw new ApiError('invalid_response','Core returned an invalid quote proof.',response.status);}
      this.session.assertCurrent(binding);return result;
    }catch(error){
      try{this.session.assertCurrent(binding);}catch{throw new ApiError('authentication','The quote session changed or was disposed.',401);}
      if(error instanceof SessionExpiredError)throw new ApiError('authentication',error.message,401);
      if(error instanceof ApiError)throw error;
      throw new ApiError('unavailable','The quote outcome could not be confirmed. Inspect the original operation.');
    }
    finally{clearTimeout(timer);release();}
  }

  #accountInput<T>(value:unknown,validate:(value:unknown)=>T):T{
    try{return validate(value);}catch{throw new ApiError('rejected','Invalid performance account request.',422);}
  }
  getCustomerPerformanceCatalog=()=>this.#accountRequest('/performance-capability-catalog','GET',undefined,undefined,undefined,'read',async(value,status,headers)=>{
    if(status!==200)throw Error('Catalog status required');
    const catalog=await decodeCustomerPerformanceCatalog(value);if(headers.get('ETag')!==catalog.etag)throw Error('Exact catalog tag required');return catalog;
  });
  getCustomerPerformanceAccountState=()=>this.#accountRequest('/performance-account','GET',undefined,undefined,undefined,'read',async(value,status,_headers,principalId)=>{
    if(status!==200)throw Error('Account status required');return decodeCustomerPerformanceAccountState(value,{principalId});
  });
  replacePerformancePreferences=(request:ReplacePerformancePreferencesRequest,key:string,ifMatch:string)=>{
    const body=this.#accountInput(request,validateReplacePerformancePreferencesRequest);
    return this.#accountRequest('/performance-preferences','PUT',body,key,ifMatch,'preference',async(value,status,headers,principalId)=>{
      if(status!==200)throw Error('Preference write status required');
      const result=await decodePerformancePreferenceWrite(value,{operationType:'performance_preferences.replace',targetId:'performance-preferences',idempotencyKey:key,requestFingerprint:await performancePreferenceFingerprint(ifMatch,body),ownerScopeHash:body.ownerScopeHash,principalId,request:body,ifMatch});
      if(headers.get('ETag')!==result.receipt.metadata.etag)throw Error('Exact original preference tag required');return result;
    });
  };
  readOriginalPerformancePreferenceOperation=(query:PerformancePreferenceOriginalReadQueryV1)=>{
    const original=this.#accountInput(query,validatePerformancePreferenceOriginalQuery);
    return this.#accountRequest('/performance-preference-original-read-queries','POST',original,undefined,undefined,'read',async(value,status,_headers,principalId)=>{
      if(status!==200)throw Error('Original preference read status required');return decodePerformancePreferenceOriginal(value,original,principalId);
    },65536);
  };
  grantAccountEntitlement=(request:GrantAccountEntitlementRequest,key:string,ifMatch:string)=>{
    const body=this.#accountInput(request,validateGrantAccountEntitlementRequest);
    return this.#accountRequest('/account-entitlement-grants','POST',body,key,ifMatch,'grant',async(value,status,headers,issuerPrincipalId)=>{
      if(status!==201)throw Error('Grant creation status required');
      const result=await decodeAccountEntitlementWrite(value,{operationType:'entitlement.grant',targetId:'account-entitlement-grants',idempotencyKey:key,requestFingerprint:await accountEntitlementGrantFingerprint(ifMatch,body),issuerScopeHash:body.issuerScopeHash,issuerPrincipalId,request:body,ifMatch});
      if(headers.get('ETag')!==result.receipt.metadata.etag)throw Error('Exact grant event tag required');return result;
    });
  };
  revokeAccountEntitlement=(periodId:string,request:RevokeAccountEntitlementRequest,key:string)=>{
    const body=this.#accountInput(request,validateRevokeAccountEntitlementRequest);
    return this.#accountRequest('/account-entitlement-grants/'+encodeURIComponent(periodId)+'/revocations','POST',body,key,undefined,'revoke',async(value,status,headers,issuerPrincipalId)=>{
      if(status!==200)throw Error('Revocation status required');
      const result=await decodeAccountEntitlementWrite(value,{operationType:'entitlement.revoke',targetId:periodId,idempotencyKey:key,requestFingerprint:await accountEntitlementRevokeFingerprint(periodId,body),issuerScopeHash:body.issuerScopeHash,issuerPrincipalId,request:body});
      if(headers.get('ETag')!==result.receipt.metadata.etag)throw Error('Exact revocation event tag required');return result;
    },1048576,periodId);
  };
  readOriginalAccountEntitlementOperation=(query:AccountEntitlementOriginalReadQueryV1)=>{
    const original=this.#accountInput(query,validateAccountEntitlementOriginalQuery);
    return this.#accountRequest('/account-entitlement-original-read-queries','POST',original,undefined,undefined,'read',async(value,status,_headers,issuerPrincipalId)=>{
      if(status!==200)throw Error('Original entitlement read status required');return decodeAccountEntitlementOriginal(value,original,issuerPrincipalId);
    },65536);
  };
  getPerformanceAccountIssuerContext=()=>this.#accountRequest('/performance-account-issuer-context','GET',undefined,undefined,undefined,'read',async(value,status)=>{
    if(status!==200)throw Error('Issuer context status required');return decodePerformanceAccountIssuerContext(value);
  });
  async #accountRequest<T>(path:string,method:string,body:unknown,key:string|undefined,ifMatch:string|undefined,kind:'preference'|'grant'|'revoke'|'read',decode:(value:unknown,status:number,headers:Headers,principalId:string)=>Promise<T>,responseLimit=1048576,periodId?:string):Promise<T>{
    let raw:string|undefined;
    try{
      validatePerformanceAccountTransport(key,ifMatch,kind,periodId);
      raw=body===undefined?undefined:canonicalJson(body);
      if(raw!==undefined&&new TextEncoder().encode(raw).length>(kind==='preference'?16384:4096))throw Error('Request budget');
    }catch{throw new ApiError('rejected','Invalid performance account request.',422);}
    const binding=this.session.capture(),abort=new AbortController(),release=this.session.trackAbort(binding,abort);
    const timer=setTimeout(()=>abort.abort(),this.network.timeoutMs??15000);
    try{
      const headers:Record<string,string>={Authorization:this.session.authorization(binding),Accept:'application/json'};
      if(raw!==undefined)headers['Content-Type']='application/json';if(key!==undefined)headers['Idempotency-Key']=key;if(ifMatch!==undefined)headers['If-Match']=ifMatch;
      this.session.assertCurrent(binding);
      const response=await this.network.fetch(this.network.baseUrl+'/api/dreamecho/v1'+path,{method,headers,...(raw===undefined?{}:{body:raw}),signal:abort.signal,redirect:'error',credentials:'omit'});
      this.session.assertCurrent(binding);
      if(response.status===401||response.status===403){void response.body?.cancel().catch(()=>{});throw new ApiError(response.status===401?'authentication':'forbidden','Current account authority is required.',response.status);}
      let value:unknown;
      try{value=await readPerformanceAccountJson(response,abort.signal,()=>this.session.assertCurrent(binding),responseLimit);}catch{throw new ApiError('invalid_response','Core account response could not be verified.',response.status);}
      this.session.assertCurrent(binding);
      if(!response.ok){
        let code:string;try{code=decodePerformanceAccountProblem(value,response.status);}catch{throw new ApiError('invalid_response','Core returned an invalid account problem.',response.status);}
        const error=new ApiError(code==='DREAMECHO_PERFORMANCE_ACCOUNT_REVISION_EXHAUSTED'?'exhausted':response.status===409||response.status===412?'conflict':response.status>=500?'unavailable':'rejected','Core could not complete the account request. Preserve the original operation if its outcome is uncertain.',response.status);
        error.performanceAccountCode=code;throw error;
      }
      if(response.headers.get('Content-Type')?.split(';')[0]?.trim().toLowerCase()!=='application/json')throw new ApiError('invalid_response','Core returned an unsupported account response.',response.status);
      let result:T;try{result=await decode(value,response.status,response.headers,binding.principalId);}catch{throw new ApiError('invalid_response','Core returned an invalid account proof.',response.status);}
      this.session.assertCurrent(binding);return result;
    }catch(error){if(error instanceof SessionExpiredError)throw new ApiError('authentication',error.message,401);if(error instanceof ApiError)throw error;throw new ApiError('unavailable','The account outcome could not be confirmed. Inspect the original operation.');}
    finally{clearTimeout(timer);release();}
  }

  async #request<T>(path: string, method='GET', body?: unknown, key?: string, etag?: string,decode?:(value:unknown,status:number,headers:Headers)=>Promise<T>,allowErased=false,strictUtf8=false): Promise<T> {
    let binding;
    try { binding=this.session.capture(); } catch { throw new ApiError('authentication','Connect a development session to access Core.'); }
    const abort=new AbortController(); const release=this.session.trackAbort(binding,abort);
    const timer=setTimeout(()=>abort.abort(new ApiError('unavailable','Core request timed out. The original outcome may require inspection.')),this.network.timeoutMs ?? 15_000);
    const headers: Record<string,string>={Authorization:this.session.authorization(binding),Accept:'application/json'};
    if (body !== undefined) headers['Content-Type']='application/json';
    if (key) headers['Idempotency-Key']=key;
    if (etag) headers['If-Match']=etag;
    try {
      const response=await this.network.fetch(`${this.network.baseUrl}/api/dreamecho/v1${path}`,{method,headers,...(body===undefined ? {} : {body:JSON.stringify(body)}),signal:abort.signal,redirect:'error',credentials:'omit'});
      this.session.assertCurrent(binding);
      if (!response.ok && !(allowErased&&response.status===410)) {
        if(response.status===409){let problem:unknown;try{problem=await response.json();}catch{/* raw repository details are not UI text */}this.session.assertCurrent(binding);if(problem&&typeof problem==='object'){const p=problem as Record<string,unknown>;const details=p.details as Record<string,unknown>|undefined;if(p.errorCode==='DREAMECHO_CHARACTER_CATALOG_EXHAUSTED'&&details?.reason==='catalog_exhausted'&&details.maximum===Number.MAX_SAFE_INTEGER)throw new ApiError('exhausted','This private character catalog reached its version limit. Existing versions remain readable.',409);if((path==='/explicit-preference-settings'||path==='/profile-corrections'||path==='/explicit-preference-erasures')&&p.errorCode==='DREAMECHO_PROFILE_REVISION_CONFLICT'&&details?.reason==='profile_revision_conflict')throw new ApiError('conflict','Your account preference changed. Refresh and review it before saving.',409,'DREAMECHO_PROFILE_REVISION_CONFLICT');if(path==='/explicit-preference-erasures'&&p.errorCode==='DREAMECHO_PROFILE_FACT_NOT_ACTIVE'&&details?.reason==='fact_not_active')throw new ApiError('conflict','This account setting is no longer active. Refresh and review it before saving.',409,'DREAMECHO_PROFILE_FACT_NOT_ACTIVE');if(p.errorCode==='DREAMECHO_CONTENT_REVISION_EXHAUSTED'&&details?.reason==='revision_exhausted'&&details.maxRevision===Number.MAX_SAFE_INTEGER)throw new ApiError('exhausted','This package has reached its revision limit. Its original versions remain readable.',409);if(p.errorCode==='DREAMECHO_PROFILE_COUNTER_EXHAUSTED'&&details?.reason==='counter_exhausted'&&details.maximum===Number.MAX_SAFE_INTEGER&&['profileRevision','sourceSequence','scopeRevision','sourceEpoch','deletionEpoch','suppressionEpoch','purposeControlRevision','permissionRevision'].includes(String(details.counter)))throw new ApiError('exhausted','This account preference reached its version limit. Existing settings remain readable.',409);}}
        if(response.status===422){let problem:unknown;try{problem=await response.json();}catch{/* never expose an unvalidated backend body */}this.session.assertCurrent(binding);if(problem&&typeof problem==='object'&&(problem as Record<string,unknown>).errorCode==='DREAMECHO_CONTENT_SUPPRESSED')throw new ApiError('suppressed','This content was erased and cannot be saved again.',422);}
        const kind=response.status===401?'authentication':response.status===403?'forbidden':response.status===409||response.status===412?'conflict':response.status>=500?'unavailable':'rejected';
        throw new ApiError(kind,kind==='forbidden'?'This session does not have permission for this workspace.':kind==='authentication'?'The session has expired. Reconnect through the development host.':kind==='unavailable'?'Core is unavailable. Your displayed preview has not changed.':`Core rejected the request (${response.status}).`,response.status);
      }
      if (!response.headers.get('content-type')?.includes('application/json')) throw new ApiError('invalid_response','Core returned an unsupported response.');
      let value: unknown;
      if(strictUtf8){const bytes=await response.arrayBuffer();this.session.assertCurrent(binding);try{value=JSON.parse(new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(bytes));canonicalJson(value);}catch{throw new ApiError('invalid_response','Core returned invalid JSON text.');}}else value=await response.json();
      this.session.assertCurrent(binding);
      if (!value || typeof value!=='object' || Array.isArray(value)) throw new ApiError('invalid_response','Core returned an invalid object.');
      if(decode){let decoded:T;try{decoded=await decode(value,response.status,response.headers);}catch{throw new ApiError('invalid_response','Core returned an invalid response proof.');}this.session.assertCurrent(binding);return decoded;}
      return value as T;
    } catch(error) {
      if (error instanceof SessionExpiredError) throw new ApiError('authentication',error.message,401);
      if (error instanceof ApiError) throw error;
      throw new ApiError('unavailable','Core is unavailable or the session changed. Reconnect or inspect the original request.');
    } finally {clearTimeout(timer);release();}
  }
}

export function newId(kind: 'clientmsg' | 'request' | 'idempotency' | 'character' | 'scene' | 'decisionpoint' | 'option' | 'usageevent' | 'asset' | 'assetbinding' | 'reviewticket' | 'operation' | 'voicesubmission'): string {
  const bytes=crypto.getRandomValues(new Uint8Array(13));
  return `de_${kind}_${Array.from(bytes,b=>b.toString(16).padStart(2,'0')).join('')}`;
}
export function userError(error: unknown): string { return error instanceof ApiError ? error.message : error instanceof Error ? error.message : 'The action could not be completed.'; }
