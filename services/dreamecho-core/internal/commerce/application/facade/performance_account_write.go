package facade

import (
	"bytes"
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"encoding/json"
	"sort"
	"time"
)

func accountCloneControl(v domain.PerformanceAccountControl) domain.PerformanceAccountControl {
	if v.EntitlementOperationID != nil {
		p := *v.EntitlementOperationID
		v.EntitlementOperationID = &p
	}
	if v.PreferenceOperationID != nil {
		p := *v.PreferenceOperationID
		v.PreferenceOperationID = &p
	}
	v.RetainedPeriodOperationIDs = append([]string{}, v.RetainedPeriodOperationIDs...)
	return v
}
func (s *PerformanceAccountService) writeRecord(a PerformanceActor, target, kind, targetID, key, fp string, tag *string, request []byte, rows domain.PerformanceAccountRows, now time.Time) (domain.PerformanceAccountWriteRecord, error) {
	owner, e := accountScope(a, target)
	if e != nil {
		return domain.PerformanceAccountWriteRecord{}, e
	}
	issuer, e := accountScope(a, a.PrincipalID)
	if e != nil {
		return domain.PerformanceAccountWriteRecord{}, e
	}
	id := s.options.NewID("operation")
	if !accountValidID(id, "operation") {
		return domain.PerformanceAccountWriteRecord{}, ErrPerformanceAccountUnavailable
	}
	old := accountCloneControl(rows.Control)
	next := accountCloneControl(old)
	next.Exists = true
	next.OwnerScopeHash = owner
	return domain.PerformanceAccountWriteRecord{OperationID: id, OperationType: kind, TargetID: targetID, TargetPrincipalID: target, IdempotencyKey: key, RequestFingerprint: fp, OwnerScopeHash: owner, IssuerScopeHash: issuer, IfMatch: tag, CanonicalRequestJSON: append([]byte{}, request...), RecordedAt: now, ExpectedControl: old, NextControl: next, AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureGrantsEnabled}, nil
}
func accountReplayPreference(v PerformanceAccountOriginal) (PerformancePreferenceWrite, error) {
	var r PerformancePreferenceWrite
	if json.Unmarshal(v.CanonicalResponseJSON, &r) != nil {
		return r, ErrPerformanceAccountUnavailable
	}
	r.CanonicalResponseJSON = append([]byte{}, v.CanonicalResponseJSON...)
	r.ResponseHash = v.ResponseHash
	return r, nil
}
func accountReplayEntitlement(v PerformanceAccountOriginal) (AccountEntitlementWrite, error) {
	var r AccountEntitlementWrite
	if json.Unmarshal(v.CanonicalResponseJSON, &r) != nil {
		return r, ErrPerformanceAccountUnavailable
	}
	r.CanonicalResponseJSON = append([]byte{}, v.CanonicalResponseJSON...)
	r.ResponseHash = v.ResponseHash
	return r, nil
}
func accountSameCommand(request any, canonical []byte, fp, computed string) bool {
	raw, e := accountCanonical(request)
	return e == nil && bytes.Equal(raw, canonical) && fp == computed
}

func (s *PerformanceAccountService) ReplacePreferences(ctx context.Context, a PerformanceActor, c ReplacePerformancePreferencesCommand, ad PreferenceAdmissionSnapshot) (PerformancePreferenceWrite, error) {
	empty := PerformancePreferenceWrite{}
	if !s.ready() {
		return empty, ErrPerformanceAccountUnavailable
	}
	if a.RequiredRole != "PLAYER" {
		return empty, ErrPerformanceAccountInvalid
	}
	decoded, e := s.DecodePreferences(c.CanonicalRequestJSON, c.IdempotencyKey, c.IfMatch)
	if e != nil || !accountSameCommand(c.Request, c.CanonicalRequestJSON, c.RequestFingerprint, decoded.RequestFingerprint) {
		return empty, ErrPerformanceAccountInvalid
	}
	c = decoded
	q := PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: c.Request.OwnerScopeHash}
	original, e := s.InspectOriginal(ctx, a, q)
	if e != nil {
		return empty, e
	}
	if original.Located {
		return accountReplayPreference(original)
	}
	if e = s.LockAccount(ctx, a, a.PrincipalID, AccountWriteLock); e != nil {
		return empty, e
	}
	rows, e := s.rows(ctx, a, a.PrincipalID)
	if e != nil {
		return empty, e
	}
	now, e := s.store.ReadClock(ctx)
	if e != nil {
		return empty, e
	}
	if rows.Preferences.Metadata.ETag != c.IfMatch {
		return empty, ErrPerformancePreferenceConflict
	}
	if rows.Control.EntitlementRevision != c.Request.EntitlementRevision || ad.ExpectedEntitlementRevision != c.Request.EntitlementRevision {
		return empty, ErrPerformanceEntitlementConflict
	}
	if ad.PublicCatalogTag != c.Request.CatalogTag {
		return empty, ErrPerformanceCatalogConflict
	}
	if ad.OwnerScopeHash != rows.OwnerScopeHash || !bytes.Equal(accountJSON(ad.AcceptedDefinition), accountJSON(c.Request.Definition)) || len(ad.CanonicalCatalogJSON) > 262144 || !s.validSchemaRaw("CustomerPerformanceCatalogDefinitionV1", ad.CanonicalCatalogJSON) || (ad.AdmissionValidUntil != nil && !ad.AdmissionValidUntil.After(now)) {
		return empty, ErrPerformanceSelectionUnavailable
	}
	catalog, e := accountCanonicalRaw(ad.CanonicalCatalogJSON)
	if e != nil || `"dreamecho-capability-catalog-`+accountHashBytes(catalog)[7:]+`"` != ad.PublicCatalogTag {
		return empty, ErrPerformanceCatalogConflict
	}
	if rows.Control.PreferenceRevision >= domain.MaxPerformanceAccountCounter {
		return empty, ErrPerformanceAccountExhausted
	}
	record, e := s.writeRecord(a, a.PrincipalID, q.OperationType, q.TargetID, c.IdempotencyKey, c.RequestFingerprint, &c.IfMatch, c.CanonicalRequestJSON, rows, now)
	if e != nil {
		return empty, e
	}
	revision := rows.Control.PreferenceRevision + 1
	updated := now.UTC().Format(time.RFC3339Nano)
	m, e := accountPreferenceMetadata(a.PrincipalID, rows.OwnerScopeHash, revision, c.Request.Definition, &updated)
	if e != nil {
		return empty, e
	}
	v := PerformancePreferenceWrite{Kind: "located", Receipt: PerformancePreferenceReceipt{OperationID: record.OperationID, OperationType: q.OperationType, TargetID: q.TargetID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, PreviousMetadata: rows.Preferences.Metadata, Metadata: m, AcceptedCatalogTag: c.Request.CatalogTag, AcceptedEntitlementRevision: c.Request.EntitlementRevision, OwnerScopeHash: rows.OwnerScopeHash}, Snapshot: PerformancePreferenceSnapshot{Metadata: m, Definition: domain.ClonePerformancePreferences(c.Request.Definition)}}
	raw, e := accountCanonical(v)
	if e != nil || len(raw) > 65536 || !s.validSchemaRaw("PerformancePreferenceWriteResultV1", raw) {
		return empty, ErrPerformanceAccountUnavailable
	}
	v.CanonicalResponseJSON = raw
	v.ResponseHash = accountHashBytes(raw)
	record.CanonicalResponseJSON = append([]byte{}, raw...)
	record.ResponseHash = v.ResponseHash
	record.NextControl.PreferenceRevision = revision
	record.NextControl.PreferenceOperationID = &record.OperationID
	definition, _ := accountCanonical(c.Request.Definition)
	out, e := s.store.WritePreferences(ctx, a, domain.PersistPerformancePreferences{Record: record, AcceptedPolicy: ad.SourcePolicy, CanonicalCatalogJSON: catalog, DefinitionJSON: definition, AdmissionValidUntil: ad.AdmissionValidUntil, Result: v})
	if e != nil {
		return empty, e
	}
	proof := PerformanceAccountOriginal{Located: true, OperationType: q.OperationType, TargetID: q.TargetID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, TargetPrincipalID: a.PrincipalID, OwnerScopeHash: rows.OwnerScopeHash, IssuerScopeHash: record.IssuerScopeHash, IfMatch: &c.IfMatch, CanonicalRequestJSON: c.CanonicalRequestJSON, CanonicalResponseJSON: out.CanonicalResponseJSON, ResponseHash: out.ResponseHash}
	if !accountTypedResponseMatches(out, out.CanonicalResponseJSON) || s.validateOriginal(a, q, proof) != nil {
		return empty, ErrPerformanceAccountUnavailable
	}
	return out, nil
}
func (s *PerformanceAccountService) validSchemaRaw(name string, raw []byte) bool {
	return s != nil && s.validator != nil && s.validator.Validate("#/$defs/"+name, raw) == nil
}
func (s *PerformanceAccountService) Grant(ctx context.Context, a PerformanceActor, c GrantAccountEntitlementCommand, approved ApprovedSubscriptionSnapshot) (AccountEntitlementWrite, error) {
	empty := AccountEntitlementWrite{}
	if !s.ready() {
		return empty, ErrPerformanceAccountUnavailable
	}
	if a.RequiredRole != "OPERATOR" {
		return empty, ErrPerformanceAccountInvalid
	}
	decoded, e := s.DecodeGrant(c.CanonicalRequestJSON, c.IdempotencyKey, c.IfMatch)
	if e != nil || !accountSameCommand(c.Request, c.CanonicalRequestJSON, c.RequestFingerprint, decoded.RequestFingerprint) {
		return empty, ErrPerformanceAccountInvalid
	}
	c = decoded
	q := PerformanceAccountOriginalQuery{OperationType: "entitlement.grant", TargetID: "account-entitlement-grants", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, IssuerScopeHash: c.Request.IssuerScopeHash}
	old, e := s.InspectOriginal(ctx, a, q)
	if e != nil {
		return empty, e
	}
	if old.Located {
		return accountReplayEntitlement(old)
	}
	if c.Request.Origin == "development_fixture" && !s.options.DevelopmentFixtureGrantsEnabled {
		return empty, ErrPerformanceOriginUnavailable
	}
	if e = s.LockAccount(ctx, a, c.Request.TargetPrincipalID, AccountWriteLock); e != nil {
		return empty, e
	}
	rows, e := s.rows(ctx, a, c.Request.TargetPrincipalID)
	if e != nil {
		return empty, e
	}
	now, e := s.store.ReadClock(ctx)
	if e != nil {
		return empty, e
	}
	from, e := domain.ParsePerformanceTimestamp(c.Request.ValidFrom)
	if e != nil {
		return empty, e
	}
	until, e := domain.ParsePerformanceTimestamp(c.Request.ValidUntil)
	if e != nil {
		return empty, e
	}
	if e = domain.ValidatePerformanceGrantWindow(from, until, now); e != nil {
		return empty, e
	}
	if rows.Control.EntitlementRevision >= domain.MaxPerformanceAccountCounter {
		return empty, ErrPerformanceAccountExhausted
	}
	benefits := domain.ClonePerformanceBenefits(approved.Benefits)
	benefitsRaw, e := accountCanonical(benefits)
	if e != nil || len(benefitsRaw) > 32768 || !bytes.Equal(benefitsRaw, approved.CanonicalBenefitsJSON) || accountHashBytes(benefitsRaw) != approved.BenefitsHash || !s.validSchemaRaw("AccountEntitlementBenefitsV1", benefitsRaw) || benefits.SourcePolicy != approved.SourcePolicy || approved.PolicyETag != c.IfMatch || approved.PolicyETag != accountPolicyTag(approved.SourcePolicy) || benefits.Subscription.Key != c.Request.SubscriptionOfferKey || !benefits.Subscription.Enabled || len(benefits.Subscription.QuotaPolicyKeys) != len(benefits.QuotaPolicies) {
		return empty, ErrPerformanceSelectionUnavailable
	}
	for i, q := range benefits.QuotaPolicies {
		if q.Key != benefits.Subscription.QuotaPolicyKeys[i] {
			return empty, ErrPerformanceSelectionUnavailable
		}
	}
	record, e := s.writeRecord(a, c.Request.TargetPrincipalID, q.OperationType, q.TargetID, c.IdempotencyKey, c.RequestFingerprint, &c.IfMatch, c.CanonicalRequestJSON, rows, now)
	if e != nil {
		return empty, e
	}
	retained := retainedPerformancePeriods(rows, now, "")
	if len(retained) >= 128 {
		return empty, ErrPerformanceEntitlementCapacity
	}
	period := s.options.NewID("entitlement_period")
	if !accountValidID(period, "entitlement_period") {
		return empty, ErrPerformanceAccountUnavailable
	}
	recorded := now.UTC().Format(time.RFC3339Nano)
	event := AccountEntitlementEvent{Kind: "grant", PeriodID: period, TargetPrincipalID: c.Request.TargetPrincipalID, Origin: c.Request.Origin, ValidFrom: c.Request.ValidFrom, ValidUntil: c.Request.ValidUntil, Benefits: &benefits, BenefitsHash: approved.BenefitsHash, IssuerPrincipalID: a.PrincipalID, RecordedAt: recorded, IssuerScopeHash: record.IssuerScopeHash, OwnerScopeHash: record.OwnerScopeHash}
	if s.validateEvent(event) != nil {
		return empty, ErrPerformanceAccountUnavailable
	}
	v, e := s.entitlementResult(record, rows.Control.EntitlementRevision, event)
	if e != nil {
		return empty, e
	}
	record.NextControl.EntitlementRevision = v.Receipt.Metadata.EntitlementRevision
	record.NextControl.EntitlementOperationID = &record.OperationID
	retained = append(retained, record.OperationID)
	sort.Strings(retained)
	record.NextControl.RetainedPeriodOperationIDs = retained
	record.CanonicalResponseJSON = v.CanonicalResponseJSON
	record.ResponseHash = v.ResponseHash
	eventRaw, _ := accountCanonical(event)
	out, e := s.store.WriteGrant(ctx, a, domain.PersistEntitlementGrant{Record: record, SourcePolicy: approved.SourcePolicy, BenefitsJSON: benefitsRaw, EventJSON: eventRaw, Result: v})
	if e != nil {
		return empty, e
	}
	return s.verifyEntitlementOutput(a, q, c.CanonicalRequestJSON, &c.IfMatch, record, out)
}
func retainedPerformancePeriods(rows domain.PerformanceAccountRows, now time.Time, excluded string) []string {
	out := []string{}
	for _, p := range rows.Periods {
		until, e := domain.ParsePerformanceTimestamp(p.Grant.ValidUntil)
		if e == nil && p.Revocation == nil && until.After(now) && p.Grant.PeriodID != excluded {
			out = append(out, p.GrantOperationID)
		}
	}
	sort.Strings(out)
	return out
}
func (s *PerformanceAccountService) entitlementResult(record domain.PerformanceAccountWriteRecord, previous uint64, event AccountEntitlementEvent) (AccountEntitlementWrite, error) {
	m, e := accountEventMetadata(record.OperationID, previous+1, event)
	if e != nil {
		return AccountEntitlementWrite{}, e
	}
	v := AccountEntitlementWrite{Kind: "located", Receipt: AccountEntitlementReceipt{OperationID: record.OperationID, OperationType: record.OperationType, TargetID: record.TargetID, IdempotencyKey: record.IdempotencyKey, RequestFingerprint: record.RequestFingerprint, IssuerPrincipalID: event.IssuerPrincipalID, TargetPrincipalID: event.TargetPrincipalID, PreviousEntitlementRevision: previous, Metadata: m, IssuerScopeHash: event.IssuerScopeHash, OwnerScopeHash: event.OwnerScopeHash}, Event: event}
	raw, e := accountCanonical(v)
	if e != nil || len(raw) > 65536 || !s.validSchemaRaw("AccountEntitlementWriteResultV1", raw) {
		return AccountEntitlementWrite{}, ErrPerformanceAccountUnavailable
	}
	v.CanonicalResponseJSON = raw
	v.ResponseHash = accountHashBytes(raw)
	return v, nil
}
func (s *PerformanceAccountService) verifyEntitlementOutput(a PerformanceActor, q PerformanceAccountOriginalQuery, request []byte, tag *string, record domain.PerformanceAccountWriteRecord, out AccountEntitlementWrite) (AccountEntitlementWrite, error) {
	proof := PerformanceAccountOriginal{Located: true, OperationType: q.OperationType, TargetID: q.TargetID, IdempotencyKey: q.IdempotencyKey, RequestFingerprint: q.RequestFingerprint, TargetPrincipalID: record.TargetPrincipalID, OwnerScopeHash: record.OwnerScopeHash, IssuerScopeHash: record.IssuerScopeHash, IfMatch: tag, CanonicalRequestJSON: request, CanonicalResponseJSON: out.CanonicalResponseJSON, ResponseHash: out.ResponseHash}
	if !accountTypedResponseMatches(out, out.CanonicalResponseJSON) || s.validateOriginal(a, q, proof) != nil {
		return AccountEntitlementWrite{}, ErrPerformanceAccountUnavailable
	}
	return out, nil
}
func (s *PerformanceAccountService) Revoke(ctx context.Context, a PerformanceActor, c RevokeAccountEntitlementCommand) (AccountEntitlementWrite, error) {
	empty := AccountEntitlementWrite{}
	if !s.ready() {
		return empty, ErrPerformanceAccountUnavailable
	}
	if a.RequiredRole != "OPERATOR" {
		return empty, ErrPerformanceAccountInvalid
	}
	decoded, e := s.DecodeRevoke(c.CanonicalRequestJSON, c.PeriodID, c.IdempotencyKey)
	if e != nil || !accountSameCommand(c.Request, c.CanonicalRequestJSON, c.RequestFingerprint, decoded.RequestFingerprint) {
		return empty, ErrPerformanceAccountInvalid
	}
	c = decoded
	q := PerformanceAccountOriginalQuery{OperationType: "entitlement.revoke", TargetID: c.PeriodID, IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, IssuerScopeHash: c.Request.IssuerScopeHash}
	old, e := s.InspectOriginal(ctx, a, q)
	if e != nil {
		return empty, e
	}
	if old.Located {
		return accountReplayEntitlement(old)
	}
	if e = s.LockAccount(ctx, a, c.Request.TargetPrincipalID, AccountWriteLock); e != nil {
		return empty, e
	}
	rows, e := s.rows(ctx, a, c.Request.TargetPrincipalID)
	if e != nil {
		return empty, e
	}
	period, e := s.store.ReadPeriod(ctx, a, c.Request.TargetPrincipalID, c.PeriodID)
	if e != nil {
		return empty, e
	}
	if !s.validatePeriodRaw(period) || s.validateEvent(period.Grant) != nil || period.Grant.Kind != "grant" || period.Grant.PeriodID != c.PeriodID || period.Grant.TargetPrincipalID != c.Request.TargetPrincipalID || period.Grant.OwnerScopeHash != rows.OwnerScopeHash {
		return empty, ErrPerformanceAccountUnavailable
	}
	if period.Revocation != nil {
		return empty, ErrPerformanceEntitlementRevoked
	}
	if c.Request.Reason == "development_reset" && (period.Grant.Origin != "development_fixture" || !s.options.DevelopmentFixtureGrantsEnabled) {
		return empty, ErrPerformanceOriginUnavailable
	}
	now, e := s.store.ReadClock(ctx)
	if e != nil {
		return empty, e
	}
	if rows.Control.EntitlementRevision >= domain.MaxPerformanceAccountCounter {
		return empty, ErrPerformanceAccountExhausted
	}
	record, e := s.writeRecord(a, c.Request.TargetPrincipalID, q.OperationType, q.TargetID, c.IdempotencyKey, c.RequestFingerprint, nil, c.CanonicalRequestJSON, rows, now)
	if e != nil {
		return empty, e
	}
	recorded := now.UTC().Format(time.RFC3339Nano)
	event := AccountEntitlementEvent{Kind: "revoke", PeriodID: c.PeriodID, TargetPrincipalID: c.Request.TargetPrincipalID, EffectiveAt: recorded, Reason: c.Request.Reason, IssuerPrincipalID: a.PrincipalID, RecordedAt: recorded, IssuerScopeHash: record.IssuerScopeHash, OwnerScopeHash: record.OwnerScopeHash}
	v, e := s.entitlementResult(record, rows.Control.EntitlementRevision, event)
	if e != nil {
		return empty, e
	}
	record.NextControl.EntitlementRevision = v.Receipt.Metadata.EntitlementRevision
	record.NextControl.EntitlementOperationID = &record.OperationID
	record.NextControl.RetainedPeriodOperationIDs = retainedPerformancePeriods(rows, now, c.PeriodID)
	record.CanonicalResponseJSON = v.CanonicalResponseJSON
	record.ResponseHash = v.ResponseHash
	eventRaw, _ := accountCanonical(event)
	out, e := s.store.WriteRevocation(ctx, a, domain.PersistEntitlementRevocation{Record: record, RevokedGrantOperationID: period.GrantOperationID, EventJSON: eventRaw, Result: v})
	if e != nil {
		return empty, e
	}
	return s.verifyEntitlementOutput(a, q, c.CanonicalRequestJSON, nil, record, out)
}
