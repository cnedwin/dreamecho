import {SessionManager,type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type {StoryProfilesReadyV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {storyProfilesTarget,type StoryProfilesTarget} from '../../../packages/dreamecho-ui/src/story-profiles.ts';
import type {StoryProfilesRead} from '../../../packages/dreamecho-ui/src/story-profiles-http.ts';

export interface StoryProfilesReader{read(target:StoryProfilesTarget):Promise<StoryProfilesRead>;}
export type StoryProfilesState=Readonly<{phase:'idle'|'reading'|'ready'|'unavailable'|'expired'|'disposed';target:StoryProfilesTarget|null;value:StoryProfilesReadyV1|null;reason:string;expiresAt:number|null}>;
type Options={now?:()=>number;monotonic?:()=>number;scheduleExpiry?:(fn:()=>void,delay:number)=>()=>void};

/** Read-only story cognition; no account preference or conclusion write port. */
export class StoryProfilesController{
 #session:SessionManager;#reader:StoryProfilesReader;#options:Options;#state:StoryProfilesState=Object.freeze({phase:'idle',target:null,value:null,reason:'',expiresAt:null});#listeners=new Set<()=>void>();#version=0;#binding:SessionBinding|null=null;#release:(()=>void)|undefined;#cancel:(()=>void)|undefined;#monotonicExpiry=0;
 constructor(session:SessionManager,reader:StoryProfilesReader,options:Options={}){this.#session=session;this.#reader=reader;this.#options=options;}
 #now(){return(this.#options.now??Date.now)();}#mono(){return(this.#options.monotonic??(()=>performance.now()))();}
 get state():StoryProfilesState{if(this.#state.value&&this.#remaining()<=0)this.#clear('expired');return this.#state;}
 subscribe=(fn:()=>void)=>{this.#listeners.add(fn);return()=>{this.#listeners.delete(fn);};};
 #set(v:Partial<StoryProfilesState>){this.#state=Object.freeze({...this.#state,...v});for(const fn of this.#listeners)fn();}
 #remaining(){return Math.min((this.#state.expiresAt??0)-this.#now(),this.#monotonicExpiry-this.#mono());}
 #clear(phase:StoryProfilesState['phase'],reason=''){this.#cancel?.();this.#cancel=undefined;this.#monotonicExpiry=0;this.#set({phase,value:null,expiresAt:null,reason});}
 bind(target:StoryProfilesTarget|null):void{
  if(this.#state.phase==='disposed')return;const next=target?storyProfilesTarget(target):null;
  if(canonicalJson(next)===canonicalJson(this.#state.target))return;
  this.#version++;this.#release?.();this.#release=undefined;this.#binding=null;this.#set({target:next});this.#clear('idle');
  if(next){this.#binding=this.#session.capture();this.#release=this.#session.trackDisposal(this.#binding,()=>this.dispose());}
 }
 #current(version:number,target:StoryProfilesTarget){try{if(!this.#binding)return false;this.#session.assertCurrent(this.#binding);return this.#version===version&&this.#state.target===target&&this.#state.phase!=='disposed';}catch{return false;}}
 async refresh():Promise<void>{
  const target=this.#state.target;if(!target||!this.#binding||this.#state.phase==='reading'||this.#state.phase==='disposed')return;
  const version=++this.#version;this.#clear('reading');
  try{const read=await this.#reader.read(target);if(!this.#current(version,target))return;if(read.result.kind!=='ready'){this.#clear('unavailable',read.result.reason);return;}if(read.expiresAt<=this.#now()||read.monotonicExpiresAt<=this.#mono()){this.#clear('expired');return;}this.#monotonicExpiry=read.monotonicExpiresAt;this.#set({phase:'ready',value:read.result,reason:'',expiresAt:read.expiresAt});this.#arm();}
  catch{if(this.#current(version,target))this.#clear('unavailable','source_unavailable');}
 }
 #arm(){const value=this.#state.value,schedule=this.#options.scheduleExpiry??((fn,delay)=>{const timer=setTimeout(fn,Math.min(delay,2147483647));timer.unref?.();return()=>clearTimeout(timer);});const expire=()=>{if(this.#state.value!==value)return;const left=this.#remaining();if(left<=0){this.#clear('expired');return;}this.#cancel=schedule(expire,left);};expire();}
 dispose(){if(this.#state.phase==='disposed')return;this.#version++;this.#release?.();this.#release=undefined;this.#binding=null;this.#set({target:null});this.#clear('disposed');}
}
