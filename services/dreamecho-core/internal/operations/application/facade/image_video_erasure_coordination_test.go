package facade

import (
	"context"
	"errors"
	"testing"
	"time"

	"dreamecho.local/core/internal/operations/domain"
)

// No database is modeled here. This cleanup-only UOW lets the old blocked
// implementation return after cancellation; the successful path must not use it.
type cancelledErasureCleanupUOW struct{}

func (cancelledErasureCleanupUOW) Within(ctx context.Context, _ domain.Scope, _ func(context.Context) error) (Knowledge, error) {
	if err := ctx.Err(); err != nil {
		return KnownNotCommitted, err
	}
	return KnownNotCommitted, errors.New("busy cleanup attempted unexpected I/O")
}

func TestImageVideoBusyErasurePassDoesNotBlockOrAdvanceCursor(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run(map[bool]string{false: "active", true: "cancelled"}[cancelled], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			if cancelled {
				cancel()
			}
			service := &ImageVideoExecutionService{config: ImageVideoExecutionConfig{WorkerUnitOfWork: cancelledErasureCleanupUOW{}}, erasureAfter: map[string]string{"tenant:region": "original-owner"}}
			service.erasureMu.Lock()
			done := make(chan error, 1)
			go func() {
				done <- service.drainVisualErasures(ctx, Scope{TenantID: "tenant", PrincipalID: "other", Region: "region"}, 1)
			}()
			defer func() {
				cancel()
				service.erasureMu.Unlock()
			}()
			select {
			case err := <-done:
				if cancelled && !errors.Is(err, context.Canceled) || !cancelled && err != nil {
					t.Fatal("busy erasure returned the wrong coordination result", err)
				}
				if service.erasureAfter["tenant:region"] != "original-owner" {
					t.Fatal("skipped cleanup advanced the shared erasure cursor")
				}
			case <-time.After(time.Second):
				cancel()
				service.erasureMu.Unlock()
				<-done
				service.erasureMu.Lock()
				t.Fatal("busy erasure serialized an independent or cancelled drain")
			}
		})
	}
}
