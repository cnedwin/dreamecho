import type * as Wire from '../../dreamecho-sdk-typescript/generated/types.ts';
import {canonicalJson,jsonFingerprint} from './fingerprint.ts';
import {parsePerformanceAccountJson} from './performance-accounts.ts';
import {decodePerformanceRetailQuote} from './performance-quotes.ts';

export type PerformanceGenerationOperationProof = Readonly<{
  admission: Wire.PerformanceAdmissionV1;
  terminal?: Wire.PerformanceTerminalV1;
}>;
export interface PerformanceGenerationApi {
  createAuthoringPerformanceOperation(request:Wire.CreateAuthoringPerformanceOperationRequestV1,key:string,quote:Wire.PerformanceRetailQuoteV1):Promise<Wire.PerformanceAdmissionWriteResultV1>;
  readOriginalAuthoringPerformanceOperation(query:Wire.PerformanceAdmissionOriginalReadQueryV1):Promise<Wire.PerformanceAdmissionOriginalReadResultV1>;
  getAuthoringPerformanceOperationState(operationId:string,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceOperationStateV1>;
  readOriginalAuthoringPerformanceTerminal(query:Wire.PerformanceTerminalOriginalReadQueryV1,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceTerminalOriginalReadResultV1>;
  requestAuthoringPerformanceCancellation(operationId:string,request:Wire.RequestAuthoringPerformanceCancellationV1,key:string,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceCancellationWriteResultV1>;
  readOriginalAuthoringPerformanceCancellation(query:Wire.PerformanceCancellationOriginalReadQueryV1,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceCancellationOriginalReadResultV1>;
  readAuthoringPerformanceResultBody(query:Wire.PerformanceAuthorResultBodyReadQueryV1,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceAuthorResultBodyV1>;
  getAuthoringPerformanceWallet():Promise<Wire.PerformanceAuthorWalletV1>;
  getAuthoringPerformanceGenerationReadiness():Promise<Wire.PerformanceGenerationReadinessV1>;
}

type Obj=Record<string,unknown>;
const encoder=new TextEncoder();
const originalFields=['operationType','targetId','ownerScopeHash','idempotencyKey','requestFingerprint'];
const terminalFields=['ownerScopeHash','operationId','admissionContentHash','admissionRequestFingerprint'];
const resultFields=['ownerScopeHash','operationId','admissionContentHash','terminalContentHash','resultId','resultContentHash'];
const prerequisiteOrder=['content_governance_unavailable','operation_control_unavailable','negative_recovery_unavailable','quota_backend_unavailable','funding_unavailable','execution_not_configured'];
function invalid():never{throw new Error('Invalid DreamEcho AUTHOR generation proof');}
function closed(value:unknown,fields:readonly string[]):Obj{
  if(!value||typeof value!=='object'||Array.isArray(value)||Object.getPrototypeOf(value)!==Object.prototype)invalid();
  const body=value as Obj;
  if(Object.keys(body).length!==fields.length||fields.some(field=>!Object.hasOwn(body,field)))invalid();
  return body;
}
function uint(value:unknown,min=0,max=Number.MAX_SAFE_INTEGER):value is number{return typeof value==='number'&&Number.isSafeInteger(value)&&value>=min&&value<=max;}
function hash(value:unknown):value is string{return typeof value==='string'&&value.length===71&&/^sha256:[0-9a-f]{64}$/.test(value);}
function id(value:unknown,kind:string):value is string{const prefix='de_'+kind+'_';return typeof value==='string'&&value.length===prefix.length+26&&new RegExp('^'+prefix+'[0-9a-hjkmnp-tv-z]{26}$').test(value);}
function units(value:unknown):value is string{return typeof value==='string'&&/^(0|[1-9][0-9]{0,17})$(?![\s\S])/.test(value);}
function idem(value:unknown):value is string{return typeof value==='string'&&/^[A-Za-z0-9_-]{16,128}$(?![\s\S])/.test(value);}
function key(value:unknown):value is string{return typeof value==='string'&&/^[a-z][a-z0-9_]{0,63}$(?![\s\S])/.test(value);}
function tag(value:unknown,prefix:string):value is string{return typeof value==='string'&&value.length===prefix.length+67&&value.startsWith('"'+prefix+'-')&&/^[0-9a-f]{64}"$(?![\s\S])/.test(value.slice(prefix.length+2));}
function array(value:unknown,min:number,max:number):unknown[]{if(!Array.isArray(value)||value.length<min||value.length>max)invalid();return value;}
function same(a:unknown,b:unknown):boolean{return canonicalJson(a)===canonicalJson(b);}
function scalarText(value:unknown,min:number,max:number):value is string{
  if(typeof value!=='string'||[...value].length<min||[...value].length>max)return false;
  return ![...value].some(point=>{const code=point.codePointAt(0)!;return code>=0xd800&&code<=0xdfff;});
}

/** Reject accessors, inherited data and excessive traversal before JCS or an await. */
function snapshot<T>(value:T,limit=262144):T{
  let nodes=0,minimum=0;
  const ancestors=new Set<object>();
  const measure=(value:string)=>{if(value.length>limit)invalid();minimum+=encoder.encode(value).length+2;if(minimum>limit)invalid();};
  function visit(item:unknown,depth:number):void{
    if(++nodes>100000||depth>24)invalid();
    if(typeof item==='string'){measure(item);return;}
    if(typeof item==='number'){if(!Number.isSafeInteger(item))invalid();minimum++;return;}
    if(item===null||typeof item==='boolean'){minimum++;return;}
    if(!item||typeof item!=='object'||ancestors.has(item))invalid();
    const descriptors=Object.getOwnPropertyDescriptors(item);
    if(Object.getOwnPropertySymbols(item).length||Object.values(descriptors).some(property=>property.get||property.set))invalid();
    ancestors.add(item);
    try{
      if(Array.isArray(item)){
        if(Object.getPrototypeOf(item)!==Array.prototype||item.length>100000||Object.keys(item).length!==item.length||Object.getOwnPropertyNames(item).length!==item.length+1)invalid();
        for(let index=0;index<item.length;index++){if(!Object.hasOwn(item,index))invalid();visit(item[index],depth+1);}
      }else{
        const keys=Object.keys(item);
        if(Object.getPrototypeOf(item)!==Object.prototype||keys.length>100000||Object.getOwnPropertyNames(item).length!==keys.length)invalid();
        for(const name of keys){measure(name);visit((item as Obj)[name],depth+1);}
      }
    }finally{ancestors.delete(item);}
  }
  visit(value,0);
  const raw=canonicalJson(value);
  if(encoder.encode(raw).length>limit)invalid();
  return JSON.parse(raw) as T;
}
function timestamp(value:unknown):value is string{
  if(typeof value!=='string'||!/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?Z$(?![\s\S])/.test(value))return false;
  const year=Number(value.slice(0,4)),month=Number(value.slice(5,7)),day=Number(value.slice(8,10));
  const leap=year%4===0&&(year%100!==0||year%400===0),days=[31,leap?29:28,31,30,31,30,31,31,30,31,30,31];
  return month>=1&&month<=12&&day>=1&&day<=days[month-1]!&&Number(value.slice(11,13))<=23&&Number(value.slice(14,16))<=59&&Number(value.slice(17,19))<=59;
}
function ns(value:unknown):bigint{if(!timestamp(value))invalid();return BigInt(Date.parse(value.slice(0,19)+'Z'))*1000000n+BigInt((value.slice(20,-1)||'').padEnd(9,'0'));}
function cmp(a:unknown,b:unknown):number{const left=ns(a),right=ns(b);return left<right?-1:left>right?1:0;}
function source(value:unknown,owner?:string):Obj{
  const body=closed(value,['ownerScopeHash','sourceId','sourceRevision','contentHash']);
  if(!hash(body.ownerScopeHash)||(owner!==undefined&&body.ownerScopeHash!==owner)||!id(body.sourceId,'gensource')||!uint(body.sourceRevision,1)||!hash(body.contentHash))invalid();
  return body;
}
function acceptance(value:unknown):Obj{
  const body=closed(value,['kind','quoteId','quoteTag','priceVersion','taskHash']);
  if(body.kind!=='performance_quote'||!id(body.quoteId,'perfquote')||!tag(body.quoteTag,'dreamecho-performance-quote')||!hash(body.priceVersion)||!hash(body.taskHash))invalid();
  return body;
}
function input(value:unknown,owner:string):Obj{
  const body=closed(value,['kind','instruction','referenceSources']);
  if(body.kind!=='author_instruction'||!scalarText(body.instruction,1,65536))invalid();
  for(const item of array(body.referenceSources,0,16))source(item,owner);
  if(encoder.encode(canonicalJson(body)).length>262144)invalid();
  return body;
}
function authorTask(value:unknown):Obj{
  const body=closed(value,['purpose','selection','quantity','inputHash','inputCanonicalBytes','parameters']);
  const selection=closed(body.selection,['capability','modeKey','offerKey']);
  if(!['ugc_text','ugc_tags'].includes(String(selection.capability))||selection.modeKey!==null||!key(selection.offerKey)||body.quantity!==1||!hash(body.inputHash)||!uint(body.inputCanonicalBytes,1,262144)||encoder.encode(canonicalJson(body)).length>8192)invalid();
  const purpose=closed(body.purpose,['kind','editor','locale']);if(purpose.kind!=='account_generation')invalid();
  if(selection.capability==='ugc_text'){
    const params=closed(body.parameters,['kind','maxOutputTokens']);if(params.kind!=='text'||!uint(params.maxOutputTokens,1,32768))invalid();
  }else{
    const params=closed(body.parameters,['kind','maxTags','maxTagCharacters','maxOutputTokens']);if(params.kind!=='tags'||!uint(params.maxTags,1,16)||params.maxTagCharacters!==40||!uint(params.maxOutputTokens,1,4096))invalid();
  }
  return body;
}
export function validateAuthoringPerformanceOperationRequest(value:unknown):Wire.CreateAuthoringPerformanceOperationRequestV1{
  const body=closed(snapshot(value,270336),['ownerScopeHash','acceptance','input']);
  if(!hash(body.ownerScopeHash))invalid();acceptance(body.acceptance);input(body.input,body.ownerScopeHash);
  return body as Wire.CreateAuthoringPerformanceOperationRequestV1;
}
export function capturePerformanceGenerationQuote(value:unknown):Wire.PerformanceRetailQuoteV1{return snapshot(value,65536) as Wire.PerformanceRetailQuoteV1;}
export function capturePerformanceGenerationProof(value:unknown):PerformanceGenerationOperationProof{
  const body=snapshot(value,524288);
  closed(body,Object.hasOwn(body as object,'terminal')?['admission','terminal']:['admission']);
  return body as PerformanceGenerationOperationProof;
}
async function reviewed(request:Wire.CreateAuthoringPerformanceOperationRequestV1,raw:unknown):Promise<Wire.PerformanceRetailQuoteV1>{
  const quote=await decodePerformanceRetailQuote(raw,{ownerScopeHash:request.ownerScopeHash,role:'AUTHOR'});
  authorTask(quote.terms.task);
  const accepted=request.acceptance;
  if(accepted.quoteId!==quote.metadata.quoteId||accepted.quoteTag!==quote.metadata.etag||accepted.priceVersion!==quote.terms.price.priceVersion||accepted.taskHash!==await jsonFingerprint(quote.terms.task)||quote.terms.task.inputHash!==await jsonFingerprint(request.input)||quote.terms.task.inputCanonicalBytes!==encoder.encode(canonicalJson(request.input)).length)invalid();
  return quote;
}
function bindingFingerprint(binding:Obj):Promise<string>{return jsonFingerprint({kind:'dreamecho.authoring_performance_operation.create.v1',targetId:'authoring-performance-operations',request:{ownerScopeHash:binding.ownerScopeHash,clientMessageId:null,acceptance:binding.acceptance,task:binding.task}});}
export async function authoringPerformanceOperationFingerprint(value:unknown,quote:unknown):Promise<string>{
  const request=validateAuthoringPerformanceOperationRequest(value),captured=capturePerformanceGenerationQuote(quote);
  const checked=await reviewed(request,captured);
  return bindingFingerprint({ownerScopeHash:request.ownerScopeHash,acceptance:request.acceptance,task:checked.terms.task});
}

async function artifact(value:unknown,prefix:string):Promise<{body:Obj;metadata:Obj}>{
  const wrapper=closed(value,['body','metadata']),metadata=closed(wrapper.metadata,['contentHash','tag']);
  if(!hash(metadata.contentHash)||metadata.contentHash!==await jsonFingerprint(wrapper.body)||metadata.tag!=='"'+prefix+'-'+metadata.contentHash.slice(7)+'"')invalid();
  if(!wrapper.body||typeof wrapper.body!=='object')invalid();
  return {body:wrapper.body as Obj,metadata};
}
function funding(value:unknown,admission?:Obj,phase='OPEN'):Obj{
  const body=closed(value,['reservationId','phase','money','quota']);
  if(!id(body.reservationId,'reservation')||body.phase!==phase)invalid();
  const money=closed(body.money,['reservedUnits','heldUnits','capturedUnits','releasedUnits']);
  if(!Object.values(money).every(units))invalid();
  const reserved=BigInt(money.reservedUnits as string),held=BigInt(money.heldUnits as string),captured=BigInt(money.capturedUnits as string),released=BigInt(money.releasedUnits as string);
  if(reserved!==held+captured+released||(phase==='OPEN'&&(held!==reserved||captured!==0n||released!==0n))||(phase==='COMMITTED'&&(captured!==reserved||held!==0n||released!==0n))||(phase==='ABORTED'&&(released!==reserved||held!==0n||captured!==0n)))invalid();
  const quota=closed(body.quota,['quantity','allocationHash','hardLogicalKeyCount','freeBasisVersion','windows']);
  if(quota.quantity!==1||!hash(quota.allocationHash)||!uint(quota.hardLogicalKeyCount,0,256)||(quota.freeBasisVersion!==null&&!hash(quota.freeBasisVersion)))invalid();
  const quote=admission?.quote as Wire.PerformanceRetailQuoteV1|undefined;
  const original=admission?.funding as Obj|undefined;
  if(quote){
    if(money.reservedUnits!==quote.terms.price.chargeUnits||quota.freeBasisVersion!==quote.terms.quota.freeBasisVersion)invalid();
    if(original){const allocations=original.quota as Obj;if(body.reservationId!==original.reservationId||quota.allocationHash!==allocations.allocationHash||quota.hardLogicalKeyCount!==allocations.hardLogicalKeyCount)invalid();}
  }
  const free=quote?.terms.price.chargeKind==='free_allowance'?1:0;
  if(free&&quota.hardLogicalKeyCount===0)invalid();
  for(const[index,item]of array(quota.windows,2,2).entries()){
    const row=closed(item,['kind','startsAt','endsAt','hardHeld','hardUsed','hardReleased','freeHeld','freeUsed','freeReleased']);
    if(row.kind!==(index===0?'day':'month')||!timestamp(row.startsAt)||!timestamp(row.endsAt)||cmp(row.startsAt,row.endsAt)>=0)invalid();
    for(const name of ['hardHeld','hardUsed','hardReleased'])if(!uint(row[name],0,256))invalid();
    for(const name of ['freeHeld','freeUsed','freeReleased'])if(!uint(row[name],0,1))invalid();
    for(const[prefix,total]of [['hard',quota.hardLogicalKeyCount],['free',free]]as const){
      if(row[prefix+'Held']!==(phase==='OPEN'?total:0)||row[prefix+'Used']!==(phase==='COMMITTED'?total:0)||row[prefix+'Released']!==(phase==='ABORTED'?total:0))invalid();
    }
    if(quote&&(cmp(row.startsAt,quote.terms.quota.windows[index]!.startsAt)!==0||cmp(row.endsAt,quote.terms.quota.windows[index]!.endsAt)!==0))invalid();
  }
  return body;
}
export async function decodePerformanceAdmission(value:unknown):Promise<Wire.PerformanceAdmissionV1>{
  const source=snapshot(value),wrapper=await artifact(source,'de-perfadmit-v1');
  const body=closed(wrapper.body,['operationId','ownerScopeHash','binding','anchor','quote','inputSource','funding','acceptedAt']);
  if(!id(body.operationId,'perfop')||!hash(body.ownerScopeHash)||!timestamp(body.acceptedAt))invalid();
  const binding=closed(body.binding,['operationType','targetId','ownerScopeHash','acceptance','task','clientMessageId']);
  if(binding.operationType!=='authoring_performance_operation.create'||binding.targetId!=='authoring-performance-operations'||binding.ownerScopeHash!==body.ownerScopeHash||binding.clientMessageId!==null)invalid();
  const accepted=acceptance(binding.acceptance);authorTask(binding.task);
  const quote=await decodePerformanceRetailQuote(body.quote,{ownerScopeHash:body.ownerScopeHash,role:'AUTHOR'});
  if(!same(binding.task,quote.terms.task)||accepted.quoteId!==quote.metadata.quoteId||accepted.quoteTag!==quote.metadata.etag||accepted.priceVersion!==quote.terms.price.priceVersion||accepted.taskHash!==await jsonFingerprint(binding.task)||cmp(body.acceptedAt,quote.metadata.issuedAt)<0||cmp(body.acceptedAt,quote.metadata.expiresAt)>=0)invalid();
  const anchor=closed(body.anchor,['kind','operationId','purpose']);if(anchor.kind!=='account_operation'||anchor.operationId!==body.operationId||!same(anchor.purpose,quote.terms.task.purpose))invalid();
  const inputRef=sourceReference(body.inputSource,body.ownerScopeHash);if(inputRef.contentHash!==quote.terms.task.inputHash)invalid();
  funding(body.funding,{quote},'OPEN');
  return source as Wire.PerformanceAdmissionV1;
}
const sourceReference=source;
export function validatePerformanceAdmissionOriginalQuery(value:unknown):Wire.PerformanceAdmissionOriginalReadQueryV1{
  const body=closed(snapshot(value,4096),originalFields);
  if(body.operationType!=='authoring_performance_operation.create'||body.targetId!=='authoring-performance-operations'||!hash(body.ownerScopeHash)||!idem(body.idempotencyKey)||!hash(body.requestFingerprint))invalid();
  return body as Wire.PerformanceAdmissionOriginalReadQueryV1;
}
type AdmissionProof=Partial<Wire.PerformanceAdmissionOriginalReadQueryV1>&Readonly<{request?:Wire.CreateAuthoringPerformanceOperationRequestV1;quote?:Wire.PerformanceRetailQuoteV1}>;
export async function decodePerformanceAdmissionWrite(value:unknown,proof:AdmissionProof={}):Promise<Wire.PerformanceAdmissionWriteResultV1>{
  const source=snapshot(value),expected=snapshot(proof,524288);
  const allowed=[...originalFields,'request','quote'];if(Object.keys(expected).some(name=>!allowed.includes(name)))invalid();
  const hasQuery=originalFields.some(name=>Object.hasOwn(expected,name));
  if(hasQuery)validatePerformanceAdmissionOriginalQuery(Object.fromEntries(originalFields.map(name=>[name,(expected as Obj)[name]])));
  const captured=expected.request===undefined?undefined:validateAuthoringPerformanceOperationRequest(expected.request);
  const capturedQuote=expected.quote===undefined?undefined:capturePerformanceGenerationQuote(expected.quote);
  const wrapper=closed(source,['admission','receipt']),admission=await decodePerformanceAdmission(wrapper.admission),body=admission.body;
  const receipt=closed(wrapper.receipt,['operationId','operationType','targetId','ownerScopeHash','idempotencyKey','requestFingerprint','admissionContentHash','admissionTag','acceptedAt']);
  const frame=validatePerformanceAdmissionOriginalQuery(Object.fromEntries(originalFields.map(name=>[name,receipt[name]])));
  if(receipt.operationId!==body.operationId||frame.ownerScopeHash!==body.ownerScopeHash||receipt.admissionContentHash!==admission.metadata.contentHash||receipt.admissionTag!==admission.metadata.tag||receipt.acceptedAt!==body.acceptedAt||receipt.requestFingerprint!==await bindingFingerprint(body.binding))invalid();
  if(hasQuery&&originalFields.some(name=>(expected as Obj)[name]!==receipt[name]))invalid();
  if(captured){const quote=await reviewed(captured,body.quote);if(!same(quote,body.quote))invalid();}
  if(capturedQuote&&!same(await decodePerformanceRetailQuote(capturedQuote,{role:'AUTHOR',ownerScopeHash:body.ownerScopeHash}),body.quote))invalid();
  return {admission,receipt:receipt as Wire.PerformanceAdmissionReceiptV1};
}
export async function decodePerformanceAdmissionOriginal(value:unknown,query:Wire.PerformanceAdmissionOriginalReadQueryV1):Promise<Wire.PerformanceAdmissionOriginalReadResultV1>{
  const source=snapshot(value),expected=validatePerformanceAdmissionOriginalQuery(query);
  if((source as Obj)?.kind==='not_located'){closed(source,['kind']);return {kind:'not_located'};}
  const wrapper=closed(source,['kind','original']);if(wrapper.kind!=='located')invalid();
  return {kind:'located',original:await decodePerformanceAdmissionWrite(wrapper.original,expected)};
}

async function operationProof(value:unknown):Promise<{admission:Wire.PerformanceAdmissionV1;terminal?:Wire.PerformanceTerminalV1}>{
  const captured=capturePerformanceGenerationProof(value),admission=await decodePerformanceAdmission(captured.admission);
  const terminal=captured.terminal===undefined?undefined:await terminalValue(captured.terminal,admission);
  return terminal===undefined?{admission}:{admission,terminal};
}
export async function validatePerformanceGenerationProof(value:unknown):Promise<PerformanceGenerationOperationProof>{return operationProof(capturePerformanceGenerationProof(value));}
export async function validatePerformanceGenerationBoundProof(value:unknown,binding:Readonly<{operationId:string;ownerScopeHash?:string;admissionContentHash?:string;admissionRequestFingerprint?:string}>):Promise<PerformanceGenerationOperationProof>{
  const captured=capturePerformanceGenerationProof(value),expected=snapshot(binding,4096);
  closed(expected,['operationId','ownerScopeHash','admissionContentHash','admissionRequestFingerprint'].filter(name=>Object.hasOwn(expected,name)));
  if(!id(expected.operationId,'perfop')||Object.entries(expected).some(([name,value])=>name!=='operationId'&&!hash(value)))invalid();
  const checked=await operationProof(captured),admission=checked.admission;
  if(expected.operationId!==admission.body.operationId||(expected.ownerScopeHash!==undefined&&expected.ownerScopeHash!==admission.body.ownerScopeHash)||(expected.admissionContentHash!==undefined&&expected.admissionContentHash!==admission.metadata.contentHash)||(expected.admissionRequestFingerprint!==undefined&&expected.admissionRequestFingerprint!==await bindingFingerprint(admission.body.binding)))invalid();
  return checked;
}
async function terminalValue(value:unknown,admission:Wire.PerformanceAdmissionV1):Promise<Wire.PerformanceTerminalV1>{
  const source=snapshot(value),wrapper=await artifact(source,'de-perfterm-v1'),positive=wrapper.body.kind==='committed';
  const body=closed(wrapper.body,positive?['kind','operationId','ownerScopeHash','admissionContentHash','admissionRequestFingerprint','commitKey','controlVersion','fence','authorityGeneration','generationManifestHash','settlementId','result','funding','occurredAt']:['kind','operationId','ownerScopeHash','admissionContentHash','admissionRequestFingerprint','decisionId','releaseOperationId','negativeEvidenceHash','reason','controlVersion','closedFence','nextFence','authorityGeneration','funding','occurredAt']);
  if((!positive&&body.kind!=='aborted')||body.operationId!==admission.body.operationId||body.ownerScopeHash!==admission.body.ownerScopeHash||body.admissionContentHash!==admission.metadata.contentHash||body.admissionRequestFingerprint!==await bindingFingerprint(admission.body.binding)||!uint(body.controlVersion,1)||!uint(body.authorityGeneration,1)||!timestamp(body.occurredAt)||cmp(body.occurredAt,admission.body.acceptedAt)<0)invalid();
  funding(body.funding,admission.body,positive?'COMMITTED':'ABORTED');
  if(positive){
    if(!id(body.commitKey,'commit')||!id(body.settlementId,'settlement')||!uint(body.fence,1)||!hash(body.generationManifestHash))invalid();
    const result=generatedResult(body.result,admission.body.ownerScopeHash);
    const expectedKind=admission.body.binding.task.selection.capability==='ugc_text'?'text':'tags';
    if(result.kind!==expectedKind||(result.source as Obj).sourceId===admission.body.inputSource.sourceId)invalid();
  }else if(!id(body.decisionId,'decision')||!id(body.releaseOperationId,'operation')||!hash(body.negativeEvidenceHash)||!['user_cancelled','failed_before_dispatch','failed_known_negative','source_unavailable','budget_exhausted'].includes(String(body.reason))||!uint(body.closedFence,1,Number.MAX_SAFE_INTEGER-1)||body.nextFence!==body.closedFence+1)invalid();
  return source as Wire.PerformanceTerminalV1;
}
function generatedResult(value:unknown,owner:string):Obj{
  const body=closed(value,['resultId','kind','source','contentHash','canonicalBytes']);
  if(!id(body.resultId,'perfresult')||!['text','tags'].includes(String(body.kind))||!hash(body.contentHash)||!uint(body.canonicalBytes,1,1048576))invalid();
  if(sourceReference(body.source,owner).contentHash!==body.contentHash)invalid();return body;
}
export async function decodePerformanceTerminal(value:unknown,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceTerminalV1>{
  const source=snapshot(value),captured=capturePerformanceGenerationProof(proof);return terminalValue(source,(await operationProof(captured)).admission);
}
export function validatePerformanceTerminalOriginalQuery(value:unknown):Wire.PerformanceTerminalOriginalReadQueryV1{
  const body=closed(snapshot(value,4096),terminalFields);
  if(!hash(body.ownerScopeHash)||!id(body.operationId,'perfop')||!hash(body.admissionContentHash)||!hash(body.admissionRequestFingerprint))invalid();return body as Wire.PerformanceTerminalOriginalReadQueryV1;
}
function admissionQueryMatches(query:Wire.PerformanceTerminalOriginalReadQueryV1,admission:Wire.PerformanceAdmissionV1):Promise<void>{
  return bindingFingerprint(admission.body.binding).then(fp=>{if(query.ownerScopeHash!==admission.body.ownerScopeHash||query.operationId!==admission.body.operationId||query.admissionContentHash!==admission.metadata.contentHash||query.admissionRequestFingerprint!==fp)invalid();});
}
export async function decodePerformanceTerminalOriginal(value:unknown,query:Wire.PerformanceTerminalOriginalReadQueryV1,proof?:PerformanceGenerationOperationProof):Promise<Wire.PerformanceTerminalOriginalReadResultV1>{
  const source=snapshot(value),expected=validatePerformanceTerminalOriginalQuery(query),captured=proof===undefined?undefined:capturePerformanceGenerationProof(proof);
  if((source as Obj)?.kind==='not_located'){closed(source,['kind']);return {kind:'not_located'};}
  if((source as Obj)?.kind==='pending'){const row=closed(source,['kind','operationId','admissionContentHash']);if(row.operationId!==expected.operationId||row.admissionContentHash!==expected.admissionContentHash)invalid();return source as Wire.PerformanceTerminalOriginalReadResultV1;}
  const wrapper=closed(source,['kind','terminal']);if(wrapper.kind!=='located'||captured===undefined)invalid();
  const checked=await operationProof(captured);await admissionQueryMatches(expected,checked.admission);
  return {kind:'located',terminal:await terminalValue(wrapper.terminal,checked.admission)};
}
export async function decodePerformanceOperationState(value:unknown,operationId:string,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceOperationStateV1>{
  const source=snapshot(value),captured=capturePerformanceGenerationProof(proof);if(!id(operationId,'perfop'))invalid();
  const checked=await operationProof(captured),wrapper=await artifact(source,'de-perfstate-v1');
  const body=closed(wrapper.body,['admission','controlVersion','fence','authorityGeneration','status','funding','terminal']);
  if(!same(body.admission,checked.admission)||operationId!==checked.admission.body.operationId||!uint(body.controlVersion,1)||!uint(body.fence,1)||!uint(body.authorityGeneration,1))invalid();
  if(body.status==='committed'||body.status==='aborted'){
    const terminal=await terminalValue(body.terminal,checked.admission),closedBody=terminal.body;
    if(body.status!==closedBody.kind||!same(body.funding,closedBody.funding)||body.controlVersion!==closedBody.controlVersion||body.authorityGeneration!==closedBody.authorityGeneration||body.fence!==(closedBody.kind==='committed'?closedBody.fence:closedBody.nextFence))invalid();
  }else{if(!['accepted','running','prepared','reconciling'].includes(String(body.status))||body.terminal!==null)invalid();funding(body.funding,checked.admission.body,'OPEN');}
  return source as Wire.PerformanceOperationStateV1;
}

export function validatePerformanceCancellationRequest(value:unknown):Wire.RequestAuthoringPerformanceCancellationV1{
  const body=closed(snapshot(value,4096),['ownerScopeHash','admissionContentHash','expectedControlVersion','reason']);
  if(!hash(body.ownerScopeHash)||!hash(body.admissionContentHash)||!uint(body.expectedControlVersion)||body.reason!=='user_requested')invalid();return body as Wire.RequestAuthoringPerformanceCancellationV1;
}
export function performanceCancellationFingerprint(operationId:string,value:unknown):Promise<string>{
  const request=validatePerformanceCancellationRequest(value);if(!id(operationId,'perfop'))invalid();return jsonFingerprint({kind:'dreamecho.authoring_performance_operation.cancel.v1',operationId,request});
}
export function validatePerformanceCancellationOriginalQuery(value:unknown):Wire.PerformanceCancellationOriginalReadQueryV1{
  const body=closed(snapshot(value,4096),originalFields);
  if(body.operationType!=='authoring_performance_operation.cancel'||!id(body.targetId,'perfop')||!hash(body.ownerScopeHash)||!idem(body.idempotencyKey)||!hash(body.requestFingerprint))invalid();return body as Wire.PerformanceCancellationOriginalReadQueryV1;
}
export async function decodePerformanceCancellationWrite(value:unknown,query:Wire.PerformanceCancellationOriginalReadQueryV1,proof:PerformanceGenerationOperationProof,request?:Wire.RequestAuthoringPerformanceCancellationV1):Promise<Wire.PerformanceCancellationWriteResultV1>{
  const source=snapshot(value),expected=validatePerformanceCancellationOriginalQuery(query),captured=capturePerformanceGenerationProof(proof),input=request===undefined?undefined:validatePerformanceCancellationRequest(request);
  const wrapper=closed(source,['decision','receipt']),checked=await operationProof(captured),decision=await artifact(wrapper.decision,'de-perfcancel-v1');
  const body=closed(decision.body,['operationId','request','disposition','terminal','decidedAt']);
  const original=validatePerformanceCancellationRequest(body.request),admission=checked.admission;
  if(body.operationId!==expected.targetId||body.operationId!==admission.body.operationId||original.ownerScopeHash!==expected.ownerScopeHash||original.ownerScopeHash!==admission.body.ownerScopeHash||original.admissionContentHash!==admission.metadata.contentHash||!['aborted','already_terminal'].includes(String(body.disposition))||!timestamp(body.decidedAt)||(input!==undefined&&!same(input,original)))invalid();
  const terminal=await terminalValue(body.terminal,admission);
  if(cmp(body.decidedAt,terminal.body.occurredAt)<0||(body.disposition==='aborted'&&(terminal.body.kind!=='aborted'||terminal.body.reason!=='user_cancelled'||original.expectedControlVersion>=Number.MAX_SAFE_INTEGER||terminal.body.controlVersion!==original.expectedControlVersion+1)))invalid();
  const receipt=closed(wrapper.receipt,['operationId','operationType','ownerScopeHash','idempotencyKey','requestFingerprint','decisionContentHash','decisionTag','decidedAt']);
  if(receipt.operationId!==expected.targetId||receipt.operationType!==expected.operationType||receipt.ownerScopeHash!==expected.ownerScopeHash||receipt.idempotencyKey!==expected.idempotencyKey||receipt.requestFingerprint!==expected.requestFingerprint||receipt.requestFingerprint!==await performanceCancellationFingerprint(body.operationId as string,original)||receipt.decisionContentHash!==decision.metadata.contentHash||receipt.decisionTag!==decision.metadata.tag||receipt.decidedAt!==body.decidedAt)invalid();
  return source as Wire.PerformanceCancellationWriteResultV1;
}
export async function decodePerformanceCancellationOriginal(value:unknown,query:Wire.PerformanceCancellationOriginalReadQueryV1,proof?:PerformanceGenerationOperationProof):Promise<Wire.PerformanceCancellationOriginalReadResultV1>{
  const source=snapshot(value),expected=validatePerformanceCancellationOriginalQuery(query),captured=proof===undefined?undefined:capturePerformanceGenerationProof(proof);
  if((source as Obj)?.kind==='not_located'){closed(source,['kind']);return {kind:'not_located'};}
  const wrapper=closed(source,['kind','original']);if(wrapper.kind!=='located'||captured===undefined)invalid();
  return {kind:'located',original:await decodePerformanceCancellationWrite(wrapper.original,expected,captured)};
}
export function validatePerformanceAuthorResultQuery(value:unknown):Wire.PerformanceAuthorResultBodyReadQueryV1{
  const body=closed(snapshot(value,4096),resultFields);
  if(!hash(body.ownerScopeHash)||!id(body.operationId,'perfop')||!hash(body.admissionContentHash)||!hash(body.terminalContentHash)||!id(body.resultId,'perfresult')||!hash(body.resultContentHash))invalid();return body as Wire.PerformanceAuthorResultBodyReadQueryV1;
}
export async function decodePerformanceAuthorResultBody(value:unknown,query:Wire.PerformanceAuthorResultBodyReadQueryV1,proof:PerformanceGenerationOperationProof):Promise<Wire.PerformanceAuthorResultBodyV1>{
  const source=snapshot(value,1052672),expected=validatePerformanceAuthorResultQuery(query),captured=capturePerformanceGenerationProof(proof),checked=await operationProof(captured);
  if(!checked.terminal||checked.terminal.body.kind!=='committed')invalid();
  const terminal=checked.terminal,admission=checked.admission,terminalBody=terminal.body;if(terminalBody.kind!=='committed')invalid();
  if(expected.ownerScopeHash!==admission.body.ownerScopeHash||expected.operationId!==admission.body.operationId||expected.admissionContentHash!==admission.metadata.contentHash||expected.terminalContentHash!==terminal.metadata.contentHash||expected.resultId!==terminalBody.result.resultId||expected.resultContentHash!==terminalBody.result.contentHash)invalid();
  const body=closed(source,['operationId','admissionContentHash','terminalContentHash','result','payload']);
  if(body.operationId!==expected.operationId||body.admissionContentHash!==expected.admissionContentHash||body.terminalContentHash!==expected.terminalContentHash||!same(body.result,terminalBody.result))invalid();
  const result=generatedResult(body.result,expected.ownerScopeHash),payload=body.payload as Obj;
  if(result.kind==='text'){const text=closed(payload,['kind','text']);if(text.kind!=='text'||!scalarText(text.text,1,65536))invalid();}
  else{const tags=closed(payload,['kind','tags']);if(tags.kind!=='tags')invalid();const values=array(tags.tags,0,16);if(!values.every(value=>scalarText(value,1,40))||new Set(values).size!==values.length||values.length>Number((admission.body.binding.task.parameters as Obj).maxTags))invalid();}
  const bytes=encoder.encode(canonicalJson(payload)).length;
  if(bytes>1048576||bytes!==result.canonicalBytes||result.contentHash!==await jsonFingerprint(payload))invalid();
  return source as Wire.PerformanceAuthorResultBodyV1;
}
export function decodePerformanceAuthorWallet(value:unknown):Wire.PerformanceAuthorWalletV1{
  const source=snapshot(value,4096);
  if((source as Obj)?.kind==='absent'){
    const body=closed(source,['kind','creditUnit','postedBalance','availableUnits','heldUnits','revision']);
    if(body.creditUnit!=='dreamecho_credit'||body.postedBalance!=='0'||body.availableUnits!=='0'||body.heldUnits!=='0'||body.revision!==0)invalid();
  }else{
    const body=closed(source,['kind','wallet']);if(body.kind!=='existing')invalid();
    const wallet=closed(body.wallet,['walletId','creditUnit','postedBalance','availableUnits','heldUnits','revision']);
    if(!id(wallet.walletId,'wallet')||wallet.creditUnit!=='dreamecho_credit'||!units(wallet.postedBalance)||!units(wallet.availableUnits)||!units(wallet.heldUnits)||!uint(wallet.revision)||BigInt(wallet.postedBalance)!==BigInt(wallet.availableUnits)+BigInt(wallet.heldUnits))invalid();
  }
  return source as Wire.PerformanceAuthorWalletV1;
}
export async function decodePerformanceGenerationReadiness(value:unknown,binding:Readonly<{principalId?:string;ownerScopeHash?:string}>={}):Promise<Wire.PerformanceGenerationReadinessV1>{
  const source=snapshot(value),expected=snapshot(binding,4096);closed(expected,['principalId','ownerScopeHash'].filter(name=>Object.hasOwn(expected,name)));
  if((expected.principalId!==undefined&&!id(expected.principalId,'principal'))||(expected.ownerScopeHash!==undefined&&!hash(expected.ownerScopeHash)))invalid();
  const wrapper=await artifact(source,'de-generation-readiness-v1'),body=closed(wrapper.body,['schemaVersion','principalId','ownerScopeHash','evaluatedAt','catalogTag','entitlementRevision','preferenceTag','readinessVersion','capabilities']);
  if(body.schemaVersion!=='1'||!id(body.principalId,'principal')||!hash(body.ownerScopeHash)||!timestamp(body.evaluatedAt)||!tag(body.catalogTag,'dreamecho-capability-catalog')||!uint(body.entitlementRevision)||!tag(body.preferenceTag,'dreamecho-performance-preferences')||!hash(body.readinessVersion)||(expected.principalId!==undefined&&expected.principalId!==body.principalId)||(expected.ownerScopeHash!==undefined&&expected.ownerScopeHash!==body.ownerScopeHash))invalid();
  const allKeys=new Set<string>();let count=0;
  for(const[index,item]of array(body.capabilities,2,2).entries()){
    const cap=closed(item,['capability','available','reason','eligibleOffers']);if(cap.capability!==(index===0?'ugc_text':'ugc_tags')||typeof cap.available!=='boolean')invalid();
    const offers=array(cap.eligibleOffers,0,128);let available=false;const failures:string[]=[];
    for(const item of offers){
      const offer=closed(item,['offerKey','availability']),status=closed(offer.availability,['available','executionKind','reason']);
      if(!key(offer.offerKey)||allKeys.has(offer.offerKey)||++count>128||typeof status.available!=='boolean')invalid();allKeys.add(offer.offerKey);
      if(status.available){if(!['production','synthetic_fixture'].includes(String(status.executionKind))||status.reason!==null)invalid();available=true;}
      else{if(status.executionKind!==null||!prerequisiteOrder.includes(String(status.reason)))invalid();failures.push(String(status.reason));}
    }
    if(cap.available!==available)invalid();
    if(available){if(cap.reason!==null)invalid();}
    else if(offers.length===0){if(!['policy_not_configured','offer_unavailable','no_eligible_offer'].includes(String(cap.reason)))invalid();}
    else if(cap.reason!==prerequisiteOrder.find(reason=>failures.includes(reason)))invalid();
  }
  const version={kind:'dreamecho.authoring.performance.readiness.v1',ownerScopeHash:body.ownerScopeHash,catalogTag:body.catalogTag,entitlementRevision:body.entitlementRevision,preferenceTag:body.preferenceTag,capabilities:body.capabilities};
  if(body.readinessVersion!==await jsonFingerprint(version))invalid();return source as Wire.PerformanceGenerationReadinessV1;
}

export function parsePerformanceGenerationJson(raw:string,limit=262144):unknown{
  if(typeof raw!=='string'||!uint(limit,1,1052672)||raw.length>limit)invalid();return parsePerformanceAccountJson(raw,limit);
}
export async function readPerformanceGenerationJson(response:Response,signal:AbortSignal,assertCurrent:()=>void,limit=262144):Promise<unknown>{
  if(!uint(limit,1,1052672)){void response.body?.cancel().catch(()=>{});invalid();}
  const declared=response.headers.get('Content-Length');
  if(declared!==null&&(!/^[0-9]+$/.test(declared)||declared.length>32||BigInt(declared)>BigInt(limit))){void response.body?.cancel().catch(()=>{});invalid();}
  if(!response.body)invalid();
  const reader=response.body.getReader(),chunks:Uint8Array[]=[];let bytes=0,all:Uint8Array|undefined;
  const cancel=()=>{void reader.cancel().catch(()=>{});};signal.addEventListener('abort',cancel,{once:true});
  try{
    while(true){assertCurrent();if(signal.aborted)invalid();const next=await reader.read();if(!next.done)chunks.push(next.value);assertCurrent();if(signal.aborted)invalid();if(next.done)break;bytes+=next.value.byteLength;if(bytes>limit){cancel();invalid();}}
    all=new Uint8Array(bytes);let offset=0;for(const chunk of chunks){all.set(chunk,offset);offset+=chunk.length;}
    return parsePerformanceGenerationJson(new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(all),limit);
  }finally{for(const chunk of chunks)chunk.fill(0);all?.fill(0);signal.removeEventListener('abort',cancel);cancel();reader.releaseLock();}
}
export function validatePerformanceGenerationTransport(key:unknown,writing:boolean):void{if(writing?!idem(key):key!==undefined)invalid();}
const errorStatuses:Readonly<Record<string,number>>={
  DREAMECHO_REQUEST_INVALID:400,DREAMECHO_RESOURCE_NOT_FOUND:404,DREAMECHO_OPERATION_IDEMPOTENCY_CONFLICT:409,DREAMECHO_OPERATION_PRECONDITION_REQUIRED:428,
  DREAMECHO_OPERATION_UNKNOWN_OUTCOME:503,DREAMECHO_SERVICE_UNAVAILABLE:503,DREAMECHO_AUTHORITY_CONTINUITY_UNPROVEN:503,DREAMECHO_AUTHORITY_INCONSISTENT:503,
  DREAMECHO_PERFORMANCE_QUOTE_INVALID:422,DREAMECHO_PERFORMANCE_QUOTE_REVIEW_REQUIRED:409,DREAMECHO_PERFORMANCE_QUOTA_EXHAUSTED:409,
  DREAMECHO_PERFORMANCE_QUOTA_CONFIGURATION_UNSUPPORTED:409,DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED:503,DREAMECHO_PERFORMANCE_SELECTION_UNAVAILABLE:409,
  DREAMECHO_PERFORMANCE_CATALOG_NOT_CONFIGURED:409,DREAMECHO_COMMERCE_INSUFFICIENT_CREDITS:422,DREAMECHO_PERFORMANCE_QUOTE_EXPIRED:409,
  DREAMECHO_PERFORMANCE_OPERATION_CAPACITY_EXHAUSTED:409,DREAMECHO_PERFORMANCE_OPERATION_STATE_CONFLICT:409,DREAMECHO_GENERATION_SOURCE_ERASED:410,
};
export function decodePerformanceGenerationProblem(value:unknown,status:number):string{
  const body=closed(snapshot(value),['type','title','status','errorCode','requestId','retryable','details']);
  if(typeof body.type!=='string'||!/^urn:dreamecho:problem:[a-z0-9-]+$(?![\s\S])/.test(body.type)||!scalarText(body.title,1,128)||/[\u0000-\u001f\u007f]/.test(body.title)||body.status!==status||typeof body.errorCode!=='string'||errorStatuses[body.errorCode]!==status||!id(body.requestId,'request')||body.retryable!==false)invalid();
  closed(body.details,[]);return body.errorCode;
}
