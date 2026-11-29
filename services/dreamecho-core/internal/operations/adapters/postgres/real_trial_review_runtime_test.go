//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"

	core "dreamecho.local/core/internal/operations/application/facade"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Review waits only after Runtime returned, with no business transaction open.
// Its deterministic exact approval is loaded before Core preflight and TxB.
type trialReviewedRuntime struct {
	inner  core.RuntimeInvoker
	review *trialTextReview
	trial  *realModelTrialConfig
	pool   *pgxpool.Pool
	scope  core.Scope
	id     core.Identity
	t      *testing.T
}

func (r trialReviewedRuntime) Execute(ctx context.Context, permit *core.DispatchPermit) (core.RuntimeExecution, error) {
	if r.trial != nil {
		if e := persistRealTrialBinding(r.t, os.Getenv("DREAMECHO_MAIN_JOURNEY_CONTROL"), r.pool, r.scope, r.id); e != nil {
			r.trial.stop(r.t)
			return core.RuntimeExecution{}, e
		}
	}
	result, e := r.inner.Execute(ctx, permit)
	if e == nil && result.Status == "proposed" {
		e = r.review.Review(ctx, result)
	}
	if e != nil && r.trial != nil {
		r.trial.stop(r.t)
	}
	return result, e
}

func TestRealTrialLocalPreflightAcceptanceActualPostgres(t *testing.T) {
	t.Run("original_http_concurrency_and_conflicts", TestArchitecture59OriginalHTTPActualPostgres)
	t.Run("exact_review_and_presend_binding", TestRealTrialReviewedTextActualPostgres)
}
