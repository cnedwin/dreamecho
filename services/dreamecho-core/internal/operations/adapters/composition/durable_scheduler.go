package composition

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"sync"
	"time"
)

// DurableWorker contains no player token. Capabilities can only come from an
// acknowledged database claim; this scheduler never manufactures or stores one.
type DurableWorker interface {
	DiscoverPendingJobs(context.Context, uint32) ([]core.WorkerLocator, error)
	ClaimUndispatchedJob(context.Context, core.WorkerLocator) (core.WorkerClaimResult, error)
	ExecuteClaim(context.Context, *core.WorkerCapability) (core.PhaseResult, error)
	CloseUndispatchedDeadLetter(context.Context, core.WorkerLocator) (core.PhaseResult, error)
	InspectJobClaim(context.Context, core.WorkerLocator, string) (core.WorkerJob, error)
	RenewJobLease(context.Context, *core.WorkerCapability) (core.WorkerJob, error)
}
type DurableSchedulerEvent struct {
	Phase, Disposition string
	Job                core.WorkerLocator
	Knowledge          core.Knowledge
	Err                error
}
type DurableSchedulerConfig struct {
	Context                     context.Context
	Worker                      DurableWorker
	Workers, QueueSize          int
	PollInterval, RenewInterval time.Duration
	BeforeExecute               func(context.Context, core.WorkerJob) error
	Observe                     func(DurableSchedulerEvent)
}
type DurableScheduler struct {
	config  DurableSchedulerConfig
	ctx     context.Context
	cancel  context.CancelFunc
	wake    chan struct{}
	queue   chan core.WorkerLocator
	lock    sync.Mutex
	pending map[core.WorkerLocator]struct{}
	closed  bool
	group   sync.WaitGroup
}

const minimumDiscoveryInterval = 50 * time.Millisecond
const maximumDiscoveryBackoff = 10 * time.Second

func NewDurableScheduler(c DurableSchedulerConfig) (*DurableScheduler, error) {
	if c.Context == nil {
		c.Context = context.Background()
	}
	if c.Workers < 1 || c.Workers > 4 || c.QueueSize < 1 || c.QueueSize > 64 || c.Worker == nil {
		return nil, core.ErrInvalid
	}
	if c.PollInterval == 0 {
		c.PollInterval = 500 * time.Millisecond
	}
	if c.RenewInterval == 0 {
		c.RenewInterval = 20 * time.Second
	}
	if c.PollInterval < 10*time.Millisecond || c.PollInterval > 10*time.Second || c.RenewInterval < 100*time.Millisecond || c.RenewInterval > 30*time.Second {
		return nil, core.ErrInvalid
	}
	if c.PollInterval < minimumDiscoveryInterval {
		c.PollInterval = minimumDiscoveryInterval
	}
	ctx, cancel := context.WithCancel(c.Context)
	s := &DurableScheduler{config: c, ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), queue: make(chan core.WorkerLocator, c.QueueSize), pending: map[core.WorkerLocator]struct{}{}}
	s.group.Add(1)
	go s.poll()
	for n := 0; n < c.Workers; n++ {
		s.group.Add(1)
		go s.work()
	}
	s.Wake()
	return s, nil
}

// Wake is a hint only. It retains neither an HTTP context nor an authorization
// subject, and dropping a duplicate hint cannot lose the durable pending job.
func (s *DurableScheduler) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *DurableScheduler) emit(event DurableSchedulerEvent) {
	if s.config.Observe != nil {
		s.config.Observe(event)
	}
}
func (s *DurableScheduler) poll() {
	defer s.group.Done()
	delay := s.config.PollInterval
	var nextDiscovery time.Time
	for {
		if !s.waitForDiscovery(nextDiscovery) {
			return
		}
		// This goroutine is the only queue producer. Workers can only increase
		// capacity while the read-only discovery transaction is in flight, so its
		// acknowledged cursor cannot advance past a page we cannot admit locally.
		freeSlots := cap(s.queue) - len(s.queue)
		if freeSlots == 0 {
			nextDiscovery = time.Now().Add(minimumDiscoveryInterval)
			continue
		}
		limit := freeSlots
		if limit > 16 {
			limit = 16
		}
		query, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		jobs, err := s.config.Worker.DiscoverPendingJobs(query, uint32(limit))
		cancel()
		if s.ctx.Err() != nil {
			return
		}
		if err != nil {
			s.emit(DurableSchedulerEvent{Phase: "discovery", Err: err})
			delay *= 2
			if delay > maximumDiscoveryBackoff {
				delay = maximumDiscoveryBackoff
			}
		} else {
			delay = s.config.PollInterval
			for _, job := range jobs {
				if !s.enqueue(job) {
					return
				}
			}
		}
		nextDiscovery = time.Now().Add(delay)
	}
}

// A hint cannot move the next permitted query earlier. After consuming one
// coalesced hint we wait only on the timer/cancellation, avoiding wake-flood CPU
// churn as well as discovery/claim feedback loops.
func (s *DurableScheduler) waitForDiscovery(notBefore time.Time) bool {
	if s.ctx.Err() != nil {
		return false
	}
	remaining := time.Until(notBefore)
	if remaining <= 0 {
		select {
		case <-s.wake:
		default:
		}
		return s.ctx.Err() == nil
	}
	timer := time.NewTimer(remaining)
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
func (s *DurableScheduler) enqueue(job core.WorkerLocator) bool {
	s.lock.Lock()
	if s.closed || s.ctx.Err() != nil {
		s.lock.Unlock()
		return false
	}
	if _, exists := s.pending[job]; exists {
		s.lock.Unlock()
		return true
	}
	s.pending[job] = struct{}{}
	s.lock.Unlock()
	// Normal pages fit the reserved free-slot budget. Blocking cancellation is
	// still safer than silently dropping a candidate if a port violates its limit.
	select {
	case s.queue <- job:
		return true
	case <-s.ctx.Done():
		s.lock.Lock()
		delete(s.pending, job)
		s.lock.Unlock()
		return false
	}
}
func (s *DurableScheduler) work() {
	defer s.group.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case job := <-s.queue:
			if s.ctx.Err() != nil {
				return
			}
			s.Wake()
			s.process(job)
			s.lock.Lock()
			delete(s.pending, job)
			s.lock.Unlock()
			s.Wake()
		}
	}
}
func (s *DurableScheduler) process(job core.WorkerLocator) {
	claimContext, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	claim, err := s.config.Worker.ClaimUndispatchedJob(claimContext, job)
	cancel()
	s.emit(DurableSchedulerEvent{Phase: "claim", Job: job, Knowledge: claim.Knowledge, Disposition: claim.Disposition, Err: err})
	if claim.Knowledge == core.Reconciling {
		inspection, done := context.WithTimeout(s.ctx, 5*time.Second)
		_, e := s.config.Worker.InspectJobClaim(inspection, job, claim.Job.ClaimID)
		done()
		s.emit(DurableSchedulerEvent{Phase: "inspect_original_claim", Job: job, Knowledge: core.Reconciling, Err: e})
		return
	}
	if err != nil {
		return
	}
	if claim.Knowledge != core.Committed {
		return
	}
	if claim.Disposition == "exhausted" {
		closure, done := context.WithTimeout(s.ctx, 5*time.Second)
		result, e := s.config.Worker.CloseUndispatchedDeadLetter(closure, job)
		done()
		s.emit(DurableSchedulerEvent{Phase: "close_exhausted", Job: job, Knowledge: result.Knowledge, Err: e})
		return
	}
	if claim.Disposition != "claimed" || claim.Capability == nil || claim.Job.HasConsumedDispatch || claim.Job.HasUnknownDispatch || claim.Job.HasPrepared || claim.Job.HasActiveLineage {
		return
	}
	execution, stop := context.WithTimeout(s.ctx, 55*time.Second)
	defer stop()
	if s.config.BeforeExecute != nil {
		if e := s.config.BeforeExecute(execution, claim.Job); e != nil {
			return
		}
	}
	finished := make(chan struct{})
	renewStopped := make(chan struct{})
	go func() {
		defer close(renewStopped)
		ticker := time.NewTicker(s.config.RenewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-finished:
				return
			case <-execution.Done():
				return
			case <-ticker.C:
				renew, done := context.WithTimeout(execution, 5*time.Second)
				_, e := s.config.Worker.RenewJobLease(renew, claim.Capability)
				done()
				if e != nil {
					s.emit(DurableSchedulerEvent{Phase: "renew", Job: job, Err: e})
					stop()
					return
				}
			}
		}
	}()
	result, e := s.config.Worker.ExecuteClaim(execution, claim.Capability)
	close(finished)
	<-renewStopped
	s.emit(DurableSchedulerEvent{Phase: "execute", Job: job, Knowledge: result.Knowledge, Err: e})
	// An execution failure never proves absence of a send or commit. The owning
	// service controls later reconciliation and zero-send exhausted closure.
}
func (s *DurableScheduler) Close() {
	s.lock.Lock()
	if !s.closed {
		s.closed = true
		s.cancel()
	}
	s.lock.Unlock()
	s.group.Wait()
}
