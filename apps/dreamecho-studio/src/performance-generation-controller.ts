import {SessionManager,type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type * as Wire from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {ApiError,newId} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson,jsonFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {decodeCustomerPerformanceAccountState} from '../../../packages/dreamecho-ui/src/performance-accounts.ts';
import {validatePerformanceRetailQuoteRequest,validatePerformanceRetailQuoteOriginalQuery,authoringPerformanceRetailQuoteCreateFingerprint,decodePerformanceRetailQuoteWrite,decodePerformanceRetailQuoteOriginal,type PerformanceQuoteApi} from '../../../packages/dreamecho-ui/src/performance-quotes.ts';
import {authoringPerformanceOperationFingerprint,decodePerformanceAdmissionWrite,decodePerformanceAdmissionOriginal,validatePerformanceAdmissionOriginalQuery,decodePerformanceOperationState,decodePerformanceTerminalOriginal,decodePerformanceAuthorResultBody,decodePerformanceGenerationReadiness,decodePerformanceAuthorWallet,validatePerformanceCancellationRequest,performanceCancellationFingerprint,decodePerformanceCancellationWrite,decodePerformanceCancellationOriginal,parsePerformanceGenerationJson,type PerformanceGenerationApi,type PerformanceGenerationOperationProof} from '../../../packages/dreamecho-ui/src/performance-generations.ts';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';
import {validateDraftDefinition} from '../../../packages/dreamecho-ui/src/content-drafts.ts';
import type {CharacterLibrary} from './character-library.ts';
import type {DraftSnapshots} from './draft-snapshots.ts';
import {validatePerformanceCancellationOriginalQuery} from '../../../packages/dreamecho-ui/src/performance-generations.ts';
import{generationAdoptionFingerprint,validateGenerationAdoptionRequest,validateGenerationAdoptionQuery,decodeGenerationAdoption,type GenerationAdoptionApi}from '../../../packages/dreamecho-ui/src/generation-adoption.ts';

import {assertAuthorCapabilityConsent,validateAuthorCapabilityConsent,type AuthorCapabilityConsent,type AuthorCapabilityQuoteApi} from '../../../packages/dreamecho-ui/src/author-capability-quotes.ts';

export type GenerationField='publicDescription'|'tags'|'synopsis';
export type GenerationTarget=Readonly<{identity:string;field:GenerationField;selection:number;edit:number;bodyEpoch:number;retirement:number;value:unknown;baseline:unknown;definition:unknown;sourceLocale:string|null;blocked:boolean}>;
export interface GenerationEditorPort{readonly field:GenerationField;capture():GenerationTarget|null;canApply?(value:unknown,expected:GenerationTarget):boolean;apply(value:unknown,expected:GenerationTarget):boolean;loadAdopted?(metadata:Wire.GenerationAdoptionTargetV1,expected:GenerationTarget):Promise<boolean>;}
type Phase='idle'|'quoting'|'quoted'|'quote_unknown'|'accepting'|'unknown'|'accepted'|'complete'|'cancel_unknown'|'forbidden'|'disposed';
export type GenerationMessage='idle'|'loading'|'ready'|'unavailable'|'invalid'|'changed'|'quoting'|'quoted'|'accepting'|'unknown'|'notLocated'|'accepted'|'pending'|'complete'|'bodyReady'|'bodyUnavailable'|'erased'|'cancelUnknown'|'cancelled'|'alreadyTerminal'|'rejected'|'applied'|'applyBlocked'|'forbidden'|'disposed';
export type PerformanceGenerationState=Readonly<{
  procurement:AuthorCapabilityConsent;
  phase:Phase;message:GenerationMessage;reading:boolean;instruction:string;locale:string;offerKey:string;maxOutputTokens:string;maxTags:string;manual:string;confirmed:boolean;
  account:Wire.CustomerPerformanceAccountStateV1|null;readiness:Wire.PerformanceGenerationReadinessV1|null;wallet:Wire.PerformanceAuthorWalletV1|null;
  quote:Wire.PerformanceRetailQuoteV1|null;quoteOriginal:Wire.PerformanceRetailQuoteOriginalReadQueryV1|null;
  original:Wire.PerformanceAdmissionOriginalReadQueryV1|null;admission:Wire.PerformanceAdmissionV1|null;receipt:Wire.PerformanceAdmissionReceiptV1|null;
  current:Wire.PerformanceOperationStateV1|null;terminal:Wire.PerformanceTerminalV1|null;candidate:Wire.PerformanceAuthorResultBodyV1|null;
  cancelOriginal:Wire.PerformanceCancellationOriginalReadQueryV1|null;
  adoptionStatus:'idle'|'saving'|'unknown'|'saved'|'rejected';adoptionOriginal:Wire.GenerationAdoptionOriginalQueryV1|null;adoptionReceipt:Wire.GenerationAdoptionReceiptV1|null;
}>;
type Api=PerformanceGenerationApi&Pick<PerformanceQuoteApi,'getAuthoringPerformanceAccountState'|'createAuthoringPerformanceRetailQuote'|'readOriginalAuthoringPerformanceRetailQuote'>&Partial<GenerationAdoptionApi>&Partial<AuthorCapabilityQuoteApi>;
type Patch={-readonly[K in keyof PerformanceGenerationState]?:PerformanceGenerationState[K]};
type QuoteFrame={procurement?:AuthorCapabilityConsent;query:Wire.PerformanceRetailQuoteOriginalReadQueryV1;request:Wire.CreatePerformanceRetailQuoteRequest|null;input:Wire.PerformanceAuthorInputV1|null;target:GenerationTarget|null;version:number};
type WriteFrame={query:Wire.PerformanceAdmissionOriginalReadQueryV1;request:Wire.CreateAuthoringPerformanceOperationRequestV1|null;quote:Wire.PerformanceRetailQuoteV1;target:GenerationTarget|null;inspectOnlyRecovery?:boolean};
type CancelFrame={query:Wire.PerformanceCancellationOriginalReadQueryV1;request:Wire.RequestAuthoringPerformanceCancellationV1|null};
type AdoptionFrame={target:GenerationTarget;query:Wire.GenerationAdoptionOriginalQueryV1|null;request:Wire.GenerationAdoptionRequestV1|null;reviewed:Wire.PerformanceAuthorResultBodyV1|null};
export type PerformanceGenerationRecoveryBundle=Readonly<{version:'1';admissionQuery:Wire.PerformanceAdmissionOriginalReadQueryV1;cancellationQuery:Wire.PerformanceCancellationOriginalReadQueryV1}>;
function recoveryBundle(value:unknown):PerformanceGenerationRecoveryBundle{
  if(value===null||typeof value!=='object'||Array.isArray(value)||Object.keys(value).sort().join(',')!=='admissionQuery,cancellationQuery,version')throw Error('Invalid recovery bundle');
  const item=value as Record<string,unknown>;
  if(item.version!=='1')throw Error('Unsupported recovery bundle');
  const admissionQuery=validatePerformanceAdmissionOriginalQuery(item.admissionQuery),cancellationQuery=validatePerformanceCancellationOriginalQuery(item.cancellationQuery);
  if(admissionQuery.ownerScopeHash!==cancellationQuery.ownerScopeHash)throw Error('Recovery owner differs');
  return frozen({version:'1',admissionQuery,cancellationQuery});
}
function frozen<T>(value:T):T{const copy=structuredClone(value);const freeze=(item:unknown)=>{if(item&&typeof item==='object'){Object.freeze(item);Object.values(item).forEach(freeze);}};freeze(copy);return copy;}
function same(a:unknown,b:unknown):boolean{return canonicalJson(a)===canonicalJson(b);}
function summary(value:GenerationTarget|null):GenerationTarget|null{return value===null?null:frozen({...value,definition:null});}
function initial():PerformanceGenerationState{return {procurement:{allowBackup:false,allowUncertainPrimaryBackup:false,maxGenerationCalls:1,maxReadOnlyPollCalls:0},phase:'idle',message:'idle',reading:false,instruction:'',locale:'',offerKey:'',maxOutputTokens:'1024',maxTags:'16',manual:'',confirmed:false,account:null,readiness:null,wallet:null,quote:null,quoteOriginal:null,original:null,admission:null,receipt:null,current:null,terminal:null,candidate:null,cancelOriginal:null,adoptionStatus:'idle',adoptionOriginal:null,adoptionReceipt:null};}

/** Actual AUTHOR commands and local one-field application are separate explicit actions. */
export class PerformanceGenerationController{
  #adoptionFrame:AdoptionFrame|null=null;
  #session:SessionManager;#api:Api;#port:GenerationEditorPort;#newKey:()=>string;#now:()=>number;
  #binding:SessionBinding|null=null;#release:(()=>void)|undefined;#listeners=new Set<()=>void>();
  #state:PerformanceGenerationState=frozen(initial());#version=0;#read=0;#observed:GenerationTarget|null=null;
  #quoteFrame:QuoteFrame|null=null;#frame:WriteFrame|null=null;#cancelFrame:CancelFrame|null=null;#scope:string|null=null;
  #draftKeys=new Map<string,string>();#retired=new Set<string>();
  constructor(session:SessionManager,api:Api,port:GenerationEditorPort,options:Readonly<{newKey?:()=>string;now?:()=>number}>={}){this.#session=session;this.#api=api;this.#port=port;this.#newKey=options.newKey??(()=>newId('idempotency'));this.#now=options.now??Date.now;try{this.#capture();}catch{/* No disconnected authority. */}this.observeTarget();}
  get state():PerformanceGenerationState{return this.#state;}
  get inspectOnlyRecovery():boolean{return this.#frame?.inspectOnlyRecovery===true;}
  get recoveryBundle():PerformanceGenerationRecoveryBundle|null{const {original,cancelOriginal}=this.#state;return original&&cancelOriginal?recoveryBundle({version:'1',admissionQuery:original,cancellationQuery:cancelOriginal}):null;}
  get field():GenerationField{return this.#port.field;}
  get hasSavedBaseline():boolean{return this.#target()?.baseline!=null;}
  get capability():'ugc_text'|'ugc_tags'{return this.field==='tags'?'ugc_tags':'ugc_text';}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  #set(patch:Patch):void{this.#state=frozen({...this.#state,...patch});for(const listener of [...this.#listeners])listener();}
  #capture():SessionBinding{if(['disposed','forbidden'].includes(this.#state.phase))throw Error('Unavailable generation workbench');const binding=this.#session.capture();if(!this.#binding){this.#binding=binding;this.#release=this.#session.trackDisposal(binding,()=>this.dispose());}this.#session.assertCurrent(this.#binding);return binding;}
  #current(binding:SessionBinding):boolean{try{this.#session.assertCurrent(binding);return binding===this.#binding&&!['disposed','forbidden'].includes(this.#state.phase);}catch{return false;}}
  #target():GenerationTarget|null{try{return this.#port.capture();}catch{return null;}}
  #sameTarget(target:GenerationTarget|null):boolean{return target!==null&&same(summary(this.#target()),target);}
  #busy():boolean{return this.#state.adoptionStatus==='saving'||this.#state.reading||['quoting','accepting','disposed','forbidden'].includes(this.#state.phase);}
  get productionSelected():boolean{const v=this.#state.readiness?.body.capabilities.find(v=>v.capability===this.capability)?.eligibleOffers.find(v=>v.offerKey===this.#state.offerKey)?.availability;return v?.available===true&&v.executionKind==='production';}
  get canEditProcurement():boolean{return !this.#busy()&&this.#frame===null&&!['quote_unknown','unknown','cancel_unknown','accepted','complete'].includes(this.#state.phase);}
  editProcurement(value:AuthorCapabilityConsent):boolean{if(!this.canEditProcurement)return false;let procurement:AuthorCapabilityConsent;try{procurement=validateAuthorCapabilityConsent(value);}catch{return false;}if(same(procurement,this.#state.procurement))return true;this.#version++;this.#quoteFrame=null;this.#set({procurement,confirmed:false,quote:null,quoteOriginal:null,phase:'idle',message:'changed'});return true;}
  get selectedAvailable():boolean{
    const {account,readiness,offerKey}=this.#state;
    if(!account||!readiness||account.body.catalog.definition.kind!=='configured'||readiness.body.ownerScopeHash!==account.body.ownerScopeHash||readiness.body.catalogTag!==account.body.catalog.etag||readiness.body.entitlementRevision!==account.body.entitlementRevision||readiness.body.preferenceTag!==account.body.preferences.metadata.etag)return false;
    const offer=account.body.catalog.definition.offers.find(value=>value.capability===this.capability&&value.key===offerKey);
    const status=readiness.body.capabilities.find(value=>value.capability===this.capability)?.eligibleOffers.find(value=>value.offerKey===offerKey);
    return !!offer&&status?.availability.available===true;
  }
  #validDraft(target:GenerationTarget):boolean{
    const instruction=this.#state.instruction,locale=this.#locale(target);
    if(instruction.length>131072||[...instruction].length<1||[...instruction].length>65536||locale.length>35||!/^[a-z]{2,3}(-[A-Z][a-z]{3})?(-([A-Z]{2}|[0-9]{3}))?$(?![\s\S])/.test(locale))return false;
    try{this.#parameters();return new TextEncoder().encode(canonicalJson({kind:'author_instruction',instruction,referenceSources:[]})).length<=262144;}catch{return false;}
  }
  get canQuote():boolean{const target=this.#target();return !this.#busy()&&!['quote_unknown','unknown','cancel_unknown','accepted'].includes(this.#state.phase)&&this.#frame===null&&!!target&&target.baseline!==null&&!target.blocked&&this.selectedAvailable&&this.#validDraft(target);}
  #locale(target:GenerationTarget):string{return this.field==='synopsis'?target.sourceLocale??'':this.#state.locale;}
  #reviewCurrent():boolean{const {quote}=this.#state,frame=this.#quoteFrame;return !!quote&&!!frame?.input&&frame.target?.baseline!=null&&frame.version===this.#version&&this.#sameTarget(frame.target)&&!this.#target()?.blocked&&this.selectedAvailable&&Number.isFinite(this.#now())&&this.#now()<Date.parse(quote.metadata.expiresAt)&&this.#frame===null;}
  get canAccept():boolean{return !this.#busy()&&this.#state.phase==='quoted'&&this.#state.confirmed&&this.#reviewCurrent();}
  get canApply():boolean{const candidate=this.#state.candidate,target=this.#frame?.target;if(this.#busy()||!candidate||!target||!this.#sameTarget(target)||this.#target()?.blocked||this.#retired.has(candidate.result.contentHash))return false;return this.#port.canApply?.(candidate.payload.kind==='text'?candidate.payload.text:candidate.payload.tags,target)??true;}
  get canNewRequest():boolean{return !this.#busy()&&this.#state.adoptionStatus!=='unknown'&&!['quote_unknown','unknown','cancel_unknown','accepted'].includes(this.#state.phase);}
  get canInspect():boolean{return !this.#busy()&&!!this.#state.admission&&!['unknown','cancel_unknown'].includes(this.#state.phase);}
  get canReadBody():boolean{return this.canInspect&&this.#state.terminal?.body.kind==='committed'&&!this.#retired.has(this.#state.terminal.body.result.contentHash);}
  get canCancel():boolean{return this.canInspect&&!this.#state.terminal&&!!this.#state.current&&['accepted','running'].includes(this.#state.current.body.status);}
  edit(field:'instruction'|'locale'|'offerKey'|'maxOutputTokens'|'maxTags'|'manual',value:string):boolean{
    if(['disposed','forbidden'].includes(this.#state.phase)||typeof value!=='string'||(field==='locale'&&this.field==='synopsis'))return false;
    if(field==='manual'){this.#set({manual:value});return true;}
    if(this.#state[field]===value)return true;this.#version++;
    const patch:Patch={[field]:value,confirmed:false,message:'changed'};
    if(!['quote_unknown','accepting','unknown','cancel_unknown','accepted','complete'].includes(this.#state.phase)){this.#quoteFrame=null;Object.assign(patch,{quote:null,quoteOriginal:null,phase:'idle'});}
    this.#set(patch);return true;
  }
  observeTarget():void{
    if(['disposed','forbidden'].includes(this.#state.phase))return;
    const current=summary(this.#target()),previous=this.#observed;if(same(current,previous))return;
    this.#observed=current;this.#version++;this.#read++;
    const retired=!!previous&&(!current||previous.bodyEpoch!==current.bodyEpoch||previous.retirement!==current.retirement);
    if(retired){if(this.#adoptionFrame){this.#adoptionFrame.request=null;this.#adoptionFrame.reviewed=null;}if(this.#state.candidate)this.#retired.add(this.#state.candidate.result.contentHash);if(this.#state.terminal?.body.kind==='committed')this.#retired.add(this.#state.terminal.body.result.contentHash);if(this.#frame){this.#frame.target=null;this.#frame.request=null;}if(this.#quoteFrame){this.#quoteFrame.target=null;this.#quoteFrame.input=null;}}
    const switched=!!previous&&(!current||previous.identity!==current.identity||previous.selection!==current.selection);
    const keep=['quote_unknown','accepting','unknown','cancel_unknown','accepted','complete'].includes(this.#state.phase);
    if(!keep)this.#quoteFrame=null;
    this.#set({reading:false,confirmed:false,...(!keep?{quote:null,quoteOriginal:null,phase:'idle' as const}:{}),...((retired||switched)?{instruction:''}:{}),...(this.field==='synopsis'?{locale:current?.sourceLocale??''}:switched?{locale:''}:{}),...(retired?{candidate:null}:{}),message:previous?'changed':this.#state.message});
  }
  confirmQuote(value:boolean):boolean{if(this.#state.phase!=='quoted'||!this.#reviewCurrent())return false;this.#set({confirmed:value===true});return true;}
  checkQuoteExpiry():void{if(this.#state.phase==='quoted'&&this.#state.quote&&this.#now()>=Date.parse(this.#state.quote.metadata.expiresAt))this.#set({confirmed:false,message:'changed'});}
  async loadSources():Promise<boolean>{
    if(this.#busy())return false;let binding:SessionBinding;try{binding=this.#capture();}catch{return false;}
    const sequence=++this.#read;this.#set({reading:true,message:'loading',confirmed:false});
    try{
      const pending:Promise<unknown>[]=[];
      for(const call of [()=>this.#api.getAuthoringPerformanceAccountState(),()=>this.#api.getAuthoringPerformanceGenerationReadiness(),()=>this.#api.getAuthoringPerformanceWallet()]){
        if(!this.#current(binding)||sequence!==this.#read)return false;const promise=call();void promise.catch(()=>{});pending.push(promise);
      }
      const results=await Promise.allSettled(pending);if(!this.#current(binding)||sequence!==this.#read)return false;
      for(const result of results)if(result.status==='rejected'&&this.#identityError(result.reason))return false;
      if(results[0]!.status!=='fulfilled'||results[1]!.status!=='fulfilled')throw Error('Required source unavailable');
      const wallet=results[2]!.status==='fulfilled'?decodePerformanceAuthorWallet(results[2]!.value):null;
      const accountPending=decodeCustomerPerformanceAccountState(results[0]!.value,{principalId:binding.principalId});
      const readinessPending=decodePerformanceGenerationReadiness(results[1]!.value,{principalId:binding.principalId});
      const [account,readiness]=await Promise.all([accountPending,readinessPending]);
      if(!this.#current(binding)||sequence!==this.#read)return false;
      if(readiness.body.ownerScopeHash!==account.body.ownerScopeHash||(this.#scope!==null&&this.#scope!==account.body.ownerScopeHash))throw Error('Generation owner changed');
      this.#scope=account.body.ownerScopeHash;
      this.#set({account,readiness,wallet,message:readiness.body.capabilities.some(value=>value.available)?'ready':'unavailable'});return this.#current(binding);
    }catch(error){if(this.#current(binding)&&sequence===this.#read&&!this.#identityError(error))this.#set({account:null,readiness:null,wallet:null,message:'unavailable'});return false;}
    finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  #parameters():Wire.PerformanceTextParametersV1|Wire.PerformanceTagParametersV1{
    const parse=(value:string,max:number)=>{if(!/^[1-9][0-9]{0,4}$/.test(value)||Number(value)>max)throw Error('Invalid parameter');return Number(value);};
    return this.capability==='ugc_text'?{kind:'text',maxOutputTokens:parse(this.#state.maxOutputTokens,32768)}:{kind:'tags',maxTags:parse(this.#state.maxTags,16),maxTagCharacters:40,maxOutputTokens:parse(this.#state.maxOutputTokens,4096)};
  }
  async quote():Promise<boolean>{
    if(!this.canQuote)return false;const binding=this.#capture(),target=this.#target()!,captured=summary(target)!,version=this.#version,sequence=++this.#read;
    let parameters:Wire.PerformanceTextParametersV1|Wire.PerformanceTagParametersV1;try{parameters=this.#parameters();}catch{this.#set({message:'invalid'});return false;}
    const input=frozen({kind:'author_instruction',instruction:this.#state.instruction,referenceSources:[]} as const),account=this.#state.account!,offerKey=this.#state.offerKey,locale=this.#locale(target);
    this.#set({phase:'quoting',message:'quoting',quote:null,confirmed:false});
    let frame:QuoteFrame|null=null;
    try{
      if(!this.#current(binding)||sequence!==this.#read||version!==this.#version||!this.#sameTarget(captured))return false;
      let editorDraftKey=this.#draftKeys.get(target.identity);if(!editorDraftKey){editorDraftKey=newId('idempotency');this.#draftKeys.set(target.identity,editorDraftKey);}
      const baseline=target.baseline as Record<string,unknown>|null;
      if(!baseline)throw Error('Save this target before requesting generation');
      const editor:Wire.PerformanceEditorTargetV1=this.field==='synopsis'?{kind:'world_draft',packageId:String(baseline.packageId),revision:Number(baseline.revision),contentHash:String(baseline.contentHash),editorDraftKey,editGeneration:target.edit}:{kind:'character_asset',characterAssetId:String(baseline.characterAssetId),revision:Number(baseline.revision),contentHash:String(baseline.contentHash),editorDraftKey,editGeneration:target.edit};
      const request=frozen(validatePerformanceRetailQuoteRequest({ownerScopeHash:account.body.ownerScopeHash,catalogTag:account.body.catalog.etag,preferenceTag:account.body.preferences.metadata.etag,entitlementRevision:account.body.entitlementRevision,task:{purpose:{kind:'account_generation',editor,locale},selection:{capability:this.capability,modeKey:null,offerKey},quantity:1,inputHash:await jsonFingerprint(input),inputCanonicalBytes:new TextEncoder().encode(canonicalJson(input)).length,parameters}},'AUTHOR'));
      const fingerprint=await authoringPerformanceRetailQuoteCreateFingerprint(request);
      if(!this.#current(binding)||sequence!==this.#read||version!==this.#version||!this.#sameTarget(captured))return false;
      const query=frozen(validatePerformanceRetailQuoteOriginalQuery({operationType:'authoring_performance_quote.create',targetId:'authoring-performance-quotes',ownerScopeHash:request.ownerScopeHash,idempotencyKey:this.#newKey(),requestFingerprint:fingerprint},'AUTHOR'));
      const procurement=this.productionSelected?frozen(validateAuthorCapabilityConsent(this.#state.procurement)):undefined;
      if(procurement&&!this.#api.createAuthorCapabilityQuote)throw new ApiError('rejected','Production generation is unavailable.',503);
      frame={query,request,input,target:captured,version,...(procurement?{procurement}:{})};this.#quoteFrame=frame;this.#set({quoteOriginal:query});
      if(!this.#current(binding)||sequence!==this.#read||this.#quoteFrame!==frame||version!==this.#version||!this.#sameTarget(captured))return false;
      const raw=procurement?(await this.#api.createAuthorCapabilityQuote!({schemaVersion:'2',request:request as Wire.AuthorCapabilityQuoteRequestV2['request'],procurement},query.idempotencyKey)).quote:await this.#api.createAuthoringPerformanceRetailQuote(request,query.idempotencyKey);
      const result=await decodePerformanceRetailQuoteWrite(raw,{...query,request});
      if(procurement)assertAuthorCapabilityConsent(result.quote,procurement);
      if(!this.#current(binding)||sequence!==this.#read||this.#quoteFrame!==frame)return false;
      this.#set({phase:'quoted',quote:result.quote,message:'quoted',confirmed:false});return true;
    }catch(error){if(this.#current(binding)&&sequence===this.#read&&(frame?this.#quoteFrame===frame:version===this.#version)&&!this.#identityError(error)){if(frame&&!this.#knownRejection(error))this.#set({phase:'quote_unknown',message:'unknown'});else{this.#quoteFrame=null;this.#set({phase:'idle',quote:null,quoteOriginal:null,message:'rejected'});}}return false;}
    finally{if(this.#current(binding)&&sequence===this.#read&&(frame?this.#quoteFrame===frame:version===this.#version)&&this.#state.phase==='quoting'){this.#quoteFrame=null;this.#set({phase:'idle',quoteOriginal:null,message:'changed'});}}
  }
  async recoverQuote(value?:Wire.PerformanceRetailQuoteOriginalReadQueryV1):Promise<boolean>{
    if(this.#busy()||this.#frame)return false;let query:Wire.PerformanceRetailQuoteOriginalReadQueryV1,binding:SessionBinding;
    try{query=validatePerformanceRetailQuoteOriginalQuery(value??this.#state.quoteOriginal,'AUTHOR');if(this.#scope&&query.ownerScopeHash!==this.#scope)return false;if(this.#state.phase==='quote_unknown'&&!same(query,this.#state.quoteOriginal))return false;binding=this.#capture();}catch{return false;}
    const sequence=++this.#read,frame=this.#quoteFrame;this.#set({reading:true,message:'loading'});
    try{if(!this.#current(binding)||sequence!==this.#read)return false;const result=await decodePerformanceRetailQuoteOriginal(await this.#api.readOriginalAuthoringPerformanceRetailQuote(query),query,'AUTHOR');if(!this.#current(binding)||sequence!==this.#read)return false;
      if(result.kind==='not_located'){this.#set({message:'notLocated'});return false;}
      if(frame&&same(frame.query,query)&&frame.request){await decodePerformanceRetailQuoteWrite(result,{...query,request:frame.request});if(frame.procurement)assertAuthorCapabilityConsent(result.quote,frame.procurement);}
      if(!this.#current(binding)||sequence!==this.#read)return false;if(this.#state.quote&&same(query,this.#state.quoteOriginal)&&!same(result.quote,this.#state.quote))throw Error('Immutable quote changed');this.#quoteFrame=frame&&same(frame.query,query)?frame:{query,request:null,input:null,target:null,version:-1};this.#set({quoteOriginal:query,quote:result.quote,phase:'quoted',confirmed:false,message:'quoted'});return true;
    }catch(error){if(this.#current(binding)&&!this.#identityError(error))this.#set({message:'unknown'});return false;}finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  async accept():Promise<boolean>{
    if(!this.canAccept)return false;const binding=this.#capture(),quote=this.#state.quote!,quoted=this.#quoteFrame!,version=this.#version,input=quoted.input!;
    // Latch before the first digest await: a second click must not mint another
    // original key while this exact reviewed input is being prepared.
    this.#set({phase:'accepting',message:'accepting',confirmed:false});let frame:WriteFrame|null=null;
    try{
      const key=this.#newKey();
      const request=frozen({ownerScopeHash:quote.terms.ownerScopeHash,acceptance:{kind:'performance_quote',quoteId:quote.metadata.quoteId,quoteTag:quote.metadata.etag,priceVersion:quote.terms.price.priceVersion,taskHash:await jsonFingerprint(quote.terms.task)},input} as Wire.CreateAuthoringPerformanceOperationRequestV1);
      if(!this.#current(binding)||version!==this.#version||!this.#reviewCurrent())return false;
      const fingerprint=await authoringPerformanceOperationFingerprint(request,quote);
      if(!this.#current(binding)||version!==this.#version||!this.#sameTarget(quoted.target))return false;
      const query=frozen(validatePerformanceAdmissionOriginalQuery({operationType:'authoring_performance_operation.create',targetId:'authoring-performance-operations',ownerScopeHash:request.ownerScopeHash,idempotencyKey:key,requestFingerprint:fingerprint}));
      frame={query,request,quote,target:quoted.target};this.#frame=frame;this.#set({original:query,admission:null,receipt:null,current:null,terminal:null,candidate:null,cancelOriginal:null});
      if(!this.#current(binding)||this.#frame!==frame||version!==this.#version||!this.#sameTarget(quoted.target)){if(this.#frame===frame){this.#frame=null;this.#set({original:null});}return false;}
      const result=await decodePerformanceAdmissionWrite(await this.#api.createAuthoringPerformanceOperation(request,query.idempotencyKey,quote),{...query,request,quote});
      if(!this.#current(binding)||this.#frame!==frame)return false;this.#install(result,query);frame.request=null;return true;
    }catch(error){if(this.#current(binding)&&!this.#identityError(error)){if(frame&&!this.#knownRejection(error))this.#set({phase:'unknown',message:'unknown'});else{this.#frame=null;this.#quoteFrame=null;this.#set({phase:'idle',original:null,quote:null,quoteOriginal:null,message:'rejected'});}}return false;}
    finally{if(this.#current(binding)&&this.#state.phase==='accepting'){this.#frame=null;this.#set({phase:'idle',original:null,message:'changed'});}}
  }
  #install(result:Wire.PerformanceAdmissionWriteResultV1,query:Wire.PerformanceAdmissionOriginalReadQueryV1):void{
    if(this.#scope&&this.#scope!==result.admission.body.ownerScopeHash)throw Error('Owner mismatch');
    if(this.#state.admission&&same(this.#state.original,query)&&!same(this.#state.admission,result.admission))throw Error('Original changed');
    if(this.#quoteFrame){this.#quoteFrame.input=null;this.#quoteFrame.target=null;}
    if(this.#frame&&same(this.#frame.query,query))this.#frame.request=null;
    this.#scope=result.admission.body.ownerScopeHash;this.#set({original:query,admission:result.admission,receipt:result.receipt,phase:'accepted',message:'accepted',confirmed:false});
  }
  async recover(value?:Wire.PerformanceAdmissionOriginalReadQueryV1):Promise<boolean>{
    if(this.#busy()||this.#state.phase==='cancel_unknown')return false;let query:Wire.PerformanceAdmissionOriginalReadQueryV1,binding:SessionBinding;
    try{query=validatePerformanceAdmissionOriginalQuery(value??this.#state.original);if(this.#scope&&query.ownerScopeHash!==this.#scope)return false;if(this.#state.phase==='unknown'&&!same(query,this.#state.original))return false;binding=this.#capture();}catch{return false;}
    const frame=this.#frame,sequence=++this.#read,manual=!same(query,this.#state.original);this.#set({reading:true,message:'loading'});
    try{if(!this.#current(binding)||sequence!==this.#read)return false;const result=await decodePerformanceAdmissionOriginal(await this.#api.readOriginalAuthoringPerformanceOperation(query),query);if(!this.#current(binding)||sequence!==this.#read)return false;
      if(result.kind==='not_located'){this.#set({message:'notLocated'});return false;}
      const verified=frame&&same(frame.query,query)?await decodePerformanceAdmissionWrite(result.original,{...query,...(frame.request?{request:frame.request}:{}),quote:frame.quote}):result.original;
      if(!this.#current(binding)||sequence!==this.#read)return false;
      if(manual){
        const manualFrame:WriteFrame={query,request:null,quote:verified.admission.body.quote,target:null,inspectOnlyRecovery:true};this.#frame=manualFrame;
        this.#set({original:query,admission:null,receipt:null,current:null,terminal:null,candidate:null,cancelOriginal:null});
        if(!this.#current(binding)||sequence!==this.#read||this.#frame!==manualFrame||!same(this.#state.original,query))return false;
      }
      this.#install(verified,query);return true;
    }catch(error){if(this.#current(binding)&&!this.#identityError(error))this.#set({message:'unknown'});return false;}finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  #proof():PerformanceGenerationOperationProof{if(!this.#state.admission)throw Error('Admission required');return frozen({admission:this.#state.admission,...(this.#state.terminal?{terminal:this.#state.terminal}:{})});}
  async readCurrent():Promise<boolean>{return this.#inspect('current');}
  async readTerminal():Promise<boolean>{return this.#inspect('terminal');}
  async readBody():Promise<boolean>{return this.#inspect('body');}
  async #inspect(kind:'current'|'terminal'|'body'):Promise<boolean>{
    if(!this.canInspect||!this.#state.admission||(kind==='body'&&this.#state.terminal?.body.kind!=='committed'))return false;
    const binding=this.#capture(),proof=this.#proof(),admission=proof.admission,sequence=++this.#read,target=summary(this.#target());
    if(kind==='body'&&proof.terminal?.body.kind==='committed'&&this.#retired.has(proof.terminal.body.result.contentHash))return false;
    this.#set({reading:true,message:'loading'});
    try{
      if(!this.#current(binding)||sequence!==this.#read)return false;
      if(kind==='current'){
        const current=await decodePerformanceOperationState(await this.#api.getAuthoringPerformanceOperationState(admission.body.operationId,proof),admission.body.operationId,proof);
        if(!this.#current(binding)||sequence!==this.#read)return false;if(this.#state.terminal&&!same(current.body.terminal,this.#state.terminal))throw Error('Terminal changed');this.#set({current,...(current.body.terminal?{terminal:current.body.terminal,phase:'complete' as const}:{}),message:current.body.terminal?'complete':'pending'});
      }else if(kind==='terminal'){
        const query:Wire.PerformanceTerminalOriginalReadQueryV1={ownerScopeHash:admission.body.ownerScopeHash,operationId:admission.body.operationId,admissionContentHash:admission.metadata.contentHash,admissionRequestFingerprint:this.#state.receipt!.requestFingerprint};
        const result=await decodePerformanceTerminalOriginal(await this.#api.readOriginalAuthoringPerformanceTerminal(query,proof),query,proof);
        if(!this.#current(binding)||sequence!==this.#read)return false;if(result.kind!=='located'){this.#set({message:'pending'});return false;}if(this.#state.terminal&&!same(result.terminal,this.#state.terminal))throw Error('Terminal changed');this.#set({terminal:result.terminal,phase:'complete',message:result.terminal.body.kind==='aborted'?'cancelled':'complete'});
      }else{
        const terminal=proof.terminal!;if(terminal.body.kind!=='committed')return false;
        const query:Wire.PerformanceAuthorResultBodyReadQueryV1={ownerScopeHash:admission.body.ownerScopeHash,operationId:admission.body.operationId,admissionContentHash:admission.metadata.contentHash,terminalContentHash:terminal.metadata.contentHash,resultId:terminal.body.result.resultId,resultContentHash:terminal.body.result.contentHash};
        const candidate=await decodePerformanceAuthorResultBody(await this.#api.readAuthoringPerformanceResultBody(query,proof),query,proof);
        if(!this.#current(binding)||sequence!==this.#read||!same(target,summary(this.#target()))||this.#retired.has(candidate.result.contentHash))return false;
        this.#set({candidate,message:'bodyReady'});
      }
      return this.#current(binding);
    }catch(error){if(this.#current(binding)&&sequence===this.#read&&!this.#identityError(error)){if(error instanceof ApiError&&error.status===410){if(this.#adoptionFrame){this.#adoptionFrame.request=null;this.#adoptionFrame.reviewed=null;}if(proof.terminal?.body.kind==='committed')this.#retired.add(proof.terminal.body.result.contentHash);if(this.#frame){this.#frame.request=null;this.#frame.target=null;}if(this.#quoteFrame){this.#quoteFrame.input=null;this.#quoteFrame.target=null;}this.#set({candidate:null,instruction:'',message:'erased'});}else this.#set({...(kind==='body'?{candidate:null}:{}),message:'bodyUnavailable'});}return false;}
    finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  async cancel():Promise<boolean>{
    if(!this.canCancel)return false;const binding=this.#capture(),proof=this.#proof(),admission=proof.admission;
    const request=validatePerformanceCancellationRequest({ownerScopeHash:admission.body.ownerScopeHash,admissionContentHash:admission.metadata.contentHash,expectedControlVersion:this.#state.current!.body.controlVersion,reason:'user_requested'});
    const sequence=++this.#read;this.#set({reading:true,message:'loading'});let frame:CancelFrame|null=null;
    try{
      const fingerprint=await performanceCancellationFingerprint(admission.body.operationId,request);
      if(!this.#current(binding)||sequence!==this.#read)return false;
      const query:Wire.PerformanceCancellationOriginalReadQueryV1={operationType:'authoring_performance_operation.cancel',targetId:admission.body.operationId,ownerScopeHash:request.ownerScopeHash,idempotencyKey:this.#newKey(),requestFingerprint:fingerprint};
      frame={query,request};this.#cancelFrame=frame;this.#set({cancelOriginal:query,phase:'cancel_unknown'});
      if(!this.#current(binding)||sequence!==this.#read||this.#cancelFrame!==frame){if(this.#current(binding)&&this.#cancelFrame===frame){this.#cancelFrame=null;this.#set({phase:'accepted',cancelOriginal:null,message:'changed'});}return false;}
      const result=await decodePerformanceCancellationWrite(await this.#api.requestAuthoringPerformanceCancellation(admission.body.operationId,request,query.idempotencyKey,proof),query,proof,request);
      if(!this.#current(binding)||this.#cancelFrame!==frame)return false;this.#set({terminal:result.decision.body.terminal,phase:'complete',candidate:null,message:result.decision.body.disposition==='aborted'?'cancelled':'alreadyTerminal'});return true;
    }catch(error){if(this.#current(binding)&&!this.#identityError(error)){if(frame&&!this.#knownRejection(error))this.#set({phase:'cancel_unknown',message:'cancelUnknown'});else{this.#cancelFrame=null;this.#set({phase:'accepted',cancelOriginal:null,message:'rejected'});}}return false;}
    finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  async recoverCancel():Promise<boolean>{
    if(this.#busy()||!this.#cancelFrame||!this.#state.admission)return false;const binding=this.#capture(),frame=this.#cancelFrame,proof=this.#proof(),sequence=++this.#read;this.#set({reading:true,message:'loading'});
    try{if(!this.#current(binding)||sequence!==this.#read)return false;const result=await decodePerformanceCancellationOriginal(await this.#api.readOriginalAuthoringPerformanceCancellation(frame.query,proof),frame.query,proof);if(!this.#current(binding)||sequence!==this.#read||this.#cancelFrame!==frame)return false;if(result.kind==='not_located'){this.#set({message:'notLocated'});return false;}this.#set({terminal:result.original.decision.body.terminal,candidate:null,phase:'complete',message:result.original.decision.body.disposition==='aborted'?'cancelled':'alreadyTerminal'});return true;}
    catch(error){if(this.#current(binding)&&!this.#identityError(error))this.#set({message:'cancelUnknown'});return false;}finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  async #recoverBundle(bundle:PerformanceGenerationRecoveryBundle):Promise<boolean>{
    if(this.#busy())return false;
    const query=bundle.admissionQuery,cancelQuery=bundle.cancellationQuery;
    if(this.#scope&&query.ownerScopeHash!==this.#scope)return false;
    if(['unknown','cancel_unknown','accepted'].includes(this.#state.phase)&&this.#state.original&&!same(query,this.#state.original))return false;
    if(this.#state.phase==='cancel_unknown'&&!same(cancelQuery,this.#state.cancelOriginal))return false;
    let binding:SessionBinding;try{binding=this.#capture();}catch{return false;}
    const previousFrame=this.#frame,previousAdmission=this.#state.admission,previousQuery=this.#state.original,previousTerminal=same(this.#state.original,query)?this.#state.terminal:null,sequence=++this.#read;
    this.#set({reading:true,message:'loading'});
    try{
      if(!this.#current(binding)||sequence!==this.#read)return false;
      const original=await decodePerformanceAdmissionOriginal(await this.#api.readOriginalAuthoringPerformanceOperation(query),query);
      if(!this.#current(binding)||sequence!==this.#read)return false;
      if(original.kind==='not_located'){
        if(!previousAdmission){this.#frame=null;this.#cancelFrame=null;this.#set({phase:'unknown',original:query,cancelOriginal:cancelQuery,admission:null,receipt:null,current:null,terminal:null,candidate:null,message:'notLocated'});}else this.#set({message:'notLocated'});
        return false;
      }
      const verified=previousFrame&&same(previousFrame.query,query)?await decodePerformanceAdmissionWrite(original.original,{...query,...(previousFrame.request?{request:previousFrame.request}:{}),quote:previousFrame.quote}):original.original;
      if(!this.#current(binding)||sequence!==this.#read)return false;
      if(cancelQuery.targetId!==verified.admission.body.operationId||cancelQuery.ownerScopeHash!==verified.admission.body.ownerScopeHash||previousAdmission&&same(previousQuery,query)&&!same(previousAdmission,verified.admission))throw Error('Recovery original differs');
      const manualFrame:WriteFrame={query,request:null,quote:verified.admission.body.quote,target:null,inspectOnlyRecovery:true};this.#frame=manualFrame;this.#cancelFrame=null;
      this.#set({phase:'unknown',original:query,admission:null,receipt:null,current:null,terminal:previousTerminal,candidate:null,cancelOriginal:null,confirmed:false});
      if(!this.#current(binding)||sequence!==this.#read||this.#frame!==manualFrame||!same(this.#state.original,query))return false;
      this.#install(verified,query);
      if(!this.#current(binding)||sequence!==this.#read||this.#frame!==manualFrame||!same(this.#state.original,query))return false;
      const frame:CancelFrame={query:cancelQuery,request:null};this.#cancelFrame=frame;
      this.#set({phase:'cancel_unknown',cancelOriginal:cancelQuery,message:'loading'});
      if(!this.#current(binding)||sequence!==this.#read||this.#frame!==manualFrame||this.#cancelFrame!==frame)return false;
      const proof=this.#proof(),result=await decodePerformanceCancellationOriginal(await this.#api.readOriginalAuthoringPerformanceCancellation(cancelQuery,proof),cancelQuery,proof);
      if(!this.#current(binding)||sequence!==this.#read||this.#cancelFrame!==frame)return false;
      if(result.kind==='not_located'){this.#set({message:'notLocated'});return false;}
      this.#set({terminal:result.original.decision.body.terminal,candidate:null,phase:'complete',message:result.original.decision.body.disposition==='aborted'?'cancelled':'alreadyTerminal'});
      return this.#current(binding);
    }catch(error){if(this.#current(binding)&&sequence===this.#read&&!this.#identityError(error)){
      if(this.#cancelFrame)this.#set({phase:'cancel_unknown',message:'cancelUnknown'});
      else this.#set({message:'invalid'});
    }return false;}finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  apply():boolean{
    if(!this.canApply||!this.#frame?.target||!this.#state.candidate)return false;const binding=this.#capture(),candidate=this.#state.candidate.payload;
    if(!this.#port.apply(candidate.kind==='text'?candidate.text:candidate.tags,this.#frame.target)){this.#set({message:'applyBlocked'});return false;}
    if(!this.#current(binding))return false;this.#frame.target=null;this.#observed=summary(this.#target());this.#set({message:'applied'});return true;
  }
  get canAdoptAndSave():boolean{return this.canApply&&!this.inspectOnlyRecovery&&this.#state.adoptionStatus==='idle'&&typeof this.#api.adoptGeneratedContent==='function';}
  async adoptAndSave():Promise<boolean>{
    if(!this.canAdoptAndSave)return false;let binding:SessionBinding;try{binding=this.#capture();}catch{return false;}
    const target=this.#target(),reviewed=this.#state.candidate;if(!target?.baseline||!reviewed)return false;
    const baseline=target.baseline as Record<string,unknown>;
    const destination=target.field==='synopsis'?{kind:'world_draft',...Object.fromEntries(['packageId','draftId','revision','contentHash','etag','locale'].map(k=>[k,baseline[k]]))}:{kind:'character_asset',...Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,baseline[k]]))};
    let request:Wire.GenerationAdoptionRequestV1;try{request=validateGenerationAdoptionRequest({ownerScopeHash:reviewed.result.source.ownerScopeHash,source:{ownerScopeHash:reviewed.result.source.ownerScopeHash,operationId:reviewed.operationId,admissionContentHash:reviewed.admissionContentHash,terminalContentHash:reviewed.terminalContentHash,resultId:reviewed.result.resultId,resultContentHash:reviewed.result.contentHash},target:destination,field:target.field,definition:target.definition});}catch{this.#set({adoptionStatus:'rejected'});return false;}
    const key=this.#newKey(),frame:AdoptionFrame={target:summary(target)!,query:null,request,reviewed:frozen(reviewed)};this.#adoptionFrame=frame;
    // Latch before emitting or hashing: two immediate clicks cannot write twice.
    this.#set({adoptionStatus:'saving',adoptionReceipt:null});
    try{
      if(!this.#current(binding)||this.#adoptionFrame!==frame||!this.#sameTarget(frame.target))return false;
      const fingerprint=await generationAdoptionFingerprint(request);if(!this.#current(binding)||this.#adoptionFrame!==frame||!this.#sameTarget(frame.target))return false;
      frame.query=frozen({ownerScopeHash:request.ownerScopeHash,idempotencyKey:key,requestFingerprint:fingerprint});this.#set({adoptionOriginal:frame.query});
      if(!this.#current(binding)||this.#adoptionFrame!==frame||!this.#sameTarget(frame.target))return false;
      const value=await this.#api.adoptGeneratedContent!(request,key,frame.reviewed!);if(!this.#current(binding)||this.#adoptionFrame!==frame)return false;
      const proof=await decodeGenerationAdoption(value,frame.query,{request,reviewed:frame.reviewed!});if(!this.#current(binding)||this.#adoptionFrame!==frame||proof.kind!=='located')return false;
      frame.request=null;frame.reviewed=null;this.#set({adoptionStatus:'saved',adoptionReceipt:proof.receipt,candidate:null});
      if(!this.#current(binding)||this.#adoptionFrame!==frame)return false;
      return true;
    }catch(error){if(this.#current(binding)&&this.#adoptionFrame===frame&&!this.#identityError(error)){const known=error instanceof ApiError&&[400,404,409,410,412,422,428].includes(error.status??0)&&error.kind!=='invalid_response';if(known){frame.request=null;frame.reviewed=null;}this.#set({adoptionStatus:known?'rejected':'unknown'});}return false;}
    finally{if(this.#current(binding)&&this.#adoptionFrame===frame&&this.#state.adoptionStatus==='saving'){frame.request=null;frame.reviewed=null;this.#adoptionFrame=null;this.#set({adoptionStatus:'rejected',adoptionOriginal:null});}}
  }
  async recoverAdoption(value?:unknown):Promise<boolean>{
    if(this.#busy()||!this.#api.readOriginalGeneratedContentAdoption)return false;let binding:SessionBinding,query:Wire.GenerationAdoptionOriginalQueryV1;try{query=validateGenerationAdoptionQuery(value??this.#state.adoptionOriginal);if(this.#scope&&query.ownerScopeHash!==this.#scope)return false;if(this.#state.adoptionStatus==='unknown'&&!same(query,this.#state.adoptionOriginal))return false;binding=this.#capture();}catch{return false;}
    if(this.#adoptionFrame?.query&&!same(query,this.#adoptionFrame.query))this.#adoptionFrame=null;
    const frame=this.#adoptionFrame,sequence=++this.#read;this.#set({reading:true,adoptionOriginal:query});
    try{if(!this.#current(binding)||sequence!==this.#read)return false;const value=await this.#api.readOriginalGeneratedContentAdoption(query);const result=await decodeGenerationAdoption(value,query);if(!this.#current(binding)||sequence!==this.#read||this.#adoptionFrame!==frame)return false;if(result.kind==='not_located')return false;if(frame){frame.request=null;frame.reviewed=null;}this.#set({adoptionStatus:'saved',adoptionReceipt:result.receipt,candidate:null});return true;}
    catch(error){if(this.#current(binding)&&sequence===this.#read)this.#identityError(error);return false;}
    finally{if(this.#current(binding)&&sequence===this.#read)this.#set({reading:false});}
  }
  async loadAdoptedVersion():Promise<boolean>{
    const receipt=this.#state.adoptionReceipt,frame=this.#adoptionFrame;if(this.#busy()||!receipt||!frame||!this.#port.loadAdopted||!this.#sameTarget(frame.target))return false;
    let binding:SessionBinding;try{binding=this.#capture();}catch{return false;}
    if(!this.#current(binding))return false;return this.#port.loadAdopted(receipt.metadata,frame.target);
  }
  get canLoadAdoptedVersion():boolean{return !this.#busy()&&!!this.#state.adoptionReceipt&&!!this.#adoptionFrame&&!!this.#port.loadAdopted&&this.#sameTarget(this.#adoptionFrame.target);}
  inspectManual():Promise<boolean>{
    if(this.#busy())return Promise.resolve(false);
    try{const value=parsePerformanceGenerationJson(this.#state.manual,8192);if(value!==null&&typeof value==='object'&&Object.keys(value).sort().join(',')==='idempotencyKey,ownerScopeHash,requestFingerprint')return this.recoverAdoption(value);if(value!==null&&typeof value==='object'&&Object.hasOwn(value,'version'))return this.#recoverBundle(recoveryBundle(value));return (value as {operationType?:string}).operationType==='authoring_performance_quote.create'?this.recoverQuote(value as Wire.PerformanceRetailQuoteOriginalReadQueryV1):this.recover(value as Wire.PerformanceAdmissionOriginalReadQueryV1);}catch{this.#set({message:'invalid'});return Promise.resolve(false);}
  }
  newRequest():boolean{
    if(this.#busy()||this.#state.adoptionStatus==='unknown'||['quote_unknown','unknown','cancel_unknown','accepted'].includes(this.#state.phase))return false;
    this.#adoptionFrame=null;
    this.#quoteFrame=null;this.#frame=null;this.#cancelFrame=null;this.#version++;this.#set({phase:'idle',quote:null,quoteOriginal:null,original:null,admission:null,receipt:null,current:null,terminal:null,candidate:null,cancelOriginal:null,confirmed:false,message:'idle',adoptionStatus:'idle',adoptionOriginal:null,adoptionReceipt:null});return true;
  }
  #knownRejection(error:unknown):boolean{return error instanceof ApiError&&((error.status!==undefined&&error.status>=400&&error.status<500&&error.kind!=='invalid_response')||error.performanceGenerationCode==='DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED'||error.performanceQuoteCode==='DREAMECHO_PERFORMANCE_EXECUTION_NOT_CONFIGURED');}
  #identityError(error:unknown):boolean{
    if(!(error instanceof ApiError))return false;
    if(error.status===401||error.kind==='authentication'){const binding=this.#binding;this.dispose();if(binding)try{this.#session.assertCurrent(binding);this.#session.switchSession(null);}catch{/* Replacement credentials remain intact. */}return true;}
    if(error.status===403||error.kind==='forbidden'){this.#clear('forbidden');return true;}return false;
  }
  #clear(phase:'forbidden'|'disposed'):void{this.#read++;this.#version++;this.#adoptionFrame=null;this.#quoteFrame=null;this.#frame=null;this.#cancelFrame=null;this.#scope=null;this.#observed=null;this.#draftKeys.clear();this.#retired.clear();this.#set({...initial(),phase,message:phase});}
  dispose():void{if(this.#state.phase==='disposed')return;this.#release?.();this.#release=undefined;this.#clear('disposed');}
}

const editorIdentities=new WeakMap<object,string>();let editorCounter=0;
function identity(editor:object):string{let value=editorIdentities.get(editor);if(!value){value='generation_editor_'+(++editorCounter);editorIdentities.set(editor,value);}return value;}
export function characterGenerationPort(get:()=>CharacterLibrary,field:'publicDescription'|'tags'):GenerationEditorPort{
  const port:GenerationEditorPort={
    field,
    capture:()=>{
      const editor=get(),state=editor.state;if(!state.definition)return null;
      let valid=true;
      // Eligibility tolerates only the field this request will replace. The actual
      // local definition and immutable saved baseline are preserved separately.
      try{validateCharacterAssetDefinition({...state.definition,[field]:field==='tags'?[]:'Generation pending'});}catch{valid=false;}
      return {identity:identity(editor),field,selection:editor.selectionVersion,edit:editor.importDraftVersion,bodyEpoch:editor.bodyAuthorizationGeneration,retirement:editor.importRetirementGeneration,value:structuredClone(state.definition[field]),baseline:state.baseline,definition:state.definition,sourceLocale:null,blocked:!valid||state.baseline===null||editor.archived||editor.hasInvalidDrafts||state.reading||['saving','unknown','disposed','conflict'].includes(state.phase)};
    },
    canApply:value=>{try{const definition=get().state.definition;if(!definition)return false;validateCharacterAssetDefinition({...definition,[field]:value});return true;}catch{return false;}},
    apply:(value,expected)=>get().applyGeneratedField(field,value,expected),
    loadAdopted:async(metadata,expected)=>{
      const baseline=expected.baseline as Wire.CharacterAssetMetadata|null;
      if(metadata.kind!=='character_asset'||!baseline||metadata.characterAssetId!==baseline.characterAssetId||metadata.revision!==baseline.revision+1||!same(summary(port.capture()),expected))return false;const editor=get();await editor.loadRevision(metadata.characterAssetId,metadata.revision);
      if(get()!==editor||!same(summary(port.capture()),expected))return false;const loaded=editor.state.loaded;
      if(!loaded||loaded.availability!=='available'||!same(Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,(loaded.metadata as unknown as Record<string,unknown>)[k]])),Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,(metadata as unknown as Record<string,unknown>)[k]]))))return false;
      const selection=editor.selectionVersion;editor.useLoaded();const adopted=editor.state.baseline;
      return editor.selectionVersion!==selection&&!!adopted&&same(Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,(adopted as unknown as Record<string,unknown>)[k]])),Object.fromEntries(['characterAssetId','revision','contentHash','etag'].map(k=>[k,(metadata as unknown as Record<string,unknown>)[k]])));
    },
  };
  return port;
}
export function worldGenerationPort(get:()=>DraftSnapshots):GenerationEditorPort{
  const port:GenerationEditorPort={
    field:'synopsis',
    capture:()=>{
      const editor=get(),state=editor.state;if(!state.definition)return null;
      let valid=true;try{validateDraftDefinition({...state.definition,synopsis:'Generation pending'});}catch{valid=false;}
      return {identity:identity(editor),field:'synopsis',selection:editor.selectionVersion,edit:state.editGeneration,bodyEpoch:state.erasureGeneration,retirement:0,value:state.definition.synopsis,baseline:state.revision.baseline,definition:state.definition,sourceLocale:editor.sourceLocale,blocked:!valid||state.revision.baseline===null||state.invalidFieldDraftCount>0||state.reading||state.revision.reading||['saving','unknown','disposed','saved_erased','suppressed'].includes(state.phase)||['saving','unknown','disposed','erased','suppressed'].includes(state.revision.phase)};
    },
    canApply:value=>{try{const definition=get().state.definition;if(!definition)return false;validateDraftDefinition({...definition,synopsis:value});return true;}catch{return false;}},
    apply:(value,expected)=>get().applyGeneratedSynopsis(value,expected),
    loadAdopted:async(metadata,expected)=>{
      const baseline=expected.baseline as Wire.ContentRevisionMetadata|null;
      if(metadata.kind!=='world_draft'||!baseline||metadata.packageId!==baseline.packageId||metadata.draftId!==baseline.draftId||metadata.locale!==baseline.locale||metadata.revision!==baseline.revision+1||!same(summary(port.capture()),expected))return false;const editor=get();await editor.loadRevision(metadata.packageId,metadata.revision);
      if(get()!==editor||!same(summary(port.capture()),expected))return false;const loaded=editor.state.revision.loaded;
      if(!loaded||loaded.availability!=='available'||!same({...loaded.metadata,kind:'world_draft'},metadata))return false;
      const selection=editor.selectionVersion;editor.useLoadedRevision();return editor.selectionVersion!==selection&&same({...editor.state.revision.baseline,kind:'world_draft'},metadata);
    },
  };
  return port;
}
