import {SavedVisualPreview} from './saved-visual-preview.tsx';
import type {StudioSession} from './session.ts';
import {useEffect,useRef,useState,useSyncExternalStore} from 'react';
import type {CharacterAssetAvailable,CharacterAssetOriginalReadQuery} from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import {validateCharacterAssetDefinition} from '../../../packages/dreamecho-ui/src/character-assets.ts';
import type {CharacterLibrary} from './character-library.ts';
import {characterCardFormat,characterCardFormBinding} from './character-card-editor.ts';
import {CharacterCardProfileForm} from './character-card-profile-form.tsx';
import {CharacterCardPrivateForm} from './character-card-private-form.tsx';
import {CharacterCardMediaForm} from './character-card-media-form.tsx';
import {CharacterCardCreationForm} from './character-card-creation-form.tsx';
import {useStudioI18n} from './i18n.tsx';
import {characterCatalog,characterOptionKey,localizeCharacterStatus,type CharacterCopyKey} from './character-i18n.ts';
import {parseRevisionInput} from './authoring.ts';
import {CharacterImportPanel} from './character-import-panel.tsx';
import type {PerformanceGenerationController} from './performance-generation-controller.ts';
import {PerformanceGenerationPanel} from './performance-generation-panel.tsx';
import {characterCompletionCatalog} from './character-completion-i18n.ts';

/** Workspace navigation changes visibility, never ownership of the same role editor's local field drafts. */
export function CharacterLibraryWorkspace({active,...props}:Parameters<typeof CharacterLibraryPanel>[0]&{active:boolean}){
  return <div hidden={!active} inert={!active}><CharacterLibraryPanel {...props}/></div>;
}

/** Private catalog and content editing. Typed extensions are inert data, never executable JSON. */
export function CharacterLibraryPanel({controller,connected,onAdopt,generation:generationControllers,studio,visualActive}:{controller:CharacterLibrary;connected:boolean;studio?:StudioSession;visualActive?:boolean;onAdopt?:(snapshot:CharacterAssetAvailable)=>void|Promise<void>;generation?:Readonly<{description:PerformanceGenerationController;tags:PerformanceGenerationController}>}){
  const {locale,t}=useStudioI18n(characterCatalog);
  const {t:completion}=useStudioI18n(characterCompletionCatalog);
  const state=useSyncExternalStore(controller.subscribe,()=>controller.state,()=>controller.state);
  const [search,setSearch]=useState(''),[tagFilter,setTagFilter]=useState(''),[status,setStatus]=useState<'active'|'archived'|'all'>('active');
  const [tagFilters,setTagFilters]=useState<readonly string[]>([]);
  const [targetInput,setTargetInput]=useState(''),[revision,setRevision]=useState('1'),[operation,setOperation]=useState<'character.create'|'character.update'|'character.archive'>('character.create');
  const [key,setKey]=useState(''),[fingerprint,setFingerprint]=useState(''),[referenceTarget,setReferenceTarget]=useState('');
  const [confirmArchive,setConfirmArchive]=useState(false),[adopting,setAdopting]=useState(false),[adoptMessage,setAdoptMessage]=useState<CharacterCopyKey|''>('');
  const generation=useRef(0);
  useEffect(()=>{generation.current++;return()=>{generation.current++;};},[controller]);
  useEffect(()=>{if(state.phase==='disposed'){setSearch('');setTagFilter('');setTagFilters([]);setTargetInput('');setKey('');setFingerprint('');setReferenceTarget('');setConfirmArchive(false);setAdopting(false);setAdoptMessage('');}},[state.phase]);
  const writing=state.phase==='saving',unknown=state.phase==='unknown',busy=writing||state.reading||adopting,blocked=busy||unknown;
  const definition=state.definition,target=targetInput||state.baseline?.characterAssetId||'',validTarget=/^de_characterasset_[0-9a-hjkmnp-tv-z]{26}$/.test(target),historyRevision=parseRevisionInput(revision);
  let validDefinition=false;try{if(definition){validateCharacterAssetDefinition(definition);validDefinition=true;}}catch{/* Incomplete local fields are editable. */}
  const invalidDraft=controller.hasInvalidDrafts;
  const formBinding=characterCardFormBinding(controller);
  const resetEditor=()=>{setConfirmArchive(false);setAdoptMessage('');};
  const replaceDraft=(action:'new'|'loaded')=>{
    const before=controller.selectionVersion;let discard:object|undefined;
    if(controller.state.dirty||controller.hasInvalidDrafts){discard=controller.captureDiscardBoundary(action);if(!window.confirm(t('library.discardConfirm')))return;}
    const options=discard?{discard}:{};if(action==='new')controller.newCharacter(options);else controller.useLoaded(options);
    if(controller.selectionVersion!==before)resetEditor();
  };
  const currentFilters=tagFilter&&!tagFilters.includes(tagFilter)?[...tagFilters,tagFilter]:tagFilters;
  const listQuery={search,tags:currentFilters,status,limit:16,cursor:null};
  const validFilter=tagFilter.length>0&&[...tagFilter].length<=40&&!/[\u0000-\u001f\u007f]/.test(tagFilter)&&!/^\s*$/.test(tagFilter)&&tagFilters.length<16&&!tagFilters.includes(tagFilter);
  const validQuery=currentFilters.length<=16&&(!tagFilter||tagFilters.includes(tagFilter)||validFilter);
  async function adopt(){const selected=controller.pick();if(!selected||!onAdopt||adopting)return;const frame=generation.current;setAdopting(true);setAdoptMessage('');try{await onAdopt(selected);if(generation.current===frame&&controller.state.phase!=='disposed')setAdoptMessage('library.adoptSuccess');}catch{if(generation.current===frame&&controller.state.phase!=='disposed')setAdoptMessage('library.adoptFailure');}finally{if(generation.current===frame)setAdopting(false);}}
  return <section className="editor-card" aria-label={t('library.aria')}>
    <h2>{t('library.title')}</h2><p className="muted">{t('library.intro')}</p>
    <CharacterImportPanel controller={controller}/>
    <form style={{display:'flex',flexWrap:'wrap',gap:12,alignItems:'end'}} onSubmit={event=>{event.preventDefault();if(validQuery)void controller.search(listQuery);}}>
      <label style={{flex:'1 1 220px'}}>{t('library.search')}<input maxLength={256} value={search} onChange={event=>setSearch(event.target.value)}/></label>
      <label style={{flex:'1 1 160px'}}>{t('library.tagFilter')}<input maxLength={80} value={tagFilter} onChange={event=>setTagFilter(event.target.value)}/></label>
      <button type="button" disabled={!validFilter||state.searching} onClick={()=>{setTagFilters([...tagFilters,tagFilter]);setTagFilter('');}}>{completion('addFilter')}</button>
      <label>{t('library.status')}<select value={status} onChange={event=>setStatus(event.target.value as typeof status)}>{(['active','archived','all'] as const).map(value=><option key={value} value={value}>{t(characterOptionKey(value))}</option>)}</select></label>
      <button disabled={!connected||adopting||!validQuery}>{t('library.searchButton')}</button>
      <button type="button" disabled={blocked} onClick={()=>replaceDraft('new')}>{t('library.new')}</button>
    </form>
    {tagFilters.length>0&&<div aria-label={completion('allFilters')}><small>{completion('allFilters')}</small>{tagFilters.map(tag=><button type="button" key={tag} aria-label={completion('removeFilter')+': '+tag} onClick={()=>setTagFilters(tagFilters.filter(value=>value!==tag))}>{tag} ×</button>)}</div>}
    {!connected&&<p role="status">{t('library.connect')}</p>}
    {state.searching&&<p role="status">{t('library.reading')}</p>}
    {state.page&&<div aria-label={t('library.results')} style={{display:'grid',gap:8,margin:'16px 0'}}>
      {state.page.items.length===0?<p>{t('library.emptyPage')}</p>:state.page.items.map(item=><button type="button" key={item.metadata.characterAssetId} disabled={blocked||!connected} onClick={()=>{setTargetInput('');void controller.open(item.metadata.characterAssetId);}} style={{textAlign:'left',padding:14,minHeight:64}}><strong>{item.displayName}</strong><span style={{display:'block',fontSize:12,marginTop:6}}>{item.publicDescription}</span><small>{t('library.itemMeta',{revision:item.metadata.revision,status:t(characterOptionKey(item.metadata.status)),tags:item.tags.join(' · ')||t('library.noTags')})}</small></button>)}
      <small>{t('library.watermark',{watermark:state.page.watermark})}</small>
      {state.page.nextCursor&&<button disabled={!connected||state.searching||adopting} onClick={()=>void controller.search({...state.query!,cursor:state.page!.nextCursor})}>{t('library.nextPage')}</button>}
    </div>}
    <div style={{display:'flex',flexWrap:'wrap',gap:12,margin:'18px 0'}}><label style={{flex:'1 1 280px'}}>{t('library.characterId')}<input value={targetInput} placeholder={state.baseline?.characterAssetId??'de_characterasset_…'} maxLength={64} onChange={event=>setTargetInput(event.target.value)}/></label><button disabled={!connected||blocked||!validTarget} onClick={()=>void controller.open(target)}>{t('library.load')}</button></div>
    {definition&&<form onSubmit={event=>{event.preventDefault();void controller.save();}} style={{display:'grid',gap:16}}>
      <div className="identity-note"><p>{t('library.format',{format:characterCardFormat(definition)==='v5'?completion('profileV5'):characterCardFormat(definition)==='v4'?completion('profileV4'):t(characterCardFormat(definition)==='legacy-v1'?'library.formatV1':characterCardFormat(definition)==='v2'?'library.formatV2':'library.basePreset')})}</p>{['legacy-v1','v2'].includes(characterCardFormat(definition))&&<><p>{t('library.legacyNote')}</p><button type="button" disabled={!connected||blocked||controller.archived||invalidDraft} onClick={()=>controller.applyBasePreset()}>{t('library.applyBasePreset')}</button></>}<p>{t('library.v2Note')}</p>{!['v4','v5'].includes(characterCardFormat(definition))&&<><p>{completion('capacityNote')}</p><button type="button" disabled={blocked||controller.archived||invalidDraft} onClick={()=>controller.enableJTGOProfile()}>{completion('enableV4')}</button></>}{characterCardFormat(definition)!=='v5'&&<><p>{completion('capacityV5')}</p><button type="button" disabled={blocked||controller.archived||invalidDraft} onClick={()=>controller.enableKnowledgeV5()}>{completion('enableV5')}</button></>}</div>
      <div key={controller.selectionVersion+'-'+characterCardFormat(definition)} className="character-card-editor">
        <CharacterCardProfileForm definition={definition} disabled={controller.archived} {...formBinding}/>
        <CharacterCardPrivateForm definition={definition} disabled={controller.archived} {...formBinding}/>
        <CharacterCardMediaForm definition={definition} disabled={controller.archived} {...formBinding}/>
        <CharacterCardCreationForm definition={definition} disabled={controller.archived} {...formBinding}/>
      </div>
      {(!validDefinition||invalidDraft)&&<p role="status">{t('library.validation')}</p>}
      {state.baseline&&<div className="identity-note"><p><code>{state.baseline.characterAssetId}</code></p><p>{t('library.baseline',{revision:state.baseline.revision,status:t(characterOptionKey(state.baseline.status)),dirty:state.dirty?t('library.unsaved'):''})}</p><details><summary>{t('library.exactTag')}</summary><code>{state.baseline.etag}</code></details></div>}
      {controller.archived&&<p role="status">{t('library.archivedNote')}</p>}
      <button className="primary" disabled={!connected||blocked||state.phase==='conflict'||controller.archived||!validDefinition||invalidDraft}>{t(state.baseline?'library.saveRevision':'library.save')}</button>
      {onAdopt&&<button type="button" disabled={!connected||blocked||!controller.pick()||invalidDraft} onClick={()=>void adopt()}>{t('library.use')}</button>}
      {state.baseline?.status==='active'&&!controller.archived&&<button type="button" disabled={!connected||blocked||state.dirty||invalidDraft} onClick={()=>setConfirmArchive(true)}>{t('library.archive')}</button>}
      {confirmArchive&&<div className="identity-note"><p>{t('library.archiveNote')}</p><button type="button" disabled={!connected||blocked||state.dirty} onClick={()=>{setConfirmArchive(false);void controller.archive();}}>{t('library.archiveConfirm')}</button><button type="button" onClick={()=>setConfirmArchive(false)}>{t('library.keepActive')}</button></div>}
    </form>}
    {definition&&studio&&<SavedVisualPreview studio={studio} connected={connected} active={visualActive===true} kind="character"/>}
    {definition&&generationControllers&&<div className="generation-grid"><PerformanceGenerationPanel controller={generationControllers.description} connected={connected} editorVersion={`${controller.selectionVersion}:${controller.importDraftVersion}:${controller.bodyAuthorizationGeneration}:${controller.importRetirementGeneration}`}/><PerformanceGenerationPanel controller={generationControllers.tags} connected={connected} editorVersion={`${controller.selectionVersion}:${controller.importDraftVersion}:${controller.bodyAuthorizationGeneration}:${controller.importRetirementGeneration}`}/></div>}
    {adoptMessage&&<p role="status">{t(adoptMessage)}</p>}
    <div className="identity-note" role="status"><p>{localizeCharacterStatus(state.message,locale)}</p>{state.phase==='unknown'&&<p>{t('library.unknownNote')}</p>}{state.phase==='conflict'&&<p>{t('library.conflictNote')}</p>}</div>
    <details><summary>{t('library.history')}</summary><label>{t('library.revision')}<input inputMode="numeric" value={revision} maxLength={16} onChange={event=>setRevision(event.target.value)}/></label><button disabled={!connected||blocked||!validTarget||historyRevision===null} onClick={()=>{if(historyRevision!==null)void controller.loadRevision(target,historyRevision);}}>{t('library.readRevision')}</button></details>
    {state.loaded&&<div className="identity-note"><p>{t('library.loaded',{revision:state.loaded.metadata.revision,status:t(characterOptionKey(state.loaded.metadata.status)),availability:t(characterOptionKey(state.loaded.availability))})}</p><code>{state.loaded.metadata.characterAssetId}</code><p>{t('library.loadedNote')}</p><button disabled={blocked} onClick={()=>replaceDraft('loaded')}>{t('library.useLoaded')}</button></div>}
    {state.original&&<details open={unknown}><summary>{t('library.original',{phase:t(characterOptionKey(state.phase))})}</summary><p><code>{state.original.operationType} · {state.original.targetId}</code></p><p><code>{state.original.idempotencyKey}</code></p><p><code>{state.original.requestFingerprint}</code></p><button disabled={!connected||busy} onClick={()=>void controller.recover()}>{t('library.inspectOriginal')}</button>{state.receipt&&<p>{t('library.knownCommit',{revision:state.receipt.metadata.revision})}</p>}</details>}
    <details><summary>{t('library.copied')}</summary><label>{t('library.operation')}<select value={operation} onChange={event=>setOperation(event.target.value as typeof operation)}>{(['character.create','character.update','character.archive'] as const).map(value=><option value={value} key={value}>{t(characterOptionKey(value))}</option>)}</select></label>{operation!=='character.create'&&<label>{t('library.originalAssetId')}<input maxLength={64} value={referenceTarget} onChange={event=>setReferenceTarget(event.target.value)}/></label>}<label>{t('library.originalKey')}<input maxLength={128} value={key} onChange={event=>setKey(event.target.value)}/></label><label>{t('library.originalFingerprint')}<input maxLength={71} value={fingerprint} onChange={event=>setFingerprint(event.target.value)}/></label><button disabled={!connected||blocked||!/^[A-Za-z0-9_-]{16,128}$/.test(key)||!/^sha256:[0-9a-f]{64}$/.test(fingerprint)||(operation!=='character.create'&&!/^de_characterasset_[0-9a-hjkmnp-tv-z]{26}$/.test(referenceTarget))} onClick={()=>void controller.recover({operationType:operation,targetId:operation==='character.create'?'character-assets':referenceTarget,idempotencyKey:key,requestFingerprint:fingerprint} as CharacterAssetOriginalReadQuery)}>{t('library.inspectReadOnly')}</button></details>
  </section>;
}


