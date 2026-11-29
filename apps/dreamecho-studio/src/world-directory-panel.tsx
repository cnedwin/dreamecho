import {useEffect,useSyncExternalStore} from 'react';
import type {ContentCatalogController} from './content-catalog-controller.ts';
import {useStudioI18n} from './i18n.tsx';
import {panelsCatalog} from './panels-i18n.ts';
import {localizeStudioStatus} from './status-i18n.ts';

/** Private current summaries. Opening a card still requires a fresh authorized draft read. */
export function WorldDirectoryPanel({controller,connected,onOpen}:{controller:ContentCatalogController;connected:boolean;onOpen:(packageId:string)=>void|Promise<void>}) {
  const {locale,t,formatNumber,formatDate}=useStudioI18n(panelsCatalog);
  const state=useSyncExternalStore(controller.subscribe,()=>controller.state,()=>controller.state);
  useEffect(()=>{if(connected&&controller.state.phase==='idle')void controller.refresh();},[controller,connected]);
  return <section className="editor-card" aria-label={t('directory.aria')}>
    <h2>{t('directory.title')}</h2>
    <p className="muted">{t('directory.description')}</p>
    <button type="button" disabled={!connected||state.opening||state.phase==='disposed'} onClick={()=>void controller.refresh(state.query?.limit??16)}>{t('directory.refresh')}</button>
    {!connected&&<p role="status">{t('directory.connect')}</p>}
    <p role="status" aria-live="polite">{state.opening?t('directory.opening'):localizeStudioStatus(state.message,locale)}</p>
    {state.page&&<>
      <div aria-label={t('directory.results')} style={{display:'grid',gridTemplateColumns:'repeat(auto-fit,minmax(min(100%,250px),1fr))',gap:12,margin:'16px 0'}}>
        {state.page.items.length===0?<p>{t('directory.empty')}</p>:state.page.items.map(item=><article className="identity-note" key={item.metadata.packageId} style={{minWidth:0,display:'grid',gap:8,alignContent:'start'}}>
          <h3 style={{margin:0,overflowWrap:'anywhere'}}>{item.title}</h3>
          <p style={{margin:0}}>{t('directory.revision',{revision:formatNumber(item.metadata.revision),locale:item.metadata.locale})}</p>
          <small>{t('directory.updated')} <time dateTime={item.updatedAt}>{formatDate(item.updatedAt)}</time></small>
          <details><summary>{t('directory.identity')}</summary><code style={{overflowWrap:'anywhere'}}>{item.metadata.packageId}</code></details>
          <button type="button" disabled={!connected||!controller.canOpen(item.metadata.packageId)} onClick={()=>void controller.open(item.metadata.packageId,onOpen)}>{t('directory.readCurrent')}</button>
        </article>)}
      </div>
      <small>{t('directory.pagination',{limit:formatNumber(state.query?.limit??32),watermark:formatNumber(state.page.watermark)})}</small>
      {state.page.nextCursor&&<div style={{marginTop:12}}><button type="button" disabled={!connected||state.phase!=='ready'||state.opening} onClick={()=>void controller.nextPage()}>{t('directory.next')}</button></div>}
    </>}
  </section>;
}
