import { useEffect, useState } from 'react';
import type { DraftSnapshots, DraftSnapshotState } from './draft-snapshots.ts';
import { parseRevisionInput } from './authoring.ts';
import {useStudioI18n} from './i18n.tsx';
import {panelsCatalog} from './panels-i18n.ts';
/** Read and update controls never submit the local cue rehearsal. */
export function DraftRevisionPanel({ controller, state, connected }: {
    controller: DraftSnapshots;
    state: DraftSnapshotState;
    connected: boolean;
}) {
    const {t,formatNumber}=useStudioI18n(panelsCatalog);
    const [packageId, setPackageId] = useState('');
    const [revisionInput, setRevisionInput] = useState('1');
    const [originalKey, setOriginalKey] = useState('');
    const [fingerprint, setFingerprint] = useState('');
    const [replacement, setReplacement] = useState<{controller:DraftSnapshots;state:DraftSnapshotState;discard:object}|null>(null);
    const r = state.revision;
    const savedPackage = state.snapshot?.availability === 'available' ? state.snapshot.package.packageId : state.snapshot?.metadata.packageId;
    const target = packageId || r.baseline?.packageId || savedPackage || '';
    const validTarget = /^de_package_[0-9a-hjkmnp-tv-z]{26}$/.test(target);
    const revision = parseRevisionInput(revisionInput);
    const writing = state.phase === 'saving' || r.phase === 'saving';
    const unresolved = state.phase === 'unknown' || r.phase === 'unknown';
    const readBusy = state.reading || r.reading;
    const unavailable = !connected || writing || readBusy;
    useEffect(()=>setReplacement(null),[controller,state,unavailable,unresolved]);
    const replacementCurrent=replacement?.controller===controller&&replacement.state===state&&!unavailable&&!unresolved;
    function reviewReplacement(){
        const current=controller.state;
        if(unavailable||unresolved||current!==state||!current.revision.loaded)return;
        if((current.revision.baseline?current.revision.dirty:current.dirty)||current.invalidFieldDraftCount>0){
            try{setReplacement({controller,state:current,discard:controller.captureDiscardBoundary('revision')});}catch{return;}
        }else controller.useLoadedRevision();
    }
    return <section className="editor-card" aria-label={t('revision.aria')}>
    <h2>{t('revision.title')}</h2>
    <p className="muted">{t('revision.description')}</p>
    <label>{t('revision.packageId')}<input maxLength={64} value={packageId} placeholder={r.baseline?.packageId ?? savedPackage ?? 'de_package_…'} onChange={event => setPackageId(event.target.value)}/></label>
    {target && <p className="small-note">{t('revision.readTarget')} <code>{target}</code></p>}
    <button disabled={unavailable || !validTarget} onClick={() => void controller.loadDraftHead(target)}>{t('revision.loadCurrent')}</button>
    <label>{t('revision.historicalRevision')}<input type="text" inputMode="numeric" maxLength={16} value={revisionInput} onChange={event => setRevisionInput(event.target.value)}/></label>
    <button disabled={unavailable || !validTarget || revision === null} onClick={() => {
            if (revision !== null)
                void controller.loadRevision(target, revision);
        }}>{t('revision.readHistory')}</button>
    {r.loaded && <div className="identity-note"><p>{t('revision.loaded',{revision:formatNumber(r.loaded.metadata.revision),availability:t(`availability.${r.loaded.availability}`)})}</p><code>{r.loaded.metadata.packageId}</code><p>{t('revision.localText')}</p><button disabled={unavailable || unresolved} onClick={reviewReplacement}>{t('revision.useLoaded')}</button></div>}
    {replacementCurrent&&replacement&&<div role="group" aria-label={t('revision.discardConfirm')} className="identity-note"><p>{t('revision.discardConfirm')}</p><button onClick={()=>{const review=replacement;setReplacement(null);if(review.controller===controller&&review.state===controller.state&&!unavailable&&!unresolved)controller.useLoadedRevision({discard:review.discard});}}>{t('revision.confirmDiscard')}</button><button onClick={()=>setReplacement(null)}>{t('revision.keepLocal')}</button></div>}
    {r.baseline && <div className="identity-note"><p>{t('revision.editing')} <code>{r.baseline.packageId}</code></p><p>{t('revision.baseline',{revision:formatNumber(r.baseline.revision)})}{t(r.dirty?'revision.dirty':'revision.unchanged')}</p><details><summary>{t('revision.baselineTag')}</summary><code>{r.baseline.etag}</code></details></div>}
    {r.phase === 'conflict' && <p role="status">{t('revision.conflict')}</p>}
    {r.phase === 'exhausted' && <p role="status">{t('revision.exhausted')}</p>}
    <button className="primary" disabled={unavailable || unresolved || !r.baseline || !state.definition || r.phase === 'conflict' || r.phase === 'exhausted'} onClick={() => void controller.saveRevision()}>{t('revision.saveNew')}</button>
    {r.original && <details open={r.phase === 'unknown'}><summary>{t('revision.originalReference',{phase:t(`phase.${r.phase}`)})}</summary><p><code>{r.original.packageId}</code></p><p><code>{r.original.idempotencyKey}</code></p><p><code>{r.original.requestFingerprint}</code></p>{r.original.ifMatch && <p>{t('revision.originalTag')} <code>{r.original.ifMatch}</code></p>}<button disabled={unavailable} onClick={() => void controller.recoverUpdate()}>{t('revision.inspectOriginal')}</button>{r.receipt && <p>{t('revision.committed',{revision:formatNumber(r.receipt.metadata.revision),availability:r.snapshot?t(`availability.${r.snapshot.availability}`):t('revision.retired')})}</p>}</details>}
    <details><summary>{t('revision.copySummary')}</summary><p>{t('revision.copyHelp')}</p><label>{t('revision.originalKey')}<input maxLength={128} value={originalKey} onChange={event => setOriginalKey(event.target.value)}/></label><label>{t('revision.originalFingerprint')}<input maxLength={71} value={fingerprint} onChange={event => setFingerprint(event.target.value)}/></label><button disabled={unavailable || !validTarget || !/^[A-Za-z0-9_-]{16,128}$/.test(originalKey) || !/^sha256:[0-9a-f]{64}$/.test(fingerprint)} onClick={() => void controller.recoverUpdate({ packageId: target, idempotencyKey: originalKey, requestFingerprint: fingerprint })}>{t('revision.inspectReference')}</button></details>
  </section>;
}
