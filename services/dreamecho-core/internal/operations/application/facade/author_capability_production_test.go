package facade

import (
	"dreamecho.local/core/internal/operations/domain"
	"testing"
	"time"
)

func TestAuthorCapabilityProjectionNeverGeneratesLocalSuccess(t *testing.T) {
	h := &authorCapabilityProjection{}
	_, e := h.Generate(AuthorSyntheticContext{})
	if e == nil {
		t.Fatal("projection is not a provider")
	}
	if h.Describe().HandlerKey == NewLocalSyntheticAuthorHandler().Describe().HandlerKey {
		t.Fatal("real Runtime projection must have its own immutable descriptor")
	}
	if _, e = NewAuthorCapabilityExecutionService(AuthorExecutionServiceConfig{}, nil); e == nil {
		t.Fatal("missing actual authority must fail closed")
	}
}
func TestAuthorCapabilityProjectionCannotReviveLostClaim(t *testing.T) {
	if authorCapabilityCanProject(domain.AuthorExecutionTask{}, domain.AuthorExecutionLease{}, time.Time{}) {
		t.Fatal("empty projection must never become an execution claim")
	}
}
