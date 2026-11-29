//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/commerce/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

type performanceCaptureGrant struct {
	*PerformanceAccountStore
	record *domain.PersistEntitlementGrant
}

type performanceCaptureRevocation struct {
	*PerformanceAccountStore
	record *domain.PersistEntitlementRevocation
}

func (s *performanceCaptureRevocation) WriteRevocation(_ context.Context, _ domain.PerformanceActor, p domain.PersistEntitlementRevocation) (domain.AccountEntitlementWrite, error) {
	s.record = &p
	return p.Result, nil
}

func TestPerformanceAccountStorageRawNullRevocationReasonRejectedAtInsert(t *testing.T) {
	f := newPerformanceAccountFixture(t, false)
	f.seedPolicy()
	grant, _ := f.grant("operations_grant", "performance_null_reason_grant", time.Hour)
	capture := &performanceCaptureRevocation{PerformanceAccountStore: f.store}
	service := facade.NewPerformanceAccountService(capture, f.validator, facade.PerformanceAccountOptions{})
	f.commit(f.issuer, func(ctx context.Context) error {
		scope, _ := performanceScope(f.issuer, f.issuer.PrincipalID)
		req := domain.RevokeAccountEntitlementRequest{TargetPrincipalID: f.player.PrincipalID, Reason: "operator_correction", IssuerScopeHash: scope}
		c, e := service.DecodeRevoke(performanceTestCanonical(t, req), grant.Event.PeriodID, "performance_null_reason_revoke")
		if e != nil {
			return e
		}
		_, e = service.Revoke(ctx, f.issuer, c)
		return e
	})
	if capture.record == nil {
		t.Fatal("missing real prepared revocation")
	}
	p := capture.record
	var event map[string]any
	if json.Unmarshal(p.EventJSON, &event) != nil {
		t.Fatal("event")
	}
	event["reason"] = nil
	raw := performanceTestCanonical(t, event)
	at, e := domain.ParsePerformanceTimestamp(p.Result.Event.EffectiveAt)
	if e != nil {
		t.Fatal(e)
	}
	var insertError error
	rollback := errors.New("raw guard probe rollback")
	_, _ = f.within(f.issuer, func(ctx context.Context) error {
		tx, _ := platform.Session(ctx)
		_, insertError = tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_entitlement_events(tenant_id,principal_id,region,operation_id,issuer_principal_id,owner_scope_hash,issuer_scope_hash,entitlement_revision,event_kind,revoked_grant_operation_id,effective_at,event_json,event_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,'revoke',$9,$10,$11,$12)`, f.issuer.TenantID, f.player.PrincipalID, f.issuer.Region, p.Record.OperationID, f.issuer.PrincipalID, p.Record.OwnerScopeHash, p.Record.IssuerScopeHash, p.Record.NextControl.EntitlementRevision, p.RevokedGrantOperationID, at, string(raw), performanceRawHash(raw))
		if insertError != nil {
			return insertError
		}
		return rollback
	})
	var server *pgconn.PgError
	if !errors.As(insertError, &server) || server.Code != "23514" {
		t.Fatalf("finite reason INSERT guard accepted null or failed elsewhere: %v", insertError)
	}
}

func (s *performanceCaptureGrant) WriteGrant(_ context.Context, _ domain.PerformanceActor, p domain.PersistEntitlementGrant) (domain.AccountEntitlementWrite, error) {
	s.record = &p
	return p.Result, nil
}
func (f *performanceAccountFixture) grantCommand(ctx context.Context, origin, key string, ttl time.Duration) (domain.GrantAccountEntitlementCommand, error) {
	now, e := f.store.ReadClock(ctx)
	if e != nil {
		return domain.GrantAccountEntitlementCommand{}, e
	}
	scope, e := performanceScope(f.issuer, f.issuer.PrincipalID)
	if e != nil {
		return domain.GrantAccountEntitlementCommand{}, e
	}
	request := domain.GrantAccountEntitlementRequest{TargetPrincipalID: f.player.PrincipalID, SubscriptionOfferKey: f.approved.Benefits.Subscription.Key, ValidFrom: now.Format(time.RFC3339Nano), ValidUntil: now.Add(ttl).Format(time.RFC3339Nano), Origin: origin, IssuerScopeHash: scope}
	return f.service.DecodeGrant(performanceTestCanonical(f.t, request), key, f.approved.PolicyETag)
}
func (f *performanceAccountFixture) captureGrant() domain.PersistEntitlementGrant {
	f.t.Helper()
	capture := &performanceCaptureGrant{PerformanceAccountStore: f.store}
	service := facade.NewPerformanceAccountService(capture, f.validator, facade.PerformanceAccountOptions{})
	f.commit(f.issuer, func(ctx context.Context) error {
		c, e := f.grantCommand(ctx, "operations_grant", "performance_raw_guard_01", time.Hour)
		if e != nil {
			return e
		}
		_, e = service.Grant(ctx, f.issuer, c, f.approved)
		return e
	})
	if capture.record == nil {
		f.t.Fatal("missing prepared effect")
	}
	return *capture.record
}
func performanceCloneGrant(t *testing.T, p domain.PersistEntitlementGrant) domain.PersistEntitlementGrant {
	t.Helper()
	raw, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var v domain.PersistEntitlementGrant
	if json.Unmarshal(raw, &v) != nil {
		t.Fatal("clone")
	}
	return v
}
func (f *performanceAccountFixture) assertNoAccountEffects() {
	f.t.Helper()
	var controls, events, prefs, commands int
	e := f.admin.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM dreamecho_commerce.performance_account_controls WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_entitlement_events WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_preference_revisions WHERE tenant_id=$1),(SELECT count(*) FROM dreamecho_commerce.performance_account_commands WHERE tenant_id=$1)`, f.player.TenantID).Scan(&controls, &events, &prefs, &commands)
	if e != nil || controls+events+prefs+commands != 0 {
		f.t.Fatalf("partial account effects %d/%d/%d/%d %v", controls, events, prefs, commands, e)
	}
}
func TestPerformanceAccountStorageRawPartialAndSourceProofRejectWhole(t *testing.T) {
	f := newPerformanceAccountFixture(t, false)
	f.seedPolicy()
	prepared := f.captureGrant()
	t.Run("empty-control", func(t *testing.T) {
		k, e := f.within(f.issuer, func(ctx context.Context) error {
			tx, _ := platform.Session(ctx)
			h, _ := performanceScope(f.issuer, f.player.PrincipalID)
			_, e := tx.Exec(ctx, `INSERT INTO dreamecho_commerce.performance_account_controls(tenant_id,principal_id,region,owner_scope_hash,entitlement_revision,preference_revision,retained_period_operation_ids)VALUES($1,$2,$3,$4,0,0,ARRAY[]::text[])`, f.player.TenantID, f.player.PrincipalID, f.player.Region, h)
			return e
		})
		if e == nil || k != platform.KnownNotCommitted {
			t.Fatal("orphan control committed")
		}
		f.assertNoAccountEffects()
	})
	for _, change := range []string{"response-tag", "source-subscription", "fingerprint", "scope-hash"} {
		t.Run(change, func(t *testing.T) {
			p := performanceCloneGrant(t, prepared)
			switch change {
			case "response-tag":
				var v map[string]any
				_ = json.Unmarshal(p.Record.CanonicalResponseJSON, &v)
				v["receipt"].(map[string]any)["metadata"].(map[string]any)["etag"] = `"wrong"`
				p.Record.CanonicalResponseJSON = performanceTestCanonical(t, v)
				p.Record.ResponseHash = performanceRawHash(p.Record.CanonicalResponseJSON)
			case "source-subscription":
				p.Result.Event.Benefits.Subscription.Price.MinorUnits = "1"
				p.BenefitsJSON = performanceTestCanonical(t, p.Result.Event.Benefits)
				p.Result.Event.BenefitsHash = performanceRawHash(p.BenefitsJSON)
				p.EventJSON = performanceTestCanonical(t, p.Result.Event)
				m := &p.Result.Receipt.Metadata
				m.EventHash = performanceRawHash(p.EventJSON)
				m.ETag = `"dreamecho-entitlement-event-` + performanceRawHash(performanceTestCanonical(t, map[string]any{"entitlementRevision": m.EntitlementRevision, "eventHash": m.EventHash, "operationId": m.OperationID}))[7:] + `"`
				p.Record.CanonicalResponseJSON = performanceTestCanonical(t, p.Result)
				p.Record.ResponseHash = performanceRawHash(p.Record.CanonicalResponseJSON)
			case "fingerprint":
				p.Record.RequestFingerprint = "sha256:" + strings.Repeat("0", 64)
			case "scope-hash":
				p.Record.OwnerScopeHash = "sha256:" + strings.Repeat("0", 64)
			}
			k, e := f.within(f.issuer, func(ctx context.Context) error { _, e := f.store.WriteGrant(ctx, f.issuer, p); return e })
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatalf("bad %s committed: %s %v", change, k, e)
			}
			f.assertNoAccountEffects()
		})
	}
	f.commit(f.issuer, func(ctx context.Context) error { _, e := f.store.WriteGrant(ctx, f.issuer, prepared); return e })
}
func TestPerformanceAccountStorageDeferredActorAndWriterChangesRejectWhole(t *testing.T) {
	for _, kind := range []string{"authorization", "inactive", "writer", "writer-generation"} {
		t.Run(kind, func(t *testing.T) {
			f := newPerformanceAccountFixture(t, false)
			f.seedPolicy()
			p := f.captureGrant()
			k, e := f.within(f.issuer, func(ctx context.Context) error {
				if _, e := f.store.WriteGrant(ctx, f.issuer, p); e != nil {
					return e
				}
				tx, _ := platform.Session(ctx)
				sql := `UPDATE dreamecho_identity.session_controls SET authorization_version=authorization_version+1 WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				if kind == "inactive" {
					sql = `UPDATE dreamecho_identity.session_controls SET active=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				}
				if kind == "writer" {
					sql = `UPDATE dreamecho_operations.authority_continuity SET ready=false WHERE tenant_id=$1 AND principal_id=$2 AND region=$3`
				}
				if kind == "writer-generation" {
					sql = `INSERT INTO dreamecho_operations.authority_continuity(tenant_id,principal_id,region,generation,cluster_identity,database_identity,writer_identity,continuity_class,old_writer_fenced,ready)SELECT tenant_id,principal_id,region,generation+1,cluster_identity,database_identity,writer_identity,'RECOVERED_HISTORY_UNPROVEN',false,false FROM dreamecho_operations.authority_continuity WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 ORDER BY generation DESC LIMIT 1`
				}
				_, e := tx.Exec(ctx, sql, f.issuer.TenantID, f.issuer.PrincipalID, f.issuer.Region)
				return e
			})
			if e == nil || k != platform.KnownNotCommitted {
				t.Fatalf("tail %s committed: %s %v", kind, k, e)
			}
			f.assertNoAccountEffects()
		})
	}
}
func TestPerformanceAccountStorageCapacityAndExpiredReferencePruning(t *testing.T) {
	t.Run("inclusive128", func(t *testing.T) {
		f := newPerformanceAccountFixture(t, false)
		f.seedPolicy()
		for i := 0; i < 128; i++ {
			f.grant("operations_grant", fmt.Sprintf("performance_capacity_%03d", i), time.Hour)
		}
		k, e := f.within(f.issuer, func(ctx context.Context) error {
			c, e := f.grantCommand(ctx, "operations_grant", "performance_capacity_over_129", time.Hour)
			if e != nil {
				return e
			}
			_, e = f.service.Grant(ctx, f.issuer, c, f.approved)
			return e
		})
		if !errors.Is(e, domain.ErrPerformanceEntitlementCapacity) || k != platform.KnownNotCommitted {
			t.Fatalf("129th grant: %s %v", k, e)
		}
		f.commit(f.player, func(ctx context.Context) error {
			rows, e := f.store.ReadAccount(ctx, f.player, f.player.PrincipalID)
			if e == nil && (len(rows.Control.RetainedPeriodOperationIDs) != 128 || len(rows.Periods) != 128 || rows.Control.EntitlementRevision != 128) {
				t.Fatal("capacity truncated or reset")
			}
			return e
		})
	})
	t.Run("expired-history", func(t *testing.T) {
		f := newPerformanceAccountFixture(t, false)
		f.seedPolicy()
		old, _ := f.grant("operations_grant", "performance_prune_old_01", 250*time.Millisecond)
		until, e := domain.ParsePerformanceTimestamp(old.Event.ValidUntil)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.admin.Exec(context.Background(), `SELECT pg_sleep(greatest(0,extract(epoch FROM $1::timestamptz-clock_timestamp()))+0.015)`, until); e != nil {
			t.Fatal(e)
		}
		fresh, _ := f.grant("operations_grant", "performance_prune_new_02", time.Hour)
		f.commit(f.issuer, func(ctx context.Context) error {
			rows, e := f.store.ReadAccount(ctx, f.issuer, f.player.PrincipalID)
			if e != nil {
				return e
			}
			if len(rows.Control.RetainedPeriodOperationIDs) != 1 || rows.Control.RetainedPeriodOperationIDs[0] != fresh.Receipt.OperationID || rows.Control.EntitlementRevision != 2 {
				t.Fatal("expiry pruning reset or lost current grant")
			}
			p, e := f.store.ReadPeriod(ctx, f.issuer, f.player.PrincipalID, old.Event.PeriodID)
			if e == nil && (p.Grant.ValidUntil != old.Event.ValidUntil || p.Revocation != nil) {
				t.Fatal("expiry rewrote immutable grant")
			}
			return e
		})
	})
}
func TestPerformanceAccountStorageCurrentRoleAndSamePrincipalRealmBinding(t *testing.T) {
	f := newPerformanceAccountFixture(t, false)
	bad := f.player
	bad.RequiredRole = "OPERATOR"
	k, e := f.within(f.player, func(ctx context.Context) error {
		return f.store.LockAccount(ctx, bad, f.player.PrincipalID, domain.AccountWriteLock)
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("PLAYER borrowed OPERATOR")
	}
	k, e = f.within(f.player, func(ctx context.Context) error {
		return f.store.LockAccount(ctx, f.player, f.issuer.PrincipalID, domain.AccountReadLock)
	})
	if e == nil || k != platform.KnownNotCommitted {
		t.Fatal("PLAYER read foreign account")
	}
	var original domain.PerformanceAccountInputs
	f.commit(f.player, func(ctx context.Context) error {
		var e error
		original, e = f.service.ReadOwnInputs(ctx, f.player)
		return e
	})
	for i := 0; i < 2; i++ {
		a := f.player
		if i == 0 {
			a.TenantID = StableID("tenant", f.nonce, "other")
		} else {
			a.Region = "account-other"
		}
		f.seedActor(a)
		f.commit(a, func(ctx context.Context) error {
			state, e := f.service.ReadOwnInputs(ctx, a)
			if e == nil && (state.OwnerScopeHash == original.OwnerScopeHash || state.Preferences.Metadata.ETag == original.Preferences.Metadata.ETag) {
				t.Fatal("realm zero preference alias")
			}
			return e
		})
		_, e = f.within(a, func(ctx context.Context) error {
			_, e := f.store.InspectOriginal(ctx, a, domain.PerformanceAccountOriginalQuery{OperationType: "performance_preferences.replace", TargetID: "performance-preferences", IdempotencyKey: "performance_foreign_realm_01", RequestFingerprint: "sha256:" + strings.Repeat("0", 64), OwnerScopeHash: original.OwnerScopeHash})
			return e
		})
		if !errors.Is(e, domain.ErrPerformanceAccountConflict) {
			t.Fatalf("foreign original scope not rejected: %v", e)
		}
	}
}
