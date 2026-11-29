import {SessionManager,type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type {ClientCapabilities,InitialOpeningPlan,PrivatePlaytestEntryAvailable} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {InitialOpeningPlayback,type InitialOpeningSnapshot} from '../../../packages/dreamecho-presentation/src/opening.ts';
import type {InitialOpeningRead,InitialOpeningTarget} from '../../../packages/dreamecho-ui/src/opening.ts';
import {frozenPlaytest} from '../../../packages/dreamecho-ui/src/private-playtest.ts';

export interface InitialOpeningReader{read(target:InitialOpeningTarget,capabilities:ClientCapabilities):Promise<InitialOpeningRead>;}
export type InitialOpeningState=Readonly<{phase:'idle'|'loading'|'ready'|'unavailable'|'expired'|'disposed';plan:InitialOpeningPlan|null;playback:InitialOpeningSnapshot|null;entry:PrivatePlaytestEntryAvailable|null;expiresAt:number|null;reading:boolean}>;
type OpeningOptions=Readonly<{now?:()=>number;scheduleExpiry?:(callback:()=>void,delay:number)=>()=>void}>;

/** Lifetime of the opening is independent from a turn/run controller. Only its
 * immutable certificate and numeric cursor survive an authorization refresh. */
export class InitialOpeningController{
  #session:SessionManager;#reader:InitialOpeningReader;#options:OpeningOptions;#state:InitialOpeningState={phase:'idle',plan:null,playback:null,entry:null,expiresAt:null,reading:false};#listeners=new Set<()=>void>();#target:InitialOpeningTarget|null=null;#targetKey='';#caps:ClientCapabilities|null=null;#version=0;#playback:InitialOpeningPlayback|null=null;#positions=new Map<string,number>();#cancel:(()=>void)|undefined;#release:(()=>void)|undefined;#binding:SessionBinding|null=null;
  constructor(session:SessionManager,reader:InitialOpeningReader,options:OpeningOptions={}){this.#session=session;this.#reader=reader;this.#options=options;}
  #now():number{return(this.#options.now??Date.now)();}
  get state():InitialOpeningState{if(this.#state.expiresAt!==null&&this.#now()>=this.#state.expiresAt)this.#hide('expired');return this.#state;}
  subscribe=(fn:()=>void)=>{this.#listeners.add(fn);return()=>{this.#listeners.delete(fn);};};
  #set(patch:Partial<InitialOpeningState>):void{this.#state=Object.freeze({...this.#state,...patch});for(const fn of this.#listeners)fn();}
  #remember():void{if(this.#state.plan&&this.#state.playback)this.#positions.set(this.#state.plan.certificateHash,this.#state.playback.elapsedMs);}
  #hide(phase:InitialOpeningState['phase']):void{this.#remember();this.#cancel?.();this.#cancel=undefined;this.#playback?.dispose();this.#playback=null;this.#set({phase,plan:null,playback:null,entry:null,expiresAt:null,reading:false});}
  bind(target:InitialOpeningTarget|null,capabilities?:ClientCapabilities):void{
    if(this.#state.phase==='disposed')return;
    if(!target||!capabilities){if(this.#target||this.#state.phase!=='idle'){this.#version++;this.#target=null;this.#targetKey='';this.#caps=null;this.#release?.();this.#release=undefined;this.#binding=null;this.#hide('idle');this.#set({reading:false});}return;}
    const key=[target.receipt.operationId,target.branchId,target.entry.lease.issuedAt,target.entry.lease.expiresAt,target.entry.sourceManifest.manifestHash].join(':');if(key===this.#targetKey)return;
    this.#version++;this.#remember();this.#target=frozenPlaytest(target);this.#caps=frozenPlaytest(capabilities);this.#targetKey=key;this.#release?.();this.#binding=this.#session.capture();const binding=this.#binding;this.#release=this.#session.trackDisposal(binding,()=>this.dispose());this.#hide('loading');void this.refresh();
  }
  #current(version:number,target:InitialOpeningTarget):boolean{try{if(!this.#binding)return false;this.#session.assertCurrent(this.#binding);return this.#version===version&&this.#target===target&&this.#state.phase!=='disposed'&&this.#now()<Date.parse(target.entry.lease.expiresAt);}catch{return false;}}
  async refresh(replay=false):Promise<void>{
    const target=this.#target,caps=this.#caps;if(!target||!caps||this.#state.reading||this.#state.phase==='disposed')return;
    const version=++this.#version;this.#set({reading:true});
    try{const read=await this.#reader.read(target,caps);if(!this.#current(version,target))return;if(read.result.kind!=='ready'||read.expiresAt<=this.#now()){this.#hide('unavailable');return;}
      const result=read.result;this.#remember();this.#playback?.dispose();const controller=new InitialOpeningPlayback(result.plan,caps,result.admission,read.expiresAt,()=>this.#now());const position=replay?0:this.#positions.get(result.plan.certificateHash)??0;this.#playback=controller;const snapshot=controller.advance(position);this.#set({phase:'ready',plan:result.plan,playback:snapshot,entry:target.entry,expiresAt:read.expiresAt});this.#arm(read.expiresAt);
    }catch{if(this.#current(version,target))this.#hide('unavailable');}
    finally{if(this.#version===version)this.#set({reading:false});}
  }
  #arm(expiresAt:number):void{this.#cancel?.();const plan=this.#state.plan,schedule=this.#options.scheduleExpiry??((fn,delay)=>{const timer=setTimeout(fn,Math.min(delay,2147483647));timer.unref?.();return()=>clearTimeout(timer);});const expire=()=>{if(this.#state.plan!==plan||this.#state.expiresAt!==expiresAt)return;const remaining=expiresAt-this.#now();if(remaining<=0){this.#hide('expired');return;}this.#cancel=schedule(expire,remaining);};expire();}
  advance():void{if(this.state.phase!=='ready'||!this.#playback)return;try{this.#set({playback:this.#playback.advance(3000)});this.#remember();}catch{this.#hide('expired');}}
  skip():void{if(this.state.phase!=='ready'||!this.#playback)return;try{this.#set({playback:this.#playback.skip()});this.#remember();}catch{this.#hide('expired');}}
  // Replaying requests a new authorized read, then resets only the local cursor.
  replay():Promise<void>{return this.refresh(true);}
  dispose():void{if(this.#state.phase==='disposed')return;this.#version++;this.#target=null;this.#targetKey='';this.#caps=null;this.#binding=null;this.#release?.();this.#release=undefined;this.#hide('disposed');this.#positions.clear();this.#set({reading:false});}
}
