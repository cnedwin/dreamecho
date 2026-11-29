package facade

import (
	"errors"
	"fmt"
	"testing"
)

func TestContentFailureRetainsStructuredBudgetAcrossTransactionWrapping(t *testing.T) {
	err := contentPublicError(fmt.Errorf("transaction rejected: %w", contentProblem("response_too_large", contentRequestLimit)))
	var detailed DetailedPublicFailure
	if !errors.As(err, &detailed) || detailed.Status != 422 || detailed.Details["reason"] != "response_too_large" || detailed.Details["limitBytes"] != contentRequestLimit {
		t.Fatalf("structured whole-response rejection lost: %#v", err)
	}
}
