import {SessionManager,type NetworkPort,type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type {CreateTimelineBranchRequest,TimelineBranch} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';

const typed=(value:unknown,kind:string):value is string=>typeof value==='string'&&new RegExp(`^de_${kind}_[0-9a-hjkmnp-tv-z]{26}$`).test(value);
const counter=(value:unknown):value is number=>Number.isSafeInteger(value)&&Number(value)>=0;
export type BranchForkScope=Readonly<{instanceId:string;branchId:string;worldRevision:number}>;
export type BranchForkOriginal=Readonly<{instanceId:string;idempotencyKey:string;request:CreateTimelineBranchRequest}>;
export type BranchForkState=Readonly<{phase:'idle'|'creating'|'unknown'|'created'|'rejected'|'disposed';scope:BranchForkScope|null;original:BranchForkOriginal|null;result:TimelineBranch|null;reason:'ready'|'creating'|'unknown'|'created'|'history_unavailable'|'conflict'|'unavailable'|'disposed'}>;

export function decodeTimelineBranch(value:unknown,original:BranchForkOriginal):TimelineBranch{
 if(!value||typeof value!=='object'||Array.isArray(value))throw Error('Invalid branch result');const v=value as Record<string,unknown>;
 if(Object.keys(v).some(k=>!['branchId','instanceId','parentBranchId','forkEventSequence','worldRevision','createdAt'].includes(k))||!typed(v.branchId,'branch')||v.branchId===original.request.fromBranchId||v.instanceId!==original.instanceId||v.parentBranchId!==original.request.fromBranchId||v.forkEventSequence!==original.request.forkAtEventSequence||v.worldRevision!==original.request.forkAtEventSequence||!counter(v.worldRevision)||typeof v.createdAt!=='string'||!/^\d{4}-\d{2}-\d{2}T.*Z$/.test(v.createdAt)||!Number.isFinite(Date.parse(v.createdAt)))throw Error('Branch receipt does not match the original command');
 return Object.freeze(structuredClone(value)) as TimelineBranch;
}
function originalCommand(instanceId:string,request:CreateTimelineBranchRequest,key:string):BranchForkOriginal{
 if(!typed(instanceId,'instance')||!typed(request.fromBranchId,'branch')||!counter(request.forkAtEventSequence)||!counter(request.expectedWorldRevision)||request.forkAtEventSequence>request.expectedWorldRevision||!/^[A-Za-z0-9_-]{16,128}$/.test(key)||Object.keys(request).some(k=>!['fromBranchId','forkAtEventSequence','expectedWorldRevision'].includes(k)))throw Error('Invalid original branch command');
 return Object.freeze({instanceId,idempotencyKey:key,request:Object.freeze(JSON.parse(canonicalJson(request)) as CreateTimelineBranchRequest)});
}

/** A lost response retains the exact original key, body and source branch. A
 * retry only repeats that deterministic command; it never regenerates a story. */
export class BranchForkController{
 #session:SessionManager;#network:NetworkPort;#binding:SessionBinding;#listeners=new Set<()=>void>();#version=0;#abort:AbortController|null=null;
 #state:BranchForkState={phase:'idle',scope:null,original:null,result:null,reason:'ready'};
 constructor(session:SessionManager,network:NetworkPort){this.#session=session;this.#network=network;this.#binding=session.capture();session.trackDisposal(this.#binding,()=>this.dispose());}
 get state():BranchForkState{return this.#state;}
 subscribe=(fn:()=>void)=>{this.#listeners.add(fn);return()=>{this.#listeners.delete(fn);};};
 #set(patch:Partial<BranchForkState>):void{this.#state=Object.freeze({...this.#state,...patch});for(const fn of this.#listeners)fn();}
 #current(version:number):boolean{try{this.#session.assertCurrent(this.#binding);return version===this.#version&&this.#state.phase!=='disposed';}catch{return false;}}
 observe(scope:BranchForkScope|null):void{
  if(this.#state.phase==='disposed'||this.#state.phase==='creating'||this.#state.phase==='unknown')return;
  if(scope&&(!typed(scope.instanceId,'instance')||!typed(scope.branchId,'branch')||!counter(scope.worldRevision)))throw Error('Invalid branch scope');
  const same=canonicalJson(scope)===canonicalJson(this.#state.scope);if(same)return;
  this.#version++;this.#set({scope:scope?Object.freeze({...scope}):null,phase:'idle',original:null,result:null,reason:'ready'});
 }
 async create(cutoff:number):Promise<void>{
  if(this.#state.phase==='disposed'||this.#state.phase==='creating')return;if(this.#state.original){await this.retry();return;}
  const scope=this.#state.scope;if(!scope||!counter(cutoff)||cutoff>scope.worldRevision)return;
  const original=originalCommand(scope.instanceId,{fromBranchId:scope.branchId,forkAtEventSequence:cutoff,expectedWorldRevision:scope.worldRevision},newId('idempotency'));
  this.#set({original,result:null});await this.#send(original);
 }
 async retry():Promise<void>{const original=this.#state.original;if(!original||this.#state.phase==='creating'||this.#state.phase==='created'||this.#state.phase==='disposed')return;await this.#send(original);}
 restore(original:BranchForkOriginal):void{if(this.#state.phase!=='idle'||this.#state.original)return;const saved=originalCommand(original.instanceId,original.request,original.idempotencyKey);this.#set({original:saved,phase:'unknown',scope:{instanceId:saved.instanceId,branchId:saved.request.fromBranchId,worldRevision:saved.request.expectedWorldRevision},reason:'unknown'});}
 async #send(original:BranchForkOriginal):Promise<void>{
  const version=++this.#version,abort=new AbortController();this.#abort=abort;this.#set({phase:'creating',reason:'creating'});
  const timeout=setTimeout(()=>abort.abort(),Math.min(60000,Math.max(1000,this.#network.timeoutMs??10000)));let sent=false;
  try{
   this.#session.assertCurrent(this.#binding);if(!this.#current(version))return;
   const headers={Authorization:this.#session.authorization(this.#binding),Accept:'application/json','Content-Type':'application/json','Idempotency-Key':original.idempotencyKey};
   sent=true;const response=await this.#network.fetch(`${this.#network.baseUrl.replace(/\/$/,'')}/api/dreamecho/v1/world-instances/${encodeURIComponent(original.instanceId)}/timeline-branches`,{method:'POST',headers,body:canonicalJson(original.request),signal:abort.signal,credentials:'omit',redirect:'error'});
   if(!this.#current(version)){void response.body?.cancel().catch(()=>{});return;}
   const raw=await boundedBranchJson(response);if(!this.#current(version))return;
   if(response.status!==201){
    const code=raw&&typeof raw==='object'?(raw as Record<string,unknown>).errorCode:undefined;
    if(response.status===409&&code==='DREAMECHO_WORLD_FORK_HISTORY_UNAVAILABLE'){this.#set({phase:'rejected',reason:'history_unavailable'});return;}
    if([400,401,403,404,409,412,422,428].includes(response.status)){this.#set({phase:'rejected',reason:response.status===409?'conflict':'unavailable'});return;}
    this.#set({phase:'unknown',reason:'unknown'});return;
   }
   const result=decodeTimelineBranch(raw,original);if(this.#current(version))this.#set({phase:'created',result,reason:'created'});
  }catch{if(this.#current(version))this.#set({phase:sent?'unknown':'rejected',reason:sent?'unknown':'unavailable'});}
  finally{clearTimeout(timeout);if(this.#abort===abort)this.#abort=null;}
 }
 resetRejected():void{if(this.#state.phase!=='rejected')return;this.#version++;this.#set({phase:'idle',original:null,result:null,reason:'ready'});}
 dispose():void{if(this.#state.phase==='disposed')return;this.#version++;this.#abort?.abort();this.#abort=null;this.#set({phase:'disposed',scope:null,original:null,result:null,reason:'disposed'});}
}
async function boundedBranchJson(response:Response):Promise<unknown>{
 if(!response.headers.get('Cache-Control')?.toLowerCase().split(',').some(value=>value.trim()==='no-store'))throw Error('Branch response must be private and nonpersistent');
 const media=response.headers.get('Content-Type')?.split(';')[0]?.trim().toLowerCase();if(media!=='application/json'&&media!=='application/problem+json')throw Error('Invalid branch response media');
 const reader=response.body?.getReader();if(!reader)throw Error('Missing branch response');const chunks:Uint8Array[]=[];let length=0;
 try{for(;;){const part=await reader.read();if(part.done)break;length+=part.value.byteLength;if(length>65536)throw Error('Branch response exceeds the bound');chunks.push(part.value);}const bytes=new Uint8Array(length);let at=0;for(const chunk of chunks){bytes.set(chunk,at);at+=chunk.byteLength;}return JSON.parse(new TextDecoder('utf-8',{fatal:true}).decode(bytes));}finally{await reader.cancel().catch(()=>{});reader.releaseLock();}
}
