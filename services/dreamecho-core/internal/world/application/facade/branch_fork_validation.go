package facade

import (
	"context"

	"dreamecho.local/core/internal/world/domain"
	"dreamecho.local/core/internal/world/ports"
)

// StageBranchForkValidation must follow complete Memory mounting and the
// original parent authorization tail. Read-only replay never calls this method.
func (s *Service) StageBranchForkValidation(ctx context.Context, parent Scope, receipt BranchForkReceipt) error {
	if !parent.valid() || receipt.Replayed || receipt.InstanceID != parent.InstanceID || receipt.ParentBranchID != parent.BranchID || !typedID(receipt.BranchID, "branch") || receipt.BranchID == parent.BranchID || !creationKey.MatchString(receipt.IdempotencyKey) || !contentHash.MatchString(receipt.RequestFingerprint) || receipt.ForkEventSequence > domain.MaxSafeCounter || receipt.WorldRevision != receipt.ForkEventSequence || receipt.CreatedAt.IsZero() {
		return ErrInvalid
	}
	if s == nil {
		return ErrUnavailable
	}
	r, ok := s.repository.(ports.ForkValidationRepository)
	if !ok {
		return ErrUnavailable
	}
	return r.StageBranchForkValidation(ctx, parent.port(), receipt)
}
