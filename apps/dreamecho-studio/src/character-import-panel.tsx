import {useEffect,useMemo,useRef,useState,useSyncExternalStore} from 'react';
import type {CharacterLibrary} from './character-library.ts';
import {previewDreamEchoCharacterImport,type DreamEchoCharacterImportFormat,type DreamEchoCharacterImportPreview} from './character-import-preview.ts';
import {characterCatalog,characterImportCodeKey,type CharacterCopyKey} from './character-i18n.ts';
import {useStudioI18n} from './i18n.tsx';
import {characterCompletionCatalog} from './character-completion-i18n.ts';
import {beginCharacterImportWorking,editCharacterImportWorking,exportCharacterImportWorking,resumeCharacterImportWorking,characterWorkingFileLimit,type CharacterImportWorking} from './character-import-working.ts';
import {exportJTGOCharacterContent,validateJTGORoleContentPayload,type JTGOCharacterExport,type JTGOCharacterSourceBinding} from './character-jtgo-export.ts';
import type {CharacterSourceCollector} from './character-source-collector.ts';
import {createContentTransfer,parseContentTransfer,parseContentTransferPayloadJson,parseContentTransferPayloadJSON,serializeContentTransfer,contentTransferLimits,type ContentTransferAdapters} from './content-transfer.ts';
import type {ContentTransferEnvelopeV1} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';

const characterTransferAdapters:ContentTransferAdapters={
 'jtgo.role_content.v1':validateJTGORoleContentPayload,
 'dreamecho.character_definition':raw=>{validateCharacterAssetDefinition(parseContentTransferPayloadJSON(raw));},
};

const sourceLimit=524288;
const formats:readonly DreamEchoCharacterImportFormat[]=['dreamecho','jtgo_rolecontent','jtgo_stored_flat','wishhh_rolecontent','wishhh_ugc','wishhh_flat'];
type ImportError=Readonly<{code:string;pointer:string}>;
type ImportState=Readonly<{sourceText:string;supplementDescription:string;fileName:string|null;format:DreamEchoCharacterImportFormat|'';profileVersion:'3'|'4'|'5';working:boolean;editCount:number;preview:DreamEchoCharacterImportPreview|null;exportResult:JTGOCharacterExport|null;transferEnvelope:ContentTransferEnvelopeV1|null;pending:boolean;error:ImportError|null;excluded:boolean;replacement:boolean;adopted:boolean}>;
type Boundary=Readonly<{selection:number;edit:number;body:number;retirement:number;disposed:boolean}>;
const blank=():ImportState=>({sourceText:'',supplementDescription:'',fileName:null,format:'',profileVersion:'4',working:false,editCount:0,preview:null,exportResult:null,transferEnvelope:null,pending:false,error:null,excluded:false,replacement:false,adopted:false});
function boundary(controller:CharacterLibrary):Boundary{return {selection:controller.selectionVersion,edit:controller.importDraftVersion,body:controller.bodyAuthorizationGeneration,retirement:controller.importRetirementGeneration,disposed:controller.state.phase==='disposed'};}
function same(a:Boundary,b:Boundary):boolean{return a.selection===b.selection&&a.edit===b.edit&&a.body===b.body&&a.retirement===b.retirement&&a.disposed===b.disposed;}
function blocked(controller:CharacterLibrary):boolean{return ['saving','unknown','disposed'].includes(controller.state.phase)||controller.state.reading;}
const parserCodes=new Set(['SOURCE_PREVIEW_BUDGET_EXCEEDED','JSON_INVALID_UTF8','JSON_INVALID_UNICODE_SCALAR','JSON_INVALID_SYNTAX','JSON_OBJECT_REQUIRED','DUPLICATE_JSON_KEY','DIAGNOSTIC_BUDGET_EXCEEDED','LOCAL_KEY_COLLISION','IMPORT_WORKING_INVALID']);
function safeError(error:unknown):ImportError{
  if(error&&typeof error==='object'&&'code'in error&&typeof error.code==='string'&&parserCodes.has(error.code))return {code:error.code,pointer:'pointer'in error&&typeof error.pointer==='string'?error.pointer:''};
  return {code:'IMPORT_PREVIEW_FAILED',pointer:''};
}

/** Local source ownership and async fencing; never writes through the character API. */
export class CharacterImportSession{
  #controller:CharacterLibrary;#state:ImportState=blank();#listeners=new Set<()=>void>();#generation=0;#disposed=false;#release:(()=>void)|undefined;#last:Boundary;#previewBoundary:Boundary|null=null;#sourceBytes:Uint8Array|null=null;#adoption:AbortController|null=null;
  #working:CharacterImportWorking|null=null;
  #nativeSource:Readonly<{binding:Boundary;source:JTGOCharacterSourceBinding}>|null=null;#exportBoundary:Boundary|null=null;#collection:AbortController|null=null;
  #importedTransfer:ContentTransferEnvelopeV1|null=null;
  constructor(controller:CharacterLibrary){this.#controller=controller;this.#last=boundary(controller);}
  get state():ImportState{return this.#state;}
  subscribe=(listener:()=>void)=>{this.#listeners.add(listener);return()=>{this.#listeners.delete(listener);};};
  #set(patch:Partial<ImportState>):void{this.#state=Object.freeze({...this.#state,...patch});for(const listener of this.#listeners)listener();}
  connect():void{if(this.#release)return;this.#disposed=false;this.#last=boundary(this.#controller);this.#release=this.#controller.subscribe(()=>this.#observe());this.#observe();}
  #observe():void{
    const now=boundary(this.#controller),prior=this.#last;this.#last=now;
    if(now.disposed||now.body!==prior.body||now.retirement!==prior.retirement){this.#adoption?.abort();this.#collection?.abort();this.#generation++;this.#sourceBytes=null;this.#working=null;this.#nativeSource=null;this.#importedTransfer=null;this.#exportBoundary=null;this.#previewBoundary=null;this.#set(blank());return;}
    if(now.selection!==prior.selection)this.#nativeSource=null;
    if(!same(now,prior)||(blocked(this.#controller)&&this.#state.pending)){this.#adoption?.abort();this.#collection?.abort();this.#generation++;this.#previewBoundary=null;this.#exportBoundary=null;this.#set({preview:null,exportResult:null,transferEnvelope:null,pending:false,error:null,excluded:false,replacement:false,adopted:false});}
    else this.#set({});
  }
  #invalidate():void{this.#adoption?.abort();this.#collection?.abort();this.#generation++;this.#previewBoundary=null;this.#exportBoundary=null;this.#set({preview:null,exportResult:null,transferEnvelope:null,pending:false,error:null,excluded:false,replacement:false,adopted:false});}
  #current(generation:number,captured:Boundary):boolean{return !this.#disposed&&generation===this.#generation&&same(captured,boundary(this.#controller))&&!blocked(this.#controller);}
  setSource(sourceText:string):void{if(this.#disposed||this.#controller.state.phase==='disposed')return;const captured=boundary(this.#controller);this.#invalidate();if(this.#disposed||!same(captured,boundary(this.#controller)))return;this.#sourceBytes=null;this.#working=null;this.#nativeSource=null;this.#importedTransfer=null;if(sourceText.length>sourceLimit){this.#set({sourceText:'',supplementDescription:'',fileName:null,working:false,editCount:0,error:{code:'SOURCE_PREVIEW_BUDGET_EXCEEDED',pointer:''}});return;}this.#set({sourceText,supplementDescription:'',fileName:null,working:false,editCount:0});}
  setFormat(format:DreamEchoCharacterImportFormat|''):void{if(this.#disposed||this.#controller.state.phase==='disposed'||(format!==''&&!formats.includes(format)))return;this.#invalidate();this.#set({format,supplementDescription:''});}
  setSupplementDescription(value:string):void{if(this.#disposed||blocked(this.#controller)||this.#state.pending||this.#state.format!=='wishhh_ugc'||value.length>8000)return;this.#invalidate();this.#set({supplementDescription:value});}
  setProfileVersion(profileVersion:'3'|'4'|'5'):void{if(this.#disposed||blocked(this.#controller)||(profileVersion!=='3'&&profileVersion!=='4'&&profileVersion!=='5'))return;this.#invalidate();this.#set({profileVersion});}
  repair(pointer:string,raw:string):boolean{if(this.#disposed||blocked(this.#controller)||this.#state.pending)return false;try{const captured=boundary(this.#controller),working=editCharacterImportWorking(this.#working??beginCharacterImportWorking(this.#state.sourceText),pointer,raw);this.#invalidate();if(this.#disposed||!same(captured,boundary(this.#controller)))return false;this.#nativeSource=null;this.#working=working;this.#set({sourceText:working.text,working:true,editCount:working.edits.length});return true;}catch(error){if(!this.#disposed)this.#set({error:safeError(error)});return false;}}
  async collect(collector:CharacterSourceCollector):Promise<boolean>{
    if(this.#disposed||blocked(this.#controller)||this.#state.pending||!/^[a-z][a-z0-9_.-]{0,63}$/.test(collector.key)||!['owned_export','authorized_export'].includes(collector.sourceKind))return false;
    const captured=boundary(this.#controller);this.#invalidate();if(this.#disposed||!same(captured,boundary(this.#controller)))return false;const generation=this.#generation,abort=new AbortController();this.#collection=abort;this.#set({pending:true});
    try{if(!this.#current(generation,captured)||abort.signal.aborted)return false;const result=await collector.collect(abort.signal);if(!this.#current(generation,captured)||abort.signal.aborted)return false;if(!formats.includes(result.format)||!(result.bytes instanceof Uint8Array)||result.bytes.byteLength>sourceLimit||typeof result.label!=='string'||[...result.label].length>200)throw Error();const text=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(result.bytes);this.#sourceBytes=new Uint8Array(result.bytes);this.#nativeSource=null;this.#importedTransfer=null;this.#working=null;this.#set({sourceText:text,supplementDescription:'',fileName:result.label,format:result.format,working:false,editCount:0,pending:false});return true;}
    catch(error){if(this.#current(generation,captured))this.#set({pending:false,error:safeError(error)});return false;}finally{if(this.#collection===abort)this.#collection=null;}
  }
  async prepareJTGOExport(operation:'create_content'|'update_content'):Promise<boolean>{
    if(this.#disposed||blocked(this.#controller)||this.#state.pending||this.#controller.hasInvalidDrafts||!this.#controller.state.definition)return false;
    const captured=boundary(this.#controller);this.#invalidate();if(this.#disposed||!same(captured,boundary(this.#controller)))return false;const generation=this.#generation,definition=this.#controller.state.definition,native=this.#nativeSource,source=native&&native.binding.selection===captured.selection&&native.binding.body===captured.body&&native.binding.retirement===captured.retirement?native.source:undefined,prior=source?this.#importedTransfer:null,baseline=this.#controller.state.baseline;this.#set({pending:true});
    try{
     const result=await exportJTGOCharacterContent(definition,operation,source);
     if(!this.#current(generation,captured))return false;
     const payloadJson=result.nativeContentJSON??result.report.definitionJSON,payloadFormat=result.nativeContentJSON===null?'dreamecho.character_definition' as const:'jtgo.role_content.v1' as const;
     const preserved=[...(prior?.sidecar.preservedFields??[]),{path:'/dreamechoDefinition',rawJson:result.report.definitionJSON}];
     if(result.report.sourceWorking){const document=parseContentTransferPayloadJson(result.report.sourceWorking);for(const d of result.report.diagnostics){const node=document.nodes.find(n=>n.pointer===d.path);if(node)preserved.push({path:d.path,rawJson:document.text.slice(node.start,node.end)});}}
     const originalPayloadJson=result.report.sourceOriginal??prior?.sidecar.originalPayloadJson;
     const transferEnvelope=await createContentTransfer({kind:'character',originPlatform:'dreamecho',payloadFormat,payloadJson,sourceReference:prior?.sourceReference??(source?{sourceId:null,sourceRevision:null}:{sourceId:baseline?.characterAssetId??null,sourceRevision:baseline?String(baseline.revision):null}),sidecar:{...(originalPayloadJson?{originalPayloadJson}:{}),preservedFields:preserved,diagnostics:[...(prior?.sidecar.diagnostics??[]),...result.report.diagnostics.map(d=>({severity:d.blocking?'error' as const:'warning' as const,code:d.code,path:d.path,message:d.code}))],referenceBindings:prior?.sidecar.referenceBindings??[]}},characterTransferAdapters);
     if(!this.#current(generation,captured))return false;this.#exportBoundary=captured;this.#set({exportResult:result,transferEnvelope,pending:false});return true;
    }
    catch(error){if(this.#current(generation,captured))this.#set({pending:false,error:safeError(error)});return false;}
  }
  downloadJTGO(kind:'jtgo-content'|'jtgo-report'|'jtgo-roundtrip'|'transfer'):void{const result=this.#state.exportResult;if(!result||this.#disposed||!this.#exportBoundary||!same(this.#exportBoundary,boundary(this.#controller))||blocked(this.#controller))return;const text=kind==='transfer'?(this.#state.transferEnvelope?serializeContentTransfer(this.#state.transferEnvelope):null):kind==='jtgo-content'?result.nativeContentJSON:kind==='jtgo-roundtrip'?result.roundtripSourceJSON:JSON.stringify(result.report,null,2);if(text!==null)downloadCharacterImportFile(text,kind);}
  async readTransfer(file:Pick<File,'name'|'size'|'arrayBuffer'>):Promise<boolean>{
    if(this.#disposed||blocked(this.#controller)||this.#state.pending)return false;const captured=boundary(this.#controller);this.#invalidate();if(this.#disposed||!same(captured,boundary(this.#controller)))return false;const generation=this.#generation;this.#set({pending:true});
    try{if(file.size>contentTransferLimits.rawBytes)throw Error();const envelope=await parseContentTransfer(new Uint8Array(await file.arrayBuffer()),characterTransferAdapters);if(!this.#current(generation,captured))return false;if(envelope.kind!=='character')throw Error();const working=beginCharacterImportWorking(envelope.payloadJson);this.#nativeSource=null;this.#sourceBytes=null;this.#importedTransfer=envelope;this.#working=working;this.#set({sourceText:working.text,supplementDescription:'',fileName:file.name,format:envelope.payloadFormat==='jtgo.role_content.v1'?'jtgo_rolecontent':'dreamecho',working:true,editCount:0,pending:false});return true;}
    catch(error){if(this.#current(generation,captured))this.#set({pending:false,error:safeError(error)});return false;}
  }
  async resume(file:Pick<File,'name'|'size'|'text'>):Promise<boolean>{
    if(this.#disposed||blocked(this.#controller)||this.#state.pending)return false;this.#invalidate();const generation=this.#generation,captured=boundary(this.#controller);this.#set({pending:true});
    try{if(file.size>characterWorkingFileLimit)throw new Error();const result=await resumeCharacterImportWorking(await file.text());if(!this.#current(generation,captured))return false;this.#working=result.working;this.#sourceBytes=null;this.#nativeSource=null;this.#importedTransfer=null;this.#set({sourceText:result.working.text,supplementDescription:'',fileName:file.name,format:result.format,profileVersion:result.profileVersion,working:true,editCount:result.working.edits.length,pending:false});return true;}
    catch(error){if(this.#current(generation,captured))this.#set({pending:false,error:safeError(error)});return false;}
  }
  async downloadWorking():Promise<void>{if(this.#disposed||this.#state.pending||!this.#state.format||!this.#working)return;const generation=this.#generation,captured=boundary(this.#controller),working=this.#working,{format,profileVersion}=this.#state;try{const text=await exportCharacterImportWorking(working,format,profileVersion);if(this.#current(generation,captured)&&this.#working===working)downloadCharacterImportFile(text,'working');}catch(error){if(this.#current(generation,captured))this.#set({error:safeError(error)});}}
  async readFile(file:Pick<File,'name'|'size'|'arrayBuffer'>):Promise<boolean>{
    if(this.#disposed||blocked(this.#controller))return false;this.#invalidate();if(this.#disposed)return false;this.#sourceBytes=null;this.#working=null;this.#nativeSource=null;this.#importedTransfer=null;this.#set({sourceText:'',supplementDescription:'',fileName:file.name,working:false,editCount:0});
    if(file.size>sourceLimit){this.#set({error:{code:'SOURCE_PREVIEW_BUDGET_EXCEEDED',pointer:''}});return false;}
    const generation=this.#generation,captured=boundary(this.#controller);this.#set({pending:true});
    try{
      const bytes=new Uint8Array(await file.arrayBuffer());if(!this.#current(generation,captured))return false;
      if(bytes.byteLength>sourceLimit){this.#set({pending:false,error:{code:'SOURCE_PREVIEW_BUDGET_EXCEEDED',pointer:''}});return false;}
      let sourceText:string;try{sourceText=new TextDecoder('utf-8',{fatal:true,ignoreBOM:true}).decode(bytes);}catch{this.#set({pending:false,error:{code:'JSON_INVALID_UTF8',pointer:''}});return false;}
      this.#sourceBytes=bytes;this.#set({sourceText,pending:false});return true;
    }catch{if(this.#current(generation,captured))this.#set({pending:false,error:{code:'IMPORT_FILE_READ_FAILED',pointer:''}});return false;}
  }
  async preview():Promise<boolean>{
    if(this.#disposed||blocked(this.#controller)||this.#state.pending)return false;
    this.#invalidate();const {format,sourceText}=this.#state;if(!format){this.#set({error:{code:'IMPORT_FORMAT_REQUIRED',pointer:''}});return false;}
    const generation=this.#generation,captured=boundary(this.#controller),source=this.#working?.text??this.#sourceBytes??sourceText,profileVersion=this.#state.profileVersion;this.#set({pending:true});
    try{const preview=await previewDreamEchoCharacterImport(source,format,profileVersion,this.#state.supplementDescription);if(!this.#current(generation,captured))return false;this.#working??=beginCharacterImportWorking(sourceText);this.#previewBoundary=captured;this.#set({preview,pending:false,working:true,editCount:this.#working.edits.length});return true;}
    catch(error){if(this.#current(generation,captured))this.#set({pending:false,error:safeError(error)});return false;}
  }
  acknowledgeExclusions(excluded:boolean):void{if(!this.#disposed)this.#set({excluded});}
  acknowledgeReplacement(replacement:boolean):void{if(!this.#disposed)this.#set({replacement});}
  get needsExclusions():boolean{return this.#state.preview?.findings.some(item=>item.disposition==='preserved'||item.disposition==='unsupported')??false;}
  get needsReplacement():boolean{return this.#controller.state.definition!==null;}
  get canAdopt():boolean{return !this.#disposed&&!blocked(this.#controller)&&!this.#state.pending&&!this.#state.adopted&&this.#state.preview?.canAdopt===true&&this.#state.preview.candidate!==null&&this.#previewBoundary!==null&&same(this.#previewBoundary,boundary(this.#controller))&&(!this.needsExclusions||this.#state.excluded)&&(!this.needsReplacement||this.#state.replacement);}
  async adopt():Promise<boolean>{
    if(!this.canAdopt)return false;const preview=this.#state.preview!,captured=this.#previewBoundary!,generation=this.#generation,completionGeneration=generation+(this.#release?1:0),sourceText=this.#state.sourceText,format=this.#state.format,adoption=new AbortController();this.#adoption=adoption;this.#set({pending:true});
    const accepted=await this.#controller.adoptImportedCharacter(preview.candidate!,captured.edit,adoption.signal);if(this.#adoption===adoption)this.#adoption=null;
    // Successful controller adoption advances its selection/edit once. Any additional
    // notification or source/disposal change must not revive the captured report.
    const after=boundary(this.#controller),expected={...captured,selection:captured.selection+1,edit:captured.edit+1};
    if(accepted&&!this.#disposed&&!blocked(this.#controller)&&this.#generation===completionGeneration&&same(after,expected)&&this.#state.sourceText===sourceText&&this.#state.format===format){this.#previewBoundary=after;if(format&&this.#working)this.#nativeSource={binding:after,source:{format,originalText:this.#importedTransfer?.sidecar.originalPayloadJson??this.#working.originalText,workingText:this.#working.text,baseline:structuredClone(preview.candidate!)}};this.#set({preview,pending:false,adopted:true,excluded:false,replacement:false,error:null});return true;}
    if(generation===this.#generation&&!this.#disposed)this.#set({pending:false,error:{code:'IMPORT_ADOPTION_STALE',pointer:''}});return false;
  }
  downloadOriginal():void{if(!this.#disposed&&this.#state.preview)downloadCharacterImportFile(this.#sourceBytes?new Uint8Array(this.#sourceBytes).buffer:this.#working?.originalText??this.#state.preview.sourceText,'original');}
  downloadReport():void{if(!this.#disposed&&this.#state.preview)downloadCharacterImportFile(JSON.stringify(characterImportReport(this.#state.preview),null,2),'report');}
  dispose():void{this.#disposed=true;this.#adoption?.abort();this.#collection?.abort();this.#adoption=null;this.#collection=null;this.#generation++;this.#release?.();this.#release=undefined;this.#sourceBytes=null;this.#working=null;this.#nativeSource=null;this.#importedTransfer=null;this.#exportBoundary=null;this.#previewBoundary=null;this.#set(blank());}
}

/** Reports omit the duplicate full source; exact raw values remain in the per-leaf ledger. */
export function characterImportReport(preview:DreamEchoCharacterImportPreview){const {sourceText,...report}=preview;return report;}
export function downloadCharacterImportFile(content:string|ArrayBuffer,kind:'original'|'report'|'working'|'jtgo-content'|'jtgo-report'|'jtgo-roundtrip'|'transfer'):void{
  const blob=new Blob([content],{type:'application/json;charset=utf-8'}),url=URL.createObjectURL(blob),anchor=document.createElement('a');
  try{anchor.href=url;anchor.download='dreamecho-character-import-'+kind+'.json';anchor.click();}
  finally{anchor.remove();setTimeout(()=>URL.revokeObjectURL(url),0);}
}

export function CharacterImportPreviewReport({preview}:{preview:DreamEchoCharacterImportPreview}){
  const {t,formatNumber}=useStudioI18n(characterCatalog);
  const {t:copy}=useStudioI18n(characterCompletionCatalog);
  const dispositions=['mapped','preserved','unsupported','error'] as const;
  const oldMediaPaths=new Set(['/image/mainAssetId','/image/liveAssetId','/voice/clonedVoiceId','/voice/openingAudioAssetId']);
  const hasOldMedia=preview.format==='wishhh_ugc'&&preview.findings.some(item=>{if(!oldMediaPaths.has(item.pointer)||item.disposition!=='preserved')return false;try{const value:unknown=JSON.parse(item.raw);return typeof value==='string'&&value.length>0;}catch{return false;}});
  return <div className="identity-note">
    <p>{t('import.summary',{bytes:formatNumber(preview.sourceByteLength),count:formatNumber(preview.findings.length)})}</p><p>{copy('previewHash')} <code>{preview.sourceSha256}</code></p>
    <p>{dispositions.map(kind=>t(('import.'+kind) as CharacterCopyKey)+': '+formatNumber(preview.findings.filter(item=>item.disposition===kind).length)).join(' · ')}</p>
    <div style={{overflowX:'auto'}}><table><caption>{t('import.ledger')}</caption><thead><tr><th>{t('import.pointer')}</th><th>{t('import.raw')}</th><th>{t('import.disposition')}</th><th>{t('import.targets')}</th><th>{t('import.reason')}</th></tr></thead><tbody>{preview.findings.map((item,index)=><tr key={item.pointer+'-'+index}><td><code>{item.pointer||t('import.root')}</code></td><td><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{item.raw}</pre></td><td>{t(('import.'+item.disposition) as CharacterCopyKey)}</td><td>{item.targets.map(target=><div key={target}><code>{target}</code></div>)}</td><td>{item.code?t(characterImportCodeKey(item.code)):t('import.noReason')}</td></tr>)}</tbody></table></div>
    <details><summary>{t('import.defaults',{count:formatNumber(preview.generatedDefaults.length)})}</summary><p>{t('import.defaultsNote')}</p><ul>{preview.generatedDefaults.map(target=><li key={target}><code>{target}</code></li>)}</ul></details>
    {preview.authorSupplements?.map(item=><div key={item.target}><strong>{copy('supplementReview')}</strong><p><code>{item.target}</code></p><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{item.value}</pre></div>)}
    {hasOldMedia&&<p role="status">{copy('ugcMediaGuide')}</p>}
    <details><summary>{preview.candidate?.schemaVersion==='5'?copy('candidateV5'):preview.candidate?.schemaVersion==='4'?copy('candidateV4'):t('import.candidate')}</summary><pre style={{whiteSpace:'pre-wrap',overflowWrap:'anywhere'}}>{JSON.stringify(preview.candidate,null,2)}</pre></details>
    {!preview.canAdopt&&<p role="status">{t('import.blocked')}</p>}
  </div>;
}

export function CharacterImportAdoptButton({candidate,disabled,onAdopt}:{candidate:DreamEchoCharacterImportPreview['candidate'];disabled:boolean;onAdopt:()=>void}){
  const {t}=useStudioI18n(characterCatalog);
  return <button type="button" disabled={disabled} onClick={onAdopt}>{candidate?t('import.adoptVersion',{version:candidate.schemaVersion}):t('import.adopt')}</button>;
}

export function CharacterImportPanel({controller}:{controller:CharacterLibrary}){
  const {t}=useStudioI18n(characterCatalog),flow=useMemo(()=>new CharacterImportSession(controller),[controller]),fileInput=useRef<HTMLInputElement>(null);
  const {t:copy}=useStudioI18n(characterCompletionCatalog);
  const [repairPointer,setRepairPointer]=useState(''),[repairRaw,setRepairRaw]=useState('');
  const state=useSyncExternalStore(flow.subscribe,()=>flow.state,()=>flow.state),library=useSyncExternalStore(controller.subscribe,()=>controller.state,()=>controller.state);
  useEffect(()=>{flow.connect();return()=>flow.dispose();},[flow]);
  const disabled=blocked(controller),privacyKey=controller.bodyAuthorizationGeneration+'-'+controller.importRetirementGeneration+'-'+(library.phase==='disposed');
  useEffect(()=>{if(state.fileName===null&&fileInput.current)fileInput.current.value='';},[state.fileName,privacyKey]);
  useEffect(()=>{setRepairPointer('');setRepairRaw('');},[privacyKey,controller]);
  return <details className="identity-note"><summary>{t('import.entry')} · {copy('exportTitle')}</summary><section aria-label={t('import.title')}>
    <h3>{t('import.title')}</h3><p>{t('import.intro')}</p>
    <label>{t('import.format')}<select value={state.format} disabled={disabled} onChange={event=>flow.setFormat(event.target.value as DreamEchoCharacterImportFormat|'')}><option value="">{t('import.selectFormat')}</option>{formats.map(format=><option key={format} value={format}>{t(('import.format.'+format) as CharacterCopyKey)}</option>)}</select></label>
    {state.format==='wishhh_ugc'&&<label>{copy('supplementDescription')}<textarea rows={3} maxLength={8000} value={state.supplementDescription} disabled={disabled||state.pending||state.adopted} onChange={event=>flow.setSupplementDescription(event.target.value)}/><small>{copy('supplementNote')}</small></label>}
    <label>{copy('importVersion')}<select value={state.profileVersion} disabled={disabled||state.pending} onChange={event=>flow.setProfileVersion(event.target.value as '3'|'4'|'5')}><option value="3">{copy('importV3')}</option><option value="4">{copy('importV4')}</option><option value="5">{copy('importV5')}</option></select></label>
    <label>{t('import.file')}<input ref={fileInput} key={privacyKey} type="file" accept=".json,application/json" disabled={disabled} onClick={event=>{event.currentTarget.value='';}} onChange={event=>{const file=event.target.files?.[0];if(file)void flow.readFile(file);}}/></label>
    {state.fileName!==null&&<p>{t('import.fileName')} <span>{state.fileName}</span></p>}
    <label>{t('import.paste')}<textarea rows={8} value={state.sourceText} disabled={disabled} readOnly={state.working} spellCheck={false} onChange={event=>flow.setSource(event.target.value)}/></label>
    {state.working&&<button type="button" disabled={disabled||state.pending} onClick={()=>{flow.setSource('');setRepairPointer('');setRepairRaw('');}}>{copy('workingReset')}</button>}
    <label>{copy('workingResume')}<input key={'working-'+privacyKey} type="file" accept=".json,application/json" disabled={disabled||state.pending} onClick={event=>{event.currentTarget.value='';}} onChange={event=>{const file=event.target.files?.[0];if(file)void flow.resume(file);}}/></label>
    <label>{copy('transferImport')}<input key={'transfer-'+privacyKey} type="file" accept=".json,application/json" disabled={disabled||state.pending} onClick={event=>{event.currentTarget.value='';}} onChange={event=>{const file=event.target.files?.[0];if(file)void flow.readTransfer(file);}}/></label>
    {state.working&&<section aria-label={copy('workingTitle')}><h4>{copy('workingTitle')}</h4><p>{copy('workingNote')}</p><p>{copy('workingCount',{count:state.editCount})}</p><label>{copy('workingPointer')}<input value={repairPointer} maxLength={2048} placeholder="/basic/age" disabled={disabled||state.pending} onChange={event=>setRepairPointer(event.target.value)}/></label><label>{copy('workingValue')}<textarea rows={3} value={repairRaw} maxLength={65536} disabled={disabled||state.pending} spellCheck={false} onChange={event=>setRepairRaw(event.target.value)}/></label><button type="button" disabled={disabled||state.pending||!repairRaw} onClick={()=>{if(flow.repair(repairPointer,repairRaw))setRepairRaw('');}}>{copy('workingApply')}</button><button type="button" disabled={disabled||state.pending||!state.format} onClick={()=>void flow.downloadWorking()}>{copy('workingDownload')}</button></section>}
    <button type="button" disabled={disabled||state.pending} onClick={()=>void flow.preview()}>{t('import.preview')}</button>
    {state.pending&&<p role="status">{t('import.pending')}</p>}
    {state.error&&<p role="alert">{state.error.code==='IMPORT_WORKING_INVALID'?copy('workingError'):t(characterImportCodeKey(state.error.code))} {state.error.pointer&&<code>{state.error.pointer}</code>}</p>}
    {state.preview&&<><CharacterImportPreviewReport preview={state.preview}/><div style={{display:'flex',flexWrap:'wrap',gap:12}}><button type="button" disabled={disabled} onClick={()=>flow.downloadOriginal()}>{t('import.downloadOriginal')}</button><button type="button" disabled={disabled} onClick={()=>flow.downloadReport()}>{t('import.downloadReport')}</button></div>
      {flow.needsExclusions&&<label><input type="checkbox" checked={state.excluded} disabled={disabled||state.pending||state.adopted} onChange={event=>flow.acknowledgeExclusions(event.target.checked)}/>{t('import.excludeAck')}</label>}
      {flow.needsReplacement&&!state.adopted&&<label><input type="checkbox" checked={state.replacement} disabled={disabled||state.pending} onChange={event=>flow.acknowledgeReplacement(event.target.checked)}/>{t('import.replaceAck')}</label>}
      <CharacterImportAdoptButton candidate={state.preview.candidate} disabled={!flow.canAdopt} onAdopt={()=>void flow.adopt()}/>
    </>}
    {state.adopted&&<p role="status">{t('import.adopted')}</p>}
    {library.definition&&<section aria-label={copy('exportTitle')}><h3>{copy('exportTitle')}</h3><p>{copy('exportNote')}</p><button type="button" disabled={disabled||state.pending||controller.hasInvalidDrafts} onClick={()=>void flow.prepareJTGOExport('create_content')}>{copy('exportCreate')}</button><button type="button" disabled={disabled||state.pending||controller.hasInvalidDrafts} onClick={()=>void flow.prepareJTGOExport('update_content')}>{copy('exportUpdate')}</button>
     {state.exportResult&&<><ul>{state.exportResult.report.diagnostics.map((item,i)=><li key={item.path+'-'+i}><code>{item.path||'/'}</code> — {copy(item.code)}</li>)}</ul>{state.exportResult.report.diagnostics.length===0&&<p>{copy('exportNoIssues')}</p>}{state.exportResult.nativeContentJSON===null&&<p role="alert">{copy('exportBlocked')}</p>}<button type="button" disabled={state.exportResult.nativeContentJSON===null||disabled} onClick={()=>flow.downloadJTGO('jtgo-content')}>{copy('exportContent')}</button><button type="button" disabled={disabled} onClick={()=>flow.downloadJTGO('jtgo-report')}>{copy('exportReport')}</button>{state.exportResult.roundtripSourceJSON!==null&&<button type="button" disabled={disabled} onClick={()=>flow.downloadJTGO('jtgo-roundtrip')}>{copy('exportSource')}</button>}{state.transferEnvelope&&<><p>{copy('transferNote')}</p><button type="button" disabled={disabled} onClick={()=>flow.downloadJTGO('transfer')}>{copy('transferExport')}</button></>}</>}
    </section>}
  </section></details>;
}
