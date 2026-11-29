import {SessionManager,type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type {ContentPackageList,ContentPackageListQuery,ContentRevisionMetadata,ContentRevisionSnapshot} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {ApiError,userError} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {decodeContentPackageList} from '../../../packages/dreamecho-ui/src/content-catalog.ts';
import {decodeRevisionSnapshot} from '../../../packages/dreamecho-ui/src/content-revisions.ts';

export interface ContentCatalogApi {listContentPackages(query:ContentPackageListQuery):Promise<ContentPackageList>;}
export type ContentCatalogState=Readonly<{
  phase:'idle'|'loading'|'ready'|'unavailable'|'disposed';
  page:ContentPackageList|null;
  query:ContentPackageListQuery|null;
  opening:boolean;
  message:string;
}>;
function immutable<T>(value:T):T {
  const copy=structuredClone(value);
  const freeze=(item:unknown)=>{if(item&&typeof item==='object'){Object.freeze(item);Object.values(item).forEach(freeze);}};
  freeze(copy);return copy;
}
function versionKey(metadata:ContentRevisionMetadata):string{return `${metadata.packageId}:${metadata.revision}`;}

/** Current private summaries only. A directory page never proves a write's outcome. */
export class ContentCatalogController {
  #session:SessionManager;#api:ContentCatalogApi;#canOpen:()=>boolean;#binding:SessionBinding|null=null;#release:(()=>void)|undefined;
  #listeners=new Set<()=>void>();#readSequence=0;#openSequence=0;
  #versions=new Map<string,ContentRevisionMetadata>();#retired=new Map<string,string>();
  #retiredHashes=new Set<string>();
  #heads=new Map<string,number>();#summaryHashes=new Map<string,string>();#watermark:number|null=null;
  #state:ContentCatalogState=immutable({phase:'idle',page:null,query:null,opening:false,message:'Refresh to read your private saved worlds.'});
  constructor(session:SessionManager,api:ContentCatalogApi,options:Readonly<{canOpen?:()=>boolean}>={}) {
    this.#session=session;this.#api=api;this.#canOpen=options.canOpen??(()=>true);
    try{this.#capture();}catch{/* Reading requires a connected author session. */}
  }
  get state():ContentCatalogState{return this.#state;}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  #set(patch:Partial<ContentCatalogState>):void{this.#state=immutable({...this.#state,...patch});for(const listener of this.#listeners)listener();}
  #capture():SessionBinding {
    if(this.#state.phase==='disposed')throw Error('World directory disposed');
    const binding=this.#session.capture();
    if(!this.#binding){this.#binding=binding;this.#release=this.#session.trackDisposal(binding,()=>this.dispose());}
    this.#session.assertCurrent(this.#binding);return binding;
  }
  #current(binding:SessionBinding):boolean{try{this.#session.assertCurrent(binding);return this.#state.phase!=='disposed';}catch{return false;}}
  canOpen(packageId:string):boolean {
    return this.#state.phase==='ready'&&!this.#state.opening&&this.#canOpen()&&!!this.#state.page?.items.some(item=>item.metadata.packageId===packageId);
  }
  async refresh(limit=16):Promise<void> {
    if(this.#state.phase==='disposed'||this.#state.opening)return;
    if(!Number.isSafeInteger(limit)||limit<1||limit>32){this.#readSequence++;this.#set({phase:'unavailable',page:null,query:null,message:'Choose a directory page size from 1 to 32.'});return;}
    await this.#read({limit,cursor:null});
  }
  async nextPage():Promise<void> {
    if(this.#state.phase!=='ready'||!this.#state.page?.nextCursor||!this.#state.query)return;
    await this.#read({limit:this.#state.query.limit,cursor:this.#state.page.nextCursor},this.#state.page.watermark);
  }
  async #read(query:ContentPackageListQuery,expectedWatermark?:number):Promise<void> {
    if(this.#state.opening)return;
    let binding:SessionBinding;try{binding=this.#capture();}catch{if(this.#state.phase!=='disposed')this.#set({phase:'unavailable',page:null,message:'Connect an author session to read saved worlds.'});return;}
    const sequence=++this.#readSequence,next=immutable(query);this.#set({phase:'loading',page:null,query:next,message:'Reading your private worlds…'});
    try{
      const page=await decodeContentPackageList(await this.#api.listContentPackages(next),next);
      if(!this.#current(binding)||sequence!==this.#readSequence)return;
      if((expectedWatermark!==undefined&&page.watermark!==expectedWatermark)||(this.#watermark!==null&&page.watermark<this.#watermark))throw Error('World directory creation frontier changed');
      const summaryHashes=await Promise.all(page.items.map(item=>jsonFingerprint(item)));
      if(!this.#current(binding)||sequence!==this.#readSequence)return;
      for(const [index,item] of page.items.entries()) {
        const key=versionKey(item.metadata),head=this.#heads.get(item.metadata.packageId),priorHash=this.#summaryHashes.get(key);
        this.#checkVersion(item.metadata);
        if((head!==undefined&&item.metadata.revision<head)||(priorHash!==undefined&&priorHash!==summaryHashes[index]))throw Error('World directory current revision changed or moved backwards');
      }
      for(const [index,item] of page.items.entries()){this.#witness(item.metadata);this.#summaryHashes.set(versionKey(item.metadata),summaryHashes[index]!);}
      this.#watermark=page.watermark;
      const filtered=this.#filter(page);
      this.#set({phase:'ready',page:filtered,message:filtered.items.length?'Choose a world to read its current draft.':'No available worlds on this page.'});
    }catch(error){
      if(!this.#current(binding)||sequence!==this.#readSequence)return;
      this.#failure(error);
    }
  }
  async open(packageId:string,onOpen:(packageId:string)=>void|Promise<void>):Promise<boolean> {
    if(!this.canOpen(packageId))return false;
    let binding:SessionBinding;try{binding=this.#capture();}catch{return false;}
    const sequence=++this.#openSequence;this.#set({opening:true});
    try{await onOpen(packageId);return this.#current(binding)&&sequence===this.#openSequence;}
    catch(error){if(this.#current(binding)&&sequence===this.#openSequence)this.#failure(error);return false;}
    finally{if(this.#current(binding)&&sequence===this.#openSequence)this.#set({opening:false});}
  }
  async retire(snapshot:ContentRevisionSnapshot):Promise<boolean> {
    let binding:SessionBinding;try{binding=this.#capture();}catch{return false;}
    try{
      const decoded=await decodeRevisionSnapshot(JSON.parse(canonicalJson(snapshot)));
      if(!this.#current(binding)||decoded.availability!=='erased')return false;
      this.#witness(decoded.metadata);
      if(decoded.erasureScope==='owner_body_hash')this.#retiredHashes.add(decoded.metadata.contentHash);
      else this.#retired.set(versionKey(decoded.metadata),decoded.metadata.contentHash);
      if(this.#state.page)this.#set({page:this.#filter(this.#state.page)});
      return true;
    }catch{return false;}
  }
  #witness(metadata:ContentRevisionMetadata):void {
    this.#checkVersion(metadata);
    this.#versions.set(versionKey(metadata),immutable(metadata));
    this.#heads.set(metadata.packageId,Math.max(this.#heads.get(metadata.packageId)??0,metadata.revision));
  }
  #checkVersion(metadata:ContentRevisionMetadata):void {
    const key=versionKey(metadata),prior=this.#versions.get(key);
    if(prior&&canonicalJson(prior)!==canonicalJson(metadata))throw Error('The same world revision changed its identity');
  }
  #filter(page:ContentPackageList):ContentPackageList {
    return {...page,items:page.items.filter(item=>!this.#retiredHashes.has(item.metadata.contentHash)&&this.#retired.get(versionKey(item.metadata))!==item.metadata.contentHash)};
  }
  #failure(error:unknown):void {
    if(error instanceof ApiError&&(error.kind==='authentication'||error.status===401)){this.dispose();this.#session.switchSession(null);return;}
    this.#set({phase:'unavailable',page:null,message:userError(error)});
  }
  dispose():void {
    if(this.#state.phase==='disposed')return;
    this.#readSequence++;this.#openSequence++;this.#versions.clear();this.#retired.clear();this.#retiredHashes.clear();this.#heads.clear();this.#summaryHashes.clear();this.#watermark=null;this.#release?.();this.#release=undefined;
    this.#set({phase:'disposed',page:null,query:null,opening:false,message:'Author session changed. Private world titles were cleared.'});
  }
}
