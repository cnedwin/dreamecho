import {useEffect, useState, useSyncExternalStore} from 'react';
import {canonicalJson} from '../../../packages/dreamecho-ui/src/fingerprint.ts';
import {useStudioI18n} from './i18n.tsx';
import {entitlementCatalog} from './performance-entitlement-i18n.ts';
import type {PerformanceEntitlementController} from './performance-entitlement-controller.ts';

export function PerformanceEntitlementPanel({controller, connected}: {controller: PerformanceEntitlementController; connected: boolean}) {
  const {t, locale, formatNumber} = useStudioI18n(entitlementCatalog);
  const state = useSyncExternalStore(controller.subscribe, () => controller.state, () => controller.state);
  const [copyStatus, setCopyStatus] = useState<'copied' | 'copyFailed' | null>(null);
  useEffect(() => { setCopyStatus(null); }, [state.contextGeneration]);
  const busy = controller.locked, grant = state.grantDraft, revoke = state.revokeDraft, manual = state.manualDraft;
  const plan = state.subscriptions.find(subscription => subscription.key === grant.subscriptionOfferKey);
  const cleared = state.phase === 'forbidden' || state.phase === 'disposed';
  const original = state.original;
  function copyOriginal(): void {
    if (!original) return;
    const raw = canonicalJson(original), generation = state.contextGeneration;
    void navigator.clipboard.writeText(raw).then(() => {
      if (controller.state.contextGeneration === generation && canonicalJson(controller.state.original) === raw) setCopyStatus('copied');
    }).catch(() => { if (controller.state.contextGeneration === generation) setCopyStatus('copyFailed'); });
  }
  return <section className="editor-card entitlement-workspace" aria-label={t('title')}>
    <h2>{t('title')}</h2><p>{t('intro')}</p><p className="muted">{t('availability')}</p>
    <p role="status" aria-live="polite">{t(`message.${state.message}`)}</p>
    <button disabled={!connected || busy} onClick={() => void controller.loadSources()}>{t('load')}</button>
    {state.sourcePolicy && <p>{t('source', {revision: formatNumber(state.sourcePolicy.revision)})}</p>}
    {!cleared && <div className="entitlement-forms">
      <form onSubmit={event => { event.preventDefault(); void controller.issueGrant(); }}>
        <h3>{t('grant')}</h3><p className="small-note">{t('origin')}</p>
        <label>{t('target')}<input autoComplete="off" spellCheck={false} value={grant.targetPrincipalId} placeholder="de_principal_…" disabled={busy} onChange={event => controller.editGrant('targetPrincipalId', event.target.value)}/></label>
        <label>{t('plan')}<select value={grant.subscriptionOfferKey} disabled={busy} onChange={event => controller.editGrant('subscriptionOfferKey', event.target.value)}>
          <option value="">{t('choose')}</option>
          {grant.subscriptionOfferKey && !plan && <option value={grant.subscriptionOfferKey}>{grant.subscriptionOfferKey}</option>}
          {state.subscriptions.map(subscription => <option key={subscription.key} value={subscription.key}>{subscription.label[locale === 'zh-CN' ? 'zh' : 'en']} · {subscription.key}</option>)}
        </select></label>
        {state.subscriptions.length === 0 && <p className="muted">{t('noPlans')}</p>}
        {plan && <div className="entitlement-plan"><strong>{t('explicitModes')}</strong><p>{plan.grantedModeKeys.map(mode => t(mode)).join(' · ')}</p><p className="small-note">{t('catalogPrice', {currency: plan.price.currency, units: plan.price.minorUnits})}</p></div>}
        <label>{t('validFrom')}<input autoComplete="off" spellCheck={false} value={grant.validFrom} placeholder="YYYY-MM-DDTHH:mm:ssZ" disabled={busy} onChange={event => controller.editGrant('validFrom', event.target.value)}/></label>
        <label>{t('validUntil')}<input autoComplete="off" spellCheck={false} value={grant.validUntil} placeholder="YYYY-MM-DDTHH:mm:ssZ" disabled={busy} onChange={event => controller.editGrant('validUntil', event.target.value)}/></label>
        <p className="small-note">{t('timeHelp')}</p>
        <button className="primary" disabled={!connected || !controller.canGrant} type="submit">{t('grant')}</button>
      </form>
      <form onSubmit={event => { event.preventDefault(); void controller.revokeGrant(); }}>
        <h3>{t('revoke')}</h3><p className="small-note">{t('revokeHelp')}</p>
        <label>{t('target')}<input autoComplete="off" spellCheck={false} value={revoke.targetPrincipalId} placeholder="de_principal_…" disabled={busy} onChange={event => controller.editRevoke('targetPrincipalId', event.target.value)}/></label>
        <label>{t('period')}<input autoComplete="off" spellCheck={false} value={revoke.periodId} placeholder="de_entitlement_period_…" disabled={busy} onChange={event => controller.editRevoke('periodId', event.target.value)}/></label>
        <label>{t('reason')}<select value={revoke.reason} disabled={busy} onChange={event => controller.editRevoke('reason', event.target.value)}>{(['support_request', 'fraud', 'operator_correction', 'development_reset'] as const).map(reason => <option key={reason} value={reason}>{t(reason)}</option>)}</select></label>
        <button disabled={!connected || !controller.canRevoke} type="submit">{t('revoke')}</button>
      </form>
    </div>}
    {original && <details open={state.phase === 'reconciling'}>
      <summary>{t('original')}</summary>
      <dl className="entitlement-reference">{([['operationType', 'operation'], ['targetId', 'originalTarget'], ['idempotencyKey', 'key'], ['requestFingerprint', 'fingerprint'], ['issuerScopeHash', 'issuerScope']] as const).map(([key, label]) => <div key={key}><dt>{t(label)}</dt><dd><code>{original[key]}</code></dd></div>)}</dl>
      <div className="policy-actions"><button disabled={!connected || state.reading || state.phase === 'saving' || cleared} onClick={() => void controller.recover()}>{t('inspect')}</button><button onClick={copyOriginal}>{t('copy')}</button></div>
      {copyStatus && <p role="status">{t(copyStatus)}</p>}
    </details>}
    {state.receipt && state.event && <div className="entitlement-receipt">
      <h3>{t('receipt')}</h3><p>{t('eventRevision', {revision: formatNumber(state.receipt.metadata.entitlementRevision)})}</p><p className="small-note">{t('receiptHelp')}</p>
      <p>{t('target')}: <code>{state.event.targetPrincipalId}</code></p><p>{t('period')}: <code>{state.event.periodId}</code></p>
      {state.event.kind === 'grant' && <><p>{t(state.event.origin === 'development_fixture' ? 'developmentFixtureOrigin' : 'origin')}</p><p>{t('validFrom')}: <time>{state.event.validFrom}</time></p><p>{t('validUntil')}: <time>{state.event.validUntil}</time></p></>}
      {state.event.kind === 'revoke' && <p>{t('reason')}: {t(state.event.reason)}</p>}
      <details><summary>{t('details')}</summary><code>{state.receipt.operationId}</code><code>{state.receipt.metadata.eventHash}</code><code>{state.receipt.metadata.etag}</code></details>
    </div>}
    {!cleared && <details><summary>{t('manual')}</summary><p className="small-note">{t('manualHelp')}</p>
      <label>{t('operation')}<select value={manual.operationType} disabled={busy} onChange={event => { controller.editManual('operationType', event.target.value); controller.editManual('targetId', event.target.value === 'entitlement.grant' ? 'account-entitlement-grants' : ''); }}><option value="entitlement.grant">{t('grantOperation')}</option><option value="entitlement.revoke">{t('revokeOperation')}</option></select></label>
      <label>{t('originalTarget')}<input value={manual.targetId} autoComplete="off" spellCheck={false} disabled={busy || manual.operationType === 'entitlement.grant'} onChange={event => controller.editManual('targetId', event.target.value)}/></label>
      <label>{t('key')}<input value={manual.idempotencyKey} autoComplete="off" spellCheck={false} disabled={busy} onChange={event => controller.editManual('idempotencyKey', event.target.value)}/></label>
      <label>{t('fingerprint')}<input value={manual.requestFingerprint} autoComplete="off" spellCheck={false} disabled={busy} onChange={event => controller.editManual('requestFingerprint', event.target.value)}/></label>
      <label>{t('issuerScope')}<input value={manual.issuerScopeHash} autoComplete="off" spellCheck={false} disabled={busy} onChange={event => controller.editManual('issuerScopeHash', event.target.value)}/></label>
      <button disabled={!connected || !controller.canInspectManual} onClick={() => void controller.inspectManual()}>{t('inspect')}</button>
    </details>}
  </section>;
}
