//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"dreamecho.local/core/internal/operations/adapters/runtimebridge"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Seed only the independently trusted authority; never manufacture dispatch or sender evidence.
func seedPlayerResolutionAuthority(t *testing.T, admin *pgxpool.Pool, scope core.Scope, c runtimebridge.CapabilityResolutionConfig) {
	t.Helper()
	ctx := context.Background()
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SET LOCAL ROLE dreamecho_migration_owner`); err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_resolution_authorities
        (tenant_id,region,authority_id,revision,provider_identity,configuration_hash,endpoint_binding_hash,issuer,key_id,public_key,public_key_hash,active,is_current,valid_from,valid_until)
        VALUES ($1,$2,$3,1,$4,$5,$6,$7,$8,$9,$10,true,true,clock_timestamp()-interval '1 minute',clock_timestamp()+interval '10 minutes')`,
		scope.TenantID, scope.Region, c.AuthorityID, c.ProviderIdentity,
		performanceHash(performanceCanonical(t, c)), domain.PerformancePolicyRawHash([]byte("dreamecho.execution_resolution.endpoint.v2\n"+c.Endpoint)),
		c.Issuer, c.KeyID, c.PublicKey, domain.PerformancePolicyRawHash(c.PublicKey))
	if err != nil {
		t.Fatalf("seed independent resolution authority: %v", err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatalf("commit independent resolution authority: %v", err)
	}
}

func assertPlayerResolutionAuthorityLockAccess(t *testing.T, manager *platform.Manager, scope core.Scope, authorityID string) {
	t.Helper()
	ctx := context.Background()
	scoped := platform.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID, Region: scope.Region}
	k, err := manager.Within(ctx, scoped, func(txctx context.Context) error {
		tx, e := platform.Session(txctx)
		if e != nil {
			return e
		}
		var revision int64
		if e = tx.QueryRow(txctx, `SELECT revision FROM dreamecho_operations.capability_resolution_authorities WHERE tenant_id=$1 AND region=$2 AND authority_id=$3 FOR SHARE`, scope.TenantID, scope.Region, authorityID).Scan(&revision); e != nil {
			return e
		}
		if revision != 1 {
			return fmt.Errorf("unexpected authority revision %d", revision)
		}
		var forced, coreRevision, coreKey, coreConfig, coreInsert, coreDelete, runtimeRevision, discoveryRevision bool
		e = tx.QueryRow(txctx, `SELECT relrowsecurity AND relforcerowsecurity,
          has_column_privilege('dreamecho_core',oid,'revision','UPDATE'),
          has_column_privilege('dreamecho_core',oid,'public_key','UPDATE'),
          has_column_privilege('dreamecho_core',oid,'configuration_hash','UPDATE'),
          has_table_privilege('dreamecho_core',oid,'INSERT'),has_table_privilege('dreamecho_core',oid,'DELETE'),
          has_column_privilege('dreamecho_runtime',oid,'revision','UPDATE'),has_column_privilege('dreamecho_job_discovery',oid,'revision','UPDATE')
          FROM pg_class WHERE oid='dreamecho_operations.capability_resolution_authorities'::regclass`).Scan(&forced, &coreRevision, &coreKey, &coreConfig, &coreInsert, &coreDelete, &runtimeRevision, &discoveryRevision)
		if e != nil {
			return e
		}
		if !forced || !coreRevision || coreKey || coreConfig || coreInsert || coreDelete || runtimeRevision || discoveryRevision {
			return fmt.Errorf("unsafe authority ACL or RLS: forced=%v revision=%v key=%v config=%v insert=%v delete=%v runtime=%v discovery=%v", forced, coreRevision, coreKey, coreConfig, coreInsert, coreDelete, runtimeRevision, discoveryRevision)
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatalf("Core authority share lock / ACL: %s %v", k, err)
	}
	cases := []struct{ name, sql string }{
		{"update_revision", `UPDATE dreamecho_operations.capability_resolution_authorities SET revision=revision WHERE tenant_id=$1 AND region=$2 AND authority_id=$3`},
		{"update_key", `UPDATE dreamecho_operations.capability_resolution_authorities SET public_key=public_key WHERE tenant_id=$1 AND region=$2 AND authority_id=$3`},
		{"insert_copy", `INSERT INTO dreamecho_operations.capability_resolution_authorities SELECT * FROM dreamecho_operations.capability_resolution_authorities WHERE tenant_id=$1 AND region=$2 AND authority_id=$3`},
		{"delete", `DELETE FROM dreamecho_operations.capability_resolution_authorities WHERE tenant_id=$1 AND region=$2 AND authority_id=$3`},
	}
	for _, tc := range cases {
		k, err = manager.Within(ctx, scoped, func(txctx context.Context) error {
			tx, e := platform.Session(txctx)
			if e != nil {
				return e
			}
			tag, e := tx.Exec(txctx, tc.sql, scope.TenantID, scope.Region, authorityID)
			if e == nil {
				return fmt.Errorf("%s unexpectedly executed (affected %d); forcing rollback", tc.name, tag.RowsAffected())
			}
			return e
		})
		var pgerr *pgconn.PgError
		if k != platform.KnownNotCommitted || !errors.As(err, &pgerr) || pgerr.Code != "42501" {
			t.Fatalf("%s expected actual 42501 and rollback: %s %v", tc.name, k, err)
		}
	}
}
