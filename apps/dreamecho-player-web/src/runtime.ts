import { OperationQueue, RunEventReducer, SessionManager, SessionRunStream, type NetworkPort, type QueuedOperation, type RunClientSnapshot } from '../../../packages/dreamecho-client-core/src/index.ts';
import {ApprovedExperimentEntry,type ApprovedExperimentState,type ApprovedExperimentSelection} from './approved-experiment-entry.ts';
import {ApprovedExperimentHttp,freezeApproved,validateApprovedPlanJoin} from '../../../packages/dreamecho-ui/src/approved-experiment.ts';
import type {ApprovedExperimentEntryData} from '../../../packages/dreamecho-ui/src/approved-experiment-v2.ts';
import type {ApprovedExperimentWorldOriginalQueryV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {mediaWebCapabilities} from '../../../packages/dreamecho-ui/src/media-capabilities.ts';
import { PresentationController, type PlaybackSnapshot } from '../../../packages/dreamecho-presentation/src/index.ts';
import { FetchDreamEchoApi, newId, sessionNetwork, userError, type DevelopmentBootstrap } from '../../../packages/dreamecho-ui/src/api.ts';
import { makePreview, webCapabilities } from '../../../packages/dreamecho-ui/src/preview.ts';
import { actionQuoteRequestFingerprint, canonicalJson, jsonFingerprint, turnFingerprint,worldCreationFingerprint } from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {frozenPlaytest,validatePrivatePlanJoin} from '../../../packages/dreamecho-ui/src/private-playtest.ts';
import {PrivatePlaytestEntry,type PrivateEntryState} from './private-playtest-entry.ts';
import type {RetailTurnSubmission,RetailTurnOriginal} from './retail-turn.ts';
import type {PrivatePlaytestEntryAvailable,PrivatePlaytestWorldOriginalReadQuery} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type { TimelineBranch, ActionQuote, ClientCapabilities, CompatibilityAdmission, CreateActionQuoteRequest, CreateTurnRequest, PlayerIntent, PresentationPlan, Run, TurnAcceptedResponse, WorldInstance } from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';

export type PlayerState=Readonly<{sessionGeneration:number;mode:'preview'|'connected'|'disconnected';busy:boolean;message:string;world:WorldInstance|null;timelineBranch:Readonly<Pick<TimelineBranch,'instanceId'|'branchId'|'worldRevision'>>|null;run:Run|null;runSnapshot:RunClientSnapshot|null;operation:QueuedOperation|null;plan:PresentationPlan|null;playback:PlaybackSnapshot|null;quote:ActionQuote|null;privatePlaytest:PrivateEntryState|null;approvedExperiment:ApprovedExperimentState|null;displayApprovedEntry:ApprovedExperimentEntryData|null;displayEntry:PrivatePlaytestEntryAvailable|null;displayExpiresAt:number|null}>;
type PendingQuote={request:CreateTurnRequest;branchId:string;quote:ActionQuote};
type QuoteAttempt={idempotencyKey:string;requestFingerprint:string;actionFingerprint:string;request:CreateActionQuoteRequest;locale:string};
export type FingerprintTurn=(branchId:string,request:CreateTurnRequest)=>Promise<string>;
export type RuntimeLifecycle=Readonly<{now?:()=>number;scheduleExpiry?:(callback:()=>void,delayMs:number)=>()=>void;privatePlaytestEnabled?:()=>boolean;playerRetailTurnsEnabled?:()=>boolean;mediaEnabled?:()=>boolean}>;
type PlaybackLease={controller:PresentationController;expiresAt:number;cancel?:()=>void;isCurrent:()=>boolean};

/** Owns the platform handles; shared client-core owns operation replay and stream ordering. */
export class PlayerRuntime {
  readonly session=new SessionManager();
  readonly api:FetchDreamEchoApi;
  readonly network:NetworkPort;
  #queue:OperationQueue;
  #controller:PresentationController|null=null;
  #mediaEpoch=0;
  #mediaSuppressed=false;
  #stream:SessionRunStream|null=null;
  #streamAdmitted=false;
  #streamRunId:string|null=null;
  #streamAdmission:Promise<void>|null=null;
  #readVersion=0;
  #reducer:RunEventReducer|null=null;
  #runOwner:{reducer:RunEventReducer;release?:()=>void}|null=null;
  #closeStreamView:(()=>void)|null=null;
  #streamGeneration=0;
  #bootstrap:DevelopmentBootstrap|null=null;
  #pendingQuote:PendingQuote|null=null;
  #quoteAttempt:QuoteAttempt|null=null;
  #quoteVersion=0;
  #worldAttempted=false;
  #pendingWorld:{idempotencyKey:string;requestFingerprint:string;contentHash:string}|null=null;
  #privateEntry:PrivatePlaytestEntry|null=null;
  #approvedEntry:ApprovedExperimentEntry|null=null;
  #releaseApprovedEntry:(()=>void)|undefined;
  // Story locale belongs to the adopted source, independently of UI language.
  // Keep this same frozen capability snapshot through entry refresh/recovery.
  #privateCapabilities:ClientCapabilities|null=null;
  #releasePrivateEntry:(()=>void)|undefined;
  #listeners=new Set<()=>void>();
  #acceptances=new Map<string,TurnAcceptedResponse>();
  #state:PlayerState={sessionGeneration:0,mode:'disconnected',busy:false,message:'',world:null,timelineBranch:null,run:null,runSnapshot:null,operation:null,plan:null,playback:null,quote:null,privatePlaytest:null,approvedExperiment:null,displayApprovedEntry:null,displayEntry:null,displayExpiresAt:null};
  #lifecycle:RuntimeLifecycle;
  #playbackLease:PlaybackLease|null=null;
  fingerprintTurn:FingerprintTurn|null=turnFingerprint;
  constructor(network:NetworkPort,lifecycle:RuntimeLifecycle={}) {this.#lifecycle=lifecycle;this.network=sessionNetwork(this.session,network,binding=>{this.session.assertCurrent(binding);this.#clear();this.#bootstrap=null;this.#set({message:'Session expired. Private display, input and local operation references were cleared. Original operations remain in Core; reconnect to inspect them.'});});this.api=new FetchDreamEchoApi(this.session,this.network);this.#queue=this.#newQueue();this.preview();}
  #newQueue():OperationQueue{return new OperationQueue(this.session,{...this.network,fetch:async(input,options)=>{
    const binding=this.session.capture();const response=await this.network.fetch(input,options);
    if(options?.method==='POST'&&/\/timeline-branches\/[^/]+\/turns$/.test(String(input))&&response.ok){
      const accepted:unknown=await response.clone().json();this.session.assertCurrent(binding);
      if(accepted&&typeof accepted==='object'&&'operationId'in accepted&&typeof accepted.operationId==='string')this.#acceptances.set(accepted.operationId,accepted as TurnAcceptedResponse);
    }
    return response;
  }});}
  get state():PlayerState{void this.#privateEntry?.state;void this.#approvedEntry?.state;this.#checkPlaybackLease();if(this.#state.plan&&this.#state.mode==='connected')void this.#stream?.readLeaseActive;return this.#state;}
  get mediaCapabilities():ClientCapabilities{return structuredClone(this.#privateCapabilities??this.#approvedEntry?.state.capabilities??this.#baseCapabilities());}
  get mediaPlaybackEpoch():number{return this.#mediaEpoch;}
  get mediaPlaybackSuppressed():boolean{return this.#mediaSuppressed;}
  registerMediaStop=(stop:()=>void):(()=>void)=>this.#controller?.registerAudioHandle(stop)??(()=>{});
  #baseCapabilities():ClientCapabilities{return mediaWebCapabilities(this.#lifecycle.mediaEnabled?.()===true);}
  get activeBranchId():string|null{return this.#state.timelineBranch?.branchId??this.#state.world?.rootBranchId??null;}
  get activeWorldRevision():number{return this.#state.timelineBranch?.worldRevision??this.#state.world?.revision??0;}
  async useTimelineBranch(branch:TimelineBranch):Promise<void>{
    if(this.#approvedEntry)throw Error("This approved protocol has no inherited-branch admission yet.");
    const world=this.#state.world,operation=this.#state.operation;
    if(this.#state.mode!=='connected'||!world||this.#state.busy||this.#quoteAttempt||this.#pendingQuote||operation&&!['committed','aborted','disposed'].includes(operation.state))return;
    if(branch.instanceId!==world.instanceId||branch.parentBranchId!==this.activeBranchId||branch.branchId===this.activeBranchId||branch.worldRevision!==branch.forkEventSequence||!/^de_branch_[0-9a-hjkmnp-tv-z]{26}$/.test(branch.branchId))throw Error('The saved branch does not match the selected story.');
    const binding=this.session.capture();this.#readVersion++;this.#disposeRunOwner();this.#hidePresentation();this.#quoteVersion++;this.#pendingQuote=null;this.#quoteAttempt=null;
    this.#set({timelineBranch:Object.freeze({...branch}),operation:null,run:null,runSnapshot:null,quote:null,message:'已进入保存的分支。接下来的行动将发生在这个分支。'});
    if(this.#privateEntry){await this.#privateEntry.selectTimelineBranch(branch.branchId);this.session.assertCurrent(binding);}
  }

  get hasUnresolvedQuote():boolean{return this.#quoteAttempt!==null;}
  get retailTurnsEnabled():boolean{return this.#lifecycle.playerRetailTurnsEnabled?.()===true;}
  get quotedLine():string|null{const intent=this.#pendingQuote?.request.intent;return intent?.type==='say'?intent.text:null;}
  get quotedOptionId():string|null{const intent=this.#pendingQuote?.request.intent??this.#quoteAttempt?.request.action.intent;return intent?.type==='choose'?intent.optionId:null;}
  get quotedChoiceLabel():string|null{const intent=this.#pendingQuote?.request.intent;if(intent?.type!=='choose')return null;return this.#state.plan?.decisionPoints.find(p=>p.decisionPointId===intent.decisionPointId)?.options.find(o=>o.optionId===intent.optionId)?.label??null;}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  #set(patch:Partial<PlayerState>):void{this.#state={...this.#state,...patch};for(const listener of this.#listeners)listener();}
  #clear():void{this.#readVersion++;this.#disposeRunOwner();const approved=this.#approvedEntry;this.#approvedEntry=null;this.#releaseApprovedEntry?.();this.#releaseApprovedEntry=undefined;approved?.dispose();const entry=this.#privateEntry;this.#privateEntry=null;this.#releasePrivateEntry?.();this.#releasePrivateEntry=undefined;entry?.dispose();this.#privateCapabilities=null;this.#playbackLease?.cancel?.();this.#playbackLease=null;this.#quoteVersion++;this.#controller?.dispose();this.#controller=null;this.#pendingQuote=null;this.#quoteAttempt=null;this.#worldAttempted=false;this.#pendingWorld=null;this.session.switchSession(null);this.#acceptances.clear();this.#queue=this.#newQueue();this.#state={sessionGeneration:this.#state.sessionGeneration+1,mode:'disconnected',busy:false,message:'',world:null,timelineBranch:null,run:null,runSnapshot:null,operation:null,plan:null,playback:null,quote:null,privatePlaytest:null,approvedExperiment:null,displayApprovedEntry:null,displayEntry:null,displayExpiresAt:null};}
  #retireStream():void{const stream=this.#stream,close=this.#closeStreamView;this.#stream=null;this.#closeStreamView=null;this.#streamAdmitted=false;this.#streamRunId=null;this.#streamAdmission=null;this.#streamGeneration++;close?.();stream?.dispose();}
  #disposeRunOwner():void{const owner=this.#runOwner;this.#runOwner=null;this.#reducer=null;owner?.release?.();this.#retireStream();owner?.reducer.dispose();}
  #ownRun(runId:string,turnId:string):RunEventReducer{
    if(this.#reducer)return this.#reducer;
    const binding=this.session.capture(),reducer=new RunEventReducer(runId,turnId),owner:{reducer:RunEventReducer;release?:()=>void}={reducer};this.#runOwner=owner;this.#reducer=reducer;
    owner.release=this.session.trackDisposal(binding,()=>{if(this.#runOwner!==owner)return;const version=++this.#readVersion;this.#disposeRunOwner();this.#hidePresentation();if(version===this.#readVersion&&!this.#runOwner)this.#set({run:null,runSnapshot:null,world:null,timelineBranch:null});});return reducer;
  }
  preview():void{this.#clear();this.#bootstrap=null;const {plan,admission}=makePreview();this.#controller=new PresentationController(plan,webCapabilities(),admission);this.#set({mode:'preview',plan,playback:this.#controller.advance(0),message:'Original synthetic story preview. Connect a development session to enter a persistent world.'});}
  connect(bootstrap:DevelopmentBootstrap):void{this.#clear();this.#bootstrap=bootstrap;this.session.switchSession(bootstrap);this.#set({mode:'connected',message:'Development session connected. Enter the story to request an authorized world.'});}
  disconnect():void{this.#clear();this.#bootstrap=null;this.#set({message:'Session disconnected. Private dialogue, queued operations and audio handles have been cleared.'});}
  notice(message:string):void{this.#set({message});}
  async selectApprovedExperiment(selection:ApprovedExperimentSelection):Promise<void>{
    if(this.#state.mode!=='connected'||this.#state.world||this.#state.busy||this.#pendingWorld||this.#privateEntry)return;
    if(!this.#approvedEntry){const entry=new ApprovedExperimentEntry(this.session,new ApprovedExperimentHttp(this.session,this.network),()=>this.#lifecycle.mediaEnabled?.()===true);this.#approvedEntry=entry;this.#releaseApprovedEntry=entry.subscribe(()=>this.#syncApprovedEntry(entry));this.#hidePresentation();this.#syncApprovedEntry(entry);}
    this.#approvedEntry.select(selection);
  }
  async enterApprovedExperiment():Promise<void>{await this.#approvedEntry?.launch();}
  async refreshApprovedExperimentEntry():Promise<void>{await this.#approvedEntry?.refresh();}
  async inspectApprovedExperimentOriginal(query?:ApprovedExperimentWorldOriginalQueryV1):Promise<void>{
    if(this.#state.mode!=='connected'||this.#privateEntry)return;
    if(!this.#approvedEntry){if(this.#state.world)return;const entry=new ApprovedExperimentEntry(this.session,new ApprovedExperimentHttp(this.session,this.network),()=>this.#lifecycle.mediaEnabled?.()===true);this.#approvedEntry=entry;this.#releaseApprovedEntry=entry.subscribe(()=>this.#syncApprovedEntry(entry));this.#hidePresentation();}
    await this.#approvedEntry.inspect(query);
  }
  #syncApprovedEntry(controller:ApprovedExperimentEntry):void{
    if(this.#approvedEntry!==controller)return;const state=controller.state,entry=state.entry;let world=this.#state.world;
    if(entry&&state.receipt){if(world&&world.instanceId===entry.binding.scope.instanceId&&world.revision>entry.worldRevision){controller.clearDisplay();return;}world={...state.receipt.instance,revision:entry.worldRevision};}
    if(!entry||this.#state.displayApprovedEntry&&this.#state.displayApprovedEntry!==entry)this.#hidePresentation();
    this.#set({approvedExperiment:state,world});
  }
  async #installApprovedPresentation(input:PresentationPlan,inputAdmission:CompatibilityAdmission):Promise<void>{
    const owner=this.#approvedEntry,entry=owner?.state.entry,expires=owner?.state.monotonicExpiresAt,run=this.#state.run,binding=this.session.capture(),version=this.#readVersion,plan=freezeApproved(input),admission=freezeApproved(inputAdmission);
    if(!entry||!expires||!run||!this.#streamAdmitted||run.result.kind!=='committed'||run.result.bodyAvailability!=='available'||this.#state.runSnapshot?.snapshotRequired||plan.runId!==run.runId||plan.turnId!==run.turnId||plan.planId!==run.result.presentationPlanId||plan.worldRevision!==run.worldRevision)throw Error('Approved presentation is not bound to the actual committed run.');
    await validateApprovedPlanJoin(entry,plan,admission,expires);const [capabilitiesHash,requirementsHash]=await Promise.all([jsonFingerprint(this.#storyCapabilities()),jsonFingerprint(plan.compatibilityRequirements)]);
    this.session.assertCurrent(binding);if(admission.capabilitiesHash!==capabilitiesHash||admission.requirementsHash!==requirementsHash||version!==this.#readVersion||this.#approvedEntry!==owner||owner.state.entry!==entry||this.#state.run!==run||!this.#streamAdmitted)throw Error('Approved presentation source or capability changed.');this.#mountPresentation(plan,admission,entry);
  }
  async selectPrivatePlaytest(grantId:string):Promise<void>{
    if(this.#approvedEntry)return;
    if(this.#state.mode!=='connected'||this.#state.world||this.#state.busy||this.#pendingWorld)return;
    if(!this.#privateEntry){const entry=new PrivatePlaytestEntry(this.session,this.api,{...this.#lifecycle,enabled:this.#lifecycle.privatePlaytestEnabled??(()=>false)});this.#privateEntry=entry;this.#releasePrivateEntry=entry.subscribe(()=>this.#syncPrivateEntry(entry));this.#hidePresentation();this.#syncPrivateEntry(entry);}
    await this.#privateEntry.selectGrant(grantId);
  }
  async refreshPrivatePlaytestEntry():Promise<void>{await this.#privateEntry?.refreshEntry();}
  async refreshPrivatePlaytestDescriptor():Promise<void>{const id=this.#privateEntry?.state.grantId;if(id)await this.#privateEntry?.selectGrant(id);}
  async inspectPrivatePlaytestOriginal(query?:PrivatePlaytestWorldOriginalReadQuery):Promise<void>{await this.#privateEntry?.inspectOriginal(query);}
  #syncPrivateEntry(controller:PrivatePlaytestEntry):void{if(this.#privateEntry!==controller)return;const s=controller.state,entry=s.entry;let world=this.#state.world;
    if(this.#state.timelineBranch){const selected=this.#state.timelineBranch;if(entry&&(entry.binding.scope.branchId!==selected.branchId||entry.binding.scope.instanceId!==selected.instanceId||entry.worldRevision<selected.worldRevision)){controller.clearAuthorizedDisplay();return;}if(!entry||this.#state.displayEntry&&this.#state.displayEntry!==entry)this.#hidePresentation();this.#set({privatePlaytest:s,timelineBranch:entry?{...selected,worldRevision:entry.worldRevision}:selected});return;}
    if(entry&&s.receipt){if(world&&world.instanceId===entry.binding.scope.instanceId&&world.revision>entry.worldRevision){controller.clearAuthorizedDisplay();return;}this.#privateCapabilities??=frozenPlaytest(mediaWebCapabilities(this.#lifecycle.mediaEnabled?.()===true,entry.binding.origin.version.contentRevision.locale));world={...s.receipt.instance,revision:entry.worldRevision};}
    if(!entry||this.#state.displayEntry&&this.#state.displayEntry!==entry)this.#hidePresentation();
    this.#set({privatePlaytest:s,world});
  }
  #privateActive():boolean{return (!this.#privateEntry||this.#privateEntry.state.entry!==null)&&(!this.#approvedEntry||this.#approvedEntry.state.entry!==null);}
  #storyCapabilities():ClientCapabilities{if(this.#approvedEntry){const caps=this.#approvedEntry.state.capabilities;if(!caps)throw Error('Approved source capabilities are unavailable.');return caps;}if(!this.#privateEntry)return this.#baseCapabilities();if(!this.#privateCapabilities)throw Error('Private source capabilities are unavailable.');return this.#privateCapabilities;}
  advance():void{this.#checkPlaybackLease();if(this.#controller)this.#set({playback:this.#controller.advance(3000)});}
  skip():void{this.#checkPlaybackLease();if(this.#controller){this.#mediaEpoch++;this.#mediaSuppressed=true;this.#set({playback:this.#controller.skip()});}}
  replay():void{this.#checkPlaybackLease();if(this.#controller){this.#mediaEpoch++;this.#mediaSuppressed=false;this.#controller.replay();this.#set({playback:this.#controller.advance(0)});}}
  autoplay(delta:number):void{this.#checkPlaybackLease();if(this.#controller)this.#set({playback:this.#controller.autoplay(delta)});}
  restoreCheckpoint(id:string):void{this.#checkPlaybackLease();if(this.#controller){this.#mediaEpoch++;this.#mediaSuppressed=true;this.#set({playback:this.#controller.restoreCheckpoint(id)});}}
  async enterWorld():Promise<void>{
    if(this.#approvedEntry){await this.#approvedEntry.launch();return;}
    if(this.#privateEntry){await this.#privateEntry.launch();return;}
    if(!this.#bootstrap||this.#state.busy||this.#state.world)return;
    if(this.#worldAttempted){await this.recoverWorld();return;}
    this.#worldAttempted=true;const binding=this.session.capture();this.#set({busy:true,message:'Opening your story…'});
    try{const request={publishedContentVersion:this.#bootstrap.contentHash,locale:'en-US',clientCapabilities:this.#baseCapabilities()};const idempotencyKey=newId('idempotency');const requestFingerprint=await worldCreationFingerprint(request);this.session.assertCurrent(binding);this.#pendingWorld={idempotencyKey,requestFingerprint,contentHash:request.publishedContentVersion};const response=await this.api.createWorld(request,idempotencyKey);this.session.assertCurrent(binding);if(response.compatibility.status==='upgrade_required')throw new Error('This story requires an upgraded presentation adapter.');this.#set({world:response.instance,message:'World opened. Write a line to begin; Core will quote the action before submission.'});}
    catch(error){try{this.session.assertCurrent(binding);this.#set({message:userError(error)});}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);this.#set({busy:false});}catch{/* old session */}}
  }
  async recoverWorld():Promise<void>{
    const original=this.#pendingWorld;if(!original||this.#state.busy||this.#state.world)return;
    const binding=this.session.capture();this.#set({busy:true,message:'Checking the original story opening…'});
    try{const response=await this.api.readWorldCreation({idempotencyKey:original.idempotencyKey,requestFingerprint:original.requestFingerprint});this.session.assertCurrent(binding);
      if(response.kind==='not_located'){this.#set({message:'The original story opening is still unresolved. Check it again before starting another.'});return;}
      if(response.kind!=='located'||response.idempotencyKey!==original.idempotencyKey||response.requestFingerprint!==original.requestFingerprint||response.result.instance.contentVersion!==original.contentHash||!/^de_instance_[0-9a-hjkmnp-tv-z]{26}$/.test(response.result.instance.instanceId)||!/^de_branch_[0-9a-hjkmnp-tv-z]{26}$/.test(response.result.instance.rootBranchId))throw new Error('The original story identity could not be verified.');
      this.#set({world:response.result.instance,message:'Your original story opening was recovered. Continue when you are ready.'});
    }catch(error){try{this.session.assertCurrent(binding);this.#set({message:'The original story opening remains unresolved. '+userError(error)});}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);this.#set({busy:false});}catch{/* old session */}}
  }
  async quoteIntent(intent:PlayerIntent):Promise<void>{
    if(this.#state.mode==='preview'){this.notice('This is a public presentation preview. Connect the development host to submit a story choice.');return;}
    if(!this.#privateActive()){this.notice('Refresh private playtest access before requesting a story response.');return;}
    if(!this.#state.world){this.notice('Enter an authorized world before submitting an intent.');return;}
    if(this.#state.busy||this.#state.quote)return;
    if(this.#quoteAttempt){await this.recoverQuote();return;}
    const operation=this.#state.operation;if(operation&&!['committed','aborted','disposed'].includes(operation.state)){this.notice('Inspect the original turn before another story action.');return;}
    const binding=this.session.capture();const version=++this.#quoteVersion;this.#set({busy:true});
    try{
      // Detach before the first await: recovery must retain the exact original body.
      const approvedPolicy=this.#approvedEntry?.state.entry?.binding.origin.grant.compilerPolicy;const locale=this.#storyCapabilities().locale,policy=this.#privateEntry?.state.entry?.binding.origin.version.compilerPolicy,request=JSON.parse(canonicalJson({action:{branchId:this.activeBranchId!,intent,expectedWorldRevision:this.activeWorldRevision,...(approvedPolicy?{approvedExperimentCompilerPolicy:approvedPolicy}:{}),...((policy==='dreamecho.private_playtest.public_projection.v2'||policy==='dreamecho.private_playtest.public_projection.v3'||policy==='dreamecho.private_playtest.public_projection.v4'||policy==='dreamecho.private_playtest.public_projection.v5')?{privatePlaytestCompilerPolicy:policy}:{})}})) as CreateActionQuoteRequest;
      const [requestFingerprint,actionFingerprint]=await Promise.all([actionQuoteRequestFingerprint(request),jsonFingerprint(request.action)]);this.session.assertCurrent(binding);if(version!==this.#quoteVersion)return;if(!this.#privateActive())throw Error('Private playtest access expired.');
      const original:QuoteAttempt={request,locale,idempotencyKey:newId('idempotency'),requestFingerprint,actionFingerprint};this.#quoteAttempt=original;
      const quote=await this.api.quote(request,original.idempotencyKey);this.session.assertCurrent(binding);if(version!==this.#quoteVersion||this.#quoteAttempt!==original)return;
      this.#installQuote(quote,original,binding.principalId);this.#quoteAttempt=null;
    }
    catch(error){try{this.session.assertCurrent(binding);if(version===this.#quoteVersion)this.#set({message:this.#quoteAttempt?'The original quote remains unresolved. Repeat your action to inspect it without requesting another quote. '+userError(error):userError(error)});}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);if(version===this.#quoteVersion)this.#set({busy:false});}catch{/* old session */}}
  }
  async recoverQuote():Promise<void>{
    const original=this.#quoteAttempt;if(!original||this.#state.busy||this.#state.quote)return;
    const binding=this.session.capture();const version=this.#quoteVersion;this.#set({busy:true,message:'Checking the original quote…'});
    try{
      const response=await this.api.readActionQuote({branchId:original.request.action.branchId,idempotencyKey:original.idempotencyKey,requestFingerprint:original.requestFingerprint});this.session.assertCurrent(binding);if(version!==this.#quoteVersion||this.#quoteAttempt!==original)return;
      if(response.kind==='not_located'){this.#set({message:'The original quote is still unresolved. Repeat your action to inspect it again; no new quote was requested.'});return;}
      if(response.kind!=='located'||response.branchId!==original.request.action.branchId||response.idempotencyKey!==original.idempotencyKey||response.requestFingerprint!==original.requestFingerprint)throw new Error('The original quote identity could not be verified.');
      this.#installQuote(response.result,original,binding.principalId);this.#quoteAttempt=null;this.#set({message:'Your original quote was recovered. Review it before submitting the original story action.'});
    }catch(error){try{this.session.assertCurrent(binding);if(version===this.#quoteVersion)this.#set({message:'The original quote remains unresolved. '+userError(error)});}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);if(version===this.#quoteVersion)this.#set({busy:false});}catch{/* old session */}}
  }
  #installQuote(quote:ActionQuote,original:QuoteAttempt,principalId:string):void{
    if(quote.principalId!==principalId||quote.actionFingerprint!==original.actionFingerprint||quote.reservesFunds!==false||typeof quote.quoteId!=='string'||!quote.quoteId||!/^(0|[1-9][0-9]*)$/.test(quote.creditUnits)||!Number.isFinite(Date.parse(quote.expiresAt))||Date.now()>=Date.parse(quote.expiresAt))throw new Error('Core quote identity or action binding is invalid or expired.');
    const {action}=original.request;this.#pendingQuote={branchId:action.branchId,quote,request:{clientMessageId:newId('clientmsg'),expectedWorldRevision:action.expectedWorldRevision,priceAcceptance:{kind:'quote',acceptedQuoteId:quote.quoteId},intent:action.intent,locale:original.locale,...(action.approvedExperimentCompilerPolicy?{approvedExperimentCompilerPolicy:action.approvedExperimentCompilerPolicy}:{}),...(Object.hasOwn(action,'privatePlaytestCompilerPolicy')?{privatePlaytestCompilerPolicy:action.privatePlaytestCompilerPolicy!}:{})}};this.#set({quote,message:'Review this Core quote. No story action has been submitted.'});
  }
  dismissQuote():void{if(this.#state.busy)return;this.#quoteVersion++;this.#quoteAttempt=null;this.#pendingQuote=null;this.#set({quote:null,message:'The quote was dismissed. A later action can request a new quote.'});}
  async submitRetailTurn(submission:RetailTurnSubmission):Promise<'accepted'|'committed'|'aborted'|'unknown'|'not_dispatched'>{
    const {world,request,idempotencyKey,payloadHash}=submission,binding=this.session.capture(),queue=this.#queue;
    const current=()=>{this.session.assertCurrent(binding);const actual=this.#state.world,policy=this.#privateEntry?.state.entry?.binding.origin.version.compilerPolicy;if(!submission.isCurrent()||!this.retailTurnsEnabled||!this.#privateActive()||!actual||actual.instanceId!==world.instanceId||this.activeBranchId!==world.branchId||this.activeWorldRevision!==world.expectedWorldRevision||request.expectedWorldRevision!==this.activeWorldRevision||request.locale!==this.#storyCapabilities().locale||request.privatePlaytestCompilerPolicy!==world.privatePlaytestCompilerPolicy||policy!==world.privatePlaytestCompilerPolicy||request.approvedExperimentCompilerPolicy!==world.approvedExperimentCompilerPolicy||this.#approvedEntry?.state.entry?.binding.origin.grant.compilerPolicy!==world.approvedExperimentCompilerPolicy||request.priceAcceptance.kind!=='performance_quote')throw Error('The reviewed retail turn context changed.');};
    let queued:QueuedOperation|undefined,ownsBusy=false;
    try{current();if(this.#state.busy||this.#pendingQuote||this.#quoteAttempt)return'not_dispatched';ownsBusy=true;this.#set({busy:true});current();if(await turnFingerprint(world.branchId,request)!==payloadHash)throw Error('The reviewed retail turn fingerprint changed.');current();const identity={ownerPrincipalId:binding.principalId,sessionEpoch:binding.sessionEpoch,originalIdempotencyKey:idempotencyKey,target:world.branchId,payloadHash,clientMessageId:request.clientMessageId};
      const send=async()=>{current();queued=queue.enqueue({identity,path:`/api/dreamecho/v1/timeline-branches/${encodeURIComponent(world.branchId)}/turns`,body:request});const pending=queue.send(queued.localOperationId);this.#set({operation:queue.get(queued.localOperationId)});queued=await pending;this.session.assertCurrent(binding);this.#set({operation:queued});return queued;};
      if(request.intent.type==='choose'&&this.#controller){await this.#controller.submitDecision(request.intent.decisionPointId,request.intent.optionId,{identity,request},async()=>{const sent=await send();if(sent.state!=='accepted'||!sent.identity||!sent.runId||!sent.turnId)throw Error('Inspect the original turn outcome.');const accepted=this.#acceptances.get(sent.identity.operationId);if(!accepted||accepted.runId!==sent.runId||accepted.turnId!==sent.turnId)throw Error('Inspect the original turn acknowledgment.');return accepted;});}else await send();
      if(queued?.runId&&queued.turnId)await this.#observe(queued.runId,queued.turnId);
    }catch(error){this.session.assertCurrent(binding);if(!queued)return'not_dispatched';this.#set({message:userError(error)});}
    finally{try{this.session.assertCurrent(binding);if(ownsBusy)this.#set({busy:false});}catch{/* A replaced account owns no old display. */}}
    const state=this.#state.operation?.state;return state==='committed'||state==='aborted'||state==='accepted'?state:'unknown';
  }
  async recoverRetailTurn(original:RetailTurnOriginal):Promise<'accepted'|'committed'|'aborted'|'unknown'>{
    const binding=this.session.capture(),queue=this.#queue,id=this.#state.operation?.localOperationId;
    const current=()=>{this.session.assertCurrent(binding);const operation=this.#state.operation,pending=operation?.pendingIdentity;if(queue!==this.#queue||operation?.localOperationId!==id||!pending||pending.target!==original.branchId||pending.originalIdempotencyKey!==original.idempotencyKey||pending.payloadHash!==original.payloadHash)throw Error('The original retail turn reference changed.');};
    current();await this.recover();current();const phase=this.#state.operation?.state;return phase==='accepted'||phase==='committed'||phase==='aborted'?phase:'unknown';
  }
  async confirmQuote():Promise<void>{
    const pending=this.#pendingQuote;if(!pending||this.#state.busy)return;
    if(!this.#privateActive()){this.notice('Refresh private playtest access before confirming this response.');return;}
    if(Date.now()>=Date.parse(pending.quote.expiresAt)){this.dismissQuote();this.notice('The quote expired. Request a fresh quote.');return;}
    if(!this.fingerprintTurn){this.notice('The development host must install the Core-compatible turn fingerprint adapter before submission.');return;}
    const binding=this.session.capture();this.#set({busy:true});
    try{
      const payloadHash=await this.fingerprintTurn(pending.branchId,pending.request);this.session.assertCurrent(binding);if(!this.#privateActive())throw Error('Private playtest access expired.');
      if(!/^sha256:[a-f0-9]{64}$/.test(payloadHash))throw new Error('Invalid Core payload fingerprint.');
      const identity={ownerPrincipalId:binding.principalId,sessionEpoch:binding.sessionEpoch,originalIdempotencyKey:newId('idempotency'),target:pending.branchId,payloadHash,clientMessageId:pending.request.clientMessageId};
      let queued:QueuedOperation;
      const decisionId=pending.request.intent.type==='choose'?pending.request.intent.decisionPointId:null;
      if(decisionId&&this.#controller){
        const optionId=pending.request.intent.type==='choose'?pending.request.intent.optionId:'';
        await this.#controller.submitDecision(decisionId,optionId,{identity,request:pending.request},async()=>{
          queued=this.#queue.enqueue({identity,path:`/api/dreamecho/v1/timeline-branches/${encodeURIComponent(pending.branchId)}/turns`,body:pending.request});this.#set({operation:queued});queued=await this.#queue.send(queued.localOperationId);this.session.assertCurrent(binding);this.#set({operation:queued});
          if(queued.state!=='accepted'||!queued.identity||!queued.runId||!queued.turnId)throw new Error('The original outcome is unknown. Inspect it without resubmitting.');
          const acceptance=this.#acceptances.get(queued.identity.operationId);if(!acceptance||acceptance.runId!==queued.runId||acceptance.turnId!==queued.turnId)throw new Error('The original acknowledgment requires read-only recovery.');return acceptance;
        });
        queued=this.#state.operation!;
      }else{queued=this.#queue.enqueue({identity,path:`/api/dreamecho/v1/timeline-branches/${encodeURIComponent(pending.branchId)}/turns`,body:pending.request});this.#set({operation:queued});queued=await this.#queue.send(queued.localOperationId);this.session.assertCurrent(binding);this.#set({operation:queued});}
      this.#pendingQuote=null;this.#set({quote:null,message:queued.state==='unknown'?'The original outcome is unknown. Use Inspect original; it will never resend the turn.':'Turn accepted by Core. Waiting for the committed result.'});
      if(queued.runId&&queued.turnId)await this.#observe(queued.runId,queued.turnId);
    }catch(error){try{this.session.assertCurrent(binding);this.#set({message:userError(error),quote:null});this.#pendingQuote=null;}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);this.#set({busy:false});}catch{/* old session */}}
  }
  async recover():Promise<void>{
    const operation=this.#state.operation;if(!operation||this.#state.busy)return;
    const binding=this.session.capture();this.#set({busy:true});
    try{const recovered=await this.#queue.recover(operation.localOperationId);this.session.assertCurrent(binding);this.#set({operation:recovered,message:recovered.state==='unknown'?'Core has not resolved the original outcome. No new turn was sent.':`Original operation: ${recovered.state}.`});if(recovered.runId&&recovered.turnId)await this.#observe(recovered.runId,recovered.turnId);}
    catch(error){try{this.session.assertCurrent(binding);this.notice(userError(error));}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);this.#set({busy:false});}catch{/* old session */}}
  }
  async resumeWorld(instanceId:string,runId:string):Promise<void>{
    if(this.#state.mode!=='connected'||this.#state.busy||!/^de_instance_[0-9a-hjkmnp-tv-z]{26}$/.test(instanceId)||!/^de_run_[0-9a-hjkmnp-tv-z]{26}$/.test(runId))return;
    const pending=this.#state.operation;if(pending&&!['committed','aborted','disposed'].includes(pending.state)){this.notice('先检查当前原回合结果，再读取其他进度。');return;}
    const binding=this.session.capture();this.#set({busy:true});
    try{const [world,run]=await Promise.all([this.api.world(instanceId),this.api.run(runId)]);this.session.assertCurrent(binding);
      let selected:Readonly<Pick<TimelineBranch,'instanceId'|'branchId'|'worldRevision'>>|null=null;
      if(run.operation.targetId!==world.rootBranchId){const actual=await this.api.getPlayerGameplayState(run.operation.targetId);this.session.assertCurrent(binding);if(actual.instanceId!==instanceId||actual.worldRevision!==run.worldRevision)throw Error('原回合与子分支当前进度不一致。');selected={instanceId,branchId:run.operation.targetId,worldRevision:actual.worldRevision};}
      if(world.instanceId!==instanceId||run.runId!==runId||run.operation.ownerPrincipalId!==binding.principalId||run.operation.operationType!=='turn.create'||(!selected&&run.worldRevision!==world.revision))throw Error('原回合与当前世界进度不一致，请使用该世界最新回合。');
      if(this.#privateEntry){if(this.#privateEntry.state.receipt?.instance.instanceId!==instanceId)throw Error('请先检查该私有剧场的原创建回执。');await this.#privateEntry.refreshEntry();this.session.assertCurrent(binding);if(!this.#privateEntry.state.entry)throw Error('原剧场授权不可用。');}
      else if(this.#approvedEntry){if(this.#approvedEntry.state.receipt?.instance.instanceId!==instanceId||selected)throw Error('Restore the original approved entry before this run.');await this.#approvedEntry.refresh();this.session.assertCurrent(binding);if(!this.#approvedEntry.state.entry)throw Error('Approved access unavailable.');}
      else if(world.contentVersion!==this.#bootstrap?.contentHash)throw Error('请从已有剧场授权入口恢复这个世界。');
      this.#readVersion++;this.#disposeRunOwner();this.#hidePresentation();this.#ownRun(run.runId,run.turnId).installSnapshot(run);this.#set({world,timelineBranch:selected,run,runSnapshot:this.#reducer?.snapshot??null,operation:null,quote:null,message:'正在读取原进度。'});if(this.#privateEntry)await this.#privateEntry.selectTimelineBranch(selected?.branchId??world.rootBranchId);await this.refreshRun();
    }catch(error){try{this.session.assertCurrent(binding);this.notice(error instanceof Error?error.message:'无法读取原进度。');}catch{/* old session */}}
    finally{try{this.session.assertCurrent(binding);this.#set({busy:false});}catch{/* old session */}}
  }
  async refreshRun():Promise<void>{
    const id=this.#state.run?.runId??this.#state.operation?.runId;if(!id)return;const binding=this.session.capture(),oldStream=this.#stream;try{const active=oldStream?.readLeaseActive;this.session.assertCurrent(binding);if(oldStream&&this.#stream===oldStream&&!active)this.#retireStream();}catch{return;}const version=++this.#readVersion;
    const current=()=>{this.session.assertCurrent(binding);return version===this.#readVersion;};
    try{
      const run=await this.api.run(id);if(!current())return;this.#ownRun(run.runId,run.turnId).installSnapshot(run);this.#applyRun(run,current);if(!current())return;
      const operation=this.#state.operation;if(operation&&run.result.kind!=='pending'){const recovered=await this.#queue.recover(operation.localOperationId);if(!current())return;this.#set({operation:recovered});}
      if(run.result.kind==='committed'&&run.result.bodyAvailability!=='available')return;
      if(this.#privateEntry){await this.#privateEntry.refreshEntry();if(!current()||!this.#privateActive())return;}
      if(this.#approvedEntry){await this.#approvedEntry.refresh();if(!current()||!this.#privateActive())return;}
      await this.#ensureStream(run);if(!current())return;
      if(run.result.kind==='committed'&&run.result.bodyAvailability==='available'&&!run.recovery.snapshotRequired){
        const presentation=await this.api.presentation({runId:run.runId,clientCapabilities:this.#storyCapabilities()});if(!current()||!this.#streamAdmitted)return;
        if(presentation.kind==='ready')await this.installPresentation(presentation.plan,presentation.admission);
        else{this.#hidePresentation();if(presentation.kind==='unavailable')this.notice(presentation.reason==='pending'?'Core committed the turn. Its authorized presentation is still pending.':`This presentation body is ${presentation.reason}; its receipt remains available.`);else this.notice('This presentation requires an upgraded client.');}
      }
    }
    catch(error){try{if(!current())return;this.#privateEntry?.clearAuthorizedDisplay(false);this.#approvedEntry?.clearDisplay();this.#hidePresentation();this.notice(userError(error));}catch{/* old session */}}
  }
  async #observe(runId:string,turnId:string):Promise<void>{
    const binding=this.session.capture();this.#readVersion++;this.#disposeRunOwner();this.#ownRun(runId,turnId);this.#set({run:null,runSnapshot:null});this.session.assertCurrent(binding);await this.refreshRun();
  }
  #ensureStream(run:Run):Promise<void>{
    const binding=this.session.capture(),version=this.#readVersion;const active=this.#stream?.readLeaseActive;this.session.assertCurrent(binding);if(version!==this.#readVersion)throw Error('Run read changed.');
    if(this.#streamRunId===run.runId&&active){if(this.#streamAdmitted)return Promise.resolve();if(this.#streamAdmission)return this.#streamAdmission;}
    const reducer=this.#reducer;this.#retireStream();if(!reducer||this.#reducer!==reducer)throw Error('Current run reader is unavailable.');reducer.installSnapshot(run);this.#set({runSnapshot:reducer.snapshot});this.session.assertCurrent(binding);if(version!==this.#readVersion||this.#reducer!==reducer)throw Error('Run read changed.');
    this.#streamAdmitted=false;this.#streamRunId=run.runId;
    let resolveAdmission!:()=>void;let rejectAdmission!:(error:unknown)=>void;
    const admission=new Promise<void>((resolve,reject)=>{resolveAdmission=resolve;rejectAdmission=reject;});this.#streamAdmission=admission;
    const generation=++this.#streamGeneration;let closed=false;let stream!:SessionRunStream;
    const viewCurrent=()=>{try{this.session.assertCurrent(binding);return !closed&&this.#streamGeneration===generation&&this.#reducer===reducer&&this.#stream===stream;}catch{return false;}};
    const close=()=>{if(closed)return;closed=true;if(this.#runOwner?.reducer===reducer&&this.#reducer===reducer)reducer.requestSnapshot();};
    const invalidate=()=>{if(!viewCurrent())return;this.#readVersion++;this.#streamAdmitted=false;this.#privateEntry?.clearAuthorizedDisplay(false);this.#approvedEntry?.clearDisplay();if(!viewCurrent())return;this.#hidePresentation();if(viewCurrent())this.#set({runSnapshot:reducer.snapshot});};
    const notifying={get snapshot(){if(!viewCurrent())throw Error('Old stream view');return reducer.snapshot;},apply:(read:Parameters<RunEventReducer['apply']>[0])=>{if(!viewCurrent())throw Error('Old stream view');const next=reducer.apply(read);this.#set({runSnapshot:next});if(!viewCurrent())return next;if(next.snapshotRequired){invalidate();if(viewCurrent())this.notice('Live authorization changed or expired. Refresh the authorized snapshot to continue; the original receipt is preserved.');}else{if(next.result.kind==='committed'&&next.result.bodyAvailability!=='available')this.#hidePresentation();if(viewCurrent()&&next.result.kind!=='pending')void this.refreshRun();}return next;},requestSnapshot:()=>{if(!viewCurrent())return;reducer.requestSnapshot();invalidate();},dispose:close};
    stream=new SessionRunStream(this.session,this.network,notifying);this.#stream=stream;this.#closeStreamView=close;
    const finish=(error?:unknown)=>{rejectAdmission(error??new Error('A fresh authorized stream is required.'));if(!viewCurrent())return;this.#streamAdmission=null;if(!reducer.snapshot.snapshotRequired)reducer.requestSnapshot();invalidate();if(viewCurrent())this.notice('The live read lease ended. Refresh the authorized snapshot to continue; no turn was resent.');};
    void stream.connect(undefined,()=>{if(!viewCurrent())throw new Error('Old stream admission');this.#streamAdmitted=true;this.#streamAdmission=null;resolveAdmission();}).then(()=>finish(),error=>finish(error));
    return admission;
  }
  #applyRun(run:Run,current:()=>boolean):void{
    if(!current())return;
    const result=run.result;
    if(result.kind==='committed'&&result.bodyAvailability!=='available'){this.#privateEntry?.clearAuthorizedDisplay(false);this.#approvedEntry?.clearDisplay();if(!current())return;this.#hidePresentation();if(!current())return;this.#set({message:result.bodyAvailability==='erased'?'This story body was erased. Its settlement receipt remains available.':'Access to this story body was revoked. Its settlement receipt remains available.'});}
    else if(result.kind==='committed')this.#set({message:'Core committed the turn. Awaiting an authorized presentation delivery from the host adapter.'});
    else if(result.kind==='aborted')this.#set({message:'Core aborted this turn. The canonical receipt records its settlement.'});
    if(current())this.#set({run,runSnapshot:this.#reducer?.snapshot??null,world:this.#state.timelineBranch?this.#state.world:this.#state.world?{...this.#state.world,revision:this.#privateEntry||this.#approvedEntry?Math.max(this.#state.world.revision,run.worldRevision):run.worldRevision}:null,timelineBranch:this.#state.timelineBranch?{...this.#state.timelineBranch,worldRevision:Math.max(this.#state.timelineBranch.worldRevision,run.worldRevision)}:null});
  }
  #hidePresentation():void{const lease=this.#playbackLease;this.#playbackLease=null;lease?.cancel?.();this.#controller?.dispose();this.#controller=null;this.#set({plan:null,playback:null,displayEntry:null,displayApprovedEntry:null,displayExpiresAt:null});}
  #checkPlaybackLease():void{const lease=this.#playbackLease;if(lease&&(!lease.isCurrent()||(this.#lifecycle.now??Date.now)()>=lease.expiresAt))this.#expirePlayback(lease);}
  #expirePlayback(lease:PlaybackLease):void{
    if(this.#playbackLease!==lease||this.#controller!==lease.controller)return;
    const owner=this.#runOwner,entry=this.#privateEntry;this.#readVersion++;this.#retireStream();this.#hidePresentation();if(this.#runOwner!==owner||this.#privateEntry!==entry)return;entry?.clearAuthorizedDisplay();this.#approvedEntry?.clearDisplay();if(this.#runOwner!==owner||this.#privateEntry!==entry)return;
    this.#set({runSnapshot:this.#reducer?.snapshot??null,message:'The presentation authorization expired. Refresh the authorized snapshot to continue; the original receipt is preserved.'});
  }
  /** Called by an authorized same-session host delivery adapter, never by a URL or stored payload. */
  installPresentation(plan:PresentationPlan,admission:CompatibilityAdmission):void|Promise<void>{
    if(this.#approvedEntry)return this.#installApprovedPresentation(plan,admission);
    if(this.#privateEntry)return this.#installPrivatePresentation(plan,admission);
    const run=this.#state.run;
    this.session.capture();
    if(!this.#streamAdmitted||!run||run.result.kind!=='committed'||run.result.bodyAvailability!=='available'||this.#state.runSnapshot?.snapshotRequired||plan.runId!==run.runId||plan.turnId!==run.turnId||plan.planId!==run.result.presentationPlanId||plan.worldRevision!==run.worldRevision||plan.contentVersion!==this.#bootstrap?.contentHash)throw new Error('Presentation is not bound to the current authorized committed run and live read lease.');
    this.#mountPresentation(plan,admission);
  }
  async #installPrivatePresentation(input:PresentationPlan,inputAdmission:CompatibilityAdmission):Promise<void>{
    const entry=this.#privateEntry?.state.entry,run=this.#state.run,binding=this.session.capture(),version=this.#readVersion,plan=frozenPlaytest(input),admission=frozenPlaytest(inputAdmission);if(!entry||!run||!this.#streamAdmitted||run.result.kind!=='committed'||run.result.bodyAvailability!=='available'||this.#state.runSnapshot?.snapshotRequired||plan.runId!==run.runId||plan.turnId!==run.turnId||plan.planId!==run.result.presentationPlanId||plan.worldRevision!==run.worldRevision)throw Error('Private presentation is not bound to the committed original.');
    const descriptor=this.#privateEntry?.state.descriptor;await validatePrivatePlanJoin(entry,plan,admission,(this.#lifecycle.now??Date.now)(),descriptor?.kind==='available'?descriptor.grant:undefined);const [capabilitiesHash,requirementsHash]=await Promise.all([jsonFingerprint(this.#storyCapabilities()),jsonFingerprint(plan.compatibilityRequirements)]);if(admission.capabilitiesHash!==capabilitiesHash||admission.requirementsHash!==requirementsHash)throw Error('Private presentation capabilities or requirements admission changed.');this.session.assertCurrent(binding);if(version!==this.#readVersion||this.#privateEntry?.state.entry!==entry||this.#state.run!==run||!this.#streamAdmitted)throw Error('Private delivery admission changed.');if((this.#lifecycle.now??Date.now)()>=Date.parse(entry.lease.expiresAt))throw Error('Private entry lease expired.');this.#mountPresentation(plan,admission,entry);
  }
  #mountPresentation(plan:PresentationPlan,admission:CompatibilityAdmission,entry?:PrivatePlaytestEntryAvailable|ApprovedExperimentEntryData):void{
    this.#mediaEpoch++;this.#mediaSuppressed=false;
    const binding=this.session.capture(),version=this.#readVersion,privateOwner=this.#privateEntry,approvedOwner=this.#approvedEntry;const entryCurrent=()=>entry?.binding.kind==='approved_experiment'?approvedOwner?.state.entry===entry:privateOwner?.state.entry===entry;const current=()=>{try{this.session.assertCurrent(binding);return version===this.#readVersion&&this.#privateEntry===privateOwner&&this.#approvedEntry===approvedOwner&&(!entry||entryCurrent());}catch{return false;}};if(!current())return;this.#hidePresentation();if(!current())return;const capabilities=entry?this.#storyCapabilities():this.#baseCapabilities();const controller=new PresentationController(plan,capabilities,admission,{session:this.session,now:this.#lifecycle.now??Date.now,currentWorldRevision:()=>this.#state.world?this.activeWorldRevision:-1});if(!current()){controller.dispose();return;}this.#controller=controller;
    const lease:PlaybackLease={controller,expiresAt:Math.min(admission.status==='upgrade_required'?0:Date.parse(admission.expiresAt),entry?Date.parse(entry.lease.expiresAt):Infinity),isCurrent:()=>{try{this.session.assertCurrent(binding);return !entry||entryCurrent();}catch{return false;}}};this.#playbackLease=lease;
    const schedule=this.#lifecycle.scheduleExpiry??((callback,delay)=>{const timer=setTimeout(callback,Math.min(delay,2_147_483_647));timer.unref?.();return()=>clearTimeout(timer);});
    const arm=()=>{if(this.#playbackLease!==lease)return;const remaining=lease.expiresAt-(this.#lifecycle.now??Date.now)();if(remaining<=0){this.#expirePlayback(lease);return;}lease.cancel=schedule(arm,remaining);};arm();
    if(current()&&this.#playbackLease===lease)this.#set({plan,playback:controller.advance(0),displayEntry:entry?.binding.kind==='private_playtest'?entry as PrivatePlaytestEntryAvailable:null,displayApprovedEntry:entry?.binding.kind==='approved_experiment'?entry as ApprovedExperimentEntryData:null,displayExpiresAt:entry?lease.expiresAt:null,message:'Playing the approved committed presentation.'});
  }
}
