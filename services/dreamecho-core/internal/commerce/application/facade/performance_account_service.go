package facade

import (
	"bytes"
	"context"
	"crypto/rand"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/internal/commerce/ports"
	"encoding/base32"
	"encoding/json"
	"strings"
)

type PerformanceAccountOptions struct {
	DevelopmentFixtureGrantsEnabled bool
	NewID                           func(string) string
}
type PerformanceAccountService struct {
	store     ports.PerformanceAccountStore
	validator CanonicalValidator
	options   PerformanceAccountOptions
}

func NewPerformanceAccountService(store ports.PerformanceAccountStore, validator CanonicalValidator, options PerformanceAccountOptions) *PerformanceAccountService {
	if options.NewID == nil {
		options.NewID = func(kind string) string {
			var raw [16]byte
			if _, e := rand.Read(raw[:]); e != nil {
				return ""
			}
			return "de_" + kind + "_" + strings.ToLower(base32.NewEncoding("0123456789ABCDEFGHJKMNPQRSTVWXYZ").WithPadding(base32.NoPadding).EncodeToString(raw[:]))
		}
	}
	return &PerformanceAccountService{store, validator, options}
}
func (s *PerformanceAccountService) ready() bool {
	return s != nil && s.store != nil && s.validator != nil
}
func (s *PerformanceAccountService) LockAccount(ctx context.Context, a PerformanceActor, target string, mode AccountLockMode) error {
	if !s.ready() {
		return ErrPerformanceAccountUnavailable
	}
	if domain.ValidatePerformanceActor(a) != nil || !accountValidID(target, "principal") || (mode != AccountReadLock && mode != AccountWriteLock) || (a.RequiredRole == "PLAYER" && target != a.PrincipalID) {
		return ErrPerformanceAccountInvalid
	}
	return s.store.LockAccount(ctx, a, target, mode)
}
func (s *PerformanceAccountService) ReadOwnInputs(ctx context.Context, a PerformanceActor) (PerformanceAccountInputs, error) {
	if a.RequiredRole != "PLAYER" {
		return PerformanceAccountInputs{}, ErrPerformanceAccountInvalid
	}
	return s.readInputs(ctx, a, a.PrincipalID)
}
func (s *PerformanceAccountService) ReadTargetInputs(ctx context.Context, a PerformanceActor, target string) (PerformanceAccountInputs, error) {
	if a.RequiredRole != "OPERATOR" {
		return PerformanceAccountInputs{}, ErrPerformanceAccountInvalid
	}
	return s.readInputs(ctx, a, target)
}
func (s *PerformanceAccountService) readInputs(ctx context.Context, a PerformanceActor, target string) (PerformanceAccountInputs, error) {
	if e := s.LockAccount(ctx, a, target, AccountReadLock); e != nil {
		return PerformanceAccountInputs{}, e
	}
	rows, e := s.rows(ctx, a, target)
	if e != nil {
		return PerformanceAccountInputs{}, e
	}
	now, e := s.store.ReadClock(ctx)
	if e != nil {
		return PerformanceAccountInputs{}, e
	}
	return domain.ReducePerformanceAccount(rows, now, domain.PerformanceOriginPolicy{AllowDevelopmentFixtureBenefits: s.options.DevelopmentFixtureGrantsEnabled})
}
func (s *PerformanceAccountService) rows(ctx context.Context, a PerformanceActor, target string) (domain.PerformanceAccountRows, error) {
	v, e := s.store.ReadAccount(ctx, a, target)
	v = domain.CloneRetailPerformanceRows(v)
	if e != nil {
		return v, e
	}
	scope, e := accountScope(a, target)
	if e != nil {
		return v, e
	}
	if v.TargetPrincipalID == "" && !v.Control.Exists {
		v.TargetPrincipalID = target
	}
	if v.OwnerScopeHash == "" && !v.Control.Exists {
		v.OwnerScopeHash = scope
	}
	if v.TargetPrincipalID != target || v.OwnerScopeHash != scope || v.Control.EntitlementRevision > domain.MaxPerformanceAccountCounter || v.Control.PreferenceRevision > domain.MaxPerformanceAccountCounter || len(v.Control.RetainedPeriodOperationIDs) > 128 {
		return v, ErrPerformanceAccountUnavailable
	}
	if v.Control.Exists && v.Control.OwnerScopeHash != scope {
		return v, ErrPerformanceAccountUnavailable
	}
	if !v.Control.Exists && (v.Control.EntitlementRevision != 0 || v.Control.PreferenceRevision != 0 || v.Preferences != nil || len(v.Periods) > 0) {
		return v, ErrPerformanceAccountUnavailable
	}
	if (v.Control.PreferenceRevision == 0) != (v.Control.PreferenceOperationID == nil) || (v.Control.EntitlementRevision == 0) != (v.Control.EntitlementOperationID == nil) || len(v.Periods) != len(v.Control.RetainedPeriodOperationIDs) {
		return v, ErrPerformanceAccountUnavailable
	}
	for i, id := range v.Control.RetainedPeriodOperationIDs {
		if !accountValidID(id, "operation") || (i > 0 && v.Control.RetainedPeriodOperationIDs[i-1] >= id) {
			return v, ErrPerformanceAccountUnavailable
		}
	}
	if v.Control.RetainedPeriodOperationIDs == nil {
		v.Control.RetainedPeriodOperationIDs = []string{}
	}
	if v.Periods == nil {
		v.Periods = []domain.PerformanceEntitlementPeriod{}
	}
	if v.Preferences == nil {
		if v.Control.PreferenceRevision != 0 {
			return v, ErrPerformanceAccountUnavailable
		}
		d := PerformancePreferenceDefinition{SchemaVersion: "1", OfferSelections: []PerformanceOfferSelection{}}
		m, e := accountPreferenceMetadata(target, scope, 0, d, nil)
		if e != nil {
			return v, e
		}
		v.Preferences = &PerformancePreferenceSnapshot{Metadata: m, Definition: d}
	} else if !s.validateStoredRaw(v.PreferenceDefinitionJSON, "PerformancePreferenceDefinitionV1", 8192, v.Preferences.Definition) || s.validatePreferenceSnapshot(*v.Preferences) != nil || v.Preferences.Metadata.PrincipalID != target || v.Preferences.Metadata.OwnerScopeHash != scope || v.Preferences.Metadata.Revision != v.Control.PreferenceRevision {
		return v, ErrPerformanceAccountUnavailable
	}
	seen := map[string]bool{}
	for _, p := range v.Periods {
		found := false
		for _, id := range v.Control.RetainedPeriodOperationIDs {
			if id == p.GrantOperationID {
				found = true
			}
		}
		if !found || seen[p.GrantOperationID] {
			return v, ErrPerformanceAccountUnavailable
		}
		seen[p.GrantOperationID] = true
		if !s.validatePeriodRaw(p) || !accountValidID(p.GrantOperationID, "operation") || s.validateEvent(p.Grant) != nil || p.Grant.TargetPrincipalID != target || p.Grant.OwnerScopeHash != scope {
			return v, ErrPerformanceAccountUnavailable
		}
		if p.Revocation != nil && (s.validateEvent(*p.Revocation) != nil || p.Revocation.PeriodID != p.Grant.PeriodID || p.Revocation.TargetPrincipalID != target || p.Revocation.OwnerScopeHash != scope) {
			return v, ErrPerformanceAccountUnavailable
		}
	}
	return v, nil
}
func (s *PerformanceAccountService) validatePreferenceSnapshot(v PerformancePreferenceSnapshot) error {
	if !s.validSchema("PerformancePreferenceSnapshotV1", v) || domain.ValidatePerformancePreferenceShape(v.Definition) != nil {
		return ErrPerformanceAccountUnavailable
	}
	m, e := accountPreferenceMetadata(v.Metadata.PrincipalID, v.Metadata.OwnerScopeHash, v.Metadata.Revision, v.Definition, v.Metadata.UpdatedAt)
	if e != nil || !bytes.Equal(accountJSON(m), accountJSON(v.Metadata)) {
		return ErrPerformanceAccountUnavailable
	}
	return nil
}
func (s *PerformanceAccountService) validateStoredRaw(raw []byte, name string, max int, typed any) bool {
	if accountRawBudget(raw, max) != nil || !s.validSchemaRaw(name, raw) {
		return false
	}
	canonical, e := accountCanonicalRaw(raw)
	return e == nil && bytes.Equal(canonical, raw) && accountTypedResponseMatches(typed, raw)
}
func (s *PerformanceAccountService) validatePeriodRaw(p domain.PerformanceEntitlementPeriod) bool {
	grantSchema := "AccountEntitlementGrantEventV1"
	if p.Grant.Payment != nil {
		grantSchema = "RetailPaidEntitlementGrantV1"
	}
	if !s.validateStoredRaw(p.GrantEventJSON, grantSchema, 65536, p.Grant) {
		return false
	}
	if p.Revocation == nil {
		return len(p.RevocationEventJSON) == 0
	}
	revocationSchema := "AccountEntitlementRevocationEventV1"
	if p.Revocation.Payment != nil {
		revocationSchema = "RetailPaidEntitlementRevocationV1"
	}
	return s.validateStoredRaw(p.RevocationEventJSON, revocationSchema, 65536, p.Revocation)
}
func (s *PerformanceAccountService) validateEvent(v AccountEntitlementEvent) error {
	eventSchema := "AccountEntitlementEventV1"
	if v.Payment != nil {
		if v.Kind == "grant" {
			eventSchema = "RetailPaidEntitlementGrantV1"
		} else {
			eventSchema = "RetailPaidEntitlementRevocationV1"
		}
	}
	if !s.validSchema(eventSchema, v) {
		return ErrPerformanceAccountUnavailable
	}
	if _, e := domain.ParsePerformanceTimestamp(v.RecordedAt); e != nil {
		return ErrPerformanceAccountUnavailable
	}
	if v.Kind == "grant" {
		if v.Benefits == nil || domain.ValidatePerformanceBenefitSnapshot(*v.Benefits) != nil || v.EffectiveAt != "" || v.Reason != "" || v.Benefits.SchemaVersion != "1" || !v.Benefits.Subscription.Enabled || len(v.Benefits.QuotaPolicies) != len(v.Benefits.Subscription.QuotaPolicyKeys) {
			return ErrPerformanceAccountUnavailable
		}
		b, e := accountCanonical(v.Benefits)
		if e != nil || len(b) > 32768 || accountHashBytes(b) != v.BenefitsHash {
			return ErrPerformanceAccountUnavailable
		}
		for i, q := range v.Benefits.QuotaPolicies {
			if q.Key != v.Benefits.Subscription.QuotaPolicyKeys[i] {
				return ErrPerformanceAccountUnavailable
			}
		}
		from, e := domain.ParsePerformanceTimestamp(v.ValidFrom)
		if e != nil {
			return ErrPerformanceAccountUnavailable
		}
		until, e := domain.ParsePerformanceTimestamp(v.ValidUntil)
		if e != nil || !until.After(from) {
			return ErrPerformanceAccountUnavailable
		}
	} else if v.Kind == "revoke" {
		if v.Benefits != nil || v.Origin != "" || v.ValidFrom != "" || v.ValidUntil != "" || v.BenefitsHash != "" || v.EffectiveAt != v.RecordedAt {
			return ErrPerformanceAccountUnavailable
		}
	} else {
		return ErrPerformanceAccountUnavailable
	}
	raw, e := accountCanonical(v)
	if e != nil || len(raw) > 65536 {
		return ErrPerformanceAccountUnavailable
	}
	return nil
}
func accountEventMetadata(id string, revision uint64, event AccountEntitlementEvent) (AccountEntitlementEventMetadata, error) {
	raw, e := accountCanonical(event)
	if e != nil || len(raw) > 65536 {
		return AccountEntitlementEventMetadata{}, ErrPerformanceAccountInvalid
	}
	m := AccountEntitlementEventMetadata{OperationID: id, EntitlementRevision: revision, EventHash: accountHashBytes(raw)}
	envelope, e := accountCanonical(map[string]any{"entitlementRevision": revision, "eventHash": m.EventHash, "operationId": id})
	if e != nil {
		return m, e
	}
	m.ETag = `"dreamecho-entitlement-event-` + accountHashBytes(envelope)[7:] + `"`
	return m, nil
}
func (s *PerformanceAccountService) InspectOriginal(ctx context.Context, a PerformanceActor, q PerformanceAccountOriginalQuery) (PerformanceAccountOriginal, error) {
	empty := PerformanceAccountOriginal{}
	if !s.ready() {
		return empty, ErrPerformanceAccountUnavailable
	}
	if domain.ValidatePerformanceActor(a) != nil || !accountOriginalKey.MatchString(q.IdempotencyKey) || !accountHash.MatchString(q.RequestFingerprint) {
		return empty, ErrPerformanceAccountInvalid
	}
	scope, e := accountScope(a, a.PrincipalID)
	if e != nil {
		return empty, e
	}
	switch q.OperationType {
	case "performance_preferences.replace":
		if a.RequiredRole != "PLAYER" || q.TargetID != "performance-preferences" || q.IssuerScopeHash != "" {
			return empty, ErrPerformanceAccountInvalid
		}
		if q.OwnerScopeHash != scope {
			return empty, ErrPerformanceAccountConflict
		}
	case "entitlement.grant", "entitlement.revoke":
		if a.RequiredRole != "OPERATOR" || q.OwnerScopeHash != "" || (q.OperationType == "entitlement.grant" && q.TargetID != "account-entitlement-grants") || (q.OperationType == "entitlement.revoke" && !accountValidID(q.TargetID, "entitlement_period")) {
			return empty, ErrPerformanceAccountInvalid
		}
		if q.IssuerScopeHash != scope {
			return empty, ErrPerformanceAccountConflict
		}
	default:
		return empty, ErrPerformanceAccountInvalid
	}
	v, e := s.store.InspectOriginal(ctx, a, q)
	if e != nil || !v.Located {
		return v, e
	}
	if e = s.validateOriginal(a, q, v); e != nil {
		return empty, e
	}
	v.CanonicalRequestJSON = append([]byte{}, v.CanonicalRequestJSON...)
	v.CanonicalResponseJSON = append([]byte{}, v.CanonicalResponseJSON...)
	return v, nil
}
func (s *PerformanceAccountService) validateOriginal(a PerformanceActor, q PerformanceAccountOriginalQuery, v PerformanceAccountOriginal) error {
	bad := ErrPerformanceAccountUnavailable
	if v.OperationType != q.OperationType || v.TargetID != q.TargetID || v.IdempotencyKey != q.IdempotencyKey || v.RequestFingerprint != q.RequestFingerprint || !accountValidID(v.TargetPrincipalID, "principal") || len(v.CanonicalResponseJSON) > 65536 || accountRawBudget(v.CanonicalResponseJSON, 65536) != nil || accountRawBudget(v.CanonicalRequestJSON, 16384) != nil {
		return bad
	}
	owner, _ := accountScope(a, v.TargetPrincipalID)
	if owner != v.OwnerScopeHash {
		return bad
	}
	response, e := accountCanonicalRaw(v.CanonicalResponseJSON)
	if e != nil || !bytes.Equal(response, v.CanonicalResponseJSON) || accountHashBytes(response) != v.ResponseHash {
		return bad
	}
	request, e := accountCanonicalRaw(v.CanonicalRequestJSON)
	if e != nil || !bytes.Equal(request, v.CanonicalRequestJSON) {
		return bad
	}
	if q.OperationType == "performance_preferences.replace" {
		if !s.validSchemaRaw("PerformancePreferenceWriteResultV1", response) || v.IfMatch == nil || v.TargetPrincipalID != a.PrincipalID || v.OwnerScopeHash != q.OwnerScopeHash || v.IssuerScopeHash != owner {
			return bad
		}
		c, e := s.DecodePreferences(request, q.IdempotencyKey, *v.IfMatch)
		if e != nil || c.RequestFingerprint != q.RequestFingerprint || c.Request.OwnerScopeHash != owner {
			return bad
		}
		var r PerformancePreferenceWrite
		if json.Unmarshal(response, &r) != nil || !s.validSchema("PerformancePreferenceWriteResultV1", r) || s.validatePreferenceSnapshot(r.Snapshot) != nil {
			return bad
		}
		p := r.Receipt

		if p.Metadata.PrincipalID != a.PrincipalID || p.Metadata.OwnerScopeHash != owner {
			return bad
		}
		if p.OperationType != q.OperationType || p.TargetID != q.TargetID || p.IdempotencyKey != q.IdempotencyKey || p.RequestFingerprint != q.RequestFingerprint || p.OwnerScopeHash != owner || p.PreviousMetadata.OwnerScopeHash != owner || p.PreviousMetadata.PrincipalID != a.PrincipalID || p.PreviousMetadata.ETag != *v.IfMatch || !accountPreferenceMetadataValid(p.PreviousMetadata) || p.PreviousMetadata.Revision >= domain.MaxPerformanceAccountCounter || p.Metadata.Revision != p.PreviousMetadata.Revision+1 || !bytes.Equal(accountJSON(p.Metadata), accountJSON(r.Snapshot.Metadata)) || !bytes.Equal(accountJSON(c.Request.Definition), accountJSON(r.Snapshot.Definition)) || p.AcceptedCatalogTag != c.Request.CatalogTag || p.AcceptedEntitlementRevision != c.Request.EntitlementRevision {
			return bad
		}
		return nil
	}
	var r AccountEntitlementWrite
	if !s.validSchemaRaw("AccountEntitlementWriteResultV1", response) || json.Unmarshal(response, &r) != nil || !s.validSchema("AccountEntitlementWriteResultV1", r) || s.validateEvent(r.Event) != nil {
		return bad
	}
	p := r.Receipt
	issuer, _ := accountScope(a, a.PrincipalID)
	if v.IssuerScopeHash != issuer || q.IssuerScopeHash != issuer || p.IssuerScopeHash != issuer || p.OwnerScopeHash != owner || r.Event.IssuerScopeHash != issuer || r.Event.OwnerScopeHash != owner || p.IssuerPrincipalID != a.PrincipalID || r.Event.IssuerPrincipalID != a.PrincipalID || p.TargetPrincipalID != v.TargetPrincipalID || r.Event.TargetPrincipalID != v.TargetPrincipalID || p.OperationType != q.OperationType || p.TargetID != q.TargetID || p.IdempotencyKey != q.IdempotencyKey || p.RequestFingerprint != q.RequestFingerprint || p.PreviousEntitlementRevision >= domain.MaxPerformanceAccountCounter || p.Metadata.EntitlementRevision != p.PreviousEntitlementRevision+1 || p.OperationID != p.Metadata.OperationID {
		return bad
	}
	m, e := accountEventMetadata(p.OperationID, p.Metadata.EntitlementRevision, r.Event)
	if e != nil || m != p.Metadata {
		return bad
	}
	if q.OperationType == "entitlement.grant" {
		if v.IfMatch == nil || r.Event.Kind != "grant" || *v.IfMatch != accountPolicyTag(r.Event.Benefits.SourcePolicy) {
			return bad
		}
		c, e := s.DecodeGrant(request, q.IdempotencyKey, *v.IfMatch)
		if e != nil || c.RequestFingerprint != q.RequestFingerprint || c.Request.TargetPrincipalID != v.TargetPrincipalID || c.Request.IssuerScopeHash != issuer || c.Request.Origin != r.Event.Origin || c.Request.ValidFrom != r.Event.ValidFrom || c.Request.ValidUntil != r.Event.ValidUntil || c.Request.SubscriptionOfferKey != r.Event.Benefits.Subscription.Key {
			return bad
		}
	} else {
		if v.IfMatch != nil || r.Event.Kind != "revoke" || r.Event.PeriodID != q.TargetID {
			return bad
		}
		c, e := s.DecodeRevoke(request, q.TargetID, q.IdempotencyKey)
		if e != nil || c.RequestFingerprint != q.RequestFingerprint || c.Request.TargetPrincipalID != v.TargetPrincipalID || c.Request.IssuerScopeHash != issuer || c.Request.Reason != r.Event.Reason {
			return bad
		}
	}
	return nil
}
