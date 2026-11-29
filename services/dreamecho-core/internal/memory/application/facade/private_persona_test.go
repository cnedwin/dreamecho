package facade

import (
	"context"
	"dreamecho.local/core/internal/memory/ports"
	"errors"
	"testing"
)

func TestPrivatePersonaRejectsInvalidBeforeRepository(t *testing.T) {
	var s *Service
	if !errors.Is(s.StagePrivatePersona(context.Background(), Scope{}, PrivatePersonaStage{}), ErrInvalid) {
		t.Fatal("invalid stage accepted")
	}
	if !errors.Is(s.CommitPrivatePersonas(context.Background(), Scope{}, PrivatePersonaBinding{}), ErrInvalid) {
		t.Fatal("invalid commit accepted")
	}
	if _, e := s.ReadCommittedPrivatePersonas(context.Background(), Scope{}, PrivatePersonaBinding{}); !errors.Is(e, ErrInvalid) {
		t.Fatal("invalid read accepted")
	}
}

type legacyPrivateRepo struct{ ports.Repository }

func TestPrivatePersonaLegacyRepository(t *testing.T) {
	id := func(kind string) string { return "de_" + kind + "_00000000000000000000000000" }
	s := NewService(legacyPrivateRepo{})
	scope := Scope{TenantID: id("tenant"), PrincipalID: id("principal"), Region: "local", InstanceID: id("instance"), BranchID: id("branch")}
	b := PrivatePersonaBinding{TurnID: id("turn"), RunID: id("run"), CommitKey: id("commit"), PublicCandidateSourceID: id("source"), Fence: 1, AuthorityGeneration: 1, PlanRevision: 1}
	if e := s.CommitPrivatePersonas(context.Background(), scope, b); e != nil {
		t.Fatal(e)
	}
	rows, e := s.ReadCommittedPrivatePersonas(context.Background(), scope, b)
	if e != nil || len(rows) != 0 || rows == nil {
		t.Fatal(rows, e)
	}
}
