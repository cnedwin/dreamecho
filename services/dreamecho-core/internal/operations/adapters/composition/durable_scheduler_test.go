package composition

import (
	"context"
	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// This port fixture tests scheduling only. Real PostgreSQL WorkerService tests
// independently establish capability issuance, lease fences and financial proof.
type scheduledWorker struct {
	lock        sync.Mutex
	jobs        []core.WorkerLocator
	claims      map[string]core.WorkerClaimResult
	execute     atomic.Int32
	closeCalls  atomic.Int32
	inspections atomic.Int32
	entered     chan struct{}
	release     chan struct{}
}

func (w *scheduledWorker) DiscoverPendingJobs(context.Context, uint32) ([]core.WorkerLocator, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	return append([]core.WorkerLocator(nil), w.jobs...), nil
}
func (w *scheduledWorker) ClaimUndispatchedJob(_ context.Context, l core.WorkerLocator) (core.WorkerClaimResult, error) {
	w.lock.Lock()
	defer w.lock.Unlock()
	v := w.claims[l.JobID]
	for n, j := range w.jobs {
		if j.JobID == l.JobID {
			w.jobs = append(w.jobs[:n], w.jobs[n+1:]...)
			break
		}
	}
	return v, nil
}
func (w *scheduledWorker) ExecuteClaim(ctx context.Context, _ *core.WorkerCapability) (core.PhaseResult, error) {
	w.execute.Add(1)
	if w.entered != nil {
		w.entered <- struct{}{}
	}
	if w.release != nil {
		select {
		case <-w.release:
		case <-ctx.Done():
		}
	}
	return core.PhaseResult{Knowledge: core.Committed}, nil
}
func (w *scheduledWorker) CloseUndispatchedDeadLetter(context.Context, core.WorkerLocator) (core.PhaseResult, error) {
	w.closeCalls.Add(1)
	return core.PhaseResult{Knowledge: core.Committed}, nil
}
func (w *scheduledWorker) InspectJobClaim(context.Context, core.WorkerLocator, string) (core.WorkerJob, error) {
	w.inspections.Add(1)
	return core.WorkerJob{}, nil
}
func (w *scheduledWorker) RenewJobLease(context.Context, *core.WorkerCapability) (core.WorkerJob, error) {
	return core.WorkerJob{}, errors.New("renewal unavailable")
}
func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("scheduler observation timed out")
}
func TestDurableSchedulerNeverExecutesUnknownOrReconcilingClaims(t *testing.T) {
	w := &scheduledWorker{claims: map[string]core.WorkerClaimResult{}}
	for _, id := range []string{"unknown", "sent", "prepared", "exhausted", "ack-without-cap"} {
		w.jobs = append(w.jobs, core.WorkerLocator{JobID: id})
	}
	w.claims["unknown"] = core.WorkerClaimResult{Knowledge: core.Reconciling, Disposition: "claimed", Job: core.WorkerJob{ClaimID: "original-claim"}}
	w.claims["sent"] = core.WorkerClaimResult{Knowledge: core.Committed, Disposition: "reconciling"}
	w.claims["prepared"] = w.claims["sent"]
	w.claims["exhausted"] = core.WorkerClaimResult{Knowledge: core.Committed, Disposition: "exhausted"}
	w.claims["ack-without-cap"] = core.WorkerClaimResult{Knowledge: core.Committed, Disposition: "claimed"}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: w, Workers: 1, QueueSize: 8, PollInterval: 10 * time.Millisecond, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	waitUntil(t, func() bool { return w.closeCalls.Load() == 1 && w.inspections.Load() == 1 })
	if w.execute.Load() != 0 {
		t.Fatal("claim uncertainty minted an execution")
	}
}
func TestDurableSchedulerClaimsOnlyAtBoundedExecutionCapacity(t *testing.T) {
	w := &scheduledWorker{claims: map[string]core.WorkerClaimResult{}, entered: make(chan struct{}, 4), release: make(chan struct{})}
	for _, id := range []string{"one", "two", "three", "four"} {
		w.jobs = append(w.jobs, core.WorkerLocator{JobID: id})
		w.claims[id] = core.WorkerClaimResult{Knowledge: core.Committed, Disposition: "claimed", Capability: &core.WorkerCapability{}}
	}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: w, Workers: 2, QueueSize: 4, PollInterval: 10 * time.Millisecond, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	waitUntil(t, func() bool { return w.execute.Load() == 2 })
	time.Sleep(15 * time.Millisecond)
	if w.execute.Load() != 2 {
		t.Fatal("execution concurrency exceeded")
	}
	close(w.release)
	waitUntil(t, func() bool { return w.execute.Load() == 4 })
}

type discoveryCall struct {
	At    time.Time
	Limit uint32
}
type discoveryProbe struct {
	scheduledWorker
	probeLock sync.Mutex
	source    []core.WorkerLocator
	cursor    int
	mode      string
	calls     []discoveryCall
	count     int
	blocked   chan struct{}
}

func (p *discoveryProbe) DiscoverPendingJobs(ctx context.Context, limit uint32) ([]core.WorkerLocator, error) {
	p.probeLock.Lock()
	p.count++
	if len(p.calls) < 32 {
		p.calls = append(p.calls, discoveryCall{time.Now(), limit})
	}
	mode := p.mode
	if mode == "error" {
		p.probeLock.Unlock()
		return nil, errors.New("synthetic discovery outage")
	}
	if mode == "blocked" {
		p.probeLock.Unlock()
		select {
		case p.blocked <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if mode == "repeat" {
		out := append([]core.WorkerLocator(nil), p.source...)
		if len(out) > int(limit) {
			out = out[:limit]
		}
		p.probeLock.Unlock()
		return out, nil
	}
	end := p.cursor + int(limit)
	if end > len(p.source) {
		end = len(p.source)
	}
	out := append([]core.WorkerLocator(nil), p.source[p.cursor:end]...)
	p.cursor = end
	p.probeLock.Unlock()
	return out, nil
}
func (p *discoveryProbe) observations() ([]discoveryCall, int) {
	p.probeLock.Lock()
	defer p.probeLock.Unlock()
	return append([]discoveryCall(nil), p.calls...), p.count
}
func spamWake(s *DurableScheduler) context.CancelFunc {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.Wake()
			}
		}
	}()
	return cancel
}

func TestDurableDiscoveryRespectsFreeQueueCapacityAndKeepsEntirePage(t *testing.T) {
	p := &discoveryProbe{scheduledWorker: scheduledWorker{claims: map[string]core.WorkerClaimResult{}, release: make(chan struct{})}}
	for _, id := range []string{"one", "two", "three", "four"} {
		p.source = append(p.source, core.WorkerLocator{JobID: id})
		p.claims[id] = core.WorkerClaimResult{Knowledge: core.Committed, Disposition: "claimed", Capability: &core.WorkerCapability{}}
	}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: p, Workers: 1, QueueSize: 1, PollInterval: 10 * time.Millisecond, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	waitUntil(t, func() bool { return p.execute.Load() == 1 })
	calls, _ := p.observations()
	if calls[0].Limit != 1 {
		t.Fatalf("discovery advanced a page beyond free capacity: %d", calls[0].Limit)
	}
	waitUntil(t, func() bool { return len(s.queue) == 1 })
	_, before := p.observations()
	stop := spamWake(s)
	time.Sleep(120 * time.Millisecond)
	stop()
	_, after := p.observations()
	if after != before {
		t.Fatal("full queue still fetched and advanced discovery")
	}
	close(p.release)
	waitUntil(t, func() bool { return p.execute.Load() == 4 })
	calls, _ = p.observations()
	for _, call := range calls {
		if call.Limit != 1 {
			t.Fatal("returned page exceeded admitted queue capacity")
		}
	}
}
func TestDurableDiscoveryHotWakeAndInvalidClaimsHaveHardMinimumInterval(t *testing.T) {
	p := &discoveryProbe{mode: "repeat", source: []core.WorkerLocator{{JobID: "invalid"}}, scheduledWorker: scheduledWorker{claims: map[string]core.WorkerClaimResult{"invalid": {Knowledge: core.KnownNotCommitted}}}}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: p, Workers: 1, QueueSize: 2, PollInterval: 10 * time.Millisecond, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	stop := spamWake(s)
	defer stop()
	waitUntil(t, func() bool { _, n := p.observations(); return n >= 2 })
	time.Sleep(120 * time.Millisecond)
	calls, count := p.observations()
	if count > 6 {
		t.Fatalf("wake/invalid-claim feedback became a hot loop: %d discoveries", count)
	}
	for n := 1; n < len(calls); n++ {
		if calls[n].At.Sub(calls[n-1].At) < 45*time.Millisecond {
			t.Fatal("wake bypassed the hard discovery interval")
		}
	}
}
func TestDurableDiscoveryFailureBackoffCannotBeBypassedByWake(t *testing.T) {
	p := &discoveryProbe{mode: "error"}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: p, Workers: 1, QueueSize: 1, PollInterval: 50 * time.Millisecond, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	stop := spamWake(s)
	defer stop()
	waitUntil(t, func() bool { _, n := p.observations(); return n >= 3 })
	calls, _ := p.observations()
	if calls[1].At.Sub(calls[0].At) < 90*time.Millisecond || calls[2].At.Sub(calls[1].At) < 190*time.Millisecond {
		t.Fatal("wake reset or skipped failure backoff")
	}
}
func TestDurableCloseCancelsDiscoveryWithoutWaitingForQueryDeadline(t *testing.T) {
	p := &discoveryProbe{mode: "blocked", blocked: make(chan struct{}, 1)}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: p, Workers: 1, QueueSize: 1, PollInterval: 10 * time.Second, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-p.blocked:
	case <-time.After(time.Second):
		s.Close()
		t.Fatal("discovery did not start")
	}
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Close waited for a query deadline instead of canceling")
	}
	s.Wake()
	time.Sleep(20 * time.Millisecond)
	_, count := p.observations()
	if count != 1 {
		t.Fatal("discovery restarted after Close")
	}
}

func TestDurableCloseInterruptsLongFailureBackoff(t *testing.T) {
	p := &discoveryProbe{mode: "error"}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: p, Workers: 1, QueueSize: 1, PollInterval: 5 * time.Second, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	waitUntil(t, func() bool { _, count := p.observations(); return count == 1 })
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("Close waited for the ten-second failure backoff")
	}
	_, count := p.observations()
	if count != 1 {
		t.Fatal("shutdown restarted failed discovery")
	}
}

type repeatedJobIDWorker struct {
	discoveryProbe
	claimLock sync.Mutex
	claimed   []core.WorkerLocator
	entered   chan struct{}
	release   chan struct{}
}

func (p *repeatedJobIDWorker) ClaimUndispatchedJob(ctx context.Context, job core.WorkerLocator) (core.WorkerClaimResult, error) {
	p.claimLock.Lock()
	p.claimed = append(p.claimed, job)
	p.claimLock.Unlock()
	select {
	case p.entered <- struct{}{}:
	default:
	}
	select {
	case <-p.release:
	case <-ctx.Done():
	}
	return core.WorkerClaimResult{Knowledge: core.KnownNotCommitted}, nil
}
func TestDurableSchedulerDistinguishesSameJobIDAcrossOriginalBranches(t *testing.T) {
	first := core.WorkerLocator{JobID: "same-job", Scope: core.Scope{TenantID: "tenant", PrincipalID: "principal", Region: "region", InstanceID: "instance", BranchID: "branch-one"}, Identity: domain.Identity{TurnID: "turn-one", RunID: "run-one", CommitKey: "commit-one", InputFingerprint: "hash-one"}}
	second := first
	second.Scope.BranchID = "branch-two"
	second.Identity = domain.Identity{TurnID: "turn-two", RunID: "run-two", CommitKey: "commit-two", InputFingerprint: "hash-two"}
	third := first
	third.Identity = domain.Identity{TurnID: "turn-three", RunID: "run-three", CommitKey: "commit-three", InputFingerprint: "hash-three"}
	p := &repeatedJobIDWorker{discoveryProbe: discoveryProbe{source: []core.WorkerLocator{first, second, third}}, entered: make(chan struct{}, 3), release: make(chan struct{})}
	s, e := NewDurableScheduler(DurableSchedulerConfig{Worker: p, Workers: 1, QueueSize: 3, PollInterval: 10 * time.Millisecond, RenewInterval: time.Second})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	select {
	case <-p.entered:
	case <-time.After(time.Second):
		t.Fatal("first original was not claimed")
	}
	waitUntil(t, func() bool { return len(s.queue) == 2 })
	close(p.release)
	waitUntil(t, func() bool { p.claimLock.Lock(); defer p.claimLock.Unlock(); return len(p.claimed) == 3 })
	p.claimLock.Lock()
	defer p.claimLock.Unlock()
	if p.claimed[0] != first || p.claimed[1] != second || p.claimed[2] != third {
		t.Fatal("different original identities were merged")
	}
}
