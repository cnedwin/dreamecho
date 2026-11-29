import { useState } from 'react';
import type { ExplicitPreferences, ExplicitPreferencesState } from './preferences.ts';
export function PreferencesPanel({ controller, state, connected }: {
    controller: ExplicitPreferences;
    state: ExplicitPreferencesState;
    connected: boolean;
}) {
    const [reason, setReason] = useState<'inaccurate' | 'outdated'>('outdated');
    const [operationType, setOperationType] = useState<'profile.preference.set' | 'profile.correct' | 'profile.preference.forget'>('profile.preference.set');
    const [key, setKey] = useState('');
    const [fingerprint, setFingerprint] = useState('');
    const fact = state.current?.availability === 'available' ? state.current.views[0]?.facts[0] ?? null : null;
    const busy = state.reading || state.phase === 'saving';
    if (!connected)
        return <p className="muted">Connect a trusted player session to manage your own account preferences. Public story previews do not read private account data.</p>;
    return <div className="preference-card">
        <p className="muted">Choose how your account interface addresses you. This name is not inferred from a story and is not automatically disclosed to characters.</p>
        <div className="preference-current"><span>CURRENT ACCOUNT NAME</span><strong>{fact ? fact.value.text : state.current?.availability === 'cleared' ? 'Forgotten' : state.current?.availability === 'not_initialized' ? 'Not set' : 'Not loaded'}</strong>{fact && <small>Explicitly provided by you · revision {state.profileRevision}</small>}{state.current?.availability === 'cleared' && <small>No name is active · revision {state.profileRevision}</small>}</div>
        <div className="menu-actions"><button disabled={busy} onClick={() => void controller.refresh()}>Refresh account preferences</button>{fact && <><button disabled={busy} onClick={() => void controller.inspectSource()}>View this setting’s source</button><button disabled={!controller.canForget} onClick={() => void controller.forget()}>Forget this name</button></>}</div>
        {fact && <p className="muted">Forgetting removes this account setting and its source. Your independent local input stays unsaved; this does not delete your account or story.</p>}
        <form onSubmit={event => { event.preventDefault(); void controller.save(reason); }}>
            <label>What would you like to be called?<input value={state.input} maxLength={160} autoComplete="off" onChange={event => controller.editAddress(event.target.value)} placeholder="Your preferred name"/></label>
            <small>{[...state.input].length}/80 characters · saved exactly as entered</small>
            {fact && <label>Reason for correction<select value={reason} onChange={event => setReason(event.target.value as 'inaccurate' | 'outdated')}><option value="outdated">My preference changed</option><option value="inaccurate">The previous name was inaccurate</option></select></label>}
            <button className="primary" disabled={!controller.canSave} type="submit">{fact ? 'Correct my preferred name' : 'Save my preferred name'}</button>
            {state.dirty && <p className="muted">Your current input has not been saved.</p>}
        </form>
        <p role="status" className="preference-status">{state.message}</p>
        {state.source?.kind === 'available' && <section className="connection-help" aria-label="Original setting source"><strong>Your explicit account setting</strong><p>{state.source.value.text}</p><p>Provided in account preferences · <time dateTime={state.source.recordedAt}>{new Date(state.source.recordedAt).toLocaleString()}</time></p><small>This source contains your own setting, not a character’s memory or private conversation.</small></section>}
        {state.source?.kind === 'unavailable' && <p className="muted">That original setting source is unavailable. Its private value is not displayed.</p>}
        {state.original && <details open={state.phase === 'unknown'}><summary>Original command · {state.phase}</summary><p><code>{state.original.operationType}</code></p><p><code>{state.original.idempotencyKey}</code></p><p><code>{state.original.requestFingerprint}</code></p><button disabled={busy} onClick={() => void controller.recover()}>Check original command</button>{state.receipt && <p>The original command committed revision {state.receipt.profileRevision}. Its receipt does not establish the current name.</p>}</details>}
        <details><summary>Check a copied original reference</summary><p className="muted">This only checks its original receipt. It never resends a setting or forget request.</p><label>Original operation<select value={operationType} onChange={event => setOperationType(event.target.value as typeof operationType)}><option value="profile.preference.set">Name setting</option><option value="profile.correct">Name correction</option><option value="profile.preference.forget">Forget name</option></select></label><label>Original key<input maxLength={128} value={key} onChange={event => setKey(event.target.value)}/></label><label>Original fingerprint<input maxLength={71} value={fingerprint} onChange={event => setFingerprint(event.target.value)}/></label><button disabled={busy || !/^[A-Za-z0-9_-]{16,128}$/.test(key) || !/^sha256:[a-f0-9]{64}$/.test(fingerprint)} onClick={() => void controller.recover({ operationType, idempotencyKey: key, requestFingerprint: fingerprint })}>Inspect copied reference</button></details>
    </div>;
}
