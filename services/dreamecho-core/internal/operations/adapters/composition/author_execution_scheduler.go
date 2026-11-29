package composition

import (
	"context"
	"errors"
	"sync"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

// AuthorExecutionWorker owns actual service transactions and capabilities.
// This scheduler carries only owner locators and process lifetime, never an
// HTTP subject, raw input/result, or a fabricated world/PLAYER identity.
type AuthorExecutionWorker interface {
	DiscoverPending(context.Context, uint32) ([]domain.AuthorExecutionLocator, error)
	Claim(context.Context, domain.AuthorExecutionLocator) (core.AuthorExecutionClaimResult, error)
	InspectClaim(context.Context, domain.AuthorExecutionLocator, string) (domain.AuthorExecutionInspection, error)
	ExecuteLocal(context.Context, *core.AuthorExecutionCapability) (core.AuthorExecutionPhaseResult, error)
}
type AuthorExecutionSchedulerEvent struct {
	Phase       string
	Locator     domain.AuthorExecutionLocator
	Knowledge   domain.Knowledge
	Disposition string
	Err         error
}
type AuthorExecutionSchedulerConfig struct {
	Context            context.Context
	Worker             AuthorExecutionWorker
	Workers, QueueSize int
	PollInterval       time.Duration
	Observe            func(AuthorExecutionSchedulerEvent)
}
type AuthorExecutionScheduler struct {
	config  AuthorExecutionSchedulerConfig
	ctx     context.Context
	cancel  context.CancelFunc
	wake    chan struct{}
	queue   chan domain.AuthorExecutionLocator
	mu      sync.Mutex
	pending map[domain.AuthorExecutionLocator]struct{}
	closed  bool
	group   sync.WaitGroup
}

func NewAuthorExecutionScheduler(c AuthorExecutionSchedulerConfig) (*AuthorExecutionScheduler, error) {
	if c.PollInterval == 0 {
		c.PollInterval = 500 * time.Millisecond
	}
	if c.Context == nil || c.Worker == nil || c.Workers < 1 || c.Workers > 4 || c.QueueSize < 1 || c.QueueSize > 64 || c.PollInterval < 50*time.Millisecond || c.PollInterval > 10*time.Second {
		return nil, errors.New("bounded process-owned AUTHOR scheduler required")
	}
	ctx, cancel := context.WithCancel(c.Context)
	s := &AuthorExecutionScheduler{config: c, ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), queue: make(chan domain.AuthorExecutionLocator, c.QueueSize), pending: map[domain.AuthorExecutionLocator]struct{}{}}
	s.group.Add(1)
	go s.poll()
	for n := 0; n < c.Workers; n++ {
		s.group.Add(1)
		go s.work()
	}
	return s, nil
}

// Wake is only a coalesced hint. Dropping it cannot lose a durable task, and a
// notification flood cannot advance the next permitted discovery query.
func (s *AuthorExecutionScheduler) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *AuthorExecutionScheduler) emit(e AuthorExecutionSchedulerEvent) {
	if s.config.Observe != nil {
		s.config.Observe(e)
	}
}
func (s *AuthorExecutionScheduler) wait(notBefore time.Time) bool {
	if s.ctx.Err() != nil {
		return false
	}
	delay := time.Until(notBefore)
	if delay <= 0 {
		select {
		case <-s.wake:
		default:
		}
		return s.ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-s.ctx.Done():
		return false
	case <-timer.C:
		return s.ctx.Err() == nil
	case <-s.wake:
		select {
		case <-s.ctx.Done():
			return false
		case <-timer.C:
			return s.ctx.Err() == nil
		}
	}
}
func (s *AuthorExecutionScheduler) poll() {
	defer s.group.Done()
	delay := s.config.PollInterval
	var next time.Time
	for s.wait(next) {
		free := cap(s.queue) - len(s.queue)
		if free == 0 {
			next = time.Now().Add(50 * time.Millisecond)
			continue
		}
		limit := min(free, 32)
		query, done := context.WithTimeout(s.ctx, 5*time.Second)
		locators, e := s.config.Worker.DiscoverPending(query, uint32(limit))
		done()
		if s.ctx.Err() != nil {
			return
		}
		if e != nil {
			s.emit(AuthorExecutionSchedulerEvent{Phase: "discovery", Err: e})
			delay = min(delay*2, 10*time.Second)
			next = time.Now().Add(delay)
			continue
		}
		delay = s.config.PollInterval
		valid := len(locators) <= limit
		for _, locator := range locators {
			if domain.ValidateAuthorExecutionLocator(locator) != nil {
				valid = false
				break
			}
		}
		if !valid {
			s.emit(AuthorExecutionSchedulerEvent{Phase: "discovery_invalid", Err: domain.ErrAuthorExecutionInvalid})
			next = time.Now().Add(delay)
			continue
		}
		page := map[domain.AuthorExecutionLocator]bool{}
		for _, locator := range locators {
			if page[locator] {
				continue
			}
			page[locator] = true
			if !s.enqueue(locator) {
				return
			}
		}
		next = time.Now().Add(delay)
	}
}
func (s *AuthorExecutionScheduler) enqueue(locator domain.AuthorExecutionLocator) bool {
	s.mu.Lock()
	if s.closed || s.ctx.Err() != nil {
		s.mu.Unlock()
		return false
	}
	if _, exists := s.pending[locator]; exists {
		s.mu.Unlock()
		return true
	}
	s.pending[locator] = struct{}{}
	s.mu.Unlock()
	select {
	case s.queue <- locator:
		return true
	case <-s.ctx.Done():
		s.mu.Lock()
		delete(s.pending, locator)
		s.mu.Unlock()
		return false
	}
}
func (s *AuthorExecutionScheduler) work() {
	defer s.group.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case locator := <-s.queue:
			if s.ctx.Err() != nil {
				return
			}
			s.process(locator)
			s.mu.Lock()
			delete(s.pending, locator)
			s.mu.Unlock()
			s.Wake()
		}
	}
}
func (s *AuthorExecutionScheduler) process(locator domain.AuthorExecutionLocator) {
	claimContext, done := context.WithTimeout(s.ctx, 5*time.Second)
	claim, e := s.config.Worker.Claim(claimContext, locator)
	done()
	s.emit(AuthorExecutionSchedulerEvent{Phase: "claim", Locator: locator, Knowledge: claim.Knowledge, Disposition: claim.Disposition, Err: e})
	if claim.Knowledge == domain.Reconciling {
		if claim.Task.ClaimID != "" {
			inspection, stop := context.WithTimeout(s.ctx, 5*time.Second)
			_, e = s.config.Worker.InspectClaim(inspection, locator, claim.Task.ClaimID)
			stop()
			s.emit(AuthorExecutionSchedulerEvent{Phase: "inspect_original_claim", Locator: locator, Knowledge: domain.Reconciling, Err: e})
		}
		return
	}
	if e != nil || claim.Knowledge != domain.Committed || claim.Disposition != "claimed" || claim.Capability == nil || claim.Task.AuthorExecutionLocator != locator || claim.Task.State != "LEASED" || claim.Task.HasConsumedDispatch || claim.Task.HasUnknownDispatch || claim.Task.HasPrepared {
		return
	}
	// Local execution is one short atomic UOW. A concurrent renewal would alter
	// its exact lease/task version; there is no external send to keep alive.
	execution, stop := context.WithTimeout(s.ctx, 10*time.Second)
	result, e := s.config.Worker.ExecuteLocal(execution, claim.Capability)
	stop()
	s.emit(AuthorExecutionSchedulerEvent{Phase: "execute_local", Locator: locator, Knowledge: result.Knowledge, Err: e})
	// Failure/timeout/UNKNOWN is not a refund, noncommit proof or a fresh lease.
}
func (s *AuthorExecutionScheduler) Close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
	}
	s.mu.Unlock()
	s.group.Wait()
}
