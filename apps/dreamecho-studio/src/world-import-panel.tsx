import {useEffect,useId,useState,useSyncExternalStore} from 'react';
import {useStudioI18n,type StudioLocale} from './i18n.tsx';
import {SourceLanguageStatus} from './source-language.tsx';
import type {StudioSession} from './session.ts';
import {WorldImportSession,emptyWorldImportState} from './world-import-session.ts';
import {worldImportCatalog,worldImportStatusKey} from './world-import-i18n.ts';
import {WorldImportFindings} from './world-import-findings.tsx';
import './world-import.css';

const noSubscribe=()=>()=>{};
export function WorldImportPanel({studio,controller:provided}:{studio:StudioSession;controller?:WorldImportSession}){
 const {t}=useStudioI18n(worldImportCatalog),id=useId();
 const [owned,setOwned]=useState<WorldImportSession|null>(null);
 useEffect(()=>{if(provided)return;const next=new WorldImportSession(studio);setOwned(next);return()=>next.dispose();},[studio,provided]);
 const controller=provided??owned;
 const state=useSyncExternalStore(controller?.subscribe??noSubscribe,()=>controller?.state??emptyWorldImportState,()=>controller?.state??emptyWorldImportState);
 const [sourceLocale,setSourceLocale]=useState<StudioLocale>(()=>studio.drafts.sourceLocale==='zh-CN'?'zh-CN':'en-US');
 const canPreview=controller?.canPreview??false,canAdopt=controller?.canAdopt??false,preview=state.preview,candidate=preview?.candidate;
 return <details className="world-import-panel"><summary><strong>{t('title')}</strong><span>{t('localOnly')}</span></summary><div className="world-import-body">
  <p>{t('intro')}</p><p className="world-import-note">{t('boundary')}</p>
  <label htmlFor={id+'-file'}>{t('file')}<input id={id+'-file'} type="file" accept="application/json,.json" disabled={!canPreview} onChange={event=>{const file=event.currentTarget.files?.[0];event.currentTarget.value='';if(file&&controller)void controller.readFile(file);}}/></label>
  <label htmlFor={id+'-source'}>{t('paste')}<textarea id={id+'-source'} rows={7} wrap="soft" spellCheck={false} value={state.sourceText} disabled={!canPreview} onChange={event=>controller?.setSourceText(event.currentTarget.value)}/></label>
  <p className="world-import-note">{t('budget')}</p>
  <div className="world-import-actions"><button disabled={!canPreview||!state.sourceText} onClick={()=>void controller?.previewText()}>{t('preview')}</button><button disabled={!canPreview} onClick={()=>{controller?.loadSample();void controller?.previewText();}}>{t('sample')}</button><button disabled={!controller||state.phase==='disposed'} onClick={()=>controller?.setSourceText('')}>{t('clear')}</button></div>
  <p role="status" aria-live="polite">{t(worldImportStatusKey(state))}</p>
  {state.code&&state.code!=='PREVIEW_BLOCKED'&&<details><summary>{t('details')}</summary><code>{state.code}</code><code>{JSON.stringify(state.pointer)}</code></details>}
  {preview&&<><details><summary>{t('sourceDetails')}</summary><dl>{state.fileName&&<><dt>{t('fileName')}</dt><dd>{state.fileName}</dd></>}<dt>{t('bytes')}</dt><dd>{preview.sourceByteLength}</dd><dt>{t('hash')}</dt><dd><code>{preview.sourceSha256}</code></dd></dl></details>
   {candidate&&<section className="world-import-preview" aria-label={t('summary')}><h3>{t('summary')}</h3><dl><dt>{t('storyTitle')}</dt><dd>{candidate.title}</dd><dt>{t('synopsis')}</dt><dd>{candidate.synopsis}</dd><dt>{t('characters')}</dt><dd>{candidate.characters.length}</dd><dt>{t('scenes')}</dt><dd>{candidate.scenes.length}</dd></dl></section>}
   <label>{t('sourceLanguage')}<select value={sourceLocale} disabled={!canAdopt} onChange={event=>setSourceLocale(event.currentTarget.value as StudioLocale)}><option value="en-US">{t('english')}</option><option value="zh-CN">{t('chinese')}</option></select></label><SourceLanguageStatus sourceLocale={sourceLocale}/><p className="world-import-note">{t('languageNote')}</p>
   <button className="world-import-adopt" disabled={!canAdopt} onClick={()=>controller?.adopt({locale:sourceLocale})}>{t('adopt')}</button><p className="world-import-note">{t('adoptNote')}</p>
   {state.confirmDiscard&&<section className="world-import-confirm" aria-label={t('discardTitle')}><h3>{t('discardTitle')}</h3><p>{t('discardBody')}</p><div className="world-import-actions"><button onClick={()=>controller?.cancelConfirmation()}>{t('keep')}</button><button disabled={!canAdopt} onClick={()=>controller?.adopt({discardUnsaved:true,locale:sourceLocale})}>{t('discard')}</button></div></section>}
   <WorldImportFindings findings={preview.findings}/>
  </>}
  <p className="world-import-note">{t('trialLimit')}</p>
 </div></details>;
}
