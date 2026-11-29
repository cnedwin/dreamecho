package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"encoding/json"
)

// This excludes a business RESULT under the actual operation fence. It does
// not certify provider no-send, erase supplier debt, free an uncertain physical
// slot, or make an old dispatch replayable.
func (s *ImageVideoExecutionService) AbortKnownUncommitted(ctx context.Context, t domain.ImageVideoTask, reason string) (domain.ImageVideoFinancialTerminal, Knowledge, error) {
	var out domain.ImageVideoFinancialTerminal
	if e := s.ready(); e != nil {
		return out, KnownNotCommitted, e
	}
	k, e := s.transaction(ctx, s.config.WorkerUnitOfWork, t.Scope, func(tx context.Context) error {
		authority, e := s.config.Source.Coordinator.authority(tx, t.Scope, true)
		if e != nil {
			return e
		}
		if authority.Generation != t.AuthorityGeneration || authority.EvidenceHash != t.WriterEvidenceHash {
			return domain.ErrImageVideoConflict
		}
		x, e := s.config.Store.ExcludeBusinessResult(tx, t, reason)
		if e != nil {
			return e
		}
		if x.ControlVersion != t.ControlVersion || x.Fence != t.Fence || x.AuthorityGeneration != t.AuthorityGeneration || x.Reason != reason {
			return domain.ErrImageVideoConflict
		}
		n := commerce.PerformanceNegativeEvidence{PerformanceFundingEvidence: commerce.PerformanceFundingEvidence{OperationID: t.Receipt.OperationID, AdmissionHash: t.Receipt.AdmissionHash, ControlVersion: t.ControlVersion + 1, Fence: t.Fence, AuthorityGeneration: t.AuthorityGeneration}, ClosedFence: t.Fence, NextFence: t.Fence + 1, Reason: reason, ExclusionHash: x.Hash}
		n.EvidenceHash, e = commerce.PerformanceNegativeEvidenceHash(n)
		if e != nil {
			return e
		}
		worker := visualFinancialWorker(t)
		prepared, e := s.config.Funding.Operations.PrepareTerminal(tx, worker, commerce.ApprovedPerformanceTerminal{Kind: "aborted", Negative: &n})
		if e != nil {
			return e
		}
		terminal, e := s.config.Funding.Operations.CommitPrepared(tx, worker, prepared)
		if e != nil {
			return e
		}
		var body struct{ Funding json.RawMessage }
		if json.Unmarshal(terminal.Body, &body) != nil {
			return ErrInconsistent
		}
		out = domain.ImageVideoFinancialTerminal{Hash: terminal.Metadata.ContentHash, Funding: body.Funding, ControlVersion: t.ControlVersion + 1}
		return s.config.Store.CompleteAborted(tx, t, out.Hash)
	})
	if e != nil || k != Committed {
		return domain.ImageVideoFinancialTerminal{}, k, e
	}
	return out, k, nil
}
