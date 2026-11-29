import {FetchDreamEchoApi,newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {parseContentTransferPayloadJson} from './content-transfer.ts';
import {actorPrivateConfigurationRequest,actorPrivateConfigurationValid} from './actor-private-planner.ts';
import type {ActorPrivateConfiguration,ActorPrivateConfigurationRequest,ActorPrivateConfigurationReceipt} from './actor-private-planner.ts';

export type ActorPrivateOriginal=Readonly<{idempotencyKey:string;requestFingerprint:string;request:ActorPrivateConfigurationRequest}>;
const closed=(v:unknown,keys:readonly string[]):Record<string,unknown>=>{
 if(!v||typeof v!=='object'||Array.isArray(v)||Object.getPrototypeOf(v)!==Object.prototype)throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');
 const r=v as Record<string,unknown>;if(Object.keys(r).length!==keys.length||keys.some(k=>!Object.hasOwn(r,k)))throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');return r;
};
const scope=(release:string,actor:string)=>release+':'+actor;
function configuration(v:unknown):ActorPrivateConfiguration{
 const c=closed(v,['schemaVersion','characterId','revision','mode','privateModelKey','publicModelKey','privateReadConsent','privatePlanningConsent','publicInstructionDisclosure','allowPublicOnly']);
 if(typeof c.characterId!=='string'||typeof c.privateModelKey!=='string'||typeof c.publicModelKey!=='string'||typeof c.privateReadConsent!=='boolean'||typeof c.privatePlanningConsent!=='boolean'||typeof c.allowPublicOnly!=='boolean'||!Array.isArray(c.publicInstructionDisclosure)||!c.publicInstructionDisclosure.every(x=>typeof x==='string'))throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');
 const result=c as unknown as ActorPrivateConfiguration;if(!actorPrivateConfigurationValid(result))throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');return structuredClone(result);
}
async function receipt(v:unknown,request:ActorPrivateConfigurationRequest):Promise<ActorPrivateConfigurationReceipt>{
 const r=closed(v,['schemaVersion','operationId','releaseHash','configurationHash','configuration','state']),c=configuration(r.configuration);
 if(r.schemaVersion!=='1'||r.state!=='saved'||typeof r.operationId!=='string'||!/^de_operation_[0-9a-hjkmnp-tv-z]{26}$/.test(r.operationId)||r.releaseHash!==request.releaseHash||canonicalJson(c)!==canonicalJson(request.configuration)||r.configurationHash!==await jsonFingerprint(c))throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');
 return structuredClone(r) as ActorPrivateConfigurationReceipt;
}
async function body(response:Response):Promise<unknown>{
 if(!response.ok||response.headers.get('content-type')?.split(';')[0]?.trim()!=='application/json'||!response.headers.get('cache-control')?.toLowerCase().split(',').some(x=>x.trim()==='no-store')||!response.body)throw Error('DREAMECHO_ACTOR_PRIVATE_OUTCOME_UNCONFIRMED');
 const reader=response.body.getReader(),parts:Uint8Array[]=[];let count=0;
 try{for(;;){const p=await reader.read();if(p.done)break;count+=p.value.length;if(count>65536)throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');parts.push(p.value);}const bytes=new Uint8Array(count);let at=0;for(const p of parts){bytes.set(p,at);at+=p.length;}return parseContentTransferPayloadJson(new TextDecoder('utf-8',{fatal:true}).decode(bytes),65536).value;}
 finally{await reader.cancel().catch(()=>{});reader.releaseLock();}
}

/** One session-owned command journal across actors. Unknown writes can only be
 * inspected under their original key. No retry, fresh key, localStorage, or
 * response transfer to another account/actor is performed here. Root mounts
 * this client once per session and retains it across panel identity changes. */
export class ActorPrivatePlannerClient{
 readonly binding;#records=new Map<string,{original:ActorPrivateOriginal|null;receipt:ActorPrivateConfigurationReceipt|null}>();
 constructor(readonly api:FetchDreamEchoApi){this.binding=api.session.capture();}
 async #request(kind:'commands'|'queries'|'original-queries',value:unknown,key?:string):Promise<unknown>{
  const session=this.api.session;session.assertCurrent(this.binding);const abort=new AbortController(),release=session.trackAbort(this.binding,abort),timer=setTimeout(()=>abort.abort(),this.api.network.timeoutMs??15000);
  try{const response=await this.api.network.fetch(this.api.network.baseUrl+'/api/dreamecho/v1/actor-private-configuration-'+kind,{method:'POST',headers:{Authorization:session.authorization(this.binding),Accept:'application/json','Content-Type':'application/json',...(key?{'Idempotency-Key':key}:{})},body:JSON.stringify(value),credentials:'omit',redirect:'error',cache:'no-store',signal:abort.signal});session.assertCurrent(this.binding);const result=await body(response);session.assertCurrent(this.binding);return result;}
  finally{clearTimeout(timer);release();}
 }
 original(release:string,actor:string):ActorPrivateOriginal|null{this.api.session.assertCurrent(this.binding);return structuredClone(this.#records.get(scope(release,actor))?.original??null);}
 async save(value:ActorPrivateConfigurationRequest):Promise<ActorPrivateConfigurationReceipt>{
  this.api.session.assertCurrent(this.binding);const request=actorPrivateConfigurationRequest(value.releaseHash,value.configuration),identity=scope(request.releaseHash,request.configuration.characterId);
  if(canonicalJson(value)!==canonicalJson(request)||this.#records.has(identity))throw Error('DREAMECHO_ACTOR_PRIVATE_ORIGINAL_READ_REQUIRED');
  const row={original:null as ActorPrivateOriginal|null,receipt:null as ActorPrivateConfigurationReceipt|null};this.#records.set(identity,row);
  // Reserve the identity synchronously, before the first await, to close double clicks.
  const original={idempotencyKey:newId('idempotency'),requestFingerprint:await jsonFingerprint({kind:'dreamecho.actor_private_configuration.v1',request}),request};
  this.api.session.assertCurrent(this.binding);row.original=structuredClone(original);
  const result=await receipt(await this.#request('commands',request,original.idempotencyKey),request);this.api.session.assertCurrent(this.binding);row.receipt=result;return structuredClone(result);
 }
 async inspect(release:string,actor:string):Promise<ActorPrivateConfigurationReceipt|null>{
  this.api.session.assertCurrent(this.binding);const row=this.#records.get(scope(release,actor));if(!row?.original)throw Error('DREAMECHO_ACTOR_PRIVATE_ORIGINAL_UNAVAILABLE');
  const original=row.original,result=await this.#request('original-queries',{schemaVersion:'1',idempotencyKey:original.idempotencyKey,requestFingerprint:original.requestFingerprint});
  const r=result as Record<string,unknown>;
  if(r?.kind==='not_located'){const v=closed(r,['kind','resultIsNoncommitProof']);if(v.resultIsNoncommitProof!==false)throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');return null;}
  const v=closed(r,['kind','receipt']);if(v.kind!=='located')throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');const found=await receipt(v.receipt,original.request);this.api.session.assertCurrent(this.binding);row.receipt=found;return structuredClone(found);
 }
 async read(releaseHash:string,characterId:string):Promise<ActorPrivateConfiguration|null>{
  if(!/^sha256:[0-9a-f]{64}$/.test(releaseHash)||!/^de_character_[0-9a-hjkmnp-tv-z]{26}$/.test(characterId))throw Error('DREAMECHO_ACTOR_PRIVATE_CONFIGURATION_INVALID');
  const result=await this.#request('queries',{schemaVersion:'1',releaseHash,characterId}),r=result as Record<string,unknown>;
  if(r?.kind==='not_configured'){closed(r,['kind']);return null;}const v=closed(r,['kind','configuration']);if(v.kind!=='configured')throw Error('DREAMECHO_ACTOR_PRIVATE_RESPONSE_INVALID');const c=configuration(v.configuration);if(c.characterId!==characterId)throw Error('DREAMECHO_ACTOR_PRIVATE_SCOPE_MISMATCH');return c;
 }
}
