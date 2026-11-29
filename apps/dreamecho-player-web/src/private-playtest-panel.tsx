import {useState} from 'react';
import {parsePrivateJson,validatePrivateWorldQuery} from '../../../packages/dreamecho-ui/src/private-playtest.ts';
import type {PlayerRuntime,PlayerState} from './runtime.ts';
import {playtestPlayerText,type PrivatePlaytestUiLocale} from './private-playtest-i18n.ts';
import './private-playtest-panel.css';
import {PublicSceneStatePanel}from './public-scene-state-panel.tsx';
import {PublicChoiceStatePanel}from './public-choice-state-panel.tsx';

export function PrivatePlaytestEntryPanel({runtime,state,enabled,locale,setLocale}:{runtime:PlayerRuntime;state:PlayerState;enabled:boolean;locale:PrivatePlaytestUiLocale;setLocale:(locale:PrivatePlaytestUiLocale)=>void}){
 const [reference,setReference]=useState(''),[invalid,setInvalid]=useState(false),s=state.privatePlaytest;
 if(!s)return null;
 const t=(key:Parameters<typeof playtestPlayerText>[1])=>playtestPlayerText(locale,key),d=s.descriptor,busy=s.reading||s.phase==='launching'||state.busy,entered=s.receipt!==null;
 const version=d?.kind==='available'?d.grant.version.contentRevision:s.receipt?.entryBinding.origin.version.contentRevision;
 const canContinue=entered&&!s.entry&&!state.playback&&state.run?.result.kind==='committed'&&state.run.result.bodyAvailability==='available';
 const inspectRequired=!!s.original&&(s.phase==='unknown'||s.notice==='unknown'||s.notice==='not_located');
 const visibleRefresh=entered&&!s.entry&&!canContinue;
 const notice=canContinue&&s.notice==='expired'?'expiredContinue':entered&&s.notice==='opened'?'accessReady':s.notice;
 function inspect(){try{const query=validatePrivateWorldQuery(parsePrivateJson(new TextEncoder().encode(reference),16384));setInvalid(false);void runtime.inspectPrivatePlaytestOriginal(query);}catch{setInvalid(true);}}
 const refresh=<button type="button" disabled={busy} onClick={()=>void runtime.refreshPrivatePlaytestEntry()}>{t('refresh')}</button>;
 const references=<>{s.original&&<details><summary>{t('original')}</summary><pre>{JSON.stringify(s.original,null,2)}</pre></details>}<details><summary>{t('paste')}</summary><textarea aria-label={t('original')} maxLength={16384} value={reference} onChange={event=>setReference(event.target.value)}/><button type="button" disabled={busy||!reference||!!s.original} onClick={inspect}>{t('inspect')}</button>{invalid&&<p role="status">{t('invalid')}</p>}</details></>;
 const facts=<dl className="private-playtest-facts"><dt>{t('grantId')}</dt><dd><code>{s.grantId}</code></dd>{version&&<><dt>{t('version')}</dt><dd>{version.revision} · {version.locale}</dd><dt>{t('contentHash')}</dt><dd><code>{version.contentHash}</code></dd></>}{d?.kind==='available'&&<><dt>{t('expires')}</dt><dd><time dateTime={d.grant.expiresAt}>{new Intl.DateTimeFormat(locale,{hour:'2-digit',minute:'2-digit',second:'2-digit'}).format(new Date(d.grant.expiresAt))}</time></dd></>}{s.receipt&&<><dt>{t('worldId')}</dt><dd><code>{s.receipt.instance.instanceId}</code></dd></>}</dl>;
 return <section className={`private-playtest-entry${entered?' is-entered':''}`} aria-label={t('title')}>
  <div className="playtest-entry-heading"><h2>{t('title')}</h2><label><span className="sr-only">{t('interfaceLanguage')}</span><select value={locale} onChange={event=>setLocale(event.target.value as PrivatePlaytestUiLocale)}><option value="en-US">English</option><option value="zh-CN">简体中文</option></select></label></div>
  {!enabled&&<p role="status">{t('disabled')}</p>}
  {entered?<>
   <div className="private-playtest-compact-version">{version&&<span>{t('version')} {version.revision} · {version.locale}</span>}<span>{t('revision')} {state.world?.revision??'—'}</span></div>
   <PublicSceneStatePanel entry={s.entry} locale={locale}/>
   <PublicChoiceStatePanel entry={s.entry} locale={locale}/>
   <p className={`private-playtest-access${['unknown','not_located','rejected','unavailable'].includes(s.notice)?' requires-attention':''}`} role="status" aria-live="polite">{t(notice)}</p>
   {(visibleRefresh||inspectRequired)&&<div className="private-playtest-read-actions">{inspectRequired&&<button type="button" className="primary" disabled={busy} onClick={()=>void runtime.inspectPrivatePlaytestOriginal()}>{t('inspect')}</button>}{visibleRefresh&&refresh}</div>}
   <details className="private-playtest-details"><summary>{t('details')}</summary><div className="private-playtest-details-body"><p>{t('boundary')}</p>{facts}<p>{t('world')}</p>{!visibleRefresh&&refresh}{references}</div></details>
  </>:<>
   <p>{t('boundary')}</p>{facts}
   {s.original?<button type="button" className="primary" disabled={busy} onClick={()=>void runtime.inspectPrivatePlaytestOriginal()}>{t('inspect')}</button>:<div className="private-playtest-read-actions"><button type="button" className="primary" disabled={!enabled||busy||d?.kind!=='available'} onClick={()=>void runtime.enterWorld()}>{t('open')}</button><button type="button" disabled={busy} onClick={()=>void runtime.refreshPrivatePlaytestDescriptor()}>{t('descriptor')}</button></div>}
   {references}<p role="status" aria-live="polite">{t(s.notice)}</p>
  </>}
 </section>;
}
