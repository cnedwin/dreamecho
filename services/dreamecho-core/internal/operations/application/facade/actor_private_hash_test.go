package facade

import (
	"context"
	commerce "dreamecho.local/core/internal/commerce/application/facade"
	interaction "dreamecho.local/core/internal/interaction/application/facade"
	memory "dreamecho.local/core/internal/memory/application/facade"
	"dreamecho.local/core/internal/operations/domain"
	"dreamecho.local/core/internal/operations/ports"
	world "dreamecho.local/core/internal/world/application/facade"
	"errors"
	"strings"
	"testing"
	"time"
)

type actorHashBoundary struct{ ports.ActorPrivateBoundary }
type actorHashStore struct{ ports.ActorPrivatePlannerStore }
type actorHashDispatchStore struct {
	ports.ActorPrivateDispatchStore
}
type actorHashUOW struct{ ports.UnitOfWork }
type actorHashCoreStore struct{ ports.Store }
type actorHashAdmissionStore struct {
	ports.Store
	ports.ActorPrivateDispatchStore
}
type actorHashAssembler struct{ DispatchAssembler }
type actorHashCandidates struct{ CandidateBuilder }
type actorHashValidator struct{}

func (actorHashValidator) Validate(string, []byte) error { return nil }

type actorHashNil struct{}

func (*actorHashNil) CanonicalHash([]byte) (string, error) { panic("nil hasher called") }

type actorHashOK struct{}

func (actorHashOK) CanonicalHash([]byte) (string, error) { return "synthetic", nil }

func TestActorPrivateHashAdmissionRejectsBeforeAuthorityOrDispatch(t *testing.T) {
	coordinator := New(Config{UnitOfWork: actorHashUOW{}, Store: actorHashAdmissionStore{}, World: world.NewService(nil), Commerce: &commerce.Service{}, Interaction: interaction.NewService(nil), Memory: memory.NewService(nil), ActorPrivateHasher: actorHashOK{}})
	coordinator.worker = &WorkerService{}
	command := DispatchCommand{PlanRevision: 1, CallAttempt: 1, BudgetKind: "NORMAL"}
	// A configured hasher passes the dependency guard and reaches authority checking.
	if _, err := coordinator.AdmitActorPrivateDispatch(context.Background(), Scope{}, command, actorHashAssembler{}); !errors.Is(err, ErrAuthority) {
		t.Fatalf("valid guard dependencies did not reach authority check: %v", err)
	}
	config := ActorPrivateTurnEngineConfig{Coordinator: coordinator, Planner: &ActorPrivatePlannerService{}, Store: actorHashDispatchStore{}, ResolveRuntime: func(ActorPrivateRuntimeRoute) (ActorPrivateRuntimeInvoker, error) {
		panic("runtime resolution before admission")
	}, PrepareStep: func(ActorPrivateStepSnapshot, DispatchCommand) (DispatchCommand, DispatchAssembler, memory.SourceManifest, error) {
		panic("step preparation before admission")
	}, Candidates: actorHashCandidates{}, Validator: actorHashValidator{}, Deadline: time.Second}
	if _, err := NewActorPrivateTurnEngine(config); err != nil {
		t.Fatalf("valid engine dependencies rejected: %v", err)
	}
	var typedNil *actorHashNil
	for _, h := range []ports.ActorPrivateHasher{nil, typedNil} {
		coordinator.config.ActorPrivateHasher = h
		out, err := coordinator.AdmitActorPrivateDispatch(context.Background(), Scope{}, command, actorHashAssembler{})
		if !errors.Is(err, domain.ErrActorPrivateUnavailable) || out.Knowledge != KnownNotCommitted || out.Permit != nil {
			t.Fatalf("missing hasher did not reject before authority/dispatch: %+v, %v", out, err)
		}
		if engine, err := NewActorPrivateTurnEngine(config); !errors.Is(err, domain.ErrActorPrivateUnavailable) || engine != nil {
			t.Fatalf("engine accepted missing hasher: %v", err)
		}
	}
}

func TestActorPrivateHashDependencyFailsClosed(t *testing.T) {
	var typedNil *actorHashNil
	for _, h := range []ports.ActorPrivateHasher{nil, typedNil} {
		if _, err := NewActorPrivatePlannerService(actorHashBoundary{}, actorHashStore{}, actorHashValidator{}, time.Now, h); !errors.Is(err, domain.ErrActorPrivateUnavailable) {
			t.Fatal("planner accepted missing hasher")
		}
		coordinator := New(Config{UnitOfWork: actorHashUOW{}, Store: actorHashCoreStore{}, World: world.NewService(nil), Commerce: &commerce.Service{}, Interaction: interaction.NewService(nil), Memory: memory.NewService(nil), ActorPrivateHasher: h})
		_, err := NewActorPrivateCoreBoundary(ActorPrivateBoundaryConfig{Coordinator: coordinator, Store: actorHashDispatchStore{}, PolicyVersion: "sha256:" + strings.Repeat("a", 64), BudgetVersion: "sha256:" + strings.Repeat("a", 64), MaxContextBytes: 1024})
		if !errors.Is(err, domain.ErrActorPrivateUnavailable) {
			t.Fatal("boundary accepted missing hasher")
		}
		coordinator.worker = &WorkerService{}
		if _, err = coordinator.FinalizeActorPrivateDispatch(context.Background(), Scope{}, Identity{}, ActorPrivateRuntimeOutcome{}, actorHashValidator{}); !errors.Is(err, domain.ErrActorPrivateUnavailable) {
			t.Fatal("dispatch accepted missing hasher")
		}
	}
	coordinator := New(Config{UnitOfWork: actorHashUOW{}, Store: actorHashCoreStore{}, World: world.NewService(nil), Commerce: &commerce.Service{}, Interaction: interaction.NewService(nil), Memory: memory.NewService(nil), ActorPrivateHasher: actorHashOK{}})
	if _, err := NewActorPrivateCoreBoundary(ActorPrivateBoundaryConfig{Coordinator: coordinator, Store: actorHashDispatchStore{}, PolicyVersion: "sha256:" + strings.Repeat("a", 64), BudgetVersion: "sha256:" + strings.Repeat("a", 64), MaxContextBytes: 1024}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewActorPrivatePlannerService(actorHashBoundary{}, actorHashStore{}, actorHashValidator{}, time.Now, actorHashOK{}); err != nil {
		t.Fatal(err)
	}
}
