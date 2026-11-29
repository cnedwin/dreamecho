import type {ImageVideoPlayerSourceV2} from '../../dreamecho-sdk-typescript/generated/types.ts';

type StoragePort={getItem(key:string):string|null;setItem(key:string,value:string):void;removeItem(key:string):void};
type Scope=Readonly<{apiBaseUrl:string;role:'PLAYER';principalId:string;ownerScopeHash:string}>;
export type ImageVideoOriginalDescriptor=Readonly<{key:string;fingerprint:string;source:ImageVideoPlayerSourceV2;operationId?:string}>;
const object=(x:unknown):x is Record<string,unknown>=>!!x&&typeof x==='object'&&!Array.isArray(x);
const keys=(x:Record<string,unknown>,k:string[])=>Object.keys(x).length===k.length&&k.every(v=>Object.hasOwn(x,v));
const hash=(x:unknown):x is string=>typeof x==='string'&&/^sha256:[a-f0-9]{64}$/.test(x);
const id=(x:unknown,k:string)=>typeof x==='string'&&new RegExp(`^de_${k}_[0-9a-hjkmnp-tv-z]{26}$`).test(x);
export function validateOriginalDescriptor(x:unknown): asserts x is ImageVideoOriginalDescriptor{
 if(!object(x)||!(keys(x,['key','fingerprint','source'])||keys(x,['key','fingerprint','source','operationId'])&&id(x.operationId,'perfop'))||!(typeof x.key==='string'&&/^[A-Za-z0-9_-]{16,128}$/.test(x.key))||!hash(x.fingerprint)||!object(x.source)||!keys(x.source,['kind','world'])||x.source.kind!=='world_committed'||!object(x.source.world))throw Error('Invalid original journal');
 const w=x.source.world;if(!keys(w,['sourceRunId','planId','deliveryHash','dialogueCueId','speakerCharacterId'])||!id(w.sourceRunId,'run')||!id(w.planId,'plan')||!hash(w.deliveryHash)||!id(w.dialogueCueId,'cue')||!id(w.speakerCharacterId,'character'))throw Error('Invalid original journal');
}
export class ImageVideoOriginalJournal{
 readonly scope:Scope;private readonly key:string;private readonly storage:StoragePort;
 constructor(storage:StoragePort,context:Scope){
  if(!context||context.role!=='PLAYER'||typeof context.principalId!=='string'||!context.principalId||context.principalId.length>512||!hash(context.ownerScopeHash)||typeof context.apiBaseUrl!=='string')throw Error('Invalid journal scope');
  const u=new URL(context.apiBaseUrl);if(!['http:','https:'].includes(u.protocol)||u.username||u.password||u.search||u.hash)throw Error('Invalid journal API');
  this.scope=Object.freeze({...context,apiBaseUrl:u.href.replace(/\/$/,'')});this.storage=storage;
  this.key='dreamecho.image-video.original.v1:'+JSON.stringify([this.scope.apiBaseUrl,this.scope.role,this.scope.principalId,this.scope.ownerScopeHash]);
 }
 load():ImageVideoOriginalDescriptor|null{const raw=this.storage.getItem(this.key);if(raw===null)return null;let value:unknown;try{value=JSON.parse(raw);}catch{throw Error('Invalid original journal');}validateOriginalDescriptor(value);return structuredClone(value);}
 saveIfEmpty(value:ImageVideoOriginalDescriptor):void{validateOriginalDescriptor(value);if(this.load()!==null)throw Error('Original journal occupied');this.storage.setItem(this.key,JSON.stringify(value));const saved=this.load();if(!saved||JSON.stringify(saved)!==JSON.stringify(value))throw Error('Original journal write failed');}
 clear(value:ImageVideoOriginalDescriptor):void{validateOriginalDescriptor(value);const current=this.load();if(!current||JSON.stringify(current)!==JSON.stringify(value))throw Error('Original journal changed');this.storage.removeItem(this.key);if(this.load()!==null)throw Error('Original journal removal failed');}
}
