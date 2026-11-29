package composition

import (
	"context"
	"sync"
	"testing"
	"time"

	core "dreamecho.local/core/internal/operations/application/facade"
	"dreamecho.local/core/internal/operations/domain"
)

type authorSchedulerWorker struct {
	mu                                        sync.Mutex
	claim                                     core.AuthorExecutionClaimResult
	claims, inspects, executions, discoveries int
	locator                                   domain.AuthorExecutionLocator
	executed                                  chan struct{}
}

func (w *authorSchedulerWorker) DiscoverPending(ctx context.Context, limit uint32) ([]domain.AuthorExecutionLocator, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.discoveries++
	if w.discoveries == 1 {
		return []domain.AuthorExecutionLocator{w.locator, w.locator}, nil
	}
	return nil, nil
}
func (w *authorSchedulerWorker) Claim(context.Context, domain.AuthorExecutionLocator) (core.AuthorExecutionClaimResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.claims++
	return w.claim, nil
}
func (w *authorSchedulerWorker) InspectClaim(context.Context, domain.AuthorExecutionLocator, string) (domain.AuthorExecutionInspection, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.inspects++
	return domain.AuthorExecutionInspection{}, nil
}
func (w *authorSchedulerWorker) ExecuteLocal(ctx context.Context, capability *core.AuthorExecutionCapability) (core.AuthorExecutionPhaseResult, error) {
	w.mu.Lock()
	w.executions++
	w.mu.Unlock()
	if ctx.Err() != nil {
		return core.AuthorExecutionPhaseResult{}, ctx.Err()
	}
	if w.executed != nil {
		select {
		case w.executed <- struct{}{}:
		default:
		}
	}
	return core.AuthorExecutionPhaseResult{Knowledge: domain.Committed}, nil
}
func authorSchedulerLocator() domain.AuthorExecutionLocator {
	return domain.AuthorExecutionLocator{Scope: domain.Scope{TenantID: "de_tenant_00000000000000000000000000", PrincipalID: "de_principal_00000000000000000000000000", Region: "local"}, TaskID: "de_job_00000000000000000000000000", OperationID: "de_perfop_00000000000000000000000000"}
}

func TestAuthorSchedulerUnknownClaimNeverExecutesEvenWithReturnedCapability(t *testing.T) {
	w := &authorSchedulerWorker{claim: core.AuthorExecutionClaimResult{Knowledge: domain.Reconciling, Disposition: "claimed", Capability: &core.AuthorExecutionCapability{}, Task: domain.AuthorExecutionTask{ClaimID: "de_claim_00000000000000000000000000"}}}
	s := &AuthorExecutionScheduler{config: AuthorExecutionSchedulerConfig{Worker: w}, ctx: context.Background()}
	s.process(authorSchedulerLocator())
	if w.claims != 1 || w.inspects != 1 || w.executions != 0 {
		t.Fatal("unknown claim created execution or retry", w.claims, w.inspects, w.executions)
	}
}

func TestAuthorSchedulerProcessContextAndPendingDedupOutliveRequest(t *testing.T) {
	root, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &authorSchedulerWorker{locator: authorSchedulerLocator(), executed: make(chan struct{}, 1), claim: core.AuthorExecutionClaimResult{Knowledge: domain.Committed, Disposition: "claimed", Capability: &core.AuthorExecutionCapability{}, Task: domain.AuthorExecutionTask{AuthorExecutionLocator: authorSchedulerLocator(), State: "LEASED"}}}
	s, e := NewAuthorExecutionScheduler(AuthorExecutionSchedulerConfig{Context: root, Worker: w, Workers: 1, QueueSize: 4, PollInterval: 50 * time.Millisecond})
	if e != nil {
		t.Fatal(e)
	}
	request, closeBrowser := context.WithCancel(context.Background())
	closeBrowser()
	if request.Err() == nil {
		t.Fatal("request not closed")
	}
	s.Wake()
	select {
	case <-w.executed:
	case <-time.After(time.Second):
		t.Fatal("durable task followed request cancellation")
	}
	s.Close()
	s.Close()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.executions != 1 || w.claims != 1 {
		t.Fatal("duplicate locator executed more than once", w.executions, w.claims)
	}
}

func TestAuthorSchedulerRejectsWorldScopedDiscoveryAndUnsafeClaim(t *testing.T) {
	for _, state := range []domain.AuthorExecutionTask{{State: "LEASED", HasConsumedDispatch: true}, {State: "LEASED", HasUnknownDispatch: true}, {State: "LEASED", HasPrepared: true}, {State: "DONE"}} {
		w := &authorSchedulerWorker{claim: core.AuthorExecutionClaimResult{Knowledge: domain.Committed, Disposition: "claimed", Capability: &core.AuthorExecutionCapability{}, Task: state}}
		s := &AuthorExecutionScheduler{config: AuthorExecutionSchedulerConfig{Worker: w}, ctx: context.Background()}
		s.process(authorSchedulerLocator())
		if w.executions != 0 {
			t.Fatal("unsafe state re-executed")
		}
	}
	for _, c := range []AuthorExecutionSchedulerConfig{{}, {Context: context.Background(), Worker: &authorSchedulerWorker{}, Workers: 5, QueueSize: 4}, {Context: context.Background(), Worker: &authorSchedulerWorker{}, Workers: 1, QueueSize: 65}, {Context: context.Background(), Worker: &authorSchedulerWorker{}, Workers: 1, QueueSize: 4, PollInterval: time.Millisecond}} {
		if s, e := NewAuthorExecutionScheduler(c); e == nil {
			s.Close()
			t.Fatal("unbounded or ownerless scheduler enabled")
		}
	}
	invalid := authorSchedulerLocator()
	invalid.Scope.InstanceID = "de_instance_00000000000000000000000000"
	invalid.Scope.BranchID = "de_branch_00000000000000000000000000"
	w := &authorSchedulerWorker{locator: invalid}
	observed := make(chan struct{}, 1)
	s, e := NewAuthorExecutionScheduler(AuthorExecutionSchedulerConfig{Context: context.Background(), Worker: w, Workers: 1, QueueSize: 4, Observe: func(event AuthorExecutionSchedulerEvent) {
		if event.Phase == "discovery_invalid" {
			select {
			case observed <- struct{}{}:
			default:
			}
		}
	}})
	if e != nil {
		t.Fatal(e)
	}
	select {
	case <-observed:
	case <-time.After(time.Second):
		t.Fatal("invalid discovery was not rejected")
	}
	s.Close()
	if w.claims != 0 || w.executions != 0 {
		t.Fatal("world locator reached owner worker")
	}
}

func TestAuthorSchedulerRejectsClaimForDifferentOwnerLocator(t *testing.T) {
	wrong := authorSchedulerLocator()
	wrong.Scope.Region = "other"
	w := &authorSchedulerWorker{claim: core.AuthorExecutionClaimResult{Knowledge: domain.Committed, Disposition: "claimed", Capability: &core.AuthorExecutionCapability{}, Task: domain.AuthorExecutionTask{AuthorExecutionLocator: wrong, State: "LEASED"}}}
	s := &AuthorExecutionScheduler{config: AuthorExecutionSchedulerConfig{Worker: w}, ctx: context.Background()}
	s.process(authorSchedulerLocator())
	if w.executions != 0 {
		t.Fatal("different owner claim dispatched")
	}
}
