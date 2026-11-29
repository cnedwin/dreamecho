import {useEffect,useSyncExternalStore} from 'react';
import {AuthorCapabilityConsent} from './author-capability-consent.tsx';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import type {PerformanceGenerationController} from './performance-generation-controller.ts';
import {generationCatalog,generationMessageKey,generationReasonKey} from './performance-generation-i18n.ts';
import {useStudioI18n} from './i18n.tsx';
import {authorSyntheticDevelopmentDisplay} from './author-synthetic-display.ts';
import{GenerationAdoptionActions}from'./generation-adoption-actions.tsx';

export function PerformanceGenerationPanel({controller,connected,editorVersion='',syntheticDevelopment=authorSyntheticDevelopmentDisplay()}:{controller:PerformanceGenerationController;connected:boolean;editorVersion?:string;syntheticDevelopment?:boolean}){
  const {locale,t}=useStudioI18n(generationCatalog),state=useSyncExternalStore(controller.subscribe,()=>controller.state,()=>controller.state);
  useEffect(()=>controller.observeTarget(),[controller,editorVersion]);
  useEffect(()=>{if(state.phase!=='quoted'||!state.quote)return;const timer=setTimeout(()=>controller.checkQuoteExpiry(),Math.max(1,Date.parse(state.quote.metadata.expiresAt)-Date.now()+1));return()=>clearTimeout(timer);},[controller,state.phase,state.quote]);
  const blocked=!connected||['disposed','forbidden'].includes(state.phase),busy=state.reading||['quoting','accepting'].includes(state.phase);
  const cap=state.readiness?.body.capabilities.find(value=>value.capability===controller.capability);
  const selected=cap?.eligibleOffers.find(value=>value.offerKey===state.offerKey)?.availability;
  const reason=selected?.available===false?selected.reason:cap?.available===false?cap.reason:null;
  const offers=state.account?.body.catalog.definition.kind==='configured'?state.account.body.catalog.definition.offers.filter(value=>value.capability===controller.capability):[];
  const quote=state.quote,price=quote?.terms.price,candidate=state.candidate;
  const recovery=controller.recoveryBundle;
  const funding=state.terminal?.body.funding??state.current?.body.funding??state.admission?.body.funding;
  const fieldName=t(controller.field),limit=t(controller.field==='tags'?'tagsLimit':controller.field==='synopsis'?'synopsisLimit':'descriptionLimit');
  return <section className="generation-panel" aria-label={fieldName+' · '+t('title')}>
    <h3>{fieldName} · {t('title')}</h3><p>{t('intro')}</p>
    {!controller.hasSavedBaseline&&<p>{t('saveFirst')}</p>}
    <button type="button" disabled={blocked||busy||['unknown','cancel_unknown','quote_unknown'].includes(state.phase)} onClick={()=>void controller.loadSources()}>{t('refresh')}</button>
    {!connected&&<p>{t('connect')}</p>}
    <p role="status">{t(generationMessageKey(state.message))}</p>
    <p>{controller.selectedAvailable?t('ready'):reason?t(generationReasonKey(reason)):t('notChecked')}</p>
    {(syntheticDevelopment||selected?.available&&selected.executionKind==='synthetic_fixture')&&<p className="generation-fixture">{t('synthetic')}</p>}
    <p>{state.wallet?.kind==='absent'?t('walletAbsent'):state.wallet?.kind==='existing'?t('wallet')+': '+state.wallet.wallet.availableUnits+' '+t('diamonds'):t('walletUnknown')}</p>
    <div className="generation-fields">
      <label>{t('offer')}<select disabled={blocked} value={state.offerKey} onChange={event=>controller.edit('offerKey',event.target.value)}><option value="">{t('chooseOffer')}</option>{offers.map(value=><option key={value.key} value={value.key}>{value.label[locale==='zh-CN'?'zh':'en']} · {value.fixedDiamondUnits} {t('diamonds')}</option>)}</select></label>
      <label>{t(controller.field==='synopsis'?'worldLocale':'locale')}<input aria-required={controller.field!=='synopsis'} disabled={blocked} readOnly={controller.field==='synopsis'} maxLength={35} value={state.locale} placeholder="zh-CN / en-US" onChange={event=>controller.edit('locale',event.target.value)}/></label>
      <label>{t('tokens')}<input disabled={blocked} inputMode="numeric" maxLength={5} value={state.maxOutputTokens} onChange={event=>controller.edit('maxOutputTokens',event.target.value)}/></label>
      {controller.capability==='ugc_tags'&&<label>{t('maxTags')}<input disabled={blocked} inputMode="numeric" maxLength={2} value={state.maxTags} onChange={event=>controller.edit('maxTags',event.target.value)}/></label>}
    </div>
    <label>{t('instruction')}<textarea disabled={blocked} rows={4} value={state.instruction} onChange={event=>controller.edit('instruction',event.target.value)}/></label><small>{t('instructionNote')}</small><small>{t('inputLimit')}</small>
    <AuthorCapabilityConsent controller={controller} blocked={blocked} zh={locale==='zh-CN'}/>
    <div className="generation-actions"><button type="button" disabled={blocked||!controller.canQuote} onClick={()=>void controller.quote()}>{t('quote')}</button><button type="button" disabled={blocked||!controller.canNewRequest} onClick={()=>controller.newRequest()}>{t('newRequest')}</button></div>
    {quote&&price&&<div className="generation-quote"><strong>{t('base')}: {price.retailBaseUnits} {t('diamonds')}</strong><p>{t('charge')}: {price.chargeUnits} {t('diamonds')} · {t(price.chargeKind==='diamonds'?'paid':price.chargeKind)}</p><p>{t('hardQuota')}: {quote.terms.quota.windows.map(value=>value.hardRemaining===null?t('unlimited'):String(value.hardRemaining)).join(' / ')}</p><p>{quote.terms.quota.freeBasisVersion===null?t('noFree'):t('quota')+': '+quote.terms.quota.windows.map(value=>value.freeRemaining===null?t('unlimited'):String(value.freeRemaining)).join(' / ')}</p><p>{t('expiry')}: <time dateTime={quote.metadata.expiresAt}>{quote.metadata.expiresAt}</time></p><label className="generation-confirm"><input type="checkbox" disabled={blocked||busy} checked={state.confirmed} onChange={event=>controller.confirmQuote(event.target.checked)}/>{t('confirm')}</label><button type="button" className="primary" disabled={blocked||!controller.canAccept} onClick={()=>void controller.accept()}>{t('accept')}</button></div>}
    {funding&&<p>{t('held')}: {funding.money.heldUnits} · {t('captured')}: {funding.money.capturedUnits} · {t('released')}: {funding.money.releasedUnits} {t('diamonds')}</p>}
    <div className="generation-actions">
      {state.quoteOriginal&&<button type="button" disabled={blocked||busy||!!state.admission} onClick={()=>void controller.recoverQuote()}>{t('recoverQuote')}</button>}
      {state.original&&<button type="button" disabled={blocked||busy||state.phase==='cancel_unknown'} onClick={()=>void controller.recover()}>{t('recover')}</button>}
      <button type="button" disabled={blocked||!controller.canInspect} onClick={()=>void controller.readCurrent()}>{t('current')}</button><button type="button" disabled={blocked||!controller.canInspect} onClick={()=>void controller.readTerminal()}>{t('terminal')}</button>
      <button type="button" disabled={blocked||!controller.canReadBody} onClick={()=>void controller.readBody()}>{t('body')}</button>
      <button type="button" disabled={blocked||!controller.canCancel} onClick={()=>void controller.cancel()}>{t('cancel')}</button>
      {state.cancelOriginal&&<button type="button" disabled={blocked||busy} onClick={()=>void controller.recoverCancel()}>{t('recoverCancel')}</button>}
    </div>
    {candidate&&<div className="generation-candidate"><h4>{t('candidate')}</h4>{candidate.payload.kind==='text'?<pre>{candidate.payload.text}</pre>:candidate.payload.tags.length?<ul>{candidate.payload.tags.map((value,index)=><li key={index}>{value}</li>)}</ul>:<p>{t('emptyTags')}</p>}<small>{limit}</small>{controller.inspectOnlyRecovery?<p>{t('inspectOnlyRecovery')}</p>:!controller.canApply&&state.message!=='applied'&&<p>{t('stale')}</p>}</div>}
    <GenerationAdoptionActions controller={controller} connected={connected}/>
    {(state.original||state.quoteOriginal||state.cancelOriginal)&&<details><summary>{t('original')}</summary>{recovery?<><p>{t('recoveryBundleNote')}</p><pre>{canonicalJson(recovery)}</pre></>:[state.quoteOriginal,state.original].filter(Boolean).map((value,index)=><pre key={index}>{canonicalJson(value)}</pre>)}</details>}
    <details><summary>{t('manual')}</summary><label>{t('manualInput')}<textarea rows={4} value={state.manual} disabled={blocked||busy} onChange={event=>controller.edit('manual',event.target.value)}/></label><button type="button" disabled={blocked||busy||!state.manual} onClick={()=>void controller.inspectManual()}>{t('manualRead')}</button></details>
  </section>;
}
