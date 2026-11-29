package facade

import (
	"context"
	"dreamecho.local/core/internal/commerce/domain"
	"dreamecho.local/core/platform/wire"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type performanceAccountMemory struct {
	rows        domain.PerformanceAccountRows
	original    domain.PerformanceAccountOriginal
	now         time.Time
	calls       []string
	grant       *domain.PersistEntitlementGrant
	pref        *domain.PersistPerformancePreferences
	revoke      *domain.PersistEntitlementRevocation
	tamperTyped bool
}

func (s *performanceAccountMemory) LockAccount(context.Context, domain.PerformanceActor, string, domain.AccountLockMode) error {
	s.calls = append(s.calls, "lock")
	return nil
}
func (s *performanceAccountMemory) ReadAccount(context.Context, domain.PerformanceActor, string) (domain.PerformanceAccountRows, error) {
	s.calls = append(s.calls, "rows")
	return s.rows, nil
}
func (s *performanceAccountMemory) ReadPeriod(context.Context, domain.PerformanceActor, string, string) (domain.PerformanceEntitlementPeriod, error) {
	s.calls = append(s.calls, "period")
	if len(s.rows.Periods) == 0 {
		return domain.PerformanceEntitlementPeriod{}, domain.ErrPerformanceAccountNotFound
	}
	return s.rows.Periods[0], nil
}
func (s *performanceAccountMemory) ReadClock(context.Context) (time.Time, error) {
	s.calls = append(s.calls, "clock")
	return s.now, nil
}
func (s *performanceAccountMemory) InspectOriginal(context.Context, domain.PerformanceActor, domain.PerformanceAccountOriginalQuery) (domain.PerformanceAccountOriginal, error) {
	s.calls = append(s.calls, "original")
	return s.original, nil
}
func (s *performanceAccountMemory) WriteGrant(_ context.Context, _ domain.PerformanceActor, p domain.PersistEntitlementGrant) (domain.AccountEntitlementWrite, error) {
	s.grant = &p
	return p.Result, nil
}
func (s *performanceAccountMemory) WritePreferences(_ context.Context, _ domain.PerformanceActor, p domain.PersistPerformancePreferences) (domain.PerformancePreferenceWrite, error) {
	s.pref = &p
	v := p.Result
	if s.tamperTyped {
		v.Snapshot.Metadata.Revision = 99
	}
	return v, nil
}
func (s *performanceAccountMemory) WriteRevocation(_ context.Context, _ domain.PerformanceActor, p domain.PersistEntitlementRevocation) (domain.AccountEntitlementWrite, error) {
	s.revoke = &p
	return p.Result, nil
}
func accountUnit(t *testing.T) (*PerformanceAccountService, *performanceAccountMemory, PerformanceActor) {
	t.Helper()
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, err := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := wire.NewValidator(schema)
	if err != nil {
		t.Fatal(err)
	}
	store := &performanceAccountMemory{now: time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)}
	a := PerformanceActor{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_11111111111111111111111111", Region: "local", RequiredRole: "PLAYER", SessionEpoch: 1, AuthorizationVersion: 1}
	return NewPerformanceAccountService(store, v, PerformanceAccountOptions{NewID: func(kind string) string { return "de_" + kind + "_22222222222222222222222222" }}), store, a
}
func TestPerformanceAccountCodecRejectsLossyRawInputsAndBindsLiteralTimes(t *testing.T) {
	s, _, _ := accountUnit(t)
	raw := []byte(`{"targetPrincipalId":"de_principal_11111111111111111111111111","subscriptionOfferKey":"monthly","validFrom":"2026-10-31T00:00:00.000000000Z","validUntil":"2026-11-01T00:00:00Z","origin":"operations_grant","issuerScopeHash":"sha256:` + strings.Repeat("1", 64) + `"}`)
	tag := `"dreamecho-performance-policy-` + strings.Repeat("2", 64) + `"`
	c, err := s.DecodeGrant(raw, "test_key_123456789", tag)
	if err != nil {
		t.Fatal(err)
	}
	if c.Request.ValidFrom != "2026-10-31T00:00:00.000000000Z" {
		t.Fatal("timestamp normalized")
	}
	for _, bad := range [][]byte{[]byte(`{"ownerScopeHash":"x","ownerScopeHash":"y"}`), append([]byte{0xef, 0xbb, 0xbf}, raw...), []byte(`{"targetPrincipalId":"\ud800"}`)} {
		if _, err = s.DecodeGrant(bad, "test_key_123456789", tag); err == nil {
			t.Fatal("lossy JSON admitted")
		}
	}
}
func TestPerformanceAccountReadUsesVirtualZeroAndStoreClockWithoutMutation(t *testing.T) {
	s, store, a := accountUnit(t)
	v, err := s.ReadOwnInputs(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if v.Preferences.Metadata.Revision != 0 || v.Preferences.Metadata.UpdatedAt != nil || v.EvaluatedAt != store.now || store.pref != nil || store.grant != nil {
		t.Fatalf("virtual read %+v", v)
	}
	if v.Preferences.Definition.OfferSelections == nil || len(v.Periods) != 0 {
		t.Fatal("required arrays")
	}
	if strings.Join(store.calls, ",") != "lock,rows,clock" {
		t.Fatal(store.calls)
	}
}
func TestPerformanceAccountRejectsClaimedScopeBeforeOriginalLookup(t *testing.T) {
	s, store, a := accountUnit(t)
	q := PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: "test_key_123456789", RequestFingerprint: "sha256:" + strings.Repeat("0", 64), OwnerScopeHash: "sha256:" + strings.Repeat("1", 64)}
	_, err := s.InspectOriginal(context.Background(), a, q)
	if !errors.Is(err, ErrPerformanceAccountConflict) || len(store.calls) != 0 {
		t.Fatalf("scope lookup %v %v", err, store.calls)
	}
}
func TestPerformanceAccountPreferenceWritePinsCanonicalReceiptAndBothCASInputs(t *testing.T) {
	s, store, a := accountUnit(t)
	current, err := s.ReadOwnInputs(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	catalog, _ := accountCanonicalRaw([]byte(`{"kind":"not_configured","schemaVersion":"1","availability":{"execution":"not_configured","payments":"not_configured","quotaEnforcement":"not_configured"}}`))
	r := ReplacePerformancePreferencesRequest{CatalogTag: `"dreamecho-capability-catalog-` + accountHashBytes(catalog)[7:] + `"`, EntitlementRevision: 0, Definition: current.Preferences.Definition, OwnerScopeHash: current.OwnerScopeHash}
	raw, _ := json.Marshal(r)
	c, err := s.DecodePreferences(raw, "test_key_123456789", current.Preferences.Metadata.ETag)
	if err != nil {
		t.Fatal(err)
	}
	ad := PreferenceAdmissionSnapshot{PublicCatalogTag: r.CatalogTag, OwnerScopeHash: r.OwnerScopeHash, ExpectedEntitlementRevision: 0, AcceptedDefinition: r.Definition, CanonicalCatalogJSON: []byte(`{"kind":"not_configured","schemaVersion":"1","availability":{"execution":"not_configured","payments":"not_configured","quotaEnforcement":"not_configured"}}`)}
	v, err := s.ReplacePreferences(context.Background(), a, c, ad)
	if err != nil {
		t.Fatal(err)
	}
	if store.pref == nil || v.Snapshot.Metadata.Revision != 1 || v.Receipt.PreviousMetadata.Revision != 0 || len(v.CanonicalResponseJSON) == 0 || store.pref.Record.NextControl.EntitlementRevision != 0 {
		t.Fatal("receipt closure")
	}
	c.Request.EntitlementRevision = 1
	c.CanonicalRequestJSON = nil
	if _, err = s.ReplacePreferences(context.Background(), a, c, ad); err == nil {
		t.Fatal("caller command mutation accepted")
	}
}

func accountOriginalRecord(r domain.PerformanceAccountWriteRecord) PerformanceAccountOriginal {
	return PerformanceAccountOriginal{Located: true, OperationType: r.OperationType, TargetID: r.TargetID, IdempotencyKey: r.IdempotencyKey, RequestFingerprint: r.RequestFingerprint, TargetPrincipalID: r.TargetPrincipalID, OwnerScopeHash: r.OwnerScopeHash, IssuerScopeHash: r.IssuerScopeHash, IfMatch: r.IfMatch, CanonicalRequestJSON: r.CanonicalRequestJSON, CanonicalResponseJSON: r.CanonicalResponseJSON, ResponseHash: r.ResponseHash}
}
func accountGrantUnit(t *testing.T) (*PerformanceAccountService, *performanceAccountMemory, PerformanceActor, GrantAccountEntitlementCommand, ApprovedSubscriptionSnapshot) {
	t.Helper()
	s, store, a := accountUnit(t)
	a.RequiredRole = "OPERATOR"
	a.PrincipalID = "de_principal_22222222222222222222222222"
	var b PerformanceBenefitSnapshot
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/AccountEntitlementBenefitsV1.json"))
	if e != nil || json.Unmarshal(raw, &b) != nil {
		t.Fatal("benefits fixture", e)
	}
	raw, e = accountCanonical(b)
	if e != nil {
		t.Fatal(e)
	}
	envelope, _ := accountCanonical(b.SourcePolicy)
	tag := `"dreamecho-performance-policy-` + accountHashBytes(envelope)[7:] + `"`
	issuer, _ := accountScope(a, a.PrincipalID)
	request := GrantAccountEntitlementRequest{TargetPrincipalID: "de_principal_11111111111111111111111111", SubscriptionOfferKey: b.Subscription.Key, ValidFrom: store.now.Format(time.RFC3339Nano), ValidUntil: store.now.Add(time.Hour).Format(time.RFC3339Nano), Origin: "operations_grant", IssuerScopeHash: issuer}
	c, e := s.DecodeGrant(accountJSON(request), "grant_key_123456789", tag)
	if e != nil {
		t.Fatal(e)
	}
	approved := ApprovedSubscriptionSnapshot{SourcePolicy: b.SourcePolicy, PolicyETag: tag, Benefits: b, CanonicalBenefitsJSON: raw, BenefitsHash: accountHashBytes(raw)}
	return s, store, a, c, approved
}
func TestPerformanceAccountOriginalGrantRecomputesSourcePolicyTag(t *testing.T) {
	s, store, a, c, b := accountGrantUnit(t)
	v, e := s.Grant(context.Background(), a, c, b)
	if e != nil {
		t.Fatal(e)
	}
	v.Event.Benefits.SourcePolicy.Revision++
	raw, _ := accountCanonical(v.Event.Benefits)
	v.Event.BenefitsHash = accountHashBytes(raw)
	v.Receipt.Metadata, _ = accountEventMetadata(v.Receipt.OperationID, v.Receipt.Metadata.EntitlementRevision, v.Event)
	raw, _ = accountCanonical(v)
	store.original = accountOriginalRecord(store.grant.Record)
	store.original.CanonicalResponseJSON = raw
	store.original.ResponseHash = accountHashBytes(raw)
	q := PerformanceAccountOriginalQuery{OperationType: cToGrantKind(), TargetID: "account-entitlement-grants", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, IssuerScopeHash: c.Request.IssuerScopeHash}
	if _, e = s.InspectOriginal(context.Background(), a, q); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("coherent different policy source admitted %v", e)
	}
}
func cToGrantKind() string { return "entitlement.grant" }
func accountPreferenceUnit(t *testing.T) (*PerformanceAccountService, *performanceAccountMemory, PerformanceActor, ReplacePerformancePreferencesCommand, PreferenceAdmissionSnapshot) {
	t.Helper()
	s, store, a := accountUnit(t)
	current, e := s.ReadOwnInputs(context.Background(), a)
	if e != nil {
		t.Fatal(e)
	}
	catalog, _ := accountCanonicalRaw([]byte(`{"kind":"not_configured","schemaVersion":"1","availability":{"execution":"not_configured","payments":"not_configured","quotaEnforcement":"not_configured"}}`))
	r := ReplacePerformancePreferencesRequest{CatalogTag: `"dreamecho-capability-catalog-` + accountHashBytes(catalog)[7:] + `"`, Definition: current.Preferences.Definition, OwnerScopeHash: current.OwnerScopeHash}
	c, e := s.DecodePreferences(accountJSON(r), "pref_key_1234567890", current.Preferences.Metadata.ETag)
	if e != nil {
		t.Fatal(e)
	}
	ad := PreferenceAdmissionSnapshot{PublicCatalogTag: r.CatalogTag, OwnerScopeHash: r.OwnerScopeHash, AcceptedDefinition: r.Definition, CanonicalCatalogJSON: catalog}
	return s, store, a, c, ad
}
func TestPerformanceAccountOriginalPreferenceRecomputesPreviousMetadataTag(t *testing.T) {
	s, store, a, c, ad := accountPreferenceUnit(t)
	v, e := s.ReplacePreferences(context.Background(), a, c, ad)
	if e != nil {
		t.Fatal(e)
	}
	v.Receipt.PreviousMetadata.ContentHash = "sha256:" + strings.Repeat("0", 64)
	raw, _ := accountCanonical(v)
	store.original = accountOriginalRecord(store.pref.Record)
	store.original.CanonicalResponseJSON = raw
	store.original.ResponseHash = accountHashBytes(raw)
	q := PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: c.Request.OwnerScopeHash}
	if _, e = s.InspectOriginal(context.Background(), a, q); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("previous metadata envelope admitted %v", e)
	}
}
func TestPerformanceAccountWriteRejectsTypedResultDifferentFromCanonicalResponse(t *testing.T) {
	s, store, a, c, ad := accountPreferenceUnit(t)
	store.tamperTyped = true
	if _, e := s.ReplacePreferences(context.Background(), a, c, ad); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("different typed result admitted %v", e)
	}
}

func TestPerformanceAccountGrantReplayPrecedesCurrentFixtureFlagAndExpiry(t *testing.T) {
	s, store, a, c, b := accountGrantUnit(t)
	s.options.DevelopmentFixtureGrantsEnabled = true
	c.Request.Origin = "development_fixture"
	var e error
	c, e = s.DecodeGrant(accountJSON(c.Request), c.IdempotencyKey, c.IfMatch)
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Grant(context.Background(), a, c, b)
	if e != nil {
		t.Fatal(e)
	}
	store.original = accountOriginalRecord(store.grant.Record)
	s.options.DevelopmentFixtureGrantsEnabled = false
	store.now = store.now.Add(400 * 24 * time.Hour)
	store.calls = nil
	replay, e := s.Grant(context.Background(), a, c, ApprovedSubscriptionSnapshot{})
	if e != nil || string(replay.CanonicalResponseJSON) != string(v.CanonicalResponseJSON) || strings.Join(store.calls, ",") != "original" {
		t.Fatalf("replay consulted new admission %v %v", e, store.calls)
	}
	store.original = PerformanceAccountOriginal{}
	if _, e = s.Grant(context.Background(), a, c, b); !errors.Is(e, ErrPerformanceOriginUnavailable) {
		t.Fatal("new fixture origin allowed")
	}
}
func TestPerformanceAccountRevokeExpiredPeriodPreservesGrantAndReplaysExactResult(t *testing.T) {
	s, store, a, c, b := accountGrantUnit(t)
	v, e := s.Grant(context.Background(), a, c, b)
	if e != nil {
		t.Fatal(e)
	}
	g := domain.PerformanceEntitlementPeriod{GrantOperationID: v.Receipt.OperationID, Grant: v.Event, GrantEventJSON: store.grant.EventJSON}
	store.rows = domain.PerformanceAccountRows{TargetPrincipalID: v.Event.TargetPrincipalID, OwnerScopeHash: v.Event.OwnerScopeHash, Control: store.grant.Record.NextControl, Periods: []domain.PerformanceEntitlementPeriod{g}}
	store.now = store.now.Add(2 * time.Hour)
	request := RevokeAccountEntitlementRequest{TargetPrincipalID: v.Event.TargetPrincipalID, Reason: "operator_correction", IssuerScopeHash: c.Request.IssuerScopeHash}
	rc, e := s.DecodeRevoke(accountJSON(request), v.Event.PeriodID, "revoke_key_12345678")
	if e != nil {
		t.Fatal(e)
	}
	rev, e := s.Revoke(context.Background(), a, rc)
	if e != nil {
		t.Fatal(e)
	}
	if rev.Event.Kind != "revoke" || rev.Event.EffectiveAt != store.now.Format(time.RFC3339Nano) || rev.Receipt.Metadata.EntitlementRevision != 2 || len(store.revoke.Record.NextControl.RetainedPeriodOperationIDs) != 0 || g.Grant.ValidUntil != v.Event.ValidUntil {
		t.Fatal("revocation closure")
	}
	store.original = accountOriginalRecord(store.revoke.Record)
	store.rows.Periods[0].Revocation = &rev.Event
	replay, e := s.Revoke(context.Background(), a, rc)
	if e != nil || string(replay.CanonicalResponseJSON) != string(rev.CanonicalResponseJSON) {
		t.Fatal("original revoke not replayed")
	}
}
func TestPerformanceAccountRowReadRejectsMissingRetainedPeriodClosure(t *testing.T) {
	s, store, a := accountUnit(t)
	scope, _ := accountScope(a, a.PrincipalID)
	id := "de_operation_33333333333333333333333333"
	store.rows = domain.PerformanceAccountRows{TargetPrincipalID: a.PrincipalID, OwnerScopeHash: scope, Control: domain.PerformanceAccountControl{Exists: true, OwnerScopeHash: scope, EntitlementRevision: 1, EntitlementOperationID: &id, RetainedPeriodOperationIDs: []string{id}}, Periods: []domain.PerformanceEntitlementPeriod{}}
	if _, e := s.ReadOwnInputs(context.Background(), a); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("missing indexed body accepted %v", e)
	}
}

func TestPerformanceAccountOriginalRejectsClosedShapeExtrasBeforeTypedBinding(t *testing.T) {
	s, store, a, c, b := accountGrantUnit(t)
	_, e := s.Grant(context.Background(), a, c, b)
	if e != nil {
		t.Fatal(e)
	}
	store.original = accountOriginalRecord(store.grant.Record)
	var response map[string]any
	if json.Unmarshal(store.original.CanonicalResponseJSON, &response) != nil {
		t.Fatal("fixture")
	}
	response["unknown"] = true
	raw, _ := accountCanonical(response)
	store.original.CanonicalResponseJSON = raw
	store.original.ResponseHash = accountHashBytes(raw)
	q := PerformanceAccountOriginalQuery{OperationType: "entitlement.grant", TargetID: "account-entitlement-grants", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, IssuerScopeHash: c.Request.IssuerScopeHash}
	if _, e = s.InspectOriginal(context.Background(), a, q); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("closed shape extra normalized away %v", e)
	}
}

func TestPerformanceAccountFreshPreferencesRejectEachIndependentCASAndExpiredAdmission(t *testing.T) {
	for _, which := range []string{"preference", "entitlement", "catalog", "expired"} {
		t.Run(which, func(t *testing.T) {
			s, store, a, c, ad := accountPreferenceUnit(t)
			want := ErrPerformancePreferenceConflict
			switch which {
			case "preference":
				c.IfMatch = `"dreamecho-performance-preferences-` + strings.Repeat("0", 64) + `"`
				c, _ = s.DecodePreferences(c.CanonicalRequestJSON, c.IdempotencyKey, c.IfMatch)
			case "entitlement":
				ad.ExpectedEntitlementRevision = 1
				want = ErrPerformanceEntitlementConflict
			case "catalog":
				ad.PublicCatalogTag = `"dreamecho-capability-catalog-` + strings.Repeat("0", 64) + `"`
				want = ErrPerformanceCatalogConflict
			case "expired":
				at := store.now
				ad.AdmissionValidUntil = &at
				want = ErrPerformanceSelectionUnavailable
			}
			if _, e := s.ReplacePreferences(context.Background(), a, c, ad); !errors.Is(e, want) || store.pref != nil {
				t.Fatalf("%s mismatch %v", which, e)
			}
		})
	}
}
func TestPerformanceAccountGrantRetainsExactSourceAndRejectsSourceTagMismatch(t *testing.T) {
	s, store, a, c, b := accountGrantUnit(t)
	bad := b
	bad.SourcePolicy.Revision++
	bad.Benefits = domain.ClonePerformanceBenefits(b.Benefits)
	bad.Benefits.SourcePolicy = bad.SourcePolicy
	bad.CanonicalBenefitsJSON, _ = accountCanonical(bad.Benefits)
	bad.BenefitsHash = accountHashBytes(bad.CanonicalBenefitsJSON)
	if _, e := s.Grant(context.Background(), a, c, bad); !errors.Is(e, ErrPerformanceSelectionUnavailable) || store.grant != nil {
		t.Fatalf("new mismatched source tag admitted %v", e)
	}
	v, e := s.Grant(context.Background(), a, c, b)
	if e != nil {
		t.Fatal(e)
	}
	b.Benefits.Subscription.GrantedModeKeys[0] = "soul_mate"
	b.CanonicalBenefitsJSON[0] = 'x'
	if v.Event.Benefits.Subscription.GrantedModeKeys[0] == "soul_mate" || store.grant.BenefitsJSON[0] == 'x' {
		t.Fatal("caller source aliases persisted benefits")
	}
}
func TestPerformanceAccountPreferenceCounterNeverWrapsAtSafeIntegerLimit(t *testing.T) {
	s, store, a, c, ad := accountPreferenceUnit(t)
	scope, _ := accountScope(a, a.PrincipalID)
	at := store.now.Format(time.RFC3339Nano)
	m, _ := accountPreferenceMetadata(a.PrincipalID, scope, domain.MaxPerformanceAccountCounter, c.Request.Definition, &at)
	id := "de_operation_33333333333333333333333333"
	store.rows = domain.PerformanceAccountRows{TargetPrincipalID: a.PrincipalID, OwnerScopeHash: scope, Control: domain.PerformanceAccountControl{Exists: true, OwnerScopeHash: scope, PreferenceRevision: domain.MaxPerformanceAccountCounter, PreferenceOperationID: &id, RetainedPeriodOperationIDs: []string{}}, Preferences: &PerformancePreferenceSnapshot{Metadata: m, Definition: c.Request.Definition}, PreferenceDefinitionJSON: func() []byte { raw, _ := accountCanonical(c.Request.Definition); return raw }()}
	c, e := s.DecodePreferences(c.CanonicalRequestJSON, c.IdempotencyKey, m.ETag)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ReplacePreferences(context.Background(), a, c, ad); !errors.Is(e, ErrPerformanceAccountExhausted) || store.pref != nil {
		t.Fatalf("counter overflow %v", e)
	}
}

func TestPerformanceAccountOriginalVirtualPredecessorMustBeExactEmptyDefinition(t *testing.T) {
	s, store, a, c, ad := accountPreferenceUnit(t)
	v, e := s.ReplacePreferences(context.Background(), a, c, ad)
	if e != nil {
		t.Fatal(e)
	}
	v.Receipt.PreviousMetadata.ContentHash = "sha256:" + strings.Repeat("0", 64)
	v.Receipt.PreviousMetadata.ETag = accountPreferenceTag(v.Receipt.PreviousMetadata)
	tag := v.Receipt.PreviousMetadata.ETag
	fp, _ := accountFingerprint("dreamecho.commerce.performance_preferences.replace.v1", tag, "", c.CanonicalRequestJSON)
	v.Receipt.RequestFingerprint = fp
	raw, _ := accountCanonical(v)
	store.original = accountOriginalRecord(store.pref.Record)
	store.original.IfMatch = &tag
	store.original.RequestFingerprint = fp
	store.original.CanonicalResponseJSON = raw
	store.original.ResponseHash = accountHashBytes(raw)
	q := PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: fp, OwnerScopeHash: c.Request.OwnerScopeHash}
	if _, e = s.InspectOriginal(context.Background(), a, q); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("different virtual zero accepted %v", e)
	}
}

func TestPerformanceAccountCurrentRowsValidateRawDefinitionBeforeTypedDefaults(t *testing.T) {
	s, store, a, c, ad := accountPreferenceUnit(t)
	v, e := s.ReplacePreferences(context.Background(), a, c, ad)
	if e != nil {
		t.Fatal(e)
	}
	store.rows = domain.PerformanceAccountRows{TargetPrincipalID: a.PrincipalID, OwnerScopeHash: v.Receipt.OwnerScopeHash, Control: store.pref.Record.NextControl, Preferences: &v.Snapshot, PreferenceDefinitionJSON: []byte(`{"schemaVersion":"1","selectedModeKey":null,"offerSelections":[],"unknown":true}`)}
	if _, e = s.ReadOwnInputs(context.Background(), a); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("raw field discarded before validation %v", e)
	}
}

func TestPerformanceAccountOriginalPreferenceBindsCurrentMetadataToActualOwner(t *testing.T) {
	s, store, a, c, ad := accountPreferenceUnit(t)
	v, e := s.ReplacePreferences(context.Background(), a, c, ad)
	if e != nil {
		t.Fatal(e)
	}
	foreign := "de_principal_33333333333333333333333333"
	scope, _ := accountScope(a, foreign)
	m, e := accountPreferenceMetadata(foreign, scope, v.Snapshot.Metadata.Revision, v.Snapshot.Definition, v.Snapshot.Metadata.UpdatedAt)
	if e != nil {
		t.Fatal(e)
	}
	v.Snapshot.Metadata = m
	v.Receipt.Metadata = m
	raw, _ := accountCanonical(v)
	store.original = accountOriginalRecord(store.pref.Record)
	store.original.CanonicalResponseJSON = raw
	store.original.ResponseHash = accountHashBytes(raw)
	q := PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: c.IdempotencyKey, RequestFingerprint: c.RequestFingerprint, OwnerScopeHash: c.Request.OwnerScopeHash}
	if _, e = s.InspectOriginal(context.Background(), a, q); !errors.Is(e, ErrPerformanceAccountUnavailable) {
		t.Fatalf("coherent foreign snapshot admitted %v", e)
	}
}
