package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
)

// This supervisor has no HTTP surface and receives no Subject or target scope.
// Every write is authorized by the service's actual opaque database lease.
func superviseDevelopmentPlaytestCleanup(parent context.Context, service *core.PlaytestCleanupService) func() {
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var lastWarning time.Time
		observeFailure := func(phase string, knowledge core.Knowledge, e error) {
			if e == nil || errors.Is(e, core.ErrCleanupNotEligible) || errors.Is(e, core.ErrCleanupLease) || errors.Is(e, context.Canceled) {
				return
			}
			if time.Since(lastWarning) >= 10*time.Second {
				fmt.Printf("DreamEcho private cleanup deferred: %s / %s.\n", phase, knowledge)
				lastWarning = time.Now()
			}
		}
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			scan, stopScan := context.WithTimeout(ctx, 2*time.Second)
			ids, e := service.Discover(scan, 32)
			stopScan()
			if e != nil {
				observeFailure("discovery", core.KnownNotCommitted, e)
				continue
			}
			for _, id := range ids {
				if ctx.Err() != nil {
					return
				}
				work, stopWork := context.WithTimeout(ctx, 8*time.Second)
				claim, e := service.Claim(work, id)
				if claim.Knowledge == core.Reconciling {
					_, inspectError := service.Inspect(work, id)
					observeFailure("claim_inspection", core.Reconciling, inspectError)
					stopWork()
					continue
				}
				if e != nil || claim.Knowledge != core.Committed || claim.Lease == nil {
					observeFailure("claim", claim.Knowledge, e)
					stopWork()
					continue
				}
				complete, e := service.Complete(work, claim.Lease)
				if complete.Knowledge == core.KnownNotCommitted && errors.Is(e, core.ErrCleanupScopeChanged) {
					// An orphan became a real world while a grant lock was awaited.
					// One explicit retry uses the same lease and re-reads its actual root.
					complete, e = service.Complete(work, claim.Lease)
				}
				if complete.Knowledge == core.Reconciling {
					_, inspectError := service.Inspect(work, id)
					observeFailure("completion_inspection", core.Reconciling, inspectError)
				}
				observeFailure("completion", complete.Knowledge, e)
				if e == nil && complete.Knowledge == core.Committed && complete.Receipt != nil {
					fmt.Printf("DreamEcho private cleanup completed: %d sources.\n", complete.Receipt.SourceCount)
				}
				stopWork()
			}
		}
	}()
	return func() { cancel(); <-done }
}
