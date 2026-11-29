package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/ports"
)

// Only the metadata port under the same job/control lock can certify that no
// permit was consumed. Runtime not_sent/unknown is never a negative authority.
type PlayerMediaNoSendExclusion struct {
	Store  ports.PlayerMediaExecutionStore
	Source PlayerMediaSourceAuthority
}

func (n *PlayerMediaNoSendExclusion) ExcludeUnconsumed(ctx context.Context, t PlayerMediaTask, reason string) (commerce.PerformanceNegativeEvidence, error) {
	var out commerce.PerformanceNegativeEvidence
	if n == nil || n.Store == nil || n.Source == nil {
		return out, ErrPlayerMediaUnavailable
	}
	generation, identity, e := n.Source.CheckWriter(ctx, t.Scope, true)
	if e != nil || generation != t.AuthorityGeneration || identity != t.Registry.AuthorityIdentityHash {
		return out, ErrAuthority
	}
	x, e := n.Store.ExcludeUnconsumed(ctx, t, reason)
	if e != nil {
		return out, e
	}
	if x.ControlVersion != t.ControlVersion || x.Fence != t.Fence || x.AuthorityGeneration != t.AuthorityGeneration || x.Reason != reason || !engineHash(x.Hash) {
		return out, ErrPlayerMediaConflict
	}
	out = commerce.PerformanceNegativeEvidence{PerformanceFundingEvidence: commerce.PerformanceFundingEvidence{OperationID: t.Receipt.OperationID, AdmissionHash: t.Receipt.AdmissionHash, ControlVersion: t.ControlVersion + 1, Fence: t.Fence, AuthorityGeneration: t.AuthorityGeneration}, ClosedFence: t.Fence, NextFence: t.Fence + 1, Reason: reason, ExclusionHash: x.Hash}
	out.EvidenceHash, e = commerce.PerformanceNegativeEvidenceHash(out)
	return out, e
}
func (s *PlayerMediaExecutionService) closeUnconsumed(ctx context.Context, t PlayerMediaTask, reason string) (Knowledge, error) {
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		terminal, e := s.config.Funding.AbortUnconsumed(tx, t, reason)
		if e != nil {
			return e
		}
		return s.config.Store.FinishAborted(tx, t, terminal.Hash)
	})
	if e != nil && k == KnownNotCommitted {
		return s.reconcile(ctx, t)
	}
	return k, e
}
