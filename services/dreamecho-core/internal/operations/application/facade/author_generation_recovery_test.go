package facade

import (
	"context"
	"errors"
	"testing"

	commerce "dreamecho.local/core/internal/commerce/application/facade"
)

// Transaction knowledge mapping only; this is not a database acceptance test.
func TestAuthorGenerationRecoveryProbeUnknownNeverBecomesKnownNegative(t *testing.T) {
	probe := &policyProbeOutcome{knowledge: Reconciling}
	p := NewPublicCore(PublicCoreConfig{UnitOfWork: probe})
	e := p.authorGenerationRollbackError(context.Background(), PublicRequest{}, commerce.ErrPerformanceQuoteExpired)
	var failure PublicFailure
	if !errors.As(e, &failure) || failure.Status != 503 || failure.Code != "DREAMECHO_OPERATION_UNKNOWN_OUTCOME" || failure.Retryable || probe.calls != 1 {
		t.Fatal("unknown probe became expired/failed/retryable", e, probe.calls)
	}
}
