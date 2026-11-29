import { SessionManager, type NetworkPort, type SessionCredentials, type SessionBinding } from '../../../packages/dreamecho-client-core/src/index.ts';
import { FetchDreamEchoApi, sessionNetwork } from '../../../packages/dreamecho-ui/src/api.ts';
import { DraftSnapshots, type DraftSnapshotState } from './draft-snapshots.ts';
import { newSnapshotDefinition, validateDraft } from './authoring.ts';
import {validateDraftDefinition} from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import { CharacterLibrary } from './character-library.ts';
import { emptyWorldDefinition } from './world-authoring.ts';
import { ContentCatalogController } from './content-catalog-controller.ts';
import {PrivatePlaytestController} from './private-playtest-controller.ts';
import {PerformancePolicyController} from './performance-policy-controller.ts';
import {PerformanceGenerationController,characterGenerationPort,worldGenerationPort} from './performance-generation-controller.ts';
import type { ContentRevisionSnapshot, ContentDefinition } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';

type StudioCredentials=SessionCredentials&Readonly<{kind?:'authoring'|'operations'}>;
type StudioSessionState=Readonly<{generation:number;connected:boolean;workspaceKind:'authoring'|'operations';message:string;localCueSeed:'public_preview'|'empty'}>;
export type WorldImportBoundary=Readonly<{generation:number;selection:number;edit:number;erasure:number}>;
/** A new generation remounts the editor, discarding every draft, input and account view. */
export class StudioSession {
  readonly session=new SessionManager();
  readonly api:FetchDreamEchoApi;
  #drafts:DraftSnapshots;
  #library:CharacterLibrary;
  #directory:ContentCatalogController;
  #playtest:PrivatePlaytestController;
  #policy:PerformancePolicyController;
  #descriptionGeneration!:PerformanceGenerationController;
  #tagsGeneration!:PerformanceGenerationController;
  #synopsisGeneration!:PerformanceGenerationController;
  #releaseLibrary:(()=>void)|undefined;
  #playtestEnabled:()=>boolean;
  #releaseDrafts:(()=>void)|undefined;
  #directoryErasures=new Set<string>();
  #listeners=new Set<()=>void>();
  #worldImportBoundaries=new WeakMap<WorldImportBoundary,Readonly<{drafts:DraftSnapshots;state:DraftSnapshotState;binding:SessionBinding|null;playtestState:PrivatePlaytestController['state']}>>();
  #state:StudioSessionState={generation:0,connected:false,workspaceKind:'authoring',localCueSeed:'public_preview',message:'Original public fixture loaded. Edits stay in this tab until an authorized save.'};
  constructor(network:NetworkPort,options:Readonly<{privatePlaytestEnabled?:()=>boolean}>={}){this.#playtestEnabled=options.privatePlaytestEnabled??(()=>false);this.api=new FetchDreamEchoApi(this.session,sessionNetwork(this.session,network,binding=>{this.session.assertCurrent(binding);this.#replace(null,'Session expired. Draft bodies, input and account data were cleared. Original operations remain in Core; reconnect to inspect them.');}));this.#drafts=new DraftSnapshots(this.session,this.api,newSnapshotDefinition());this.#library=new CharacterLibrary(this.session,this.api);this.#directory=this.#newDirectory();this.#playtest=this.#newPlaytest();this.#policy=new PerformancePolicyController(this.session,this.api);this.#newGenerationControllers();this.#watchDrafts();}
  get drafts():DraftSnapshots{return this.#drafts;}
  get library():CharacterLibrary{return this.#library;}
  get directory():ContentCatalogController{return this.#directory;}
  get playtest():PrivatePlaytestController{return this.#playtest;}
  get policy():PerformancePolicyController{return this.#policy;}
  get characterDescriptionGeneration():PerformanceGenerationController{return this.#descriptionGeneration;}
  get characterTagsGeneration():PerformanceGenerationController{return this.#tagsGeneration;}
  get synopsisGeneration():PerformanceGenerationController{return this.#synopsisGeneration;}
  #newGenerationControllers():void{
    this.#descriptionGeneration=new PerformanceGenerationController(this.session,this.api,characterGenerationPort(()=>this.#library,'publicDescription'));
    this.#tagsGeneration=new PerformanceGenerationController(this.session,this.api,characterGenerationPort(()=>this.#library,'tags'));
    this.#synopsisGeneration=new PerformanceGenerationController(this.session,this.api,worldGenerationPort(()=>this.#drafts));
    this.#releaseLibrary?.();this.#releaseLibrary=this.#library.subscribe(()=>{this.#descriptionGeneration.observeTarget();this.#tagsGeneration.observeTarget();});
  }
  #grantBusy():boolean{return this.#playtest.state.reading||['writing','unknown'].includes(this.#playtest.state.phase);}
  #canOpenWorld():boolean{const s=this.#drafts.state;return this.#state.connected&&!this.#grantBusy()&&!s.reading&&!s.revision.reading&&!['saving','unknown','disposed'].includes(s.phase)&&!['saving','unknown','disposed'].includes(s.revision.phase);}
  #newDirectory():ContentCatalogController{return new ContentCatalogController(this.session,this.api,{canOpen:()=>this.#canOpenWorld()});}
  #newPlaytest():PrivatePlaytestController{return new PrivatePlaytestController(this.session,this.api,{enabled:this.#playtestEnabled,canWrite:()=>{const s=this.#drafts.state;return this.#state.connected&&!s.reading&&!s.revision.reading&&!['saving','unknown','disposed'].includes(s.phase)&&!['saving','unknown','disposed'].includes(s.revision.phase);}});}
  #watchDrafts():void{
    const drafts=this.#drafts,playtest=this.#playtest,synopsis=this.#synopsisGeneration,directory=this.#directory,erasures=this.#directoryErasures;
    const captureCurrent=()=>{
      const generation=this.#state.generation;let binding:SessionBinding|null=null;try{binding=this.session.capture();}catch{/* Local public editor. */}
      return()=>{if(this.#drafts!==drafts||this.#playtest!==playtest||this.#synopsisGeneration!==synopsis||this.#directory!==directory||this.#state.generation!==generation)return false;
        if(binding){try{this.session.assertCurrent(binding);return true;}catch{return false;}}
        try{this.session.capture();return false;}catch{return true;}};
    };
    const initialCurrent=captureCurrent();
    this.#releaseDrafts?.();
    if(!initialCurrent())return;
    playtest.select(drafts.state.revision.baseline);
    if(!initialCurrent())return;
    this.#releaseDrafts=drafts.subscribe(()=>{
      if(this.#drafts!==drafts)return;
      const s=drafts.state,currentFrame=captureCurrent(),current=()=>currentFrame()&&drafts.state===s;
      if(!current())return;
      synopsis.observeTarget();
      if(!current())return;
      playtest.select(s.definition&&!['erased','suppressed','disposed'].includes(s.revision.phase)?s.revision.baseline:null);
      if(!current())return;
      for(const snapshot of [s.snapshot,s.loaded,s.revision.snapshot,s.revision.loaded,s.revision.head?.snapshot]){
        if(!current())return;
        if(snapshot?.availability!=='erased')continue;
        const key=`${snapshot.metadata.packageId}:${snapshot.metadata.revision}:${snapshot.metadata.contentHash}:${snapshot.erasureScope}`;
        if(erasures.has(key))continue;
        erasures.add(key);void directory.retire(snapshot as ContentRevisionSnapshot);
        if(!current())return;
      }
    });
  }
  async openWorld(packageId:string):Promise<void>{
    if(!this.#canOpenWorld())return;
    const drafts=this.#drafts,directory=this.#directory,generation=this.#state.generation,binding=this.session.capture();
    const result=await drafts.loadDraftHead(packageId);
    try{this.session.assertCurrent(binding);}catch{return;}
    if(this.#drafts!==drafts||this.#state.generation!==generation)return;
    if(result.kind==='unavailable')throw result.error;
    if(result.kind==='loaded'&&result.snapshot.availability==='erased')await directory.retire(result.snapshot);
  }
  async saveWorld():Promise<void>{
    if(!this.#state.connected||this.#grantBusy())return;const drafts=this.#drafts,generation=this.#state.generation;
    if(drafts.state.revision.baseline){if(drafts.state.revision.dirty)await drafts.saveRevision();return;}
    if(drafts.promoteKnownCreationBaseline()){if(drafts.state.revision.dirty)await drafts.saveRevision();return;}
    await drafts.save();
    if(this.#drafts===drafts&&this.#state.generation===generation)drafts.promoteKnownCreationBaseline();
  }
  newWorld(options:Readonly<{discardUnsaved?:boolean;locale?:'en-US'|'zh-CN'}>={}):boolean{const s=this.#drafts.state;if(this.#grantBusy()||s.reading||s.revision.reading||['saving','unknown'].includes(s.phase)||['saving','unknown'].includes(s.revision.phase)||((s.revision.baseline?s.revision.dirty:s.dirty)&&options.discardUnsaved!==true))return false;this.#releaseDrafts?.();this.#drafts.dispose();this.#drafts=new DraftSnapshots(this.session,this.api,emptyWorldDefinition(options.locale),{locale:options.locale??'zh-CN'});this.#watchDrafts();this.#state=Object.freeze({...this.#state,generation:this.#state.generation+1,localCueSeed:'empty',message:'New private world. Add a cast and configure a scene before saving.'});for(const listener of this.#listeners)listener();return true;}
  #canImportWorld():boolean{const s=this.#drafts.state;return this.#state.workspaceKind==='authoring'&&s.definition!==null&&!this.#grantBusy()&&!s.reading&&!s.revision.reading&&s.invalidFieldDraftCount===0&&!['saving','unknown','disposed','saved_erased','suppressed'].includes(s.phase)&&!['saving','unknown','disposed','erased','suppressed'].includes(s.revision.phase);}
  captureWorldImportBoundary():WorldImportBoundary|null{
    if(!this.#canImportWorld())return null;
    const s=this.#drafts.state;let binding:SessionBinding|null=null;try{binding=this.session.capture();}catch{/* Public local drafts have no account binding. */}
    const boundary=Object.freeze({generation:this.#state.generation,selection:this.#drafts.selectionVersion,edit:s.editGeneration,erasure:s.erasureGeneration});
    this.#worldImportBoundaries.set(boundary,{drafts:this.#drafts,state:s,binding,playtestState:this.#playtest.state});return boundary;
  }
  worldImportBoundaryCurrent(boundary:WorldImportBoundary):boolean{
    const frame=this.#worldImportBoundaries.get(boundary),s=this.#drafts.state;
    if(!frame||!this.#canImportWorld()||frame.drafts!==this.#drafts||frame.state!==s||frame.playtestState!==this.#playtest.state||boundary.generation!==this.#state.generation||boundary.selection!==this.#drafts.selectionVersion||boundary.edit!==s.editGeneration||boundary.erasure!==s.erasureGeneration)return false;
    if(frame.binding){try{this.session.assertCurrent(frame.binding);}catch{return false;}}
    else{try{this.session.capture();return false;}catch{/* Still a local public session. */}}
    return true;
  }
  /** Explicit local import starts a different package; it never inherits a saved world baseline. */
  importWorldDefinition(candidate:unknown,boundary:WorldImportBoundary,options:Readonly<{discardUnsaved?:boolean;locale?:'en-US'|'zh-CN';worldSourceArchive?:import('../../../packages/dreamecho-sdk-typescript/generated/types.ts').WorldSourceArchiveInputV1}>={}):boolean{
    if(!this.worldImportBoundaryCurrent(boundary))return false;
    const old=this.#drafts,s=old.state;
    if((s.revision.baseline?s.revision.dirty:s.dirty)&&options.discardUnsaved!==true)return false;
    let definition:ContentDefinition;try{definition=validateDraftDefinition(structuredClone(candidate));if(validateDraft(definition).length)return false;}catch{return false;}
    if(!this.worldImportBoundaryCurrent(boundary))return false;
    const next=new DraftSnapshots(this.session,this.api,definition,{locale:options.locale??(old.sourceLocale==='zh-CN'?'zh-CN':'en-US')});
    if(options.worldSourceArchive){try{next.attachWorldSource(options.worldSourceArchive);}catch{next.dispose();return false;}}
    const previousControllers=[this.#descriptionGeneration,this.#tagsGeneration,this.#synopsisGeneration];
    this.#releaseDrafts?.();this.#drafts=next;
    const nextState=Object.freeze({...this.#state,generation:this.#state.generation+1,localCueSeed:'empty' as const,message:'Local content definition. Cue edits are not included in saved snapshots.'});this.#state=nextState;
    this.#newGenerationControllers();
    try{old.dispose();}catch{/* A listener cannot retain the disposed draft body. */}
    for(const controller of previousControllers){try{controller.dispose();}catch{/* Dispose every old field controller. */}}
    if(this.#drafts!==next||this.#state!==nextState){next.dispose();return false;}
    this.#watchDrafts();
    if(this.#drafts!==next||this.#state!==nextState){next.dispose();return false;}
    for(const listener of this.#listeners)listener();
    return this.#drafts===next&&this.#state===nextState;
  }
  get state():StudioSessionState{return this.#state;}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  connect(credentials:StudioCredentials):void{this.#replace(credentials,'Session connected. Account-scoped data and prior draft bodies were cleared.');}
  disconnect():void{this.#replace(null,'Session disconnected. Account-scoped data and prior draft bodies were cleared.');}
  #replace(credentials:StudioCredentials|null,message:string):void{this.#releaseDrafts?.();this.#releaseLibrary?.();this.session.switchSession(credentials);this.#descriptionGeneration.dispose();this.#tagsGeneration.dispose();this.#synopsisGeneration.dispose();this.#drafts.dispose();this.#library.dispose();this.#directory.dispose();this.#playtest.dispose();this.#policy.dispose();this.#directoryErasures.clear();this.#library=new CharacterLibrary(this.session,this.api);this.#drafts=new DraftSnapshots(this.session,this.api,newSnapshotDefinition());this.#directory=this.#newDirectory();this.#playtest=this.#newPlaytest();this.#policy=new PerformancePolicyController(this.session,this.api);this.#newGenerationControllers();this.#watchDrafts();this.#state=Object.freeze({generation:this.#state.generation+1,connected:credentials!==null,workspaceKind:credentials?(credentials.kind??'authoring'):this.#state.workspaceKind,localCueSeed:'public_preview',message});for(const listener of this.#listeners)listener();}
}
