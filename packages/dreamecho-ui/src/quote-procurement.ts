// These checks validate the complete frozen terms before a quote is displayed.
// They do not authorize procurement or infer an actual supplier charge.
type Obj = Record<string, unknown>;
type Parent = Readonly<{owner: string; input: string; capability: string; role: string; issued: string; expires: string}>;
function invalid(): never { throw new Error('Invalid DreamEcho procurement commitment'); }
function object(v: unknown, fields: readonly string[]): Obj {
  if (!v || typeof v !== 'object' || Array.isArray(v) || Object.getPrototypeOf(v) !== Object.prototype) invalid();
  const o = v as Obj;
  if (Object.keys(o).length !== fields.length || fields.some(k => !Object.hasOwn(o, k))) invalid();
  return o;
}
function list(v: unknown, min: number, max: number): unknown[] { if (!Array.isArray(v) || v.length < min || v.length > max) invalid(); return v; }
function n(v: unknown, min = 0, max = Number.MAX_SAFE_INTEGER): number { if (typeof v !== 'number' || !Number.isSafeInteger(v) || v < min || v > max) invalid(); return v; }
function str(v: unknown, max: number): string { if (typeof v !== 'string' || !v.length || [...v].length > max || /[\u0000-\u001f\u007f\uD800-\uDFFF]/u.test(v)) invalid(); return v; }
function key(v: unknown): string { const s = str(v, 64); if (!/^[a-z][a-z0-9_]*$/.test(s)) invalid(); return s; }
function hash(v: unknown): string { const s = str(v, 71); if (!/^sha256:[0-9a-f]{64}$/.test(s)) invalid(); return s; }
function id(v: unknown, kind: string): string { const s = str(v, 128); if (!new RegExp('^de_' + kind + '_[0-9a-hjkmnp-tv-z]{26}$').test(s)) invalid(); return s; }
function currency(v: unknown): string { const s = str(v, 8); if (!/^[A-Z]{3,8}$/.test(s)) invalid(); return s; }
function instant(v: unknown): bigint {
  const s = str(v, 40), m = /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(?:\.(\d{1,9}))?Z$/.exec(s);
  if (!m) invalid(); const ms = Date.parse(m[1] + 'Z');
  if (!Number.isFinite(ms) || new Date(ms).toISOString().slice(0, 19) !== m[1]) invalid();
  return BigInt(ms) * 1000000n + BigInt((m[2] ?? '').padEnd(9, '0'));
}
function within(v: unknown, p: Parent): void { if (instant(v) <= instant(p.issued) || instant(v) < instant(p.expires)) invalid(); }

export function validateQuoteProcurement(value: unknown, p: Parent): void {
  const discriminator = (value as Obj | null)?.kind;
  if (discriminator === 'capability_execution') {
    const c = object(value, ['kind','schemaVersion','ownerScopeHash','inputHash','capability','requiredRole','policyHash','circuitPolicy','pool','models','knownFailureMaxAttempts','retryBackoffMs','deadlineAt','validUntil']);
    if (c.schemaVersion !== '2' || c.ownerScopeHash !== p.owner || c.inputHash !== p.input || c.capability !== p.capability || c.requiredRole !== p.role) invalid();
    hash(c.policyHash); within(c.validUntil, p); within(c.deadlineAt, p);
    const r = object(c.circuitPolicy, ['key','capability','primaryModelKey','backupModelKeys','knownFailureMaxAttempts','failureThreshold','failureWindowSeconds','cooldownSeconds','halfOpenLeaseSeconds','retryBackoffMs','operationDeadlineMs']);
    key(r.key); key(r.primaryModelKey); const backups = list(r.backupModelKeys, 0, 2).map(key);
    if (new Set(backups).size !== backups.length || backups.includes(r.primaryModelKey as string) || r.capability !== p.capability) invalid();
    n(r.knownFailureMaxAttempts,1,2); n(r.failureThreshold,1,10); n(r.failureWindowSeconds,1,3600); n(r.cooldownSeconds,1,3600); n(r.halfOpenLeaseSeconds,1,120); n(r.retryBackoffMs,0,30000); n(r.operationDeadlineMs,1000,300000);
    if (c.knownFailureMaxAttempts !== r.knownFailureMaxAttempts || c.retryBackoffMs !== r.retryBackoffMs) invalid();
    const b = object(c.pool, ['currency','minorExponent','upperBoundMinor','maxUnknownLiabilityMinor','normalCallLimit','extraCallLimit','explicitBackupConsent','noAdditionalUserCharge','readOnlyPollCallLimit','readOnlyPollUpperBoundMinor']);
    currency(b.currency); n(b.minorExponent,0,9); const upper = n(b.upperBoundMinor,1), unknown = n(b.maxUnknownLiabilityMinor,0,upper), normal = n(b.normalCallLimit,1,4), extra = n(b.extraCallLimit,0,1), poll = n(b.readOnlyPollCallLimit,0,32), pollCost = n(b.readOnlyPollUpperBoundMinor,0,upper);
    if (typeof b.explicitBackupConsent !== 'boolean' || b.noAdditionalUserCharge !== true || (poll === 0) !== (pollCost === 0) || BigInt(poll)*BigInt(pollCost)>BigInt(unknown) || (extra>0 && unknown===0)) invalid();
    const models = list(c.models,1,3), logical = new Set<string>(), actual = new Set<string>();
    if (models.length > backups.length+1 || (!b.explicitBackupConsent && (models.length !== 1 || normal !== 1 || extra !== 0))) invalid();
    for (const [index,v] of models.entries()) {
      const m = object(v, ['logicalModelKey','providerIdentity','providerProfileKey','providerModelKey','deploymentId','deploymentRevision','configurationHash','physicalBindingHash','upperBoundMinor','supplierCurrency','minorExponent','outputRightsEvidenceHash','validUntil']);
      const k = key(m.logicalModelKey), identity = str(m.providerIdentity,256), profile = key(m.providerProfileKey), model = str(m.providerModelKey,256), binding = identity+'\0'+profile+'\0'+model;
      if (k !== (index===0?r.primaryModelKey:backups[index-1]) || logical.has(k) || actual.has(binding) || m.supplierCurrency!==b.currency || m.minorExponent!==b.minorExponent) invalid();
      logical.add(k); actual.add(binding); id(m.deploymentId,'deployment'); n(m.deploymentRevision,1); hash(m.configurationHash); hash(m.physicalBindingHash); hash(m.outputRightsEvidenceHash); n(m.upperBoundMinor,1,upper); within(m.validUntil,p);
      if (!b.explicitBackupConsent && BigInt(unknown)!==BigInt(m.upperBoundMinor as number)+BigInt(poll)*BigInt(pollCost)) invalid();
    }
    return;
  }
  if (discriminator === 'world_actor_cast') {
    const c = object(value, ['kind','schemaVersion','releaseHash','supplierCurrency','supplierPoolMinor','normalCallLimit','extraCallLimit','extraSupplierPoolMinor','explicitPublicOnlyConsent','actors']);
    if (c.schemaVersion!=='1' || p.role!=='PLAYER' || p.capability!=='chat_text' || typeof c.explicitPublicOnlyConsent!=='boolean') invalid();
    hash(c.releaseHash); currency(c.supplierCurrency); const upper=n(c.supplierPoolMinor,1), normal=n(c.normalCallLimit,1,32), extra=n(c.extraCallLimit,0,1), extraUpper=n(c.extraSupplierPoolMinor);
    if ((extra===0)!==(extraUpper===0) || BigInt(upper)+BigInt(extraUpper)>BigInt(Number.MAX_SAFE_INTEGER)) invalid();
    const actors=new Set<string>(), dispatches=new Set<string>(), calls=new Set<string>(), auths=new Set<string>(); let count=0,total=0n;
    for (const v of list(c.actors,1,16)) {
      const a=object(v,['actorCharacterId','mode','privateReadConsentHash','privatePlanningConsentHash','stages']), actor=id(a.actorCharacterId,'character');
      if (actors.has(actor)) invalid(); actors.add(actor);
      const stages=list(a.stages,1,2);
      if (a.mode==='private_then_public') { hash(a.privateReadConsentHash); hash(a.privatePlanningConsentHash); if(stages.length!==2)invalid(); }
      else if (a.mode==='public_only') { if (!c.explicitPublicOnlyConsent || stages.length!==1 || a.privateReadConsentHash!=='' || a.privatePlanningConsentHash!=='') invalid(); }
      else invalid();
      for (const [index,sv] of stages.entries()) {
        const s=object(sv,['stage','dispatchId','providerCallId','modelKey','routeHash','authorizationId','outputRightsHash','supplierUpperBoundMinor','maxOutputTokens']);
        if (s.stage!==(a.mode==='private_then_public'&&index===0?'private_planner':'public_realizer'))invalid();
        const dispatch=id(s.dispatchId,'dispatch'),call=id(s.providerCallId,'providercall'),auth=id(s.authorizationId,'actorstageauth');
        if (dispatches.has(dispatch)||calls.has(call)||auths.has(auth))invalid(); dispatches.add(dispatch);calls.add(call);auths.add(auth);
        key(s.modelKey);hash(s.routeHash);hash(s.outputRightsHash);n(s.maxOutputTokens,1,131072);total+=BigInt(n(s.supplierUpperBoundMinor,1,upper));count++;
      }
    }
    if (count!==normal || total>BigInt(upper))invalid();
    return;
  }
  invalid();
}
