import type * as W from '../../dreamecho-sdk-typescript/generated/types.ts';
import{canonicalJson,jsonFingerprint,characterAssetEntityTag}from'./fingerprint.ts';
import{validateCharacterAssetDefinition}from'./character-assets.ts';
import{validateDraftDefinition,draftEntityTag}from'./content-drafts.ts';
export interface GenerationAdoptionApi{
 adoptGeneratedContent(request:W.GenerationAdoptionRequestV1,key:string,reviewed:W.PerformanceAuthorResultBodyV1):Promise<W.GenerationAdoptionLocatedV1>;
 readOriginalGeneratedContentAdoption(query:W.GenerationAdoptionOriginalQueryV1):Promise<W.GenerationAdoptionOriginalResultV1>;
}
type Obj=Record<string,unknown>;
const hash=/^sha256:[0-9a-f]{64}$(?![\s\S])/,key=/^[A-Za-z0-9_-]{16,128}$(?![\s\S])/;
const bad=():never=>{throw Error('Invalid generation adoption proof');};
function closed(v:unknown,keys:string[]):Obj{if(!v||typeof v!=='object'||Array.isArray(v)||Object.getPrototypeOf(v)!==Object.prototype)bad();const o=v as Obj;if(Object.keys(o).length!==keys.length||keys.some(k=>!Object.hasOwn(o,k)))bad();return o;}
function id(v:unknown,k:string):boolean{return typeof v==='string'&&new RegExp('^de_'+k+'_[0-9a-hjkmnp-tv-z]{26}$(?![\\s\\S])').test(v);}
const H=(v:unknown):v is string=>typeof v==='string'&&hash.test(v);
function source(v:unknown):Obj{const s=closed(v,['ownerScopeHash','operationId','admissionContentHash','terminalContentHash','resultId','resultContentHash']);if(!H(s.ownerScopeHash)||!id(s.operationId,'perfop')||!H(s.admissionContentHash)||!H(s.terminalContentHash)||!id(s.resultId,'perfresult')||!H(s.resultContentHash))bad();return s;}
function target(v:unknown):W.GenerationAdoptionTargetV1{
 const kind=(v as Obj)?.kind;const t=closed(v,kind==='character_asset'?['kind','characterAssetId','revision','contentHash','etag']:['kind','packageId','draftId','revision','contentHash','etag','locale']);
 if(!Number.isSafeInteger(t.revision)||Number(t.revision)<1||!H(t.contentHash)||typeof t.etag!=='string')bad();
 if(kind==='character_asset'){if(!id(t.characterAssetId,'characterasset')||!/^"de-character-[A-Za-z0-9_-]{43}"$(?![\s\S])/.test(t.etag as string))bad();}
 else if(kind==='world_draft'){if(!id(t.packageId,'package')||!id(t.draftId,'draft')||!/^"de-draft-[A-Za-z0-9_-]{43}"$(?![\s\S])/.test(t.etag as string)||typeof t.locale!=='string'||t.locale.length>35||!/^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$(?![\s\S])/.test(t.locale))bad();}else bad();return structuredClone(t)as W.GenerationAdoptionTargetV1;
}
function time(v:unknown):boolean{if(typeof v!=='string'||!/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d{1,9})?Z$(?![\s\S])/.test(v))return false;const d=Date.parse(v.slice(0,19)+'Z');return Number.isFinite(d)&&new Date(d).toISOString().slice(0,19)===v.slice(0,19);}
export function validateGenerationAdoptionQuery(value:unknown):W.GenerationAdoptionOriginalQueryV1{const q=closed(structuredClone(value),['ownerScopeHash','idempotencyKey','requestFingerprint']);if(!H(q.ownerScopeHash)||typeof q.idempotencyKey!=='string'||!key.test(q.idempotencyKey)||!H(q.requestFingerprint))bad();return q as W.GenerationAdoptionOriginalQueryV1;}
export function validateGenerationAdoptionRequest(value:unknown):W.GenerationAdoptionRequestV1{
 const r=closed(structuredClone(value),['ownerScopeHash','source','target','field','definition']),s=source(r.source),t=target(r.target);
 if(!H(r.ownerScopeHash)||s.ownerScopeHash!==r.ownerScopeHash||(t.kind==='character_asset'?r.field!=='publicDescription'&&r.field!=='tags':r.field!=='synopsis'))bad();
 const definition=r.definition;if(!definition||typeof definition!=='object'||Array.isArray(definition))bad();
 const body=definition as Obj;
 if(r.field!=='tags'&&(typeof body[r.field as string]!=='string'||[...body[r.field as string] as string].length>65536))bad();
 if(t.kind==='character_asset')validateCharacterAssetDefinition(r.field==='publicDescription'?{...body,publicDescription:'Pending reviewed generation'}:body);else validateDraftDefinition({...body,synopsis:'Pending reviewed generation'});
 if(new TextEncoder().encode(canonicalJson(r)).length>1048576)bad();return r as W.GenerationAdoptionRequestV1;
}
export async function generationAdoptionFingerprint(value:W.GenerationAdoptionRequestV1):Promise<string>{const r=validateGenerationAdoptionRequest(value);return jsonFingerprint({kind:'dreamecho.content_generation.adopt.v1',ownerScopeHash:r.ownerScopeHash,source:r.source,target:r.target,field:r.field,definitionHash:await jsonFingerprint(r.definition)});}
export async function validateGenerationAdoptionReview(request:W.GenerationAdoptionRequestV1,reviewed:W.PerformanceAuthorResultBodyV1):Promise<void>{
 const r=validateGenerationAdoptionRequest(request),v=structuredClone(reviewed),s=r.source;
 if(v.operationId!==s.operationId||v.admissionContentHash!==s.admissionContentHash||v.terminalContentHash!==s.terminalContentHash||v.result.resultId!==s.resultId||v.result.contentHash!==s.resultContentHash||v.result.source.ownerScopeHash!==r.ownerScopeHash||v.result.source.contentHash!==s.resultContentHash||await jsonFingerprint(v.payload)!==s.resultContentHash||new TextEncoder().encode(canonicalJson(v.payload)).length!==v.result.canonicalBytes||r.field==='tags'&&v.payload.kind!=='tags'||r.field!=='tags'&&v.payload.kind!=='text')bad();
 const next={...r.definition,[r.field]:v.payload.kind==='text'?v.payload.text:v.payload.tags};if(r.target.kind==='character_asset')validateCharacterAssetDefinition(next);else validateDraftDefinition(next);
}
async function exactTag(t:W.GenerationAdoptionTargetV1):Promise<void>{const expected=t.kind==='character_asset'?await characterAssetEntityTag({...t,status:'active'}):await draftEntityTag(t);if(t.etag!==expected)bad();}
export function decodeGenerationAdoptionProblem(value:unknown,status:number):void{
 const p=closed(value,['type','title','status','errorCode','requestId','retryable','details']);if(typeof p.type!=='string'||p.type.length>2048||typeof p.title!=='string'||p.title.length>256||p.status!==status||p.retryable!==false||!id(p.requestId,'request'))bad();
 const plain:Record<string,number>={DREAMECHO_REQUEST_INVALID:400,DREAMECHO_IDENTITY_UNAUTHENTICATED:401,DREAMECHO_IDENTITY_FORBIDDEN:403,DREAMECHO_RESOURCE_NOT_FOUND:404,DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT:409,DREAMECHO_OPERATION_PRECONDITION_REQUIRED:428,DREAMECHO_SERVICE_UNAVAILABLE:503,DREAMECHO_OPERATION_UNKNOWN_OUTCOME:503,DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN:503,DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED:503,DREAMECHO_PERFORMANCE_OPERATION_STATE_CONFLICT:409,DREAMECHO_GENERATION_SOURCE_ERASED:410};
 if(typeof p.errorCode!=='string')bad();const code=p.errorCode as string;
 if(Object.hasOwn(plain,code)){if(plain[code]!==status)bad();closed(p.details,[]);return;}
 if(code==='DREAMECHO_CONTENT_ETAG_CONFLICT'){if(status!==412||closed(p.details,['reason']).reason!=='etag_conflict')bad();return;}
 if(code==='DREAMECHO_CONTENT_SUPPRESSED'){if(status!==422||closed(p.details,['reason']).reason!=='content_suppressed')bad();return;}
 if(code==='DREAMECHO_CONTENT_DRAFT_INVALID'){const d=closed(p.details,['reason']);if(status!==422||!['draft_invalid','unsupported_draft_feature'].includes(String(d.reason)))bad();return;}
 if(code==='DREAMECHO_CONTENT_REVISION_EXHAUSTED'){const d=closed(p.details,['reason','maxRevision']);if(status!==409||d.reason!=='revision_exhausted'||d.maxRevision!==Number.MAX_SAFE_INTEGER)bad();return;}
 bad();
}
export async function decodeGenerationAdoption(value:unknown,query:W.GenerationAdoptionOriginalQueryV1,expected?:Readonly<{request:W.GenerationAdoptionRequestV1;reviewed:W.PerformanceAuthorResultBodyV1}>):Promise<W.GenerationAdoptionOriginalResultV1>{
 const q=validateGenerationAdoptionQuery(query),v=structuredClone(value);canonicalJson(v);
 if((v as Obj)?.kind==='not_located'){const n=closed(v,['kind','resultIsNoncommitProof']);if(n.resultIsNoncommitProof!==false||expected)bad();return n as W.GenerationAdoptionNotLocatedV1;}
 const o=closed(v,['kind','receipt']);if(o.kind!=='located')bad();const r=closed(o.receipt,['operationId','ownerScopeHash','idempotencyKey','requestFingerprint','source','resultSource','field','previous','metadata','definitionHash','createdAt']);
 if(!id(r.operationId,'operation')||r.ownerScopeHash!==q.ownerScopeHash||r.idempotencyKey!==q.idempotencyKey||r.requestFingerprint!==q.requestFingerprint||!H(r.definitionHash)||!time(r.createdAt))bad();
 const s=source(r.source),ref=closed(r.resultSource,['ownerScopeHash','sourceId','sourceRevision','contentHash']);if(s.ownerScopeHash!==q.ownerScopeHash||ref.ownerScopeHash!==q.ownerScopeHash||!id(ref.sourceId,'gensource')||!Number.isSafeInteger(ref.sourceRevision)||Number(ref.sourceRevision)<1||ref.contentHash!==s.resultContentHash)bad();
 const before=target(r.previous),after=target(r.metadata);await exactTag(before);await exactTag(after);
 if(await jsonFingerprint({kind:'dreamecho.content_generation.adopt.v1',ownerScopeHash:r.ownerScopeHash,source:s,target:before,field:r.field,definitionHash:r.definitionHash})!==q.requestFingerprint)bad();
 const identity=(t:W.GenerationAdoptionTargetV1)=>t.kind==='character_asset'?['character_asset',t.characterAssetId]:['world_draft',t.packageId,t.draftId,t.locale];
 if(canonicalJson(identity(before))!==canonicalJson(identity(after))||before.revision===Number.MAX_SAFE_INTEGER||after.revision!==before.revision+1||(before.kind==='character_asset'?r.field!=='publicDescription'&&r.field!=='tags':r.field!=='synopsis'))bad();
 if(expected){
  const request=validateGenerationAdoptionRequest(expected.request),reviewed=structuredClone(expected.reviewed);
  if(await generationAdoptionFingerprint(request)!==q.requestFingerprint||canonicalJson(request.target)!==canonicalJson(before)||canonicalJson(request.source)!==canonicalJson(s)||request.field!==r.field||await jsonFingerprint(request.definition)!==r.definitionHash||reviewed.operationId!==s.operationId||reviewed.admissionContentHash!==s.admissionContentHash||reviewed.terminalContentHash!==s.terminalContentHash||reviewed.result.resultId!==s.resultId||reviewed.result.contentHash!==s.resultContentHash||canonicalJson(reviewed.result.source)!==canonicalJson(ref)||await jsonFingerprint(reviewed.payload)!==s.resultContentHash)bad();
  const payload=reviewed.payload;if(request.field==='tags'&&payload.kind!=='tags'||request.field!=='tags'&&payload.kind!=='text')bad();
  const next={...request.definition,[request.field]:payload.kind==='text'?payload.text:payload.tags};if(after.contentHash!==await jsonFingerprint(next))bad();
 }
 return o as W.GenerationAdoptionLocatedV1;
}

