import type {PlayerMediaCreateRequestV1,PlayerMediaOriginalQueryV1,PlayerMediaOriginalV1,PlayerMediaQuoteRequestV1,PlayerMediaSourceSelectorV1,PlayerMediaVoicesV1,PerformanceRetailQuoteWriteResultV1} from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {NetworkPort,SessionBinding,SessionOwner} from './types.ts';

export type MediaFingerprint=(value:unknown)=>Promise<string>;
type Entry={sent:boolean;original:PlayerMediaOriginalQueryV1|null;value:PlayerMediaOriginalV1|null};
const entries=new WeakMap<SessionOwner,Map<string,Entry>>();
const clone=<T>(v:T):T=>structuredClone(v);
const closed=(v:unknown,keys:string[]):v is Record<string,unknown>=>!!v&&typeof v==='object'&&!Array.isArray(v)&&Object.keys(v).every(k=>keys.includes(k));
const digest=(v:unknown):v is string=>typeof v==='string'&&/^sha256:[a-f0-9]{64}$/.test(v);
const typed=(v:unknown,k:string)=>typeof v==='string'&&new RegExp(`^de_${k}_[0-9a-hjkmnp-tv-z]{26}$`).test(v);
function abortable<T>(promise:Promise<T>,signal:AbortSignal):Promise<T>{if(signal.aborted)return Promise.reject(signal.reason);return new Promise<T>((resolve,reject)=>{const fail=()=>reject(signal.reason??Error('Media request aborted'));signal.addEventListener('abort',fail,{once:true});promise.then(resolve,reject).finally(()=>signal.removeEventListener('abort',fail)).catch(()=>{});});}

/** One explicit media purchase, with original-only recovery after the send boundary. */
export class PlayerMediaExecutionClient{
 #session:SessionOwner;#binding:SessionBinding;#network:NetworkPort;#fingerprint:MediaFingerprint;#source:PlayerMediaSourceSelectorV1;#entry:Entry;#release:()=>void;#disposed=false;#controllers=new Set<AbortController>();
 constructor(session:SessionOwner,network:NetworkPort,source:PlayerMediaSourceSelectorV1,fingerprint:MediaFingerprint){
  const base=new URL(network.baseUrl);if(!['http:','https:'].includes(base.protocol)||base.username||base.password)throw Error('Invalid media transport');this.#session=session;this.#binding=session.capture();this.#network={...network,baseUrl:base.origin};this.#fingerprint=fingerprint;this.#source=clone(source);
  const cache=entries.get(session)??new Map<string,Entry>();entries.set(session,cache);const key=JSON.stringify([this.#binding.principalId,this.#binding.sessionEpoch,source]);if(!cache.has(key)){if(cache.size>=128)throw Error('Media operation history is full');cache.set(key,{sent:false,original:null,value:null});}this.#entry=cache.get(key)!;
  this.#release=session.trackDisposal(this.#binding,()=>{cache.clear();this.dispose();});
 }
 get originalOnly():boolean{return this.#entry.sent;}
 get original():PlayerMediaOriginalQueryV1|null{return clone(this.#entry.original);}
 #current():void{this.#session.assertCurrent(this.#binding);if(this.#disposed)throw Error('Media view disposed');}
 async request(path:string,body?:unknown,key?:string):Promise<unknown>{
  this.#current();const controller=new AbortController();this.#controllers.add(controller);const timer=setTimeout(()=>controller.abort(Error('Media request timed out')),Math.min(this.#network.timeoutMs??12000,12000));
  try{const response=await abortable(this.#network.fetch(new URL('/api/dreamecho/v1/player-media/'+path,this.#network.baseUrl).href,{method:body===undefined?'GET':'POST',headers:{Authorization:this.#session.authorization(this.#binding),Accept:'application/json',...(body===undefined?{}:{'Content-Type':'application/json'}),...(key?{'Idempotency-Key':key}:{})},...(body===undefined?{}:{body:JSON.stringify(body)}),signal:controller.signal,redirect:'error',credentials:'omit',cache:'no-store',referrerPolicy:'no-referrer'}),controller.signal);this.#current();
   if(!response.ok||response.headers.get('Content-Type')?.split(';')[0]!=='application/json'||!response.headers.get('Cache-Control')?.includes('no-store')){void response.body?.cancel();throw Error('Media service unavailable; committed text remains available');}
   const declared=response.headers.get('Content-Length');if(declared!==null&&(!/^\d+$/.test(declared)||Number(declared)>524288)){void response.body?.cancel();throw Error('Media result exceeded its budget');}
   if(!response.body)throw Error('Media result unavailable');const reader=response.body.getReader();const chunks:Uint8Array[]=[];let length=0;
   try{for(;;){const next=await abortable(reader.read(),controller.signal);if(next.done)break;length+=next.value.byteLength;if(length>524288){next.value.fill(0);throw Error('Media result exceeded its budget');}chunks.push(next.value);this.#current();}const bytes=new Uint8Array(length);let offset=0;for(const part of chunks){bytes.set(part,offset);offset+=part.byteLength;part.fill(0);}try{this.#current();return JSON.parse(new TextDecoder('utf-8',{fatal:true}).decode(bytes)) as unknown;}finally{bytes.fill(0);}}
   finally{for(const part of chunks)part.fill(0);void reader.cancel().catch(()=>{});try{reader.releaseLock();}catch{/* Abort still closes this view. */}}
  }finally{clearTimeout(timer);this.#controllers.delete(controller);}
 }
 async available():Promise<boolean>{try{const v=await this.request('status');return closed(v,['enabled'])&&v.enabled===true;}catch{return false;}}
 async voices():Promise<PlayerMediaVoicesV1>{const v=await this.request('voices',this.#source);if(!closed(v,['voices'])||!Array.isArray(v.voices)||v.voices.length>64||v.voices.some(x=>!closed(x,['voiceGrantId','characterId','licenseProvenanceHash','validUntil'])||!typed(x.voiceGrantId,'voicegrant')||x.characterId!==this.#source.speakerCharacterId||!digest(x.licenseProvenanceHash)||typeof x.validUntil!=='string'||Date.parse(x.validUntil)<=Date.now()))throw Error('Voice grant unavailable');return clone(v) as PlayerMediaVoicesV1;}
 quote(request:PlayerMediaQuoteRequestV1,key:string):Promise<unknown>{if(this.#entry.sent)throw Error('Inspect the original media operation');return this.request('quotes',request,key);}
 async #adopt(value:unknown):Promise<PlayerMediaOriginalV1>{
  if(!closed(value,['kind','receipt','sidecar'])||!['located','not_located'].includes(String(value.kind)))throw Error('Invalid media original');
  if(value.kind==='not_located'){if(Object.keys(value).length!==1)throw Error('Invalid media original');return {kind:'not_located'};}
  const receipt=value.receipt;if(!closed(receipt,['operationId','taskId','idempotencyKey','requestFingerprint','admissionContentHash','source','state','funding','acceptedAt'])||!typed(receipt.operationId,'perfop')||!typed(receipt.taskId,'job')||typeof receipt.idempotencyKey!=='string'||!/^[A-Za-z0-9_-]{16,128}$/.test(receipt.idempotencyKey)||!digest(receipt.requestFingerprint)||!digest(receipt.admissionContentHash)||!['accepted','running','reconciling','committed','aborted'].includes(String(receipt.state))||await this.#fingerprint(receipt.source)!==await this.#fingerprint(this.#source))throw Error('Invalid media receipt');
  if(value.sidecar!==undefined){const sidecar=value.sidecar;if(!closed(sidecar,['schemaVersion','operationId','version','source','textHash','voiceGrantId','asset','sourceManifest','licenseProvenanceHash','terminalContentHash','createdAt','durationMs'])||sidecar.schemaVersion!=='1'||sidecar.operationId!==receipt.operationId||sidecar.version!==1||!digest(sidecar.textHash)||!digest(sidecar.licenseProvenanceHash)||!digest(sidecar.terminalContentHash)||!Number.isSafeInteger(sidecar.durationMs)||Number(sidecar.durationMs)<1||Number(sidecar.durationMs)>120000||await this.#fingerprint(sidecar.source)!==await this.#fingerprint(this.#source))throw Error('Invalid media sidecar');}
  this.#current();this.#entry.sent=true;this.#entry.original={idempotencyKey:receipt.idempotencyKey,requestFingerprint:receipt.requestFingerprint};this.#entry.value=clone(value) as PlayerMediaOriginalV1;return clone(value) as PlayerMediaOriginalV1;
 }
 async inspectSource():Promise<PlayerMediaOriginalV1>{return this.#adopt(await this.request('source-originals',this.#source));}
 async recover():Promise<PlayerMediaOriginalV1>{if(!this.#entry.original)return this.inspectSource();const result=await this.#adopt(await this.request('originals',{runId:this.#source.sourceRunId,original:this.#entry.original}));if(result.kind==='not_located')return this.inspectSource();return result;}
 async confirm(quote:PerformanceRetailQuoteWriteResultV1,key:string,clientMessageId:string):Promise<PlayerMediaOriginalV1>{
  this.#current();if(this.#entry.sent)return this.recover();const q=quote.quote;if(Date.parse(q.metadata.expiresAt)<=Date.now())throw Error('Quote expired');const request:PlayerMediaCreateRequestV1={source:clone(this.#source),acceptance:{kind:'performance_quote',quoteId:q.metadata.quoteId,quoteTag:q.metadata.etag,priceVersion:q.terms.price.priceVersion,taskHash:await this.#fingerprint(q.terms.task)},clientMessageId};const original={idempotencyKey:key,requestFingerprint:await this.#fingerprint({kind:'dreamecho.player_media.operation.create.v1',request})};this.#current();if(this.#entry.sent)return this.recover();
  // Set this before fetch. No catch path may issue another create or new key.
  this.#entry.sent=true;this.#entry.original=clone(original);return this.#adopt(await this.request('operations',request,key));
 }
 dispose():void{if(this.#disposed)return;this.#disposed=true;for(const c of this.#controllers)c.abort();this.#controllers.clear();this.#release();}
}
