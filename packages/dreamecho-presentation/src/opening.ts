import type {ClientCapabilities,CompatibilityAdmission,InitialOpeningCue,InitialOpeningPlan,ExpressionCue,GestureCue} from '../../dreamecho-sdk-typescript/generated/types.ts';
import {staticStageRoster,validateStaticDirection} from './stage.ts';

export const initialOpeningProtocol='dreamecho.initial_opening.v1' as const;
export type InitialOpeningText=Extract<InitialOpeningCue,{type:'narration'|'action'|'dialogue'}>;
export type InitialOpeningSnapshot=Readonly<{elapsedMs:number;appliedCueIds:ReadonlyArray<string>;ended:boolean;sceneId:string|null;text:InitialOpeningText|null;expressions:Readonly<Record<string,ExpressionCue>>;gestures:Readonly<Record<string,GestureCue>>}>;
type MutableSnapshot={-readonly[K in keyof InitialOpeningSnapshot]:InitialOpeningSnapshot[K]};

/** A display-only score. This class has no command/decision/network port. */
export class InitialOpeningPlayback {
  #plan:InitialOpeningPlan|null;#now:()=>number;#expiresAt:number;#state:MutableSnapshot;#index=0;
  constructor(plan:InitialOpeningPlan,capabilities:ClientCapabilities,admission:CompatibilityAdmission,expiresAt:number,now:()=>number=Date.now){
    if(plan.openingProtocol!==initialOpeningProtocol||plan.schemaVersion!=='1'||plan.initialWorldRevision!==0||plan.knowledgeBasis!=='existing_initial_entry'||admission.status==='upgrade_required'||!Number.isFinite(expiresAt)||expiresAt<=now()||expiresAt>Date.parse(admission.expiresAt))throw Error('Opening display is not currently admitted');
    const requirements=plan.compatibilityRequirements;
    if(capabilities.protocolVersion!==requirements.minReaderProtocol||!capabilities.presentationSchemaVersions.includes('1')||admission.presentationSchemaVersion!=='1'||admission.clientKind!==capabilities.clientKind||admission.admittedMinReaderProtocol!==requirements.minReaderProtocol||admission.decisionSemantics!==requirements.decisionSemantics||admission.approvedFallbackSemanticIdentity!==requirements.approvedFallbackSemanticIdentity||!capabilities.supportedFallbackSemanticIdentities.includes(requirements.approvedFallbackSemanticIdentity)||!capabilities.renderers.includes(admission.selectedRenderer)||plan.assetManifest.assets.length!==0||plan.assetManifest.manifestVersion!==plan.assetManifestVersion)throw Error('Opening capability or manifest mismatch');
    for(const kind of ['scene','dialogue','expression','gesture'] as const)if(!requirements.requiredCueKinds.includes(kind)||!capabilities.supportedCueKinds.includes(kind)||!admission.selectedCueKinds.includes(kind))throw Error('Opening renderer is unsupported');
    const roster=new Set(staticStageRoster(plan.audience));const ids=new Set<string>();let offset=-1;
    if(!plan.orderedCues.length||plan.orderedCues.length>258)throw Error('Opening score exceeds its budget');
    for(const [index,cue] of plan.orderedCues.entries()){
      if(!/^de_cue_[0-9a-hjkmnp-tv-z]{26}$/.test(cue.cueId)||ids.has(cue.cueId)||cue.sequence!==index||!Number.isSafeInteger(cue.startOffsetMs)||cue.startOffsetMs<offset||cue.startOffsetMs<0||cue.startOffsetMs>86400000||!Number.isSafeInteger(cue.durationMs)||cue.durationMs<0||cue.durationMs>3000)throw Error('Opening score sequence mismatch');
      ids.add(cue.cueId);offset=cue.startOffsetMs;
      if(cue.type==='scene'){if(index!==0||cue.sceneId!==plan.audience.sceneId)throw Error('Opening initial scene mismatch');}
      else if(cue.type==='expression'||cue.type==='gesture'){validateStaticDirection(cue);if(!roster.has(cue.characterId))throw Error('Opening stage actor is absent');}
      else if(cue.type==='dialogue'){if(!roster.has(cue.speakerCharacterId))throw Error('Opening speaker is absent');}
      else if(cue.type==='action'){if(!roster.has(cue.characterId))throw Error('Opening action actor is absent');}
      else if(cue.type!=='narration')throw Error('Unsupported opening cue');
    }
    this.#plan=structuredClone(plan);this.#expiresAt=expiresAt;this.#now=now;this.#state=this.#empty();
  }
  #empty():MutableSnapshot{return {elapsedMs:0,appliedCueIds:[],ended:false,sceneId:null,text:null,expressions:{},gestures:{}};}
  #active():InitialOpeningPlan{if(!this.#plan)throw Error('Opening display is disposed');if(this.#now()>=this.#expiresAt){this.dispose();throw Error('Opening display authorization expired');}return this.#plan;}
  get snapshot():InitialOpeningSnapshot{this.#active();return structuredClone(this.#state);}
  advance(deltaMs:number):InitialOpeningSnapshot{if(!Number.isFinite(deltaMs)||deltaMs<0)throw Error('Invalid opening playback time');return this.#play(this.#state.elapsedMs+deltaMs);}
  skip():InitialOpeningSnapshot{return this.#play(Infinity);}
  replay():InitialOpeningSnapshot{this.#active();this.#index=0;this.#state=this.#empty();return this.advance(0);}
  dispose():void{this.#plan=null;this.#state=this.#empty();this.#index=0;}
  #play(target:number):InitialOpeningSnapshot{
    const plan=this.#active();
    while(this.#index<plan.orderedCues.length){const cue=plan.orderedCues[this.#index]!;if(cue.startOffsetMs>target)break;this.#index++;this.#state.elapsedMs=cue.startOffsetMs;this.#state.appliedCueIds=[...this.#state.appliedCueIds,cue.cueId];
      switch(cue.type){case 'scene':this.#state.sceneId=cue.sceneId;break;case 'expression':this.#state.expressions={...this.#state.expressions,[cue.characterId]:cue};break;case 'gesture':this.#state.gestures={...this.#state.gestures,[cue.characterId]:cue};break;case 'narration':case 'action':case 'dialogue':this.#state.text=cue;break;}
    }
    const last=plan.orderedCues.at(-1)!;this.#state.elapsedMs=Math.min(target,Math.max(last.startOffsetMs,this.#state.elapsedMs));this.#state.ended=this.#index===plan.orderedCues.length;return this.snapshot;
  }
}
