import {useEffect,useRef,useState,useSyncExternalStore}from 'react';
import type {CharacterAssetMetadata,ContentDefinition}from '../../../packages/dreamecho-sdk-typescript/generated/types.ts';
import type {CharacterLibrary}from './character-library.ts';
import {useStudioI18n}from './i18n.tsx';
import {worldCharacterPickerCatalog}from './world-character-picker-i18n.ts';

type Props=Readonly<{controller:CharacterLibrary;definition:ContentDefinition;connected:boolean;disabled:boolean;editorOpen:boolean;onSelect:(metadata:CharacterAssetMetadata)=>Promise<void>;onCreate:()=>void}>;

/** The picker never manufactures an asset reference or overwrites the role editor.
 * The parent rereads the exact saved version under its captured world/session frame. */
export function WorldCharacterPicker({controller,definition,connected,disabled,editorOpen,onSelect,onCreate}:Props){
 const {t}=useStudioI18n(worldCharacterPickerCatalog);
 const state=useSyncExternalStore(controller.subscribe,()=>controller.state,()=>controller.state);
 const [search,setSearch]=useState(''),[tags,setTags]=useState(''),[selecting,setSelecting]=useState<string|null>(null),[failed,setFailed]=useState(false);
 const [submitted,setSubmitted]=useState<string|null>(null);
 const queryKey=(query:{search:string;tags:readonly string[];status:string;limit:number})=>JSON.stringify([query.search,query.tags,query.status,query.limit]);
 const ownPage=submitted!==null&&!state.searching&&state.query&&queryKey(state.query)===submitted?state.page:null;
 const generation=useRef(0),blocked=disabled||!connected||state.phase==='disposed'||selecting!==null;
 useEffect(()=>{generation.current++;setSelecting(null);setFailed(false);return()=>{generation.current++;};},[controller,definition,disabled]);
 useEffect(()=>{setSubmitted(null);},[controller]);
 useEffect(()=>{if(state.phase==='disposed'){setSearch('');setTags('');setSubmitted(null);setSelecting(null);setFailed(false);}},[state.phase]);
 async function pick(metadata:CharacterAssetMetadata){
  if(blocked||metadata.status!=='active')return;
  const frame=++generation.current;setSelecting(metadata.characterAssetId);setFailed(false);
  try{await onSelect(metadata);}catch{if(generation.current===frame&&controller.state.phase!=='disposed')setFailed(true);}
  finally{if(generation.current===frame){setSelecting(null);}}
 }
 return <section className="world-character-picker" aria-label={t('title')}>
  <h3>{t('title')}</h3><p>{t('description')}</p>
  <form onSubmit={event=>{event.preventDefault();if(!blocked){const query={search,tags:tags.split(',').map(x=>x.trim()).filter(Boolean),status:'active' as const,limit:16,cursor:null};setSubmitted(queryKey(query));void controller.search(query);}}}>
   <label>{t('search')}<input value={search} maxLength={256} disabled={blocked} onChange={e=>setSearch(e.target.value)}/></label>
   <label>{t('tags')}<input value={tags} maxLength={1024} disabled={blocked} onChange={e=>setTags(e.target.value)}/></label>
   <div className="world-edit-actions"><button disabled={blocked||state.searching}>{t('searchButton')}</button><button type="button" disabled={blocked} onClick={onCreate}>{t(editorOpen?'close':'create')}</button></div>
  </form>
  {!connected&&<p role="status">{t('connect')}</p>}{selecting&&<p role="status">{t('loading')}</p>}{failed&&<p role="alert">{t('failed')}</p>}
  {ownPage&&<div className="world-character-picker-results">{ownPage.items.length===0?<p>{t('empty')}</p>:ownPage.items.filter(item=>item.metadata.status==='active').map(item=>{
   const selected=definition.characterReferences?.some(r=>r.characterAssetId===item.metadata.characterAssetId&&r.revision===item.metadata.revision&&r.contentHash===item.metadata.contentHash);
   return <article key={item.metadata.characterAssetId} className="identity-note"><h4>{item.displayName}</h4><p>{item.publicDescription}</p><p>{item.tags.join(' · ')}</p><small>{t('current',{revision:item.metadata.revision})}</small><button type="button" disabled={blocked||selected||definition.characters.length>=64} onClick={()=>void pick(item.metadata)}>{selected?t('already'):t('add')}</button></article>;
  })}</div>}
  {ownPage?.nextCursor&&<button type="button" disabled={blocked||state.searching} onClick={()=>void controller.search({...state.query!,cursor:ownPage.nextCursor})}>{t('more')}</button>}
  <p className="muted">{t('source')}</p>
 </section>;
}
