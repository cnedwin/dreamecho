import {SessionManager,type SessionBinding} from '../../../packages/dreamecho-client-core/src/index.ts';
import type {CharacterAssetDefinition,CharacterAssetDefinitionV3,CharacterAssetDefinitionV4,CharacterAssetDefinitionV5,CharacterAssetMetadata,CharacterAssetSnapshot,CharacterAssetAvailable,CharacterAssetHead,CharacterAssetList,CharacterAssetListQuery,CharacterAssetOriginalReadQuery,CharacterAssetOriginalReadResult,CharacterAssetWriteResult,CharacterAssetReceipt,CreateCharacterAssetRequest,UpdateCharacterAssetRequest,ArchiveCharacterAssetRequest,CharacterAssetRevisionReadQuery} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {isFullCharacterCard,upgradeCharacterCard} from './character-card-editor.ts';
import {createDreamEchoCharacterBasePresetV1,applyDreamEchoCharacterBasePresetV1,applyJTGOCharacterProfileV4,applyCharacterKnowledgeV5} from './character-preset.ts';
import {ApiError,newId,userError} from '../../../packages/dreamecho-ui/src/api.ts';
import {canonicalJson,jsonFingerprint,characterAssetCreateFingerprint,characterAssetUpdateFingerprint,characterAssetArchiveFingerprint} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {validateCharacterAssetDefinition,decodeCharacterAssetHead,decodeCharacterAssetSnapshot,decodeCharacterAssetWrite,decodeCharacterAssetOriginal,decodeCharacterAssetList} from '../../../packages/dreamecho-ui/src/character-assets.ts';

export interface CharacterLibraryApi{
  createCharacterAsset(request:CreateCharacterAssetRequest,key:string):Promise<CharacterAssetWriteResult>;
  getCharacterAssetHead(id:string):Promise<CharacterAssetHead>;
  updateCharacterAsset(id:string,request:UpdateCharacterAssetRequest,key:string,ifMatch:string):Promise<CharacterAssetWriteResult>;
  archiveCharacterAsset(id:string,request:ArchiveCharacterAssetRequest,key:string,ifMatch:string):Promise<CharacterAssetWriteResult>;
  readCharacterAssetRevision(query:CharacterAssetRevisionReadQuery):Promise<CharacterAssetSnapshot>;
  readCharacterAssetOriginal(query:CharacterAssetOriginalReadQuery):Promise<CharacterAssetOriginalReadResult>;
  listCharacterAssets(query:CharacterAssetListQuery):Promise<CharacterAssetList>;
}
type Phase='idle'|'local'|'saving'|'unknown'|'saved'|'erased'|'conflict'|'rejected'|'disposed';
export type CharacterLibraryState=Readonly<{phase:Phase;definition:CharacterAssetDefinition|null;baseline:CharacterAssetMetadata|null;snapshot:CharacterAssetSnapshot|null;loaded:CharacterAssetSnapshot|null;page:CharacterAssetList|null;query:CharacterAssetListQuery|null;original:CharacterAssetOriginalReadQuery|null;receipt:CharacterAssetReceipt|null;reading:boolean;searching:boolean;dirty:boolean;message:string}>;
type StatePatch={-readonly[K in keyof CharacterLibraryState]?:CharacterLibraryState[K]};
type WriteFrame={bodyGeneration:number;binding:SessionBinding;selection:number;edit:number;previous:CharacterAssetMetadata|null;kind:'character.create'|'character.update'|'character.archive';contentHash:string|null;query:CharacterAssetOriginalReadQuery|null};
const initialQuery:CharacterAssetListQuery={search:'',tags:[],status:'active',limit:16,cursor:null};
function immutable<T>(value:T):T{const item=structuredClone(value);const freeze=(v:unknown)=>{if(v&&typeof v==='object'){Object.freeze(v);Object.values(v).forEach(freeze);}};freeze(item);return item;}
function equal(a:unknown,b:unknown):boolean{return canonicalJson(a)===canonicalJson(b);}

/** Owner-scoped authoring state. A receipt is an operation result, never a latest-head grant. */
export class CharacterLibrary{
  #session:SessionManager;#api:CharacterLibraryApi;#newKey:()=>string;#binding:SessionBinding|null=null;#release:(()=>void)|undefined;
  #listeners=new Set<()=>void>();#selection=0;#edit=0;#searchSequence=0;#readSequence=0;#frame:WriteFrame|null=null;
  #discardBoundaries=new WeakMap<object,{action:'new'|'loaded';selection:number;edit:number;read:number;body:number;binding:SessionBinding|null}>();
  #definitionHash:string|null=null;#invalidDrafts=new Set<string>();#definitionServerOrigin=false;#bodyGeneration=0;#importRetirementGeneration=0;#retired=new Set<string>();#logicalRetired=new Set<string>();#heads=new Map<string,CharacterAssetMetadata>();#receipts=new Map<string,CharacterAssetReceipt>();#originalReceipts=new Map<string,CharacterAssetReceipt>();
  #state:CharacterLibraryState=immutable({phase:'idle',definition:null,baseline:null,snapshot:null,loaded:null,page:null,query:initialQuery,original:null,receipt:null,reading:false,searching:false,dirty:false,message:'Private reusable characters. Archive and erasure are separate actions.'});
  constructor(session:SessionManager,api:CharacterLibraryApi,options:Readonly<{newKey?:()=>string}>={}){this.#session=session;this.#api=api;this.#newKey=options.newKey??(()=>newId('idempotency'));try{this.#capture();}catch{/* Local form can exist before connection. */}}
  get state():CharacterLibraryState{return this.#state;}
  get archived():boolean{const baseline=this.#state.baseline;return baseline!==null&&(baseline.status==='archived'||this.#heads.get(baseline.characterAssetId)?.status==='archived');}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  #set(patch:StatePatch):void{this.#state=immutable({...this.#state,...patch});for(const listener of this.#listeners)listener();}
  #capture():SessionBinding{if(this.#state.phase==='disposed')throw Error('Character library disposed');const binding=this.#session.capture();if(!this.#binding){this.#binding=binding;this.#release=this.#session.trackDisposal(binding,()=>this.dispose());}this.#session.assertCurrent(this.#binding);return binding;}
  #current(binding:SessionBinding):boolean{try{this.#session.assertCurrent(binding);return this.#state.phase!=='disposed';}catch{return false;}}
  #locked():boolean{return this.#state.phase==='saving'||this.#state.phase==='unknown'||this.#state.reading;}
  #owns(frame:WriteFrame):boolean{return this.#frame===frame&&this.#selection===frame.selection&&this.#current(frame.binding);}
  captureDiscardBoundary(action:'new'|'loaded'):object{
    let binding:SessionBinding|null=null;try{binding=this.#capture();}catch{/* Local disconnected editor. */}
    const token=Object.freeze({});this.#discardBoundaries.set(token,{action,selection:this.#selection,edit:this.#edit,read:this.#readSequence,body:this.#bodyGeneration,binding});return token;
  }
  #mayReplace(action:'new'|'loaded',token?:object):boolean{
    if(!token)return !this.#state.dirty&&!this.hasInvalidDrafts;const frame=this.#discardBoundaries.get(token);this.#discardBoundaries.delete(token);
    if(!frame||frame.action!==action||frame.selection!==this.#selection||frame.edit!==this.#edit||frame.read!==this.#readSequence||frame.body!==this.#bodyGeneration)return false;
    try{if(frame.binding)this.#session.assertCurrent(frame.binding);else{try{this.#session.capture();return false;}catch{/* still disconnected */}}}catch{return false;}return true;
  }
  newCharacter(options:Readonly<{discard?:object}>={}):void{
    if(this.#state.phase==='disposed'||this.#locked()||!this.#mayReplace('new',options.discard))return;
    this.#selection++;this.#edit++;this.#frame=null;this.#definitionHash=null;this.#invalidDrafts.clear();this.#definitionServerOrigin=false;
    this.#set({phase:'local',definition:createDreamEchoCharacterBasePresetV1(),baseline:null,snapshot:null,loaded:null,original:null,receipt:null,dirty:true,message:'New local character. Save it before adding a version to a story.'});
  }
  get selectionVersion():number{return this.#selection;}
  get importDraftVersion():number{return this.#edit;}
  get importRetirementGeneration():number{return this.#importRetirementGeneration;}
  get bodyAuthorizationGeneration():number{return this.#bodyGeneration;}
  /** Explicit local adoption; asynchronous hashing must not outrun the original editor/session. */
  async adoptImportedCharacter(definition:CharacterAssetDefinitionV3|CharacterAssetDefinitionV4|CharacterAssetDefinitionV5,expectedDraftVersion:number,signal?:AbortSignal):Promise<boolean>{
    if(signal?.aborted||this.#state.phase==='disposed'||this.#locked()||expectedDraftVersion!==this.#edit)return false;
    let binding:SessionBinding,candidate:CharacterAssetDefinitionV3|CharacterAssetDefinitionV4|CharacterAssetDefinitionV5;
    try{binding=this.#capture();const validated=validateCharacterAssetDefinition(definition);if(!('schemaVersion'in validated)||(validated.schemaVersion!=='3'&&validated.schemaVersion!=='4'&&validated.schemaVersion!=='5'))return false;candidate=immutable(validated);}catch{return false;}
    const selection=this.#selection,bodyGeneration=this.#bodyGeneration,retirement=this.#importRetirementGeneration;
    let hash:string;try{hash=await jsonFingerprint(candidate);}catch{return false;}
    if(signal?.aborted||!this.#current(binding)||this.#locked()||selection!==this.#selection||expectedDraftVersion!==this.#edit||bodyGeneration!==this.#bodyGeneration||retirement!==this.#importRetirementGeneration||this.#retired.has(hash))return false;
    this.#selection++;this.#edit++;this.#frame=null;this.#definitionHash=null;this.#invalidDrafts.clear();this.#definitionServerOrigin=false;
    this.#set({phase:'local',definition:candidate,baseline:null,snapshot:null,loaded:null,original:null,receipt:null,dirty:true,message:'Imported character is a new local draft. Review it and save explicitly.'});return true;
  }
  get hasInvalidDrafts():boolean{return this.#invalidDrafts.size>0;}
  setFieldDraftInvalid(id:string,invalid:boolean):void{
    if(this.#state.phase==='disposed'||this.#invalidDrafts.has(id)===invalid)return;
    if(invalid)this.#invalidDrafts.add(id);else this.#invalidDrafts.delete(id);
    this.#edit++;this.#set({dirty:true});
  }
  enableFullCard():void{
    const definition=this.#state.definition;
    if(this.#state.phase==='disposed'||this.#locked()||this.archived||this.hasInvalidDrafts||!definition||isFullCharacterCard(definition))return;
    this.edit(upgradeCharacterCard(definition));
    this.#set({message:'V2 local character draft. New author-only fields are not saved or used by the runtime yet.'});
  }
  applyBasePreset():void{
    const definition=this.#state.definition;
    if(this.#state.phase==='disposed'||this.#locked()||this.archived||this.hasInvalidDrafts||!definition||('schemaVersion'in definition&&(definition.schemaVersion==='3'||definition.schemaVersion==='4'||definition.schemaVersion==='5')))return;
    this.edit(applyDreamEchoCharacterBasePresetV1(definition));
    this.#set({message:'Base character preset V1 is a local draft. Save it as a new version; private declarations are not runtime permissions.'});
  }
  enableJTGOProfile():void{
    const definition=this.#state.definition;
    if(this.#state.phase==='disposed'||this.#locked()||this.archived||this.hasInvalidDrafts||!definition||('schemaVersion'in definition&&(definition.schemaVersion==='4'||definition.schemaVersion==='5')))return;
    this.edit(applyJTGOCharacterProfileV4(definition));
  }
  enableKnowledgeV5():void{
    const definition=this.#state.definition;
    if(this.#state.phase==='disposed'||this.#locked()||this.archived||this.hasInvalidDrafts||!definition||('schemaVersion'in definition&&definition.schemaVersion==='5'))return;
    this.edit(applyCharacterKnowledgeV5(definition));
  }
  edit(definition:CharacterAssetDefinition):void{if(this.#state.phase==='disposed')return;this.#edit++;this.#definitionHash=null;this.#set({definition:immutable(definition),dirty:true,message:'Local character edits are not saved yet.'});}
  /** Explicit local one-field application. Existing save identity/baseline remains owned here. */
  applyGeneratedField(field:'publicDescription'|'tags',value:unknown,expected:Readonly<{selection:number;edit:number;bodyEpoch:number;retirement:number;value:unknown;baseline:unknown}>,signal?:AbortSignal):boolean{
    const definition=this.#state.definition;
    if(signal?.aborted||!definition||this.#locked()||this.#state.phase==='disposed'||this.#state.phase==='conflict'||this.archived||this.hasInvalidDrafts||!['publicDescription','tags'].includes(field))return false;
    if(expected.selection!==this.#selection||expected.edit!==this.#edit||expected.bodyEpoch!==this.#bodyGeneration||expected.retirement!==this.#importRetirementGeneration||!equal(expected.value,definition[field])||!equal(expected.baseline,this.#state.baseline))return false;
    try{
      const binding=this.#capture(),candidate=validateCharacterAssetDefinition({...definition,[field]:structuredClone(value)});
      if(signal?.aborted||!this.#current(binding)||this.#locked()||expected.selection!==this.#selection||expected.edit!==this.#edit||expected.bodyEpoch!==this.#bodyGeneration||expected.retirement!==this.#importRetirementGeneration)return false;
      this.edit(candidate);return true;
    }catch{return false;}
  }
  dispose():void{
    if(this.#state.phase==='disposed')return;this.#selection++;this.#searchSequence++;this.#readSequence++;this.#frame=null;this.#definitionHash=null;this.#definitionServerOrigin=false;this.#invalidDrafts.clear();this.#retired.clear();this.#logicalRetired.clear();this.#heads.clear();this.#receipts.clear();this.#originalReceipts.clear();this.#release?.();this.#release=undefined;
    this.#set({phase:'disposed',definition:null,baseline:null,snapshot:null,loaded:null,page:null,query:null,original:null,receipt:null,reading:false,searching:false,dirty:false,message:'Character library session disposed.'});
  }
  async search(query:Partial<CharacterAssetListQuery>={}):Promise<void>{
    let binding:SessionBinding;try{binding=this.#capture();}catch{return;}
    const sequence=++this.#searchSequence,bodyGeneration=this.#bodyGeneration;const next=immutable({...initialQuery,...query});this.#set({query:next,searching:true});
    try{const page=await decodeCharacterAssetList(await this.#api.listCharacterAssets(next),next);if(!this.#current(binding)||sequence!==this.#searchSequence||bodyGeneration!==this.#bodyGeneration)return;this.#set({page:{...page,items:page.items.filter(item=>!this.#isRetired(item.metadata))},message:page.items.length?'Choose an exact saved character version.':'No matching private characters.'});}
    catch(error){if(this.#current(binding)&&sequence===this.#searchSequence){this.#identityError(error,bodyGeneration);if(this.#state.phase!=='disposed')this.#set({page:null,message:userError(error)});}}
    finally{if(this.#current(binding)&&sequence===this.#searchSequence)this.#set({searching:false});}
  }
  async open(id:string):Promise<void>{await this.#read(id,null);}
  async loadRevision(id:string,revision:number):Promise<void>{await this.#read(id,revision);}
  async #read(id:string,revision:number|null):Promise<void>{
    if(this.#locked()||this.#state.phase==='disposed')return;let binding:SessionBinding;try{binding=this.#capture();}catch{return;}
    const sequence=++this.#readSequence,selection=this.#selection,edit=this.#edit,bodyGeneration=this.#bodyGeneration;this.#set({reading:true});
    try{
      let snapshot:CharacterAssetSnapshot;
      if(revision===null){const head=await decodeCharacterAssetHead(await this.#api.getCharacterAssetHead(id));if(head.metadata.characterAssetId!==id)throw Error('Character head identity mismatch');snapshot=head.snapshot;}
      else{snapshot=await decodeCharacterAssetSnapshot(await this.#api.readCharacterAssetRevision({characterAssetId:id,revision}));if(snapshot.metadata.characterAssetId!==id||snapshot.metadata.revision!==revision)throw Error('Character history identity mismatch');}
      if(!this.#current(binding)||sequence!==this.#readSequence)return;
      if(snapshot.availability==='erased')await this.#retire(snapshot);
      if(!this.#current(binding)||sequence!==this.#readSequence)return;
      if(bodyGeneration!==this.#bodyGeneration)return;
      if(revision===null)this.#witness(snapshot.metadata);
      this.#set({loaded:this.#mask(snapshot),message:snapshot.availability==='erased'?'This character body was erased. Its version metadata remains.':'Loaded an exact version. Later local edits are preserved.'});
      if(revision===null&&selection===this.#selection&&edit===this.#edit&&!this.#state.dirty)this.#adopt(snapshot);
    }catch(error){if(this.#current(binding)&&sequence===this.#readSequence){this.#identityError(error,bodyGeneration);if(this.#current(binding)){
      if(!(error instanceof ApiError)){
        const matches=(m:CharacterAssetMetadata|null|undefined)=>!!m&&m.characterAssetId===id&&(revision===null||m.revision===revision),patch:StatePatch={};
        if(matches(this.#state.loaded?.metadata))patch.loaded=null;if(matches(this.#state.snapshot?.metadata))patch.snapshot=null;
        if(matches(this.#state.baseline)&&this.#definitionServerOrigin&&!this.#state.dirty&&selection===this.#selection&&edit===this.#edit&&bodyGeneration===this.#bodyGeneration){patch.definition=null;this.#definitionHash=null;this.#definitionServerOrigin=false;}
        this.#set(patch);
      }
      this.#set({message:userError(error)});
    }}}
    finally{if(this.#current(binding)&&sequence===this.#readSequence)this.#set({reading:false});}
  }
  useLoaded(options:Readonly<{discard?:object}>={}):void{if(this.#state.phase==='disposed'||this.#locked()||!this.#state.loaded||!this.#mayReplace('loaded',options.discard))return;this.#adopt(this.#state.loaded);}
  #adopt(snapshot:CharacterAssetSnapshot):void{
    const value=this.#mask(snapshot);if(!value)return;this.#selection++;this.#edit++;this.#frame=null;this.#definitionHash=value.metadata.contentHash;this.#definitionServerOrigin=value.availability==='available';this.#invalidDrafts.clear();
    this.#set({phase:value.availability==='erased'?'erased':'saved',baseline:value.metadata,snapshot:value,definition:value.availability==='available'?value.definition:null,original:null,receipt:null,dirty:false,message:value.availability==='erased'?'Erased version metadata loaded.':value.metadata.status==='archived'?'Archived character: readable history, unavailable for new story adoption.':'Saved character loaded. Edits require its original strong tag.'});
  }
  pick():CharacterAssetAvailable|null{
    const snapshot=this.#state.snapshot;if(this.#locked()||this.hasInvalidDrafts||this.#state.dirty||snapshot?.availability!=='available'||snapshot.metadata.status!=='active'||this.#isRetired(snapshot.metadata))return null;
    const head=this.#heads.get(snapshot.metadata.characterAssetId);if(head&&head.status==='archived')return null;return immutable(snapshot);
  }
  async save():Promise<void>{await this.#write(false);}
  async archive():Promise<void>{await this.#write(true);}
  async #write(archive:boolean):Promise<void>{
    if(this.#state.phase==='disposed'||this.#locked()||this.#state.phase==='conflict')return;
    if(this.hasInvalidDrafts){this.#set({message:'Complete the numeric field draft before saving.'});return;}
    const definition=this.#state.definition,previous=this.#state.baseline;if(!definition||this.archived||(archive&&(!previous||this.#state.dirty)))return;
    let binding:SessionBinding;try{binding=this.#capture();}catch{this.#set({message:'Connect an author session before saving.'});return;}
    const kind=archive?'character.archive':previous?'character.update':'character.create';const frame:WriteFrame={bodyGeneration:this.#bodyGeneration,binding,selection:this.#selection,edit:this.#edit,previous,kind,contentHash:null,query:null};this.#frame=frame;this.#set({phase:'saving',message:'Saving the original character operation…'});
    try{
      const request=archive?immutable({reason:'owner_requested'} as const):immutable({definition});if(!archive)validateCharacterAssetDefinition(definition);
      const key=this.#newKey();frame.contentHash=archive?previous!.contentHash:await jsonFingerprint(definition);
      const fingerprint=archive?await characterAssetArchiveFingerprint(previous!.characterAssetId,previous!.etag,request as ArchiveCharacterAssetRequest):previous?await characterAssetUpdateFingerprint(previous.characterAssetId,previous.etag,request as UpdateCharacterAssetRequest):await characterAssetCreateFingerprint(request as CreateCharacterAssetRequest);
      if(!this.#owns(frame))return;
      if(this.#retired.has(frame.contentHash)||(previous&&this.#logicalRetired.has(this.#logicalKey(previous)))){this.#frame=null;this.#set({phase:'rejected',message:'This exact character body was erased. It cannot be saved again.'});return;}
      const query=immutable({operationType:kind,targetId:previous?.characterAssetId??'character-assets',idempotencyKey:key,requestFingerprint:fingerprint}) as CharacterAssetOriginalReadQuery;frame.query=query;this.#set({original:query,receipt:null});
      const result=archive?await this.#api.archiveCharacterAsset(previous!.characterAssetId,request as ArchiveCharacterAssetRequest,key,previous!.etag):previous?await this.#api.updateCharacterAsset(previous.characterAssetId,request as UpdateCharacterAssetRequest,key,previous.etag):await this.#api.createCharacterAsset(request as CreateCharacterAssetRequest,key);
      const decoded=await decodeCharacterAssetWrite(result,{...query,request,...(previous?{ifMatch:previous.etag,previousMetadata:previous}:{})});if(!this.#current(binding))return;this.#bind(decoded,query,frame);if(decoded.snapshot.availability==='erased')await this.#retire(decoded.snapshot);if(!this.#owns(frame))return;this.#accept(decoded,query,frame,frame.bodyGeneration===this.#bodyGeneration);
    }catch(error){if(!this.#owns(frame))return;this.#identityError(error,frame.bodyGeneration);if(!this.#current(binding))return;
      const uncertain=frame.query!==null&&(!(error instanceof ApiError)||error.kind==='unavailable'||error.kind==='invalid_response'||error.status===503);
      const conflict=error instanceof ApiError&&(error.status===409||error.status===412);
      this.#set({phase:uncertain?'unknown':conflict?'conflict':'rejected',message:uncertain?'The original character operation is unresolved. Inspect its receipt; no new write will be sent.':conflict?'The saved version changed. Refresh and explicitly adopt a baseline before another write.':userError(error)});
    }
  }
  async recover(reference?:CharacterAssetOriginalReadQuery):Promise<void>{
    if(this.#state.phase==='disposed'||this.#state.phase==='saving'||this.#state.reading)return;
    const original=this.#state.original;if(reference&&original&&this.#state.phase==='unknown'&&!equal(reference,original))return;
    const query=reference??original;if(!query)return;let binding:SessionBinding;try{binding=this.#capture();}catch{return;}
    if(!original||!equal(query,original)){this.#selection++;this.#frame=null;this.#set({original:immutable(query),receipt:null,phase:'unknown'});}
    const frame=this.#frame,selection=this.#selection,sequence=++this.#readSequence,bodyGeneration=this.#bodyGeneration;this.#set({reading:true});
    try{const result=await decodeCharacterAssetOriginal(await this.#api.readCharacterAssetOriginal(query),query);if(!this.#current(binding)||sequence!==this.#readSequence||selection!==this.#selection)return;
      if(result.kind==='not_located'){this.#set({message:'No original receipt was located. This is not proof of noncommit; the original remains unresolved.'});return;}
      this.#bind(result,query,frame);if(result.snapshot.availability==='erased')await this.#retire(result.snapshot);if(!this.#current(binding)||sequence!==this.#readSequence||selection!==this.#selection)return;this.#accept(result,query,frame,bodyGeneration===this.#bodyGeneration);
    }catch(error){if(this.#current(binding)&&sequence===this.#readSequence){this.#identityError(error,bodyGeneration);if(this.#current(binding))this.#set({message:'Original receipt could not be verified. '+userError(error)});}}
    finally{if(this.#current(binding)&&sequence===this.#readSequence)this.#set({reading:false});}
  }
  #bind(result:CharacterAssetWriteResult,query:CharacterAssetOriginalReadQuery,frame:WriteFrame|null):void{
    const receipt=result.receipt;if(receipt.operationType!==query.operationType||receipt.targetId!==query.targetId||receipt.idempotencyKey!==query.idempotencyKey||receipt.requestFingerprint!==query.requestFingerprint)throw Error('Character original receipt identity mismatch');
    if(frame&&(receipt.metadata.contentHash!==frame.contentHash||!equal(receipt.previousMetadata,frame.previous)))throw Error('Character receipt differs from the frozen request or predecessor');
    const previous=this.#receipts.get(receipt.operationId);if(previous&&!equal(previous,receipt))throw Error('Character original receipt changed');
    const original=this.#originalReceipts.get(canonicalJson(query));if(original&&!equal(original,receipt))throw Error('Character original query returned a different immutable receipt');
  }
  #accept(result:CharacterAssetWriteResult,query:CharacterAssetOriginalReadQuery,frame:WriteFrame|null,bodyAllowed:boolean):void{
    this.#bind(result,query,frame);const receipt=result.receipt;this.#receipts.set(receipt.operationId,immutable(receipt));this.#originalReceipts.set(canonicalJson(query),immutable(receipt));
    if(!this.#state.original||!equal(query,this.#state.original))return;
    const snapshot=bodyAllowed?this.#mask(result.snapshot):null;const erased=result.snapshot.availability==='erased'||this.#isRetired(receipt.metadata);const latest=this.#heads.get(receipt.metadata.characterAssetId);const isLatest=!latest||latest.revision<=receipt.metadata.revision;if(isLatest)this.#witness(receipt.metadata);
    const patch:StatePatch={phase:erased?'erased':'saved',receipt,loaded:snapshot,message:erased?'Original character operation committed, and its body was erased.':bodyAllowed?'Original character operation committed. Exact version metadata is preserved.':'Original operation committed. Its metadata is known; read again to verify current body access.'};
    if(frame&&frame.selection===this.#selection&&isLatest){patch.baseline=receipt.metadata;patch.snapshot=snapshot;if(bodyAllowed&&frame.edit===this.#edit){patch.definition=snapshot?.availability==='available'?snapshot.definition:null;this.#definitionServerOrigin=patch.definition!==null;patch.dirty=false;this.#definitionHash=receipt.metadata.contentHash;}}
    this.#set(patch);
  }
  #witness(metadata:CharacterAssetMetadata):void{const prior=this.#heads.get(metadata.characterAssetId);if(prior&&(metadata.revision<prior.revision||(metadata.revision===prior.revision&&!equal(prior,metadata))))throw Error('Character head moved backwards or changed the same version');this.#heads.set(metadata.characterAssetId,immutable(metadata));}
  #logicalKey(m:CharacterAssetMetadata):string{return `${m.characterAssetId}:${m.revision}:${m.contentHash}`;}
  #isRetired(m:CharacterAssetMetadata):boolean{return this.#retired.has(m.contentHash)||this.#logicalRetired.has(this.#logicalKey(m));}
  #mask(snapshot:CharacterAssetSnapshot):CharacterAssetSnapshot|null{return snapshot.availability==='available'&&this.#isRetired(snapshot.metadata)?null:snapshot;}
  async #retire(snapshot:Extract<CharacterAssetSnapshot,{availability:'erased'}>):Promise<void>{
    if(snapshot.erasureScope==='logical_revision'){
      const key=this.#logicalKey(snapshot.metadata),matches=(m:CharacterAssetMetadata|null|undefined)=>!!m&&this.#logicalKey(m)===key;
      if(!this.#logicalRetired.has(key))this.#importRetirementGeneration++;this.#logicalRetired.add(key);
      const patch:StatePatch={};if(matches(this.#state.snapshot?.metadata))patch.snapshot=null;if(matches(this.#state.loaded?.metadata))patch.loaded=null;
      if(matches(this.#state.baseline)){patch.definition=null;patch.dirty=false;this.#definitionHash=null;this.#definitionServerOrigin=false;}
      if(this.#state.page)patch.page={...this.#state.page,items:this.#state.page.items.filter(item=>!matches(item.metadata))};this.#set(patch);return;
    }
    const hash=snapshot.metadata.contentHash,definition=this.#state.definition,edit=this.#edit;if(!this.#retired.has(hash))this.#importRetirementGeneration++;this.#retired.add(hash);const patch:StatePatch={};if(this.#state.snapshot?.metadata.contentHash===hash)patch.snapshot=null;if(this.#state.loaded?.metadata.contentHash===hash)patch.loaded=null;
    if(this.#definitionHash===hash){patch.definition=null;patch.dirty=false;this.#definitionHash=null;}
    if(this.#state.page)patch.page={...this.#state.page,items:this.#state.page.items.filter(item=>item.metadata.contentHash!==hash)};this.#set(patch);
    if(definition&&await jsonFingerprint(definition)===hash&&edit===this.#edit&&this.#state.phase!=='disposed'){this.#definitionHash=null;this.#set({definition:null,dirty:false});}
  }
  #identityError(error:unknown,bodyGeneration:number):void{
    if(!(error instanceof ApiError))return;
    if(error.kind==='authentication'||error.status===401){this.dispose();this.#session.switchSession(null);return;}
    if(error.status===403&&bodyGeneration===this.#bodyGeneration){
      this.#bodyGeneration++;
      const patch:StatePatch={snapshot:null,loaded:null,page:null};
      if(this.#definitionServerOrigin){patch.definition=null;patch.dirty=false;this.#definitionHash=null;this.#definitionServerOrigin=false;this.#invalidDrafts.clear();}
      this.#set(patch);
    }
  }
}


