package facade

import (
	"context"
	"dreamecho.local/core/internal/operations/domain"
	"errors"
	"strings"
	"testing"
	"time"
)

type authorClaimUOW struct {
	knowledge    domain.Knowledge
	calls        int
	skipCallback bool
}

func (u *authorClaimUOW) Within(ctx context.Context, _ domain.Scope, fn func(context.Context) error) (domain.Knowledge, error) {
	u.calls++
	if u.skipCallback {
		return u.knowledge, nil
	}
	e := fn(ctx)
	if e != nil && u.knowledge != domain.Reconciling {
		return domain.KnownNotCommitted, e
	}
	return u.knowledge, e
}

type authorClaimPorts struct {
	*authorAdmissionPorts
	task       domain.AuthorExecutionTask
	claims     int
	exclusions int
}

func (p *authorClaimPorts) ExcludeUndispatched(context.Context, domain.AuthorExecutionExclusionRequest) (domain.AuthorExecutionExclusion, error) {
	p.exclusions++
	return domain.AuthorExecutionExclusion{}, domain.ErrAuthority
}

func (p *authorClaimPorts) ReadTask(context.Context, domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error) {
	return domain.CloneAuthorExecutionTask(p.task), nil
}
func (p *authorClaimPorts) LockTask(context.Context, domain.AuthorExecutionLocator) (domain.AuthorExecutionTask, error) {
	return domain.CloneAuthorExecutionTask(p.task), nil
}
func (p *authorClaimPorts) ClaimTask(_ context.Context, c domain.AuthorExecutionClaim) (domain.AuthorExecutionTask, error) {
	p.claims++
	p.task.TaskVersion++
	p.task.State = "LEASED"
	p.task.RunnerID = c.RunnerID
	p.task.ClaimID = c.ClaimID
	p.task.LeaseEpoch++
	p.task.LeaseServiceAuthorizationVersion = p.service.AuthorizationVersion
	p.task.LeaseUntil = p.now.Add(c.LeaseDuration)
	return domain.CloneAuthorExecutionTask(p.task), nil
}
func authorClaimFixture(t *testing.T, k domain.Knowledge) (*AuthorExecutionService, *authorClaimPorts, *authorClaimUOW) {
	t.Helper()
	s, p, _, _, r := authorAdmissionFixture(t)
	h := "sha256:" + strings.Repeat("a", 64)
	task := domain.AuthorExecutionTask{AuthorExecutionLocator: domain.AuthorExecutionLocator{Scope: r.Scope, TaskID: "de_job_" + strings.Repeat("0", 26), OperationID: "de_perfop_" + strings.Repeat("0", 26)}, AdmissionHash: h, AdmissionRequestFingerprint: h, TaskHash: h, ContextHash: h, ContextCanonicalBytes: 100, ServiceKey: p.service.ServiceKey, ServiceVersion: 1, ServiceActive: true, CurrentServiceAuthorizationVersion: 1, ConfigurationHash: p.service.ConfigurationHash, HandlerVersion: p.service.HandlerVersion, RecipeVersion: p.service.RecipeVersion, CanonicalContextRecipeJSON: []byte(`{}`), CanonicalConfigurationJSON: p.service.CanonicalConfigurationJSON, WorkerID: p.service.WorkerID, WriterID: p.service.WriterID, AssignmentID: "de_assignment_" + strings.Repeat("0", 26), AssignedServiceLogin: p.service.ExecutionLogin, WriterEvidenceHash: p.service.AuthorityIdentityHash, AuthorityGeneration: 1, AuthorityIdentityHash: p.service.AuthorityIdentityHash, State: "PENDING", TaskVersion: 1, AvailableAt: p.now, DeadlineAt: p.now.Add(time.Hour), ClockAt: p.now, ControlVersion: 1, Fence: 1}
	store := &authorClaimPorts{authorAdmissionPorts: p, task: task}
	u := &authorClaimUOW{knowledge: k}
	s.config.Store = store
	s.config.BaseUnitOfWork = u
	s.config.RunnerID = "de_worker_" + strings.Repeat("1", 26)
	s.config.LeaseDuration = 30 * time.Second
	return s, store, u
}
func TestAuthorExecutionClaimUnknownNeverReturnsCapabilityOrAutomaticallyRetries(t *testing.T) {
	s, p, u := authorClaimFixture(t, domain.Reconciling)
	result, e := s.Claim(context.Background(), p.task.AuthorExecutionLocator)
	if e != nil {
		t.Fatal(e)
	}
	if result.Knowledge != domain.Reconciling || result.Capability != nil || u.calls != 1 || p.claims != 1 {
		t.Fatal("unknown claim minted execution or retried")
	}
}
func TestAuthorExecutionKnownClaimHasOneShotUnforgeableCapability(t *testing.T) {
	s, p, u := authorClaimFixture(t, domain.Committed)
	result, e := s.Claim(context.Background(), p.task.AuthorExecutionLocator)
	if e != nil || result.Capability == nil || result.Knowledge != domain.Committed || u.calls != 1 {
		t.Fatal("known actual claim", e)
	}
	if _, e = s.token(&AuthorExecutionCapability{}); e == nil {
		t.Fatal("fabricated capability accepted")
	}
	other := &AuthorExecutionService{}
	if _, e = other.token(result.Capability); e == nil {
		t.Fatal("foreign service stole capability")
	}
}

func TestAuthorExecutionExecuteRejectsForgedCapabilityBeforeAnyTransaction(t *testing.T) {
	s, _, u := authorClaimFixture(t, domain.Committed)
	if _, e := s.ExecuteLocal(context.Background(), &AuthorExecutionCapability{}); e == nil || u.calls != 0 {
		t.Fatal("forged capability reached execution UOW")
	}
}

func TestAuthorExecutionExpiredClaimRequiresActualExclusionAndDoesNotRegrant(t *testing.T) {
	s, p, _ := authorClaimFixture(t, domain.Committed)
	p.task.State = "LEASED"
	p.task.RunnerID = "de_worker_" + strings.Repeat("2", 26)
	p.task.ClaimID = "de_claim_" + strings.Repeat("2", 26)
	p.task.LeaseEpoch = 1
	p.task.LeaseServiceAuthorizationVersion = 1
	p.task.LeaseUntil = p.now
	result, e := s.Claim(context.Background(), p.task.AuthorExecutionLocator)
	if !errors.Is(e, domain.ErrAuthority) || result.Capability != nil || p.exclusions != 1 || p.claims != 0 {
		t.Fatal("expiry substituted for actual writer exclusion", e)
	}
}

// This isolates application knowledge mapping. Actual COMMIT-ack loss is covered
// separately by the PostgreSQL wire-fault suite, not this controlled UOW fixture.
func TestAuthorExecutionUnknownExecutionIsOneShotAndDoesNotProbeOrExposeTerminal(t *testing.T) {
	s, p, _ := authorClaimFixture(t, domain.Committed)
	claimed, e := s.Claim(context.Background(), p.task.AuthorExecutionLocator)
	if e != nil || claimed.Capability == nil {
		t.Fatal(e)
	}
	u := &authorClaimUOW{knowledge: domain.Reconciling, skipCallback: true}
	s.config.BaseUnitOfWork = u
	result, e := s.ExecuteLocal(context.Background(), claimed.Capability)
	if e != nil || result.Knowledge != domain.Reconciling || result.Terminal != nil || result.Task.State != "" || u.calls != 1 {
		t.Fatal("unknown executed new work or exposed an unconfirmed terminal", e)
	}
	if _, e = s.ExecuteLocal(context.Background(), claimed.Capability); e == nil || u.calls != 1 {
		t.Fatal("unknown local execution capability replayed")
	}
}

func TestAuthorExecutionInspectionRejectsForeignRegionBeforeOpeningTransaction(t *testing.T) {
	s, p, u := authorClaimFixture(t, domain.Committed)
	foreign := p.task.AuthorExecutionLocator
	foreign.Scope.Region = "another_region"
	if _, e := s.InspectClaim(context.Background(), foreign, ""); e == nil || u.calls != 0 {
		t.Fatal("foreign region opened an inspection transaction", e, u.calls)
	}
}
