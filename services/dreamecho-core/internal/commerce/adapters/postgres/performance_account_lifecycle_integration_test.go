//go:build integration

package postgres

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"dreamecho.local/core/platform/wire"
	"github.com/cyberphone/json-canonicalization/go/src/webpki.org/jsoncanonicalizer"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type performanceAccountFixture struct {
	t              *testing.T
	admin, core    *pgxpool.Pool
	manager        *platform.Manager
	store          *PerformanceAccountStore
	service        *facade.PerformanceAccountService
	issuer, player domain.PerformanceActor
	approved       domain.ApprovedSubscriptionSnapshot
	policyJSON     []byte
	validator      *wire.Validator
	nonce          string
}

func performanceTestCanonical(t *testing.T, v any) []byte {
	t.Helper()
	raw, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	raw, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		t.Fatal(e)
	}
	return raw
}
func performanceTestID(t *testing.T, kind string) string {
	t.Helper()
	var raw [16]byte
	if _, e := rand.Read(raw[:]); e != nil {
		t.Fatal(e)
	}
	return StableID(kind, hex.EncodeToString(raw[:]))
}
func newPerformanceAccountFixture(t *testing.T, fixtureOrigins bool) *performanceAccountFixture {
	t.Helper()
	admin := performanceStorageAdmin(t)
	var nonce [16]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		t.Fatal(e)
	}
	n := hex.EncodeToString(nonce[:])
	f := &performanceAccountFixture{t: t, admin: admin, store: NewPerformanceAccountStore(), nonce: n}
	tenant := StableID("tenant", n)
	f.issuer = domain.PerformanceActor{TenantID: tenant, PrincipalID: StableID("principal", n, "operator"), Region: "account-storage", RequiredRole: "OPERATOR", SessionEpoch: 1, AuthorizationVersion: 1}
	f.player = f.issuer
	f.player.PrincipalID = StableID("principal", n, "player")
	f.player.RequiredRole = "PLAYER"
	for _, a := range []domain.PerformanceActor{f.issuer, f.player} {
		f.seedActor(a)
	}
	login := "dreamecho_performance_" + n
	var passwordBytes [32]byte
	if _, err := rand.Read(passwordBytes[:]); err != nil {
		t.Fatal("fixture password generation failed")
	}
	password := hex.EncodeToString(passwordBytes[:])
	quoted := pgx.Identifier{login}.Sanitize()
	if _, e := admin.Exec(context.Background(), "CREATE ROLE "+quoted+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION PASSWORD '"+password+"'"); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := admin.Exec(context.Background(), "DROP ROLE "+quoted); e != nil {
			t.Error(e)
		}
	})
	if _, e := admin.Exec(context.Background(), "GRANT dreamecho_core TO "+quoted); e != nil {
		t.Fatal(e)
	}
	config := admin.Config().Copy()
	config.ConnConfig.User = login
	config.ConnConfig.Password = password
	config.MaxConns = 8
	var e error
	f.core, e = pgxpool.NewWithConfig(context.Background(), config)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(f.core.Close)
	f.manager, e = platform.NewManager(f.core, platform.Options{LockTimeout: 2 * time.Second, StatementTimeout: 5 * time.Second, TransactionTimeout: 8 * time.Second})
	if e != nil {
		t.Fatal(e)
	}
	root := filepath.Join("..", "..", "..", "..", "..", "..")
	schema, e := os.ReadFile(filepath.Join(root, "contracts/json-schema/dreamecho.schema.json"))
	if e != nil {
		t.Fatal(e)
	}
	f.validator, e = wire.NewValidator(schema)
	if e != nil {
		t.Fatal(e)
	}
	f.service = facade.NewPerformanceAccountService(f.store, f.validator, facade.PerformanceAccountOptions{DevelopmentFixtureGrantsEnabled: fixtureOrigins})
	return f
}
func (f *performanceAccountFixture) seedActor(a domain.PerformanceActor) {
	t := f.t
	t.Helper()
	ctx := context.Background()
	valid := time.Now().UTC().Add(time.Hour)
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.principals VALUES($1,$2,$3)`, a.TenantID, a.PrincipalID, a.Region); e != nil {
		t.Fatal(e)
	}
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.session_controls VALUES($1,$2,$3,$4,$5,true)`, a.TenantID, a.PrincipalID, a.Region, a.SessionEpoch, a.AuthorizationVersion); e != nil {
		t.Fatal(e)
	}
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_identity.memberships(tenant_id,principal_id,region,membership_id,role_name,authorization_version,valid_until)VALUES($1,$2,$3,$4,$5,$6,$7)`, a.TenantID, a.PrincipalID, a.Region, StableID("membership", f.nonce, a.PrincipalID, a.Region), a.RequiredRole, a.AuthorizationVersion, valid); e != nil {
		t.Fatal(e)
	}
	// Real owner rows with ready/unexpired continuity; detailed attached-primary
	// witness verification belongs to Root's actual HTTP integration tests.
	if _, e := f.admin.Exec(ctx, `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,proof_hash,proof_expires_at,history_scope_hash,dispatch_budget_scope_hash,old_writer_fenced,ready)SELECT $1,$2,$3,1,'storage-fixture',(SELECT oid::text FROM pg_database WHERE datname=current_database()),pg_postmaster_start_time()::text,'SAME_AUTHORITY_CONTINUOUS',$4,$5,$4,$4,true,true`, a.TenantID, a.PrincipalID, a.Region, "sha256:"+strings.Repeat("a", 64), valid); e != nil {
		t.Fatal(e)
	}
}
func (f *performanceAccountFixture) within(a domain.PerformanceActor, fn func(context.Context) error) (platform.CommitKnowledge, error) {
	return f.manager.Within(context.Background(), platform.Scope{TenantID: a.TenantID, PrincipalID: a.PrincipalID, Region: a.Region}, fn)
}
func (f *performanceAccountFixture) commit(a domain.PerformanceActor, fn func(context.Context) error) {
	f.t.Helper()
	k, e := f.within(a, fn)
	if e != nil || k != platform.Committed {
		f.t.Fatalf("account transaction %s: %v", k, e)
	}
}
func (f *performanceAccountFixture) seedPolicy() {
	t := f.t
	t.Helper()
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/PerformancePolicyDefinitionV1.json"))
	if e != nil {
		t.Fatal(e)
	}
	f.policyJSON, e = jsoncanonicalizer.Transform(raw)
	if e != nil {
		t.Fatal(e)
	}
	var source struct {
		Subscriptions []domain.PerformanceSubscriptionSnapshot `json:"subscriptions"`
		QuotaPolicies []domain.PerformanceQuotaSnapshot        `json:"quotaPolicies"`
	}
	if json.Unmarshal(f.policyJSON, &source) != nil || len(source.Subscriptions) == 0 {
		t.Fatal("source fixture")
	}
	ref := domain.PerformancePolicyReference{PolicyID: StableID("policy", f.nonce), Revision: 1, ContentHash: performanceRawHash(f.policyJSON)}
	benefits := domain.PerformanceBenefitSnapshot{SchemaVersion: "1", SourcePolicy: ref, Subscription: source.Subscriptions[0], QuotaPolicies: []domain.PerformanceQuotaSnapshot{}}
	for _, key := range benefits.Subscription.QuotaPolicyKeys {
		for _, q := range source.QuotaPolicies {
			if q.Key == key {
				benefits.QuotaPolicies = append(benefits.QuotaPolicies, q)
			}
		}
	}
	br := performanceTestCanonical(t, benefits)
	f.approved = domain.ApprovedSubscriptionSnapshot{SourcePolicy: ref, Benefits: benefits, CanonicalBenefitsJSON: br, BenefitsHash: performanceRawHash(br)}
	f.commit(f.issuer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		at, e := f.store.ReadClock(ctx)
		if e != nil {
			return e
		}
		id := StableID("operation", f.nonce, "source-policy")
		if e = tx.QueryRow(ctx, `SELECT dreamecho_operations.performance_policy_entity_tag($1,1,$2)`, ref.PolicyID, ref.ContentHash).Scan(&f.approved.PolicyETag); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_bodies VALUES($1,$2,$3,$4)`, f.issuer.TenantID, f.issuer.Region, ref.ContentHash, string(f.policyJSON)); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_revisions VALUES($1,$2,$3,1,$4,$5,$6,$7,$8,'performance_policy.create')`, f.issuer.TenantID, f.issuer.Region, ref.PolicyID, ref.ContentHash, f.approved.PolicyETag, f.issuer.PrincipalID, at, id); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_commands(tenant_id,region,principal_id,operation_id,operation_kind,idempotency_key,request_fingerprint,policy_id,revision,accepted_session_epoch,accepted_authorization_version,published_at)VALUES($1,$2,$3,$4,'performance_policy.create',$5,dreamecho_operations.performance_policy_fingerprint('performance_policy.create',$6,NULL,$7),$6,1,1,1,$8)`, f.issuer.TenantID, f.issuer.Region, f.issuer.PrincipalID, id, "performance_source_"+f.nonce, ref.PolicyID, string(f.policyJSON), at); e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.performance_policy_heads VALUES($1,$2,$3,1,$4)`, f.issuer.TenantID, f.issuer.Region, ref.PolicyID, id)
		return e
	})
}
func (f *performanceAccountFixture) grant(origin, key string, ttl time.Duration) (domain.AccountEntitlementWrite, domain.GrantAccountEntitlementCommand) {
	f.t.Helper()
	var result domain.AccountEntitlementWrite
	var command domain.GrantAccountEntitlementCommand
	f.commit(f.issuer, func(ctx context.Context) error {
		now, e := f.store.ReadClock(ctx)
		if e != nil {
			return e
		}
		scope, e := performanceScope(f.issuer, f.issuer.PrincipalID)
		if e != nil {
			return e
		}
		request := domain.GrantAccountEntitlementRequest{TargetPrincipalID: f.player.PrincipalID, SubscriptionOfferKey: f.approved.Benefits.Subscription.Key, ValidFrom: now.Format(time.RFC3339Nano), ValidUntil: now.Add(ttl).Format(time.RFC3339Nano), Origin: origin, IssuerScopeHash: scope}
		command, e = f.service.DecodeGrant(performanceTestCanonical(f.t, request), key, f.approved.PolicyETag)
		if e != nil {
			return e
		}
		result, e = f.service.Grant(ctx, f.issuer, command, f.approved)
		return e
	})
	return result, command
}

func TestPerformanceAccountStorageNonOwnerReadAndEmptyClearDoNotSeedRights(t *testing.T) {
	f := newPerformanceAccountFixture(t, false)
	f.commit(f.player, func(ctx context.Context) error {
		state, e := f.service.ReadOwnInputs(ctx, f.player)
		if e != nil {
			return e
		}
		if state.EntitlementRevision != 0 || len(state.Periods) != 0 || len(state.GrantedModeKeys) != 0 || state.Preferences.Metadata.Revision != 0 {
			t.Fatal("empty read seeded state")
		}
		return nil
	})
	var count int
	if e := f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1`, f.player.TenantID).Scan(&count); e != nil || count != 0 {
		t.Fatalf("GET wrote control %d %v", count, e)
	}
	f.commit(f.player, func(ctx context.Context) error {
		state, e := f.service.ReadOwnInputs(ctx, f.player)
		if e != nil {
			return e
		}
		catalog := performanceTestCanonical(t, map[string]any{"kind": "not_configured", "schemaVersion": "1", "availability": map[string]string{"execution": "not_configured", "payments": "not_configured", "quotaEnforcement": "not_configured"}})
		tag := `"dreamecho-capability-catalog-` + performanceRawHash(catalog)[7:] + `"`
		req := domain.ReplacePerformancePreferencesRequest{OwnerScopeHash: state.OwnerScopeHash, CatalogTag: tag, EntitlementRevision: 0, Definition: state.Preferences.Definition}
		command, e := f.service.DecodePreferences(performanceTestCanonical(t, req), "performance_empty_clear_01", state.Preferences.Metadata.ETag)
		if e != nil {
			return e
		}
		out, e := f.service.ReplacePreferences(ctx, f.player, command, domain.PreferenceAdmissionSnapshot{PublicCatalogTag: tag, OwnerScopeHash: state.OwnerScopeHash, ExpectedEntitlementRevision: 0, AcceptedDefinition: req.Definition, CanonicalCatalogJSON: catalog})
		if e == nil && (out.Receipt.Metadata.Revision != 1 || out.Snapshot.Definition.SelectedModeKey != nil) {
			t.Fatal("empty clear invented selection")
		}
		return e
	})
	if e := f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=$1`, f.player.TenantID).Scan(&count); e != nil || count != 0 {
		t.Fatal("clear granted benefits")
	}
}
func TestPerformanceAccountStorageGrantOriginalRevokeAndHistoricalLookup(t *testing.T) {
	f := newPerformanceAccountFixture(t, true)
	f.seedPolicy()
	first, command := f.grant("operations_grant", "performance_storage_grant_01", time.Hour)
	f.commit(f.player, func(ctx context.Context) error {
		state, e := f.service.ReadOwnInputs(ctx, f.player)
		if e == nil && (len(state.Periods) != 1 || len(state.GrantedModeKeys) != len(f.approved.Benefits.Subscription.GrantedModeKeys) || state.EntitlementRevision != 1) {
			t.Fatalf("period projection %+v", state)
		}
		return e
	})
	f.commit(f.issuer, func(ctx context.Context) error {
		again, e := f.service.Grant(ctx, f.issuer, command, f.approved)
		if e == nil && string(again.CanonicalResponseJSON) != string(first.CanonicalResponseJSON) {
			t.Fatal("original changed")
		}
		return e
	})
	f.commit(f.issuer, func(ctx context.Context) error {
		scope, e := performanceScope(f.issuer, f.issuer.PrincipalID)
		if e != nil {
			return e
		}
		req := domain.RevokeAccountEntitlementRequest{TargetPrincipalID: f.player.PrincipalID, Reason: "operator_correction", IssuerScopeHash: scope}
		c, e := f.service.DecodeRevoke(performanceTestCanonical(t, req), first.Event.PeriodID, "performance_storage_revoke_02")
		if e != nil {
			return e
		}
		_, e = f.service.Revoke(ctx, f.issuer, c)
		return e
	})
	f.commit(f.player, func(ctx context.Context) error {
		state, e := f.service.ReadOwnInputs(ctx, f.player)
		if e == nil && (len(state.Periods) != 0 || len(state.GrantedModeKeys) != 0 || state.EntitlementRevision != 2) {
			t.Fatal("revoked period still active")
		}
		return e
	})
	f.commit(f.issuer, func(ctx context.Context) error {
		p, e := f.store.ReadPeriod(ctx, f.issuer, f.player.PrincipalID, first.Event.PeriodID)
		if e == nil && (p.Revocation == nil || p.Grant.PeriodID != first.Event.PeriodID) {
			t.Fatal("historical grant lost")
		}
		return e
	})
}

func (f *performanceAccountFixture) selectMode(ctx context.Context, mode, key string) (domain.PerformancePreferenceWrite, error) {
	state, e := f.service.ReadOwnInputs(ctx, f.player)
	if e != nil {
		return domain.PerformancePreferenceWrite{}, e
	}
	raw, e := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "contracts/examples/accepted/CustomerPerformanceCatalogDefinitionV1.json"))
	if e != nil {
		return domain.PerformancePreferenceWrite{}, e
	}
	catalog, e := jsoncanonicalizer.Transform(raw)
	if e != nil {
		return domain.PerformancePreferenceWrite{}, e
	}
	tag := `"dreamecho-capability-catalog-` + performanceRawHash(catalog)[7:] + `"`
	d := domain.PerformancePreferenceDefinition{SchemaVersion: "1", SelectedModeKey: &mode, OfferSelections: []domain.PerformanceOfferSelection{}}
	req := domain.ReplacePerformancePreferencesRequest{OwnerScopeHash: state.OwnerScopeHash, CatalogTag: tag, EntitlementRevision: state.EntitlementRevision, Definition: d}
	c, e := f.service.DecodePreferences(performanceTestCanonical(f.t, req), key, state.Preferences.Metadata.ETag)
	if e != nil {
		return domain.PerformancePreferenceWrite{}, e
	}
	return f.service.ReplacePreferences(ctx, f.player, c, domain.PreferenceAdmissionSnapshot{PublicCatalogTag: tag, OwnerScopeHash: state.OwnerScopeHash, ExpectedEntitlementRevision: state.EntitlementRevision, SourcePolicy: &f.approved.SourcePolicy, AcceptedDefinition: d, CanonicalCatalogJSON: catalog})
}
func TestPerformanceAccountStorageDeferredFixtureOriginSwitchRejectsNewSelection(t *testing.T) {
	f := newPerformanceAccountFixture(t, true)
	f.seedPolicy()
	f.grant("development_fixture", "performance_fixture_source_01", time.Hour)
	k, e := f.within(f.player, func(ctx context.Context) error {
		if _, e := f.selectMode(ctx, "quick_chat", "performance_fixture_select_02"); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `SELECT set_config('dreamecho.performance_fixture_origin_enabled','off',true)`)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatalf("disabled fixture origin committed selection: %s %v", k, e)
	}
	var count int
	if e = f.admin.QueryRow(context.Background(), `SELECT count(*) FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=$1`, f.player.TenantID).Scan(&count); e != nil || count != 0 {
		t.Fatal("fixture switch left preference effect")
	}
}
func TestPerformanceAccountStorageDeferredPeriodExpiryRollsBackPreference(t *testing.T) {
	f := newPerformanceAccountFixture(t, false)
	f.seedPolicy()
	grant, _ := f.grant("operations_grant", "performance_short_grant_01", 900*time.Millisecond)
	until, e := domain.ParsePerformanceTimestamp(grant.Event.ValidUntil)
	if e != nil {
		t.Fatal(e)
	}
	k, e := f.within(f.player, func(ctx context.Context) error {
		if _, e := f.selectMode(ctx, "quick_chat", "performance_expiring_select_02"); e != nil {
			return e
		}
		tx, _ := platform.Session(ctx)
		_, e := tx.Exec(ctx, `SELECT pg_sleep(greatest(0,extract(epoch FROM $1::timestamptz-clock_timestamp()))+0.015)`, until)
		return e
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatalf("expired period committed preference: %s %v", k, e)
	}
	f.commit(f.player, func(ctx context.Context) error {
		v, e := f.service.ReadOwnInputs(ctx, f.player)
		if e == nil && (v.Preferences.Metadata.Revision != 0 || len(v.GrantedModeKeys) != 0 || v.EntitlementRevision != 1) {
			t.Fatal("expiry rewrote original heads or granted rights")
		}
		return e
	})
}
