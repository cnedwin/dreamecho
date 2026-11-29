package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/ports"
	"time"
)

// A plan is an ephemeral Core capability. Raw source bytes and inherited
// acquisitions never become a public command or a client-supplied certificate.
type BranchForkPlan struct {
	owner      *Service
	parent     Scope
	cutoff     uint64
	capturedAt time.Time
	raw        []byte
	native     bool
}

func (s *Service) PrepareBranchFork(ctx context.Context, parent Scope, cutoff uint64, capturedAt time.Time) (*BranchForkPlan, error) {
	if !s.ready(parent) || cutoff > 9007199254740991 || capturedAt.IsZero() {
		return nil, ErrInvalid
	}
	r, ok := s.repository.(ports.BranchForkRepository)
	if !ok {
		return nil, ErrBlocked
	}
	if _, e := s.LockGovernance(ctx, parent); e != nil {
		return nil, e
	}
	if _, ok := s.repository.(ports.BranchForkSnapshotMounter); ok {
		return &BranchForkPlan{owner: s, parent: parent, cutoff: cutoff, capturedAt: capturedAt, native: true}, nil
	}
	raw, e := r.ExportBranchFork(ctx, parent, cutoff, capturedAt)
	if e != nil {
		return nil, e
	}
	return &BranchForkPlan{owner: s, parent: parent, cutoff: cutoff, capturedAt: capturedAt, raw: append([]byte(nil), raw...)}, nil
}
func (s *Service) MountBranchFork(ctx context.Context, child Scope, plan *BranchForkPlan) error {
	if !s.ready(child) || plan == nil || plan.owner != s || plan.parent.TenantID != child.TenantID || plan.parent.PrincipalID != child.PrincipalID || plan.parent.Region != child.Region || plan.parent.InstanceID != child.InstanceID || plan.parent.BranchID == child.BranchID || (!plan.native && len(plan.raw) == 0) {
		return ErrInvalid
	}
	if plan.native {
		r, ok := s.repository.(ports.BranchForkSnapshotMounter)
		if !ok {
			return ErrBlocked
		}
		return r.MountBranchForkSnapshot(ctx, child, plan.parent.BranchID, plan.cutoff, plan.capturedAt)
	}
	r, ok := s.repository.(ports.BranchForkRepository)
	if !ok {
		return ErrBlocked
	}
	return r.MountBranchFork(ctx, child, plan.parent.BranchID, plan.cutoff, plan.capturedAt, append([]byte(nil), plan.raw...))
}
