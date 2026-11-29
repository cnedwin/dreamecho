import type * as Wire from '../../dreamecho-sdk-typescript/generated/types.ts';
import type {NetworkPort,SessionBinding,SessionOwner} from './types.ts';
import {decodeProviderBuiltinVoice as decode} from './media-builtin-voice-decode.ts';

type Pending={path:string;response:string;query:Wire.ProviderBuiltinVoiceOriginalRequestV1};
type Entry={pending:Pending|null};
const entries=new WeakMap<SessionOwner,Map<string,Entry>>();
type Fingerprint=(value:unknown)=>Promise<string>;
const kinds:Record<string,[string,string,string]>={submit:['submit','author-original','Command'],review:['review','review-original','Command'],'reviewer-register':['reviewer','reviewer-original','ReviewerReceipt'],'author-lifecycle':['lifecycle','author-original','Command'],'operator-lifecycle':['lifecycle','review-original','Command'],select:['select','select-original','Binding']};

/** All writes stop at one send boundary. Unknown results retain scalar original
 * references across component remounts; recovering never generates or pays. */
export class ProviderBuiltinVoiceClient{
 #session:SessionOwner;#binding:SessionBinding;#network:NetworkPort;#fingerprint:Fingerprint;#entry:Entry;#release:()=>void;#disposed=false;#controllers=new Set<AbortController>();
 constructor(session:SessionOwner,network:NetworkPort,fingerprint:Fingerprint,scope='management'){
  const url=new URL(network.baseUrl);if(!['http:','https:'].includes(url.protocol)||url.username||url.password)throw Error('Invalid media transport');
  this.#session=session;this.#binding=session.capture();this.#network={...network,baseUrl:url.origin};this.#fingerprint=fingerprint;
  const cache=entries.get(session)??new Map<string,Entry>();entries.set(session,cache);const key=JSON.stringify([this.#binding,scope]);if(!cache.has(key)){if(cache.size>=128)throw Error('Voice operation metadata budget reached');cache.set(key,{pending:null});}this.#entry=cache.get(key)!;
  this.#release=session.trackDisposal(this.#binding,()=>{cache.clear();this.dispose();});
 }
 get originalOnly():boolean{return this.#entry.pending!==null;}
 get original():Wire.ProviderBuiltinVoiceOriginalRequestV1|null{return this.#entry.pending?structuredClone(this.#entry.pending.query):null;}
 assertCurrent(){this.#session.assertCurrent(this.#binding);if(this.#disposed)throw Error('Voice view disposed');}
 async #request<T>(path:string,request:unknown,responseType:string):Promise<T>{
  this.assertCurrent();const controller=new AbortController();this.#controllers.add(controller);const timer=setTimeout(()=>controller.abort(),Math.min(this.#network.timeoutMs??12000,12000));
  try{
   const body=JSON.stringify(request);if(new TextEncoder().encode(body).length>65536)throw Error('Voice request budget exceeded');
   const response=await this.#network.fetch(new URL('/api/dreamecho/v1/provider-voices/'+path,this.#network.baseUrl).href,{method:'POST',headers:{Authorization:this.#session.authorization(this.#binding),Accept:'application/json','Content-Type':'application/json'},body,signal:controller.signal,redirect:'error',credentials:'omit',cache:'no-store',referrerPolicy:'no-referrer'});this.assertCurrent();
   if(!response.ok||response.headers.get('Content-Type')?.split(';')[0]!=='application/json'||!response.headers.get('Cache-Control')?.includes('no-store')){void response.body?.cancel();throw Error('Voice service unavailable; inspect the original write');}
   const declared=response.headers.get('Content-Length');if(declared!==null&&(!/^\d+$/.test(declared)||Number(declared)>262144)){void response.body?.cancel();throw Error('Voice response budget exceeded');}
   if(!response.body)throw Error('Voice response unavailable');const reader=response.body.getReader();const chunks:Uint8Array[]=[];let n=0;
   try{
    for(;;){const v=await reader.read();this.assertCurrent();if(v.done)break;n+=v.value.byteLength;if(n>262144){v.value.fill(0);throw Error('Voice response budget exceeded');}chunks.push(v.value);}
    const bytes=new Uint8Array(n);let offset=0;for(const part of chunks){bytes.set(part,offset);offset+=part.length;part.fill(0);}
    try{this.assertCurrent();return decode<T>(responseType,JSON.parse(new TextDecoder('utf-8',{fatal:true}).decode(bytes)));}finally{bytes.fill(0);}
   }finally{for(const part of chunks)part.fill(0);void reader.cancel().catch(()=>{});try{reader.releaseLock();}catch{/* closed */}}
  }finally{clearTimeout(timer);this.#controllers.delete(controller);}
 }
 async #write<T>(path:string,request:{commandId:string},schema:string):Promise<T>{
  this.assertCurrent();if(this.originalOnly)throw Error('Inspect original voice command');const body=structuredClone(request);decode(schema,body);const spec=kinds[path];if(!spec)throw Error('Unknown voice command');
  if(new TextEncoder().encode(JSON.stringify(body)).length>65536)throw Error('Voice request budget exceeded');
  const fingerprint=await this.#fingerprint({kind:'dreamecho.provider_builtin_voice.'+spec[0]+'.v1',request:body});this.assertCurrent();if(this.originalOnly)throw Error('Inspect original voice command');
  this.#entry.pending={path:spec[1],response:spec[2],query:{schemaVersion:'1',commandId:body.commandId,requestFingerprint:fingerprint}};
  const out=await this.#request<T>(path,body,spec[2]);this.assertCurrent();this.#assertOriginal(out);this.#entry.pending=null;return out;
 }
 #assertOriginal(out:unknown){const q=this.#entry.pending?.query,v=out as {commandId?:unknown;requestFingerprint?:unknown};if(!q||v.commandId!==q.commandId||v.requestFingerprint!==q.requestFingerprint)throw Error('Original voice command changed');}
 async recover():Promise<Wire.ProviderBuiltinVoiceCommandV1|Wire.ProviderBuiltinVoiceBindingV1|Wire.ProviderBuiltinVoiceReviewerReceiptV1>{
  const original=this.#entry.pending;if(!original)throw Error('No original voice command');const out=await this.#request<Wire.ProviderBuiltinVoiceCommandV1|Wire.ProviderBuiltinVoiceBindingV1|Wire.ProviderBuiltinVoiceReviewerReceiptV1>(original.path,original.query,original.response);this.assertCurrent();this.#assertOriginal(out);this.#entry.pending=null;return out;
 }
 reviewers(){return this.#request<Wire.ProviderBuiltinVoiceReviewerListV1>('reviewers',{schemaVersion:'1'},'ReviewerList');}
 submissions(review=false){return this.#request<Wire.ProviderBuiltinVoiceSubmissionListV1>(review?'review-queue':'submissions',{schemaVersion:'1'},'SubmissionList');}
 readReview(owner:string,id:string){return this.#request<Wire.ProviderBuiltinVoiceReviewRecordV1>('review-read',{schemaVersion:'1',licenseOwnerPrincipalId:owner,submissionId:id},'ReviewRecord');}
 backends(){return this.#request<Wire.ProviderBuiltinVoiceReviewBackendListV1>('review-backends',{schemaVersion:'1'},'ReviewBackendList');}
 register(request:Wire.ProviderBuiltinVoiceReviewerRegistrationRequestV1){return this.#write<Wire.ProviderBuiltinVoiceReviewerReceiptV1>('reviewer-register',request,'ReviewerRegistrationRequest');}
 submit(request:Wire.ProviderBuiltinVoiceSubmissionRequestV1){return this.#write<Wire.ProviderBuiltinVoiceCommandV1>('submit',request,'SubmissionRequest');}
 review(request:Wire.ProviderBuiltinVoiceReviewRequestV1){return this.#write<Wire.ProviderBuiltinVoiceCommandV1>('review',request,'ReviewRequest');}
 lifecycle(role:'AUTHOR'|'OPERATOR',request:Wire.ProviderBuiltinVoiceLifecycleRequestV1){return this.#write<Wire.ProviderBuiltinVoiceCommandV1>(role==='AUTHOR'?'author-lifecycle':'operator-lifecycle',request,'LifecycleRequest');}
 physicalStatus(role:'AUTHOR'|'OPERATOR',owner:string,id:string){return this.#request<Wire.ProviderBuiltinVoicePhysicalStatusV1>(role==='AUTHOR'?'author-physical-status':'operator-physical-status',{schemaVersion:'1',licenseOwnerPrincipalId:owner,submissionId:id},'PhysicalStatus');}
 catalog(source:Wire.PlayerMediaSourceSelectorV1){return this.#request<Wire.ProviderBuiltinVoiceCatalogListV1>('catalog',{schemaVersion:'1',source},'CatalogList');}
 select(request:Wire.ProviderBuiltinVoiceSelectRequestV1){return this.#write<Wire.ProviderBuiltinVoiceBindingV1>('select',request,'SelectRequest');}
 dispose(){if(this.#disposed)return;this.#disposed=true;for(const c of this.#controllers)c.abort();this.#controllers.clear();this.#release?.();}
}

// Match Go time.Time RFC3339Nano before computing a business fingerprint.
export function builtinVoiceUTC(input:string):string{const v=new Date(input).toISOString();return v.replace(/\.000Z$/,'Z').replace(/(\.\d*?[1-9])0+Z$/,'$1Z');}
