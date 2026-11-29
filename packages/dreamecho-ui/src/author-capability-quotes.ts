import type {AuthorCapabilityQuoteRequestV2,AuthorCapabilityQuoteResultV2,PerformanceRetailQuoteV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {SessionManager,type NetworkPort} from '../../dreamecho-client-core/src/index.ts';
import {ApiError} from './api-error.ts';
import {canonicalJson,jsonFingerprint} from './fingerprint.ts';
import {validatePerformanceRetailQuoteRequest,authoringPerformanceRetailQuoteCreateFingerprint,decodePerformanceRetailQuoteWrite,readPerformanceQuoteJson,decodePerformanceQuoteProblem} from './performance-quotes.ts';
export type AuthorCapabilityConsent=AuthorCapabilityQuoteRequestV2['procurement'];
export interface AuthorCapabilityQuoteApi{createAuthorCapabilityQuote(request:AuthorCapabilityQuoteRequestV2,key:string):Promise<AuthorCapabilityQuoteResultV2>;}
const obj=(v:unknown):v is Record<string,unknown>=>!!v&&typeof v==='object'&&!Array.isArray(v);
const closed=(v:unknown,keys:string[]):v is Record<string,unknown>=>obj(v)&&Object.keys(v).length===keys.length&&keys.every(k=>Object.hasOwn(v,k));
const hash=(v:unknown)=>typeof v==='string'&&/^sha256:[a-f0-9]{64}$/.test(v);
const count=(v:unknown,min=0,max=Number.MAX_SAFE_INTEGER):v is number=>typeof v==='number'&&Number.isSafeInteger(v)&&v>=min&&v<=max;
export function validateAuthorCapabilityConsent(v:unknown):AuthorCapabilityConsent{
 if(!closed(v,['allowBackup','allowUncertainPrimaryBackup','maxGenerationCalls','maxReadOnlyPollCalls'])||typeof v.allowBackup!=='boolean'||typeof v.allowUncertainPrimaryBackup!=='boolean'||!count(v.maxGenerationCalls,1,5)||v.maxReadOnlyPollCalls!==0||!v.allowBackup&&(v.allowUncertainPrimaryBackup||v.maxGenerationCalls!==1)||v.allowUncertainPrimaryBackup&&v.maxGenerationCalls<2||!v.allowUncertainPrimaryBackup&&v.maxGenerationCalls>4)throw Error('Invalid AUTHOR procurement consent');
 return structuredClone(v as AuthorCapabilityConsent);
}
export function assertAuthorCapabilityConsent(quote:PerformanceRetailQuoteV1,consent:AuthorCapabilityConsent):void{
 const terms=quote.terms as unknown as Record<string,unknown>,p=terms.procurement;
 const keys=['kind','schemaVersion','ownerScopeHash','inputHash','capability','requiredRole','policyHash','circuitPolicy','pool','models','knownFailureMaxAttempts','retryBackoffMs','deadlineAt','validUntil'];
 if(terms.schemaVersion!=='2'||!closed(p,keys)||p.kind!=='capability_execution'||p.schemaVersion!=='2'||p.requiredRole!=='AUTHOR'||p.ownerScopeHash!==quote.terms.ownerScopeHash||p.inputHash!==quote.terms.task.inputHash||p.capability!==quote.terms.task.selection.capability||!hash(p.policyHash)||!Array.isArray(p.models)||p.models.length<1||p.models.length>3||!obj(p.circuitPolicy))throw Error('Frozen AUTHOR procurement required');
 const pool=p.pool;
 if(!closed(pool,['currency','minorExponent','upperBoundMinor','maxUnknownLiabilityMinor','normalCallLimit','extraCallLimit','explicitBackupConsent','noAdditionalUserCharge','readOnlyPollCallLimit','readOnlyPollUpperBoundMinor'])||pool.noAdditionalUserCharge!==true||pool.explicitBackupConsent!==consent.allowBackup||!count(pool.normalCallLimit,1,4)||pool.extraCallLimit!==(consent.allowUncertainPrimaryBackup?1:0)||pool.normalCallLimit+Number(pool.extraCallLimit)!==consent.maxGenerationCalls||pool.readOnlyPollCallLimit!==0||pool.readOnlyPollUpperBoundMinor!==0||!count(pool.upperBoundMinor,1)||!count(pool.maxUnknownLiabilityMinor,1,pool.upperBoundMinor)||!count(pool.minorExponent,0,9)||typeof pool.currency!=='string'||!/^[A-Z]{3,8}$/.test(pool.currency)||!consent.allowBackup&&p.models.length!==1||consent.allowUncertainPrimaryBackup&&p.models.length<2)throw Error('AUTHOR consent differs from frozen pool');
 for(const m of p.models){if(!closed(m,['logicalModelKey','providerIdentity','providerProfileKey','providerModelKey','deploymentId','deploymentRevision','configurationHash','physicalBindingHash','upperBoundMinor','supplierCurrency','minorExponent','outputRightsEvidenceHash','validUntil'])||typeof m.deploymentId!=='string'||!/^de_deployment_[0-9a-hjkmnp-tv-z]{26}$/.test(m.deploymentId)||!count(m.deploymentRevision,1)||!count(m.upperBoundMinor,1,pool.upperBoundMinor)||m.supplierCurrency!==pool.currency||m.minorExponent!==pool.minorExponent||!hash(m.configurationHash)||!hash(m.physicalBindingHash)||!hash(m.outputRightsEvidenceHash)||typeof m.validUntil!=='string'||!Number.isFinite(Date.parse(m.validUntil)))throw Error('Invalid AUTHOR physical binding');}
 if(!count(p.knownFailureMaxAttempts,1,5)||!count(p.retryBackoffMs,0,30000)||typeof p.validUntil!=='string'||typeof p.deadlineAt!=='string'||!Number.isFinite(Date.parse(p.deadlineAt))||Date.parse(p.validUntil)<Date.parse(quote.metadata.expiresAt))throw Error('Invalid frozen AUTHOR lifetime');
}
export async function decodeAuthorCapabilityQuote(value:unknown,request:AuthorCapabilityQuoteRequestV2,key:string):Promise<AuthorCapabilityQuoteResultV2>{
 if(!closed(value,['schemaVersion','quote','procurementPlan','planHash','expiresAt'])||value.schemaVersion!=='2'||!obj(value.procurementPlan)||!hash(value.planHash))throw Error('Invalid AUTHOR quote');
 const quote=await decodePerformanceRetailQuoteWrite(value.quote,{operationType:'authoring_performance_quote.create',targetId:'authoring-performance-quotes',ownerScopeHash:request.request.ownerScopeHash,idempotencyKey:key,requestFingerprint:await authoringPerformanceRetailQuoteCreateFingerprint(request.request),request:request.request});
 assertAuthorCapabilityConsent(quote.quote,request.procurement);
 const {kind,...terms}=(quote.quote.terms as unknown as {procurement:Record<string,unknown>}).procurement;
 const expected={...terms,quoteId:quote.quote.metadata.quoteId,quoteContentHash:quote.quote.metadata.contentHash,userChargeUnits:quote.quote.terms.price.chargeUnits};
 if(canonicalJson(value.procurementPlan)!==canonicalJson(expected)||await jsonFingerprint(value.procurementPlan)!==value.planHash||value.expiresAt!==terms.validUntil)throw Error('AUTHOR frozen plan binding changed');
 return structuredClone({...value,quote} as unknown as AuthorCapabilityQuoteResultV2);
}
// Exactly one POST. On ambiguity the controller retains its original quote key.
export async function requestAuthorCapabilityQuote(session:SessionManager,network:NetworkPort,request:AuthorCapabilityQuoteRequestV2,key:string):Promise<AuthorCapabilityQuoteResultV2>{
 let q:AuthorCapabilityQuoteRequestV2;
 try{if(!closed(request,['schemaVersion','request','procurement'])||request.schemaVersion!=='2'||!/^[A-Za-z0-9_-]{16,128}$/.test(key))throw Error();const body=validatePerformanceRetailQuoteRequest(request.request,'AUTHOR');if(!['ugc_text','ugc_tags'].includes(body.task.selection.capability))throw Error();q={schemaVersion:'2',request:body as AuthorCapabilityQuoteRequestV2['request'],procurement:validateAuthorCapabilityConsent(request.procurement)};}catch{throw new ApiError('rejected','Invalid generation quote request.',422);}
 const binding=session.capture(),abort=new AbortController(),release=session.trackAbort(binding,abort),timer=setTimeout(()=>abort.abort(),Math.min(30000,Math.max(1000,network.timeoutMs??15000)));
 try{session.assertCurrent(binding);const response=await network.fetch(network.baseUrl+'/api/dreamecho/v2/author-capability/quotes',{method:'POST',headers:{Authorization:session.authorization(binding),'Content-Type':'application/json',Accept:'application/json','Idempotency-Key':key},body:canonicalJson(q),signal:abort.signal,cache:'no-store',credentials:'omit',redirect:'error',referrerPolicy:'no-referrer'});session.assertCurrent(binding);
 if(response.status===401||response.status===403){void response.body?.cancel();throw new ApiError(response.status===401?'authentication':'forbidden','Generation authority changed.',response.status);}
 if(!response.headers.get('Cache-Control')?.split(',').some(v=>v.trim()==='no-store')||response.headers.get('Content-Type')?.split(';')[0]!== (response.ok?'application/json':'application/problem+json')){void response.body?.cancel();throw new ApiError('invalid_response','Invalid generation quote response.');}
 const raw=await readPerformanceQuoteJson(response,abort.signal,()=>session.assertCurrent(binding),65536);session.assertCurrent(binding);
 if(!response.ok){const code=decodePerformanceQuoteProblem(raw,response.status),e=new ApiError(response.status===409||response.status===412?'conflict':response.status>=500?'unavailable':'rejected','Generation quote was not confirmed.',response.status);e.performanceQuoteCode=code;throw e;}
 if(response.status!==200)throw new ApiError('invalid_response','Invalid generation quote status.');const result=await decodeAuthorCapabilityQuote(raw,q,key);session.assertCurrent(binding);return result;
 }catch(e){if(e instanceof ApiError)throw e;throw new ApiError('unavailable','Inspect the original generation quote.');}finally{clearTimeout(timer);release();}
}
