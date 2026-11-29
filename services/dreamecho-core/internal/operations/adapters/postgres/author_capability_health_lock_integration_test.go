//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestAuthorCapabilityCoreMayLockHealthButCannotRewriteIt(t *testing.T) {
	r := newProductionAuthorRegistryFixture(t)
	f, model := r.execution, r.backend.Model
	h := domain.CapabilityHealthState{Identity: domain.CapabilityHealthIdentity{TenantID: f.scope.TenantID, Region: f.scope.Region, Capability: "ugc_text", ProviderProfileKey: model.ProviderProfileKey, DeploymentID: model.DeploymentID}, Revision: 1, Generation: 1, State: "closed", FailureTimes: []time.Time{}}
	raw := performanceCanonical(t, h)
	if err := loadHTTPValidator(t).Validate("#/$defs/CapabilityHealthStateV2", []byte(raw)); err != nil {
		t.Fatal(err)
	}
	k, err := f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `INSERT INTO dreamecho_operations.capability_execution_health(tenant_id,region,capability,provider_profile_key,deployment_id,revision,health_json)VALUES($1,$2,'ugc_text',$3,$4,1,$5)`, f.scope.TenantID, f.scope.Region, model.ProviderProfileKey, model.DeploymentID, string(raw))
		if e != nil {
			return e
		}
		var revision int
		return tx.QueryRow(ctx, `SELECT revision FROM dreamecho_operations.capability_execution_health WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3 FOR UPDATE`, f.scope.TenantID, f.scope.Region, model.DeploymentID).Scan(&revision)
	})
	if err != nil || k != platform.Committed {
		t.Fatal("actual Core seed and lock rejected", err)
	}
	k, err = f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE dreamecho_operations.capability_execution_health SET revision=revision WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3`, f.scope.TenantID, f.scope.Region, model.DeploymentID)
		return e
	})
	var pgerr *pgconn.PgError
	if k == platform.Committed || !errors.As(err, &pgerr) || pgerr.Code != "42501" {
		t.Fatal("Core direct health update must be denied", err)
	}
	k, err = f.within(func(ctx context.Context) error {
		tx, e := platform.Session(ctx)
		if e != nil {
			return e
		}
		var actual string
		if e = tx.QueryRow(ctx, `SELECT health_json FROM dreamecho_operations.capability_execution_health WHERE tenant_id=$1 AND region=$2 AND deployment_id=$3`, f.scope.TenantID, f.scope.Region, model.DeploymentID).Scan(&actual); e != nil {
			return e
		}
		if actual != string(raw) {
			t.Error("denied mutation changed original health")
		}
		return nil
	})
	if err != nil || k != platform.Committed {
		t.Fatal("health readback failed", err)
	}
}
