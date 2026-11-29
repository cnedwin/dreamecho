//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	definition "dreamecho.local/core/internal/content/adapters/definition"
	contentDB "dreamecho.local/core/internal/content/adapters/postgres"
	content "dreamecho.local/core/internal/content/application/facade"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	platform "dreamecho.local/core/platform/postgres"
)

type eraseAfterCapabilityResponse struct {
	actual     core.AuthorCapabilitySender
	erase      func() error
	proposed   bool
	erasureErr error
}

func (s *eraseAfterCapabilityResponse) SendAuthorCapability(ctx context.Context, permit *core.AuthorCapabilityPermit) ([]byte, error) {
	raw, err := s.actual.SendAuthorCapability(ctx, permit)
	if err != nil {
		return raw, err
	}
	var response struct {
		Status    string
		Transport struct {
			State       string
			OutputState string
			HTTPStatus  int
		}
	}
	if json.Unmarshal(raw, &response) == nil && response.Status == "proposed" && response.Transport.State == "response_received" && response.Transport.OutputState == "complete" && response.Transport.HTTPStatus == 200 {
		s.proposed = true
		s.erasureErr = s.erase()
		if s.erasureErr != nil {
			return nil, s.erasureErr
		}
	}
	return raw, nil
}

func TestAuthorCapabilityBackupActualResponseRejectedAfterSourceErasure(t *testing.T) {
	authorCapabilityErasureScenario(t, authorFallbackOptions{}, nil)
}

func authorCapabilityErasureScenario(t *testing.T, options authorFallbackOptions, after func(*productionAuthorRegistryFixture, *core.AuthorCapabilityService, core.AuthorCapabilityInitialResult, domain.AuthorExecutionLocator, *atomic.Int64, *atomic.Int64, string, string, string, uint64)) {
	options.playerPrice = "7"
	options.scenario = func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, locator domain.AuthorExecutionLocator, sender core.AuthorCapabilitySender, primary, backup *atomic.Int64) {
		ctx := context.Background()
		f := reg.execution
		var asset, hash string
		var revision uint64
		err := f.admin.QueryRow(ctx, `SELECT admission_json::jsonb->'binding'->'task'->'purpose'->'editor'->>'characterAssetId', (admission_json::jsonb->'binding'->'task'->'purpose'->'editor'->>'revision')::bigint, admission_json::jsonb->'binding'->'task'->'purpose'->'editor'->>'contentHash' FROM dreamecho_commerce.performance_admissions WHERE tenant_id=$1 AND operation_id=$2`, locator.Scope.TenantID, locator.OperationID).Scan(&asset, &revision, &hash)
		if err != nil || asset == "" || revision == 0 || hash == "" {
			t.Fatal("original editor metadata", err)
		}
		var matched int
		err = f.admin.QueryRow(ctx, `SELECT count(*) FROM dreamecho_content.character_revisions WHERE tenant_id=$1 AND principal_id=$2 AND region=$3 AND character_asset_id=$4 AND revision=$5 AND content_hash=$6`, locator.Scope.TenantID, locator.Scope.PrincipalID, locator.Scope.Region, asset, revision, hash).Scan(&matched)
		if err != nil || matched != 1 {
			t.Fatal("original editor revision", matched, err)
		}
		characters := content.NewCharacterService(contentDB.NewStore(), definition.NewDecoder(loadHTTPValidator(t)), nil)
		wrapped := &eraseAfterCapabilityResponse{actual: sender}
		wrapped.erase = func() error {
			k, e := f.within(func(tx context.Context) error {
				_, e := characters.EraseVersion(tx, content.Scope{TenantID: locator.Scope.TenantID, PrincipalID: locator.Scope.PrincipalID, Region: locator.Scope.Region}, content.CharacterErasureCommand{CharacterAssetID: asset, Revision: revision, ErasureID: typed("erasure", t.Name()+"v2-response")})
				return e
			})
			if k != platform.Committed && e == nil {
				return domain.ErrRoutingInvalid
			}
			return e
		}
		follow, err := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: wrapped, SigningKey: []byte(strings.Repeat("k", 32))})
		if err != nil {
			t.Fatal(err)
		}
		delay := time.Duration(first.Plan.RetryBackoffMs)*time.Millisecond + 25*time.Millisecond
		if delay > 30*time.Second || !time.Now().Add(delay).Before(first.Lease.LeaseUntil) {
			t.Fatal("bounded original retry window required")
		}
		time.Sleep(delay)
		result, err := follow.Continue(ctx, first.Lease)
		if !wrapped.proposed || wrapped.erasureErr != nil || err == nil || result.Knowledge != domain.KnownNotCommitted || result.Outcome != "unknown" || result.Terminal != nil || primary.Load() != 1 || backup.Load() != 1 {
			t.Fatal("erased source accepted or response missing", wrapped.proposed, wrapped.erasureErr, result.Knowledge, result.Outcome, err, primary.Load(), backup.Load())
		}
		var primaryID, backupID, held, captured, released string
		var primaryCount, unknown, extras, results, completions, terminals int
		query := `SELECT
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_operations.author_runtime_dispatches d LEFT JOIN dreamecho_operations.author_runtime_observations o USING(tenant_id,principal_id,region,operation_id) WHERE d.tenant_id=$1 AND d.operation_id=$2 AND coalesce(o.outcome,'unknown')='unknown'),
(SELECT count(*) FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2 AND budget_kind='extra'),
(SELECT count(*) FROM dreamecho_content.generation_sources WHERE tenant_id=$1 AND operation_id=$2 AND source_kind='RESULT'),
(SELECT count(*) FROM dreamecho_operations.author_capability_completions WHERE tenant_id=$1 AND operation_id=$2),
(SELECT count(*) FROM dreamecho_commerce.performance_terminal_receipts WHERE tenant_id=$1 AND operation_id=$2),
(SELECT provider_call_id FROM dreamecho_operations.author_runtime_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT provider_call_id FROM dreamecho_operations.capability_execution_dispatches WHERE tenant_id=$1 AND operation_id=$2),
(SELECT held_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT captured_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2),
(SELECT released_units::text FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2)`
		read := func() {
			t.Helper()
			if e := f.admin.QueryRow(ctx, query, locator.Scope.TenantID, locator.OperationID).Scan(&primaryCount, &unknown, &extras, &results, &completions, &terminals, &primaryID, &backupID, &held, &captured, &released); e != nil {
				t.Fatal(e)
			}
		}
		read()
		if primaryCount != 1 || unknown != 1 || extras != 1 || results != 0 || completions != 0 || terminals != 0 || held != "7" || captured != "0" || released != "0" || primaryID == "" || backupID == "" || primaryID == backupID {
			t.Fatal("post-erasure originals", primaryCount, unknown, extras, results, completions, terminals, held, captured, released)
		}
		oldPrimary, oldBackup := primaryID, backupID
		if _, err = follow.Continue(ctx, first.Lease); err == nil || primary.Load() != 1 || backup.Load() != 1 {
			t.Fatal("retry resent consumed dispatch", err)
		}
		read()
		if primaryID != oldPrimary || backupID != oldBackup || primaryCount != 1 || unknown != 1 || extras != 1 || results != 0 || completions != 0 || terminals != 0 || held != "7" || captured != "0" || released != "0" {
			t.Fatal("retry changed originals")
		}
		if after != nil {
			after(reg, follow, first, locator, primary, backup, oldPrimary, oldBackup, asset, revision)
		}
	}
	authorCapabilityRealHTTPUnknownThenExtraBackup(t, options)
}
