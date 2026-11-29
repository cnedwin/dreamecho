import {newSnapshotDefinition} from './authoring.ts';
import {previewDreamEchoWorldImport,type DreamEchoWorldImportPreview} from './world-import-preview.ts';
import {DreamEchoImportJsonError} from './character-import-json.ts';
import type {StudioSession,WorldImportBoundary} from './session.ts';

export type WorldImportState=Readonly<{phase:'idle'|'reading'|'previewing'|'ready'|'blocked'|'stale'|'disposed';sourceText:string;fileName:string;preview:DreamEchoWorldImportPreview|null;code:string|null;pointer:string;confirmDiscard:boolean}>;
type LocalFile=Readonly<{name:string;size:number;arrayBuffer:()=>Promise<ArrayBuffer>}>;
type Previewer=(source:string|Uint8Array)=>Promise<DreamEchoWorldImportPreview>;
const maximumBytes=524288;
function freeze<T>(value:T):T{if(value&&typeof value==='object'){for(const child of Object.values(value))freeze(child);Object.freeze(value);}return value;}
export const emptyWorldImportState:WorldImportState=Object.freeze({phase:'idle',sourceText:'',fileName:'',preview:null,code:null,pointer:'',confirmDiscard:false});

/** One local preview is bound to the exact owner/editor state; it has no network or save action. */
export class WorldImportSession{
  #studio:StudioSession;#preview:Previewer;#state:WorldImportState=emptyWorldImportState;
  #listeners=new Set<()=>void>();#releases:Array<()=>void>=[];#sequence=0;#boundary:WorldImportBoundary|null=null;#erasure:number;
  constructor(studio:StudioSession,options:Readonly<{preview?:Previewer}>={}){
    this.#studio=studio;this.#preview=options.preview??previewDreamEchoWorldImport;this.#erasure=studio.drafts.state.erasureGeneration;
    this.#releases.push(studio.subscribe(()=>this.dispose()));
    const observe=()=>{if(this.#state.phase==='disposed')return;const s=studio.drafts.state;if(s.erasureGeneration!==this.#erasure||s.definition===null||s.phase==='disposed'){this.#invalidate(true);return;}if(this.#boundary&&!studio.worldImportBoundaryCurrent(this.#boundary))this.#invalidate(false);else this.#set({});};
    this.#releases.push(studio.drafts.subscribe(observe),studio.playtest.subscribe(observe));
    try{this.#releases.push(studio.session.trackDisposal(studio.session.capture(),()=>this.dispose()));}catch{/* A public local preview has no authenticated account. */}
  }
  get state():WorldImportState{return this.#state;}
  get canPreview():boolean{return this.#state.phase!=='disposed'&&this.#studio.captureWorldImportBoundary()!==null&&!['reading','previewing'].includes(this.#state.phase);}
  get canAdopt():boolean{return this.#state.phase==='ready'&&this.#state.preview?.canAdopt===true&&this.#boundary!==null&&this.#studio.worldImportBoundaryCurrent(this.#boundary);}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  #set(patch:Partial<WorldImportState>):void{if(this.#state.phase==='disposed')return;this.#state=Object.freeze({...this.#state,...patch});for(const listener of [...this.#listeners])listener();}
  #invalidate(clearSource:boolean):void{this.#sequence++;this.#boundary=null;this.#set({phase:'stale',preview:null,confirmDiscard:false,code:'EDITOR_CHANGED',pointer:'',...(clearSource?{sourceText:'',fileName:''}:{})});}
  #live(sequence:number,boundary:WorldImportBoundary):boolean{return this.#state.phase!=='disposed'&&sequence===this.#sequence&&this.#boundary===boundary&&this.#studio.worldImportBoundaryCurrent(boundary);}
  #failure(code:string,pointer=''):void{this.#boundary=null;this.#set({phase:'blocked',preview:null,confirmDiscard:false,code,pointer});}
  setSourceText(sourceText:string):void{
    if(this.#state.phase==='disposed')return;this.#sequence++;this.#boundary=null;
    if(new TextEncoder().encode(sourceText).byteLength>maximumBytes){this.#set({sourceText:'',fileName:''});this.#failure('SOURCE_PREVIEW_BUDGET_EXCEEDED');return;}
    this.#set({phase:'idle',sourceText,fileName:'',preview:null,code:null,pointer:'',confirmDiscard:false});
  }
  loadSample():void{this.setSourceText(JSON.stringify(newSnapshotDefinition(),null,2));}
  async previewText():Promise<boolean>{
    if(this.#state.phase==='disposed')return false;const boundary=this.#studio.captureWorldImportBoundary();if(!boundary){this.#failure('EDITOR_BLOCKED');return false;}
    const source=this.#state.sourceText,sequence=++this.#sequence;this.#boundary=boundary;
    return this.#run(source,boundary,sequence);
  }
  async readFile(file:LocalFile):Promise<boolean>{
    if(this.#state.phase==='disposed')return false;const boundary=this.#studio.captureWorldImportBoundary();if(!boundary){this.#failure('EDITOR_BLOCKED');return false;}
    const sequence=++this.#sequence;this.#boundary=boundary;
    if(!Number.isSafeInteger(file.size)||file.size<0||file.size>maximumBytes){this.#failure('SOURCE_PREVIEW_BUDGET_EXCEEDED');return false;}
    this.#set({phase:'reading',sourceText:'',fileName:file.name.length<=256?file.name:'',preview:null,code:null,pointer:'',confirmDiscard:false});
    if(!this.#live(sequence,boundary))return false;
    let bytes:Uint8Array|undefined;
    try{
      const buffer=await file.arrayBuffer();if(buffer instanceof ArrayBuffer)bytes=new Uint8Array(buffer);if(!this.#live(sequence,boundary))return false;
      if(!bytes||bytes.byteLength>maximumBytes){this.#failure('SOURCE_PREVIEW_BUDGET_EXCEEDED');return false;}
      return await this.#run(bytes,boundary,sequence);
    }catch{if(this.#live(sequence,boundary))this.#failure('FILE_READ_FAILED');return false;}
    finally{bytes?.fill(0);}
  }
  async #run(source:string|Uint8Array,boundary:WorldImportBoundary,sequence:number):Promise<boolean>{
    this.#set({phase:'previewing',preview:null,code:null,pointer:'',confirmDiscard:false});if(!this.#live(sequence,boundary))return false;
    try{
      const preview=await this.#preview(source);if(!this.#live(sequence,boundary))return false;
      this.#set({phase:'ready',sourceText:preview.sourceText,preview:freeze(structuredClone(preview)),code:preview.canAdopt?null:'PREVIEW_BLOCKED'});return this.#live(sequence,boundary);
    }catch(error){if(this.#live(sequence,boundary))this.#failure(error instanceof DreamEchoImportJsonError?error.code:'TARGET_VALIDATION_FAILED',error instanceof DreamEchoImportJsonError?error.pointer:'');return false;}
  }
  cancelConfirmation():void{if(this.#state.phase!=='disposed')this.#set({confirmDiscard:false});}
  adopt(options:Readonly<{discardUnsaved?:boolean;locale?:'en-US'|'zh-CN'}>={}):boolean{
    if(!this.canAdopt||!this.#boundary||!this.#state.preview?.candidate)return false;
    const boundary=this.#boundary,candidate=this.#state.preview.candidate,s=this.#studio.drafts.state;
    if((s.revision.baseline?s.revision.dirty:s.dirty)&&options.discardUnsaved!==true){this.#set({confirmDiscard:true});return false;}
    if(!this.#studio.worldImportBoundaryCurrent(boundary))return false;
    const result=this.#studio.importWorldDefinition(candidate,boundary,options);
    if(!result&&this.#state.phase!=='disposed')this.#invalidate(false);return result;
  }
  dispose():void{if(this.#state.phase==='disposed')return;this.#sequence++;this.#boundary=null;for(const release of this.#releases.splice(0))release();this.#set({...emptyWorldImportState,phase:'disposed'});this.#listeners.clear();}
}
