import type { PerformancePolicyDefinitionV1, PerformancePolicyMetadataV1, PerformancePolicySnapshotV1, PerformancePolicyWriteResultV1, PerformancePolicyOriginalReadQueryV1, PerformancePolicyOriginalReadResultV1, CreatePerformancePolicyRequest, UpdatePerformancePolicyRequest } from '../../dreamecho-sdk-typescript/generated/types.ts';
import { canonicalJson, jsonFingerprint, performancePolicyEntityTag, performancePolicyCreateFingerprint, performancePolicyUpdateFingerprint } from './fingerprint.ts';

export const performanceCapabilities = ['chat_text','chat_tts','story_image','story_video','ugc_text','ugc_tags','ugc_image','ugc_video','voice_clone','director_text','memory_extract','memory_consolidate','embedding','moderation'] as const;
export const experienceModes = ['quick_chat','deep_story','soul_mate'] as const;
export interface PerformancePolicyApi {
  createPerformancePolicy(request:CreatePerformancePolicyRequest,key:string):Promise<PerformancePolicyWriteResultV1>;
  updatePerformancePolicy(policyId:string,request:UpdatePerformancePolicyRequest,key:string,ifMatch:string):Promise<PerformancePolicyWriteResultV1>;
  getCurrentPerformancePolicy():Promise<PerformancePolicySnapshotV1>;
  readOriginalPerformancePolicyOperation(query:PerformancePolicyOriginalReadQueryV1):Promise<PerformancePolicyOriginalReadResultV1>;
}
type Obj=Record<string,unknown>;
function invalid():never{throw new Error('Invalid DreamEcho performance policy proof');}
function closed(value:unknown,fields:readonly string[]):Obj{
  if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype)invalid();
  const v=value as Obj;if(Object.keys(v).length!==fields.length||fields.some(k=>!Object.hasOwn(v,k)))invalid();return v;
}
function text(v:unknown,min:number,max:number,nonblank=false):v is string{
  if(typeof v!=='string'||/[\u0000-\u001f\u007f]/.test(v))return false;
  try{canonicalJson(v);}catch{return false;}
  const length=[...v].length;return length>=min&&length<=max&&(!nonblank||!/^[\u0020\u0085\u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000]*$/.test(v));
}
function key(v:unknown):v is string{return text(v,1,64)&&/^[a-z][a-z0-9_]*$/.test(v);}
function uint(v:unknown,max=Number.MAX_SAFE_INTEGER,min=0):v is number{return typeof v==='number'&&Number.isSafeInteger(v)&&v>=min&&v<=max;}
function choice(v:unknown,values:readonly string[]):v is string{return typeof v==='string'&&values.includes(v);}
function keys(v:unknown,max:number,valid:(s:unknown)=>boolean=key):string[]{if(!Array.isArray(v)||v.length>max||!v.every(valid)||new Set(v).size!==v.length)invalid();return v as string[];}
function label(v:unknown):void{const l=closed(v,['en','zh']);if(!text(l.en,1,120,true)||!text(l.zh,1,120,true))invalid();}
function units(v:unknown):boolean{return typeof v==='string'&&/^(0|[1-9][0-9]{0,17})$/.test(v)&&! /[^0-9]/.test(v);}
function bool(v:unknown):boolean{return typeof v==='boolean';}
function catalog(v:unknown,max:number,fields:readonly string[],modelVariants=false):Obj[]{
  if(!Array.isArray(v)||v.length>max)invalid();const seen=new Set<string>();
  return v.map(item=>{const extra=modelVariants&&item&&typeof item==='object'&&!Array.isArray(item)?(Object.hasOwn(item,'relationshipLearningPolicy')?['relationshipLearningPolicy']:Object.hasOwn(item,'personaLearningPolicy')?['personaLearningPolicy']:[]):[];const o=closed(item,[...fields,...extra]);if(!key(o.key)||seen.has(o.key))invalid();seen.add(o.key);return o;});
}
function required(map:Map<unknown,Obj>,key:unknown,capability?:unknown):Obj{const value=map.get(key);if(!value||(capability!==undefined&&value.capability!==capability))invalid();return value;}
function detached<T>(v:T,max=1048576):T{const raw=canonicalJson(v);if(new TextEncoder().encode(raw).length>max)invalid();return JSON.parse(raw) as T;}

/** Mirrors the finite canonical V1 contract and its cross-reference semantics. */
export function validatePerformancePolicyDefinition(value:unknown):PerformancePolicyDefinitionV1{
  const d=closed(value,['schemaVersion','models','routes','offers','modes','subscriptions','quotaPolicies','quotaCalendar']);
  if(d.schemaVersion!=='1')invalid();
  const calendar=closed(d.quotaCalendar,['timezone','monthKind','counterSettlement']);
  if(calendar.timezone!=='UTC'||calendar.monthKind!=='calendar'||calendar.counterSettlement!=='committed_success')invalid();
  const models=catalog(d.models,128,['key','capability','label','providerProfileKey','providerModelKey','enabled','providerCostUpperBound','providerCostCurrency','maxInputTokens','maxOutputTokens','requestTimeoutMs'],true);
  for(const m of models){if(Object.hasOwn(m,'relationshipLearningPolicy')&&(m.relationshipLearningPolicy!=='dreamecho.relationship_learning.public_evidence.v1'||m.capability!=='chat_text'||!uint(m.maxOutputTokens,32768,1024)))invalid();if(Object.hasOwn(m,'personaLearningPolicy')&&(m.personaLearningPolicy!=='dreamecho.persona_learning.public_evidence_private_output.v1'||m.capability!=='chat_text'||!uint(m.maxOutputTokens,32768,2048)))invalid();label(m.label);if(!choice(m.capability,performanceCapabilities)||!key(m.providerProfileKey)||!text(m.providerModelKey,1,256)||!bool(m.enabled)||!units(m.providerCostUpperBound)||!text(m.providerCostCurrency,2,16)||!/^[A-Z][A-Z0-9_]*$/.test(m.providerCostCurrency)||!uint(m.maxInputTokens,65536)||!uint(m.maxOutputTokens,32768)||!uint(m.requestTimeoutMs,120000,1000))invalid();}
  const modelMap=new Map(models.map(m=>[m.key,m]));
  const routes=catalog(d.routes,128,['key','capability','primaryModelKey','backupModelKeys','knownFailureMaxAttempts','failureThreshold','failureWindowSeconds','cooldownSeconds','halfOpenLeaseSeconds','retryBackoffMs','operationDeadlineMs']);
  for(const r of routes){
    if(!choice(r.capability,performanceCapabilities)||!key(r.primaryModelKey)||!uint(r.knownFailureMaxAttempts,2,1)||!uint(r.failureThreshold,10,1)||!uint(r.failureWindowSeconds,3600,1)||!uint(r.cooldownSeconds,3600,1)||!uint(r.halfOpenLeaseSeconds,120,1)||!uint(r.retryBackoffMs,30000)||!uint(r.operationDeadlineMs,300000,1000))invalid();
    const primary=required(modelMap,r.primaryModelKey,r.capability);for(const k of keys(r.backupModelKeys,2)){if(k===r.primaryModelKey||required(modelMap,k,r.capability).providerCostCurrency!==primary.providerCostCurrency)invalid();}
  }
  const routeMap=new Map(routes.map(r=>[r.key,r]));
  const quotas=catalog(d.quotaPolicies,128,['key','capability','scope','modeKey','offerKey','dailyHardLimit','monthlyHardLimit','dailyFreeLimit','monthlyFreeLimit']);
  for(const q of quotas){
    if(!choice(q.capability,performanceCapabilities))invalid();
    for(const field of ['dailyHardLimit','monthlyHardLimit','dailyFreeLimit','monthlyFreeLimit'])if(q[field]!==null&&!uint(q[field],1000000000))invalid();
    if(q.scope==='account_capability'){if(q.modeKey!==null||q.offerKey!==null)invalid();}
    else if(q.scope==='account_mode'){if(!choice(q.modeKey,experienceModes)||q.offerKey!==null)invalid();}
    else if(q.scope==='account_offer'){if(q.modeKey!==null||!key(q.offerKey))invalid();}
    else invalid();
  }
  const quotaMap=new Map(quotas.map(q=>[q.key,q]));
  const offers=catalog(d.offers,128,['key','capability','label','routeKey','enabled','userSelectable','fixedDiamondUnits','requiredModeKeys','quotaPolicyKeys']);
  for(const o of offers){label(o.label);if(!choice(o.capability,performanceCapabilities)||!key(o.routeKey)||!bool(o.enabled)||!bool(o.userSelectable)||!units(o.fixedDiamondUnits))invalid();required(routeMap,o.routeKey,o.capability);keys(o.requiredModeKeys,3,s=>choice(s,experienceModes));for(const k of keys(o.quotaPolicyKeys,16))required(quotaMap,k,o.capability);}
  const offerMap=new Map(offers.map(o=>[o.key,o]));
  const modes=catalog(d.modes,3,['key','label','enabled','defaultTextOfferKey','defaultTtsOfferKey','textOfferKeys','ttsOfferKeys']);
  if(modes.length!==3||modes.some(m=>!choice(m.key,experienceModes)))invalid();
  for(const m of modes){label(m.label);if(!bool(m.enabled))invalid();
    for(const [listName,defaultName,cap] of [['textOfferKeys','defaultTextOfferKey','chat_text'],['ttsOfferKeys','defaultTtsOfferKey','chat_tts']] as const){
      const list=keys(m[listName],16);for(const k of list)required(offerMap,k,cap);
      const current=m[defaultName];if(current===null){if(m.enabled)invalid();}
      else{if(!key(current)||!list.includes(current))invalid();const o=required(offerMap,current,cap),allowed=o.requiredModeKeys as string[];if(allowed.length>0&&!allowed.includes(m.key as string))invalid();}
    }
  }
  const modeMap=new Map(modes.map(m=>[m.key,m]));
  for(const q of quotas){if(q.modeKey!==null)required(modeMap,q.modeKey);if(q.offerKey!==null)required(offerMap,q.offerKey,q.capability);}
  const subscriptions=catalog(d.subscriptions,32,['key','label','enabled','grantedModeKeys','quotaPolicyKeys','price']);
  for(const s of subscriptions){label(s.label);if(!bool(s.enabled))invalid();const modes=keys(s.grantedModeKeys,3,v=>choice(v,experienceModes));if(!modes.length)invalid();for(const k of modes)if(s.enabled&&!required(modeMap,k).enabled)invalid();for(const k of keys(s.quotaPolicyKeys,32))required(quotaMap,k);
    const p=closed(s.price,['currency','minorUnits','billingInterval']);if(!text(p.currency,3,3)||!/^[A-Z]{3}$/.test(p.currency)||!units(p.minorUnits)||p.billingInterval!=='month')invalid();
  }
  return detached(d,262144) as unknown as PerformancePolicyDefinitionV1;
}
function typedId(v:unknown,kind:string):v is string{const prefix='de_'+kind+'_';return typeof v==='string'&&v.length===prefix.length+26&&new RegExp('^'+prefix+'[0-9a-hjkmnp-tv-z]{26}$').test(v);}
function hash(v:unknown):v is string{return typeof v==='string'&&v.length===71&&/^sha256:[0-9a-f]{64}$/.test(v);}
function timestamp(v:unknown):boolean{return typeof v==='string'&&/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$/.test(v)&&Number.isFinite(Date.parse(v))&&new Date(v).toISOString().slice(0,19)===v.slice(0,19)&&!/[\r\n]/.test(v);}
function same(a:unknown,b:unknown):boolean{return canonicalJson(a)===canonicalJson(b);}
async function metadata(value:unknown):Promise<PerformancePolicyMetadataV1>{
  const m=closed(detached(value),['policyId','revision','contentHash','etag','publishedBy','publishedAt']);if(!typedId(m.policyId,'policy')||!uint(m.revision,Number.MAX_SAFE_INTEGER,1)||!hash(m.contentHash)||!typedId(m.publishedBy,'principal')||!timestamp(m.publishedAt))invalid();
  const result=m as unknown as PerformancePolicyMetadataV1;if(m.etag!==await performancePolicyEntityTag(result))invalid();return detached(result);
}
export async function decodePerformancePolicySnapshot(value:unknown):Promise<PerformancePolicySnapshotV1>{
  const s=closed(detached(value),['metadata','definition']),definition=validatePerformancePolicyDefinition(s.definition),m=await metadata(s.metadata);if(m.contentHash!==await jsonFingerprint(definition))invalid();return detached({metadata:m,definition});
}
export type PerformancePolicyOriginalProof=PerformancePolicyOriginalReadQueryV1&Readonly<{request?:CreatePerformancePolicyRequest|UpdatePerformancePolicyRequest;ifMatch?:string;publishedBy?:string}>;
export function validatePerformancePolicyOriginalQuery(value:unknown):PerformancePolicyOriginalReadQueryV1{
  const q=closed(value,['operationType','targetId','idempotencyKey','requestFingerprint']);if(!choice(q.operationType,['performance_policy.create','performance_policy.update'])||!text(q.targetId,1,80)||!text(q.idempotencyKey,16,128)||!/^[A-Za-z0-9_-]+$/.test(q.idempotencyKey)||!hash(q.requestFingerprint))invalid();
  if(q.operationType==='performance_policy.create'?q.targetId!=='performance-policies':!typedId(q.targetId,'policy'))invalid();return detached(q) as unknown as PerformancePolicyOriginalReadQueryV1;
}
export async function decodePerformancePolicyWrite(value:unknown,proof?:PerformancePolicyOriginalProof):Promise<PerformancePolicyWriteResultV1>{
  proof=proof===undefined?undefined:detached(proof);
  const w=closed(detached(value),['kind','receipt','snapshot']);if(w.kind!=='located')invalid();
  const r=closed(w.receipt,['operationId','operationType','targetId','idempotencyKey','requestFingerprint','previousMetadata','metadata']);if(!typedId(r.operationId,'operation'))invalid();
  const query=validatePerformancePolicyOriginalQuery({operationType:r.operationType,targetId:r.targetId,idempotencyKey:r.idempotencyKey,requestFingerprint:r.requestFingerprint});
  const m=await metadata(r.metadata),snapshot=await decodePerformancePolicySnapshot(w.snapshot);if(!same(m,snapshot.metadata))invalid();
  let previous:PerformancePolicyMetadataV1|null=null;
  if(query.operationType==='performance_policy.create'){if(query.targetId!=='performance-policies'||r.previousMetadata!==null||m.revision!==1)invalid();}
  else{previous=await metadata(r.previousMetadata);if(query.targetId!==m.policyId||previous.policyId!==m.policyId||previous.revision===Number.MAX_SAFE_INTEGER||m.revision!==previous.revision+1)invalid();}
  const originalRequest={definition:snapshot.definition};
  const actualFingerprint=query.operationType==='performance_policy.create'?await performancePolicyCreateFingerprint(originalRequest):await performancePolicyUpdateFingerprint(query.targetId,previous!.etag,originalRequest);
  if(actualFingerprint!==query.requestFingerprint)invalid();
  if(proof){
    if(['operationType','targetId','idempotencyKey','requestFingerprint'].some(k=>r[k]!==proof[k as keyof PerformancePolicyOriginalReadQueryV1]))invalid();
    if(proof.ifMatch!==undefined&&previous?.etag!==proof.ifMatch)invalid();
    if(proof.publishedBy!==undefined&&m.publishedBy!==proof.publishedBy)invalid();
    if(proof.request){const request={definition:validatePerformancePolicyDefinition(closed(proof.request,['definition']).definition)};if(!same(request.definition,snapshot.definition)||(query.operationType==='performance_policy.update'&&proof.ifMatch===undefined))invalid();}
  }
  return detached({kind:'located',receipt:{operationId:r.operationId,operationType:query.operationType,targetId:query.targetId,idempotencyKey:query.idempotencyKey,requestFingerprint:query.requestFingerprint,previousMetadata:previous,metadata:m},snapshot}) as PerformancePolicyWriteResultV1;
}
export async function decodePerformancePolicyOriginal(value:unknown,query:PerformancePolicyOriginalReadQueryV1,publishedBy?:string):Promise<PerformancePolicyOriginalReadResultV1>{
  validatePerformancePolicyOriginalQuery(query);if(value&&typeof value==='object'&&(value as Obj).kind==='not_located'){closed(value,['kind']);return {kind:'not_located'};}return decodePerformancePolicyWrite(value,{...query,...(publishedBy===undefined?{}:{publishedBy})});
}

