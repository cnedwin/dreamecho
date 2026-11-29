//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

func TestAuthorCapabilityCommittedBackupWinsAgainstPublicCancellation(t *testing.T) {
	var author *httpFixture
	var admission map[string]any
	authorCapabilityRealHTTPUnknownThenExtraBackup(t, authorFallbackOptions{
		playerPrice: "7", capabilityCancellation: true,
		captureAuthor: func(h *httpFixture, write map[string]any) { author, admission = h, write },
		scenario: func(reg *productionAuthorRegistryFixture, execution *core.AuthorExecutionService, first core.AuthorCapabilityInitialResult, locator domain.AuthorExecutionLocator, sender core.AuthorCapabilitySender, primary, backup *atomic.Int64) {
			ctx := context.Background()
			follow, err := core.NewAuthorCapabilityService(core.AuthorCapabilityConfig{Enabled: true, Execution: execution, Store: reg.store, Validator: loadHTTPValidator(t), Sender: sender, SigningKey: []byte(strings.Repeat("k", 32))})
			if err != nil {
				t.Fatal(err)
			}
			delay := time.Duration(first.Plan.RetryBackoffMs)*time.Millisecond + 25*time.Millisecond
			if delay > 30*time.Second || !time.Now().Add(delay).Before(first.Lease.LeaseUntil) {
				t.Fatal("bounded original retry window required")
			}
			time.Sleep(delay)
			completed, err := follow.Continue(ctx, first.Lease)
			if err != nil || completed.Knowledge != domain.Committed || completed.Outcome != "committed" || completed.Terminal == nil || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatal("actual backup did not commit", completed.Knowledge, completed.Outcome, err)
			}
			admin := reg.execution.admin
			snapshot := func() string {
				t.Helper()
				var raw string
				err := admin.QueryRow(ctx, `SELECT jsonb_build_object(
'task',(SELECT to_jsonb(x) FROM dreamecho_operations.author_execution_tasks x WHERE tenant_id=$1 AND operation_id=$2),
'funding',(SELECT to_jsonb(x) FROM dreamecho_commerce.account_money_reservations x WHERE tenant_id=$1 AND operation_id=$2),
'terminal',(SELECT to_jsonb(x) FROM dreamecho_commerce.performance_terminal_receipts x WHERE tenant_id=$1 AND operation_id=$2),
'completion',(SELECT to_jsonb(x) FROM dreamecho_operations.author_capability_completions x WHERE tenant_id=$1 AND operation_id=$2),
'ledger',(SELECT jsonb_agg(to_jsonb(x) ORDER BY transaction_id) FROM dreamecho_commerce.ledger_transactions x WHERE tenant_id=$1))::text`, locator.Scope.TenantID, locator.OperationID).Scan(&raw)
				if err != nil {
					t.Fatal("read committed original", err)
				}
				return raw
			}
			before := snapshot()
			var version uint64
			if err = admin.QueryRow(ctx, `SELECT control_version FROM dreamecho_commerce.performance_operation_controls WHERE tenant_id=$1 AND operation_id=$2`, locator.Scope.TenantID, locator.OperationID).Scan(&version); err != nil {
				t.Fatal(err)
			}
			receipt := admission["receipt"].(map[string]any)
			body, err := json.Marshal(map[string]any{"ownerScopeHash": receipt["ownerScopeHash"], "admissionContentHash": receipt["admissionContentHash"], "expectedControlVersion": version, "reason": "user_requested"})
			if err != nil {
				t.Fatal(err)
			}
			path := "/api/dreamecho/v1/authoring-performance-operations/" + locator.OperationID + "/cancellation-requests"
			var original string
			for attempt := 0; attempt < 2; attempt++ {
				response := author.call("POST", path, string(body), "author_v2_committed_cancel_01")
				var decision struct {
					Decision struct {
						Body struct {
							Disposition string
							Terminal    struct {
								Body     struct{ Kind string }
								Metadata struct{ ContentHash string }
							}
						}
					}
				}
				if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &decision) != nil || decision.Decision.Body.Disposition != "already_terminal" || decision.Decision.Body.Terminal.Body.Kind != "committed" || decision.Decision.Body.Terminal.Metadata.ContentHash != completed.Terminal.Metadata.ContentHash {
					t.Fatal("late cancellation concealed committed result", response.Code)
				}
				if attempt == 0 {
					original = response.Body.String()
				} else if response.Body.String() != original {
					t.Fatal("late cancellation replay changed its original")
				}
				if snapshot() != before {
					t.Fatal("late cancellation changed committed state or funding")
				}
			}
			var held, captured, released string
			var negatives int
			if err = admin.QueryRow(ctx, `SELECT held_units::text,captured_units::text,released_units::text,(SELECT count(*) FROM dreamecho_operations.author_runtime_business_exclusions WHERE tenant_id=$1 AND operation_id=$2) FROM dreamecho_commerce.account_money_reservations WHERE tenant_id=$1 AND operation_id=$2`, locator.Scope.TenantID, locator.OperationID).Scan(&held, &captured, &released, &negatives); err != nil || held != "0" || captured != "7" || released != "0" || negatives != 0 {
				t.Fatal("late cancellation reversed original capture", held, captured, released, negatives, err)
			}
			inspected, err := follow.InspectOriginal(ctx, locator)
			if err != nil || inspected.Knowledge != domain.Committed || !inspected.Original.Located || inspected.Original.TerminalHash != completed.Terminal.Metadata.ContentHash || primary.Load() != 1 || backup.Load() != 1 {
				t.Fatal("committed original could not be inspected after cancellation", err)
			}
		},
	})
}
