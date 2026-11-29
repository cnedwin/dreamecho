package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	"regexp"
	"sync/atomic"
)

var cleanupIDPattern = regexp.MustCompile(`^de_cleanupjob_[0-9a-hjkmnp-tv-z]{26}$`)

func cleanupTypedID(v, k string) bool { return k == "cleanupjob" && cleanupIDPattern.MatchString(v) }

type CleanupReceipt = domain.CleanupReceipt
type CleanupStatus = domain.CleanupStatus

var ErrCleanupLease = domain.ErrCleanupLease
var ErrCleanupNotEligible = domain.ErrCleanupNotEligible
var ErrCleanupScopeChanged = domain.ErrCleanupScopeChanged

type PlaytestCleanupService struct {
	store ports.CleanupStore
	uow   ports.CleanupUnitOfWork
}
type PlaytestCleanupLease struct{ proof *cleanupLeaseProof }
type cleanupLeaseProof struct {
	owner    *PlaytestCleanupService
	work     domain.CleanupWork
	consumed atomic.Bool
}
type CleanupClaimResult struct {
	Knowledge Knowledge
	JobID     string
	Lease     *PlaytestCleanupLease
}
type CleanupCompleteResult struct {
	Knowledge Knowledge
	JobID     string
	Receipt   *CleanupReceipt
}

func NewPlaytestCleanupService(s ports.CleanupStore, u ports.CleanupUnitOfWork) *PlaytestCleanupService {
	return &PlaytestCleanupService{s, u}
}
func (s *PlaytestCleanupService) Discover(ctx context.Context, limit int) ([]string, error) {
	if s == nil || s.store == nil || limit < 1 || limit > 32 {
		return nil, ErrInvalid
	}
	return s.store.DiscoverCleanup(ctx, limit)
}
func (s *PlaytestCleanupService) Claim(ctx context.Context, id string) (CleanupClaimResult, error) {
	if s == nil || s.store == nil || !cleanupTypedID(id, "cleanupjob") {
		return CleanupClaimResult{}, ErrCleanupLease
	}
	lease, e := newPublicID("cleanuplease")
	if e != nil {
		return CleanupClaimResult{}, e
	}
	w, k, e := s.store.ClaimCleanup(ctx, id, lease)
	r := CleanupClaimResult{Knowledge: k, JobID: id}
	if e != nil || k != Committed {
		return r, e
	}
	r.Lease = &PlaytestCleanupLease{proof: &cleanupLeaseProof{owner: s, work: w}}
	return r, nil
}
func (s *PlaytestCleanupService) Inspect(ctx context.Context, id string) (CleanupStatus, error) {
	if s == nil || s.store == nil || !cleanupTypedID(id, "cleanupjob") {
		return CleanupStatus{}, ErrCleanupLease
	}
	return s.store.InspectCleanup(ctx, id)
}
func (s *PlaytestCleanupService) Complete(ctx context.Context, l *PlaytestCleanupLease) (CleanupCompleteResult, error) {
	if s == nil || s.uow == nil || s.store == nil || l == nil || l.proof == nil || l.proof.owner != s || !l.proof.consumed.CompareAndSwap(false, true) {
		return CleanupCompleteResult{}, ErrCleanupLease
	}
	p := l.proof
	r := CleanupCompleteResult{JobID: p.work.JobID}
	var receipt CleanupReceipt
	k, e := s.uow.WithinCleanup(ctx, p.work, func(tx context.Context) error {
		var e error
		receipt, e = s.store.CompleteCleanup(tx, p.work)
		return e
	})
	r.Knowledge = k
	if k == KnownNotCommitted {
		p.consumed.Store(false)
	}
	if e != nil || k != Committed {
		return r, e
	}
	r.Receipt = &receipt
	return r, nil
}
