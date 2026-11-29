package ports

import (
	"context"
	"dreamecho.local/core/internal/world/domain"
	"errors"
)

var (
	ErrConflict = errors.New("world revision or branch occupant conflict")
	ErrNotFound = errors.New("world is unavailable in authenticated scope")
)

type Scope struct{ TenantID, PrincipalID, Region, InstanceID, BranchID string }
type BranchSnapshot struct {
	Revision     uint64
	ActiveTurnID string
}
type CommitRecord struct {
	ExpectedRevision       uint64
	TurnID, RunID, EventID string
	Result                 domain.RuleResult
}

// Repository uses the caller's existing unit of work. No method opens or commits a transaction.
type Repository interface {
	CreateInstance(context.Context, Scope, string, domain.WorldState, []domain.RelationshipRule) error
	LockBranch(context.Context, Scope) (BranchSnapshot, error)
	Read(context.Context, Scope) (domain.WorldState, []domain.RelationshipRule, error)
	Setup(context.Context, Scope, domain.WorldState, []domain.RelationshipRule) error
	SetActiveTurn(context.Context, Scope, uint64, string, string) error
	Commit(context.Context, Scope, CommitRecord) error
}
